package model

// 値の表の、例の無い境界（bound）の書き方。
//
// 例の無い境界は、値が分からない。値の組を解くと、境界にも値が入るが、その値は道具が選んだもので、テストする環境の値ではない。
// そこで、行の値の組のうち、境界との差が式で決まっている項目は、境界の名前からの差（rels）で書く（「コンビニ払いの上限 + 1」）。
// 差が決まっていない項目は、選んだ値のまま書き、その値でこの行が成り立つための、境界の条件（premises）を添える
// （「コンビニ払いの上限が5000以上」）。

// 項目 item は、境界 bound に c を足した値。
type vRel struct {
	item, bound int32
	c           int64
}

// 境界の条件: bound - 0 <= c（上の端）か、0 - bound <= c（下の端。境界 >= -c）。
// 区間を探す範囲。これより外は、端が無いとみなす。
const boundSearch int64 = 1 << 40

type vPremise = lit

// 例の無い境界を持つブロックで、行ごとに、境界からの差と、境界の条件を求める。
func (d *rowDeriver) boundRels(rows []vValRow) {
	b := d.k.b
	var bounds []int32
	for _, i := range b.use {
		if b.items[i].bound && !b.prep.exHas[i] {
			bounds = append(bounds, i)
		}
	}
	if len(bounds) == 0 {
		return
	}
	for ri := range rows {
		r := &rows[ri]
		g := d.formulas[r.model]
		if r.model == nil || g == nil {
			continue
		}
		for _, bd := range bounds {
			bv, ok := modelInt(r.model, vref{item: bd})
			if !ok {
				continue
			}
			bref := vref{item: bd}
			forced := map[int32]bool{}
			for _, a := range r.model.ints {
				x := a.ref
				if x.item == bd || x.count || x.copy != 0 || b.items[x.item].bound {
					continue
				}
				c := a.v - bv
				// x - bound が c 以外になれないか
				lt := leaf(lit{kind: lDiff, x: x, y: bref, c: c - 1})
				gt := leaf(lit{kind: lDiff, x: bref, y: x, c: -c - 1})
				if d.solveQuiet(fAndOf(g, fOrOf(lt, gt))).status == solveUnsat {
					r.rels = append(r.rels, vRel{item: x.item, bound: bd, c: c})
					forced[x.item] = true
				}
			}
			// 差の決まっていない項目を行の値に固めたときの、境界の取りうる区間を、境界の条件にする
			var fix []*fNode
			for _, a := range r.model.ints {
				x := a.ref
				if x.item < 0 || x.item == bd || forced[x.item] || b.items[x.item].bound && !b.prep.exHas[x.item] {
					continue
				}
				fix = append(fix, leaf(lit{kind: lDiff, x: x, y: zeroRef, c: a.v}), leaf(lit{kind: lDiff, x: zeroRef, y: x, c: -a.v}))
			}
			if len(fix) == 0 {
				continue
			}
			h := fAndOf(append([]*fNode{g}, fix...)...)
			sat := func(l lit) bool { return d.solveQuiet(fAndOf(h, leaf(l))).status == solveSat }
			// 下の端: 境界 <= v が成り立つ最小の v。区間の外（とても小さい値）でも成り立てば、下の端は無い
			if !sat(lit{kind: lDiff, x: bref, y: zeroRef, c: -boundSearch}) {
				lo, hi := -boundSearch, bv
				for lo+1 < hi {
					mid := lo + (hi-lo)/2
					if sat(lit{kind: lDiff, x: bref, y: zeroRef, c: mid}) {
						hi = mid
					} else {
						lo = mid
					}
				}
				r.premises = append(r.premises, lit{kind: lDiff, x: zeroRef, y: bref, c: -hi})
			}
			if !sat(lit{kind: lDiff, x: zeroRef, y: bref, c: -boundSearch}) {
				lo, hi := bv, boundSearch
				for lo+1 < hi {
					mid := lo + (hi-lo)/2
					if sat(lit{kind: lDiff, x: zeroRef, y: bref, c: -mid}) {
						lo = mid
					} else {
						hi = mid
					}
				}
				r.premises = append(r.premises, lit{kind: lDiff, x: bref, y: zeroRef, c: lo})
			}
		}
	}
}

