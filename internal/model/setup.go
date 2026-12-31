package model

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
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
	// 関連端（もとの方向。多重度 * を除く）の、始める前に要る指す先。キーは件のキー（「given の名前.関連端の名前」）
	recNeedRef map[string]refNeed
	// 割り当て（setupCombos）: この手順の given の名前から、レコードの番号。組の最初の手順の corr は、最後のシナリオの
	// given ごとの、setup の手順と given の候補（割り当てが2つ以上あれば、全部を集めたもの）
	rec  map[string]string
	corr map[string][]setupRef
	// 組の最初の手順の made: 最後のシナリオの事前条件のデータのキーのうち、setup が準備したもの（割り当てたレコードに書いた値が合う）
	made map[string]bool
	// 組の最初の手順の final: 最後のシナリオの given の名前から、レコードの番号
	final map[string]string
	end   *stepState // テストケースが終わったときの、アプリの状態。画面を動かさないシナリオならnil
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
	bare  int // bareCandidates なら、e2e のブロックの番号に1を足したもの。setupCandidates なら0
	// 求めた Model の節（名前を決める操作と、名前を付けない項目）。事前条件の文と、文が読む項目の番号が節ごとに違う
	section string
}

// 手順の一部として読むsetup。scenario の直下のものと、b番目（1から）の e2e のブロックの中のもの。bが0なら、直下のものだけ。
// 範囲を渡した仕様書では、e2e のブロックの中のものは読まない（performs）。
func (m *Model) setupsPerformed(sq sequence, b int) []*syntax.Prior {
	if sq.bare {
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

// setup の手順の1つ。入れ子の setup（setup で指したシナリオに書いた setup）は、外側の手順の並びに展開する（2026-12-30）。
// 指したシナリオが setup を持てば、bare を立て、そのシナリオのテストケースを、自分の setup を行わない経路から作る。
// 自分の setup は、展開した手順として、この手順の前に並ぶ。block は、指したシナリオの e2e のブロックの番号（1から。0なら無し）
type setupStep struct {
	pr    *syntax.Prior
	bare  bool
	block int
	binds []stepBind
	news  []*syntax.NewRecord
}

// 結ぶ行と、その行が指せる手順（同じシナリオに書いた setup の手順の番号）。
type stepBind struct {
	b   *syntax.Bind
	vis []int
}

func bindsOf(bs []*syntax.Bind, vis []int) []stepBind {
	out := make([]stepBind, 0, len(bs))
	for _, b := range bs {
		out = append(out, stepBind{b, vis})
	}
	return out
}

// 展開の途中の、手順の並びと、いま並べているシナリオの setup の手順の番号。
type stepsAt struct {
	steps []setupStep
	group []int
}

// prs（シナリオ sq に書いた setup）を、入れ子を展開した手順の並びにする。指したシナリオに e2e のブロックが2つ以上あれば、
// ブロックごとに並びが違うので、並びの候補を全部返す。2つ目は、最後のシナリオの結ぶ行が指せる手順。
func (m *Model) expandSteps(prs []*syntax.Prior) []stepsAt {
	alts := []stepsAt{{}}
	for _, pr := range prs {
		var next []stepsAt
		for _, a := range alts {
			for _, x := range m.expandPrior(a.steps, pr, a.group, map[*syntax.Scenario]bool{}) {
				next = append(next, stepsAt{x.steps, append(append([]int(nil), a.group...), x.group[0])})
			}
		}
		alts = next
	}
	return alts
}

// base のあとに、pr の手順（入れ子の setup を展開したもの）を並べる。vis は、pr に書いた結ぶ行が指せる手順。
// 返す stepsAt の group は、pr の手順の番号1つ。
func (m *Model) expandPrior(base []setupStep, pr *syntax.Prior, vis []int, seen map[*syntax.Scenario]bool) []stepsAt {
	leaf := func() []stepsAt {
		steps := append(append([]setupStep(nil), base...), setupStep{pr: pr, binds: bindsOf(pr.Binds, vis), news: pr.News})
		return []stepsAt{{steps, []int{len(base)}}}
	}
	ps := m.priorSeq(pr)
	if ps == nil || seen[ps.scen] {
		return leaf()
	}
	blocks := []int{0}
	if len(ps.scen.E2EBlocks) > 0 && m.scope == nil {
		blocks = nil
		for b := range ps.scen.E2EBlocks {
			blocks = append(blocks, b+1)
		}
	}
	nested := false
	for _, b := range blocks {
		nested = nested || len(m.setupsPerformed(*ps, b)) > 0
	}
	if !nested {
		return leaf()
	}
	seen = maps.Clone(seen)
	seen[ps.scen] = true
	var out []stepsAt
	for _, b := range blocks {
		cur := []stepsAt{{append([]setupStep(nil), base...), nil}}
		for _, ipr := range m.setupsPerformed(*ps, b) {
			var next []stepsAt
			for _, c := range cur {
				for _, x := range m.expandPrior(c.steps, ipr, c.group, seen) {
					next = append(next, stepsAt{x.steps, append(append([]int(nil), c.group...), x.group[0])})
				}
			}
			cur = next
		}
		ibinds, inews := ps.scen.Binds, ps.scen.News
		if b > 0 {
			ibinds = append(append([]*syntax.Bind(nil), ibinds...), ps.scen.E2EBlocks[b-1].Binds...)
			inews = append(append([]*syntax.NewRecord(nil), inews...), ps.scen.E2EBlocks[b-1].News...)
		}
		for _, c := range cur {
			st := setupStep{pr: pr, bare: true, block: b,
				binds: append(bindsOf(pr.Binds, vis), bindsOf(ibinds, c.group)...),
				news:  append(append([]*syntax.NewRecord(nil), pr.News...), inews...)}
			out = append(out, stepsAt{append(c.steps, st), []int{len(c.steps)}})
		}
	}
	return out
}

// 手順のテストケースの候補。入れ子を展開した手順（bare）は、指したシナリオの、自分の setup を行わない経路のテストケース。
func (m *Model) stepCandidates(st setupStep) []setupCase {
	if !st.bare {
		return m.setupCandidates(st.pr)
	}
	return m.bareCandidates(st.pr, st.block)
}

// シナリオのテストケースにする経路を、並べる。E2Eテストでsetupを行うなら、経路ごとに、setupで選べるテストケースの組だけ
// 写しを作る。選べる組が無い経路は、入れない。
// E2Eテストで、e2e のブロックがあれば、ブロックごとに、そのsetupで経路を作り、その条件に合わないものを外して、書いた順に並べる。
// ブロックどうしは「または」。同じsetupの組の同じ経路は、1回だけ（2026-12-24）。
func (m *Model) casePaths(sq sequence) []keptPath {
	if sq.bare {
		// 入れ子の setup を展開した手順: 自分の setup を行わない経路を、e2e のブロックの条件で選ぶ
		if sq.bareBlock == 0 {
			return sq.all
		}
		var out []keptPath
		for _, q := range m.filterE2E(sq, sq.all, sq.scen.E2EBlocks[sq.bareBlock-1]) {
			if len(q.trace) > 0 {
				out = append(out, q)
			}
		}
		return out
	}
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
	for _, alt := range m.expandSteps(prs) {
		links := m.setupLinksOf(sq, alt, b)
		if len(links.errs) > 0 {
			return nil
		}
		for _, p := range sq.all {
			for _, combo := range m.setupCombos(alt.steps, p, links) {
				q := p
				q.setup = combo
				out = append(out, q)
			}
		}
	}
	return out
}

// b番目（1から。0なら直下）の e2e のブロックの、setup の組の結び方。最後のシナリオの結ぶ行と new は、scenario の直下のものと、
// そのブロックのもの。
func (m *Model) setupLinksOf(sq sequence, alt stepsAt, b int) setupLinks {
	binds, news := sq.scen.Binds, sq.scen.News
	if b > 0 && b <= len(sq.scen.E2EBlocks) {
		blk := sq.scen.E2EBlocks[b-1]
		binds = append(append([]*syntax.Bind(nil), binds...), blk.Binds...)
		news = append(append([]*syntax.NewRecord(nil), news...), blk.News...)
	}
	return m.linkSetups(sq, alt.steps, bindsOf(binds, alt.group), news)
}

// 経路pの事前条件のデータと合う、setupのテストケースの組を、全部返す。レコードは links で決まっている。
func (m *Model) setupCombos(steps []setupStep, p keptPath, links setupLinks) [][]setupCase {
	var cands [][]setupCase
	for _, st := range steps {
		c := m.stepCandidates(st)
		if len(c) == 0 {
			return nil
		}
		withPr := make([]setupCase, len(c))
		for i := range c {
			withPr[i] = c[i]
			withPr[i].pr = st.pr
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
			asg, ok := links.recordsOf(k, a.recWritten)
			if !ok || !m.finalFits(p, asg, a.recWritten, a.recRequired, wrote2(a.recWritten, a.tracked, a.written)) {
				return
			}
			for key, set := range p.origin {
				v := p.vars[key]
				if v == nil || v.many || v.prefix == "" || m.recordStates[v.st] || v.ref != nil {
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
			combo := append([]setupCase(nil), chosen...)
			if len(combo) > 0 {
				corr := map[string][]setupRef{}
				// 2つ以上の手順が同じレコードを使ったときは、最後に使った手順の given で書く
				// 2つの given が同じレコードのことがあるので、並びが決まるように、名前の順に回す
				for _, g := range sortedKeys(asg) {
					rid := asg[g]
					for idx := len(chosen) - 1; idx >= 0; idx-- {
						found := false
						for _, sg := range sortedKeys(chosen[idx].rec) {
							if chosen[idx].rec[sg] == rid {
								corr[g] = appendSetupRef(corr[g], setupRef{idx, sg})
								found = true
							}
						}
						if found {
							break
						}
					}
				}
				combo[0].corr, combo[0].made, combo[0].final = corr, m.finalMade(p, asg, a.recWritten), asg
			}
			out = append(out, combo)
			return
		}
		for _, c0 := range cands[k] {
			c0 := c0
			if expandSetups && k > 0 {
				c0 = m.expandSetup(c0, chosen)
			}
			asg, ok := links.recordsOf(k, a.recWritten)
			if !ok {
				continue
			}
			c := renameRecords(c0, asg)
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
			// 関連端: 前の setup が書いた指す先が、この手順の要る指す先に合うか。書いていなければ、始める前のデータで用意する
			if fits && len(c.recNeedRef) > 0 {
				named := map[string]bool{}
				for _, r := range asg {
					named[r] = true
				}
				for key, n := range c.recNeedRef {
					if w, ok := a.recWritten[key]; ok && w.from != nil && !refFits(w.to, n.to, named) {
						fits = false
						break
					}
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

func wrote2(recWritten map[string]recWrite, tracked map[*syntax.State]bool, written map[*syntax.State]int) func(string, *syntax.State) (int, bool) {
	return func(key string, st *syntax.State) (int, bool) {
		if w, ok := recWritten[key]; ok {
			return w.i, true
		}
		if tracked[st] {
			return 0, false
		}
		i, ok := written[st]
		return i, ok
	}
}

// 最後のシナリオの given をレコード asg に結んだとき、経路 p の事前条件のデータが、前の setup が書いた値と要る値に合うか。
func (m *Model) finalFits(p keptPath, asg map[string]string, recWritten map[string]recWrite, recRequired map[string]map[int]bool, wrote func(string, *syntax.State) (int, bool)) bool {
	// 同じレコードにして探索した経路は、割り当てたレコードも同じでなければ通らない（関連端が自分を指す経路など）
	for g, rep := range p.same {
		if a, ok := asg[g]; ok {
			if b, ok := asg[rep]; ok && a != b {
				return false
			}
		}
	}
	for key, set := range p.origin {
		v := p.vars[key]
		if v == nil || v.many || v.prefix == "" || !m.recordStates[v.st] {
			continue
		}
		g := strings.TrimSuffix(v.prefix, ".")
		rk := asg[g] + "." + v.st.Name
		if i, ok := wrote(rk, v.st); ok {
			if !set[i] {
				return false
			}
		} else if req, ok := recRequired[rk]; ok && !overlaps(req, set) {
			return false
		}
	}
	// 関連端: 前の setup が書いた指す先が、最後のシナリオの要る指す先に合うか
	named := map[string]bool{}
	for _, r := range asg {
		named[r] = true
	}
	for key, set := range p.origin {
		v := p.vars[key]
		if !recordRef(v) || len(set) == len(v.st.Values) {
			continue
		}
		w, ok := recWritten[asg[strings.TrimSuffix(v.prefix, ".")]+"."+v.st.Name]
		if !ok || w.from == nil {
			continue
		}
		need := map[string]bool{}
		for i := range set {
			if i >= 0 && i < len(v.st.Values) {
				t := v.st.Values[i].Name
				if r, ok := asg[t]; ok {
					t = r
				}
				need[t] = true
			}
		}
		if !refFits(w.to, need, named) {
			return false
		}
	}
	// 逆方向の条件（any 数える会員.統合元.状態 is 統合済み）: setup がその関連端を書いたなら、条件に合うレコード（最後の
	// シナリオのどの given でもなく、指す先が合い、state も合うもの）が、setup の書いたレコードにあること
	for key, set := range p.origin {
		v := p.vars[key]
		if v == nil || v.ref == nil || v.member != "" || !strings.HasPrefix(v.prefix, "*") {
			continue
		}
		want := map[string]bool{}
		for i := range set {
			if i > 1 && i < len(v.st.Values) {
				if r, ok := asg[v.st.Values[i].Name]; ok {
					want[r] = true
				}
			}
		}
		if len(want) == 0 {
			continue
		}
		wroteRel, found := false, false
		for wk, w := range recWritten {
			if w.from != v.ref.from || !strings.HasSuffix(wk, "."+v.st.Name) {
				continue
			}
			wroteRel = true
			r := wk[:len(wk)-len(v.st.Name)-1]
			if named[r] || !want[w.to] {
				continue
			}
			ok := true
			for sk, sset := range p.origin {
				sv := p.vars[sk]
				if sv == nil || sv.ref != nil || sv.prefix != v.prefix {
					continue
				}
				if sw, has := recWritten[r+"."+sv.st.Name]; has && !sset[sw.i] {
					ok = false
				}
			}
			found = found || ok
		}
		if wroteRel && !found {
			return false
		}
	}
	return true
}

// 最後のシナリオの事前条件のデータのキーのうち、setup が準備したもの（結んだレコードに書いた値が、要る値に合う）。
func (m *Model) finalMade(p keptPath, asg map[string]string, recWritten map[string]recWrite) map[string]bool {
	made := map[string]bool{}
	for key, set := range p.origin {
		v := p.vars[key]
		if v == nil || v.many || v.prefix == "" || strings.HasPrefix(v.prefix, "*") {
			continue
		}
		g := strings.TrimSuffix(v.prefix, ".")
		rk := asg[g] + "." + v.st.Name
		if recordRef(v) {
			if w, ok := recWritten[rk]; ok && w.from != nil {
				// 指す先のレコードの given が2つあれば、どちらかの名前が要る値なら、準備したことになる
				var names []string
				if w.to == syntax.Null {
					names = []string{w.to}
				} else {
					for _, fg := range sortedKeys(asg) {
						if asg[fg] == w.to {
							names = append(names, fg)
						}
					}
					if len(names) == 0 {
						names = []string{otherRecord}
					}
				}
				if slices.ContainsFunc(names, func(name string) bool {
					i := valueIndex(v.st, name)
					return i != absent && set[i]
				}) {
					made[key] = true
				}
			}
			continue
		}
		if !m.recordStates[v.st] {
			continue
		}
		if w, ok := recWritten[rk]; ok && set[w.i] {
			made[key] = true
		}
	}
	return made
}

// setupで指したシナリオの、E2Eテストのテストケースを、全部返す。求めたものは持っておく。
// setupをたどって同じシナリオに戻るときは、空を返す。
func (m *Model) setupCandidates(pr *syntax.Prior) []setupCase {
	ps := m.priorSeq(pr)
	if ps == nil {
		return nil
	}
	return m.candidatesOf(ps, setupKey{scen: ps.scen, scope: scopeKey(m.scope)})
}

// setup で指したシナリオの、自分の setup を行わない経路のテストケース（入れ子の setup を展開した手順の候補）。
// block は、指したシナリオの e2e のブロックの番号（1から。0なら無し）。そのブロックの条件に合う経路だけを使う。
func (m *Model) bareCandidates(pr *syntax.Prior, block int) []setupCase {
	ps := m.priorSeq(pr)
	if ps == nil {
		return nil
	}
	bare := *ps
	bare.bare, bare.bareBlock = true, block
	return m.candidatesOf(&bare, setupKey{scen: ps.scen, scope: scopeKey(m.scope), bare: block + 1})
}

func (m *Model) candidatesOf(ps *sequence, ck setupKey) []setupCase {
	if m.sectionTriggers != nil || m.sectionAlias != nil {
		ck.section = fmt.Sprint(sortedKeys(m.sectionTriggers), sortedIDs(m.sectionAlias))
	}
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
	for i, c := range m.namedCases(ps) {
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

// 指したシナリオのテストケース。事前条件の項目の名前は、そのシナリオの操作の given の説明で決める（節の操作の全部で決めると、
// 同じ名前の given の説明が操作ごとに違うときに、呼び名が1つに決まらず、furumospec の名前になる）。
// 項目の番号は m と同じ（名前を付けない項目を同じにする）。
func (m *Model) namedCases(ps *sequence) []caseOf {
	cases := m.casesOf(*ps)
	if m.vals == nil {
		return cases
	}
	triggers := map[string]bool{}
	for i := range cases {
		for _, tr := range pathTriggers(ps, &cases[i].p) {
			triggers[triggerName(tr)] = true
		}
	}
	om := m.withSection(sortedIDs(m.sectionAlias), triggers, map[string]*Model{})
	if om == m {
		return cases
	}
	return om.casesOf(*ps)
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
		// 関連端の state（解析ごとに作るもの）は、件のキーで比べる（recWrites、recNeedRef）。state ごとの値では比べない
		for _, v := range p.vars {
			if v != nil && v.ref != nil {
				delete(writes, v.st)
				delete(need, v.st)
			}
		}
		recWrites, recNeed, recNeedRef := m.recordWritesNeeds(p)
		end, shows := m.setupEnd(*ps, p, sr)
		return setupCase{recWrites: recWrites, recNeed: recNeed, recNeedRef: recNeedRef, ps: ps, c: caseOf{p: p, conds: c.conds, cells: c.cells, trig: c.trig, pick: c.pick, rowAt: c.rowAt, rowTrace: c.rowTrace, dos: c.dos, renum: c.renum, inputs: c.inputs}, num: i, writes: writes, need: need, end: end, shows: shows, traces: m.stepTraces(*ps, p, sr)}
	}
}

// 展開を持っておく鍵。指したシナリオのテストケースと、前の setup の組。
type expandKey struct {
	scen  *syntax.Scenario
	num   int
	prior string
	scope string
	bare  int
}

// 鍵に入れる、入れ子の setup を展開した手順の印。展開した手順なら、e2e のブロックの番号に1を足したもの。ほかは0。
func bareOf(ps *sequence) int {
	if ps.bare {
		return ps.bareBlock + 1
	}
	return 0
}

// 2つ目からの setup の c を、前の setup の組 chosen が終わった状態から行う。前の setup が同じ system を動かしていて、
// 指したシナリオのテストケースの手順を、その状態から同じアクターの操作の並びのまま行えなければ、その状態からトリガーまでを導き直す。
// 導けなければ、そのまま返す（テスト仕様書は、いまの1行のまま）。
func (m *Model) expandSetup(c setupCase, chosen []setupCase) setupCase {
	prev := setupStart(chosen, c.ps.system)
	if prev == nil || !m.inScope(c.ps.system) {
		return c
	}
	key := expandKey{c.ps.scen, c.num, setupID(chosen), scopeKey(m.scope), bareOf(c.ps)}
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
			out.need, out.recNeed, out.recNeedRef = c.need, c.recNeed, c.recNeedRef
			// 件のキーで書いた値も、起動から行ったときのまま。導き直した経路の setup は前の手順の組で、そのレコードは割り当て済み
			out.recWrites = c.recWrites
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
		part := fmt.Sprintf("%p#%d#%t%d", c.ps.scen, c.num, c.ps.bare, c.ps.bareBlock)
		for _, g := range sortedKeys(c.rec) {
			part += "/" + g + "=" + c.rec[g]
		}
		parts = append(parts, part)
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

// サーバーの entity の state に、件のキーで書いた値。関連端なら、to に指す先（given の名前かレコードの番号。null は syntax.Null）と、
// te に指す先の entity
type recWrite struct {
	st       *syntax.State
	i        int
	to       string
	te, from *syntax.Entity
}

// 関連端の、始める前に要る指す先（given の名前かレコードの番号、syntax.Null、otherRecord）。te は指す先の entity、from は持ち主の entity
type refNeed struct {
	to       map[string]bool
	te, from *syntax.Entity
}

// 件のキーで持つ関連端か（もとの方向で、多重度 * でなく、名前のある given のもの）。
func recordRef(v *fvar) bool {
	return v != nil && v.ref != nil && v.member == "" && v.ref.inverseOf == nil && !v.ref.multi() && v.prefix != "" && !strings.HasPrefix(v.prefix, "*")
}

// 書いた指す先 to が、要る指す先 need に合うか。named は、その手順の given に割り当てたレコード。どの given でもないレコード
// （otherRecord）は、named に無いレコード。割り当てていない名前（レコードの番号でないもの）は、比べられないので合うとする
func refFits(to string, need map[string]bool, named map[string]bool) bool {
	if need[to] {
		return true
	}
	if to != syntax.Null && !strings.HasPrefix(to, "\x07") {
		return true
	}
	return to != syntax.Null && need[otherRecord] && !named[to]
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
func (m *Model) recordWritesNeeds(p keptPath) (map[string]recWrite, map[string]map[int]bool, map[string]refNeed) {
	var writes map[string]recWrite
	put := func(key string, st *syntax.State, i int) {
		if writes == nil {
			writes = map[string]recWrite{}
		}
		writes[key] = recWrite{st: st, i: i}
	}
	// 要る値から外すのは、経路の setup が書いた値だけ（writes と need と同じ。トリガーの経路が書く値は、始める前に要る値に残る）
	ownSetup := map[string]bool{}
	// 経路の setup が使ったレコードのうち、経路の given に決まったもの（候補が1つ）は、その given の名前のキーで持つ
	same := map[string]string{}
	if len(p.setup) > 0 {
		for _, g := range sortedKeys(p.setup[0].corr) {
			if refs := p.setup[0].corr[g]; len(refs) == 1 {
				if rid, ok := p.setup[refs[0].Setup].rec[refs[0].Given]; ok {
					same[rid] = g
				}
			}
		}
	}
	for _, s := range p.setup {
		for key, w := range s.recWrites {
			if i := strings.LastIndex(key, "."); i >= 0 {
				if g, ok := same[key[:i]]; ok {
					key = g + key[i:]
				}
			}
			if g, ok := same[w.to]; ok {
				w.to = g
			}
			if writes == nil {
				writes = map[string]recWrite{}
			}
			writes[key] = w
			ownSetup[key] = true
		}
	}
	for _, ev := range p.trace {
		if ev.kind != "move" || ev.many || ev.key == "" {
			continue
		}
		v := p.vars[ev.key]
		if recordRef(v) {
			if i := valueIndex(v.st, ev.moved); i != absent {
				if writes == nil {
					writes = map[string]recWrite{}
				}
				writes[ev.key] = recWrite{st: v.st, i: i, to: ev.moved, te: v.ref.target, from: v.ref.from}
			}
			continue
		}
		if v == nil || v.many || !m.recordStates[v.st] {
			continue
		}
		if i := valueIndex(v.st, ev.moved); i != absent {
			put(ev.key, v.st, i)
			// 入った値の中の state（move に書いた値か初期値）も、同じレコードに書いた値
			inner := map[*syntax.State]int{}
			writeInits(inner, v.st.Values[i], ev.inits)
			for key, iv := range p.vars {
				if iv != nil && !iv.many && iv.prefix == v.prefix {
					if x, ok := inner[iv.st]; ok {
						put(key, iv.st, x)
					}
				}
			}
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
	var refs map[string]refNeed
	for key, set := range p.origin {
		v := p.vars[key]
		if !recordRef(v) || ownSetup[key] || len(set) == len(v.st.Values) {
			continue
		}
		to := map[string]bool{}
		for i := range set {
			if i >= 0 && i < len(v.st.Values) {
				to[v.st.Values[i].Name] = true
			}
		}
		if refs == nil {
			refs = map[string]refNeed{}
		}
		refs[key] = refNeed{to: to, te: v.ref.target, from: v.ref.from}
	}
	return writes, need, refs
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

// 経路の、サーバーの entity の state を持つ given（名前から entity）。割り当てるもの。
func recordGivens(p keptPath, rs map[*syntax.State]bool, infos map[*syntax.State]stateInfo) map[string]*syntax.Entity {
	out := map[string]*syntax.Entity{}
	// 経路が値の条件でだけ読む given と、state を持たない entity の given も、同じ entity の given として結ぶ
	for g, e := range p.givenEnts {
		if _, rel := p.relKeys[g]; !rel {
			out[g] = e
		}
	}
	for key := range p.origin {
		v := p.vars[key]
		// 逆方向の候補の、どれでもないレコード（「*.」）は、given ではないので割り当てない
		if v == nil || v.many || v.prefix == "" || strings.HasPrefix(v.prefix, "*") || !rs[v.st] {
			continue
		}
		if e := infos[v.st].entity; e != nil {
			out[strings.TrimSuffix(v.prefix, ".")] = e
		}
	}
	// 関連端の持ち主と、指す先の given。逆方向の関連端を読む given（「数える会員」の統合元）も、読むレコードとして割り当てる
	for key, set := range p.origin {
		v := p.vars[key]
		if v != nil && v.ref != nil && v.prefix != "" && !strings.HasPrefix(v.prefix, "*") && v.ref.from != nil {
			out[strings.TrimSuffix(v.prefix, ".")] = v.ref.from
		}
		// 逆方向の候補のレコード（「*.」）の関連端が指す given も、読むレコード
		if v != nil && v.ref != nil && v.member == "" && strings.HasPrefix(v.prefix, "*") && v.ref.target != nil {
			for i := range set {
				if i > 1 && i < len(v.st.Values) {
					out[v.st.Values[i].Name] = v.ref.target
				}
			}
		}
		if !recordRef(v) || len(set) == len(v.st.Values) {
			continue
		}
		out[strings.TrimSuffix(v.prefix, ".")] = v.ref.from
		for i := range set {
			if i > 1 && i < len(v.st.Values) {
				out[v.st.Values[i].Name] = v.ref.target
			}
		}
	}
	return out
}

// setup のテストケースの、件のキーを持つ given（名前から entity）。
func recordGivensOf(c setupCase, rs map[*syntax.State]bool, infos map[*syntax.State]stateInfo) map[string]*syntax.Entity {
	out := map[string]*syntax.Entity{}
	for g, e := range c.c.p.givenEnts {
		if _, rel := c.c.p.relKeys[g]; !rel {
			out[g] = e
		}
	}
	add := func(key string) {
		st := c.recState(key)
		if st == nil {
			return
		}
		if e := infos[st].entity; e != nil {
			out[key[:strings.LastIndex(key, ".")]] = e
		}
	}
	// 関連端は、持ち主と、指す先の given も割り当てる
	addRef := func(key string, to []string, te, from *syntax.Entity) {
		if from != nil {
			out[key[:strings.LastIndex(key, ".")]] = from
		}
		for _, t := range to {
			if te != nil && t != syntax.Null && t != otherRecord {
				out[t] = te
			}
		}
	}
	for key, w := range c.recWrites {
		if w.from != nil {
			addRef(key, []string{w.to}, w.te, w.from)
			continue
		}
		add(key)
	}
	for key := range c.recNeed {
		add(key)
	}
	for key, n := range c.recNeedRef {
		addRef(key, sortedKeys(n.to), n.te, n.from)
	}
	return out
}

// 割り当てで、件のキーを「レコードの番号.state」に付け替えた setupCase。
func renameRecords(c setupCase, asg map[string]string) setupCase {
	ren := func(key string) string {
		g := key[:strings.LastIndex(key, ".")]
		if r, ok := asg[g]; ok {
			return r + key[len(g):]
		}
		return key
	}
	out := c
	out.rec = asg
	if len(c.recWrites) > 0 {
		out.recWrites = make(map[string]recWrite, len(c.recWrites))
		for k, w := range c.recWrites {
			if r, ok := asg[w.to]; ok && w.from != nil {
				w.to = r
			}
			out.recWrites[ren(k)] = w
		}
	}
	if len(c.recNeedRef) > 0 {
		out.recNeedRef = make(map[string]refNeed, len(c.recNeedRef))
		for k, n := range c.recNeedRef {
			to := make(map[string]bool, len(n.to))
			for t := range n.to {
				if r, ok := asg[t]; ok {
					t = r
				}
				to[t] = true
			}
			n.to = to
			out.recNeedRef[ren(k)] = n
		}
	}
	if len(c.recNeed) > 0 {
		out.recNeed = make(map[string]map[int]bool, len(c.recNeed))
		for k, n := range c.recNeed {
			out.recNeed[ren(k)] = n
		}
	}
	return out
}

func appendSetupRef(list []setupRef, r setupRef) []setupRef {
	for _, x := range list {
		if x == r {
			return list
		}
	}
	return append(list, r)
}

// setup の組と最後のシナリオの given を、レコードに結んだもの。setup の手順ごと（最後の要素は最後のシナリオ）の、given から
// レコードの番号。名前が同じなら同じレコード、結ぶ行（given 名前 is setup.名前）を書けばそのレコード、new を書けば新しい
// レコード（2026-12-30）。関係で決まる given（given 先: 会員.統合先）は、ここでは決めない（derived。手順ごとに、前の setup
// が書いた関連端から決める）。furumo は割り当てを選ばない。
type setupLinks struct {
	givens  []map[string]*syntax.Entity // 手順ごとの、レコードを持つ given（テストケースと経路の全部を合わせたもの）
	ids     []map[string]string
	derived []map[string]string // 関係で決まる given から、関連端のキー（「持ち主の given.state」）
	fresh   []map[string]string // 関係で決まる given の、前の setup が関連端を書いていないときのレコード
	errs    []linkErr
	// byName は、名前の規則で前の setup の given と結んだもの（does not produce のエラーの文に、直し方と一緒に書く）
	byName []string
}

type linkErr struct {
	at  syntax.Item
	msg string
}

// setup の手順の並び（steps。入れ子の setup は展開してある）と、最後のシナリオの結ぶ行と new から、setupLinks を作る。
func (m *Model) linkSetups(sq sequence, steps []setupStep, binds []stepBind, news []*syntax.NewRecord) setupLinks {
	infos := m.stateInfos()
	n := len(steps)
	givens := make([]map[string]*syntax.Entity, n+1)
	derived := make([]map[string]string, n+1)
	addDerived := func(k int, rel map[string]string) {
		for g, key := range rel {
			if derived[k] == nil {
				derived[k] = map[string]string{}
			}
			derived[k][g] = key
		}
	}
	for k, st := range steps {
		givens[k] = map[string]*syntax.Entity{}
		for _, c := range m.stepCandidates(st) {
			for g, e := range recordGivensOf(c, m.recordStates, infos) {
				givens[k][g] = e
			}
			addDerived(k, c.c.p.relKeys)
		}
	}
	givens[n] = map[string]*syntax.Entity{}
	for _, p := range sq.all {
		for g, e := range recordGivens(p, m.recordStates, infos) {
			givens[n][g] = e
		}
		addDerived(n, p.relKeys)
	}
	out := setupLinks{givens: givens, ids: make([]map[string]string, n+1), derived: derived, fresh: make([]map[string]string, n+1)}
	count := map[*syntax.Entity]int{}
	newID := func(e *syntax.Entity) string {
		count[e]++
		return "\x07" + e.Name + "#" + strconv.Itoa(count[e])
	}
	errf := func(at syntax.Item, format string, args ...any) {
		out.errs = append(out.errs, linkErr{at, fmt.Sprintf(format, args...)})
	}
	stepName := func(j int) string {
		if steps[j].pr.As != "" {
			return steps[j].pr.As
		}
		return m.priorSeq(steps[j].pr).fullName()
	}
	scenName := func(k int) string {
		if k == n {
			return sq.fullName()
		}
		return m.priorSeq(steps[k].pr).fullName()
	}
	for k := 0; k <= n; k++ {
		out.ids[k] = map[string]string{}
		out.fresh[k] = map[string]string{}
		var bs []stepBind
		var ns []*syntax.NewRecord
		var at syntax.Item
		if k < n {
			bs, ns, at = steps[k].binds, steps[k].news, steps[k].pr
		} else {
			bs, ns = binds, news
			if n > 0 {
				at = steps[n-1].pr
			}
		}
		bound := map[string]stepBind{}
		for _, sb := range bs {
			b := sb.b
			switch {
			case givens[k][b.Given] == nil && derived[k][b.Given] == "":
				errf(b, "scenario %q has no given %q", scenName(k), b.Given)
			case derived[k][b.Given] != "":
				errf(b, "given %q of scenario %q follows %q, so it cannot be bound. bind the given it follows from", b.Given, scenName(k), derived[k][b.Given])
			case bound[b.Given].b != nil:
				errf(b, "given %q is bound twice", b.Given)
			default:
				bound[b.Given] = sb
			}
		}
		isNew := map[string]bool{}
		for _, x := range ns {
			switch {
			case givens[k][x.Given] == nil && derived[k][x.Given] == "":
				errf(x, "scenario %q has no given %q", scenName(k), x.Given)
			case derived[k][x.Given] != "":
				errf(x, "given %q of scenario %q follows %q, so it cannot be new. write new for the given it follows from", x.Given, scenName(k), derived[k][x.Given])
			case bound[x.Given].b != nil:
				errf(x, "given %q has both a binding and new", x.Given)
			default:
				isNew[x.Given] = true
			}
		}
		for _, g := range sortedKeys(givens[k]) {
			if derived[k][g] != "" {
				continue
			}
			e := givens[k][g]
			if sb := bound[g]; sb.b != nil {
				b := sb.b
				j := -1
				if b.Setup == "" {
					if len(sb.vis) == 1 {
						j = sb.vis[0]
					} else {
						errf(b, "there are %d setups before it. write the setup's name: given %s is setup.%s", len(sb.vis), b.Given, b.Target)
						continue
					}
				} else {
					// 結ぶ行が指せるのは、同じシナリオに書いた setup（入れ子の setup は、内側のシナリオの setup）
					for _, i := range sb.vis {
						if steps[i].pr.As == b.Setup {
							j = i
						}
					}
					if j < 0 {
						// 入れ子の setup の名前は、内側のシナリオの中の書き方。外側からは指せない。内側を書き直したときに、外側が壊れないように
						if outer := innerSetupOwner(steps, sb.vis, b.Setup); outer >= 0 {
							bind := "<given>"
							switch {
							case steps[outer].pr.As != "":
								bind = steps[outer].pr.As + ".<given>"
							case len(sb.vis) > 1:
								bind = "setup.<given>, naming the setup with \"setup scenario as setup\""
							}
							errf(b, "setup %q is written in scenario %q, which a setup of this scenario runs, and this scenario cannot name it. bind to a given of that scenario: given %s is %s", b.Setup, m.priorSeq(steps[outer].pr).fullName(), b.Given, bind)
							continue
						}
						errf(b, "no setup named %q is written before it. name a setup with \"setup scenario as %s\"", b.Setup, b.Setup)
						continue
					}
				}
				r, ok := out.ids[j][b.Target]
				switch {
				case !ok:
					errf(b, "setup %q has no given %q", stepName(j), b.Target)
					continue
				case givens[j][b.Target] != e:
					errf(b, "given %q is %q, but given %q of setup %q is %q", g, e.Name, b.Target, stepName(j), givens[j][b.Target].Name)
					continue
				}
				out.ids[k][g] = r
				continue
			}
			// 名前の規則: 前の全部の setup の、名前が同じ given
			var same []int
			sameIDs := map[string]bool{}
			for j := 0; j < k && j < n; j++ {
				if r, ok := out.ids[j][g]; ok {
					same = append(same, j)
					sameIDs[r] = true
				}
			}
			if isNew[g] {
				if len(same) == 0 && !m.sameEntityBefore(givens, derived, k, e) {
					errf(at, "new %s has no effect: no setup before it has a given of %q", g, e.Name)
				}
				out.ids[k][g] = newID(e)
				continue
			}
			switch {
			case len(sameIDs) > 1:
				var alts []string
				for _, j := range same {
					alts = append(alts, fmt.Sprintf("\"given %s is %s.%s\"", g, stepName(j), g))
				}
				errf(at, "given %q of scenario %q matches %d records by name, of setups %s. write %s", g, scenName(k), len(sameIDs), quoteSteps(same, stepName), strings.Join(alts, " or "))
				out.ids[k][g] = newID(e)
			case len(same) > 0:
				out.ids[k][g] = out.ids[same[0]][g]
				if k < n {
					out.byName = append(out.byName, fmt.Sprintf("%q of setup %q is %q of setup %q", g, stepName(k), g, stepName(same[0])))
				} else {
					out.byName = append(out.byName, fmt.Sprintf("%q of scenario %q is %q of setup %q", g, scenName(k), g, stepName(same[0])))
				}
			default:
				if cands := m.sameEntityGivens(givens, derived, k, e, stepName); len(cands) > 0 {
					var alts []string
					for _, c := range cands {
						alts = append(alts, fmt.Sprintf("\"given %s is %s\"", g, c))
					}
					var qs []string
					for _, c := range cands {
						qs = append(qs, fmt.Sprintf("%q", c))
					}
					errf(at, "given %q of scenario %q has the same entity as given %s of the setups before it, and no given before it has the name %q. write %s, or \"new %s\"", g, scenName(k), strings.Join(qs, ", "), g, strings.Join(alts, ", "), g)
				}
				out.ids[k][g] = newID(e)
			}
		}
		// レコードの番号は、名前の順に振る
		for _, g := range sortedKeys(derived[k]) {
			if e := givens[k][g]; e != nil {
				out.fresh[k][g] = newID(e)
			}
		}
	}
	return out
}

// name という名前の setup が、vis の手順（結ぶ行を書いたシナリオの setup）のどれかを展開した手順の中にあれば、その vis の手順の番号。
// 無ければ -1
func innerSetupOwner(steps []setupStep, vis []int, name string) int {
	for i, st := range steps {
		if st.pr.As != name || slices.Contains(vis, i) {
			continue
		}
		for _, j := range vis {
			if j > i {
				return j
			}
		}
	}
	return -1
}

func quoteSteps(js []int, name func(int) string) string {
	var out []string
	for _, j := range js {
		out = append(out, fmt.Sprintf("%q", name(j)))
	}
	return strings.Join(out, " and ")
}

// k番目より前の setup に、entity e の given（関係で決まるものを除く）があるか。
func (m *Model) sameEntityBefore(givens []map[string]*syntax.Entity, derived []map[string]string, k int, e *syntax.Entity) bool {
	for j := 0; j < k && j < len(givens)-1; j++ {
		for g, x := range givens[j] {
			if x == e && derived[j][g] == "" {
				return true
			}
		}
	}
	return false
}

// k番目より前の setup の、entity e の given（関係で決まるものを除く）を、結ぶ行の右に書く形で返す。
func (m *Model) sameEntityGivens(givens []map[string]*syntax.Entity, derived []map[string]string, k int, e *syntax.Entity, stepName func(int) string) []string {
	var out []string
	n := len(givens) - 1
	for j := 0; j < k && j < n; j++ {
		for _, g := range sortedKeys(givens[j]) {
			if givens[j][g] != e || derived[j][g] != "" {
				continue
			}
			if n == 1 {
				out = append(out, g)
			} else {
				out = append(out, stepName(j)+"."+g)
			}
		}
	}
	return out
}

// 手順 k の given の、レコードの番号。関係で決まる given は、前の setup が持ち主のレコードに書いた関連端の指す先（無ければ新しいレコード）。
// 経路ごとに読む given が違っても、同じ名前の given は同じレコードにするので、手順の全部の given を結ぶ。
func (l setupLinks) recordsOf(k int, written map[string]recWrite) (map[string]string, bool) {
	givens := l.givens[k]
	asg := map[string]string{}
	for g := range givens {
		if key := l.derived[k][g]; key != "" {
			continue
		}
		r, ok := l.ids[k][g]
		if !ok {
			return nil, false
		}
		asg[g] = r
	}
	// 持ち主も関係で決まる given（given クーポン: 外す利用.クーポン）があるので、持ち主を先に決める
	var derive func(g string)
	derive = func(g string) {
		key := l.derived[k][g]
		if _, done := asg[g]; done || key == "" {
			return
		}
		i := strings.LastIndex(key, ".")
		derive(key[:i])
		if owner, ok := asg[key[:i]]; ok {
			if w, ok := written[owner+key[i:]]; ok && w.from != nil && w.to != syntax.Null && strings.HasPrefix(w.to, "\x07") {
				asg[g] = w.to
				return
			}
			// 指す先を前の手順が書いていなければ、始める前のデータで、持ち主のレコードの関連端が指すレコード。
			// 同じ持ち主の同じ関連端は、どの手順から読んでも同じレコードにする（前は、手順ごとに新しいレコードにしていた）
			if e := givens[g]; e != nil && strings.HasPrefix(owner, "\x07") {
				asg[g] = "\x07" + e.Name + "#" + owner[1:] + "/" + key[i+1:]
				return
			}
		}
		asg[g] = l.fresh[k][g]
	}
	for _, g := range sortedKeys(givens) {
		derive(g)
	}
	// 同じ手順の、関係で決まらない2つの given が、同じレコードになった（名前の規則か結ぶ行で）。いまは、そのテストケースを組まない
	seen := map[string]bool{}
	for g, r := range asg {
		if l.derived[k][g] != "" {
			continue
		}
		if seen[r] {
			return nil, false
		}
		seen[r] = true
	}
	return asg, true
}

// 画面を持たない system の entity を集める（setup の given の結び方が、state を読まない given も対象にする）。
// 経路の探索は、state を集める前にも行うので、画面を置いた直後に集める。
func (m *Model) collectRecordEntities() {
	m.recordEntities = map[*syntax.Entity]bool{}
	for _, sys := range m.Systems {
		if len(sys.Screens) > 0 {
			continue
		}
		for _, e := range sys.Entities {
			m.recordEntities[e] = true
		}
	}
}
