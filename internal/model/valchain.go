package model

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 手順をまたいで値をつなぐ（E2Eのテストデータ）。
//
// テストケースの、ユースケースのトリガーより前の手順の経路を読み、前の手順の after が書いた値を、後ろの手順の値として使う。
// 時点の扱いは valtime.go。ここは、手順の並び（caseSteps）を作る処理と、それをまとまりごとの時点の表と式の材料にする処理。
//
// 手順の並びを作る処理は caseStepsOf の1つだけ。値の側は、ほかから keptPath.setup、setupCase.traces、stepTraces を読まない
// （手順の作り方を変えても、作る処理だけを入れ替えればよい）。

// テストケース1つの、ユースケースのトリガーまでの手順。
type caseSteps struct {
	prior   []stepPath // ユースケースのトリガーより前の経路。実行の順
	trigger stepPath
	missing []stepGap // 経路を取れなかった手順
	// 手順の番号は、入力欄に値を入れる行を差し込む前の番号。文書に書くときに、差し込んだあとの番号にする（stepNums）
	nums stepNums
}

// テストケースの手順の番号の読み替え。値の層は、手順の番号を、入力欄に値を入れる行を差し込む前の番号で数える
// （setup の行と導いた手順の行の数え方が、差し込みを知らない）。文書（テストデータの表、表の前の文、表の下の文、coverage）に
// 書くときに、テスト仕様書の手順と同じ、差し込んだあとの番号にする。
type stepNums struct {
	renum  []int       // caseOf.renum
	inputs []inputStep // caseOf.inputs
}

// 差し込む前の手順の番号 n（1から）の、差し込んだあとの番号。
func (sn stepNums) at(n int) int { return renumRow(n-1, sn.renum) + 1 }

// 差し込んだあとの番号 n の、差し込む前の番号。差し込んだ行そのものなら、そのあとの手順の番号。
func (sn stepNums) before(n int) int {
	if sn.renum == nil {
		return n
	}
	for i, v := range sn.renum {
		if v >= n {
			return i + 1
		}
	}
	return n - (sn.renum[len(sn.renum)-1] - len(sn.renum))
}

// 差し込む前の手順 n の前に、データ項目 item の入れる行があれば、その行の差し込んだあとの番号。無ければ、手順 n の番号。
// 手順の前に入れる行は、inputs の順に並ぶ（insertInputRows）。
func (sn stepNums) enteredAt(n int, item string) int {
	var here []string
	for _, in := range sn.inputs {
		if in.before == n {
			here = append(here, in.item)
		}
	}
	at := sn.at(n)
	for k, it := range here {
		if it == item {
			return at - len(here) + k
		}
	}
	return at
}

// 経路1本。1つの手順の中に、複数あってよい（setup の中の setup、setup のシナリオの導いた手順）。
type stepPath struct {
	num   int    // テスト仕様書の手順の番号（1から）
	label string // setup なら指したシナリオの名前。導いた手順なら、その行の操作の文
	// setup で行う経路か（setup の経路と、指したシナリオの導いた手順）。表の前の文には、setup の手順だけを書く
	setup bool
	trace []traceEvent
	// 操作の番号。同じ操作の経路（導いた手順の1行の、判断と呼び出し）は同じ番号で、入れる値を共有する。0なら、ほかと共有しない
	op    int
	seq   *sequence // 経路のユースケースのトリガー（呼び出し先の名前が無い、最初の呼び出しを読む）。無ければ nil
	state *keptPath // state の事前条件のデータ。無ければ nil（state の事前条件の分岐と、固める state の値が取れない）
	// 呼んだ entry の given の、entity の種類（system と entity の名前）ごとの数
	givens map[[2]string]int
	// setup の経路の given のレコード。entity の種類ごとの、レコードの番号（テストケースの全部の setup で通しの番号）
	recs map[[2]string][]string
	// given の名前から、レコードの番号
	named map[string]string
	// setup の経路の、given でない名前（作るレコードの名前など）から、レコードの番号
	others map[string]string
}

// 経路を取れなかった手順。what は文に出す。
type stepGap struct {
	num  int
	what string // 値を変える呼び出し（「「記録する」」）
}

// テストケースの経路 p の手順の並び。trig は、テスト仕様書のユースケースのトリガーの行の番号（1から）。
// 見る範囲があれば、見る範囲の外の system の導いた手順は使わない（テスト仕様書と同じ）。
//
// 導いた手順の経路は derivedStepPaths が作る（呼び出し1つか、自分の system の判断1つごと）。
// pick は、そのテストケースで、待つのをやめた呼び出しの結果の組み合わせ（caseOf.pick）。導いた手順の経路は、その結果を選ぶ
// （テスト仕様書の手順の行と同じ）。nil なら、成功の結果から選ぶ。
func (m *Model) caseStepsOf(sq *sequence, p *keptPath, trig int, pick []string) caseSteps {
	var cs caseSteps
	ops := 0 // 振った操作の番号の最大
	// 手順の名前は、手順の行に書いた setup のシナリオ（中の setup の名前ではない）。
	// setup 1つは、テスト仕様書の first 行目から last 行目。導いた手順に展開した setup（setupRows）は2行以上
	// 入れ子の setup は、外側の手順として先に並んでいる（setup.go）。
	add := func(s *setupCase, first, last int, label string) {
		base := ops
		if s.expanded {
			// 展開した setup の導いた手順は、展開した行ごとの番号
			if m.inScope(s.ps.system) {
				for _, sp := range m.setupStepPaths(*s) {
					if sp.num == 0 {
						continue
					}
					sp.op = base + sp.num
					ops = max(ops, sp.op)
					sp.num, sp.label, sp.setup = first-1+sp.num, label, true
					cs.prior = append(cs.prior, sp)
				}
			}
		} else if q, sr, ok := m.casePath(*s.ps, s.c.p); ok && m.inScope(s.ps.system) {
			// 指したシナリオの導いた手順の経路は、全部、その setup の行の番号。テスト仕様書と同じに、見る範囲の外の system の手順は導かない
			sr.cancelPick = s.c.pick
			for _, sp := range m.derivedStepPaths(*s.ps, q, sr) {
				if sp.num == 0 {
					continue
				}
				sp.op = base + sp.num
				ops = max(ops, sp.op)
				sp.num, sp.label, sp.setup = first, label, true
				cs.prior = append(cs.prior, sp)
			}
		}
		recs, named := map[[2]string][]string{}, map[string]string{}
		refs := m.givenRefs(s.ps, s.c.p.trace)
		others := map[string]string{}
		for g, r := range s.rec {
			if ref, ok := refs[g]; ok {
				recs[ref] = append(recs[ref], r)
				named[g] = r
			} else {
				others[g] = r
			}
		}
		cs.prior = append(cs.prior, stepPath{num: last, label: label, setup: true, trace: s.c.p.trace, seq: s.ps, state: &s.c.p, givens: m.traceGivens(s.ps, s.c.p.trace), recs: recs, named: named, others: others})
	}
	rowsOf := setupRows(p.setup)
	setupLines := 0
	for i := range p.setup {
		add(&p.setup[i], setupLines+1, setupLines+rowsOf[i], p.setup[i].pr.Scenario)
		setupLines += rowsOf[i]
	}
	// このシナリオの導いた手順。行の番号は、setup の行のあとから数える
	if !m.inScope(sq.system) {
		// 見る範囲の外の system から始まるシナリオ（サーバーのテストの、アプリの操作から始まるシナリオ）には、導いた手順が無い
	} else if q, sr, ok := m.casePath(*sq, *p); ok {
		sr.cancelPick = pick
		base := ops
		for _, sp := range m.derivedStepPaths(*sq, q, sr) {
			if sp.num == 0 {
				// アクターの操作より前の記録は、setup を行ったときの判断。setup の経路が持つので、重ねない
				continue
			}
			sp.op = base + sp.num
			sp.num += setupLines
			cs.prior = append(cs.prior, sp)
		}
	}
	cs.trigger = stepPath{num: trig, trace: p.trace, seq: sq, state: p, givens: m.traceGivens(sq, p.trace)}
	if len(p.setup) > 0 && sq != nil {
		refs := m.givenRefs(sq, p.trace)
		recs, named := map[[2]string][]string{}, map[string]string{}
		for g, r := range p.setup[0].final {
			if ref, ok := refs[g]; ok {
				recs[ref] = append(recs[ref], r)
				named[g] = r
			}
		}
		cs.trigger.recs, cs.trigger.named = recs, named
	}
	return cs
}

