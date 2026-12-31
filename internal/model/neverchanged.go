package model

import (
	"maps"
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// create する操作があって、消す操作も変える操作も無い entity を知らせる（2026-12-31）。state で書いた形は
// 「出る遷移が無い」の警告が出るので、レコードで書いた形だけが黙ることの無いようにする。
//
// 文の有無で見る。到達できるかは見ない。
//
// 変えるのは、関連端を宣言した側のレコードだけで、指された側は数えない。指された側も数えると、作る操作が
// ほかのレコードの関連端を新しいレコードに付けるだけで「変えた」になり、消す操作が無いことを知らせられない。

// 文を読むときに、作る entity と、消すか変える entity を記録する。
func (m *Model) recordLifecycle(it syntax.Item, sc scope) {
	switch it := it.(type) {
	case *syntax.Move:
		if set, ok := m.setMoves[it]; ok {
			m.markChanged(set.entity)
			return
		}
		if len(it.Target) < 2 {
			return
		}
		e := sc.givens[it.Target[0]]
		if it.Target[len(it.Target)-1] == syntax.ExistState {
			// create と delete が作る move
			if it.To == syntax.ExistYes {
				m.markCreated(e)
			} else {
				m.markChanged(e)
			}
			return
		}
		// create の { } の関連端は、初期値なので数えない
		if it.Created {
			return
		}
		if w, err := m.walkPath(it, it.Target, sc); err == nil && w.entity != nil {
			e = w.entity
		}
		m.markChanged(e)
	case *syntax.SetChange:
		if len(it.Target) < 2 {
			return
		}
		if w, err := m.walkPath(it, it.Target, sc); err == nil {
			m.markChanged(w.entity)
		}
	case *syntax.Create:
		if c := m.createEach[it]; c != nil {
			m.markCreated(c.dst.entity)
		}
	case *syntax.Delete:
		if r := m.deleteAlls[it]; r != nil {
			m.markChanged(r.target)
		}
		if set, ok := m.setDeletes[it]; ok {
			m.markChanged(set.entity)
		}
	}
}

func (m *Model) markCreated(e *syntax.Entity) {
	if e == nil {
		return
	}
	if m.createdRecords == nil {
		m.createdRecords = map[*syntax.Entity]bool{}
	}
	m.createdRecords[e] = true
}

func (m *Model) markChanged(e *syntax.Entity) {
	if e == nil {
		return
	}
	if m.changedRecords == nil {
		m.changedRecords = map[*syntax.Entity]bool{}
	}
	m.changedRecords[e] = true
}

// 値の層の after が項目を変える entity も、変える操作があるものとする。
func (m *Model) markAfterChanges() {
	if m.vals == nil || m.vals.vShared == nil {
		return
	}
	for _, b := range m.vals.blocks {
		for _, a := range b.afters {
			// born は、create の { } の値の項目
			if a.born != nil {
				continue
			}
			// 作る操作の after が、その操作で作ったレコードに書くものは、create の { } と同じに初期値なので数えない
			created, given := m.createdIn(a.call)
			mark := func(item int32, path []string) {
				it := m.vals.items[item]
				if len(path) > 1 && created[path[0]] != nil {
					return
				}
				for _, ref := range it.srcRefs {
					sys := m.Systems[ref[0]]
					if sys == nil || it.src != srcEntity {
						continue
					}
					e := sys.Entities[ref[1]]
					// 名前を付けない項目は、操作がその entity の given を持たなければ、作ったレコードの項目
					if len(path) == 1 && !given[e] && slices.Contains(slices.Collect(maps.Values(created)), e) {
						continue
					}
					m.markChanged(e)
				}
			}
			for _, to := range a.tos {
				mark(to.item, to.decl.Item)
			}
			for _, is := range a.iss {
				mark(is.item, is.decl.Item)
			}
		}
	}
}

// 呼び出し call の本体が create する名前と entity、create でない given の entity。本体が無ければ空。
func (m *Model) createdIn(call [2]string) (created map[string]*syntax.Entity, given map[*syntax.Entity]bool) {
	created, given = map[string]*syntax.Entity{}, map[*syntax.Entity]bool{}
	body, _, sc, ok := m.trigger(call[:])
	if !ok {
		return
	}
	walkLowerItems(body, func(it syntax.Item) {
		switch it := it.(type) {
		case *syntax.Create:
			if e := m.namedEntity(body, sc, it.Name); e != nil {
				created[it.Name] = e
			}
		case *syntax.Given:
			if !it.Created {
				if e, _ := m.givenEntity(it, sc); e != nil {
					given[e] = true
				}
			}
		}
	})
	return
}

// reportEdges のあとに呼ぶ。state の値に「出る遷移が無い」をもう知らせた entity には、重ねて出さない。
func (m *Model) reportNeverChanged(stuck map[*syntax.State]bool) {
	if len(m.createdRecords) == 0 {
		return
	}
	m.markAfterChanges()
	var anyStuck func(items []syntax.Item) bool
	anyStuck = func(items []syntax.Item) bool {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				if stuck[it] {
					return true
				}
				for _, v := range it.Values {
					if anyStuck(v.Items) {
						return true
					}
				}
			case *syntax.Many:
				if anyStuck(it.Items) {
					return true
				}
			}
		}
		return false
	}
	for _, name := range sortedKeys(m.Systems) {
		entities := m.Systems[name].Entities
		for _, n := range sortedKeys(entities) {
			e := entities[n]
			if m.createdRecords[e] && !m.changedRecords[e] && !anyStuck(e.Items) {
				m.notef(e, "%q is created, but no operation changes or deletes it", e.Name)
			}
		}
	}
}
