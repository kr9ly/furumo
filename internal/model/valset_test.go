package model

import (
	"slices"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

const setGivenSpec = `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" } }
  decision 金額を判定する() { result 多い; result 少ない }
  entry 未出荷の注文をまとめる command by 担当者 {
    describe "未出荷の注文をまとめる"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when count 対象 >= 2 and sum 対象.合計 > 1000
  サーバー.金額を判定する is 少ない when count 対象 < 2 or sum 対象.合計 <= 1000
}
`

// 集合を受け取る given の名前は、件数と、中の項目の合計で読める。集合の given は、まだ全体ではエラー。
func TestValuesReadSetGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", setGivenSpec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note && !strings.Contains(d.Msg, "not supported yet") && !strings.Contains(d.Msg, "transition") {
			t.Errorf("集合を読めない: %s", d.Msg)
		}
	}
}

// 同じ名前の集合が、違う entity を指す操作があるときは、どの集合か決まらない。
func TestValuesSetGivenAmbiguous(t *testing.T) {
	src := strings.Replace(setGivenSpec, "  decision 金額を判定する", `  entity 返品 { external "この題材の操作では作らない"; state 受付: 受付中 { describe "受け付け中の返品" } }
  entry 返品をまとめる command by 担当者 {
    describe "返品をまとめる"
    given 対象: 返品 [*]
    result まとめた
  }
  decision 金額を判定する`, 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, `"対象" is a set of records in one operation and something else in another`) {
			return
		}
	}
	t.Error("どの集合か決まらない名前のエラーが出ない")
}

// 「any 一覧」を通った経路のテストデータは、件数が0件にならない。
func TestSetGivenConditionPinsCount(t *testing.T) {
	src := strings.Replace(setGivenSpec, `    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}`, `    when none 対象 { result 対象なし }
    when any 対象 {
      call 金額を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case none 対象 { scenario 対象なし }
    case any 対象 {
      case サーバー.金額を判定する is 多い { scenario 多い }
      case サーバー.金額を判定する is 少ない { scenario 少ない }
    }
  }
}`, 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "出荷が「未出荷」の注文（合計）") || strings.Contains(doc, "注文が0件") ||
		!strings.Contains(doc, "出荷が「未出荷」の注文に、合計が0の注文が1件以上ある") {
		t.Errorf("any を通る経路に0件の行がある:\n%s", doc)
	}
}

// 集合を受け取る given の値の項目の条件は、集合の全部の件が満たす。none を通った経路には当てない。
func TestSetGivenValueCondition(t *testing.T) {
	src := strings.Replace(setGivenSpec, "{ 出荷 is 未出荷 }", "{ 出荷 is 未出荷 and 合計 >= 1000 }", 1)
	f, errs := syntax.Parse("g.furumospec", src+`usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "出荷が「未出荷」で合計が1000以上の注文（合計）") || strings.Contains(doc, "(0)") {
		t.Errorf("条件に合わない件を準備している:\n%s", doc)
	}
}

// 値の項目の条件は、or でつないでも、集合の全部の件が満たす。
func TestSetGivenValueConditionOr(t *testing.T) {
	src := strings.Replace(setGivenSpec, "{ 出荷 is 未出荷 }", "{ 合計 >= 1000 or 合計 < 10 }", 1)
	f, errs := syntax.Parse("g.furumospec", src+`usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "condition") && strings.Contains(d.Msg, "対象") {
			t.Errorf("or の条件がエラー: %s", d.Msg)
		}
	}
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "合計が1000以上か10より小さい注文（合計）") || strings.Contains(doc, "(500)") {
		t.Errorf("条件に合わない件を準備している:\n%s", doc)
	}
}

// 合計を読む一覧で、値の条件に合う件がありえないとき（全部の件が1000以上で、合計が0の件）は、件数の上限で打ち切ったことにしない。
func TestSumUnsatElementIsNotLimit(t *testing.T) {
	src := strings.Replace(setGivenSpec, "{ 出荷 is 未出荷 }", "{ 合計 >= 1000 }", 1)
	src = strings.Replace(src, "when count 対象 >= 2 and sum 対象.合計 > 1000", "when sum 対象.合計 > 1000", 1)
	src = strings.Replace(src, "when count 対象 < 2 or sum 対象.合計 <= 1000", "when sum 対象.合計 <= 1000", 1)
	f, errs := syntax.Parse("g.furumospec", src+`usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "合計が1000以上の注文（合計）") || strings.Contains(doc, "上限で止まった") {
		t.Errorf("ありえない行を、上限で打ち切ったことにしている:\n%s", doc)
	}
}

// 値が読む集合と同じ entity の given。2つの集合は、条件が同じ state の違う値でなければエラー。1件の given は、集合に入るかを、
// 経路の条件か given の条件が言わなければエラー。
func TestSetGivenSharedEntity(t *testing.T) {
	call := `    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
`
	usecase := `usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`
	for _, c := range []struct {
		given, want string
	}{
		{`given 全部: 注文 [*]`, "has the same entity"},
		{`given 出荷した: 注文 [*] { 出荷 is 出荷済み }`, ""},
		{`given 一件: 注文 "取り下げる注文"`, "does not say whether"},
		{`given 一件: 注文 "取り下げる注文"
    when 一件.出荷 is 出荷済み { result 出荷済みは対象外 }
    when 一件.出荷 is 未出荷 { result 対象外ではない }`, ""},
	} {
		src := strings.Replace(setGivenSpec, call, "    "+c.given+"\n"+call, 1) + usecase
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		var got []string
		for _, d := range diags {
			if strings.Contains(d.Msg, "has the same entity") || strings.Contains(d.Msg, "does not say whether") {
				got = append(got, d.Msg)
			}
		}
		if c.want == "" && len(got) > 0 || c.want != "" && !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("%s: エラーが %q（期待は %q）", c.given, got, c.want)
		}
	}
}

func TestMemberOfReadCollection(t *testing.T) {
	src := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity グループ {
    state 状態: 有効 { describe "使っているグループ" }
    references 会員: 会員 [*] inverse グループ "グループの会員"
  }
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "登録した会員" }
    references グループ: グループ [1] "会員が入っているグループ"
  }
  decision 人数を判定する() { result 多い; result 少ない }
  entry 人数を調べる command by 担当者 {
    describe "人数を調べる"
    given 一件: 会員 "調べる会員"
    given 元: 一件.グループ
    call 人数を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}
values 会員の値 {
  item ポイント: int 0..1000 of サーバー.会員 { describe "会員のポイント"; example 10 }
  サーバー.人数を判定する is 多い when count 元.会員 >= 2
  サーバー.人数を判定する is 少ない when count 元.会員 < 2
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "values read") || strings.Contains(d.Msg, "reads the set") {
			t.Errorf("集合に入る given を読めない: %v", d)
		}
	}
	// 調べる会員は、人数に入る。0件のテストデータは無い
	if data := renderTestData(t, m); strings.Contains(data, "0件") {
		t.Errorf("調べる会員の入らない値を準備している:\n%s", data)
	}
}

// 「delete all」のあとに集合を読むとエラー。消す前に読むのはよい。
func TestReadSetAfterDeleteAll(t *testing.T) {
	call := `    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
`
	for _, c := range []struct {
		body string
		want bool
	}{
		{"    delete all 対象\n" + call, true},
		{strings.Replace(call, "result 多い }", "delete all 対象; result 多い }", 1), false},
	} {
		src := strings.Replace(setGivenSpec, call, c.body, 1) + `usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		got := false
		for _, d := range diags {
			got = got || strings.Contains(d.Msg, `scenario "多い" has no values that reach it`)
		}
		if got != c.want {
			t.Errorf("%s: エラーが %v（期待は %v）", c.body, got, c.want)
		}
	}
}

