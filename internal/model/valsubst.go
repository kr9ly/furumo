package model

// 同じ操作の中で、after が変えた値を、あとの分岐が読む。
//
// 1つの経路の分岐と after を、経路の順に並べる。after のあとの分岐の条件は、after の式を代入して、操作を始める前の値の条件に
// 書き直す（「数 to 数 - 1」のあとの「数 is 0」は「数 - 1 is 0」）。値の時点（valtime.go）は増やさない。始める前の値の1組で解く。
// after が書く項目を、あとの分岐が読まなければ、条件は変わらない。
//
// 代入できるのは、等式にできる after（「項目 to 式」の eqOK、「項目 is 値 when 条件」の eqOK）だけ。等式にできない after が
// 書いた項目を、あとの分岐が読むときは、代入せず、いままでどおり始める前の値で解く（呼ぶ側が理由を出す）。

// 経路1本の、分岐ごとの、その前に着いた after。afters[i] は hits[i] より前に着いた after（経路の順）。
type pathOrder struct {
	afters [][]afterRef
}

// 分岐の並び hits と、着いた after の並び reached と、after ごとの「その after より前の分岐の数」から、分岐ごとの前の after を作る。
// どの分岐の前にも after が無ければ nil。
func orderOf(hits []pathHit, reached []afterRef, afterPos []int) *pathOrder {
	if len(reached) == 0 {
		return nil
	}
	var po *pathOrder
	for i := range hits {
		var before []afterRef
		for ai, ar := range reached {
			if afterPos[ai] <= i {
				before = append(before, ar)
			}
		}
		if len(before) == 0 {
			continue
		}
		if po == nil {
			po = &pathOrder{afters: make([][]afterRef, len(hits))}
		}
		po.afters[i] = before
	}
	return po
}

// 分岐の条件 f に、前に着いた after を、新しいものから順に代入する。変わらなければ f をそのまま返す。
// 代入できない after が書いた項目を読むときは、ok が偽（f をそのまま返す）。
func (k *vChecker) substAfters(f *fNode, before []afterRef) (*fNode, bool) {
	vl := k.vl
	out := f
	for i := len(before) - 1; i >= 0; i-- {
		a := vl.blocks[before[i].block].afters[before[i].idx]
		g, ok := k.substAfter(out, a)
		if !ok {
			return f, false
		}
		out = g
	}
	return out, true
}

// after a の結果のあとの値で書いた式 n を、a の前の値の式にする。
func (k *vChecker) substAfter(n *fNode, a *vAfter) (*fNode, bool) {
	if len(a.tos) == 0 && len(a.iss) == 0 {
		return n, true
	}
	// 書く項目（一覧の中の項目は、一覧）
	writes := map[int32]bool{}
	for _, t := range a.tos {
		writes[k.rootItem(t.item)] = true
	}
	for _, is := range a.iss {
		writes[k.rootItem(is.item)] = true
	}
	reads := false
	for _, it := range nodeItems(n, nil) {
		reads = reads || writes[k.rootItem(it)]
	}
	if !reads {
		return n, true
	}
	ok := true
	out := k.substTos(n, a, &ok)
	if !ok {
		return n, false
	}
	for i := range a.iss {
		is := &a.iss[i]
		if !containsInt32(nodeItems(out, nil), is.item) {
			continue
		}
		if !is.eqOK || is.f == nil || k.vl.items[is.item].parent >= 0 {
			return n, false
		}
		t := &vAfterTo{item: is.item, eqRef: is.eqRef, eqC: is.eqC, eqOK: true}
		one := &vAfter{tos: []vAfterTo{*t}}
		set := k.substTos(out, one, &ok)
		if !ok {
			return n, false
		}
		// 条件が成り立てば値、成り立たなければ前の値のまま
		out = fOrOf(fAndOf(is.f, set), fAndOf(negNode(is.f, k.b), out))
	}
	return out, true
}

// 項目の元の項目（一覧の中の項目は一覧）。
func (k *vChecker) rootItem(it int32) int32 {
	if it >= 0 && int(it) < len(k.vl.items) {
		if p := k.vl.items[it].parent; p >= 0 {
			return p
		}
	}
	return it
}

// 「項目 to 式」を、葉ごとに同時に代入する（1つの after の中の to は、どれも前の値を読む）。
func (k *vChecker) substTos(n *fNode, a *vAfter, ok *bool) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		changed := false
		for i, c := range n.kids {
			ks[i] = k.substTos(c, a, ok)
			changed = changed || ks[i] != c
		}
		if !changed {
			return n
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fLit:
	default:
		return n
	}
	l := n.lit
	toOf := func(r vref) *vAfterTo {
		if r.item < 0 {
			return nil
		}
		for i := range a.tos {
			if a.tos[i].item == r.item {
				return &a.tos[i]
			}
		}
		return nil
	}
	writesAny := func(items []int32) bool {
		for _, it := range items {
			for _, t := range a.tos {
				if k.rootItem(t.item) == k.rootItem(it) {
					return true
				}
			}
		}
		return false
	}
	if l.kind != lDiff {
		// 列挙、中身の分からない条件、一覧の条件は、代入できない
		if writesAny(nodeItems(n, nil)) {
			*ok = false
		}
		return n
	}
	tx, ty := toOf(l.x), toOf(l.y)
	if tx == nil && ty == nil {
		// 補助の項目が、書いた項目をたどる
		if l.ops != nil && writesAny(l.ops) {
			*ok = false
		}
		return n
	}
	for _, t := range []*vAfterTo{tx, ty} {
		if t != nil && (!t.eqOK || k.vl.items[t.item].parent >= 0 || l.x.count || l.y.count) {
			*ok = false
			return n
		}
	}
	// x - y <= c。x = r + e なら r - y <= c - e。y = r + e なら x - r <= c + e
	x, y, c := l.x, l.y, l.c
	if tx != nil {
		x, c = tx.eqRef, c-tx.eqC
	}
	if ty != nil {
		y, c = ty.eqRef, c+ty.eqC
	}
	return leaf(lit{kind: lDiff, x: x, y: y, c: c, ops: (&compiler{b: k.b}).opsOf(x, y)})
}

// 経路の分岐の条件を、前に着いた after を代入した式にする。代入できない分岐があれば、bad が真（その分岐は代入しない）。
func (k *vChecker) pathFormulaOrdered(hits []pathHit, conds [][]vDestCond, po *pathOrder) (f *fNode, bad bool) {
	if po == nil {
		return k.pathFormula(hits, conds), false
	}
	var parts []*fNode
	var blocks []int32
	for i, h := range hits {
		g := k.hitFormula(h, conds)
		if g == nil {
			continue
		}
		if before := po.afters[i]; len(before) > 0 {
			s, ok := k.substAfters(g, before)
			bad = bad || !ok
			g = s
		}
		parts = append(parts, g)
		blocks = appendUnique(blocks, k.vl.points[h.point].block)
	}
	for _, bi := range blocks {
		if a := k.vl.blocks[bi].ownAsm; a != nil {
			parts = append(parts, a)
		}
	}
	if len(parts) == 0 {
		return nil, bad
	}
	return fAndOf(parts...), bad
}
