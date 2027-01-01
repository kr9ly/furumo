package model

import (
	"strings"
	"testing"
)

// 値のブロックのテストで使う、振る舞いの層。
const valuesShop = `actor 購入者
shape 中 { }
system データベース as 中 {
  operation 在庫と数を比べる query { result 足りる; fail 在庫が足りない }
  operation 確かめる query { result 変えられる; fail 在庫が足りない; fail カートに無い }
}
system サーバー as 中 {
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { state 在庫: 有る { external "増える" } | 無い { external "減る" } } | 終了 { external "終える" }
  }
  entity カート { external "この題材の操作では作らない"; state 中身: 空 | 有る }
  entry 入れる command by 購入者 {
    given 商品: 商品 "入れる商品"
    given カート: カート "会員のカート"
    when 商品.販売 is 終了 { fail 販売を終えた }
    when 商品.販売 is 販売中 {
      when 商品.在庫 is 無い { fail 在庫が足りない }
      when 商品.在庫 is 有る {
        call データベース.在庫と数を比べる() {
          when result 足りる { }
          when fail 在庫が足りない { fail 在庫が足りない }
        }
        move カート.中身: 空 | 有る to 有る
        result 入れた
      }
    }
  }
}
`

// 値の層の警告とエラーだけを返す。
func valuesDiags(t *testing.T, values string) []string {
	t.Helper()
	var out []string
	for _, d := range build(t, valuesShop, values) {
		if strings.HasPrefix(d.Path, "b.") {
			out = append(out, d.Msg)
		}
	}
	return out
}

// 読めるが、まだ検査しない値のブロックは、黙って通さず、警告で知らせる。
func TestValuesNotCheckedYet(t *testing.T) {
	got := valuesDiags(t, `values カートの数 {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
  owner サーバー.商品: データベース.確かめる
}`)
	if len(got) != 1 || got[0] != `values "カートの数" uses owner, which is read but not checked yet` {
		t.Fatalf("diags = %q", got)
	}
}

func TestValuesResolveErrors(t *testing.T) {
	cases := map[string]string{
		`item 値: int 0.. of サーバー.商`:                           `"商" is neither an entity nor a call of system "サーバー". did you mean: 商品`,
		`item 値: int 0.. of サバー.商品`:                           `system "サバー" is not declared. did you mean: サーバー`,
		`item 値: int 0.. by 買う人`:                              `"買う人" after by is neither an actor nor a system`,
		`item 値: int 0.. of サーバー`:                             `"of サーバー" alone is written for a bound`,
		`item 値: int 0.. of サーバー.商品, データベース.確かめる`:             `either from entities or from one call`,
		"item 数: int 0.. by 購入者\nitem 数: int 0.. by 購入者":      `item "数" is declared twice`,
		`商品.在庫 is 足りない when 数 is 0`:                           `"足りない" is not a destination of "商品.在庫"`,
		`商品.在 is 無い when 数 is 0`:                              `entity "商品" of system "サーバー" has no state "在"`,
		`データベース.比べる is 足りる when 数 is 0`:                       `"比べる" is not a call of system "データベース"`,
		`商品.在庫 is 無い when 在庫 is 0`:                            `item "在庫" is not declared in values`,
		`商品.在庫 is 無い when 判定(数)`:                              `rule "判定" is not declared`,
		`商品.在庫 is 無い when 数 in 営業時間`:                          `range "営業時間" is not declared`,
		"item 種類: 甲 | 乙 by 購入者\n商品.在庫 is 無い when 種類 is 丙":     `"丙" is not a value of "種類"`,
		"item 種類: 甲 | 乙 by 購入者\n商品.在庫 is 無い when 種類 > 甲":      `enumeration without order`,
		`priority 商品.在庫: 無い, 有る`:                              `priority is written for a call`,
		`priority データベース.確かめる: 無い`:                            `"無い" is not a destination of "データベース.確かめる"`,
		`after サーバー.入れる is 入った { }`:                           `"入った" is not a result of "サーバー.入れる"`,
		`item 数2: int 0.. by 購入者 { example count 2 }`:         `example count is written for a many`,
		`item 明細2: many 0.. by 購入者 { example 2 }`:             `write example count <number>`,
		`item 明細: int 0.. by 購入者 { item 数: int 0.. }`:         `inside a many item only`,
		`item 明細: many 0.. by 購入者 { item 数: int 0.. by 購入者 }`: `takes its source from the many`,
	}
	for src, want := range cases {
		got := valuesDiags(t, "values v {\n  item 数: int 0.. by 購入者\n"+src+"\n}")
		found := false
		for _, g := range got {
			found = found || strings.Contains(g, want)
		}
		if !found {
			t.Errorf("%s\n got  %q\n want %q", src, got, want)
		}
	}
}

