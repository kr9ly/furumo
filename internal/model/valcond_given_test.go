package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const condItemSpec = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 注文 { external "この題材の操作では作らない"; state 状態: 受付 { describe "受け付けた注文" } }
  entity 明細 { external "この題材の操作では作らない"
    unique 注文, 行番号
    state 出荷: 未出荷 { describe "未出荷の明細" }
    references 注文: 注文 [1] "明細の注文"
  }
  entry 明細を確かめる query by 利用者 {
    describe "明細を確かめる"
    given 注文: 注文 "開いている注文"
    given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }
    when 明細 is null { fail 明細なし }
    when 明細 is not null { result 明細あり }
  }
}
values 明細の値 {
  item 入力の行番号: int 1..10 of environment { describe "入力した行番号"; example 2 }
  item メモ: text 1..8 of environment { example "a" }
  item 行番号: int 1..10 of サーバー.明細 { describe "明細の行番号"; example 1 }
}
`

// 項目の条件の相手は、値の層の、同じ型の項目。
func TestGivenItemConditionName(t *testing.T) {
	for _, c := range []struct{ name, want string }{
		{"入力の行番号", ""},
		{"入力の行番ごう", `"入力の行番ごう" in the condition on "行番号" is not a constant or a value item`},
		{"メモ", `"メモ" cannot be compared with "行番号" of entity "明細"`},
	} {
		f, errs := syntax.Parse("g.furumospec", strings.Replace(condItemSpec, "行番号 is 入力の行番号", "行番号 is "+c.name, 1))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		var all []string
		for _, d := range diags {
			if strings.Contains(d.Msg, "in the condition on") || strings.Contains(d.Msg, "cannot be compared with") {
				all = append(all, d.Msg)
			}
		}
		got := strings.Join(all, "\n")
		if (c.want == "" && got != "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

// 項目の条件は、テストデータの同じ値になる。値の分岐が読まなくても、列に出る。
func TestGivenItemConditionInTestData(t *testing.T) {
	spec := strings.Replace(condItemSpec, "values 明細の値 {", "usecase 明細を確かめる by 利用者 {\n  from サーバー.明細を確かめる {\n    case 明細 is null { scenario 無い }\n    case 明細 is not null { scenario ある }\n  }\n}\nvalues 明細の値 {", 1)
	for _, c := range []struct{ name, want string }{
		{"入力の行番号", "| 2 | 2-a | - | 2 | 2 |"},
		{"3", "| 2 | 2-a | - | 3 |"},
	} {
		f, errs := syntax.Parse("g.furumospec", strings.Replace(spec, "行番号 is 入力の行番号", "行番号 is "+c.name, 1))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, _ := Build([]*syntax.File{f})
		if data := renderTestDataScope(t, m, []string{"サーバー"}); !strings.Contains(data, c.want) {
			t.Errorf("%s: %q が無い:\n%s", c.name, c.want, data)
		}
	}
}

// 範囲の外の定数はエラー。範囲の中の定数は、条件の文の書き方で返る。
func TestGivenItemConditionConstant(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", strings.Replace(condItemSpec, "行番号 is 入力の行番号", "行番号 is 30", 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	all := ""
	for _, d := range diags {
		all += d.Msg + "\n"
	}
	if !strings.Contains(all, `"30" in the condition on "行番号" is outside 1..10`) {
		t.Errorf("範囲の外の定数がエラーでない:\n%s", all)
	}
	ent := m.Systems["サーバー"].Entities["明細"]
	if got, ok := m.conditionConstText("サーバー", ent, "行番号", "3"); !ok || got != "3" {
		t.Errorf("定数の文: %q %v", got, ok)
	}
	if _, ok := m.conditionConstText("サーバー", ent, "行番号", "入力の行番号"); ok {
		t.Errorf("項目の名前を定数にしている")
	}
}

// 同じ entity の given が2つあるとき、どの式も読まない given の条件の項目も、列に出る。
func TestGivenItemConditionTwoGivens(t *testing.T) {
	spec := strings.Replace(condItemSpec, "given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }", "given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }\n    given 先: 明細 { 注文 is 注文 and 行番号 is 3 }", 1)
	spec = strings.Replace(spec, "values 明細の値 {", "usecase 明細を確かめる by 利用者 {\n  from サーバー.明細を確かめる {\n    case 明細 is null { scenario 無い }\n    case 明細 is not null { scenario ある }\n  }\n}\nvalues 明細の値 {", 1)
	f, errs := syntax.Parse("g.furumospec", spec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if data := renderTestDataScope(t, m, []string{"サーバー"}); !strings.Contains(data, "注文が「開いている注文」で行番号が3の明細の行番号") || !strings.Contains(data, "注文が「開いている注文」で行番号が「入力した行番号」の明細の行番号") {
		t.Errorf("given の名前を付けた列が無い:\n%s", data)
	}
}

// 同じ組で選ぶ2つの given は、同じレコードと分けた経路では同じ値、違うレコードと分けた経路では組の値が違う。
func TestGivenItemConditionSameRecord(t *testing.T) {
	spec := strings.Replace(condItemSpec, "given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }\n    when 明細 is null { fail 明細なし }\n    when 明細 is not null { result 明細あり }",
		"given 元: 明細 { 注文 is 注文 and 行番号 is 入力の行番号 }\n    given 先: 明細 { 注文 is 注文 and 行番号 is 先の行番号 }\n    when 元 is 先 { fail 同じ明細 }\n    when 元 is not 先 { result 別の明細 }", 1)
	spec = strings.Replace(spec, "values 明細の値 {", "usecase 明細を確かめる by 利用者 {\n  from サーバー.明細を確かめる {\n    case 元 is 先 { scenario 同じ }\n    case 元 is not 先 { scenario 違う }\n  }\n}\nvalues 明細の値 {\n  item 先の行番号: int 1..10 of environment { example 3 }", 1)
	f, errs := syntax.Parse("g.furumospec", spec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	data := renderTestDataScope(t, m, []string{"サーバー"})
	for _, want := range []string{"と同じレコード | 3 | 3 | 3 | 3 |", "とは別のレコード | 3 | 4 | 4 | 3 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}
