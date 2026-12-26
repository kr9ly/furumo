package model

import (
	"strings"
	"testing"
)

// アプリは、どの状態からでも終了しうる。起動の操作は、終了のあとに起きる。
// exit reset のentityは初期値に戻ってから、起動の操作を読む。前は、状態遷移グラフが入力中のまま起動の操作を読んだ。
const relaunchResetSrc = `
actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  entity 下書き exit reset {
    state 内容: 無い { describe "下書きが無い" } | 入力中 { describe "下書きを入力中" }
    state 起動: 初回 { describe "初回" } | 2回目以降 { describe "2回目以降" }
  }
  on 起動する by 利用者 {
    describe "アプリを起動する"
    given 下書き: 下書き "端末の下書き"
    when 下書き.内容 is 無い { move 下書き.起動: 初回 | 2回目以降 to 2回目以降 }
    when 下書き.内容 is 入力中 { ignore }
    go replace 編集
  }
  screen 編集 {
    describe "編集の画面"
    show "編集"
    given 下書き: 下書き "端末の下書き"
    on 書く by 利用者 {
      describe "書く"
      when 下書き.内容 is 無い { move 下書き.内容: 無い to 入力中 }
      when 下書き.内容 is 入力中 { ignore }
    }
    on 閉じる by 利用者 { describe "閉じる"; go exit }
  }
}
usecase 起動する by 利用者 {
  from アプリ.起動する
  case 下書き.内容 is 無い { scenario 下書きが無いときに起動する }
  case 下書き.内容 is 入力中 { scenario 下書きを入力中に起動する }
}
`

func TestLaunchAfterTerminationResetsExitReset(t *testing.T) {
	got := diagLines(t, relaunchResetSrc)
	if !strings.Contains(got, `scenario "下書きを入力中に起動する" never happens`) {
		t.Fatalf("報告:\n%s", got)
	}
}

// 呼び出しを待つあいだにアプリが終了すると、待ちはキャンセルされ、exit keep のstateは途中の値のまま残る。
// go exit を書いていないアプリでも、起動の操作で見つける。
const relaunchKeepSrc = `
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
  }
}
`

func TestTerminationLeavesExitKeepStuck(t *testing.T) {
	got := diagLines(t, relaunchKeepSrc)
	if !strings.Contains(got, `can stay "同期中", which is declared transient`) {
		t.Fatalf("報告:\n%s", got)
	}
}
