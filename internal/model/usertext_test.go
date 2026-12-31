package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 内部の名前を含む文を、利用者の書き方に直す
func TestUserText(t *testing.T) {
	for _, c := range [][2]string{
		{`"予約.` + syntax.ExistState + `" is "` + syntax.ExistYes + `"`, `"予約" is not null`},
		{`"予約.` + syntax.ExistState + `" is "` + syntax.ExistNo + `"`, `"予約" is null`},
		{`"予約.` + syntax.ExistState + `" is checked`, `"予約" is checked`},
		{`state "` + memberState + `一覧:12" of`, `state "一覧" of`},
	} {
		if got := userText(c[0]); got != c[1] {
			t.Errorf("userText(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

// その when の無いトリガーに、レコードの有無の case を書いたときの文
func TestCaseNullWithoutWhen(t *testing.T) {
	src := `
actor u
shape n { fail 通信エラー not applied }
system S as n {
  entity 予約 { external "別の仕様で作る" }
  entry 調べる query by u {
    given 予約: 予約 [0..1] "予約"
    result ある
  }
}
usecase c by u { from S.調べる { case 予約 is null { scenario 調べる } } }
`
	found := false
	for _, d := range build(t, src) {
		found = found || strings.Contains(d.Msg, `no when on this trigger's path asks whether "予約" is null`)
		if strings.Contains(d.Msg, "\a") {
			t.Errorf("内部の名前が出ている: %q", d.Msg)
		}
	}
	if !found {
		t.Error("when の無い case を知らせる文が無い")
	}
}
