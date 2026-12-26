package model

import (
	"strings"
	"testing"
)

// 一覧の画面が、表示した時点で、when を書かない呼び出しで送る。送っているあいだに詳細の画面へ離れて、戻る。
const soleWhenSrc = `
actor 利用者
shape 中 { }
system サーバー as 中 { operation 届ける command { result 届いた } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 送信: 前 { describe "送る前"; show "一覧の送る前" } | 送信中 { describe "送っている"; show "一覧で送信中"; leave to 前 } | 済み { describe "送った"; show "一覧で送信済み" }
    do 送る while 送信 is 前 { move 送信: 前 to 送信中; call サーバー.届ける(); move 送信: 送信中 to 済み }
    on 開く by 利用者 { go push 詳細 } }
  screen 詳細 {
    state 読込: 前2 { describe "読む前"; show "詳細の読む前" } | 読込中 { describe "読んでいる"; show "詳細の読み込み中" } | 済み2 { describe "読んだ"; show "詳細の本文" }
    do 読む while 読込 is 前2 { move 読込: 前2 to 読込中; call サーバー.届ける(); move 読込: 読込中 to 済み2 }
    on 戻る by 利用者 { go back } }
}
usecase 戻る by 利用者 { from アプリ.詳細.戻る { case 一覧.送信 is 送信中 { scenario 送信中に開いて戻る } scenario 戻る } }
usecase 開く by 利用者 { from アプリ.一覧.開く; scenario 開く }
`

// when を書かない呼び出しも、応答を待つ。待つあいだに離れる手順を導ける。when を書いた呼び出しと同じ手順になる。
// 前は、待たずに次の文へ進んだので、送信中に離れる状態に着けず、手順を導けないと警告した。
func TestStepsWaitForCallWithoutWhen(t *testing.T) {
	m := buildSrc(t, soleWhenSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 2. 応答が届く前に、開く |") {
		t.Errorf("送信中に離れる手順が無い:\n%s", doc)
	}
}
