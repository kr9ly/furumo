package model

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テスト条件を解く。
//
// 条件の式は、否定を葉まで押し下げた木（fNode）に直してから、場合分けの探索（タブロー）で、
// 成り立つ値があるかを調べる。葉は次の4種類。
//   - 差の制約 x - y <= c。整数、月、日、時刻、日時、順序のある列挙、一覧の件数は、どれも整数として扱う
//   - 列挙: 項目の値が集合に入る
//   - 中身の分からない条件: rule の中身を書いていないもの、正規表現（まだ解かない）、文字列どうしの比較。真か偽の変数
//   - 一覧: any と all。要素の写しを作って、差の制約に直す
//
// 探索は、葉と and を先に読み、or は最後に、選択肢の少ないものから分ける。葉を足すたびに、
// 決めた葉の組が矛盾しないかを調べ、矛盾すれば戻る。値の組を並べることはしない。
// 手数に上限を置き、超えたら、通ったことにせず、解けなかったと報告する。

// 探索の手数の上限。1つの式あたり。
const maxSolveSteps = 100000

// 一覧の要素の写しの上限。
const maxCopies = 8

// 差の制約の行列の変数の上限。
const maxDBMVars = 256

// 変数の参照。item が -1 なら0（定数の基準）。copy は一覧の要素の写しの番号（一覧の中の項目だけ）。
type vref struct {
	item  int32
	copy  int16
	count bool
	// 手順をまたぐ値の時点（valtime.go）。ユースケースのトリガーが読む値が0、前の手順は負。いつもは0
	at int8
}

var zeroRef = vref{item: -1}

type litKind uint8

const (
	lDiff   litKind = iota // x - y <= c
	lEnum                  // x ∈ set
	lOpaque                // 中身の分からない条件が、pos のとき成り立つ
	lQuant                 // all Q（all が真）か any Q
)

type lit struct {
	kind litKind
	x, y vref
	c    int64
	set  uint64
	key  opaqueKey
	pos  bool
	all  bool
	q    *fNode  // lQuant: 要素についての条件
	many int32   // lQuant: 一覧の項目の番号
	req  *fNode  // lOpaque: 真のときに成り立つ前提（rule の requires）。無ければnil
	ops  []int32 // lDiff: x か y が補助の項目のとき、たどれる元の項目（valarith.go）。ほかはnil
	// lDiff: 同じ操作の中の after を代入して作った葉なら、代入の前の葉の番号（subTable.provs。valsubst.go）。0なら代入していない
	sub int32
	// sub があれば、値を変えた after（ブロックの番号<<16 | after の番号）+1。点の鍵を、代入しない葉と分ける
	subAt int32
}

// 中身の分からない条件の鍵。kind: 0=rule、1=正規表現、2=文字列の等しさ、3=文字列と定数の等しさ、4=2件が同じレコードだという目印（samePair）。
const opaqueSame = 4

type opaqueKey struct {
	kind uint8
	a    int32
	b    int32
	c    int32
	d    int32
}

type fOp uint8

const (
	fAnd fOp = iota
	fOr
	fLit
	fTrue
	fFalse
)

type fNode struct {
	op   fOp
	kids []*fNode
	lit  lit
}

var (
	nTrue  = &fNode{op: fTrue}
	nFalse = &fNode{op: fFalse}
)

func fAndOf(kids ...*fNode) *fNode {
	var out []*fNode
	for _, k := range kids {
		switch k.op {
		case fTrue:
			continue
		case fFalse:
			return nFalse
		case fAnd:
			out = append(out, k.kids...)
			continue
		}
		out = append(out, k)
	}
	switch len(out) {
	case 0:
		return nTrue
	case 1:
		return out[0]
	}
	return &fNode{op: fAnd, kids: out}
}

func fOrOf(kids ...*fNode) *fNode {
	var out []*fNode
	for _, k := range kids {
		switch k.op {
		case fFalse:
			continue
		case fTrue:
			return nTrue
		case fOr:
			out = append(out, k.kids...)
			continue
		}
		out = append(out, k)
	}
	switch len(out) {
	case 0:
		return nFalse
	case 1:
		return out[0]
	}
	return &fNode{op: fOr, kids: out}
}

