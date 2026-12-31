package model

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合の条件に合わないレコードの、テストデータの列。条件を1つ外すと集合に入るレコードを足して、行の分岐の式が成り
// 立たなくなる（結果が変わる）値があれば、その値を書く。無ければ「-」、解けなければ「解けなかった」。
type nonMatch struct {
	coll   int32
	header string
	// 足すレコードが満たす、値の項目の条件（集合の要素の式）。条件が無ければ nil
	elem *fNode
	// 列を作れない条件（or など）。行は「解けなかった」
	unsupported bool
}

const unsolvedCell = "解けなかった"

// 列を作る集合 coll の、条件ごとの列。
func (m *Model) nonMatchColumns(coll int32) []nonMatch {
	vl := m.vals
	it := &vl.items[coll]
	if it.coll == "" {
		return nil
	}
	if !it.setGiven() {
		segs := strings.Split(it.coll, ".")
		ref := it.srcRefs[0][1]
		if len(segs) != 2 {
			return nil
		}
		owner := m.collOwner(it.coll)
		if owner == "" || ref == "" {
			return nil
		}
		return []nonMatch{{coll: coll, header: "ほかの" + owner + "の" + segs[1]}}
	}
	var set setOfRecords
	for _, s := range m.starSets {
		if s.given.Name == it.coll {
			set = s
		}
	}
	if set.given == nil || set.given.Set == nil {
		return nil
	}
	var atoms []*syntax.Compare
	var walk func(x syntax.Expr) bool
	walk = func(x syntax.Expr) bool {
		switch x := x.(type) {
		case *syntax.Binary:
			return x.Kind == "and" && walk(x.Left) && walk(x.Right)
		case *syntax.Compare:
			atoms = append(atoms, x)
			return x.Left != nil && len(x.Left.Path) == 1
		}
		return false
	}
	if !walk(set.given.Set) {
		return []nonMatch{{coll: coll, header: it.name + "の条件に合わないレコード", unsupported: true}}
	}
	elem := vl.setElems[set.given]
	var values []*syntax.Compare // 値の項目の条件。elem の and の子と同じ順
	for _, a := range atoms {
		name := a.Left.Path[0]
		if findState(set.entity.Items, name) == nil && m.refs[set.entity][name] == nil {
			values = append(values, a)
		}
	}
	var parts []*fNode
	switch {
	case elem == nil:
	case elem.op == fAnd && len(elem.kids) == len(values):
		parts = elem.kids
	case len(values) == 1:
		parts = []*fNode{elem}
	}
	var out []nonMatch
	for _, bad := range atoms {
		c := nonMatch{coll: coll, elem: elem}
		var texts []string
		for _, a := range atoms {
			t, ok := m.setSubjectPart(a, set.entity, m.givenName)
			if a == bad {
				t, ok = m.negatedPart(a, set.entity)
			}
			c.unsupported = c.unsupported || !ok
			texts = append(texts, t)
		}
		c.header = joinSubject(texts, "で") + set.entity.Name
		if i := slices.Index(values, bad); i >= 0 {
			if len(parts) != len(values) {
				c.unsupported = true
			} else {
				var ks []*fNode
				for j, p := range parts {
					if j == i {
						p = negNode(p, vl.all)
					}
					ks = append(ks, p)
				}
				c.elem = fAndOf(ks...)
			}
		}
		out = append(out, c)
	}
	return out
}

