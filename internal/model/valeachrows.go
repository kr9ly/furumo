package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// create [*] で作るテストケースは、元の集合が0件、1件、2件以上の行を持つ。2件以上の行は、写す項目の値をレコードごとに
// 違う値にする。いまある行は変えずに、足りない件数の行を足す。

// テストケースが値を写す集合1つ。kids は写す項目。
type eachSpec struct {
	coll int32
	kids []int32
}

// 経路が、集合のレコードごとに処理する文（create [*]、delete all、move all）の集合。each は create [*] が値を写す項目。
func (vl *valueLayer) pathSets(p *keptPath, each []eachColumn) []eachSpec {
	var out []eachSpec
	for _, ev := range p.trace {
		r := ev.rel()
		name := r.cleared
		switch {
		case r.bulk != nil:
			name = r.bulk.Name
		case r.each != nil:
			name = r.each.From
		}
		coll, ok := vl.collOf[name]
		if !ok || slices.ContainsFunc(out, func(s eachSpec) bool { return s.coll == coll }) {
			continue
		}
		s := eachSpec{coll: coll}
		for _, e := range each {
			if e.coll == coll && !slices.Contains(s.kids, e.kid) {
				s.kids = append(s.kids, e.kid)
			}
		}
		out = append(out, s)
	}
	return out
}

// このブロックで行を足す集合。集合の項目を読むまとまりの番号が block（どれも読まなければ0）。
func (vl *valueLayer) eachSpecs(specs []eachSpec, block int) []eachSpec {
	var out []eachSpec
	for _, s := range specs {
		home := 0
		for bi, b := range vl.groups {
			if slices.Contains(b.use, s.coll) {
				home = bi
				break
			}
		}
		if home == block {
			out = append(out, s)
		}
	}
	return out
}

// どれかの操作が delete all か move all を持つか。
func (m *Model) hasBulkStatement() bool {
	found := false
	for _, tr := range m.allTriggers() {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			switch it := it.(type) {
			case *syntax.Move:
				found = found || it.All
			case *syntax.Delete:
				found = found || it.All
			}
		})
	}
	return found
}

// delete all、move all、create [*] が処理する集合を、値の条件が読まなくても、値の層の項目にする（テストデータの列にする）。
func (m *Model) registerBulkSets(resolvers []*vResolver) {
	if len(resolvers) == 0 {
		return
	}
	for _, tr := range m.allTriggers() {
		body, _, _, ok := m.trigger(tr)
		if !ok {
			continue
		}
		sys := m.Systems[tr[0]]
		var scr *Screen
		if len(tr) > 2 {
			scr = sys.Screens[tr[len(tr)-2]]
		}
		m.walkBulkPaths(sys, scr, body, nil, map[*syntax.Process]bool{}, func(path string) {
			if ref, text, ok := m.relCollectionOf(path); ok {
				resolvers[0].collItem(path, ref, text)
			}
		})
	}
}

// 本体 body と、そこから呼ぶ process の本体の、delete all、move all、create [*] が処理する集合の path。process の引数の名前は、
// 呼び出し元の名前に置き換える（手順の名前と同じにするため）。alias は、いまの本体の引数の名前と、呼び出し元の名前。
func (m *Model) walkBulkPaths(sys *System, scr *Screen, body []syntax.Item, alias map[string]string, active map[*syntax.Process]bool, yield func(path string)) {
	walkLowerItems(body, func(it syntax.Item) {
		path := ""
		switch it := it.(type) {
		case *syntax.Move:
			if it.All && len(it.Target) == 2 {
				path = it.Target[0]
			}
		case *syntax.Delete:
			if it.All {
				path = strings.Join(it.Target, ".")
			}
		case *syntax.Create:
			path = it.From
		case *syntax.Call:
			if len(it.Target) != 1 {
				return
			}
			p := processOf(sys, scr, it.Target[0])
			if p == nil || active[p] {
				return
			}
			next := argNames(p, it, alias)
			active[p] = true
			m.walkBulkPaths(sys, scr, p.Body, next, active, yield)
			delete(active, p)
		}
		if path != "" {
			yield(aliasName(path, alias))
		}
	})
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
			// 値の条件の行が無いテストケース。経路の集合の条件（any は1件以上）だけを当てる
			f = d.pinsOnly(c)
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

// テストケースの経路のどれかの、集合などの条件。条件の無い経路があれば、何も絞らない。
func (d *rowDeriver) pinsOnly(c vRowCase) *fNode {
	var ors []*fNode
	for _, pins := range c.pins {
		n := d.k.pinNode(pins)
		if n == nil {
			return nTrue
		}
		ors = append(ors, n)
	}
	if len(ors) == 0 {
		return nTrue
	}
	return fOrOf(ors...)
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
	// 値を写さない操作（delete all、move all）は、値の違いを言わない
	if len(s.kids) == 0 {
		return name + "が2件"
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

// レコードごとに処理する操作の、元の集合が2件以上の行には、条件に合わないレコードを1件入れる（処理されないことを
// 確かめる。絞り込みの付け忘れを見つける）。cell はいまの欄で、値があればそのまま。集合 x.coll を経路が処理しない行と、
// 2件より少ない行も、そのまま。
func (m *Model) bulkOtherCell(tc *vTestCase, r *vValRow, x nonMatch, kids []int32, cell string) string {
	vl := m.vals
	if cell != "-" || r.model == nil || !tc.succ {
		return cell
	}
	sets := vl.pathSets(&tc.path, nil)
	if !slices.ContainsFunc(sets, func(s eachSpec) bool { return s.coll == x.coll }) {
		return cell
	}
	n := int64(1)
	for _, a := range r.model.ints {
		if a.ref.item == x.coll && a.ref.count {
			n = a.v
		}
	}
	if n < 2 {
		return cell
	}
	if x.unsupported {
		return unsolvedCell
	}
	if len(kids) == 0 {
		return "1件"
	}
	// 足すレコードの値は、例の値。条件に合う値が要るなら、解く
	var pins []*fNode
	for _, k := range kids {
		it := &vl.items[k]
		ref := vref{item: k, copy: 1}
		switch {
		case !vl.prep.exHas[k] || it.kind == vText:
		case it.kind == vEnum && !it.ordered:
			pins = append(pins, leaf(lit{kind: lEnum, x: ref, set: 1 << uint(vl.prep.ex[k])}))
		default:
			pins = append(pins, eqNode(vAtom{l: lit{kind: lDiff, x: ref, y: zeroRef, c: vl.prep.ex[k]}, quant: -1}))
		}
	}
	b := r.block
	if b == nil {
		b = vl.all
	}
	k := &vChecker{vl: vl, b: b}
	var elem []*fNode
	if f := copyNode(vl, x.elem, x.coll, 1); f != nil {
		elem = append(elem, f)
	}
	for _, parts := range [][]*fNode{append(slices.Clone(elem), pins...), elem} {
		res := k.solve(k.withAssumes(fAndOf(parts...)))
		if res.status != solveSat {
			continue
		}
		var vs []string
		for _, kid := range kids {
			v := ""
			for _, a := range res.model.ints {
				if a.ref.item == kid && a.ref.copy == 1 {
					v = formatValue(&vl.items[kid], a.v)
				}
			}
			for _, a := range res.model.enums {
				if a.ref.item == kid && a.ref.copy == 1 {
					v = vl.items[kid].enum[a.v]
				}
			}
			if v == "" {
				v = exampleText(vl, kid)
			}
			vs = append(vs, v)
		}
		return "(" + strings.Join(vs, ", ") + ")"
	}
	return unsolvedCell
}
