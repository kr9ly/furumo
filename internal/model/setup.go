package model

import (
	"fmt"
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
// アプリのテストとサーバーのテストの仕様書では、いままでどおり（performs、madeKeys）。

// setupで行う、指したシナリオのテストケース1つ。
type setupCase struct {
	pr     *syntax.Prior
	ps     *sequence
	c      caseOf
	num    int                            // 指したシナリオのテストケースの中での番号。区別に使う
	writes map[*syntax.State]int          // テストケースが終わったときに、変えてあるstateの値（手順の中で書いたものを含む）
	need   map[*syntax.State]map[int]bool // テストケースが、始める前に要る値。自分の手順の中で書くものは除く
	end    *stepState                     // テストケースが終わったときの、アプリの状態。画面を動かさないシナリオならnil
	// テストケースの手順が終わったあとに、見えるもの。テストケースが、応答を待つあいだの操作で終わったときの、その応答の続き
	// （setupEnd）。setupの行の期待結果に書く
	shows  []string
	traces [][]traceEvent // 手順の中で呼んだ entry の経路。e2e の条件（外の結果）を調べるのに使う
}

var setupMu sync.Mutex

// E2Eテストで、手順の一部として読むsetup。scenario の直下のものと、b番目（1から）の e2e のブロックの中のもの。
// bが0なら、直下のものだけ。
func (m *Model) setupsPerformed(sq sequence, b int) []*syntax.Prior {
	if m.scope != nil {
		return nil
	}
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
	var walk func(k int, chosen []setupCase, written map[*syntax.State]int, required map[*syntax.State]map[int]bool)
	walk = func(k int, chosen []setupCase, written map[*syntax.State]int, required map[*syntax.State]map[int]bool) {
		if k == len(cands) {
			for key, set := range p.origin {
				v := p.vars[key]
				if v == nil || v.many || v.prefix == "" {
					continue
				}
				if i, ok := written[v.st]; ok {
					if !set[i] {
						return
					}
				} else if req, ok := required[v.st]; ok && !overlaps(req, set) {
					return
				}
			}
			out = append(out, append([]setupCase(nil), chosen...))
			return
		}
		for _, c := range cands[k] {
			fits := true
			nextReq, copied := required, false
			for st, need := range c.need {
				if i, ok := written[st]; ok {
					if !need[i] {
						fits = false
						break
					}
					continue
				}
				both := need
				if req, ok := nextReq[st]; ok {
					both = map[int]bool{}
					for i := range need {
						if req[i] {
							both[i] = true
						}
					}
				}
				if len(both) == 0 {
					fits = false
					break
				}
				if !copied {
					copied = true
					nextReq = make(map[*syntax.State]map[int]bool, len(required)+len(c.need))
					for st, set := range required {
						nextReq[st] = set
					}
				}
				nextReq[st] = both
			}
			if !fits {
				continue
			}
			next := make(map[*syntax.State]int, len(written)+len(c.writes))
			for st, i := range written {
				next[st] = i
			}
			for st, i := range c.writes {
				next[st] = i
			}
			walk(k+1, append(chosen, c), next, nextReq)
		}
	}
	walk(0, nil, map[*syntax.State]int{}, nil)
	return out
}

// setupで指したシナリオの、E2Eテストのテストケースを、全部返す。求めたものは持っておく。
// setupをたどって同じシナリオに戻るときは、空を返す。
func (m *Model) setupCandidates(pr *syntax.Prior) []setupCase {
	ps := m.priorSeq(pr)
	if ps == nil {
		return nil
	}
	setupMu.Lock()
	if c, ok := m.setupCache[ps.scen]; ok {
		setupMu.Unlock()
		return c
	}
	if m.setupCache == nil {
		m.setupCache = map[*syntax.Scenario][]setupCase{}
	}
	m.setupCache[ps.scen] = nil // たどっている途中
	setupMu.Unlock()
	var out []setupCase
	for i, c := range m.casesOf(*ps) {
		p, sr, ok := m.casePath(*ps, c.p)
		if !ok {
			continue
		}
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
		end, shows := m.setupEnd(*ps, p, sr)
		out = append(out, setupCase{ps: ps, c: caseOf{p, c.conds, c.cells, c.trig}, num: i, writes: writes, need: need, end: end, shows: shows, traces: m.stepTraces(*ps, p, sr)})
	}
	setupMu.Lock()
	m.setupCache[ps.scen] = out
	setupMu.Unlock()
	return out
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
	// 経路が受け取った結果。呼び出しの文ごとに、受け取った順。
	got := map[string][]string{}
	for _, x := range firstLayer(p.trace) {
		if x.call.from == sys.Name && x.ret != nil {
			k := posKey("call", x.call.file, x.call.line)
			got[k] = append(got[k], x.ret.label)
		}
	}
	if len(states) == 0 {
		return nil, nil
	}
	cur := states[0]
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
			if pending != nil && w == pending && mark < 0 {
				// 見えるものは、最後の操作の行に付く（show）。集めるための、文の無い行を足して、そこに付ける
				s.lines = s.lines.add(stepLine{})
				mark = s.lines.len()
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
