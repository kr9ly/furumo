package model

import (
	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面を離れたときのstate（leave to）を調べる。
//
// go push で離れた画面は残り、go back で戻れる。stateは、離れたときの値のまま残る。値に leave to があれば、
// その先の値になる。画面を離れると、待っている呼び出しは止まる（furumoが仮定している規則。docs/checks.md）。
// そのため、呼び出しを待っているあいだの値のまま go push で離れられるなら、leave to を書かないと、
// 戻ったときに、待つための値のまま止まる。書き落としをエラーにする。
// 待っているあいだの値は、呼び出しの結果を受け取るブロックの move の遷移元に書いた値のうち、待っているノードでの値。
//
// leave { untested "理由" } と書いたsystemでは、書き落としを報告しない。

// 画面のstateの値ごとに、そのstate。
func (m *Model) screenValues(sys *System) map[*syntax.Value]*syntax.State {
	out := map[*syntax.Value]*syntax.State{}
	var walk func(st *syntax.State)
	walk = func(st *syntax.State) {
		for _, v := range st.Values {
			out[v] = st
			for _, it := range v.Items {
				if in, ok := it.(*syntax.State); ok {
					walk(in)
				}
			}
		}
	}
	for _, name := range sortedKeys(sys.Screens) {
		for _, sname := range sortedKeys(sys.Screens[name].States) {
			walk(sys.Screens[name].States[sname])
		}
	}
	return out
}

// leave to を書いた場所と、戻る先の値を調べる。
func (m *Model) checkLeaveTos() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if sys.Leave != nil && len(sys.Screens) == 0 {
			m.errf(sys.Leave, "system %q has no screen. leave can only be written in a system with screens", sys.Name)
		}
		var walkEntity func(items []syntax.Item)
		walkEntity = func(items []syntax.Item) {
			for _, it := range items {
				switch it := it.(type) {
				case *syntax.State:
					for _, v := range it.Values {
						if lt := leaveToOf(v); lt != nil {
							m.errf(lt, "leave to can only be written in a value of a screen's state. %q is a state of an entity", it.Name)
						}
						walkEntity(v.Items)
					}
				case *syntax.Many:
					walkEntity(it.Items)
				}
			}
		}
		for _, ename := range sortedKeys(sys.Entities) {
			walkEntity(sys.Entities[ename].Items)
		}
		values := m.screenValues(sys)
		for v, st := range values {
			lt := leaveToOf(v)
			if lt == nil {
				continue
			}
			dst := st
			if lt.State != "" {
				// 外側のstateを指す leave to（2026-12-28）。書けるのは、値を囲むstate（親、親の親）だけ
				if dst = m.trans.outer[lt]; dst == nil {
					m.errf(lt, "%q is not a state that contains value %q of %q. leave to with a state name names a state that contains this value, as in \"leave to <state>: <value>\"", lt.State, v.Name, st.Name)
					continue
				}
				if outer := m.outerLeave(st); outer != nil {
					m.errf(lt, "value %q, which contains %q, also has leave to. write leave to in only one of them", outer.Name, st.Name)
					continue
				}
			}
			to := valueIndex(dst, lt.To)
			switch {
			case to == absent && lt.State != "":
				m.errf(lt, "state %q has no value %q", dst.Name, lt.To)
			case to == absent:
				m.errf(lt, "state %q has no value %q. leave to names a value of the same state. to name a value of a state that contains this value, write \"leave to <state>: <value>\"", st.Name, lt.To)
			case leaveToOf(dst.Values[to]) != nil:
				m.errf(lt, "%q also has leave to. leave to must name a value without leave to", lt.To)
			}
		}
	}
}

