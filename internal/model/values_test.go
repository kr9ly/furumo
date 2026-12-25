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
  entity 商品 {
    state 販売: 販売中 { state 在庫: 有る { external "増える" } | 無い { external "減る" } } | 終了 { external "終える" }
  }
  entity カート { state 中身: 空 | 有る }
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

// 値の層の指摘とエラーだけを返す。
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

// 読めるが、まだ検査しない値のブロックは、黙って通さず、指摘で知らせる。
func TestValuesNotCheckedYet(t *testing.T) {
	got := valuesDiags(t, `values カートの数 {
  item 在庫数: int 0.. of サーバー.商品
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品
  example 在庫数 is 10
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
  after サーバー.入れる is 入れた { カートの数 to カートの数 + 1 }
}`)
	if len(got) != 1 || got[0] != `values "カートの数" uses after, which is read but not checked yet` {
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
		`example count 数 is 2`:                                `count is written before a many item`,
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
  entity count { state in: values | range | rule | owner { describe "持ち主" } | after | example | matches }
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
