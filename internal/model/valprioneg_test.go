package model

import (
	"strings"
	"testing"
)

// priority で前にある分岐先の否定（クーポンが無し、または経過が残り日数以下）を足した条件で、
// その行の式（クーポンが有り）と両立しない部分（クーポンが無し）を、事前条件の文に残さない。
func TestPriorityNegationDropsConflicting(t *testing.T) {
	doc := renderScoped(t, prioNegSpec, "サーバー", (*Model).testsDoc)
	if strings.Contains(doc, "クーポンが無し。または") {
		t.Errorf("行の式と両立しない部分が事前条件に残っている:\n%s", doc)
	}
	// 足りないの行（4）は、否定の残りの部分（経過が残り日数以下。A3）を事前条件に持つ
	if !strings.Contains(doc, "| A3 | 経過が残り日数以下 |") || !strings.Contains(doc, "| 4 | 足りない | A2・A6・A3・B1 |") {
		t.Errorf("否定の残りの部分が事前条件に無い:\n%s", doc)
	}
}

const prioNegSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未払い { describe "まだ払っていない" } | 済み { describe "払った" } }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ; fail 足りない }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    call 確かめる() {
      when result 無い { }
      when result 使える { }
      when fail 期限切れ { fail 期限切れ }
      when fail 足りない { fail 足りない }
    }
    move 注文.状況: 未払い to 済み
    result 払えた
  }
}
usecase 払う {
  from サーバー.払う
  case サーバー.確かめる is 無い { scenario 無しで払う }
  case サーバー.確かめる is 使える { scenario 使って払う }
  case サーバー.確かめる is 期限切れ { scenario 期限切れ }
  case サーバー.確かめる is 足りない { scenario 足りない }
}
values v {
  item 金額: int 1..100 of サーバー.注文 { example 50 }
  item 最低: int 1..100 of サーバー.注文 { example 10 }
  item クーポン: 無し | 有り of サーバー.注文 { example 有り }
  item 残り日数: int 0..30 of サーバー.注文 { example 9 }
  item 経過: int 0..60 of environment { example 3 }
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り and 経過 <= 残り日数 and 金額 >= 最低
  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数
  サーバー.確かめる is 足りない when クーポン is 有り and 金額 < 最低
  priority サーバー.確かめる: 期限切れ, 足りない
}
`
