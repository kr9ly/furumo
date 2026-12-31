package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 集合のgivenと同じ種類の1件のgivenがあるとき、1件のレコードの主語は、givenの説明で作る。
func TestGivenSubjectBesideSetOfSameEntity(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 担当者

shape 内部 {
  fail 対象外 not applied
  fail 出荷済み not applied
  fail 失敗 not applied
}

system サーバー as 内部 {
  describe "サーバー"
  entity 会員 {
    state 会員資格: 有効 { describe "有効な会員" }
    references 注文一覧: 注文 [*] inverse 会員 "会員の注文"
  }
  entity 注文 {
    references 会員: 会員 [1] "注文した会員"
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }

  entry まとめる command by 担当者 {
    describe "会員の注文をまとめる"
    given 会員: 会員 "ログインしている会員"
    given 取り下げる注文: 注文 "取り下げる注文"
    given 一覧: 注文 [*] { 会員 is 会員 and 出荷 is 未出荷 }
    when 取り下げる注文.会員 is not 会員 { fail 対象外 }
    when 取り下げる注文.会員 is 会員 {
    when 取り下げる注文.出荷 is 出荷済み { fail 出荷済み }
    when 取り下げる注文.出荷 is 未出荷 {
    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
    }
    }
  }

  decision 金額を判定する() {
    result 多い
    result 少ない
  }
}

values まとめる {
  item 合計: int 0..100000 of サーバー.注文 { describe "合計"; example 500 }
  サーバー.金額を判定する is 多い when 取り下げる注文.合計 >= 1000 and any 一覧.合計 > 1000
  サーバー.金額を判定する is 少ない when 取り下げる注文.合計 < 1000 or all 一覧.合計 <= 1000
}

usecase まとめる by 担当者 {
  from サーバー.まとめる {
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
    case 取り下げる注文.出荷 is 出荷済み { scenario 出荷済み }
    case 取り下げる注文.会員 is not 会員 { scenario 他人の注文 }
  }
}
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "「取り下げる注文」の会員が「ログインしている会員」") || strings.Contains(string(data), "件」の会員") {
		t.Errorf("事前条件の主語:\n%s", data)
	}
}
