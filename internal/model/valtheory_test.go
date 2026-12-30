package model

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値のブロックを読み、assume の式を全部「かつ」でつないで解く。
func solveAssumes(t *testing.T, block string) (solveResult, *vBlock) {
	t.Helper()
	return solveAssumesLimit(t, block, maxSolveSteps)
}

func solveAssumesLimit(t *testing.T, block string, limit int) (solveResult, *vBlock) {
	t.Helper()
	var files []*syntax.File
	for i, src := range []string{valuesShop, "values T {\n" + block + "\n}"} {
		f, errs := syntax.Parse(string(rune('a'+i))+".furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		// 例と範囲外の検査の文は、ここで解く式と関わらない
		if !d.Note && strings.HasPrefix(d.Path, "b.") && !strings.Contains(d.Msg, "needs an example") && !strings.Contains(d.Msg, "no branch handles it") && !strings.Contains(d.Msg, "aspect max") {
			t.Fatalf("検査のエラー: %v", d)
		}
	}
	b := m.vals.blocks[0]
	for _, d := range b.prepareSolve() {
		t.Fatalf("準備のエラー: %s", d.msg)
	}
	c := &compiler{b: b}
	var ks []*fNode
	for _, a := range b.assumes {
		ks = append(ks, c.node(a))
	}
	if len(c.errs) > 0 {
		t.Fatalf("式のエラー: %v", c.errs)
	}
	return solveFormulaLimit(b, fAndOf(ks...), limit), b
}

// 値の組を、名前と値の文にする。
func modelText(b *vBlock, m *vModel) string {
	var out []string
	for _, a := range m.ints {
		it := b.items[a.ref.item]
		name := it.name
		if a.ref.count {
			name = "count " + name
		}
		if a.ref.copy > 0 {
			name = fmt.Sprintf("%s#%d", name, a.ref.copy)
		}
		if a.ref.at != 0 {
			name = fmt.Sprintf("%s@%d", name, a.ref.at)
		}
		if it.kind == vEnum {
			out = append(out, name+"="+it.enum[a.v])
			continue
		}
		out = append(out, fmt.Sprintf("%s=%d", name, a.v))
	}
	for _, a := range m.enums {
		out = append(out, b.items[a.ref.item].name+"="+b.items[a.ref.item].enum[a.v])
	}
	for _, o := range m.opaque {
		out = append(out, fmt.Sprintf("%s:%v", b.rules[o.key.a].decl.Name, o.pos))
	}
	return strings.Join(out, " ")
}

func TestSolveSmall(t *testing.T) {
	const items = `item a: int 0..10 by 購入者
item b: int 0..10 by 購入者
item n: int 0.. by 購入者 { example 10 }
item 上限: int 0.. of サーバー.商品
bound 境界: int of サーバー
item k: int 0..境界 by 購入者
item e: 甲 | 乙 | 丙 by 購入者
item r: 一般 < シルバー < ゴールド by 購入者
item t: text 0..20 by 購入者
item m1: month by 購入者
item m2: month of environment
item 明細: many 0.. of サーバー.カート {
  example count 2
  item 数: int 1..99 { example 3 }
  item 在庫: int 0.. { example 10 }
}
rule 形(v: text) { describe "形" }
rule 実在(v: text) { requires 形(v) }
rule 小さい(v: int) { v <= 3 }
`
	cases := []struct {
		name, assumes string
		want          solveStatus
		model         string
	}{
		{"差の制約", "assume a > 5\nassume a < 7", solveSat, "a=6"},
		{"差の制約の矛盾", "assume a < b\nassume b < a", solveUnsat, ""},
		{"足し引き", "assume a + 1 > b\nassume b >= a + 1", solveUnsat, ""},
		{"範囲の外", "assume a > 10", solveUnsat, ""},
		{"例に近い値", "assume n >= 3", solveSat, "n=10"},
		{"例が区間の外", "assume n <= 5", solveSat, "n=5"},
		{"is not", "assume a is not 0\nassume a <= 1", solveSat, "a=1"},
		{"値の分からない境界", "assume k > 境界", solveUnsat, ""},
		{"境界どうし", "assume 上限 <= 境界\nassume a > 境界\nassume a < 上限", solveUnsat, ""},
		{"列挙", "assume e is 甲 | 乙\nassume e is not 甲", solveSat, "e=乙"},
		{"列挙の矛盾", "assume e is 甲\nassume e is not 甲", solveUnsat, ""},
		{"順序のある列挙", "assume r >= シルバー\nassume r is not ゴールド", solveSat, "r=シルバー"},
		{"順序のある列挙の範囲", "assume r > ゴールド", solveUnsat, ""},
		{"中身の分からない条件", "assume 形(t)\nassume not 形(t)", solveUnsat, ""},
		{"requires", "assume 実在(t)\nassume not 形(t)", solveUnsat, ""},
		{"requires の逆は成り立つ", "assume 形(t)\nassume not 実在(t)", solveSat, "形:true 実在:false"},
		{"中身のある rule", "assume 小さい(a)\nassume a >= 3", solveSat, "a=3"},
		{"中身のある rule の否定", "assume not 小さい(a)\nassume a <= 3", solveUnsat, ""},
		{"月", "assume m1 >= m2\nassume m1 < m2", solveUnsat, ""},
		{"月の定数", "assume m1 >= 2027-02\nassume m1 <= 2027-02", solveSat, ""},
		{"any と all", "assume any 明細.数 > 明細.在庫\nassume all 明細.数 <= 明細.在庫", solveUnsat, ""},
		{"0件の any", "assume count 明細 is 0\nassume any 明細.数 > 明細.在庫", solveUnsat, ""},
		{"0件の all", "assume count 明細 is 0\nassume all 明細.数 > 明細.在庫", solveSat, "count 明細=0"},
		{"1件以上の all", "assume count 明細 >= 1\nassume all 明細.数 > 明細.在庫", solveSat, "count 明細=2 明細.数#1=3 明細.在庫#1=2"},
		{"別の要素が要る", "assume count 明細 <= 1\nassume any 明細.数 > 5\nassume any 明細.数 < 3", solveUnsat, ""},
		{"同じ要素で足りる", "assume count 明細 <= 1\nassume any 明細.数 > 5\nassume any 明細.数 < 9", solveSat, ""},
		{"2件あれば足りる", "assume count 明細 <= 2\nassume any 明細.数 > 5\nassume any 明細.数 < 3", solveSat, ""},
		{"all と外の項目", "assume all 明細.数 <= a\nassume any 明細.数 > 4\nassume a < 5", solveUnsat, ""},
		{"or の場合分け", "assume a < 2 or a > 8\nassume a <= 9\nassume a is not 1\nassume a is not 9", solveSat, "a=0"},
		{"or の全部が矛盾", "assume a < 2 or a > 8\nassume a >= 2\nassume a <= 8", solveUnsat, ""},
		{"implies", "assume count 明細 is 0 implies e is 甲\nassume count 明細 is 0\nassume e is 乙", solveUnsat, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, b := solveAssumes(t, items+c.assumes)
			if res.status != c.want {
				t.Fatalf("status = %d, want %d (why %d)", res.status, c.want, res.why)
			}
			if c.model != "" && res.model != nil {
				got := modelText(b, res.model)
				for _, w := range strings.Fields(c.model) {
					if !strings.Contains(" "+got+" ", " "+w+" ") {
						t.Fatalf("model = %q, want %q", got, c.model)
					}
				}
			}
		})
	}
}

