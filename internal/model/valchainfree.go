package model

import (
	"strconv"
	"strings"
)

// 前の手順が作るレコードの、値を文が書かない項目。テストする人は、この値を決められない。
//
// 行は、この値が範囲の中の何であっても、行の条件が成り立つときだけ出す。成り立つかは、ほかの値を固定して、この値を
// 自由にした否定が解けないことで確かめる。ソルバーが選んだ値の組で確かめられなければ、この値を範囲の下の端と上の端に
// 固定して、ほかの値を選び直す。端は、値を選ぶための手がかりで、行の正しさは、否定の確かめで決まる。どちらの端でも
// 確かめられない行は、作れないと証明したわけではないので、「作れない」でなく「決められなかった」と報告する。

// 値を書かない項目1つ。作る k 件のうちの i 番目（0から）のレコードの、項目 kid。
type freeKid struct {
	coll, kid int32
	i, k      int
	// このレコードを受け取る given の項目（valchaingiven.go）。同じ値
	same []int32
}

// 項目 it の値が、変数 r の値と同じであることの式。列挙は、値の名前ごとの「または」。
func (vl *valueLayer) sameValue(it int32, r vref) *fNode {
	x := vref{item: it}
	if v := &vl.items[it]; v.kind == vEnum {
		var by []*fNode
		for i := range v.enum {
			by = append(by, fAndOf(vl.valueNode(x, int64(i)), vl.valueNode(r, int64(i))))
		}
		return fOrOf(by...)
	}
	return fAndOf(leaf(lit{kind: lDiff, x: x, y: r}), leaf(lit{kind: lDiff, x: r, y: x}))
}

// 項目の範囲の下の端と上の端。定数の端を持つ整数と、列挙だけ扱う。
func (vl *valueLayer) kidEnds(kid int32) (lo, hi int64, ok bool) {
	it := &vl.items[kid]
	if it.kind == vEnum {
		return 0, int64(len(it.enum) - 1), len(it.enum) > 0
	}
	if it.low == nil || it.high == nil || it.low.item >= 0 || it.high.item >= 0 {
		return 0, 0, false
	}
	a, msg := parseConst(it.low.lit, it.kind, it.unit)
	b, msg2 := parseConst(it.high.lit, it.kind, it.unit)
	if strings.TrimSpace(msg+msg2) != "" {
		if n, err := strconv.ParseInt(it.low.lit, 10, 64); err != nil || n != a {
			return 0, 0, false
		}
	}
	return a, b, true
}

// 項目 x の値が v であることの葉。
func (vl *valueLayer) valueNode(x vref, v int64) *fNode {
	if it := &vl.items[x.item]; it.kind == vEnum && !it.ordered {
		return leaf(lit{kind: lEnum, x: x, set: 1 << uint(v)})
	}
	return eqNode(vAtom{l: lit{kind: lDiff, x: x, y: zeroRef, c: v}, quant: -1})
}

// 値を書かない項目を、下の端（high が偽）か上の端に固定する式。要素の番号は件数で決まるので、件数ごとの「または」。
// more は、作るレコードのほかに、最初の集合に入れるレコードの数の下限。
func (vl *valueLayer) freePins(free []freeKid, high bool, more int) *fNode {
	byColl := map[int32][]freeKid{}
	var colls []int32
	var all []*fNode
	for _, f := range free {
		// 集合の要素でない項目（受け取る given の値）
		if f.coll < 0 {
			lo, hi, _ := vl.kidEnds(f.kid)
			if high {
				lo = hi
			}
			all = append(all, vl.valueNode(vref{item: f.kid}, lo))
			continue
		}
		if byColl[f.coll] == nil {
			colls = append(colls, f.coll)
		}
		byColl[f.coll] = append(byColl[f.coll], f)
	}
	for _, coll := range colls {
		var by []*fNode
		for n := byColl[coll][0].k + more; n <= maxCopies; n++ {
			parts := []*fNode{eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: coll, count: true}, y: zeroRef, c: int64(n)}, quant: -1})}
			for _, f := range byColl[coll] {
				lo, hi, _ := vl.kidEnds(f.kid)
				v := lo
				if high {
					v = hi
				}
				parts = append(parts, vl.valueNode(vref{item: f.kid, copy: int16(n - f.k + f.i + 1)}, v))
			}
			by = append(by, fAndOf(parts...))
		}
		all = append(all, fOrOf(by...))
	}
	return fAndOf(all...)
}

// 値の組 md で、値を書かない項目が何であっても、行の式 f が成り立つか。
func (d *rowDeriver) holdsForAny(f *fNode, md *vModel, free []freeKid) bool {
	vl := d.k.vl
	counts := map[int32]int64{}
	for _, a := range md.ints {
		if a.ref.count && a.ref.copy == 0 && a.ref.at == 0 {
			counts[a.ref.item] = a.v
		}
	}
	open := map[vref]bool{}
	var parts []*fNode
	for _, x := range free {
		if x.coll < 0 {
			open[vref{item: x.kid}] = true
			continue
		}
		r := vref{item: x.kid, copy: int16(int(counts[x.coll]) - x.k + x.i + 1)}
		open[r] = true
		for _, it := range x.same {
			parts = append(parts, vl.sameValue(it, r))
		}
	}
	for _, a := range md.ints {
		if a.ref.item >= 0 && a.ref.at == 0 && vl.items[a.ref.item].aux == 0 && !open[a.ref] {
			parts = append(parts, eqNode(vAtom{l: lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}, quant: -1}))
		}
	}
	for _, a := range md.enums {
		if a.ref.item >= 0 && a.ref.at == 0 && !open[a.ref] {
			parts = append(parts, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
		}
	}
	parts = append(parts, negNode(expandQuant(vl, f, counts), d.k.b))
	return d.k.solve(d.k.withAssumes(fAndOf(parts...))).status == solveUnsat
}
