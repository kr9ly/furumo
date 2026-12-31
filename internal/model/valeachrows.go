package model

import (
	"slices"
	"strings"
)

// create [*] で作るテストケースは、元の集合が0件、1件、2件以上の行を持つ。2件以上の行は、写す項目の値をレコードごとに
// 違う値にする。いまある行は変えずに、足りない件数の行を足す。

// テストケースが値を写す集合1つ。kids は写す項目。
type eachSpec struct {
	coll int32
	kids []int32
}

// このブロックで行を足す集合。集合の項目を持つまとまりの番号が block。
func (vl *valueLayer) eachSpecs(each []eachColumn, block int) []eachSpec {
	var out []eachSpec
	for _, e := range each {
		home := 0
		for bi, b := range vl.groups {
			if slices.Contains(b.use, e.coll) {
				home = bi
				break
			}
		}
		if home != block {
			continue
		}
		i := slices.IndexFunc(out, func(s eachSpec) bool { return s.coll == e.coll })
		if i < 0 {
			out = append(out, eachSpec{coll: e.coll})
			i = len(out) - 1
		}
		if !slices.Contains(out[i].kids, e.kid) {
			out[i].kids = append(out[i].kids, e.kid)
		}
	}
	return out
}

// 行の値の組の、集合 s の件数と、写す項目の値がレコードごとに違うか。件数を読まない行は、例の値の1件になる。
func (s eachSpec) shape(vl *valueLayer, md *vModel) (n int64, differs bool) {
	n = 1
	for _, a := range md.ints {
		if a.ref.item == s.coll && a.ref.count {
			n = a.v
		}
	}
	for _, k := range s.kids {
		vals := map[int16]int64{}
		for _, a := range md.ints {
			if a.ref.item == k && a.ref.copy > 0 && int64(a.ref.copy) <= n {
				vals[a.ref.copy] = a.v
			}
		}
		for _, a := range md.enums {
			if a.ref.item == k && a.ref.copy > 0 && int64(a.ref.copy) <= n {
				vals[a.ref.copy] = a.v
			}
		}
		seen := map[int64]bool{}
		for _, v := range vals {
			seen[v] = true
		}
		if len(seen) < 2 {
			return n, false
		}
	}
	return n, n >= 2
}

// rows に、足りない件数の行を足す。2件の違う値の行を作れない集合は、unmet に返す。
func (d *rowDeriver) eachRows(ci int, c vRowCase, rows []vValRow) (out []vValRow, unmet []int32) {
	vl := d.k.vl
	for _, s := range c.each {
		var have0, have1, have2 bool
		// 足す行が満たす経路の条件は、いまある行のもの
		var f *fNode
		at := 0
		for i := range rows {
			r := &rows[i]
			if r.model == nil {
				continue
			}
			n, differs := s.shape(vl, r.model)
			have0 = have0 || n == 0
			have1 = have1 || n == 1
			have2 = have2 || differs
			if f == nil && r.pathF != nil {
				f, at = r.pathF, r.at
			}
		}
		if f == nil {
			f = nTrue
		}
		d.cur = c.chainAt(at)
		for _, n := range []int64{0, 1, 2} {
			if n == 0 && have0 || n == 1 && have1 || n == 2 && have2 {
				continue
			}
			res := d.solveEach(f, s, n)
			if res.status != solveSat {
				// 条件が0件や1件を許さない操作には、その行を出さない
				if n == 2 {
					unmet = append(unmet, s.coll)
				}
				continue
			}
			reads := insertSorted(d.usedReads(f, res.model), s.coll)
			rows = append(rows, vValRow{tcase: ci, path: -1, at: at, aim: aimEach, model: res.model, reads: reads, pathF: f, block: d.k.b, note: s.note(vl, n)})
		}
	}
	d.cur = nil
	return rows, unmet
}

// 経路の条件 f のもとで、集合 s が n 件の値の組を解く。値は例の値に寄せる。2件は、写す項目の値が違うもの。
func (d *rowDeriver) solveEach(f *fNode, s eachSpec, n int64) solveResult {
	vl := d.k.vl
	base := []*fNode{expandQuant(vl, f, map[int32]int64{s.coll: n}), eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: s.coll, count: true}, y: zeroRef, c: n}, quant: -1})}
	var pins []*fNode // 1件目を例の値に
	for _, k := range s.kids {
		it := &vl.items[k]
		enum := it.kind == vEnum && !it.ordered
		for i := range n {
			x := vref{item: k, copy: int16(i + 1)}
			if i == 0 && vl.prep.exHas[k] && it.kind != vText {
				if enum {
					pins = append(pins, leaf(lit{kind: lEnum, x: x, set: 1 << uint(vl.prep.ex[k])}))
				} else {
					pins = append(pins, eqNode(vAtom{l: lit{kind: lDiff, x: x, y: zeroRef, c: vl.prep.ex[k]}, quant: -1}))
				}
			}
			if i == 0 {
				continue
			}
			first := vref{item: k, copy: 1}
			switch {
			case it.kind == vText:
				// 文字列の値は、レコードごとに分けて解けない
				base = append(base, nFalse)
			case enum:
				var ors []*fNode
				for v := range it.enum {
					ors = append(ors, fAndOf(leaf(lit{kind: lEnum, x: first, set: 1 << uint(v)}), leaf(lit{kind: lEnum, x: x, set: (1<<uint(len(it.enum)) - 1) &^ (1 << uint(v))})))
				}
				base = append(base, fOrOf(ors...))
			default:
				base = append(base, fOrOf(
					leaf(lit{kind: lDiff, x: first, y: x, c: -1}),
					leaf(lit{kind: lDiff, x: x, y: first, c: -1})))
				// 次の値に寄せる（例の値の次）
				if vl.prep.exHas[k] {
					pins = append(pins, eqNode(vAtom{l: lit{kind: lDiff, x: x, y: zeroRef, c: vl.prep.ex[k] + int64(i)}, quant: -1}))
				}
			}
		}
	}
	// 作れなければ unmet で知らせるので、探索の打ち切りを、テストケースの行の欠けには数えない
	res := d.solveQuiet(fAndOf(append(slices.Clone(base), pins...)...))
	if res.status != solveSat {
		res = d.solveQuiet(fAndOf(base...))
	}
	return res
}

// 足した行のテスト条件の欄。その行が確かめること。
func (s eachSpec) note(vl *valueLayer, n int64) string {
	name := vl.items[s.coll].name
	switch n {
	case 0:
		return name + "が0件"
	case 1:
		return name + "が1件"
	}
	var ks []string
	for _, k := range s.kids {
		ks = append(ks, strings.TrimPrefix(vl.items[k].name, name+"."))
	}
	// 事後条件の「明細ごとに」と同じく、entity の名前で言う
	each := name
	if refs := vl.items[s.coll].srcRefs; len(refs) > 0 {
		each = refs[0][1]
	}
	return name + "が2件で、" + each + "ごとに" + strings.Join(ks, "と") + "が違う"
}
