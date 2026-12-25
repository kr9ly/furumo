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
				if !strings.Contains(d, "read but not checked yet") {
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

// まだ検査しない構文を使うブロックにだけ、構文の名前を並べて知らせる。
func TestValuesUnchecked(t *testing.T) {
	cases := map[string]string{
		`  item 名前: text 0..20 by 購入者
  rule 形(v: text) { v matches "[a-z]+" }
  商品.在庫 is 無い when 形(名前)
  商品.在庫 is 有る when not 形(名前)`: `values "V" uses matches, which is read but not checked yet`,
		`  item 名前: text 0..20 by 購入者
  item 確認: text 0..20 by 購入者
  owner サーバー.商品: データベース.確かめる
  商品.在庫 is 無い when 名前 is 確認
  商品.在庫 is 有る when 名前 is not 確認`: `values "V" uses owner and comparisons of text items, which are read but not checked yet`,
		`  item 数: int 0..9 of サーバー.商品
  商品.在庫 is 無い when 数 is 0
  商品.在庫 is 有る when 数 >= 1`: ``,
	}
	for src, want := range cases {
		var got []string
		for _, d := range valuesDiags(t, "values V {\n"+src+"\n}") {
			if strings.Contains(d, "read but not checked yet") {
				got = append(got, d)
			}
		}
		if want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0] != want {
			t.Errorf("diags = %q, want %q", got, want)
		}
	}
}

// 枝が多すぎて全部を調べられなかったときは、エラーにせず、解けなかったと知らせる。
func TestValuesOutsideTooManyBranches(t *testing.T) {
	var fs []string
	for i := 0; i < 7; i++ {
		fs = append(fs, "(数 is "+string(rune('1'+i))+" or 在庫数 is "+string(rune('1'+i))+")")
	}
	src := "values カートの数 {\n" + valItems + `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when ` + strings.Join(fs, " and ") + `
  データベース.在庫と数を比べる is 在庫が足りない when not (` + strings.Join(fs, " and ") + `)
}`
	var got []string
	for _, d := range valuesDiags(t, src) {
		if strings.Contains(d, `"数"`) {
			got = append(got, d)
		}
	}
	tail := `, outside 1..99: a condition has more than 64 branches joined by or, so not every branch was looked at`
	// 0は、否定の式の枝「数 < 1」が受ける。100を受ける枝は、調べなかった枝にあるかもしれない
	if len(got) != 1 || got[0] != `could not decide whether a branch receives "数" at 100`+tail {
		t.Fatalf("diags = %q", got)
	}
}

// 読めない正規表現はエラー、上限に当たった正規表現は指摘。どちらも rule の行に出す。
func TestValuesRegexReports(t *testing.T) {
	got := valuesDiags(t, `values V {
  item 名前: text 0..20 by 購入者 { untested empty "x"; untested under "x"; untested over "x" }
  rule 先頭(v: text) { v matches "^[a-z]+" }
  rule 長い(v: text) { v matches "[ab]*a[ab]{12}" }
  商品.在庫 is 無い when 先頭(名前) and 長い(名前)
  商品.在庫 is 有る when not (先頭(名前) and 長い(名前))
}`)
	want := []string{
		`the regular expression "^[a-z]+" has an anchor (^, $, \A, \z). it is matched against the whole text, so write it without anchors`,
		`could not use the regular expression "[ab]*a[ab]{12}" of rule "長い": it needs more than 1024 states`,
	}
	var hits []string
	for _, d := range got {
		if !strings.Contains(d, "read but not checked yet") {
			hits = append(hits, d)
		}
	}
	if len(hits) != len(want) || hits[0] != want[0] || hits[1] != want[1] {
		t.Fatalf("diags = %q", hits)
	}
}