// 値のブロックに after があるか。
func (m *Model) anyAfter() bool {
	for _, b := range m.vals.blocks {
		if len(b.afters) > 0 {
			return true
		}
	}
	return false
}

// 経路が呼んだ entry の given の、entity の種類ごとの数。
// 手順の分岐と after が、読み書きする項目。
func (vl *valueLayer) stepItemsUsed(hits []pathHit, afters []afterRef) []int32 {
	var out []int32
	for _, h := range hits {
		for _, row := range vl.points[h.point].rows {
			out = exprItems(row.expr, out)
		}
	}
	for _, ar := range afters {
		a := vl.blocks[ar.block].afters[ar.idx]
		for _, t := range a.tos {
			out = appendUnique(out, t.item)
		}
		for _, x := range afterReads(a) {
			out = appendUnique(out, x)
		}
	}
	// 一覧の中の項目は、一覧の項目にする（データソースは、一覧にある）
	for n, i := range out {
		if i >= 0 && vl.items[i].aux == 0 && vl.items[i].parent >= 0 {
			out[n] = vl.items[i].parent
		}
	}
	return slices.DeleteFunc(out, func(i int32) bool { return i < 0 || len(vl.items[i].srcRefs) == 0 })
}

// 経路が呼んだ entry の given の名前から、entity の種類。
func (m *Model) givenRefs(sq *sequence, trace []traceEvent) map[string][2]string {
	out := map[string][2]string{}
	for ei, e := range trace {
		if e.kind != "call" {
			continue
		}
		callee := e.callee
		if callee == "" && ei == 0 && sq != nil && sq.from != nil && len(sq.from.Path) == 2 && e.to == sq.from.Path[0] {
			callee = sq.from.Path[1]
		}
		s := m.Systems[e.to]
		if s == nil || callee == "" || s.Entries[callee] == nil {
			continue
		}
		for _, it := range s.Entries[callee].Body {
			if g, ok := it.(*syntax.Given); ok {
				switch {
				case len(g.Type) == 1:
					out[g.Name] = [2]string{e.to, g.Type[0]}
				case len(g.Type) >= 2:
					out[g.Name] = [2]string{g.Type[0], g.Type[1]}
				}
			}
		}
	}
	return out
}

func (m *Model) traceGivens(sq *sequence, trace []traceEvent) map[[2]string]int {
	out := map[[2]string]int{}
	count := func(sys string, e *syntax.Entry) {
		local := map[[2]string]int{}
		norm := func(t []string) [2]string {
			if len(t) == 1 {
				return [2]string{sys, t[0]}
			}
			if len(t) >= 2 {
				return [2]string{t[0], t[1]}
			}
			return [2]string{}
		}
		for _, p := range e.Params {
			local[norm(p.Type)]++
		}
		for _, it := range e.Body {
			if g, ok := it.(*syntax.Given); ok {
				local[norm(g.Type)]++
			}
		}
		for k, n := range local {
			if n > out[k] {
				out[k] = n
			}
		}
	}
	for ei, e := range trace {
		if e.kind != "call" {
			continue
		}
		callee := e.callee
		if callee == "" && ei == 0 && sq != nil && sq.from != nil && len(sq.from.Path) == 2 && e.to == sq.from.Path[0] {
			callee = sq.from.Path[1]
		}
		if s := m.Systems[e.to]; s != nil && callee != "" {
			if en := s.Entries[callee]; en != nil {
				count(e.to, en)
			}
		}
	}
	return out
}

// 前の手順1つの、まとまり1つの材料。
type chainStep struct {
	at     int8
	op     int // stepPath.op
	num    int
	label  string
	hits   []pathHit
	afters []afterRef
	pins   []vPin
}

