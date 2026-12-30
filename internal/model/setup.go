package model

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテストで、setupで指したシナリオを、手順の一部として読む。
//
// setupは、指したシナリオを、手順の最初に行う。E2Eテストでは、サーバーもテスト対象なので、指したシナリオが書いたサーバーのデータが、
// このシナリオの事前条件のデータになる。テストケースの経路ごとに、setupで指したシナリオのE2Eテストのテストケースを1つずつ選ぶ。
//   - 選べるのは、書いた値が、このシナリオの経路の事前条件のデータと合うもの。2つ目からのsetupは、前のsetupが書いた値が、
//     その事前条件のデータと合うもの
//   - 選べる組が無い経路は、テストケースにしない。選べる組が複数あれば、組ごとに、テストケースを分ける。furumoは選ばない。
//     指したシナリオが、配送のサービスの結果で分かれるなら、そのあとの取り消しも、事後条件が違う、別のテスト
//   - setupが書いた値は、事前条件に書かない。選んだテストケースの事前条件（要るデータと、テスト対象外のsystemが返す結果）を、
//     setupの行の事前条件に書く。前のsetupが書いたものは除く
//   - 手順は、最後に画面を動かしたsetupのシナリオが終わった状態から、ユースケースのトリガーまで導く。起動したままのアプリを、
//     もう1度起動する手順にしない
//
// 範囲を渡した仕様書（アプリのテスト、サーバーのテスト）でも、scenario の直下のsetupは、同じに読む。指したシナリオの、その範囲の
// テストケースを選び、手順は、それが終わった状態から導く。テスト対象外のsystemの結果は、データから決めない（e2eCtx.free）。
// 指したシナリオがテスト対象外のstateを変えるなら、行わない（performs）。そのときは、作る値を事前条件から外すだけ（madeKeys）。

// setupで行う、指したシナリオのテストケース1つ。
type setupCase struct {
	pr     *syntax.Prior
	ps     *sequence
	c      caseOf
	num    int                            // 指したシナリオのテストケースの中での番号。区別に使う
	writes map[*syntax.State]int          // テストケースが終わったときに、変えてあるstateの値（手順の中で書いたものを含む）
	need   map[*syntax.State]map[int]bool // テストケースが、始める前に要る値。自分の手順の中で書くものは除く
	// サーバーの entity の state（recordStates）について、トリガーの経路が書いた値と、始める前に要る値を、件のキー
	// （「given の名前.state」）で持つ。同じ種類の2件を、writes と need は1つにまとめる。組み合わせの選び方と、
	// 事前条件の文と、setup が作る条件は、こちらで件を区別する。行うシナリオの given と、あとのシナリオの given は、
	// 名前が同じなら同じレコード、違えば別のレコードとして読む。手順の中で書いた値は、件が分からないので writes にだけある
	recWrites map[string]recWrite
	recNeed   map[string]map[int]bool
	end       *stepState // テストケースが終わったときの、アプリの状態。画面を動かさないシナリオならnil
	// テストケースの手順が終わったあとに、見えるもの。テストケースが、応答を待つあいだの操作で終わったときの、その応答の続き
	// （setupEnd）。setupの行の期待結果に書く
	shows  []string
	traces [][]traceEvent // 手順の中で呼んだ entry の経路。e2e の条件（外の結果）を調べるのに使う
	// 2つ目からの setup で、前の setup が終わった状態から、指したシナリオのテストケースを、書いてある手順のまま行えないとき、
	// その状態からトリガーまでを導き直した（expandSetup）。テスト仕様書の setup の1行は、steps の行（最後の行がトリガー）に置き換わる。
	// path は、導き直した経路（setup に前の setup の組を持つ。c.p は、起動から導いたときのまま）。expanded でなければ、どちらも使わない
	expanded bool
	steps    stepResult
	path     keptPath
}

// 2つ目からの setup を、そのまま行えないときに、導いた手順に展開するか。値の層が、展開した行の番号を数えるようになるまで、立てない。
// テストが、展開の結果を確かめるときに立てる
var expandSetups = true

// setup ごとの、テスト仕様書の行の数。展開した setup は、導いた手順の行の数（トリガーの行を含む）。ほかは1。
func setupRows(cs []setupCase) []int {
	out := make([]int, len(cs))
	for i, c := range cs {
		out[i] = 1
		if c.expanded {
			n := 0
			for _, l := range c.steps.lines {
				if !l.Note {
					n++
				}
			}
			out[i] = max(n, 1)
		}
	}
	return out
}