// 条件 a に合わないレコードの言い方。
func (m *Model) negatedPart(a *syntax.Compare, e *syntax.Entity) (string, bool) {
	name := a.Left.Path[0]
	if st := findState(e.Items, name); st != nil {
		// 値は Values か、右辺の名前
		values := a.Values
		if len(values) == 0 && a.Right != nil {
			values = []string{strings.Join(a.Right.Path, ".")}
		}
		var rest []string
		for _, v := range st.Values {
			if !slices.Contains(values, v.Name) {
				rest = append(rest, v.Name)
			}
		}
		if len(rest) == 0 {
			return "", false
		}
		x := *a
		x.Values, x.Right = rest, nil
		return m.setSubjectPart(&x, e, m.givenName)
	}
	if r := m.refs[e][name]; r != nil {
		return name + "がほかの" + r.target.Name, true
	}
	op, ok := map[string]string{"<": ">=", "<=": ">", ">": "<=", ">=": "<", "is": "is not"}[a.Op]
	if !ok || a.Right == nil || a.Right.Lit == "" {
		return "", false
	}
	value := a.Right.Lit
	// 整数の定数は、端を含む語で言う（「1000より小さい」は「999以下」）
	if n, err := strconv.ParseInt(value, 10, 64); err == nil && (op == "<" || op == ">") {
		if op == "<" {
			op, value = "<=", strconv.FormatInt(n-1, 10)
		} else {
			op, value = ">=", strconv.FormatInt(n+1, 10)
		}
	}
	return name + "が" + comparePred(op, value, false, false), true
}

// 関連端の集合 path の、持ち主の entity の名前。
func (m *Model) collOwner(path string) string {
	if e := m.collEnd(path); e != nil && e.from != nil {
		return e.from.Name
	}
	return ""
}

// 式の、集合 coll の中の項目の参照を、写し cp にする。
func copyNode(vl *valueLayer, f *fNode, coll int32, cp int16) *fNode {
	if f == nil {
		return nil
	}
	n := *f
	if f.op == fLit {
		l := f.lit
		move := func(r *vref) {
			if r.item >= 0 && !r.count && vl.items[r.item].parent == coll {
				r.copy = cp
			}
		}
		move(&l.x)
		move(&l.y)
		return leaf(l)
	}
	n.kids = nil
	for _, k := range f.kids {
		n.kids = append(n.kids, copyNode(vl, k, coll, cp))
	}
	if f.op == fAnd {
		return fAndOf(n.kids...)
	}
	if f.op == fOr {
		return fOrOf(n.kids...)
	}
	return f
}

// 行の値の組を固定する葉。skip の集合の件数は固定しない。合計と計算の補助の項目は固定しない。集合の中の項目は、
// elemPins が固定する。
func rowPins(vl *valueLayer, md *vModel, skip int32) []*fNode {
	var out []*fNode
	for _, a := range md.ints {
		if a.ref.item < 0 || a.ref.at != 0 || a.ref.copy > 0 || vl.items[a.ref.item].aux > 0 || a.ref.count && a.ref.item == skip {
			continue
		}
		out = append(out, eqNode(vAtom{l: lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}, quant: -1}))
	}
	for _, a := range md.enums {
		if a.ref.item >= 0 && a.ref.at == 0 && a.ref.copy == 0 {
			out = append(out, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
		}
	}
	return out
}

// つないだ行の、トリガーより前の時点の値を固定する葉。補助の項目は固定しない。
func timePins(vl *valueLayer, md *vModel) []*fNode {
	if md == nil {
		return nil
	}
	var out []*fNode
	for _, a := range md.ints {
		if a.ref.item >= 0 && a.ref.at != 0 && vl.items[a.ref.item].aux == 0 {
			out = append(out, eqNode(vAtom{l: lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}, quant: -1}))
		}
	}
	for _, a := range md.enums {
		if a.ref.item >= 0 && a.ref.at != 0 {
			out = append(out, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
		}
	}
	return out
}