// 「delete all 名前.関連端」のあとは、その集合を0件として解く。消す前に読むのは、いまの件数。
func TestReadRelationAfterDeleteAll(t *testing.T) {
	spec := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity グループ { external "この題材の操作では作らない"
    state 状態: 有効
    references 会員: 会員 [*] inverse グループ "グループの会員"
  }
  entity 会員 {
    state 状態: 有効
    references グループ: グループ [1] "会員のグループ"
  }
  decision 人数を判定する() { result 多い; result 少ない }
  entry 人数を調べる command by 担当者 {
    given 元: グループ "調べるグループ"
BODY
  }
}
values 会員の値 {
  サーバー.人数を判定する is 多い when count 元.会員 >= 3
  サーバー.人数を判定する is 少ない when count 元.会員 < 3
}
usecase 人数を調べる by 担当者 {
  from サーバー.人数を調べる {
    case サーバー.人数を判定する is 多い { scenario 多い }
    case サーバー.人数を判定する is 少ない { scenario 少ない }
  }
}
`
	call := `    call 人数を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }`
	for _, c := range []struct {
		body string
		want bool
	}{
		{"    delete all 元.会員\n" + call, true},
		{strings.Replace(call, "result 多い }", "delete all 元.会員; result 多い }", 1), false},
	} {
		f, errs := syntax.Parse("g.furumospec", strings.Replace(spec, "BODY", c.body, 1))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		got := false
		for _, d := range diags {
			got = got || strings.Contains(d.Msg, `scenario "多い" has no values that reach it`)
		}
		if got != c.want {
			t.Errorf("%s: エラーが %v（期待は %v）: %v", c.body, got, c.want, diags)
		}
	}
}

// 集合に入る1件の given があると、件数は、入るレコードの数より少なくならない。
func TestSetGivenCountsMembers(t *testing.T) {
	const spec = `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 件数を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 }
GIVENS
    call 件数を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
CLOSE
  }
}
values 注文の値 {
  サーバー.件数を判定する is 多い when count 対象 >= N
  サーバー.件数を判定する is 少ない when count 対象 < N
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
CASES
  }
}
`
	cases := `case サーバー.件数を判定する is 多い { scenario 多い }
case サーバー.件数を判定する is 少ない { scenario 少ない }`
	for _, c := range []struct {
		name, givens, close, cases, n string
		want                          bool // 「少ない」に着く値が無い
	}{
		{"1件が入り、0件を読む", `given 一件: 注文
when 一件.出荷 is 出荷済み { result 対象外 }
when 一件.出荷 is 未出荷 {`, "}", "case 一件.出荷 is 出荷済み { scenario 対象外 }\ncase 一件.出荷 is 未出荷 {\n" + cases + "\n}", "1", true},
		{"1件が入り、1件以下を読む", `given 一件: 注文
when 一件.出荷 is 出荷済み { result 対象外 }
when 一件.出荷 is 未出荷 {`, "}", "case 一件.出荷 is 出荷済み { scenario 対象外 }\ncase 一件.出荷 is 未出荷 {\n" + cases + "\n}", "2", false},
	} {
		src := strings.NewReplacer("GIVENS", c.givens, "CLOSE", c.close, "CASES", c.cases, "N", c.n).Replace(spec)
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		got := false
		for _, d := range diags {
			got = got || strings.Contains(d.Msg, "has no values that reach it")
		}
		if got != c.want {
			t.Errorf("%s: エラーが %v（期待は %v）: %v", c.name, got, c.want, diags)
		}
	}
}

// delete したレコードは、消したあとの集合の件数と合計に入らない。
func TestSetGivenCountsAfterDelete(t *testing.T) {
	spec := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 件数を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    given 一件: 注文 "取り下げる注文"
    when 一件.出荷 is 出荷済み { result 対象外 }
    when 一件.出荷 is 未出荷 {
      delete 一件
      call 件数を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
values 注文の値 {
  サーバー.件数を判定する is 多い when count 対象 >= 1
  サーバー.件数を判定する is 少ない when count 対象 < 1
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
    case 一件.出荷 is 出荷済み { scenario 対象外 }
    case 一件.出荷 is 未出荷 {
      case サーバー.件数を判定する is 多い { scenario 多い }
      case サーバー.件数を判定する is 少ない { scenario 少ない }
    }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", spec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラーか警告が出た: %v", d)
		}
	}
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "削除後の出荷が「未出荷」の注文が0件") {
		t.Errorf("削除後の0件の行が無い:\n%s", doc)
	}
}

// 2件の given が入る集合は、番号ごとに別のレコードにして解く。同じレコードかを経路が言わなければ、エラー。
func TestSetGivenTwoMembers(t *testing.T) {
	spec := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 合計を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    given 一件目: 注文 "一件目の注文"
    given 二件目: 注文 "二件目の注文"
BODY
  }
}
values 注文の値 {
  item 合計: int 0..1000 of サーバー.注文 { example 100 }
  サーバー.合計を判定する is 多い when sum 対象.合計 > 300 and 一件目.合計 >= 0 and 二件目.合計 >= 0
  サーバー.合計を判定する is 少ない when sum 対象.合計 <= 300
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
CASES
  }
}
`
	call := `call 合計を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }`
	cases := `case サーバー.合計を判定する is 多い { scenario 多い }
case サーバー.合計を判定する is 少ない { scenario 少ない }`
	states := func(inner string) string {
		return "when 一件目.出荷 is 出荷済み { result 対象外 }\nwhen 一件目.出荷 is 未出荷 {\nwhen 二件目.出荷 is 出荷済み { result 対象外 }\nwhen 二件目.出荷 is 未出荷 {\n" + inner + "\n}\n}"
	}
	stateCases := func(inner string) string {
		return "case 一件目.出荷 is 出荷済み { scenario 一件目 }\ncase 一件目.出荷 is 未出荷 {\ncase 二件目.出荷 is 出荷済み { scenario 二件目 }\ncase 二件目.出荷 is 未出荷 {\n" + inner + "\n}\n}"
	}
	for _, c := range []struct {
		body, cases, want string
	}{
		{"when 二件目 is 一件目 { result 同じ }\nwhen 二件目 is not 一件目 {\n" + states(call) + "\n}",
			"case 二件目 is 一件目 { scenario 同じ }\ncase 二件目 is not 一件目 {\n" + stateCases(cases) + "\n}", ""},
		{states(call), stateCases(cases), "are the same record"},
	} {
		f, errs := syntax.Parse("g.furumospec", strings.NewReplacer("BODY", c.body, "CASES", c.cases).Replace(spec))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		var got []string
		for _, d := range diags {
			if !d.Note {
				got = append(got, d.Msg)
			}
		}
		if c.want == "" {
			if len(got) > 0 {
				t.Errorf("エラーか警告が出た: %q", got)
				continue
			}
			// 合計が0の2件は、一覧にも2件
			if doc := renderTestDataScope(t, m, []string{"サーバー"}); !strings.Contains(doc, "(「一件目の注文」0) (「二件目の注文」0)") {
				t.Errorf("2件が別のレコードになっていない:\n%s", doc)
			}
		} else if !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("エラーが %q（期待は %q）", got, c.want)
		}
	}
}

// 集合の合計の条件を含む組み合わせの行は、条件の文が、行の値の組の合計と同じ向きになる。
func TestSetSumComboText(t *testing.T) {
	src := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  entity 見積 { external "この題材の操作では作らない"; state 状況: 作成中 }
  decision 合計を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    given 一件目: 見積 "一件目の見積"
    given 二件目: 見積 "二件目の見積"
    call 合計を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}