func leaf(l lit) *fNode { return &fNode{op: fLit, lit: l} }

// 葉の否定。
func negLit(l lit, b *vBlock) lit {
	switch l.kind {
	case lDiff:
		// x - y <= c の否定は y - x <= -c - 1（整数）
		return lit{kind: lDiff, x: l.y, y: l.x, c: -l.c - 1, ops: l.ops}
	case lEnum:
		n := len(b.items[l.x.item].enum)
		all := uint64(1)<<uint(n) - 1
		if n >= 64 {
			all = ^uint64(0)
		}
		l.set = all &^ l.set
		return l
	case lOpaque:
		l.pos = !l.pos
		return l
	case lQuant:
		// all Q の否定は any ¬Q、any Q の否定は all ¬Q
		l.all = !l.all
		l.q = negNode(l.q, b)
		return l
	}
	return l
}

func negNode(n *fNode, b *vBlock) *fNode {
	switch n.op {
	case fTrue:
		return nFalse
	case fFalse:
		return nTrue
	case fLit:
		return leaf(negLit(n.lit, b))
	case fAnd:
		var ks []*fNode
		for _, k := range n.kids {
			ks = append(ks, negNode(k, b))
		}
		return fOrOf(ks...)
	}
	var ks []*fNode
	for _, k := range n.kids {
		ks = append(ks, negNode(k, b))
	}
	return fAndOf(ks...)
}

// 式を葉の木に直すときの、型の誤りなど。検査の文にする。
type compileErr struct{ msg string }

// 式を、葉の木に直す。名前の解決で作った vExpr を読む。
type compiler struct {
	b    *vBlock
	errs []string
	// rule の中身を展開しているあいだの、引数から項の対応
	args []vOperand
	// 展開の深さ。rule が自分を呼ぶ形を止める
	depth int
	// any と all の中を読んでいるとき 1
	inQuant int
	// 項目で割る割り算の、割る項（valarith.go の divForm が足す）。行ごとに、0になりうるかを調べる
	divisors []vOperand
	// 一覧の合計の補助の項目を作っているあいだの、一覧の番号（auxOf が読む）。ほかは -1
	sumMany int32
	// いま読んでいる行と、展開している rule。正規表現を最初に書いた位置を覚えるため
	at   syntax.Item
	rule *vRule
}

// 順序のある列挙の値の集合を、値の番号の区間の or に直す。順序のある列挙は、整数として解くため。
func orderedSet(x vref, set uint64, n int) *fNode {
	var ks []*fNode
	for i := 0; i < n; {
		if set&(1<<uint(i)) == 0 {
			i++
			continue
		}
		j := i
		for j+1 < n && set&(1<<uint(j+1)) != 0 {
			j++
		}
		var parts []*fNode
		if i > 0 {
			parts = append(parts, leaf(lit{kind: lDiff, x: zeroRef, y: x, c: -int64(i)}))
		}
		if j < n-1 {
			parts = append(parts, leaf(lit{kind: lDiff, x: x, y: zeroRef, c: int64(j)}))
		}
		ks = append(ks, fAndOf(parts...))
		i = j + 1
	}
	return fOrOf(ks...)
}

func (c *compiler) errf(format string, a ...any) {
	c.errs = append(c.errs, fmt.Sprintf(format, a...))
}

// 項が指す項目。rule の引数なら、渡された項に置き換える。
func (c *compiler) resolveArg(o vOperand) vOperand {
	if o.arith != nil && c.args != nil {
		a := *o.arith
		a.l, a.r = c.resolveArg(a.l), c.resolveArg(a.r)
		o.arith = &a
		return o
	}
	if o.item <= -2 && c.args != nil {
		i := int(-2 - o.item)
		if i < len(c.args) {
			a := c.args[i]
			a.terms = append(append([]syntaxTerm{}, a.terms...), o.terms...)
			return a
		}
	}
	return o
}

func (c *compiler) itemOf(o vOperand) *vItem {
	if o.item >= 0 && int(o.item) < len(c.b.items) {
		return &c.b.items[o.item]
	}
	return nil
}

