package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 逆方向の関連端を読む条件は、どのgivenでもないレコードの関連端を、事前条件に出さない。
func TestInverseConditionWithoutOtherRecord(t *testing.T) {
	m := buildSrc(t, `actor 購入者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート {
    external "画面で作る"
    state 利用: 利用中 { describe "利用中のカート" }
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 {
    external "画面で作る"
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity 明細 {
    external "カートに入れる"
    unique カート, 商品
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
  entry 出荷する command by 購入者 {
    describe "出荷する"
    given 注文: 注文 "出荷する注文"
    when none 注文.注文明細 { result 空 }
    when any 注文.注文明細 { result 出荷した }
  }
  entry 確定する command by 購入者 {
    describe "注文を確定する"
    given カート: カート "購入者のカート"
    given 商品: 商品 "商品"
    given 中身: 明細 [*] { カート is カート }
    when none 中身 { fail 空 }
    when any 中身 {
    create 新しい注文: 注文 "確定した注文" { }
    create 新しい明細: 注文明細 "注文の明細" { 注文 = 新しい注文; 商品 = 商品 }
    result 確定した
    }
  }
}
usecase 確定 by 購入者 {
  from サーバー.確定する { scenario 確定 { e2e } }
}
usecase 出荷 by 購入者 {
  from サーバー.出荷する { scenario 出荷 { e2e } }
}
`)
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "「*」") {
		t.Errorf("「*」が出る:\n%s", data)
	}
}
