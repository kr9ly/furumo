package model

import (
	"fmt"
	"slices"
	"sort"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テスト条件が成り立つかを調べる（理論と探索）。
//
// 式（fNode）の一番上の and を、項目のつながりで成分に分け、成分ごとに場合分けの探索をする。
// 探索の状態は、差の制約の行列（DBM。閉じた形で持つ）、列挙の項目ごとの値の集合、
// 中身の分からない条件の真偽、まだ写しを作っていない一覧の条件の4つ。
// 葉を1つ足すたびに矛盾を調べ、矛盾すれば戻る。or は、葉と and を読み切ったあとに、
// いまの状態で偽になる子を除いてから、残った子の少ないものから分ける。残った子が1つなら分けない。
//
// 一覧の条件（any、all）は、ほかを読み切ったあとに、要素の写しを作って差の制約に直す。
// any ごとに写しを1つ作り、写しには、その any の条件と、全部の all の条件をかける。
// 要素の数は、写しの数以上。写しを同じ要素にまとめる分け方は、細かい順に試す。
// any が無いときは、件数0か、all の条件をかけた写し1つを試す。

// 値を持たない、というフラグ。DBMの上限。
const dInf int64 = 1 << 62

// 定数の大きさの上限。足し算であふれないように、これより大きい定数はこの値にそろえる。
const dMax int64 = 1 << 52

type solveStatus uint8

const (
	solveSat solveStatus = iota
	solveUnsat
	solveUnknown
)

// 解けなかった理由。
type unknownWhy uint8

const (
	whyNone      unknownWhy = iota
	whySteps                // 探索の手数が上限を超えた
	whyVars                 // 一緒に比べる項目が、DBMの上限を超えた
	whyCopies               // 一覧の写しが上限を超えた
	whyBranches             // 条件の枝が上限を超え、全部は調べていない（範囲外の検査）
	whyText                 // 文字列の積の自動機械が上限を超えた
	whyUnbounded            // 上の端の無い項目の計算で、分割が終わらない（tsolver.unb の項目）
	whyLarge                // 計算の値が、扱える大きさを超えた
	whySum                  // 一覧の合計で、件数が写しの上限を超える枝を調べていない（tsolver.unb の一覧）
)

type vAssign struct {
	ref vref
	v   int64
}

type oAssign struct {
	key opaqueKey
	pos bool
}

// 成り立つときの値の組。
type vModel struct {
	ints   []vAssign // 整数として解いた項目（件数、順序のある列挙を含む）。順序のある列挙は値の番号
	enums  []vAssign // 順序の無い列挙。v は値の番号
	opaque []oAssign
	texts  []tAssign // 文字列の項目。正規表現と文字列の比較を解いたもの
	// 呼び出しより前の集合の変化（表を書くときに使う。解くときは使わない）
	changes []modelChange
}

type tAssign struct {
	item int32
	s    string
}

type solveResult struct {
	status solveStatus
	why    unknownWhy
	model  *vModel
	unb    []int32 // whyUnbounded の、端を書くべき項目
}

// 項目ごとの、解くための覚え書き。値の層の全体で1つ、並行でない準備で作る（prepareSolve）。
type vPrep struct {
	ranges   [][]lit // 項目の範囲。一覧の項目なら件数の範囲（0以上を含む）
	links    [][]int32
	exHas    []bool
	ex       []int64 // 項目の例の値（整数に直したもの。列挙は値の番号）
	cntHas   []bool
	cnt      []int64 // 一覧の件数の例
	tlo      []int64 // text の項目の文字の数の下の端
	thi      []int64
	thiHas   []bool
	tex      []string // text の項目の例
	texHas   []bool
	texID    []int32 // text の項目の例の、文字列の定数の番号。無ければ -1
	rangeErr []string
}

// 解くための覚え書きを作る。値の層の全体の項目について、1回だけ作る。書き込むので、並行でない処理から呼ぶ。
// 項目の範囲の型の誤りと、例の値の誤りを、位置と文の組で返す。
func (b *vBlock) prepareSolve() []vDiag {
	n := len(b.items)
	p := &vPrep{ranges: make([][]lit, n), links: make([][]int32, n), exHas: make([]bool, n), ex: make([]int64, n), cntHas: make([]bool, n), cnt: make([]int64, n),
		tlo: make([]int64, n), thi: make([]int64, n), thiHas: make([]bool, n), tex: make([]string, n), texHas: make([]bool, n), texID: make([]int32, n)}
	for i := range p.texID {
		p.texID[i] = -1
	}
	b.prep = p
	var diags []vDiag
	c := &compiler{b: b}
	for i := range b.items {
		it := &b.items[i]
		self := vOperand{item: int32(i)}
		switch it.kind {
		case vText:
			if it.low != nil && it.low.item < 0 {
				if v, msg := parseConst(it.low.lit, vInt, ""); msg == "" {
					p.tlo[i] = v
				}
			}
			if it.high != nil && it.high.item < 0 {
				if v, msg := parseConst(it.high.lit, vInt, ""); msg == "" {
					p.thi[i], p.thiHas[i] = v, true
				}
			}
			continue
		case vEnum:
			if !it.ordered {
				continue
			}
			p.ranges[i] = []lit{
				{kind: lDiff, x: zeroRef, y: vref{item: int32(i)}, c: 0},
				{kind: lDiff, x: vref{item: int32(i)}, y: zeroRef, c: int64(len(it.enum) - 1)},
			}
			continue
		case vMany:
			self.count = true
			p.ranges[i] = append(p.ranges[i], lit{kind: lDiff, x: zeroRef, y: vref{item: int32(i), count: true}, c: 0})
		case vTime:
			// 時刻は、0時から、その日の最後の分（秒の項目は秒）まで。日をまたがない
			last := int64(24*60 - 1)
			if it.unit == "second" {
				last = 24*60*60 - 1
			}
			p.ranges[i] = append(p.ranges[i], lit{kind: lDiff, x: zeroRef, y: vref{item: int32(i)}, c: 0}, lit{kind: lDiff, x: vref{item: int32(i)}, y: zeroRef, c: last})
		}
		// 一覧の中の項目の範囲は、写しの無い形で作り、写しを作るときに置き換える
		quant := ""
		if it.parent >= 0 {
			quant = "all"
		}
		if it.low != nil {
			p.ranges[i] = append(p.ranges[i], leaves(c.compare(">=", self, *it.low, quant))...)
		}
		if it.high != nil {
			p.ranges[i] = append(p.ranges[i], leaves(c.compare("<=", self, *it.high, quant))...)
		}
		for _, msg := range c.errs {
			diags = append(diags, vDiag{at: it.decl, msg: msg})
		}
		c.errs = nil
		for _, l := range p.ranges[i] {
			for _, r := range []vref{l.x, l.y} {
				if r.item >= 0 && r.item != int32(i) {
					p.links[i] = append(p.links[i], r.item)
				}
			}
		}
	}
	// 例の値。項目の { } の中に書く
	for i := range b.items {
		if b.items[i].decl == nil {
			continue
		}
		for _, d := range b.items[i].decl.Items {
			if ex, ok := d.(*syntax.ValueExample); ok && len(ex.Values) == 1 {
				if msg := b.setExample(int32(i), ex.Count, ex.Values[0]); msg != "" {
					diags = append(diags, vDiag{at: ex, msg: msg})
				}
			}
		}
	}
	return diags
}

// 位置と文。並行の処理が返し、並行でない処理が報告に書く。
type vDiag struct {
	at   syntax.Item
	msg  string
	note bool
}

func (b *vBlock) setExample(id int32, count bool, v *syntax.Operand) string {
	it := &b.items[id]
	p := b.prep
	if count {
		n, msg := parseConst(v.Lit, vInt, "")
		if msg != "" {
			return msg
		}
		p.cntHas[id], p.cnt[id] = true, n
		return ""
	}
	switch it.kind {
	case vText:
		if v.Str != nil {
			p.tex[id], p.texHas[id] = *v.Str, true
			p.texID[id] = b.internConst(*v.Str)
		}
		return ""
	case vMany:
		return fmt.Sprintf("the example of many %q is the number of its elements. write example count <number>", it.name)
	case vEnum:
		if len(v.Path) != 1 {
			return fmt.Sprintf("the example of %q is one of its values", it.name)
		}
		i := indexOf(it.enum, v.Path[0])
		if i < 0 {
			return fmt.Sprintf("%q is not a value of %q%s", v.Path[0], it.name, nearName(v.Path[0], it.enum))
		}
		p.exHas[id], p.ex[id] = true, int64(i)
		return ""
	}
	n, msg := parseConst(v.Lit, it.kind, it.unit)
	if msg != "" {
		return msg
	}
	p.exHas[id], p.ex[id] = true, n
	return ""
}

func leaves(n *fNode) []lit {
	switch n.op {
	case fLit:
		return []lit{n.lit}
	case fAnd:
		var out []lit
		for _, k := range n.kids {
			out = append(out, leaves(k)...)
		}
		return out
	}
	return nil
}

// 列挙の項目の、いま取りうる値の集合。
type enumDom struct {
	ref vref
	set uint64
}

// 探索の状態。分けるときに写す。
type tstate struct {
	vars     []vref
	n        int
	d        []int64 // d[i*n+j] は vars[i] - vars[j] の上限
	enums    []enumDom
	opaque   []oAssign
	quants   []lit
	expanded []int32     // 写しを作った一覧
	bad      bool        // 項目の範囲を足したときに矛盾した
	copies   []copyCount // 一覧ごとの、作った写しの数。写しの番号は、一覧ごとに1から
	links    []actLink
}

func newState() *tstate {
	return &tstate{vars: []vref{zeroRef}, n: 1, d: []int64{0}}
}

func (st *tstate) clone() *tstate {
	c := &tstate{n: st.n, bad: st.bad, copies: slices.Clone(st.copies)}
	c.vars = append([]vref(nil), st.vars...)
	c.d = append([]int64(nil), st.d...)
	c.enums = append([]enumDom(nil), st.enums...)
	c.opaque = append([]oAssign(nil), st.opaque...)
	c.quants = append([]lit(nil), st.quants...)
	c.expanded = append([]int32(nil), st.expanded...)
	if st.links != nil {
		c.links = append([]actLink(nil), st.links...)
	}
	return c
}

type tsolver struct {
	b     *vBlock
	steps int
	limit int
	why   unknownWhy
	model *vModel
	tc    *textCache // 文字列の言語の結果の表。nil なら覚えない
	// 文字列を決めた text の項目（境界値の行）。無ければ nil
	text *tAssign
	// 文字の数を決めた text の項目（範囲外の検査）。fixItem が -1 なら無し
	fixItem int32
	fixLen  int64
	// 値の組を決める順（項目ごとの順位）。nil なら項目の番号の順。値の表で、動かしにくい値から決めるのに使う
	rank []int32
	// 計算のつながりの分割で、区間を分けた、上の端の無い項目（valarith.go）
	unb []int32
	// 手順をまたぐ値の時点の表（valtime.go）。nil なら、時点は全部0
	times *vTimes
	// 範囲を足さない項目（範囲の1つ外の値で解くとき）。-1 なら無し
	openItem int32
}

// 式が成り立つ値があるかを調べる。b.prepareSolve を済ませてから呼ぶ。ブロックを読むだけ。
func solveFormula(b *vBlock, f *fNode) solveResult {
	return solveFormulaWith(b, f, maxSolveSteps, nil)
}

func solveFormulaLimit(b *vBlock, f *fNode, limit int) solveResult {
	return solveFormulaWith(b, f, limit, nil)
}

// tc は、文字列の言語の結果の表。ブロックの検査ごとに1つ作って渡す（並行の処理どうしで共有しない）。
func solveFormulaWith(b *vBlock, f *fNode, limit int, tc *textCache) solveResult {
	return solveFormulaFix(b, f, limit, tc, -1, 0)
}

// text の項目 fix の文字の数を n に決めて解く（項目の範囲の代わりに使う）。
func solveFormulaFix(b *vBlock, f *fNode, limit int, tc *textCache, fix int32, n int64) solveResult {
	return solveFormulaOpts(b, f, limit, tc, fix, n, nil)
}

// rank の順で値の組を決めて解く。
func solveFormulaRank(b *vBlock, f *fNode, limit int, tc *textCache, rank []int32) solveResult {
	return solveFormulaOpts(b, f, limit, tc, -1, 0, rank)
}

func solveFormulaOpts(b *vBlock, f *fNode, limit int, tc *textCache, fix int32, n int64, rank []int32) solveResult {
	return solveFormulaTimes(b, f, limit, tc, fix, n, rank, nil)
}

// times は、手順をまたぐ値の時点の表（valtime.go）。nil なら、時点は全部0。
func solveFormulaTimes(b *vBlock, f *fNode, limit int, tc *textCache, fix int32, n int64, rank []int32, times *vTimes) solveResult {
	return solveFormulaOpen(b, f, limit, tc, fix, n, rank, times, -1)
}

// open は、範囲を足さない項目（-1 なら無し）。範囲の1つ外の値を、計算のつながりも含めて解くときに使う。
func solveFormulaOpen(b *vBlock, f *fNode, limit int, tc *textCache, fix int32, n int64, rank []int32, times *vTimes, open int32) solveResult {
	if f.op == fFalse {
		return solveResult{status: solveUnsat}
	}
	return (&tsolver{b: b, limit: limit, tc: tc, fixItem: fix, fixLen: n, rank: rank, times: times, openItem: open}).solve(f)
}

// text の項目の文字列を決めて解く。f には、その項目だけについての条件を、文字列の真偽に置き換えたものを渡す。
// ほかの項目との is と is not は、この文字列との比較になる。
func solveFormulaText(b *vBlock, f *fNode, limit int, tc *textCache, rank []int32, times *vTimes, text tAssign) solveResult {
	if f.op == fFalse {
		return solveResult{status: solveUnsat}
	}
	return (&tsolver{b: b, limit: limit, tc: tc, fixItem: -1, rank: rank, times: times, openItem: -1, text: &text}).solve(f)
}

func (s *tsolver) solve(f *fNode) solveResult {
	b := s.b
	groups := b.components(f)
	model := &vModel{}
	unknown := false
	for _, g := range groups {
		s.model = nil
		s.why = whyNone
		if s.run(newState(), g, nil) {
			model.ints = append(model.ints, s.model.ints...)
			model.enums = append(model.enums, s.model.enums...)
			model.opaque = append(model.opaque, s.model.opaque...)
			model.texts = append(model.texts, s.model.texts...)
			continue
		}
		if s.why == whyNone {
			return solveResult{status: solveUnsat}
		}
		unknown = true
		if s.why == whySteps {
			break
		}
	}
	if unknown {
		if s.why == whySteps && len(s.unb) > 0 {
			return solveResult{status: solveUnknown, why: whyUnbounded, unb: s.unb}
		}
		if s.why == whySum {
			return solveResult{status: solveUnknown, why: whySum, unb: s.unb}
		}
		return solveResult{status: solveUnknown, why: s.why}
	}
	return solveResult{status: solveSat, model: model}
}

// 一番上の and を、項目のつながりで分ける。つながりは、同じ式に出る項目と、範囲の端の bound と、一覧とその中の項目。
func (b *vBlock) components(f *fNode) [][]*fNode {
	var conj []*fNode
	if f.op == fAnd {
		conj = f.kids
	} else if f.op != fTrue {
		conj = []*fNode{f}
	}
	if len(conj) <= 1 {
		if len(conj) == 0 {
			return nil
		}
		return [][]*fNode{conj}
	}
	// つながりは、式に出る項目と、そこから一覧の親と範囲の端でたどれる項目だけで作る（ブロックの全部の項目を回らない）
	local := map[int32]int32{} // 項目 → parent の番号
	var parent []int32
	var find func(int32) int32
	find = func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, c int32) {
		ra, rc := find(a), find(c)
		if ra != rc {
			parent[ra] = rc
		}
	}
	var node func(it int32) int32
	node = func(it int32) int32 {
		if v, ok := local[it]; ok {
			return v
		}
		v := int32(len(parent))
		local[it] = v
		parent = append(parent, v)
		if p := b.items[it].parent; p >= 0 {
			union(v, node(p))
		}
		if b.prep != nil {
			for _, l := range b.prep.links[it] {
				union(v, node(l))
			}
		}
		// 一覧の合計の補助の項目は、一覧と同じまとまりで解く（別に解くと、件数と要素が2通りになる）
		if aux := b.items[it].aux; aux > 0 && b.links[aux-1].kind == linkListSum {
			union(v, node(b.links[aux-1].many))
		}
		return v
	}
	none := int32(-1) // 項目を持たない式
	first := make([]int32, len(conj))
	var items []int32
	for ci, k := range conj {
		items = nodeItems(k, items[:0])
		if len(items) == 0 {
			first[ci] = none
			continue
		}
		a := node(items[0])
		for _, it := range items[1:] {
			union(a, node(it))
		}
		first[ci] = a
	}
	noneAt := int32(len(parent))
	parent = append(parent, noneAt)
	for ci := range first {
		if first[ci] == none {
			first[ci] = noneAt
		}
	}
	var out [][]*fNode
	idx := make([]int32, len(parent))
	for i := range idx {
		idx[i] = -1
	}
	for ci, k := range conj {
		r := find(first[ci])
		gi := int(idx[r])
		if gi < 0 {
			gi = len(out)
			idx[r] = int32(gi)
			out = append(out, nil)
		}
		out[gi] = append(out[gi], k)
	}
	return out
}