// 上限を超えたら、通ったことにせず、解けなかったと返す。
func TestSolveLimits(t *testing.T) {
	t.Run("手数", func(t *testing.T) {
		var sb strings.Builder
		for i := 0; i < 12; i++ {
			fmt.Fprintf(&sb, "item x%d: int 0..9 by 購入者\n", i)
		}
		for i := 0; i < 12; i++ {
			fmt.Fprintf(&sb, "assume x%d < 3 or x%d > 5\n", i, i)
		}
		for i := 0; i < 11; i++ {
			fmt.Fprintf(&sb, "assume x%d <= x%d + 9\n", i, i+1)
		}
		res, _ := solveAssumesLimit(t, sb.String(), 20)
		if res.status != solveUnknown || res.why != whySteps {
			t.Fatalf("res = %+v", res)
		}
	})
	t.Run("変数", func(t *testing.T) {
		var sb strings.Builder
		for i := 0; i <= maxDBMVars; i++ {
			fmt.Fprintf(&sb, "item x%d: int 0.. by 購入者\n", i)
		}
		for i := 0; i < maxDBMVars; i++ {
			fmt.Fprintf(&sb, "assume x%d < x%d\n", i, i+1)
		}
		res, _ := solveAssumes(t, sb.String())
		if res.status != solveUnknown || res.why != whyVars {
			t.Fatalf("res = %+v", res)
		}
	})
	t.Run("写し", func(t *testing.T) {
		var sb strings.Builder
		sb.WriteString("item 明細: many 0.. of サーバー.カート { item 数: int 0.. }\n")
		for i := 0; i <= maxCopies; i++ {
			fmt.Fprintf(&sb, "assume any 明細.数 is %d\n", i)
		}
		res, _ := solveAssumes(t, sb.String())
		if res.status != solveUnknown || res.why != whyCopies {
			t.Fatalf("res = %+v", res)
		}
	})
}

