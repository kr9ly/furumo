package model

import (
	"math/rand"
	"strings"
	"testing"
)

// 文字列の項目3つ（文字の数0..2）について、値の組を全部並べて調べた結果と、解いた結果を比べる。
// 文字は a、b、c と、どの正規表現にも出てこない文字の代わりの d と、改行（. に当てはまらない）。
var textPats = []string{`a*`, `(ab)*`, `[ab]b?`, `.?a`, `[^a]+`, `c|aa`, ``, `.*`, `[bc]`}
var textConsts = []string{"a", "ab", "", "dd"}

func textBlock(t *testing.T) *vBlock {
	lit := func(s string) *vOperand { return &vOperand{item: -1, lit: s} }
	b := testBlock([]vItem{
		{name: "t", kind: vText, low: lit("0"), high: lit("2"), parent: -1},
		{name: "u", kind: vText, low: lit("0"), high: lit("2"), parent: -1},
		{name: "w", kind: vText, low: lit("0"), high: lit("2"), parent: -1},
	})
	for _, p := range textPats {
		b.markPattern(b.intern(p), nil, nil)
	}
	for _, c := range textConsts {
		b.internConst(c)
	}
	b.prepareSolve()
	for _, d := range b.buildRegexes() {
		t.Fatalf("regex: %s", d.msg)
	}
	return b
}

func TestTextAgainstEnumeration(t *testing.T) {
	b := textBlock(t)
	rng := rand.New(rand.NewSource(3))
	strs := []string{""}
	for _, x := range "abcd\n" {
		strs = append(strs, string(x))
		for _, y := range "abcd\n" {
			strs = append(strs, string(x)+string(y))
		}
	}
	patID := func(i int) int32 { return b.intern(textPats[i]) }
	constID := func(i int) int32 { return b.internConst(textConsts[i]) }
	leafGen := func() *fNode {
		it := int32(rng.Intn(3))
		switch rng.Intn(4) {
		case 0, 1:
			return leaf(lit{kind: lOpaque, key: opaqueKey{kind: 1, a: it, b: patID(rng.Intn(len(textPats)))}, pos: rng.Intn(2) == 0})
		case 2:
			return leaf(lit{kind: lOpaque, key: opaqueKey{kind: 3, a: it, b: constID(rng.Intn(len(textConsts)))}, pos: rng.Intn(2) == 0})
		}
		a, c := int32(rng.Intn(3)), int32(rng.Intn(3))
		if a == c {
			c = (a + 1) % 3
		}
		if a > c {
			a, c = c, a
		}
		return leaf(lit{kind: lOpaque, key: opaqueKey{kind: 2, a: a, b: c}, pos: rng.Intn(2) == 0})
	}
	var node func(d int) *fNode
	node = func(d int) *fNode {
		if d == 0 || rng.Intn(3) == 0 {
			return leafGen()
		}
		var ks []*fNode
		for i := 0; i < 2+rng.Intn(2); i++ {
			ks = append(ks, node(d-1))
		}
		switch rng.Intn(3) {
		case 0:
			return fAndOf(ks...)
		case 1:
			return fOrOf(ks...)
		}
		return negNode(fAndOf(ks...), b)
	}
	re := func(id int32, s string) bool {
		if g := b.tgroups[0]; b.strKind[id]&strPattern != 0 && g.rx[id] != nil {
			return g.rx[id].dfa.matches(g.alpha, s)
		}
		return false
	}
	var eval func(n *fNode, v [3]string) bool
	eval = func(n *fNode, v [3]string) bool {
		switch n.op {
		case fTrue:
			return true
		case fFalse:
			return false
		case fAnd:
			for _, k := range n.kids {
				if !eval(k, v) {
					return false
				}
			}
			return true
		case fOr:
			for _, k := range n.kids {
				if eval(k, v) {
					return true
				}
			}
			return false
		}
		k := n.lit.key
		var got bool
		switch k.kind {
		case 1:
			got = re(k.b, v[k.a])
		case 3:
			got = v[k.a] == b.strs[k.b]
		case 2:
			got = v[k.a] == v[k.b]
		}
		return got == n.lit.pos
	}
	sat, unsat := 0, 0
	for i := 0; i < 300; i++ {
		f := fAndOf(node(3), node(2), leafGen())
		want := false
		for _, x := range strs {
			for _, y := range strs {
				for _, z := range strs {
					if eval(f, [3]string{x, y, z}) {
						want = true
						break
					}
				}
				if want {
					break
				}
			}
			if want {
				break
			}
		}
		res := solveFormula(b, f)
		if res.status == solveUnknown {
			t.Fatalf("%d: unknown %d", i, res.why)
		}
		if (res.status == solveSat) != want {
			t.Fatalf("%d: solve %d, enumeration %v\n%s", i, res.status, want, dumpText(b, f))
		}
		if !want {
			unsat++
			continue
		}
		sat++
		var v [3]string
		for _, x := range res.model.texts {
			v[x.item] = x.s
		}
		for j := range v {
			if len([]rune(v[j])) > 2 {
				t.Fatalf("%d: %q is longer than 2", i, v[j])
			}
		}
		if !eval(f, v) {
			t.Fatalf("%d: the model %q does not satisfy\n%s", i, v, dumpText(b, f))
		}
	}
	if sat < 50 || unsat < 50 {
		t.Fatalf("偏った題材: sat %d, unsat %d", sat, unsat)
	}
}