// 順序の無い列挙の項目どうしの is と is not。同じ値の組を並べた式にする（値の名前で合わせる）。
// ほかの形（順序のある列挙、一覧の中の項目、定数との比較）は nil。
func (c *compiler) sameEnum(op string, l, r vOperand) *fNode {
	a, b := c.itemOf(l), c.itemOf(r)
	if a == nil || b == nil || a.kind != vEnum || b.kind != vEnum || a.ordered || b.ordered ||
		a.parent >= 0 || b.parent >= 0 || l.count || r.count || len(l.terms) > 0 || len(r.terms) > 0 || op != "is" && op != "is not" {
		return nil
	}
	one := func(o vOperand, i int) *fNode { return c.node(&vExpr{kind: exEnum, l: o, set: 1 << i}) }
	var pairs []*fNode
	for i, name := range a.enum {
		j := indexOf(b.enum, name)
		switch {
		case op == "is" && j >= 0:
			pairs = append(pairs, fAndOf(one(l, i), one(r, j)))
		case op == "is not" && j >= 0:
			// 左がこの値なら、右はこの値でない
			pairs = append(pairs, fAndOf(one(l, i), c.node(&vExpr{kind: exEnum, l: r, set: (1<<len(b.enum) - 1) &^ (1 << j)})))
		case op == "is not":
			pairs = append(pairs, one(l, i))
		}
	}
	return fOrOf(pairs...)
}

// 項の型。定数だけなら、もう片方の型を使う。
func (c *compiler) kindOf(o vOperand) (vKind, string, bool) {
	if it := c.itemOf(o); it != nil {
		if o.count {
			return vInt, "", true
		}
		return it.kind, it.unit, true
	}
	return 0, "", false
}

// 定数の項を、型に合わせた整数に直す。
func (c *compiler) constValue(o vOperand, k vKind, unit string) (int64, bool) {
	if o.str != nil {
		c.errf("%q is a string. it can be compared with a text item only", *o.str)
		return 0, false
	}
	v, err := parseConst(o.lit, k, unit)
	if err != "" {
		c.errf("%s", err)
		return 0, false
	}
	return v, true
}

// 足し引きの定数を、型の最小の単位の整数に直す。
func (c *compiler) termsValue(ts []syntaxTerm, k vKind, unit string, what string) (int64, bool) {
	var sum int64
	for _, t := range ts {
		n, err := termValue(t, k, unit)
		if err != "" {
			c.errf("%s: %s", what, err)
			return 0, false
		}
		sum += n
	}
	return sum, true
}

