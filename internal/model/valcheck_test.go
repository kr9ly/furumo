package model

import (
	"strings"
	"testing"
)

const valItems = `  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品
  item 新しい数: int 1..99 by 購入者 { untested under "欄が1から"; untested over "欄が99まで" }
  item 変える商品: カートに有る | カートに無い of サーバー.カート, サーバー.商品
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
			[]string{`the conditions of "商品.在庫" do not cover every value, for example when "在庫数" is 1. write a condition that handles it, or an assume that rules it out`}},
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
				`item "数" has no upper bound, so it needs an example. write example <value> in its { }`,
				`item "月" comes from environment, so it needs an example. write example <value> in its { }`,
				`many "明細" has no upper bound, so it needs an example of its count. write example count <number> in its { }`,
				`many "明細" has no upper bound, so its aspect max has no value. write an upper bound, or write untested max with a reason`,
			}},
		{"範囲の外の例", `  item 数: int 1..9 of サーバー.商品 { example 10 }`,
			[]string{`the example of "数" is 10, outside its range`}},
		{"観点の名前", `  item 数: int 1..9 of サーバー.商品 { untested empty "x"; untested under "y" }`,
			[]string{`"empty" is not an aspect of 数. write one of: min, max, under, over`, `under is an aspect of an item entered by an actor. "数" is not entered with by`}},
		// 書いてもテストデータと検査を変えない名前は、書けない
		{"効かない観点の名前", `  item 月: month of environment { example 2027-01; untested same "x" }
  item 明細: many 0..9 of サーバー.カート { untested one "y" }`,
			[]string{`"same" is not an aspect of 月. write one of: newyear`, `"one" is not an aspect of 明細. write one of: none, max`}},
		{"範囲の外を受けない", `  item 数: int 1..99 by 購入者
  データベース.在庫と数を比べる is 足りる when 数 <= 5
  データベース.在庫と数を比べる is 在庫が足りない when 数 > 5`,
			[]string{`item "数" is entered by "購入者" and can be 0 or 100, outside 1..99, but no branch handles it. add a branch that handles it, or write untested under / over with a reason`}},
		{"範囲の外を受ける", `  item 数: int 1..99 by 購入者 { untested over "欄が99まで" }
  データベース.在庫と数を比べる is 足りる when 数 >= 1
  データベース.在庫と数を比べる is 在庫が足りない when 数 < 1`, nil},
		{"ほかの項目との比較では受けない", `  item 数: int 1..99 by 購入者
  データベース.確かめる is 変えられる when 変える商品 is カートに有る and 数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: カートに無い, 在庫が足りない`,
			[]string{`item "数" is entered by "購入者" and can be 0 or 100, outside 1..99, but no branch handles it`}},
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
  商品.在庫 is 有る when not 形(名前)`: ``,
		`  item 名前: text 0..20 by 購入者
  item 確認: text 0..20 by 購入者
  owner サーバー.商品: データベース.確かめる
  商品.在庫 is 無い when 名前 is 確認
  商品.在庫 is 有る when 名前 is not 確認`: `values "V" uses owner, which is read but not checked yet`,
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

// 読めない正規表現はエラー、上限に当たった正規表現は警告。どちらも rule の行に出す。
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
  item 郵便番号: text 0..20 by 購入者 { untested empty "x"; untested under "x"; untested over "x"; example "100-0001" }
  item 氏名: text 0..200 by 購入者 { untested empty "x"; untested under "x"; untested over "x"; example "山田花子" }
  item 電話番号: text 0..30 by 購入者 { untested empty "x"; untested under "x"; untested over "x"; example "0312345678" }
  rule 郵便番号の形(値: text) { 値 matches "[0-9]{3}-?[0-9]{4}" }
  rule 実在する(値: text) { requires 郵便番号の形(値); example "100-0001"; example not "100-0002" }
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

// 文字列の漏れ。氏名が51文字のとき、どの分岐先にも入らない。例の文字列は、読みやすい文字で作る。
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

