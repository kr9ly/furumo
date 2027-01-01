package model

import (
	"fmt"
	"sort"
	"strings"
)

// テストケース（シナリオ sq の経路 p。p.setup が setup の組）の、手順の行ごとの、値の層の項目の事前条件の文。
// テスト仕様書の setup の行に、指したシナリオの事前条件の代わりに書く。
//
// rows のキーは、テスト仕様書の手順の行の番号（0から。setup の行を含み、setupRows で数える）。
// 1行目（キー0）は、始める前の値（「件数が0」）。2行目から setup の最後の行までは、前の手順が書いた値だけを、その時点の値で書く（「（手順1のあと）件数が1」）。
// 書いた値の無い行は、キーが無い。trig は、ユースケースのトリガーの行の番号（1から。caseStepsOf と同じ）、pick は caseOf.pick。
//
// テストデータの行が2つ以上あり、1つの値に決まらないときは、many が真で、rows は nil。
// 値が求まらない（前の手順の値をつながない、行が起きない）ときは、3つとも空。
//
// written は、時点の値の文にした項目（many なら、テストデータの行によって、始める前の値が違う項目）。一覧の中の項目は、一覧の番号
// （condText.reads と同じ番号の付け方）。テスト仕様書は、setup の行の、指したシナリオの値の層の条件のうち、読む項目が全部 written に入るものを外し、
// rows の文に置き換える。ほかの項目の条件（文にできない一覧の条件。「全部の明細で、数が在庫数以下」）は残す。
//
// テスト仕様書のテストケースを作る処理（testCaseRows）から呼べるように、節のテストデータ（valueRows）を使わず、
// このテストケースだけで行を導く。setup の無いテストケースには、呼ばなくてよい。
func (m *Model) stepValueConds(sq *sequence, p *keptPath, trig int, pick []string) (rows map[int][]stepCond, many bool, written map[int32]bool) {
	vl := m.vals
	if vl == nil || len(vl.groups) == 0 || len(p.setup) == 0 {
		return nil, false, nil
	}
	outs := m.caseValueRows(sq, p, trig, pick)
	if outs == nil {
		return nil, false, nil
	}
	calls := m.outgoingCalls()
	near := m.nearItems(calls)
	ok := func(i int32) bool { return near[i] && m.providable(&vl.items[i], calls) && vl.items[i].aux == 0 }
	root := func(i int32) int32 {
		if pa := vl.items[i].parent; pa >= 0 {
			return pa
		}
		return i
	}
	// setup の行の数（setupRows で数える）。書くのは setup の行だけ。そのあとの行（導いた手順とトリガー）の条件は、テスト条件の文に時点が付いている
	setupLines := 0
	for _, n := range setupRows(p.setup) {
		setupLines += n
	}
	rows = map[int][]stepCond{}
	written = map[int32]bool{}
	for _, out := range outs {
		if out == nil {
			continue
		}
		var got []*vValRow
		seen := map[string]bool{}
		for i := range out.rows {
			r := &out.rows[i]
			if r.model == nil || r.chain == nil || r.full == nil {
				continue
			}
			k := fmt.Sprint(r.full.ints, r.full.enums)
			if !seen[k] {
				seen[k] = true
				got = append(got, r)
			}
		}
		if len(got) == 0 {
			continue
		}
		b := vl.all
		// 書く項目: 前の手順の条件と after の式が読むものと、トリガーが読むもの（テストデータの列と同じ線引き）
		orderOf := func(r *vValRow) []int32 {
			tm := r.chain.times
			items := map[int32]bool{}
			for ref := range r.chain.reads {
				items[root(ref.item)] = true
			}
			for _, is := range [][]int32{r.reads, r.afterReads, r.assumed} {
				for _, i := range is {
					items[root(i)] = true
				}
			}
			var order []int32
			for i := range items {
				// 中の項目のある一覧は、文1つに書けない（テストデータの列にある）
				if ok(i) && tm.kind(b, i) == timeState && !(vl.items[i].kind == vMany && len(listKids(vl, i)) > 0) {
					order = append(order, i)
				}
			}
			sort.Slice(order, func(a, c int) bool { return order[a] < order[c] })
			return order
		}
		text := func(r *vValRow, i int32, at int8) (string, bool) {
			at = r.chain.times.ref(b, vref{item: i}, at).at
			if !hasAt(r.full, i, at) {
				return "", false
			}
			md := modelAt(r.full, at)
			// 前の手順がレコードを作る集合と消す集合は、始める前の件数を言う
			if at == 0 {
				if k := r.chain.created[i]; k > 0 {
					md = withoutCreated(vl, md, i, k)
				}
				md = withRemoved(md, i, r.chain.removed[i])
			}
			return vl.items[i].name + "が" + modelValue(vl, md, i, listKids(vl, i)), true
		}
		if len(got) > 1 {
			// 1つの値に決まらない。行によって、始める前の値が違う項目（どの行でも同じ値の項目は、指したシナリオの条件のままでよい）
			many = true
			vals := map[int32]map[string]bool{}
			for _, r := range got {
				for _, i := range orderOf(r) {
					t, found := text(r, i, r.chain.times.first)
					if !found {
						continue
					}
					if vals[i] == nil {
						vals[i] = map[string]bool{}
					}
					vals[i][t] = true
				}
			}
			for i, vs := range vals {
				if len(vs) > 1 {
					written[i] = true
				}
			}
			continue
		}
		r := got[0]
		tm := r.chain.times
		order := orderOf(r)
		for _, i := range order {
			if t, found := text(r, i, tm.first); found {
				rows[0] = append(rows[0], stepCond{t, i})
				written[i] = true
			}
		}
		// 手順 n（1から）のあとの値は、手順 n より後ろの、いちばん前の手順の時点で読む値（無ければ、トリガーの時点）
		last := 0
		for _, st := range r.chain.steps {
			last = max(last, st.num)
		}
		for n := 1; n <= last && n+1 < trig && n < setupLines; n++ {
			at := int8(0)
			for _, st := range r.chain.steps {
				if st.num > n {
					at = st.at
					break
				}
			}
			for _, i := range order {
				ref := tm.ref(b, vref{item: i}, at)
				if !tm.derived(b, ref) {
					continue
				}
				// 手順 n の時点で、前の手順が書いた値。すでに前の行に書いた値と同じ区間なら、書かない
				lo, _ := tm.span(b, ref)
				byStep := false
				for _, st := range r.chain.steps {
					if st.num == n && st.at+1 == lo {
						byStep = true
					}
				}
				if !byStep {
					continue
				}
				if t, found := text(r, i, at); found {
					rows[n] = append(rows[n], stepCond{fmt.Sprintf("（手順%sのあと）%s", stepRefText(n), t), i})
					written[i] = true
				}
			}
		}
	}
	if many {
		return nil, true, written
	}
	if len(rows) == 0 {
		return nil, false, nil
	}
	return rows, false, written
}

