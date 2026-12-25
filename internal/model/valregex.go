package model

import (
	"fmt"
	"math/bits"
	"regexp"
	"regexp/syntax"
	"sort"
	"unicode"

	fsyntax "github.com/kr9ly/furumo/internal/syntax"
)

// 文字列の正規表現を、決定性の自動機械にする。
//
// 正規表現は Go の regexp/syntax で読み、Simplify した木から、自分で自動機械を作る。
// 文字は区間（rune の組）で持つ。ブロックに出る全部の正規表現と文字列の定数の文字の集合で、
// 符号位置の全体を、どの集合に入るかが同じ文字のまとまり（記号）に分ける。自動機械は、記号をアルファベットにする。
// 全部、並行でない準備（compileValues）で作り切る。検査は読むだけ。

// 自動機械の状態の上限（正規表現1つ）。
const maxRegexStates = 1024

// 記号（文字のまとまり）の数の上限。
const maxAlphabet = 512

// Thompson の形の状態の数の上限。超えたら、状態の上限を超えたと報告する。
const maxNFAStates = 1 << 16

// 文字列の番号の種類。
const (
	strPattern uint8 = 1 << iota // matches の正規表現
	strConst                     // 文字列の定数
)

// アルファベット。符号位置の全体を区間に分け、区間ごとに記号の番号を持つ。
type vAlpha struct {
	lo  []rune  // 区間の始まり。昇順。区間 i は [lo[i], lo[i+1]-1]（最後は unicode.MaxRune まで）
	sym []int32 // 区間ごとの記号の番号
	n   int     // 記号の数
	rep []rune  // 記号ごとの代表の文字（読みやすい文字を先に選ぶ）
	// 記号ごとの文字の並び（代表の文字が先頭）。最大 maxSymChars。more は、ほかにも文字があること
	chars [][]rune
	more  []bool
}

// 記号ごとに覚える文字の数の上限。
const maxSymChars = 64

// 文字の記号の番号。
func (a *vAlpha) symOf(r rune) int32 {
	i := sort.Search(len(a.lo), func(i int) bool { return a.lo[i] > r }) - 1
	return a.sym[i]
}

// 決定性の自動機械。状態0が始まり。遷移は全部の記号について書く（受理しない吸い込みの状態を含む）。
type vDFA struct {
	n    int
	k    int // 記号の数
	next []int32
	acc  []bool
}

func (d *vDFA) step(s int32, sym int32) int32 { return d.next[int(s)*d.k+int(sym)] }

// 文字列が当てはまるか（テストと、例の値の確かめに使う）。
func (d *vDFA) matches(a *vAlpha, s string) bool {
	st := int32(0)
	for _, r := range s {
		st = d.step(st, a.symOf(r))
	}
	return d.acc[st]
}

type vRegex struct {
	src string
	re  *syntax.Regexp // Simplify したもの
	dfa *vDFA          // まとまりのアルファベットの自動機械
	// この正規表現だけで作ったアルファベットの自動機械。rule の例（項目に結びつかない文字列）を調べるのに使う
	solo      *vDFA
	soloAlpha *vAlpha
}

// 文字列に、正規表現として使ったことを書く。最初に書いた位置と rule を覚える。
func (b *vBlock) markPattern(id int32, at fsyntax.Item, rl *vRule) {
	b.growStrs()
	if b.strKind[id]&strPattern == 0 {
		b.strAt[id], b.strRule[id] = at, rl
	}
	b.strKind[id] |= strPattern
}

func (b *vBlock) internConst(s string) int32 {
	id := b.intern(s)
	b.growStrs()
	b.strKind[id] |= strConst
	return id
}

func (b *vBlock) growStrs() {
	for len(b.strKind) < len(b.strs) {
		b.strKind = append(b.strKind, 0)
		b.strAt = append(b.strAt, nil)
		b.strRule = append(b.strRule, nil)
	}
}

// 文字列の項目のまとまり。同じ式（正規表現の当てはまり、文字列どうしと定数との比較）でつながった文字列の項目。
// アルファベットと自動機械は、まとまりごとに、まとまりの項目に使う正規表現と定数だけで作る。
// 関係の無い正規表現の文字の分け方が重ならないので、記号の数が上限に当たりにくい。
type vTextGroup struct {
	alpha *vAlpha   // 作れなかったら nil
	rx    []*vRegex // 文字列の番号ごと。このまとまりで使わないもの、作れなかったものは nil
	cx    []*vDFA   // 文字列の定数の自動機械。文字列の番号ごと
}

