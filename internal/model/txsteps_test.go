package model

import (
	"strings"
	"testing"
)

// tx の中で下書きを「送信待ち」にしてから送る。やめると、中の遷移は起きなかったものとして、下書きは「無い」に戻る。
// 送れなかったときは、下書きが「送信待ち」のまま残るので、止めた表示から送り直せるのは、やめたときだけ。
const txStepsCancelSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  operation 送る command { result 送れた }
}
system アプリ as 端末の中 {
  entity 下書き exit keep { external "この題材の操作では作らない"; state 状況: 無い { describe "下書きが無い" } | 送信待ち { describe "下書きを送信待ちにした" } }
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    given 下書き: 下書き "下書き"
    state 表示: まだ { describe "まだ"; show "送るボタン" } | 送信中 { describe "送っている"; show "送っている" } | 止めた { describe "止めた"; show "止めた" } | 済み { describe "送った"; show "送った" }
    on 送るを押す by 人 {
      describe "送る"
      when 表示 is まだ | 止めた and 下書き.状況 is 無い {
        tx {
          move 下書き.状況: 無い to 送信待ち
          move 表示: まだ | 止めた to 送信中
          call サーバー.送る() {
            when result 送れた { move 表示: 送信中 to 済み; move 下書き.状況: 送信待ち to 無い }
            when fail 通信できない { move 表示: 送信中 to 止めた }
            when cancel { move 表示: まだ | 止めた to 止めた }
          }
        }
      }
      when 表示 is まだ | 止めた and 下書き.状況 is 送信待ち { ignore }
      when 表示 is 送信中 | 済み { ignore }
    }
    on やめる by 人 {
      describe "やめる"
      when 表示 is 送信中 { cancel 送るを押す }
      when 表示 is まだ | 止めた | 済み { ignore }
    }
  }
}
usecase 送る by 人 {
  from アプリ.画面.送るを押す {
    case 表示 is まだ { case サーバー.送る is 送れた { scenario 送れる { e2e } } case サーバー.送る is 通信できない { scenario 送れない } case サーバー.送る is cancel { scenario やめる } }
    case 表示 is 止めた { case サーバー.送る is 送れた { scenario やめたあとに送る { e2e } } case サーバー.送る is 通信できない { untested "省く" } case サーバー.送る is cancel { untested "省く" } }
  }
}
`

// 手順の探索も、tx の中の呼び出しを待つのをやめたときに、中の遷移を戻す（状態のグラフ、シナリオの経路と同じ）。
// 前は戻さなかったので、やめたあとも下書きが「送信待ち」で、送り直すシナリオの手順を導けなかった。
func TestTxStepsCancelUndo(t *testing.T) {
	got := diagLines(t, txStepsCancelSrc)
	if strings.Contains(got, "could not be derived") {
		t.Errorf("やめたあとに送るシナリオの手順を導けない:\n%s", got)
	}
	m := buildSrc(t, txStepsCancelSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "|  |  |  | 3. 応答が届く前に、やめる | 止めた |  |\n|  |  |  | 4. 送る | 1. 送っている<br>2. 送った |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// system の直下の process の tx の中で、下書きを「送信待ち」にしてから送り、送れなければ fail する。fail すると、中の遷移は
// 起きなかったものとして、下書きは「無い」に戻る。
const txStepsFailSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  operation 送る command { result 送れた }
}
system アプリ as 端末の中 {
  entity 下書き exit keep { state 状況: 無い { describe "下書きが無い" } | 送信待ち { describe "下書きを送信待ちにした" } }
  process 保存する() {
    given d: 下書き "保存する下書き"
    tx {
      move d.状況: 無い to 送信待ち
      call サーバー.送る() {
        when result 送れた { move d.状況: 送信待ち to 無い; result 保存した }
        when fail 通信できない { fail 送れない }
      }
    }
  }
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    given 下書き: 下書き "下書き"
    state 表示: まだ { describe "まだ"; show "送るボタン" } | 送信中 { describe "送っている"; show "送っている" } | 失敗 { describe "送れなかった"; show "送れなかった" } | 済み { describe "送った"; show "送った" }
    on 送るを押す by 人 {
      describe "送る"
      when 表示 is まだ | 失敗 and 下書き.状況 is 無い {
        move 表示: まだ | 失敗 to 送信中
        call 保存する() {
          when result 保存した { move 表示: 送信中 to 済み }
          when fail 送れない { move 表示: 送信中 to 失敗 }
        }
      }
      when 表示 is まだ | 失敗 and 下書き.状況 is 送信待ち { ignore }
      when 表示 is 送信中 | 済み { ignore }
    }
  }
}
usecase 送る by 人 {
  from アプリ.画面.送るを押す {
    case 表示 is まだ { case サーバー.送る is 送れた { scenario 送れる } case サーバー.送る is 通信できない { scenario 送れない } }
    case 表示 is 失敗 { case サーバー.送る is 送れた { scenario 送れなかったあとに送る } case サーバー.送る is 通信できない { untested "省く" } }
  }
}
`

// 手順の探索も、tx の中の fail で、中の遷移を戻す。前は戻さなかったので、送れなかったあとの手順が下書きを「送信待ち」のまま残し、
// 経路（下書きは「無い」）と食い違う警告が出た。
func TestTxStepsFailUndo(t *testing.T) {
	got := diagLines(t, txStepsFailSrc)
	if strings.Contains(got, "disagree") {
		t.Errorf("手順が、tx の中の fail で遷移を戻していない:\n%s", got)
	}
}