// 比べる式を、差の制約の葉に直す。l op r。
func (c *compiler) compare(op string, l, r vOperand, quant string) *fNode {
	l, r = c.resolveArg(l), c.resolveArg(r)
	if l.arith != nil || r.arith != nil {
		return c.arithCompare(op, l, r, quant)
	}
	lk, lu, lok := c.kindOf(l)
	rk, ru, rok := c.kindOf(r)
	if !lok && !rok {
		c.errf("a condition compares an item with something. both sides are constants")
		return nTrue
	}
	for _, o := range []vOperand{l, r} {
		if it := c.itemOf(o); it != nil && it.parent >= 0 && quant == "" {
			c.errf("%q is an item of many %q. compare it with any or all", it.name, c.b.items[it.parent].name)
			return nTrue
		}
	}
	k, u := lk, lu
	if !lok {
		k, u = rk, ru
	}
	if lok && rok && lk == vEnum && !sameStrings(c.itemOf(l).enum, c.itemOf(r).enum) {
		c.errf("%q and %q are different enumerations. they cannot be compared", c.name(l), c.name(r))
		return nTrue
	}
	if lok && rok && (lk != rk || lu != ru) {
		c.errf("%q is %s and %q is %s. they cannot be compared", c.name(l), kindName(lk, lu), c.name(r), kindName(rk, ru))
		return nTrue
	}
	switch k {
	case vText:
		if quant != "" {
			c.errf("%s compares a text item inside a many. text items inside a many are compared without any or all only in rules", quant)
			return nTrue
		}
		return c.textCompare(op, l, r)
	case vEnum:
		it := c.itemOf(l)
		if f := c.sameEnum(op, l, r); f != nil {
			return f
		}
		if it == nil || !it.ordered {
			c.errf("an enumeration is compared with is or is not")
			return nTrue
		}
	case vMany:
		c.errf("%q is a many. compare count %s, or its items with any or all", c.name(l), c.name(l))
		return nTrue
	}
	// x + a op y + b  →  x - y op b - a
	var a, bb int64
	x, y := zeroRef, zeroRef
	if lok {
		x = vref{item: l.item, count: l.count}
	} else {
		v, ok := c.constValue(l, k, u)
		if !ok {
			return nTrue
		}
		a = v
	}
	if rok {
		y = vref{item: r.item, count: r.count}
	} else {
		v, ok := c.constValue(r, k, u)
		if !ok {
			return nTrue
		}
		bb = v
	}
	ta, ok1 := c.termsValue(l.terms, k, u, c.name(l))
	tb, ok2 := c.termsValue(r.terms, k, u, c.name(r))
	if !ok1 || !ok2 {
		return nTrue
	}
	a += ta
	bb += tb
	d := bb - a
	le := func(x, y vref, c int64) *fNode { return leaf(lit{kind: lDiff, x: x, y: y, c: c}) }
	switch op {
	case "<=":
		return le(x, y, d)
	case "<":
		return le(x, y, d-1)
	case ">=":
		return le(y, x, -d)
	case ">":
		return le(y, x, -d-1)
	case "is":
		return fAndOf(le(x, y, d), le(y, x, -d))
	case "is not":
		return fOrOf(le(x, y, d-1), le(y, x, -d-1))
	}
	c.errf("unknown comparison %q", op)
	return nTrue
}

// 文字列どうしか、文字列と定数の比較。いまは、中身の分からない条件として扱う。
func (c *compiler) textCompare(op string, l, r vOperand) *fNode {
	var key opaqueKey
	switch {
	case l.item >= 0 && r.item >= 0:
		a, b := l.item, r.item
		if a > b {
			a, b = b, a
		}
		key = opaqueKey{kind: 2, a: a, b: b}
	case l.item >= 0 && r.str != nil:
		key = opaqueKey{kind: 3, a: l.item, b: c.b.internConst(*r.str)}
	case r.item >= 0 && l.str != nil:
		key = opaqueKey{kind: 3, a: r.item, b: c.b.internConst(*l.str)}
	default:
		c.errf("a text item is compared with a text item or a string")
		return nTrue
	}
	switch op {
	case "is":
		return leaf(lit{kind: lOpaque, key: key, pos: true})
	case "is not":
		return leaf(lit{kind: lOpaque, key: key, pos: false})
	}
	c.errf("a text item is compared with is or is not")
	return nTrue
}

func (c *compiler) name(o vOperand) string {
	if it := c.itemOf(o); it != nil {
		if o.count {
			return "count " + it.name
		}
		return it.name
	}
	if o.str != nil {
		return strconv.Quote(*o.str)
	}
	if o.arith != nil && o.arith.rounds() {
		return roundName(o.arith.op) + "(" + c.name(o.arith.l) + ")"
	}
	if o.arith != nil {
		return c.name(o.arith.l) + " " + string(o.arith.op) + " " + c.name(o.arith.r)
	}
	return o.lit
}