// 展開した setup の、導いた手順の行ごとの経路（derivedStepPaths の形。num は、展開した行の中の番号で、1から）。
// トリガーの経路は、いままでどおり c.p。展開していなければ nil。値の層が、展開した行の番号を数えるのに使う
func (m *Model) setupStepPaths(c setupCase) []stepPath {
	if !c.expanded {
		return nil
	}
	return m.derivedStepPaths(*c.ps, c.path, c.steps)
}

var setupMu sync.Mutex

// setupで指されたシナリオのテストケースを持っておく鍵。テストケースは、テスト対象（範囲）ごとに違う。
type setupKey struct {
	scen  *syntax.Scenario
	scope string
}

// 手順の一部として読むsetup。scenario の直下のものと、b番目（1から）の e2e のブロックの中のもの。bが0なら、直下のものだけ。
// 範囲を渡した仕様書では、e2e のブロックの中のものは読まない（performs）。
func (m *Model) setupsPerformed(sq sequence, b int) []*syntax.Prior {
	var out []*syntax.Prior
	for _, pr := range sq.scen.Priors {
		if pr.Kind == "setup" && (!pr.InE2E || pr.Block == b) && m.performs(sq, pr) {
			out = append(out, pr)
		}
	}
	return out
}

// シナリオのテストケースにする経路を、並べる。E2Eテストでsetupを行うなら、経路ごとに、setupで選べるテストケースの組だけ
// 写しを作る。選べる組が無い経路は、入れない。
// E2Eテストで、e2e のブロックがあれば、ブロックごとに、そのsetupで経路を作り、その条件に合わないものを外して、書いた順に並べる。
// ブロックどうしは「または」。同じsetupの組の同じ経路は、1回だけ（2026-12-24）。
func (m *Model) casePaths(sq sequence) []keptPath {
	if m.scope != nil || len(sq.scen.E2EBlocks) == 0 {
		return m.unfilteredPaths(sq, 0)
	}
	var out []keptPath
	seen := map[string]bool{}
	for b, blk := range sq.scen.E2EBlocks {
		for _, q := range m.filterE2E(sq, m.unfilteredPaths(sq, b+1), blk) {
			if len(q.trace) == 0 {
				continue
			}
			k := fmt.Sprintf("%p\x00%s", &q.trace[0], setupID(q.setup))
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, q)
		}
	}
	return out
}

// casePaths の、e2e の条件で外す前のもの。bは、e2e のブロックの番号（1から。0ならブロックの中のsetupを使わない）。
func (m *Model) unfilteredPaths(sq sequence, b int) []keptPath {
	prs := m.setupsPerformed(sq, b)
	if len(prs) == 0 {
		return sq.all
	}
	var out []keptPath
	for _, p := range sq.all {
		for _, combo := range m.setupCombos(sq, prs, p) {
			q := p
			q.setup = combo
			out = append(out, q)
		}
	}
	return out
}

