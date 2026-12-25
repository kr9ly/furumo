package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 呼び出しのキャンセルと、画面の重なり（go push、go replace、go back）について調べる。
//
// 呼び出しが止まる理由は2つあり、書く場所が違う。
//   - ほかのトリガーが、cancel トリガー名か cancel all を書いた: 呼び出しの when cancel に書く
//   - 待っているあいだに、go push で画面を離れた: 待っているあいだの値に leave to を書く（leave.go）
//
// 画面を離れると待っている呼び出しが止まる、という決まりは、furumoが仮定しているもの（docs/checks.md）。
// 離脱で止まった呼び出しの when cancel は、実行しない。

// トリガー1つの中にあるもの。トリガーが呼ぶ、自分のsystemのprocessの中も含める。
type trigInfo struct {
	name    string
	sys     *System
	screen  *Screen // トリガーがあるscreen。systemの直下ならnil
	top     *Screen
	calls   []*syntax.Call           // ほかのsystemへのcall
	callScr map[*syntax.Call]*Screen // callを書いたscreen。systemの直下ならnil
	cancels []*syntax.Cancel
	gos     []*syntax.Go
	backs   []*syntax.Go
}

// 呼び出しがキャンセルされうる理由の1つ。cancel の文によるもの。
//
// 理由は、まずfurumospecの文から集める（collectCancels）。画面のトリガーが起こすものは、待っているあいだに
// そのトリガーが実際にその文を通るかを、状態遷移グラフで確かめてから数える（checkCancels）。
// systemの直下のトリガー（通知を開く、など）は、いつでも起きるので、文があれば数える。
type cancelCause struct {
	text    string
	trigger string  // 起こすトリガーの名前
	local   bool    // 起こすトリガーが画面のトリガーか
	screen  *Screen // 起こすトリガーのある画面。systemの直下ならnil
}

// systemのトリガーごとの、中にあるもの。systemごとに1回だけ作る。
func (m *Model) triggerInfos(sys *System) []*trigInfo {
	if m.trigInfos == nil {
		m.trigInfos = map[*System][]*trigInfo{}
	}
	if out, ok := m.trigInfos[sys]; ok {
		return out
	}
	m.mustNotPrepare(preparedDecls, "triggerInfos")
	out := m.collectTriggerInfos(sys)
	m.trigInfos[sys] = out
	return out
}

func (m *Model) collectTriggerInfos(sys *System) []*trigInfo {
	var out []*trigInfo
	add := func(name string, t syntax.Item, scr *Screen) {
		ti := &trigInfo{name: name, sys: sys, screen: scr, callScr: map[*syntax.Call]*Screen{}}
		if scr != nil {
			ti.top = sys.topOf(scr)
		}
		var body []syntax.Item
		switch t := t.(type) {
		case *syntax.On:
			body = t.Body
		case *syntax.Do:
			body = t.Body
		default:
			return
		}
		seen := map[*syntax.Process]bool{}
		var walk func(items []syntax.Item, scr *Screen)
		walk = func(items []syntax.Item, scr *Screen) {
			for _, it := range items {
				switch it := it.(type) {
				case *syntax.When:
					walk(it.Body, scr)
				case *syntax.Tx:
					walk(it.Body, scr)
				case *syntax.Cancel:
					ti.cancels = append(ti.cancels, it)
				case *syntax.PolicyUse:
					// 呼び出しに付けた policy の受け取るブロックも、トリガーの中のもの（go push でログインし直す画面へ、など）。
					// 画面ごとに同じ when fail を書いた場合と、同じに数える
					if p := m.policy(it.Name, scope{sys: sys, screen: scr}); p != nil {
						walk(p.Items, scr)
					}
				case *syntax.Go:
					if it.To == "back" {
						ti.backs = append(ti.backs, it)
					} else if it.To == "screen" {
						ti.gos = append(ti.gos, it)
					}
				case *syntax.Call:
					switch {
					case it.Self:
					case it.Inline:
						walk(it.Body, scr)
					case len(it.Target) == 1:
						p, def := m.findProcess(it.Target[0], scope{sys: sys, screen: scr})
						if p != nil && !seen[p] {
							seen[p] = true
							walk(p.Body, def)
						}
						walk(it.Body, scr)
					default:
						ti.calls = append(ti.calls, it)
						ti.callScr[it] = scr
						walk(it.Body, scr)
					}
				}
			}
		}
		walk(body, scr)
		out = append(out, ti)
	}
	for _, name := range sortedKeys(sys.Triggers) {
		add(name, sys.Triggers[name], nil)
	}
	for _, sname := range sortedKeys(sys.Screens) {
		scr := sys.Screens[sname]
		for _, name := range sortedKeys(scr.Triggers) {
			add(name, scr.Triggers[name], scr)
		}
	}
	return out
}

