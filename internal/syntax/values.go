package syntax

import (
	"strconv"
	"strings"
)

// 値の層。どの値のとき、振る舞いの層のどの分岐に入るかを書く。
// 振る舞いの層とは別のブロック（values）にまとめる。

// values のブロック。
type Values struct {
	Node
	Name  string `json:"name"`
	Items []Item `json:"items"`
}

// 項目の型。Kindは "int"、"text"、"month"、"date"、"time"、"datetime"、"enum"、"many"。
// Unitは time と datetime の単位（"minute"、"second"）。
// Low、Highは範囲の端。書いていなければnil（上が開いた範囲など）。
// Enumは列挙の値。Orderedは、値を < でつないだ、順序のある列挙。
type ValueType struct {
	Kind    string       `json:"kind"`
	Unit    string       `json:"unit,omitempty"`
	Low     *Operand     `json:"low,omitempty"`
	High    *Operand     `json:"high,omitempty"`
	Ranged  bool         `json:"ranged,omitempty"` // 「..」を書いた。int、text、many だけ
	Enum    []*EnumValue `json:"enum,omitempty"`
	Ordered bool         `json:"ordered,omitempty"`
}

// 列挙の値1つ。Itemsは、値の { } に書いた describe とアノテーション。
type EnumValue struct {
	Name  string `json:"name"`
	Line  int    `json:"line"`
	Items []Item `json:"items,omitempty"`
}

// item と bound。Ofは「of 持つもの, …」の持つもの（system.entity、system.呼び出し、system、environment）。
// Byは「by 入れる人」。Itemsは { } の中（many の中の item、untested、describe、アノテーション）。
type ValueItem struct {
	Node
	Name  string     `json:"name"`
	Type  *ValueType `json:"type"`
	Of    [][]string `json:"of,omitempty"`
	By    string     `json:"by,omitempty"`
	Items []Item     `json:"items,omitempty"`
}

// item の { } の中の「untested 観点 "理由"」。
type UntestedAspect struct {
	Node
	Aspect string `json:"aspect"`
	Reason string `json:"reason"`
}

// 「range 名前: 下 .. 上」。Exclusiveは「..<」（上の端を含まない）。
type ValueRange struct {
	Node
	Name      string   `json:"name"`
	Low       *Operand `json:"low"`
	High      *Operand `json:"high"`
	Exclusive bool     `json:"exclusive,omitempty"`
	Items     []Item   `json:"items,omitempty"`
}

// 「rule 名前(引数: 型, …) { … }」。Itemsは describe、requires、example と、中身の式（RuleBody）。
type Rule struct {
	Node
	Name   string      `json:"name"`
	Params []RuleParam `json:"params"`
	Items  []Item      `json:"items"`
}

type RuleParam struct {
	Name string     `json:"name"`
	Type *ValueType `json:"type"`
}

// rule の中身の式。
type RuleBody struct {
	Node
	Expr Expr `json:"expr"`
}

// 「requires 名前(引数, …)」。
type Requires struct {
	Node
	Call *RuleCall `json:"call"`
}

// example。item と bound の { } の中は「example 値」と、many の「example count 数」（Countが真）。
// rule の中は「example 値」「example not 値」「example (値, 値)」。
// Targetは、値のブロックの直下に書いた、やめた形「example 対象 is 値」を読んだときだけある（エラーを返す）。
type ValueExample struct {
	Node
	Target *Operand   `json:"target,omitempty"`
	Count  bool       `json:"count,omitempty"`
	Not    bool       `json:"not,omitempty"`
	Values []*Operand `json:"values"`
}

// item の { } の「unique」。同じ経路に出る、その項目のどの2件も別の値。
type ValueUnique struct {
	Node
}

// 「assume 条件」。
type Assume struct {
	Node
	Expr Expr `json:"expr"`
}

// 条件の行。「分岐 is 分岐先 when 条件」か「分岐 is 分岐先 external "理由"」。
// Branchは entity.state か、system.呼び出し。
type ValueRow struct {
	Node
	Branch   []string `json:"branch"`
	Dest     string   `json:"dest"`
	Expr     Expr     `json:"expr,omitempty"`
	External string   `json:"external,omitempty"`
}

// 「priority 呼び出し: 分岐先, …」か「priority 呼び出し: external "理由"」。
type Priority struct {
	Node
	Call     []string `json:"call"`
	Dests    []string `json:"dests,omitempty"`
	External string   `json:"external,omitempty"`
}

// 「after 呼び出し is 結果 { … }」。Itemsは AfterTo と AfterIs とアノテーション。
type After struct {
	Node
	Call   []string `json:"call"`
	Result string   `json:"result"`
	Items  []Item   `json:"items"`
}