// 経路pの事前条件のデータと合う、setupのテストケースの組を、全部返す。
func (m *Model) setupCombos(sq sequence, prs []*syntax.Prior, p keptPath) [][]setupCase {
	var cands [][]setupCase
	for _, pr := range prs {
		c := m.setupCandidates(pr)
		if len(c) == 0 {
			return nil
		}
		withPr := make([]setupCase, len(c))
		for i := range c {
			withPr[i] = c[i]
			withPr[i].pr = pr
		}
		cands = append(cands, withPr)
	}
	// required は、まだどのsetupも書いていないstateについて、選んだsetupが始める前に要る値の共通部分。書いていないstateは、
	// 始める前のデータのまま、トリガーの時点まで変わらない。setupが要る値と、トリガーの経路の事前条件のデータが重ならなければ、
	// 1つのデータでは両方を満たせない
	var out [][]setupCase
	// recWritten と recRequired は、サーバーの entity の state（recordStates）を、件のキーで持つ。written と required は、
	// そのほかの state と、手順の中で書いた（件の分からない）サーバーの state
	type acc struct {
		written     map[*syntax.State]int
		required    map[*syntax.State]map[int]bool
		recWritten  map[string]recWrite
		recRequired map[string]map[int]bool
		tracked     map[*syntax.State]bool // recWritten にキーのある state。件で書いたので、written では引かない
	}
	// 件のキー key（state st）の値を、前の setup が書いていれば返す
	wrote := func(a acc, key string, st *syntax.State) (int, bool) {
		if w, ok := a.recWritten[key]; ok {
			return w.i, true
		}
		if a.tracked[st] {
			return 0, false
		}
		i, ok := a.written[st]
		return i, ok
	}
	var walk func(k int, chosen []setupCase, a acc)
	walk = func(k int, chosen []setupCase, a acc) {
		if k == len(cands) {
			for key, set := range p.origin {
				v := p.vars[key]
				if v == nil || v.many || v.prefix == "" {
					continue
				}
				if m.recordStates[v.st] {
					if i, ok := wrote(a, key, v.st); ok {
						if !set[i] {
							return
						}
					} else if req, ok := a.recRequired[key]; ok && !overlaps(req, set) {
						return
					}
					continue
				}
				if i, ok := a.written[v.st]; ok {
					if !set[i] {
						return
					}
				} else if req, ok := a.required[v.st]; ok && !overlaps(req, set) {
					return
				}
			}
			out = append(out, append([]setupCase(nil), chosen...))
			return
		}
		for _, c := range cands[k] {
			if expandSetups && k > 0 {
				c = m.expandSetup(c, chosen)
			}
			// 要る値と、前の setup が書いた値か、ほかの setup が要る値が、重なるか。重なりを、次の要る値にする
			narrow := func(have map[int]bool, need map[int]bool) map[int]bool {
				if have == nil {
					return need
				}
				both := map[int]bool{}
				for i := range need {
					if have[i] {
						both[i] = true
					}
				}
				return both
			}
			fits := true
			next := acc{written: a.written, required: a.required, recWritten: a.recWritten, recRequired: a.recRequired, tracked: a.tracked}
			req, rreq := map[*syntax.State]map[int]bool{}, map[string]map[int]bool{}
			for st, need := range c.need {
				if m.recordStates[st] {
					continue
				}
				if i, ok := a.written[st]; ok {
					if !need[i] {
						fits = false
						break
					}
					continue
				}
				if both := narrow(a.required[st], need); len(both) > 0 {
					req[st] = both
				} else {
					fits = false
					break
				}
			}
			for key, need := range c.recNeed {
				if !fits {
					break
				}
				if i, ok := wrote(a, key, c.recState(key)); ok {
					if !need[i] {
						fits = false
					}
					continue
				}
				if both := narrow(a.recRequired[key], need); len(both) > 0 {
					rreq[key] = both
				} else {
					fits = false
				}
			}
			if !fits {
				continue
			}
			if len(req) > 0 {
				next.required = make(map[*syntax.State]map[int]bool, len(a.required)+len(req))
				for st, set := range a.required {
					next.required[st] = set
				}
				for st, set := range req {
					next.required[st] = set
				}
			}
			if len(rreq) > 0 {
				next.recRequired = make(map[string]map[int]bool, len(a.recRequired)+len(rreq))
				for key, set := range a.recRequired {
					next.recRequired[key] = set
				}
				for key, set := range rreq {
					next.recRequired[key] = set
				}
			}
			next.written = make(map[*syntax.State]int, len(a.written)+len(c.writes))
			for st, i := range a.written {
				next.written[st] = i
			}
			for st, i := range c.writes {
				next.written[st] = i
			}
			if len(c.recWrites) > 0 {
				next.recWritten = make(map[string]recWrite, len(a.recWritten)+len(c.recWrites))
				next.tracked = make(map[*syntax.State]bool, len(a.tracked)+len(c.recWrites))
				for key, w := range a.recWritten {
					next.recWritten[key] = w
				}
				for st := range a.tracked {
					next.tracked[st] = true
				}
				for key, w := range c.recWrites {
					next.recWritten[key] = w
					next.tracked[w.st] = true
				}
			}
			walk(k+1, append(chosen, c), next)
		}
	}
	walk(0, nil, acc{written: map[*syntax.State]int{}})
	return out
}

// setupで指したシナリオの、E2Eテストのテストケースを、全部返す。求めたものは持っておく。
// setupをたどって同じシナリオに戻るときは、空を返す。
func (m *Model) setupCandidates(pr *syntax.Prior) []setupCase {
	ps := m.priorSeq(pr)
	if ps == nil {
		return nil
	}
	ck := setupKey{ps.scen, scopeKey(m.scope)}
	setupMu.Lock()
	if c, ok := m.setupCache[ck]; ok {
		setupMu.Unlock()
		return c
	}
	if m.setupCache == nil {
		m.setupCache = map[setupKey][]setupCase{}
	}
	m.setupCache[ck] = nil // たどっている途中
	setupMu.Unlock()
	var out []setupCase
	for i, c := range m.casesOf(*ps) {
		p, sr, ok := m.casePath(*ps, c.p)
		if !ok {
			continue
		}
		out = append(out, m.setupCaseOf(ps, i, c, p, sr))
	}
	setupMu.Lock()
	m.setupCache[ck] = out
	setupMu.Unlock()
	return out
}

