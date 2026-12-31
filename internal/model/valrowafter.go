package model

// テストデータの行の、assume で決まる項目と、事後条件の値。

// 行の値の組で、assume が値を1つに決める項目を、assumed に並べる。
// 経路の条件に出る項目の値を固めたとき、assume でつながった項目が、行の値の組の値のほかに取れなければ、その項目は決まっている
// （明細が0件なら、合計金額は0）。決まらない項目は、値を決めなくてもテストの結果は変わらないので、読む項目に入れない。
func (d *rowDeriver) assumedReads(r *vValRow) {
	g := d.formulas[r.model]
	if r.model == nil || g == nil {
		return
	}
	b := d.k.b
	all := nodeItems(d.k.withAssumes(g), nil)
	var cands []int32
	for _, it := range all {
		if b.items[it].parent < 0 && !containsInt32(r.reads, it) && !containsInt32(cands, it) {
			cands = append(cands, it)
		}
	}
	if len(cands) == 0 {
		return
	}
	fix := modelFix(b, r.model, r.reads)
	for _, c := range cands {
		ne := modelNot(b, r.model, c)
		if ne == nil {
			continue
		}
		if d.solveQuiet(fAndOf(g, fix, ne)).status == solveUnsat || d.narrowed(g, fix, c) {
			r.assumed = insertSorted(r.assumed, c)
		}
	}
}

// 行の値を固めたとき、assume で項目 c の範囲が狭まるか（値が1つに決まらなくても、準備する値に条件が付く）。
// 整数は、範囲の定数の端の値で解けなければ、狭まる。列挙は、どれかの値で解けなければ、狭まる。
func (d *rowDeriver) narrowed(g, fix *fNode, c int32) bool {
	b := d.k.b
	it := &b.items[c]
	ref := vref{item: c, count: it.kind == vMany}
	if it.kind == vEnum {
		for v := range it.enum {
			if d.solveQuiet(fAndOf(g, fix, leaf(lit{kind: lEnum, x: ref, set: 1 << uint(v)}))).status == solveUnsat {
				return true
			}
		}
		return false
	}
	for _, l := range b.prep.ranges[c] {
		if l.kind != lDiff {
			continue
		}
		var v int64
		switch {
		case l.x == ref && l.y == zeroRef:
			v = l.c // c <= 上の端
		case l.x == zeroRef && l.y == ref:
			v = -l.c // c >= 下の端
		default:
			continue
		}
		eq := fAndOf(leaf(lit{kind: lDiff, x: ref, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: ref, c: -v}))
		if d.solveQuiet(fAndOf(g, fix, eq)).status == solveUnsat {
			return true
		}
	}
	return false
}

func insertSorted(xs []int32, x int32) []int32 {
	out := make([]int32, 0, len(xs)+1)
	done := false
	for _, y := range xs {
		if !done && x < y {
			out = append(out, x)
			done = true
		}
		out = append(out, y)
	}
	if !done {
		out = append(out, x)
	}
	return out
}

// 値の組のうち、項目 items（一覧なら件数）を、その値に固める式。
func modelFix(b *vBlock, m *vModel, items []int32) *fNode {
	var parts []*fNode
	for _, a := range m.ints {
		if a.ref.copy != 0 || !containsInt32(items, a.ref.item) {
			continue
		}
		parts = append(parts, leaf(lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}), leaf(lit{kind: lDiff, x: zeroRef, y: a.ref, c: -a.v}))
	}
	for _, a := range m.enums {
		if a.ref.copy != 0 || !containsInt32(items, a.ref.item) {
			continue
		}
		parts = append(parts, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
	}
	if len(parts) == 0 {
		return nTrue
	}
	return fAndOf(parts...)
}

// 項目 c が、値の組の値と違うこと。値の組に c が無ければ nil。
func modelNot(b *vBlock, m *vModel, c int32) *fNode {
	it := &b.items[c]
	ref := vref{item: c, count: it.kind == vMany}
	for _, a := range m.ints {
		if a.ref == ref {
			return fOrOf(leaf(lit{kind: lDiff, x: ref, y: zeroRef, c: a.v - 1}), leaf(lit{kind: lDiff, x: zeroRef, y: ref, c: -a.v - 1}))
		}
	}
	for _, a := range m.enums {
		if a.ref == ref {
			all := uint64(1)<<uint(len(it.enum)) - 1
			return leaf(lit{kind: lEnum, x: ref, set: all &^ (1 << uint(a.v))})
		}
	}
	return nil
}