// after の中の「項目 to 式」。結果に到達した直後に、項目がその値に変わる。
type AfterTo struct {
	Node
	Item  []string `json:"item"`
	Value *Operand `json:"value"`
}

// after の中の「項目 is 定数 when 条件」。結果に付く値。
type AfterIs struct {
	Node
	Item  []string `json:"item"`
	Value *Operand `json:"value"`
	Expr  Expr     `json:"expr"`
}

// 「owner system.entity: 呼び出し」。
type Owner struct {
	Node
	Entity []string `json:"entity"`
	Call   []string `json:"call"`
}

// テスト条件の式。Binary（and、or、implies）と組み合わせる。

// 比べる式。Opは "<"、"<="、">"、">="、"is"、"is not"。Quantは any、all（一覧の要素の比較）。
// is の右辺が列挙の値の並びなら Values に入れる（「x is A | B」）。
type Compare struct {
	Kind   string   `json:"kind"`
	Quant  string   `json:"quant,omitempty"`
	Op     string   `json:"op"`
	Left   *Operand `json:"left"`
	Right  *Operand `json:"right,omitempty"`
	Values []string `json:"values,omitempty"`
}

// 「given の名前 is null」「given の名前 is not null」。
type IsNull struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Not  bool   `json:"not,omitempty"`
}

// 「項目 in 範囲」「項目 not in 範囲」。
type InRange struct {
	Kind  string   `json:"kind"`
	Item  *Operand `json:"item"`
	Range string   `json:"range"`
	Not   bool     `json:"not,omitempty"`
}

// 「項目 matches "正規表現"」。
type Matches struct {
	Kind    string   `json:"kind"`
	Item    *Operand `json:"item"`
	Pattern string   `json:"pattern"`
}

// rule の呼び出し「名前(項目, …)」。
type RuleCall struct {
	Kind string     `json:"kind"`
	Name string     `json:"name"`
	Args []*Operand `json:"args"`
	Line int        `json:"line"`
}

// 「not 条件」。
type NotExpr struct {
	Kind string `json:"kind"`
	X    Expr   `json:"x"`
}

func (*Compare) expr()  {}
func (*InRange) expr()  {}
func (*Matches) expr()  {}
func (*RuleCall) expr() {}
func (*NotExpr) expr()  {}
func (*IsNull) expr()   {}

// 式の項。項目の参照（Path）、一覧の件数（Count）、定数（Lit）、項どうしの計算（Arith）のどれか1つに、
// 定数の足し引き（Terms）が付く。
// 定数は、書いたとおりの文字列で持つ（数、2027-01、2027-01-31、23:59、2027-01-31T23:59）。Strは文字列の定数。
type Operand struct {
	Path  []string `json:"path,omitempty"`
	Count bool     `json:"count,omitempty"`
	Lit   string   `json:"lit,omitempty"`
	Str   *string  `json:"str,omitempty"`
	Arith *Arith   `json:"arith,omitempty"`
	Terms []Term   `json:"terms,omitempty"`
}

// 項どうしの計算。Opは "+"、"-"、"*"、"/"、"%"。端数の扱いを書いた割り算は "floor"、"ceil"、"round" で、
// L に割り算（Op が "/"）を持ち、R は nil。一覧の合計は "sum" で、L に要素ごとの式を持ち、R は nil。
type Arith struct {
	Op string   `json:"op"`
	L  *Operand `json:"l"`
	R  *Operand `json:"r"`
}

// 足し引きする定数。Unitは second、minute、hour、day、month。数だけなら ""。
type Term struct {
	Sign int    `json:"sign"`
	N    int64  `json:"n"`
	Unit string `json:"unit,omitempty"`
}

// 値の層のブロックの種類。
var valuesCtxs = map[ctx]bool{ctxValues: true, ctxItem: true, ctxRule: true, ctxBoundBlock: true, ctxEnumValue: true}

// トップレベルの文の先頭に書いたとき、値の層の宣言として読む語。どの値のブロックからも名前で使える。
// example は宣言ではないが、トップレベルに書いたときに、書く場所を知らせるために読む。
var topValueDecls = set("item", "bound", "range", "rule", "assume", "example")

// 型の名前と、時刻の単位。キーワードではなく、型を書く位置でだけ意味を持つ。
var valueTypes = set("int", "text", "month", "date", "time", "datetime", "many")
var timeUnits = set("minute", "second")
var termUnits = set("second", "minute", "hour", "day", "month")

// 条件の行の先頭になれる字句か。行はキーワードで始まらない（分岐の名前で始まる）。
// rule の中身の式は、not、any、all、count、( でも始まる。
func (p *parser) atValuesRow(c ctx) bool {
	t := p.peek()
	switch c {
	case ctxValues:
		return t.Kind == TokIdent && !isKeyword(t)
	case ctxRule:
		if t.Kind == TokPunct && t.Text == "(" {
			return true
		}
		return t.Kind == TokIdent && (!isKeyword(t) || t.Text == "not" || t.Text == "any" || t.Text == "all")
	}
	return false
}