// テストケースの経路1本の、まとまり1つの、手順をつなぐ材料。前の手順が、このまとまりの値を書かなければ nil。
type vChain struct {
	times *vTimes
	steps []chainStep
	trig  int // ユースケースのトリガーの手順の番号
	nums  stepNums
	// 前の手順の番号ごとの、その手順が呼ぶ操作（列の見出しは、その操作の given の説明で言う）
	ops map[int]map[string]bool
	// 前の手順が消すレコード（集合の項目ごと。valchainremoved.go）。最初の集合の値に足す
	removed map[int32][]includedGiven
	// 前の手順が作るレコードの数（集合の項目ごと。valchaincreated.go）。最初の集合の値から除く。made は、作るレコードの式
	created map[int32]int
	made    []*fNode
	// 作るレコードの、値を書かない項目（valchainfree.go）
	free []freeKid
	// 作るレコードの値が合計で読む、前の手順の集合の中の項目（集合の項目ごと）。列に、その値も出す
	madeKids map[int32][]int32
	// 前の手順が作ったレコードを受け取る、トリガーの given の名前と、その値の項目（valchaingiven.go）
	madeGivens map[string]bool
	madeItems  map[int32]bool
	// madeItems のうち、作る手順が値を書かない項目。準備できないので、列に出さない
	freeGivens map[int32]bool
	// このまとまりの前の手順を、ほかのまとまりの表が取り込んだ。前の手順の条件だけの行は、そちらの表の行が持つ
	absorbed bool
	// 表の下に書く文（取れなかった手順、つながない項目、つなげない after）
	notes []string
	// 前の手順が変えるのに、つないでいない集合。この集合を読む行は出さない（valunlinked.go）
	unlinked []unlinkedSet
	// 節の末尾で言う理由の文。表の下には重ねて書かない
	said map[string]bool
	// つなげない after がある（式が等式にできない）。つながずに、いままでどおり導く
	broken bool
	// 同じレコードの項目の対応
	same chainSame
	// 前の手順が書いた値をつなぐ文字列の項目
	copied map[int32]textCopy
	// 前の手順の条件と after の式が読む変数（時点つき）。表の最初の値の列は、読む値だけを出す。
	// つなぐ式を作るとき（行の導出。まとまりごとに1つの処理）に書く
	reads map[vref]bool
	// 前の手順の分岐で、入れる値の範囲の1つ外の値でだけ入れる分岐先（大きさの上限より大きい写真を送って、断られる）。
	// その手順の、その項目の値は、範囲の端に差を足した値（解いたあと、全部の時点の値の組に足す）。つなぐ式を作るときに書く
	outside []chainOutside
}

// 前の手順の、範囲の1つ外の値。時点 at の項目 item の値は、ref の値に c を足した値。
type chainOutside struct {
	at   int8
	item int32
	ref  vref
	c    int64
}