// 行の値の組で、経路が着いた after の値。「項目 to 式」は式の値、「項目 is 定数 when 条件」は条件を満たす行の値。
func (d *rowDeriver) afterVals(r *vValRow, ars []afterRef) []vAfterVal {
	if r.model == nil || len(ars) == 0 {
		return nil
	}
	vl := d.k.vl
	b := d.k.b
	p := b.prep
	// 式が読む項目のうち、行の値の組に無く、例の値で計算したもの。行に足して、列に出す
	var fromEx []int32
	// 式が読む項目のうち、行の値の組にあるもの（assume で決まった割引額）。読む項目に無ければ足して、列に出す
	var used []int32
	// 前の after が書いた値（作ったレコードの値や、同じ項目を2回足す形）。式は、行の値の組でなく、この値を読む。
	// 同じ after の中の式は、書く前の値を読む
	var prior map[int32]vAfterVal
	var val func(it *vItem, o vOperand) (int64, bool)
	val = func(it *vItem, o vOperand) (int64, bool) {
		var v int64
		switch {
		case o.arith != nil && o.arith.op == 's':
			// 一覧の合計は、行の値の組に全部の要素の値があるときだけ計算する（例の値で埋めない）。要素ごとの式の合計は、
			// 計算しない
			x, ok := elementSum(vl, r.model, o.arith.l)
			if !ok {
				return 0, false
			}
			v = x
		case o.arith != nil && o.arith.rounds():
			in := o.arith.l
			if in.arith == nil || in.arith.op != '/' {
				return 0, false
			}
			x, ok1 := val(it, in.arith.l)
			y, ok2 := val(it, in.arith.r)
			if !ok1 || !ok2 {
				return 0, false
			}
			q, ok := divValue(map[byte]uint8{'f': linkFloor, 'c': linkCeil, 'r': linkRound}[o.arith.op], x, y)
			if !ok {
				return 0, false
			}
			v = q
		case o.arith != nil:
			// 計算。項は整数（名前の解決が確かめてある）
			l, ok1 := val(it, o.arith.l)
			rr, ok2 := val(it, o.arith.r)
			if !ok1 || !ok2 {
				return 0, false
			}
			switch o.arith.op {
			case '+':
				v = l + rr
			case '-':
				v = l - rr
			case '%':
				if rr == 0 {
					return 0, false
				}
				v = l - rr*floorDiv(l, rr)
			case '/':
				return 0, false
			default:
				v = satMul(l, rr)
			}
		case o.item >= 0:
			if w, ok := prior[o.item]; ok && w.text == nil {
				v = w.v
				break
			}
			x, ok := modelInt(r.model, vref{item: o.item})
			if !ok {
				for _, a := range r.model.enums {
					if a.ref == (vref{item: o.item}) {
						x, ok = a.v, true
					}
				}
			}
			if ok && !containsInt32(used, o.item) {
				used = append(used, o.item)
			}
			if !ok && p.exHas[o.item] {
				x, ok = p.ex[o.item], true
				if !containsInt32(fromEx, o.item) {
					fromEx = append(fromEx, o.item)
				}
			}
			if !ok {
				return 0, false
			}
			v = x
		case it.kind == vEnum:
			i := indexOf(it.enum, o.lit)
			if i < 0 {
				return 0, false
			}
			return int64(i), true
		default:
			x, msg := parseConst(o.lit, it.kind, it.unit)
			if msg != "" {
				return 0, false
			}
			v = x
		}
		for _, t := range o.terms {
			n, msg := termValue(t, it.kind, it.unit)
			if msg != "" {
				return 0, false
			}
			v += n
		}
		return v, true
	}
	var out []vAfterVal
	// 文字列の項目の値。文字列の定数か、行の値の組（無ければ例の値）の、別の文字列の項目
	textVal := func(o vOperand) *string {
		if o.str != nil {
			return o.str
		}
		if o.item < 0 || o.arith != nil || len(o.terms) > 0 {
			return nil
		}
		if w, ok := prior[o.item]; ok && w.text != nil {
			return w.text
		}
		for i := range r.model.texts {
			if r.model.texts[i].item == o.item {
				if !containsInt32(used, o.item) {
					used = append(used, o.item)
				}
				return &r.model.texts[i].s
			}
		}
		// 行の値の組に無ければ、例の値を使い、行に足して列に出す（数の項目と同じ）
		if !p.texHas[o.item] {
			return nil
		}
		c := *r.model
		c.texts = append(append([]tAssign(nil), r.model.texts...), tAssign{item: o.item, s: p.tex[o.item]})
		d.formulas[&c] = d.formulas[r.model]
		r.model = &c
		r.afterReads = insertSorted(r.afterReads, o.item)
		return &p.tex[o.item]
	}
	add := func(item int32, o vOperand, record string) {
		it := &b.items[item]
		if it.kind == vText {
			if s := textVal(o); s != nil {
				out = append(out, vAfterVal{item: item, text: s, record: record})
			}
			return
		}
		if v, ok := val(it, o); ok {
			out = append(out, vAfterVal{item: item, v: v, record: record})
		}
	}
	var fix *fNode
	for _, ar := range ars {
		a := vl.blocks[ar.block].afters[ar.idx]
		done := len(out) // この after より前に書いた値の数
		if done > 0 {
			prior = make(map[int32]vAfterVal, done)
			for _, x := range out {
				prior[x.item] = x
			}
		}
		for _, t := range a.tos {
			add(t.item, t.val, t.record)
		}
		for _, is := range a.iss {
			if containsAfterItem(out[done:], is.item) || is.f == nil {
				continue
			}
			if fix == nil {
				fix = modelFix(b, r.model, r.reads)
			}
			res := d.solveQuiet(fAndOf(nonNil(d.formulas[r.model]), fix, is.f))
			if res.status != solveSat {
				continue
			}
			// 満たす行は1つ（行どうしの重なりは検査がエラーにする）
			n := len(out)
			add(is.item, is.val, "")
			if len(out) == n {
				continue
			}
			// 条件が、行の値の組では決まらない項目を読むなら（会員の種類で返却までの日数が決まる）、その項目の値を、
			// 条件を満たす値に決めて行に足す。足さないと、事後条件の値がどの値から来たかを、表から読めない
			for _, it := range nodeItems(is.f, nil) {
				if containsInt32(r.reads, it) || containsInt32(r.afterReads, it) {
					continue
				}
				if r.model.has(it) || !res.model.has(it) {
					continue
				}
				m := r.model.with(res.model, it)
				d.formulas[m] = d.formulas[r.model]
				r.model = m
				r.afterReads = insertSorted(r.afterReads, it)
				fix = nil
			}
		}
	}
	// 同じ項目を2回書いたら、後の値
	for i := len(out) - 1; i > 0; i-- {
		for j := 0; j < i; j++ {
			if out[j].item == out[i].item {
				out[j] = out[i]
				out = append(out[:i], out[i+1:]...)
				break
			}
		}
	}
	for _, it := range used {
		// 前の手順が書いた値（furumoが導く値で、準備しない）は足さない。期待値の列にある
		if r.chain != nil && r.chain.times.derived(b, vref{item: it}) {
			continue
		}
		if !containsInt32(r.reads, it) && !containsInt32(r.afterReads, it) {
			r.afterReads = insertSorted(r.afterReads, it)
		}
	}
	// 例の値で計算した項目を、行の値の組に足す。足さないと、事後条件の値がどの値から来たかを、表から読めない
	// （返金で残高が増えるとき、返金の条件は残高を読まない）
	for _, it := range fromEx {
		if r.model.has(it) || b.items[it].kind == vEnum {
			continue
		}
		c := *r.model
		c.ints = append(append([]vAssign(nil), r.model.ints...), vAssign{ref: vref{item: it}, v: p.ex[it]})
		d.formulas[&c] = d.formulas[r.model]
		r.model = &c
		r.afterReads = insertSorted(r.afterReads, it)
	}
	return out
}