// 集合 coll の要素 1..n を、表に出る値に固定する葉。解いた写しが n より少なければ、残りは表と同じ値（値の項目の条件
// がある集合は解いた1件目、ほかは例の値）。
func elemPins(vl *valueLayer, md *vModel, coll int32, n int64) []*fNode {
	type val struct {
		v    int64
		enum bool
	}
	copies := map[int16]map[int32]val{}
	var order []int16
	put := func(a vAssign, enum bool) {
		if a.ref.copy == 0 || a.ref.item < 0 || vl.items[a.ref.item].parent != coll || vl.items[a.ref.item].aux > 0 {
			return
		}
		if copies[a.ref.copy] == nil {
			copies[a.ref.copy] = map[int32]val{}
			order = append(order, a.ref.copy)
		}
		copies[a.ref.copy][a.ref.item] = val{a.v, enum}
	}
	for _, a := range md.ints {
		put(a, false)
	}
	for _, a := range md.enums {
		put(a, true)
	}
	slices.Sort(order)
	var filler map[int32]val
	if len(order) > 0 && vl.hasElemCond(coll) {
		filler = copies[order[0]]
	}
	var out []*fNode
	for i := range n {
		vals := filler
		if i < int64(len(order)) {
			vals = copies[order[i]]
		}
		for id := range vl.items {
			it := &vl.items[id]
			if it.parent != coll || it.aux > 0 || it.kind == vText {
				continue
			}
			x := vref{item: int32(id), copy: int16(i + 1)}
			v, ok := vals[int32(id)]
			if !ok && vl.prep.exHas[id] {
				v, ok = val{vl.prep.ex[id], it.kind == vEnum && !it.ordered}, true
			}
			switch {
			case !ok:
			case v.enum:
				out = append(out, leaf(lit{kind: lEnum, x: x, set: 1 << uint(v.v)}))
			default:
				out = append(out, eqNode(vAtom{l: lit{kind: lDiff, x: x, y: zeroRef, c: v.v}, quant: -1}))
			}
		}
	}
	return out
}

// 件数が決まった集合の any と all を、要素ごとの or と and に展開する。ソルバーの any と all は、固定した写しを要素と
// 見ないため。
func expandQuant(vl *valueLayer, f *fNode, counts map[int32]int64) *fNode {
	if f == nil {
		return nil
	}
	if f.op == fLit {
		l := f.lit
		n, ok := counts[l.many]
		if l.kind != lQuant || !ok {
			return f
		}
		var ks []*fNode
		for i := range n {
			ks = append(ks, copyNode(vl, l.q, l.many, int16(i+1)))
		}
		if l.all {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	}
	var ks []*fNode
	for _, k := range f.kids {
		ks = append(ks, expandQuant(vl, k, counts))
	}
	switch f.op {
	case fAnd:
		return fAndOf(ks...)
	case fOr:
		return fOrOf(ks...)
	}
	return f
}

// 行 r に、列 c のレコードを足して結果が変わる値。表の値を返す。
func (m *Model) nonMatchCell(r *vValRow, c nonMatch, kids []int32) string {
	vl := m.vals
	if r.model == nil || r.pathF == nil {
		return "-"
	}
	// 前の手順が作るレコードの値が決まらない行は、足すと結果が変わる値を、調べられない
	if c.unsupported || r.chain != nil && len(r.chain.free) > 0 {
		return unsolvedCell
	}
	n := int64(-1)
	for _, a := range r.model.ints {
		if a.ref.count && a.ref.item == c.coll {
			n = a.v
		}
	}
	if n < 0 {
		return "-"
	}
	k := &vChecker{vl: vl, b: r.block}
	// 集合の値の項目の条件（全部の要素が満たす）は、外した実装では成り立たないので、否定する式に入れない
	changed := negNode(dropElemConds(vl, r.pathF, c.coll), r.block)
	// ほかの集合の件数は、行の値の組の件数
	counts := map[int32]int64{}
	for _, a := range r.model.ints {
		if a.ref.count && a.ref.copy == 0 {
			counts[a.ref.item] = a.v
		}
	}
	// 分岐の式が要素を読まなければ、件数だけで決まる。要素の番号の上限を超える件数でも解ける
	elements := c.elem != nil || readsElements(vl, changed, c.coll)
	unknown := false
	for add := int64(1); add <= maxCopies; add++ {
		// 要素の番号の上限より多い件数は、1件も調べられなければ、解けなかった
		if elements && n+add > maxCopies {
			unknown = unknown || add == 1
			break
		}
		counts[c.coll] = n + add
		parts := rowPins(vl, r.model, c.coll)
		// 前の手順の値をつないだ行は、前の時点の値も固定する（前の手順の条件を外して解かないように）
		parts = append(parts, timePins(vl, r.full)...)
		if elements {
			parts = append(parts, elemPins(vl, r.model, c.coll, n)...)
		}
		for other, m := range counts {
			if other != c.coll {
				parts = append(parts, elemPins(vl, r.model, other, m)...)
			}
		}
		parts = append(parts, expandQuant(vl, changed, counts), eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: c.coll, count: true}, y: zeroRef, c: n + add}, quant: -1}))
		for i := range add {
			if f := copyNode(vl, c.elem, c.coll, int16(n+i+1)); f != nil {
				parts = append(parts, f)
			}
		}
		res := k.solve(k.withAssumes(fAndOf(parts...)))
		if res.status == solveUnknown {
			unknown = true
			continue
		}
		if res.status != solveSat {
			continue
		}
		var cells []string
		for i := range add {
			cp := int16(n + i + 1)
			var vs []string
			for _, kid := range kids {
				v := ""
				for _, a := range res.model.ints {
					if a.ref.item == kid && a.ref.copy == cp {
						v = formatValue(&vl.items[kid], a.v)
					}
				}
				for _, a := range res.model.enums {
					if a.ref.item == kid && a.ref.copy == cp {
						v = vl.items[kid].enum[a.v]
					}
				}
				if v == "" {
					v = exampleText(vl, kid)
				}
				vs = append(vs, v)
			}
			if len(kids) > 0 {
				cells = append(cells, "("+strings.Join(vs, ", ")+")")
			}
		}
		if len(kids) == 0 {
			return fmt.Sprintf("%d件", add)
		}
		return strings.Join(cells, " ")
	}
	if unknown {
		return unsolvedCell
	}
	return "-"
}