// 文字列の項目どうしと、項目と文字列のつながり。str が真なら b は文字列の番号、偽なら項目の番号。
type textLink struct {
	a, b int32
	str  bool
}

// 自動機械の番号の正規表現が、このまとまりで使えるか。
func (g *vTextGroup) usable(id int32) bool {
	if id&constMark != 0 {
		return g.cx[id&^constMark] != nil
	}
	return g.rx[id] != nil && g.rx[id].dfa != nil
}

func (g *vTextGroup) automaton(id int32) *vDFA {
	if id&constMark != 0 {
		return g.cx[id&^constMark]
	}
	return g.rx[id].dfa
}

// 項目のまとまり。文字列の項目でない、どの式にも出ない項目は nil。
func (b *vBlock) textGroup(item int32) *vTextGroup {
	if item < 0 || int(item) >= len(b.textOf) || b.textOf[item] < 0 {
		return nil
	}
	return b.tgroups[b.textOf[item]]
}

// 正規表現を読み、まとまりごとにアルファベットと自動機械を作る（テスト用）。全部の文字列の項目と全部の文字列を、1つのまとまりにする。
func (b *vBlock) buildRegexes() []vDiag {
	var links []textLink
	var first int32 = -1
	for i := range b.items {
		if b.items[i].kind != vText {
			continue
		}
		if first < 0 {
			first = int32(i)
		} else {
			links = append(links, textLink{a: first, b: int32(i)})
		}
		for s := range b.strs {
			links = append(links, textLink{a: int32(i), b: int32(s), str: true})
		}
	}
	return b.buildTextGroups(links)
}

