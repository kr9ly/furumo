// furumoのfurumospecを読み込んで構文木にする。
package syntax

import (
	"fmt"
	"strings"
	"unicode"
)

// 字句の種類。
type TokKind int

const (
	TokEOF TokKind = iota
	TokIdent
	TokString
	TokAnnot // @noteのようなアノテーションの名前。Textは@を除いた部分
	TokPunct
)

// 字句1つ。
type Token struct {
	Kind TokKind
	Text string
	Line int
	Col  int
	// この字句の前に改行があったかどうか。文の区切りの判定に使う。
	NL bool
	// バッククォートで囲んだ名前（`item`）。キーワードと同じ綴りでも、名前として読む。Textは囲みを除いた名前
	Quoted bool
}

// 読み込みで見つかったエラー。
type Error struct {
	Path string
	Line int
	Col  int
	Msg  string
	// エラーではなく警告であることを表す。規則には反していないが、記述者が見て判断するもの。
	Note bool
	// 警告が指しているもののブロックに、直接書いてあるアノテーション。書いた順。警告にだけ付く
	Annotations []*Annotation
	// 状態のグラフの検査が見つけたものに、初期の状態からそこまでの経路の例を添える。1つが1行（操作か出来事1つ）
	Trail []string
}

func (e *Error) Error() string {
	var b strings.Builder
	switch {
	case e.Note:
		fmt.Fprintf(&b, "%s:%d: warning: %s", e.Path, e.Line, e.Msg)
	case e.Col == 0:
		fmt.Fprintf(&b, "%s:%d: %s", e.Path, e.Line, e.Msg)
	default:
		fmt.Fprintf(&b, "%s:%d:%d: %s", e.Path, e.Line, e.Col, e.Msg)
	}
	// 経路は、文の行の下に、字下げして番号を付けて書く。
	if len(e.Trail) > 0 {
		b.WriteString("\n  one path from the initial state (other paths may lead there too):")
		for i, s := range e.Trail {
			fmt.Fprintf(&b, "\n    %d. %s", i+1, s)
		}
	}
	// 添えたアノテーションは、警告の行の下に、字下げして1つずつ書く。文の2行目からは、さらに字下げする。
	for _, a := range e.Annotations {
		fmt.Fprintf(&b, "\n  @%s: %s", a.Name, strings.ReplaceAll(a.Text, "\n", "\n    "))
	}
	return b.String()
}

const punct = "{}()[]:;|.,="

// 識別子として使えない語。文がキーワードで始まる、という規則を
// 字句だけで判定できるように、全部を予約する。
var keywords = map[string]bool{}

// 値の層（values のブロック）の中でだけ、キーワードとして読む語。ブロックの外では、名前に使える。
// 値の層は、公開したあとに足したので、いまあるfurumospecの名前（state の値の item や in など）を読めなくしない。
const valueKeywordList = "values item bound range rule example assume priority after owner requires matches count in"

var valueKeywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`
		actor shape system usecase group
		entity entry operation screen process decision policy
		state many given invariant idempotent
		on do when never external transient
		move call send cancel result fail tx
		show go push replace reset ignore leave
		from case scenario untested manual setup meanwhile other e2e
		by as while is to and or implies
		none any all self back exit
not maybe applied
describe references inverse subsets null add remove`) {
		keywords[k] = true
	}
	keywords[OpCommand], keywords[OpQuery] = true, true
	for _, k := range strings.Fields(valueKeywordList) {
		valueKeywords[k] = true
	}
	keywords[ExitKeep], keywords[ExitReset] = true, true
	keywords[KwFresh] = true
	keywords[KwInput] = true
	keywords[KwNew] = true
}

// setup の given を、名前が同じ前の given と別のレコードにする文のキーワード（2026-12-30）。
const KwNew = "new"

// 画面かトリガーの given を、まだ何もしていない別のレコードに付け替える文のキーワード（2026-12-28）。
// 語を替えるときは、ここだけを替える。
const KwFresh = "fresh"

// 画面の入力欄の語（2026-12-29に足した）。
const KwInput = "input"

type lexer struct {
	path string
	src  []rune
	pos  int
	line int
	col  int
}

