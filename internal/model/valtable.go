package model

import (
	"fmt"
	"runtime"
	"slices"
	"sort"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の表の行を、テスト仕様書の節（ユースケースのトリガー）ごとに導く。見る範囲（SetScope）は、テスト仕様書と同じ。
//
// 経路を読む処理と、テストケースの番号を振る処理は、並行でない。テストデータの行を導く処理は、(節, まとまり) ごとに並行に動き、
// 結果を配列で返す（Modelに書かない）。まとまりは、使う項目（トップレベルの項目）でつながったブロックを合わせたもの（vl.groups）。
// つながったブロックの分岐は、テストケースごとに1つの値の組で解く。

// テストケース1つ。番号は、テスト仕様書の番号と同じ振り方。
type vTestCase struct {
	scen *syntax.Scenario
	num  string
	// テスト設計仕様書が使う: 成功で終わるか、最初の経路の分岐の並び、ユースケースのトリガーの手順の期待結果の文、
	// 事前条件と、ユースケースのトリガーの手順の番号（0から。前に、起動からの手順がある）
	succ   bool
	hits   []pathHit
	expect string
	post   string // ユースケースのトリガーの手順の事後条件の文
	conds  []preCond
	trig   int
	nums   stepNums // 手順の番号の読み替え（入力欄に値を入れる行を差し込んだテストケース）
	// 見る範囲があり、値を入れる手順があるテストケースの、最初の経路の範囲で外さない分岐と、入力欄の値を読む呼び出しの結果の文
	// （valinputdata.go）
	inputHits   []pathHit
	inputResult string
	// 外からの呼び出しごとに行を分けたテストケースの、分岐点ごとの、その分岐を含む行の番号（hitRows）と、テストケースの欄。
	// 分岐点の期待結果と事後条件は、その行のもの（expectOf、postOf）
	rowOf map[int32]int
	cells []string
	// テストケースを作った経路。レコードが存在するかを読む（valexist.go）
	sq   *sequence
	path keptPath
	// E2Eのテストデータで、値に入れていない前の手順の文（表の下に書く）
	notes []string
}

// 節1つのテストデータの行。
type vSectionRows struct {
	from *syntax.From
	// この節の値を読む Model。節の操作で、given の名前を付けた項目が名前を付けない項目と同じ値になるなら、置き換えて作り直したもの
	// （withSection）。節の行と、行を読む表は、これの値の層を使う
	m      *Model
	cases  []vTestCase
	blocks []vRowsOut // まとまり（vl.groups）ごと。行の tcase は cases の番号
	// 見る範囲があるとき、値を入れる手順のあるテストケースの、範囲で分岐を外さずに導いた行（入力欄に入れる値を選ぶのに使う）。
	// まとまりごと。値を入れる手順が無ければ nil
	inputBlocks []vRowsOut
}

// 節ごとのテストデータの行。g が nil なら、全部の usecase。
func (m *Model) valueRows(g *Group) []vSectionRows {
	vl := m.vals
	if vl == nil || len(vl.blocks) == 0 {
		return nil
	}
	if m.scope == nil {
		if !m.anyE2E() {
			return nil
		}
		var listed []sequence
		for _, sq := range m.seqs {
			if m.listed(sq.scen) && (g == nil || m.groupOf[sq.usecase] == g) {
				listed = append(listed, sq)
			}
		}
		m.deriveE2ESteps(listed)
	}
	var froms []*syntax.From
	byFrom := map[*syntax.From][]sequence{}
	for _, sq := range m.seqs {
		if g != nil && m.groupOf[sq.usecase] != g {
			continue
		}
		if m.calledInside(sq.from) || !m.listed(sq.scen) {
			continue
		}
		if byFrom[sq.from] == nil {
			froms = append(froms, sq.from)
		}
		byFrom[sq.from] = append(byFrom[sq.from], sq)
	}
	vl.shifted = vl.shiftedPairs()
	made := map[string]*Model{}
	type job struct {
		m     *Model
		sec   int
		block int
		cases []vRowCase
		input bool // 入力欄に入れる値を選ぶための行（vSectionRows.inputBlocks）
	}
	var secs []vSectionRows
	var jobs []job
	// 見る範囲があれば、そのテストで見えない事後条件の項目（事後条件の値の端の行を出さない）
	hiddenOf := map[*Model]map[int32]bool{}
	hiddenItems := func(m *Model) map[int32]bool {
		if m.scope == nil {
			return nil
		}
		if h, ok := hiddenOf[m]; ok {
			return h
		}
		calls := m.outgoingCalls()
		near := m.nearItems(calls)
		h := map[int32]bool{}
		for i := range m.vals.items {
			if !m.afterShown(int32(i), calls, near) {
				h[int32(i)] = true
			}
		}
		hiddenOf[m] = h
		return h
	}
	whole := m
	for _, from := range froms {
		aliases, triggers := whole.sectionValues(byFrom[from])
		m := whole.withSection(aliases, triggers, made)
		vl := m.vals
		pm := m.newPathMaps()
		hidden := hiddenItems(m)
		sec := vSectionRows{from: from, m: m, blocks: make([]vRowsOut, len(vl.groups))}
		perBlock := make([][]vRowCase, len(vl.groups))
		var all []sectionPath // 節の全部の経路（優先順位の候補を探す）
		type caseIn struct {
			chains [][]*vChain // 経路ごと、まとまりごと
			paths  []keptPath
			hits   [][]pathHit
			pins   [][]vPin
			afters [][]afterRef
			succ   bool
			sq     *sequence
			// 見る範囲があり、値を入れる手順があるテストケースの、最初の経路の、範囲で外さない分岐
			allHits []pathHit
			inputs  bool
		}
		var ins []caseIn
		shown := 0
		for n, sq := range byFrom[from] {
			sq := sq
			rows, merged := whole.casesWithPaths(sq)
			if m.scope == nil {
				if len(rows) == 0 {
					continue
				}
				shown++
				n = shown - 1
			}
			for k := range rows {
				num := fmt.Sprint(n + 1)
				if len(rows) > 1 {
					num = fmt.Sprintf("%d-%d", n+1, k+1)
				}
				sec.cases = append(sec.cases, vTestCase{sq: &sq, path: rows[k].p, scen: sq.scen, num: num, expect: expectAt(rows[k].cells, rows[k].trig), post: postAt(rows[k].cells, rows[k].trig), conds: rows[k].conds, trig: rows[k].trig, nums: stepNums{renum: rows[k].renum, inputs: rows[k].inputs}, rowOf: m.hitRows(pm, &sq, &rows[k]), cells: rows[k].cells})
				// 範囲のあるテストケースは、テストケースを作った続きの経路を読む。merged は持っておいた結果なので、書き換えない
				paths := merged[k]
				if m.scope != nil {
					paths = pickedTails(paths, rows[k].rowTrace)
				}
				ci := caseIn{paths: paths, sq: &sq}
				for pi := range paths {
					hits, reached, succ := m.pathHitsOf(pm, &sq, &paths[pi])
					// 入力欄に入れる値は、範囲の外の system の分岐（サーバーの decision）が決めることがある
					if pi == 0 && m.scope != nil && len(rows[k].inputs) > 0 {
						ci.allHits, ci.inputs = append([]pathHit(nil), hits...), true
						tc := &sec.cases[len(sec.cases)-1]
						tc.inputHits = ci.allHits
					}
					hits = m.hitsInScope(hits)
					ci.hits = append(ci.hits, hits)
					ci.pins = append(ci.pins, m.statePins(&sq, &paths[pi]))
					ci.afters = append(ci.afters, reached)
					// 前の手順が値を書くか値の分岐を通るなら、まとまりごとに、その値をつなぐ材料。-system でも同じ
					var chains []*vChain
					{
						// caseOf.trig は差し込んだあとの番号。値の層は差し込む前の番号で数える
						tc := &sec.cases[len(sec.cases)-1]
						cs := m.caseStepsOf(&sq, &paths[pi], tc.nums.before(rows[k].trig+1), rows[k].pick)
						cs.nums = tc.nums
						if pi == 0 && ci.inputs {
							_, sr, _ := m.casePath(sq, paths[pi])
							tc.inputResult = m.inputResultText(paths[pi].trace, rows[k].inputs, sr, tc.nums)
						}
						for _, g := range cs.missing {
							tc.notes = appendUniqueString(tc.notes, g.text(tc.nums))
						}
						if len(cs.prior) > 0 {
							chains = m.chainsOf(pm, cs)
						}
					}
					ci.chains = append(ci.chains, chains)
					if pi == 0 {
						ci.succ = succ
					}
					all = append(all, sectionPath{tcase: len(ins), trace: paths[pi].trace, hits: hits, success: succ})
				}
				ins = append(ins, ci)
				tc := &sec.cases[len(sec.cases)-1]
				tc.succ = ci.succ
				if len(ci.hits) > 0 {
					tc.hits = ci.hits[0]
				}
			}
		}
		errDests := sectionErrDests(all)
		for ci, in := range ins {
			prio, prioSame := m.prioCandidates(pm, all, ci, in.hits[0], in.paths[0].trace, errDests)
			ownCond := false
			if !in.succ {
				for _, h := range in.hits[0] {
					if e := errDests[h.point] & h.dests; e != 0 {
						ownCond = destHasCond(vl.points[h.point], e)
					}
				}
			}
			for bi := range vl.groups {
				rc := vRowCase{success: in.succ, own: pathHit{point: -1}, ownCond: ownCond, hiddenAfter: hidden}
				if !in.succ {
					for _, h := range groupHits(vl, in.hits[0], bi) {
						if e := errDests[h.point] & h.dests; e != 0 {
							rc.own = pathHit{point: h.point, dests: e}
						}
					}
				}
				for pi, h := range in.hits {
					rc.paths = append(rc.paths, groupHits(vl, h, bi))
					var ars []afterRef
					for _, ar := range in.afters[pi] {
						if vl.groupOf[ar.block] == int32(bi) {
							ars = append(ars, ar)
						}
					}
					rc.afters = append(rc.afters, ars)
				}
				if in.succ {
					var made []eachColumn
					for _, e := range m.eachColumns(from.Path) {
						if createsEach(&in.paths[0], e.stmt) {
							made = append(made, e)
						}
					}
					rc.each = vl.eachSpecs(made, bi)
				}
				rc.prio, rc.prioSame = prio, prioSame
				rc.pins = in.pins
				for _, chs := range in.chains {
					var ch *vChain
					if chs != nil {
						ch = chs[bi]
					}
					rc.chains = append(rc.chains, ch)
				}
				perBlock[bi] = append(perBlock[bi], rc)
			}
		}
		for bi := range vl.groups {
			jobs = append(jobs, job{m, len(secs), bi, perBlock[bi], false})
		}
		// 入力欄に入れる値を選ぶための行。テストケースの番号を揃えるため、値を入れる手順の無いテストケースは経路の無い行にする
		anyInput := false
		for _, in := range ins {
			anyInput = anyInput || in.inputs
		}
		if anyInput {
			sec.inputBlocks = make([]vRowsOut, len(vl.groups))
			for bi := range vl.groups {
				var cs []vRowCase
				for _, in := range ins {
					rc := vRowCase{success: in.succ, own: pathHit{point: -1}, hiddenAfter: hidden}
					if in.inputs {
						rc.paths = [][]pathHit{groupHits(vl, in.allHits, bi)}
						rc.afters = [][]afterRef{nil}
						rc.pins = in.pins[:1]
						rc.chains = []*vChain{nil}
					}
					cs = append(cs, rc)
				}
				jobs = append(jobs, job{m, len(secs), bi, cs, true})
			}
		}
		secs = append(secs, sec)
	}
	// 値の層ごとの、解くための材料。並行の処理の前に作る
	type prep struct {
		rank  [][]int32
		hint  []bool
		conds [][][]vDestCond
	}
	preps := map[*Model]*prep{}
	for _, j := range jobs {
		if preps[j.m] != nil {
			continue
		}
		vl := j.m.vals
		p := &prep{conds: make([][][]vDestCond, len(vl.groups))}
		p.rank, p.hint = j.m.valueRanks()
		for bi, b := range vl.groups {
			p.conds[bi] = blockConds(vl, b)
		}
		preps[j.m] = p
	}
	outs := make([]vRowsOut, len(jobs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range jobs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			j := jobs[i]
			vl, p := j.m.vals, preps[j.m]
			outs[i] = deriveValueRowsWith(vl, vl.groups[j.block], j.cases, p.rank[j.block], p.hint[j.block], p.conds[j.block])
		}(i)
	}
	wg.Wait()
	for i, j := range jobs {
		// 呼び出しより前の add と remove がある行は、変える前の集合を書く
		for k := range outs[i].rows {
			r := &outs[i].rows[k]
			pins := slices.Concat(j.cases[r.tcase].pins...)
			r.model = j.m.withChanges(r.model, pins)
			// 足す、外すレコードの値は、集合の値の一部なので、テストする人が準備する列にする
			if r.model != nil {
				r.reads = j.m.vals.changedReads(r.reads, r.model, r.reads)
			}
		}
		if j.input {
			secs[j.sec].inputBlocks[j.block] = outs[i]
			continue
		}
		secs[j.sec].blocks[j.block] = outs[i]
	}
	for si := range secs {
		secs[si].finish()
	}
	return secs
}

// 優先順位の行は、テストケースごとに、ブロックをまたいでいちばん前の候補の1行だけにする。
// 同じ priority の中の組の行（prioAt が prioSame より前）は、全部残す。
// 行の記号の順（sub）を、テストケースごとに、ねらいの順、ブロックの順、導いた順で振る。
func (s *vSectionRows) finish() {
	best := make([]int, len(s.cases))
	for i := range best {
		best[i] = -1
	}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			if r.aim == aimPrio && (best[r.tcase] < 0 || r.prioAt < best[r.tcase]) {
				best[r.tcase] = r.prioAt
			}
		}
	}
	type ref struct{ block, idx int }
	per := make([][]ref, len(s.cases))
	for bi := range s.blocks {
		rows := s.blocks[bi].rows[:0]
		for _, r := range s.blocks[bi].rows {
			if r.aim == aimPrio && r.prioAt != best[r.tcase] && !(r.samePrio && best[r.tcase] >= 0) {
				continue
			}
			rows = append(rows, r)
		}
		s.blocks[bi].rows = rows
		for i, r := range rows {
			per[r.tcase] = append(per[r.tcase], ref{bi, i})
		}
	}
	for _, refs := range per {
		sort.SliceStable(refs, func(a, b int) bool {
			x, y := s.blocks[refs[a].block].rows[refs[a].idx], s.blocks[refs[b].block].rows[refs[b].idx]
			if x.aim != y.aim {
				return x.aim < y.aim
			}
			return refs[a].block < refs[b].block
		})
		for i, rf := range refs {
			s.blocks[rf.block].rows[rf.idx].sub = i
		}
	}
}