values 注文の値 {
  item 合計: int 0..1000 of サーバー.注文 { example 100 }
  item 額: int 0..1000 of サーバー.見積 { example 100 }
  サーバー.合計を判定する is 多い when sum 対象.合計 > 300 and 一件目.額 >= 0 and 二件目.額 >= 0
  サーバー.合計を判定する is 少ない when sum 対象.合計 <= 300
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
    case サーバー.合計を判定する is 多い { scenario 多い }
    case サーバー.合計を判定する is 少ない { scenario 少ない }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	for _, line := range strings.Split(renderTestDataScope(t, m, []string{"サーバー"}), "\n") {
		// 「多い」の行（番号1）は、合計が300より大きい値の組
		if strings.HasPrefix(line, "| 1 |") && strings.Contains(line, "300以下") {
			t.Errorf("条件の文が、値の組と合わない: %s", line)
		}
	}
}

// 値の項目の条件がある集合では、1件の given は、条件を満たすときだけ入る。
func TestSetGivenValueCondMember(t *testing.T) {
	spec := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 件数を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 and 合計 >= 1000 }
    given 一件: 注文 "取り下げる注文"
    when 一件.出荷 is 出荷済み { result 対象外 }
    when 一件.出荷 is 未出荷 {
      call 件数を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { example 500 }
  サーバー.件数を判定する is 多い when count 対象 >= 1 ROW
  サーバー.件数を判定する is 少ない when count 対象 < 1 ROW
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
    case 一件.出荷 is 出荷済み { scenario 対象外 }
    case 一件.出荷 is 未出荷 {
      case サーバー.件数を判定する is 多い { scenario 多い }
      case サーバー.件数を判定する is 少ない { scenario 少ない }
    }
  }
}
`
	for _, c := range []struct {
		row, want string
	}{
		// 0件を読む行は、レコードの合計が1000より小さいときだけ
		{"and 一件.合計 >= 1000", "has no values that reach it"},
		{"and 一件.合計 >= 0", ""},
		// 値がレコードの合計を読まなくても、入るかは合計で決まるので、足して解く
		{"", ""},
	} {
		f, errs := syntax.Parse("g.furumospec", strings.ReplaceAll(spec, "ROW", c.row))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		var got []string
		for _, d := range diags {
			if !d.Note && (strings.Contains(d.Msg, "has no values") || strings.Contains(d.Msg, "value item")) {
				got = append(got, d.Msg)
			}
		}
		if c.want == "" && len(got) > 0 || c.want != "" && !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("%q: エラーが %q（期待は %q）", c.row, got, c.want)
		}
	}
}

// 値が1件の given の項目を読まなくても、集合の条件が読む項目は、準備する列にする。
func TestSetGivenValueCondColumn(t *testing.T) {
	src := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 件数を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 and 合計 >= 1000 }
    given 一件: 注文 "取り下げる注文"
    when 一件.出荷 is 出荷済み { result 対象外 }
    when 一件.出荷 is 未出荷 {
      call 件数を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { example 500 }
  サーバー.件数を判定する is 多い when count 対象 >= 3
  サーバー.件数を判定する is 少ない when count 対象 < 3
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
    case 一件.出荷 is 出荷済み { scenario 対象外 }
    case 一件.出荷 is 未出荷 {
      case サーバー.件数を判定する is 多い { scenario 多い }
      case サーバー.件数を判定する is 少ない { scenario 少ない }
    }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if doc := renderTestDataScope(t, m, []string{"サーバー"}); !strings.Contains(doc, "「取り下げる注文」の合計") {
		t.Errorf("準備する列が出ない:\n%s", doc)
	}
}

// 値の項目の条件がある集合で、件数だけを読むときも、一覧の全部の要素が条件に合う。
func TestSetElementsMeetValueCondition(t *testing.T) {
	src := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  entity 注文 { external "この題材の操作では作らない"; state 出荷: 未出荷 | 出荷済み }
  decision 件数を判定する() { result 多い; result 少ない }
  entry 調べる command by 担当者 {
    given 対象: 注文 [*] { 出荷 is 未出荷 and 合計 >= 1000 }
    call 件数を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { example 500 }
  サーバー.件数を判定する is 多い when count 対象 >= 3
  サーバー.件数を判定する is 少ない when count 対象 < 3
}
usecase 調べる by 担当者 {
  from サーバー.調べる {
    case サーバー.件数を判定する is 多い { scenario 多い }
    case サーバー.件数を判定する is 少ない { scenario 少ない }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDataScope(t, m, []string{"サーバー"})
	// 集合の列の要素は、条件に合う値。(500) は、条件に合わないレコードの列にだけ出る
	for _, want := range []string{"件 | (1000) (1000) (1000) | - | - |", "が2件 | (1000) (1000) | (1000) | (500) |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("一覧の要素が、集合の条件に合わない:\n%s", doc)
		}
	}
}

// 「delete all」のあとの件数を計算に使う式は、0件として解けないのでエラー。
func TestCalculateSetAfterDeleteAll(t *testing.T) {
	src := strings.Replace(setGivenSpec, "    call 金額を判定する() {", "    delete all 対象\n    call 金額を判定する() {", 1)
	src = strings.Replace(src, "sum 対象.合計 > 1000", "sum 対象.合計 + count 対象 > 1000", 1) + `usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, `after "delete all"`) }) {
		t.Errorf("エラーが出ない: %v", diags)
	}
}

