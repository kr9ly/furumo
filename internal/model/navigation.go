package model

import "github.com/kr9ly/furumo/internal/syntax"

// 画面遷移のグラフ。頂点はトップレベルのscreen、エッジはgoの文。
//
// 状態遷移グラフは、スライスのscreenを、いつでもアクティブになるものとして読む。
// 画面遷移がつながっているかどうかは、ここで調べる。goの文を囲む条件は見ない。

// goの遷移先になっているscreenを返す。入れ子のscreenも含む。
func (m *Model) goTargets() map[*Screen]bool {
	if m.goTo == nil {
		m.mustNotPrepare(preparedFlows, "goTargets")
		m.goTo = map[*Screen]bool{}
		for nav := range m.flow.navs {
			if nav.stmt.To == "screen" {
				if scr := nav.sys.Screens[nav.stmt.Screen]; scr != nil {
					m.goTo[scr] = true
				}
			}
		}
	}
	return m.goTo
}

// トップレベルのscreenごとに、アクティブになりうるscreenを返す。そのscreen自身と、中にあるgoの遷移先。
func (m *Model) navTargets() map[*Screen][]navTarget {
	if m.navTo == nil {
		m.mustNotPrepare(preparedFlows, "navTargets")
		m.navTo = map[*Screen][]navTarget{}
		for _, sname := range sortedKeys(m.Systems) {
			sys := m.Systems[sname]
			for _, name := range sortedKeys(sys.Screens) {
				scr := sys.Screens[name]
				if top := sys.topOf(scr); scr == top || m.goTargets()[scr] {
					m.navTo[top] = append(m.navTo[top], navTarget{sys, scr})
				}
			}
		}
	}
	return m.navTo
}

// 画面遷移の過不足を、指摘として報告する。
// どこからもgoされないscreen、出るgoの無いscreen、始まりのノードから到達できないscreen。
func (m *Model) reportNavigation() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if len(sys.Screens) == 0 {
			continue
		}
		in := map[*Screen]bool{}
		out := map[*Screen]bool{}
		next := map[*Screen][]*Screen{}
		var queue []*Screen
		reached := map[*Screen]bool{}
		for nav := range m.flow.navs {
			if nav.sys != sys {
				continue
			}
			if nav.from != nil {
				out[nav.from] = true
			}
			if nav.stmt.To != "screen" {
				continue
			}
			to := sys.topOf(sys.Screens[nav.stmt.Screen])
			if to == nil {
				continue
			}
			in[to] = true
			if nav.from == nil {
				if !reached[to] {
					reached[to] = true
					queue = append(queue, to)
				}
				continue
			}
			next[nav.from] = append(next[nav.from], to)
		}
		for len(queue) > 0 {
			scr := queue[0]
			queue = queue[1:]
			for _, to := range next[scr] {
				if !reached[to] {
					reached[to] = true
					queue = append(queue, to)
				}
			}
		}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			if scr.Parent != "" {
				continue
			}
			var at syntax.Item = scr.Def
			switch {
			case !in[scr]:
				m.notef(at, "no go makes screen \"%s\" active. it cannot be reached from anywhere", name)
			case !reached[scr]:
				m.notef(at, "screen \"%s\" cannot be reached by following go from a trigger directly under the system", name)
			}
			if !out[scr] {
				m.notef(at, "screen \"%s\" has no go leading out of it. there is no \"go back\" or \"go exit\"", name)
			}
		}
	}
}