// 手順の並びから、まとまりごとの材料を作る。並行でない処理（pathHitsOf が pm に書く）。
func (m *Model) chainsOf(pm *pathMaps, cs caseSteps) []*vChain {
	vl := m.vals
	type raw struct {
		sp     *stepPath
		hits   []pathHit
		afters []afterRef
		pins   []vPin
	}
	var rs []raw
	for i := range cs.prior {
		sp := &cs.prior[i]
		seq, kp := sp.seq, sp.state
		if seq == nil {
			seq = &sequence{}
		}
		if kp == nil {
			kp = &keptPath{trace: sp.trace}
		}
		hits, afters, _ := m.pathHitsOf(pm, seq, kp)
		hits = m.hitsInScope(hits)
		var pins []vPin
		if sp.state != nil {
			pins = m.statePins(seq, sp.state)
		}
		rs = append(rs, raw{sp, hits, afters, pins})
	}
	// setup とトリガーで使うレコードが2件以上ある entity の項目は、つながない
	several := map[[2]string]bool{}
	seen := map[[2]string]string{}
	for _, sp := range append(append([]stepPath(nil), cs.prior...), cs.trigger) {
		for ref, ids := range sp.recs {
			for _, r := range ids {
				if x, ok := seen[ref]; ok && x != r {
					several[ref] = true
				}
				seen[ref] = r
			}
		}
	}
	var allNames map[int32]string
	written := func(it int32) string {
		if len(vl.qualOf) == 0 || vl.items[it].name != vl.items[it].written {
			return vl.items[it].name
		}
		if allNames == nil {
			allNames = m.qualNames(nil)
		}
		if n := allNames[it]; n != "" {
			return n
		}
		return vl.items[it].name
	}
	// 表の下の文で項目を言う名前は、表の列と同じ呼び名。集合の要素の項目の元の項目は、どの集合のレコードの項目かを言う
	shown := func(it int32) []string {
		var out []string
		if vl.items[it].written == "" {
			for k, x := range vl.items {
				// base は、名前を付けた項目だけが持つ（ほかは 0 のままなので、番号0の項目と取り違えない）
				if x.base == it && int32(k) != it && x.parent >= 0 && (x.qual != "" || vl.items[x.parent].qual != "" || vl.items[x.parent].coll != "") {
					p := vl.items[x.parent].name
					out = append(out, p+"の"+strings.TrimPrefix(x.name, p+"."))
				}
			}
		}
		if len(out) == 0 {
			out = []string{written(it)}
		}
		return out
	}
	// 同じ種類の entity の given が2つ以上ある手順を含むなら、その entity の項目はつながない
	multi := map[[2]string]bool{}
	for _, sp := range append(append([]stepPath(nil), cs.prior...), cs.trigger) {
		for k, n := range sp.givens {
			if n >= 2 {
				multi[k] = true
			}
		}
	}
	ops := map[int]map[string]bool{}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if ops[sp.num] == nil {
			ops[sp.num] = map[string]bool{}
		}
		if sp.seq != nil {
			for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
				ops[sp.num][triggerName(tr)] = true
			}
		}
	}
	out := make([]*vChain, len(vl.groups))
	// 前の手順を、ほかのまとまりが取り込んだまとまり
	var absorbed []int
	// トリガーの経路の分岐。要るときに1回だけ求める
	var trigHits []pathHit
	// トリガーが読む集合のうち、前の手順が変えるものの文
	changedSetNotes := func(gi int, wrote map[int32]bool, linked func(int32) bool) (notes []string, unlinked []unlinkedSet) {
		if trigHits == nil {
			trigHits = m.triggerHits(pm, &cs.trigger)
		}
		for _, it := range vl.stepItemsUsed(groupHits(vl, trigHits, gi), nil) {
			if x := &vl.items[it]; x.kind != vMany || x.coll == "" {
				continue
			}
			if num, what, ok := m.setLink(it, &cs, wrote, multi); !ok && what != "" && !linked(it) {
				for _, name := range shown(it) {
					note := fmt.Sprintf("%sは、手順%dが%sので、前の手順の値とつないでいない", name, cs.nums.at(num), what)
					notes = append(notes, note)
					unlinked = append(unlinked, unlinkedSet{item: it, num: num, name: name, note: note})
				}
			}
		}
		return notes, unlinked
	}
	for gi := range vl.groups {
		var sources []int
		if len(vl.groups) > 1 && (len(vl.collOf) > 0 || len(madeRecords(&cs)) > 0) {
			if trigHits == nil {
				trigHits = m.triggerHits(pm, &cs.trigger)
			}
			var all []chainStep
			reads := map[int32]bool{}
			for i, r := range rs {
				st := chainStep{num: r.sp.num, afters: r.afters, at: int8(i - len(rs))}
				// レコードを作る手順の分岐は、ほかのまとまりのものも、作る前に満たす必要がある
				if slices.ContainsFunc(r.sp.trace, func(ev traceEvent) bool { return madeRecord(&ev) != "" }) {
					st.hits = r.hits
				}
				all = append(all, st)
				for _, x := range vl.stepItemsUsed(groupHits(vl, r.hits, gi), nil) {
					reads[x] = true
				}
			}
			sources = m.sourceGroups(gi, &cs, all, groupHits(vl, trigHits, gi), reads)
		}
		var steps []chainStep
		writes := false
		used := map[*stepPath][]int32{}
		wrote := map[int32]bool{}
		for _, r := range rs {
			// 表の前の文は、setup で行うシナリオだけを書く。導いた手順の行の文は、どのテストケースも行う手順の1つで、
			// 表を分ける見出しにならない（どの手順の値かは、列の見出しにある）
			label := ""
			if r.sp.setup {
				label = r.sp.label
			}
			st := chainStep{num: r.sp.num, op: r.sp.op, label: label, hits: groupHits(vl, r.hits, gi), pins: r.pins}
			for _, ar := range r.afters {
				if vl.groupOf[ar.block] == int32(gi) {
					st.afters = append(st.afters, ar)
					a := vl.blocks[ar.block].afters[ar.idx]
					writes = writes || len(a.tos) > 0 || len(a.iss) > 0
				}
			}
			// このまとまりの集合に作るレコードの値を、ほかのまとまりの after が書くなら、そのまとまりの手順も取り込む
			for _, h := range sources {
				st.hits = append(st.hits, groupHits(vl, r.hits, h)...)
				for _, ar := range r.afters {
					if vl.groupOf[ar.block] == int32(h) {
						st.afters = append(st.afters, ar)
						writes = true
					}
				}
			}
			if len(st.hits) == 0 && len(st.afters) == 0 {
				continue
			}
			used[r.sp] = vl.stepItemsUsed(st.hits, st.afters)
			for _, ar := range st.afters {
				a := vl.blocks[ar.block].afters[ar.idx]
				for _, t := range a.tos {
					wrote[t.item] = true
				}
				for _, is := range a.iss {
					wrote[is.item] = true
				}
			}
			steps = append(steps, st)
		}
		// 前の手順が値を書かず、値の分岐も通らなければ、つながない
		// 値の項目を持たない集合にレコードを作るか消すだけの手順は、値を書かなくても、件数をつなぐ
		changesCount := func() bool {
			if trigHits == nil {
				trigHits = m.triggerHits(pm, &cs.trigger)
			}
			hits := groupHits(vl, trigHits, gi)
			return slices.ContainsFunc(vl.stepItemsUsed(hits, nil), func(c int32) bool {
				if x := &vl.items[c]; x.kind != vMany || x.coll == "" {
					return false
				}
				if _, _, _, ok := m.createdOnly(c, &cs, nil, vl.groups[gi], nil, nil); ok {
					return true
				}
				// 消すだけの手順も同じ
				_, ok := m.removedOnly(c, &cs, wrote, nil)
				return ok
			})
		}
		if !writes && len(steps) == 0 && (changesCount() || m.readsReceived(&cs, vl.groups[gi])) {
			// 表の前の文に、行う手順を書く
			for _, r := range rs {
				if r.sp.setup {
					steps = append(steps, chainStep{num: r.sp.num, op: r.sp.op, label: r.sp.label})
				}
			}
		}
		if !writes && len(steps) == 0 {
			// つなぐ材料は作らず、集合のことだけを表の下で言う
			if notes, unlinked := changedSetNotes(gi, wrote, func(int32) bool { return false }); len(notes) > 0 {
				out[gi] = &vChain{trig: cs.trigger.num, nums: cs.nums, broken: true, notes: notes, unlinked: unlinked}
			}
			continue
		}
		if len(steps) > 120 {
			// 時点は int8。これほど長い手順の並びは、つながない
			continue
		}
		ch := &vChain{steps: steps, trig: cs.trigger.num, nums: cs.nums, ops: ops}
		n := len(steps)
		tm := &vTimes{first: int8(-n), ends: map[int32][]int8{}, stepItems: map[int32]bool{}}
		first := map[int]int8{}
		for i := range steps {
			steps[i].at = int8(i - n)
			if op := steps[i].op; op != 0 {
				if a, ok := first[op]; ok {
					if tm.opAt == nil {
						tm.opAt = map[int8]int8{}
					}
					tm.opAt[steps[i].at] = a
				} else {
					first[op] = steps[i].at
				}
			}
		}
		g := vl.groups[gi]
		// 文字列は、書いた値をつなげる項目のほかは、書き換える項目どうしを対応させない
		ch.copied = vl.textCopies(steps)
		for i := range ch.copied {
			delete(wrote, i)
		}
		ch.same = m.sameRecordItems(used, wrote, &cs.trigger)
		// 前の手順が変えない集合は、どの手順でも同じ値
		type setState struct {
			num  int
			what string
			ok   bool
		}
		sets := map[int32]setState{}
		priorReads := map[int32]bool{}
		for sp, ids := range used {
			if sp != &cs.trigger {
				for _, i := range ids {
					priorReads[i] = true
				}
			}
		}
		linkOf := func(c int32) setState {
			st, done := sets[c]
			if !done {
				st.num, st.what, st.ok = m.setLink(c, &cs, wrote, multi)
				// 消すことだけなら、つないで、最初の集合に消すレコードを足す
				if !st.ok && st.what != "" {
					if names, ok := m.removedOnly(c, &cs, wrote, priorReads); ok {
						st.ok = true
						if ch.removed == nil {
							ch.removed = map[int32][]includedGiven{}
						}
						ch.removed[c] = names
					} else {
						if trigHits == nil {
							trigHits = m.triggerHits(pm, &cs.trigger)
						}
						if made, free, k, ok := m.createdOnly(c, &cs, steps, g, tm, priorReads); ok {
							ch.free = append(ch.free, free...)
							st.ok = true
							if ch.created == nil {
								ch.created = map[int32]int{}
							}
							ch.created[c] = k
							ch.made = append(ch.made, made)
							m.sumKids(made, c, ch)
						}
					}
				}
				sets[c] = st
			}
			return st
		}
		// 前の手順が読むか書く項目（一覧と集合の中の項目は、一覧の項目）
		prior := map[int32]bool{}
		for sp, ids := range used {
			if sp != &cs.trigger {
				for _, i := range ids {
					prior[i] = true
				}
			}
		}
		for i := range wrote {
			prior[i] = true
		}
		// 項目 it の値を、前の手順が使うか。同じレコードの項目（元の項目が同じ）か、つながない集合の中の項目を使えば、使う
		relevant := func(it int32) bool {
			if prior[it] {
				return true
			}
			if vl.items[it].kind == vMany && vl.items[it].coll != "" {
				return false
			}
			base := vl.unqualified(it)
			for k, x := range vl.items {
				// 集合の中の項目の元の項目は base
				if vl.unqualified(int32(k)) != base && !(x.parent >= 0 && vl.unqualified(x.base) == base) {
					continue
				}
				if prior[int32(k)] || x.parent >= 0 && prior[x.parent] && !(vl.items[x.parent].coll != "" && linkOf(x.parent).ok) {
					return true
				}
			}
			return false
		}
		m.linkMadeGivens(ch, &cs, steps, g, tm)
		for _, it := range g.use {
			item := &vl.items[it]
			if ch.madeItems[it] {
				continue
			}
			for _, ref := range item.srcRefs {
				if item.kind == vMany && item.coll != "" && linkOf(it).ok {
					continue
				}
				if item.src == srcEntity && (multi[ref] || several[ref]) && (!ch.same.entities[ref] || item.kind == vMany) && !tm.stepItems[it] {
					tm.stepItems[it] = true
					format := "%sは、手順のあいだで同じ%sの値か決まらないので、前の手順の値とつないでいない"
					if !multi[ref] {
						format = "%sは、手順で使う%sが1件ではないので、前の手順の値とつないでいない"
					}
					// 集合は、手順で使うレコードが1件でない
					if item.kind == vMany && item.coll != "" {
						format = "%sは、手順で使う%sが1件ではないので、前の手順の値とつないでいない"
					}
					// つなぐ集合のレコードの項目は、集合と一緒に同じ値になる
					names := shown(it)
					if vl.items[it].written == "" {
						linked := map[string]bool{}
						for k, x := range vl.items {
							if x.base == it && int32(k) != it && x.parent >= 0 && (x.qual != "" || vl.items[x.parent].qual != "" || vl.items[x.parent].coll != "") && linkOf(x.parent).ok {
								p := vl.items[x.parent].name
								linked[p+"の"+strings.TrimPrefix(x.name, p+".")] = true
							}
						}
						names = slices.DeleteFunc(names, func(n string) bool { return linked[n] })
					}
					// 前の手順が値を書きも読みもしない項目には、つながないと言わない
					if !relevant(it) {
						names = nil
					}
					for _, name := range names {
						note := fmt.Sprintf(format, name, ref[1])
						if _, ok := ch.copied[it]; !ok && item.kind == vText && wrote[it] {
							note = fmt.Sprintf("%sは、手順が書き換える文字列なので、前の手順の値とつないでいない", name)
						}
						if st := sets[it]; item.kind == vMany && item.coll != "" && st.what != "" {
							note = fmt.Sprintf("%sは、手順%dが%sので、前の手順の値とつないでいない", name, cs.nums.at(st.num), st.what)
						}
						if item.kind == vMany && item.coll == "" {
							note = fmt.Sprintf("%sは一覧なので、前の手順の値とつないでいない", name)
						}
						ch.notes = append(ch.notes, note)
					}
				}
			}
		}
		// 集合のレコードを何件使うかによらず、前の手順が変える集合は言う
		setNotes, unlinked := changedSetNotes(gi, wrote, func(c int32) bool { return linkOf(c).ok })
		ch.unlinked = unlinked
		for _, note := range setNotes {
			ch.notes = appendUniqueString(ch.notes, note)
		}
		for _, st := range steps {
			several := vl.severalRecords(st.afters)
			for _, ar := range st.afters {
				a := vl.blocks[ar.block].afters[ar.idx]
				for _, t := range a.tos {
					if tm.kind(g, t.item) != timeState || several[t.item] {
						continue
					}
					if _, ok := ch.copied[t.item]; ok {
						continue
					}
					item := t.item
					if p := vl.items[item].parent; p >= 0 {
						item = p
					}
					if !t.eqOK && tm.afterEnumNode(g, t.item, t.val, st.at) == nil || vl.items[t.item].parent >= 0 {
						ch.broken = true
						for _, name := range shown(item) {
							note := fmt.Sprintf("手順%dで%sが変わる値を、あとの手順の値につなげていない", cs.nums.at(st.num), name)
							if vl.items[item].kind == vText {
								note += "（文字列は、書き換える前と後の値を分けて扱えない）"
							}
							ch.notes = append(ch.notes, note)
						}
						continue
					}
					tm.ends[item] = append(tm.ends[item], st.at)
				}
				for _, t := range a.iss {
					if tm.kind(g, t.item) != timeState {
						continue
					}
					if !t.eqOK && tm.afterEnumNode(g, t.item, t.val, st.at) == nil || t.f == nil || vl.items[t.item].parent >= 0 {
						ch.broken = true
						for _, name := range shown(t.item) {
							ch.notes = append(ch.notes, fmt.Sprintf("手順%dで%sが変わる値を、あとの手順の値につなげていない", cs.nums.at(st.num), name))
						}
						continue
					}
					tm.ends[t.item] = append(tm.ends[t.item], st.at)
				}
			}
		}
		// 同じレコードの項目は、区間を合わせる（どちらに書いても、両方の値が変わる）
		if len(ch.same.eqs) > 0 {
			var pairs [][2]int32
			for _, e := range ch.same.eqs {
				pairs = append(pairs, [2]int32{e.a, e.b})
			}
			joined := map[int32][]int8{}
			for _, p := range pairs {
				if _, ok := joined[p[1]]; !ok {
					joined[p[1]] = append(joined[p[1]], tm.ends[p[1]]...)
				}
				joined[p[1]] = append(joined[p[1]], tm.ends[p[0]]...)
			}
			for _, p := range pairs {
				if es := joined[p[1]]; len(es) > 0 {
					tm.ends[p[0]], tm.ends[p[1]] = slices.Clone(es), slices.Clone(es)
				}
			}
		}
		for it, es := range tm.ends {
			sort.Slice(es, func(i, j int) bool { return es[i] < es[j] })
			uniq := es[:0]
			for i, e := range es {
				if i == 0 || e != es[i-1] {
					uniq = append(uniq, e)
				}
			}
			tm.ends[it] = append(uniq, 0)
		}
		for _, sp := range cs.prior {
			// 呼び出しと返りの記録のあいだに、entry の経路があるもの（判断1つと、外部システムの呼び出しは、state を読まない）。
			// まとまりが state の値を読まなければ、言わない
			if sp.state == nil && len(sp.trace) > 2 && groupReadsState(vl, gi) {
				ch.notes = append(ch.notes, fmt.Sprintf("手順%dの中の、導いた手順で呼んだ entry が読む state の値の条件を、値に入れていない", cs.nums.at(sp.num)))
				break
			}
		}
		ch.times = tm
		out[gi] = ch
		for _, h := range sources {
			absorbed = append(absorbed, h)
		}
	}
	for _, h := range absorbed {
		if out[h] != nil {
			out[h].absorbed = true
		}
	}
	return out
}