// そのscreen、親のscreen、systemの直下の順に、processの定義を探す。見つかったscreenも返す。
func (m *Model) findProcess(name string, sc scope) (*syntax.Process, *Screen) {
	for _, scr := range sc.sys.chain(sc.screen) {
		if p := scr.Processes[name]; p != nil {
			return p, scr
		}
	}
	return sc.sys.Processes[name], nil
}

// トップレベルの画面を離れるgoかどうか。入れ子の画面へのgoで、同じトップレベルの画面の中にとどまるものは、離れない。
func (m *Model) leavesTop(sys *System, from *Screen, g *syntax.Go) bool {
	target := sys.Screens[g.Screen]
	if target == nil {
		return false
	}
	return from == nil || sys.topOf(target) != from
}

// 呼び出しごとに、キャンセルされうる理由を集める。
func (m *Model) collectCancels() {
	m.cancels = map[*syntax.Call][]cancelCause{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		infos := m.triggerInfos(sys)
		for _, t := range infos {
			if len(t.calls) == 0 {
				continue
			}
			var causes []cancelCause
			for _, x := range infos {
				if x == t {
					continue
				}
				for _, c := range x.cancels {
					if m.stops(c, t.screen, t.name, false) {
						causes = append(causes, cancelCause{fmt.Sprintf("%q cancels it", x.name), x.name, x.screen != nil, x.screen})
						break
					}
				}
			}
			for _, c := range t.calls {
				m.cancels[c] = append(m.cancels[c], causes...)
			}
		}
	}
}

// 呼び出しのwhen cancelを返す。無ければnil。
func cancelWhen(c *syntax.Call) *syntax.When {
	for _, it := range c.Body {
		if w, ok := it.(*syntax.When); ok && w.Outcome == "cancel" {
			return w
		}
	}
	return nil
}

