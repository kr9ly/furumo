package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// どの given にも説明を書ける。書けば、仕様書の主語に使い、条件や関係からは作らない。
func TestGivenDescriptionAsSubject(t *testing.T) {
	src := `actor 利用者
shape 内部 { fail 対象外 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 会員 {
    external "画面で作る"
    state 状態: 有効 { describe "有効な会員" } | 停止 { describe "停止した会員" }
  }
  entity 注文 {
    external "画面で作る"
    references 会員: 会員 [0..1] "注文した会員"
    state 進み: 確定 { describe "確定した注文" } | 出荷済み { describe "出荷した注文" }
  }
  entry 調べる command by 利用者 {
    describe "調べる"
    given 会員: 会員 "ログインしている会員"
    given 注文: 注文 [0..1] "対象の注文"
    given 一覧: 注文 [*] "確定した注文の一覧" { 進み is 確定 }
    when 注文 is null { fail 対象外 }
    when 注文 is not null {
      when 注文.会員 is null { fail 対象外 }
      when 注文.会員 is not null {
        given 本人: 注文.会員 "注文した本人"
        when 本人.状態 is 停止 { fail 対象外 }
        when 本人.状態 is 有効 {
          when any 一覧 { result あり }
          when none 一覧 { result なし }
        }
      }
    }
  }
}
usecase 調べる by 利用者 { from サーバー.調べる { scenario 調べる } }
`
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラー: %v", d.Msg)
		}
	}
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{"「対象の注文」が存在しない", "「確定した注文の一覧」が1件も無い", "「注文した本人」"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が無い:\n%s", want, out)
		}
	}
}
