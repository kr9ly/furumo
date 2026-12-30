package model

// 手順をまたぐ値の時点（E2Eのテストデータ）。
//
// E2Eテストでは、setup で行ったシナリオと、導いた手順が、ユースケースのトリガーより前に entry を呼び、after が値を書く。
// 前の手順の after が書いた値を、後ろの手順の値として使うために、項目の値を時点ごとの変数にする。
// 変数の参照（vref）の at が時点で、ユースケースのトリガーが読む値が0、前の手順は、さかのぼって -1、-2、…。
// 時点 t の手順は、時点 t の値と、時点 t の入れる値を読み、after の結果を時点 t+1 の値に書く。
//
// 書かれない区間は、1つの変数にまとめる。変数の時点は、その区間の最後の時点。だから、トリガーの時点の値は、いつも at が0で、
// 前の手順が値を書かないテストケースは、いままでと同じ変数だけを使う。
//
// データソースごとの時点:
//   - entity の項目: 書かれるまで同じ変数。書かれたら新しい変数
//   - 入れる値（by）、呼び出しの項目、assume に書いた state の値: 手順ごとに別の変数
//   - environment の項目と bound: テストケースの中で1つ（いつも at が0）
//   - 一覧の中の項目: 一覧のデータソースに従う
//   - 補助の項目: 置き換える先の時点のまま（つながりの項を、同じ時点に置き換える）
//
// 時点の表は、テストケースとまとまりごとに作り、解く処理に渡す。Model には書かない。

// 項目の時点の種類。
const (
	timeState uint8 = iota // 書かれるまで同じ変数
	timeStep               // 手順ごとに別の変数
	timeConst              // テストケースの中で1つ
	timeAux                // 補助の項目
)

// テストケース1つの時点の表。
type vTimes struct {
	first int8 // いちばん前の時点（最初の値を読む時点）
	// 書かれる項目ごとの、区間の最後の時点（小さい順。最後は0）。無い項目は、区間が1つ（最後は0）
	ends map[int32][]int8
	// 手順ごとに別の変数にする entity の項目（同じ種類の entity の記録が決まらないもの）
	stepItems map[int32]bool
	// 同じ操作の経路の時点を、その操作の最初の経路の時点に寄せる表（入れる値は、操作1つで1回入れる）。無ければ寄せない
	opAt map[int8]int8
}

// 項目の時点の種類。
func (tm *vTimes) kind(b *vBlock, item int32) uint8 {
	it := &b.items[item]
	if it.aux > 0 {
		return timeAux
	}
	if it.parent >= 0 {
		item = it.parent
		it = &b.items[item]
	}
	if tm.stepItems[item] {
		return timeStep
	}
	if it.bound {
		return timeConst
	}
	switch it.src {
	case srcEnv, srcSystem:
		return timeConst
	case srcBy, srcCall, srcState:
		return timeStep
	}
	return timeState
}

// 入れる値（by）の項目か。一覧の中の項目は、一覧のデータソースに従う。
func (tm *vTimes) input(b *vBlock, item int32) bool {
	if p := b.items[item].parent; p >= 0 {
		item = p
	}
	return !tm.stepItems[item] && b.items[item].src == srcBy
}

// 時点0で書いた参照 r を、時点 at の値の変数にする。
func (tm *vTimes) ref(b *vBlock, r vref, at int8) vref {
	if r.item < 0 {
		return r
	}
	switch tm.kind(b, r.item) {
	case timeAux:
		r.at = at
	case timeStep:
		r.at = at
		if a, ok := tm.opAt[at]; ok && tm.input(b, r.item) {
			r.at = a
		}
	case timeConst:
		r.at = 0
	default:
		r.at = 0
		item := r.item
		if p := b.items[item].parent; p >= 0 {
			item = p
		}
		for _, e := range tm.ends[item] {
			if e >= at {
				r.at = e
				break
			}
		}
	}
	return r
}

// 変数 r が値を表す時点の区間 [lo, hi]。
func (tm *vTimes) span(b *vBlock, r vref) (lo, hi int8) {
	if r.item < 0 {
		return tm.first, 0
	}
	switch tm.kind(b, r.item) {
	case timeAux, timeStep:
		return r.at, r.at
	case timeConst:
		return tm.first, 0
	}
	item := r.item
	if p := b.items[item].parent; p >= 0 {
		item = p
	}
	lo = tm.first
	for _, e := range tm.ends[item] {
		if e >= r.at {
			break
		}
		lo = e + 1
	}
	return lo, r.at
}