// 解けなかったことを、行が欠けた知らせにしない解き方（境界との関係を調べるだけ）。
func (d *rowDeriver) solveQuiet(f *fNode) solveResult {
	g := d.k.withAssumes(f)
	if d.fixed != nil {
		g = fAndOf(g, d.fixed)
	}
	if ch := d.chain(); ch != nil {
		return d.atTrigger(solveFormulaTimes(d.k.b, fAndOf(g, d.chainF[ch]), maxSolveSteps, &d.k.tc, -1, 0, d.rank, ch.times))
	}
	return solveFormulaRank(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank)
}

// 範囲の中では成り立たない式 f を、操作で入れる整数の項目の範囲の1つ外の値（under、over）で解く。その項目の範囲を外し、
// 値を範囲の1つ外に決めて解くので、計算のつながり（「残高 + チャージ金額」）の中の値も、範囲の1つ外の値になる。
// untested で外した観点は使わない。手順をまたいで値をつなぐ行では解かない（nil）。
func (d *rowDeriver) solveOutsideModel(f *fNode) *vModel {
	if d.chain() != nil {
		return nil
	}
	b := d.k.b
	for _, x := range d.readsOf(f) {
		it := &b.items[x]
		if it.src != srcBy || it.kind != vInt || it.parent >= 0 {
			continue
		}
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
			if m := d.solveOpen(f, x, ref, c+side.delta); m != nil {
				return m
			}
		}
	}
	return nil
}

// 項目 x の範囲を外し、x を ref + v に決めて、f を解く（vChecker.solveOpen と同じ）。解けなければ nil。
func (d *rowDeriver) solveOpen(f *fNode, x int32, ref vref, v int64) *vModel {
	g := fAndOf(f, eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: x}, y: ref, c: v}, quant: -1}))
	h := d.k.withAssumes(g)
	if d.fixed != nil {
		h = fAndOf(h, d.fixed)
	}
	r := solveFormulaOpen(d.k.b, h, maxSolveSteps, &d.k.tc, -1, 0, d.rank, nil, x)
	if r.status == solveUnknown {
		d.unknown = true
	}
	if r.status != solveSat {
		return nil
	}
	// 行の式は、x を範囲の1つ外の値に置き換えたもの。あとで行の式を解き直す処理（assume で決まる項目）は、項目の範囲を
	// 足して解くので、x の等号を残すと、いつも解けない
	d.formulas[r.model] = substItem(f, x, ref, v)
	return r.model
}

// 操作で入れる整数の項目の、範囲の1つ外の値（under、over）の行。項目の範囲外の値を受ける分岐があるときだけ、
// その値で経路の条件が成り立つテストケースに出る（節の中で最初のテストケースだけ）。untested で外した観点は出さない。
// only は、テストケースの経路の条件が範囲の中では成り立たず、この行のほかに行が無いとき。前のテストケースに同じ観点の行があっても出す
// （出さないと、そのテストケースが実行不可能になる）。
func (d *rowDeriver) outsideRows(ci int, f *fNode, rows []vValRow, only bool) []vValRow {
	b := d.k.b
	for _, x := range d.readsOf(f) {
		it := &b.items[x]
		if it.src != srcBy || it.kind != vInt || it.parent >= 0 {
			continue
		}
		for _, side := range []struct {
			aspect string
			end    *vOperand
			delta  int64
		}{{"under", it.low, -1}, {"over", it.high, 1}} {
			if side.end == nil || hasAspect(it, side.aspect) {
				continue
			}
			key := vTextKey{x, side.aspect}
			if d.seenText[key] && !only {
				continue
			}
			ref, c, ok := d.k.endRef(it, side.end)
			if !ok {
				continue
			}
			var mp *vModel
			if d.chain() == nil {
				// 項目の範囲を外して解く。計算のつながりの中の値も、範囲の1つ外の値になる
				if mp = d.solveOpen(f, x, ref, c+side.delta); mp == nil {
					continue
				}
			} else {
				// 手順をまたいで値をつなぐ行は、時点ごとの値を持つので、項目を範囲の1つ外の値に置き換えて解く
				// （計算のつながりの中は置き換わらない）
				g := substItem(f, x, ref, c+side.delta)
				r := d.solve(g)
				if r.status != solveSat {
					continue
				}
				base, ok := modelInt(r.model, ref)
				if !ok && ref.item >= 0 {
					continue
				}
				m := *r.model
				m.ints = append(append([]vAssign(nil), m.ints...), vAssign{ref: vref{item: x}, v: base + c + side.delta})
				d.formulas[&m] = g
				mp = &m
			}
			d.seenText[key] = true
			m := mp
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimInvalid, model: m, reads: d.readsOf(f), cites: []vCite{{kind: citeEnd, item: x, end: side.aspect}}})
		}
	}
	return rows
}
