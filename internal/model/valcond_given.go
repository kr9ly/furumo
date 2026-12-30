package model

import (
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 条件で選ぶ given の、項目の条件（行番号 is 入力した行番号）。相手は、値の層の項目。
// 関連端の条件の相手は given で、graph の検査（unique.go）が確かめる。
func (m *Model) checkGivenItemConds() {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.trigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || len(g.Where) == 0 {
				return
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				return
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] == nil {
					m.checkGivenItemCond(g, c, tr[0], ent)
				}
			}
		})
	}
}

func (m *Model) checkGivenItemCond(g *syntax.Given, c syntax.GivenCond, sys string, ent *syntax.Entity) {
	field, others := m.givenCondItems(c, sys, ent)
	// 項目が無いことは、graph の検査が言う
	if field < 0 {
		return
	}
	it := &m.vals.items[field]
	switch {
	case len(others) > 0:
		if givenCondOther(m.vals, field, others) < 0 {
			m.errf(g, "%q cannot be compared with %q of entity %q. the two are different types", c.Name, c.Field, ent.Name)
		}
	case it.kind == vEnum:
		if indexOf(it.enum, c.Name) < 0 {
			m.errf(g, "%q in the condition on %q is not a value of %q or a value item%s", c.Name, c.Field, it.name, nearName(c.Name, it.enum))
		}
	case !constantValue.MatchString(c.Name):
		m.errf(g, "%q in the condition on %q is not a constant or a value item. declare the value to compare with as an item in values", c.Name, c.Field)
	}
}

// 条件の左の項目（無ければ -1）と、右の名前の項目。
func (m *Model) givenCondItems(c syntax.GivenCond, sys string, ent *syntax.Entity) (field int32, others []int32) {
	field = -1
	if m.vals == nil {
		return field, nil
	}
	for i, it := range m.vals.items {
		if it.qual != "" {
			continue
		}
		if field < 0 && it.name == c.Field && m.itemOfEntity(it, sys, ent) {
			field = int32(i)
		}
		if it.name == c.Name {
			others = append(others, int32(i))
		}
	}
	return field, others
}

// 右の名前の項目のうち、左の項目と型が同じもの。無ければ -1。
func givenCondOther(vl *valueLayer, field int32, others []int32) int32 {
	f := &vl.items[field]
	for _, o := range others {
		if vl.items[o].kind == f.kind && slices.Equal(vl.items[o].enum, f.enum) {
			return o
		}
	}
	return -1
}

// 項目の条件を、葉の木にする。並行でない処理（compileValues のあと）から呼ぶ。
// 左の項目は、この given の名前を付けた項目。無ければ、その entity の given が1つのトリガーでは、名前を付けない項目。
func (m *Model) compileGivenConds() {
	vl := m.vals
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.trigger(tr)
		if !ok {
			continue
		}
		count := map[*syntax.Entity]int{}
		var givens []*syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				ent, _ := m.entityQuiet(g.Type, sc)
				if ent != nil {
					count[ent]++
				}
				if len(g.Where) > 0 {
					givens = append(givens, g)
				}
			}
		})
		for _, g := range givens {
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				continue
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] != nil {
					continue
				}
				field, others := m.givenCondItems(c, tr[0], ent)
				if field < 0 {
					continue
				}
				left := field
				if q, ok := vl.qualOf[qualKey{field, g.Name}]; ok && !vl.aliased[q] {
					left = q
				} else if !ok && count[ent] > 1 {
					// この given の項目は、どの式も読まない
					continue
				}
				// 書けない相手は、checkGivenItemCond がエラーにしている
				if len(others) > 0 && givenCondOther(vl, field, others) < 0 || len(others) == 0 && vl.items[field].kind != vEnum && !constantValue.MatchString(c.Name) {
					continue
				}
				x := &vExpr{kind: exCompare, op: "is", l: vOperand{item: left}, r: vOperand{item: -1, lit: c.Name}}
				if o := givenCondOther(vl, field, others); o >= 0 {
					x.r = vOperand{item: o}
				} else if it := &vl.items[field]; it.kind == vEnum {
					d := indexOf(it.enum, c.Name)
					if d < 0 {
						continue
					}
					x = &vExpr{kind: exEnum, l: vOperand{item: left}, set: 1 << uint(d)}
				}
				comp := &compiler{b: vl.top}
				f := comp.node(x)
				if len(comp.errs) > 0 {
					m.errf(g, "%q in the condition on %q cannot be compared with entity %q", c.Name, c.Field, ent.Name)
					continue
				}
				// 範囲の外の定数に合うレコードは無い
				if x.r.item < 0 && (&vChecker{vl: vl, b: vl.top}).solve(f).status == solveUnsat {
					it := &vl.items[field]
					m.errf(g, "%q in the condition on %q is outside %s", c.Name, c.Field, (&vChecker{vl: vl, b: vl.top}).rangeText(it))
					continue
				}
				if vl.givenConds == nil {
					vl.givenConds = map[*syntax.Given][]*fNode{}
				}
				vl.givenConds[g] = append(vl.givenConds[g], f)
			}
		}
	}
}

