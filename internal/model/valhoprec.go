package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

type hopRecKey struct{ member, hop string }

// delete する given から関連端をたどった先のレコード。path は「given の名前.関連端」。
type hopRec struct {
	ent       *syntax.Entity
	given     *syntax.Given
	path, hop string
}

// 集合の外へ出る1件（delete する given）の、関連端をたどった先の項目を足す。集合のレコードの先の値を読む判断は、
// 消すレコードの値も別に準備する。given の名前を付けた項目にするので、同じ entity のほかの given の値とは別になる。
func (m *Model) addHopRecords() {
	if m.vals == nil {
		return
	}
	sh := m.vals.vShared
	type hopItem struct{ id, base int32 }
	var hops []hopItem
	for k, id := range sh.collChildOf {
		if sh.items[id].hop != "" {
			hops = append(hops, hopItem{id, k.base})
		}
	}
	if len(hops) == 0 {
		return
	}
	slices.SortFunc(hops, func(a, b hopItem) int { return int(a.id - b.id) })
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		sc := scope{sys: sys}
		for _, ename := range sortedKeys(sys.Entries) {
			entry := sys.Entries[ename]
			givens := map[string]*syntax.Given{}
			var deleted []string
			walkLowerItems(m.entryBody(entry), func(it syntax.Item) {
				switch x := it.(type) {
				case *syntax.Given:
					givens[x.Name] = x
				case *syntax.Delete:
					if !x.All && len(x.Target) == 1 && !slices.Contains(deleted, x.Target[0]) {
						deleted = append(deleted, x.Target[0])
					}
				}
			})
			for _, name := range deleted {
				g := givens[name]
				if g == nil || g.Mult == "*" {
					continue
				}
				ent, _ := m.givenEntity(g, sc)
				if ent == nil {
					continue
				}
				for _, h := range hops {
					it := sh.items[h.id]
					// このトリガーが読む集合の項目だけ
					root, _, _ := strings.Cut(it.coll, ".")
					if givens[root] == nil {
						continue
					}
					target := m.hopTarget(ent, it.hop)
					if target == nil || !slices.Contains(sh.items[h.base].srcRefs, [2]string{m.owner[target], target.Name}) {
						continue
					}
					path := name + "." + it.hop
					// given の条件が「関連端 is 別の given」なら、その先はその given のレコード
					first, rest, more := strings.Cut(it.hop, ".")
					for _, c := range g.Where {
						if c.Field == first && givens[c.Name] != nil {
							path = c.Name
							if more {
								path += "." + rest
							}
						}
					}
					qual := path
					names := m.relGivenNames(path)
					if len(names) == 1 {
						qual = names[0]
					}
					if len(names) == 1 || !strings.HasPrefix(path, name+".") {
						if sh.hopQualOf == nil {
							sh.hopQualOf = map[hopRecKey]string{}
						}
						sh.hopQualOf[hopRecKey{name, it.hop}] = qual
					} else {
						if m.hopRecs == nil {
							m.hopRecs = map[*syntax.Entry][]hopRec{}
						}
						m.hopRecs[entry] = append(m.hopRecs[entry], hopRec{ent: target, given: g, path: path, hop: it.hop})
					}
					sh.addQual(h.base, qual)
				}
			}
		}
	}
}

// ent から関連端を hop の順にたどった先。たどれなければ nil。
func (m *Model) hopTarget(ent *syntax.Entity, hop string) *syntax.Entity {
	for _, s := range strings.Split(hop, ".") {
		e := m.refs[ent][s]
		if e == nil || e.target == nil || e.decl.Mult != "1" {
			return nil
		}
		ent = e.target
	}
	return ent
}

// given の名前 member のレコードから hop をたどった先の、項目の前に付けた名前。
func (sh *vShared) hopQual(member, hop string) string {
	if q, ok := sh.hopQualOf[hopRecKey{member, hop}]; ok {
		return q
	}
	return member + "." + hop
}