// requires の無い中身の分からない rule と、同じ項目の正規表現は、警告する。
func TestValuesRequiresNote(t *testing.T) {
	src := strings.Replace(deliveryValues, "  rule 実在する(値: text) { requires 郵便番号の形(値); example \"100-0001\"; example not \"100-0002\" }", "  rule 実在する(値: text) { describe \"一覧にある\"; example \"100-0001\"; example not \"100-0002\" }", 1)
	src = strings.Replace(src, "is 郵便番号が正しくない when not 実在する(郵便番号)", "is 郵便番号が正しくない when not 実在する(郵便番号) or not 郵便番号の形(郵便番号)", 1)
	src = strings.Replace(src, "is 正しい when 実在する(郵便番号)", "is 正しい when 郵便番号の形(郵便番号) and 実在する(郵便番号)", 1)
	src = strings.Replace(src, "PRIORITY", "  priority 入力の検査.届け先を確かめる: 郵便番号が正しくない, 氏名が正しくない, 電話番号が正しくない", 1)
	var got []string
	for _, d := range build(t, deliverySpec, src) {
		if strings.HasPrefix(d.Path, "b.") {
			got = append(got, d.Msg)
		}
	}
	want := `rule "実在する" says nothing about "郵便番号の形", so a value can satisfy "実在する" without matching "[0-9]{3}-?[0-9]{4}". if one implies the other, write requires`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("diags = %q", got)
	}
}

// 文字の数の範囲外の値を処理する枝。読み方は int と同じ。
func TestValuesTextOutside(t *testing.T) {
	cases := []struct{ rows, want string }{
		{`  入力の検査.届け先を確かめる is 正しい when 氏名 matches "(?s).{2,50}"
  入力の検査.届け先を確かめる is 氏名が正しくない when not 氏名 matches "(?s).{2,50}"`, ``},
		{`  入力の検査.届け先を確かめる is 正しい when 氏名 matches "[a-z]+"
  入力の検査.届け先を確かめる is 氏名が正しくない when not 氏名 matches "[a-z]+"`,
			`item "氏名" is entered by "購入者" and can be empty or 1 characters long or 51 characters long, outside 2..50, but no branch handles it. add a branch that handles it, or write untested empty / under / over with a reason`},
	}
	for _, c := range cases {
		var got []string
		for _, d := range build(t, deliverySpec, `values V {
  item 氏名: text 2..50 by 購入者 { example "山田" }
`+c.rows+`
  入力の検査.届け先を確かめる is 郵便番号が正しくない external "x"
  入力の検査.届け先を確かめる is 電話番号が正しくない external "x"
}`) {
			if strings.HasPrefix(d.Path, "b.") {
				got = append(got, d.Msg)
			}
		}
		if c.want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0] != c.want {
			t.Errorf("diags = %q, want %q", got, c.want)
		}
	}
}