// 値の条件がある集合に2件の given のレコードが両方入るなら、集合は2件以上になる。
func TestSetGivenValueCondTwoMembers(t *testing.T) {
	src := `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }
  decision 金額を判定する() { result 多い; result 少ない }
  entry 未出荷の注文をまとめる command by 担当者 {
    describe "未出荷の注文をまとめる"
    given 対象: 注文 [*] { 出荷 is 未出荷 and 合計 >= 1000 }
    given 古い注文: 注文 "取り下げる注文"
    given 新しい注文: 注文 "足す注文"
    when 新しい注文 is not 古い注文 {
      when 古い注文.出荷 is 出荷済み { result 対象外 }
      when 古い注文.出荷 is 未出荷 {
        when 新しい注文.出荷 is 出荷済み { result 対象外 }
        when 新しい注文.出荷 is 未出荷 {
          call 金額を判定する() {
            when result 多い { result 多い }
            when result 少ない { result 少ない }
          }
        }
      }
    }
    when 新しい注文 is 古い注文 { result 対象外 }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when count 対象 >= 2
  サーバー.金額を判定する is 少ない when count 対象 < 2 and 古い注文.合計 >= 1000 and 新しい注文.合計 >= 1000
}
usecase 未出荷の注文をまとめる by 担当者 {
  from サーバー.未出荷の注文をまとめる {
    case 新しい注文 is not 古い注文 {
      case 古い注文.出荷 is 未出荷 {
        case 新しい注文.出荷 is 未出荷 {
          case サーバー.金額を判定する is 多い { scenario 多い }
          case サーバー.金額を判定する is 少ない { scenario 少ない }
        }
      }
    }
  }
}
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool {
		return strings.Contains(d.Msg, `scenario "少ない" has no values that reach it`)
	}) {
		t.Errorf("2件のレコードが別の要素になっていない: %v", diags)
	}
}

// 集合のレコードごとに、多重度 1 の関連端をたどった先の項目を読む。レコードごとの値を、集合の列に並べる。
func TestReadReferenceFromEachRecord(t *testing.T) {
	for _, src := range []string{`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 {
    state 注文: 未注文 { describe "未注文の明細" }
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all カート.明細.数量 <= カート.明細.商品.在庫数
  サーバー.在庫を引き当てる is 在庫不足 when any カート.明細.数量 > カート.明細.商品.在庫数
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`, `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    state 注文: 未注文 { describe "未注文の明細" }
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 [*] { カート is カート }
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all 対象.数量 <= 対象.商品.在庫数
  サーバー.在庫を引き当てる is 在庫不足 when any 対象.数量 > 対象.商品.在庫数
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`} {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if !d.Note && strings.Contains(d.Msg, "商品") {
				t.Errorf("エラーが出る: %v", d)
			}
		}
		if doc := renderTestDataScope(t, m, []string{"サーバー"}); !strings.Contains(doc, "（数量, 商品の在庫数）") {
			t.Errorf("先の項目が、集合の列に並ばない:\n%s", doc)
		}
		// 0..1 の関連端は、指していないレコードの扱いが要るので、エラー
		f, errs = syntax.Parse("g.furumospec", strings.Replace(src, `references 商品: 商品 [1]`, `references 商品: 商品 [0..1]`, 1))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags = Build([]*syntax.File{f})
		if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, "has multiplicity 0..1") }) {
			t.Errorf("エラーが出ない: %v", diags)
		}
	}
}

// create で名前を付けて作るレコードの項目は、同じ entity の given があっても書ける。
func TestCreatedRecordBesideGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    state 注文: 未注文 { describe "未注文の明細" }
    unique カート, 商品
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  entry 商品を追加する command by 購入者 {
    describe "商品をカートに追加する"
    given カート: カート "購入者のカート"
    given 商品: 商品 "追加する商品"
    given 追加済み: 明細 [0..1] { カート is カート and 商品 is 商品 }
    given おまけ: 商品 "おまけの商品"
    when 追加済み is null {
      create 新しい明細: 明細 "追加した明細" { カート = カート; 商品 = おまけ; 数量 = 1 }
      result 追加した
    }
    when 追加済み is not null {
      call 数量を確かめる() {
        when result 追加できる {
          result 増やした
        }
        when result 上限 { result 上限 }
      }
    }
  }
  decision 数量を確かめる() { result 追加できる; result 上限 }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.数量を確かめる is 追加できる when 追加済み.数量 < 99
  サーバー.数量を確かめる is 上限 when 追加済み.数量 is 99
  after サーバー.商品を追加する is 増やした { 追加済み.数量 to 追加済み.数量 + 1 }
}
usecase 商品を追加する by 購入者 {
  from サーバー.商品を追加する {
    case 追加済み is null { scenario 追加した }
    case 追加済み is not null {
      case サーバー.数量を確かめる is 追加できる { scenario 増やした }
      case サーバー.数量を確かめる is 上限 { scenario 上限 }
    }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "is not a given of") {
			t.Errorf("エラーが出る: %v", d)
		}
	}
	// 作ったレコードの値は、given のレコードと別でも、同じ場合でも、事後条件に出る。
	// 2つの経路は、関連端を作成の行にまとめると同じ行になるので、テストケースは1つ
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "「追加した明細」が作成される: カートは「購入者のカート」、商品は「おまけの商品」、数量は1"); n != 1 {
		t.Errorf("事後条件の行が %d（期待は 1）:\n%s", n, data)
	}
}

// たどる先の項目は、集合の条件か経路が「同じレコード」と言うときは同じ値。言わないレコードどうしは、値が違ってよい。
func TestReadReferenceFromEachRecordSameRecord(t *testing.T) {
	render := func(src string) string {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, _ := Build([]*syntax.File{f})
		return renderTestDataScope(t, m, []string{"サーバー"})
	}
	// ネットショップの形。同じ商品の明細は1件（unique カート, 商品）
	if doc := render(`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 {
    state 注文: 未注文 { describe "未注文の明細" }
    unique カート, 商品
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all カート.明細.数量 <= カート.明細.商品.在庫数
  サーバー.在庫を引き当てる is 在庫不足 when any カート.明細.数量 > カート.明細.商品.在庫数
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`); !strings.Contains(doc, "（数量, 商品の在庫数）") {
		t.Errorf("列が出ない:\n%s", doc)
	}
	// 集合の条件が「商品 is 商品」なら、どのレコードの在庫数も、given の商品の在庫数
	doc := render(`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    state 注文: 未注文 { describe "未注文の明細" }
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    given 商品: 商品 "調べる商品"
    given 対象: 明細 [*] { カート is カート and 商品 is 商品 }
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all 対象.数量 <= 対象.商品.在庫数
  サーバー.在庫を引き当てる is 在庫不足 when any 対象.数量 > 対象.商品.在庫数 and 商品.在庫数 >= 5
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`)
	if !strings.Contains(doc, "| 5 | (6, 5) |") || strings.Contains(doc, "| 10 | (3, 2)") {
		t.Errorf("在庫数が given の商品と違う:\n%s", doc)
	}
	// 1件の given が集合にあるなら、そのレコードの要素の在庫数は、given のレコードの商品の在庫数
	doc = render(`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    state 注文: 未注文 { describe "未注文の明細" }
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    given 一件: 明細 "確かめる明細"
    given 対象: 明細 [*] { 注文 is 未注文 }
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all 対象.数量 <= 対象.商品.在庫数
  サーバー.在庫を引き当てる is 在庫不足 when any 対象.数量 > 対象.商品.在庫数 and 一件.商品.在庫数 >= 50 and 一件.数量 >= 1
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`)
	if !strings.Contains(doc, "(「確かめる明細」3, 50)") {
		t.Errorf("given のレコードの要素の在庫数が違う:\n%s", doc)
	}
}

// ほかの any から必ず成り立つ any は、同じレコードで満たす。境界の値（11、99）は落ちない。
func TestImpliedAnyShares(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 {
    state 注文: 未注文 { describe "未注文の明細" }
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  decision 在庫を引き当てる() { result 引当完了; result 在庫不足 }
  entry 在庫を確かめる command by 購入者 {
    describe "カートの在庫を確かめる"
    given カート: カート "購入者のカート"
    call 在庫を引き当てる() {
      when result 引当完了 { result 引当完了 }
      when result 在庫不足 { result 在庫不足 }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0..1000 of サーバー.商品 { describe "商品の在庫数"; example 10 }
  サーバー.在庫を引き当てる is 引当完了 when all カート.明細.数量 <= 10
  サーバー.在庫を引き当てる is 在庫不足 when any カート.明細.数量 > 10
}
usecase 在庫を確かめる by 購入者 {
  from サーバー.在庫を確かめる {
    case サーバー.在庫を引き当てる is 引当完了 { scenario 引当完了 }
    case サーバー.在庫を引き当てる is 在庫不足 { scenario 在庫不足 }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !strings.Contains(d.Msg, "has no outgoing transition") {
			t.Fatalf("エラー: %v", d)
		}
	}
	data := renderTestData(t, m)
	for _, want := range []string{"| (11) |", "| (99) |"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

// delete するレコードの、関連端をたどった先の値も準備する。条件が「商品 is 商品」なら、その値は given の商品の値。
// 集合と同じ関連端の条件を書いた given は、経路が何も言わなくても、集合に入っている。
func TestReadReferenceOfDeletedRecord(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中の商品" } | 販売終了 { describe "販売を終えた商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
    unique カート, 商品
  }
  decision 在庫を確かめる() { result 在庫あり; result 在庫不足 }
  decision 数を確かめる() { result 追加できる; result 上限; result 不足 }
  decision 在庫があるかを確かめる() { result ある; result 無い }
  decision 金額を確かめる() { result 無料; result 有料 }
  entry 追加する command by 購入者 {
    describe "商品をカートに追加する"
    given カート: カート "購入者のカート"
    given 商品: 商品 "追加する商品"
    given 追加済み: 明細 [0..1] { カート is カート and 商品 is 商品 }
    when 追加済み is null {
      call 在庫があるかを確かめる() {
        when result ある {
          create 追加済み { カート = カート; 商品 = 商品; 数量 = 1 }
          result 追加した
        }
        when result 無い { result 在庫不足 }
      }
    }
    when 追加済み is not null {
      call 数を確かめる() {
        when result 追加できる { result 増やした }
        when result 上限 { result 上限 }
        when result 不足 { result 在庫不足 }
      }
    }
  }
  entry 削除する command by 購入者 {
    describe "商品をカートから削除する"
    given カート: カート "購入者のカート"
    given 商品: 商品 "削除する商品"
    given 対象: 明細 [0..1] { カート is カート and 商品 is 商品 }
    given 残り: 明細 [*] { カート is カート }
    when 対象 is null { fail 失敗 }
    when 対象 is not null {
      delete 対象
      call 金額を確かめる() {
        when result 無料 { result 無料 }
        when result 有料 { result 有料 }
      }
    }
  }
  entry 確定する command by 購入者 {
    describe "注文を確定する"
    given カート: カート "購入者のカート"
    given 中身: 明細 [*] { カート is カート }

    when none 中身 { result カートが空 }
    when any 中身 {
      call 在庫を確かめる() {
        when result 在庫あり { delete all カート.明細; result 確定した }
        when result 在庫不足 { result 在庫不足 }
      }
    }
  }
}
values カートの値 {
  bound 上限数: int of サーバー { describe "1つの商品の上限"; example 99 }
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 在庫数: int 0.. of サーバー.商品 { describe "商品の在庫数"; example 10 }
  item 価格: int 0.. of サーバー.商品 { describe "商品の価格"; example 100 }
  サーバー.在庫があるかを確かめる is ある when 商品.在庫数 >= 1
  サーバー.在庫があるかを確かめる is 無い when 商品.在庫数 < 1
  サーバー.数を確かめる is 追加できる when 追加済み.数量 + 1 <= 商品.在庫数 and 追加済み.数量 < 上限数
  サーバー.数を確かめる is 上限 when 追加済み.数量 >= 上限数
  サーバー.数を確かめる is 不足 when 追加済み.数量 + 1 > 商品.在庫数 and 追加済み.数量 < 上限数
  サーバー.在庫を確かめる is 在庫あり when all 中身.数量 <= 中身.商品.在庫数
  サーバー.在庫を確かめる is 在庫不足 when any 中身.数量 > 中身.商品.在庫数
  サーバー.金額を確かめる is 無料 when all 残り.商品.価格 < 商品.価格
  サーバー.金額を確かめる is 有料 when any 残り.商品.価格 >= 商品.価格
  after サーバー.数を確かめる is 追加できる { 追加済み.数量 to 追加済み.数量 + 1 }
}
usecase 追加 by 購入者 {
  from サーバー.追加する {
    case サーバー.在庫があるかを確かめる is ある { scenario 新しく追加 }
    case サーバー.在庫があるかを確かめる is 無い { scenario 在庫なし }
    case サーバー.数を確かめる is 追加できる { scenario 追加できた }
    case サーバー.数を確かめる is 上限 { scenario 上限 }
    case サーバー.数を確かめる is 不足 { scenario 在庫不足 }
  }
}
usecase 削除 by 購入者 {
  from サーバー.削除する {
    case サーバー.金額を確かめる is 無料 { scenario 無料 }
    case サーバー.金額を確かめる is 有料 { scenario 有料 }
  }
}
usecase 確定 by 購入者 {
  from サーバー.確定する {
    scenario 空
    case サーバー.在庫を確かめる is 在庫あり { scenario 確定 }
    case サーバー.在庫を確かめる is 在庫不足 { scenario 不足 }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "残り") {
			t.Errorf("削除後の集合を読めない: %v", d)
		}
	}
	data := renderTestData(t, m)
	if want := "| 100 | (99) (100) |"; !strings.Contains(data, want) {
		t.Errorf("%q が無い:\n%s", want, data)
	}
}

// 関連端の集合を読むとき、同じ entity の given が入るかを経路が言わなければエラー。言えば、その件を集合に入れて解く。
func TestRelationCollectionAndGiven(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  decision 合計を確かめる() { result 超える; result 超えない }
  entry 変える command by 購入者 {
    describe "明細の数量を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 "選んだ明細"
    call 合計を確かめる() {
      when result 超える { result 超える }
      when result 超えない { result 超えない }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.合計を確かめる is 超える when 対象.数量 > 10 and all カート.明細.数量 <= 10
  サーバー.合計を確かめる is 超えない when 対象.数量 <= 10 or any カート.明細.数量 > 10
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case サーバー.合計を確かめる is 超える { scenario 超える }
    case サーバー.合計を確かめる is 超えない { scenario 超えない }
  }
}
`, `does not say whether the given "対象" is in it. split with "when 対象.カート is カート"`},
		// 数量が11以上の対象が入るので、全部が10以下の分岐は起きない
		{`actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  decision 合計を確かめる() { result 超える; result 超えない }
  entry 変える command by 購入者 {
    describe "明細の数量を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 "選んだ明細"
    when 対象.カート is カート {
      call 合計を確かめる() {
        when result 超える { result 超える }
        when result 超えない { result 超えない }
      }
    }
    when 対象.カート is not カート { fail 失敗 }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.合計を確かめる is 超える when 対象.数量 > 10 and all カート.明細.数量 <= 10
  サーバー.合計を確かめる is 超えない when 対象.数量 <= 10 or any カート.明細.数量 > 10
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case サーバー.合計を確かめる is 超える { scenario 超える }
    case サーバー.合計を確かめる is 超えない { scenario 超えない }
  }
}
`, `scenario "超える" has no values that reach it`},
	} {
		f, errs := syntax.Parse("g.furumospec", c.src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, c.want) }) {
			t.Errorf("%q が無い: %v", c.want, diags)
		}
	}
}

