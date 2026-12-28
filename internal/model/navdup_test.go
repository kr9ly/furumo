package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 呼び出しの結果ごとに同じ画面へ go すると、画面遷移の一覧の遷移先に、同じ画面が2回並んだ（2026-12-28）。
func TestNavigationNoDuplicateTargets(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape ネットワーク越し { fail 通信エラー }
system サーバー as ネットワーク越し {
  operation 支払う command { result 支払い完了; result 支払い済み }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 入力 }
  screen 入力 {
    describe "金額を入れる画面"
    show "金額の欄が表示される"
    on 支払うボタンを押す by 利用者 {
      call サーバー.支払う() {
        when result 支払い完了 { go push 完了 }
        when result 支払い済み { go push 完了 }
        when fail 通信エラー { show "支払えなかったと表示される" }
      }
    }
  }
  screen 完了 {
    describe "支払いの完了の画面"
    show "支払ったと表示される"
    on 閉じるボタンを押す by 利用者 { go back }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := m.navigationDoc()
	_, data, err := view.Render(doc, view.Options{Table: "md", Graph: "mermaid", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, "| 支払うボタンを押す | 支払いの完了の画面 |") {
		t.Errorf("遷移先が1つにならない:\n%s", out)
	}
}

// systemの直下の、画面を積む操作（通知を開いて go push する）の遷移元は、「開始」ではなく「（どの画面からでも）」（2026-12-28）。
// 起動の操作（go replace）は「開始」から出る。
func TestNavigationPushFromAnywhere(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace ホーム }
  on 通知を開く by 利用者 { describe "支払いの通知を開く"; go push 詳細 }
  screen ホーム { describe "ホームの画面"; show "ホームが表示される" }
  screen 詳細 {
    describe "支払いの詳細の画面"
    show "支払いの詳細が表示される"
    on 閉じるボタンを押す by 利用者 { go back }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	_, data, err := view.Render(m.navigationDoc(), view.Options{Table: "md", Graph: "mermaid", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{
		"| 開始 | 起動する | ホームの画面 |",
		"| （どの画面からでも） | 支払いの通知を開く | 支払いの詳細の画面 |",
		`(["（どの画面からでも）"])`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が無い:\n%s", want, out)
		}
	}
}