// rule の例が中身の式と前提に合わなければエラー。text の例が文字の数で範囲外ならエラー。
func TestValuesExamples(t *testing.T) {
	var got []string
	for _, d := range build(t, deliverySpec, `values V {
  item 名前: text 0..5 by 購入者 { untested over "x"; example "abcdefg" }
  rule 形(v: text) { v matches "[0-9]{3}"; example "123"; example "12a"; example not "456" }
  rule 一覧にある(v: text) { requires 形(v); example "999"; example "abc"; example not "998" }
  rule 小さい(n: int) { n <= 3; example 2; example 5 }
  入力の検査.届け先を確かめる is 正しい when 形(名前) and 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when not (形(名前) and 一覧にある(名前))
  入力の検査.届け先を確かめる is 郵便番号が正しくない external "x"
  入力の検査.届け先を確かめる is 電話番号が正しくない external "x"
}`) {
		if strings.HasPrefix(d.Path, "b.") {
			got = append(got, d.Msg)
		}
	}
	want := []string{
		`the example of "名前" is "abcdefg", which is 7 characters long, outside 0..5`,
		`example "12a" of rule "形" does not satisfy the rule`,
		`example not "456" of rule "形" satisfies the rule`,
		`example "abc" of rule "一覧にある" does not satisfy what it requires (形)`,
		`example 5 of rule "小さい" does not satisfy the rule`,
	}
	for _, w := range want {
		if !containsString(got, w) {
			t.Errorf("missing %q in %q", w, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("diags = %q", got)
	}
}

// 式の無い rule は、値の条件が満たす側で読むなら example、満たさない側で読むなら example not が要る。式のある rule には求めない。
func TestOpaqueRuleExamples(t *testing.T) {
	for _, c := range []struct {
		rules, rows string
		want        []string
	}{
		// 両側で読み、例が無い
		{`rule 一覧にある(v: text) { describe "一覧にある" }`,
			`is 正しい when 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when not 一覧にある(名前)`,
			[]string{`rule "一覧にある" has no expression, so furumo cannot tell which value satisfies it. write example <value> in its { }`,
				`rule "一覧にある" has no expression, so furumo cannot tell which value does not satisfy it. write example not <value> in its { }`}},
		// 満たす側だけで読む。example だけを求める
		{`rule 一覧にある(v: text) { describe "一覧にある" }`,
			`is 正しい when 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when 名前 is "x"`,
			[]string{`rule "一覧にある" has no expression, so furumo cannot tell which value satisfies it. write example <value> in its { }`}},
		// 満たさない側だけで読む。example not だけを求める（example はある）
		{`rule 一覧にある(v: text) { describe "一覧にある"; example "a" }`,
			`is 正しい when not 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when 名前 is "x"`,
			[]string{`rule "一覧にある" has no expression, so furumo cannot tell which value does not satisfy it. write example not <value> in its { }`}},
		// 例が両側にある
		{`rule 一覧にある(v: text) { describe "一覧にある"; example "a"; example not "b" }`,
			`is 正しい when 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when not 一覧にある(名前)`, nil},
		// 式のある rule には求めない
		{`rule 一覧にある(v: text) { v matches "[a-c]" }`,
			`is 正しい when 一覧にある(名前)
  入力の検査.届け先を確かめる is 氏名が正しくない when not 一覧にある(名前)`, nil},
	} {
		var got []string
		for _, d := range build(t, deliverySpec, `values V {
  item 名前: text 1..5 by 購入者 { untested under "x"; untested over "x"; untested empty "x"; example "a" }
  `+c.rules+`
  入力の検査.届け先を確かめる `+c.rows+`
  入力の検査.届け先を確かめる is 郵便番号が正しくない external "x"
  入力の検査.届け先を確かめる is 電話番号が正しくない external "x"
}`) {
			if strings.Contains(d.Msg, "has no expression") {
				got = append(got, d.Msg)
			}
		}
		if len(got) != len(c.want) {
			t.Errorf("%s / %s:\n got %q\nwant %q", c.rules, c.rows, got, c.want)
			continue
		}
		for _, w := range c.want {
			if !containsString(got, w) {
				t.Errorf("%s: missing %q in %q", c.rules, w, got)
			}
		}
	}
}

const valuesUsecase = `usecase 入れる {
  from サーバー.入れる
  case 商品.販売 is 終了 { scenario 販売を終えた }
  case 商品.販売 is 販売中 {
    case 商品.在庫 is 無い { scenario 在庫が無い }
    case 商品.在庫 is 有る {
      case データベース.在庫と数を比べる is 足りる { scenario 入れる }
      case データベース.在庫と数を比べる is 在庫が足りない { scenario 足りない }
    }
  }
}
`

func pathDiags(t *testing.T, values string) []string {
	t.Helper()
	var out []string
	for _, d := range build(t, valuesShop+valuesUsecase, values) {
		if !strings.Contains(d.Msg, "read but not checked yet") && (strings.HasPrefix(d.Path, "b.") || strings.Contains(d.Msg, "values")) {
			out = append(out, d.Msg)
		}
	}
	return out
}

// 経路の条件が成り立たないシナリオはエラー。例の値が、どの成功の経路にも入らなければエラー。
func TestValuesPaths(t *testing.T) {
	const items = `  item 在庫数: int 0.. of サーバー.商品 { example 在庫数の例 }
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品 { example 1 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
`
	cases := []struct {
		name, rows string
		want       []string
	}{
		{"通れる", `  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数`, nil},
		{"通れない", `  データベース.在庫と数を比べる is 足りる when 在庫数 <= 0
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 1`,
			[]string{`scenario "入れる" has no values that reach it: "商品.在庫" is 有る and "データベース.在庫と数を比べる" returns 足りる cannot happen together under values "V"`}},
		{"例の値", `  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数`,
			[]string{`the examples of values "V" do not reach a result on any path. on the path from "サーバー.入れる", with the examples, "商品.在庫" is 有る cannot happen. change an example`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ex := "10"
			if c.name == "例の値" {
				ex = "0"
			}
			got := pathDiags(t, "values V {\n"+strings.Replace(items, "在庫数の例", ex, 1)+c.rows+"\n}")
			if len(got) != len(c.want) {
				t.Fatalf("diags = %q", got)
			}
			for i := range c.want {
				if got[i] != c.want[i] {
					t.Fatalf("diag = %q\nwant   %q", got[i], c.want[i])
				}
			}
		})
	}
}

// 同じ entity の given が2つある経路で、その entity の項目を、given の名前を付けずに使う呼び出しの結果の条件は、エラー。
func TestValuesTwoGivens(t *testing.T) {
	spec := strings.Replace(valuesShop, `    given 商品: 商品 "入れる商品"`, `    given 商品: 商品 "入れる商品"
    given 前の商品: 商品 "前に入れた商品"`, 1)
	var got []string
	for _, d := range build(t, spec+valuesUsecase, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..99 of サーバー.カート, サーバー.商品 { example 1 }
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
}`) {
		if strings.HasPrefix(d.Path, "b.") {
			got = append(got, d.Msg)
		}
	}
	want := `"データベース.在庫と数を比べる" is called on a path where "商品" has two givens ("商品", "前の商品"), so the values cannot tell which one "カートの数" belongs to. write the given name before the item, as "商品.カートの数"`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("diags = %q", got)
	}
}

// after の式が、結果に到達する経路の条件の中で、項目の範囲を出るか。
func TestValuesAfter(t *testing.T) {
	const head = `  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
`
	cases := []struct{ name, items, want string }{
		{"定数の上限", `  item カートの数: int 0..99 of サーバー.カート, サーバー.商品 { example 1 }
  after サーバー.入れる is 入れた { カートの数 to カートの数 + 1 }`,
			`after "サーバー.入れる" is "入れた", "カートの数" can become 100, outside 0..99, when "在庫数" is 100 and "カートの数" is 99. add a branch that handles it, or narrow the condition that leads to "入れた"`},
		{"名前を付けた上限", `  bound カートの上限: int of サーバー { example 99 }
  item カートの数: int 0..カートの上限 of サーバー.カート, サーバー.商品 { example 1 }
  after サーバー.入れる is 入れた { カートの数 to カートの数 + 1 }`,
			`after "サーバー.入れる" is "入れた", "カートの数" can become "カートの上限" + 1, outside 0..カートの上限, when "在庫数" is 10 and "カートの上限" is 9 and "カートの数" is 9.`},
		{"範囲に収まる", `  item カートの数: int 0..99 of サーバー.カート, サーバー.商品 { example 1 }
  assume 在庫数 <= 99
  after サーバー.入れる is 入れた { カートの数 to カートの数 + 1 }`, ``},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := pathDiags(t, "values V {\n"+head+c.items+"\n}")
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("diags = %q", got)
				}
				return
			}
			if len(got) != 1 || !strings.HasPrefix(got[0], c.want) {
				t.Fatalf("diags = %q\nwant %q", got, c.want)
			}
		})
	}
}

// 結果に付く値の、条件の重なりと漏れ。
func TestValuesAfterIs(t *testing.T) {
	got := pathDiags(t, `values V {
  item 在庫数: int 0..100 of サーバー.商品 { example 10 }
  item 送料: int 0..1000 of サーバー.入れる
  after サーバー.入れる is 入れた {
    送料 is 0 when 在庫数 >= 50
    送料 is 500 when 在庫数 >= 10 and 在庫数 <= 60
  }
}`)
	want := []string{
		`the conditions of "送料" after "サーバー.入れる" is "入れた" 0 and 500 overlap, for example when "在庫数" is 50. narrow the conditions`,
		`the conditions of "送料" after "サーバー.入れる" is "入れた" do not cover every value, for example when "在庫数" is 9. write a condition that handles it`,
	}
	if len(got) != 2 || !containsString(got, want[0]) || !containsString(got, want[1]) {
		t.Fatalf("diags = %q", got)
	}
}

// ユースケースのトリガーの entry の結果も、値の分岐として読む。一部の経路だけが通れないシナリオは警告。
func TestValuesFromEntryAndPartial(t *testing.T) {
	const uc = `system アプリ as 中 {
  entry 押す command by 購入者 {
    call サーバー.入れる() {
      when result 入れた { result 入れた }
      when fail 販売を終えた { fail 販売を終えた }
      when fail 在庫が足りない { fail 在庫が足りない }
    }
  }
}
usecase 押す {
  from アプリ.押す
  case サーバー.入れる is 入れた { scenario 入れた }
  case サーバー.入れる is 販売を終えた { scenario 終了 }
  case サーバー.入れる is 在庫が足りない { scenario 足りない }
}
`
	diags := func(values string) []string {
		var out []string
		for _, d := range build(t, valuesShop+uc, values) {
			if strings.Contains(d.Msg, "values") || strings.HasPrefix(d.Path, "b.") {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	got := diags(`values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  サーバー.入れる is 入れた when 在庫数 >= 1
  サーバー.入れる is 在庫が足りない when 在庫数 >= 1
  サーバー.入れる is 販売を終えた external "販売の状態で決まる"
  priority サーバー.入れる: external "数で決まる"
  assume 在庫数 >= 1
}`)
	want := `scenario "足りない" has 1 test case(s) that no values reach: "商品.在庫" is 無い cannot happen under the ranges and assume of values "V", with the state values on the path`
	if !containsString(got, want) {
		t.Fatalf("diags = %q", got)
	}
}

// 同じ entity の2件の given で読む state の分岐は、条件にせず、警告する。
func TestValuesSharedState(t *testing.T) {
	spec := `actor 購入者
shape 中 { }
system サーバー as 中 {
  entity 商品 { external "この題材の操作では作らない"; state 在庫: 有る { external "増える" } | 無い { external "減る" } }
  entry 比べる query by 購入者 {
    given 商品: 商品 "入れる商品"
    given 前の商品: 商品 "前の商品"
    when 商品.在庫 is 無い { fail 無い }
    when 商品.在庫 is 有る {
      when 前の商品.在庫 is 無い { result 前が無い }
      when 前の商品.在庫 is 有る { result 両方有る }
    }
  }
}
usecase 比べる {
  from サーバー.比べる
  case 商品.在庫 is 無い { scenario 無い }
  case 商品.在庫 is 有る {
    case 前の商品.在庫 is 無い { scenario 前が無い }
    case 前の商品.在庫 is 有る { scenario 両方有る }
  }
}
`
	var got []string
	for _, d := range build(t, spec, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}`) {
		if strings.HasPrefix(d.Path, "b.") {
			got = append(got, d.Msg)
		}
	}
	want := `"商品.在庫" is read for two givens ("前の商品", "商品") on a path of a usecase, so the values cannot tell which one its items belong to. the conditions of "商品.在庫" are not used on that path`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("diags = %q", got)
	}
}

