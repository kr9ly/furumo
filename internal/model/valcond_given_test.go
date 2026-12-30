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
  entity 注文 { state 状態: 受付 { describe "受け付けた注文" } }
  entity 明細 {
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
		{"入力の行番ごう", `"入力の行番ごう" in the condition on "行番号" is not a value item`},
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
