package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の行と assume の条件の、関連端の有無（「名前.関連端 is null」「is not null」）と、指す先（「名前.関連端 is 名前」）。
//
// 条件1つごとに、成り立たない（0）と成り立つ（1）の列挙の項目を持つ。経路が読んだ関連端の値から、項目を固める（ピン）。
// 値の行の項目は、0..1 の given の有無と同じに扱う（valnull.go。経路が言わなければ、どちらでもよい）。assume の項目は
// state と同じに扱う（隠れた値を足す。経路が言わなければ、条件を満たさないとして読める。valstate.go）。

type relCond struct {
	owner, ref string // given の名前と、関連端の名前
	target     string // 指す先の given の名前。空なら、指していないかどうか（is null）
}

func (c relCond) key() string {
	k := c.owner + "." + c.ref
	if c.target != "" {
		k += "=" + c.target
	}
	return k
}

// 値の名前。項目の名前と同じく、経路のレコードの言い方に置き換える印を付ける（existSubjects）。
func (c relCond) values() []string {
	if c.target == "" {
		return []string{"ある", "無い"}
	}
	t := existMark + c.target + existMark
	return []string{t + "でない", t}
}

// 操作のどれかの given か create で、name の名前を持つレコードの entity。
func (m *Model) namedEntities(name string) (out []*syntax.Entity) {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			walkLowerItems(m.entryBody(sys.Entries[ename]), func(it syntax.Item) {
				var e *syntax.Entity
				switch x := it.(type) {
				case *syntax.Given:
					if x.Name == name && x.Mult != "*" {
						e, _ = m.givenEntity(x, scope{sys: sys})
					}
				case *syntax.Create:
					if x.Name == name && x.Mult != "*" && len(x.Type) == 1 {
						e = sys.Entities[x.Type[0]]
					}
				}
				if e != nil && !slices.Contains(out, e) {
					out = append(out, e)
				}
			})
		}
	}
	return out
}

// path が「given の名前.関連端」なら、その関連端。
func (m *Model) givenReference(path []string) *refEnd {
	if len(path) < 2 {
		return nil
	}
	for _, e := range m.namedEntities(path[0]) {
		if r := m.refs[e][path[1]]; r != nil {
			return r
		}
	}
	return nil
}

// 関連端の条件の式。not は「is not」。書けない形はエラーにして、値の無い式を返す。
func (r *vResolver) relCondExpr(at syntax.Item, path []string, target string, not bool) *vExpr {
	bad := &vExpr{kind: exEnum, l: vOperand{item: -1}}
	written := strings.Join(path, ".")
	ref := r.m.givenReference(path)
	switch {
	case ref == nil:
		r.errf(at, "%q is not a reference of a given. only a given of [0..1] and a reference of a given can be compared with null", written)
		return bad
	case len(path) > 2:
		r.errf(at, "%q follows more than one reference. a values row or an assume can compare only a reference of a given (name.reference)", written)
		return bad
	case ref.multi():
		r.errf(at, "%q is a reference of multiplicity *. it cannot be compared with null or a given. use any or none in the behavior layer", written)
		return bad
	case target == "" && ref.decl.Mult == "1":
		r.errf(at, "%q has multiplicity 1, so it always points at a record. it cannot be compared with null", written)
		return bad
	}
	if target != "" && len(r.m.namedEntities(target)) == 0 {
		r.errf(at, "%q is not a given", target)
		return bad
	}
	if r.inAssume && r.top != nil {
		r.errf(at, "an assume with reference %q must be written at the top level, not inside values %q. it holds on every path that reads the reference", written, r.b.decl.Name)
		return bad
	}
	c := relCond{owner: path[0], ref: path[1], target: target}
	sh := r.b.vShared
	ids := &sh.existOf
	if r.inAssume {
		ids = &sh.relAssumeOf
	}
	if *ids == nil {
		*ids = map[string]int32{}
	}
	id, ok := (*ids)[c.key()]
	if !ok {
		it := vItem{name: existMark + c.key() + existMark, kind: vEnum, parent: -1, src: srcExist, enum: c.values()}
		decl := &syntax.ValueItem{Name: it.name, Type: &syntax.ValueType{Kind: "enum"}}
		for _, v := range it.enum {
			decl.Type.Enum = append(decl.Type.Enum, &syntax.EnumValue{Name: v})
		}
		if r.inAssume {
			it.src = srcState
			it.enum = append(it.enum, stateHidden)
		}
		it.decl = decl
		id = int32(len(sh.items))
		sh.items = append(sh.items, it)
		(*ids)[c.key()] = id
		if sh.relConds == nil {
			sh.relConds = map[string]relCond{}
		}
		sh.relConds[c.key()] = c
		if sh.relAt == nil {
			sh.relAt = map[string]syntax.Item{}
		}
		sh.relAt[c.key()] = at
	}
	// null の条件は「無い」が1、指す先の条件は「その given」が1
	value := 1
	if not {
		value = 0
	}
	return &vExpr{kind: exEnum, l: vOperand{item: id}, set: 1 << uint(value)}
}

