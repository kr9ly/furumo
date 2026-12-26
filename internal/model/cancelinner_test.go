package model

import (
	"strings"
	"testing"
)

// cancelの文で、呼び出し先のentryが中の呼び出しを待っているところをキャンセルしても、アプリの呼び出しの
// when cancel を読む。前は、待ちのキーがentryの中の呼び出しのものだったので、when cancel が読まれず、
// 送信中のまま、何も待たない状態が残った。
const cancelInnerSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
shape 中 { }
system データベース as 中 {
  operation 書く command { result 書いた }
}
system サーバー as 遠い {
  entity 記録 {
    state 状況: 無い { describe "無い" } | 書き中 { describe "書いている" } | 済み { describe "書いた" }
  }
  entry 送る command() by アプリ {
    given 記録: 記録 "記録"
    when 記録.状況 is 書き中 | 済み { result 送れた }
    when 記録.状況 is 無い {
      move 記録.状況: 無い to 書き中
      call データベース.書く() {
        when result 書いた { move 記録.状況: 書き中 to 済み; result 送れた }
      }
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    state 表示: まだ { describe "まだ"; show "送るボタン" } | 送信中 { describe "送っている"; show "送っている"; transient } | 止めた { describe "止めた"; show "止めた" } | 済み { describe "送った"; show "送った" }
    on 送るを押す by 人 {
      describe "送る"
      when 表示 is まだ {
        move 表示: まだ to 送信中
        call サーバー.送る() {
          when result 送れた { move 表示: 送信中 to 済み }
          when fail 通信できない { move 表示: 送信中 to まだ }
          when cancel { move 表示: 送信中 to 止めた }
        }
      }
      when 表示 is 送信中 | 止めた | 済み { ignore }
    }
    on やめる by 人 {
      describe "やめる"
      when 表示 is 送信中 { cancel 送るを押す }
      when 表示 is まだ | 止めた | 済み { ignore }
    }
  }
}
`

func TestCancelReadsWhenCancelWhileEntryWaits(t *testing.T) {
	got := diagLines(t, cancelInnerSrc)
	if strings.Contains(got, "declared transient") || strings.Contains(got, "error") {
		t.Fatalf("報告:\n%s", got)
	}
}