// vExpr を葉の木に直す。否定は、葉まで押し下げる。
func (c *compiler) node(e *vExpr) *fNode {
	if e == nil {
		return nTrue
	}
	switch e.kind {
	case exAnd:
		return fAndOf(c.node(e.a), c.node(e.b))
	case exOr:
		return fOrOf(c.node(e.a), c.node(e.b))
	case exImplies:
		return fOrOf(negNode(c.node(e.a), c.b), c.node(e.b))
	case exNot:
		return negNode(c.node(e.a), c.b)
	case exEnum:
		l := c.resolveArg(e.l)
		it := c.itemOf(l)
		if it == nil {
			return nTrue
		}
		if e.quant != "" {
			if it.parent < 0 {
				c.errf("%s is written before a comparison of an item inside a many", e.quant)
				return nTrue
			}
			inner := *e
			inner.quant = ""
			c.inQuant++
			q := c.node(&inner)
			c.inQuant--
			return leaf(lit{kind: lQuant, all: e.quant == "all", q: q, many: it.parent})
		}
		if it.parent >= 0 && c.inQuant == 0 {
			c.errf("%q is an item of many %q. compare it with any or all", it.name, c.b.items[it.parent].name)
			return nTrue
		}
		if it.ordered {
			return orderedSet(vref{item: l.item}, e.set, len(it.enum))
		}
		return leaf(lit{kind: lEnum, x: vref{item: l.item}, set: e.set})
	case exCompare:
		if e.quant != "" {
			return c.quant(e)
		}
		return c.compare(e.op, e.l, e.r, "")
	case exMatches:
		l := c.resolveArg(e.l)
		if it := c.itemOf(l); it == nil || it.kind != vText {
			c.errf("matches is written after a text item")
			return nTrue
		}
		id := c.b.intern(e.pattern)
		c.b.markPattern(id, c.at, c.rule)
		return leaf(lit{kind: lOpaque, key: opaqueKey{kind: 1, a: l.item, b: id}, pos: true})
	case exIn:
		if e.rng < 0 {
			return nTrue
		}
		rg := c.b.ranges[e.rng]
		x := c.resolveArg(e.l)
		hiOp := "<="
		if rg.decl.Exclusive {
			hiOp = "<"
		}
		in := fAndOf(c.compare(">=", x, rg.low, ""), c.compare(hiOp, x, rg.high, ""))
		if e.not {
			return negNode(in, c.b)
		}
		return in
	case exRule:
		if e.rule < 0 {
			return nTrue
		}
		rl := c.b.rules[e.rule]
		var args []vOperand
		for _, a := range e.args {
			args = append(args, c.resolveArg(a))
		}
		if rl.body != nil {
			if c.depth > 16 {
				c.errf("rule %q calls itself", rl.decl.Name)
				return nTrue
			}
			saved, savedRule := c.args, c.rule
			c.args, c.depth, c.rule = args, c.depth+1, rl
			n := c.node(rl.body)
			c.args, c.depth, c.rule = saved, c.depth-1, savedRule
			return n
		}
		key := opaqueKey{kind: 0, a: e.rule, b: -1, c: -1, d: -1}
		for i, a := range args {
			if a.item < 0 {
				c.errf("rule %q is given an item, not a constant", rl.decl.Name)
				return nTrue
			}
			switch i {
			case 0:
				key.b = a.item
			case 1:
				key.c = a.item
			case 2:
				key.d = a.item
			default:
				c.errf("rule %q without an expression takes up to 3 parameters", rl.decl.Name)
			}
		}
		l := lit{kind: lOpaque, key: key, pos: true}
		if len(rl.req) > 0 && c.depth <= 16 {
			saved := c.args
			c.args, c.depth = args, c.depth+1
			var reqs []*fNode
			for _, q := range rl.req {
				reqs = append(reqs, c.node(q))
			}
			c.args, c.depth = saved, c.depth-1
			l.req = fAndOf(reqs...)
		}
		return leaf(l)
	}
	return nTrue
}