// 正規表現を読み、まとまりごとにアルファベットと自動機械を作る。読めない書き方はエラー、上限は指摘で返す。
// 作れなかった正規表現は、中身の分からない条件のまま扱う（まとまりの rx の値が nil）。
// rule の例を調べるための、正規表現ごとの自動機械（vRegex の solo）も作る。
func (b *vBlock) buildTextGroups(links []textLink) []vDiag {
	b.growStrs()
	regs := make([]*vRegex, len(b.strs))
	var diags []vDiag
	posOf := func(i int) fsyntax.Item {
		at := b.strAt[i]
		if b.strRule[i] != nil {
			at = b.strRule[i].decl
		}
		if at == nil {
			at = b.decl
		}
		return at
	}
	for i, s := range b.strs {
		if b.strKind[i]&strPattern == 0 {
			continue
		}
		re, msg := parseRegex(s)
		if msg != "" {
			diags = append(diags, vDiag{at: posOf(i), msg: msg})
			continue
		}
		regs[i] = &vRegex{src: s, re: re}
	}
	// rule の例を調べるのに使う正規表現だけ、正規表現ごとの自動機械を作る
	for i := range b.soloPatterns() {
		if x := regs[i]; x != nil {
			if a, ok := buildAlphabet(regexClasses(x.re, nil)); ok {
				if d, ok := buildDFA(x.re, a); ok {
					x.solo, x.soloAlpha = d, a
				}
			}
		}
	}
	b.regs = regs
	// まとまりを作る（項目の番号の union-find。出てきた項目だけを map で持つ）
	parent := map[int32]int32{}
	var find func(int32) int32
	find = func(x int32) int32 {
		p, ok := parent[x]
		if !ok {
			parent[x] = x
			return x
		}
		if p != x {
			parent[x] = find(p)
		}
		return parent[x]
	}
	for _, l := range links {
		ra := find(l.a)
		if !l.str {
			if rb := find(l.b); ra != rb {
				parent[ra] = rb
			}
		}
	}
	b.textOf = make([]int32, len(b.items))
	for i := range b.textOf {
		b.textOf[i] = -1
	}
	b.tgroups = nil
	var roots []int32
	groupOf := map[int32]int32{}
	var items []int32
	for x := range parent {
		items = append(items, x)
	}
	sort.Slice(items, func(i, j int) bool { return items[i] < items[j] })
	for _, x := range items {
		r := find(x)
		gi, ok := groupOf[r]
		if !ok {
			gi = int32(len(roots))
			groupOf[r] = gi
			roots = append(roots, r)
		}
		if int(x) < len(b.textOf) {
			b.textOf[x] = gi
		}
	}
	strsOf := make([][]int32, len(roots))
	for _, l := range links {
		if l.str {
			gi := groupOf[find(l.a)]
			if !containsInt32(strsOf[gi], l.b) {
				strsOf[gi] = append(strsOf[gi], l.b)
			}
		}
	}
	type noteKey struct {
		at  fsyntax.Item
		msg string
	}
	noted := map[noteKey]bool{}
	note := func(at fsyntax.Item, msg string) {
		if !noted[noteKey{at, msg}] {
			noted[noteKey{at, msg}] = true
			diags = append(diags, vDiag{at: at, note: true, msg: msg})
		}
	}
	for gi := range roots {
		sort.Slice(strsOf[gi], func(i, j int) bool { return strsOf[gi][i] < strsOf[gi][j] })
		g := &vTextGroup{rx: make([]*vRegex, len(b.strs)), cx: make([]*vDFA, len(b.strs))}
		b.tgroups = append(b.tgroups, g)
		var classes [][]rune // 文字の集合（区間の組の並び）
		var first fsyntax.Item
		for _, i := range strsOf[gi] {
			if b.strKind[i]&strConst != 0 {
				for _, r := range b.strs[i] {
					classes = append(classes, []rune{r, r})
				}
			}
			if regs[i] != nil {
				if first == nil {
					first = posOf(int(i))
				}
				classes = regexClasses(regs[i].re, classes)
			}
		}
		alpha, ok := buildAlphabet(classes)
		if !ok {
			var names []string
			for _, x := range items {
				if b.textOf[x] == int32(gi) && int(x) < len(b.items) {
					names = append(names, fmt.Sprintf("%q", b.items[x].name))
				}
			}
			note(first, fmt.Sprintf("could not use the regular expressions of %s: their characters split into more than %d classes", joinAnd(names), maxAlphabet))
			continue
		}
		g.alpha = alpha
		for _, i := range strsOf[gi] {
			if x := regs[i]; x != nil {
				d, ok := buildDFA(x.re, alpha)
				if !ok {
					of := ""
					if b.strRule[i] != nil {
						of = fmt.Sprintf(" of rule %q", b.strRule[i].decl.Name)
					}
					note(posOf(int(i)), fmt.Sprintf("could not use the regular expression %q%s: it needs more than %d states", x.src, of, maxRegexStates))
					continue
				}
				g.rx[i] = &vRegex{src: x.src, re: x.re, dfa: d}
			}
			// 文字列の定数は、その文字列だけに当てはまる自動機械にする
			if b.strKind[i]&strConst != 0 {
				re, err := syntax.Parse(regexp.QuoteMeta(b.strs[i]), syntax.Perl)
				if err != nil {
					continue
				}
				if d, ok := buildDFA(re.Simplify(), alpha); ok {
					g.cx[i] = d
				}
			}
		}
	}
	return diags
}

// 例を書いた rule の中身と前提（呼ぶ rule を含む）に出る正規表現の、文字列の番号。
func (b *vBlock) soloPatterns() map[int32]bool {
	out := map[int32]bool{}
	seen := map[int32]bool{}
	var walk func(e *vExpr)
	var rule func(ri int32)
	walk = func(e *vExpr) {
		if e == nil {
			return
		}
		walk(e.a)
		walk(e.b)
		switch e.kind {
		case exMatches:
			if id := b.lookupStr(e.pattern); id >= 0 {
				out[id] = true
			}
		case exRule:
			rule(e.rule)
		}
	}
	rule = func(ri int32) {
		if ri < 0 || seen[ri] {
			return
		}
		seen[ri] = true
		walk(b.rules[ri].body)
		for _, q := range b.rules[ri].req {
			walk(q)
		}
	}
	for ri, rl := range b.rules {
		for _, d := range rl.decl.Items {
			if _, ok := d.(*fsyntax.ValueExample); ok {
				rule(int32(ri))
				break
			}
		}
	}
	return out
}

// 式の葉から、文字列の項目のつながりを集める。
func textLinks(n *fNode, out []textLink) []textLink {
	if n == nil {
		return out
	}
	switch n.op {
	case fAnd, fOr:
		for _, k := range n.kids {
			out = textLinks(k, out)
		}
	case fLit:
		l := n.lit
		switch l.kind {
		case lOpaque:
			switch l.key.kind {
			case 1, 3:
				out = append(out, textLink{a: l.key.a, b: l.key.b, str: true})
			case 2:
				out = append(out, textLink{a: l.key.a, b: l.key.b})
			}
			out = textLinks(l.req, out)
		case lQuant:
			out = textLinks(l.q, out)
		}
	}
	return out
}