// 関連端の集合に入るレコードを delete したあとの件数は、そのレコードの分だけ少ない。
func TestRelationCollectionAfterDelete(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  decision 件数を確かめる() { result 空; result 残る }
  entry 変える command by 購入者 {
    describe "明細を変える"
    given カート: カート "移す前のカート"
    given 先: カート "移す先のカート"
    given 対象: 明細 "選んだ明細"
    when 先 is カート { fail 失敗 }
    when 先 is not カート {
      when 対象.カート is not カート { fail 失敗 }
      when 対象.カート is カート {
        delete 対象
        call 件数を確かめる() {
          when result 空 { result 空 }
          when result 残る { result 残る }
        }
      }
    }
  }
}
values カートの値 {
  サーバー.件数を確かめる is 空 when count カート.明細 is 0
  サーバー.件数を確かめる is 残る when count カート.明細 >= 1
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case 先 is カート { scenario 同じ }
    case 先 is not カート {
      case サーバー.件数を確かめる is 空 { scenario 空になる }
      case サーバー.件数を確かめる is 残る { scenario 残る }
    }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if data, want := renderTestData(t, m), "「選んだ明細」の削除後の「移す前のカート」の明細が0件。「移す先のカート」が「移す前のカート」とは別のレコード | 1件 |"; !strings.Contains(data, want) {
		t.Errorf("%q が無い:\n%s", want, data)
	}
}

