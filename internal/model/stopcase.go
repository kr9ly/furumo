package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// usecaseの、別の画面から戻る経路のcase（case 画面.state is 値）と、cancelの文の経路のcase（case 呼び出し is cancel）。
//
// 別の画面から戻る経路は、戻る操作（go back を書いたトリガー）をfromにし、戻る先の画面が、離れたときにどの値だったかで分ける。
// 手順は、その値のときに go push で離れる操作を、ユースケースのトリガーの前に入れる。離れる操作が2つ以上あれば、byで1つを決める。
// cancelの文の経路は、呼び出しを持つトリガーをfromにし、キャンセルする操作を、トリガーのあとに挟む。キャンセルする操作が2つ以上あれば、byで決める。
//
// どちらも、furumoが自分でテストケースを導かない。書く側が scenario か untested を書く。書いていなければ、coverage が報告する。

// fromのトリガーの情報を返す。
func (m *Model) fromTrigger(path []string) (*System, *trigInfo) {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 2 {
		return nil, nil
	}
	name := path[len(path)-1]
	var scr *Screen
	if len(path) > 2 {
		scr = sys.Screens[path[len(path)-2]]
	}
	for _, t := range m.triggerInfos(sys) {
		if t.name == name && t.screen == scr {
			return sys, t
		}
	}
	return sys, nil
}

// cancelの文の経路のcaseで指せる呼び出し。fromのトリガーが持つ呼び出しと、そのあとに経路が続くdoが持つ呼び出し。
// 普通の結果のcaseと同じく、fromのonのあと、画面が自分で始める処理まで、経路が続く（continueDo）。
// 続くdoは、ここでは広めに集める。goで行く先の画面と、その画面が初めに表示する入れ子の画面のdo、
// fromのトリガーがあるトップレベルの画面の中のdo。実際に経路がその呼び出しに到達するかは、経路の検査が報告する。
func (m *Model) stopCalls(sys *System, t *trigInfo) []*syntax.Call {
	out := append([]*syntax.Call(nil), t.calls...)
	for _, d := range m.dosAfter(sys, t) {
		out = append(out, d.calls...)
	}
	return out
}

// トリガーをfromに書くときのパス。
func (m *Model) triggerPath(sys *System, t *trigInfo) string {
	if t.screen != nil {
		return sys.Name + "." + t.screen.Def.Name + "." + t.name
	}
	return sys.Name + "." + t.name
}

// doへ経路が続く、アクターのon。goでdoの画面へ行くonを、パスの順に返す。
// 無ければ、doと同じトップレベルの画面のon（stateを変えて、doの条件を成り立たせるもの）を返す。
func (m *Model) onsBefore(sys *System, do *trigInfo) []string {
	var going, same []string
	for _, t := range m.triggerInfos(sys) {
		var on *syntax.On
		if t.screen != nil {
			on, _ = t.screen.Triggers[t.name].(*syntax.On)
		} else {
			on, _ = sys.Triggers[t.name].(*syntax.On)
		}
		if on == nil || m.Actors[on.By] == nil {
			continue
		}
		for _, d := range m.dosAfter(sys, t) {
			if d != do {
				continue
			}
			if t.top == do.top {
				same = append(same, m.triggerPath(sys, t))
			} else {
				going = append(going, m.triggerPath(sys, t))
			}
		}
	}
	if len(going) == 0 {
		going = same
	}
	sort.Strings(going)
	return going
}