// 小さい範囲の項目で、値の組を全部並べて調べた結果と、解いた結果を比べる。
// 項目: a、b（int 0..3）、e（列挙3つ）、r（順序のある列挙3つ）、一覧 L（0..2件、要素は x: int 0..2）、
// 中身の分からない条件 p0、p1（p1 は p0 を前提にする）。
func TestSolveAgainstEnumeration(t *testing.T) {
	b := enumBlock()
	rng := rand.New(rand.NewSource(1))
	g := &formulaGen{b: b, rng: rng}
	sat, unsat := 0, 0
	for i := 0; i < 400; i++ {
		f := fAndOf(g.node(3), g.node(2), g.node(2), g.leaf())
		want := enumerateSat(b, f)
		res := solveFormula(b, f)
		if res.status == solveUnknown {
			t.Fatalf("%d: unknown (why %d)", i, res.why)
		}
		if (res.status == solveSat) != want {
			t.Fatalf("%d: solve = %d, enumeration = %v\n%s", i, res.status, want, dumpNode(b, f))
		}
		if want {
			sat++
			asg, ok := modelAssignment(b, res.model)
			if !ok || !evalNode(b, f, asg, nil) {
				t.Fatalf("%d: the model does not satisfy the formula: %+v\n%s", i, res.model, dumpNode(b, f))
			}
		} else {
			unsat++
		}
	}
	if sat < 50 || unsat < 50 {
		t.Fatalf("偏った題材: sat %d, unsat %d", sat, unsat)
	}
}

const (
	eA = iota
	eB
	eE
	eR
	eL
	eX
	eT
)

// 項目だけを持つブロック。全部の項目を、ブロックで宣言して使う。
func testBlock(items []vItem) *vBlock {
	b := &vBlock{vShared: &vShared{items: items}}
	for i := range items {
		b.own = append(b.own, int32(i))
	}
	b.use = b.own
	return b
}

func enumBlock() *vBlock {
	lit := func(s string) *vOperand { return &vOperand{item: -1, lit: s} }
	b := testBlock([]vItem{
		{name: "a", kind: vInt, low: lit("0"), high: lit("3"), parent: -1},
		{name: "b", kind: vInt, low: lit("0"), high: lit("3"), parent: -1},
		{name: "e", kind: vEnum, enum: []string{"甲", "乙", "丙"}, parent: -1},
		{name: "r", kind: vEnum, enum: []string{"一般", "シルバー", "ゴールド"}, ordered: true, parent: -1},
		{name: "L", kind: vMany, low: lit("0"), high: lit("2"), parent: -1},
		{name: "L.x", kind: vInt, low: lit("0"), high: lit("2"), parent: eL},
		{name: "t", kind: vText, parent: -1},
	})
	b.prepareSolve()
	return b
}

type formulaGen struct {
	b   *vBlock
	rng *rand.Rand
}

var p0Key = opaqueKey{kind: 0, a: 0, b: eT, c: -1, d: -1}
var p1Key = opaqueKey{kind: 0, a: 1, b: eT, c: -1, d: -1}

