package model

import (
	"github.com/kr9ly/furumo/internal/syntax"
)

// 戻った画面の読み込み（ユースケースのトリガーのあとの続き）の中の呼び出しの結果を選ぶ（2026-12-27）。
//
// 手順の探索でトリガーを実行し直すとき（replayTrigger）、経路に無い呼び出しで成功の結果が2つ以上あると、前は応答を待つところで止め、
// 期待結果が「読み込み中と表示される」で終わっていた。いまは、テストケースのデータに合う結果を選び、事前条件に書いて、読み込んだあとの
// 表示まで期待結果に書く。成功で戻るときも、on の when fail で戻るときも同じ。経路の検査は変えないので、サーバーのテストには、
// 戻った画面の読み込みを載せない。
//
// 選び方:
//   - 候補は成功の結果。同じ呼び出しの文が、手順かトリガーで前に返した結果を先頭に、あとは書いた順
//   - 呼び先がテスト対象の entry なら、手順の呼び出し、トリガーの中で応答を受けた呼び出し、候補の順に、当てはめ直し（replay）に通し、
//     データの食い違わない最初の候補を選ぶ。E2Eテストのデータは当てはめ直しと同じもの。アプリのテストは、サーバーのデータを持たないので、
//     どの state も、読んだ経路で始める前の値を絞っていく（readAll）
//   - 無ければ、手順の呼び出しを外して試す。手順で読んでから、トリガーまでのあいだに、データが変わったテストケース（ほかの端末、時間）
//   - それでも無ければ、選ばない（いままでどおり、応答を待つところで止める）
//   - 呼び先が外部システム（中身の無い system）なら、データが無いので、候補の先頭

// 続きの中で選んだ結果。
type tailPick struct {
	call *syntax.Call
	when *syntax.When
	ep   *entryPath // テスト対象の entry の呼び出しなら、選んだ経路
	// E2Eテストで、選んだ経路が始める前の値に求めるもの（手順とトリガーの呼び出しが書いていない state だけ）。事前条件のデータを絞る
	need map[*syntax.State]map[int]bool
}

// runOut に渡す、続きの中の呼び出しの結果を選ぶ関数。選んだ結果を picks に足す。
func (m *Model) tailChooser(sq sequence, p keptPath, sr stepResult, picks *[]tailPick) func(w *stepWait, done []stepChoice) *syntax.When {
	var e *e2eCtx
	if m.scope == nil {
		_, e = m.e2eKey(sq, p, sr)
	}
	if e == nil || e.free {
		e = &e2eCtx{m: m, readAll: true}
	}
	var base []stepChoice
	for _, ch := range sr.choices {
		if ch.when != nil {
			base = append(base, ch)
		}
	}
	return func(w *stepWait, done []stepChoice) *syntax.When {
		k := callKey(w.call)
		last := ""
		for _, list := range [][]stepChoice{base, done} {
			for _, ch := range list {
				if callKey(ch.call) == k && ch.when != nil && ch.when.Outcome == "result" {
					last = ch.when.Name
				}
			}
		}
		var cands []*syntax.When
		for _, wn := range w.whens {
			if wn.Outcome == "result" && wn.Name == last {
				cands = append(cands, wn)
			}
		}
		for _, wn := range w.whens {
			if wn.Outcome == "result" && wn.Name != last {
				cands = append(cands, wn)
			}
		}
		if len(cands) == 0 {
			return nil
		}
		if !m.entryCall(w.call) {
			*picks = append(*picks, tailPick{call: w.call, when: cands[0]})
			return cands[0]
		}
		for _, steps := range [][]stepChoice{base, nil} {
			for _, c := range cands {
				list := append(append(append([]stepChoice(nil), steps...), done...), stepChoice{call: w.call, when: c})
				r := m.replay(e, p, list, nil)
				ep := r.picks[len(list)-1]
				if !r.ok || ep == nil {
					continue
				}
				var need map[*syntax.State]map[int]bool
				if !e.readAll {
					for st, set := range ep.origin {
						if _, wrote := r.written[st]; wrote || setupWrites(p, st) {
							continue
						}
						if need == nil {
							need = map[*syntax.State]map[int]bool{}
						}
						need[st] = set
					}
				}
				*picks = append(*picks, tailPick{call: w.call, when: c, ep: ep, need: need})
				return c
			}
		}
		return nil
	}
}

// setup が state を書くか。
func setupWrites(p keptPath, st *syntax.State) bool {
	for _, s := range p.setup {
		if _, ok := s.writes[st]; ok {
			return true
		}
	}
	return false
}

// 選んだ結果の経路が、始める前の値に求めるものを、state ごとに重ねる。
func tailNeeds(picks []tailPick) map[*syntax.State]map[int]bool {
	var out map[*syntax.State]map[int]bool
	for _, tp := range picks {
		for st, set := range tp.need {
			if out == nil {
				out = map[*syntax.State]map[int]bool{}
			}
			if have, ok := out[st]; ok {
				out[st] = intersect(have, set)
			} else {
				out[st] = set
			}
		}
	}
	return out
}

// 続きの中で選んだ結果の、事前条件の文。value は値の層のテスト条件の文で、reads はその文が読む項目。
type tailCond struct {
	about, text string
	value       bool
	reads       []int32
}

// 選んだ結果の、事前条件の文。テスト対象外の呼び出しは、その結果（値の層のテスト条件があれば、それ）。
// テスト対象の entry の呼び出しは、中で呼んだ外部システムの結果のうち、失敗と、成功の結果が2つ以上あるもの（resolve と同じ）。
func (m *Model) tailPreconds(tp tailPick) []tailCond {
	var out []tailCond
	if !m.inScope(tp.call.Target[0]) {
		party, op := m.partyText(tp.call.Target[0]), m.remoteText(tp.call.Target)
		if texts, ok := m.callCondTexts(tp.call.Target[0], tp.call.Target[1], tp.when.Name); ok {
			for _, t := range texts {
				if !t.step {
					out = append(out, tailCond{callAbout(party, op), t.text, true, t.reads})
				}
			}
			return out
		}
		return append(out, tailCond{about: callAbout(party, op), text: callText(party, op, 0, tp.when.Name, tp.when.Outcome == "fail", false)})
	}
	if tp.ep == nil {
		return nil
	}
	for _, x := range firstLayer(tp.ep.trace) {
		if x.ret == nil || m.Systems[x.call.to] == nil || m.hasContent(m.Systems[x.call.to]) {
			continue
		}
		if x.ret.fail || x.call.results > 1 {
			party, op := m.partyText(x.call.to), x.call.label
			out = append(out, tailCond{about: callAbout(party, op), text: callText(party, op, 0, x.ret.label, x.ret.fail, x.ret.applied)})
		}
	}
	return out
}
