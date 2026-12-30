package model

import (
	"sort"
)

// 文字列の理論。
//
// text の項目ごとに、真にした正規表現と、偽にした正規表現と、文字の数の範囲をかけた言語が、空かを調べる。
// 項目どうしの is（真）でつながった項目は1つのまとまりにし、まとまりの条件を全部かける。
// 項目どうしの is not は、まとまりに違う文字列を選べるかを調べる（まとまりごとに、言語の文字列を少しだけ作って割り当てる）。
// 文字列の定数との比較（is "…"）は、その文字列だけの自動機械として、正規表現と同じに扱う。
//
// 積の自動機械は、状態の組を幅優先で、届くものだけ作る。状態の上限を超えたら、解けなかったと報告する。
// 結果は、（文字の数の範囲、真の自動機械の番号の並び、偽の番号の並び）を鍵にして、ブロックの検査ごとの表に覚える。

// 積の自動機械の状態の上限。
const maxProductStates = 4096

// まとまりごとに作る文字列の数の上限（is not の割り当てに使う）。
const maxTextSamples = 8

// 言語の結果。
type textLang struct {
	nonempty bool
	unknown  bool
	samples  []string // 短い順。最大 maxTextSamples（多く求めたときはその数）
	complete bool     // 言語の文字列を全部並べた（samples が言語の全部）
}

// 結果の表。鍵は番号の並び。ブロックの検査ごとに1つ作り、並行の処理どうしで共有しない。
type textCache struct {
	tab  setTable
	vals []*textLang
}

func (c *textCache) get(key []uint64) (*textLang, bool) {
	if id, ok := c.tab.find(key); ok {
		return c.vals[id], true
	}
	return nil, false
}

func (c *textCache) put(key []uint64, v *textLang) {
	c.tab.insert(key, int32(len(c.vals)))
	c.vals = append(c.vals, v)
}

// 自動機械の番号。正規表現は文字列の番号、定数は文字列の番号にフラグを付けたもの。
const constMark = 1 << 30

// まとまりの条件。
type textClass struct {
	g     *vTextGroup // 項目のまとまり
	gi    int32       // まとまりの番号
	items []int32
	lo    int64
	hi    int64 // -1 なら上の端が無い
	pos   []int32
	neg   []int32
	lang  *textLang
}

