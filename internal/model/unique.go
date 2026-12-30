package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// entity の「unique 名前, 名前」の名前を確かめる。書けるのは、その entity の関連端（逆方向と多重度 * を除く）と、
// その entity をデータソースにする項目。
func (m *Model) checkUniques() {
	for _, sysName := range sortedKeys(m.Systems) {
		sys := m.Systems[sysName]
		for _, entName := range sortedKeys(sys.Entities) {
			e := sys.Entities[entName]
			var seen []string
			for _, it := range e.Items {
				u, ok := it.(*syntax.Unique)
				if !ok {
					continue
				}
				names := slices.Clone(u.Names)
				slices.Sort(names)
				for i, name := range names {
					if i > 0 && names[i-1] == name {
						m.errf(u, "\"%s\" is written twice in unique", name)
						continue
					}
					switch r := m.refs[e][name]; {
					case r != nil && r.decl.Inverse != "":
						m.errf(u, "unique cannot list an inverse reference. \"%s\" is the inverse of \"%s\"", name, r.decl.Inverse)
					case r != nil && r.decl.Mult == "*":
						m.errf(u, "unique cannot list a reference with multiplicity *. \"%s\" points at more than one record", name)
					case r == nil && !m.hasItemOf(sysName, entName, name):
						m.errf(u, "\"%s\" is neither a reference of entity \"%s\" nor an item of %s.%s", name, entName, sysName, entName)
					}
				}
				key := strings.Join(names, ", ")
				if slices.Contains(seen, key) {
					m.errf(u, "the same unique is written twice in entity \"%s\"", entName)
				}
				seen = append(seen, key)
			}
		}
	}
}

// sys.ent をデータソースにする項目があるか。
func (m *Model) hasItemOf(sys, ent, name string) bool {
	found := false
	m.entityItems(sys, ent, func(v *syntax.ValueItem) { found = found || v.Name == name })
	return found
}

// 値の項目 name の、仕様書の文の言い方。describe が無ければ名前。
func (m *Model) itemLabel(name string) string {
	label := name
	m.valueItems(func(v *syntax.ValueItem) {
		if v.Name == name {
			label = orName(describeIn(v.Items), name)
		}
	})
	return label
}

// sys.ent をデータソースにする項目を、順に渡す。
func (m *Model) entityItems(sys, ent string, visit func(*syntax.ValueItem)) {
	m.valueItems(func(v *syntax.ValueItem) {
		if len(v.Of) == 1 && len(v.Of[0]) == 2 && v.Of[0][0] == sys && v.Of[0][1] == ent {
			visit(v)
		}
	})
}

// 値の項目を、順に渡す。
func (m *Model) valueItems(visit func(*syntax.ValueItem)) {
	if m.vals == nil {
		return
	}
	walk := func(items []syntax.Item) {
		for _, it := range items {
			if v, ok := it.(*syntax.ValueItem); ok {
				visit(v)
			}
		}
	}
	walk(m.vals.topDecls)
	for _, b := range m.vals.blocks {
		walk(b.decl.Items)
	}
}

// entity の、一意の組。entity の unique と、unique を書いた項目。
func (m *Model) uniqueSets(e *syntax.Entity) [][]string {
	var out [][]string
	for _, it := range e.Items {
		if u, ok := it.(*syntax.Unique); ok {
			out = append(out, u.Names)
		}
	}
	m.entityItems(m.owner[e], e.Name, func(v *syntax.ValueItem) {
		for _, in := range v.Items {
			if _, ok := in.(*syntax.ValueUnique); ok {
				out = append(out, []string{v.Name})
			}
		}
	})
	return out
}

func (m *Model) inUnique(e *syntax.Entity, name string) bool {
	for _, set := range m.uniqueSets(e) {
		if slices.Contains(set, name) {
			return true
		}
	}
	return false
}

// 条件で選ぶ given（given x: 種類 [0..1] { 会員 is 会員 }）を確かめて、sc に足す。条件は、一意の組の1つと同じ並びにする
// （ほかの条件があると、null は「条件に合うレコードが無い」になり、同じ組のレコードが無いことを言わない）。
func (m *Model) conditionGiven(g *syntax.Given, sc scope) error {
	if g.Text != "" {
		return resolveErrf(g, "a given chosen by a condition takes no description")
	}
	if sc.screen != nil {
		return resolveErrf(g, "a given chosen by a condition cannot be written in a screen. write it in an operation or an entry")
	}
	e, err := m.entityAt(g, g.Type, sc)
	if e == nil {
		return err
	}
	var fields []string
	for _, c := range g.Where {
		if slices.Contains(fields, c.Field) {
			return resolveErrf(g, "\"%s\" is written twice in the condition", c.Field)
		}
		fields = append(fields, c.Field)
		r := m.refs[e][c.Field]
		switch {
		case r == nil && !m.hasItemOf(m.owner[e], e.Name, c.Field):
			return resolveErrf(g, "\"%s\" is neither a reference nor an item of entity \"%s\"", c.Field, e.Name)
		case r != nil && sc.givens[c.Name] == nil:
			return resolveErrf(g, "\"%s\" is not a given written before this one", c.Name)
		case r != nil && r.target != nil && sc.givens[c.Name] != r.target:
			return resolveErrf(g, "\"%s.%s\" points at entity \"%s\". \"%s\" is a record of entity \"%s\"", e.Name, c.Field, r.target.Name, c.Name, sc.givens[c.Name].Name)
		}
	}
	slices.Sort(fields)
	sets := m.uniqueSets(e)
	if !slices.ContainsFunc(sets, func(set []string) bool {
		s := slices.Clone(set)
		slices.Sort(s)
		return slices.Equal(s, fields)
	}) {
		return resolveErrf(g, "the condition must list exactly the names of one unique of entity \"%s\"", e.Name)
	}
	sc.givens[g.Name] = e
	return nil
}
