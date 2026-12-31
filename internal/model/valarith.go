package model

import (
	"fmt"
	"math/bits"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// 計算を含む比べる式（和、差、定数倍、積）。
//
// 式の中の和と積の項に、名前の無い補助の項目を割り当てる。比べる式そのものは、補助の項目との差の制約（lDiff）にする。
// 補助の項目と、その元の項目との関係（つながり。s = x + y、p = x × y）は、差の制約の表に入らない。
// 解く部分は、表で矛盾しなかった枝の葉で、つながりを区間の伝播と分割で扱う（valtheory.go の atLeaf）。
//
// 計算の無い比べる式は、ここを通らない（いままでの葉のまま）。x - y と定数の足し引きは、補助の項目にしない。
// 同じ項（同じ項目、同じ係数）は、値の層の全体で、同じ補助の項目にする。
//
// 補助の項目は、並行でない準備（compileValues）で全部作る。そのあと（auxFrozen）は、同じつながりを引くだけで、足さない。

const (
	linkSum     uint8 = iota // res = Σ k·ref + c
	linkMul                  // res = ts[0].ref × ts[1].ref
	linkFloor                // res = floor(x / y)。x は ts[0].ref。y は ts[1].ref か、定数 c（ts が1つのとき）
	linkCeil                 // res = ceil(x / y)
	linkRound                // res = round(x / y)。0.5 は大きいほうへ
	linkListSum              // res = 一覧 many の要素ごとの Σ k·ref + c の合計。件数が決まった枝で、写しの和（動的なつながり）にする
)

func isDivLink(kind uint8) bool { return kind >= linkFloor && kind <= linkRound }

// 端数の扱いを書いた割り算の値。y が0なら ok が偽（値が無い）。
func divValue(kind uint8, x, y int64) (int64, bool) {
	if y == 0 {
		return 0, false
	}
	switch kind {
	case linkFloor:
		return floorDiv(x, y), true
	case linkCeil:
		return ceilDiv(x, y), true
	}
	// round: floor(x / y + 1/2) = floor((2x + y) / 2y)
	return floorDiv(satAdd(satMul(2, x), y), satMul(2, y)), true
}

type linTerm struct {
	ref vref
	k   int64
}

// 補助の項目のつながり。
type vLink struct {
	kind uint8
	res  int32
	ts   []linTerm
	c    int64
	// つながりからたどれる、補助でない項目の番号
	ops []int32
	// linkListSum の一覧の番号。ほかは使わない
	many int32
	// 割り算の端数の切り替わりの点（テストデータが、境界の点として出す）。ほかはnil
	ends []vAtom
}

// 1次の形。Σ k·ref + c。ref は、項目か補助の項目。
type linForm struct {
	ts []linTerm
	c  int64
}

// 係数の大きさの上限。超えたら、エラーにする。
const maxCoef = int64(1) << 40

func (f linForm) scale(k int64) (linForm, bool) {
	out := linForm{c: f.c * k}
	if absI(f.c) > maxCoef || absI(k) > maxCoef {
		return out, false
	}
	for _, t := range f.ts {
		out.ts = append(out.ts, linTerm{ref: t.ref, k: t.k * k})
		if absI(t.k*k) > maxCoef {
			return out, false
		}
	}
	return out.norm(), true
}

func (f linForm) add(g linForm, sign int64) linForm {
	out := linForm{c: f.c + sign*g.c}
	out.ts = append(out.ts, f.ts...)
	for _, t := range g.ts {
		out.ts = append(out.ts, linTerm{ref: t.ref, k: sign * t.k})
	}
	return out.norm()
}

// 同じ項をまとめ、係数0の項を除き、項目の順に並べる。
func (f linForm) norm() linForm {
	sort.SliceStable(f.ts, func(i, j int) bool { return refLess(f.ts[i].ref, f.ts[j].ref) })
	var out []linTerm
	for _, t := range f.ts {
		if n := len(out); n > 0 && out[n-1].ref == t.ref {
			out[n-1].k += t.k
			continue
		}
		out = append(out, t)
	}
	kept := out[:0]
	for _, t := range out {
		if t.k != 0 {
			kept = append(kept, t)
		}
	}
	f.ts = kept
	return f
}

func absI(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// 項が計算を含むか。
func (o vOperand) hasArith() bool { return o.arith != nil }

// 計算の項に出る項目（定数を除く）を、順に渡す。
func walkArith(o vOperand, f func(vOperand)) {
	if o.arith != nil {
		walkArith(o.arith.l, f)
		if !o.arith.unary() {
			walkArith(o.arith.r, f)
		}
		return
	}
	f(o)
}

// 端数の扱いを書いた割り算（floor、ceil、round）か。r を使わない。
func (a *vArith) rounds() bool { return a.op == 'f' || a.op == 'c' || a.op == 'r' }

// 項を1つだけ持つ計算（端数の扱いを書いた割り算と、一覧の合計）か。
func (a *vArith) unary() bool { return a.rounds() || a.op == 's' }

// 計算の項の葉を渡す。一覧の合計の中には入らない（合計の中は、合計の式が調べる）。
func walkArithOuter(o vOperand, f func(vOperand)) {
	if o.arith != nil {
		if o.arith.op == 's' {
			return
		}
		walkArithOuter(o.arith.l, f)
		if !o.arith.unary() {
			walkArithOuter(o.arith.r, f)
		}
		return
	}
	f(o)
}

// 計算を含む比べる式を、葉に直す。l op r。quant は any か all（一覧の要素の比較）。
func (c *compiler) arithCompare(op string, l, r vOperand, quant string) *fNode {
	bad := false
	walkArithOuter(l, func(o vOperand) { bad = bad || !c.arithLeaf(o, quant) })
	walkArithOuter(r, func(o vOperand) { bad = bad || !c.arithLeaf(o, quant) })
	if bad {
		return nTrue
	}
	lf, ok1 := c.lin(l)
	rf, ok2 := c.lin(r)
	if !ok1 || !ok2 {
		return nTrue
	}
	d := lf.add(rf, -1) // l - r op 0
	if len(d.ts) == 0 {
		c.errf("a condition compares an item with something. both sides are constants after the calculation")
		return nTrue
	}
	s := linForm{ts: d.ts}
	neg, _ := s.scale(-1)
	switch op {
	case "<=":
		return c.linLeq(s, -d.c)
	case "<":
		return c.linLeq(s, -d.c-1)
	case ">=":
		return c.linLeq(neg, d.c)
	case ">":
		return c.linLeq(neg, d.c-1)
	case "is":
		return fAndOf(c.linLeq(s, -d.c), c.linLeq(neg, d.c))
	case "is not":
		return fOrOf(c.linLeq(s, -d.c-1), c.linLeq(neg, d.c-1))
	}
	c.errf("unknown comparison %q", op)
	return nTrue
}

// 計算の項の1つが、計算に使えるか。整数の項目、一覧の件数、数の定数だけ。
func (c *compiler) arithLeaf(o vOperand, quant string) bool {
	if o.str != nil {
		c.errf("%q is a string. a calculation takes int items, counts, and numbers", *o.str)
		return false
	}
	it := c.itemOf(o)
	if it == nil {
		if o.item <= -2 {
			return true
		}
		if _, msg := parseConst(o.lit, vInt, ""); msg != "" {
			c.errf("%q is not a number. a calculation takes int items, counts, and numbers", o.lit)
			return false
		}
		return true
	}
	if o.count {
		return true
	}
	if it.kind != vInt {
		c.errf("%q is %s. a calculation takes int items, counts, and numbers", it.name, kindName(it.kind, it.unit))
		return false
	}
	if it.parent >= 0 && quant == "" && c.inQuant == 0 {
		c.errf("%q is an item of many %q. compare it with any or all", it.name, c.b.items[it.parent].name)
		return false
	}
	return true
}

// 項を1次の形に直す。積は、補助の項目にする。
func (c *compiler) lin(o vOperand) (linForm, bool) {
	var f linForm
	switch {
	case o.arith != nil && o.arith.op == 's':
		var ok bool
		if f, ok = c.sumForm(o.arith.l); !ok {
			return f, false
		}
	case o.arith != nil && o.arith.rounds():
		in := o.arith.l
		if in.arith == nil || in.arith.op != '/' || len(in.terms) > 0 {
			c.errf("%s(…) takes a division. write it as %s(x / y)", roundName(o.arith.op), roundName(o.arith.op))
			return f, false
		}
		var ok bool
		if f, ok = c.divForm(map[byte]uint8{'f': linkFloor, 'c': linkCeil, 'r': linkRound}[o.arith.op], in.arith.l, in.arith.r); !ok {
			return f, false
		}
	case o.arith != nil && o.arith.op == '/':
		c.errf("write how to round the result of the division: floor(…), ceil(…), or round(…)")
		return f, false
	case o.arith != nil && o.arith.op == '%':
		// x % y = x - y × floor(x / y)。結果は0から y - 1（y が正のとき）
		a, ok1 := c.lin(o.arith.l)
		b, ok2 := c.lin(o.arith.r)
		q, ok3 := c.divForm(linkFloor, o.arith.l, o.arith.r)
		if !ok1 || !ok2 || !ok3 {
			return f, false
		}
		var prod linForm
		if len(b.ts) == 0 {
			var ok bool
			if prod, ok = q.scale(b.c); !ok {
				c.errf("a constant in the calculation is too large")
				return f, false
			}
		} else {
			y, ok4 := c.refOf(b)
			qr, ok5 := c.refOf(q)
			if !ok4 || !ok5 {
				return f, false
			}
			ts := []linTerm{{ref: y, k: 1}, {ref: qr, k: 1}}
			if refLess(qr, y) {
				ts[0], ts[1] = ts[1], ts[0]
			}
			p, ok6 := c.auxOf(linkMul, ts, 0)
			if !ok6 {
				return f, false
			}
			prod = linForm{ts: []linTerm{{ref: p, k: 1}}}
		}
		f = a.add(prod, -1)
	case o.arith != nil:
		a, ok1 := c.lin(o.arith.l)
		b, ok2 := c.lin(o.arith.r)
		if !ok1 || !ok2 {
			return f, false
		}
		switch o.arith.op {
		case '+':
			f = a.add(b, 1)
		case '-':
			f = a.add(b, -1)
		case '*':
			var ok bool
			switch {
			case len(a.ts) == 0:
				f, ok = b.scale(a.c)
			case len(b.ts) == 0:
				f, ok = a.scale(b.c)
			default:
				x, ok1 := c.refOf(a)
				y, ok2 := c.refOf(b)
				if !ok1 || !ok2 {
					return f, false
				}
				ts := []linTerm{{ref: x, k: 1}, {ref: y, k: 1}}
				if refLess(y, x) {
					ts[0], ts[1] = ts[1], ts[0]
				}
				p, ok3 := c.auxOf(linkMul, ts, 0)
				if !ok3 {
					return f, false
				}
				f, ok = linForm{ts: []linTerm{{ref: p, k: 1}}}, true
			}
			if !ok {
				c.errf("a constant in the calculation is too large")
				return f, false
			}
		}
	case o.item >= 0:
		f = linForm{ts: []linTerm{{ref: vref{item: o.item, count: o.count}, k: 1}}}
	default:
		v, msg := parseConst(o.lit, vInt, "")
		if msg != "" {
			c.errf("%s", msg)
			return f, false
		}
		f = linForm{c: v}
	}
	t, ok := c.termsValue(o.terms, vInt, "", "the calculation")
	if !ok {
		return f, false
	}
	f.c += t
	return f, true
}

// 一覧の合計 sum 式。式の項目は、1つの一覧の中の項目と、一覧の外の項目と、数。
func (c *compiler) sumForm(in vOperand) (linForm, bool) {
	if c.inQuant > 0 {
		c.errf("sum is written outside any and all")
		return linForm{}, false
	}
	many := int32(-1)
	bad := false
	walkArith(in, func(o vOperand) {
		if bad {
			return
		}
		it := c.itemOf(o)
		switch {
		case it == nil:
			if o.str != nil {
				c.errf("%q is a string. a calculation takes int items, counts, and numbers", *o.str)
				bad = true
			}
			return
		case o.count:
			return
		case it.kind != vInt:
			c.errf("%q is %s. a calculation takes int items, counts, and numbers", it.name, kindName(it.kind, it.unit))
			bad = true
			return
		case it.parent < 0:
			return
		}
		if many >= 0 && many != it.parent {
			c.errf("sum takes items of one many. %q and %q are in different many items", c.b.items[many].name, c.b.items[it.parent].name)
			bad = true
		}
		many = it.parent
	})
	if bad {
		return linForm{}, false
	}
	if many < 0 {
		c.errf("sum takes an item of a many (for example sum 明細.金額)")
		return linForm{}, false
	}
	c.inQuant++
	f, ok := c.lin(in)
	c.inQuant--
	if !ok {
		return linForm{}, false
	}
	c.sumMany = many
	sref, ok := c.auxOf(linkListSum, f.ts, f.c)
	c.sumMany = -1
	if !ok {
		return linForm{}, false
	}
	return linForm{ts: []linTerm{{ref: sref, k: 1}}}, true
}

func roundName(op byte) string {
	return map[byte]string{'f': "floor", 'c': "ceil", 'r': "round"}[op]
}

// 端数の扱いを書いた割り算 x / y の補助の項目。y が定数なら、正の数だけ。
func (c *compiler) divForm(kind uint8, xo, yo vOperand) (linForm, bool) {
	x, ok1 := c.lin(xo)
	y, ok2 := c.lin(yo)
	if !ok1 || !ok2 {
		return linForm{}, false
	}
	if len(x.ts) == 0 && len(y.ts) == 0 {
		if v, ok := divValue(kind, x.c, y.c); ok {
			return linForm{c: v}, true
		}
	}
	xr, ok := c.refOf(x)
	if !ok {
		return linForm{}, false
	}
	if len(x.ts) == 0 {
		// 定数を項目で割る: 定数の補助の項目は作れないので、和の補助の項目（0 + 定数）にする
		if xr, ok = c.auxOf(linkSum, nil, x.c); !ok {
			return linForm{}, false
		}
	}
	ts := []linTerm{{ref: xr, k: 1}}
	k := int64(0)
	if len(y.ts) == 0 {
		if y.c <= 0 {
			c.errf("a division is by a positive number or an item. found %d", y.c)
			return linForm{}, false
		}
		k = y.c
	} else {
		yr, ok := c.refOf(y)
		if !ok {
			return linForm{}, false
		}
		ts = append(ts, linTerm{ref: yr, k: 1})
		c.divisors = append(c.divisors, yo)
	}
	q, ok := c.auxOf(kind, ts, k)
	if !ok {
		return linForm{}, false
	}
	c.divEnds(kind, xr, ts, k, q)
	return linForm{ts: []linTerm{{ref: q, k: 1}}}, true
}

// 割り算 q = x / y の、端数の切り替わりの点を、つながりに覚える。
// x - y·q が、割り切れる点と、結果が変わる手前の点になる組。y が定数 k なら、floor は x - k·q = 0 と k - 1、
// ceil は 0 と -(k - 1)、round は ceil(-k/2) と floor((k - 1)/2)。y が項目なら、floor と ceil だけ（round の切り替わりは y の半分で、定数の差にならない）。
// 一覧の中の割り算には覚えない。
func (c *compiler) divEnds(kind uint8, x vref, ts []linTerm, k int64, q vref) {
	b := c.b
	if b.items[q.item].parent >= 0 || b.links[b.items[q.item].aux-1].ends != nil || k == 1 {
		return
	}
	xn := b.refName(x)
	var ends []vAtom
	add := func(x, y vref, d int64, text string) {
		ends = append(ends, vAtom{l: lit{kind: lDiff, x: x, y: y, c: d, ops: c.opsOf(x, y)}, quant: -1, text: text})
	}
	if k > 0 {
		kq, ok := c.auxOf(linkSum, []linTerm{{ref: q, k: k}}, 0)
		if !ok {
			return
		}
		var ds []int64
		switch kind {
		case linkFloor:
			ds = []int64{0, k - 1}
		case linkCeil:
			ds = []int64{0, -(k - 1)}
		default:
			ds = []int64{ceilDiv(-k, 2), floorDiv(k-1, 2)}
		}
		for _, d := range ds {
			if r := (d%k + k) % k; r == 0 {
				add(x, kq, d, fmt.Sprintf("%sが%dで割り切れる", xn, k))
			} else {
				add(x, kq, d, fmt.Sprintf("%sを%dで割った余りが%d", xn, k, r))
			}
		}
	} else {
		if kind == linkRound {
			return
		}
		y := ts[1].ref
		yn := b.refName(y)
		mts := []linTerm{{ref: y, k: 1}, {ref: q, k: 1}}
		if refLess(q, y) {
			mts[0], mts[1] = mts[1], mts[0]
		}
		yq, ok := c.auxOf(linkMul, mts, 0)
		if !ok {
			return
		}
		add(x, yq, 0, fmt.Sprintf("%sが%sで割り切れる", xn, yn))
		if kind == linkFloor {
			// x - y·q = y - 1。x - (y·q + y) = -1
			s, ok := c.auxOf(linkSum, []linTerm{{ref: yq, k: 1}, {ref: y, k: 1}}, 0)
			if !ok {
				return
			}
			add(x, s, -1, fmt.Sprintf("%sを%sで割った余りが%sより1小さい", xn, yn, yn))
		} else {
			// x - y·q = 1 - y。(x + y) - y·q = 1
			s, ok := c.auxOf(linkSum, []linTerm{{ref: x, k: 1}, {ref: y, k: 1}}, 0)
			if !ok {
				return
			}
			add(s, yq, 1, fmt.Sprintf("%sから1を引いた数が%sで割り切れる", xn, yn))
		}
	}
	b.links[b.items[q.item].aux-1].ends = ends
}

// y が k·floor(x / k)（定数 k）の補助の項目なら k。x - y は、x を k で割った余り。
func (s *vShared) remainderOf(x, y vref) (int64, bool) {
	if x.item < 0 || y.item < 0 || y.count || s.items[y.item].aux == 0 {
		return 0, false
	}
	ln := &s.links[s.items[y.item].aux-1]
	if ln.kind != linkSum || ln.c != 0 || len(ln.ts) != 1 || ln.ts[0].ref.count || s.items[ln.ts[0].ref.item].aux == 0 {
		return 0, false
	}
	k := ln.ts[0].k
	q := &s.links[s.items[ln.ts[0].ref.item].aux-1]
	if q.kind != linkFloor || q.c != k || len(q.ts) != 1 || q.ts[0].ref != x {
		return 0, false
	}
	return k, true
}

// 項目か補助の項目の名前（補助の項目なら式の文）。
func (s *vShared) refName(r vref) string {
	if r.count {
		return s.items[r.item].name + "の件数"
	}
	return s.items[r.item].name
}

// 1次の形を、1つの項目か補助の項目にする。項目1つで係数1、定数0なら、その項目。
func (c *compiler) refOf(f linForm) (vref, bool) {
	if len(f.ts) == 1 && f.ts[0].k == 1 && f.c == 0 {
		return f.ts[0].ref, true
	}
	return c.auxOf(linkSum, f.ts, f.c)
}

// Σ k·ref <= b の葉。係数を最大公約数で割り、正の項と負の項を、それぞれ1つの項目にして、差の制約にする。
func (c *compiler) linLeq(s linForm, b int64) *fNode {
	g := int64(0)
	for _, t := range s.ts {
		g = gcd(g, absI(t.k))
	}
	if g > 1 {
		s, _ = s.scale(1)
		for i := range s.ts {
			s.ts[i].k /= g
		}
		b = floorDiv(b, g)
	}
	var pos, neg linForm
	for _, t := range s.ts {
		if t.k > 0 {
			pos.ts = append(pos.ts, t)
		} else {
			neg.ts = append(neg.ts, linTerm{ref: t.ref, k: -t.k})
		}
	}
	x, y := zeroRef, zeroRef
	var ok bool
	if len(pos.ts) > 0 {
		if x, ok = c.refOf(pos); !ok {
			return nTrue
		}
	}
	if len(neg.ts) > 0 {
		if y, ok = c.refOf(neg); !ok {
			return nTrue
		}
	}
	l := lit{kind: lDiff, x: x, y: y, c: b}
	l.ops = c.opsOf(x, y)
	return leaf(l)
}

// 補助の項目を含む葉の、元の項目の並び。補助の項目を含まなければnil。
func (c *compiler) opsOf(refs ...vref) []int32 {
	var out []int32
	has := false
	for _, r := range refs {
		if r.item < 0 {
			continue
		}
		it := &c.b.items[r.item]
		if it.aux == 0 {
			out = appendUnique(out, r.item)
			continue
		}
		has = true
		for _, o := range c.b.links[it.aux-1].ops {
			out = appendUnique(out, o)
		}
	}
	if !has {
		return nil
	}
	return out
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func ceilDiv(a, b int64) int64 {
	return -floorDiv(-a, b)
}

// つながりの補助の項目。同じつながりがあれば、その項目。無ければ足す（準備のあいだだけ）。
func (c *compiler) auxOf(kind uint8, ts []linTerm, k int64) (vref, bool) {
	b := c.b
	for i := range b.links {
		ln := &b.links[i]
		if ln.kind == kind && ln.c == k && sameTerms(ln.ts, ts) && (kind != linkListSum || ln.many == c.sumMany) {
			return vref{item: ln.res}, true
		}
	}
	if b.auxFrozen {
		c.errf("the calculation is not prepared")
		return zeroRef, false
	}
	parent := int32(-1)
	var ops []int32
	for _, t := range ts {
		if t.ref.item < 0 {
			continue
		}
		it := &b.items[t.ref.item]
		p := it.parent
		if t.ref.count {
			p = -1
		}
		if it.aux > 0 {
			p = it.parent
		}
		if p >= 0 {
			if parent >= 0 && parent != p {
				c.errf("a calculation takes items of one many. %q and %q are in different many items", b.items[parent].name, b.items[p].name)
				return zeroRef, false
			}
			parent = p
		}
		if it.aux > 0 {
			for _, o := range b.links[it.aux-1].ops {
				ops = appendUnique(ops, o)
			}
		} else {
			ops = appendUnique(ops, t.ref.item)
		}
	}
	id := int32(len(b.items))
	ln := vLink{kind: kind, res: id, ts: append([]linTerm(nil), ts...), c: k, ops: ops, many: -1}
	name := b.auxName(kind, ts, k)
	if kind == linkListSum {
		// 合計は一覧の外の値。要素ごとの式の項目は、一覧の中の項目
		parent = -1
		ln.many = c.sumMany
		ln.ops = appendUnique(ln.ops, c.sumMany)
		name = b.sumName(c.sumMany, ts, k)
	}
	b.links = append(b.links, ln)
	b.items = append(b.items, vItem{name: name, kind: vInt, parent: parent, src: srcAux, aux: int32(len(b.links))})
	if p := b.prep; p != nil {
		p.ranges = append(p.ranges, nil)
		p.links = append(p.links, nil)
		p.exHas = append(p.exHas, false)
		p.ex = append(p.ex, 0)
		p.cntHas = append(p.cntHas, false)
		p.cnt = append(p.cnt, 0)
		p.tlo = append(p.tlo, 0)
		p.thi = append(p.thi, 0)
		p.thiHas = append(p.thiHas, false)
		p.tex = append(p.tex, "")
		p.texHas = append(p.texHas, false)
		p.texID = append(p.texID, -1)
	}
	return vref{item: id}, true
}

func sameTerms(a, b []linTerm) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// 一覧の合計の名前。「明細の金額の合計」「明細ごとの、単価に数を掛けた数の合計」。
func (s *vShared) sumName(many int32, ts []linTerm, k int64) string {
	m := s.items[many].name
	if len(ts) == 1 && ts[0].k == 1 && k == 0 && s.items[ts[0].ref.item].aux == 0 && !ts[0].ref.count {
		return m + "の" + strings.TrimPrefix(s.items[ts[0].ref.item].name, m+".") + "の合計"
	}
	inner := strings.ReplaceAll(s.auxName(linkSum, ts, k), m+".", "")
	if len(ts) == 1 && ts[0].k == 1 && k == 0 {
		inner = strings.ReplaceAll(s.items[ts[0].ref.item].name, m+".", "")
	}
	return m + "ごとの" + inner + "の合計"
}

// 補助の項目の名前。式の文にする（「xにyを足した数」）。テストデータの境界の文が、そのまま使う。
func (s *vShared) auxName(kind uint8, ts []linTerm, k int64) string {
	name := func(r vref) string {
		it := &s.items[r.item]
		if r.count {
			return it.name + "の件数"
		}
		return it.name
	}
	term := func(t linTerm) string {
		if t.k == 1 {
			return name(t.ref)
		}
		return fmt.Sprintf("%sの%d倍", name(t.ref), t.k)
	}
	if kind == linkMul {
		return name(ts[0].ref) + "に" + name(ts[1].ref) + "を掛けた数"
	}
	if isDivLink(kind) {
		by := fmt.Sprint(k)
		if len(ts) > 1 {
			by = name(ts[1].ref)
		}
		return name(ts[0].ref) + "を" + by + "で割って" + map[uint8]string{linkFloor: "切り捨てた数", linkCeil: "切り上げた数", linkRound: "四捨五入した数"}[kind]
	}
	var pos, neg []string
	for _, t := range ts {
		if t.k > 0 {
			pos = append(pos, term(t))
		} else {
			neg = append(neg, term(linTerm{ref: t.ref, k: -t.k}))
		}
	}
	var out string
	switch len(pos) {
	case 0:
		out = "0"
	case 1:
		out = pos[0]
	case 2:
		out = pos[0] + "に" + pos[1] + "を足した数"
	default:
		out = strings.Join(pos, "と") + "を足した数"
	}
	if len(neg) > 0 {
		out += "から" + strings.Join(neg, "と") + "を引いた数"
	}
	switch {
	case k > 0:
		out = fmt.Sprintf("%sに%dを足した数", out, k)
	case k < 0:
		out = fmt.Sprintf("%sから%dを引いた数", out, -k)
	}
	return out
}

// 解く部分: つながりの伝播と分割。

// 区間の端の無いことを表す値。
const iInf = dInf

// いま有効なつながり。copy は、一覧の写しの番号。
// dyn は、一覧の合計を件数が決まった枝で展開した、写しの和のつながり（項は写しの番号まで決めてある）。
type actLink struct {
	link int32
	copy int16
	at   int8 // 手順をまたぐ値の時点（valtime.go）。つながりの項を、この時点に置き換える
	dyn  *vLink
}

func (s *tsolver) linkOf(al actLink) *vLink {
	if al.dyn != nil {
		return al.dyn
	}
	return &s.b.links[al.link]
}

// つながりの項を、写しの番号と時点に置き換える。
func (s *tsolver) linkRef(r vref, cp int16, at int8, parent int32) vref {
	if cp != 0 && r.item >= 0 && !r.count && s.b.items[r.item].parent == parent && parent >= 0 {
		r.copy = cp
	}
	if at != 0 && s.times != nil {
		r = s.times.ref(s.b, r, at)
	}
	return r
}

// 補助の項目の変数を足したときに、つながりを有効にし、元の項目の変数も足す。
func (s *tsolver) addLink(st *tstate, r vref) bool {
	it := &s.b.items[r.item]
	al := actLink{link: it.aux - 1, copy: r.copy, at: r.at}
	for _, a := range st.links {
		if a == al {
			return true
		}
	}
	st.links = append(st.links, al)
	ln := &s.b.links[al.link]
	if ln.kind == linkListSum {
		// 要素の項目は、件数が決まって写しを作るときに足す（sumExpand）。ここでは件数の変数だけ
		_, ok := s.varIdx(st, vref{item: ln.many, count: true})
		return ok
	}
	for _, t := range ln.ts {
		if _, ok := s.varIdx(st, s.linkRef(t.ref, r.copy, r.at, it.parent)); !ok {
			return false
		}
	}
	return true
}

func (st *tstate) idxOf(r vref) int {
	for i, v := range st.vars {
		if v == r {
			return i
		}
	}
	return -1
}

func (st *tstate) bounds(i int) (int64, int64) {
	lo, hi := -iInf, iInf
	if v := st.d[i]; v < dInf {
		lo = -v
	}
	if v := st.d[i*st.n]; v < dInf {
		hi = v
	}
	return lo, hi
}

// 区間を狭める。狭まれば changed を立てる。矛盾すれば偽。
// 端が dMax を超える値は、表に入れない（区間を広く持つ向きなので、正しさは変わらない）。
func (s *tsolver) tighten(st *tstate, r vref, lo, hi int64, changed *bool) bool {
	i := st.idxOf(r)
	clo, chi := st.bounds(i)
	if lo > chi || hi < clo || lo > hi {
		return false
	}
	if hi < chi && hi <= dMax && hi >= -dMax {
		if !s.addDiff(st, r, zeroRef, hi) {
			return false
		}
		*changed = true
	}
	if lo > clo && lo >= -dMax && lo <= dMax {
		if !s.addDiff(st, zeroRef, r, -lo) {
			return false
		}
		*changed = true
	}
	return true
}

// x - y の区間を [lo, hi] に狭める。狭まれば changed を立てる。矛盾すれば偽。
func (s *tsolver) tightenDiff(st *tstate, x, y vref, lo, hi int64, changed *bool) bool {
	ix, iy := st.idxOf(x), st.idxOf(y)
	if hi < iInf && hi <= dMax && hi >= -dMax && st.d[ix*st.n+iy] > hi {
		if !s.addDiff(st, x, y, hi) {
			return false
		}
		*changed = true
	}
	if lo > -iInf && lo >= -dMax && lo <= dMax && st.d[iy*st.n+ix] > -lo {
		if !s.addDiff(st, y, x, -lo) {
			return false
		}
		*changed = true
	}
	return true
}

// 端の無い値を含む掛け算。0 と端の無い値の積は0（区間の端どうしの積として）。
func satMul(a, b int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	neg := (a < 0) != (b < 0)
	ua, ub := uint64(absI(a)), uint64(absI(b))
	if a <= -iInf || a >= iInf || b <= -iInf || b >= iInf {
		if neg {
			return -iInf
		}
		return iInf
	}
	hi, lo := bits.Mul64(ua, ub)
	if hi != 0 || lo >= uint64(iInf) {
		if neg {
			return -iInf
		}
		return iInf
	}
	if neg {
		return -int64(lo)
	}
	return int64(lo)
}

func satAdd(a, b int64) int64 {
	if a <= -iInf || b <= -iInf {
		if a >= iInf || b >= iInf {
			return 0 // 起きない形（下の端と上の端の和）
		}
		return -iInf
	}
	if a >= iInf || b >= iInf {
		return iInf
	}
	v := a + b
	if v >= iInf {
		return iInf
	}
	if v <= -iInf {
		return -iInf
	}
	return v
}

// 区間の掛け算。
func mulRange(alo, ahi, blo, bhi int64) (int64, int64) {
	cs := [4]int64{satMul(alo, blo), satMul(alo, bhi), satMul(ahi, blo), satMul(ahi, bhi)}
	lo, hi := cs[0], cs[0]
	for _, v := range cs[1:] {
		lo, hi = min(lo, v), max(hi, v)
	}
	return lo, hi
}

// x × y が [plo, phi] に入るとき、y の区間 [ylo, yhi] から、x の区間を狭める。y が0をまたげば、狭めない。
func divRange(plo, phi, ylo, yhi int64) (int64, int64, bool) {
	if ylo <= 0 && yhi >= 0 {
		return 0, 0, false
	}
	if yhi < 0 {
		// x = p / y = (-p) / (-y)
		plo, phi = -phi, -plo
		ylo, yhi = -yhi, -ylo
	}
	// y は正。x ≥ min(plo/ylo, plo/yhi)、x ≤ max(phi/ylo, phi/yhi)。端の無い y で割った値は0
	div := func(p, y int64, up bool) int64 {
		switch {
		case p <= -iInf:
			return -iInf
		case p >= iInf:
			return iInf
		case y >= iInf:
			return 0
		case up:
			return ceilDiv(p, y)
		}
		return floorDiv(p, y)
	}
	lo := min(div(plo, ylo, true), div(plo, yhi, true))
	hi := max(div(phi, ylo, false), div(phi, yhi, false))
	return lo, hi, true
}

// 伝播の繰り返しの上限。超えたら、分割に進む。
const maxPropRounds = 64

// つながりの伝播。動かなくなるか、上限の回数まで繰り返す。矛盾すれば偽。
func (s *tsolver) propagate(st *tstate) bool {
	for round := 0; round < maxPropRounds; round++ {
		changed := false
		for li := 0; li < len(st.links); li++ {
			if !s.step() {
				return false
			}
			if !s.propLink(st, st.links[li], &changed) {
				return false
			}
		}
		if !changed {
			return true
		}
	}
	return true
}

func (s *tsolver) propLink(st *tstate, al actLink, changed *bool) bool {
	ln := s.linkOf(al)
	if ln.kind == linkListSum {
		return true
	}
	parent := s.b.items[ln.res].parent
	res := vref{item: ln.res, copy: al.copy, at: al.at}
	if parent < 0 {
		res.copy = 0
	}
	rlo, rhi := st.bounds(st.idxOf(res))
	refs := make([]vref, len(ln.ts))
	los := make([]int64, len(ln.ts))
	his := make([]int64, len(ln.ts))
	for i, t := range ln.ts {
		refs[i] = s.linkRef(t.ref, al.copy, al.at, parent)
		los[i], his[i] = st.bounds(st.idxOf(refs[i]))
	}
	if isDivLink(ln.kind) {
		ylo, yhi := ln.c, ln.c
		if len(ln.ts) > 1 {
			ylo, yhi = los[1], his[1]
		}
		if lo, hi, ok := divRangeOf(ln.kind, los[0], his[0], ylo, yhi); ok {
			if !s.tighten(st, res, lo, hi, changed) {
				return false
			}
		}
		rlo, rhi = st.bounds(st.idxOf(res))
		if lo, hi, ok := divBack(ln.kind, rlo, rhi, ylo, yhi); ok {
			if !s.tighten(st, refs[0], lo, hi, changed) {
				return false
			}
		}
		return true
	}
	if ln.kind == linkMul {
		plo, phi := mulRange(los[0], his[0], los[1], his[1])
		if refs[0] == refs[1] && los[0] < 0 && his[0] > 0 {
			plo = 0
		}
		if !s.tighten(st, res, plo, phi, changed) {
			return false
		}
		rlo, rhi = st.bounds(st.idxOf(res))
		for i := 0; i < 2; i++ {
			o := 1 - i
			ylo, yhi := st.bounds(st.idxOf(refs[o]))
			if lo, hi, ok := divRange(rlo, rhi, ylo, yhi); ok {
				if !s.tighten(st, refs[i], lo, hi, changed) {
					return false
				}
			}
		}
		return true
	}
	// 和: res = Σ k·x + c
	tlo := make([]int64, len(ln.ts))
	thi := make([]int64, len(ln.ts))
	sumLo, sumHi := ln.c, ln.c
	for i, t := range ln.ts {
		a, b := satMul(t.k, los[i]), satMul(t.k, his[i])
		if t.k < 0 {
			a, b = b, a
		}
		tlo[i], thi[i] = a, b
		sumLo, sumHi = satAdd(sumLo, a), satAdd(sumHi, b)
	}
	if !s.tighten(st, res, sumLo, sumHi, changed) {
		return false
	}
	rlo, rhi = st.bounds(st.idxOf(res))
	for j, t := range ln.ts {
		// k_j·x_j = res - c - Σ_{i≠j} k_i·x_i
		oLo, oHi := ln.c, ln.c
		for i := range ln.ts {
			if i != j {
				oLo, oHi = satAdd(oLo, tlo[i]), satAdd(oHi, thi[i])
			}
		}
		// 係数1の項は、差の制約にもなる: res - x_j = Σ_{i≠j} + c。表が、ほかの項目との関係から矛盾を見つける
		if t.k == 1 {
			if !s.tightenDiff(st, res, refs[j], oLo, oHi, changed) {
				return false
			}
		}
		lo, hi := satAdd(rlo, negInf(oHi)), satAdd(rhi, negInf(oLo))
		if t.k < 0 {
			lo, hi = hi, lo
		}
		xlo, xhi := divEnd(lo, t.k, true), divEnd(hi, t.k, false)
		if !s.tighten(st, refs[j], xlo, xhi, changed) {
			return false
		}
	}
	return true
}

func negInf(v int64) int64 {
	switch {
	case v >= iInf:
		return -iInf
	case v <= -iInf:
		return iInf
	}
	return -v
}

// 端 v を係数 k で割る。up なら切り上げ（下の端）。
func divEnd(v, k int64, up bool) int64 {
	if v >= iInf || v <= -iInf {
		if (v > 0) == (k > 0) {
			return iInf
		}
		return -iInf
	}
	if up {
		return ceilDiv(v, k)
	}
	return floorDiv(v, k)
}

// つながりのある葉。先に、値の組を決める順（pick と同じ）に、項目を1つずつ例の値に近い値に決め、伝播を通す。
// 全部決まって、つながりが値で合えば、それを値の組にする（例の値に近い組になる）。途中で区間が空になったら、
// その道を捨て、伝播と分割で解き直す（solveLinks。成り立つかを正しく決める）。
func (s *tsolver) solveLinksTop(st *tstate) bool {
	if g := st.clone(); s.propagate(g) && s.greedy(g) {
		return true
	}
	if s.why != whyNone {
		return false
	}
	return s.solveLinks(st)
}

func (s *tsolver) greedy(st *tstate) bool {
	order := s.pickOrder(st)
	for _, i := range order {
		r := st.vars[i]
		if r.item >= 0 && s.b.items[r.item].aux > 0 {
			continue
		}
		lo, hi := st.bounds(i)
		if lo == hi {
			continue
		}
		v := min(max(s.wantOf(r), lo), hi)
		if v <= -iInf || v >= iInf {
			return false
		}
		changed := false
		if !s.tighten(st, r, v, v, &changed) || !s.propagate(st) {
			return false
		}
	}
	return s.checkLinks(st)
}

// 項目の例の値。無ければ0。
func (s *tsolver) wantOf(r vref) int64 {
	if p := s.b.prep; p != nil && r.item >= 0 {
		if r.count && p.cntHas[r.item] {
			return p.cnt[r.item]
		} else if !r.count && p.exHas[r.item] {
			return p.ex[r.item]
		}
	}
	return 0
}

// つながりを、伝播と分割で解く。成り立つ値の組が見つかれば、s.model に置いて真。
func (s *tsolver) solveLinks(st *tstate) bool {
	if !s.propagate(st) {
		return false
	}
	// 分割する変数: つながりに出る、補助でない項目のうち、区間のいちばん狭いもの
	best, bestW := -1, int64(0)
	for _, al := range st.links {
		ln := s.linkOf(al)
		if ln.kind == linkListSum {
			continue
		}
		parent := s.b.items[ln.res].parent
		for _, t := range ln.ts {
			r := s.linkRef(t.ref, al.copy, al.at, parent)
			if s.b.items[r.item].aux > 0 {
				continue
			}
			i := st.idxOf(r)
			lo, hi := st.bounds(i)
			if lo == hi {
				continue
			}
			w := satAdd(hi, negInf(lo))
			// 値の表の順位があれば、動かしにくい値（順位の小さいもの）から決めて、例の値に近づける。無ければ、区間の狭いもの
			if best < 0 || s.splitBefore(r, i, w, st.vars[best], bestW) {
				best, bestW = i, w
			}
		}
	}
	if best < 0 {
		return s.checkLinks(st)
	}
	r := st.vars[best]
	lo, hi := st.bounds(best)
	want := int64(0)
	if p := s.b.prep; p != nil && r.item >= 0 {
		if r.count && p.cntHas[r.item] {
			want = p.cnt[r.item]
		} else if !r.count && p.exHas[r.item] {
			want = p.ex[r.item]
		}
	}
	t := min(max(want, lo), hi)
	// 区間の組。先に調べるものから
	type part struct{ lo, hi int64 }
	var parts [2]part
	switch {
	case lo > -iInf && hi < iInf:
		mid := lo + (hi-lo)/2
		parts = [2]part{{lo, mid}, {mid + 1, hi}}
		if t > mid {
			parts[0], parts[1] = parts[1], parts[0]
		}
	case lo > -iInf:
		s.noteUnbounded(r)
		parts = [2]part{{lo, t}, {t + 1, iInf}}
	case hi < iInf:
		s.noteUnbounded(r)
		parts = [2]part{{t, hi}, {-iInf, t - 1}}
	default:
		s.noteUnbounded(r)
		parts = [2]part{{t, iInf}, {-iInf, t - 1}}
	}
	for _, pt := range parts {
		if !s.step() {
			return false
		}
		next := st.clone()
		changed := false
		if !s.tighten(next, r, pt.lo, pt.hi, &changed) {
			if s.why != whyNone {
				return false
			}
			continue
		}
		if s.solveLinks(next) {
			return true
		}
		if s.why != whyNone {
			return false
		}
	}
	return false
}

// 分割する変数の順。順位があれば順位、同じなら区間の狭いもの。
func (s *tsolver) splitBefore(r vref, _ int, w int64, cur vref, curW int64) bool {
	if s.rank != nil && r.item >= 0 && cur.item >= 0 && s.rank[r.item] != s.rank[cur.item] {
		return s.rank[r.item] < s.rank[cur.item]
	}
	return w < curW
}

// 上の端の無い項目を分割した。手数の上限で止まったときに、端を書くべき項目として報告する。
func (s *tsolver) noteUnbounded(r vref) {
	if r.item < 0 || containsInt32(s.unb, r.item) || len(s.unb) >= 2 {
		return
	}
	s.unb = append(s.unb, r.item)
}

// 補助でない項目の値が全部決まった状態で、つながりを値で計算して確かめ、値の組を決める。
func (s *tsolver) checkLinks(st *tstate) bool {
	val := func(r vref) (int64, bool) {
		lo, hi := st.bounds(st.idxOf(r))
		return lo, lo == hi
	}
	// 補助の項目は、元の項目より後に作るので、番号の順に計算すれば、元の値が先に決まる
	// 展開した合計（dyn）は、要素の補助の項目のあと
	order := append([]actLink(nil), st.links...)
	key := func(a actLink) int64 {
		if a.dyn != nil {
			return int64(len(s.b.links)) + int64(a.dyn.res)
		}
		return int64(a.link)
	}
	sort.Slice(order, func(i, j int) bool { return key(order[i]) < key(order[j]) })
	for _, al := range order {
		ln := s.linkOf(al)
		if ln.kind == linkListSum {
			continue
		}
		parent := s.b.items[ln.res].parent
		res := vref{item: ln.res, copy: al.copy, at: al.at}
		if parent < 0 {
			res.copy = 0
		}
		var v int64
		if isDivLink(ln.kind) {
			x, ok1 := val(s.linkRef(ln.ts[0].ref, al.copy, al.at, parent))
			y, ok2 := ln.c, true
			if len(ln.ts) > 1 {
				y, ok2 = val(s.linkRef(ln.ts[1].ref, al.copy, al.at, parent))
			}
			if !ok1 || !ok2 {
				return false
			}
			var ok bool
			if v, ok = divValue(ln.kind, x, y); !ok {
				// 0で割った値は無い
				return false
			}
		} else if ln.kind == linkMul {
			a, ok1 := val(s.linkRef(ln.ts[0].ref, al.copy, al.at, parent))
			b, ok2 := val(s.linkRef(ln.ts[1].ref, al.copy, al.at, parent))
			if !ok1 || !ok2 {
				return false
			}
			v = satMul(a, b)
		} else {
			v = ln.c
			for _, t := range ln.ts {
				x, ok := val(s.linkRef(t.ref, al.copy, al.at, parent))
				if !ok {
					return false
				}
				v = satAdd(v, satMul(t.k, x))
			}
		}
		if v > dMax || v < -dMax {
			s.why = whyLarge
			return false
		}
		if !s.addDiff(st, res, zeroRef, v) || !s.addDiff(st, zeroRef, res, -v) {
			return false
		}
	}
	s.model = s.pick(st)
	return true
}

// 割り算の値の区間。y の区間が0をまたげば、狭めない。端の無い値は、緩く（広く）見積もる。
func divRangeOf(kind uint8, xlo, xhi, ylo, yhi int64) (int64, int64, bool) {
	if ylo <= 0 && yhi >= 0 {
		return 0, 0, false
	}
	lo, hi := iInf, -iInf
	add := func(v int64) { lo, hi = min(lo, v), max(hi, v) }
	for _, x := range []int64{xlo, xhi} {
		for _, y := range []int64{ylo, yhi} {
			switch {
			case x <= -iInf || x >= iInf:
				if (x > 0) == (y > 0) {
					add(iInf)
				} else {
					add(-iInf)
				}
			case y <= -iInf || y >= iInf:
				// x / y は0に近い。端数の扱いで -1 から 1
				add(-1)
				add(1)
			default:
				v, _ := divValue(kind, x, y)
				add(v)
			}
		}
	}
	return lo, hi, true
}

// 割り算の値 q の区間と、y の区間（正だけ）から、x の区間。x ∈ [q·y の下, (q+1)·y - 1 の上] など。緩く見積もる。
func divBack(kind uint8, qlo, qhi, ylo, yhi int64) (int64, int64, bool) {
	if ylo <= 0 || yhi >= iInf {
		return 0, 0, false
	}
	// floor: q·y <= x <= q·y + y - 1。ceil: q·y - y + 1 <= x <= q·y。round: q·y - y <= x <= q·y + y（緩い）
	lo, hi := iInf, -iInf
	for _, y := range []int64{ylo, yhi} {
		var a, b int64
		switch kind {
		case linkFloor:
			a, b = satMul(qlo, y), satAdd(satMul(qhi, y), y-1)
		case linkCeil:
			a, b = satAdd(satMul(qlo, y), -y+1), satMul(qhi, y)
		default:
			a, b = satAdd(satMul(qlo, y), -y), satAdd(satMul(qhi, y), y)
		}
		if qlo <= -iInf {
			a = -iInf
		}
		if qhi >= iInf {
			b = iInf
		}
		lo, hi = min(lo, a), max(hi, b)
	}
	return lo, hi, true
}

// 一覧 many の合計のつながりがある枝で、件数を下の端から写しの上限まで1件ずつ分け、件数ぶんの写しを作る。
// 写しには、all の条件をかけ、any は写しへの割り当て方を順に試す（eachPartition）。合計は、写しの項目の和のつながりにする。
// 件数の上の端が写しの上限を超えるなら、超える件数の枝は調べず、成り立つ値が見つからなければ、解けなかったとする。
func (s *tsolver) sumExpand(st *tstate, many int32) bool {
	st.expanded = append(st.expanded, many)
	var alls, anys []*fNode
	for _, q := range st.quants {
		if q.many != many {
			continue
		}
		if q.all {
			alls = append(alls, q.q)
		} else {
			anys = append(anys, q.q)
		}
	}
	var sums []actLink
	for _, al := range st.links {
		if ln := s.linkOf(al); al.dyn == nil && ln.kind == linkListSum && ln.many == many {
			sums = append(sums, al)
		}
	}
	cnt := vref{item: many, count: true}
	ci, ok := s.varIdx(st, cnt)
	if !ok {
		return false
	}
	lo, hi := st.bounds(ci)
	lo = max(lo, 0)
	top := min(hi, int64(maxCopies))
	k := len(anys)
	inst := func(r vref, cp int16) vref {
		if r.item >= 0 && !r.count && s.b.items[r.item].parent == many {
			r.copy = cp
		}
		return r
	}
	try := func(n int64, blocks [][]int) bool {
		if !s.step() {
			return false
		}
		next := st.clone()
		ag := []*fNode{leaf(lit{kind: lDiff, x: cnt, y: zeroRef, c: n}), leaf(lit{kind: lDiff, x: zeroRef, y: cnt, c: -n})}
		copies := make([]int16, n)
		for j := range copies {
			copies[j] = next.newCopy(many)
			for _, a := range alls {
				ag = append(ag, instNode(a, many, copies[j], s.b))
			}
		}
		for bi, blk := range blocks {
			for _, i := range blk {
				ag = append(ag, instNode(anys[i], many, copies[bi], s.b))
			}
		}
		for _, al := range sums {
			ln := s.linkOf(al)
			dyn := &vLink{kind: linkSum, res: ln.res, c: ln.c * n, many: -1}
			for _, cp := range copies {
				for _, t := range ln.ts {
					dyn.ts = append(dyn.ts, linTerm{ref: inst(t.ref, cp), k: t.k})
				}
			}
			// 時点と組は、もとのつながりのものを引き継ぐ
			dl := al
			dl.dyn = dyn
			next.links = append(next.links, dl)
			parent := s.b.items[ln.res].parent
			for _, t := range dyn.ts {
				if _, ok := s.varIdx(next, s.linkRef(t.ref, al.copy, al.at, parent)); !ok {
					return false
				}
			}
		}
		return s.run(next, ag, nil)
	}
	// 件数は、例の件数（無ければ下の端）から試し、そのあと下の端から順に
	var counts []int64
	if want := min(max(s.wantOf(cnt), lo), top); want >= lo {
		counts = append(counts, want)
	}
	for n := lo; n <= top; n++ {
		if len(counts) == 0 || n != counts[0] {
			counts = append(counts, n)
		}
	}
	for _, n := range counts {
		if int64(k) > n {
			continue
		}
		if k == 0 {
			if try(n, nil) {
				return true
			}
		} else {
			found := false
			for nb := 1; nb <= k && int64(nb) <= n && !found; nb++ {
				eachPartition(k, nb, func(blocks [][]int) bool {
					if try(n, blocks) {
						found = true
						return false
					}
					return s.why == whyNone
				})
			}
			if found {
				return true
			}
		}
		if s.why != whyNone {
			return false
		}
	}
	// 件数の上限まで見て無かった。any の条件が、全部の件の条件を満たす1件に当てはまらなければ、何件でも無い
	// 足す値が全部0以上なら、合計は0以上。それで矛盾するなら、何件でも無い
	{
		next := st.clone()
		var ag []*fNode
		for _, al := range sums {
			ln := s.linkOf(al)
			if s.nonNegative(ln) {
				ag = append(ag, leaf(lit{kind: lDiff, x: zeroRef, y: vref{item: ln.res, at: al.at}, c: 0}))
			}
		}
		if len(ag) > 0 && !s.run(next, ag, nil) && s.why == whyNone {
			return false
		}
		s.why = whyNone
	}
	// 1件が足す値が全部1以上の合計は、件数が写しの上限を超えれば、合計もそれに応じて大きい。その合計がありえなければ、
	// 上限を超える件数は無い（合計が1以下で、数量が1以上なら、2件以上は無い）
	if hi > int64(maxCopies) {
		for _, al := range sums {
			ln := s.linkOf(al)
			least := ln.c
			positive := ln.c >= 0
			for _, t := range ln.ts {
				it := s.b.items[t.ref.item]
				low, err := int64(0), error(nil)
				if it.low != nil && it.low.item < 0 {
					low, err = strconv.ParseInt(it.low.lit, 10, 64)
				}
				positive = positive && t.k > 0 && err == nil && low >= 0
				least += t.k * low
			}
			if !positive || least <= 0 {
				continue
			}
			over := leaf(lit{kind: lDiff, x: zeroRef, y: vref{item: ln.res, at: al.at}, c: -least * int64(maxCopies+1)})
			if !s.run(st.clone(), []*fNode{over}, nil) && s.why == whyNone {
				return false
			}
			s.why = whyNone
		}
	}
	// 足す値が全部0以上の合計は、1件の値だけで合計の上の端を超えれば、何件あっても超える。any の1件がそうなら、何件でも無い
	if hi > int64(maxCopies) && !slices.ContainsFunc(anys, func(a *fNode) bool { return s.noElement(st, many, alls, a, sums) }) {
		s.why = whySum
		s.unb = []int32{many}
	}
	return false
}

// 合計の足す値が、定数も項目も全部0以上か。
func (s *tsolver) nonNegative(ln *vLink) bool {
	nonneg := ln.c >= 0
	for _, t := range ln.ts {
		it := s.b.items[t.ref.item]
		nonneg = nonneg && t.k > 0 && it.low != nil && it.low.item < 0 && !strings.HasPrefix(it.low.lit, "-")
	}
	return nonneg
}

// 全部の件の条件 alls と a の両方を満たし、その件の値だけで sums の上の端を超えない件が、ありえないか。件の中の条件と、
// 合計の上の端で解く（ほかの条件を足しても、ありえないまま）。
func (s *tsolver) noElement(st *tstate, many int32, alls []*fNode, a *fNode, sums []actLink) bool {
	next := st.clone()
	cp := next.newCopy(many)
	ag := []*fNode{instNode(a, many, cp, s.b)}
	for _, x := range alls {
		ag = append(ag, instNode(x, many, cp, s.b))
	}
	for _, al := range sums {
		ln := s.linkOf(al)
		if !s.nonNegative(ln) {
			continue
		}
		res, ok := s.varIdx(next, vref{item: ln.res, at: al.at})
		if !ok {
			continue
		}
		_, top := next.bounds(res)
		for _, t := range ln.ts {
			if s.b.items[t.ref.item].parent != many || top >= dMax {
				continue
			}
			r := t.ref
			r.copy = cp
			ag = append(ag, leaf(lit{kind: lDiff, x: r, y: zeroRef, c: floorDiv(top-ln.c, t.k)}))
		}
	}
	next.links, next.quants = nil, nil
	if s.run(next, ag, nil) {
		return false
	}
	if s.why != whyNone {
		s.why = whyNone
		return false
	}
	return true
}
