package model

import (
	"strings"
	"testing"
)

// 主の画面は、未送信があれば、表示したまま自分で送る。送り終えるまでは、もう1度送れない。
const settledSrc = `
actor 利用者
shape 中 { }
system サーバー as 中 { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { external "この題材の操作では作らない"; state 一覧: 空 { describe "未送信が空" } | 有る { describe "未送信がある" } }
  on 起動する by 利用者 { go replace 主 }
  screen 主 { given 未送信: 未送信 "未送信"
    state 送信: していない { describe "送っていない"; show "送信ボタン" } | 送信中 { describe "送っている"; show "送信中" }
    do 送る処理 while 未送信.一覧 is 有る and 送信 is していない { move 送信: していない to 送信中
      call サーバー.届ける(); move 未送信.一覧: 有る to 空; move 送信: 送信中 to していない }
    on 書いて送る by 利用者 { when 未送信.一覧 is 有る { show "送り終えるまで待つように表示される" } when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } }
    on 閉じる by 利用者 { go exit } }
}
usecase 送る by 利用者 { from アプリ.主.書いて送る { case 未送信.一覧 is 有る { scenario 前のものがあると送れない } case 未送信.一覧 is 空 { scenario 送る } } }
usecase 閉じる by 利用者 { from アプリ.主.閉じる; scenario 閉じる }
`

// アクターの操作は、画面が自分で始める処理が始まったあとに行う。処理が始まる前の一瞬に操作する手順を選ばない。
// 応答が届いたあとでは条件に合わないので、応答が届く前に操作する手順になる。
// 前は、書いて送った直後（送る処理が始まる前）に、もう1度書いて送る手順を選び、手順2の期待結果が空だった。
func TestStepsAfterDoStarts(t *testing.T) {
	m := buildSrc(t, settledSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 2. 書いて送る | 送信中 |  |") || !strings.Contains(doc, "| 3. 応答が届く前に、書いて送る |") {
		t.Errorf("送る処理が始まったあとの手順になっていない:\n%s", doc)
	}
}