// 正規表現を読む。全体に当てはめるので、アンカーと単語の境界は書かない。非貪欲と (?m) も書かない。
func parseRegex(s string) (*syntax.Regexp, string) {
	re, err := syntax.Parse(s, syntax.Perl)
	if err != nil {
		return nil, fmt.Sprintf("could not read the regular expression %q: %v", s, err)
	}
	var bad string
	var walk func(r *syntax.Regexp)
	walk = func(r *syntax.Regexp) {
		if bad != "" {
			return
		}
		switch r.Op {
		case syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText:
			bad = fmt.Sprintf("the regular expression %q has an anchor (^, $, \\A, \\z). it is matched against the whole text, so write it without anchors", s)
			return
		case syntax.OpWordBoundary, syntax.OpNoWordBoundary:
			bad = fmt.Sprintf("the regular expression %q has a word boundary (\\b, \\B). it is matched against the whole text, so write the characters on each side instead", s)
			return
		case syntax.OpStar, syntax.OpPlus, syntax.OpQuest, syntax.OpRepeat:
			if r.Flags&syntax.NonGreedy != 0 {
				bad = fmt.Sprintf("the regular expression %q has a non-greedy repetition (*?, +?, ??). it matches the same texts as the greedy one, so write it without the last ?", s)
				return
			}
		}
		for _, sub := range r.Sub {
			walk(sub)
		}
	}
	walk(re)
	if bad == "" && hasFlagM(s) {
		bad = fmt.Sprintf("the regular expression %q has the flag m. it only changes anchors, which are not written", s)
	}
	if bad != "" {
		return nil, bad
	}
	return re.Simplify(), ""
}

// 大文字と小文字を区別しない文字の、同じ文字の組。
func foldOrbit(r rune) []rune {
	out := []rune{r}
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		out = append(out, f)
	}
	return out
}

// 正規表現の、文字の集合を集める。
func regexClasses(re *syntax.Regexp, out [][]rune) [][]rune {
	switch re.Op {
	case syntax.OpLiteral:
		for _, r := range re.Rune {
			if re.Flags&syntax.FoldCase != 0 {
				var cl []rune
				for _, f := range foldOrbit(r) {
					cl = append(cl, f, f)
				}
				out = append(out, cl)
				continue
			}
			out = append(out, []rune{r, r})
		}
	case syntax.OpCharClass:
		out = append(out, re.Rune)
	case syntax.OpAnyCharNotNL:
		out = append(out, []rune{'\n', '\n'})
	}
	for _, sub := range re.Sub {
		out = regexClasses(sub, out)
	}
	return out
}

// 文字の集合の並びから、アルファベットを作る。どの集合に入るかが同じ文字を、1つの記号にする。
func buildAlphabet(classes [][]rune) (*vAlpha, bool) {
	// 区間の境目
	cuts := []rune{0}
	for _, cl := range classes {
		for i := 0; i+1 < len(cl); i += 2 {
			cuts = append(cuts, cl[i])
			if cl[i+1] < unicode.MaxRune {
				cuts = append(cuts, cl[i+1]+1)
			}
		}
	}
	sort.Slice(cuts, func(i, j int) bool { return cuts[i] < cuts[j] })
	lo := cuts[:1]
	for _, c := range cuts[1:] {
		if c != lo[len(lo)-1] {
			lo = append(lo, c)
		}
	}
	// 区間ごとに、入る集合のビット
	words := (len(classes) + 63) / 64
	sig := make([]uint64, len(lo)*words)
	for ci, cl := range classes {
		for i := 0; i+1 < len(cl); i += 2 {
			a := sort.Search(len(lo), func(k int) bool { return lo[k] >= cl[i] })
			for k := a; k < len(lo) && lo[k] <= cl[i+1]; k++ {
				sig[k*words+ci/64] |= 1 << uint(ci%64)
			}
		}
	}
	// 同じビットの区間に、同じ記号を振る。ビットで並べ替えて、隣と比べる
	order := make([]int, len(lo))
	for i := range order {
		order[i] = i
	}
	less := func(x, y int) int {
		for w := 0; w < words; w++ {
			a, c := sig[x*words+w], sig[y*words+w]
			if a != c {
				if a < c {
					return -1
				}
				return 1
			}
		}
		return 0
	}
	sort.SliceStable(order, func(i, j int) bool { return less(order[i], order[j]) < 0 })
	a := &vAlpha{lo: lo, sym: make([]int32, len(lo))}
	for i, k := range order {
		if i == 0 || less(order[i-1], k) != 0 {
			a.n++
			a.rep = append(a.rep, lo[k])
			if a.n > maxAlphabet {
				return nil, false
			}
		} else if lo[k] < a.rep[a.n-1] {
			a.rep[a.n-1] = lo[k]
		}
		a.sym[k] = int32(a.n - 1)
	}
	// 代表の文字は、読みやすい文字を先にする（英小文字、数字、英大文字、かな、空白の順。無ければいちばん小さい文字）
	best := make([]int, a.n)
	for i := range best {
		best[i] = 1 << 30
	}
	for i, pref := range repPreference {
		for _, r := range pref {
			k := sort.Search(len(lo), func(k int) bool { return lo[k] > r }) - 1
			sym := a.sym[k]
			if best[sym] > i {
				best[sym] = i
				a.rep[sym] = r
			}
		}
	}
	a.fillChars()
	return a, true
}

