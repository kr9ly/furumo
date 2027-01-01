package model

import (
	"strings"
	"testing"
)

// 集合の given を持つ idempotent の entry。1回目の実行で集合に入っていた目印が残ると、
// 2回目の実行のあとの組み合わせと区別されて、誤ったエラーになっていた。
func TestIdempotentWithSetGiven(t *testing.T) {
	const head = `actor 人
shape 中 { }
system サーバー as 中 {
  entity 届け先 { external "外で登録することもある" }
  entity 注文 {
    external "外で作る"
    references 届け先: 届け先 [0..1] "届ける先"
    state 状況: 受付 { describe "受け付けた" } | 発送 { describe "発送した" }
  }
  entry 届け先を選ぶ command by 人 {
    describe "届け先を選ぶ"
    given 注文: 注文 "注文"
    given 届け先: 届け先 "届け先"
    move 注文.届け先: null | others to 届け先
    result 選んだ
  }
  entry 発送する command by 人 {
    describe "発送する"
    given 注文: 注文 "注文"
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 発送; result 発送した }
    when 注文.状況 is 発送 { result 発送した }
  }
  entry 削除する command by 人 idempotent {
    describe "届け先を削除する"
    given 届け先: 届け先 [0..1] "消す届け先"
    given 配送先の注文: 注文 [*] { 届け先 is 届け先 }
    when 届け先 is null { result 削除済み }
    when 届け先 is not null {
BODY
    }
  }
}
`
	const idempotent = `      move all 配送先の注文.届け先: 届け先 to null
      delete 届け先
      result 削除完了`
	// 1回目は参照を外すだけで、2回目に届け先が消える
	const twice = `      when any 配送先の注文.状況 is 受付 {
        move all 配送先の注文.届け先: 届け先 to null
        result 削除完了
      }
      when all 配送先の注文.状況 is 発送 {
        move all 配送先の注文.届け先: 届け先 to null
        delete 届け先
        result 削除完了
      }`
	const warning = `running entry "削除する", declared idempotent, twice`
	if got := fromCondMsgs(t, strings.Replace(head, "BODY", idempotent, 1)); strings.Contains(got, warning) {
		t.Errorf("冪等な形にエラーが出る:\n%s", got)
	}
	if got := fromCondMsgs(t, strings.Replace(head, "BODY", twice, 1)); !strings.Contains(got, warning) {
		t.Errorf("冪等でない形にエラーが出ない:\n%s", got)
	}
}