// 関連端の集合に2件が入れば、別の要素にする。同じレコードかを経路が言わなければエラー。
func TestRelationCollectionTwoGivens(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  decision 合計を確かめる() { result 超える; result 超えない }
  entry 変える command by 購入者 {
    describe "明細の数量を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 "選んだ明細"
    given 別: 明細 "もう1件"
    when 対象 is 別 { fail 失敗 }
    when 対象 is not 別 {
    when 対象.カート is not カート { fail 失敗 }
    when 対象.カート is カート {
    when 別.カート is not カート { fail 失敗 }
    when 別.カート is カート {
    call 合計を確かめる() {
      when result 超える { result 超える }
      when result 超えない { result 超えない }
    }
    }
    }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.合計を確かめる is 超える when 対象.数量 > 10 and all カート.明細.数量 <= 10
  サーバー.合計を確かめる is 超えない when 対象.数量 <= 10 or any カート.明細.数量 > 10
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case 対象 is 別 { scenario 同じ }
    case 対象 is not 別 {
      case サーバー.合計を確かめる is 超える { scenario 超える }
      case サーバー.合計を確かめる is 超えない { scenario 超えない }
    }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if data, want := renderTestData(t, m), "| (「選んだ明細」11) (「もう1件」3) |"; !strings.Contains(data, want) {
		t.Errorf("%q が無い:\n%s", want, data)
	}
	f, errs = syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  decision 合計を確かめる() { result 超える; result 超えない }
  entry 変える command by 購入者 {
    describe "明細の数量を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 "選んだ明細"
    given 別: 明細 "もう1件"
    when 対象.カート is not カート { fail 失敗 }
    when 対象.カート is カート {
    when 別.カート is not カート { fail 失敗 }
    when 別.カート is カート {
    call 合計を確かめる() {
      when result 超える { result 超える }
      when result 超えない { result 超えない }
    }
    }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.合計を確かめる is 超える when 対象.数量 > 10 and all カート.明細.数量 <= 10
  サーバー.合計を確かめる is 超えない when 対象.数量 <= 10 or any カート.明細.数量 > 10
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case サーバー.合計を確かめる is 超える { scenario 超える }
      case サーバー.合計を確かめる is 超えない { scenario 超えない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	want := `the givens "対象" and "別" are the same record`
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, want) }) {
		t.Errorf("%q が無い: %v", want, diags)
	}
}

// 経路が「when 会員.所属 is null」と言えば、その会員は集合に入っていない。
func TestRelationCollectionUnlinkedGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 管理者
shape 内部 { fail 失敗 not applied }
system S as 内部 {
  describe "サーバー"
  entity 会員 { external "この題材の操作では作らない"
    references 所属: グループ [0..1] "所属するグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    references 会員: 会員 [*] inverse 所属 "所属する会員"
  }
  decision 上限() { result 内; result 超え }
  entry 入れる command by 管理者 {
    describe "会員を入れる"
    given 会員: 会員 "入れる会員"
    given 先: グループ "入れる先"
    when 会員.所属 is not null { fail 所属がある }
    when 会員.所属 is null {
      call 上限() {
        when result 内 { move 会員.所属: null to 先; result 入れた }
        when result 超え { result 超えた }
      }
    }
  }
}
values V {
  S.上限 is 内 when count 先.会員 <= 2
  S.上限 is 超え when count 先.会員 > 2
}
usecase U by 管理者 {
  from S.入れる {
    case 会員.所属 is not null { scenario 所属がある }
    case 会員.所属 is null {
      case S.上限 is 内 { scenario 入れる }
      case S.上限 is 超え { scenario 超えた }
    }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "reads the set") {
			t.Errorf("エラーが出る: %v", d)
		}
	}
}

// 多重度 * の references の逆方向の集合でも、同じ entity の given が入るかを経路が言わなければエラー。
func TestManyRelationCollectionUnstatedGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [*] "明細が入っているカート"
  }
  decision 合計を確かめる() { result 超える; result 超えない }
  entry 変える command by 購入者 {
    describe "明細の数量を確かめる"
    given カート: カート "購入者のカート"
    given 対象: 明細 "選んだ明細"
    call 合計を確かめる() {
      when result 超える { result 超える }
      when result 超えない { result 超えない }
    }
  }
}
values カートの値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  サーバー.合計を確かめる is 超える when 対象.数量 > 10 and all カート.明細.数量 <= 10
  サーバー.合計を確かめる is 超えない when 対象.数量 <= 10 or any カート.明細.数量 > 10
}
usecase 変える by 購入者 {
  from サーバー.変える {
    case サーバー.合計を確かめる is 超える { scenario 超える }
    case サーバー.合計を確かめる is 超えない { scenario 超えない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	want := `split with "when any カート.明細 is 対象"`
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, want) }) {
		t.Errorf("%q が無い: %v", want, diags)
	}
}

// given でない名前を付けた項目の assume は、どのレコードにも当たらないので、エラーにする。
func TestAssumeWithUnknownName(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  entity 注文 {
    references 注文明細: 注文明細 [*] inverse 注文 "注文の明細"
  }
  entity 注文明細 {
    references 注文: 注文 [1] "この明細の注文"
    references 商品: 商品 [1] "注文した商品"
  }
  decision 合計を確かめる() { result 以内; result 超過 }
  entry 確定する command by 購入者 {
    describe "注文を確定する"
    given カート: カート "購入者のカート"
    given 中身: 明細 [*] { カート is カート }
    call 合計を確かめる() {
      when result 以内 { result 確定した }
      when result 超過 { result 超過 }
    }
  }
}
values 注文の値 {
  item 数量: int 1..99 of サーバー.明細 { describe "明細の数量"; example 3 }
  item 金額: int 0.. of サーバー.明細 { describe "明細の金額"; example 300 }
  item 価格: int 0.. of サーバー.商品 { describe "商品の価格"; example 100 }
  item 上限金額: int 0.. of サーバー.カート { describe "上限の金額"; example 100000 }
  assume 明細.金額 is 明細.数量
  サーバー.合計を確かめる is 以内 when sum 中身.金額 <= カート.上限金額
  サーバー.合計を確かめる is 超過 when sum 中身.金額 > カート.上限金額
}
usecase 確定 by 購入者 {
  from サーバー.確定する {
    case サーバー.合計を確かめる is 以内 { scenario 確定 }
    case サーバー.合計を確かめる is 超過 { scenario 超過 }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	want := `no given is named "明細"`
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, want) }) {
		t.Errorf("%q が無い: %v", want, diags)
	}
}