// ユースケースのトリガーの経路が通る、値の分岐。
func (m *Model) triggerHits(pm *pathMaps, sp *stepPath) []pathHit {
	seq, kp := sp.seq, sp.state
	if seq == nil {
		seq = &sequence{}
	}
	if kp == nil {
		kp = &keptPath{trace: sp.trace}
	}
	hits, _, _ := m.pathHitsOf(pm, seq, kp)
	return m.hitsInScope(hits)
}

// まとまり gi が、state の値を読むか（state の分岐点か、assume に書いた state）。
func groupReadsState(vl *valueLayer, gi int) bool {
	for _, pt := range vl.points {
		if pt.state != nil && vl.groupOf[pt.block] == int32(gi) {
			return true
		}
	}
	g := vl.groups[gi]
	for _, id := range vl.stateOf {
		if containsInt32(g.use, id) {
			return true
		}
	}
	return false
}

// まとめた経路 pi の、つなぐ材料。無ければ nil。
func (c *vRowCase) chainAt(pi int) *vChain {
	if pi < 0 || pi >= len(c.chains) {
		return nil
	}
	return c.chains[pi]
}

// いま導いている経路の、つなぐ材料。つなげない after があれば nil（いままでどおり導く。表の下で言う）。
// つなぐ式は、材料ごとに1回作る。
func (d *rowDeriver) chain() *vChain {
	ch := d.cur
	if ch == nil || ch.broken {
		return nil
	}
	if _, ok := d.chainF[ch]; !ok {
		d.chainF[ch] = d.chainFormula(ch)
	}
	if d.chainEx[ch] {
		d.unknown = true
	}
	return ch
}

