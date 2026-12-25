package model

import (
	"fmt"
	"sync"
)

// 起動から探す、ふつうの手順の探索の記録。
//
// シナリオごとの手順の探索は、どれも、起動の操作（launches）から始まり、同じ順で、同じ状態をたどる。違うのは、
// 止まる条件（goal）だけ。そこで、取り出した状態の並びを、systemごとに1つ記録し、シナリオごとの探索は、記録を
// 先頭から見て、goal に合う最初の状態を返す。記録が足りなければ、続きを取り出して延ばす。上限（取り出した数）も、
// 記録の中で同じに数えるので、見つかる状態も、見つからないことも、前と同じ。
//
// 使うのは、stepperの設定が記録と同じ探索だけ。離れて戻る経路を探す stepper（returning）、通しのテストケースの
// stepper（e2e）は使わない。離れて戻る経路の1つ目の段階も使わない。その goal は、中でアクターの操作を起こし、
// stepper の acting を書き換える。acting は、画面を go push で離れたときの leftBy に入るので、記録の stepper とは
// 違う状態になりうる。
//
// 記録は、手順をまとめて求める処理（deriveAllSteps）が持ち、並行の処理に渡す。Modelには書かない。
type stepLogs struct {
	mu   sync.Mutex
	logs map[*System]*stepLog
	// 確かめのモードで見つけた食い違い。deriveAllSteps が、並行の処理のあとでpanicする
	fail string
}

type stepLog struct {
	mu      sync.Mutex
	search  *stepSearch
	entries []stepState
	done    bool
	prog    *progress // 延ばすのに時間がかかったときの、途中経過
	// 確かめのモードで、記録したときの状態の中身。あとで、記録した状態が書き換えられていないかを比べる
	texts []string
}

func newStepLogs() *stepLogs { return &stepLogs{logs: map[*System]*stepLog{}} }

func (ls *stepLogs) of(m *Model, sys *System) *stepLog {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	if l := ls.logs[sys]; l != nil {
		return l
	}
	sp := &stepper{m: m, sys: sys}
	x := sp.newSearch(sp.launches(stepState{}))
	x.limit = maxStepPopsLogged
	l := &stepLog{search: x, prog: newProgressFor(
		"searching the steps from launching the app in system %q: %d state(s) so far, %.1fs",
		"searched the steps from launching the app in system %q: %d state(s), %.1fs", sys.Name)}
	ls.logs[sys] = l
	return l
}

// 記録のi番目の状態。記録が足りなければ延ばす。無ければfalse。
// 返す状態は、ほかのシナリオと共有する。画面の表（vals、on）は、写した先で書く前に写す（own を下ろしてある）。
func (l *stepLog) at(i int) (stepState, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.entries) <= i && !l.done {
		// 記録の状態の応答待ちの続きを、ほかの stepper が読むことがある（stepper.resume）
		l.search.sp.mu.Lock()
		defer l.search.sp.mu.Unlock()
	}
	for len(l.entries) <= i && !l.done {
		st, ok := l.search.next()
		l.prog.tick(l.search.n)
		if !ok {
			l.done = true
			l.prog.done(l.search.n)
			break
		}
		// 共有する状態の画面は、自分のものでない印にする。写すとき（clone）に、写す元へ書かない
		for j := range st.stack {
			st.stack[j].own = false
		}
		l.entries = append(l.entries, st)
		if verifyStepLog {
			l.texts = append(l.texts, stepStateText(st, true))
		}
	}
	if i < len(l.entries) {
		return l.entries[i], true
	}
	return stepState{}, false
}

// 記録を先頭から見て、goal に合う最初の状態を返す。
func (l *stepLog) find(goal func(stepState) bool) (stepState, bool) {
	for i := 0; ; i++ {
		st, ok := l.at(i)
		if !ok {
			return stepState{}, false
		}
		if goal(st) {
			return st, true
		}
	}
}

// 確かめのモード。記録を使うたびに、記録を使わない探索もして、返した状態を比べる。
var verifyStepLog bool

// VerifyStepLog は、テストが立てる。手順の探索の記録を使うたびに、使わない探索もして、結果が同じかを確かめる。
// 違えば、手順をまとめて求め終えたところでpanicする。
func VerifyStepLog(on bool) { verifyStepLog = on }

// 確かめのモードで比べる、状態の中身。
func stepStateText(st stepState, ok bool) string {
	if !ok {
		return "not found"
	}
	var lines []string
	for _, l := range st.lines.slice() {
		lines = append(lines, fmt.Sprintf("%q %v %q", l.Text, l.Shows, l.Result))
	}
	var choices []string
	for _, c := range st.choices {
		choices = append(choices, fmt.Sprintf("%p %p %d %d %d %d", c.call, c.when, c.results, c.at, c.notes, c.passed))
	}
	var left []string
	for _, f := range st.stack {
		left = append(left, fmt.Sprintf("%v %q", f.left, f.leftBy))
	}
	return fmt.Sprintf("key=%s acts=%d fails=%d races=%d exited=%v passed=%q choices=%v left=%v lines=%v",
		st.keyWith(true, nil), st.acts, st.fails, st.races, st.exited, st.passed, choices, left, lines)
}

// 確かめのモード。記録した状態が、使ったあとも変わっていないか。並行の処理が終わってから呼ぶ。
func (ls *stepLogs) checkUnchanged() {
	for sys, l := range ls.logs {
		for i, st := range l.entries {
			if got := stepStateText(st, true); got != l.texts[i] {
				ls.noteFail(fmt.Sprintf("step log entry %d of system %q changed after it was recorded:\n  then: %s\n  now:  %s", i, sys.Name, l.texts[i], got))
				return
			}
		}
	}
}

func (ls *stepLogs) noteFail(msg string) {
	ls.mu.Lock()
	if ls.fail == "" {
		ls.fail = msg
	}
	ls.mu.Unlock()
}
