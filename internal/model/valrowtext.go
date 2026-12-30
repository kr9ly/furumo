package model

import (
	"unicode/utf8"

	"github.com/kr9ly/furumo/internal/syntax"
)

type syntaxValueExample = syntax.ValueExample

// 値の表の、文字列の項目の行。
//
// 文字列は、書く側の例を元に、決まった変え方で作る（道具が一から作ると、`.` に制御文字を選ぶような、不自然な文字列になる）。
// 変え方は、項目にかかる正規表現ごとに、次のとおり。どれも、正規表現の自動機械で当てはまるかを確かめながら作る。
//   - 文字の数の下端: 例から、当てはまるまま消せる文字を、後ろから消していく（先頭の文字が残る）
//   - 文字の数の上端: 例の文字を、当てはまるまま繰り返していく（項目の範囲の上端か、maxTextRowLen まで）
//   - 1文字足りない: 下端の文字列から、もう1文字消したもの（当てはまらないもの）
//   - 1文字多い: 上端の文字列に、もう1文字足したもの（当てはまらないもの）
//   - 種類の外: 例の文字を1つ、当てはまらなくなる文字に替えたもの。替える文字は、アルファベットの代表の文字を、読みやすい順に
//   - 空の文字列
//
// ほかに、名前を付けた条件（rule）の、満たす例と満たさない例。
// 作った文字列は、テストケースごとに、経路の条件に入れて解き、入るテストケースの行にする（節の中で最初のテストケースだけ）。
// 当てはまらない文字列（無効な値）は、操作で入れる項目だけ。項目の範囲（文字の数）の外の文字列は出さない。

// 作る文字列の長さの上限。範囲の上端がこれより大きければ、上端の行は、この長さで止める。
const maxTextRowLen = 1000

type textCand struct {
	s    string
	aim  vAim
	desc string // 鍵と説明の元（"len min /re/"）
}

// 項目 x の文字列の候補。並びは、行の順。
func (d *rowDeriver) textCands(x int32) []textCand {
	b := d.k.b
	p := b.prep
	it := &b.items[x]
	var out []textCand
	have := map[string]bool{}
	add := func(s, desc string, aim vAim) {
		if have[s] {
			return
		}
		n := int64(utf8.RuneCountInString(s))
		if n < p.tlo[x] || p.thiHas[x] && n > p.thi[x] {
			return
		}
		have[s] = true
		out = append(out, textCand{s: s, aim: aim, desc: desc})
	}
	input := it.src == srcBy
	ex, hasEx := "", false
	if p.texHas[x] {
		ex, hasEx = p.tex[x], true
	}
	limit := int64(maxTextRowLen)
	if p.thiHas[x] && p.thi[x] < limit {
		limit = p.thi[x]
	}
	g := b.textGroup(x)
	for _, id := range d.regexesOf(x) {
		if g == nil || g.alpha == nil || !g.usable(id) {
			continue
		}
		dfa, alpha := g.automaton(id), g.alpha
		if !hasEx || !dfa.matches(alpha, ex) {
			continue
		}
		re := "/" + b.strs[id] + "/"
		match := func(s string) bool { return dfa.matches(alpha, s) }
		short := shrinkText(ex, match)
		long := growText(ex, match, int(limit))
		// untested min と max は、文字の数の下の端と上の端の文字列の行を外す
		if !hasAspect(it, "min") {
			add(short, "len min "+re, aimEnd)
		}
		if !hasAspect(it, "max") {
			add(long, "len max "+re, aimEnd)
		}
		if !input {
			continue
		}
		if s, ok := oneOff(short, false, match); ok && !hasAspect(it, "under") {
			add(s, "one less "+re, aimInvalid)
		}
		if int64(utf8.RuneCountInString(long)) < limit {
			if s, ok := oneOff(long, true, match); ok && !hasAspect(it, "over") {
				add(s, "one more "+re, aimInvalid)
			}
		}
		if s, ok := outOfClass(alpha, ex, match); ok {
			add(s, "other char "+re, aimInvalid)
		}
	}
	if input && !hasAspect(it, "empty") {
		add("", "empty", aimInvalid)
	}
	// 名前を付けた条件の例
	for _, rl := range d.rulesOf(x) {
		for _, ri := range rl.decl.Items {
			e, ok := ri.(*syntaxValueExample)
			if !ok || len(e.Values) != 1 || e.Values[0].Str == nil {
				continue
			}
			if e.Not {
				if input {
					add(*e.Values[0].Str, "example not "+rl.decl.Name, aimInvalid)
				}
				continue
			}
			add(*e.Values[0].Str, "example "+rl.decl.Name, aimRep)
		}
	}
	return out
}