// 状態遷移グラフから、leave to の書き落としと、使われない leave to を報告する。
func (m *Model) checkLeaves() {
	missing := map[*syntax.Value]leaveSite{}
	left := map[*syntax.Value]bool{}
	hid := map[*syntax.Value]bool{}     // 入れ子の画面が隠れたときの値
	covered := map[*syntax.State]bool{} // 打ち切らずに作ったグラフのstate
	sls := m.slices()
	for i, r := range m.results() {
		for v, site := range r.missing {
			if site.before(missing[v]) {
				missing[v] = site
			}
		}
		for v := range r.leftVals {
			left[v] = true
		}
		for v := range r.hidVals {
			hid[v] = true
		}
		if !r.partial && !r.bounded {
			for st := range sls[i].states {
				covered[st] = true
			}
		}
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		values := m.screenValues(sys)
		anywhere := false // systemの直下のトリガーが go push で離れる
		for _, name := range sortedKeys(sys.Triggers) {
			anywhere = anywhere || m.pushIn(sys, sys.Triggers[name]) != nil
		}
		for _, st := range m.states {
			for _, v := range st.Values {
				vst, ok := values[v]
				if !ok {
					continue
				}
				top := sys.topOf(m.screenOfState(sys, vst))
				back := top != nil && m.returnable(sys, top)
				outer := m.outerLeave(vst)
				switch site := missing[v]; {
				case sys.Leave != nil || outer != nil:
				case m.leavesOut(v, vst):
					// 値の中の値の leave to が、この値を持つstateの値を指す（2026-12-28）。その値で離れると、外側の値が変わる
				case site.gs != nil && back:
					path, line := site.gs.Pos()
					m.errf(v, "%q may be %q when go push at %s:%d leaves the screen, while a call is waiting. leaving the screen stops the call, so write \"leave to <value>\" in %q to say what %q becomes", vst.Name, v.Name, path, line, v.Name, vst.Name)
				case site.screen != nil:
					m.errf(v, "%q may be %q when screen %q is hidden by %s, while a call is waiting. hiding the screen stops the call, so write \"leave to <value>\" in %q to say what %q becomes when the screen is shown again", vst.Name, v.Name, site.screen.Def.Name, m.hiderText(site.by), v.Name, vst.Name)
				}
				lt := leaveToOf(v)
				switch {
				case lt == nil:
				case lt.State != "" && outer != nil:
					// 外側の値にも leave to がある。checkLeaveTos がエラーにしている
				case outer != nil:
					sl := m.nest[vst]
					m.notef(lt, "leave to in %q is never used. %q is inside value %q of %q, which has leave to %s, so %q disappears when the screen is left", v.Name, vst.Name, sl.Value, sl.State.Name, leaveToOf(outer).To, vst.Name)
				case top != nil && !back && !hid[v]:
					m.notef(lt, "leave to in %q is never used. no go back returns to screen %q", v.Name, top.Def.Name)
				case covered[vst] && !left[v] && !anywhere:
					m.notef(lt, "leave to in %q is never used. the screen is not left with go push while %q is %q", v.Name, vst.Name, v.Name)
				}
			}
		}
	}
}

// 文の位置が、もう1つより前かどうか。報告に使う go の文を、実行ごとに変わらないように選ぶ。
func before(a, b *syntax.Go) bool {
	pa, la := a.Pos()
	pb, lb := b.Pos()
	return pa < pb || (pa == pb && la < lb)
}

// screenを持つsystemを返す。
func (m *Model) systemOf(scr *Screen) *System {
	if m.scrSys == nil {
		m.mustNotPrepare(preparedDecls, "systemOf")
		m.scrSys = map[*Screen]*System{}
		for _, sys := range m.Systems {
			for _, s := range sys.Screens {
				m.scrSys[s] = sys
			}
		}
	}
	return m.scrSys[scr]
}

// systemの直下のトリガーの中の、トップレベルの画面を離れる go push を1つ返す。呼ぶprocessの中も探す。無ければnil。
func (m *Model) pushIn(sys *System, t syntax.Item) *syntax.Go {
	if m.sysPush == nil {
		m.sysPush = map[syntax.Item]*syntax.Go{}
	}
	if g, ok := m.sysPush[t]; ok || m.prepared >= preparedFlows {
		// 準備で、全部のsystemの直下のトリガーについて作ってある。無いものは、systemの直下のトリガーではない
		return g
	}
	for _, ti := range m.triggerInfos(sys) {
		if ti.screen != nil {
			continue
		}
		var found *syntax.Go
		for _, g := range ti.gos {
			if found == nil && g.Mode == "push" && m.leavesTop(sys, nil, g) {
				found = g
			}
		}
		m.sysPush[sys.Triggers[ti.name]] = found
	}
	return m.sysPush[t]
}