// 式に出る項目の番号を集める。
func nodeItems(n *fNode, out []int32) []int32 {
	switch n.op {
	case fAnd, fOr:
		for _, k := range n.kids {
			out = nodeItems(k, out)
		}
	case fLit:
		l := n.lit
		switch l.kind {
		case lDiff:
			if l.ops != nil {
				out = append(out, l.ops...)
				break
			}
			for _, r := range []vref{l.x, l.y} {
				if r.item >= 0 {
					out = append(out, r.item)
				}
			}
		case lEnum:
			// 列挙の葉は x だけを使う（y は使わない欄で、項目0を指してしまう）
			out = append(out, l.x.item)
		case lOpaque:
			k := l.key
			switch k.kind {
			case 0:
				for _, v := range []int32{k.b, k.c, k.d} {
					if v >= 0 {
						out = append(out, v)
					}
				}
			case 1, 3:
				out = append(out, k.a)
			case 2:
				out = append(out, k.a, k.b)
			}
			if l.req != nil {
				out = nodeItems(l.req, out)
			}
		case lQuant:
			out = append(out, l.many)
			out = nodeItems(l.q, out)
		}
	}
	return out
}

func (s *tsolver) step() bool {
	s.steps++
	if s.steps > s.limit {
		s.why = whySteps
		return false
	}
	return true
}