// サーバーの entry をユースケースのトリガーにした経路で、そのentryの結果の条件も、経路の条件に入る。
func TestValuesFromEntryResult(t *testing.T) {
	got := pathDiags(t, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  サーバー.入れる is 入れた when 在庫数 is 0
  サーバー.入れる is 在庫が足りない when 在庫数 >= 1
  サーバー.入れる is 販売を終えた external "販売の状態で決まる"
}`)
	want := `scenario "入れる" has no values that reach it: "商品.在庫" is 有る and "サーバー.入れる" returns 入れた cannot happen together under values "V"`
	if !containsString(got, want) {
		t.Fatalf("diags = %q", got)
	}
}

// range: 両端が定数の時刻の範囲が日をまたげばエラー。境界の range は「下 <= 上」を仮定に足す。
func TestValuesRanges(t *testing.T) {
	got := valuesDiags(t, `values V {
  item 時刻: time minute of environment { example 12:00 }
  bound 開店: time minute of サーバー
  bound 閉店: time minute of サーバー
  range 深夜営業: 22:00 ..< 02:00
  range 営業時間: 開店 ..< 閉店
  商品.在庫 is 有る when 時刻 in 営業時間
  商品.在庫 is 無い when 時刻 < 開店 or 時刻 >= 閉店
}`)
	want := `range "深夜営業" has its lower end 22:00 after its upper end 02:00. a range of time does not cross midnight. write it as two comparisons joined by or, or with datetime`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("diags = %q", got)
	}
	// 漏れは、閉店が開店より前のときだけ起きる。range を書けば、開店 < 閉店 を仮定に足すので、漏れは無い
	rows := `  item 時刻: time minute of environment { example 12:00 }
  bound 開店: time minute of サーバー
  bound 閉店: time minute of サーバー
  商品.在庫 is 有る when 時刻 >= 開店
  商品.在庫 is 無い when 時刻 < 閉店 and 時刻 < 開店
`
	if got := valuesDiags(t, "values V {\n"+rows+"  range 営業時間: 開店 ..< 閉店\n}"); len(got) != 0 {
		t.Fatalf("with range: %q", got)
	}
	if got := valuesDiags(t, "values V {\n"+rows+"}"); len(got) != 1 || !strings.Contains(got[0], "do not cover every value") {
		t.Fatalf("without range: %q", got)
	}
}

// 一覧の条件（any、all、count）も、経路の条件として解く。
func TestValuesPathMany(t *testing.T) {
	got := pathDiags(t, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item 明細: many 0..3 of サーバー.カート { item 数: int 1..9 { example 1 }; example count 1 }
  商品.在庫 is 無い when count 明細 is 0
  商品.在庫 is 有る when count 明細 >= 1
  データベース.在庫と数を比べる is 足りる when count 明細 is 0 and all 明細.数 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when count 明細 >= 1 or any 明細.数 > 在庫数
}`)
	want := `scenario "入れる" has no values that reach it: "商品.在庫" is 有る and "データベース.在庫と数を比べる" returns 足りる cannot happen together under values "V"`
	if !containsString(got, want) {
		t.Fatalf("diags = %q", got)
	}
}