// 前の手順の値で書く事前条件の文と、その文が言う項目。
type stepCond struct {
	text string
	item int32
}

// テストケース1つの、まとまりごとのテストデータの行（前の手順の値をつないで導いたもの）。前の手順の値をつながないまとまりは nil。
// どのまとまりもつながなければ nil。テスト仕様書のテストケースを作る処理から呼べるように、節のテストデータ（valueRows）を使わない。
// 節のほかのテストケースから候補を取る行（priority の優先順位の行）は導かない。
func (m *Model) caseValueRows(sq *sequence, p *keptPath, trig int, pick []string) []*vRowsOut {
	vl := m.vals
	if vl == nil || len(vl.groups) == 0 {
		return nil
	}
	pm := m.newPathMaps()
	hits, afters, succ := m.pathHitsOf(pm, sq, p)
	hits = m.hitsInScope(hits)
	cs := m.caseStepsOf(sq, p, trig, pick)
	if len(cs.prior) == 0 {
		return nil
	}
	chains := m.chainsOf(pm, cs)
	if chains == nil {
		return nil
	}
	// テストケース1つの節。誤りの分岐先は、この経路のもの（valueRows の sectionErrDests と同じ作り方）
	errDests := sectionErrDests([]sectionPath{{hits: hits, success: succ}})
	ownCond := false
	if !succ {
		for _, h := range hits {
			if e := errDests[h.point] & h.dests; e != 0 {
				ownCond = destHasCond(vl.points[h.point], e)
			}
		}
	}
	rank, hint := m.valueRanks()
	pins := m.statePins(sq, p)
	outs := make([]*vRowsOut, len(vl.groups))
	any := false
	for bi, g := range vl.groups {
		ch := chains[bi]
		if ch == nil {
			continue
		}
		rc := vRowCase{success: succ, own: pathHit{point: -1}, ownCond: ownCond}
		if !succ {
			for _, h := range groupHits(vl, hits, bi) {
				if e := errDests[h.point] & h.dests; e != 0 {
					rc.own = pathHit{point: h.point, dests: e}
				}
			}
		}
		rc.paths = [][]pathHit{groupHits(vl, hits, bi)}
		var ars []afterRef
		for _, ar := range afters {
			if vl.groupOf[ar.block] == int32(bi) {
				ars = append(ars, ar)
			}
		}
		rc.afters = [][]afterRef{ars}
		rc.pins = [][]vPin{pins}
		rc.chains = []*vChain{ch}
		out := deriveValueRowsWith(vl, g, []vRowCase{rc}, rank[bi], hint[bi], blockConds(vl, g))
		outs[bi] = &out
		any = true
	}
	if !any {
		return nil
	}
	return outs
}