func lex(path, src string) ([]Token, error) {
	lx := &lexer{path: path, src: []rune(src), line: 1, col: 1}
	// トークンの数は、文字数の数分の1。先に確保して、伸ばすたびの複製を避ける。
	toks := make([]Token, 0, len(src)/6+16)
	for {
		t, err := lx.next()
		if err != nil {
			return nil, err
		}
		toks = append(toks, t)
		if t.Kind == TokEOF {
			return toks, nil
		}
	}
}

func (lx *lexer) errf(line, col int, format string, args ...any) error {
	return &Error{Path: lx.path, Line: line, Col: col, Msg: fmt.Sprintf(format, args...)}
}

func (lx *lexer) advance() rune {
	r := lx.src[lx.pos]
	lx.pos++
	if r == '\n' {
		lx.line++
		lx.col = 1
	} else {
		lx.col++
	}
	return r
}

func isIdentRune(r rune) bool {
	return !unicode.IsSpace(r) && !strings.ContainsRune(punct, r) && r != '"' && r != '@' && r != '`'
}

func (lx *lexer) next() (Token, error) {
	nl := false
	for lx.pos < len(lx.src) {
		if lx.atComment() {
			for lx.pos < len(lx.src) && lx.src[lx.pos] != '\n' {
				lx.advance()
			}
			continue
		}
		if !unicode.IsSpace(lx.src[lx.pos]) {
			break
		}
		if lx.advance() == '\n' {
			nl = true
		}
	}
	t := Token{Line: lx.line, Col: lx.col, NL: nl}
	if lx.pos >= len(lx.src) {
		t.Kind = TokEOF
		t.NL = true
		return t, nil
	}
	r := lx.src[lx.pos]
	switch {
	case strings.ContainsRune(punct, r):
		lx.advance()
		t.Kind, t.Text = TokPunct, string(r)
	case r == '"':
		s, err := lx.str()
		if err != nil {
			return t, err
		}
		t.Kind, t.Text = TokString, s
	case r == '`':
		lx.advance()
		name := lx.ident()
		if name == "" || lx.pos >= len(lx.src) || lx.src[lx.pos] != '`' {
			return t, lx.errf(t.Line, t.Col, "a name in backticks is written as `name`, with no space or symbol inside")
		}
		lx.advance()
		t.Kind, t.Text, t.Quoted = TokIdent, name, true
	case r == '@':
		lx.advance()
		t.Kind, t.Text = TokAnnot, lx.ident()
		if t.Text == "" {
			return t, lx.errf(t.Line, t.Col, "missing annotation name after \"@\"")
		}
	default:
		t.Kind, t.Text = TokIdent, lx.ident()
	}
	return t, nil
}

// //で始まるコメントの先頭にいるかどうかを返す。コメントは行の終わりまで。
func (lx *lexer) atComment() bool {
	return lx.pos+1 < len(lx.src) && lx.src[lx.pos] == '/' && lx.src[lx.pos+1] == '/'
}

func (lx *lexer) ident() string {
	start := lx.pos
	for lx.pos < len(lx.src) && isIdentRune(lx.src[lx.pos]) && !lx.atComment() {
		lx.advance()
	}
	return string(lx.src[start:lx.pos])
}

// "で囲んだ文字列を読む。途中で改行できる。2行目以降の行頭の空白は取り除く。
func (lx *lexer) str() (string, error) {
	line, col := lx.line, lx.col
	lx.advance()
	var b strings.Builder
	for {
		if lx.pos >= len(lx.src) {
			return "", lx.errf(line, col, "unterminated string")
		}
		r := lx.advance()
		switch r {
		case '"':
			return b.String(), nil
		case '\\':
			if lx.pos < len(lx.src) && (lx.src[lx.pos] == '"' || lx.src[lx.pos] == '\\') {
				b.WriteRune(lx.advance())
			} else {
				b.WriteRune(r)
			}
		case '\n':
			b.WriteRune(r)
			for lx.pos < len(lx.src) && lx.src[lx.pos] != '\n' && unicode.IsSpace(lx.src[lx.pos]) {
				lx.advance()
			}
		default:
			b.WriteRune(r)
		}
	}
}