// 同じ分岐点は、1つの values のブロックにだけ書ける。
func TestValuesSameBranchTwice(t *testing.T) {
	got := valuesDiags(t, `values a {
  item 在庫数: int 0.. of サーバー.商品
  商品.在庫 is 無い when 在庫数 is 0
}
values b {
  item 在庫数: int 0.. of サーバー.商品
  サーバー.商品.在庫 is 有る when 在庫数 >= 1
}`)
	want := `"サーバー.商品.在庫" is also written in values "a". a branch is written in one values block only`
	for _, g := range got {
		if g == want {
			return
		}
	}
	t.Errorf("got %q", got)
}

// 値の層のキーワードは、値のブロックの外では名前に使える。
func TestValueKeywordsAsNames(t *testing.T) {
	diags := build(t, `actor 人
shape 中 { }
system item as 中 {
  entity count { external "この題材の操作では作らない"; state in: values | range | rule | owner { describe "持ち主" } | after | example | matches }
  entry priority query by 人 {
    given count: count "件"
    when count.in is values | range | rule | owner | after | example | matches { result requires }
  }
}`)
	for _, d := range diags {
		if !d.Note {
			t.Errorf("error: %v", d)
		}
	}
}

// トップレベルの宣言は、どのブロックからも名前で使える。ブロックごとに、使う項目と assume が決まる。
func TestValuesTopLevel(t *testing.T) {
	m := buildModel(t, valuesShop, `item 在庫数: int 0.. of サーバー.商品 { example 10 }
item 使わない: int 0..9 of サーバー.商品
rule 小さい(n: int) { n <= 3 }
assume 在庫数 <= 1000
values a {
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品 { example 1 }
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
}`)
	got := valuesDiags(t, `item 在庫数: int 0.. of サーバー.商品 { example 10 }
item 使わない: int 0..9 of サーバー.商品
rule 小さい(n: int) { n <= 3 }
values a {
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}`)
	want := []string{
		`item "使わない" is declared at the top level, but no values block uses it`,
		`rule "小さい" is declared at the top level, but no values block uses it`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diags = %q", got)
	}
	vl := m.vals
	names := func(ids []int32) string {
		var out []string
		for _, i := range ids {
			out = append(out, vl.items[i].name)
		}
		return strings.Join(out, " ")
	}
	a, b := vl.blocks[0], vl.blocks[1]
	if names(a.use) != "在庫数" || names(b.use) != "在庫数 カートの数" || names(b.own) != "カートの数" {
		t.Errorf("use a = %s, b = %s, own b = %s", names(a.use), names(b.use), names(b.own))
	}
	if len(a.assumes) != 1 || len(b.assumes) != 1 {
		t.Errorf("assumes a = %d, b = %d", len(a.assumes), len(b.assumes))
	}
}

// ブロックの中に、トップレベルと同じ名前は宣言できない。見つからない名前は、ブロックとトップレベルの両方を探したと言う。
func TestValuesTopLevelNames(t *testing.T) {
	cases := map[string]string{
		"item 在庫数: int 0.. of サーバー.商品 { example 10 }\nvalues a {\n  item 在庫数: int 0.. of サーバー.商品\n  商品.在庫 is 無い when 在庫数 is 0\n}": `item "在庫数" is declared at the top level. a name at the top level cannot be declared again in values "a"`,
		"range r: 1 .. 2\nvalues a {\n  range r: 1 .. 3\n}": `range "r" is declared at the top level. a name at the top level cannot be declared again in values "a"`,
		"values a {\n  商品.在庫 is 無い when 在庫 is 0\n}":         `item "在庫" is not declared in values "a" or at the top level`,
		// 記号の前後に空白が無いと、式の全体が1つの名前になる
		"item 在庫数: int 0.. of サーバー.商品 { example 10 }\nvalues a {\n  商品.在庫 is 無い when 在庫数-1 < 0\n}": `item "在庫数-1" is not declared in values "a" or at the top level. a calculation needs spaces around + - * / %`,
		"item 在庫数: int 0.. of サーバー.商品\nitem 在庫数: int 0.. of サーバー.商品":                               `item "在庫数" is declared twice at the top level`,
		"item 上: int 0..カートの数 of サーバー.商品":                                                          `item "カートの数" is not declared at the top level`,
	}
	for src, want := range cases {
		got := valuesDiags(t, src)
		found := false
		for _, g := range got {
			found = found || strings.HasPrefix(g, want)
		}
		if !found {
			t.Errorf("%s\n got  %q\n want %q", src, got, want)
		}
	}
}