func containsAfterItem(xs []vAfterVal, item int32) bool {
	for _, x := range xs {
		if x.item == item {
			return true
		}
	}
	return false
}

// 項目 item の値（整数か列挙）を持つか。一覧の写しは見ない。
func (m *vModel) has(item int32) bool {
	for _, a := range m.ints {
		if a.ref == (vref{item: item}) {
			return true
		}
	}
	for _, a := range m.enums {
		if a.ref == (vref{item: item}) {
			return true
		}
	}
	return false
}

// m に、from が持つ項目 item の値を足した写し。
func (m *vModel) with(from *vModel, item int32) *vModel {
	c := *m
	for _, a := range from.ints {
		if a.ref == (vref{item: item}) {
			c.ints = append(append([]vAssign(nil), m.ints...), a)
		}
	}
	for _, a := range from.enums {
		if a.ref == (vref{item: item}) {
			c.enums = append(append([]vAssign(nil), m.enums...), a)
		}
	}
	return &c
}

// 値の組 md の、要素の項目 o の合計。件数か、どれかの要素の値が無ければ、偽。
func elementSum(vl *valueLayer, md *vModel, o vOperand) (int64, bool) {
	if o.arith != nil || o.item < 0 || len(o.terms) > 0 || vl.items[o.item].parent < 0 {
		return 0, false
	}
	n, ok := int64(0), false
	for _, a := range md.ints {
		if a.ref.item == vl.items[o.item].parent && a.ref.count && a.ref.copy == 0 && a.ref.at == 0 {
			n, ok = a.v, true
		}
	}
	if !ok {
		return 0, false
	}
	var total int64
	for i := range n {
		v, found := modelInt(md, vref{item: o.item, copy: int16(i + 1)})
		if !found {
			return 0, false
		}
		total += v
	}
	return total, true
}
