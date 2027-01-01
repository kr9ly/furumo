package model

import (
	"strings"
	"testing"
)

// after の式が読む項目（割引額）は、assume で値が決まっても、テストデータの列に出す。
// 前は、列が無く、テストをする人は割引額をいくつに準備すればよいか分からなかった。
func TestAfterReadsAssumedItem(t *testing.T) {
	data := renderTestDataScope(t, loadRefundWith(t, discountImpliesSpec), []string{"サーバー"})
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 経過 | 金額 | クーポン | 割引 | 残り日数 | 期待値: 請求額 |",
		"| 2 | 2-a | - | - | 50 | 無し | 0 | - | 50 |",
		"| 3 | 3-a | 経過が残り日数と同じ | 3 | 50 | 有り | 5 | 3 | 45 |",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

const discountImpliesSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未払い { describe "まだ払っていない" } | 済み { describe "払った" } }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 済み { fail 払い済み }
    when 注文.状況 is 未払い {
      call 確かめる() {
        when result 無い { }
        when result 使える { }
        when fail 期限切れ { fail 期限切れ }
        
      }
      move 注文.状況: 未払い to 済み
      result 払えた
    }
  }
}
usecase 払う {
  from サーバー.払う
  case 注文.状況 is 済み { scenario 払い済み }
  case 注文.状況 is 未払い {
    case サーバー.確かめる is 無い { scenario 無しで払う }
    case サーバー.確かめる is 使える { scenario 使って払う }
    case サーバー.確かめる is 期限切れ { scenario 期限切れ }
    
  }
}
values v {
  item 金額: int 1..100 of サーバー.注文 { example 50 }
  item クーポン: 無し | 有り of サーバー.注文 { example 有り }
  item 割引: int 0..10 of サーバー.注文 { example 5 }
  item 残り日数: int 0..30 of サーバー.注文 { example 9 }
  item 経過: int 0..60 of environment { example 3 }
  item 請求額: int 0..100 of サーバー.注文
  assume クーポン is 無し implies 割引 is 0
  assume 割引 < 金額
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り and 経過 <= 残り日数
  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数
  after サーバー.払う is 払えた { 請求額 to 金額 - 割引 }
}
`
