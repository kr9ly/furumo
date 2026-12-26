package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 手順の探索も、cancel の文で待っている呼び出しを止め、when cancel を読む。前は読まなかったので、
// キャンセルでしかならない値（止めた）を事前条件に求めるシナリオの手順を、導けなかった。
const cancelStepsSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 読む query { result 読めた }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { describe "読み込み前"; show "読み込み中" }
              | 読み込み中 { describe "読み込み中"; show "読み込み中" }
              | 済み { describe "読めた"; show "一覧" }
              | 止めた { describe "止めた"; show "止めた" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to まだ }
        when cancel { move 表示: 読み込み中 to 止めた }
      }
    }
    on 止める by 利用者 {
      describe "止めるボタンを押す"
      when 表示 is 読み込み中 { cancel 読み込む }
      when 表示 is まだ | 済み | 止めた { ignore }
    }
    on 選ぶ by 利用者 {
      describe "選ぶ"
      when 表示 is 済み | 止めた { show "選んだ" }
      when 表示 is まだ | 読み込み中 { ignore }
    }
  }
}
usecase 選ぶ by 利用者 {
  from アプリ.一覧.選ぶ
  case 表示 is 済み { scenario 選ぶ }
  case 表示 is 止めた { scenario 止めてから選ぶ }
  case 表示 is まだ | 読み込み中 { scenario 何もしない }
}
`

func TestStepsReadCancel(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", cancelStepsSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := "利用者がアプリを起動する / 応答が届く前に、利用者が止めるボタンを押す / 利用者が選ぶ"
	for _, sq := range m.seqs {
		if sq.scen.Name != "止めてから選ぶ" {
			continue
		}
		lines, ok := m.stepsOf(sq)
		if got := stepsText(lines); !ok || got != want {
			t.Fatalf("手順=%q（導けた=%v）、want %q", got, ok, want)
		}
		return
	}
	t.Fatal("scenarioが無い")
}
