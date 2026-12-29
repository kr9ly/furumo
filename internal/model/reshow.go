package model

import (
	"fmt"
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
// strictなら、経路に無い呼び出しで、失敗でない結果が2つ以上あるときは、chooseに選ばせる（doneは、それまでに応答を受けた呼び出し）。
// chooseがnilか、選べなければ、応答を待つところで止める。
func (sp *stepper) runOut(cur stepState, got map[string][]string, strict bool, beforeResume func(w *stepWait, s *stepState), choose func(w *stepWait, done []stepChoice) *syntax.When) stepState {
	var done []stepChoice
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
					if choose != nil {
						pick = choose(w, done)
					}
					if pick == nil {
						break
					}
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
			done = append(done, stepChoice{call: w.call, when: pick, results: len(w.whens)})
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
// 3つ目は、置き換えたときの、実行し直した終わりの画面のスタック（トリガーの行の、操作のあとの画面。stepscreen.go）。置き換えなければ nil。
func (m *Model) reshowExpect(sq sequence, p keptPath, sr stepResult, expect []string) ([]string, []tailPick, []stepFrame) {
	sys := m.Systems[sq.from.Path[0]]
	if sys == nil {
		return expect, nil, nil
	}
	at := -1 // 表示し直す文の、expectの中の位置
	for i, text := range expect {
		if m.reshowText(sys, text) {
			at = i
			break
		}
	}
	if at < 0 {
		return expect, nil, nil
	}
	cur, shows, picks, ok := m.replayTrigger(sq, p, sr)
	if !ok {
		return expect, nil, nil
	}
	sp := &stepper{m: m, sys: sys}
	// 表示し直す文までは、経路と同じであること
	j := -1
	for i, text := range shows {
		if text == expect[at] {
			j = i
			break
		}
	}
	if j < 0 || j != at {
		return expect, nil, nil
	}
	for i := 0; i < at; i++ {
		if shows[i] != expect[i] {
			return expect, nil, nil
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
			fits[t.text] = true
		}
	}
	out := append([]string(nil), expect[:at+1]...)
	for _, t := range expect[at+1:] {
		if !fits[t] {
			break
		}
		out = append(out, t)
	}
	added := false
	for _, t := range shows[at+1:] {
		if !contains(out, t) {
			out = append(out, t)
			added = true
		}
	}
	// 続きの中で選んだ結果は、その表示を期待結果に足したときだけ返す（事前条件に書く）
	if !added {
		picks = nil
	}
	return out, picks, cur.stack
}

// 手順の終わりの状態から、ユースケースのトリガー（画面の on）を実行し直す。応答には経路が受け取った結果を順に返し、
// 画面が自分で始める処理が止まるまで進める。経路に無い呼び出しで、失敗でない結果が2つ以上あれば、データに合う結果を選ぶ（tailChooser）。
// 選べなければ、応答を待つところで止める。選んだ結果も返す。
// 返すのは、終わった状態と、トリガーの行に見えるもの。トリガーが分岐を2つ以上たどりうるときは、最初のもの。
func (m *Model) replayTrigger(sq sequence, p keptPath, sr stepResult) (stepState, []string, []tailPick, bool) {
	path := sq.from.Path
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 || !sr.ok || len(sys.Screens) == 0 {
		return stepState{}, nil, nil, false
	}
	scr := sys.Screens[path[len(path)-2]]
	if scr == nil {
		return stepState{}, nil, nil, false
	}
	on, ok := scr.Triggers[path[len(path)-1]].(*syntax.On)
	if !ok {
		return stepState{}, nil, nil, false
	}
	sp := &stepper{m: m, sys: sys}
	st := sr.end.clone()
	st.lines = nil
	st.lines = st.lines.add(stepLine{Text: "\x00"})
	sc := sp.withGivens(scope{sys: sys, screen: scr}, nil)
	states := sp.fire(on.Name, on.Body, st, sc)
	if len(states) == 0 {
		return stepState{}, nil, nil, false
	}
	var picks []tailPick
	cur := sp.runOut(states[0], receivedResults(p.trace, sys.Name), true, nil, m.tailChooser(sq, p, sr, &picks))
	var shows []string
	for l := cur.lines; l != nil; l = l.prev {
		if l.n == 1 {
			shows = l.l.Shows
			break
		}
	}
	return cur, shows, picks, true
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

// 手順の終わりの状態からユースケースのトリガーを実行し直した結果と、経路の記録が、アプリのentityの値で合うか。
// 合わなければ、最初に合わないものを、警告の文にして返す。経路の move の先の値と、実行し直したあとの値を比べる。
// 実行し直せないテストケース（トリガーがdo、手順を導けない）と、経路がアプリのentityを動かさないテストケースは、比べない。
func (m *Model) replayMismatch(sq sequence, p keptPath, sr stepResult) string {
	sys := m.Systems[sq.from.Path[0]]
	want := map[*syntax.State]string{}
	var order []*syntax.State
	for _, ev := range p.trace {
		if ev.kind != "move" || ev.from != sys.Name || ev.key == "" || ev.moved == "" || ev.many {
			continue
		}
		if v := p.vars[ev.key]; v != nil {
			if _, seen := want[v.st]; !seen {
				order = append(order, v.st)
			}
			want[v.st] = ev.moved
		}
	}
	// 経路がアプリのentityを動かさなければ、比べるものが無いので、実行し直さない
	if len(order) == 0 {
		return ""
	}
	cur, _, _, ok := m.replayTrigger(sq, p, sr)
	if !ok {
		return ""
	}
	for _, st := range order {
		for _, name := range sortedKeys(sys.Entities) {
			e := sys.Entities[name]
			for _, it := range e.Items {
				if sd, ok := it.(*syntax.State); ok && sd == st {
					if got := cur.ent(e, sd); got != want[st] {
						return fmt.Sprintf("scenario %q: the steps derived for it and its path disagree. on the path, entity %q state %q becomes %q, but running the trigger after the steps leaves it %q. the scenario test spec shows the path, so its postcondition may not hold after the steps", sq.scen.Name, e.Name, sd.Name, want[st], got)
					}
				}
			}
		}
	}
	return ""
}

// アプリのテストのテストケースごとに、経路とトリガーを実行し直した結果が合うかを調べ、合わなければ、シナリオごとに1回警告する。
func (m *Model) checkReplays() {
	for _, sq := range m.seqs {
		sys := m.Systems[sq.from.Path[0]]
		if sys == nil || len(sys.Screens) == 0 || len(sq.from.Path) < 3 {
			continue
		}
		sr := m.stepResultOf(sq)
		if !sr.ok {
			continue
		}
		for _, p := range sq.all {
			if msg := m.replayMismatch(sq, p, sr); msg != "" {
				m.notef(sq.scen, "%s", msg)
				break
			}
		}
	}
}

// ユースケースのトリガーが cancel の文で止める呼び出しのうち、when cancel を書いたものがあるか。
// 止めた呼び出しの when cancel は、トリガーが終わったあとに読む（手順の探索の applyCancels、状態のグラフと同じ）。
// 経路は、止めるトリガーの本体だけを読むので、when cancel の中の表示を持たない。
func (m *Model) cancelsWithWhen(path []string) bool {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 2 {
		return false
	}
	// 先に、トリガーの本体に cancel の文があるかを見る。ほとんどのトリガーには無く、トリガーの一覧をたどらずに済む
	triggers := sys.Triggers
	if len(path) > 2 {
		if scr := sys.Screens[path[len(path)-2]]; scr != nil {
			triggers = scr.Triggers
		}
	}
	on, ok := triggers[path[len(path)-1]].(*syntax.On)
	if !ok || !hasCancel(on.Body) {
		return false
	}
	_, t := m.fromTrigger(path)
	if t == nil || len(t.cancels) == 0 {
		return false
	}
	for _, x := range m.triggerInfos(sys) {
		for _, c := range t.cancels {
			if c.All || m.cancelTo[c] == triggerKey(x.screen, x.name) {
				for _, call := range x.calls {
					if w := cancelWhen(call); w != nil && len(w.Body) > 0 {
						return true
					}
				}
			}
		}
	}
	return false
}

// ユースケースのトリガーが cancel の文で呼び出しを止めるとき、止めた呼び出しの when cancel が見せるものを、期待結果の後ろに足す。
// トリガーを、手順の終わりの状態から実行し直し（止めた呼び出しの when cancel も読む。応答は待たない）、
// 経路の期待結果に無い文を、出た順に足す。実行し直せなければ、そのまま返す。
func (m *Model) cancelExpect(sq sequence, p keptPath, sr stepResult, expect []string) []string {
	path := sq.from.Path
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 || !sr.ok || len(sys.Screens) == 0 || !m.inScope(sys.Name) || !m.cancelsWithWhen(path) {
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
	// トリガーの本体と、止めた呼び出しの when cancel だけを読む。トリガーが始めた呼び出しの応答は待たない
	// （replayTrigger は応答の続きまで読むので、止めたことと関係の無い表示まで足してしまう）
	sp := &stepper{m: m, sys: sys}
	st := sr.end.clone()
	st.lines = nil
	st.lines = st.lines.add(stepLine{Text: "\x00"})
	states := sp.fire(on.Name, on.Body, st, sp.withGivens(scope{sys: sys, screen: scr}, nil))
	if len(states) == 0 {
		return expect
	}
	var shows []string
	for l := states[0].lines; l != nil; l = l.prev {
		if l.n == 1 {
			shows = l.l.Shows
			break
		}
	}
	out := expect
	for _, t := range shows {
		if !contains(out, t) {
			out = append(out[:len(out):len(out)], t)
		}
	}
	return out
}

// 本体に cancel の文があるか。
func hasCancel(items []syntax.Item) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Cancel:
			return true
		case *syntax.When:
			if hasCancel(it.Body) {
				return true
			}
		case *syntax.Call:
			if hasCancel(it.Body) {
				return true
			}
		case *syntax.Tx:
			if hasCancel(it.Body) {
				return true
			}
		}
	}
	return false
}

// 期待結果の中の、経路の検査が兄弟の値を知らなかった範囲（経路の記録の "siblings" の2つの印）。
// 値の中のstateだけを変えるmoveで、入った値にshowが無く、同じ親の値の中のほかのstateの値を、トリガーが読んでいない。
// 印のあいだには、値の分かる兄弟の show がある。
const (
	siblingsMark = "\x00siblings"
	siblingsEnd  = "\x00siblings-end"
)

// 印を消す。印のあいだの文（値の分かる兄弟の show）は残す。
func dropSiblings(expect []string) []string {
	if !contains(expect, siblingsMark) {
		return expect
	}
	out := make([]string, 0, len(expect))
	for _, t := range expect {
		if t != siblingsMark && t != siblingsEnd {
			out = append(out, t)
		}
	}
	return out
}

// 期待結果の中の、兄弟の値の show を書く範囲（siblingsMark から siblingsEnd まで）を、手順の終わりの状態からトリガーを
// 実行し直した結果で書き直す（2026-12-28）。手順の探索は、兄弟のいまの値を持っている。
// 範囲の外の文が、実行し直した結果に同じ順で全部あるときだけ、範囲を、実行し直した結果の、あいだの文に置き換える。
// 合わなければ、印を消すだけにする（値の分かる兄弟の show だけが残る）。
func (m *Model) siblingExpect(sq sequence, p keptPath, sr stepResult, expect []string) []string {
	if !contains(expect, siblingsMark) {
		return expect
	}
	_, shows, _, ok := m.replayTrigger(sq, p, sr)
	if !ok {
		return dropSiblings(expect)
	}
	// 範囲の外の文の並び。最初の並びは、実行し直した結果の先頭に、最後の並びは末尾に、あいだの並びは、その順にあること
	var segs [][]string
	cur := []string{}
	in := false
	for _, t := range expect {
		switch {
		case t == siblingsMark:
			segs, cur, in = append(segs, cur), []string{}, true
		case t == siblingsEnd:
			in = false
		case !in:
			cur = append(cur, t)
		}
	}
	segs = append(segs, cur)
	starts := func(at int, seg []string) bool {
		if at+len(seg) > len(shows) {
			return false
		}
		for i, t := range seg {
			if shows[at+i] != t {
				return false
			}
		}
		return true
	}
	if !starts(0, segs[0]) {
		return dropSiblings(expect)
	}
	last := segs[len(segs)-1]
	end := len(shows) - len(last)
	if end < len(segs[0]) || !starts(end, last) {
		return dropSiblings(expect)
	}
	out := append([]string(nil), segs[0]...)
	at := len(segs[0])
	for _, seg := range segs[1 : len(segs)-1] {
		j := at
		for ; j+len(seg) <= end && !starts(j, seg); j++ {
		}
		if j+len(seg) > end {
			return dropSiblings(expect)
		}
		out = appendNew(out, shows[at:j])
		out = append(out, seg...)
		at = j + len(seg)
	}
	out = appendNew(out, shows[at:end])
	return append(out, last...)
}

// 文の並びに、まだ無い文だけを足す。
func appendNew(out, add []string) []string {
	for _, t := range add {
		if !contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
