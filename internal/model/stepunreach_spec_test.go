package model

import (
	"strings"
	"testing"
)

const stepUnreachSrc = `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  entity 予約 { external "この題材の操作では作らない"; state 状況: 待ち { describe "用意を待っている" } | 用意済み { describe "用意できている" } | 取り消し済み { describe "取り消した" } }
  decision 期限を確かめる() { describe "期限を過ぎたかを確かめる"; result 期限内; result 期限切れ }
  entry 用意する command by 窓口 {
    describe "本を用意する"
    given 会員: 会員 "予約した会員"
    given 予約: 予約 "用意する予約"
    when 予約.状況 is 待ち { move 予約.状況: 待ち to 用意済み; result 用意した }
    when 予約.状況 is 用意済み | 取り消し済み { fail 用意できない }
  }
  entry 期限を調べる command by 窓口 {
    describe "期限を過ぎた予約を取り消す"
    given 予約: 予約 "調べる予約"
    when 予約.状況 is 用意済み {
      call 期限を確かめる() {
        when result 期限内 { result 残した }
        when result 期限切れ { move 予約.状況: 用意済み to 取り消し済み; result 取り消した }
      }
    }
    when 予約.状況 is 待ち | 取り消し済み { result 対象が無い }
  }
}
values 期限 {
  item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }
  item 今日: date of environment { describe "処理をする日"; example 2027-01-15 }
  item 期限の日: date of サーバー.予約 { describe "受け取れる最後の日"; example 2027-01-20 }
  サーバー.期限を確かめる is 期限内 when 今日 <= 期限の日
  サーバー.期限を確かめる is 期限切れ when 今日 > 期限の日
  after サーバー.用意する is 用意した {
    期限の日 to 今日 + 7 day
  }
}
usecase 用意する { from サーバー.用意する { case 予約.状況 is 待ち { scenario 用意する { e2e } } case 予約.状況 is 用意済み | 取り消し済み { scenario 用意できない } } }
usecase 期限を調べる { from サーバー.期限を調べる {
  case 予約.状況 is 用意済み {
    case サーバー.期限を確かめる is 期限内 { scenario 残す { e2e { setup 用意する.用意する } } }
    case サーバー.期限を確かめる is 期限切れ { scenario 取り消す { e2e { setup 用意する.用意する } } }
  }
  case 予約.状況 is 待ち | 取り消し済み { scenario 対象が無い }
} }
`

// 前の手順（setup）のあとの値では起きないテストケースに、シナリオテスト仕様書でも、その手順の次の行に「実行不可能」と書く。
// 本を用意すると、受け取りの期限は今日の7日後になる。そのあとで、今日が期限より後の場合は起きない。
// 前は、テストデータと coverage だけが実行不可能と言い、テスト仕様書には何も書かれなかった。
func TestStepUnreachablePrecondition(t *testing.T) {
	doc := renderDoc(buildSrc(t, stepUnreachSrc), "scenario-tests")
	want := "| 2 | 取り消す | - 用意を待っている<br>- 「予約した会員」が存在する | 1. 「用意する」を行う |  |  |\n|  |  | - （手順1のあと）今日が期限の日より後<br>- 実行不可能（手順1のあとの値では、「今日が期限の日より後」は成り立たない） | 2. 窓口が期限を過ぎた予約を取り消す | 「取り消した」を返す | 取り消した |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	if n := strings.Count(doc, "実行不可能"); n != 1 {
		t.Errorf("実行不可能が %d か所。起きないテストケースの1つだけのはず:\n%s", n, doc)
	}
}