// 値の層のブロックの中の、キーワードで始まらない文。
func (p *parser) valuesRow(c ctx) (Item, error) {
	t := p.peek()
	n := Node{Line: t.Line, Path: p.path}
	if c == ctxRule {
		n.Kind = "rule body"
		e, err := p.vImplies()
		return &RuleBody{n, e}, err
	}
	n.Kind = "row"
	branch, err := p.dotted("the branch (entity.state, or system.call)")
	if err != nil {
		return nil, err
	}
	if !p.atKw("is") || p.peek().NL {
		return nil, p.errAt(p.peek(), rowForm+". found %s", p.describe(p.peek()))
	}
	p.pos++
	dest, err := p.name("the destination (a state value, a result, or a fail)")
	if err != nil {
		return nil, err
	}
	row := &ValueRow{Node: n, Branch: branch, Dest: dest}
	switch {
	case p.atKw("when"):
		p.pos++
		row.Expr, err = p.vImplies()
	case p.atKw("external"):
		p.pos++
		row.External, err = p.str("the reason")
	default:
		return nil, p.errAt(p.peek(), rowForm+". found %s", p.describe(p.peek()))
	}
	return row, err
}

const rowForm = "a row is written as \"branch is destination when condition\" or \"branch is destination external \\\"reason\\\"\""

// 値の層のキーワードで始まる文。
func (p *parser) valuesKeyword(c ctx, t Token, n Node) (Item, error) {
	switch t.Text {
	case "values":
		name, err := p.name("the values block's name")
		if err != nil {
			return nil, err
		}
		p.rows++
		items, err := p.block(ctxValues)
		p.rows--
		return &Values{n, name, items}, err
	case "describe":
		text, err := p.str("the description")
		return &Describe{n, text}, err
	case "item", "bound":
		return p.valueItem(c, n, t.Text == "bound")
	case "range":
		name, err := p.name("the range's name")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		low, err := p.operand()
		if err != nil {
			return nil, err
		}
		excl, ok := p.rangeDots()
		if !ok {
			return nil, p.errAt(p.peek(), "a range is written as \"range name: low .. high\" (both ends included) or \"range name: low ..< high\" (the high end excluded)")
		}
		high, err := p.operand()
		if err != nil {
			return nil, err
		}
		r := &ValueRange{Node: n, Name: name, Low: low, High: high, Exclusive: excl}
		if p.hasBlock() {
			r.Items, err = p.block(ctxRange)
		}
		return r, err
	case "rule":
		return p.rule(n)
	case "requires":
		call, err := p.ruleCall()
		return &Requires{n, call}, err
	case "example":
		return p.valueExample(c, n)
	case "unique":
		return &ValueUnique{n}, nil
	case "assume":
		e, err := p.vImplies()
		return &Assume{n, e}, err
	case "priority":
		call, err := p.dotted("the call")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		pr := &Priority{Node: n, Call: call}
		if p.atKw("external") {
			p.pos++
			pr.External, err = p.str("the reason")
			return pr, err
		}
		for {
			d, err := p.name("a destination")
			if err != nil {
				return nil, err
			}
			pr.Dests = append(pr.Dests, d)
			if !p.at(TokPunct, ",") {
				return pr, nil
			}
			p.pos++
		}
	case "after":
		call, err := p.dotted("the call")
		if err != nil {
			return nil, err
		}
		if err := p.kw("is"); err != nil {
			return nil, err
		}
		result, err := p.name("the result")
		if err != nil {
			return nil, err
		}
		items, err := p.afterBlock()
		return &After{n, call, result, items}, err
	case "owner":
		ent, err := p.dotted("the entity (system.entity)")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		call, err := p.dotted("the call that checks the owner")
		return &Owner{n, ent, call}, err
	case "untested":
		aspect, err := p.name("the aspect (min, max, under, over, empty, none, one, monthend, leapday, newyear, midnight)")
		if err != nil {
			return nil, err
		}
		reason, err := p.str("the reason the aspect is not tested")
		return &UntestedAspect{n, aspect, reason}, err
	}
	return nil, p.errAt(t, "%s is not supported", t.Text)
}