// 変数の番号。無ければ足し、項目の範囲を足す。範囲で矛盾すれば ok が偽。
func (s *tsolver) varIdx(st *tstate, r vref) (int, bool) {
	for i, v := range st.vars {
		if v == r {
			return i, true
		}
	}
	if st.n+1 > maxDBMVars {
		s.why = whyVars
		return 0, false
	}
	n := st.n + 1
	d := make([]int64, n*n)
	for i := 0; i < st.n; i++ {
		copy(d[i*n:i*n+st.n], st.d[i*st.n:(i+1)*st.n])
		d[i*n+st.n] = dInf
	}
	for j := 0; j < n; j++ {
		d[st.n*n+j] = dInf
	}
	d[st.n*n+st.n] = 0
	st.vars = append(st.vars, r)
	st.n, st.d = n, d
	idx := n - 1
	if r.item >= 0 && s.b.items[r.item].aux > 0 {
		if !s.addLink(st, r) {
			return idx, false
		}
	}
	if s.b.prep != nil && r.item >= 0 && !(r.item == s.openItem && r.copy == 0 && !r.count) {
		for _, l := range s.b.prep.ranges[r.item] {
			if r.count != (l.x.count || l.y.count) && s.b.items[r.item].kind == vMany {
				continue
			}
			if r.copy != 0 {
				l = instLit(l, s.b.items[r.item].parent, r.copy, s.b)
			}
			if s.times != nil {
				// 範囲は、変数が値を表す区間の時点ごとに成り立つ。ほかの項目は、その時点の変数に置き換える
				if !s.timeRanges(st, r, l) {
					st.bad = true
					return idx, false
				}
				continue
			}
			if !s.addDiff(st, l.x, l.y, l.c) {
				st.bad = true
				return idx, false
			}
		}
	}
	return idx, true
}

