package model

import (
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層が読む、操作の本体。entry と on と do の本体に、そこから呼ぶ process の本体（process が呼ぶ process も）を
// つないだもの。process の本体に書いた given、create、delete なども、操作の本体に書いたのと同じに読むため。
// 値の層は、entry の本体も、トリガーの本体も、ここを通して読む（m.trigger と Entry.Body を直接読まない）。
// 呼ぶ process が無ければ、本体そのものを返す。

// 本体 body から呼ぶ process の本体をつないだ本体。scr は、本体がある画面（無ければ nil）。
func withProcesses(sys *System, scr *Screen, body []syntax.Item) []syntax.Item {
	var out []syntax.Item
	seen := map[*syntax.Process]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		walkLowerItems(items, func(it syntax.Item) {
			c, ok := it.(*syntax.Call)
			if !ok || len(c.Target) != 1 {
				return
			}
			p := sys.Processes[c.Target[0]]
			if scr != nil {
				for _, s := range sys.chain(scr) {
					if s.Processes[c.Target[0]] != nil {
						p = s.Processes[c.Target[0]]
					}
				}
			}
			if p != nil && !seen[p] {
				seen[p] = true
				// 同じ名前と種類の given は、呼ぶ側の本体にあるものと同じ。重ねない（given の件数を数える処理がある）
				for _, it := range p.Body {
					g, isGiven := it.(*syntax.Given)
					if !isGiven || !hasGiven(body, g) && !hasGiven(out, g) {
						out = append(out, it)
					}
				}
				walk(p.Body)
			}
		})
	}
	walk(body)
	if out == nil {
		return body
	}
	return append(slices.Clip(body), out...)
}

// items の直下に、g と同じ名前と種類の given があるか。
func hasGiven(items []syntax.Item, g *syntax.Given) bool {
	return slices.ContainsFunc(items, func(it syntax.Item) bool {
		o, ok := it.(*syntax.Given)
		return ok && o.Name == g.Name && slices.Equal(o.Type, g.Type) && o.Mult == g.Mult
	})
}

// 呼ぶ process の本体を含む、entry とトリガーの本体を、前もって作る。値の名前を解決する前に1回呼ぶ。あとは読むだけ。
func (m *Model) buildValueBodies() {
	m.entryBodies = map[*syntax.Entry][]syntax.Item{}
	m.triggerBodies = map[string][]syntax.Item{}
	for _, sys := range m.Systems {
		for _, e := range sys.Entries {
			m.entryBodies[e] = withProcesses(sys, nil, e.Body)
		}
	}
	for _, tr := range m.allTriggers() {
		body, _, _, ok := m.trigger(tr)
		if !ok {
			continue
		}
		sys := m.Systems[tr[0]]
		var scr *Screen
		if len(tr) > 2 {
			scr = sys.Screens[tr[len(tr)-2]]
		}
		m.triggerBodies[triggerName(tr)] = withProcesses(sys, scr, body)
	}
}

// m.trigger の、本体に呼ぶ process の本体をつないだもの。
func (m *Model) valueTrigger(tr []string) (body []syntax.Item, while syntax.Expr, sc scope, ok bool) {
	body, while, sc, ok = m.trigger(tr)
	if b, found := m.triggerBodies[triggerName(tr)]; found {
		body = b
	}
	return body, while, sc, ok
}

// entry の本体に、呼ぶ process の本体をつないだもの。
func (m *Model) entryBody(e *syntax.Entry) []syntax.Item {
	if b, ok := m.entryBodies[e]; ok {
		return b
	}
	return e.Body
}
