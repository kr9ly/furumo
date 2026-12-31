package syntax

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// furumospecのファイルを1つ読み込む。エラーのある文はスキップして、続きを読む。
// エラーが1つでもあれば、構文木は途中までのものになる。
func Parse(path, src string) (*File, []*Error) {
	toks, err := lex(path, src)
	if err != nil {
		return nil, []*Error{err.(*Error)}
	}
	p := &parser{path: path, toks: toks}
	f := &File{Path: path}
	for !p.at(TokEOF, "") {
		if p.at(TokPunct, "}") {
			p.errs = append(p.errs, p.errAt(p.peek(), "unexpected \"}\"").(*Error))
			p.pos++
			continue
		}
		it, err := p.item(ctxTop)
		if err != nil {
			p.recover(err)
			continue
		}
		f.Items = append(f.Items, it)
	}
	return f, p.errs
}

// エラーを記録して、次の文の先頭までスキップする。
// 次の文の先頭は、いまのブロックの中で、行の先頭にあるキーワードかアノテーション。
func (p *parser) recover(err error) {
	p.errs = append(p.errs, err.(*Error))
	depth := 0
	for {
		t := p.peek()
		if t.Kind == TokEOF {
			return
		}
		if t.Kind == TokPunct && t.Text == "}" {
			if depth == 0 {
				return
			}
			depth--
		}
		if t.Kind == TokPunct && t.Text == "{" {
			depth++
		}
		p.pos++
		next := p.peek()
		// 値の層のブロックの中では、行がキーワードで始まらない（条件の行）。行の先頭の識別子でも止まる。
		// トップレベルでは、値の層の宣言の語（item など）でも止まる。
		if depth == 0 && next.NL && (next.Kind == TokAnnot || (next.Kind == TokIdent && (isKeyword(next) || p.rows > 0 || p.nest == 0 && !next.Quoted && topValueDecls[next.Text]))) {
			return
		}
	}
}

// いま読んでいるブロックの種類。書ける文が、これで決まる。
type ctx int

const (
	ctxTop ctx = iota
	ctxShape
	ctxSystem
	ctxSystemFail
	ctxEntity
	ctxReference
	ctxValue
	ctxScreen
	ctxOperation
	ctxDecision
	ctxOutcome
	ctxPolicy
	ctxBody
	ctxUsecase
	ctxScenario
	ctxGroup
	ctxE2E
	ctxValues
	ctxItem
	ctxRule
	ctxBoundBlock
	ctxRange
	ctxEnumValue
	ctxSetup
)

var ctxName = map[ctx]string{
	ctxTop: "the top level", ctxShape: "shape", ctxSystem: "system", ctxSystemFail: "fail directly under system",
	ctxEntity: "entity", ctxReference: "references", ctxValue: "state value", ctxScreen: "screen", ctxOperation: "operation", ctxDecision: "decision",
	ctxOutcome: "operation result", ctxPolicy: "policy", ctxBody: "body", ctxUsecase: "usecase", ctxScenario: "scenario",
	ctxGroup: "group", ctxE2E: "e2e",
	ctxValues: "values", ctxItem: "item", ctxRule: "rule", ctxBoundBlock: "bound", ctxRange: "range", ctxEnumValue: "enumeration value", ctxSetup: "setup",
}

// ブロックの種類ごとの、書けるキーワード。アノテーションはどこにでも書ける。
var allowed = map[ctx]map[string]bool{
	ctxTop:        set("actor", "shape", "system", "usecase", "group", "values", "item", "bound", "range", "rule", "assume"),
	ctxShape:      set("fail"),
	ctxSystem:     set("fail", "entity", "entry", "operation", "screen", "process", "decision", "policy", "on", "do", "describe", "leave"),
	ctxSystemFail: set("never"),
	ctxEntity:     set("state", "many", "references", "external", "unique"),
	ctxReference:  set("external"),
	ctxValue:      set("state", "screen", "show", "external", "transient", "describe", "leave"),
	ctxScreen:     set("given", "state", "policy", "process", "on", "do", "invariant", "describe", "show", KwInput),
	ctxOperation:  set("result", "fail", "describe"),
	ctxDecision:   set("result", "fail", "describe"),
	ctxOutcome:    set("move", "add", "remove"),
	ctxPolicy:     set("when"),
	ctxBody: set("given", "invariant", "when", "move", "add", "remove", "create", "delete", "call", "send", "cancel", "policy",
		"result", "fail", "tx", "show", "go", "ignore", "never", "describe", KwFresh),
	ctxUsecase:    set("from", "case", "scenario", "untested"),
	ctxScenario:   set("manual", "setup", "meanwhile", "e2e", "given", KwNew),
	ctxGroup:      set("describe", "usecase"),
	ctxE2E:        set("setup", "case", "given", KwNew),
	ctxSetup:      set("given", KwNew),
	ctxValues:     set("describe", "item", "bound", "range", "rule", "assume", "priority", "after", "owner"),
	ctxItem:       set("describe", "item", "untested", "example", "unique"),
	ctxRule:       set("describe", "requires", "example"),
	ctxBoundBlock: set("describe", "example"),
	ctxRange:      set("describe"),
	ctxEnumValue:  set("describe"),
}

// Places は、ブロックの種類ごとに、そこに書ける文のキーワードを、名前の順で返す。
// ブロックの種類の名前は、エラーのメッセージに出るものと同じ。docs/reference のテストが、リファレンスの表と照合する。
// アノテーションは、どのブロックにも書けるので、含めない。
func Places() map[string][]string {
	out := map[string][]string{}
	for c, ks := range allowed {
		var list []string
		for k := range ks {
			list = append(list, k)
		}
		sort.Strings(list)
		out[ctxName[c]] = list
	}
	return out
}

// ValueKeywords は、値の層のブロックの中でだけキーワードになる語を、名前の順で返す。
func ValueKeywords() []string {
	out := strings.Fields(valueKeywordList)
	sort.Strings(out)
	return out
}

