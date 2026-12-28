package model

import (
	"sort"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 遷移の扱いに使う、宣言だけで決まる表。グラフ、手順の探索、フロー解析の検査が、同じ表を引く。
// 準備（prepare.go）で1回作り、あとは読むだけにする。
type transDecls struct {
	// 値ごとの、中のstate（値を持つもの）と、中の入れ子の画面。furumospecに書いた順
	inner map[*syntax.Value][]innerItem
	// トップレベルの画面ごとの、その中の入れ子の画面。名前の順
	nested map[*Screen][]*Screen
	// 画面ごとの、その画面に書いたstate。親のstateが先になるように、入れ子の深さの順（同じ深さは名前の順）
	byDepth map[*Screen][]*syntax.State
	// systemごとの、exit reset のentityのstate（値の中のstateも）
	resets map[*System]map[*syntax.State]bool
	// systemの直下の操作が、起動の操作か（go replace か go reset で画面を作り、go push しない）
	launcher map[*syntax.On]bool
	// systemの直下の操作が、アプリを閉じるものか（本体の経路が、全部 go exit で終わる）。フロー解析のあとに作る
	closer map[*syntax.On]bool
	// 外側のstateを指す leave to（leave to 読み込み状態: 読み込み前）の、そのstate。値を囲むstateに無い名前なら、入れない
	outer map[*syntax.LeaveTo]*syntax.State
}

// 値の中の、state か入れ子の画面の1つ。どちらか一方だけを持つ。
type innerItem struct {
	st  *syntax.State
	scr string
}

// 値vの中の値（中の中も）のうち、leave to がstの、valuesのどれかの値を指すものがあるか。
func (m *Model) leavesInto(v *syntax.Value, st *syntax.State, values []string) bool {
	for _, x := range m.trans.inner[v] {
		if x.st == nil {
			continue
		}
		for _, iv := range x.st.Values {
			if lt := leaveToOf(iv); lt != nil && lt.State != "" && m.trans.outer[lt] == st && contains(values, lt.To) {
				return true
			}
			if m.leavesInto(iv, st, values) {
				return true
			}
		}
	}
	return false
}

// 値v（stの値）の中の値（中の中も）のうち、leave to がstか、stを囲むstateの値を指すものがあるか。
func (m *Model) leavesOut(v *syntax.Value, st *syntax.State) bool {
	for _, x := range m.trans.inner[v] {
		if x.st == nil {
			continue
		}
		for _, iv := range x.st.Values {
			if lt := leaveToOf(iv); lt != nil && lt.State != "" {
				if dst := m.trans.outer[lt]; dst == st || dst != nil && m.enclosing(st, dst.Name) == dst {
					return true
				}
			}
			if m.leavesOut(iv, st) {
				return true
			}
		}
	}
	return false
}

// stを囲むstate（親、親の親）のうち、名前がnameのもの。無ければnil。
func (m *Model) enclosing(st *syntax.State, name string) *syntax.State {
	for sl, ok := m.nest[st]; ok && sl.State != nil; sl, ok = m.nest[sl.State] {
		if sl.State.Name == name {
			return sl.State
		}
	}
	return nil
}

// go push で画面を離れたあとに、stの値idxの leave to が変えるstateと、その値の番号。
// leave to が外側のstateを指せば、そのstate（2026-12-28）。leave to が無ければ、stとidx。
func (t *transDecls) leaveDest(st *syntax.State, idx int) (*syntax.State, int) {
	if idx < 0 || idx >= len(st.Values) {
		return st, idx
	}
	lt := leaveToOf(st.Values[idx])
	if lt == nil {
		return st, idx
	}
	target := st
	if lt.State != "" {
		if target = t.outer[lt]; target == nil {
			return st, idx
		}
	}
	if to := valueIndex(target, lt.To); to != absent {
		return target, to
	}
	return st, idx
}

// 宣言だけで決まる表を作る。
func (m *Model) transTables() {
	m.mustNotPrepare(preparedDecls, "transTables")
	t := &m.trans
	t.inner = map[*syntax.Value][]innerItem{}
	t.nested = map[*Screen][]*Screen{}
	t.byDepth = map[*Screen][]*syntax.State{}
	t.resets = map[*System]map[*syntax.State]bool{}
	t.launcher = map[*syntax.On]bool{}
	t.outer = map[*syntax.LeaveTo]*syntax.State{}
	for _, st := range m.states {
		for _, v := range st.Values {
			if lt := leaveToOf(v); lt != nil && lt.State != "" {
				if a := m.enclosing(st, lt.State); a != nil {
					t.outer[lt] = a
				}
			}
			var items []innerItem
			for _, x := range v.Items {
				switch x := x.(type) {
				case *syntax.State:
					if len(x.Values) > 0 {
						items = append(items, innerItem{st: x})
					}
				case *syntax.Screen:
					items = append(items, innerItem{scr: x.Name})
				}
			}
			if items != nil {
				t.inner[v] = items
			}
		}
	}
	depth := func(st *syntax.State) int {
		d := 0
		for sl, ok := m.nest[st]; ok; sl, ok = m.nest[sl.State] {
			d++
		}
		return d
	}
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		for _, sname := range sortedKeys(sys.Screens) {
			scr := sys.Screens[sname]
			if top := sys.topOf(scr); scr != top && scr.Def != nil {
				t.nested[top] = append(t.nested[top], scr)
			}
			states := make([]*syntax.State, 0, len(scr.States))
			for _, n := range sortedKeys(scr.States) {
				states = append(states, scr.States[n])
			}
			sort.SliceStable(states, func(i, j int) bool { return depth(states[i]) < depth(states[j]) })
			t.byDepth[scr] = states
		}
		reset := map[*syntax.State]bool{}
		var walk func(items []syntax.Item)
		walk = func(items []syntax.Item) {
			for _, it := range items {
				if st, ok := it.(*syntax.State); ok {
					reset[st] = true
					for _, v := range st.Values {
						walk(v.Items)
					}
				}
			}
		}
		for _, en := range sortedKeys(sys.Entities) {
			if ent := sys.Entities[en]; ent.Exit == syntax.ExitReset {
				walk(ent.Items)
			}
		}
		t.resets[sys] = reset
		for _, tn := range sortedKeys(sys.Triggers) {
			if on, ok := sys.Triggers[tn].(*syntax.On); ok {
				t.launcher[on] = launches(on)
			}
		}
	}
}