// いまの状態の、文字列の条件が両立するか。解けなかったら s.why を置いて偽。
// pick が真なら、まとまりごとに選んだ文字列も返す。
func (s *tsolver) textCheck(st *tstate, pick bool) (bool, []textClass, []string) {
	b := s.b
	if len(b.tgroups) == 0 {
		return true, nil, nil
	}
	// 項目どうしの is でまとまりを作る
	// 出てきた項目だけを、小さい並びで持つ（式に出る文字列の項目は数個なので、線形に探す）。
	// par は、items の位置での union-find の親
	var items, par []int32
	loc := func(x int32) int32 {
		for i, y := range items {
			if y == x {
				return int32(i)
			}
		}
		return -1
	}
	find := func(i int32) int32 {
		for par[i] != i {
			i = par[i]
		}
		return i
	}
	add := func(x int32) {
		if loc(x) < 0 {
			par = append(par, int32(len(items)))
			items = append(items, x)
		}
	}
	type neq struct{ a, c int32 }
	var neqs []neq
	for _, o := range st.opaque {
		k := o.key
		switch k.kind {
		case 1:
			if g := b.textGroup(k.a); g == nil || !g.usable(k.b) {
				continue
			}
			add(k.a)
		case 3:
			if g := b.textGroup(k.a); g == nil || !g.usable(k.b|constMark) {
				continue
			}
			add(k.a)
		case 2:
			add(k.a)
			add(k.b)
			if o.pos {
				ra, rc := find(loc(k.a)), find(loc(k.b))
				if ra != rc {
					par[ra] = rc
				}
			} else {
				neqs = append(neqs, neq{k.a, k.b})
			}
		}
	}
	if len(items) == 0 {
		return true, nil, nil
	}
	order := make([]int32, len(items))
	for i := range order {
		order[i] = int32(i)
	}
	sort.Slice(order, func(i, j int) bool { return items[order[i]] < items[order[j]] })
	var classes []textClass
	classOf := make([]int, len(items)) // items の位置ごとの、まとまりの番号 + 1
	for _, li := range order {
		it := items[li]
		r := find(li)
		ci := classOf[r] - 1
		if ci < 0 {
			ci = len(classes)
			classOf[r] = ci + 1
			// 同じ is でつながった項目は、同じ文字列の項目のまとまりにある
			g := b.textGroup(it)
			if g == nil || g.alpha == nil {
				// アルファベットを作れなかったまとまり。文字列の条件は調べない
				return true, nil, nil
			}
			classes = append(classes, textClass{lo: 0, hi: -1, g: g, gi: b.textOf[it]})
		}
		c := &classes[ci]
		c.items = append(c.items, it)
		p := b.prep
		if it == s.fixItem {
			if s.fixLen > c.lo {
				c.lo = s.fixLen
			}
			if c.hi < 0 || s.fixLen < c.hi {
				c.hi = s.fixLen
			}
			continue
		}
		if p != nil && int(it) < len(p.tlo) {
			if p.tlo[it] > c.lo {
				c.lo = p.tlo[it]
			}
			if p.thiHas[it] && (c.hi < 0 || p.thi[it] < c.hi) {
				c.hi = p.thi[it]
			}
		}
	}
	for _, o := range st.opaque {
		k := o.key
		var id int32
		switch k.kind {
		case 1:
			if g := b.textGroup(k.a); g == nil || !g.usable(k.b) {
				continue
			}
			id = k.b
		case 3:
			if g := b.textGroup(k.a); g == nil || !g.usable(k.b|constMark) {
				continue
			}
			id = k.b | constMark
		default:
			continue
		}
		c := &classes[classOf[find(loc(k.a))]-1]
		if o.pos {
			c.pos = append(c.pos, id)
		} else {
			c.neg = append(c.neg, id)
		}
	}
	// まとまりごとの言語
	for i := range classes {
		c := &classes[i]
		if c.hi >= 0 && c.hi < c.lo {
			return false, nil, nil
		}
		c.lang = s.language(c)
		if c.lang.unknown {
			s.why = whyText
			return false, nil, nil
		}
		if !c.lang.nonempty {
			return false, nil, nil
		}
		// 文字列を決めた項目のまとまりは、その文字列だけ
		if s.text != nil && containsInt32(c.items, s.text.item) && !s.inClass(c, s.text.s) {
			return false, nil, nil
		}
	}
	// is not: まとまりに、違う文字列を割り当てられるか
	adj := make([][]int, len(classes))
	for _, n := range neqs {
		a, c := classOf[find(loc(n.a))]-1, classOf[find(loc(n.c))]-1
		if a == c {
			return false, nil, nil
		}
		adj[a] = append(adj[a], c)
		adj[c] = append(adj[c], a)
	}
	if len(neqs) == 0 && !pick {
		return true, classes, nil
	}
	chosen := make([]string, len(classes))
	cands := make([][]string, len(classes))
	for i := range classes {
		c := &classes[i]
		// is not の相手の数より多い文字列があれば、必ず割り当てられる。覚えた数で足りなければ、求め直す
		if need := len(adj[i]) + 1; need > len(c.lang.samples) && !c.lang.complete {
			c.lang = c.g.productLanguageN(c.pos, c.neg, c.lo, c.hi, need)
			if c.lang.unknown {
				s.why = whyText
				return false, nil, nil
			}
		}
		if s.text != nil && containsInt32(c.items, s.text.item) {
			cands[i] = []string{s.text.s}
			continue
		}
		cands[i] = s.textCandidates(c)
	}
	// 全部が互いに is not でつながったまとまりの組は、文字列との組み合わせ（二部グラフのマッチング）で割り当てる。
	// 後戻りで探すと、文字列が足りないときに、組の数の階乗の手数がかかるため
	fixed := make([]bool, len(classes))
	for _, comp := range textComponents(adj) {
		if len(comp) < 2 || !isClique(adj, comp) {
			continue
		}
		ok := matchDistinct(comp, cands, chosen)
		if !ok {
			for _, i := range comp {
				if !classes[i].lang.complete && len(cands[i]) < len(comp) {
					s.why = whyText
				}
			}
			return false, nil, nil
		}
		for _, i := range comp {
			fixed[i] = true
		}
	}
	steps := 0
	var assign func(i int) bool
	assign = func(i int) bool {
		if i == len(classes) {
			return true
		}
		if fixed[i] {
			return assign(i + 1)
		}
		for _, cand := range cands[i] {
			steps++
			if steps > 10000 {
				return false
			}
			ok := true
			for _, j := range adj[i] {
				if j < i && chosen[j] == cand {
					ok = false
					break
				}
			}
			if !ok {
				continue
			}
			chosen[i] = cand
			if assign(i + 1) {
				return true
			}
		}
		return false
	}
	if !assign(0) {
		// 文字列を並べ切っていないまとまりがあれば、割り当てられないとは言えない
		incomplete := false
		for i := range classes {
			if len(adj[i]) > 0 && !classes[i].lang.complete && len(classes[i].lang.samples) <= len(adj[i]) {
				incomplete = true
			}
		}
		if steps > 10000 || incomplete {
			s.why = whyText
		}
		return false, nil, nil
	}
	return true, classes, chosen
}

