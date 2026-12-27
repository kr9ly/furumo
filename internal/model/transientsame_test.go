package model

import (
	"strings"
	"testing"
)

// 更新の結果で、親の値 読み込み済み を同じ値に移し、中の 更新状態 を 更新なし に決める。更新中 は transient。
const transientSameParentSrc = `actor 利用者
shape 中 { }
system サーバー as 中 { entry 更新する command by アプリ { result 更新完了 } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み済み { describe "読み込んだ"
          state 更新状態: 更新なし { describe "更新していない"; show "一覧が表示される" } | 更新中 { transient; describe "更新している"; show "更新中と表示される" } }
    do 読み込む while 読み込み状態 is 読み込み前 { move 読み込み状態: 読み込み前 to 読み込み済み }
    on 更新する by 利用者 {
      when 読み込み状態 is 読み込み済み {
        when 更新状態 is 更新なし {
          move 更新状態: 更新なし to 更新中
          call サーバー.更新する() { when result 更新完了 { move 読み込み状態: 読み込み済み to 読み込み済み { 更新状態 = 更新なし } } }
        }
        when 更新状態 is 更新中 { ignore }
      }
      when 読み込み状態 is 読み込み前 { ignore }
    }
  }
}
usecase 更新 by 利用者 { from アプリ.主.更新する { scenario 更新する } }
`

// 親の値を同じ値に移して中のstateの値を決める move は、中のstateの前の値から出る遷移に数える。
// 前は数えず、transient を書いた 更新中 に出る遷移が無いとエラーにしていた。
func TestTransientLeftBySameParentMove(t *testing.T) {
	m := buildSrc(t, transientSameParentSrc)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, `"更新状態" has no outgoing transition from "更新中"`) {
			t.Errorf("出る遷移が無いと報告した: %s", d.Msg)
		}
	}
}