func (g *formulaGen) leaf() *fNode {
	r := g.rng
	refs := []vref{zeroRef, {item: eA}, {item: eB}, {item: eR}, {item: eL, count: true}}
	switch r.Intn(6) {
	case 0, 1:
		x, y := refs[r.Intn(len(refs))], refs[r.Intn(len(refs))]
		return leaf(lit{kind: lDiff, x: x, y: y, c: int64(r.Intn(7) - 3)})
	case 2:
		return leaf(lit{kind: lEnum, x: vref{item: eE}, set: uint64(r.Intn(6) + 1)})
	case 3:
		if r.Intn(2) == 0 {
			return leaf(lit{kind: lOpaque, key: p0Key, pos: r.Intn(2) == 0})
		}
		return leaf(lit{kind: lOpaque, key: p1Key, pos: r.Intn(2) == 0, req: leaf(lit{kind: lOpaque, key: p0Key, pos: true})})
	default:
		inner := []vref{zeroRef, {item: eA}, {item: eX}}
		q := func() *fNode {
			x := vref{item: eX}
			y := inner[r.Intn(len(inner))]
			if r.Intn(2) == 0 {
				x, y = y, x
			}
			return leaf(lit{kind: lDiff, x: x, y: y, c: int64(r.Intn(5) - 2)})
		}
		body := q()
		if r.Intn(3) == 0 {
			body = fOrOf(body, q())
		}
		return leaf(lit{kind: lQuant, all: r.Intn(2) == 0, q: body, many: eL})
	}
}

func (g *formulaGen) node(depth int) *fNode {
	if depth == 0 || g.rng.Intn(3) == 0 {
		return g.leaf()
	}
	n := 2 + g.rng.Intn(2)
	var ks []*fNode
	for i := 0; i < n; i++ {
		ks = append(ks, g.node(depth-1))
	}
	switch g.rng.Intn(3) {
	case 0:
		return fAndOf(ks...)
	case 1:
		return fOrOf(ks...)
	}
	return negNode(fAndOf(ks...), g.b)
}

// 値の組。L は要素の x の並び。
type enumAsg struct {
	a, b, e, r int64
	l          []int64
	p0, p1     bool
	blk        *vBlock // 補助の項目のつながりを読む
}

func (s *enumAsg) val(r vref, elem int64) int64 {
	if r.item < 0 {
		return 0
	}
	if it := &s.blk.items[r.item]; it.aux > 0 {
		ln := &s.blk.links[it.aux-1]
		if ln.kind == linkListSum {
			var v int64
			for _, x := range s.l {
				v += ln.c
				for _, t := range ln.ts {
					v += t.k * s.val(t.ref, x)
				}
			}
			return v
		}
		if isDivLink(ln.kind) {
			y := ln.c
			if len(ln.ts) > 1 {
				y = s.val(ln.ts[1].ref, elem)
			}
			v, ok := divValue(ln.kind, s.val(ln.ts[0].ref, elem), y)
			if !ok {
				panic("0で割った")
			}
			return v
		}
		if ln.kind == linkMul {
			return s.val(ln.ts[0].ref, elem) * s.val(ln.ts[1].ref, elem)
		}
		v := ln.c
		for _, t := range ln.ts {
			v += t.k * s.val(t.ref, elem)
		}
		return v
	}
	switch r.item {
	case eA:
		return s.a
	case eB:
		return s.b
	case eR:
		return s.r
	case eL:
		return int64(len(s.l))
	case eX:
		return elem
	}
	panic("unknown ref")
}

func evalNode(b *vBlock, n *fNode, s *enumAsg, elem *int64) bool {
	switch n.op {
	case fTrue:
		return true
	case fFalse:
		return false
	case fAnd:
		for _, k := range n.kids {
			if !evalNode(b, k, s, elem) {
				return false
			}
		}
		return true
	case fOr:
		for _, k := range n.kids {
			if evalNode(b, k, s, elem) {
				return true
			}
		}
		return false
	}
	l := n.lit
	var e int64
	if elem != nil {
		e = *elem
	}
	switch l.kind {
	case lDiff:
		return s.val(l.x, e)-s.val(l.y, e) <= l.c
	case lEnum:
		return l.set&(1<<uint(s.e)) != 0
	case lOpaque:
		v := s.p0
		if l.key == p1Key {
			v = s.p1
		}
		return v == l.pos
	case lQuant:
		for _, x := range s.l {
			x := x
			ok := evalNode(b, l.q, s, &x)
			if l.all && !ok {
				return false
			}
			if !l.all && ok {
				return true
			}
		}
		return l.all
	}
	return false
}