// 指したシナリオのテストケース c（i番目）を、経路 p と手順 sr で行ったときの、setup のテストケース。
func (m *Model) setupCaseOf(ps *sequence, i int, c caseOf, p keptPath, sr stepResult) setupCase {
	{
		writes := map[*syntax.State]int{}
		if m.inScope(ps.system) && sr.ok {
			for st, x := range m.stepWrites(*ps, p, sr) {
				writes[st] = x
			}
		}
		own := map[*syntax.State]bool{}
		for st := range writes {
			own[st] = true
		}
		// 指したシナリオ自身のsetupが書いた値も、終わったときの値に入る。
		for _, s := range p.setup {
			for st, x := range s.writes {
				writes[st] = x
				own[st] = true
			}
		}
		for st, x := range traceWrites(p.trace, p.vars) {
			writes[st] = x
		}
		need := map[*syntax.State]map[int]bool{}
		for st, set := range originByState(p, nil) {
			if !own[st] {
				need[st] = set
			}
		}
		recWrites, recNeed := m.recordWritesNeeds(p)
		end, shows := m.setupEnd(*ps, p, sr)
		return setupCase{recWrites: recWrites, recNeed: recNeed, ps: ps, c: caseOf{p: p, conds: c.conds, cells: c.cells, trig: c.trig, pick: c.pick, rowAt: c.rowAt, rowTrace: c.rowTrace, dos: c.dos, renum: c.renum, inputs: c.inputs}, num: i, writes: writes, need: need, end: end, shows: shows, traces: m.stepTraces(*ps, p, sr)}
	}
}

// 展開を持っておく鍵。指したシナリオのテストケースと、前の setup の組。
type expandKey struct {
	scen  *syntax.Scenario
	num   int
	prior string
	scope string
}

// 2つ目からの setup の c を、前の setup の組 chosen が終わった状態から行う。前の setup が同じ system を動かしていて、
// 指したシナリオのテストケースの手順を、その状態から同じアクターの操作の並びのまま行えなければ、その状態からトリガーまでを導き直す。
// 導けなければ、そのまま返す（テスト仕様書は、いまの1行のまま）。
func (m *Model) expandSetup(c setupCase, chosen []setupCase) setupCase {
	prev := setupStart(chosen, c.ps.system)
	if prev == nil || !m.inScope(c.ps.system) {
		return c
	}
	key := expandKey{c.ps.scen, c.num, setupID(chosen), scopeKey(m.scope)}
	setupMu.Lock()
	if got, ok := m.expandCache[key]; ok {
		setupMu.Unlock()
		return got
	}
	setupMu.Unlock()
	out := c
	q := c.c.p
	q.setup = append([]setupCase(nil), chosen...)
	if _, sr0, ok := m.casePath(*c.ps, c.c.p); ok && sr0.ok && !m.followsFrom(*c.ps, q, sr0) {
		if p2, sr2, ok := m.casePath(*c.ps, q); ok && sr2.ok {
			out = m.setupCaseOf(c.ps, c.num, c.c, p2, sr2)
			out.c = c.c
			out.pr = c.pr
			// 要る値は、起動から行ったときのまま。前の setup が書いた値と合わない組を、いままでどおり外す（setup の組の選び方を変えない）。
			// 導き直した経路で求めると、前の setup が書いた state を、要る値から外してしまい、合わない組まで選ぶ
			out.need, out.recNeed = c.need, c.recNeed
			out.expanded, out.steps, out.path = true, sr2, p2
		} else if c.pr != nil {
			// 導けなければ、いまの1行のまま。check が警告する（checkUnexpandedSetups）
			setupMu.Lock()
			if m.unexpanded == nil {
				m.unexpanded = map[*syntax.Prior]string{}
			}
			if _, has := m.unexpanded[c.pr]; !has {
				m.unexpanded[c.pr] = chosen[len(chosen)-1].pr.Scenario
			}
			setupMu.Unlock()
		}
	}
	setupMu.Lock()
	if m.expandCache == nil {
		m.expandCache = map[expandKey]setupCase{}
	}
	m.expandCache[key] = out
	setupMu.Unlock()
	return out
}

