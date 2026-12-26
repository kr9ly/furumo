package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// お気に入りの一覧で、外すボタンを押すと、外し中へ移して呼び出しを待つ。FAILは、失敗の分岐に入れる文。
const transientSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity お気に入り {
    state 登録: 無し { describe "登録していない" } | 有り { describe "登録している"; external "ほかの画面で登録する。このfurumospecには書かない" }
  }
  entry 外す command() by アプリ {
    given f: お気に入り "外すお気に入り"
    when f.登録 is 有り { move f.登録: 有り to 無し; result 外した }
    when f.登録 is 無し { result 外した }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "お気に入りの一覧の画面"
    state 表示: 通常 { describe "外せる"; show "外すボタン" } | 外し中 { describe "外している途中"; show "外している"; TRANSIENT leave to 通常 }
    on 外すを押す by 人 {
      describe "外すボタンを押す"
      when 表示 is 外し中 { ignore }
      when 表示 is 通常 {
        move 表示: 通常 to 外し中
        call サーバー.外す() {
          when result 外した { move 表示: 外し中 to 通常; show "外した" }
          when fail 通信できない { FAIL show "通信できない" }
        }
      }
    }
    on 詳しくを押す by 人 { describe "詳しくを押す"; go push 詳細 }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
`

func transientSource(transient, fail string) string {
	return strings.NewReplacer("TRANSIENT ", transient, "FAIL ", fail).Replace(transientSrc)
}

// diagsを、1件1行の文にする。
func diagLines(t *testing.T, src string) string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		return strings.Join(msgs, "\n")
	}
	_, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		msgs = append(msgs, d.Error())
	}
	return strings.Join(msgs, "\n")
}

func TestTransientSyntax(t *testing.T) {
	if got := diagLines(t, transientSource("transient; transient; ", "")); !strings.Contains(got, "transient is written twice in \"外し中\"") {
		t.Errorf("2回書いたのに、エラーにならない:\n%s", got)
	}
	if got := diagLines(t, transientSource("transient \"送っている\"; ", "")); !strings.Contains(got, "transient takes no reason") {
		t.Errorf("理由を書いたのに、エラーにならない:\n%s", got)
	}
	// 出る遷移が無い値への宣言は、宣言と両立しない。leave to は数えない
	noOut := strings.Replace(transientSource("transient; ", ""), `when result 外した { move 表示: 外し中 to 通常; show "外した" }`, `when result 外した { show "外した" }`, 1)
	if got := diagLines(t, noOut); !strings.Contains(got, `"外し中" is declared transient, but "表示" has no outgoing transition from "外し中"`) {
		t.Errorf("出る遷移の無い値への宣言が、エラーにならない:\n%s", got)
	}
	src := strings.Replace(transientSource("", ""), "screen 詳細 {", "screen 詳細 {\n    transient", 1)
	if got := diagLines(t, src); !strings.Contains(got, "transient") {
		t.Errorf("値の外に書いたのに、エラーにならない:\n%s", got)
	}
}
