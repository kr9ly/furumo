package model

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テスト仕様書に添える、テスト条件の文。
//
// 見ているテスト対象外の呼び出しが返す結果の事前条件（「…の呼び出しがエラー…を返す」）を、その結果に入るテスト条件の文で置き換える。
// 置き換えた呼び出しは、成功の結果の条件も事前条件に出す。テスト条件は、準備するデータそのものなので、成功の側にも準備が要る。
// 分岐先の条件のいちばん上の and を分けて、1つずつ事前条件にする。操作で入れる値（by）を含む文は、事前条件ではなく、
// 手順の文の後ろに足す（入れる値は、手順の中で決める）。
//
// 置き換えないもの: external の行を持つ分岐先、テスト対象外の system が返す値と environment の値を含む分岐先、
// テスト対象外の system の entity の値を含む分岐先。いままでの「呼び出しが…を返す」のまま。
// 項目は名前で書く（値の表の列の見出しと同じ語）。rule は describe で書く。

// テスト条件の文。step が真なら、手順の文の後ろに足す文。
type condText struct {
	text string
	step bool
	// 式が読む項目（一覧の中の項目は、一覧の番号）。前の手順の after が書いた項目を読むかを調べるのに使う
	reads []int32
	// 文にした式。作成の値で言い直すのに使う（valbornsubst.go）
	expr *vExpr
}

func appendUnique(list []int32, v int32) []int32 {
	if containsInt32(list, v) {
		return list
	}
	return append(list, v)
}

func (t condText) same(o condText) bool { return t.text == o.text && t.step == o.step }

// 式が読む項目。
func (vl *valueLayer) readsOf(x *vExpr) []int32 {
	var out []int32
	walkOperands(vl, x, func(o vOperand) {
		if o.item < 0 || int(o.item) >= len(vl.items) {
			return
		}
		id := o.item
		if p := vl.items[id].parent; p >= 0 {
			id = p
		}
		out = appendUnique(out, id)
	})
	return out
}