// 変数 r が、前の手順が書いた値か（区間が、いちばん前の時点より後から始まる entity の項目）。
func (tm *vTimes) derived(b *vBlock, r vref) bool {
	if r.item < 0 || tm.kind(b, r.item) != timeState {
		return false
	}
	lo, _ := tm.span(b, r)
	return lo > tm.first
}

// 時点0で書いた葉を、時点 at の葉にする。
func (tm *vTimes) shiftLit(b *vBlock, l lit, at int8) lit {
	switch l.kind {
	case lDiff, lEnum:
		l.x, l.y = tm.ref(b, l.x, at), tm.ref(b, l.y, at)
	}
	return l
}

// 時点0で書いた式を、時点 at の式にする。中身の分からない条件と一覧の条件は、時点を持たないので、そのまま。
func (tm *vTimes) shiftNode(b *vBlock, n *fNode, at int8) *fNode {
	switch n.op {
	case fLit:
		l := tm.shiftLit(b, n.lit, at)
		if l.x == n.lit.x && l.y == n.lit.y {
			return n
		}
		return leaf(l)
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		changed := false
		for i, k := range n.kids {
			ks[i] = tm.shiftNode(b, k, at)
			changed = changed || ks[i] != k
		}
		if !changed {
			return n
		}
		return &fNode{op: n.op, kids: ks}
	}
	return n
}

// 変数 r の範囲の葉 l（時点0で書いたもの）を、r が値を表す区間の時点ごとに足す。同じ葉になる時点は1回だけ。
func (s *tsolver) timeRanges(st *tstate, r vref, l lit) bool {
	lo, hi := s.times.span(s.b, r)
	var done [][2]vref
	for t := hi; t >= lo; t-- {
		x, y := s.times.ref(s.b, l.x, t), s.times.ref(s.b, l.y, t)
		if l.x.item == r.item {
			x = r
		}
		if l.y.item == r.item {
			y = r
		}
		seen := false
		for _, d := range done {
			if d == [2]vref{x, y} {
				seen = true
			}
		}
		if seen {
			continue
		}
		done = append(done, [2]vref{x, y})
		if !s.addDiff(st, x, y, l.c) {
			return false
		}
		if t == lo {
			break
		}
	}
	return true
}

// 時点 at の手順が着いた after の「項目 to 式」を、時点 at+1 の項目の値との等式にする。等式にできない式は nil。
func (tm *vTimes) afterEqNode(b *vBlock, t *vAfterTo, at int8) *fNode {
	if b.items[t.item].kind == vEnum {
		return tm.afterEnumNode(b, t.item, t.val, at)
	}
	if !t.eqOK {
		return nil
	}
	x := tm.ref(b, vref{item: t.item}, at+1)
	v := tm.ref(b, t.eqRef, at)
	ops := (&compiler{b: b}).opsOf(x, v)
	return fAndOf(leaf(lit{kind: lDiff, x: x, y: v, c: t.eqC, ops: ops}), leaf(lit{kind: lDiff, x: v, y: x, c: -t.eqC, ops: ops}))
}

// 列挙の項目 item の、結果のあとの値が val（値の名前か、ほかの列挙の項目）であることの式。ほかの形なら nil。
// 列挙の等式は、値の代入（valsubst.go）には使わないので、eqOK は偽のままにしてある。
func (tm *vTimes) afterEnumNode(b *vBlock, item int32, val vOperand, at int8) *fNode {
	it := &b.items[item]
	if val.count || val.arith != nil || len(val.terms) > 0 {
		return nil
	}
	x := tm.ref(b, vref{item: item}, at+1)
	value := func(r vref, v int) *fNode { return leaf(lit{kind: lEnum, x: r, set: 1 << uint(v)}) }
	if val.item < 0 {
		v := indexOf(it.enum, val.lit)
		if v < 0 {
			return nil
		}
		return value(x, v)
	}
	src := &b.items[val.item]
	if src.kind != vEnum {
		return nil
	}
	y := tm.ref(b, vref{item: val.item}, at)
	var parts []*fNode
	// 書く値の名前ごとに、「書く値がその名前なら、あとの値もその名前」。書く値は、必ずどれか1つになる
	for j, name := range src.enum {
		v := indexOf(it.enum, name)
		if v < 0 {
			return nil
		}
		parts = append(parts, fOrOf(negNode(value(y, j), b), value(x, v)))
	}
	return fAndOf(parts...)
}