// 記号ごとの文字の並びを作る。代表の文字を先にし、残りは区間の順。
func (a *vAlpha) fillChars() {
	a.chars = make([][]rune, a.n)
	a.more = make([]bool, a.n)
	for sym := range a.chars {
		a.chars[sym] = []rune{a.rep[sym]}
	}
	for i, lo := range a.lo {
		sym := a.sym[i]
		hi := rune(unicode.MaxRune)
		if i+1 < len(a.lo) {
			hi = a.lo[i+1] - 1
		}
		for r := lo; r <= hi; r++ {
			if r >= 0xD800 && r <= 0xDFFF {
				continue
			}
			if len(a.chars[sym]) >= maxSymChars {
				a.more[sym] = true
				break
			}
			if r != a.rep[sym] {
				a.chars[sym] = append(a.chars[sym], r)
			}
		}
	}
}

// 代表の文字の候補。前の組ほど先に選ぶ。
var repPreference = []string{"abcdefghijklmnopqrstuvwxyz", "0123456789", "ABCDEFGHIJKLMNOPQRSTUVWXYZ", "あいうえおかきくけこアイウエオ漢字", " -_.@"}

// Thompson の形の状態。ch が nil なら、ε で out と out2 に進む。
type nfaState struct {
	syms []uint64 // 受ける記号のビット。nil なら ε
	out  int32
	out2 int32
	acc  bool
}

type nfaBuilder struct {
	a      *vAlpha
	states []nfaState
	words  int
	over   bool
}

func (nb *nfaBuilder) add(s nfaState) int32 {
	if len(nb.states) >= maxNFAStates {
		nb.over = true
		return 0
	}
	nb.states = append(nb.states, s)
	return int32(len(nb.states) - 1)
}

// 区間の組を、記号のビットにする。
func (nb *nfaBuilder) symsOf(cl []rune) []uint64 {
	bits := make([]uint64, nb.words)
	for i := 0; i+1 < len(cl); i += 2 {
		k := sort.Search(len(nb.a.lo), func(k int) bool { return nb.a.lo[k] > cl[i] }) - 1
		for ; k < len(nb.a.lo) && nb.a.lo[k] <= cl[i+1]; k++ {
			s := nb.a.sym[k]
			bits[s/64] |= 1 << uint(s%64)
		}
	}
	return bits
}

// 部分の入口と、出口の状態（出口の out はあとで埋める）の組。
type frag struct {
	in   int32
	outs []int32 // out を埋める状態の番号。負なら out2（-1-番号）
}

func (nb *nfaBuilder) patch(f frag, to int32) {
	for _, o := range f.outs {
		if o >= 0 {
			nb.states[o].out = to
		} else {
			nb.states[-1-o].out2 = to
		}
	}
}

func (nb *nfaBuilder) eps() frag {
	s := nb.add(nfaState{out: -1, out2: -1})
	return frag{in: s, outs: []int32{s}}
}