func clampC(c int64) int64 {
	if c > dMax {
		return dMax
	}
	if c < -dMax {
		return -dMax
	}
	return c
}

// x - y <= c を足す。矛盾すれば偽。
func (s *tsolver) addDiff(st *tstate, x, y vref, c int64) bool {
	c = clampC(c)
	ix, ok := s.varIdx(st, x)
	if !ok {
		return false
	}
	iy, ok := s.varIdx(st, y)
	if !ok {
		return false
	}
	n, d := st.n, st.d
	if d[iy*n+ix] < dInf && d[iy*n+ix]+c < 0 {
		return false
	}
	if d[ix*n+iy] <= c {
		return true
	}
	for i := 0; i < n; i++ {
		dix := d[i*n+ix]
		if dix >= dInf {
			continue
		}
		row := d[i*n : (i+1)*n]
		for j := 0; j < n; j++ {
			dyj := d[iy*n+j]
			if dyj >= dInf {
				continue
			}
			if v := dix + c + dyj; v < row[j] {
				row[j] = v
			}
		}
	}
	return true
}

func (s *tsolver) enumAll(r vref) uint64 {
	n := len(s.b.items[r.item].enum)
	if n >= 64 {
		return ^uint64(0)
	}
	return uint64(1)<<uint(n) - 1
}