// 起動から導いた手順 sr0 を、q の setup が終わった状態から、同じアクターの操作の並びのまま行えるか（reuseGuided と同じ、操作の並びに沿う探索）。
func (m *Model) followsFrom(ps sequence, q keptPath, sr0 stepResult) bool {
	_, e := m.e2eKey(ps, q, m.stepResultOf(ps))
	if e == nil || e.start == nil {
		return true
	}
	var guide, want []string
	for p := sr0.end.lines; p != nil; p = p.prev {
		if !p.l.Note {
			guide = append(guide, p.l.Text)
		}
	}
	slices.Reverse(guide)
	for _, l := range sr0.lines {
		if !l.Note {
			want = append(want, l.Text)
		}
	}
	g := *e
	g.guide = guide
	got := m.computeStepsWith(ps, &g)
	if !got.ok {
		return false
	}
	var have []string
	for _, l := range got.lines {
		if !l.Note {
			have = append(have, l.Text)
		}
	}
	return slices.Equal(have, want)
}

// setupで行ったテストケースのうち、systemのシナリオで、最後にアプリの状態を動かしたものが終わった状態。どれも動かさなければnil。
// 画面を持たないsystemのシナリオも、entityの値を動かすので、終わった状態がある。ほかのsystemのシナリオの状態からは、始めない。
func setupStart(cs []setupCase, system string) *stepState {
	var out *stepState
	for _, c := range cs {
		if c.end != nil && c.ps.system == system {
			out = c.end
		}
	}
	return out
}

// setupのテストケースの組を区別する文字列。手順を持っておく鍵に入れる。
func setupID(cs []setupCase) string {
	var parts []string
	for _, c := range cs {
		parts = append(parts, fmt.Sprintf("%p#%d", c.ps.scen, c.num))
	}
	return strings.Join(parts, ",")
}

// テストケースが終わったときの、アプリの状態を求める。ユースケースのトリガーをする直前の状態（手順の終わり）から、トリガーを起こし、
// 応答を待つ呼び出しには、経路が受け取った結果を返して、画面が自分で始める処理が止まるまで進める。
// 経路に無い呼び出し（着いたあとの読み込み）は、失敗の無い結果を受け取る。
//
// 2つ目の戻り値は、テストケースが応答を待つあいだの操作で終わったときに、その応答が届いてから見えるもの（結果の表示、画面の遷移）。
// テストケースの手順には無いので、setupの行の期待結果に書く。setupを使わないテストケースで、応答の結果を、直前の操作の行の
// 期待結果に書くのと揃える。応答を待つ行は足さない。
func (m *Model) setupEnd(ps sequence, p keptPath, sr stepResult) (*stepState, []string) {
	path := ps.from.Path
	sys := m.Systems[path[0]]
	if sys == nil || !sr.ok {
		return nil, nil
	}
	sp := &stepper{m: m, sys: sys}
	st := sr.end.clone()
	st.exited = false
	pending := st.wait // ユースケースのトリガーの前から待っている応答。その続きから、見えるものを集める
	mark := -1         // 集める行の番号。集めていなければ-1
	var states []stepState
	switch {
	case len(path) == 2:
		on, ok := sys.Triggers[path[1]].(*syntax.On)
		if !ok {
			return nil, nil
		}
		sp.relaunch(on, &st) // 画面があるときの起動の操作は、先に終了したものとして読む
		states = sp.fire(on.Name, on.Body, st, scope{sys: sys})
	default:
		scr := sys.Screens[path[len(path)-2]]
		if scr == nil {
			return nil, nil
		}
		sc := sp.withGivens(scope{sys: sys, screen: scr}, nil)
		switch t := scr.Triggers[path[len(path)-1]].(type) {
		case *syntax.On:
			states = sp.fire(t.Name, t.Body, st, sc)
		case *syntax.Do:
			states = sp.fire(t.Name, t.Body, st, sc)
		default:
			return nil, nil
		}
	}
	if len(states) == 0 {
		return nil, nil
	}
	cur := sp.runOut(states[0], receivedResults(p.trace, sys.Name), false, func(w *stepWait, s *stepState) {
		if pending != nil && w == pending && mark < 0 {
			// 見えるものは、最後の操作の行に付く（show）。集めるための、文の無い行を足して、そこに付ける
			s.lines = s.lines.add(stepLine{})
			mark = s.lines.len()
		}
	}, nil)
	if cur.wait != nil {
		return nil, nil
	}
	var shows []string
	for l := cur.lines; mark > 0 && l != nil; l = l.prev {
		if l.n == mark {
			shows = l.l.Shows
			break
		}
	}
	out := cur.clone()
	out.lines, out.choices, out.passed = nil, nil, nil
	out.acts, out.fails, out.races = 0, 0, 0
	return &out, shows
}