// 同じ名前が、操作ごとに違う entity の集合なら、エラーにする（文を組むところまで進んで、落ちない）。
func TestSetNameOfTwoEntities(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }
  entity 返品 { external "この題材の操作では作らない"
    state 受付: 受付済み { describe "受け付けた返品" }
  }
  decision 金額を判定する() { result 多い; result 少ない }
  decision 件数を判定する() { result 超過; result 以内 }
  entry 金額を見る command by 担当者 {
    describe "未出荷の注文の金額を見る"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
  entry 件数を見る command by 担当者 {
    describe "注文の件数を見る"
    given 対象: 返品 [*] { 受付 is 受付済み }
    call 件数を判定する() {
      when result 超過 { result 超過 }
      when result 以内 { result 以内 }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when sum 対象.合計 > 1000
  サーバー.金額を判定する is 少ない when sum 対象.合計 <= 1000
  サーバー.件数を判定する is 超過 when count 対象 > 3
  サーバー.件数を判定する is 以内 when count 対象 <= 3
}
usecase 金額 by 担当者 {
  from サーバー.金額を見る {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
usecase 件数 by 担当者 {
  from サーバー.件数を見る {
    case サーバー.件数を判定する is 超過 { scenario 超過 }
    case サーバー.件数を判定する is 以内 { scenario 以内 }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	want := "is a set of records in one operation and something else in another"
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, want) }) {
		t.Errorf("%q が無い: %v", want, diags)
	}
}

// 別々の操作が同じ名前の集合を使うのは通す。1つの経路が2つを通るときは、エラーにする。
func TestSameSetNameInTwoOperations(t *testing.T) {
	msgs := func(src string) (out []string) {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if strings.Contains(d.Msg, "set") && strings.Contains(d.Msg, "two operations") {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	if got := msgs(`actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }
  decision 金額を判定する() { result 多い; result 少ない }
  decision 件数を判定する() { result 超過; result 以内 }
  entry 金額を見る command by 担当者 {
    describe "未出荷の注文の金額を見る"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
  entry 件数を見る command by 担当者 {
    describe "注文の件数を見る"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 件数を判定する() {
      when result 超過 { result 超過 }
      when result 以内 { result 以内 }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when sum 対象.合計 > 1000
  サーバー.金額を判定する is 少ない when sum 対象.合計 <= 1000
  サーバー.件数を判定する is 超過 when count 対象 > 3
  サーバー.件数を判定する is 以内 when count 対象 <= 3
}
usecase 金額 by 担当者 {
  from サーバー.金額を見る {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
usecase 件数 by 担当者 {
  from サーバー.件数を見る {
    case サーバー.件数を判定する is 超過 { scenario 超過 }
    case サーバー.件数を判定する is 以内 { scenario 以内 }
  }
}
`); len(got) > 0 {
		t.Errorf("別々の操作なのにエラー: %v", got)
	}
	if got := msgs(`actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }
  decision 金額を判定する() { result 多い; result 少ない }
  decision 件数を判定する() { result 超過; result 以内 }
  entry 金額を見る command by 担当者 {
    describe "未出荷の注文の金額を見る"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 金額を判定する() {
      when result 多い {
        call サーバー.件数を見る() {
          when result 超過 { result 多い }
          when result 以内 { result 多い }
        }
      }
      when result 少ない { result 少ない }
    }
  }
  entry 件数を見る command by サーバー {
    describe "注文の件数を見る"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 件数を判定する() {
      when result 超過 { result 超過 }
      when result 以内 { result 以内 }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when sum 対象.合計 > 1000
  サーバー.金額を判定する is 少ない when sum 対象.合計 <= 1000
  サーバー.件数を判定する is 超過 when count 対象 > 3
  サーバー.件数を判定する is 以内 when count 対象 <= 3
}
usecase 金額 by 担当者 {
  from サーバー.金額を見る {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
usecase 件数 by 担当者 {
  from サーバー.件数を見る {
    case サーバー.件数を判定する is 超過 { scenario 超過 }
    case サーバー.件数を判定する is 以内 { scenario 以内 }
  }
}
`); len(got) == 0 {
		t.Errorf("1つの経路が2つの操作を通るのに、エラーが無い")
	}
}

// 集合の合計と定数の比較は、足す値が0以上なら、件数の上限なしで覆っていると決まる。負になりうる項目は、決まらない警告のまま。
// 負の項目の合計は、0より大きくならないが、この形では決めない。
func TestSetSumCoverage(t *testing.T) {
	warnings := func(src string) (out []string) {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if strings.Contains(d.Msg, "could not decide whether") {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	src := `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 会員 { external "この題材の操作では作らない"
    references お気に入り: お気に入り [*] inverse 会員 "会員のお気に入り"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中の商品" } | 販売終了 { describe "販売を終えた商品" }
  }
  entity お気に入り { external "この題材の操作では作らない"
    references 会員: 会員 [1] "お気に入りの持ち主"
    references 商品: 商品 [1] "お気に入りの商品"
    unique 会員, 商品
  }
  entity 注文 { external "この題材の操作では作らない"
    state 返品: なし { describe "返品を申し込んでいない注文" } | 集荷待ち { describe "返品の集荷を待っている注文" }
    references 明細: 注文明細 [*] inverse 注文 "注文の明細"
  }
  entity 注文明細 { external "この題材の操作では作らない"
    references 注文: 注文 [1] "この明細の注文"
  }
  decision 残りを確かめる() { result ある; result 無い }
  decision 返金額を確かめる() { result 返金する; result 返金しない }

  entry 登録する command by 購入者 {
    describe "商品をお気に入りに登録する"
    given 会員: 会員 "ログインしている会員"
    given 商品: 商品 "お気に入りに入れる商品"
    given 登録済み: お気に入り [0..1] { 会員 is 会員 and 商品 is 商品 }
    when 登録済み is not null { result 登録完了 }
    when 登録済み is null {
      create 登録済み { 会員 = 会員; 商品 = 商品 }
      result 登録完了
    }
  }
  entry 解除する command by 購入者 {
    describe "商品のお気に入りを解除する"
    given 会員: 会員 "ログインしている会員"
    given 商品: 商品 "解除する商品"
    given 対象: お気に入り [0..1] { 会員 is 会員 and 商品 is 商品 }
    given 一覧: お気に入り [*] { 会員 is 会員 }
    when 対象 is null { result 解除完了 }
    when 対象 is not null {
      delete 対象
      call 残りを確かめる() {
        when result ある { result お気に入りあり }
        when result 無い { result お気に入りなし }
      }
    }
  }
  entry 返品を申し込む command by 購入者 {
    describe "届いた注文の返品を申し込む"
    given 注文: 注文 "返品する注文"
    given 中身: 注文明細 [*] { 注文 is 注文 }
    when 注文.返品 is 集荷待ち { result 申込済み }
    when 注文.返品 is なし {
      call 返金額を確かめる() {
        when result 返金する {
          move 注文.返品: なし to 集荷待ち
          result 申込完了
        }
        when result 返金しない { result 返品不可 }
      }
    }
  }
}
values 注文の値 {
  item 金額: int 0.. of サーバー.注文明細 { describe "明細の金額"; example 300 }
  サーバー.残りを確かめる is ある when count 一覧 >= 1
  サーバー.残りを確かめる is 無い when count 一覧 is 0
  サーバー.返金額を確かめる is 返金する when sum 中身.金額 >= 1
  サーバー.返金額を確かめる is 返金しない when sum 中身.金額 is 0
}
usecase 登録 by 購入者 {
  from サーバー.登録する {
    case 登録済み is null { scenario 新しく登録 }
    case 登録済み is not null { scenario 登録済みのお気に入り }
  }
}
usecase 解除 by 購入者 {
  from サーバー.解除する {
    case 対象 is null { scenario 登録していない商品の解除 }
    case 対象 is not null {
      case サーバー.残りを確かめる is ある { scenario ほかが残る }
      case サーバー.残りを確かめる is 無い { scenario 最後の1件 }
    }
  }
}
usecase 返品 by 購入者 {
  from サーバー.返品を申し込む {
    case 注文.返品 is 集荷待ち { scenario 申込済み }
    case 注文.返品 is なし {
      case サーバー.返金額を確かめる is 返金する { scenario 返品の申し込み }
      case サーバー.返金額を確かめる is 返金しない { scenario 返金の無い返品 }
    }
  }
}
`
	if got := warnings(src); len(got) > 0 {
		t.Errorf("0以上の項目の合計: %v", got)
	}
	got := warnings(strings.NewReplacer("item 金額: int 0..", "item 金額: int -5..0", "sum 中身.金額 >= 1", "sum 中身.金額 <= -1").Replace(src))
	want := "nothing was found with up to 8 records, and more records were not looked at"
	if !slices.ContainsFunc(got, func(m string) bool { return strings.Contains(m, want) }) {
		t.Errorf("負になりうる項目の合計: %q が無い: %v", want, got)
	}
}

// state の事前条件がある経路で「delete all」を通っても、件数のずれを付けるところで落ちない。
func TestDeleteAllAfterStatePrecondition(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 中身: 空 { describe "カートが空" } | 商品あり { describe "商品がある" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
  }
  entry 追加する command by 担当者 {
    describe "カートに入れる"
    given カート: カート "会員のカート"
    create 追加: 明細 "明細" { カート = カート }
    move カート.中身: 空 | 商品あり to 商品あり
    result 追加
  }
  entry 注文する command by 担当者 {
    describe "カートを注文する"
    given カート: カート "会員のカート"
    given 中身: 明細 [*] { カート is カート }
    when カート.中身 is 空 { result 空 }
    when カート.中身 is 商品あり {
      delete all 中身
      move カート.中身: 商品あり to 空
      result 完了
    }
  }
}

values 注文 {
  describe "注文の値"

  item 数量: int 1..9 of サーバー.明細 { describe "数量"; example 1 }

  カート.中身 is 空 when count カート.明細 is 0
  カート.中身 is 商品あり when count カート.明細 >= 1
}

usecase 注文 by 担当者 {
  from サーバー.注文する {
    case カート.中身 is 空 { scenario 空のカート }
    case カート.中身 is 商品あり { scenario カートの注文 }
  }
}
usecase 追加 by 担当者 {
  from サーバー.追加する {
    scenario 追加
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("%s", d.Msg)
		}
	}
}

// 同じレコードを、[*] の given と関連端の集合の両方で読むと、別の集合になって起きない値を準備するので、エラーにする。
func TestSetReadTwoWays(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 担当者
shape サーバーの中 { }
shape ネットワーク越し { }

system データベース as サーバーの中 {
  operation 在庫を引き当てる command { describe "在庫を引き当てる"; result 引当完了; fail 在庫不足 }
  operation 与信を確保する command { describe "与信を確保する"; result 確保; fail 超過 }
}
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    state 中身: 空 { describe "空" } | 商品あり { describe "商品あり" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中" }
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
  }
  entry 追加する command by 担当者 {
    describe "カートに入れる"
    given カート: カート "会員のカート"
    given 商品: 商品 "商品"
    create 追加: 明細 "明細" { カート = カート; 商品 = 商品 }
    move カート.中身: 空 | 商品あり to 商品あり
    result 追加
  }
  entry 注文する command by 担当者 {
    describe "カートを注文する"
    given カート: カート "会員のカート"
    given 中身: 明細 [*] { カート is カート }
    when カート.中身 is 空 { fail 空 }
    when カート.中身 is 商品あり {
    call データベース.在庫を引き当てる() {
      when result 引当完了 { }
      when fail 在庫不足 { fail 在庫不足 }
    }
    call データベース.与信を確保する() {
      when result 確保 { }
      when fail 超過 { fail 超過 }
    }
    delete all 中身
    move カート.中身: 空 | 商品あり to 空
    result 完了
    }
  }
}

values 注文 {
  describe "注文の値"

  item 数量: int 1..9 of サーバー.明細 { describe "数量"; example 1 }
  item 在庫数: int 0.. of サーバー.商品 { describe "在庫数"; example 10 }
  item 価格: int 0.. of サーバー.商品 { describe "価格"; example 100 }
  item 有効期限: month by 担当者 { describe "有効期限"; example 2028-01 }
  item 注文月: month of environment { describe "注文した月"; example 2027-01 }
  item 利用可能額: int 0.. of データベース.与信を確保する { describe "使える額"; example 10000 }

  データベース.在庫を引き当てる is 引当完了 when all 中身.数量 <= 中身.商品.在庫数
  データベース.在庫を引き当てる is 在庫不足 when any 中身.数量 > 中身.商品.在庫数
  データベース.与信を確保する is 確保 when 有効期限 >= 注文月 and sum 中身.数量 * 中身.商品.価格 <= 利用可能額
  データベース.与信を確保する is 超過 when sum 中身.数量 * 中身.商品.価格 > 利用可能額
  データベース.与信を確保する is 超過 when 有効期限 < 注文月
  カート.中身 is 空 when count カート.明細 is 0
  カート.中身 is 商品あり when count カート.明細 >= 1
}

usecase 注文 by 担当者 {
  from サーバー.注文する {
    case カート.中身 is 空 { scenario 空 }
    case カート.中身 is 商品あり {
    case データベース.在庫を引き当てる is 引当完了 {
      case データベース.与信を確保する is 確保 { scenario 注文できる }
      case データベース.与信を確保する is 超過 { scenario 使える額を超える }
    }
    case データベース.在庫を引き当てる is 在庫不足 { scenario 在庫が足りない }
    }
  }
}
usecase 追加 by 担当者 {
  from サーバー.追加する { scenario 追加 }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	want := "values treat them as two sets"
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return !d.Note && strings.Contains(d.Msg, want) }) {
		t.Errorf("%q のエラーが無い: %v", want, diags)
	}
}

// 集合に入る1件の given の相手の項目を、given を通さずに読むと、集合のレコードの値と別の値になるので、エラーにする。
func TestSetMemberHopReadTwoWays(t *testing.T) {
	src := `actor 担当者
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity カート { external "この題材の操作では作らない"
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { describe "販売中" }
  }
  entity 明細 { external "この題材の操作では作らない"
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
    unique カート, 商品
  }
  decision 調べる() { result 可; result 不可 }
  entry 増やす command by 担当者 {
    describe "数を増やす"
    given カート: カート "会員のカート"
    given 商品: 商品 "商品"
    given 対象: 明細 [0..1] { カート is カート and 商品 is 商品 }
    when 対象 is null { fail 無し }
    when 対象 is not null {
      call 調べる() {
        when result 可 { result 可 }
        when result 不可 { fail 不可 }
      }
    }
  }
}
shape ネットワーク越し { }

values 増やす {
  item 数量: int 1..9 of サーバー.明細 { describe "数量"; example 1 }
  item 在庫数: int 0.. of サーバー.商品 { describe "在庫数"; example 10 }
  サーバー.調べる is 可 when 対象.数量 < 商品.在庫数 and all カート.明細.数量 <= カート.明細.商品.在庫数
  サーバー.調べる is 不可 when 対象.数量 >= 商品.在庫数 or any カート.明細.数量 > カート.明細.商品.在庫数
}

usecase 増やす by 担当者 {
  from サーバー.増やす {
    case 対象 is null { scenario 無い }
    case 対象 is not null {
      case サーバー.調べる is 可 { scenario 可 }
      case サーバー.調べる is 不可 { scenario 不可 }
    }
  }
}
`
	errors := func(src string) (out []string) {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if !d.Note {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	want := `read it as "対象.商品.在庫数"`
	if got := errors(src); !slices.ContainsFunc(got, func(m string) bool { return strings.Contains(m, want) }) {
		t.Errorf("%q が無い: %v", want, got)
	}
	if got := errors(strings.NewReplacer("対象.数量 < 商品.在庫数", "対象.数量 < 対象.商品.在庫数", "対象.数量 >= 商品.在庫数", "対象.数量 >= 対象.商品.在庫数").Replace(src)); len(got) > 0 {
		t.Errorf("given を通して読む形: %v", got)
	}
}