// 節の中の経路1本。
type sectionPath struct {
	tcase   int
	trace   []traceEvent
	hits    []pathHit
	success bool
}

// 分岐点ごとの、誤りの分岐先のビット。fail で終わる経路だけが通る分岐先。
func sectionErrDests(all []sectionPath) map[int32]uint64 {
	failed, ok := map[int32]uint64{}, map[int32]uint64{}
	for _, p := range all {
		for _, h := range p.hits {
			if p.success {
				ok[h.point] |= h.dests
			} else {
				failed[h.point] |= h.dests
			}
		}
	}
	out := map[int32]uint64{}
	for pt, bits := range failed {
		if e := bits &^ ok[pt]; e != 0 {
			out[pt] = e
		}
	}
	return out
}

// 優先順位の行の候補。テストケースの経路が fail で終わった位置から、後ろで調べる分岐点の誤りの分岐先を、調べる順に並べる。
//
// 誤りで終わる経路には、その先の分岐点が無い。節の中で、経路の出来事の並びがいちばん長く同じ、ほかのテストケースの
// 経路から、この経路が読まなかった分岐点を読む（state の分岐を先に、呼び出しは経路の順）。state を読んだ位置は
// 経路に残らないので、呼び出しより先に調べたものとして並べる。
// 経路が最後に通った分岐点に priority があれば、その次の分岐先を先に置く。
// nSame は、先頭の、同じ priority の後ろの分岐先の数。
func (m *Model) prioCandidates(pm *pathMaps, all []sectionPath, ci int, hits []pathHit, trace []traceEvent, errDests map[int32]uint64) (out []pathHit, nSame int) {
	vl := m.vals
	// 最後に通った呼び出しの分岐の、priority の次の分岐先
	if len(hits) > 0 {
		last := hits[len(hits)-1]
		pt := vl.points[last.point]
		if pt.state == nil && pt.prioX == "" && len(pt.prio) > 0 {
			d := firstBit(last.dests)
			after := false
			for _, p := range pt.prio {
				if after {
					out = append(out, pathHit{point: last.point, dests: 1 << uint(p)})
				}
				if p == d {
					after = true
				}
			}
			nSame = len(out)
			// priority に書いていない分岐先が誤りの分岐先なら、後ろに置く
			for i := range pt.dests {
				if after && errDests[last.point]&(1<<uint(i)) != 0 && !containsInt32(pt.prio, int32(i)) && int32(i) != d {
					out = append(out, pathHit{point: last.point, dests: 1 << uint(i)})
				}
			}
		}
	}
	// 読んだ分岐点と、呼んだ呼び出しの分岐点（値の層の分岐先でない結果を返したものも）は、後ろではない
	read := map[int32]bool{}
	for _, h := range hits {
		read[h.point] = true
	}
	for _, e := range trace {
		if e.kind == "call" && e.callee != "" {
			if pi, ok := pm.callPt[e.to+"\x00"+e.callee]; ok {
				read[pi] = true
			}
		}
	}
	// ほかのテストケースの経路を、出来事の並びが同じ長さの長い順に読む
	type cand struct{ i, n int }
	var cs []cand
	for i, p := range all {
		if p.tcase != ci {
			cs = append(cs, cand{i, commonPrefix(trace, p.trace)})
		}
	}
	sort.SliceStable(cs, func(a, b int) bool { return cs[a].n > cs[b].n })
	type pd struct {
		point int32
		dest  int
	}
	done := map[pd]bool{}
	add := func(h pathHit) {
		e := errDests[h.point]
		for i := 0; i < 64; i++ {
			if e&(1<<uint(i)) != 0 && !done[pd{h.point, i}] {
				done[pd{h.point, i}] = true
				out = append(out, pathHit{point: h.point, dests: 1 << uint(i)})
			}
		}
	}
	for _, c := range cs {
		q := all[c.i].hits
		for _, h := range q {
			if !read[h.point] && vl.points[h.point].state != nil {
				add(h)
			}
		}
		for _, h := range q {
			if !read[h.point] && vl.points[h.point].state == nil {
				add(h)
			}
		}
	}
	return out, nSame
}

