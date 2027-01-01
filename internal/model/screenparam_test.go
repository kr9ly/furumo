package model

import (
	"strings"
	"testing"
)

// 画面の引数で entity を渡す形。主の画面の do と操作が、未送信の一覧を読む。
const screenParamSrc = `actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { external "この題材の操作では作らない"
    state 一覧: 空 { describe "未送信の一覧が空" } | 有る { describe "未送信の一覧にメッセージがある" }
  }
  on 起動する by 利用者 { given 未送信: 未送信 "未送信の一覧"; go replace 主(未送信) }
  screen 主(未送信: 未送信) {
    state 送信: していない { describe "送っていない"; show "主" } | 送信中 { describe "送っている"; show "送信中"; transient } | 失敗 { describe "送れなかった"; show "送れなかった" }
    do 送り直す while 未送信.一覧 is 有る and 送信 is していない {
      move 送信: していない to 送信中
      call サーバー.届ける() { when result 届いた { } when fail 届かない { move 送信: 送信中 to 失敗 } }
      move 未送信.一覧: 有る to 空
      move 送信: 送信中 to していない
    }
    on 書いて送る by 利用者 {
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } }
    on 閉じる by 利用者 { go exit }
  }
}
usecase 起動する by 利用者 { from アプリ.起動する { scenario 起動する } }
usecase 送る by 利用者 { from アプリ.主.書いて送る {
  case 未送信.一覧 is 有る { scenario 送れない }
  case 未送信.一覧 is 空 { case サーバー.届ける is 届いた { scenario 送る }
   case サーバー.届ける is 届かない { scenario 未送信に残る } } } }
`

// 画面の引数で渡した entity も、画面の given と同じに、手順の探索が読む。前は、手順の探索のスコープに引数が入らず、
// 「送れない」の手順を導けなかった。画面の given で書いた形と、同じテスト仕様書になる。
func TestScreenParamSteps(t *testing.T) {
	m := buildSrc(t, screenParamSrc)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "could not be derived") || strings.Contains(d.Msg, "disagree") {
			t.Errorf("手順の警告: %s", d.Msg)
		}
	}
	given := strings.NewReplacer("go replace 主(未送信)", "go replace 主", "screen 主(未送信: 未送信) {", `screen 主 { given 未送信: 未送信 "未送信の一覧"`).Replace(screenParamSrc)
	g := buildSrc(t, given)
	for _, x := range []*Model{m, g} {
		if err := x.SetScope([]string{"アプリ"}); err != nil {
			t.Fatal(err)
		}
	}
	if a, b := renderDoc(m, "scenario-tests"), renderDoc(g, "scenario-tests"); a != b {
		t.Errorf("画面の引数で書いた形と、画面の given で書いた形で、テスト仕様書が違う:\n%s\n---\n%s", a, b)
	}
}
