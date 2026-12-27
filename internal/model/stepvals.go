package model

import (
	"sort"
)

// 導いた手順の、行ごとの経路。値の層（caseStepsOf）が読む。実行の順に並べる。
//   - num は、導いた手順の中の行の番号（1から）。setup の行は数えない。値の層が、setup の行の数を足す。
//     E2Eテストで手順の行を書き直しても（reuse）、変わらない
//   - trace は、ほかのsystemの呼び出し1つ（call と return。E2Eテストで、テスト対象の entry なら、選んだ entry の経路を挟む）か、
//     自分のsystemの判断1つ（decision）
//   - label は、その行の操作の文（テスト仕様書の手順の列の文から、番号を除いたもの）
//   - state は、E2Eテストで選んだ entry の経路の、stateの事前条件のデータ。entry の経路を挟まないものはnil
//
// 手順を導けなかったテストケースでは、空。
func (m *Model) derivedStepPaths(sq sequence, p keptPath, sr stepResult) []stepPath {
	if !sr.ok {
		return nil
	}
	type item struct {
		at   int
		path stepPath
	}
	var items []item
	// 行の番号（アクターの操作の数）から、その行の操作の文
	var labels []string
	for _, l := range sr.lines {
		if !l.Note {
			labels = append(labels, orName(l.Label, l.Text))
		}
	}
	labelOf := func(row int) string {
		if row >= 1 && row <= len(labels) {
			return labels[row-1]
		}
		return ""
	}
	_, e := m.e2eKey(sq, p, sr)
	if e != nil && e.free {
		e = nil // 範囲を渡した仕様書では、テスト対象外の結果をデータから決めない
	}
	var r replayed
	if e != nil {
		r = m.replay(e, p, m.replayChoices(p, sr), sr.cancelPick)
	}
	for ci, ch := range sr.choices {
		if len(ch.call.Target) != 2 {
			continue
		}
		if ch.when == nil {
			// 待つのをやめた呼び出し。結果を受け取っていないが、呼び出し先のテスト対象の entry は、処理を最後まで行う。
			// このテストケースで選んだ結果（cancelPick）の entry の経路を、呼び出しをした行に置く。返りは挟まない（呼び出し元は受け取らない）
			if e == nil || !m.entryCall(ch.call) {
				continue
			}
			best := r.picks[ci]
			if best == nil {
				continue
			}
			call := traceEvent{kind: "call", from: sq.system, to: ch.call.Target[0], callee: ch.call.Target[1]}
			tr := append([]traceEvent{call}, best.trace...)
			k := *best.kept
			k.trace = tr
			items = append(items, item{ch.at, stepPath{num: ch.issued, label: labelOf(ch.issued), trace: tr, state: &k, givens: m.traceGivens(nil, tr)}})
			continue
		}
		call := traceEvent{kind: "call", from: sq.system, to: ch.call.Target[0], callee: ch.call.Target[1]}
		ret := traceEvent{kind: "return", from: ch.call.Target[0], to: sq.system, label: ch.when.Name, fail: ch.when.Outcome == "fail"}
		tr := []traceEvent{call, ret}
		var state *keptPath
		if e != nil && m.entryCall(ch.call) {
			if best := r.picks[ci]; best != nil {
				tr = append(append([]traceEvent{call}, best.trace...), ret)
				// 値の層は、state の trace を経路として読む。呼び出しと返りを挟んだものにする
				k := *best.kept
				k.trace = tr
				state = &k
			}
		}
		items = append(items, item{ch.at, stepPath{num: ch.row, label: labelOf(ch.row), trace: tr, state: state, givens: m.traceGivens(nil, tr)}})
	}
	for _, d := range sr.end.decided {
		ev := traceEvent{from: sq.system, kind: "decision", callee: d.call.Target[0], label: d.when.Name, fail: d.when.Outcome == "fail"}
		items = append(items, item{d.at, stepPath{num: d.row, label: labelOf(d.row), trace: []traceEvent{ev}}})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].at < items[j].at })
	out := make([]stepPath, len(items))
	for i, it := range items {
		out[i] = it.path
	}
	return out
}
