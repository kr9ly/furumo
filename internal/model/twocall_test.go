package model

import (
	"strings"
	"testing"
)

// サーバーのテストで、アプリの1つの操作が、テスト対象のentryを2つ順に呼ぶ（読んでから書く）とき、呼び出しごとに行を分ける。
// 前は、1つ目の呼び出しの行に、2つの結果が並び、2つ目の呼び出しが手順から抜けた。始める前のデータは1行目に、
// 2つ目の呼び出しの中で受けた結果は2行目に書く。
func TestServerRowsPerInboundCall(t *testing.T) {
	m := buildE2E(t, `actor 利用者
shape 中 { }
shape 遠く { fail 届かない }
system 外部 as 遠く { operation 確かめる query { result 確かめた; fail 確かめられない } }
system サーバー as 中 {
  entity 記録 { external "この題材の操作では作らない"; state 有無: 無い { describe "記録が無い" } | 有る { describe "記録がある" } }
  entry 読む query by アプリ { result 読めた }
  entry 書く command by アプリ { given 記録: 記録 "書く記録"
    call 外部.確かめる() { when result 確かめた { } when fail 確かめられない { fail 書けない } when fail 届かない { fail 書けない } }
    when 記録.有無 is 無い { move 記録.有無: 無い to 有る; result 書いた } when 記録.有無 is 有る { result 済みだった } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 { show "主"
    on 押す by 利用者 { call サーバー.読む(); call サーバー.書く() { when result 書いた { show "書いた" } when result 済みだった { show "済み" } when fail 書けない { show "書けない" } } }
  }
}
usecase 押す by 利用者 { from アプリ.主.押す { case サーバー.書く is 書いた { scenario 書けた } case サーバー.書く is 済みだった { scenario 済みだった } case サーバー.書く is 書けない { scenario 書けない } } }
usecase 読む { from サーバー.読む; scenario 読む }
usecase 書く { from サーバー.書く { case 外部.確かめる is 確かめた { case 記録.有無 is 無い { scenario 初めて書く } case 記録.有無 is 有る { scenario 2回目 } } case 外部.確かめる is 確かめられない | 届かない { scenario 確かめられない } } }
`)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := testsText(t, m)
	for _, want := range []string{
		"| 1 | 書けた | 記録が無い | 1. アプリが読む | 「読めた」を返す |  |\n|  |  |  | 2. アプリが書く | 「書いた」を返す | 記録がある |",
		"| 3-1 | 書けない |  | 1. アプリが読む | 「読めた」を返す |  |\n|  |  | - 外部の「確かめる」の呼び出しがエラー「確かめられない」を返す<br>- 「書く記録」が存在する | 2. アプリが書く | エラー「書けない」を返す | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}