// item と bound の宣言。「名前: 型 of 持つもの, … { … }」か「名前: 型 by 入れる人 { … }」。
// many の中の item は、データソースを書かない（many のデータソースを継ぐ）。
func (p *parser) valueItem(c ctx, n Node, bound bool) (Item, error) {
	what := "the item's name"
	if bound {
		what = "the bound's name"
	}
	name, err := p.name(what)
	if err != nil {
		return nil, err
	}
	if err := p.punct(":"); err != nil {
		return nil, err
	}
	typ, err := p.valueType()
	if err != nil {
		return nil, err
	}
	it := &ValueItem{Node: n, Name: name, Type: typ}
	switch {
	case p.atKw("of"):
		p.pos++
		for {
			path, err := p.dotted("what holds the value (system.entity, system.call, system, or environment)")
			if err != nil {
				return nil, err
			}
			it.Of = append(it.Of, path)
			if !p.at(TokPunct, ",") {
				break
			}
			p.pos++
		}
	case p.atKw("by"):
		p.pos++
		if it.By, err = p.name("who enters the value"); err != nil {
			return nil, err
		}
	case c == ctxItem:
		// many の中の項目
	default:
		return nil, p.errAt(p.peek(), "write where the value comes from: \"of system.entity\", \"of system.call\", \"of environment\", or \"by actor\"")
	}
	if p.hasBlock() {
		bc := ctxItem
		if bound {
			bc = ctxBoundBlock
		}
		it.Items, err = p.block(bc)
	}
	return it, err
}

// 型。int、text、many は範囲（下..上、下..）を続けて書ける。time と datetime は単位を必ず書く。
// 列挙は「値 | 値」、順序のある列挙は「値 < 値」。値のあとに { describe "…" } を書ける。
func (p *parser) valueType() (*ValueType, error) {
	t := p.peek()
	if t.Kind == TokIdent && !t.Quoted && valueTypes[t.Text] {
		p.pos++
		vt := &ValueType{Kind: t.Text}
		switch t.Text {
		case "time", "datetime":
			u := p.peek()
			if u.Kind != TokIdent || u.Quoted || !timeUnits[u.Text] {
				return nil, p.errAt(u, "write the unit after %s: \"%s minute\" or \"%s second\"", t.Text, t.Text, t.Text)
			}
			p.pos++
			vt.Unit = u.Text
		case "int", "text", "many":
			if p.peek().NL || p.atKw("of") || p.atKw("by") || p.at(TokPunct, "{") || p.at(TokPunct, ";") || p.at(TokPunct, "}") || p.at(TokPunct, ",") || p.at(TokPunct, ")") {
				return vt, nil
			}
			low, err := p.operand()
			if err != nil {
				return nil, err
			}
			excl, ok := p.rangeDots()
			if !ok || excl {
				return nil, p.errAt(p.peek(), "a range of %s is written as \"low..high\" or \"low..\"", t.Text)
			}
			vt.Low, vt.Ranged = low, true
			if !(p.peek().NL || p.atKw("of") || p.atKw("by") || p.at(TokPunct, "{") || p.at(TokPunct, ";") || p.at(TokPunct, "}") || p.at(TokPunct, ",") || p.at(TokPunct, ")")) {
				if vt.High, err = p.operand(); err != nil {
					return nil, err
				}
			}
		}
		return vt, nil
	}
	// 列挙
	vt := &ValueType{Kind: "enum"}
	sep := ""
	for {
		vt0 := p.peek()
		name, err := p.name("a value of the enumeration")
		if err != nil {
			return nil, err
		}
		v := &EnumValue{Name: name, Line: vt0.Line}
		if p.hasBlock() {
			if v.Items, err = p.block(ctxEnumValue); err != nil {
				return nil, err
			}
		}
		vt.Enum = append(vt.Enum, v)
		next := ""
		switch {
		case p.at(TokPunct, "|"):
			next = "|"
		case p.atKw("<") && !p.peek().NL:
			next = "<"
		default:
			if len(vt.Enum) < 2 {
				return nil, p.errAt(p.peek(), "an enumeration has two or more values, joined by \"|\" (or by \"<\" when the values are ordered)")
			}
			vt.Ordered = sep == "<"
			return vt, nil
		}
		if sep != "" && sep != next {
			return nil, p.errAt(p.peek(), "join the values of an enumeration all by \"|\", or all by \"<\" when they are ordered")
		}
		sep = next
		p.pos++
	}
}

// 「..」か「..<」を読む。字句では、「.」「.」と、「<」で始まる識別子になる。
// 「..<上」のように空白を入れずに書くと「<上」が1つの識別子になるので、先頭の「<」を切り離す。
func (p *parser) rangeDots() (exclusive bool, ok bool) {
	if !p.at(TokPunct, ".") || p.toks[p.pos+1].Kind != TokPunct || p.toks[p.pos+1].Text != "." {
		return false, false
	}
	p.pos += 2
	t := p.peek()
	if t.Kind == TokIdent && !t.NL && strings.HasPrefix(t.Text, "<") {
		if t.Text == "<" {
			p.pos++
		} else {
			p.toks[p.pos].Text = strings.TrimPrefix(t.Text, "<")
			p.toks[p.pos].Col++
		}
		return true, true
	}
	return false, true
}