// stateを持つscreenを返す。
func (m *Model) screenOfState(sys *System, st *syntax.State) *Screen {
	if m.stScr == nil {
		m.mustNotPrepare(preparedDecls, "screenOfState")
		m.stScr = map[*syntax.State]*Screen{}
		for _, sys := range m.Systems {
			for _, scr := range sys.Screens {
				for _, s := range scr.States {
					m.stScr[s] = scr
				}
			}
		}
	}
	return m.stScr[st]
}

// トップレベルの画面へ、go back で戻ってくることがあるか。
// その画面を go push で離れた先（go replace でつながった画面も含む）に、go back がある画面があれば、戻ってくる。
// go back 画面 は、その画面へ戻るものなら、さらに go push で進んだ先にあっても数える。
// systemの直下のトリガーの go push は、どの画面からでも離れるので、その遷移先も数える。遷移先が同じ画面でも、離れたものとして数える。
func (m *Model) returnable(sys *System, top *Screen) bool {
	if m.backTo == nil {
		m.backTo = map[*Screen]bool{}
	}
	if r, ok := m.backTo[top]; ok {
		return r
	}
	m.mustNotPrepare(preparedFlows, "returnable")
	// 離れたすぐあとの画面（topの画面のトリガーと、systemの直下のトリガーの go push の遷移先）から、
	// go replace だけで go back に着くか、どれかの辺で、topへの go back 画面 に着けば、戻ってくる
	idx := m.screenIndex(sys)
	result := false
	for _, infos := range [][]*trigInfo{idx.byTop[top], idx.byTop[nil]} {
		for _, t := range infos {
			for _, g := range t.gos {
				// systemの直下のトリガーの go push は、遷移先が同じ画面でも、いまの画面を残して上に積む（通知から、開いているトークを開く）
				if g.Mode != "push" || !m.leavesTop(sys, t.top, g) {
					continue
				}
				if p := sys.topOf(sys.Screens[g.Screen]); p != nil && (idx.nearBack[p] || idx.reachBackTo(top)[p]) {
					result = true
				}
			}
		}
	}
	m.backTo[top] = result
	return result
}

// stateを中に持つ値（外側から順にたどる）のうち、leave to を持つもの。無ければnil。
// 外側の値に leave to があれば、離れると外側の値が変わり、中のstateは無くなるので、中の値の leave to は使われない。
func (m *Model) outerLeave(st *syntax.State) *syntax.Value {
	var found *syntax.Value
	for x := st; ; {
		sl, ok := m.nest[x]
		if !ok || sl.State == nil {
			return found
		}
		if i := valueIndex(sl.State, sl.Value); i != absent && leaveToOf(sl.State.Values[i]) != nil {
			found = sl.State.Values[i]
		}
		x = sl.State
	}
}

// スライスのグラフで見つけた、画面を離れたときの値。
func (m *Model) leaveResult(g *graph, sl *slice, r *sliceResult) {
	r.missing, r.leftVals, r.hidVals = map[*syntax.Value]leaveSite{}, g.leftVals, g.hidVals
	for v, site := range g.missing {
		r.missing[v] = site
	}
	// systemの直下のトリガーの go push のうち、このスライスで読んでいないもの。どの値からでも離れる。
	in := map[syntax.Item]bool{}
	for _, u := range sl.units {
		in[u.at] = true
	}
	for top, vals := range g.waitingValues() {
		sys := m.systemOf(top)
		if sys == nil {
			continue
		}
		for _, name := range sortedKeys(sys.Triggers) {
			if in[sys.Triggers[name]] {
				continue
			}
			gs := m.pushIn(sys, sys.Triggers[name])
			if gs == nil {
				continue
			}
			for v := range vals {
				if site := (leaveSite{gs: gs}); leaveToOf(v) == nil && site.before(r.missing[v]) {
					r.missing[v] = site
				}
			}
		}
	}
}