func sameStrings(a, b []string) bool {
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

// any と all の比較。一覧の中の項目どうしか、一覧の中の項目と定数か、一覧の外の項目を比べる。
func (c *compiler) quant(e *vExpr) *fNode {
	many := int32(-1)
	bad := false
	visit := func(o vOperand) {
		if it := c.itemOf(c.resolveArg(o)); it != nil && it.parent >= 0 && !o.count {
			if many >= 0 && many != it.parent {
				if !bad {
					c.errf("%s compares items of one many. %q and the other side are in different many items", e.quant, it.name)
				}
				bad = true
			}
			many = it.parent
		}
	}
	walkArith(e.l, visit)
	walkArith(e.r, visit)
	if bad {
		return nTrue
	}
	if many < 0 {
		c.errf("%s is written before a comparison of an item inside a many", e.quant)
		return nTrue
	}
	c.inQuant++
	q := c.compare(e.op, e.l, e.r, e.quant)
	c.inQuant--
	return leaf(lit{kind: lQuant, all: e.quant == "all", q: q, many: many})
}

// 型の名前（エラーの文に出す）。
func kindName(k vKind, unit string) string {
	switch k {
	case vInt:
		return "an int"
	case vText:
		return "a text"
	case vMonth:
		return "a month"
	case vDate:
		return "a date"
	case vTime:
		return "a time " + unit
	case vDatetime:
		return "a datetime " + unit
	case vEnum:
		return "an enumeration"
	}
	return "a many"
}

// 定数を、型の最小の単位の整数に直す。
func parseConst(s string, k vKind, unit string) (int64, string) {
	bad := func(form string) (int64, string) {
		return 0, fmt.Sprintf("%q is not %s constant. write it as %s", s, strings.TrimPrefix(strings.TrimPrefix(kindName(k, unit), "an "), "a "), form)
	}
	switch k {
	case vInt, vEnum:
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return bad("a number")
		}
		return v, ""
	case vMonth:
		t, err := time.Parse("2006-01", s)
		if err != nil {
			return bad("2027-01")
		}
		return int64(t.Year())*12 + int64(t.Month()) - 1, ""
	case vDate:
		t, err := time.Parse("2006-01-02", s)
		if err != nil {
			return bad("2027-01-31")
		}
		return t.Unix() / 86400, ""
	case vTime:
		layout, form := "15:04", "23:59"
		if unit == "second" {
			layout, form = "15:04:05", "23:59:30"
		}
		t, err := time.Parse(layout, s)
		if err != nil {
			return bad(form)
		}
		v := int64(t.Hour()*60 + t.Minute())
		if unit == "second" {
			v = v*60 + int64(t.Second())
		}
		return v, ""
	case vDatetime:
		layout, form := "2006-01-02T15:04", "2027-01-31T23:59"
		if unit == "second" {
			layout, form = "2006-01-02T15:04:05", "2027-01-31T23:59:30"
		}
		t, err := time.Parse(layout, s)
		if err != nil {
			return bad(form)
		}
		if unit == "second" {
			return t.Unix(), ""
		}
		return t.Unix() / 60, ""
	}
	return bad("a constant")
}

type syntaxTerm = syntax.Term

// 足し引きの定数を、型の最小の単位の整数に直す。
func termValue(t syntaxTerm, k vKind, unit string) (int64, string) {
	n := int64(t.Sign) * t.N
	secs := map[string]int64{"second": 1, "minute": 60, "hour": 3600, "day": 86400}
	switch k {
	case vInt:
		if t.Unit != "" {
			return 0, fmt.Sprintf("an int is added a number without a unit. remove %q", t.Unit)
		}
		return n, ""
	case vMonth:
		if t.Unit != "month" {
			return 0, "write the unit month after the number (for example + 1 month)"
		}
		return n, ""
	case vDate:
		if t.Unit != "day" {
			return 0, "a date is added days (for example + 1 day). months cannot be added to a date, since their length differs"
		}
		return n, ""
	case vTime, vDatetime:
		if t.Unit == "" || t.Unit == "month" || (k == vTime && t.Unit == "day") {
			return 0, fmt.Sprintf("%s is added hours, minutes, or seconds%s, with the unit", kindName(k, unit), map[bool]string{true: ", or days", false: ""}[k == vDatetime])
		}
		base := secs[unit]
		if secs[t.Unit] < base {
			return 0, fmt.Sprintf("%s cannot be added %ss", kindName(k, unit), t.Unit)
		}
		return n * secs[t.Unit] / base, ""
	}
	return 0, "only a number can be added"
}

// 文字列に番号を振る。同じ文字列には同じ番号。
// ブロックに書き込むので、並行の処理からは呼ばない（式を葉の木に直すのは、並行でない準備のときに行う）。
func (b *vBlock) intern(s string) int32 {
	for i, v := range b.strs {
		if v == s {
			return int32(i)
		}
	}
	b.strs = append(b.strs, s)
	return int32(len(b.strs) - 1)
}