func commonPrefix(a, b []traceEvent) int {
	n := 0
	for n < len(a) && n < len(b) {
		// 経路の出来事は大きいので、写さずに読む
		x, y := &a[n], &b[n]
		if x.kind != y.kind || x.from != y.from || x.to != y.to || x.label != y.label || x.callee != y.callee || x.fail != y.fail {
			break
		}
		n++
	}
	return n
}

// 項目ごとの、値を決める順位と、まとまり（vl.groups）が代表値だけの行になるか。
// 順位: テスト環境、例のある境界、テスト対象の entity の値、テスト対象外の値（呼び出しの結果を含む）、操作で入れる値、例の無い境界。
// 動かしにくい値から決めるので、境界の点で動くのは、操作で入れる値になる。
// 代表値だけの行になるのは、テスト対象の entity の値も、テスト対象外から入れる値も、テスト環境の値も無いブロック。
// 順位は項目だけで決まるので、値の層の全体で1つの表にし、どのブロックも同じ表を使う。
func (m *Model) valueRanks() ([][]int32, []bool) {
	vl := m.vals
	ranks := make([][]int32, len(vl.groups))
	hint := make([]bool, len(vl.groups))
	r := make([]int32, len(vl.items))
	for bi, b := range vl.groups {
		inside := false
		for _, i := range b.use {
			it := &b.items[i]
			root := it
			if it.parent >= 0 {
				root = &b.items[it.parent]
			}
			switch {
			case root.bound && b.prep.exHas[i]:
				r[i] = 1
			case root.bound:
				// 例の無い境界は、最後に決める（ほかの項目が例の値に近くなり、境界がそれに合わせて動く）
				r[i] = 5
			case root.src == srcEnv:
				r[i] = 0
				inside = true
			case root.src == srcEntity && len(root.srcRefs) > 0 && m.inScope(root.srcRefs[0][0]):
				r[i] = 2
				inside = true
			case root.src == srcBy:
				r[i] = 4
				if !m.inScope(root.srcBy) {
					inside = true
				}
			default:
				r[i] = 3
			}
		}
		ranks[bi] = r
		hint[bi] = !inside
	}
	return ranks, hint
}