// fromのトリガーのあとに経路が続きうるdo。
func (m *Model) dosAfter(sys *System, t *trigInfo) []*trigInfo {
	screens := map[*Screen]bool{}
	for _, g := range t.gos {
		if g.To != "screen" {
			continue
		}
		for _, name := range initialScreens(sys, g.Screen) {
			screens[sys.Screens[name]] = true
		}
	}
	if t.top != nil {
		for _, scr := range sys.Screens {
			if sys.topOf(scr) == t.top {
				screens[scr] = true
			}
		}
	}
	// go back で戻った画面では、初期値を条件にしたdoが、leave to で移った値から始まり直す。
	// 戻る先は、go back 画面 ならその画面、go back なら go back で戻ってくることのあるトップレベルの画面のどれか。
	for _, g := range t.backs {
		for _, scr := range sys.Screens {
			top := sys.topOf(scr)
			if g.Screen != "" {
				if to := sys.Screens[g.Screen]; to != nil && top == sys.topOf(to) {
					screens[scr] = true
				}
			} else if top != t.top && m.returnable(sys, top) {
				screens[scr] = true
			}
		}
	}
	var out []*trigInfo
	for _, d := range m.triggerInfos(sys) {
		if d.screen == nil || !screens[d.screen] {
			continue
		}
		if _, ok := d.screen.Triggers[d.name].(*syntax.Do); ok {
			out = append(out, d)
		}
	}
	return out
}

// トリガーを、画面まで含めて書いたもの。by に書く形（system.画面.トリガー、systemの直下なら system.トリガー）。
// 名前の最後の部分だけでは、入れ子の画面（タブ）どうしの、同じ名前のトリガー（最初に読み込む、など）を区別できない。
func trigPath(sys *System, scr *Screen, name string) string {
	if scr == nil || scr.Def == nil {
		return sys.Name + "." + name
	}
	return sys.Name + "." + scr.Def.Name + "." + name
}

// case の by を、トリガーを画面まで含めて書いたものにする。
func byPath(c *syntax.Case) string { return strings.Join(c.By, ".") }

// 別の画面から戻る経路で、画面ownerのstate stがvaluesのどれかのまま、戻る先の画面を、画面toへ go push で離れる操作。
// トリガーを画面まで含めて書いたもの（trigPath）の並び。toがnilなら、遷移先を問わない（go back 画面 で戻るとき）。
// 候補は leaversOf と同じ: ownerが表示されているあいだに起こせない画面（隣のタブ）のトリガーと、go push に至る
// when の条件がその値を外すトリガーは、入れない。前は、戻る先のいちばん外の画面のトリガーを全部数えていて、
// ホームの画面では、ほかのタブの操作まで14個並んだ。
func (m *Model) returnLeavers(sys *System, owner *Screen, st *syntax.State, values []string, to *Screen) []string {
	seen := map[string]bool{}
	for _, v := range values {
		local, global := m.leaversOf(sys, owner, st, v)
		for _, t := range append(local, global...) {
			for _, g := range t.gos {
				if g.Mode == "push" && m.leavesTop(sys, t.top, g) && (to == nil || sys.topOf(sys.Screens[g.Screen]) == to) {
					seen[trigPath(sys, t.screen, t.name)] = true
					break
				}
			}
		}
	}
	return sortedKeys(seen)
}

