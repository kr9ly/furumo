package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の行の条件の「名前 is null」「名前 is not null」。名前は、多重度 0..1 の given。
//
// given の名前ごとに、列挙の項目を1つ持つ（値は、存在しないと存在する）。経路が言う存在の有無は、その項目を固める
// 葉（ピン）にする。言わない経路では、どちらでもよい。項目の名前は、仕様書の文にするときに、経路のレコードの言い方に
// 置き換える（existSubjects）。

const (
	existMark    = "\x01"
	existNoText  = "存在しない"
	existYesText = "存在する"
)

func (r *vResolver) existCond(at syntax.Item, e *syntax.IsNull) *vExpr {
	name := e.Name
	if strings.Contains(name, ".") {
		return r.relCondExpr(at, strings.Split(name, "."), "", e.Not)
	}
	found, optional := false, false
	for _, sname := range sortedKeys(r.m.Systems) {
		sys := r.m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			walkLowerItems(r.m.entryBody(sys.Entries[ename]), func(it syntax.Item) {
				if g, ok := it.(*syntax.Given); ok && g.Name == name {
					found, optional = true, optional || g.Mult == "0..1"
				}
			})
		}
	}
	switch {
	case !found:
		r.errf(at, "%q is not a given. only a given of [0..1] can be compared with null", name)
		return &vExpr{kind: exEnum, l: vOperand{item: -1}}
	case !optional:
		r.errf(at, "the given %q always exists. only a given of [0..1] can be compared with null", name)
		return &vExpr{kind: exEnum, l: vOperand{item: -1}}
	}
	sh := r.b.vShared
	id, ok := sh.existOf[name]
	if !ok {
		if sh.existOf == nil {
			sh.existOf = map[string]int32{}
		}
		it := vItem{name: existMark + name + existMark, kind: vEnum, parent: -1, src: srcExist, enum: []string{existNoText, existYesText}}
		it.decl = &syntax.ValueItem{Name: it.name, Type: &syntax.ValueType{Kind: "enum", Enum: []*syntax.EnumValue{{Name: existNoText}, {Name: existYesText}}}}
		id = int32(len(sh.items))
		sh.items = append(sh.items, it)
		sh.existOf[name] = id
	}
	value := 0
	if e.Not {
		value = 1
	}
	return &vExpr{kind: exEnum, l: vOperand{item: id}, set: 1 << uint(value)}
}

// 経路が言う、given のレコードの有無のピン。
func (m *Model) existPins(p *keptPath) []vPin {
	vl := m.vals
	var out []vPin
	for _, name := range slices.Sorted(maps.Keys(vl.existOf)) {
		if _, rel := vl.relConds[name]; rel {
			continue
		}
		for key, v := range p.vars {
			if v.st.Name != syntax.ExistState || v.prefix != name+"." {
				continue
			}
			switch {
			case recordAbsent(p, name, 0):
				out = append(out, vPin{item: vl.existOf[name], set: 1})
			case len(p.origin[key]) == 1 && recordPresent(p, name):
				out = append(out, vPin{item: vl.existOf[name], set: 2})
			}
			break
		}
	}
	out = append(out, vl.relPins(p, vl.existOf)...)
	out = append(out, vl.relPins(p, vl.relAssumeOf)...)
	return out
}

// 文の中の、given の有無の項目の名前を、経路のレコードの言い方に置き換える。
func existSubjects(text string, p *keptPath) string {
	for {
		i := strings.Index(text, existMark)
		if i < 0 {
			return text
		}
		name, rest, ok := strings.Cut(text[i+len(existMark):], existMark)
		if !ok {
			return text
		}
		subject, ok := relSubject(p, name)
		if !ok {
			subject = p.subjectOf(name)
		}
		text = text[:i] + subject + rest
	}
}

// 分岐先ごとに、行の条件が「is null」と「is not null」の両方を書いていて、経路が有無を言わない given の名前。無ければ空。
func unsaidNulls(vl *valueLayer, pt *vPoint, known map[int32]uint64) []string {
	if len(vl.existOf) == 0 {
		return nil
	}
	seen := make([]map[int32]uint64, len(pt.dests))
	var walk func(x *vExpr, neg bool, into map[int32]uint64)
	walk = func(x *vExpr, neg bool, into map[int32]uint64) {
		if x == nil {
			return
		}
		switch x.kind {
		case exEnum:
			if x.l.item >= 0 && vl.items[x.l.item].src == srcExist {
				if _, ok := known[x.l.item]; !ok {
					set := x.set
					if neg {
						set ^= 3
					}
					into[x.l.item] |= set
				}
			}
		case exNot:
			walk(x.a, !neg, into)
		default:
			walk(x.a, neg, into)
			walk(x.b, neg, into)
		}
	}
	for _, r := range pt.rows {
		if seen[r.dest] == nil {
			seen[r.dest] = map[int32]uint64{}
		}
		walk(r.expr, false, seen[r.dest])
	}
	out := make([]string, len(pt.dests))
	for dest, items := range seen {
		for _, id := range slices.Sorted(maps.Keys(items)) {
			if items[id] == 3 {
				out[dest] = strings.Trim(vl.items[id].name, existMark)
				break
			}
		}
	}
	return out
}

