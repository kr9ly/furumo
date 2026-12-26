package model

import (
	"strings"
	"testing"
)

// トークの画面は、起動の go replace でも、通知を開く操作（systemの直下）の go push でも表示される。
const selfPushSrc = `
actor 利用者
shape 遠く { fail 届かない }
shape 中 { }
system サーバー as 遠く { operation 読む query { result 読めた } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace トーク }
  on 通知を開く by 利用者 { go push トーク }
  screen トーク {
    state 読み込み: まだ { describe "読み込む前"; show "読み込み中" }
      | 読み込み中 { describe "読み込んでいる"; show "読み込み中"; leave to まだ }
      | 済み { describe "読み込んだ"; show "メッセージ" }
      | 失敗 { describe "読めなかった"; show "読めなかったと表示される" }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.読む() { when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 届かない { move 読み込み: 読み込み中 to 失敗 } }
    }
    on 戻る by 利用者 { go back }
  }
}
usecase 戻る by 利用者 {
  from アプリ.トーク.戻る {
    case トーク.読み込み is 読み込み中 { scenario 読み込み中に通知を開いて戻る }
    scenario 戻る
  }
}
usecase 通知 by 利用者 { from アプリ.通知を開く; scenario 通知を開く }
`

// systemの直下のトリガーの go push は、遷移先が同じ画面でも、いまの画面を残して上に積む。戻ってくるので、
// 読み込み中の leave to は使われる。前は、同じ画面への go push を、画面を離れないものとして数え、使われないと警告した。
func TestSystemPushToSameScreenReturns(t *testing.T) {
	m := buildSrc(t, selfPushSrc)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "is never used") {
			t.Errorf("leave to が使われないと警告した: %s", d.Msg)
		}
	}
}