// usecaseのトリガー1つについて、別の画面から戻る経路のcaseと、cancelの文の経路のcaseを調べる。
func (m *Model) checkStopCases(from *syntax.From, items []syntax.Item) {
	sys, t := m.fromTrigger(from.Path)
	if sys == nil || t == nil {
		return
	}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			c, ok := it.(*syntax.Case)
			if !ok {
				continue
			}
			if c.LeaveRest {
				m.checkLeaveRest(sys, t, from, c)
				continue
			}
			walk(c.Items)
			if c.Cond == nil {
				continue
			}
			text := "case " + strings.Join(c.Cond.Path, ".") + " is " + strings.Join(c.Cond.Values, " | ")
			by := byPath(c)
			switch {
			case c.Cancel:
				target := strings.Join(c.Cond.Path, ".")
				names := map[string]bool{}
				called := false
				for _, call := range m.stopCalls(sys, t) {
					if strings.Join(call.Target, ".") != target {
						continue
					}
					called = true
					for _, cc := range m.cancels[call] {
						names[trigPath(sys, cc.screen, cc.trigger)] = true
					}
				}
				m.checkStopBy(c, text, by, sortedKeys(names), func() string {
					if !called {
						return fmt.Sprintf("%q: %q does not call %s()", text, strings.Join(from.Path, "."), target)
					}
					return fmt.Sprintf("%q: no trigger cancels call %s() with a cancel statement", text, target)
				}, func(list string) string {
					return fmt.Sprintf("%q needs \"by <trigger>\". %s all cancel the call", text, list)
				})
			case m.returnCases()[c] != nil && sys.Screens[c.Cond.Path[0]] == m.returnCases()[c]:
				owner := sys.Screens[c.Cond.Path[0]]
				below := sys.topOf(owner)
				if owner.States[c.Cond.Path[1]] == nil {
					m.errf(c, "%q: screen %q has no state %q", text, owner.Def.Name, c.Cond.Path[1])
					continue
				}
				if len(t.backs) == 0 {
					m.errf(c, "%q is written under %q, which has no go back. write it under the from of a trigger that goes back to screen %q", text, strings.Join(from.Path, "."), below.Def.Name)
					continue
				}
				to := t.top
				for _, g := range t.backs {
					if g.Screen != "" && sys.Screens[g.Screen] != nil && sys.topOf(sys.Screens[g.Screen]) == below {
						// go back 画面 で戻る: 戻る先の画面を離れる操作は、fromの画面へ直接行くものに限らない。
						to = nil
					}
				}
				names := m.returnLeavers(sys, owner, owner.States[c.Cond.Path[1]], c.Cond.Values, to)
				m.checkStopBy(c, text, by, names, func() string {
					return fmt.Sprintf("%q: no go push leaves screen %q for screen %q", text, below.Def.Name, t.top.Def.Name)
				}, func(list string) string {
					return fmt.Sprintf("%q needs \"by <trigger>\". %s all leave screen %q for screen %q", text, list, below.Def.Name, t.top.Def.Name)
				})
			case len(c.By) > 0:
				m.errf(c, "%q: by can be written only on \"case <call> is cancel\" and on a case on the state of the screen that go back returns to", text)
			}
		}
	}
	walk(items)
}

// case leave rest の書き方を調べる。go back で戻る操作の from に書き、中には untested だけを書く。
// シナリオを書けないのは、どの画面から離れた経路で手順を導くかを、furumoが選ぶことになるため。テストしたい経路は、
// 兄弟の case に出して書く。
func (m *Model) checkLeaveRest(sys *System, t *trigInfo, from *syntax.From, c *syntax.Case) {
	if len(t.backs) == 0 {
		m.errf(c, "\"case leave rest\" is written under %q, which has no go back. write it under the from of a trigger that goes back", strings.Join(from.Path, "."))
		return
	}
	untested, bad := false, false
	for _, it := range c.Items {
		switch it := it.(type) {
		case *syntax.Scenario:
			if !it.Untested {
				m.errf(it, "\"case leave rest\" can hold only untested. furumo does not choose which screen's path to derive the steps from. write the path to test as its own case, such as \"case <screen>.<state> is <value> { scenario … }\"")
				bad = true
				continue
			}
			untested = true
		case *syntax.Case:
			m.errf(it, "\"case leave rest\" can hold only untested. write the path to test as its own case next to it")
			bad = true
		}
	}
	if !untested && !bad {
		m.errf(c, "\"case leave rest\" needs untested with a reason: why the paths that leave the other screens and come back are not tested")
	}
	if sys.Leave != nil {
		m.notef(c, "\"case leave rest\" changes nothing. system %q has leave { untested }, so no path that leaves a screen and comes back needs a scenario", sys.Name)
	}
}

// byの書き方を調べる。namesは、キャンセルする操作か離れる操作の候補。
func (m *Model) checkStopBy(c *syntax.Case, text, by string, names []string, none func() string, many func(string) string) {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("%q", n)
	}
	bad := true
	switch {
	case len(names) == 0:
		m.errf(c, "%s", none())
	case by != "" && !contains(names, by):
		m.errf(c, "%q: %q is not one of %s", text, by, strings.Join(quoted, ", "))
	case by == "" && len(names) > 1:
		m.errf(c, "%s", many(strings.Join(quoted, " and ")))
	default:
		bad = false
	}
	if bad {
		if m.badBy == nil {
			m.badBy = map[*syntax.Case]bool{}
		}
		m.badBy[c] = true
	}
}