// 前の手順の、分岐の条件、固める state の値、after の等式、assume を、手順の時点に置いた式。
func (d *rowDeriver) chainFormula(ch *vChain) *fNode {
	b := d.k.b
	tm := ch.times
	ch.reads = map[vref]bool{}
	ch.outside = nil
	var all []*fNode
	for _, st := range ch.steps {
		var parts []*fNode
		for _, h := range st.hits {
			// 試作: ほかのまとまりの分岐は、そのまとまりの条件と assume で解く
			vl := d.k.vl
			other := vl.groups[vl.groupOf[vl.points[h.point].block]]
			if other.gid != d.k.b.gid && d.conds[h.point] == nil {
				d.conds = slices.Clone(d.conds)
				d.conds[h.point] = (&vChecker{vl: vl, b: other}).conds(vl.points[h.point])
			}
			f, _ := d.hitCond(h)
			if f == nil {
				continue
			}
			if other.gid != d.k.b.gid {
				f = (&vChecker{vl: vl, b: other}).withAssumes(f)
			}
			if d.stepOnlyOpaque(tm, f) {
				// 前の手順の入れる値だけを読む、中身の分からない条件と一覧の条件は、時点を持てない（鍵が項目の番号だけ）。
				// つなぐ式から外し、その値は例の値にする。例の値が満たさなければ、導けなかったとする
				if !d.examplesSatisfy(f) {
					d.chainEx[ch] = true
				}
				continue
			}
			f = d.stepOutside(ch, f, st.at)
			parts = append(parts, f)
			markReads(b, tm, ch, tm.shiftNode(b, f, st.at))
		}
		if pn := d.k.pinNode(st.pins); pn != nil {
			parts = append(parts, pn)
		}
		var eqs []*fNode
		several := d.k.vl.severalRecords(st.afters)
		for _, ar := range st.afters {
			a := d.k.vl.blocks[ar.block].afters[ar.idx]
			for i := range a.tos {
				t := &a.tos[i]
				parts = append(parts, mentionItems(b, d.k.vl, t)...)
				walkOperands(d.k.vl, &vExpr{kind: exCompare, l: t.val, r: vOperand{item: -1}}, func(o vOperand) {
					if o.item >= 0 {
						ch.reads[tm.ref(b, vref{item: o.item}, st.at)] = true
					}
				})
				if tm.kind(b, t.item) != timeState || several[t.item] {
					continue
				}
				if eq := tm.afterEqNode(b, t, st.at); eq != nil {
					eqs = append(eqs, eq)
				}
			}
			// 「項目 is 値 when 条件」: 条件が成り立てば、あとの値は、その値（条件どうしの重なりと漏れは、検査がエラーにする）
			for i := range a.iss {
				is := &a.iss[i]
				if is.f == nil || tm.kind(b, is.item) != timeState || !is.eqOK && tm.afterEnumNode(b, is.item, is.val, st.at) == nil {
					continue
				}
				parts = append(parts, mentionIsItems(b, d.k.vl, is)...)
				markReads(b, tm, ch, tm.shiftNode(b, is.f, st.at))
				walkOperands(d.k.vl, &vExpr{kind: exCompare, l: is.val, r: vOperand{item: -1}}, func(o vOperand) {
					if o.item >= 0 {
						ch.reads[tm.ref(b, vref{item: o.item}, st.at)] = true
					}
				})
				t := &vAfterTo{item: is.item, val: is.val, eqRef: is.eqRef, eqC: is.eqC, eqOK: is.eqOK}
				eq := tm.afterEqNode(b, t, st.at)
				cond := tm.shiftNode(b, is.f, st.at)
				// 条件が成り立たないか、値が等しい
				eqs = append(eqs, fOrOf(negNode(cond, b), eq))
			}
		}
		if len(parts) > 0 {
			all = append(all, tm.shiftNode(b, d.k.withAssumes(fAndOf(parts...)), st.at))
		}
		all = append(all, eqs...)
	}
	// 同じレコードの項目は、全部の区間で値が同じ
	for _, e := range ch.same.eqs {
		ends := tm.ends[e.b]
		if !e.timed || len(ends) == 0 {
			all = append(all, e.f)
			continue
		}
		for _, at := range ends {
			all = append(all, tm.shiftNode(b, e.f, at))
		}
	}
	all = append(all, ch.made...)
	// 前の手順が書いた文字列は、書いた値と等しい（書く前の値は、どの条件も読まない）
	for _, st := range ch.steps {
		for _, ar := range st.afters {
			for _, t := range d.k.vl.blocks[ar.block].afters[ar.idx].tos {
				if c, ok := ch.copied[t.item]; ok {
					all = append(all, (&compiler{b: b}).textCompare("is", vOperand{item: t.item}, c.from))
				}
			}
		}
	}
	return fAndOf(all...)
}