// アルファベットは、文字列の項目のまとまりごとに作る。別の項目の正規表現の文字は、記号の数に入らない。
func TestTextAlphabetPerGroup(t *testing.T) {
	chars := func(from rune) string {
		var sb strings.Builder
		for i := 0; i < 300; i++ {
			sb.WriteRune(from + rune(2*i))
		}
		return sb.String() // 文字ごとに別の記号になる
	}
	p1, p2 := chars(0x4E00), chars(0x5200)
	src := func(second string) string {
		return `values V {
  item a: text 1..5 by 購入者 { untested under "x"; untested over "x"; untested empty "x"; example "一" }
  item b: text 1..5 by 購入者 { untested under "x"; untested over "x"; untested empty "x"; example "刀" }
  商品.在庫 is 有る when a matches "` + p1 + `"
  商品.在庫 is 無い when not a matches "` + p1 + `"
  データベース.在庫と数を比べる is 足りる when ` + second + ` matches "` + p2 + `"
  データベース.在庫と数を比べる is 在庫が足りない when not ` + second + ` matches "` + p2 + `"
}`
	}
	note := "could not use the regular expressions of \"a\""
	for _, d := range valuesDiags(t, src("b")) {
		if strings.Contains(d, note) {
			t.Errorf("別の項目なのに、記号が上限を超えた: %s", d)
		}
	}
	found := false
	for _, d := range valuesDiags(t, src("a")) {
		found = found || strings.Contains(d, note)
	}
	if !found {
		t.Errorf("同じ項目の2つの正規表現で、記号が上限を超えない")
	}
}

