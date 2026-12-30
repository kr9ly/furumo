package model

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// 同じ操作の中で、after が変えた値を、あとの分岐が読む。
//
// 1つの経路の分岐と after を、経路の順に並べる。after のあとの分岐の条件は、after の式を代入して、操作を始める前の値の条件に
// 書き直す（「数 to 数 - 1」のあとの「数 is 0」は「数 - 1 is 0」）。値の時点（valtime.go）は増やさない。始める前の値の1組で解く。
// after が書く項目を、あとの分岐が読まなければ、条件は変わらない。
//
// 代入できるのは、等式にできる after（「項目 to 式」の eqOK、「項目 is 値 when 条件」の eqOK）だけ。等式にできない after が
// 書いた項目を、あとの分岐が読むときは、代入せず、いままでどおり始める前の値で解く（呼ぶ側が理由を出す）。

// 分岐より前に着いた after の並びの表。pathHit.sub が番号で指す。経路を読む処理は並行に走りうるので、鎖で守る。
type subTable struct {
	mu   sync.Mutex
	list [][]afterRef
	idx  map[string]int32
	// 代入した葉の、代入の前の葉（0番は使わない）
	provs []litProv
	// 件数のずれの並び（pathHit.shift が指す。valshift.go）。0番は使わない
	shifts   [][]countShift
	shiftIdx map[string]int32
	// 代入した分岐の条件（同じ分岐の式を、何度も代入しない）
	done map[substKey]*fNode
}

type substKey struct {
	sub   int32
	shift int32
	point int32
	dests uint64
	row   bool // 行の導出の式（priority の否定を足したもの）
	b     *vBlock
}

// 代入した葉の、代入の前の葉と、その値を変えた after（文に「（「…」のあと）」と添える）。
type litProv struct {
	x, y  vref
	c     int64
	after afterRef
	// 空でなければ、after の代入でなく、集合を変える前の件数の葉。件数の名前の前に付ける語
	before string
	// before の葉が集合の中の条件なら、その集合の項目の番号に1を足したもの。そうでなければ0
	coll  int32
	point int32 // 代入した条件の分岐点（同値パーティションと突き合わせるとき、別の判断の点と分ける）
}

func (st *subTable) addProv(p litProv) int32 {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.provs) == 0 {
		st.provs = []litProv{{}}
	}
	st.provs = append(st.provs, p)
	return int32(len(st.provs) - 1)
}

func (st *subTable) prov(n int32) litProv {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.provs[n]
}

// 並び ars の番号（1から）。
func (st *subTable) intern(ars []afterRef) int32 {
	var b strings.Builder
	for _, ar := range ars {
		fmt.Fprintf(&b, "%d.%d,", ar.block, ar.idx)
	}
	key := b.String()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.idx == nil {
		st.idx = map[string]int32{}
		st.list = [][]afterRef{nil}
	}
	if n, ok := st.idx[key]; ok {
		return n
	}
	n := int32(len(st.list))
	st.list = append(st.list, ars)
	st.idx[key] = n
	return n
}

func (st *subTable) at(n int32) []afterRef {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.list[n]
}

// 経路の分岐の並び hits に、その前に着いた after の並び（sub）を付ける。afterPos は、着いた after ごとの、その after より前の分岐の数。
// after が書く項目を、分岐の条件が読まないなら（after の式が、前の after の書いた項目を読むときは、その項目も）、付けない。
// 付けない経路の分岐は、いままでと同じ値（sub が0）になる。
func (vl *valueLayer) markSubs(hits []pathHit, reached []afterRef, afterPos []int) {
	if len(reached) == 0 {
		return
	}
	root := func(it int32) int32 {
		if it >= 0 && int(it) < len(vl.items) {
			if p := vl.items[it].parent; p >= 0 {
				return p
			}
		}
		return it
	}
	for i, h := range hits {
		var before []afterRef
		for ai, ar := range reached {
			if afterPos[ai] <= i {
				before = append(before, ar)
			}
		}
		if len(before) == 0 {
			continue
		}
		reads := map[int32]bool{}
		for _, r := range vl.points[h.point].rows {
			if r.expr != nil {
				for _, it := range vl.readsOf(r.expr) {
					reads[root(it)] = true
				}
			}
		}
		rel := false
		for j := len(before) - 1; j >= 0; j-- {
			a := vl.blocks[before[j].block].afters[before[j].idx]
			w := false
			for _, t := range a.tos {
				w = w || reads[root(t.item)]
			}
			for _, is := range a.iss {
				w = w || reads[root(is.item)]
			}
			if !w {
				continue
			}
			rel = true
			for _, t := range a.tos {
				walkOperands(vl, &vExpr{kind: exCompare, l: t.val, r: vOperand{item: -1}}, func(o vOperand) {
					if o.item >= 0 {
						reads[root(o.item)] = true
					}
				})
			}
			for _, is := range a.iss {
				if is.expr != nil {
					for _, it := range vl.readsOf(is.expr) {
						reads[root(it)] = true
					}
				}
			}
		}
		if !rel {
			continue
		}
		hits[i].sub = vl.subs.intern(before)
	}
}

