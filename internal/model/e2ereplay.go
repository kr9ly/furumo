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
//   - readAll なら（アプリのテストで、戻った画面の読み込みの結果を選ぶとき。tailpick.go）、どの state も、書きうる state と同じに読む。
//     サーバーのデータを持たないので、読んだ経路で始める前の値を絞っていく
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

func (m *Model) replay(e *e2eCtx, p keptPath, choices []stepChoice, pick []string) replayed {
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
		if relaxed[st] || e.readAll {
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
	k := 0 // 待つのをやめた呼び出しの番号（pick の添字）
	for ci, ch := range choices {
		// 呼び出しの前に fresh で付け替えたレコードは、まだ何もしていない。手順の前に用意したデータの値では読まない（2026-12-28）
		for _, st := range ch.fresh {
			srv[st], out.written[st] = 0, 0
		}
		if !m.entryCall(ch.call) {
			continue
		}
		// 選べる結果。受け取った呼び出しは、受け取った結果。待つのをやめた呼び出しは、pick の結果か、無ければ成功の結果から書いた順
		var names []string
		if ch.when != nil {
			names = []string{ch.when.Name}
		} else {
			want := ""
			if k < len(pick) {
				want = pick[k]
			}
			k++
			for _, wn := range ch.others {
				if want == "" || wn.Name == want {
					names = append(names, wn.Name)
				}
			}
		}
		var best *entryPath
		strict := false
		returns := false
		paths := m.entryPaths(ch.call.Target[0], ch.call.Target[1])
		for _, name := range names {
			for _, st := range []bool{true, false} {
				best = m.replayPick(e, paths, name, st, fits, &returns)
				if best != nil {
					strict = st
					break
				}
			}
			if best != nil {
				break
			}
		}
		if best == nil {
			if !returns && ch.when != nil && ch.when.Outcome == "fail" {
				continue // shapeのfail。entryの中からは返らない
			}
			// 選んだ結果を返す経路が、データに合わない。前は（stepWrites）、その呼び出しを飛ばして続けていた。同じに続ける。
			// 待つのをやめた呼び出しで、どの結果も合わなければ、その結果の組み合わせのテストケースは作れない
			out.ok = false
			if ch.when == nil {
				out.agree = false
				return out
			}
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
				// 行の事前条件の文に使う。手順の中で書きうる state は、トリガーの時点の値で絞らない（経路を選ぶときだけ絞る）。
				// 絞ると、ログインする行に「ログインしている」と出る
				h, ok := have(v.st)
				if !ok {
					h = allValues(v.st)
				}
				reads[key] = intersect(h, set)
			}
		}
		for st, need := range best.origin {
			if _, ok := srv[st]; ok || !relaxed[st] && !e.readAll {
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

// E2Eテストの、導いた手順の行ごとの事前条件と事後条件（2026-12-27）。行は、呼び出しをした操作の行。
//   - 事後条件: その行の操作が呼んだテスト対象の entry が変えた state の、終わったときの値。外への呼び出しは書かない。データを変えうる
//     entry（どれかの経路で state を変える）を呼んだのに何も変えなければ「変わらない」。読み込むだけの entry の行と、呼ばない行は空
//   - 事前条件: その entry が読んだ値のうち、前の手順が書いていないもの。どの値でもよいもの、externalの値（時間で切れる）、
//     前の行の事前条件にある state は書かない
//
// 事前条件は pre に足す。返すのは、手順の行の数（n）だけの事後条件のセル。手順の行が無ければ nil。base は、導いた手順の最初の行の番号（0から）。
func (m *Model) stepRowFacts(sq sequence, p keptPath, sr stepResult, r replayed, base, n int, pre *[]preCond) []string {
	if len(r.picks) == 0 {
		return nil
	}
	posts := make([][]string, n)
	called := make([]bool, n)
	// state ごとに、事前条件に書いたいちばん前の行。行の決まっていない事前条件（トリガーの行）は数えない
	first := map[*syntax.State]int{}
	for _, c := range *pre {
		if cv := p.vars[c.about]; cv != nil && c.row >= 0 {
			if r, ok := first[cv.st]; !ok || c.row < r {
				first[cv.st] = c.row
			}
		}
	}
	for ci, ch := range m.replayChoices(p, sr) {
		ep := r.picks[ci]
		i := base + ch.issued - 1
		if ep == nil || i < base || i >= n {
			continue
		}
		// 「変わらない」と書くのは、データを変えうる処理（どれかの経路で state を変える entry）を呼んだ行だけ。読み込むだけの処理の行は空
		called[i] = called[i] || m.callWrites(ch.call)
		// 事前条件
		reads := r.reads[ci]
		for _, key := range sortedKeys(reads) {
			v := ep.kept.vars[key]
			if v == nil || v.many || v.prefix == "" {
				continue
			}
			set := map[int]bool{}
			for x := range reads[key] {
				if !externalValue(v.st.Values[x]) {
					set[x] = true
				}
			}
			all := 0
			for _, val := range v.st.Values {
				if !externalValue(val) {
					all++
				}
			}
			if len(set) == 0 || len(set) == all {
				continue
			}
			if r, ok := first[v.st]; ok && r <= i {
				continue
			}
			if text, ok := originText(key, v, set); ok && text != "" {
				*pre = append(*pre, preCond{key, text, i, true, false, nil, v, false, nil, ""})
				first[v.st] = i
			}
		}
		// 待つのをやめた呼び出しは、手順の行に結果の行が無い。中で呼んだ外部システムの結果（準備するもの）を、呼び出しをした行に書く。
		// 書くのは、受け取った呼び出しの結果の行（resolve）と同じく、失敗と、成功の結果が2つ以上ある呼び出し
		if ch.when == nil {
			for _, x := range firstLayer(ep.trace) {
				if x.ret == nil || m.Systems[x.call.to] == nil || m.hasContent(m.Systems[x.call.to]) {
					continue
				}
				if x.ret.fail || x.call.results > 1 {
					party, op := m.partyText(x.call.to), x.call.label
					*pre = append(*pre, preCond{callAbout(party, op), callText(party, op, 0, x.ret.label, x.ret.fail, x.ret.applied), i, true, false, nil, nil, false, nil, ""})
				}
			}
		}
		// 事後条件。1件のstateを続けて変えたときは、終わったときの値だけ（トリガーの事後条件と同じ）
		last := map[string]int{}
		for _, ev := range ep.trace {
			if ev.kind != "move" || ev.label == "" {
				continue
			}
			if j, ok := last[ev.key]; ok && !ev.many {
				posts[i][j] = ev.label
				continue
			}
			if !contains(posts[i], ev.label) {
				last[ev.key] = len(posts[i])
				posts[i] = append(posts[i], ev.label)
			}
		}
	}
	out := make([]string, n)
	any := false
	for i := range out {
		if called[i] {
			any = true
			if len(posts[i]) == 0 {
				out[i] = unchangedText
			} else {
				out[i] = bullets(posts[i])
			}
		}
	}
	if !any {
		return nil
	}
	return out
}

// テスト対象の entry の経路のどれかが、state を変えるか。
func (m *Model) callWrites(c *syntax.Call) bool {
	for _, ep := range m.entryPaths(c.Target[0], c.Target[1]) {
		if len(ep.writes) > 0 {
			return true
		}
	}
	return false
}

// entry の経路のうち、結果 name を返し、データに合うものを1つ選ぶ。externalの値（時間で切れる）でしか通れない経路は、ほかに無いときだけ
// 選ぶ（pick と同じ）。同じなら betterTrace。returns は、その結果を返す経路が1本でもあれば真にする。
func (m *Model) replayPick(e *e2eCtx, paths []entryPath, name string, strict bool, fits func(*entryPath, bool) bool, returns *bool) *entryPath {
	var best *entryPath
	bestExt := false
	for i := range paths {
		ep := &paths[i]
		if ep.name != name {
			continue
		}
		*returns = true
		if !fits(ep, strict) {
			continue
		}
		ext := e.needsExternal(*ep)
		if best == nil || bestExt && !ext || ext == bestExt && betterTrace(ep.trace, best.trace) {
			best, bestExt = ep, ext
		}
	}
	return best
}

// 当てはめ直す呼び出しの並び。手順の探索が記録した呼び出しに、手順の終わりで応答を待っている、テスト対象の entry の呼び出しを足す。
// ユースケースのトリガーは、その応答を待つあいだの操作（やめる、など）。トリガーの経路は、その応答を読まないが、呼び出し先は、
// 処理を最後まで行う。どの結果で終えたかは、待つのをやめた呼び出しと同じに、結果の組み合わせで決める。
func (m *Model) replayChoices(p keptPath, sr stepResult) []stepChoice {
	w := sr.end.wait
	if w == nil || !m.entryCall(w.call) || !m.callWrites(w.call) {
		return sr.choices
	}
	return append(sr.choices[:len(sr.choices):len(sr.choices)], stepChoice{call: w.call, issued: w.row, row: sr.end.acts, others: cancelOthers(w.whens)})
}

// E2Eテストのテストケース1つの、待つのをやめた呼び出しの結果の組み合わせのうち、ユースケースのトリガーの経路と食い違わないもの（2026-12-27）。
// 組み合わせごとに、テストケースを1つ作る（手順の行は同じで、事前条件と事後条件が違う）。待つのをやめた呼び出しが無いか、範囲を渡した
// 仕様書なら、nil の1つ（いままでどおり1つのテストケース）。合う組み合わせが無ければ、nil の1つ（テストケースを作るときに、食い違いとして載せない）。
// 組み合わせの数に上限は置かない（2026-12-27。題材では、1つのテストケースに待つのをやめた呼び出しは1つまで）。
func (m *Model) cancelVariants(sq sequence, p keptPath) [][]string {
	one := [][]string{nil}
	if m.scope != nil {
		return one
	}
	p2, sr, ok := m.casePath(sq, p)
	if !ok || !sr.ok {
		return one
	}
	_, e := m.e2eKey(sq, p2, sr)
	if e == nil || e.free {
		return one
	}
	choices := m.replayChoices(p2, sr)
	var opts [][]string
	for _, ch := range choices {
		if ch.when != nil || !m.entryCall(ch.call) {
			continue
		}
		var names []string
		for _, wn := range ch.others {
			names = append(names, wn.Name)
		}
		opts = append(opts, names)
	}
	if len(opts) == 0 {
		return one
	}
	combos := [][]string{nil}
	for _, names := range opts {
		var next [][]string
		for _, c := range combos {
			for _, n := range names {
				next = append(next, append(append([]string(nil), c...), n))
			}
		}
		combos = next
	}
	var out [][]string
	for _, c := range combos {
		if r := m.replay(e, p2, choices, c); r.agree {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return one
	}
	return out
}