// 式が、集合 coll の要素を読むか（any と all、要素の項目、合計と計算の補助の項目）。件数は要素でない。
func readsElements(vl *valueLayer, f *fNode, coll int32) bool {
	if f == nil {
		return false
	}
	if f.op == fLit {
		l := f.lit
		if l.kind == lQuant {
			return l.many == coll
		}
		return slices.ContainsFunc([]vref{l.x, l.y}, func(r vref) bool {
			return r.item >= 0 && !r.count && (vl.items[r.item].parent == coll || vl.items[r.item].aux > 0)
		})
	}
	return slices.ContainsFunc(f.kids, func(k *fNode) bool { return readsElements(vl, k, coll) })
}

// 経路の式の and から、否定する式に入れない葉を外す。集合 coll の全部の要素が値の項目の条件を満たす葉と、coll の
// どれかの要素についての葉。
func dropElemConds(vl *valueLayer, f *fNode, coll int32) *fNode {
	if f == nil {
		return nil
	}
	if f.op == fLit {
		l := f.lit
		// 集合のどれかのレコードについての条件は、レコードを足しても成り立つままなので、否定する式に入れない
		if l.kind == lQuant && !l.all && l.many == coll {
			return nTrue
		}
		if l.kind == lQuant && l.all && l.many == coll {
			for g, q := range vl.setElems {
				if vl.collOf[g.Name] == coll && (l.q == q || reflect.DeepEqual(l.q, q)) {
					return nTrue
				}
			}
		}
		return f
	}
	if f.op != fAnd {
		return f
	}
	var ks []*fNode
	for _, k := range f.kids {
		ks = append(ks, dropElemConds(vl, k, coll))
	}
	return fAndOf(ks...)
}