func (st *tstate) enumOf(r vref) int {
	for i, e := range st.enums {
		if e.ref == r {
			return i
		}
	}
	return -1
}

func (st *tstate) opaqueOf(k opaqueKey) int {
	for i, o := range st.opaque {
		if o.key == k {
			return i
		}
	}
	return -1
}

// 葉を足す。矛盾すれば偽。前提（requires）があれば、続けて読む式を返す。
func (s *tsolver) assert(st *tstate, l lit) (bool, *fNode) {
	switch l.kind {
	case lDiff:
		return s.addDiff(st, l.x, l.y, l.c), nil
	case lEnum:
		i := st.enumOf(l.x)
		if i < 0 {
			st.enums = append(st.enums, enumDom{ref: l.x, set: s.enumAll(l.x)})
			i = len(st.enums) - 1
		}
		st.enums[i].set &= l.set
		return st.enums[i].set != 0, nil
	case lOpaque:
		if i := st.opaqueOf(l.key); i >= 0 {
			return st.opaque[i].pos == l.pos, nil
		}
		st.opaque = append(st.opaque, oAssign{key: l.key, pos: l.pos})
		if l.key.kind != 0 {
			if ok, _, _ := s.textCheck(st, false); !ok {
				return false, nil
			}
		}
		if l.pos {
			return true, l.req
		}
		return true, nil
	case lQuant:
		for _, q := range st.quants {
			if q.many == l.many && q.all == l.all && q.q == l.q {
				return true, nil
			}
		}
		st.quants = append(st.quants, l)
		return true, nil
	}
	return true, nil
}

