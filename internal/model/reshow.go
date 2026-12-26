package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 経路が受け取った結果。呼び出しの文ごとに、受け取った順。sysが呼び出したもの（最初の階層）だけ。
func receivedResults(trace []traceEvent, sys string) map[string][]string {
	got := map[string][]string{}
	for _, x := range firstLayer(trace) {
		if x.call.from == sys && x.ret != nil {
			k := posKey("call", x.call.file, x.call.line)
			got[k] = append(got[k], x.ret.label)
		}
	}
	return got
}

// curから、応答を待つ呼び出しに、gotの結果を順に返し（経路に無い呼び出しは、失敗の無い結果）、画面が自分で始める処理が
// 止まるまで進める。beforeResumeは、応答を受け取る直前に呼ぶ。止まらなければ50歩で打ち切る。
// strictなら、経路に無い呼び出しで、失敗でない結果が2つ以上あるときは、応答を待つところで止める。どの結果になるかは、
// テストケースのデータで決まり、ここでは選べない。
func (sp *stepper) runOut(cur stepState, got map[string][]string, strict bool, beforeResume func(w *stepWait, s *stepState)) stepState {
	for n := 0; n < 50; n++ {
		if w := cur.wait; w != nil {
			var pick *syntax.When
			k := callKey(w.call)
			if labels := got[k]; len(labels) > 0 {
				for _, wn := range w.whens {
					if wn.Name == labels[0] {
						pick = wn
						break
					}
				}
				got[k] = labels[1:]
			} else if strict {
				results := 0
				for _, wn := range w.whens {
					if wn.Outcome == "result" {
						results++
					}
				}
				if results > 1 {
					break
				}
			}
			for _, wn := range w.whens {
				if pick == nil && wn.Outcome == "result" {
					pick = wn
				}
			}
			if pick == nil {
				pick = w.whens[0]
			}
			s := cur.clone()
			s.wait = nil
			if beforeResume != nil {
				beforeResume(w, &s)
			}
			next := sp.resume(w, pick, s)
			if len(next) == 0 {
				break
			}
			cur = next[0]
			continue
		}
		top := cur.top()
		if top == nil {
			break
		}
		moved := false
		for _, t := range sp.trigsAt(top, false) {
			if t.do == nil {
				continue
			}
			if holds, known := sp.cond(t.do.While, cur, t.sc); known && holds {
				for _, s := range sp.fire(t.do.Name, t.do.Body, cur, t.sc) {
					if s.key() != cur.key() {
						cur, moved = s, true
						break
					}
				}
			}
			if moved {
				break
			}
		}
		if !moved {
			break
		}
	}
	return cur
}

// ユースケースのトリガーで、前に表示していた画面を表示し直す（go back、入れ子の画面への go）なら、表示し直したあとの期待結果を、
// 手順の終わりの状態からトリガーを実行し直した結果で置き換える。経路の検査は、表示し直した画面のstateの値を知らない
// （タブを戻すと初期値の show を書き、戻った画面のほかのstateを、どの値でもよいものとして読む）。手順の探索は、その値を持っている。
// 経路の分岐と事前条件は、経路のまま。実行し直した結果が、表示し直すところまで経路と同じ文でなければ、置き換えない。
func (m *Model) reshowExpect(sq sequence, p keptPath, sr stepResult, expect []string) []string {
	path := sq.from.Path
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 || !sr.ok || len(sys.Screens) == 0 {
		return expect
	}
	scr := sys.Screens[path[len(path)-2]]
	if scr == nil {
		return expect
	}
	on, ok := scr.Triggers[path[len(path)-1]].(*syntax.On)
	if !ok {
		return expect
	}
	at := -1 // 表示し直す文の、expectの中の位置
	for i, text := range expect {
		if m.reshowText(sys, text) {
			at = i
			break
		}
	}
	if at < 0 {
		return expect
	}
	sp := &stepper{m: m, sys: sys}
	st := sr.end.clone()
	st.lines = nil
	st.lines = st.lines.add(stepLine{Text: "\x00"})
	sc := sp.withGivens(scope{sys: sys, screen: scr}, nil)
	states := sp.fire(on.Name, on.Body, st, sc)
	if len(states) == 0 {
		return expect
	}
	cur := sp.runOut(states[0], receivedResults(p.trace, sys.Name), true, nil)
	var shows []string
	for l := cur.lines; l != nil; l = l.prev {
		if l.n == 1 {
			shows = l.l.Shows
			break
		}
	}
	// 表示し直す文までは、経路と同じであること
	j := -1
	for i, text := range shows {
		if text == expect[at] {
			j = i
			break
		}
	}
	if j < 0 || j != at {
		return expect
	}
	for i := 0; i < at; i++ {
		if shows[i] != expect[i] {
			return expect
		}
	}
	// 経路が、表示し直した画面の値として書いた文（別の画面から戻る経路の、caseのstateの値）は、実行し直した結果か、
	// 終わった状態の画面の値の文にあれば残す。合わない文に来たら、そこから先は実行し直した結果を使う。
	fits := map[string]bool{}
	for _, t := range shows[at+1:] {
		fits[t] = true
	}
	if top := cur.top(); top != nil {
		for _, t := range sp.currentShows(top, top.scr) {
			fits[t] = true
		}
	}
	out := append([]string(nil), expect[:at+1]...)
	for _, t := range expect[at+1:] {
		if !fits[t] {
			break
		}
		out = append(out, t)
	}
	for _, t := range shows[at+1:] {
		if !contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// 期待結果の文が、前に表示していた画面を表示し直す文か。戻る文（「…へ戻る」）と、入れ子の画面への遷移の文。
func (m *Model) reshowText(sys *System, text string) bool {
	if text == backUnknown {
		return true
	}
	if !strings.HasSuffix(text, "へ戻る") && !strings.HasSuffix(text, "へ遷移する") {
		return false
	}
	for name, scr := range sys.Screens {
		if scr.Def == nil {
			continue
		}
		if text == screenText(sys, name)+"へ戻る" {
			return true
		}
		if scr.In.State == nil {
			continue
		}
		label := "画面「" + name + "」へ遷移する"
		if d := describeIn(scr.Def.Items); d != "" {
			label = d + "へ遷移する"
		}
		if text == label {
			return true
		}
	}
	return false
}