// ブロックで宣言して使わない rule は、トップレベルの宣言の警告に入らない。
func TestValuesUnusedBlockRule(t *testing.T) {
	got := valuesDiags(t, `values a {
  item 在庫数: int 0..9 of サーバー.商品
  rule 小さい(n: int) { n <= 3 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}`)
	for _, g := range got {
		if strings.Contains(g, "top level") {
			t.Errorf("got %q", g)
		}
	}
}

// トップレベルの、操作で入れる項目の範囲外の値は、どのブロックの分岐が処理してもよい。
func TestValuesTopLevelOutside(t *testing.T) {
	src := func(rows string) string {
		return `item 数: int 1..99 by 購入者 { example 3 }
values a {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
` + rows + `
}`
	}
	want := `item "数" is entered by "購入者" and can be 0 or 100, outside 1..99, but no branch handles it`
	got := valuesDiags(t, src(`  データベース.在庫と数を比べる is 足りる when 数 <= 5
  データベース.在庫と数を比べる is 在庫が足りない when 数 > 5`))
	if !containsString(got, want) && !func() bool {
		for _, g := range got {
			if strings.HasPrefix(g, want) {
				return true
			}
		}
		return false
	}() {
		t.Fatalf("diags = %q", got)
	}
	got = valuesDiags(t, src(`  データベース.在庫と数を比べる is 足りる when 数 >= 1 and 数 <= 99
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1 or 数 > 99`))
	for _, g := range got {
		if strings.Contains(g, "no branch handles it") {
			t.Fatalf("diags = %q", got)
		}
	}
}

// 1つの書き誤りに、エラーは1つ。書き誤った式の残りを読んで、偽の漏れや重なりや、行の無い結果を言わない。
func TestValuesOneErrorPerMistake(t *testing.T) {
	head := "values カートの数 {\n  item 在庫数: int 0.. of サーバー.商品 { example 10 }\n  item 種類: ふつう | 予約 of サーバー.商品 { example ふつう }\n  rule 少ない(v: int) { v < 3 }\n"
	for _, c := range []struct{ rows, want string }{
		{"  商品.在庫 is 無い when 在庫 is 0\n  商品.在庫 is 有る when 在庫数 >= 1\n", `item "在庫" is not declared`},
		{"  商品.在庫 is 無い when 在庫数 is 0\n  商品.在庫 is 有るx when 在庫数 >= 1\n", `"有るx" is not a destination`},
		{"  商品.在庫 is 無い when 在庫数 is 0 and 種類 is 取り寄せ\n  商品.在庫 is 有る when 在庫数 >= 1\n", `"取り寄せ" is not a value of "種類"`},
		{"  商品.在庫 is 無い when 少ない(在庫数, 在庫数) and 在庫数 is 0\n  商品.在庫 is 有る when 在庫数 >= 1\n", `rule "少ない" takes 1 parameter(s)`},
		{"  商品.在庫 is 無い when 種類 > ふつう and 在庫数 is 0\n  商品.在庫 is 有る when 在庫数 >= 1\n", `"種類" is an enumeration without order`},
		{"  商品.在庫 is 無い when 少ない(種類) and 在庫数 is 0\n  商品.在庫 is 有る when 在庫数 >= 1\n", `rule "少ない" takes an int as "v", but "種類" is an enumeration`},
		{"  assume 在庫x >= 0\n  商品.在庫 is 無い when 在庫数 is 0\n  商品.在庫 is 有る when 在庫数 >= 1\n", `item "在庫x" is not declared`},
	} {
		got := valuesDiags(t, head+c.rows+"}")
		if len(got) != 1 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%s: diags = %q", c.rows, got)
		}
	}
}