// Keywords は、キーワードの全部を、名前の順で返す。キーワードは、名前にできない。
func Keywords() []string {
	var out []string
	for k := range keywords {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func set(ks ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range ks {
		m[k] = true
	}
	return m
}

type parser struct {
	path string
	toks []Token
	pos  int
	errs []*Error
	rows int // 値の層の、条件の行を書けるブロックの深さ
	nest int // いま読んでいるブロックの深さ。トップレベルは0
}

func (p *parser) peek() Token { return p.toks[p.pos] }

func (p *parser) at(kind TokKind, text string) bool {
	t := p.peek()
	// バッククォートで囲んだ名前は、キーワードとして読まない
	return t.Kind == kind && (text == "" || t.Text == text && !t.Quoted)
}

// キーワードか。バッククォートで囲んだ名前は、キーワードではない。
func isKeyword(t Token) bool { return t.Kind == TokIdent && !t.Quoted && keywords[t.Text] }

func (p *parser) atKw(kw string) bool { return p.at(TokIdent, kw) }

func (p *parser) errAt(t Token, format string, args ...any) error {
	return &Error{Path: p.path, Line: t.Line, Col: t.Col, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) describe(t Token) string {
	switch t.Kind {
	case TokEOF:
		return "end of file"
	case TokString:
		return "a string"
	case TokAnnot:
		return "@" + t.Text
	}
	return "\"" + t.Text + "\""
}

func (p *parser) punct(s string) error {
	if !p.at(TokPunct, s) {
		return p.errAt(p.peek(), "expected \"%s\", found %s", s, p.describe(p.peek()))
	}
	p.pos++
	return nil
}

func (p *parser) kw(s string) error {
	if !p.atKw(s) {
		return p.errAt(p.peek(), "expected \"%s\", found %s", s, p.describe(p.peek()))
	}
	p.pos++
	return nil
}

// 識別子を1つ読む。キーワードは識別子にできない。
func (p *parser) name(what string) (string, error) {
	t := p.peek()
	if t.Kind != TokIdent {
		return "", p.errAt(t, "expected %s, found %s", what, p.describe(t))
	}
	if isKeyword(t) {
		return "", p.errAt(t, "expected %s. \"%s\" is a keyword. to use it as a name, write it in backticks: `%s`", what, t.Text, t.Text)
	}
	if p.rows > 0 && !t.Quoted && valueKeywords[t.Text] {
		return "", p.errAt(t, "expected %s. \"%s\" is a keyword inside values. to use it as a name there, write it in backticks: `%s`", what, t.Text, t.Text)
	}
	p.pos++
	return t.Text, nil
}

func (p *parser) str(what string) (string, error) {
	t := p.peek()
	if t.Kind != TokString {
		return "", p.errAt(t, "%s must be written in quotes. found %s", what, p.describe(t))
	}
	p.pos++
	return t.Text, nil
}

// 「名前.名前.名前」を読む。
func (p *parser) dotted(what string) ([]string, error) {
	n, err := p.name(what)
	if err != nil {
		return nil, err
	}
	path := []string{n}
	for p.at(TokPunct, ".") {
		p.pos++
		if n, err = p.name(what); err != nil {
			return nil, err
		}
		path = append(path, n)
	}
	return path, nil
}

// 文の終わりを検査する。文は、改行か;か、ブロックの終わりで終わる。
// }で終わった文は、そこで終わりが分かるので、区切りが無くてもよい。
func (p *parser) endStmt() error {
	t := p.peek()
	if prev := p.toks[p.pos-1]; prev.Kind == TokPunct && prev.Text == "}" {
		if t.Kind == TokPunct && t.Text == ";" {
			p.pos++
		}
		return nil
	}
	if t.Kind == TokPunct && t.Text == ";" {
		p.pos++
		return nil
	}
	if t.NL || t.Kind == TokEOF || (t.Kind == TokPunct && t.Text == "}") {
		return nil
	}
	return p.errAt(t, "statements are separated by a newline or \";\". %s continues", p.describe(t))
}

// { }の内容を読む。
func (p *parser) block(c ctx) ([]Item, error) {
	if err := p.punct("{"); err != nil {
		return nil, err
	}
	p.nest++
	defer func() { p.nest-- }()
	items := []Item{}
	for !p.at(TokPunct, "}") {
		if p.at(TokEOF, "") {
			return nil, p.errAt(p.peek(), "missing \"}\"")
		}
		it, err := p.item(c)
		if err != nil {
			p.recover(err)
			continue
		}
		items = append(items, it)
	}
	p.pos++
	return items, nil
}

func (p *parser) hasBlock() bool { return p.at(TokPunct, "{") }

// 文か宣言かアノテーションを1つ読む。
func (p *parser) item(c ctx) (Item, error) {
	t := p.peek()
	var it Item
	var err error
	switch {
	case t.Kind == TokAnnot:
		it, err = p.annotation()
	case t.Kind == TokIdent && !t.Quoted && allowed[c][t.Text]:
		p.pos++
		it, err = p.keyword(c, t)
	case t.Kind == TokIdent && !t.Quoted && t.Text == "example" && (c == ctxValues || c == ctxTop):
		// 例は項目の { } の中に書く。ブロックの直下とトップレベルの形には、書く場所を言うエラーを返す
		p.pos++
		_, err = p.valueExample(c, Node{Kind: t.Text, Line: t.Line, Path: p.path})
		return nil, err
	case p.atValuesRow(c):
		it, err = p.valuesRow(c)
	case isKeyword(t) && c == ctxDecision:
		return nil, p.errAt(t, "%s cannot be written inside decision. a decision lists only describe, result and fail. to write steps, use process", t.Text)
	case isKeyword(t):
		return nil, p.errAt(t, "%s cannot be written inside %s", t.Text, ctxName[c])
	default:
		return nil, p.errAt(t, "a statement starts with a keyword. found %s", p.describe(t))
	}
	if err != nil {
		return nil, err
	}
	if err := p.endStmt(); err != nil {
		return nil, err
	}
	return it, nil
}

func (p *parser) annotation() (Item, error) {
	t := p.peek()
	switch t.Text {
	case "note", "ref", "todo", "exclude":
	default:
		return nil, p.errAt(t, "there is no annotation @%s. valid annotations are @note, @ref, @todo, @exclude", t.Text)
	}
	p.pos++
	text, err := p.str("the annotation content")
	if err != nil {
		return nil, err
	}
	return &Annotation{Node: Node{"annotation", t.Line, p.path}, Name: t.Text, Text: text}, nil
}

func (p *parser) keyword(c ctx, t Token) (Item, error) {
	cx := c // case の中では、c が別のものを指す
	n := Node{Kind: t.Text, Line: t.Line, Path: p.path}
	if t.Text == "values" || valuesCtxs[c] {
		return p.valuesKeyword(c, t, n)
	}
	if c == ctxTop && topValueDecls[t.Text] {
		// トップレベルの値の層の宣言。中は、値のブロックの中と同じ規則で読む（値の層の語は名前にできない）
		p.rows++
		defer func() { p.rows-- }()
		return p.valuesKeyword(c, t, n)
	}
	switch t.Text {
	case "actor":
		name, err := p.name("the actor's name")
		return &Actor{n, name}, err
	case "shape":
		name, err := p.name("the shape's name")
		if err != nil {
			return nil, err
		}
		items, err := p.block(ctxShape)
		return &Shape{n, name, items}, err
	case "system":
		return p.system(n)
	case "group":
		name, err := p.name("the group's name")
		if err != nil {
			return nil, err
		}
		items, err := p.block(ctxGroup)
		return &Group{n, name, items}, err
	case "usecase":
		name, err := p.name("the usecase's name")
		if err != nil {
			return nil, err
		}
		// 主役のactorを、「by 名前」で書ける。
		by := ""
		if p.atKw("by") {
			p.pos++
			if by, err = p.name("the actor's name"); err != nil {
				return nil, err
			}
		}
		items, err := p.block(ctxUsecase)
		return &Usecase{n, name, by, items}, err
	case "entity", "many":
		name, err := p.name("the entity's name")
		if err != nil {
			return nil, err
		}
		exit := ""
		if t.Text == "entity" && p.atKw("exit") {
			p.pos++
			switch {
			case p.atKw(ExitKeep), p.atKw(ExitReset):
				exit = p.peek().Text
				p.pos++
			default:
				return nil, p.errAt(p.peek(), "expected \"%s\" or \"%s\" after exit, found %s", ExitKeep, ExitReset, p.describe(p.peek()))
			}
		}
		items, err := p.block(ctxEntity)
		if t.Text == "many" {
			return &Many{n, name, items}, err
		}
		return &Entity{n, name, items, exit}, err
	case "references":
		return p.reference(n)
	case "unique":
		return p.entityUnique(n)
	case "state":
		return p.state(n)
	case "external":
		reason, err := p.str("the reason")
		return &External{n, reason}, err
	case "transient":
		if t := p.peek(); t.Kind == TokString && t.Line == n.Line {
			return nil, p.errAt(t, "transient takes no reason. the value's describe says what is in progress")
		}
		return &Transient{n}, nil
	case "describe":
		text, err := p.str("the description")
		return &Describe{n, text}, err
	case "screen":
		return p.screen(c, n)
	case "entry":
		return p.entry(n)
	case "operation":
		name, err := p.name("the operation's name")
		if err != nil {
			return nil, err
		}
		effect := ""
		if p.atKw(OpCommand) || p.atKw(OpQuery) {
			effect = p.peek().Text
			p.pos++
		}
		var params []Param
		if p.at(TokPunct, "(") {
			if params, err = p.params(); err != nil {
				return nil, err
			}
		}
		items, err := p.block(ctxOperation)
		return &Operation{n, name, effect, params, items}, err
	case "process":
		name, err := p.name("the process's name")
		if err != nil {
			return nil, err
		}
		if !p.at(TokPunct, "(") {
			return nil, p.errAt(p.peek(), "write \"( )\" after the process's name. write it even when there are no parameters")
		}
		params, err := p.params()
		if err != nil {
			return nil, err
		}
		body, err := p.block(ctxBody)
		return &Process{n, name, params, body}, err
	case "decision":
		name, err := p.name("the decision's name")
		if err != nil {
			return nil, err
		}
		if !p.at(TokPunct, "(") {
			return nil, p.errAt(p.peek(), "write \"( )\" after the decision's name")
		}
		p.pos++
		if !p.at(TokPunct, ")") {
			return nil, p.errAt(p.peek(), "a decision takes no parameters. write the values it decides from as items in values")
		}
		p.pos++
		items, err := p.block(ctxDecision)
		return &Decision{n, name, items}, err
	case "policy":
		name, err := p.name("the policy's name")
		if err != nil {
			return nil, err
		}
		if c == ctxBody {
			if p.hasBlock() {
				return nil, p.errAt(p.peek(), "a policy definition is written directly under system or screen. here, write only the name")
			}
			return &PolicyUse{n, name}, nil
		}
		items, err := p.block(ctxPolicy)
		return &PolicyDef{n, name, items}, err
	case "on":
		name, err := p.name("the trigger's name")
		if err != nil {
			return nil, err
		}
		if !p.atKw("by") {
			return nil, p.errAt(p.peek(), "on needs a source written with by")
		}
		p.pos++
		by, err := p.name("the source's name")
		if err != nil {
			return nil, err
		}
		body, err := p.block(ctxBody)
		return &On{n, name, by, body}, err
	case "do":
		name, err := p.name("the trigger's name")
		if err != nil {
			return nil, err
		}
		if !p.atKw("while") {
			return nil, p.errAt(p.peek(), "do needs a condition written with while")
		}
		p.pos++
		cond, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		body, err := p.block(ctxBody)
		return &Do{n, name, cond, body}, err
	case "given":
		if cx == ctxScenario || cx == ctxE2E || cx == ctxSetup {
			return p.bind(n)
		}
		name, err := p.name("the given's name")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		typ, err := p.dotted("the entity's name")
		if err != nil {
			return nil, err
		}
		mult := ""
		switch {
		case p.at(TokPunct, "["):
			p.pos++
			if p.at(TokPunct, "*") || p.atKw("*") {
				return p.setGiven(n, name, typ)
			}
			if !p.atMult01() {
				return nil, p.errAt(p.peek(), "a given takes [0..1] only. found %s", p.describe(p.peek()))
			}
			mult = "0..1"
			p.pos += 4
			if err := p.punct("]"); err != nil {
				return nil, err
			}
		case p.atBareMult():
			return nil, p.errAt(p.peek(), "write the multiplicity in square brackets after the entity: [0..1]")
		}
		// 説明は、条件の { } の前に書く。書けば、仕様書の主語に使う（書かなければ、関係か条件から作る）
		text := ""
		if p.at(TokString, "") {
			text, _ = p.str("the description")
		}
		var where []GivenCond
		if p.hasBlock() {
			if where, err = p.givenConds(); err != nil {
				return nil, err
			}
			if p.at(TokString, "") {
				return nil, p.errAt(p.peek(), "write the description before the condition")
			}
		}
		return &Given{Node: n, Name: name, Type: typ, Text: text, Mult: mult, Where: where}, nil
	case "create":
		return p.create(n)
	case "delete":
		return p.deleteStmt(n)
	case "invariant":
		e, err := p.impliesExpr()
		return &Invariant{n, e}, err
	case "when":
		return p.when(c, n)
	case "move":
		return p.move(n)
	case "add", "remove":
		return p.setChange(n, t.Text == "add")
	case "call":
		return p.call(n)
	case "send":
		target, err := p.dotted("the destination")
		if err != nil {
			return nil, err
		}
		if !p.at(TokPunct, "(") {
			return nil, p.errAt(p.peek(), "write \"( )\" after send's destination")
		}
		args, err := p.args()
		if err != nil {
			return nil, err
		}
		if p.hasBlock() {
			return nil, p.errAt(p.peek(), "send does not receive a result. a block cannot be written")
		}
		return &Send{n, target, args}, nil
	case "leave":
		if c == ctxValue {
			return p.leaveTo(n)
		}
		return p.leave(n)
	case "cancel":
		if p.atKw("all") {
			p.pos++
			return &Cancel{Node: n, All: true}, nil
		}
		name, err := p.name("the name of the trigger to cancel")
		return &Cancel{Node: n, Name: name}, err
	case "result", "fail":
		return p.resultOrFail(c, n, t.Text == "fail")
	case "tx":
		body, err := p.block(ctxBody)
		return &Tx{n, body}, err
	case "show":
		text, err := p.str("the content to show")
		return &Show{n, text}, err
	case "go":
		return p.goStmt(n)
	case "ignore":
		return &Ignore{n}, nil
	case KwInput:
		item, err := p.dotted("the data item entered in the field")
		if err != nil {
			return nil, err
		}
		if !p.at(TokString, "") {
			return nil, p.errAt(p.peek(), "input needs the field's name, in quotes, after the data item")
		}
		label, err := p.str("the field's name")
		in := &Input{Node: n, Item: item, Label: label}
		if err == nil && p.atKw(ExitKeep) {
			p.pos++
			in.Keep = true
		}
		return in, err
	case KwFresh:
		name, err := p.name("the name of the given to point at an untouched record")
		return &Fresh{Node: n, Name: name}, err
	case "never":
		reason, err := p.str("the reason it cannot happen")
		return &Never{n, reason}, err
	case "from":
		path, err := p.dotted("the root trigger")
		if err != nil {
			return nil, err
		}
		fr := &From{Node: n, Path: path}
		if p.hasBlock() {
			fr.HasBlock = true
			fr.Items, err = p.block(ctxUsecase)
		}
		return fr, err
	case "case":
		c := &Case{Node: n}
		var err error
		// 「case leave rest」。rest は、ここでだけ語として読む（予約しない）
		if p.atKw("leave") && cx != ctxE2E {
			p.pos++
			if !p.at(TokIdent, "rest") {
				return nil, p.errAt(p.peek(), "write \"case leave rest\" for the paths that leave a screen and come back that no other case takes")
			}
			p.pos++
			c.LeaveRest = true
			c.Items, err = p.block(ctxUsecase)
			return c, err
		}
		// 「case 呼び出し is cancel」。cancel はキーワードなので、値の名前としては読めない。
		if save := p.pos; true {
			path, perr := p.dotted("the state's name")
			if perr == nil && p.atKw("is") && p.pos+1 < len(p.toks) && p.toks[p.pos+1].Kind == TokIdent && p.toks[p.pos+1].Text == "cancel" {
				p.pos += 2
				c.Cond, c.Cancel = &Atom{Kind: "is", Path: path, Values: []string{"cancel"}}, true
			} else {
				p.pos = save
			}
		}
		if c.Cond == nil {
			if c.Cond, err = p.atom(); err != nil {
				return nil, err
			}
		}
		// e2e のブロックの中の case は、条件だけ。ブロックを持たない。
		if cx == ctxE2E {
			return c, nil
		}
		if p.atKw("by") {
			p.pos++
			if c.By, err = p.dotted("the trigger"); err != nil {
				return nil, err
			}
		}
		c.Items, err = p.block(ctxUsecase)
		return c, err
	case "scenario":
		name, err := p.name("the scenario's name")
		sc := &Scenario{Node: n, Name: name}
		if err != nil || !p.hasBlock() {
			return sc, err
		}
		open := p.peek()
		items, err := p.block(ctxScenario)
		if err != nil {
			return sc, err
		}
		count, e2e, bare := 0, 0, 0
		for _, it := range items {
			switch it := it.(type) {
			case *Manual:
				sc.Manual, sc.Reason = true, it.Reason
				count++
			case *E2E:
				sc.E2E = true
				e2e++
				// e2e の { } の中のアノテーションは、e2e のものとして、scenario の Items に e2e ごと置く（未決事項の一覧が、
				// シナリオの下の E2E テストの箇所として読む）。scenario の警告には添えない
				annotated, picks := false, false
				for _, x := range it.Items {
					if _, ok := x.(*Annotation); ok {
						annotated = true
					} else {
						picks = true
					}
				}
				if annotated {
					sc.Items = append(sc.Items, it)
				}
				// アノテーションだけの e2e { … } は、ブロック無しの e2e と同じ
				if !picks {
					bare++
					continue
				}
				b := &E2EBlock{Node: it.Node}
				it.Block = len(sc.E2EBlocks) + 1
				for _, x := range it.Items {
					switch x := x.(type) {
					case *Prior:
						x.InE2E = true
						x.Block = len(sc.E2EBlocks) + 1
						sc.Priors = append(sc.Priors, x)
						b.Setups = append(b.Setups, x)
					case *Case:
						b.Conds = append(b.Conds, x)
					case *Bind:
						b.Binds = append(b.Binds, x)
					case *NewRecord:
						b.News = append(b.News, x)
					case *Annotation:
						b.Items = append(b.Items, x)
					}
				}
				sc.E2EBlocks = append(sc.E2EBlocks, b)
			case *Prior:
				sc.Priors = append(sc.Priors, it)
			case *Bind:
				sc.Binds = append(sc.Binds, it)
			case *NewRecord:
				sc.News = append(sc.News, it)
			case *Annotation:
				sc.Items = append(sc.Items, it)
			}
		}
		// e2e のブロックは、いくつでも並べられる（ブロックどうしは「または」。2026-12-24）。
		// ブロック無しの e2e は、E2Eテストとして実行可能な経路の全部を載せるので、ブロックと並べる意味が無い。
		if bare > 0 && e2e > 1 {
			return sc, p.errAt(open, "a scenario holds either one e2e without a block, which lists every end-to-end test case, or e2e blocks that each choose test cases. not both")
		}
		if count > 1 || count == 0 && e2e == 0 && len(sc.Priors) == 0 && len(sc.Items) == 0 {
			return sc, p.errAt(open, "a scenario's block holds at most one \"manual \\\"reason\\\"\", e2e, any number of setup and meanwhile, given … is … and new for the givens of the setups, and annotations. if there's nothing to write, omit the block")
		}
		return sc, nil
	case "setup", "meanwhile":
		pr := &Prior{Node: n, Kind: t.Text}
		var err error
		// 「scenario名」か「usecase名.scenario名」。
		path, err := p.dotted("the name of the scenario to perform")
		if err != nil {
			return pr, err
		}
		switch len(path) {
		case 1:
			pr.Scenario = path[0]
		case 2:
			pr.Usecase, pr.Scenario = path[0], path[1]
		default:
			return pr, p.errAt(t, "%s names a scenario as \"scenario\" or \"usecase.scenario\"", t.Text)
		}
		if p.atKw("by") {
			p.pos++
			if p.atKw("other") {
				p.pos++
				pr.Other = true
			}
			if pr.By, err = p.name("the actor's name"); err != nil {
				return pr, err
			}
		}
		if p.atKw("as") {
			if t.Text != "setup" {
				return pr, p.errAt(p.peek(), "only setup takes a name with as")
			}
			p.pos++
			if pr.As, err = p.name("the setup's name"); err != nil {
				return pr, err
			}
		}
		if p.hasBlock() {
			open := p.peek()
			if t.Text != "setup" {
				return pr, p.errAt(open, "only setup takes a block, which binds the givens of its scenario to the records of earlier setups")
			}
			items, err := p.block(ctxSetup)
			if err != nil {
				return pr, err
			}
			for _, it := range items {
				switch it := it.(type) {
				case *Bind:
					pr.Binds = append(pr.Binds, it)
				case *NewRecord:
					pr.News = append(pr.News, it)
				}
			}
			if len(items) == 0 {
				return pr, p.errAt(open, "a setup's block holds given … is … and new. if there's nothing to write, omit the block")
			}
		}
		return pr, nil
	case "e2e":
		e := &E2E{Node: n}
		if !p.hasBlock() {
			return e, nil
		}
		open := p.peek()
		items, err := p.block(ctxE2E)
		if err != nil {
			return e, err
		}
		e.Items = items
		if len(items) == 0 {
			return e, p.errAt(open, "an e2e block holds setup, case, given … is …, new, and annotations. if there's nothing to write, write e2e without the block")
		}
		return e, nil
	case KwNew:
		name, err := p.name("the given's name")
		return &NewRecord{n, name}, err
	case "manual":
		reason, err := p.str("the reason the test is run manually")
		return &Manual{n, reason}, err
	case "untested":
		reason, err := p.str("the reason it is not a scenario test")
		return &Scenario{Node: n, Untested: true, Reason: reason}, err
	}
	return nil, p.errAt(t, "%s is not supported", t.Text)
}

func (p *parser) system(n Node) (Item, error) {
	name, err := p.name("the system's name")
	if err != nil {
		return nil, err
	}
	if !p.atKw("as") {
		return nil, p.errAt(p.peek(), "system needs a shape written with as")
	}
	p.pos++
	shape, err := p.name("the shape's name")
	if err != nil {
		return nil, err
	}
	items, err := p.block(ctxSystem)
	return &System{n, name, shape, items}, err
}

func (p *parser) state(n Node) (Item, error) {
	name, err := p.name("the state's name")
	if err != nil {
		return nil, err
	}
	if !p.at(TokPunct, ":") {
		return nil, p.errAt(p.peek(), "state needs a name. write \"state name: value | value\"")
	}
	p.pos++
	st := &State{Node: n, Name: name}
	for {
		t := p.peek()
		vname, err := p.name("a state value")
		if err != nil {
			return nil, err
		}
		v := &Value{Node: Node{"value", t.Line, p.path}, Name: vname}
		if p.hasBlock() {
			if v.Items, err = p.block(ctxValue); err != nil {
				return nil, err
			}
		}
		st.Values = append(st.Values, v)
		if !p.at(TokPunct, "|") {
			return st, nil
		}
		p.pos++
	}
}

func (p *parser) screen(c ctx, n Node) (Item, error) {
	name, err := p.name("the screen's name")
	if err != nil {
		return nil, err
	}
	s := &Screen{Node: n, Name: name}
	if p.at(TokPunct, "(") {
		if s.Params, err = p.params(); err != nil {
			return nil, err
		}
	}
	if !p.hasBlock() {
		if c != ctxValue {
			return nil, p.errAt(p.peek(), "screen can be referenced by name alone only inside a state value. here, write the definition as a block")
		}
		if s.Params != nil {
			return nil, p.errAt(p.peek(), "a screen referenced by name alone takes no parameters. write parameters in the definition")
		}
		s.Ref = true
		return s, nil
	}
	s.Items, err = p.block(ctxScreen)
	return s, err
}

func (p *parser) entry(n Node) (Item, error) {
	name, err := p.name("the entry's name")
	if err != nil {
		return nil, err
	}
	effect := ""
	if p.atKw(OpCommand) || p.atKw(OpQuery) {
		effect = p.peek().Text
		p.pos++
	}
	var params []Param
	if p.at(TokPunct, "(") {
		if params, err = p.params(); err != nil {
			return nil, err
		}
	}
	if !p.atKw("by") {
		return nil, p.errAt(p.peek(), "entry needs a source written with by")
	}
	p.pos++
	by, err := p.name("the source's name")
	if err != nil {
		return nil, err
	}
	e := &Entry{Node: n, Name: name, Effect: effect, Params: params, By: by}
	if p.atKw("idempotent") {
		p.pos++
		e.Idempotent = true
	}
	e.Body, err = p.block(ctxBody)
	return e, err
}

// 「(名前: entity, 名前: entity)」を読む。
func (p *parser) params() ([]Param, error) {
	p.pos++
	params := []Param{}
	for !p.at(TokPunct, ")") {
		if len(params) > 0 {
			if err := p.punct(","); err != nil {
				return nil, err
			}
		}
		name, err := p.name("the parameter's name")
		if err != nil {
			return nil, err
		}
		if err := p.punct(":"); err != nil {
			return nil, err
		}
		typ, err := p.dotted("the entity's name")
		if err != nil {
			return nil, err
		}
		params = append(params, Param{name, typ})
	}
	p.pos++
	return params, nil
}

// 「(名前, 名前)」を読む。
func (p *parser) args() ([]string, error) {
	p.pos++
	args := []string{}
	for !p.at(TokPunct, ")") {
		if len(args) > 0 {
			if err := p.punct(","); err != nil {
				return nil, err
			}
		}
		name, err := p.name("an argument")
		if err != nil {
			return nil, err
		}
		args = append(args, name)
	}
	p.pos++
	return args, nil
}

func (p *parser) when(c ctx, n Node) (Item, error) {
	w := &When{Node: n}
	var err error
	if p.atKw("cancel") {
		if c == ctxPolicy {
			return nil, p.errAt(p.peek(), "only a \"when fail\" block can be written inside policy")
		}
		w.Outcome = "cancel"
		p.pos++
	} else if p.atKw("result") || p.atKw("fail") {
		w.Outcome = p.peek().Text
		p.pos++
		if w.Name, err = p.name("the result's name"); err != nil {
			return nil, err
		}
	} else {
		if c == ctxPolicy {
			return nil, p.errAt(p.peek(), "only a \"when fail\" block can be written inside policy")
		}
		if w.Cond, err = p.orExpr(); err != nil {
			return nil, err
		}
	}
	if c == ctxPolicy && w.Outcome != "fail" {
		return nil, p.errAt(p.peek(), "only a \"when fail\" block can be written inside policy")
	}
	if !p.hasBlock() {
		return nil, p.errAt(p.peek(), "when needs a block. to do nothing and continue, write an empty block \"{ }\"")
	}
	w.Body, err = p.block(ctxBody)
	return w, err
}

func (p *parser) move(n Node) (Item, error) {
	m := &Move{Node: n}
	if p.atKw("all") {
		p.pos++
		m.All = true
	}
	var err error
	if m.Target, err = p.dotted("the state's name"); err != nil {
		return nil, err
	}
	if err = p.punct(":"); err != nil {
		return nil, err
	}
	if p.atKw("to") {
		return nil, p.errAt(p.peek(), "move's source cannot be omitted. write creation as a transition from a value such as \"無い\"")
	}
	for {
		v, err := p.valueName("the source value")
		if err != nil {
			return nil, err
		}
		m.From = append(m.From, v)
		if p.at(TokPunct, "{") {
			// 遷移元の値の、中のstateの条件（2026-12-28）
			conds, err := p.nestConds()
			if err != nil {
				return nil, err
			}
			m.FromConds = append(m.FromConds, FromCond{Value: v, Conds: conds})
		}
		if !p.at(TokPunct, "|") {
			break
		}
		p.pos++
	}
	if err = p.kw("to"); err != nil {
		return nil, err
	}
	if m.To, err = p.valueName("the destination value"); err != nil {
		return nil, err
	}
	if p.hasBlock() {
		if m.Inits, err = p.inits(); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// { 中のstate = 値; … }。値のあとに { … } を書くと、その値の中のstateの値も決める（2026-12-28）。
func (p *parser) inits() ([]Init, error) {
	p.pos++ // {
	var out []Init
	for !p.at(TokPunct, "}") {
		name, err := p.name("the name of a nested state")
		if err != nil {
			return nil, err
		}
		if err := p.punct("="); err != nil {
			return nil, err
		}
		in := Init{Name: name}
		start := p.pos
		if err := p.initValue(&in); err != nil || !p.initEnds() {
			// 名前か定数1つで終わらない右辺は、値の層の式として読み直す
			p.pos = start
			op, err := p.operand()
			if err != nil {
				return nil, err
			}
			var words []string
			for _, t := range p.toks[start:p.pos] {
				words = append(words, t.Text)
			}
			text := strings.ReplaceAll(strings.Join(words, " "), " . ", ".")
			in = Init{Name: name, Value: text, Operand: op}
		}
		if p.at(TokPunct, "{") {
			if in.Inner, err = p.inits(); err != nil {
				return nil, err
			}
		}
		out = append(out, in)
		if p.at(TokPunct, ";") || p.at(TokPunct, ",") {
			p.pos++
		}
	}
	p.pos++ // }
	return out, nil
}

// { 名前 = 値 } の値が、ここで終わるか。区切り、閉じ括弧、中の値の { }、改行、区切りを省いた次の「名前 =」。
func (p *parser) initEnds() bool {
	t := p.peek()
	if t.NL || t.Kind == TokEOF || p.at(TokPunct, ";") || p.at(TokPunct, ",") || p.at(TokPunct, "}") || p.at(TokPunct, "{") {
		return true
	}
	return t.Kind == TokIdent && p.toks[p.pos+1].Text == "="
}

// { 名前 = 値 } の値。名前か数のほかに、時刻（23:59）と文字列の定数を書ける（create の値の項目）。
func (p *parser) initValue(in *Init) error {
	t := p.peek()
	switch {
	case t.Kind == TokString:
		p.pos++
		s := t.Text
		in.Value, in.Str = strconv.Quote(s), &s
	case t.Kind == TokIdent && !t.Quoted && isLiteral(t.Text):
		p.pos++
		in.Value = p.clock(t.Text)
	default:
		v, err := p.name("a value")
		if err != nil {
			return err
		}
		in.Value = v
	}
	return nil
}

// { 中のstate is 値 | 値; … }。値が1つなら、そのあとに { … } で、その値の中のstateの条件を書ける。
func (p *parser) nestConds() ([]NestCond, error) {
	p.pos++ // {
	var out []NestCond
	for !p.at(TokPunct, "}") {
		name, err := p.name("the name of a nested state")
		if err != nil {
			return nil, err
		}
		if !p.atKw("is") {
			return nil, p.errAt(p.peek(), "a condition on a source value is written as \"{ <nested state> is <value> }\"")
		}
		p.pos++
		c := NestCond{Name: name}
		for {
			v, err := p.name("a value")
			if err != nil {
				return nil, err
			}
			c.Values = append(c.Values, v)
			if !p.at(TokPunct, "|") {
				break
			}
			p.pos++
		}
		if p.at(TokPunct, "{") {
			if len(c.Values) != 1 {
				return nil, p.errAt(p.peek(), "a condition inside a value is written after one value, as in \"{ 商品の有無 is あり { 注文可否 is 注文不可 } }\"")
			}
			if c.Inner, err = p.nestConds(); err != nil {
				return nil, err
			}
		}
		out = append(out, c)
		if p.at(TokPunct, ";") || p.at(TokPunct, ",") {
			p.pos++
		}
	}
	p.pos++ // }
	return out, nil
}

func (p *parser) call(n Node) (Item, error) {
	c := &Call{Node: n}
	if p.atKw("self") {
		p.pos++
		c.Self = true
		return c, nil
	}
	var err error
	if c.Target, err = p.dotted("the callee"); err != nil {
		return nil, err
	}
	if p.at(TokPunct, "(") {
		if c.Args, err = p.args(); err != nil {
			return nil, err
		}
	} else {
		c.Inline = true
		if len(c.Target) > 1 {
			return nil, p.errAt(p.peek(), "an entry or operation of another system is called by writing \"call system.operation()\"")
		}
		if !p.hasBlock() {
			return nil, p.errAt(p.peek(), "a call without \"( )\" is inline. write its content as a block. to call a defined process, add \"( )\"")
		}
	}
	if p.hasBlock() {
		c.HasBlock = true
		c.Body, err = p.block(ctxBody)
	}
	return c, err
}

func (p *parser) resultOrFail(c ctx, n Node, fail bool) (Item, error) {
	what := "the result's name"
	if fail {
		what = "the fail's name"
	}
	name, err := p.name(what)
	if err != nil {
		return nil, err
	}
	switch c {
	case ctxShape:
		sf := &ShapeFail{Node: n, Name: name}
		if p.atKw("not") || p.atKw("maybe") {
			sf.Applied = p.peek().Text
			p.pos++
			if err := p.kw("applied"); err != nil {
				return nil, err
			}
		}
		return sf, nil
	case ctxSystem:
		sf := &SystemFail{Node: n, Name: name}
		if p.hasBlock() {
			sf.Items, err = p.block(ctxSystemFail)
		}
		return sf, err
	case ctxDecision:
		if p.hasBlock() {
			return nil, p.errAt(p.peek(), "a result or fail of a decision has no block. the caller writes what happens in \"when %s %s { }\"", n.Kind, name)
		}
		return &Outcome{Node: n, Fail: fail, Name: name}, nil
	case ctxOperation:
		o := &Outcome{Node: n, Fail: fail, Name: name}
		if p.hasBlock() {
			o.Body, err = p.block(ctxOutcome)
		}
		return o, err
	}
	if p.hasBlock() {
		return nil, p.errAt(p.peek(), "a block cannot be written on a result or fail statement. to receive the result, write \"when %s %s { }\"", n.Kind, name)
	}
	return &Return{n, fail, name}, nil
}

func (p *parser) goStmt(n Node) (Item, error) {
	g := &Go{Node: n}
	if p.atKw("back") || p.atKw("exit") {
		g.To = p.peek().Text
		p.pos++
		// 「go back 画面」は、下にあるその画面まで戻る。同じ行に名前が続くときだけ、遷移先として読む。
		if g.To == "back" && p.at(TokIdent, "") && !p.peek().NL && !isKeyword(p.peek()) {
			var err error
			if g.Screen, err = p.name("the screen to go back to"); err != nil {
				return nil, err
			}
		}
		return g, nil
	}
	if p.atKw("push") || p.atKw("replace") || p.atKw("reset") {
		g.Mode = p.peek().Text
		p.pos++
	}
	var err error
	g.To = "screen"
	if g.Screen, err = p.name("the destination screen"); err != nil {
		return nil, err
	}
	if p.at(TokPunct, "(") {
		g.Args, err = p.args()
	}
	return g, err
}

// 式。優先順位は、andが最も高く、or、impliesの順に低くなる。

func (p *parser) impliesExpr() (Expr, error) {
	left, err := p.orExpr()
	if err != nil || !p.atKw("implies") {
		return left, err
	}
	p.pos++
	right, err := p.orExpr()
	return &Binary{"implies", left, right}, err
}

func (p *parser) orExpr() (Expr, error) {
	left, err := p.andExpr()
	for err == nil && p.atKw("or") {
		p.pos++
		var right Expr
		right, err = p.andExpr()
		left = &Binary{"or", left, right}
	}
	return left, err
}

func (p *parser) andExpr() (Expr, error) {
	left, err := p.primary()
	for err == nil && p.atKw("and") {
		p.pos++
		var right Expr
		right, err = p.primary()
		left = &Binary{"and", left, right}
	}
	return left, err
}

func (p *parser) primary() (Expr, error) {
	if p.at(TokPunct, "(") {
		p.pos++
		e, err := p.orExpr()
		if err != nil {
			return nil, err
		}
		return e, p.punct(")")
	}
	return p.atom()
}

// 「名前 is 値 | 値」を読む。先頭にnone、any、allを書ける。「名前 is not 名前」は、givenどうしの比較。
func (p *parser) atom() (*Atom, error) {
	a := &Atom{Kind: "is"}
	if p.atKw("none") || p.atKw("any") || p.atKw("all") {
		a.Quant = p.peek().Text
		p.pos++
	}
	var err error
	if a.Path, err = p.dotted("the state's name"); err != nil {
		return nil, err
	}
	if !p.atKw("is") {
		// 右側を書かない none と any（集合が空か、1件以上あるか）
		if a.Quant == "none" || a.Quant == "any" {
			return a, nil
		}
		return nil, p.errAt(p.peek(), "a condition is written as \"name is value\". found %s", p.describe(p.peek()))
	}
	p.pos++
	if p.atKw("not") {
		p.pos++
		// 関連端は、null とも比べる（is not null）
		v, err := p.valueName("the given's name")
		a.Not, a.Values = true, []string{v}
		return a, err
	}
	for {
		v, err := p.valueName("a value")
		if err != nil {
			return nil, err
		}
		a.Values = append(a.Values, v)
		if !p.at(TokPunct, "|") {
			return a, nil
		}
		p.pos++
	}
}

// systemの直下の「leave { untested "理由" }」。画面を離れたときのstateを、このfurumospecでは書かないと決めたこと。
func (p *parser) leave(n Node) (Item, error) {
	usage := func() error {
		return p.errAt(p.peek(), "directly under system, leave is written as \"leave { untested \\\"reason\\\" }\". to say what a value becomes when the screen is left, write \"leave to <value>\" in the value")
	}
	if !p.hasBlock() {
		return nil, usage()
	}
	p.pos++
	lc := &LeaveCancel{Node: n}
	// 中には、untested を1つと、アノテーションを書ける
	untested := false
	for !p.at(TokPunct, "}") {
		switch {
		case p.peek().Kind == TokAnnot:
			a, err := p.annotation()
			if err != nil {
				return nil, err
			}
			lc.Items = append(lc.Items, a)
		case p.atKw("untested") && !untested:
			p.pos++
			untested = true
			var err error
			if lc.Reason, err = p.str("the reason"); err != nil {
				return nil, err
			}
		default:
			return nil, usage()
		}
		if p.at(TokPunct, ";") {
			p.pos++
		}
	}
	if !untested {
		return nil, usage()
	}
	p.pos++
	return lc, nil
}

// stateの値の中の「leave to 値」。その値のまま go push で画面を離れると、stateが移る先。
func (p *parser) leaveTo(n Node) (Item, error) {
	if !p.atKw("to") {
		return nil, p.errAt(p.peek(), "in a state value, leave is written as \"leave to <value>\"")
	}
	p.pos++
	to, err := p.name("the value to become when the screen is left")
	if err != nil || !p.at(TokPunct, ":") {
		return &LeaveTo{Node: n, To: to}, err
	}
	// leave to 外側のstate: 値（2026-12-28）
	p.pos++
	value, err := p.name("the value of the outer state to become when the screen is left")
	return &LeaveTo{Node: n, State: to, To: value}, err
}

// 値の名前か、null（関連端が指すレコードが無い）。
func (p *parser) valueName(what string) (string, error) {
	if p.atKw(Null) {
		p.pos++
		return Null, nil
	}
	return p.name(what)
}

// 「references 名前: 種類 [多重度] inverse もとの名前 "説明"」。多重度は 1、0..1、*。
func (p *parser) reference(n Node) (Item, error) {
	r := &Reference{Node: n}
	var err error
	if r.Name, err = p.name("the reference's name"); err != nil {
		return nil, err
	}
	if err := p.punct(":"); err != nil {
		return nil, err
	}
	if r.Type, err = p.dotted("the entity's name"); err != nil {
		return nil, err
	}
	t := p.peek()
	if !p.at(TokPunct, "[") {
		return nil, p.errAt(t, "write the multiplicity of the reference in square brackets after the entity: [1], [0..1], or [*]. found %s", p.describe(t))
	}
	p.pos++
	switch t := p.peek(); {
	case t.Kind == TokIdent && (t.Text == "1" || t.Text == "*") || t.Kind == TokPunct && t.Text == "*":
		r.Mult = t.Text
		p.pos++
	case p.atMult01():
		r.Mult = "0..1"
		p.pos += 4
	default:
		return nil, p.errAt(t, "the multiplicity is 1, 0..1, or *. found %s", p.describe(t))
	}
	if err := p.punct("]"); err != nil {
		return nil, err
	}
	if p.atKw("inverse") {
		p.pos++
		if r.Inverse, err = p.name("the name of the reference this is the inverse of"); err != nil {
			return nil, err
		}
	}
	if p.atKw("subsets") {
		p.pos++
		if r.Subsets, err = p.name("the name of the reference this one is a subset of"); err != nil {
			return nil, err
		}
	}
	if !p.at(TokString, "") {
		return nil, p.errAt(p.peek(), "references needs a description, in quotes, of the record it points at")
	}
	r.Text, _ = p.str("the description")
	if p.hasBlock() {
		at := p.peek()
		items, err := p.block(ctxReference)
		if err != nil {
			return nil, err
		}
		for _, it := range items {
			x, ok := it.(*External)
			if !ok {
				continue
			}
			if r.External != nil {
				return nil, p.errAt(at, "write external once in the block of a reference")
			}
			r.External = x
		}
		if r.External == nil {
			return nil, p.errAt(at, "the block of a reference holds external \"reason\"")
		}
	}
	return r, nil
}

// entity の「unique 名前, 名前」。名前は、その entity の関連端か項目。
func (p *parser) entityUnique(n Node) (Item, error) {
	u := &Unique{Node: n}
	for {
		name, err := p.name("the name of a reference or an item")
		if err != nil {
			return nil, err
		}
		u.Names = append(u.Names, name)
		if !p.at(TokPunct, ",") {
			return u, nil
		}
		p.pos++
	}
}

// 条件で選ぶ given の「{ 名前 is 名前 and 名前 is 名前 }」。
func (p *parser) givenConds() ([]GivenCond, error) {
	if err := p.punct("{"); err != nil {
		return nil, err
	}
	var out []GivenCond
	for {
		field, err := p.name("the name of a reference or an item")
		if err != nil {
			return nil, err
		}
		if err := p.kw("is"); err != nil {
			return nil, err
		}
		var name string
		if t := p.peek(); t.Kind == TokIdent && !t.Quoted && isLiteral(t.Text) {
			p.pos++
			name = p.clock(t.Text)
		} else {
			// 名前か、「given の名前.項目の名前」
			path, err := p.dotted("the name or the constant to compare with")
			if err != nil {
				return nil, err
			}
			name = strings.Join(path, ".")
		}
		out = append(out, GivenCond{field, name})
		if !p.atKw("and") {
			break
		}
		p.pos++
	}
	return out, p.punct("}")
}

// 「given 名前: 種類 [*] "説明" { 条件 }」の、"*" から後ろ。条件は when と同じ式で、左の名前は受け取るレコードのもの。
func (p *parser) setGiven(n Node, name string, typ []string) (Item, error) {
	p.pos++ // *
	if err := p.punct("]"); err != nil {
		return nil, err
	}
	g := &Given{Node: n, Name: name, Type: typ, Mult: "*"}
	if p.at(TokString, "") {
		g.Text, _ = p.str("the description")
	}
	if p.at(TokPunct, "{") {
		p.pos++
		var err error
		// 値の項目の大小の比較も書けるように、値の条件と同じ読み方にする
		if g.Set, err = p.vOr(); err != nil {
			return nil, err
		}
		if err := p.punct("}"); err != nil {
			return nil, err
		}
		if p.at(TokString, "") {
			return nil, p.errAt(p.peek(), "write the description before the condition")
		}
	}
	return g, nil
}

// 角括弧で囲まない多重度が続くか。
func (p *parser) atBareMult() bool {
	t := p.peek()
	return (t.Text == "1" || t.Text == "*") || p.atMult01()
}

// 多重度の「0..1」が続くか。
func (p *parser) atMult01() bool {
	t := p.peek()
	return t.Kind == TokIdent && t.Text == "0" && p.pos+3 < len(p.toks) && p.toks[p.pos+1].Text == "." && p.toks[p.pos+2].Text == "." && p.toks[p.pos+3].Text == "1"
}

// 「create 名前: 種類 "説明" { … }」か「create 名前 { … }」（受け取った given の名前で作る）。
func (p *parser) create(n Node) (Item, error) {
	c := &Create{Node: n}
	var err error
	if c.Name, err = p.name("the name of the record to create"); err != nil {
		return nil, err
	}
	if p.at(TokPunct, ":") {
		p.pos++
		if c.Type, err = p.dotted("the entity's name"); err != nil {
			return nil, err
		}
		if p.at(TokPunct, "[") {
			p.pos++
			if !p.at(TokPunct, "*") && !p.atKw("*") {
				return nil, p.errAt(p.peek(), "create takes [*] only. write it without brackets to create one record")
			}
			p.pos++
			if err := p.punct("]"); err != nil {
				return nil, err
			}
			if err := p.kw("from"); err != nil {
				return nil, err
			}
			c.Mult = "*"
			if c.From, err = p.name("the name of the given of [*] to create from"); err != nil {
				return nil, err
			}
		}
		if !p.at(TokString, "") {
			return nil, p.errAt(p.peek(), "create needs a description, in quotes, of the record it creates")
		}
		c.Text, _ = p.str("the description")
	}
	if p.hasBlock() {
		if c.Inits, err = p.inits(); err != nil {
			return nil, err
		}
	}
	return c, nil
}

// 「delete 名前」か「delete all 名前.関連端」。
func (p *parser) deleteStmt(n Node) (Item, error) {
	d := &Delete{Node: n}
	if p.atKw("all") {
		p.pos++
		d.All = true
	}
	var err error
	d.Target, err = p.dotted("the record to delete")
	return d, err
}

// 「add 1件 to 名前.関連端」か「remove 1件 from 名前.関連端」。
func (p *parser) setChange(n Node, add bool) (Item, error) {
	c := &SetChange{Node: n, Add: add}
	var err error
	if c.Item, err = p.name("the record to add or remove"); err != nil {
		return nil, err
	}
	kw := "from"
	if add {
		kw = "to"
	}
	if err = p.kw(kw); err != nil {
		return nil, err
	}
	c.Target, err = p.dotted("the reference")
	return c, err
}

// 「given 名前 is setup名.名前」か「given 名前 is 名前」（setup が1つのとき）。
func (p *parser) bind(n Node) (Item, error) {
	b := &Bind{Node: n}
	var err error
	if b.Given, err = p.name("the given's name"); err != nil {
		return b, err
	}
	if !p.atKw("is") {
		return b, p.errAt(p.peek(), "a given here binds a record of an earlier setup: given %s is setup.given", b.Given)
	}
	p.pos++
	path, err := p.dotted("the given of an earlier setup")
	if err != nil {
		return b, err
	}
	switch len(path) {
	case 1:
		b.Target = path[0]
	case 2:
		b.Setup, b.Target = path[0], path[1]
	default:
		return b, p.errAt(p.peek(), "write the given of an earlier setup as \"setup.given\", or as \"given\" when there is one setup")
	}
	return b, nil
}
