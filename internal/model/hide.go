package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 入れ子の画面が隠れたとき（親のstateが、その画面を含まない値になった）の値。
//
// 隠れた画面は、履歴の並びに残る。stateの値は残し、値に leave to があれば、その先の値にする。
// 隠れた画面のトリガーが待っていた呼び出しは、キャンセルされる（settle）。そのとき、待っているあいだの値に
// leave to が無ければ、書き落としとして記録する。go push で画面を離れたときと同じ決まり。

// leave to の書き落としを見つけた箇所。go push で離れたなら gs、入れ子の画面が隠れたなら screen と、隠したエッジのラベル。
type leaveSite struct {
	gs     *syntax.Go
	screen *Screen
	by     string
}

func (s leaveSite) set() bool { return s.gs != nil || s.screen != nil }

// 報告に使う箇所を、実行ごとに変わらないように選ぶ。go push の箇所を先に、隠れた画面は名前とラベルの順。
func (s leaveSite) before(o leaveSite) bool {
	switch {
	case !o.set():
		return true
	case s.gs != nil && o.gs != nil:
		return before(s.gs, o.gs)
	case s.gs != nil || o.gs != nil:
		return s.gs != nil
	case s.screen.Def.Name != o.screen.Def.Name:
		return s.screen.Def.Name < o.screen.Def.Name
	}
	return s.by < o.by
}

// トップレベルの画面topの中の、入れ子の画面。トップレベルの画面ごとに1回求める。
func (g *graph) nestedIn(sys *System, top *Screen) []*Screen {
	if g.nested == nil {
		g.nested = map[*Screen][]*Screen{}
	}
	if out, ok := g.nested[top]; ok {
		return out
	}
	var out []*Screen
	if sys != nil {
		for _, name := range sortedKeys(sys.Screens) {
			if scr := sys.Screens[name]; scr != top && scr.Def != nil && sys.topOf(scr) == top {
				out = append(out, scr)
			}
		}
	}
	g.nested[top] = out
	return out
}

// 入れ子の画面が、その組み合わせで表示されているか。親のstateが、その画面を含む値のときだけ。
func (g *graph) shownScreen(sys *System, scr *Screen, e env) bool {
	for _, s := range sys.chain(scr) {
		for sl := s.In; sl.State != nil; sl = g.m.nest[sl.State] {
			key, _ := g.f.register("", sl.State, false)
			if g.f.ensure(e, key)[0].val(key) != valueIndex(sl.State, sl.Value) {
				return false
			}
		}
	}
	return true
}

// fromの組み合わせで表示されていて、toの組み合わせで隠れた入れ子の画面の、stateの値を leave to の先にする。
// 隠れた画面のトリガーの待ちがキャンセルされたなら（cancelled）、待っているあいだの値に leave to があるかを見る。
func (g *graph) hide(from, to env, top *Screen, cancelled []int32, label int32) env {
	sys := g.sysOf(top)
	if sys == nil {
		return to
	}
	for _, scr := range g.nestedIn(sys, top) {
		if !g.shownScreen(sys, scr, from) || g.shownScreen(sys, scr, to) {
			continue
		}
		for _, key := range cancelled {
			root := g.rootOf(key)
			if root == nil || !inChain(sys.chain(root.sc.screen), scr) {
				continue
			}
			for _, v := range g.waitingIn(key, top, to) {
				site := leaveSite{screen: scr, by: g.names[label]}
				if leaveToOf(v) == nil && (!g.missing[v].set() || site.before(g.missing[v])) {
					g.missing[v] = site
				}
			}
		}
		// 値の中のstateは、親のstateのあとに読む。親が leave to で別の値になれば、値の中のstateは無くなっている
		states := make([]*syntax.State, 0, len(scr.States))
		for _, name := range sortedKeys(scr.States) {
			states = append(states, scr.States[name])
		}
		depth := func(st *syntax.State) int {
			d := 0
			for sl, ok := g.m.nest[st]; ok; sl, ok = g.m.nest[sl.State] {
				d++
			}
			return d
		}
		sort.SliceStable(states, func(i, j int) bool { return depth(states[i]) < depth(states[j]) })
		for _, st := range states {
			key, _ := g.f.register("", st, false)
			cur := g.f.ensure(to, key)[0].val(key)
			if cur < 0 || cur >= len(st.Values) {
				continue
			}
			g.leftVals[st.Values[cur]] = true
			g.hidVals[st.Values[cur]] = true
			if next := leftValue(st, cur); next != cur {
				to = g.set(to, key, next)
			}
		}
	}
	return to
}

func inChain(chain []*Screen, scr *Screen) bool {
	for _, s := range chain {
		if s == scr {
			return true
		}
	}
	return false
}

// 入れ子の画面を隠したエッジのラベルを、報告の文にする。
func (m *Model) hiderText(label string) string {
	switch {
	case strings.HasPrefix(label, labelActive):
		return fmt.Sprintf("screen %q becoming active", strings.TrimPrefix(label, labelActive))
	case strings.HasPrefix(label, labelBack):
		return fmt.Sprintf("going back to screen %q", strings.TrimPrefix(label, labelBack))
	case strings.HasPrefix(label, labelReceive):
		return "the result of a call arriving"
	}
	return fmt.Sprintf("%q", label)
}

// トップレベルの画面を持つsystem。グラフを作るあいだはModelに書かないので、Model.systemOf を使わない。
func (g *graph) sysOf(top *Screen) *System {
	for _, t := range g.targets {
		if t.sys.Screens[top.Def.Name] == top {
			return t.sys
		}
	}
	for _, name := range sortedKeys(g.m.Systems) {
		if sys := g.m.Systems[name]; sys.Screens[top.Def.Name] == top {
			return sys
		}
	}
	return nil
}