// まとまりの文字列の候補。書く側の例の値が当てはまれば、それを先にする。
func (s *tsolver) textCandidates(c *textClass) []string {
	var out []string
	p := s.b.prep
	for _, it := range c.items {
		if p == nil || int(it) >= len(p.tex) || !p.texHas[it] {
			continue
		}
		if s.inClass(c, p.tex[it]) && !containsString(out, p.tex[it]) {
			out = append(out, p.tex[it])
		}
	}
	for _, x := range c.lang.samples {
		if !containsString(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// 文字列が、まとまりの条件に当てはまるか。
func (s *tsolver) inClass(c *textClass, str string) bool {
	n := int64(len([]rune(str)))
	if n < c.lo || (c.hi >= 0 && n > c.hi) {
		return false
	}
	for _, id := range c.pos {
		if !c.g.automaton(id).matches(c.g.alpha, str) {
			return false
		}
	}
	for _, id := range c.neg {
		if c.g.automaton(id).matches(c.g.alpha, str) {
			return false
		}
	}
	return true
}

// まとまりの言語を調べる。表に覚えた結果を使う。
func (s *tsolver) language(c *textClass) *textLang {
	pos := append([]int32(nil), c.pos...)
	neg := append([]int32(nil), c.neg...)
	sort.Slice(pos, func(i, j int) bool { return pos[i] < pos[j] })
	sort.Slice(neg, func(i, j int) bool { return neg[i] < neg[j] })
	pos, neg = uniqInt32(pos), uniqInt32(neg)
	key := []uint64{uint64(c.gi), uint64(c.lo), uint64(c.hi), uint64(len(pos))}
	for _, x := range pos {
		key = append(key, uint64(x))
	}
	for _, x := range neg {
		key = append(key, uint64(x))
	}
	if s.tc != nil {
		if v, ok := s.tc.get(key); ok {
			return v
		}
	}
	v := c.g.productLanguage(pos, neg, c.lo, c.hi)
	if s.tc != nil {
		s.tc.put(key, v)
	}
	return v
}

func uniqInt32(a []int32) []int32 {
	out := a[:0]
	for i, x := range a {
		if i == 0 || x != a[i-1] {
			out = append(out, x)
		}
	}
	return out
}

// 真の自動機械と、偽の自動機械（補）の積の言語。文字の数は lo から hi（hi が負なら上の端が無い）。
func (b *vTextGroup) productLanguage(pos, neg []int32, lo, hi int64) *textLang {
	return b.productLanguageN(pos, neg, lo, hi, maxTextSamples)
}

// want 個まで文字列を作る。
func (b *vTextGroup) productLanguageN(pos, neg []int32, lo, hi int64, want int) *textLang {
	var dfas []*vDFA
	var isNeg []bool
	for _, id := range pos {
		dfas, isNeg = append(dfas, b.automaton(id)), append(isNeg, false)
	}
	for _, id := range neg {
		dfas, isNeg = append(dfas, b.automaton(id)), append(isNeg, true)
	}
	k := b.alpha.n
	words := (len(dfas) + 1) / 2
	if words == 0 {
		words = 1
	}
	encInto := func(w []uint64, t []int32) {
		for i := range w {
			w[i] = 0
		}
		for i, x := range t {
			w[i/2] |= uint64(uint32(x)) << uint(32*(i%2))
		}
	}
	tab := &setTable{words: words}
	var tuples [][]int32
	var acc []bool
	key := make([]uint64, words)
	addT := func(t []int32) (int32, bool) {
		encInto(key, t)
		if id, ok := tab.find(key); ok {
			return id, true
		}
		if len(tuples) >= maxProductStates {
			return 0, false
		}
		id := int32(len(tuples))
		tab.insert(append([]uint64(nil), key...), id)
		tuples = append(tuples, append([]int32(nil), t...))
		a := true
		for i, d := range dfas {
			if d.acc[t[i]] == isNeg[i] {
				a = false
				break
			}
		}
		acc = append(acc, a)
		return id, true
	}
	nt := make([]int32, len(dfas))
	prev := make([]int32, len(dfas))
	addT(nt)
	next := make([]int32, 0, k*256) // next[p*k+sym]
	for p := 0; p < len(tuples); p++ {
		t := tuples[p]
		prevID := int32(-1)
		for sym := 0; sym < k; sym++ {
			for i, d := range dfas {
				nt[i] = d.step(t[i], int32(sym))
			}
			// 隣の記号と同じ遷移先なら、引き直さない
			if prevID >= 0 && equalInt32(nt, prev) {
				next = append(next, prevID)
				continue
			}
			id, ok := addT(nt)
			if !ok {
				return &textLang{unknown: true}
			}
			next = append(next, id)
			copy(prev, nt)
			prevID = id
		}
	}
	n := len(tuples)
	// 遷移先の重なりを除いた並び
	succ := make([][]int32, n)
	stamp := make([]int32, n)
	for p := 0; p < n; p++ {
		for sym := 0; sym < k; sym++ {
			q := next[p*k+sym]
			if stamp[q] != int32(p+1) {
				stamp[q] = int32(p + 1)
				succ[p] = append(succ[p], q)
			}
		}
	}
	// 調べる長さの上の端。上の端が無いか大きければ、lo + 状態の数で足りる（それより長い文字列があれば、短くできる）
	hiEff := lo + int64(n)
	if hi >= 0 && hi < hiEff {
		hiEff = hi
	}
	// back[r]: r 文字で受理に着ける状態
	sw := (n + 63) / 64
	flat := make([]uint64, int(hiEff+1)*sw)
	back := make([][]uint64, hiEff+1)
	for r := range back {
		back[r] = flat[r*sw : (r+1)*sw]
	}
	for p := 0; p < n; p++ {
		if acc[p] {
			back[0][p/64] |= 1 << uint(p%64)
		}
	}
	for r := int64(1); r <= hiEff; r++ {
		cur := back[r]
		prev := back[r-1]
		for p := 0; p < n; p++ {
			for _, q := range succ[p] {
				if prev[q/64]&(1<<uint(q%64)) != 0 {
					cur[p/64] |= 1 << uint(p%64)
					break
				}
			}
		}
	}
	has := func(r int64, p int32) bool { return back[r][p/64]&(1<<uint(p%64)) != 0 }
	lang := &textLang{}
	truncated := false
	for L := lo; L <= hiEff && len(lang.samples) < want; L++ {
		if !has(L, 0) {
			continue
		}
		lang.nonempty = true
		// 長さ L の文字列を、記号の番号の順に作る
		buf := make([]rune, L)
		var dfs func(p int32, depth int64) bool
		dfs = func(p int32, depth int64) bool {
			if depth == L {
				lang.samples = append(lang.samples, string(buf))
				return len(lang.samples) >= want
			}
			for sym := 0; sym < k; sym++ {
				q := next[int(p)*k+sym]
				if !has(L-depth-1, q) {
					continue
				}
				// 同じ記号の、違う文字でも、違う文字列になる
				if b.alpha.more[sym] {
					truncated = true
				}
				for _, r := range b.alpha.chars[sym] {
					buf[depth] = r
					if dfs(q, depth+1) {
						return true
					}
				}
			}
			return false
		}
		dfs(0, 0)
	}
	// 上の端まで調べ、求めた数に届かなければ、言語の全部を並べた
	lang.complete = len(lang.samples) < want && hi >= 0 && hiEff >= hi && !truncated
	return lang
}

func equalInt32(a, b []int32) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// つながった組（隣の並びから）。
func textComponents(adj [][]int) [][]int {
	seen := make([]bool, len(adj))
	var out [][]int
	for i := range adj {
		if seen[i] {
			continue
		}
		var comp []int
		stack := []int{i}
		seen[i] = true
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			comp = append(comp, x)
			for _, y := range adj[x] {
				if !seen[y] {
					seen[y] = true
					stack = append(stack, y)
				}
			}
		}
		out = append(out, comp)
	}
	return out
}

// 組の全部が、互いに隣か。
func isClique(adj [][]int, comp []int) bool {
	// 同じ組の is not が重なって書かれることがあるので、違う相手の数で数える
	mark := make([]int, len(adj))
	for k, i := range comp {
		n := 0
		for _, j := range adj[i] {
			if mark[j] != k+1 {
				mark[j] = k + 1
				n++
			}
		}
		if n != len(comp)-1 {
			return false
		}
	}
	return true
}

// 組のまとまりに、互いに違う文字列を割り当てる（増加道で、最大のマッチングを作る）。
func matchDistinct(comp []int, cands [][]string, chosen []string) bool {
	owner := map[string]int{} // 文字列から、割り当てたまとまり
	var try func(i int, seen map[string]bool) bool
	try = func(i int, seen map[string]bool) bool {
		for _, c := range cands[i] {
			if seen[c] {
				continue
			}
			seen[c] = true
			j, used := owner[c]
			if !used || try(j, seen) {
				owner[c] = i
				chosen[i] = c
				return true
			}
		}
		return false
	}
	for _, i := range comp {
		if !try(i, map[string]bool{}) {
			return false
		}
	}
	return true
}