// キャンセルされうる呼び出しにwhen cancelが無いことと、キャンセルされない呼び出しのwhen cancelを報告する。
func (m *Model) checkCancels() {
	var calls []*syntax.Call
	seen := map[*syntax.Call]bool{}
	for _, sname := range sortedKeys(m.Systems) {
		for _, t := range m.triggerInfos(m.Systems[sname]) {
			for _, c := range t.calls {
				if !seen[c] {
					seen[c] = true
					calls = append(calls, c)
				}
			}
		}
	}
	// 状態遷移グラフで確かめた理由。呼び出しを待つノードを、どれかのグラフが打ち切らずに作り、
	// 理由のトリガーもそのグラフで読んでいれば、グラフでその文を通ったときだけ数える。
	// stateを読まないトリガーは、スライスに入らず、グラフの中ではいつでも起きる出来事として扱われるので、文があれば数える。
	m.buildGraphs()
	known := map[*syntax.Call]map[string]bool{} // 呼び出しごとに、それを待つグラフで読むトリガーの名前
	stopped := map[*syntax.Call]map[string]bool{}
	for _, g := range m.graphs {
		if g == nil || g.partial || g.bounded {
			continue
		}
		for _, c := range g.callOf {
			for _, u := range g.sl.units {
				addName(known, c, u.name)
			}
		}
		for c, names := range g.stopped {
			for n := range names {
				addName(stopped, c, n)
			}
		}
	}
	for _, c := range calls {
		w := cancelWhen(c)
		var causes []cancelCause
		for _, cc := range m.cancels[c] {
			switch {
			case !cc.local || !known[c][cc.trigger]:
			case !stopped[c][cc.trigger]:
				continue
			}
			causes = append(causes, cc)
		}
		target := strings.Join(c.Target, ".")
		if len(causes) > 0 {
			if m.cancelNeeds == nil {
				m.cancelNeeds = map[*syntax.Call][]cancelCause{}
			}
			m.cancelNeeds[c] = causes
		}
		switch {
		case w == nil && len(causes) > 0:
			m.errf(c, "call %s() does not handle cancel, which happens when %s. write \"when cancel { }\" to say what happens to the state", target, causes[0].text)
		case w != nil && len(causes) == 0:
			m.notef(w, "when cancel of call %s() is never reached. no trigger cancels the call while it waits. a call stopped by leaving the screen does not run when cancel. write \"leave to\" in the value instead", target)
		}
	}
}

// go back で戻る先の画面が無いことと、go back 画面 で戻る先の画面が下に無いことを報告する。
// 画面ごとに、下にありうる画面の集まりを、画面遷移から求める。
//   - go push の遷移先: 遷移元と、遷移元の下にありうる画面。下に画面がある
//   - go replace の遷移先: 遷移元の下にありうる画面（遷移元は無くなる）
//   - go reset の遷移先と、systemの直下のトリガーの go replace の遷移先: 下に画面が無い
//   - systemの直下のトリガーの go push の遷移先: 通知を開く場合にあたる。どの画面も下にありうる
//
// 1度も下に画面が無い画面の go back と、1度もその画面が下に無い画面の go back 画面 を、エラーにする。
// 下にある経路と無い経路の両方があれば、何も言わない。
func (m *Model) checkBacks() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		infos := m.triggerInfos(sys)
		has := map[*Screen]bool{}
		anyBelow := map[*Screen]bool{}
		below := map[*Screen]map[*Screen]bool{}
		none := map[*Screen]string{} // 下に画面が無い状態で表示されうる画面と、その元のトリガー
		add := func(s, b *Screen) bool {
			if below[s] == nil {
				below[s] = map[*Screen]bool{}
			}
			if below[s][b] {
				return false
			}
			below[s][b] = true
			return true
		}
		type edge struct {
			from, to *Screen
			push     bool
		}
		var edges []edge
		for _, t := range infos {
			for _, g := range t.gos {
				target := sys.Screens[g.Screen]
				if target == nil || !m.leavesTop(sys, t.top, g) {
					continue
				}
				to := sys.topOf(target)
				switch {
				case g.Mode == "reset" || g.Mode == "replace" && t.top == nil:
					if none[to] == "" {
						none[to] = t.name
					}
				case g.Mode == "push" && t.top == nil:
					has[to], anyBelow[to] = true, true
				case g.Mode == "push":
					has[to] = true
					add(to, t.top)
					edges = append(edges, edge{t.top, to, true})
				case g.Mode == "replace":
					edges = append(edges, edge{t.top, to, false})
				}
			}
		}
		for changed := true; changed; {
			changed = false
			for _, e := range edges {
				if !e.push && has[e.from] && !has[e.to] {
					has[e.to], changed = true, true
				}
				if anyBelow[e.from] && !anyBelow[e.to] {
					anyBelow[e.to], changed = true, true
				}
				if !e.push && none[e.from] != "" && none[e.to] == "" {
					none[e.to], changed = none[e.from], true
				}
				for b := range below[e.from] {
					if add(e.to, b) {
						changed = true
					}
				}
			}
		}
		reported := map[*syntax.Go]bool{}
		for _, t := range infos {
			if t.top == nil {
				continue
			}
			for _, g := range t.backs {
				if reported[g] {
					continue
				}
				reported[g] = true
				if g.Screen == "" {
					if !has[t.top] && none[t.top] != "" {
						m.errf(g, "go back in screen %q has no screen to return to. the screen is only reached by go replace or go reset from %q", t.top.Def.Name, none[t.top])
					}
					continue
				}
				target := sys.Screens[g.Screen]
				if target == nil {
					continue
				}
				if to := sys.topOf(target); !anyBelow[t.top] && !below[t.top][to] {
					m.errf(g, "go back %s in screen %q has no screen %q below it. screen %q is never left with go push on the way to screen %q", g.Screen, t.top.Def.Name, to.Def.Name, to.Def.Name, t.top.Def.Name)
				}
			}
		}
	}
}

