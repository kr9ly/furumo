package model

import "github.com/kr9ly/furumo/internal/syntax"

// 画面を表示した時点で、2つ以上の do が始まるとき、describe の無い do を警告する。
//
// 表示した時点で始まる2つの do は、どちらが先に終わるかで、テストケースが分かれる。テスト仕様書は、その順を事前条件に、
// do の describe で書く（addDoOrders）。describe が無いと、furumospec の名前で書くので、テストをする人に処理の中身が伝わらない。
// 表示した画面と、その state の初期値が表示する入れ子の画面の do を、まとめて見る（continueDo が続ける do と同じ）。
func (m *Model) checkDoOrders() {
	warned := map[*syntax.Do]bool{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, name := range sortedKeys(sys.Screens) {
			var dos []*syntax.Do
			var at []string
			for _, n := range initialScreens(sys, name) {
				scr := sys.Screens[n]
				sc, _ := m.screenScopeQuiet(sys, scr)
				for _, tn := range sortedKeys(scr.Triggers) {
					if do, ok := scr.Triggers[tn].(*syntax.Do); ok && m.startsOnOpen(sc, do.While) {
						dos, at = append(dos, do), append(at, n)
					}
				}
			}
			if len(dos) < 2 {
				continue
			}
			for i, do := range dos {
				if warned[do] || describeIn(do.Body) != "" {
					continue
				}
				warned[do] = true
				other := dos[0]
				if i == 0 {
					other = dos[1]
				}
				m.notef(do, "do %q starts together with do %q when screen %q is shown, and the test cases split by which one finishes first. the test specs state the order by describe. add describe to %q", do.Name, other.Name, at[i], do.Name)
			}
		}
	}
}
