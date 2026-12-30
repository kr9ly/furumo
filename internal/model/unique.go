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
	if m.vals == nil {
		return false
	}
	has := func(items []syntax.Item) bool {
		for _, it := range items {
			v, ok := it.(*syntax.ValueItem)
			if ok && v.Name == name && len(v.Of) == 1 && len(v.Of[0]) == 2 && v.Of[0][0] == sys && v.Of[0][1] == ent {
				return true
			}
		}
		return false
	}
	if has(m.vals.topDecls) {
		return true
	}
	for _, b := range m.vals.blocks {
		if has(b.decl.Items) {
			return true
		}
	}
	return false
}