// 前の手順の分岐の条件 f（時点0で書いたもの）が、入れる値の範囲の中では成り立たず、範囲の1つ外の値でだけ成り立つなら
// （1..大きさの上限 の項目で「大きさの上限より大きい」）、その項目を範囲の1つ外の値に置き換えた式を返し、ch.outside に書く。
// ユースケースのトリガーの分岐（outsideRows）と、到達の検査（solveOutside）と同じ扱い。ほかは f のまま
func (d *rowDeriver) stepOutside(ch *vChain, f *fNode, at int8) *fNode {
	b := d.k.b
	var cands []int32
	for _, x := range nodeItems(f, nil) {
		it := &b.items[x]
		if it.src == srcBy && it.kind == vInt && it.parent < 0 && (it.low != nil && !hasAspect(it, "under") || it.high != nil && !hasAspect(it, "over")) {
			cands = append(cands, x)
		}
	}
	if len(cands) == 0 || d.k.solve(d.k.withAssumes(f)).status != solveUnsat {
		return f
	}
	for _, x := range cands {
		it := &b.items[x]
		for _, side := range []struct {
			aspect string
			end    *vOperand
			delta  int64
		}{{"under", it.low, -1}, {"over", it.high, 1}} {
			if side.end == nil || hasAspect(it, side.aspect) {
				continue
			}
			ref, c, ok := d.k.endRef(it, side.end)
			if !ok {
				continue
			}
			g := substItem(f, x, ref, c+side.delta)
			if d.k.solve(d.k.withAssumes(g)).status == solveSat {
				ch.outside = append(ch.outside, chainOutside{at: ch.times.ref(b, vref{item: x}, at).at, item: x, ref: ref, c: c + side.delta})
				return g
			}
		}
	}
	return f
}

// after の「項目 is 値 when 条件」が読む項目と書く項目を、式に出す（いつも成り立つ葉）。
func mentionIsItems(b *vBlock, vl *valueLayer, is *vAfterIs) []*fNode {
	return mentionItems(b, vl, &vAfterTo{item: is.item, val: is.val})
}

// after の「項目 to 式」が読む項目と書く項目を、式に出す（いつも成り立つ葉）。assume は、式に出る項目から足される。
func mentionItems(b *vBlock, vl *valueLayer, t *vAfterTo) []*fNode {
	items := []int32{t.item}
	walkOperands(vl, &vExpr{kind: exCompare, l: t.val, r: vOperand{item: -1}}, func(o vOperand) {
		if o.item >= 0 && !containsInt32(items, o.item) {
			items = append(items, o.item)
		}
	})
	var out []*fNode
	for _, it := range items {
		switch b.items[it].kind {
		case vInt, vMonth, vDate, vTime, vDatetime:
			out = append(out, leaf(lit{kind: lDiff, x: vref{item: it}, y: zeroRef, c: dMax}))
		}
	}
	return out
}

// 式が、中身の分からない条件か一覧の条件を含み、読む項目が全部、手順ごとの値（入れる値など）か。
func (d *rowDeriver) stepOnlyOpaque(tm *vTimes, f *fNode) bool {
	opaque := false
	for _, l := range leaves(f) {
		if l.kind == lOpaque || l.kind == lQuant {
			opaque = true
		}
	}
	if !opaque {
		return false
	}
	for _, it := range nodeItems(f, nil) {
		if tm.kind(d.k.b, it) != timeStep {
			return false
		}
	}
	return true
}

// 式 f が、項目の例の値で成り立つか（例の無い項目は、どの値でもよい）。
func (d *rowDeriver) examplesSatisfy(f *fNode) bool {
	p := d.k.b.prep
	parts := []*fNode{f}
	for _, it := range nodeItems(f, nil) {
		if p != nil && p.exHas[it] && d.k.b.items[it].kind != vText {
			r := vref{item: it}
			v := p.ex[it]
			parts = append(parts, leaf(lit{kind: lDiff, x: r, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: r, c: -v}))
		}
	}
	return solveFormulaRank(d.k.b, d.k.withAssumes(fAndOf(parts...)), maxSolveSteps, &d.k.tc, d.rank).status == solveSat
}

// 値を書いた、いちばん後ろの前の手順の番号。
func (ch *vChain) lastWrite() int {
	n := 0
	for _, st := range ch.steps {
		if len(st.afters) > 0 && st.num > n {
			n = st.num
		}
	}
	return n
}

// つないだ式で点が作れなかったとき、つながなければ作れるなら、前の手順のあとでは作れない点として記録する。
func (d *rowDeriver) noteBlocked(ci int, f *fNode, cite vCite, status solveStatus) {
	ch := d.chain()
	if ch == nil {
		return
	}
	g := d.k.withAssumes(f)
	if d.fixed != nil {
		g = fAndOf(g, d.fixed)
	}
	if solveFormulaRank(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank).status == solveSat {
		d.blocked = append(d.blocked, vBlocked{tcase: ci, cite: cite, step: ch.lastStep(), unsolved: status == solveUnknown || d.lastUndecided})
	}
}