// 呼び出し（テスト対象外の system の operation か entry）が、結果 result を返す条件の文。置き換えないなら ok が偽。
func (m *Model) callCondTexts(system, callee, result string) (out []condText, ok bool) {
	vl := m.vals
	if vl == nil || vl.all == nil {
		return nil, false
	}
	pi := int32(-1)
	for i, pt := range vl.points {
		if pt.state == nil && pt.call[0] == system && pt.call[1] == callee {
			pi = int32(i)
			break
		}
	}
	if pi < 0 {
		return nil, false
	}
	pt := vl.points[pi]
	d := int32(indexOf(pt.dests, result))
	if d < 0 {
		return nil, false
	}
	x := m.destExpr(pt, d)
	if x == nil || !m.condInScope(x) {
		return nil, false
	}
	for _, c := range vl.withoutImplied(conjuncts(x)) {
		by, lead := vl.writerFor(exprItems(c, nil))
		w := &condWriter{vl: by}
		step := w.hasBy(c)
		t := condText{text: lead + w.sentence(c, step), step: step, reads: vl.readsOf(c), expr: c}
		dup := false
		for _, o := range out {
			dup = dup || o.same(t)
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out, true
}

// 条件の並びから、ほかの条件から導けるものを省く（「延滞している冊数が0」があれば「延滞している冊数が1より小さい」は省く）。
// 導けるかは、A かつ B でない、が成り立たないかを解いて決める。同じ意味の2つは、後ろを省く（前が書いた分岐先の条件、
// 後ろが priority の否定）。調べるのは、比べる式と列挙の条件だけ。解けなかったものは、省かない。
func (vl *valueLayer) withoutImplied(cs []*vExpr) []*vExpr {
	if len(cs) < 2 {
		return cs
	}
	k := &vChecker{vl: vl, b: vl.all}
	fs := make([]*fNode, len(cs))
	for i, c := range cs {
		if plainCond(c) {
			comp := &compiler{b: vl.all}
			if f := comp.node(c); len(comp.errs) == 0 {
				fs[i] = f
			}
		}
	}
	drop := make([]bool, len(cs))
	for j := len(cs) - 1; j >= 0; j-- {
		if fs[j] == nil {
			continue
		}
		for i := range cs {
			if i == j || drop[i] || fs[i] == nil {
				continue
			}
			if k.solve(fAndOf(fs[i], negNode(fs[j], vl.all))).status == solveUnsat {
				drop[j] = true
				break
			}
		}
	}
	var out []*vExpr
	for i, c := range cs {
		if !drop[i] {
			out = append(out, c)
		}
	}
	return out
}

// 比べる式と列挙だけでできた条件か（文字列の定数、正規表現、rule を含まない）。
func plainCond(x *vExpr) bool {
	if x == nil {
		return true
	}
	switch x.kind {
	case exAnd, exOr, exNot:
		return plainCond(x.a) && plainCond(x.b)
	case exCompare:
		return x.l.str == nil && x.r.str == nil
	case exEnum:
		return true
	}
	return false
}

// 分岐先 d に入る条件の式。行の式の「または」に、priority で前にある分岐先の条件の否定を「かつ」で足す。
// external の行があるか、行が無ければ nil。
func (m *Model) destExpr(pt *vPoint, d int32) *vExpr {
	exprOf := func(d int32) (*vExpr, bool) {
		var x *vExpr
		has := false
		for _, r := range pt.rows {
			if r.dest != d {
				continue
			}
			has = true
			if r.expr == nil {
				return nil, false
			}
			if x == nil {
				x = r.expr
			} else {
				x = &vExpr{kind: exOr, a: x, b: r.expr}
			}
		}
		return x, has
	}
	x, has := exprOf(d)
	if !has || x == nil {
		return nil
	}
	if pt.prioX == "" {
		for _, p := range pt.prio {
			if p == d {
				break
			}
			if y, ok := exprOf(p); ok && y != nil {
				x = &vExpr{kind: exAnd, a: x, b: m.vals.compatibleParts(x, m.vals.negExpr(y))}
			}
		}
	}
	return x
}

// 「または」でつないだ式 n から、x と両立しない部分を落とす（x かつ n と同じ意味のまま、文を短くする）。
// 調べるのは、比べる式と列挙だけでできた部分。解けなかった部分と、全部が落ちるときは、n をそのまま返す。
func (vl *valueLayer) compatibleParts(x, n *vExpr) *vExpr {
	if n == nil || n.kind != exOr || !plainCond(x) || vl.all == nil {
		return n
	}
	var parts []*vExpr
	var walk func(e *vExpr)
	walk = func(e *vExpr) {
		if e.kind == exOr {
			walk(e.a)
			walk(e.b)
			return
		}
		parts = append(parts, e)
	}
	walk(n)
	comp := &compiler{b: vl.all}
	fx := comp.node(x)
	if len(comp.errs) > 0 {
		return n
	}
	k := &vChecker{vl: vl, b: vl.all}
	var out *vExpr
	for _, p := range parts {
		keep := true
		if plainCond(p) {
			c := &compiler{b: vl.all}
			if f := c.node(p); len(c.errs) == 0 && k.solve(fAndOf(fx, f)).status == solveUnsat {
				keep = false
			}
		}
		if !keep {
			continue
		}
		if out == nil {
			out = p
		} else {
			out = &vExpr{kind: exOr, a: out, b: p}
		}
	}
	if out == nil {
		return n
	}
	return out
}

// 式の否定。列挙は残りの値、比較は逆の比較、any と all は入れ替える。and と or は、ド・モルガンの法則で中に入れる。
func (vl *valueLayer) negExpr(x *vExpr) *vExpr {
	switch x.kind {
	case exAnd:
		return &vExpr{kind: exOr, a: vl.negExpr(x.a), b: vl.negExpr(x.b)}
	case exOr:
		return &vExpr{kind: exAnd, a: vl.negExpr(x.a), b: vl.negExpr(x.b)}
	case exNot:
		return x.a
	case exEnum:
		if x.l.item >= 0 {
			y := *x
			y.set = (uint64(1)<<uint(len(vl.items[x.l.item].enum)) - 1) &^ x.set
			y.quant = flipQuant(x.quant)
			return &y
		}
	case exCompare:
		if op, ok := map[string]string{"<": ">=", "<=": ">", ">": "<=", ">=": "<", "is": "is not", "is not": "is"}[x.op]; ok {
			y := *x
			y.op, y.quant = op, flipQuant(x.quant)
			return &y
		}
	case exIn:
		y := *x
		y.not = !x.not
		return &y
	}
	return &vExpr{kind: exNot, a: x}
}

func flipQuant(q string) string {
	switch q {
	case "any":
		return "all"
	case "all":
		return "any"
	}
	return q
}

// いちばん上の and を分けた並び。
func conjuncts(x *vExpr) []*vExpr {
	if x.kind == exAnd {
		return append(conjuncts(x.a), conjuncts(x.b)...)
	}
	return []*vExpr{x}
}

// 式の項目が、全部、テスト対象の中で準備できる値か。テスト対象外の system が返す値、environment、テスト対象外の entity の値を含めば偽。
func (m *Model) condInScope(x *vExpr) bool {
	vl := m.vals
	ok := true
	item := func(o vOperand) {
		if o.item < 0 || int(o.item) >= len(vl.items) {
			return
		}
		it := &vl.items[o.item]
		if it.parent >= 0 {
			it = &vl.items[it.parent]
		}
		switch it.src {
		case srcEnv, srcCall:
			ok = false
		case srcEntity:
			for _, r := range it.srcRefs {
				if !m.inScope(r[0]) {
					ok = false
				}
			}
		case srcSystem:
			if len(it.decl.Of) == 1 && !m.inScope(it.decl.Of[0][0]) {
				ok = false
			}
		}
	}
	walkOperands(vl, x, item)
	return ok
}

// 式の項を、式の種類ごとに使う欄だけ読む。rule は、引数と、中身の式（引数でない項目）。
func walkOperands(vl *valueLayer, x *vExpr, f func(vOperand)) {
	if x == nil {
		return
	}
	walkOperands(vl, x.a, f)
	walkOperands(vl, x.b, f)
	switch x.kind {
	case exCompare:
		walkArith(x.l, f)
		walkArith(x.r, f)
	case exEnum, exMatches, exIn:
		f(x.l)
	case exRule:
		for _, a := range x.args {
			f(a)
		}
	}
}

// 文を作る。
type condWriter struct {
	vl *valueLayer
	// 呼び出しの前の値として名前を書く項目（事後条件の文。afterTo が、1文ごとに決める）
	prior map[int32]bool
	// 集合の all を、比べ方を否定した any の文にしているあいだ真。「1件以上ある」の代わりに「1件も無い」と書く
	none bool
}

// 式が、操作で入れる値（by）の項目を含むか。
func (w *condWriter) hasBy(x *vExpr) bool {
	found := false
	walkOperands(w.vl, x, func(o vOperand) {
		if it := w.item(o); it != nil && it.src == srcBy {
			found = true
		}
	})
	return found
}

// 比べ方の端を決める項目。一覧と集合の中の項目は、その項目（一覧でなく）。
func (w *condWriter) own(o vOperand) *vItem {
	if o.item >= 0 && int(o.item) < len(w.vl.items) && !o.count {
		return &w.vl.items[o.item]
	}
	return w.item(o)
}

func (w *condWriter) item(o vOperand) *vItem {
	if o.item < 0 || int(o.item) >= len(w.vl.items) {
		return nil
	}
	it := &w.vl.items[o.item]
	if it.parent >= 0 {
		return &w.vl.items[it.parent]
	}
	return it
}

// 項目の名前。一覧の中の項目は、inList が真なら、一覧の名前を付けない（「全部の明細で、数が在庫数以下」）。
func (w *condWriter) name(o vOperand, inList bool) string {
	it := &w.vl.items[o.item]
	if it.parent >= 0 && inList {
		return strings.TrimPrefix(it.name, w.vl.items[it.parent].name+".")
	}
	if w.prior[o.item] {
		if it.prior != "" {
			return it.prior
		}
		return "前の" + it.name
	}
	return it.name
}

// 項の文。足し引きは「xに1を足した数」、日時は「yの30日後」。
func (w *condWriter) operand(o vOperand, of *vItem, inList bool) string {
	var s string
	switch {
	case o.arith != nil:
		s = w.arith(o, inList)
	case o.str != nil:
		s = "「" + *o.str + "」"
	case o.item >= 0:
		s = w.name(o, inList)
		if o.count {
			s += "の件数"
		}
	case of != nil && of.kind == vEnum && of.ordered && indexOf(of.enum, o.lit) < 0:
		var n int
		if _, err := fmt.Sscan(o.lit, &n); err == nil && n >= 0 && n < len(of.enum) {
			s = of.enum[n]
		}
	default:
		s = o.lit
	}
	for _, t := range o.terms {
		if t.Unit != "" {
			unit := map[string]string{"second": "秒", "minute": "分", "hour": "時間", "day": "日", "month": "か月"}[t.Unit]
			dir := "後"
			if t.Sign < 0 {
				dir = "前"
			}
			s = fmt.Sprintf("%sの%d%s%s", s, t.N, unit, dir)
			continue
		}
		if t.Sign < 0 {
			s = fmt.Sprintf("%sから%dを引いた数", s, t.N)
		} else {
			s = fmt.Sprintf("%sに%dを足した数", s, t.N)
		}
	}
	return s
}

// 計算の文。「xにyを足した数」「xからyを引いた数」「xの3倍」「xにyを掛けた数」。足すだけの3つ以上は「xとyとzを足した数」。
func (w *condWriter) arith(o vOperand, inList bool) string {
	a := o.arith
	sub := func(x vOperand) string { return w.operand(x, nil, inList) }
	switch a.op {
	case '+':
		var parts []vOperand
		var flat func(x vOperand) bool
		flat = func(x vOperand) bool {
			if x.arith != nil && x.arith.op == '+' && len(x.terms) == 0 {
				return flat(x.arith.l) && flat(x.arith.r)
			}
			parts = append(parts, x)
			return true
		}
		flat(o.arith.l)
		flat(o.arith.r)
		if len(parts) > 2 {
			var ss []string
			for _, p := range parts {
				ss = append(ss, sub(p))
			}
			return strings.Join(ss, "と") + "を足した数"
		}
		return sub(a.l) + "に" + sub(a.r) + "を足した数"
	case '-':
		return sub(a.l) + "から" + sub(a.r) + "を引いた数"
	case 's':
		// 一覧の合計。「明細の金額の合計」「明細ごとの、単価に数を掛けた数の合計」
		many := ""
		walkArith(a.l, func(x vOperand) {
			if it := w.item(x); it != nil && x.item >= 0 && w.vl.items[x.item].parent >= 0 && !x.count {
				many = it.name
			}
		})
		inner := w.operand(a.l, nil, true)
		if a.l.arith == nil && len(a.l.terms) == 0 {
			return many + "の" + inner + "の合計"
		}
		return many + "ごとの" + inner + "の合計"
	case '%':
		return sub(a.l) + "を" + sub(a.r) + "で割った余り"
	case '/':
		return sub(a.l) + "を" + sub(a.r) + "で割った数"
	case 'f', 'c', 'r':
		in := a.l
		if in.arith != nil && in.arith.op == '/' {
			return sub(in.arith.l) + "を" + sub(in.arith.r) + "で割って" + map[byte]string{'f': "切り捨てた数", 'c': "切り上げた数", 'r': "四捨五入した数"}[a.op]
		}
		return sub(in)
	}
	isNum := func(x vOperand) bool { return x.item < 0 && x.arith == nil && x.str == nil && len(x.terms) == 0 }
	switch {
	case isNum(a.l) && !isNum(a.r):
		return sub(a.r) + "の" + a.l.lit + "倍"
	case isNum(a.r) && !isNum(a.l):
		return sub(a.l) + "の" + a.r.lit + "倍"
	}
	return sub(a.l) + "に" + sub(a.r) + "を掛けた数"
}

// 主語と述語をつなぐ。step なら「主語は、」、右辺が項目なら「主語が、」、ほかは「主語が」。
func join(subj, pred string, step, comma bool) string {
	switch {
	case step:
		return subj + "は" + pred
	case comma:
		return subj + "が" + pred
	}
	return subj + "が" + pred
}

// 比べる述語。時の型は、前と後で書く。
func comparePred(op, rhs string, timeKind bool, item bool) string {
	if timeKind {
		switch op {
		case "<":
			return rhs + "より前"
		case "<=":
			return rhs + "と同じか前"
		case ">":
			return rhs + "より後"
		case ">=":
			return rhs + "と同じか後"
		}
	}
	switch op {
	case "<":
		return rhs + "より小さい"
	case "<=":
		return rhs + "以下"
	case ">":
		return rhs + "より大きい"
	case ">=":
		return rhs + "以上"
	case "is not":
		if item {
			return rhs + "と同じではない"
		}
		return rhs + "ではない"
	}
	if item {
		return rhs + "と同じ"
	}
	return rhs
}

// comparePred の述語の終わりの形。
func compareEnd(op string, timeKind, item bool) endKind {
	if timeKind && (op == "<" || op == "<=" || op == ">" || op == ">=") {
		return endNoun
	}
	switch op {
	case "<", ">":
		return endAdj
	case "is not":
		return endNai
	case "<=", ">=":
		return endNoun
	}
	if item {
		return endSame
	}
	return endNoun
}

// 条件の文の終わりの形。and で後ろの条件に続けるときの形と、一覧の中の条件で「…明細がある」の前に置く形を決める。
// 文の最後の文字では決めない。式の種類と、組み立てた述語から決める。
type endKind uint8

const (
	endNoun   endKind = iota // 名詞で終わる（「上限以下」「3件」「期限より後」）。「で」でつなぐ。一覧の中は「の」を付ける
	endSame                  // 「と同じ」。「で」でつなぐ。一覧の中は「の」を付けない
	endAdj                   // 形容詞（「より大きい」）。「大きく、」でつなぐ
	endNai                   // 「ではない」。「ではなく、」でつなぐ
	endZu                    // 「入らない」「当てはまらない」「満たさない」。「入らず、」でつなぐ
	endRu                    // 「入る」「当てはまる」「ある」。「入り、」でつなぐ
	endSu                    // 「満たす」。「満たし、」でつなぐ
	endAuthor                // 書く側の語（列挙の値の名前、値の describe）。「」で囲み「で」でつなぐ。一覧の中は「」で囲み「の」を付ける
)

// 条件の文と、その終わりの形。
type condPhrase struct {
	text string
	end  endKind
}

// and で後ろの条件に続けるときの形（つなぐ語まで）。終わりの語は、end が決めた述語なので、その語を活用させる。
func (p condPhrase) link() string {
	t := p.text
	switch p.end {
	case endAdj:
		return strings.TrimSuffix(t, "い") + "く、"
	case endNai:
		return strings.TrimSuffix(t, "ない") + "なく、"
	case endZu:
		return strings.TrimSuffix(t, "ない") + "ず、"
	case endRu:
		return strings.TrimSuffix(t, "る") + "り、"
	case endSu:
		return strings.TrimSuffix(t, "す") + "し、"
	case endAuthor:
		return "「" + t + "」で"
	}
	return t + "で"
}

// 一覧の中の条件で、「…明細がある」の前に置く形。
func (p condPhrase) attr() string {
	switch p.end {
	case endNoun:
		return p.text + "の"
	case endAuthor:
		return "「" + p.text + "」の"
	}
	return p.text
}

var flipOp = map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<=", "is": "is", "is not": "is not"}

// 式1つの文。step なら、入れる値の項目を主語にした、手順の文の後ろに足す形。
func (w *condWriter) sentence(x *vExpr, step bool) string {
	return w.phrase(x, step).text
}

// 式1つの文と、その終わりの形。
func (w *condWriter) phrase(x *vExpr, step bool) condPhrase {
	switch x.kind {
	case exOr:
		if p, ok := w.rangeOr(x); ok {
			return p
		}
		// or は「か、」でつなぎ、1つの文に収める。「。または」でつなぐと、and を句点で切る文の中で、どこまでが or の片側か読めない
		ds := disjuncts(x)
		// 同じ主語の、定数との比べ方どうしは、主語を1つにする（「チャージ金額が999以下か、50001以上」）
		if p, ok := w.sameSubjectOr(ds); ok {
			return p
		}
		var parts []string
		var last condPhrase
		for _, d := range ds {
			last = w.orPart(d)
			parts = append(parts, last.text)
		}
		return condPhrase{strings.Join(parts, "か、"), last.end}
	case exAnd:
		return w.andPhrase(x, step)
	case exNot:
		return w.notPhrase(x, step)
	case exCompare:
		return w.compare(x, step)
	case exEnum:
		return w.enum(x, step)
	case exIn:
		subj := w.operand(x.l, nil, x.quant != "")
		name := ""
		if x.rng >= 0 && int(x.rng) < len(w.vl.ranges) {
			name = w.rangeName(x.l, x.rng)
		}
		if x.not {
			return condPhrase{join(subj, name+"に入らない", step && w.isBy(x.l), false), endZu}
		}
		return condPhrase{join(subj, name+"に入る", step && w.isBy(x.l), false), endRu}
	case exMatches:
		return condPhrase{join(w.operand(x.l, nil, false), "正規表現 `"+x.pattern+"` に当てはまる", step && w.isBy(x.l), false), endRu}
	case exRule:
		return condPhrase{w.rule(x), endSu}
	}
	return condPhrase{}
}

// 書いた not の文。否定の形は、式の種類から決める。rule は「満たさない」、matches は「当てはまらない」、
// 値が3つ以上の列挙は「〜ではない」。ほかは、文にする前に negExpr で中に入れる（and と or は、ド・モルガンの法則で）。
func (w *condWriter) notPhrase(x *vExpr, step bool) condPhrase {
	a := x.a
	switch a.kind {
	case exRule:
		s, p, _ := w.ruleParts(x)
		return condPhrase{s + p, endZu}
	case exMatches:
		return condPhrase{join(w.operand(a.l, nil, false), "正規表現 `"+a.pattern+"` に当てはまらない", step && w.isBy(a.l), false), endZu}
	case exEnum:
		if a.l.item >= 0 && a.quant == "" && len(w.vl.items[a.l.item].enum) >= 3 {
			// 値の名前を名詞として使う（値の describe は文なので、否定の形に使わない）
			it := &w.vl.items[a.l.item]
			var vals []string
			for i, v := range it.enum {
				if a.set&(1<<uint(i)) != 0 {
					vals = append(vals, v)
				}
			}
			return condPhrase{join(w.name(a.l, false), strings.Join(vals, "か")+"ではない", step && w.isBy(a.l), false), endNai}
		}
	}
	if y := w.vl.negExpr(a); y.kind != exNot {
		return w.phrase(y, step)
	}
	// 否定の形を持たない式（項目の無い列挙。check がエラーにするので、出力には出ない）
	return condPhrase{"「" + w.phrase(a, step).text + "」は成り立たない", endZu}
}

// and でつないだ式が、全部、同じ主語の「範囲に入らない」なら、主語を1つにした文。
func (w *condWriter) notInAll(x *vExpr, step bool) (string, bool) {
	cs := conjuncts(x)
	subj := ""
	var names []string
	for i, c := range cs {
		if c.kind != exIn || !c.not || c.quant != "" || c.rng < 0 || int(c.rng) >= len(w.vl.ranges) {
			return "", false
		}
		s := w.operand(c.l, nil, c.quant != "")
		if i > 0 && s != subj {
			return "", false
		}
		subj = s
		names = append(names, w.rangeName(c.l, c.rng)+"にも")
	}
	return join(subj, strings.Join(names, "")+"入らない", step && w.isBy(cs[0].l), true), true
}

// 範囲の名前と、括弧で添える定義（「夜間（00:00以降06:00より前）」「少人数（1以上5未満）」）。端を含むかが決まる語で書く
// （2026-12-29）。日付と時刻は「以降」「以前」「より前」、ほかは「以上」「以下」「未満」。上の端を含まない範囲（..<）は「より前」「未満」。
// 範囲の名前だけでは、テスト設計仕様書を読む人に、範囲の中身も端を含むかも分からない。
func (w *condWriter) rangeName(l vOperand, ri int32) string {
	rg := w.vl.ranges[ri]
	of := w.item(l)
	if l.item >= 0 && !l.count && w.vl.items[l.item].parent >= 0 {
		of = &w.vl.items[l.item]
	}
	lo, hi := w.operand(rg.low, of, false), w.operand(rg.high, of, false)
	from, to := "以上", "以下"
	if rg.decl.Exclusive {
		to = "未満"
	}
	if of != nil && (of.kind == vMonth || of.kind == vDate || of.kind == vTime || of.kind == vDatetime) {
		from, to = "以降", "以前"
		if rg.decl.Exclusive {
			to = "より前"
		}
	}
	return rg.decl.Name + "（" + lo + from + hi + to + "）"
}

// and の文。前の条件の終わりの形で、つなぐ形を決める（「金額が上限以下で種類が学生」「金額が上限より大きく、種類が学生」
// 「「予約が無い」で種類が学生」）。
func (w *condWriter) andPhrase(x *vExpr, step bool) condPhrase {
	// 同じ整数の項目の、下の端と上の端の比べ方どうしは、主語をまとめる（「金額が1000以上50000以下」）
	if p, ok := w.rangeAnd(x, step); ok {
		return p
	}
	// 同じ主語の、範囲に入らない条件どうしは、主語を1つにする（「通る時刻が、夜の前半にも夜の後半にも入らない」）
	if s, ok := w.notInAll(x, step); ok {
		return condPhrase{s, endZu}
	}
	// 同じ主語の名前を付けた条件どうしは、主語を1つにする（「ナンバーが「…」を満たし「…」を満たさない」）
	if sa, pa, ok := w.ruleParts(x.a); ok {
		if sb, pb, ok := w.ruleParts(x.b); ok && sa == sb {
			end := endSu
			if x.b.kind == exNot {
				end = endZu
			}
			return condPhrase{sa + renyou(pa) + pb, end}
		}
	}
	part := func(y *vExpr) condPhrase {
		if y.kind == exAnd {
			return w.andPhrase(y, step)
		}
		return w.phrase(y, step)
	}
	a, b := part(x.a), part(x.b)
	return condPhrase{a.link() + b.text, b.end}
}

// and の両側が、同じ整数の項目（計算の式でない）か同じ一覧の件数と、定数か項目の比べ方で、片方が「以上」、もう片方が「以下」
// （定数の「より大きい」「より小さい」は、1つずらして「以上」「以下」にしたもの）なら、主語と「で」を1つにまとめた文
// （「金額が1000以上50000以下」「明細が1件以上3件以下」）。定数どうしが同じ値なら、その値だけを書く（「明細が3件」）。
// 同値パーティションの表の、項目の範囲の行と同じ形。式の構造で決める。
// 一覧の中の項目は、両側が all のときだけまとめる。any の2つは、別の要素が満たしてもよい。all は否定して
// 「…に、数が2より小さいか5より大きい明細が1件も無い」と書く。
// 「から…まで」は、端を含むかが文から決まらないので使わない（2026-12-29）。
func (w *condWriter) rangeAnd(x *vExpr, step bool) (condPhrase, bool) {
	a, b := x.a, x.b
	if a.kind != exCompare || b.kind != exCompare || a.quant != b.quant || a.quant == "any" {
		return condPhrase{}, false
	}
	simple := func(o vOperand) bool { return !o.count && len(o.terms) == 0 && o.arith == nil && o.str == nil }
	l := a.l
	plain := func(o vOperand) bool { return len(o.terms) == 0 && o.arith == nil && o.str == nil }
	if l.item < 0 || !plain(l) || b.l.item != l.item || b.l.count != l.count || !plain(b.l) || !simple(a.r) || !simple(b.r) {
		return condPhrase{}, false
	}
	it := &w.vl.items[l.item]
	if l.count && (a.r.item >= 0 || b.r.item >= 0) || !l.count && (it.kind != vInt || (it.parent >= 0) != (a.quant == "all")) {
		return condPhrase{}, false
	}
	// 入れる値の項目を主語に入れ替える比べ方（compare の step）は、まとめない
	if step && (w.isBy(a.r) || w.isBy(b.r)) && !w.isBy(l) {
		return condPhrase{}, false
	}
	oa, ra := constPred(it, l, a.r, a.op)
	ob, rb := constPred(it, l, b.r, b.op)
	var lo, hi vOperand
	switch {
	case oa == ">=" && ob == "<=":
		lo, hi = ra, rb
	case oa == "<=" && ob == ">=":
		lo, hi = rb, ra
	default:
		return condPhrase{}, false
	}
	inList := a.quant != ""
	subj, unit := w.operand(l, it, inList), ""
	if l.count {
		// 件数の文は「明細が3件」。主語に「の件数」を付けない
		subj, unit = it.name, "件"
	}
	same := lo.item < 0 && hi.item < 0 && lo.lit == hi.lit
	// 一覧と集合の all は、範囲の外のレコードが1件も無い、と書く（1件のレコードの否定の「より小さいか…より大きい」）
	if inList && it.parent >= 0 {
		out := w.boundPred(it, l, lo, "<") + "か" + w.boundPred(it, l, hi, ">")
		if same {
			out = comparePred("is not", w.operand(lo, it, inList), false, false)
		}
		set := &w.vl.items[it.parent]
		end := endNoun
		if same {
			end = endNai
		}
		what := condPhrase{join(subj, out, false, false), end}.attr() + set.elementNoun()
		return condPhrase{set.name + "に、" + what + "が1件も無い", endAdj}, true
	}
	pred := w.operand(lo, it, inList) + unit + "以上" + w.operand(hi, it, inList) + unit + "以下"
	switch {
	case same && l.count:
		pred = lo.lit + unit
	case same:
		pred = comparePred("is", w.operand(lo, it, inList), false, false)
	}
	return w.quantify(a, condPhrase{join(subj, pred, step && !inList && w.isBy(l), false), endNoun}), true
}

// 式が、下限が0以上の整数の項目だけでできているか。
func (w *condWriter) sumNonNegative(o vOperand) bool {
	if o.arith != nil || o.count || o.item < 0 || o.item >= int32(len(w.vl.items)) {
		return false
	}
	it := &w.vl.items[o.item]
	if it.kind != vInt || it.low == nil || it.low.item >= 0 || len(it.low.terms) > 0 {
		return false
	}
	v, msg := parseConst(it.low.lit, vInt, "")
	return msg == "" && v >= 0
}

// 整数の比べる側（項目、件数、整数の合計）と定数の比べ方を、端を含む形にする。
func (w *condWriter) closedPred(l, r vOperand, op string) (string, vOperand) {
	if a := l.arith; a != nil && a.op == 's' && w.intOperand(a.l) && len(l.terms) == 0 {
		return constPred(&vItem{kind: vInt}, vOperand{item: l.item}, r, op)
	}
	return constPred(w.own(l), l, r, op)
}

// 式が整数の値だけでできているか。
func (w *condWriter) intOperand(o vOperand) bool {
	switch {
	case o.arith != nil:
		return (o.arith.op == '+' || o.arith.op == '-' || o.arith.op == '*' || o.arith.op == 's') && w.intOperand(o.arith.l) && (o.arith.op == 's' || w.intOperand(o.arith.r))
	case o.count:
		return true
	case o.item >= 0:
		return w.vl.items[o.item].kind == vInt
	}
	_, err := strconv.ParseInt(o.lit, 10, 64)
	return err == nil
}

// 整数と定数の比べ方は、端を含む語で言う（「1以下」「6以上」）。
func (w *condWriter) boundPred(it *vItem, l, r vOperand, op string) string {
	op, r = constPred(it, l, r, op)
	if v, ok := w.pinned(l, r, op); ok {
		return v
	}
	return comparePred(op, w.operand(r, it, true), false, false)
}

// or の両側が、一覧か集合の同じ整数の項目の any で、片方が「より小さい」側、もう片方が「より大きい」側なら、1つの文にする
// （「明細に、数量が2より小さいか5より大きい明細が1件以上ある」）。all の範囲を否定した文と同じ形。
func (w *condWriter) rangeOr(x *vExpr) (condPhrase, bool) {
	a, b := x.a, x.b
	if a.kind != exCompare || b.kind != exCompare || a.quant != "any" || b.quant != "any" {
		return condPhrase{}, false
	}
	plain := func(o vOperand) bool { return !o.count && len(o.terms) == 0 && o.arith == nil && o.str == nil }
	l := a.l
	if l.item < 0 || !plain(l) || b.l.item != l.item || !plain(b.l) || !plain(a.r) || !plain(b.r) {
		return condPhrase{}, false
	}
	it := &w.vl.items[l.item]
	if it.parent < 0 || it.kind != vInt {
		return condPhrase{}, false
	}
	side := func(op string) int {
		switch op {
		case "<", "<=":
			return -1
		case ">", ">=":
			return 1
		}
		return 0
	}
	if side(a.op)*side(b.op) != -1 {
		return condPhrase{}, false
	}
	if side(a.op) == 1 {
		a, b = b, a
	}
	out := w.boundPred(it, l, a.r, a.op) + "か" + w.boundPred(it, l, b.r, b.op)
	set := &w.vl.items[it.parent]
	what := condPhrase{join(w.operand(l, it, true), out, false, false), endNoun}.attr() + set.elementNoun()
	return condPhrase{set.name + "に、" + what + "が1件以上ある", endRu}, true
}

// or の子の文。中の and は、前の条件の終わりの形でつなぐ（「本人確認が未確認で支払い金額が50001以上か、…」）。
// 手順の文の形（「支払い金額は、50000以下」）にしない。「か、」のあとに「は、」が続くと、区切りが読めない。
// 中の and を1つでも読点でつないだら、その子を「」で囲む（「「金額が上限より大きく、種類が学生」か、上限が0」）。
// 囲まないと、「か、」の読点と and の読点が並び、どこまでが or の片側かが読めない。「で」だけでつないだ子は囲まない
// （列挙の値の名前の「」と重なる。「「会員の種類が一般」で予約の件数が2以下か、…」）。
func (w *condWriter) orPart(x *vExpr) condPhrase {
	if x.kind == exAnd {
		p := w.andPhrase(x, false)
		if w.andComma(x) {
			// 囲んだあとは、名詞のように「で」でつなぐ（一覧の中でも「の」を付けない）
			return condPhrase{"「" + p.text + "」", endSame}
		}
		return p
	}
	return w.phrase(x, false)
}

// and の文（andPhrase）が、条件のあいだを読点でつなぐか。つなぎ方は、前の条件の終わりの形（condPhrase.link）で決まる。
func (w *condWriter) andComma(x *vExpr) bool {
	if _, ok := w.notInAll(x, false); ok {
		return false
	}
	if sa, _, ok := w.ruleParts(x.a); ok {
		if sb, _, ok := w.ruleParts(x.b); ok && sa == sb {
			return false
		}
	}
	if x.a.kind == exAnd && w.andComma(x.a) || x.b.kind == exAnd && w.andComma(x.b) {
		return true
	}
	var a condPhrase
	if x.a.kind == exAnd {
		a = w.andPhrase(x.a, false)
	} else {
		a = w.phrase(x.a, false)
	}
	switch a.end {
	case endAdj, endNai, endZu, endRu, endSu:
		return true
	}
	return false
}

// or の子が全部、同じ主語（一覧の外の項目そのもの）と定数の比べ方なら、主語を1つにした文（「チャージ金額が999以下か、50001以上」）。
// 主語に読点が付く形（項目どうしの比べ方、計算の式）と、件数や一覧の中の比べ方は、まとめない。
func (w *condWriter) sameSubjectOr(ds []*vExpr) (condPhrase, bool) {
	subj := ""
	var preds []string
	var last condPhrase
	for i, d := range ds {
		if d.kind != exCompare || d.quant != "" || d.l.item < 0 || d.l.count || len(d.l.terms) > 0 || d.l.arith != nil ||
			d.r.item >= 0 || d.r.arith != nil || len(d.r.terms) > 0 {
			return condPhrase{}, false
		}
		last = w.compare(d, false)
		t := last.text
		s := w.operand(d.l, w.item(d.l), false) + "が"
		if !strings.HasPrefix(t, s) || strings.HasPrefix(t, s+"、") || i > 0 && s != subj {
			return condPhrase{}, false
		}
		subj = s
		preds = append(preds, strings.TrimPrefix(t, s))
	}
	return condPhrase{subj + strings.Join(preds, "か、"), last.end}, true
}

func (w *condWriter) isBy(o vOperand) bool {
	it := w.item(o)
	return it != nil && it.src == srcBy
}

func (w *condWriter) compare(x *vExpr, step bool) condPhrase {
	l, r, op := x.l, x.r, x.op
	// 入れる値の項目を主語にする
	if step && !w.isBy(l) && w.isBy(r) {
		l, r, op = r, l, flipOp[op]
	}
	inList := x.quant != ""
	of := w.item(l)
	op, r = w.closedPred(l, r, op)
	// 件数の比べ方は「明細が0件」「明細が1件以上」
	if l.count && r.item < 0 && len(l.terms) == 0 {
		subj := w.vl.items[l.item].name
		n := r.lit
		pred := map[string]string{"is": n + "件", "is not": n + "件ではない", "<": n + "件より少ない", "<=": n + "件以下", ">": n + "件より多い", ">=": n + "件以上"}[op]
		end := map[string]endKind{"is": endNoun, "is not": endNai, "<": endAdj, "<=": endNoun, ">": endAdj, ">=": endNoun}[op]
		atLeast := op == ">="
		if v, err := strconv.ParseInt(n, 10, 64); err == nil {
			if e, ok := w.vl.countAtEnd(l.item, op, v); ok {
				pred, end, atLeast = fmt.Sprintf("%d件", e), endNoun, false
			}
		}
		// 0件は有無で言う。件数の下限（「1件以上ある」「2件以上ある」）は、どれも「ある」を付ける（2026-12-31）
		switch {
		case pred == "0件":
			pred, end = "1件も無い", endAdj
		case pred == "0件ではない":
			pred, end = "1件以上ある", endRu
		case atLeast:
			pred, end = pred+"ある", endRu
		}
		return condPhrase{join(subj, pred, step && w.isBy(l), false), end}
	}
	// 範囲の端と同じでない、は不等式で書く（範囲が 0..使える回数 の「使える回数と同じではない」は「使える回数より小さい」）
	if op == "is not" && !inList {
		op = w.notAtEnd(l, r)
	}
	op, r = w.closedPred(l, r, op)
	subj := w.operand(l, of, inList)
	// 範囲の端と合わせて1つの値に決まる比べ方は、その値で書く（範囲が0以上の項目の「1より小さい」は「0」）
	// 一覧と集合の中の項目も同じ（「数量が1か6以上の明細」）
	if v, ok := w.pinned(l, r, op); ok {
		return w.quantify(x, condPhrase{join(subj, v, step && !inList && w.isBy(l), false), endNoun})
	}
	rhs := w.operand(r, of, inList)
	// 一覧の中の項目は、その項目の型で書く（日付なら「今日と同じか後」）
	kof := of
	if l.item >= 0 && !l.count && w.vl.items[l.item].parent >= 0 {
		kof = &w.vl.items[l.item]
	}
	timeKind := kof != nil && (kof.kind == vMonth || kof.kind == vDate || kof.kind == vTime || kof.kind == vDatetime)
	isItem := r.item >= 0 || r.arith != nil
	// 一覧の中の比べ方は、あとに「明細がある」が続くので、読点を打たない
	s := join(subj, comparePred(op, rhs, timeKind, isItem), step && !inList && w.isBy(l), !inList && (isItem || len(l.terms) > 0 || l.arith != nil))
	return w.quantify(x, condPhrase{s, compareEnd(op, timeKind, isItem)})
}

// is not の相手が、左の整数の項目の範囲の端と同じなら、不等式の向き。違えば "is not" のまま。
func (w *condWriter) notAtEnd(l, r vOperand) string {
	if l.item < 0 || l.count || len(l.terms) > 0 || l.arith != nil || r.arith != nil || r.str != nil || len(r.terms) > 0 {
		return "is not"
	}
	it := &w.vl.items[l.item]
	if it.kind != vInt || it.parent >= 0 {
		return "is not"
	}
	same := func(end *vOperand) bool {
		if end == nil || len(end.terms) > 0 || end.arith != nil {
			return false
		}
		if end.item >= 0 || r.item >= 0 {
			return end.item == r.item && !r.count && !end.count
		}
		a, m1 := parseConst(end.lit, vInt, "")
		b, m2 := parseConst(r.lit, vInt, "")
		return m1 == "" && m2 == "" && a == b
	}
	switch {
	case same(it.high):
		return "<"
	case same(it.low):
		return ">"
	}
	return "is not"
}

// 整数の項目と定数の比べ方が、項目の範囲の端と合わせて1つの値に決まるなら、その値。
func (w *condWriter) pinned(l, r vOperand, op string) (string, bool) {
	it := w.own(l)
	// 下限が0以上の整数の項目の合計は、下限が0（件数が0なら合計は0）。上限は持たない
	if a := l.arith; a != nil && a.op == 's' && w.sumNonNegative(a.l) && len(l.terms) == 0 {
		it = &vItem{kind: vInt, low: &vOperand{item: -1, lit: "0"}}
	}
	if it == nil || it.kind != vInt || l.count || len(l.terms) > 0 || r.item >= 0 || r.str != nil || len(r.terms) > 0 {
		return "", false
	}
	c, msg := parseConst(r.lit, vInt, "")
	if msg != "" {
		return "", false
	}
	end := func(o *vOperand) (int64, bool) {
		if o == nil || o.item >= 0 || len(o.terms) > 0 {
			return 0, false
		}
		v, msg := parseConst(o.lit, vInt, "")
		return v, msg == ""
	}
	if lo, ok := end(it.low); ok && (op == "<" && c-1 == lo || op == "<=" && c == lo) {
		return fmt.Sprint(lo), true
	}
	if hi, ok := end(it.high); ok && (op == ">" && c+1 == hi || op == ">=" && c == hi) {
		return fmt.Sprint(hi), true
	}
	return "", false
}

// any と all の文。一覧（many）とレコードの集合（条件で選ぶ given と関連端）は、「…に、数が在庫数より大きい明細が1件以上ある」。
// all は、比べ方を否定して「…に、…が1件も無い」と書く。
// any は、比べた文の終わりの形で「の」を付けるかを決める（「今日より前の明細が1件以上ある」「数が3より大きい明細が1件以上ある」）。
func (w *condWriter) quantify(x *vExpr, p condPhrase) condPhrase {
	if x.quant == "" || x.l.item < 0 {
		return p
	}
	it := &w.vl.items[x.l.item]
	if it.parent < 0 {
		return p
	}
	set := &w.vl.items[it.parent]
	what := p.attr() + set.elementNoun()
	switch {
	case x.quant == "any" && w.none:
		w.none = false
		return condPhrase{set.name + "に、" + what + "が1件も無い", endAdj}
	case x.quant == "any":
		return condPhrase{set.name + "に、" + what + "が1件以上ある", endRu}
	}
	if neg := w.vl.negExpr(x); neg.kind != exNot {
		w.none = true
		return w.phrase(neg, false)
	}
	return condPhrase{"全部の" + set.name + "で" + p.text, p.end}
}

func (w *condWriter) enum(x *vExpr, step bool) condPhrase {
	it := &w.vl.items[x.l.item]
	var vals []string
	var descs []string
	for i, v := range it.enum {
		if x.set&(1<<uint(i)) != 0 {
			vals = append(vals, v)
			descs = append(descs, enumDescribe(it, i))
		}
	}
	// 値の describe があれば、それで書く
	if len(vals) == 1 && descs[0] != "" {
		return w.quantify(x, condPhrase{descs[0], endAuthor})
	}
	subj := w.name(x.l, x.quant != "")
	return w.quantify(x, condPhrase{join(subj, strings.Join(vals, "か"), step && x.quant == "" && w.isBy(x.l), false), endAuthor})
}

// 列挙の値 i の describe。無ければ ""。
func enumDescribe(it *vItem, i int) string {
	if it.decl == nil || it.decl.Type == nil || i >= len(it.decl.Type.Enum) {
		return ""
	}
	for _, d := range it.decl.Type.Enum[i].Items {
		if ds, ok := d.(*syntax.Describe); ok {
			return ds.Text
		}
	}
	return ""
}

// rule の呼び出し。「ナンバーが「1桁から4桁の数字」を満たす」。describe が無ければ、rule の名前を鉤括弧で囲む。
func (w *condWriter) rule(x *vExpr) string {
	s, p, _ := w.ruleParts(x)
	return s + p
}

// 名前を付けた条件（rule）と、その否定の、主語（「ナンバーが」）と述語（「「…」を満たす」「「…」を満たさない」）。
// describe の文を鉤括弧で囲む。引数が2つ以上なら「AとBが」。rule でもその否定でもなければ ok が偽。
func (w *condWriter) ruleParts(x *vExpr) (subj, pred string, ok bool) {
	neg := false
	if x.kind == exNot && x.a.kind == exRule {
		x, neg = x.a, true
	}
	if x.kind != exRule || x.rule < 0 || int(x.rule) >= len(w.vl.rules) {
		return "", "", false
	}
	rl := w.vl.rules[x.rule]
	text := rl.decl.Name
	for _, d := range rl.decl.Items {
		if ds, ok := d.(*syntax.Describe); ok {
			text = ds.Text
		}
	}
	var args []string
	for _, a := range x.args {
		args = append(args, w.operand(a, nil, false))
	}
	if len(args) > 0 {
		subj = strings.Join(args, "と") + "が"
	}
	pred = "「" + text + "」を満たす"
	if neg {
		pred = "「" + text + "」を満たさない"
	}
	return subj, pred, true
}

// 述語を、文をつなぐ形にする（「満たす」は「満たし」、「満たさない」は「満たさず」）。
func renyou(pred string) string {
	if strings.HasSuffix(pred, "満たさない") {
		return strings.TrimSuffix(pred, "満たさない") + "満たさず"
	}
	return strings.TrimSuffix(pred, "満たす") + "満たし"
}

// 値から見て起きないテストケースに足す、事前条件の文。経路のテスト条件が両立しなければ、両立しない分岐の組を文にする。
// 両立すれば ""。テストケースは消さない（番号が値の層の前と後で変わらず、起きないことをレビューする人が読める）。
func (m *Model) unreachableText(sq sequence, p keptPath) string {
	vl := m.vals
	if vl == nil || vl.all == nil {
		return ""
	}
	hits, _, _ := m.pathHitsOf(m.newPathMaps(), &sq, &p)
	if len(hits) == 0 {
		return ""
	}
	// 文は、分岐の並びと、読んだ state の値だけで決まる。同じ鍵の経路は、1回だけ解く（検証のモードでは、解き直して比べる）
	pins := m.statePins(&sq, &p)
	var kb strings.Builder
	for _, h := range hits {
		fmt.Fprintf(&kb, "%d.%d.%d.%d,", h.point, h.dests, h.sub, h.shift)
	}
	for _, pn := range pins {
		fmt.Fprintf(&kb, "p%d.%d,", pn.item, pn.set)
	}
	key := kb.String()
	if v, ok := m.unreachMemo.Load(key); ok {
		if verifyGraphMemo {
			if got := m.unreachableTextOf(hits, pins, &p); got != v.(string) {
				panic(fmt.Sprintf("unreachableText: the memo %q differs from %q for %s", v, got, key))
			}
		}
		return v.(string)
	}
	t := m.unreachableTextOf(hits, pins, &p)
	m.unreachMemo.Store(key, t)
	return t
}

// unreachableText の本体。hits は経路の分岐の並び、pins は読んだ state の値、p は文に state の値を書くための経路。
func (m *Model) unreachableTextOf(hits []pathHit, pins []vPin, p *keptPath) string {
	vl := m.vals
	k := &vChecker{vl: vl, b: vl.all}
	conds := make([][]vDestCond, len(vl.points))
	for _, h := range hits {
		if conds[h.point] == nil {
			conds[h.point] = k.conds(vl.points[h.point])
		}
	}
	f, bad := k.pathFormula(hits, conds), k.hitsBad(hits)
	if f == nil {
		return ""
	}
	// 経路が読んだ state の値も、assume と一緒に効かせる（check の到達の検査と同じ材料）
	var texts []string
	pn := k.pinNode(pins)
	if k.solve(k.withAssumes(f)).status != solveUnsat {
		if pn == nil || k.solve(k.withAssumes(fAndOf(f, pn))).status != solveUnsat {
			return ""
		}
		texts = m.pinnedStateTexts(k, p)
	} else {
		// 入れる値の範囲の1つ外の値でだけ入る分岐（1..大きさの上限 の項目で「大きさの上限より大きい」）は、起きる。
		// check の到達の検査（solveOutside）と、テストデータの行と同じ扱い
		g := f
		if pn != nil {
			g = fAndOf(f, pn)
		}
		if _, ok := k.solveOutside(g); ok {
			return ""
		}
	}
	for _, h := range k.conflictHits(hits, conds) {
		pt := vl.points[h.point]
		x := m.destExpr(pt, firstBit(h.dests))
		if x == nil {
			continue
		}
		by := vl
		if h.shift != 0 {
			by = vl.earlyLayer(vl.subs.shiftsAt(h.shift))
		}
		by, lead := by.writerFor(exprItems(x, nil))
		text := lead + (&condWriter{vl: by}).sentence(x, false)
		if h.sub != 0 {
			// 作成の値を読む条件は、事前条件と同じく置き換える。言うことが無くなる条件は、そのままの文にする
			ars := vl.subs.at(h.sub)
			prior := make([]*vAfter, len(ars))
			for i, ar := range ars {
				prior[i] = vl.blocks[ar.block].afters[ar.idx]
			}
			if t, ok := m.bornText(prior, condText{text: text, expr: x, reads: vl.readsOf(x)}); ok {
				text = t.text
			}
		}
		texts = append(texts, text)
	}
	why := ""
	if bad != nil {
		why = "。" + m.badAfterText(*bad)
	}
	if len(texts) == 0 {
		return "実行不可能" + strings.TrimPrefix(why, "。")
	}
	if len(texts) == 1 {
		return "実行不可能（「" + texts[0] + "」は成り立たない" + why + "）"
	}
	// 条件ごとに「」で囲み、どこまでが1つの条件かを文から読めるようにする
	return "実行不可能（「" + strings.Join(texts, "」と「") + "」は両立しない" + why + "）"
}

// 同じ操作の中で値を変えたが、式で表せない after の文（テスト仕様書の「実行不可能」に添える）。
func (m *Model) badAfterText(ar afterRef) string {
	a := m.vals.blocks[ar.block].afters[ar.idx]
	return "「" + m.afterLabel(a) + "」のあとの値は、式で表せないので、操作の前の値で読んだ"
}

// after を書いた呼び出しの名前（entry か operation の describe。無ければ名前）。
func (m *Model) afterLabel(a *vAfter) string {
	label := a.call[1]
	if sys := m.Systems[a.call[0]]; sys != nil {
		if e := sys.Entries[a.call[1]]; e != nil {
			if d := describeIn(e.Body); d != "" {
				label = d
			}
		} else if op := sys.Operations[a.call[1]]; op != nil {
			if d := describeIn(op.Items); d != "" {
				label = d
			}
		}
	}
	return label
}

// 経路が読んだ state の値のうち、assume が読むものの文（describe）。キーの順。
func (m *Model) pinnedStateTexts(k *vChecker, p *keptPath) []string {
	vl := m.vals
	keys := make([]string, 0, len(p.origin))
	for key := range p.origin {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		fv := p.vars[key]
		if fv == nil {
			continue
		}
		id, ok := vl.stateOf[fv.st]
		if !ok || k.pinNode([]vPin{{item: id, set: 1}}) == nil {
			continue
		}
		var ds []string
		for v := range p.origin[key] {
			if v >= 0 && v < len(fv.st.Values) {
				d := describeOf(fv.st.Values[v])
				if d == "" {
					d = fv.st.Values[v].Name
				}
				ds = append(ds, d)
			}
		}
		sort.Strings(ds)
		if len(ds) > 0 {
			out = append(out, strings.Join(ds, "か、"))
		}
	}
	return out
}

// 整数と定数の「より小さい」「より大きい」は、定数をそのまま言う（「1より小さい」は「0以下」、「0より大きい」は「1以上」）。
func constPred(of *vItem, l, r vOperand, op string) (string, vOperand) {
	if op == "<" || op == ">" {
		if of != nil && (of.kind == vInt || l.count) && len(l.terms) == 0 && l.arith == nil && r.item < 0 && r.arith == nil && len(r.terms) == 0 && r.str == nil {
			if v, err := strconv.ParseInt(r.lit, 10, 64); err == nil {
				if op == "<" {
					op, v = "<=", v-1
				} else {
					op, v = ">=", v+1
				}
				r.lit = strconv.FormatInt(v, 10)
				// 件数は負にならない。「0件以下」は「0件」
				if l.count && op == "<=" && v == 0 {
					op = "is"
				}
			}
		}
	}
	return op, r
}

// 件数の比較「件数 op n」が、項目の件数の範囲の端と同じになるなら、その端の件数。下の端は書いていなければ0
// （「0件以下」は「0件」、範囲 1..3 の「1件以下」は「1件」、「3件以上」は「3件」）。
func (vl *valueLayer) countAtEnd(item int32, op string, n int64) (int64, bool) {
	it := &vl.items[item]
	constEnd := func(o *vOperand) (int64, bool) {
		if o == nil || o.item >= 0 || len(o.terms) > 0 {
			return 0, false
		}
		v, err := strconv.ParseInt(o.lit, 10, 64)
		return v, err == nil
	}
	lo, hasLo := int64(0), true
	if it.low != nil {
		lo, hasLo = constEnd(it.low)
	}
	hi, hasHi := constEnd(it.high)
	switch {
	case hasLo && (op == "<=" && n == lo || op == "<" && n-1 == lo):
		return lo, true
	case hasHi && (op == ">=" && n == hi || op == ">" && n+1 == hi):
		return hi, true
	}
	return 0, false
}