// scenarioに至るまでのcaseに、byの誤りでエラーにしたものがあるか。あれば、手順を導けないことは、そのエラーの結果。
func (m *Model) underBadBy(items []syntax.Item, scen *syntax.Scenario) (found, bad bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Scenario:
			if it == scen {
				return true, false
			}
		case *syntax.Case:
			if f, b := m.underBadBy(it.Items, scen); f {
				return true, b || m.badBy[it]
			}
		}
	}
	return false, false
}

// Reminder は、coverage が報告するもの1つ。別の画面から戻る経路か、cancelの文の経路で、scenario も untested も無いもの。
type Reminder struct {
	File string
	Line int
	Text string
}

// 別の画面から戻る経路と、cancelの文の経路のうち、どのscenarioにもuntestedにも到達しないもの。
//
// 別の画面から戻る経路は、leave to を書いた値を、離れる操作の種類で分けて数える。戻ってくる go back が無い画面の値は、数えない。
//   - その画面のトリガー（その画面と、外側と内側の画面の on）の go push で離れられる値は、値ごとに1つ
//   - systemの直下のトリガー（プッシュ通知を開く、など）の go push でしか離れられない値は、値ごとには数えない。
//     そのトリガーごとに1つ。どれか1つの画面の、どれか1つの値で、そのトリガーで別の画面から戻る経路を検証してあれば足りる
//
// systemの直下のトリガーは、どの画面のどの値からでも、同じしくみ（leave to の値で戻る）で離れる。値ごとに報告すると、
// 違いが戻る値だけの scenario か untested が、画面の数だけ並び、本当に範囲の外に置いたものが埋もれる。
// leave to を書かせること（checkLeaves）は、値ごとのまま変えない。
//
// cancelの文の経路は、呼び出しごとに1つ。止められることを、状態遷移グラフで確かめたものだけ。
func (m *Model) Reminders() []Reminder {
	var out []Reminder
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		values := m.screenValues(sys)
		// systemの直下のトリガーごとに、それでしか離れられない値の例（最初に見つけたもの）。
		type sysExample struct {
			owner *Screen
			st    *syntax.State
			v     *syntax.Value
		}
		sysNeeds := map[*trigInfo]*sysExample{}
		var sysOrder []*trigInfo
		for _, st := range m.states {
			for _, v := range st.Values {
				vst, ok := values[v]
				if !ok || leaveToOf(v) == nil {
					continue
				}
				owner := m.screenOfState(sys, vst)
				top := sys.topOf(owner)
				if top == nil || !m.returnable(sys, top) {
					continue
				}
				local, global := m.leaversOf(sys, owner, vst, v.Name)
				if len(local) == 0 && len(global) > 0 {
					for _, t := range global {
						if m.leaveByCovered[t.name] {
							continue
						}
						if sysNeeds[t] == nil {
							sysNeeds[t] = &sysExample{owner, vst, v}
							sysOrder = append(sysOrder, t)
						}
					}
					continue
				}
				if m.leaveCovered[v] {
					continue
				}
				example := ""
				if back := m.backTrigger(sys, owner, local); back != "" {
					example = fmt.Sprintf(", such as \"from %s\"", back)
				}
				file, line := v.Pos()
				out = append(out, Reminder{file, line, fmt.Sprintf("%q of %q in screen %q has leave to, but no scenario leaves the screen in that value and comes back. write \"case %s.%s is %s\" under the from of a go back to it%s, or untested with a reason", v.Name, vst.Name, owner.Def.Name, owner.Def.Name, vst.Name, v.Name, example)})
			}
		}
		for _, t := range sysOrder {
			ex := sysNeeds[t]
			example := ""
			if back := m.backTrigger(sys, ex.owner, []*trigInfo{t}); back != "" {
				example = fmt.Sprintf(" under \"from %s\"", back)
			}
			file, line := m.triggerPos(sys, t)
			out = append(out, Reminder{file, line, fmt.Sprintf("%q leaves any screen with go push, but no scenario leaves a screen with it and comes back. one such scenario is enough. write it, for example \"case %s.%s is %s by %s.%s\"%s, or untested with a reason", sys.Name+"."+t.name, ex.owner.Def.Name, ex.st.Name, ex.v.Name, sys.Name, t.name, example)})
		}
		for _, t := range m.triggerInfos(sys) {
			for _, c := range t.calls {
				if len(m.cancelNeeds[c]) == 0 || m.cancelCovered[c] {
					continue
				}
				target := strings.Join(c.Target, ".")
				where := fmt.Sprintf("under \"from %s\"", m.triggerPath(sys, t))
				// doはfromに書けない。そのdoへ経路が続くonを示す。2つ以上あれば、1つを例にする。
				if t.screen != nil {
					if _, ok := t.screen.Triggers[t.name].(*syntax.Do); ok {
						ons := m.onsBefore(sys, t)
						switch len(ons) {
						case 0:
							where = "under the from of an on that leads to it"
						case 1:
							where = fmt.Sprintf("under \"from %s\", which leads to it", ons[0])
						default:
							where = fmt.Sprintf("under the from of an on that leads to it, such as \"from %s\"", ons[0])
						}
					}
				}
				file, line := c.Pos()
				out = append(out, Reminder{file, line, fmt.Sprintf("when cancel of call %s() is not covered by any scenario. write \"case %s is cancel\" %s, or untested with a reason", target, target, where)})
			}
		}
	}
	// 同じ呼び出しを、複数のトリガーが（processを通して）持つことがある。1つにまとめる。
	seen := map[string]bool{}
	var uniq []Reminder
	for _, r := range out {
		key := fmt.Sprintf("%s:%d", r.File, r.Line)
		if !seen[key] {
			seen[key] = true
			uniq = append(uniq, r)
		}
	}
	sort.SliceStable(uniq, func(a, b int) bool {
		if uniq[a].File != uniq[b].File {
			return uniq[a].File < uniq[b].File
		}
		return uniq[a].Line < uniq[b].Line
	})
	return uniq
}