// テストケースが、前の手順のあとの値では起きないなら、その手順の番号（1から。テスト仕様書の手順の行の番号）と、理由の文を返す。
// 起きるか、前の手順の値をつながないか、つながなくても起きないなら、0 と ""。
// テストデータの「実行不可能」の行と、coverage の「after step N, no values reach the test case」と同じ判定。
//
// paths は、テストケースにまとめた経路の全部（casesWithPaths の merged[k]）。テストデータは、どれか1本で値が作れれば、作れるとする。
// 1本（caseOf.p）だけを渡すと、ほかの経路で作れるテストケースを、起きないと言うことがある（ネットショップの見本の、カートへ戻る2件）。
// trig と pick は stepValueConds と同じ。
//
// 理由の文は、ユースケースのトリガーの経路の、値の分岐の条件のうち、前の手順が読むか書く項目を読むもの。
// 1つなら「「今日が、期限の日より後」は成り立たない」、2つ以上なら「「…」と「…」は同時には成り立たない」。
// テスト仕様書は「実行不可能（手順1のあとの値では、「今日が、期限の日より後」は成り立たない）」と書く。
func (m *Model) stepUnreachable(sq *sequence, paths []keptPath, trig int, pick []string) (step int, text string) {
	for i := range paths {
		n, t := m.pathUnreachable(sq, &paths[i], trig, pick)
		if n == 0 {
			return 0, ""
		}
		if i == 0 {
			step, text = n, t
		}
	}
	return step, text
}

// stepUnreachable の、経路1本のもの。
func (m *Model) pathUnreachable(sq *sequence, p *keptPath, trig int, pick []string) (step int, text string) {
	vl := m.vals
	outs := m.caseValueRows(sq, p, trig, pick)
	if outs == nil {
		return 0, ""
	}
	pm := m.newPathMaps()
	hits, _, _ := m.pathHitsOf(pm, sq, p)
	hits = m.hitsInScope(hits)
	w := &condWriter{vl: vl}
	found := false
	for bi, out := range outs {
		if out == nil {
			continue
		}
		n := 0
		var ch *vChain
		for _, r := range out.rows {
			if r.model != nil {
				// 値の組がある行があれば、このまとまりでは起きる
				n = -1
				break
			}
			if r.aim == aimNever && r.never > 0 {
				n, ch = r.never, r.chain
			}
		}
		if n == 0 {
			continue
		}
		if n < 0 {
			// このまとまりでは起きる。ほかのまとまりで起きなければ、起きない
			continue
		}
		// 前の手順が読むか書く項目（時点をまたいで値を持つもの）
		chained := map[int32]bool{}
		if ch != nil {
			// ch.reads は、前の手順の条件と after の式が読む変数（書かれない項目は、時点0の変数）
			for ref := range ch.reads {
				chained[ref.item] = true
			}
			for it, es := range ch.times.ends {
				if len(es) > 1 {
					chained[it] = true
				}
			}
		}
		var all, picked []string
		for _, h := range groupHits(vl, hits, bi) {
			x := m.destExpr(vl.points[h.point], firstBit(h.dests))
			if x == nil {
				continue
			}
			for _, c := range conjuncts(x) {
				t := w.sentence(c, false)
				all = appendUniqueString(all, t)
				for _, it := range vl.readsOf(c) {
					if pa := vl.items[it].parent; pa >= 0 {
						it = pa
					}
					if chained[it] && ch.times.kind(vl.all, it) == timeState {
						picked = appendUniqueString(picked, t)
					}
				}
			}
		}
		if len(picked) == 0 {
			picked = all
		}
		switch len(picked) {
		case 0:
			text = "値の分岐に到達しない"
		case 1:
			text = "「" + picked[0] + "」は成り立たない"
		default:
			// 条件の文は読点と「か、」を含むので、条件ごとに「」で囲み、どこまでが1つの条件かを文から読めるようにする
			text = "「" + strings.Join(picked, "」と「") + "」は同時には成り立たない"
		}
		step, found = n, true
		break
	}
	if !found {
		return 0, ""
	}
	return step, text
}
