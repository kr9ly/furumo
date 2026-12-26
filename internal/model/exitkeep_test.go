package model

import (
	"strings"
	"testing"
)

// 呼び出しを待つあいだにアプリを閉じると、待ちはキャンセルされ、exit keep のentityのstateは途中の値のまま残る。
// 閉じるトリガーが、待つトリガーの変える exit keep のstateのスライスに入るので、グラフがそれを見つける。
// 前は、閉じるトリガーがそのstateを変えないので、スライスに入らず、見つけなかった。
const exitKeepWaitSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 同期する command { result 同期できた }
}
system アプリ as 端末の中 {
  entity 端末 exit keep {
    state 同期: 未 { describe "同期していない" }
              | 同期中 { describe "同期している途中"; transient }
              | 済 { describe "同期した" }
  }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  on 同期する by 利用者 {
    describe "通知から同期する"
    given 端末: 端末 "この端末"
    when 端末.同期 is 未 {
      move 端末.同期: 未 to 同期中
      call サーバー.同期する() {
        when result 同期できた { move 端末.同期: 同期中 to 済 }
        when fail 届かない { move 端末.同期: 同期中 to 未 }
      }
    }
    when 端末.同期 is 同期中 | 済 { ignore }
  }
  screen ホーム {
    describe "ホームの画面"
    show "ホーム"
    on 閉じる by 利用者 { describe "閉じる"; go exit }
  }
}
`

func TestExitKeepStuckWhileWaiting(t *testing.T) {
	got := diagLines(t, exitKeepWaitSrc)
	if !strings.Contains(got, `can stay "同期中", which is declared transient`) {
		t.Fatalf("報告:\n%s", got)
	}
}