// 分岐先の集まり dests のどれかに、テスト条件の行（external でない行）があるか。
func destHasCond(pt *vPoint, dests uint64) bool {
	for _, r := range pt.rows {
		if dests&(1<<uint(r.dest)) != 0 && r.expr != nil {
			return true
		}
	}
	return false
}

// 見る範囲があるとき、テストで準備できない値の分岐を外す。テスト対象でない system の decision、テスト対象外どうしの
// 呼び出し、テスト対象でない system の entity の state。テスト対象からテスト対象外を呼ぶ呼び出しの結果と、テスト対象の
// entry の結果は残す。見る範囲が無ければ（E2Eのテストデータ）、そのまま返す。
func (m *Model) hitsInScope(hits []pathHit) []pathHit {
	if m.scope == nil {
		return hits
	}
	vl := m.vals
	out := hits[:0:0]
	for _, h := range hits {
		pt := vl.points[h.point]
		keep := true
		switch {
		case pt.state != nil:
			keep = pt.sys == "" || m.inScope(pt.sys)
		case pt.decision:
			keep = m.inScope(pt.call[0])
		default:
			keep = m.inScope(pt.call[0])
			if c := vl.callers[pt.call]; !keep && c != nil {
				for _, f := range c.from {
					keep = keep || m.inScope(f)
				}
			}
		}
		if keep {
			out = append(out, h)
		}
	}
	return out
}

// テストケースの経路で、分岐点 point の条件に、同じ操作の中の after を代入したか（valsubst.go）。
// テストケースの最初の経路が、分岐点 point の分岐先 dest を通るか。
func (c vTestCase) passes(point, dest int32) bool {
	for _, h := range c.hits {
		if h.point == point && h.dests&(1<<uint(dest)) != 0 {
			return true
		}
	}
	return false
}

func (c vTestCase) shiftedAt(point int32) bool {
	return slices.ContainsFunc(c.hits, func(h pathHit) bool { return h.point == point && h.moved })
}

func (c vTestCase) substAt(point int32) bool {
	for _, h := range c.hits {
		if h.point == point && (h.sub != 0 || h.moved) {
			return true
		}
	}
	return false
}