// どの経路でも分岐に入れないテストケースで、つながなければ入れる経路があれば、値を書いた、いちばん後ろの前の手順の番号と、
// その経路のつなぐ材料。
func (d *rowDeriver) neverAfter(c vRowCase) (int, *vChain) {
	for pi, hits := range c.paths {
		ch := c.chainAt(pi)
		if ch == nil || ch.broken {
			continue
		}
		f, _, _ := d.pathCond(hits)
		f = d.withPins(f, c, pi)
		if f == nil {
			continue
		}
		g := d.k.withAssumes(f)
		if d.fixed != nil {
			g = fAndOf(g, d.fixed)
		}
		if solveFormulaRank(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank).status == solveSat {
			n := ch.lastWrite()
			if n == 0 {
				// 前の手順が値を書かず、前の手順の分岐の条件だけで、トリガーの分岐と両立しない（「枚数の上限に達している」で断られたあとに、
				// 保存できる）。分岐を通った、いちばん後ろの前の手順
				for _, st := range ch.steps {
					if len(st.hits) > 0 && st.num > n {
						n = st.num
					}
				}
			}
			return n, ch
		}
	}
	return 0, nil
}

// ユースケースのトリガーが値の分岐を通らず、前の手順だけが通るテストケースの行。まとめた経路ごとに、
// 前の手順の条件を満たす代表値の1行（前の手順の境界値は、その手順をトリガーにするテストケースで調べる）。
// 前の手順の条件を満たす値が無ければ、導けなかったとする。前の手順の分岐が値の条件にならなければ、行を出さない。
func (d *rowDeriver) chainOnlyRows(ci int, c vRowCase) []vValRow {
	var rows []vValRow
	for pi := range c.paths {
		ch := c.chainAt(pi)
		if ch == nil || ch.broken || ch.absorbed || !ch.anyHits() {
			continue
		}
		d.cur = ch
		r := d.solve(nTrue)
		if len(ch.reads) == 0 {
			// 前の手順の分岐が、どれも値の条件にならない（state のどの値でもよい分岐など）
			continue
		}
		if r.status != solveSat {
			d.unknown = true
			continue
		}
		rows = append(rows, vValRow{tcase: ci, path: -1, at: pi, aim: aimRep, model: r.model})
	}
	return rows
}

// 前の手順のどれかが、値の分岐を通るか。
func (ch *vChain) anyHits() bool {
	for _, st := range ch.steps {
		if len(st.hits) > 0 {
			return true
		}
	}
	return false
}

// 取れなかった手順の文。
func (g stepGap) text(sn stepNums) string {
	return fmt.Sprintf("手順%dより前の手順で呼ぶ%sが変える値を、この表の値に入れていない", sn.at(g.num), g.what)
}

// つないで解いた結果の値の組を、ユースケースのトリガーの時点の値だけにする（行の導出と表は、トリガーの時点の値を読む）。
// 全部の時点の値の組は、fullOf に持っておく。
func (d *rowDeriver) atTrigger(r solveResult) solveResult {
	if r.model == nil {
		return r
	}
	full := r.model
	if ch := d.cur; ch != nil && len(ch.outside) > 0 {
		// 前の手順の、範囲の1つ外の値を、全部の時点の値の組に足す（式からは、置き換えて消えている）
		cp := *full
		cp.ints = append([]vAssign(nil), full.ints...)
		for _, o := range ch.outside {
			base, ok := modelInt(full, o.ref)
			if !ok && o.ref.item >= 0 {
				continue
			}
			cp.ints = append(cp.ints, vAssign{ref: vref{item: o.item, at: o.at}, v: base + o.c})
		}
		full = &cp
	}
	if ch := d.cur; ch != nil && len(ch.created) > 0 {
		full = withinCount(d.k.vl, full, ch.created)
	}
	m := &vModel{opaque: full.opaque, texts: full.texts}
	for _, a := range full.ints {
		if a.ref.at == 0 {
			m.ints = append(m.ints, a)
		}
	}
	for _, a := range full.enums {
		if a.ref.at == 0 {
			m.enums = append(m.enums, a)
		}
	}
	r.model = m
	d.fullOf[m] = chainModel{full, d.cur}
	return r
}

// つないで解いた値の組と、つないだ材料。
type chainModel struct {
	full *vModel
	ch   *vChain
}

// 式 f（時点を置いたもの）が読む変数を、ch.reads に足す。補助の項目は、つながりの項の変数を足す。
func markReads(b *vBlock, tm *vTimes, ch *vChain, f *fNode) {
	var add func(r vref, depth int)
	add = func(r vref, depth int) {
		if r.item < 0 || depth > 8 {
			return
		}
		it := &b.items[r.item]
		if it.aux == 0 {
			r.copy = 0
			ch.reads[r] = true
			return
		}
		for _, t := range b.links[it.aux-1].ts {
			add(tm.ref(b, t.ref, r.at), depth+1)
		}
	}
	for _, l := range leaves(f) {
		switch l.kind {
		case lDiff, lEnum:
			add(l.x, 0)
			add(l.y, 0)
		}
	}
}

// 前の手順のうち、いちばん後ろの手順の番号（値を書いた手順が無ければ、その番号を使う）。
func (ch *vChain) lastStep() int {
	if n := ch.lastWrite(); n > 0 {
		return n
	}
	if len(ch.steps) == 0 {
		return 1
	}
	return ch.steps[len(ch.steps)-1].num
}

// 1つの手順の after が、別の名前の2件以上のレコードの、同じ項目に書くもの。作るレコードの項目は、書き先の項目が
// 元の項目と同じなので、値を1つの項目の等式にすると、2件の値が等しいことになる。レコードごとの値は、作るレコードの
// 式が持つ。
func (vl *valueLayer) severalRecords(afters []afterRef) map[int32]bool {
	first := map[int32]string{}
	out := map[int32]bool{}
	for _, ar := range afters {
		for _, t := range vl.blocks[ar.block].afters[ar.idx].tos {
			if t.decl == nil || len(t.decl.Item) != 2 || vl.items[t.item].qual != "" {
				continue
			}
			if name, ok := first[t.item]; !ok {
				first[t.item] = t.decl.Item[0]
			} else if name != t.decl.Item[0] {
				out[t.item] = true
			}
		}
	}
	return out
}
