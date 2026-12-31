package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// assume の「名前.項目」は、その名前の given がある操作にだけ当たる。名前を付けない項目に置き換える（aliasQuals）と、
// 名前が落ちて全部の操作に当たるので、置き換える前に、「その名前の given がある経路なら」という条件を足す。条件は、
// state の値を条件にする assume と同じに持つ（項目の値は「ある」と隠れた値の2つ。経路の given からピンで固める）。

const givenScopeMark = "\x01given:"

// refs の entity の given があって、name の名前の given が無いトリガーがあるか。
func (m *Model) triggerWithout(refs [][2]string, name string) bool {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var has, named bool
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || g.Mult == "*" {
				return
			}
			named = named || g.Name == name
			if e, _ := m.givenEntity(g, sc); e != nil {
				has = has || slices.ContainsFunc(refs, func(r [2]string) bool {
					sys := m.Systems[r[0]]
					return sys != nil && sys.Entities[r[1]] == e
				})
			}
		})
		if has && !named {
			return true
		}
	}
	return false
}

// 書いた assume のうち、名前を付けた項目を読み、その名前の given が無い操作があるものに、given がある経路だけという条件を足す。
func (m *Model) scopeQualAssumes() {
	vl := m.vals
	sh := vl.vShared
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		for i, a := range b.assumes {
			at, written := sh.assumeAt[a].(*syntax.Assume)
			if !written {
				continue
			}
			names := map[string]bool{}
			for _, id := range qualIDs(sh, exprItems(a, nil)) {
				q := sh.items[id].qual
				if name, _, _ := strings.Cut(q, "."); m.triggerWithout(sh.rootOf(id).srcRefs, name) {
					names[name] = true
				}
			}
			x := a
			for _, name := range slices.Sorted(maps.Keys(names)) {
				cond := &vExpr{kind: exEnum, l: vOperand{item: sh.givenScopeItem(name)}, set: 1}
				if x.kind == exImplies {
					x = &vExpr{kind: exImplies, a: &vExpr{kind: exAnd, a: cond, b: x.a}, b: x.b}
				} else {
					x = &vExpr{kind: exImplies, a: cond, b: x}
				}
			}
			if x != a {
				b.assumes[i] = x
				sh.assumeAt[x] = at
			}
		}
	}
}

func (sh *vShared) givenScopeItem(name string) int32 {
	if id, ok := sh.givenScope[name]; ok {
		return id
	}
	if sh.givenScope == nil {
		sh.givenScope = map[string]int32{}
	}
	it := vItem{name: givenScopeMark + name, kind: vEnum, parent: -1, src: srcState, enum: []string{"ある", stateHidden}}
	it.decl = &syntax.ValueItem{Name: it.name, Type: &syntax.ValueType{Kind: "enum", Enum: []*syntax.EnumValue{{Name: "ある"}}}}
	id := int32(len(sh.items))
	sh.items = append(sh.items, it)
	sh.givenScope[name] = id
	return id
}

// 経路の given にその名前があり、そのレコードが存在すれば「ある」に、ほかは隠れた値に固める。
func (vl *valueLayer) givenScopePins(p *keptPath) (out []vPin) {
	for _, name := range slices.Sorted(maps.Keys(vl.givenScope)) {
		set := uint64(1 << 1)
		if hasRecord(p, name) {
			set = 1
		}
		out = append(out, vPin{item: vl.givenScope[name], set: set})
	}
	return out
}

// 経路に name の given があって、そのレコードが存在するか。関係で決まる given は、関連端が指していないと経路が言えば、無い。
func hasRecord(p *keptPath, name string) bool {
	key := p.relKeys[name]
	if p.givenEnts[name] == nil && key == "" || recordAbsent(p, name, 0) {
		return false
	}
	// 関係で決まる given の持ち主が、また関係で決まることがある（注文.利用 の クーポン）
	if owner, _, ok := strings.Cut(key, "."); ok && p.relKeys[owner] != "" && !hasRecord(p, owner) {
		return false
	}
	v := p.vars[key]
	if v == nil || v.ref == nil || len(p.origin[key]) == 0 {
		return true
	}
	for i := range p.origin[key] {
		if v.st.Values[i].Name != syntax.Null {
			return true
		}
	}
	return false
}