// 止めるトリガーを指す鍵。名前と、トリガーのある画面の名前（systemの直下なら""）。
func triggerKey(scr *Screen, name string) string {
	if scr == nil || scr.Def == nil {
		return name + "\x00"
	}
	return name + "\x00" + scr.Def.Name
}

// 「cancel トリガー名」が止めるトリガーを決める。同じ名前のトリガーが、別の画面にもあることがある
// （どの一覧の画面にも「下までスクロールする」がある、など）。次の順に探し、最初に見つかった段で決める。
//  1. cancelを書いた画面と、その親の画面（内側から）
//  2. cancelを書いた画面の中の画面（入れ子）。2つ以上にあれば、決められないのでエラー
//  3. systemの直下のトリガーとentry
//  4. ほかの画面。2つ以上にあれば、エラー
//
// 前は、名前だけで照合し、同じ名前の、別の画面のトリガーまで止めていた。
func (m *Model) resolveCancel(c *syntax.Cancel, sc scope) {
	sys := sc.sys
	if m.cancelTo == nil {
		m.cancelTo = map[*syntax.Cancel]string{}
	}
	for _, scr := range sys.chain(sc.screen) {
		if scr.Triggers[c.Name] != nil {
			m.cancelTo[c] = triggerKey(scr, c.Name)
			return
		}
	}
	pick := func(list []*Screen) bool {
		switch len(list) {
		case 0:
			return false
		case 1:
			m.cancelTo[c] = triggerKey(list[0], c.Name)
		default:
			var names []string
			for _, scr := range list {
				names = append(names, scr.Def.Name)
			}
			m.errf(c, "trigger %q exists in more than one screen: %s. cancel cannot tell which one to stop. rename one of them", c.Name, strings.Join(names, ", "))
			m.cancelTo[c] = ""
		}
		return true
	}
	var inner, other []*Screen
	for _, name := range sortedKeys(sys.Screens) {
		scr := sys.Screens[name]
		if scr.Triggers[c.Name] == nil || scr.Def == nil {
			continue
		}
		within := false
		if sc.screen != nil {
			for _, anc := range sys.chain(scr)[1:] {
				within = within || anc == sc.screen
			}
		}
		if within {
			inner = append(inner, scr)
		} else {
			other = append(other, scr)
		}
	}
	if pick(inner) {
		return
	}
	if sys.Triggers[c.Name] != nil || sys.Entries[c.Name] != nil {
		m.cancelTo[c] = triggerKey(nil, c.Name)
		return
	}
	if !pick(other) {
		m.errf(c, "trigger \"%s\" does not exist in system \"%s\"", c.Name, sys.Name)
	}
}

// cancelの文が、そのトリガー（名前と、ある画面）を止めるか。cancel all は、entryのほかの全部。
func (m *Model) stops(c *syntax.Cancel, scr *Screen, name string, entry bool) bool {
	if c.All {
		return !entry
	}
	key, ok := m.cancelTo[c]
	return ok && key != "" && key == triggerKey(scr, name)
}