// 画面ownerのstate stが値valueのまま、go push でトップレベルの画面を離れられるトリガー。stがnilなら、値を問わない。
// localは、その画面のトリガー（ownerと、その外側と内側の画面のもの）。隣のタブのように、ownerが表示されているあいだに
// 起こせない画面のトリガーは、入れない。go push に至るまでの when の条件が、その値（と、その値を中に持つ外側の値）を
// 外すトリガーも、入れない。globalは、systemの直下のトリガー。
func (m *Model) leaversOf(sys *System, owner *Screen, st *syntax.State, value string) (local, global []*trigInfo) {
	top := sys.topOf(owner)
	// その値と、その値を中に持つ外側のstateの値。
	type pair struct {
		st    *syntax.State
		value string
	}
	var pairs []pair
	if st != nil {
		pairs = append(pairs, pair{st, value})
		for x := st; ; {
			sl, ok := m.nest[x]
			if !ok || sl.State == nil {
				break
			}
			pairs = append(pairs, pair{sl.State, sl.Value})
			x = sl.State
		}
	}
	allows := func(conds []syntax.Expr) bool {
		for _, c := range conds {
			for _, p := range pairs {
				if !condAllows(c, p.st.Name, p.value) {
					return false
				}
			}
		}
		return true
	}
	for _, t := range m.triggerInfos(sys) {
		if t.top != nil && (t.top != top || !related(sys, t.screen, owner)) {
			continue
		}
		leaves := false
		for _, g := range t.gos {
			leaves = leaves || (g.Mode == "push" && m.leavesTop(sys, t.top, g))
		}
		if !leaves {
			continue
		}
		if t.top == nil {
			global = append(global, t)
			continue
		}
		// 画面のトリガーは、go push に至る when の条件を、文の並びから読む。processの中の go は、条件を問わない。
		found := false
		var walk func(items []syntax.Item, conds []syntax.Expr)
		walk = func(items []syntax.Item, conds []syntax.Expr) {
			for _, it := range items {
				switch it := it.(type) {
				case *syntax.Go:
					found = found || (it.Mode == "push" && m.leavesTop(sys, t.top, it) && allows(conds))
				case *syntax.When:
					c := conds
					if it.Cond != nil {
						c = append(conds[:len(conds):len(conds)], it.Cond)
					}
					walk(it.Body, c)
				case *syntax.Call:
					walk(it.Body, conds)
				case *syntax.Tx:
					walk(it.Body, conds)
				case *syntax.PolicyUse:
					if p := m.policy(it.Name, scope{sys: sys, screen: t.screen}); p != nil {
						walk(p.Items, conds)
					}
				}
			}
		}
		body, direct := leaverBody(t)
		walk(body, nil)
		if found || !direct {
			local = append(local, t)
		}
	}
	return local, global
}

