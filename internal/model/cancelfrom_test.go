package model

import (
	"strings"
	"testing"
)

// 編集の画面のやめるボタンは、保存を押した操作の呼び出しを cancel で止める。呼び出しの when cancel が、やめたに移す。
const cancelFromSrc = `
actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  entry 保存する command(メモ: メモ) by アプリ { move メモ.内容: 元 | 直した to 直した; result 保存した }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" }
              | 保存中 { describe "保存中"; show "保存中と表示される"; leave to 入力中 }
              | やめた { describe "やめた"; show "やめたと表示される" }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 | やめた {
        move 表示: 入力中 | やめた to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中 }
          when fail 切れた { move 表示: 保存中 to 入力中 }
          when fail 返事が無い { move 表示: 保存中 to 入力中 }
          when cancel { move 表示: 保存中 to やめた }
        }
      }
    }
    on やめる by 利用者 {
      when 表示 is 保存中 { cancel 保存を押す }
      when 表示 is 入力中 | やめた { never "保存中だけ" }
    }
    on ヘルプへ by 利用者 { go push ヘルプ }
    on 閉じる by 利用者 { go exit }
  }
  screen ヘルプ { show "ヘルプ"; on 戻る by 利用者 { go back } }
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 | やめた {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is cancel { scenario 保存を押してやめる { e2e } }
      case サーバー.保存する is 切れた | 返事が無い { scenario 失敗する }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.編集.やめる { scenario やめるボタンを押す { e2e } }
  from アプリ.ヘルプ.戻る {
    case 編集.表示 is 保存中 { scenario 保存中にヘルプを見て戻る { e2e } }
    scenario ヘルプから戻る
  }
}
`

// cancel の文を書いた操作を from にしたシナリオの期待結果に、止めた呼び出しの when cancel が見せるものを書く。
// 見えるものが無いという警告も出さない。前は、経路が止めるトリガーの本体だけを読み、期待結果が空だった。
func TestCancelFromExpect(t *testing.T) {
	m := buildSrc(t, cancelFromSrc)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "ends without showing") {
			t.Errorf("見えるものが無いと警告した: %s", d.Msg)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 3. 応答が届く前に、やめる | やめたと表示される | 変わらない |") {
		t.Errorf("やめたときの表示が、期待結果に無い:\n%s", doc)
	}
}