// いまの状態で、葉が偽と決まっているか。項目の変数は足す（範囲は、いつも成り立つので、足してよい）。
func (s *tsolver) litFalse(st *tstate, l lit) bool {
	switch l.kind {
	case lDiff:
		ix, ok := s.varIdx(st, l.x)
		if !ok {
			return s.why == whyNone
		}
		iy, ok := s.varIdx(st, l.y)
		if !ok {
			return s.why == whyNone
		}
		v := st.d[iy*st.n+ix]
		return v < dInf && v+clampC(l.c) < 0
	case lEnum:
		if i := st.enumOf(l.x); i >= 0 {
			return st.enums[i].set&l.set == 0
		}
		return s.enumAll(l.x)&l.set == 0
	case lOpaque:
		if i := st.opaqueOf(l.key); i >= 0 {
			return st.opaque[i].pos != l.pos
		}
	}
	return false
}

// いまの状態で、葉が真と決まっているか。
func (s *tsolver) litTrue(st *tstate, l lit) bool {
	switch l.kind {
	case lDiff:
		ix, iy := -1, -1
		for i, v := range st.vars {
			if v == l.x {
				ix = i
			}
			if v == l.y {
				iy = i
			}
		}
		return ix >= 0 && iy >= 0 && st.d[ix*st.n+iy] <= clampC(l.c)
	case lEnum:
		if i := st.enumOf(l.x); i >= 0 {
			return st.enums[i].set&^l.set == 0
		}
		return s.enumAll(l.x)&^l.set == 0
	case lOpaque:
		if i := st.opaqueOf(l.key); i >= 0 {
			return st.opaque[i].pos == l.pos && (!l.pos || l.req == nil)
		}
	}
	return false
}

func (s *tsolver) nodeFalse(st *tstate, n *fNode) bool {
	switch n.op {
	case fFalse:
		return true
	case fLit:
		return s.litFalse(st, n.lit)
	case fAnd:
		for _, k := range n.kids {
			if k.op == fLit && s.litFalse(st, k.lit) {
				return true
			}
		}
	}
	return false
}

func (s *tsolver) nodeTrue(st *tstate, n *fNode) bool {
	switch n.op {
	case fTrue:
		return true
	case fLit:
		return s.litTrue(st, n.lit)
	case fAnd:
		for _, k := range n.kids {
			if k.op != fLit || !s.litTrue(st, k.lit) {
				return false
			}
		}
		return true
	}
	return false
}

// 探索。agenda の式と ors の or を、全部満たせるか。満たせれば s.model に値の組を置く。
// 解けなかったときは、s.why に理由を置いて偽を返す。
func (s *tsolver) run(st *tstate, agenda []*fNode, ors []*fNode) bool {
	agenda = append([]*fNode(nil), agenda...)
	for {
		for len(agenda) > 0 {
			n := agenda[len(agenda)-1]
			agenda = agenda[:len(agenda)-1]
			switch n.op {
			case fTrue:
			case fFalse:
				return false
			case fAnd:
				agenda = append(agenda, n.kids...)
			case fOr:
				ors = append(ors[:len(ors):len(ors)], n)
			case fLit:
				if !s.step() {
					return false
				}
				ok, extra := s.assert(st, n.lit)
				if !ok || s.why != whyNone {
					return false
				}
				if extra != nil {
					agenda = append(agenda, extra)
				}
			}
		}
		// or を、いまの状態で絞る
		var kept []*fNode
		best := -1
		for _, o := range ors {
			var live []*fNode
			done := false
			for _, k := range o.kids {
				if s.nodeTrue(st, k) {
					done = true
					break
				}
				if !s.nodeFalse(st, k) {
					live = append(live, k)
				}
				if s.why != whyNone {
					return false
				}
			}
			switch {
			case done:
			case len(live) == 0:
				return false
			case len(live) == 1:
				agenda = append(agenda, live[0])
			default:
				if len(live) < len(o.kids) {
					o = &fNode{op: fOr, kids: live}
				}
				if best < 0 || len(o.kids) < len(kept[best].kids) {
					best = len(kept)
				}
				kept = append(kept, o)
			}
		}
		ors = kept
		if st.bad {
			return false
		}
		if len(agenda) > 0 {
			continue
		}
		if len(ors) == 0 {
			return s.atLeaf(st)
		}
		o := ors[best]
		rest := make([]*fNode, 0, len(ors)-1)
		rest = append(rest, ors[:best]...)
		rest = append(rest, ors[best+1:]...)
		for _, k := range o.kids {
			if !s.step() {
				return false
			}
			if s.run(st.clone(), []*fNode{k}, rest) {
				return true
			}
			if s.why != whyNone {
				return false
			}
		}
		return false
	}
}