// トリガーの文の並び。2つ目の戻り値は、go を、トリガーの文の並びに直接書いているか（processの中ではないか）。
func leaverBody(t *trigInfo) ([]syntax.Item, bool) {
	if t.screen == nil {
		return nil, false
	}
	var body []syntax.Item
	switch x := t.screen.Triggers[t.name].(type) {
	case *syntax.On:
		body = x.Body
	case *syntax.Do:
		body = x.Body
	default:
		return nil, false
	}
	direct := false
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Go:
				direct = direct || it.Mode == "push"
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(body)
	return body, direct
}

// 条件が、名前stateの画面のstateが値valueのときに、成り立ちうるか。ほかのstateについての条件は、成り立ちうるものとする。
func condAllows(e syntax.Expr, state, value string) bool {
	switch e := e.(type) {
	case *syntax.Atom:
		if len(e.Path) != 1 || e.Path[0] != state || e.Quant != "" {
			return true
		}
		return contains(e.Values, value) != e.Not
	case *syntax.Binary:
		switch e.Kind {
		case "and":
			return condAllows(e.Left, state, value) && condAllows(e.Right, state, value)
		case "or":
			return condAllows(e.Left, state, value) || condAllows(e.Right, state, value)
		}
	}
	return true
}

// 2つの画面の一方が、もう一方の外側か、同じ画面か。
func related(sys *System, a, b *Screen) bool {
	for _, x := range sys.chain(a) {
		if x == b {
			return true
		}
	}
	for _, x := range sys.chain(b) {
		if x == a {
			return true
		}
	}
	return false
}

// トリガーを書いた場所。
func (m *Model) triggerPos(sys *System, t *trigInfo) (string, int) {
	triggers := sys.Triggers
	if t.screen != nil {
		triggers = t.screen.Triggers
	}
	if it, ok := triggers[t.name].(syntax.Item); ok && it != nil {
		return it.Pos()
	}
	return sys.Decl.Pos()
}

// 別の画面から戻る経路の、離れた操作。caseのbyか、ほかに候補が無ければ、その1つ。systemの直下のトリガーのときだけ名前を返す。
// 画面のトリガーで離れた経路は、値ごとに数えるので、名前は要らない。
func (m *Model) systemLeaver(sys *System, owner *Screen, st *syntax.State, value string, c *syntax.Case) string {
	local, global := m.leaversOf(sys, owner, st, value)
	if len(c.By) > 0 {
		by := byPath(c)
		for _, t := range global {
			if trigPath(sys, nil, t.name) == by {
				return t.name
			}
		}
		return ""
	}
	if len(local) == 0 && len(global) == 1 {
		return global[0].name
	}
	return ""
}

// その画面へ go back で戻る操作の1つ。「system.画面.トリガー」。無ければ""。
// leaversは、その画面を離れる操作。そのどれかで行った先の、戻る操作を探す。
func (m *Model) backTrigger(sys *System, owner *Screen, leavers []*trigInfo) string {
	top := sys.topOf(owner)
	for _, t := range leavers {
		for _, g := range t.gos {
			if g.Mode != "push" || !m.leavesTop(sys, t.top, g) {
				continue
			}
			to := sys.topOf(sys.Screens[g.Screen])
			for _, b := range m.triggerInfos(sys) {
				if b.top != to || b.screen == nil {
					continue
				}
				for _, g2 := range b.backs {
					if g2.Screen == "" || (sys.Screens[g2.Screen] != nil && sys.topOf(sys.Screens[g2.Screen]) == top) {
						return sys.Name + "." + b.screen.Def.Name + "." + b.name
					}
				}
			}
		}
	}
	return ""
}