// 分岐 h の条件 f を、h の前に着いた after を代入した式にする。代入できなければ f のまま。
// row は、行の導出の式（priority の否定を足したもの）か。同じ分岐の式は、1回だけ代入する。
func (k *vChecker) substHit(h pathHit, f *fNode, row bool) *fNode {
	if h.sub == 0 && h.shift == 0 || f == nil {
		return f
	}
	st := k.vl.subs
	key := substKey{sub: h.sub, shift: h.shift, point: h.point, dests: h.dests, row: row, b: k.b}
	st.mu.Lock()
	g, ok := st.done[key]
	st.mu.Unlock()
	if ok {
		return g
	}
	g = f
	if h.sub != 0 {
		g, _ = k.substAftersAt(f, st.at(h.sub), h.point)
	}
	if h.shift != 0 {
		g = k.shiftCounts(g, st.shiftsAt(h.shift), h.point)
	}
	st.mu.Lock()
	if st.done == nil {
		st.done = map[substKey]*fNode{}
	}
	st.done[key] = g
	st.mu.Unlock()
	return g
}

// 経路の分岐のうち、前に着いた after を代入できなかったものの、その after。無ければ nil。
func (k *vChecker) hitsBad(hits []pathHit) *afterRef {
	for _, h := range hits {
		if h.sub == 0 {
			continue
		}
		pt := k.vl.points[h.point]
		var ors []*fNode
		for _, c := range k.conds(pt) {
			if c.f != nil {
				ors = append(ors, c.f)
			}
		}
		if len(ors) == 0 {
			continue
		}
		if _, bad := k.substAftersBad(fOrOf(ors...), k.vl.subs.at(h.sub)); bad != nil {
			return bad
		}
	}
	return nil
}

// 分岐の条件 f に、前に着いた after を、新しいものから順に代入する。変わらなければ f をそのまま返す。
// 代入できない after が書いた項目を読むときは、ok が偽（f をそのまま返す）。
func (k *vChecker) substAfters(f *fNode, before []afterRef) (*fNode, bool) {
	g, bad := k.substAftersBad(f, before)
	return g, bad == nil
}

// substAfters と同じもの。代入できなかった after を返す（できれば nil）。
func (k *vChecker) substAftersBad(f *fNode, before []afterRef) (*fNode, *afterRef) {
	return k.substAftersAt(f, before, -1)
}

// substAftersBad と同じもの。point は、条件の分岐点（代入した葉に覚える）。
func (k *vChecker) substAftersAt(f *fNode, before []afterRef, point int32) (*fNode, *afterRef) {
	vl := k.vl
	out := f
	for i := len(before) - 1; i >= 0; i-- {
		a := vl.blocks[before[i].block].afters[before[i].idx]
		g, ok := k.substAfter(out, a, before[i], point)
		if !ok {
			ar := before[i]
			return f, &ar
		}
		out = g
	}
	return out, nil
}