// rule の宣言。
func (p *parser) rule(n Node) (Item, error) {
	name, err := p.name("the rule's name")
	if err != nil {
		return nil, err
	}
	if err := p.punct("("); err != nil {
		return nil, err
	}
	r := &Rule{Node: n, Name: name}
	for !p.at(TokPunct, ")") {
		pn, err := p.name("the parameter's name")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		pt, err := p.valueType()
		if err != nil {
			return nil, err
		}
		r.Params = append(r.Params, RuleParam{pn, pt})
		if p.at(TokPunct, ",") {
			p.pos++
		}
	}
	p.pos++
	if len(r.Params) == 0 {
		return nil, p.errAt(p.toks[p.pos-1], "a rule takes one or more parameters")
	}
	p.rows++
	r.Items, err = p.block(ctxRule)
	p.rows--
	return r, err
}

// 「名前(項目, …)」。
func (p *parser) ruleCall() (*RuleCall, error) {
	t := p.peek()
	name, err := p.name("the rule's name")
	if err != nil {
		return nil, err
	}
	if err := p.punct("("); err != nil {
		return nil, err
	}
	call := &RuleCall{Kind: "rule call", Name: name, Line: t.Line}
	for !p.at(TokPunct, ")") {
		a, err := p.operand()
		if err != nil {
			return nil, err
		}
		call.Args = append(call.Args, a)
		if p.at(TokPunct, ",") {
			p.pos++
		} else if !p.at(TokPunct, ")") {
			return nil, p.errAt(p.peek(), "expected \",\" or \")\", found %s", p.describe(p.peek()))
		}
	}
	p.pos++
	return call, nil
}

// example。item と bound の中は「example 値」（many は「example count 数」）。rule の中は「example 値」「example not 値」「example (値, 値)」。
// 値のブロックの直下とトップレベルには書けない。やめた形「example 対象 is 値」には、書く場所を言うエラーを返す。
func (p *parser) valueExample(c ctx, n Node) (Item, error) {
	ex := &ValueExample{Node: n}
	if c == ctxRule {
		if p.atKw("not") {
			p.pos++
			ex.Not = true
		}
		if p.at(TokPunct, "(") {
			p.pos++
			for !p.at(TokPunct, ")") {
				v, err := p.operand()
				if err != nil {
					return nil, err
				}
				ex.Values = append(ex.Values, v)
				if p.at(TokPunct, ",") {
					p.pos++
				}
			}
			p.pos++
			return ex, nil
		}
		v, err := p.operand()
		ex.Values = []*Operand{v}
		return ex, err
	}
	if c == ctxBoundBlock || c == ctxItem {
		if c == ctxItem && p.atKw("count") {
			p.pos++
			ex.Count = true
		}
		v, err := p.operand()
		ex.Values = []*Operand{v}
		return ex, err
	}
	at := p.peek()
	target, err := p.operand()
	if err != nil {
		return nil, err
	}
	if err := p.kw("is"); err != nil {
		return nil, err
	}
	v, err := p.operand()
	if err != nil {
		return nil, err
	}
	name, val := strings.Join(target.Path, "."), operandText(v)
	if target.Count {
		return nil, p.errAt(at, "an example is written inside the { } of its item. write example count %s in the { } of many %q", val, name)
	}
	return nil, p.errAt(at, "an example is written inside the { } of its item. write example %s in the { } of item %q", val, name)
}

// エラーの文に出す、項の書いたとおりの形。
func operandText(o *Operand) string {
	switch {
	case o.Str != nil:
		return strconv.Quote(*o.Str)
	case len(o.Path) > 0:
		return strings.Join(o.Path, ".")
	case o.Arith != nil && o.Arith.Op == "sum":
		return "sum " + operandText(o.Arith.L)
	case o.Arith != nil && o.Arith.R == nil:
		return o.Arith.Op + "(" + operandText(o.Arith.L) + ")"
	case o.Arith != nil:
		return operandText(o.Arith.L) + " " + o.Arith.Op + " " + operandText(o.Arith.R)
	}
	return o.Lit
}

// after の { } の中。「項目 to 式」と「項目 is 定数 when 条件」と、アノテーション。
func (p *parser) afterBlock() ([]Item, error) {
	if err := p.punct("{"); err != nil {
		return nil, err
	}
	items := []Item{}
	for !p.at(TokPunct, "}") {
		if p.at(TokEOF, "") {
			return nil, p.errAt(p.peek(), "missing \"}\"")
		}
		it, err := p.afterStmt()
		if err == nil {
			err = p.endStmt()
		}
		if err != nil {
			p.recover(err)
			continue
		}
		items = append(items, it)
	}
	p.pos++
	return items, nil
}

