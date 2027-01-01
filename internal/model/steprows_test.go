package model

import (
	"strings"
	"testing"
)

// 導いた手順の中で、サーバーが写真を保存する。保存は、写真が無いときだけできる。ユースケースのトリガーは、会員の状態だけを読む。
const stepRowsSrc = `actor 人
shape 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない"; state 状態: 有効 { describe "有効な会員" } | 停止 { describe "止めた会員" } }
  entity 写真 { external "この題材の操作では作らない"; state 状況: 無い { describe "写真が無い" } | 保存済み { describe "写真を保存した" } }
  entry 送る command by アプリ {
    given 会員: 会員 "送る会員"
    given 写真: 写真 "送る写真"
    when 会員.状態 is 停止 { fail 止めてある }
    when 会員.状態 is 有効 {
      when 写真.状況 is 無い { move 写真.状況: 無い to 保存済み; result 保存した }
      when 写真.状況 is 保存済み { fail 保存済みだった }
    }
  }
  entry 見る query by アプリ {
    given 会員: 会員 "見る会員"
    when 会員.状態 is 有効 { result 見せた }
    when 会員.状態 is 停止 { fail 止めてある }
  }
}
system アプリ as 中 {
  on 起動する by 人 { describe "起動する"; go replace 送る画面 }
  screen 送る画面 {
    state 表示: 前 { show "送るボタン" } | 中 { show "送信中" } | だめ { show "送れない" }
    on 送るを押す by 人 {
      describe "送る"
      when 表示 is 前 { move 表示: 前 to 中; call サーバー.送る() { when result 保存した { go replace 見る画面 } when fail 止めてある { move 表示: 中 to だめ } when fail 保存済みだった { move 表示: 中 to だめ } } }
      when 表示 is 中 | だめ { ignore }
    }
  }
  screen 見る画面 {
    state 表示: 前 { show "見るボタン" } | 読み中 { show "読み込み中" } | 見た { show "写真" } | 無い { show "見られない" }
    on 見るを押す by 人 {
      describe "見る"
      when 表示 is 前 { move 表示: 前 to 読み中; call サーバー.見る() { when result 見せた { move 表示: 読み中 to 見た } when fail 止めてある { move 表示: 読み中 to 無い } } }
      when 表示 is 読み中 | 見た | 無い { ignore }
    }
  }
}
usecase 見る by 人 { from アプリ.見る画面.見るを押す { case 表示 is 前 { case サーバー.見る is 見せた { scenario 見られる { e2e } } case サーバー.見る is 止めてある { untested "手順で止められない" } } case 表示 is 読み中 | 見た | 無い { untested "省く" } } }
`

// E2Eテストで、導いた手順の行ごとに、その行の操作が呼んだテスト対象の処理が読むデータを事前条件に、変えたデータを事後条件に書く。
// 前は、手順の途中でサーバーのデータが変わっても、どの行にも出なかった（事後条件は、ユースケースのトリガーの行だけ）。
// 会員の状態は、トリガーも読むので、1行目に書く。手順の行には、同じ state を重ねて書かない。
func TestStepRowConditions(t *testing.T) {
	m := buildE2E(t, stepRowsSrc)
	doc := testsText(t, m)
	want := "| 1 | 見られる | 有効な会員 | 1. 起動する | 1. 画面「送る画面」へ遷移する<br>2. 送るボタン |  |\n" +
		"|  |  | 写真が無い | 2. 送る | 1. 送信中<br>2. 画面「見る画面」へ遷移する<br>3. 見るボタン | 写真を保存した |\n" +
		"|  |  |  | 3. 見る | 1. 読み込み中<br>2. 写真 | 変わらない |"
	if !strings.Contains(doc, want) {
		t.Errorf("手順の行ごとの事前条件と事後条件が違う:\n%s", doc)
	}
	// アプリのテストは変えない（事後条件は最後の行だけ）
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if doc := renderDoc(m, "scenario-tests"); strings.Contains(doc, "写真を保存した") {
		t.Errorf("アプリのテストに、手順の行の事後条件が出た:\n%s", doc)
	}
}