// after a の結果のあとの値で書いた式 n を、a の前の値の式にする。
func (k *vChecker) substAfter(n *fNode, a *vAfter, ar afterRef, point int32) (*fNode, bool) {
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
	out := k.substTos(n, a, ar, point, &ok)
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
		set := k.substTos(out, one, ar, point, &ok)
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
func (k *vChecker) substTos(n *fNode, a *vAfter, ar afterRef, point int32, ok *bool) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		changed := false
		for i, c := range n.kids {
			ks[i] = k.substTos(c, a, ar, point, ok)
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
	if a.born != nil {
		g, ok2 := k.substBorn(n, a)
		if !ok2 {
			*ok = false
		}
		return g
	}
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
	// 代入の前の葉を覚える（すでに代入した葉なら、いちばん前の葉と、いちばん新しい after のまま）
	sub, subAt := l.sub, l.subAt
	if sub == 0 {
		sub = k.vl.subs.addProv(litProv{x: l.x, y: l.y, c: l.c, after: ar, point: point})
		subAt = ar.block<<16 | ar.idx + 1
	}
	return leaf(lit{kind: lDiff, x: x, y: y, c: c, ops: (&compiler{b: k.b}).opsOf(x, y), sub: sub, subAt: subAt})
}

// 作成の値を、葉 n に代入する。代入の前の葉は覚えない（前の葉は、まだ無いレコードの項目を言うので、文にしない）。
// 作成のあとの after を代入した葉（前の葉を覚えている）は、そのまま前の葉の文にする。ただし、その after が条件で値を
// 変えないなら、作成の値を代入した葉の文にする。
// 代入できるのは、値が定数か、1つの項目（と足す数）のとき。計算（「ポイントの2倍」の補助の項目）は、定数にまとまるときだけ
func (k *vChecker) substBorn(n *fNode, a *vAfter) (*fNode, bool) {
	l := n.lit
	toOf := func(it int32) *vAfterTo {
		for i := range a.tos {
			if a.tos[i].item == it {
				return &a.tos[i]
			}
		}
		return nil
	}
	written := func(items []int32) bool {
		return slices.ContainsFunc(items, func(it int32) bool { return toOf(it) != nil })
	}
	if l.kind == lEnum {
		if t := toOf(l.x.item); t != nil {
			if !t.eqOK || t.eqRef != zeroRef {
				return n, false
			}
			if l.set&(1<<uint(t.eqC)) != 0 {
				return nTrue, true
			}
			return nFalse, true
		}
	}
	if l.kind != lDiff {
		return n, !written(nodeItems(n, nil))
	}
	// 項 r を、作成の値にする。r = 返す項 + 返す定数
	value := func(r vref) (vref, int64, bool) {
		if r.item < 0 || r.count {
			return r, 0, true
		}
		if t := toOf(r.item); t != nil {
			return t.eqRef, t.eqC, t.eqOK
		}
		aux := k.vl.items[r.item].aux
		if aux == 0 || !written(k.vl.links[aux-1].ops) {
			return r, 0, true
		}
		ln := &k.vl.links[aux-1]
		if ln.kind != linkSum {
			return r, 0, false
		}
		sum := ln.c
		for _, tm := range ln.ts {
			t := toOf(tm.ref.item)
			if t == nil || !t.eqOK || t.eqRef != zeroRef {
				return r, 0, false
			}
			sum += tm.k * t.eqC
		}
		return zeroRef, sum, true
	}
	x, dx, okx := value(l.x)
	y, dy, oky := value(l.y)
	if !okx || !oky {
		return n, false
	}
	if x == l.x && y == l.y && dx == 0 && dy == 0 {
		return n, !written(l.ops)
	}
	c := l.c - dx + dy
	if x == y {
		if c >= 0 {
			return nTrue, true
		}
		return nFalse, true
	}
	sub, subAt := l.sub, l.subAt
	if sub != 0 && !k.condAfter(k.vl.subs.prov(sub).after) {
		sub, subAt = 0, 0
	}
	return leaf(lit{kind: lDiff, x: x, y: y, c: c, ops: (&compiler{b: k.b}).opsOf(x, y), sub: sub, subAt: subAt}), true
}

// after ar が、条件で値が変わる代入を持つか。
func (k *vChecker) condAfter(ar afterRef) bool {
	return len(k.vl.blocks[ar.block].afters[ar.idx].iss) > 0
}

// 代入した葉の比べる式の点 a（x - y = c）を、代入の前の葉の点にする。after は、値を変えた after。代入していなければ ok が偽。
// 代入は x を r + e に置き換えるだけなので、点のずれ（c と葉の定数の差）は、前の葉でも同じ。
// before が空でなければ、after の代入でなく、集合を変える前の件数の葉で、after は無い。
func (vl *valueLayer) origAtomBefore(a vAtom) string {
	if a.l.sub == 0 || vl.subs == nil {
		return ""
	}
	return vl.subs.prov(a.l.sub).before
}

func (vl *valueLayer) origAtom(a vAtom, c int64) (vAtom, int64, afterRef, bool) {
	if a.l.sub == 0 || vl.subs == nil {
		return a, c, afterRef{}, false
	}
	p := vl.subs.prov(a.l.sub)
	o := a
	o.l = lit{kind: lDiff, x: p.x, y: p.y, c: p.c}
	if p.coll != 0 {
		o.quant = p.coll - 1
	}
	return o, p.c + (c - a.l.c), p.after, true
}

// 代入した葉の、条件の分岐点。代入していなければ -1。
func (vl *valueLayer) substPoint(l lit) int32 {
	if l.sub == 0 || vl.subs == nil {
		return -1
	}
	return vl.subs.prov(l.sub).point
}

// after ごとに、呼び出しの名前を入れる（解いたあとは読むだけ）。
func (m *Model) labelAfters() {
	if m.vals == nil {
		return
	}
	for _, b := range m.vals.blocks {
		for _, a := range b.afters {
			// create の値の項目には、呼び出しの名前が無いので、前置きを添えない
			if a.born == nil {
				a.label = m.afterLabel(a)
			}
		}
	}
}