func (p *parser) afterStmt() (Item, error) {
	t := p.peek()
	if t.Kind == TokAnnot {
		return p.annotation()
	}
	n := Node{Line: t.Line, Path: p.path}
	item, err := p.dotted("the item")
	if err != nil {
		return nil, err
	}
	switch {
	case p.atKw("to"):
		p.pos++
		n.Kind = "after to"
		v, err := p.arith()
		// 「項目 to 式 when 条件」は書けない。条件を付ける書き方を、エラーの文で言う
		if err == nil && p.atKw("when") {
			return nil, p.errAt(p.peek(), "\"item to expression\" takes no when. to give a condition, write \"item is value when condition\"")
		}
		return &AfterTo{n, item, v}, err
	case p.atKw("is"):
		p.pos++
		n.Kind = "after is"
		v, err := p.operand()
		if err != nil {
			return nil, err
		}
		if err := p.kw("when"); err != nil {
			return nil, err
		}
		e, err := p.vImplies()
		return &AfterIs{n, item, v, e}, err
	}
	return nil, p.errAt(p.peek(), "inside after, write \"item to expression\" or \"item is constant when condition\". found %s", p.describe(p.peek()))
}

// テスト条件の式。優先順位は、and、or、implies の順に低くなる。not は、1つの条件の前に付ける。

func (p *parser) vImplies() (Expr, error) {
	left, err := p.vOr()
	if err != nil || !p.atKw("implies") {
		return left, err
	}
	p.pos++
	right, err := p.vOr()
	return &Binary{"implies", left, right}, err
}

func (p *parser) vOr() (Expr, error) {
	left, err := p.vAnd()
	for err == nil && p.atKw("or") {
		p.pos++
		var right Expr
		right, err = p.vAnd()
		left = &Binary{"or", left, right}
	}
	return left, err
}

func (p *parser) vAnd() (Expr, error) {
	left, err := p.vPrimary()
	for err == nil && p.atKw("and") {
		p.pos++
		var right Expr
		right, err = p.vPrimary()
		left = &Binary{"and", left, right}
	}
	return left, err
}

func (p *parser) vPrimary() (Expr, error) {
	if p.at(TokPunct, "(") {
		// 「(」は、条件のまとまりか、計算の括弧（(x + y) * 2 <= z）。条件として読めなければ、計算として読み直す
		start := p.pos
		p.pos++
		e, err := p.vOr()
		if err == nil && p.at(TokPunct, ")") {
			p.pos++
			if !p.atArithOrCompare() {
				return e, nil
			}
		}
		p.pos = start
		if _, aerr := p.arith(); aerr != nil {
			p.pos = start + 1
			if err != nil {
				return nil, err
			}
			return nil, p.punct(")")
		}
		p.pos = start
	}
	if p.atKw("not") {
		p.pos++
		x, err := p.vPrimary()
		return &NotExpr{"not", x}, err
	}
	quant := ""
	if p.atKw("any") || p.atKw("all") {
		quant = p.peek().Text
		p.pos++
	}
	// rule の呼び出し: 名前のすぐあとに「(」
	if quant == "" && p.peek().Kind == TokIdent && !isKeyword(p.peek()) && !p.atRoundFn() && p.toks[p.pos+1].Kind == TokPunct && p.toks[p.pos+1].Text == "(" {
		return p.ruleCall()
	}
	left, err := p.arith()
	if err != nil {
		return nil, err
	}
	t := p.peek()
	switch {
	case t.Kind == TokIdent && (t.Text == "<" || t.Text == ">"):
		// 「=」は区切りの字句なので、「<=」は「<」と「=」に分かれる。空白をはさまずに続けば、つなぐ
		op := t.Text
		p.pos++
		if p.at(TokPunct, "=") && p.adjacent(p.pos-1) {
			op += "="
			p.pos++
		}
		right, err := p.arith()
		return &Compare{Kind: "compare", Quant: quant, Op: op, Left: left, Right: right}, err
	case p.atKw("matches"):
		p.pos++
		pat, err := p.str("the regular expression")
		return &Matches{"matches", left, pat}, err
	case p.atKw("in"):
		p.pos++
		r, err := p.name("the range's name")
		return &InRange{"in", left, r, false}, err
	case p.atKw("not") && p.toks[p.pos+1].Kind == TokIdent && p.toks[p.pos+1].Text == "in":
		p.pos += 2
		r, err := p.name("the range's name")
		return &InRange{"in", left, r, true}, err
	case p.atKw("is"):
		p.pos++
		op := "is"
		if p.atKw("not") {
			p.pos++
			op = "is not"
		}
		if p.atKw("null") {
			if quant != "" || left.Count || len(left.Terms) > 0 {
				return nil, p.errAt(p.peek(), "only the name of a given or a reference of a given can be compared with null")
			}
			p.pos++
			return &IsNull{Kind: "isNull", Name: strings.Join(left.Path, "."), Not: op == "is not"}, nil
		}
		right, err := p.arith()
		if err != nil {
			return nil, err
		}
		c := &Compare{Kind: "compare", Quant: quant, Op: op, Left: left, Right: right}
		// 「x is A | B」: 列挙の値の並び
		if p.at(TokPunct, "|") {
			if right.Lit != "" || right.Str != nil || len(right.Path) != 1 || right.Count || len(right.Terms) > 0 {
				return nil, p.errAt(p.peek(), "only values of an enumeration can be joined by \"|\"")
			}
			c.Values, c.Right = []string{right.Path[0]}, nil
			for p.at(TokPunct, "|") {
				p.pos++
				v, err := p.name("a value of the enumeration")
				if err != nil {
					return nil, err
				}
				c.Values = append(c.Values, v)
			}
		}
		return c, nil
	}
	return nil, p.errAt(t, "a condition compares with is, is not, <, <=, >, >=, matches, or in. found %s", p.describe(t))
}