func dumpText(b *vBlock, n *fNode) string {
	switch n.op {
	case fAnd, fOr:
		var ks []string
		for _, k := range n.kids {
			ks = append(ks, dumpText(b, k))
		}
		sep := " and "
		if n.op == fOr {
			sep = " or "
		}
		return "(" + strings.Join(ks, sep) + ")"
	case fLit:
		k := n.lit.key
		neg := ""
		if !n.lit.pos {
			neg = "not "
		}
		names := "tuw"
		switch k.kind {
		case 1:
			return neg + string(names[k.a]) + "~/" + b.strs[k.b] + "/"
		case 3:
			return neg + string(names[k.a]) + "=\"" + b.strs[k.b] + "\""
		}
		return neg + string(names[k.a]) + "=" + string(names[k.b])
	}
	return "?"
}

// is not でつながった項目が9個。言語の文字列が足りるなら成り立ち、8個しかなければ成り立たない。
func TestTextManyInequalities(t *testing.T) {
	for _, c := range []struct {
		pat  string
		want solveStatus
	}{{`[a-z]`, solveSat}, {`[a-h]`, solveUnsat}, {`[a-h]+`, solveSat}} {
		lit0 := func(s string) *vOperand { return &vOperand{item: -1, lit: s} }
		var items []vItem
		for i := 0; i < 9; i++ {
			items = append(items, vItem{name: string(rune('p' + i)), kind: vText, low: lit0("0"), high: lit0("3"), parent: -1})
		}
		b := testBlock(items)
		id := b.intern(c.pat)
		b.markPattern(id, nil, nil)
		b.prepareSolve()
		b.buildRegexes()
		var ks []*fNode
		for i := int32(0); i < 9; i++ {
			ks = append(ks, leaf(lit{kind: lOpaque, key: opaqueKey{kind: 1, a: i, b: id}, pos: true}))
			for j := i + 1; j < 9; j++ {
				ks = append(ks, leaf(lit{kind: lOpaque, key: opaqueKey{kind: 2, a: i, b: j}, pos: false}))
			}
		}
		res := solveFormula(b, fAndOf(ks...))
		if res.status != c.want {
			t.Fatalf("%s: status %d (why %d), want %d", c.pat, res.status, res.why, c.want)
		}
		if res.status == solveSat {
			seen := map[string]bool{}
			for _, x := range res.model.texts {
				if seen[x.s] {
					t.Fatalf("%s: %q is used twice", c.pat, x.s)
				}
				seen[x.s] = true
			}
		}
	}
}