// 指す先がある given のレコードなら、指していない（is null）は成り立たない。同じ関連端の2つの条件を別の項目にしているので、
// 両方が成り立つ組を解かないように、assume を足す。値の行の項目と assume の項目の、どの組にも足す。
func (m *Model) relExclusiveAssumes() {
	vl := m.vals
	sh := vl.vShared
	type cond struct {
		c  relCond
		id int32
	}
	var nulls, targets []cond
	for _, ids := range []map[string]int32{sh.existOf, sh.relAssumeOf} {
		for _, key := range slices.Sorted(maps.Keys(ids)) {
			switch c, ok := sh.relConds[key]; {
			case !ok:
			case c.target == "":
				nulls = append(nulls, cond{c, ids[key]})
			default:
				targets = append(targets, cond{c, ids[key]})
			}
		}
	}
	for _, t := range targets {
		for _, n := range nulls {
			if t.c.owner != n.c.owner || t.c.ref != n.c.ref {
				continue
			}
			yes := func(id int32) *vExpr { return &vExpr{kind: exEnum, l: vOperand{item: id}, set: 1 << 1} }
			x := &vExpr{kind: exNot, a: &vExpr{kind: exAnd, a: yes(t.id), b: yes(n.id)}}
			vl.top.assumes = append(vl.top.assumes, x)
			if sh.assumeAt == nil {
				sh.assumeAt = map[*vExpr]syntax.Item{}
			}
			sh.assumeAt[x] = sh.relAt[t.c.key()]
		}
	}
}

// 経路が読んだ関連端の値で決まる、条件の項目の値（0か1）。決まらなければ ok が偽。
func relCondValue(p *keptPath, c relCond) (int, bool) {
	rep := func(n string) string {
		if s := p.same[n]; s != "" {
			return s
		}
		return n
	}
	key := rep(c.owner) + "." + c.ref
	v := p.vars[key]
	if v == nil || v.ref == nil || len(p.origin[key]) == 0 {
		return 0, false
	}
	// holds は、読んだ値の全部か、どれも条件に合わないときだけ決まる
	hit, miss := false, false
	for i := range p.origin[key] {
		name := v.st.Values[i].Name
		ok := name == syntax.Null
		if c.target != "" {
			ok = name == rep(c.target)
		}
		if ok {
			hit = true
		} else {
			miss = true
		}
	}
	switch {
	case hit && !miss:
		return 1, true
	case miss && !hit:
		return 0, true
	}
	return 0, false
}

// 経路が言う、関連端の条件のピン。ids は、値の行の条件か assume の条件の項目。
func (vl *valueLayer) relPins(p *keptPath, ids map[string]int32) (out []vPin) {
	for _, key := range slices.Sorted(maps.Keys(ids)) {
		c, ok := vl.relConds[key]
		if !ok {
			continue
		}
		if value, ok := relCondValue(p, c); ok {
			out = append(out, vPin{item: ids[key], set: 1 << uint(value)})
		}
	}
	return out
}

// 項目の名前の、経路のレコードの言い方。
func relSubject(p *keptPath, key string) (string, bool) {
	name, _, _ := strings.Cut(key, "=")
	owner, ref, ok := strings.Cut(name, ".")
	if !ok {
		return "", false
	}
	return p.subjectOf(owner) + "の" + ref, true
}