// 括弧を閉じたあとに、計算か比べる語が続くか（「(x + y) * 2」「(x + y) <= z」）。
func (p *parser) atArithOrCompare() bool {
	t := p.peek()
	if t.Kind != TokIdent || t.Quoted {
		return false
	}
	switch t.Text {
	case "+", "-", "*", "/", "%", "<", ">", "is", "matches", "in", "not":
		return true
	}
	return false
}

// 式の項。和と差（+、-）、積（*）、括弧でつないだ計算。定数の足し引き（「+ 数 単位」「- 数 単位」）は、
// 項の Terms に入れる（日付と時刻の単位を付けられる）。
func (p *parser) arith() (*Operand, error) {
	l, err := p.product()
	if err != nil {
		return nil, err
	}
	for p.atKw("+") || p.atKw("-") {
		sign, opText := 1, "+"
		if p.peek().Text == "-" {
			sign, opText = -1, "-"
		}
		p.pos++
		nt := p.peek()
		// 数のあとに「*」が続かなければ、定数の足し引き（単位を付けられる）
		if n, err := strconv.ParseInt(nt.Text, 10, 64); nt.Kind == TokIdent && !nt.Quoted && err == nil && n >= 0 && !(p.toks[p.pos+1].Kind == TokIdent && p.toks[p.pos+1].Text == "*") {
			p.pos++
			term := Term{Sign: sign, N: n}
			if u := p.peek(); u.Kind == TokIdent && !u.Quoted && termUnits[u.Text] && !u.NL {
				term.Unit = u.Text
				p.pos++
			}
			l.Terms = append(l.Terms, term)
			continue
		}
		r, err := p.product()
		if err != nil {
			return nil, err
		}
		l = &Operand{Arith: &Arith{Op: opText, L: l, R: r}}
	}
	return l, nil
}

// 積（*）でつないだ項。
func (p *parser) product() (*Operand, error) {
	l, err := p.factor()
	if err != nil {
		return nil, err
	}
	for p.atKw("*") || p.atKw("/") || p.atKw("%") {
		op := p.peek().Text
		p.pos++
		r, err := p.factor()
		if err != nil {
			return nil, err
		}
		l = &Operand{Arith: &Arith{Op: op, L: l, R: r}}
	}
	return l, nil
}

// 端数の扱いを書いた割り算（floor(…)、ceil(…)、round(…)）の始まりか。バッククォートで囲んだ名前は、rule の名前。
func (p *parser) atRoundFn() bool {
	t := p.peek()
	if t.Kind != TokIdent || t.Quoted || p.toks[p.pos+1].Kind != TokPunct || p.toks[p.pos+1].Text != "(" {
		return false
	}
	switch t.Text {
	case "floor", "ceil", "round":
		return true
	}
	return false
}