// 項目 x にかかる正規表現の番号（条件の行に出る順）。
func (d *rowDeriver) regexesOf(x int32) []int32 {
	var out []int32
	var walk func(n *fNode)
	walk = func(n *fNode) {
		if n == nil {
			return
		}
		switch n.op {
		case fAnd, fOr:
			for _, k := range n.kids {
				walk(k)
			}
		case fLit:
			l := n.lit
			switch l.kind {
			case lOpaque:
				if l.key.kind == 1 && l.key.a == x && !containsInt32(out, l.key.b) {
					out = append(out, l.key.b)
				}
				walk(l.req)
			case lQuant:
				walk(l.q)
			}
		}
	}
	for _, f := range d.k.b.rowF {
		walk(f)
	}
	return out
}

// 項目 x を引数にとる、中身の分からない rule。
func (d *rowDeriver) rulesOf(x int32) []*vRule {
	var out []*vRule
	var walk func(n *fNode)
	walk = func(n *fNode) {
		if n == nil {
			return
		}
		switch n.op {
		case fAnd, fOr:
			for _, k := range n.kids {
				walk(k)
			}
		case fLit:
			l := n.lit
			if l.kind == lOpaque && l.key.kind == 0 && (l.key.b == x || l.key.c == x || l.key.d == x) {
				rl := d.k.b.rules[l.key.a]
				found := false
				for _, r := range out {
					found = found || r == rl
				}
				if !found {
					out = append(out, rl)
				}
			}
			if l.kind == lQuant {
				walk(l.q)
			}
		}
	}
	for _, f := range d.k.b.rowF {
		walk(f)
	}
	return out
}

// 当てはまるまま、後ろから1文字ずつ消していく。
func shrinkText(s string, match func(string) bool) string {
	rs := []rune(s)
	for changed := true; changed; {
		changed = false
		for i := len(rs) - 1; i >= 0; i-- {
			t := append(append([]rune(nil), rs[:i]...), rs[i+1:]...)
			if match(string(t)) {
				rs, changed = t, true
				break
			}
		}
	}
	return string(rs)
}

// 当てはまるまま、文字を繰り返していく。同じ位置を先に繰り返す。長さは limit まで。
func growText(s string, match func(string) bool, limit int) string {
	rs := []rune(s)
	for i := 0; i < len(rs) && len(rs) < limit; {
		t := append(append(append([]rune(nil), rs[:i+1]...), rs[i]), rs[i+1:]...)
		if match(string(t)) {
			rs = t
			continue
		}
		i++
	}
	return string(rs)
}

// 1文字消すか（more が偽）、1文字繰り返して（真）、当てはまらなくなる文字列。前の位置から。
func oneOff(s string, more bool, match func(string) bool) (string, bool) {
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		var t []rune
		if more {
			t = append(append(append([]rune(nil), rs[:i+1]...), rs[i]), rs[i+1:]...)
		} else {
			t = append(append([]rune(nil), rs[:i]...), rs[i+1:]...)
		}
		if !match(string(t)) {
			return string(t), true
		}
	}
	return "", false
}

// 1文字を、当てはまらなくなる文字に替えた文字列。替える文字は、記号の代表の文字（読みやすい順）。
func outOfClass(a *vAlpha, s string, match func(string) bool) (string, bool) {
	rs := []rune(s)
	order := readableSyms(a)
	for i := range rs {
		for _, sym := range order {
			r := a.rep[sym]
			if r == rs[i] {
				continue
			}
			t := append([]rune(nil), rs...)
			t[i] = r
			if !match(string(t)) {
				return string(t), true
			}
		}
	}
	return "", false
}