// 葉と or を読み切った状態。一覧の条件が残っていれば、写しを作る。残っていなければ、値の組を決める。
func (s *tsolver) atLeaf(st *tstate) bool {
	many := int32(-1)
	for _, q := range st.quants {
		if !containsInt32(st.expanded, q.many) {
			many = q.many
			break
		}
	}
	// 一覧の合計のある一覧は、件数を分けて、全部の要素の写しを作る
	for _, al := range st.links {
		if al.dyn == nil {
			if ln := &s.b.links[al.link]; ln.kind == linkListSum && !containsInt32(st.expanded, ln.many) {
				return s.sumExpand(st, ln.many)
			}
		}
	}
	if many < 0 {
		if len(st.links) > 0 {
			return s.solveLinksTop(st)
		}
		s.model = s.pick(st)
		return true
	}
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
	anys = dropImplied(anys)
	cnt := vref{item: many, count: true}
	atLeast := func(k int) *fNode { return leaf(lit{kind: lDiff, x: zeroRef, y: cnt, c: -int64(k)}) }
	// 分け方 blocks（any の番号の組）で、写しを作って解く
	try := func(blocks [][]int, need int) bool {
		var ag []*fNode
		next := st.clone()
		for _, blk := range blocks {
			cp := next.newCopy(many)
			for _, a := range alls {
				ag = append(ag, instNode(a, many, cp, s.b))
			}
			for _, i := range blk {
				ag = append(ag, instNode(anys[i], many, cp, s.b))
			}
		}
		ag = append(ag, atLeast(need))
		if !s.step() {
			return false
		}
		return s.run(next, ag, nil)
	}
	k := len(anys)
	if k == 0 {
		if s.run(st.clone(), []*fNode{leaf(lit{kind: lDiff, x: cnt, y: zeroRef, c: 0})}, nil) {
			return true
		}
		if s.why != whyNone {
			return false
		}
		return try([][]int{{}}, 1)
	}
	if k > maxCopies {
		// any を1つずつ調べる。1つでも成り立たなければ、全体も成り立たない
		for i := range anys {
			if !try([][]int{{i}}, 1) {
				return false
			}
		}
		s.why = whyCopies
		return false
	}
	sep := make([][]int, k)
	for i := range sep {
		sep[i] = []int{i}
	}
	if k == 1 {
		return try(sep, 1)
	}
	// 写しを別々にし、件数は1以上とする。これで成り立たなければ、どの分け方でも成り立たない
	if !try(sep, 1) {
		return false
	}
	for _, a := range s.model.ints {
		if a.ref == cnt && a.v >= int64(k) {
			return true
		}
	}
	for nb := k; nb >= 1; nb-- {
		found := false
		eachPartition(k, nb, func(blocks [][]int) bool {
			if try(blocks, nb) {
				found = true
				return false
			}
			return s.why == whyNone
		})
		if found {
			return true
		}
		if s.why != whyNone {
			return false
		}
	}
	return false
}

// n 個を、ちょうど nb 個の組に分ける分け方を、順に渡す。f が偽を返したら止める。
func eachPartition(n, nb int, f func([][]int) bool) {
	a := make([]int, n)
	var rec func(i, used int) bool
	rec = func(i, used int) bool {
		if n-i < nb-used {
			return true
		}
		if i == n {
			if used != nb {
				return true
			}
			blocks := make([][]int, nb)
			for j, b := range a {
				blocks[b] = append(blocks[b], j)
			}
			return f(blocks)
		}
		for b := 0; b <= used && b < nb; b++ {
			a[i] = b
			nu := used
			if b == used {
				nu++
			}
			if !rec(i+1, nu) {
				return false
			}
		}
		return true
	}
	rec(0, 0)
}

func containsInt32(list []int32, v int32) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// 一覧の中の項目を、写しの番号に置き換える。
func instLit(l lit, many int32, cp int16, b *vBlock) lit {
	f := func(r vref) vref {
		if r.item >= 0 && !r.count && b.items[r.item].parent == many {
			r.copy = cp
		}
		return r
	}
	l.x, l.y = f(l.x), f(l.y)
	return l
}

func instNode(n *fNode, many int32, cp int16, b *vBlock) *fNode {
	switch n.op {
	case fLit:
		return leaf(instLit(n.lit, many, cp, b))
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, k := range n.kids {
			ks[i] = instNode(k, many, cp, b)
		}
		return &fNode{op: n.op, kids: ks}
	}
	return n
}

// 値の組を決める順。順位、項目の番号、件数、写しの番号の順。
func (s *tsolver) pickOrder(st *tstate) []int {
	order := make([]int, 0, st.n-1)
	for i := 1; i < st.n; i++ {
		order = append(order, i)
	}
	sort.Slice(order, func(a, c int) bool {
		x, y := st.vars[order[a]], st.vars[order[c]]
		if s.times != nil {
			// 前の手順が書いた値は、最初の値と入れる値を決めたあとに決める（式で決まる）
			if dx, dy := s.times.derived(s.b, x), s.times.derived(s.b, y); dx != dy {
				return dy
			}
			// 前の手順の値を先に決める（例の値のまま使い、後ろの手順の値を合わせる）
			if x.at != y.at {
				return x.at < y.at
			}
		}
		if s.rank != nil && x.item >= 0 && y.item >= 0 && s.rank[x.item] != s.rank[y.item] {
			return s.rank[x.item] < s.rank[y.item]
		}
		if x.item != y.item {
			return x.item < y.item
		}
		if x.count != y.count {
			return y.count
		}
		if x.copy != y.copy {
			return x.copy < y.copy
		}
		return x.at < y.at
	})
	return order
}