// 計算の1つの項。括弧、名前（a.b）、count 一覧、定数、文字列。
// 定数のうち、時刻（23:59）と日時（2027-01-31T23:59）は、字句では「:」で切れるので、ここでつなぐ。
func (p *parser) factor() (*Operand, error) {
	op := &Operand{}
	t := p.peek()
	switch {
	case t.Kind == TokIdent && !t.Quoted && t.Text == "sum":
		// 一覧の合計。「sum 明細.金額」「sum 明細.単価 * 明細.数」。積までを読む（「sum 明細.金額 + 送料」は、合計に送料を足す）
		p.pos++
		in, err := p.product()
		if err != nil {
			return nil, err
		}
		return &Operand{Arith: &Arith{Op: "sum", L: in}}, nil
	case p.atRoundFn():
		fn := t.Text
		p.pos += 2
		in, err := p.arith()
		if err != nil {
			return nil, err
		}
		return &Operand{Arith: &Arith{Op: fn, L: in}}, p.punct(")")
	case p.at(TokPunct, "("):
		p.pos++
		in, err := p.arith()
		if err != nil {
			return nil, err
		}
		return in, p.punct(")")
	case t.Kind == TokString:
		p.pos++
		s := t.Text
		op.Str = &s
	case p.atKw("count"):
		// 「count 明細」。given の名前を前に付けた一覧も読む（「count 統合先.明細」）
		p.pos++
		n, err := p.name("the list item")
		if err != nil {
			return nil, err
		}
		op.Count, op.Path = true, []string{n}
		for p.at(TokPunct, ".") && !(p.toks[p.pos+1].Kind == TokPunct && p.toks[p.pos+1].Text == ".") {
			p.pos++
			if n, err = p.name("the list item"); err != nil {
				return nil, err
			}
			op.Path = append(op.Path, n)
		}
	case t.Kind == TokIdent && !t.Quoted && isLiteral(t.Text):
		p.pos++
		op.Lit = p.clock(t.Text)
	default:
		if t.Kind == TokIdent && !t.Quoted && strings.Contains(" < > + - * / % ", " "+t.Text+" ") {
			return nil, p.errAt(t, "expected an item, a bound, or a constant. found %s", p.describe(t))
		}
		// 「名前.名前」。「名前 ..」（範囲）の「.」は、名前の区切りではない
		n, err := p.name("an item, a bound, or a constant")
		if err != nil {
			return nil, err
		}
		op.Path = []string{n}
		for p.at(TokPunct, ".") && !(p.toks[p.pos+1].Kind == TokPunct && p.toks[p.pos+1].Text == ".") {
			p.pos++
			if n, err = p.name("an item, a bound, or a constant"); err != nil {
				return nil, err
			}
			op.Path = append(op.Path, n)
		}
	}
	return op, nil
}

// 計算を書けない項。名前（a.b）、count 一覧、定数、文字列に、定数の足し引き（「+ 数 単位」「- 数 単位」）が続く。
// 範囲の端、例、rule の引数に使う。
func (p *parser) operand() (*Operand, error) {
	if p.at(TokPunct, "(") {
		return nil, p.errAt(p.peek(), "a calculation is written only in a comparison or after to. found \"(\"")
	}
	at := p.peek()
	op, err := p.factor()
	if err != nil {
		return nil, err
	}
	if op.Arith != nil {
		return nil, p.errAt(at, "a calculation is written only in a comparison or after to. found %q", at.Text)
	}
	for p.atKw("+") || p.atKw("-") {
		sign := 1
		if p.peek().Text == "-" {
			sign = -1
		}
		p.pos++
		nt := p.peek()
		n, err := strconv.ParseInt(nt.Text, 10, 64)
		if nt.Kind != TokIdent || err != nil || n < 0 {
			return nil, p.errAt(nt, "only a constant can be added or subtracted here. a calculation of items is written only in a comparison or after to. found %s", p.describe(nt))
		}
		p.pos++
		term := Term{Sign: sign, N: n}
		if u := p.peek(); u.Kind == TokIdent && !u.Quoted && termUnits[u.Text] && !u.NL {
			term.Unit = u.Text
			p.pos++
		}
		op.Terms = append(op.Terms, term)
	}
	if p.atKw("*") || p.atKw("/") || p.atKw("%") {
		return nil, p.errAt(p.peek(), "a calculation is written only in a comparison or after to. found %q", p.peek().Text)
	}
	return op, nil
}

// 定数 lit のあとに、「:」と数字が空白をはさまずに続けば、時刻の続きとして読む。
func (p *parser) clock(lit string) string {
	for p.at(TokPunct, ":") && p.adjacent(p.pos-1) && p.toks[p.pos+1].Kind == TokIdent && p.adjacent(p.pos) && isDigits(p.toks[p.pos+1].Text) {
		lit += ":" + p.toks[p.pos+1].Text
		p.pos += 2
	}
	return lit
}

// i番目の字句と、i+1番目の字句が、空白をはさまずに続いているか。
func (p *parser) adjacent(i int) bool {
	a, b := p.toks[i], p.toks[i+1]
	return a.Line == b.Line && !b.NL && a.Col+len([]rune(a.Text)) == b.Col
}

// 数か、日付と時刻の定数か。先頭が数字（または - と数字）。
func isLiteral(s string) bool {
	s = strings.TrimPrefix(s, "-")
	return s != "" && s[0] >= '0' && s[0] <= '9'
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