func (nb *nfaBuilder) char(cl []rune) frag {
	s := nb.add(nfaState{syms: nb.symsOf(cl), out: -1, out2: -1})
	return frag{in: s, outs: []int32{s}}
}

func (nb *nfaBuilder) build(re *syntax.Regexp) frag {
	if nb.over {
		return nb.eps()
	}
	switch re.Op {
	case syntax.OpNoMatch:
		s := nb.add(nfaState{syms: make([]uint64, nb.words), out: -1, out2: -1})
		return frag{in: s, outs: []int32{s}}
	case syntax.OpEmptyMatch:
		return nb.eps()
	case syntax.OpLiteral:
		f := nb.eps()
		for _, r := range re.Rune {
			var cl []rune
			if re.Flags&syntax.FoldCase != 0 {
				for _, x := range foldOrbit(r) {
					cl = append(cl, x, x)
				}
			} else {
				cl = []rune{r, r}
			}
			c := nb.char(cl)
			nb.patch(f, c.in)
			f = frag{in: f.in, outs: c.outs}
		}
		return f
	case syntax.OpCharClass:
		return nb.char(re.Rune)
	case syntax.OpAnyCharNotNL:
		return nb.char([]rune{0, '\n' - 1, '\n' + 1, unicode.MaxRune})
	case syntax.OpAnyChar:
		return nb.char([]rune{0, unicode.MaxRune})
	case syntax.OpCapture:
		return nb.build(re.Sub[0])
	case syntax.OpConcat:
		f := nb.eps()
		for _, sub := range re.Sub {
			g := nb.build(sub)
			nb.patch(f, g.in)
			f = frag{in: f.in, outs: g.outs}
		}
		return f
	case syntax.OpAlternate:
		var outs []int32
		var first int32 = -1
		var prev int32 = -1
		for i, sub := range re.Sub {
			g := nb.build(sub)
			outs = append(outs, g.outs...)
			if i == len(re.Sub)-1 {
				if prev < 0 {
					first = g.in
				} else {
					nb.states[prev].out2 = g.in
				}
				break
			}
			sp := nb.add(nfaState{out: g.in, out2: -1})
			if prev < 0 {
				first = sp
			} else {
				nb.states[prev].out2 = sp
			}
			prev = sp
		}
		return frag{in: first, outs: outs}
	case syntax.OpStar:
		g := nb.build(re.Sub[0])
		sp := nb.add(nfaState{out: g.in, out2: -1})
		nb.patch(g, sp)
		return frag{in: sp, outs: []int32{-1 - sp}}
	case syntax.OpPlus:
		g := nb.build(re.Sub[0])
		sp := nb.add(nfaState{out: g.in, out2: -1})
		nb.patch(g, sp)
		return frag{in: g.in, outs: []int32{-1 - sp}}
	case syntax.OpQuest:
		g := nb.build(re.Sub[0])
		sp := nb.add(nfaState{out: g.in, out2: -1})
		return frag{in: sp, outs: append(g.outs, -1-sp)}
	}
	// Simplify のあとに残らない形（OpRepeat など）。読まないようにしてある
	return nb.eps()
}

// 状態の集合の表。番号の並び（ビット）で引く。開番地法。
type setTable struct {
	words int
	keys  [][]uint64
	ids   []int32
	slots []int32
}

func (t *setTable) hash(k []uint64) uint64 {
	h := uint64(14695981039346656037)
	for _, w := range k {
		h ^= w
		h *= 1099511628211
	}
	return h
}

func (t *setTable) find(k []uint64) (int32, bool) {
	if len(t.slots) == 0 {
		return -1, false
	}
	m := uint64(len(t.slots) - 1)
	for i := t.hash(k) & m; ; i = (i + 1) & m {
		s := t.slots[i]
		if s < 0 {
			return -1, false
		}
		if equalWords(t.keys[s], k) {
			return t.ids[s], true
		}
	}
}

func (t *setTable) insert(k []uint64, id int32) {
	if (len(t.keys)+1)*2 > len(t.slots) {
		n := 64
		for n < (len(t.keys)+1)*4 {
			n *= 2
		}
		t.slots = make([]int32, n)
		for i := range t.slots {
			t.slots[i] = -1
		}
		m := uint64(n - 1)
		for s, key := range t.keys {
			i := t.hash(key) & m
			for t.slots[i] >= 0 {
				i = (i + 1) & m
			}
			t.slots[i] = int32(s)
		}
	}
	t.keys = append(t.keys, k)
	t.ids = append(t.ids, id)
	m := uint64(len(t.slots) - 1)
	i := t.hash(k) & m
	for t.slots[i] >= 0 {
		i = (i + 1) & m
	}
	t.slots[i] = int32(len(t.keys) - 1)
}

