package model

import (
	"strings"
	"testing"
)

// go exit で閉じるトリガーが、exit reset のentityのstateを変えないトリガーでも、そのstateのスライスに入る。
// 前は、閉じるトリガーがスライスに入らず、閉じると初期値に戻るエッジが無いので、入力中が出るエッジの無いノードになった。
// 閉じると初期値に戻ることは、1つのトリガーを読む検査でも、出る遷移に数える。
const exitResetSliceSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 送る command { result 送れた }
}
system アプリ as 端末の中 {
  entity 下書き exit reset {
    state 内容: 無い { describe "下書きが無い" } | 入力中 { describe "下書きを入力中" }
  }
  on 起動する by 利用者 {
    describe "アプリを起動する"
    go replace 編集
  }
  screen 編集 {
    describe "編集の画面"
    given 下書き: 下書き "端末の下書き"
    state 送信: まだ { show "送るボタン" } | 送信中 { show "送信中"; leave to まだ } | 済み { show "送った" }
    on 書く by 利用者 {
      describe "書く"
      when 下書き.内容 is 無い { move 下書き.内容: 無い to 入力中 }
      when 下書き.内容 is 入力中 { ignore }
    }
    on 送る by 利用者 {
      describe "送るボタンを押す"
      when 送信 is まだ {
        move 送信: まだ to 送信中
        call サーバー.送る() {
          when result 送れた { move 送信: 送信中 to 済み }
          when fail 届かない { move 送信: 送信中 to まだ }
        }
      }
      when 送信 is 送信中 | 済み { ignore }
    }
    on 設定へ by 利用者 { describe "設定を開く"; go push 設定 }
    on 閉じる by 利用者 { describe "閉じる"; go exit }
  }
  screen 設定 {
    describe "設定の画面"
    show "設定"
    on 戻る by 利用者 { describe "戻る"; go back }
  }
}
`

func TestExitResetSliceHasClosingTrigger(t *testing.T) {
	got := diagLines(t, exitResetSliceSrc)
	if strings.Contains(got, "no outgoing edge") || strings.Contains(got, `from "入力中"`) {
		t.Fatalf("報告:\n%s", got)
	}
	// 初期値でない値でも、exit reset でないstateは、いままでどおり警告する
	if !strings.Contains(got, `"送信" has no outgoing transition from "済み"`) {
		t.Fatalf("報告:\n%s", got)
	}
}

// go exit でアプリを閉じると、systemの直下のトリガーの待ちもキャンセルされる。
// 前は、画面のトリガーの待ちだけをキャンセルしたので、閉じて初期値に戻ったあとに結果が届き、
// 遷移元に合わない値から move を読んだ。
const exitCancelsSystemWaitSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 同期する command { result 同期できた }
}
system アプリ as 端末の中 {
  entity 端末 exit reset {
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

func TestExitCancelsSystemTriggerWait(t *testing.T) {
	got := diagLines(t, exitCancelsSystemWaitSrc)
	if strings.Contains(got, "may be") || strings.Contains(got, "error") || strings.Contains(got, "warning") {
		t.Fatalf("報告:\n%s", got)
	}
}
