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
	var field, others []*vItem
	if m.vals != nil {
		for i := range m.vals.items {
			it := m.vals.items[i]
			if it.qual != "" {
				continue
			}
			if it.name == c.Field && m.itemOfEntity(it, sys, ent) {
				field = append(field, &m.vals.items[i])
			}
			if it.name == c.Name {
				others = append(others, &m.vals.items[i])
			}
		}
	}
	// 項目が無いことは、graph の検査が言う
	if len(field) == 0 {
		return
	}
	if len(others) == 0 {
		m.errf(g, "%q in the condition on %q is not a value item. declare the value to compare with as an item in values", c.Name, c.Field)
		return
	}
	same := func(o *vItem) bool { return o.kind == field[0].kind && slices.Equal(o.enum, field[0].enum) }
	if !slices.ContainsFunc(others, same) {
		m.errf(g, "%q cannot be compared with %q of entity %q. the two are different types", c.Name, c.Field, ent.Name)
	}
}