func equalWords(a, b []uint64) bool {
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

// 正規表現から、決定性の自動機械を作る。状態が上限を超えたら偽。
func buildDFA(re *syntax.Regexp, a *vAlpha) (*vDFA, bool) {
	nb := &nfaBuilder{a: a, words: (a.n + 63) / 64}
	f := nb.build(re)
	acc := nb.add(nfaState{out: -1, out2: -1, acc: true})
	nb.patch(f, acc)
	if nb.over {
		return nil, false
	}
	ns := len(nb.states)
	sw := (ns + 63) / 64
	closure := func(set []uint64) {
		var stack []int32
		for w, word := range set {
			for word != 0 {
				stack = append(stack, int32(w*64+bits.TrailingZeros64(word)))
				word &= word - 1
			}
		}
		for len(stack) > 0 {
			s := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			st := &nb.states[s]
			if st.syms != nil {
				continue
			}
			for _, o := range []int32{st.out, st.out2} {
				if o >= 0 && set[o/64]&(1<<uint(o%64)) == 0 {
					set[o/64] |= 1 << uint(o%64)
					stack = append(stack, o)
				}
			}
		}
	}
	d := &vDFA{k: a.n}
	tab := &setTable{words: sw}
	var sets [][]uint64
	addSet := func(set []uint64) (int32, bool) {
		if id, ok := tab.find(set); ok {
			return id, true
		}
		if len(sets) >= maxRegexStates {
			return 0, false
		}
		id := int32(len(sets))
		sets = append(sets, set)
		tab.insert(set, id)
		isAcc := set[acc/64]&(1<<uint(acc%64)) != 0
		d.acc = append(d.acc, isAcc)
		return id, true
	}
	start := make([]uint64, sw)
	start[f.in/64] |= 1 << uint(f.in%64)
	closure(start)
	addSet(start)
	targets := make([][]uint64, a.n)
	for cur := 0; cur < len(sets); cur++ {
		set := sets[cur]
		for i := range targets {
			targets[i] = nil
		}
		var members []int32
		for w, word := range set {
			for word != 0 {
				members = append(members, int32(w*64+bits.TrailingZeros64(word)))
				word &= word - 1
			}
		}
		for _, i := range members {
			st := &nb.states[i]
			if st.syms == nil || st.out < 0 {
				continue
			}
			for w, word := range st.syms {
				for word != 0 {
					tz := bits.TrailingZeros64(word)
					word &= word - 1
					sym := w*64 + tz
					if targets[sym] == nil {
						targets[sym] = make([]uint64, sw)
					}
					targets[sym][st.out/64] |= 1 << uint(st.out%64)
				}
			}
		}
		row := make([]int32, a.n)
		// 同じ行の中で、閉包をとる前の集合が同じ記号は、同じ行き先になる。閉包を1回だけとる
		var raws [][]uint64
		var rawIDs []int32
		for sym := 0; sym < a.n; sym++ {
			t := targets[sym]
			if t == nil {
				t = make([]uint64, sw)
			}
			found := int32(-1)
			for i, r := range raws {
				if equalWords(r, t) {
					found = rawIDs[i]
					break
				}
			}
			if found < 0 {
				raw := append([]uint64(nil), t...)
				closure(t)
				id, ok := addSet(t)
				if !ok {
					return nil, false
				}
				raws, rawIDs = append(raws, raw), append(rawIDs, id)
				found = id
			}
			row[sym] = found
		}
		d.next = append(d.next, row...)
	}
	d.n = len(sets)
	return d, true
}

// 正規表現に、フラグ m を立てるグループ（(?m)、(?im:…)）があるか。
func hasFlagM(s string) bool {
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '\\' {
			i++
			continue
		}
		if s[i] != '(' || s[i+1] != '?' {
			continue
		}
		for j := i + 2; j < len(s); j++ {
			c := s[j]
			if c == 'm' {
				return true
			}
			if c == '-' || c == ':' || c == ')' || !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
				break
			}
		}
	}
	return false
}