// 記号を、代表の文字の読みやすい順に並べる。ASCIIの英字、数字、記号、改行、そのほか。
func readableSyms(a *vAlpha) []int32 {
	rank := func(r rune) int {
		switch {
		case r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
			return 0
		case r >= '0' && r <= '9':
			return 1
		case r > ' ' && r < 0x7f:
			return 2
		case r == '\n':
			return 3
		}
		return 4
	}
	var out []int32
	for k := 0; k <= 4; k++ {
		for sym := 0; sym < a.n; sym++ {
			if rank(a.rep[sym]) == k {
				out = append(out, int32(sym))
			}
		}
	}
	return out
}

// 式の中の、項目 x についての文字列の葉を、文字列 s での真偽に置き換える。
// 中身の分からない rule は、書く側の例にあれば、その真偽。無ければ、そのまま（道具は決めない）。
func (d *rowDeriver) substText(n *fNode, x int32, s string) *fNode {
	b := d.k.b
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, k := range n.kids {
			ks[i] = d.substText(k, x, s)
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fLit:
		l := n.lit
		truth := func(v bool) *fNode {
			if v == l.pos {
				if l.req != nil && v {
					return d.substText(l.req, x, s)
				}
				return nTrue
			}
			return nFalse
		}
		switch l.kind {
		case lOpaque:
			switch l.key.kind {
			case 1:
				if g := b.textGroup(x); l.key.a == x && g != nil && g.usable(l.key.b) {
					return truth(g.automaton(l.key.b).matches(g.alpha, s))
				}
			case 3:
				if l.key.a == x {
					return truth(b.strs[l.key.b] == s)
				}
			case 0:
				if l.key.b == x && l.key.c < 0 {
					if v, ok := ruleExample(b.rules[l.key.a], s); ok {
						return truth(v)
					}
				}
			}
			if l.req != nil {
				l.req = d.substText(l.req, x, s)
				return leaf(l)
			}
		case lQuant:
			l.q = d.substText(l.q, x, s)
			return leaf(l)
		}
	}
	return n
}

// rule の例に s があれば、満たすか。引数が1つの rule だけ。
func ruleExample(rl *vRule, s string) (bool, bool) {
	for _, ri := range rl.decl.Items {
		e, ok := ri.(*syntaxValueExample)
		if !ok || len(e.Values) != 1 || e.Values[0].Str == nil || *e.Values[0].Str != s {
			continue
		}
		return !e.Not, true
	}
	return false, false
}

// 文字列の項目の行。経路の条件に、作った文字列を入れて解き、入る文字列ごとに1行（節の中で最初のテストケースだけ）。
// 当てはまらない文字列（無効な値）は、失敗で終わるテストケースにだけ出す（中身の分からない rule は、どの文字列でも満たしうる）。
func (d *rowDeriver) textRows(ci int, f *fNode, rows []vValRow, success bool) []vValRow {
	b := d.k.b
	for _, x := range d.readsOf(f) {
		if b.items[x].kind != vText {
			continue
		}
		for _, c := range d.textCands(x) {
			key := vTextKey{x, c.desc}
			if d.seenText[key] || success && c.aim == aimInvalid {
				continue
			}
			g := d.substText(f, x, c.s)
			if g.op == fFalse {
				continue
			}
			r := d.solveAs(g, &tAssign{item: x, s: c.s})
			if r.status != solveSat {
				continue
			}
			d.seenText[key] = true
			m := *r.model
			m.texts = append(append([]tAssign(nil), dropText(m.texts, x)...), tAssign{item: x, s: c.s})
			d.formulas[&m] = g
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: c.aim, model: &m, reads: d.readsOf(f), cites: []vCite{{kind: citeText, item: x, end: c.desc}}})
		}
	}
	return rows
}

type vTextKey struct {
	item int32
	desc string
}

func dropText(ts []tAssign, x int32) []tAssign {
	var out []tAssign
	for _, t := range ts {
		if t.item != x {
			out = append(out, t)
		}
	}
	return out
}