// 経路が通るトリガーの、条件で選ぶ given のうち、レコードがある経路のもの。項目の条件を固める。
func (m *Model) givenPins(sq *sequence, p *keptPath) (out []vPin) {
	if len(m.vals.givenConds) == 0 {
		return nil
	}
	for _, tr := range pathTriggers(sq, p) {
		body, _, _, ok := m.trigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok && len(m.vals.givenConds[g]) > 0 && recordPresent(p, g.Name) {
				for _, f := range m.vals.givenConds[g] {
					out = append(out, vPin{node: f})
				}
			}
		})
	}
	return out
}

// 経路の始まりで、given の名前 name のレコードが、あると決まっているか。存在を分けない given は、いつもある。
func recordPresent(p *keptPath, name string) bool {
	for key, v := range p.vars {
		if v.st.Name != syntax.ExistState || v.prefix != name+"." {
			continue
		}
		set := p.origin[key]
		yes := slices.IndexFunc(v.st.Values, func(x *syntax.Value) bool { return x.Name == syntax.ExistYes })
		return len(set) == 1 && set[yes]
	}
	return true
}

// 見ている範囲のトリガーの、項目の条件の葉。
func (m *Model) givenCondNodes() (out []*fNode) {
	if len(m.vals.givenConds) == 0 {
		return nil
	}
	for _, tr := range m.allTriggers() {
		if !m.inScope(tr[0]) {
			continue
		}
		if body, _, _, ok := m.trigger(tr); ok {
			walkLowerItems(body, func(it syntax.Item) {
				if g, ok := it.(*syntax.Given); ok {
					out = append(out, m.vals.givenConds[g]...)
				}
			})
		}
	}
	return out
}

// 項目の条件の定数を、条件の文と同じ書き方にする（given の主語の文）。field は entity の項目の名前。
// 定数でない（相手が項目の名前）か、書けない定数なら偽。
func (m *Model) conditionConstText(sys string, ent *syntax.Entity, field, constant string) (string, bool) {
	i, others := m.givenCondItems(syntax.GivenCond{Field: field, Name: constant}, sys, ent)
	if i < 0 || len(others) > 0 {
		return "", false
	}
	it := &m.vals.items[i]
	if it.kind == vEnum {
		return constant, indexOf(it.enum, constant) >= 0
	}
	v, msg := parseConst(constant, it.kind, it.unit)
	if msg != "" {
		return "", false
	}
	return formatValue(it, v), true
}

// 項目の条件の左の項目に、given の名前を付けた項目を作る。どの式も読まない given でも、比べる相手と同じ値にする項目が要る。
// 名前の解決の終わり（aliasQuals の前）に呼ぶ。同じ entity の given が1つのトリガーでは、aliasQuals が名前を付けない項目にする。
func (m *Model) resolveGivenCondItems(resolvers []*vResolver) {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.trigger(tr)
		if !ok || len(resolvers) == 0 {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || len(g.Where) == 0 {
				return
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				return
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] != nil {
					continue
				}
				bi, _, ok := m.bornItem(tr[0], ent, c.Field)
				if !ok {
					continue
				}
				resolvers[max(bi, 0)].operand(g, &syntax.Operand{Path: []string{g.Name, c.Field}})
			}
		})
	}
}
