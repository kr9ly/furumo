package model

import (
	"fmt"
	"strings"
)

// 入力欄に値を入れる操作の行を、テストケースの手順に差し込む（2026-12-29）。値の層が、どの手順の前に足すか（inputStep）と、
// 戻ったときにどの手順の期待結果に何が残っているか（inputKept）を決める（stepInputs）。ここでは、行を差し込み、番号を振り直す。
//
// 振り直すもの: 手順の番号、事前条件の行（preCond.row）、行ごとの事後条件、経路の記録の位置（rowsAt の行ごとの欄）、
// ユースケースのトリガーの行。文の中の手順の番号は、ここでは読み替えない。文を作る所が目印で書き（stepRefText）、
// testCaseRows が、ここで作る対応（rowsAt の renum）で差し替える。

// 差し込んだあとの、テストケースの行の列。
type inputRows struct {
	actions, expects []string // 手順は番号を付けたもの（「1. …」）
	pre              []preCond
	state            string
	trig             int
	ra               rowsAt
}

func insertInputRows(in inputRows, steps []inputStep, kept []inputKept) inputRows {
	n := len(in.actions)
	if len(steps) == 0 && len(kept) == 0 {
		return in
	}
	// 差し込む前の行 i（0から）の、差し込んだあとの位置
	newAt := make([]int, n)
	added := 0
	for i := 0; i < n; i++ {
		for _, s := range steps {
			if s.before == i+1 {
				added++
			}
		}
		newAt[i] = i + added
	}
	var stateRows []string
	if parts := strings.Split(in.state, rowSep); len(parts) == n && n > 1 {
		stateRows = parts
	}
	out := inputRows{trig: in.trig}
	if in.trig >= 0 && in.trig < n {
		out.trig = newAt[in.trig]
	}
	// 入れた手順（差し込む前の番号）と欄の名前から、差し込んだ行の番号（1から）
	entered := map[string]int{}
	key := func(before int, field string) string { return fmt.Sprintf("%d\x00%s", before, field) }
	var states []string
	ra := in.ra
	var nra rowsAt
	nra.trace = ra.trace
	nra.renum = make([]int, n)
	for i, k := range newAt {
		nra.renum[i] = k + 1
	}
	// 行ごとの画面の値（rowsAt の shown、valsBefore、valsAfter）
	type rowVals struct {
		shown         []stepScreen
		before, after map[string]string
	}
	valsAt := func(i int) rowVals {
		var v rowVals
		if i < len(ra.shown) {
			v.shown = ra.shown[i]
		}
		if i < len(ra.valsBefore) {
			v.before = ra.valsBefore[i]
		}
		if i < len(ra.valsAfter) {
			v.after = ra.valsAfter[i]
		}
		return v
	}
	put := func(action, expect, state string, at int, dos []string, scr stepScreen, ret stepReturn, after stepScreen, calls [][2]string, vals rowVals) {
		out.actions = append(out.actions, action)
		out.expects = append(out.expects, expect)
		states = append(states, state)
		nra.at = append(nra.at, at)
		if ra.dos != nil {
			nra.dos = append(nra.dos, dos)
		}
		if ra.screens != nil {
			nra.screens = append(nra.screens, scr)
			nra.returns = append(nra.returns, ret)
		}
		if ra.afters != nil {
			nra.afters = append(nra.afters, after)
		}
		if ra.calls != nil {
			nra.calls = append(nra.calls, calls)
		}
		if ra.shown != nil {
			nra.shown = append(nra.shown, vals.shown)
			nra.valsBefore = append(nra.valsBefore, vals.before)
			nra.valsAfter = append(nra.valsAfter, vals.after)
		}
	}
	at := func(i int, list []int) int {
		if i < len(list) {
			return list[i]
		}
		return -1
	}
	for i := 0; i < n; i++ {
		var scr, after stepScreen
		var ret stepReturn
		if i < len(ra.screens) {
			scr = ra.screens[i]
		}
		if i < len(ra.returns) {
			ret = ra.returns[i]
		}
		if i < len(ra.afters) {
			after = ra.afters[i]
		}
		for _, s := range steps {
			if s.before != i+1 {
				continue
			}
			entered[key(s.before, s.field)] = len(out.actions) + 1
			// 入れる操作の前後で、表示している画面と画面の値は変わらない。操作を受けた画面の1回が、そのまま表示されている。
			// 表示している画面の全部は、前の行の操作のあとのもの。値は、この手順の操作の前のもの
			iv := rowVals{}
			if i > 0 {
				iv.shown = valsAt(i - 1).shown
			}
			iv.before = valsAt(i).before
			iv.after = iv.before
			put(s.text, s.shown, "", -1, nil, scr, stepReturn{}, scr, nil, iv)
		}
		exp := in.expects[i]
		for _, k := range kept {
			if k.at != i+1 {
				continue
			}
			from := entered[key(k.from, k.field)]
			if from == 0 {
				continue
			}
			text := fmt.Sprintf("%sに手順%dで入れた%sが表示されている", k.field, from, k.item)
			exp = numbered(append(expectItems(exp), text))
		}
		state := ""
		if stateRows != nil {
			state = stateRows[i]
		}
		var dos []string
		if i < len(ra.dos) {
			dos = ra.dos[i]
		}
		var calls [][2]string
		if i < len(ra.calls) {
			calls = ra.calls[i]
		}
		put(in.actions[i], exp, state, at(i, ra.at), dos, scr, ret, after, calls, valsAt(i))
	}
	for i, a := range out.actions {
		if j := strings.Index(a, ". "); j > 0 && strings.Trim(a[:j], "0123456789") == "" {
			a = a[j+2:]
		}
		out.actions[i] = fmt.Sprintf("%d. %s", i+1, a)
	}
	for _, c := range in.pre {
		if c.row >= 0 && c.row < n {
			c.row = newAt[c.row]
		}
		out.pre = append(out.pre, c)
	}
	if stateRows != nil {
		out.state = strings.Join(states, rowSep)
	} else {
		out.state = in.state
	}
	out.ra = nra
	return out
}
