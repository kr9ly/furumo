package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// system の直下の、画面を積む操作（通知を開く）は、画面が自分で始める処理が始まったあとに起こす（2026-12-28）。
// 前は、起動の直後の、読み込みが始まる前の状態から通知を開く手順になり、起動の行の期待結果が「読み込み中」で終わった。
func TestPushOnAfterScreenSettles(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape ネットワーク越し { fail 通信エラー }
system サーバー as ネットワーク越し {
  operation 残高を取得する query { result 取得完了 }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  on 通知を開く by 利用者 { describe "通知を開く"; go push 詳細 }
  screen ホーム {
    state 読み込み状態: 読み込み前 { show "残高を読み込んでいると表示される" }
      | 読み込み中 { show "残高を読み込んでいると表示される"; transient; leave to 読み込み前 }
      | 読み込み済み { show "残高が表示される" }
      | 読み込み失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.残高を取得する() {
        when result 取得完了 { move 読み込み状態: 読み込み中 to 読み込み済み }
        when fail 通信エラー { move 読み込み状態: 読み込み中 to 読み込み失敗 }
      }
    }
  }
  screen 詳細 {
    show "通知の詳細が表示される"
    on 戻るボタンを押す by 利用者 { go back }
  }
}
usecase 通知 by 利用者 {
  from アプリ.通知を開く
  scenario 通知を開く
}
`
	m := buildSrc(t, src)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	var doc string
	for _, d := range m.ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		doc += string(data)
	}
	var first string
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "| 1 | 通知を開く |") {
			first = l
		}
	}
	if !strings.Contains(first, "1. アプリを起動する") || !strings.Contains(first, "残高が表示される") {
		t.Errorf("起動の行が、読み込みが終わるまでにならない: %q\n%s", first, doc)
	}
}
