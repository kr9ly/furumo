package model

import (
	"strings"
	"testing"
)

// 主の画面の送信のstateは、開いた直後と送っていないが、同じ文「主」を見せる。起動すると、未送信があれば自分で送る。
const reshownSrc = `
actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { external "この題材の操作では作らない"
    state 一覧: 空 { describe "未送信の一覧が空" } | 有る { describe "未送信の一覧にメッセージがある" }
  }
  on 起動する by 利用者 { given 未送信: 未送信 "未送信の一覧"; go replace 主 }
  screen 主 { given 未送信: 未送信 "未送信の一覧"
    state 送信: 開いた直後 { describe "開いた直後"; show "主"; transient } | していない { describe "送っていない"; show "主" } | 送信中 { describe "送っている"; show "送信中"; transient } | 失敗 { describe "送れなかった"; show "送れなかった" }
    do 送り直す while 送信 is 開いた直後 {
      when 未送信.一覧 is 空 { move 送信: 開いた直後 to していない }
      when 未送信.一覧 is 有る {
      move 送信: 開いた直後 to 送信中
      call サーバー.届ける() { when result 届いた { } when fail 届かない { move 送信: 送信中 to 失敗 } }
      move 未送信.一覧: 有る to 空
      move 送信: 送信中 to していない }
    }
    on 書いて送る by 利用者 {
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る; move 送信: 開いた直後 | していない | 失敗 to 開いた直後 } }
    on 閉じる by 利用者 { go exit }
  }
}
usecase 起動する by 利用者 { from アプリ.起動する { case 未送信.一覧 is 空 { scenario 空で起動する } case 未送信.一覧 is 有る { case サーバー.届ける is 届いた { scenario 起動すると届く { e2e { setup 未送信に残る } } } case サーバー.届ける is 届かない { scenario 起動しても届かない } } } }
usecase 送る by 利用者 { from アプリ.主.書いて送る {
  case 未送信.一覧 is 有る { scenario 送れない }
  case 未送信.一覧 is 空 { case サーバー.届ける is 届いた { scenario 送る { e2e } }
   case サーバー.届ける is 届かない { scenario 未送信に残る } } } }
`

// 同じstateの表示が、別の文を経て、同じ文に戻ったときは、期待結果にもう1度書く（主、送信中、主）。
// 同じstateが同じ文のまま出し直したときは書かない。前は、同じ行の中の同じ文を、2つ目から全部消していたので、
// 送信中のまま終わるように読めた。
func TestExpectReshownText(t *testing.T) {
	m := buildSrc(t, reshownSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 4. 起動する | 1. 画面「主」へ遷移する<br>2. 主<br>3. 送信中<br>4. 主 |") {
		t.Errorf("送信中から戻った表示が、期待結果に無い:\n%s", doc)
	}
	if strings.Contains(doc, "2. 主<br>3. 主") {
		t.Errorf("同じ文が続けて並んだ:\n%s", doc)
	}
}
