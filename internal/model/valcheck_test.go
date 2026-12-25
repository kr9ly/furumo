package model

import (
	"strings"
	"testing"
)

const valItems = `  item 在庫数: int 0.. of サーバー.商品
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品
  item 新しい数: int 1..99 by 購入者 { untested under "欄が1から"; untested over "欄が99まで" }
  item 変える商品: カートに有る | カートに無い of サーバー.カート, サーバー.商品
  example 在庫数 is 10
`

// 値のブロックの検査の文。
func TestValuesCheck(t *testing.T) {
	cases := []struct {
		name, rows string
		want       []string
	}{
		{"エラーなし", `  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.確かめる is 変えられる when 変える商品 is カートに有る and 新しい数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: カートに無い, 在庫が足りない`, nil},
		{"重なり", `  データベース.確かめる is 変えられる when 変える商品 is カートに有る and 新しい数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い`,
			[]string{`the conditions of "在庫が足りない" and "カートに無い" of "データベース.確かめる" overlap, for example when "在庫数" is 10 and "新しい数" is 11 and "変える商品" is カートに無い. write priority for "データベース.確かめる", or narrow the conditions`}},
		{"priority に無い行き先", `  データベース.確かめる is 変えられる when 新しい数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: カートに無い, 在庫が足りない`,
			[]string{`the conditions of "変えられる" and "カートに無い" of "データベース.確かめる" overlap`}},
		{"priority external", `  データベース.確かめる is 変えられる when 新しい数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: external "相手が決める"`, nil},
		{"state の重なり", `  商品.在庫 is 無い when 在庫数 <= 1
  商品.在庫 is 有る when 在庫数 >= 1`,
			[]string{`the conditions of "有る" and "無い" of "商品.在庫" overlap, for example when "在庫数" is 1. narrow the conditions`}},
		{"漏れ", `  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 2`,
			[]string{`the conditions of "商品.在庫" do not cover every value, for example when "在庫数" is 1. write a condition that receives it, or an assume that rules it out`}},
		{"assume で漏れを除く", `  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 2
  assume 在庫数 is not 1`, nil},
		{"行の無い行き先", `  データベース.確かめる is 変えられる when 新しい数 <= 在庫数`,
			[]string{`"在庫が足りない", "カートに無い" of "データベース.確かめる" have no condition. write a condition for every destination of "データベース.確かめる", or write external with a reason`}},
		{"external だけの行き先", `  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない external "相手が決める"`,
			[]string{`the conditions of "データベース.在庫と数を比べる" do not cover every value, for example when "在庫数" is 10 and "カートの数" is 10`}},
		{"例の無い項目", `  item 数: int 0.. by 購入者 { untested under "0から" }
  item 月: month of environment
  item 明細: many 0.. of サーバー.カート`,
			[]string{
				`item "数" has no upper bound, so it needs an example. write example 数 is <value>`,
				`item "月" comes from environment, so it needs an example. write example 月 is <value>`,
				`many "明細" has no upper bound, so it needs an example of its count. write example count 明細 is <number>`,
				`many "明細" has no upper bound, so its aspect max has no value. write an upper bound, or write untested max with a reason`,
			}},
		{"範囲の外の例", `  item 数: int 1..9 of サーバー.商品
  example 数 is 10`,
			[]string{`the example of "数" is 10, outside its range`}},
		{"観点の名前", `  item 数: int 1..9 of サーバー.商品 { untested empty "x"; untested under "y" }`,
			[]string{`"empty" is not an aspect of 数. write one of: min, max, under, over`, `under is an aspect of an item entered by an actor. "数" is not entered with by`}},
		{"範囲の外を受けない", `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when 数 <= 5
  データベース.在庫と数を比べる is 在庫が足りない when 数 > 5`,
			[]string{`item "数" is entered by "購入者" and can be 0 or 100, outside 1..99, but no branch receives it. add a branch that receives it, or write untested under / over with a reason`}},
		{"範囲の外を受ける", `  item 数: int 1..99 by 購入者 { untested over "欄が99まで" }
  データベース.在庫と数を比べる is 足りる when 数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1`, nil},
		{"ほかの項目との比較では受けない", `  item 数: int 1..99 by 購入者
  データベース.確かめる is 変えられる when 変える商品 is カートに有る and 数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: カートに無い, 在庫が足りない`,
			[]string{`item "数" is entered by "購入者" and can be 0 or 100, outside 1..99, but no branch receives it`}},
		{"or の枝で受ける", `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when 数 >= 1 and 数 <= 99 and 在庫数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1 or 在庫数 is 0 or 数 > 99`, nil},
		{"式の中の or の枝で受ける", `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when 数 >= 1 and 数 <= 99 and 在庫数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when (数 < 1 or 在庫数 is 0) and カートの数 >= 0
  データベース.在庫と数を比べる is 在庫が足りない when 数 > 99`, nil},
		{"片方だけ受ける", `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when 数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1`,
			[]string{`can be 100, outside 1..99`}},
		{"値の分からない端", `  bound 上限: int of サーバー
  item 数: int 1..上限 by 購入者 { untested under "欄が1から" }
  データベース.在庫と数を比べる is 足りる when 数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1`,
			[]string{`can be "上限" + 1, outside 1..上限`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, d := range valuesDiags(t, "values カートの数 {\n"+valItems+c.rows+"\n}") {
				if !strings.Contains(d, "is read but not checked yet") {
					got = append(got, d)
				}
			}
			if len(got) != len(c.want) {
				t.Fatalf("diags = %q", got)
			}
			for i, w := range c.want {
				if !strings.Contains(got[i], w) {
					t.Fatalf("diag %d = %q, want %q", i, got[i], w)
				}
			}
		})
	}
}