// 本体が go push で画面を積まず、go replace か go reset で画面を作るか。
func launches(on *syntax.On) bool {
	push, creates := screenGos(on)
	return creates && !push
}

// 本体が、go push で画面を積むかと、go replace か go reset で画面を作るか。
func screenGos(on *syntax.On) (push, creates bool) {
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Go:
				if it.To == "screen" {
					push = push || it.Mode == "push"
					creates = creates || it.Mode == "replace" || it.Mode == "reset"
				}
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(on.Body)
	return push, creates
}

// systemの直下の操作が、アプリを閉じるものかを決める。フロー解析のあとに作る。
// 画面が1つあるものとして本体を読み、全部の分岐先が、閉じたあとの状態かを見る。
func (m *Model) closerTable() {
	m.mustNotPrepare(preparedFlows, "closerTable")
	m.trans.closer = map[*syntax.On]bool{}
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		sp := &stepper{m: m, sys: sys}
		for _, tn := range sortedKeys(sys.Triggers) {
			on, ok := sys.Triggers[tn].(*syntax.On)
			if !ok {
				continue
			}
			probe := stepState{stack: []stepFrame{{scr: "", vals: map[string]string{}, on: map[string]bool{}}}, lines: (*lineList)(nil).add(stepLine{})}
			outs := sp.fire(on.Name, on.Body, probe, scope{sys: sys})
			v := len(outs) > 0
			for _, s := range outs {
				v = v && s.exited && len(s.stack) == 0
			}
			m.trans.closer[on] = v
		}
	}
}
