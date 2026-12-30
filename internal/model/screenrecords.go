package model

import "github.com/kr9ly/furumo/internal/syntax"

// 画面を持つ system（アプリ）の1つの画面が、自分の system の同じ種類の entity を、given と画面の引数で2件以上持つとき、警告する。
//
// 状態のグラフも手順の探索も、アプリの同じ種類の entity を1件として読む（アプリの中のデータは、端末に1つ）。
// 2件を区別するテストケースは導けず、テスト仕様書は2件を区別しない。件を分けて持つ設計は、要る題材が出るまで先送りにした（2026-12-27）。
func (m *Model) checkScreenRecords() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if len(sys.Screens) == 0 {
			continue
		}
		own := map[*syntax.Entity]bool{}
		for _, e := range sys.Entities {
			own[e] = true
		}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			sc, _ := m.screenScopeQuiet(sys, scr)
			count := map[*syntax.Entity]int{}
			var order []*syntax.Entity
			add := func(e *syntax.Entity) {
				if e == nil || !own[e] {
					return
				}
				if count[e] == 0 {
					order = append(order, e)
				}
				count[e]++
			}
			if scr.Def != nil {
				for _, p := range scr.Def.Params {
					e, _ := m.entityQuiet(p.Type, sc)
					add(e)
				}
			}
			for _, g := range scr.Givens {
				e, _ := m.givenEntity(g, sc)
				add(e)
			}
			for _, e := range order {
				if count[e] >= 2 && scr.Def != nil {
					m.notef(scr.Def, "screen %q has %d records of entity %q. furumo reads the records of one entity kind in an app as one record, so the test specs do not tell them apart", name, count[e], e.Name)
				}
			}
		}
	}
}