func enumerateSat(b *vBlock, f *fNode) bool {
	var lists [][]int64
	lists = append(lists, nil)
	for x := int64(0); x <= 2; x++ {
		lists = append(lists, []int64{x})
		for y := int64(0); y <= 2; y++ {
			lists = append(lists, []int64{x, y})
		}
	}
	s := &enumAsg{blk: b}
	for s.a = 0; s.a <= 3; s.a++ {
		for s.b = 0; s.b <= 3; s.b++ {
			for s.e = 0; s.e < 3; s.e++ {
				for s.r = 0; s.r < 3; s.r++ {
					for _, l := range lists {
						s.l = l
						for p := 0; p < 4; p++ {
							s.p0, s.p1 = p&1 != 0, p&2 != 0
							if s.p1 && !s.p0 {
								continue
							}
							if evalNode(b, f, s, nil) {
								return true
							}
						}
					}
				}
			}
		}
	}
	return false
}

// 解いた値の組を、並べて調べる形の値の組に直す。範囲外の値があれば偽。
func modelAssignment(b *vBlock, m *vModel) (*enumAsg, bool) {
	s := &enumAsg{blk: b}
	copies := map[int16]int64{}
	count := int64(-1)
	in := func(v, lo, hi int64) bool { return v >= lo && v <= hi }
	for _, a := range m.ints {
		switch {
		case a.ref.item == eA:
			s.a = a.v
			if !in(a.v, 0, 3) {
				return nil, false
			}
		case a.ref.item == eB:
			s.b = a.v
			if !in(a.v, 0, 3) {
				return nil, false
			}
		case a.ref.item == eR:
			s.r = a.v
			if !in(a.v, 0, 2) {
				return nil, false
			}
		case a.ref.item == eL && a.ref.count:
			count = a.v
		case a.ref.item == eX:
			if !in(a.v, 0, 2) {
				return nil, false
			}
			copies[a.ref.copy] = a.v
		}
	}
	for _, a := range m.enums {
		s.e = a.v
	}
	for _, o := range m.opaque {
		if o.key == p0Key {
			s.p0 = o.pos
		} else {
			s.p1 = o.pos
		}
	}
	if s.p1 {
		s.p0 = true
	}
	if count < 0 {
		count = int64(len(copies))
	}
	if count < int64(len(copies)) || count > 2 {
		return nil, false
	}
	for cp := int16(1); cp <= 32; cp++ {
		if v, ok := copies[cp]; ok {
			s.l = append(s.l, v)
		}
	}
	for int64(len(s.l)) < count {
		if len(s.l) > 0 {
			s.l = append(s.l, s.l[0])
		} else {
			s.l = append(s.l, 0)
		}
	}
	return s, true
}

func dumpNode(b *vBlock, n *fNode) string {
	switch n.op {
	case fTrue:
		return "true"
	case fFalse:
		return "false"
	case fAnd, fOr:
		var ks []string
		for _, k := range n.kids {
			ks = append(ks, dumpNode(b, k))
		}
		sep := " and "
		if n.op == fOr {
			sep = " or "
		}
		return "(" + strings.Join(ks, sep) + ")"
	}
	l := n.lit
	name := func(r vref) string {
		if r.item < 0 {
			return "0"
		}
		if r.count {
			return "count " + b.items[r.item].name
		}
		return b.items[r.item].name
	}
	switch l.kind {
	case lDiff:
		return fmt.Sprintf("%s-%s<=%d", name(l.x), name(l.y), l.c)
	case lEnum:
		return fmt.Sprintf("e∈%03b", l.set)
	case lOpaque:
		return fmt.Sprintf("p%d=%v", l.key.a, l.pos)
	}
	q := "any"
	if l.all {
		q = "all"
	}
	return q + "[" + dumpNode(b, l.q) + "]"
}
