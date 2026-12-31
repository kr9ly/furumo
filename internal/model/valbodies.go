package model

import (
	"slices"
	"strings"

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
	var walk func(items []syntax.Item, alias map[string]string)
	walk = func(items []syntax.Item, alias map[string]string) {
		walkLowerItems(items, func(it syntax.Item) {
			c, ok := it.(*syntax.Call)
			if !ok || len(c.Target) != 1 {
				return
			}
			p := processOf(sys, scr, c.Target[0])
			if p != nil && !seen[p] {
				seen[p] = true
				next := argNames(p, c, alias)
				// 同じ名前と種類の given は、呼ぶ側の本体にあるものと同じ。重ねない（given の件数を数える処理がある）
				for _, it := range p.Body {
					g, isGiven := it.(*syntax.Given)
					if !isGiven || !hasGiven(body, g) && !hasGiven(out, g) {
						out = append(out, it)
					}
				}
				walk(p.Body, next)
			}
		})
	}
	walk(body, nil)
	if out == nil {
		return body
	}
	return append(slices.Clip(body), out...)
}

// 画面 scr（無ければ nil）の本体から呼ぶ名前 name の process。内側の画面の process が先。無ければ nil。
func processOf(sys *System, scr *Screen, name string) *syntax.Process {
	p := sys.Processes[name]
	if scr != nil {
		for _, s := range sys.chain(scr) {
			if s.Processes[name] != nil {
				p = s.Processes[name]
			}
		}
	}
	return p
}

// call c が呼ぶ process の引数の名前と、呼び出し元での名前。alias は、c がある本体の引数の名前と、呼び出し元での名前。
func argNames(p *syntax.Process, c *syntax.Call, alias map[string]string) map[string]string {
	next := map[string]string{}
	for i, prm := range p.Params {
		if i < len(c.Args) {
			next[prm.Name] = aliasName(c.Args[i], alias)
		}
	}
	return next
}

// 名前（先頭が引数の名前なら、呼び出し元での名前に置き換える）。
func aliasName(path string, alias map[string]string) string {
	head, rest, dotted := strings.Cut(path, ".")
	if to, ok := alias[head]; ok {
		head = to
	}
	if dotted {
		return head + "." + rest
	}
	return head
}

// トリガー tr の本体から呼ぶ process の本体に given g があるときに、g の条件の相手の名前 name を、呼び出し元での名前にする。
// name が process の引数の名前でなければ、name のまま。
func (m *Model) argName(tr []string, g *syntax.Given, name string) string {
	body, _, _, ok := m.trigger(tr)
	if !ok {
		return name
	}
	sys := m.Systems[tr[0]]
	var scr *Screen
	if len(tr) > 2 {
		scr = sys.Screens[tr[len(tr)-2]]
	}
	out, active := name, map[*syntax.Process]bool{}
	var walk func(items []syntax.Item, alias map[string]string)
	walk = func(items []syntax.Item, alias map[string]string) {
		walkLowerItems(items, func(it syntax.Item) {
			if it == syntax.Item(g) {
				out = aliasName(name, alias)
			}
			c, isCall := it.(*syntax.Call)
			if !isCall || len(c.Target) != 1 {
				return
			}
			if p := processOf(sys, scr, c.Target[0]); p != nil && !active[p] {
				active[p] = true
				walk(p.Body, argNames(p, c, alias))
				delete(active, p)
			}
		})
	}
	walk(body, nil)
	return out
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