// 2つの値の集合に、共通の値があるか。
func overlaps(a, b map[int]bool) bool {
	for i := range a {
		if b[i] {
			return true
		}
	}
	return false
}

// 2つ目からの setup のうち、前の setup が終わった状態から、指したシナリオのトリガーまでの手順を導けなかったもの。テスト仕様書は、
// いまの1行（指したシナリオの名前）のまま。実施する人は、その行を、どこから始めればよいかが分からない。
func (m *Model) checkUnexpandedSetups() {
	for _, pr := range sortedPriors(m.unexpanded) {
		// setup を書いた scenario の e2e のアノテーションも添える。e2e のブロックの中の setup なら、そのブロックのもの
		var sc *syntax.Scenario
		for i := range m.seqs {
			if slices.Contains(m.seqs[i].scen.Priors, pr) {
				sc = m.seqs[i].scen
				break
			}
		}
		block := 0
		if pr.InE2E {
			block = pr.Block
		}
		m.notefE2E(pr, sc, block, "the steps for setup %q could not be derived from the state that setup %q leaves the app in. the e2e test spec shows this setup as one row with the scenario name, and does not say where to start it", pr.Scenario, m.unexpanded[pr])
	}
}

// 書いた場所の順に並べる。
func sortedPriors(set map[*syntax.Prior]string) []*syntax.Prior {
	out := make([]*syntax.Prior, 0, len(set))
	for pr := range set {
		out = append(out, pr)
	}
	sort.Slice(out, func(i, j int) bool {
		fi, li := out[i].Pos()
		fj, lj := out[j].Pos()
		if fi != fj {
			return fi < fj
		}
		return li < lj
	})
	return out
}

// サーバーの entity の state に、件のキーで書いた値。
type recWrite struct {
	st *syntax.State
	i  int
}

// 件のキーの state。要る値のキーは、書いた値か、経路の変数から引く。
func (c setupCase) recState(key string) *syntax.State {
	if w, ok := c.recWrites[key]; ok {
		return w.st
	}
	if v := c.c.p.vars[key]; v != nil {
		return v.st
	}
	return nil
}

// 経路が書いた値と、始める前に要る値のうち、サーバーの entity の state（recordStates）のものを、件のキーで返す。
// 書いた値は、トリガーの経路と、経路の setup が書いたもの。要る値は、経路の事前条件のデータから、経路の setup が書いたものを除いたもの
func (m *Model) recordWritesNeeds(p keptPath) (map[string]recWrite, map[string]map[int]bool) {
	var writes map[string]recWrite
	put := func(key string, st *syntax.State, i int) {
		if writes == nil {
			writes = map[string]recWrite{}
		}
		writes[key] = recWrite{st, i}
	}
	// 要る値から外すのは、経路の setup が書いた値だけ（writes と need と同じ。トリガーの経路が書く値は、始める前に要る値に残る）
	ownSetup := map[string]bool{}
	for _, s := range p.setup {
		for key, w := range s.recWrites {
			put(key, w.st, w.i)
			ownSetup[key] = true
		}
	}
	for _, ev := range p.trace {
		if ev.kind != "move" || ev.many || ev.key == "" {
			continue
		}
		v := p.vars[ev.key]
		if v == nil || v.many || !m.recordStates[v.st] {
			continue
		}
		if i := valueIndex(v.st, ev.moved); i != absent {
			put(ev.key, v.st, i)
		}
	}
	var need map[string]map[int]bool
	for key, set := range p.origin {
		v := p.vars[key]
		if v == nil || v.many || v.prefix == "" || !m.recordStates[v.st] {
			continue
		}
		if ownSetup[key] {
			continue
		}
		if need == nil {
			need = map[string]map[int]bool{}
		}
		need[key] = set
	}
	return writes, need
}

// 画面を持たない system の entity の state を集める（値の中の state を含む）。
func (m *Model) collectRecordStates() {
	m.recordStates = map[*syntax.State]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				m.recordStates[it] = true
				for _, v := range it.Values {
					walk(v.Items)
				}
			}
		}
	}
	for _, sys := range m.Systems {
		if len(sys.Screens) > 0 {
			continue
		}
		for _, e := range sys.Entities {
			walk(e.Items)
		}
	}
}