// 成り立った状態から、値の組を1つ決める。項目の順に、取りうる区間の中で、例の値にいちばん近い値を選ぶ。
func (s *tsolver) pick(st *tstate) *vModel {
	st = st.clone()
	order := s.pickOrder(st)
	m := &vModel{}
	p := s.b.prep
	for _, i := range order {
		r := st.vars[i]
		lo, hi := -dInf, dInf
		if v := st.d[0*st.n+i]; v < dInf {
			lo = -v
		}
		if v := st.d[i*st.n+0]; v < dInf {
			hi = v
		}
		want, has := int64(0), false
		if p != nil && r.item >= 0 {
			if r.count {
				want, has = p.cnt[r.item], p.cntHas[r.item]
			} else {
				want, has = p.ex[r.item], p.exHas[r.item]
			}
		}
		v := want
		if !has {
			v = 0
		}
		if v < lo {
			v = lo
		}
		if v > hi {
			v = hi
		}
		s.addDiff(st, r, zeroRef, v)
		s.addDiff(st, zeroRef, r, -v)
		if r.item >= 0 && s.b.items[r.item].aux > 0 {
			continue
		}
		m.ints = append(m.ints, vAssign{ref: r, v: v})
	}
	for _, e := range st.enums {
		v := int64(-1)
		if p != nil && p.exHas[e.ref.item] && e.set&(1<<uint(p.ex[e.ref.item])) != 0 {
			v = p.ex[e.ref.item]
		}
		for b := 0; v < 0 && b < 64; b++ {
			if e.set&(1<<uint(b)) != 0 {
				v = int64(b)
			}
		}
		m.enums = append(m.enums, vAssign{ref: e.ref, v: v})
	}
	m.opaque = append(m.opaque, st.opaque...)
	if ok, classes, chosen := s.textCheck(st, true); ok {
		for i, c := range classes {
			for _, it := range c.items {
				m.texts = append(m.texts, tAssign{item: it, s: chosen[i]})
			}
		}
	}
	return m
}

// ほかの any の条件から必ず成り立つ any を落とす。「数量が11」のレコードがあれば、「数量が11以上」のレコードはある。
// 残すと、同じレコードで足りる条件に、別のレコードを1件ずつ作る。
func dropImplied(anys []*fNode) []*fNode {
	if len(anys) < 2 {
		return anys
	}
	dropped := make([]bool, len(anys))
	for i := range anys {
		for j := range anys {
			if i != j && !dropped[j] && implies(anys[j], anys[i]) {
				dropped[i] = true
				break
			}
		}
	}
	out := make([]*fNode, 0, len(anys))
	for i, a := range anys {
		if !dropped[i] {
			out = append(out, a)
		}
	}
	return out
}

// a が成り立てば b も成り立つと、式の形から分かるか。解かないので、分からないものは偽。
func implies(a, b *fNode) bool {
	switch b.op {
	case fAnd:
		return !slices.ContainsFunc(b.kids, func(k *fNode) bool { return !implies(a, k) })
	case fOr:
		return slices.ContainsFunc(b.kids, func(k *fNode) bool { return implies(a, k) })
	case fTrue:
		return true
	case fLit:
		return hasStronger(a, &b.lit)
	}
	return false
}

// a の「かつ」で並ぶ葉に、b より強いか同じものがあるか。
func hasStronger(a *fNode, b *lit) bool {
	switch a.op {
	case fAnd:
		return slices.ContainsFunc(a.kids, func(k *fNode) bool { return hasStronger(k, b) })
	case fLit:
		l := &a.lit
		if l.kind != b.kind || l.x != b.x || l.req != nil || b.req != nil {
			return false
		}
		switch l.kind {
		case lDiff:
			// x - y <= c は、c が小さいほど強い
			return l.y == b.y && l.c <= b.c
		case lEnum:
			return l.set&^b.set == 0
		}
	}
	return false
}

type copyCount struct {
	many int32
	n    int16
}

// 一覧 many の、次の写しの番号。番号を一覧ごとに振るのは、要素の番号を「1から件数まで」として読む処理があるため
// （手順で作るレコードを集合の要素に置く式と、表の値）。
func (st *tstate) newCopy(many int32) int16 {
	for i := range st.copies {
		if st.copies[i].many == many {
			st.copies[i].n++
			return st.copies[i].n
		}
	}
	st.copies = append(st.copies, copyCount{many, 1})
	return 1
}
