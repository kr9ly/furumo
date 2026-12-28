package model

import (
	"strings"
	"testing"
)

// 呼び出し元が引数で渡した given は、entry の引数と同じ1件として読む（2026-12-28）。
// 前は、札を確かめる が 札 を変えないので、引数を、まだ発行していない別の札にも結びつけ、never のエラーになった。
const argBindSrc = `actor 利用者
shape 端末の中 { }
shape ネットワーク越し { fail 通信エラー not applied }
system サーバー as ネットワーク越し {
  entity 札 {
    state 状況: 未発行 { describe "まだ発行していない札" } | 有効 { describe "発行した札" }
  }
  entry 札を発行する command(札: 札) by アプリ {
    move 札.状況: 未発行 | 有効 to 有効
    result 発行完了
  }
  entry 札を確かめる query(札: 札) by アプリ {
    when 札.状況 is 有効 { result 有効 }
    when 札.状況 is 未発行 { never "アプリは、発行した札だけを確かめる" }
  }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 札の画面 }
  screen 札の画面 {
    given 札: サーバー.札 "この画面の札"
    state 札の状態: 発行前 { show "用意している" } | 発行中 { show "用意している"; transient } | 表示中 { show "札が表示される" } | 確認済み { show "有効と表示される" }
    do 札を発行する while 札の状態 is 発行前 {
      move 札の状態: 発行前 to 発行中
      call サーバー.札を発行する(札) {
        when result 発行完了 { move 札の状態: 発行中 to 表示中 }
        when fail 通信エラー { move 札の状態: 発行中 to 発行前 }
      }
    }
    do 札を確かめる while 札の状態 is 表示中 {
      move 札の状態: 表示中 to 確認済み
      call サーバー.札を確かめる(札) {
        when result 有効 { }
        when fail 通信エラー { }
      }
    }
  }
}
`

func TestEntryArgBoundToCallerGiven(t *testing.T) {
	var msgs []string
	for _, d := range buildAll(t, argBindSrc) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	if strings.Contains(all, "written as never is entered") {
		t.Errorf("引数で渡した札とは別の札を、確かめる呼び出しが受け取った:\n%s", all)
	}
	// entry の中で書いた given（引数ではないもの）は、いままでどおり別のレコードにも結びつける
	src := strings.Replace(argBindSrc, "entry 札を確かめる query(札: 札) by アプリ {", "entry 札を確かめる query by アプリ {\n    given 札: 札 \"確かめる札\"", 1)
	src = strings.Replace(src, "call サーバー.札を確かめる(札) {", "call サーバー.札を確かめる() {", 1)
	msgs = nil
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	all = strings.Join(msgs, "\n")
	if !strings.Contains(all, "written as never is entered") {
		t.Errorf("引数で渡さない given を、別のレコードに結びつけなくなった:\n%s", all)
	}
}
