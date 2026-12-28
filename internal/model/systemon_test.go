package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// system が起こす on（時計の期限）を from に書くと、アクターの操作と同じく、起動からの手順を導く（2026-12-28）。
// 手順の行の頭に、テスト環境で発生させることを書く（systemOnMark）。
func TestStepsToOnBySystem(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system 時計 as 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace ホーム }
  screen ホーム {
    show "ホームが表示される"
    on コードボタンを押す by 利用者 { go push コード }
  }
  screen コード {
    state 表示状態: 表示中 { describe "コードを表示している"; show "コードが表示される" }
                  | 期限切れ { describe "期限が切れた"; show "期限が切れたと表示される" }
    on 期限が切れる by 時計 {
      when 表示状態 is 表示中 { move 表示状態: 表示中 to 期限切れ }
      when 表示状態 is 期限切れ { ignore }
    }
    on 閉じるボタンを押す by 利用者 { go back }
  }
}
usecase 期限が切れる by 利用者 {
  from アプリ.コード.期限が切れる {
    case 表示状態 is 表示中 { scenario 期限が切れる }
    case 表示状態 is 期限切れ { scenario 期限切れのあとは何も起きない }
  }
}
`
	var msgs []string
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); strings.Contains(all, "could not be derived") {
		t.Errorf("system が起こす on への手順を導かない:\n%s", all)
	}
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
	for _, want := range []string{
		systemOnIntro,
		"| 2. コードボタンを押す |",
		"| 3. " + systemOnMark + "時計が期限が切れる | 期限が切れたと表示される |",
		// 2つ目のシナリオは、期限が切れたあとに、もう1度起こす。途中の行も、同じ文で書く
		"| 3. " + systemOnMark + "時計が期限が切れる | 期限が切れたと表示される |  |",
		"| 4. " + systemOnMark + "時計が期限が切れる | 表示は変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "起動からの手順を導けなかった") {
		t.Errorf("手順を導けなかった行が残る:\n%s", doc)
	}
}

// アクターの操作で作れる状態へは、system が起こす on を使わずに至る。操作の数が多くても、アクターの操作の手順を選ぶ（2026-12-28）。
// 通知で支払いの完了の画面へ移れても、閉じるボタンの手順は、支払うボタンを押して至る。
func TestStepsPreferActorOverSystemOn(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system 通知 as 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace ホーム }
  screen ホーム {
    show "ホームが表示される"
    on 支払いへ進むボタンを押す by 利用者 { go push 入力 }
    on コードボタンを押す by 利用者 { go push コード }
  }
  screen 入力 {
    show "金額の欄が表示される"
    on 確認ボタンを押す by 利用者 { go push 確認 }
  }
  screen 確認 {
    show "支払う金額が表示される"
    on 支払うボタンを押す by 利用者 { go replace 完了 }
  }
  screen コード {
    show "コードが表示される"
    on 支払われた by 通知 { go replace 完了 }
  }
  screen 完了 {
    show "支払いが完了したと表示される"
    on 閉じるボタンを押す by 利用者 { go back }
  }
}
usecase 支払いを閉じる by 利用者 {
  from アプリ.完了.閉じるボタンを押す
  scenario 支払いを閉じる
}
usecase コードで支払われる by 利用者 {
  from アプリ.コード.支払われた
  scenario コードで支払われる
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
	// ユースケースごとの節に分ける。目次のあとの、2つ目のユースケースの見出しで分ける
	at := strings.Index(doc, "\n## 2. コードで支払われる")
	if at < 0 {
		t.Fatalf("節の見出しが無い:\n%s", doc)
	}
	closing, paid := doc[strings.Index(doc, "\n## 1. "):at], doc[at:]
	// system が起こす on の行があるので、冒頭に、その行の読み方を書く
	if !strings.Contains(doc, systemOnIntro) {
		t.Errorf("冒頭に %q が無い:\n%s", systemOnIntro, doc)
	}
	if !strings.Contains(closing, "| 4. 支払うボタンを押す |") || strings.Contains(closing, systemOnMark) {
		t.Errorf("アクターの操作で作れる状態に、system が起こす on を使う:\n%s", closing)
	}
	if !strings.Contains(paid, "| 3. "+systemOnMark+"通知が支払われた |") {
		t.Errorf("system が起こす on のユースケースのトリガーの行が無い:\n%s", paid)
	}
}

// E2Eテストで、system が起こす on をユースケースのトリガーにしたとき、起こされる側（テスト対象のアプリ）を、
// 結果を準備する相手として冒頭の文に並べない（2026-12-28）。
func TestSystemOnTriggerIsNotPrepared(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system 時計 as 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace コード }
  screen コード {
    state 表示状態: 表示中 { show "コードが表示される" } | 期限切れ { show "期限が切れたと表示される" }
    on 期限が切れる by 時計 {
      when 表示状態 is 表示中 { move 表示状態: 表示中 to 期限切れ }
      when 表示状態 is 期限切れ { ignore }
    }
  }
}
usecase 期限が切れる by 利用者 {
  from アプリ.コード.期限が切れる {
    case 表示状態 is 表示中 { scenario 期限が切れる { e2e } }
    case 表示状態 is 期限切れ { untested "表示は変わらない" }
  }
}
`
	m := buildSrc(t, src)
	var doc string
	for _, d := range m.ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		doc += string(data)
	}
	if strings.Contains(doc, "事前条件として準備する") {
		t.Errorf("起こされる側を、準備する相手に並べる:\n%s", doc)
	}
	if !strings.Contains(doc, "| 2. "+systemOnMark+"時計が期限が切れる |") {
		t.Errorf("E2Eテストの手順に、system が起こす on の行が無い:\n%s", doc)
	}
}
