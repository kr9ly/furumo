package model

import (
	"strings"
	"testing"
)

// 呼び出しを待ったあとで読む値を、待っている間にどれかのトリガー（自身を含む）が書けるときは、
// 「なりえない遷移元」を警告しない。警告に従って遷移元を消すと、グラフの検査でエラーになる。
func TestNoCannotOccurWarningAfterWait(t *testing.T) {
	const head = `actor 人
shape 中 { fail 通信エラー }
system 外 as 中 { operation 照合する query { result 一致 } }
`
	const login = head + `system 店 as 中 {
  entity 会員 { external "外で登録する" }
  entity セッション {
    external "端末ごとの記録"
    references 会員: 会員 [0..1] "ログインしている会員"
  }
  entry ログインする command by 人 {
    describe "ログインする"
    given セッション: セッション "端末のログイン"
    given 会員: 会員 "一致した会員"
    given 前の会員: セッション.会員
    call 外.照合する() { when result 一致 { } when fail 通信エラー { fail 通信エラー } }
    move セッション.会員: null | 前の会員 | others to 会員
    result ログイン完了
  }
}
`
	const button = head + `system アプリ as 中 {
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    state 表示: 前 { describe "前"; show "前" } | 後 { describe "後"; show "後" }
    on 押す by 人 {
      describe "押す"
      when 表示 is 前 {
        call 外.照合する() { when result 一致 { } when fail 通信エラー { } }
        move 表示: 前 | 後 to 後
      }
      when 表示 is 後 { ignore }
    }
  }
}
`
	const warning = "cannot occur at this point"
	for name, src := range map[string]string{"関連端": login, "画面のボタン": button} {
		if got := fromCondMsgs(t, src); strings.Contains(got, warning) {
			t.Errorf("%s: %s", name, got)
		}
	}
	// 呼び出しより前の move は、いままでどおり警告する
	before := strings.Replace(button, "        call 外.照合する() { when result 一致 { } when fail 通信エラー { } }\n        move 表示: 前 | 後 to 後\n",
		"        move 表示: 前 | 後 to 後\n        call 外.照合する() { when result 一致 { } when fail 通信エラー { } }\n", 1)
	if got := fromCondMsgs(t, before); !strings.Contains(got, `the source value "後" `+warning) {
		t.Errorf("呼び出しより前: %s", got)
	}
}