const deliverySpec = `actor 購入者
shape 中 { }
system 入力の検査 as 中 {
  operation 届け先を確かめる query {
    result 正しい
    fail 郵便番号が正しくない
    fail 氏名が正しくない
    fail 電話番号が正しくない
  }
}
system サーバー as 中 {
  entry 届け先を足す command by 購入者 {
    call 入力の検査.届け先を確かめる() {
      when result 正しい { result 足した }
      when fail 郵便番号が正しくない { fail 郵便番号が正しくない }
      when fail 氏名が正しくない { fail 氏名が正しくない }
      when fail 電話番号が正しくない { fail 電話番号が正しくない }
    }
  }
}
`

const deliveryValues = `values 届け先の入力 {
  item 郵便番号: text 0..20 by 購入者 { untested empty "x"; untested under "x"; untested over "x" }
  item 氏名: text 0..200 by 購入者 { untested empty "x"; untested under "x"; untested over "x" }
  item 電話番号: text 0..30 by 購入者 { untested empty "x"; untested under "x"; untested over "x" }
  example 郵便番号 is "100-0001"
  example 氏名 is "山田花子"
  example 電話番号 is "0312345678"
  rule 郵便番号の形(値: text) { 値 matches "[0-9]{3}-?[0-9]{4}" }
  rule 実在する(値: text) { requires 郵便番号の形(値) }
  rule 氏名の形(値: text) { 値 matches ".{1,50}" }
  rule 電話番号の形(値: text) { 値 matches "0[0-9]{9,10}" }
  入力の検査.届け先を確かめる is 正しい when 実在する(郵便番号) and 氏名の形(氏名) and 電話番号の形(電話番号)
  入力の検査.届け先を確かめる is 郵便番号が正しくない when not 実在する(郵便番号)
  入力の検査.届け先を確かめる is 氏名が正しくない when not 氏名の形(氏名)
  入力の検査.届け先を確かめる is 電話番号が正しくない when not 電話番号の形(電話番号)
PRIORITY
}`

// 文字列の条件の重なりと漏れを、正規表現を解いて調べる。
func TestValuesTextOverlap(t *testing.T) {
	diags := func(prio string) []string {
		var out []string
		for _, d := range build(t, deliverySpec, strings.Replace(deliveryValues, "PRIORITY", prio, 1)) {
			if strings.HasPrefix(d.Path, "b.") && !strings.Contains(d.Msg, "read but not checked yet") {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	if got := diags("  priority 入力の検査.届け先を確かめる: 郵便番号が正しくない, 氏名が正しくない, 電話番号が正しくない"); len(got) != 0 {
		t.Fatalf("with priority: %q", got)
	}
	got := diags("")
	want := `the conditions of "郵便番号が正しくない" and "氏名が正しくない" of "入力の検査.届け先を確かめる" overlap, for example when "氏名" is "" and 実在する(郵便番号) does not hold. write priority for "入力の検査.届け先を確かめる", or narrow the conditions`
	if len(got) != 3 || !containsString(got, want) {
		t.Fatalf("diags = %q", got)
	}
}

// 文字列の漏れ。氏名が51文字のとき、どの行き先にも入らない。例の文字列は、読みやすい文字で作る。
func TestValuesTextGap(t *testing.T) {
	var got []string
	for _, d := range build(t, deliverySpec, `values V {
  item 氏名: text 0..60 by 購入者 { untested empty "x"; untested under "x"; untested over "x" }
  入力の検査.届け先を確かめる is 正しい when 氏名 matches "(?s).{1,50}"
  入力の検査.届け先を確かめる is 郵便番号が正しくない when 氏名 matches "x{52,}"
  入力の検査.届け先を確かめる is 氏名が正しくない when 氏名 is ""
  入力の検査.届け先を確かめる is 電話番号が正しくない external "相手が決める"
  priority 入力の検査.届け先を確かめる: 郵便番号が正しくない, 氏名が正しくない
}`) {
		if strings.HasPrefix(d.Path, "b.") && !strings.Contains(d.Msg, "read but not checked yet") {
			got = append(got, d.Msg)
		}
	}
	want := `the conditions of "入力の検査.届け先を確かめる" do not cover every value, for example when "氏名" is "`
	if len(got) != 1 || !strings.HasPrefix(got[0], want) || !strings.Contains(got[0], `aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"`) {
		t.Fatalf("diags = %q", got)
	}
}