// 経路の条件の文から、経路が有無を言う given の「is null」を消す。成り立つ側は文から落とし、成り立たない側は、その枝ごと
// 落とす。経路が言わないものは残して、レコードの言い方を入れる。
func (m *Model) existTexts(texts []condText, p *keptPath) []condText {
	vl := m.vals
	if vl == nil || len(vl.existOf)+len(vl.relAssumeOf) == 0 {
		return texts
	}
	known := map[int32]uint64{}
	for _, pin := range m.existPins(p) {
		known[pin.item] = pin.set
	}
	var out []condText
	for _, t := range texts {
		x, truth := reduceExist(vl, t.expr, known)
		switch {
		case t.expr == nil || x == t.expr:
		case truth == 1:
			continue
		case truth == 0:
			// 経路と合わない条件は、そのまま出す（値の検査が、通れない経路として報告する）
		default:
			w := &condWriter{vl: vl}
			t.text, t.expr, t.reads = w.sentence(x, t.step), x, vl.readsOf(x)
		}
		t.text = existSubjects(t.text, p)
		out = append(out, t)
	}
	return out
}

// 式 x の、値が分かる有無の条件を定数にして縮める。truth は、全体が成り立つ（1）、成り立たない（0）、残る（-1）。
func reduceExist(vl *valueLayer, x *vExpr, known map[int32]uint64) (*vExpr, int) {
	if x == nil {
		return x, -1
	}
	switch x.kind {
	case exEnum:
		if x.l.item >= 0 && vl.items[x.l.item].src == srcExist {
			if set, ok := known[x.l.item]; ok {
				if x.set&set != 0 {
					return nil, 1
				}
				return nil, 0
			}
		}
	case exNot:
		a, truth := reduceExist(vl, x.a, known)
		if truth >= 0 {
			return nil, 1 - truth
		}
		if a != x.a {
			return &vExpr{kind: exNot, a: a}, -1
		}
	case exAnd, exOr:
		a, ta := reduceExist(vl, x.a, known)
		b, tb := reduceExist(vl, x.b, known)
		// 片方で全体が決まる値（and は偽、or は真）
		decides := 0
		if x.kind == exOr {
			decides = 1
		}
		switch {
		case ta == decides || tb == decides:
			return nil, decides
		case ta >= 0 && tb >= 0:
			return nil, ta
		case ta >= 0:
			return b, -1
		case tb >= 0:
			return a, -1
		}
		if a != x.a || b != x.b {
			return &vExpr{kind: x.kind, a: a, b: b}, -1
		}
	}
	return x, -1
}

// 経路の条件 f と、その and の部分 parts の、有無の葉を、ピンが言う値で定数にする。
func (d *rowDeriver) reduceExistNodes(f *fNode, parts []*fNode, pins []vPin) (*fNode, []*fNode) {
	vl := d.k.vl
	if f == nil || len(vl.existOf) == 0 {
		return f, parts
	}
	known := map[int32]uint64{}
	for _, pin := range pins {
		if pin.node == nil && pin.item >= 0 && vl.items[pin.item].src == srcExist {
			known[pin.item] = pin.set
		}
	}
	if len(known) == 0 {
		return f, parts
	}
	var reduce func(n *fNode) *fNode
	reduce = func(n *fNode) *fNode {
		switch n.op {
		case fAnd, fOr:
			kids := make([]*fNode, len(n.kids))
			for i, k := range n.kids {
				kids[i] = reduce(k)
			}
			if n.op == fAnd {
				return fAndOf(kids...)
			}
			return fOrOf(kids...)
		case fLit:
			if n.lit.kind == lEnum {
				if set, ok := known[n.lit.x.item]; ok {
					if n.lit.set&set != 0 {
						return nTrue
					}
					return nFalse
				}
			}
		}
		return n
	}
	var out []*fNode
	for _, p := range parts {
		if r := reduce(p); r.op != fTrue {
			out = append(out, r)
		}
	}
	return reduce(f), out
}
