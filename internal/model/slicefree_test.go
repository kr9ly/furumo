package model

import (
	"strings"
	"testing"
)

// スライスの外のstateを、どの値でもよいものとして読むトリガー（go push で離れるだけのもの）は、待っている呼び出しの続きでも、
// 同じ読み方をし、外のstateの食い違いを調べない。外のstateは、待つあいだに組み合わせから外れている。
// 前は、続きで外のstateを初期値として読み、トリガーが書いた値と合わないとエラーにした。設定のタブに、entityを変える操作を
// 足すと、タブとentityのスライスができ、一覧の選ぶ（go push で離れる）が、そのスライスで読まれていた。
const sliceFreeSrc = `
actor 利用者
shape 網 { fail 切れた }
shape 端末 { }
system サーバー as 網 { operation 読む query { result 読めた } }
system アプリ as 端末 {
  entity 値 exit keep { external "この題材の操作では作らない"; state 順: 新 { describe "新" } | 古 { describe "古" } }
  on 起動する by 利用者 { go replace ホーム }
  screen ホーム {
    state タブ: 左 { screen 一覧 }
              | 右 { screen 設定 }
    on 閉じる by 利用者 { go exit }
  }
  screen 一覧 {
    state 読み込み: まだ { show "まだ" }
                  | 読み込み中 { show "読み込み中"; leave to まだ }
                  | 済み { show "済み" }
                  | 失敗 { show "失敗" }
    state 開く: 無し { show "無し" }
              | 途中 { show "途中"; leave to 無し }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 切れた { move 読み込み: 読み込み中 to 失敗 }
      }
    }
    on やり直す by 利用者 {
      when 読み込み is 失敗 { move 読み込み: 失敗 to まだ }
      when 読み込み is まだ | 読み込み中 | 済み { never "無い" }
    }
    on 選ぶ by 利用者 {
      when 読み込み is まだ | 読み込み中 | 失敗 { never "無い" }
      when 読み込み is 済み {
        when 開く is 途中 { ignore }
        when 開く is 無し {
          move 開く: 無し to 途中
          call サーバー.読む() {
            when result 読めた { }
            when fail 切れた { move 開く: 途中 to 無し }
          }
          move 開く: 途中 to 無し
          go push 編集
        }
      }
    }
    on 右へ by 利用者 { go 設定 }
  }
  screen 設定 {
    given 値: 値 "設定"
    show "設定"
    on 変える by 利用者 {
      when 値.順 is 新 { move 値.順: 新 to 古 }
      when 値.順 is 古 { move 値.順: 古 to 新 }
    }
    on 左へ by 利用者 { go 一覧 }
  }
  screen 編集 {
    show "編集"
    on 戻る by 利用者 { go back }
  }
}
`

func TestSliceFreeContinuation(t *testing.T) {
	for _, d := range buildAll(t, sliceFreeSrc) {
		if !d.Note {
			t.Errorf("エラーにした: %s", d.Msg)
		}
	}
	// 一覧のスライスで、本当に割り込む操作があれば、いままでどおりエラーにする
	src := strings.Replace(sliceFreeSrc, "    on 右へ by 利用者 { go 設定 }", "    on 右へ by 利用者 { go 設定 }\n    on 解く by 利用者 { when 開く is 途中 { move 開く: 途中 to 無し } when 開く is 無し { ignore } }", 1)
	found := false
	for _, d := range buildAll(t, src) {
		found = found || strings.Contains(d.Msg, `"開く" may be "無し" at this point, which is not written as a source value`)
	}
	if !found {
		t.Error("割り込む操作があるのに、エラーにしなかった")
	}
}
