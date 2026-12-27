package model

import (
	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテストのテストケース1つについて、導いた手順の中のテスト対象の entry の呼び出しを、手順の順に、サーバーのデータに当てはめ直す。
// 行ごとの事前条件と事後条件、手順が書いた値、手順とトリガーの経路の食い違いを、全部これで決める（2026-12-27）。
//
// 値の読み方:
//   - 前の手順（setup を含む）が書いた state は、書いた値を読む。externalの値（時間で切れる）も読める（at と同じ）
//   - 手順の中のどれかの呼び出しが書きうる state（呼んだ entry の経路の全部が書く state）は、始める前の値を、トリガーの時点の値で
//     絞らない。読んだ経路で絞っていく（ini）。ログインの呼び出しは、ログインの記録を書く前に、どの値でも読む。トリガーの時点の値
//     （ログインしている）で絞ると、ログインしていない記録を読む経路を選べない
//   - それ以外の state は、トリガーの経路の事前条件のデータで絞る（手順の探索と同じ）
//
// 最後に、トリガーが読む state が、手順が書いた値か、絞った始める前の値と重なるかを見る（agree）。重ならなければ、E2Eテストとして実行できない。
//
// 手順の探索（successors の resolve）は、いままでどおり、トリガーの時点の値で絞って結果を選ぶ。ここで選び直すのは、選んだ結果を返す
// entry の経路だけ。
type replayed struct {
	ok    bool // どの呼び出しにも、選んだ結果を返す経路がある。無い呼び出しは飛ばす
	agree bool // トリガーの経路が読む値と、食い違わない
	// 手順の呼び出し（choices の番号）ごとの、選んだ entry の経路と、その時点で読みうる値（経路の事前条件のデータのキーごと。
	// 前の手順が書いた値を読むキーは入れない）
	picks map[int]*entryPath
	reads map[int]map[string]map[int]bool
	// 手順の中の呼び出しが書いた値（setup が書いた値は入れない）
	written map[*syntax.State]int
	ini     map[*syntax.State]map[int]bool
	// 食い違った state と、手順が残した値（-1 なら、手順は書いていないが、始める前の値が重ならない）
	bad     *syntax.State
	badLeft int
}

func (m *Model) replay(e *e2eCtx, p keptPath, choices []stepChoice) replayed {
	out := replayed{ok: true, picks: map[int]*entryPath{}, reads: map[int]map[string]map[int]bool{}, written: map[*syntax.State]int{}, ini: map[*syntax.State]map[int]bool{}}
	srv := map[*syntax.State]int{}
	for _, s := range p.setup {
		for st, i := range s.writes {
			srv[st] = i
		}
	}
	relaxed := map[*syntax.State]bool{}
	for _, ch := range choices {
		if !m.entryCall(ch.call) {
			continue
		}
		for _, ep := range m.entryPaths(ch.call.Target[0], ch.call.Target[1]) {
			for st := range ep.writes {
				relaxed[st] = true
			}
		}
	}
	have := func(st *syntax.State) (map[int]bool, bool) {
		if i, ok := srv[st]; ok {
			set := map[int]bool{i: true}
			for j, v := range st.Values {
				if externalValue(v) {
					set[j] = true
				}
			}
			return set, true
		}
		if relaxed[st] {
			if s, ok := out.ini[st]; ok {
				return s, true
			}
			return allValues(st), true
		}
		s, ok := e.origin[st]
		return s, ok
	}
	// strict: トリガーの時点の値でも絞る（手順の探索と同じ読み方）。合う経路があれば、そちらを選ぶ。手順の探索と同じ経路を選ぶので、
	// いままでの出力を変えない。無いときだけ、書く前の値として読む（やめた呼び出しの結果を選び直すとき）
	have2 := func(st *syntax.State, strict bool) (map[int]bool, bool) {
		h, ok := have(st)
		if _, written := srv[st]; strict && !written {
			if o, has := e.origin[st]; has {
				if !ok {
					return o, true
				}
				return intersect(h, o), true
			}
		}
		return h, ok
	}
	fits := func(ep *entryPath, strict bool) bool {
		for st, need := range ep.origin {
			if h, ok := have2(st, strict); ok && !overlaps(h, need) {
				return false
			}
		}
		return true
	}
	for ci, ch := range choices {
		if !m.entryCall(ch.call) {
			continue
		}
		var best *entryPath
		strict := false
		returns := false
		paths := m.entryPaths(ch.call.Target[0], ch.call.Target[1])
		for _, st := range []bool{true, false} {
			bestExt := false
			for i := range paths {
				ep := &paths[i]
				if ep.name != ch.when.Name {
					continue
				}
				returns = true
				if !fits(ep, st) {
					continue
				}
				// externalの値（時間で切れる）でしか通れない経路は、ほかに無いときだけ選ぶ（pick と同じ）
				ext := e.needsExternal(*ep)
				if best == nil || bestExt && !ext || ext == bestExt && betterTrace(ep.trace, best.trace) {
					best, bestExt = ep, ext
				}
			}
			if best != nil {
				strict = st
				break
			}
		}
		if best == nil {
			if !returns && ch.when.Outcome == "fail" {
				continue // shapeのfail。entryの中からは返らない
			}
			// 選んだ結果を返す経路が、データに合わない。前は（stepWrites）、その呼び出しを飛ばして続けていた。同じに続ける
			out.ok = false
			continue
		}
		reads := map[string]map[int]bool{}
		if best.kept != nil {
			for key, set := range best.kept.origin {
				v := best.kept.vars[key]
				if v == nil || v.many {
					continue
				}
				if _, ok := srv[v.st]; ok {
					continue
				}
				h, ok := have2(v.st, strict)
				if !ok {
					h = allValues(v.st)
				}
				reads[key] = intersect(h, set)
			}
		}
		for st, need := range best.origin {
			if _, ok := srv[st]; ok || !relaxed[st] {
				continue
			}
			h, _ := have2(st, strict)
			out.ini[st] = intersect(h, need)
		}
		for st, i := range best.writes {
			srv[st] = i
			out.written[st] = i
		}
		out.picks[ci], out.reads[ci] = best, reads
	}
	out.agree = true
	for _, st := range sortedStates(e.origin) {
		set := e.origin[st]
		if i, ok := out.written[st]; ok {
			if !set[i] {
				out.agree, out.bad, out.badLeft = false, st, i
				return out
			}
		} else if s, ok := out.ini[st]; ok && !overlaps(s, set) {
			out.agree, out.bad, out.badLeft = false, st, -1
			return out
		}
	}
	return out
}

func intersect(a, b map[int]bool) map[int]bool {
	out := map[int]bool{}
	for x := range a {
		if b[x] {
			out[x] = true
		}
	}
	return out
}

func allValues(st *syntax.State) map[int]bool {
	out := make(map[int]bool, len(st.Values))
	for i := range st.Values {
		out[i] = true
	}
	return out
}