// トップレベルの項目を2つのブロックが使うと、経路の条件は、2つのブロックの分岐を合わせて解く。
func TestValuesPathsAcrossBlocks(t *testing.T) {
	got := pathDiags(t, `item 在庫数: int 0.. of サーバー.商品 { example 10 }
values a {
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
  データベース.在庫と数を比べる is 足りる when 在庫数 <= 0
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 1
}`)
	want := `scenario "入れる" has no values that reach it: "商品.在庫" is 有る and "データベース.在庫と数を比べる" returns 足りる cannot happen together under values "a" and "b"`
	if !containsString(got, want) {
		t.Fatalf("diags = %q", got)
	}
	// ブロックの中の、同じ名前の別の項目なら、つながらない
	got = pathDiags(t, `values a {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  データベース.在庫と数を比べる is 足りる when 在庫数 <= 0
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 1
}`)
	for _, g := range got {
		if strings.Contains(g, "no values that reach it") {
			t.Fatalf("diags = %q", got)
		}
	}
	// 同じ名前で同じデータソースの、別の項目を、同じ経路で読む
	same := `item "在庫数" of values "b" and item "在庫数" of values "a" have the same name and the same source, and are read on the same path from "サーバー.入れる". they are two different items. if they are the same value, declare it once at the top level`
	if !containsString(got, same) {
		t.Fatalf("diags = %q", got)
	}
}

// 同じ名前の項目の警告: entity の組は、片方がもう片方に含まれれば同じデータソースとみなす。入れる人の項目とは比べない。
func TestValuesSameNameSource(t *testing.T) {
	src := func(second string) string {
		return `values a {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
  item 在庫数: int 0..99 ` + second + ` { untested under "x"; untested over "x"; example 10 }
  データベース.在庫と数を比べる is 足りる when 在庫数 <= 0
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 1
}`
	}
	has := func(got []string) bool {
		for _, g := range got {
			if strings.Contains(g, "have the same name and the same source") {
				return true
			}
		}
		return false
	}
	if got := pathDiags(t, src("of サーバー.カート, サーバー.商品")); !has(got) {
		t.Errorf("含まれる出どころで指摘しない: %q", got)
	}
	if got := pathDiags(t, src("by 購入者")); has(got) {
		t.Errorf("入れる人の項目を指摘した: %q", got)
	}
}
