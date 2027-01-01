package model

import (
	"strings"
	"testing"
)

// 操作の続きに入れるdoは、経路が変えたstateを条件に読むものだけ。読み込みのdoは、送る操作が変えないstateだけを読むので、
// 送る操作の続きに入らない。前は、経路が見ていない画面のstateをどの値でもよいものとして読み、読み込みが送信の前後に挟まる
// テストケースが2つずつでき、読み込みが失敗して終わる経路では、送信のdoまで進まずに経路が終わった。
func TestContinueOnlyEnabledDo(t *testing.T) {
	m := buildE2E(t, `actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 読む query { result 読めた }; operation 届ける command { result 届いた } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 読み込み: まだ { describe "読む前"; show "読み込み中" } | 読み込み中 { describe "読んでいる"; show "読み込み中" } | 済み { describe "読んだ"; show "本文" } | 失敗 { describe "読めない"; show "読めない" }
    state 送信: 無い { describe "送っていない"; show "マーク無し" } | 待ち { describe "送る前"; show "待ちマーク" } | 送信中 { describe "送っている"; show "送信中マーク" } | 失敗2 { describe "送れない"; show "失敗マーク" }
    do 読み込む while 読み込み is まだ { move 読み込み: まだ to 読み込み中
      call サーバー.読む() { when result 読めた { move 読み込み: 読み込み中 to 済み } when fail 届かない { move 読み込み: 読み込み中 to 失敗 } } }
    do 送る処理 while 送信 is 待ち { move 送信: 待ち to 送信中
      call サーバー.届ける() { when result 届いた { move 送信: 送信中 to 無い } when fail 届かない { move 送信: 送信中 to 失敗2 } } }
    on 送る by 利用者 { when 送信 is 無い { move 送信: 無い to 待ち } when 送信 is 待ち | 送信中 | 失敗2 { ignore } }
    on 読み込み直す by 利用者 { when 読み込み is 失敗 { move 読み込み: 失敗 to まだ } when 読み込み is まだ | 読み込み中 | 済み { never "無い" } }
  }
}
usecase 送る by 利用者 { from アプリ.主.送る { case 送信 is 無い {
  case サーバー.届ける is 届いた { scenario 送る } case サーバー.届ける is 届かない { scenario 送れない } }
  case 送信 is 待ち | 送信中 | 失敗2 { untested "略" } } }
`)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "ends without reaching a scenario") {
			t.Errorf("経路が終わる警告がある: %s", d.Msg)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := testsText(t, m)
	want := "| 1 | 送る |  | 1. 起動する | 1. 画面「主」へ遷移する<br>2. 読み込み中<br>3. マーク無し<br>4. 本文 |  |\n|  |  |  | 2. 送る | 1. 待ちマーク<br>2. 送信中マーク<br>3. マーク無し | サーバーの「届ける」を呼び出してある |"
	if !strings.Contains(doc, want) || strings.Contains(doc, "| 1-2 |") {
		t.Errorf("送るのテストケースが違う:\n%s", doc)
	}
}

// 画面が表示した時点で始めるdoの中で、アプリのentityの初期値でない値（未送信がある）を読む経路は、シナリオの case に書いて
// いなくても、その値を作る手順を導く。前は、シナリオの経路の全部で値が分かれるので値を作らず、事前条件にも出さず、
// 最初の起動では起きない送信が、期待結果に載った。
func TestCaseEntityNeedsInDo(t *testing.T) {
	m := buildE2E(t, `actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 届ける command { result 届いた }; operation 読む query { result 読めた } }
system アプリ as 中 {
  entity 未送信 exit keep { external "この題材の操作では作らない"; state 一覧: 空 { describe "未送信が空" } | 有る { describe "未送信がある" } }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 { show "一覧"; on 開く by 利用者 { go push 詳細 } }
  screen 詳細 { given 未送信: 未送信 "未送信"
    state 送信: 確かめる前 { describe "確かめる前"; show "詳細" } | していない { describe "送っていない"; show "マーク無し" } | 送信中 { describe "送っている"; show "送信中" } | 失敗 { describe "送れない"; show "失敗" }
    state 読み込み: まだ { describe "読む前"; show "読む前" } | 読み込み中 { describe "読み込んでいる"; show "読み込み中" } | 済み { describe "読んだ"; show "本文" } | 失敗2 { describe "読めない"; show "読めない" }
    do 読む処理 while 読み込み is まだ { move 読み込み: まだ to 読み込み中; call サーバー.読む() { when result 読めた { move 読み込み: 読み込み中 to 済み } when fail 届かない { move 読み込み: 読み込み中 to 失敗2 } } }
    do 送る処理 while 送信 is 確かめる前 {
      when 未送信.一覧 is 空 { move 送信: 確かめる前 to していない }
      when 未送信.一覧 is 有る { move 送信: 確かめる前 to 送信中
        call サーバー.届ける() { when result 届いた { move 送信: 送信中 to していない; move 未送信.一覧: 有る to 空 } when fail 届かない { move 送信: 送信中 to 失敗 } } } }
    on 書く by 利用者 { when 未送信.一覧 is 有る { ignore } when 未送信.一覧 is 空 and 送信 is していない { move 未送信.一覧: 空 to 有る; move 送信: していない to 確かめる前 }
      when 未送信.一覧 is 空 and 送信 is 確かめる前 | 送信中 | 失敗 { ignore } }
    on 閉じる by 利用者 { go exit }
  }
}
usecase 開く by 利用者 { from アプリ.一覧.開く { case サーバー.読む is 読めた { scenario 開いて読む } case サーバー.読む is 届かない { scenario 開いて読めない } } }
usecase 書く by 利用者 { from アプリ.詳細.書く { case 未送信.一覧 is 空 { case 送信 is していない { scenario 書く } case 送信 is 確かめる前 | 送信中 | 失敗 { untested "略" } } case 未送信.一覧 is 有る { untested "略" } } }
`)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := testsText(t, m)
	want := "|  |  | サーバーの「届ける」の呼び出しがエラー「届かない」を返す | 3. 書く |"
	if !strings.Contains(doc, want) || !strings.Contains(doc, "| 4. 閉じる | アプリを終了する |") {
		t.Errorf("未送信を作る手順が無い:\n%s", doc)
	}
}
