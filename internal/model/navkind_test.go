package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 手続きの画面を積んで、完了の画面から、いちばん下の画面へ戻る。%CLOSEに、完了の画面の閉じる操作のgoを入れる。
const navKinds = `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    state タブ: 探す { screen 探す { show "探すのタブが表示される" } }
              | カート { screen カート { show "カートのタブが表示される"; on 手続きへ by 利用者 { describe "手続きへ進む"; go push 手続き } } }
    on カートのタブを押す by 利用者 { describe "カートのタブを押す"; go カート }
  }
  screen 手続き {
    describe "手続きの画面"
    show "手続きが表示される"
    on 確定する by 利用者 { describe "確定する"; go push 完了 }
    on 戻る by 利用者 { describe "戻る"; go back }
  }
  screen 完了 {
    describe "完了の画面"
    show "完了したと表示される"
    on 閉じる by 利用者 { describe "閉じる"; %CLOSE }
  }
  %EXTRA
}
usecase 注文する by 利用者 {
  from アプリ.完了.閉じる { scenario 完了の画面を閉じる }
}
`

func navModel(t *testing.T, close, extra string) (*Model, []string) {
	t.Helper()
	src := strings.NewReplacer("%CLOSE", close, "%EXTRA", extra).Replace(navKinds)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		if !d.Note {
			msgs = append(msgs, d.Error())
		}
	}
	return m, msgs
}

func TestGoBackToScreen(t *testing.T) {
	m, errs := navModel(t, "go back カート", "")
	for _, e := range errs {
		t.Errorf("エラー: %v", e)
	}
	var doc string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			doc = string(data)
		}
	}
	// 手続きの画面と完了の画面を閉じて、ホームのカートのタブへ戻る。
	if !strings.Contains(doc, "| 5. 閉じる | 画面「カート」へ戻る |") {
		t.Errorf("go back 画面 の行が無い:\n%s", doc)
	}
}

func TestNavKindErrors(t *testing.T) {
	cases := []struct{ name, close, extra, want string }{
		{"下に無い画面へ go back", "go back 単独", `screen 単独 { show "単独" }`, `go back 単独 in screen "完了" has no screen "単独" below it`},
		{"go reset で入った画面の go back", "go reset 案内", `screen 案内 { show "案内"; on 戻る by 利用者 { go back } }`, `go back in screen "案内" has no screen to return to. the screen is only reached by go replace or go reset from "閉じる"`},
		{"go reset でホームへ", "go reset ホーム", "", ""},
		{"無い画面へ go back", "go back 無い", "", `screen "無い" does not exist in system "アプリ"`},
	}
	for _, c := range cases {
		_, errs := navModel(t, c.close, c.extra)
		all := strings.Join(errs, "\n")
		if c.want == "" && len(errs) > 0 {
			t.Errorf("%s: エラーがある:\n%s", c.name, all)
		}
		if c.want != "" && !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない:\n%s", c.name, c.want, all)
		}
	}
}

// go reset は、積んだ画面を全部無くしてから積む。手順の探索の重なりも、そうなる。
func TestGoResetSteps(t *testing.T) {
	m, errs := navModel(t, "go reset ホーム", "")
	for _, e := range errs {
		t.Errorf("エラー: %v", e)
	}
	sys := m.Systems["アプリ"]
	sp := &stepper{m: m, sys: sys}
	st := stepState{stack: []stepFrame{sp.open("ホーム"), sp.open("手続き"), sp.open("完了")}}
	var got stepState
	sp.run(statements([]syntax.Item{&syntax.Go{Node: syntax.Node{Kind: "go"}, To: "screen", Mode: "reset", Screen: "ホーム"}}), 0, st, scope{sys: sys}, 0, func(s stepState) { got = s }, func(string, stepState) {})
	if len(got.stack) != 1 || got.stack[0].scr != "ホーム" {
		t.Errorf("重なりが、ホームの1つにならない: %v", got.stack)
	}
}
