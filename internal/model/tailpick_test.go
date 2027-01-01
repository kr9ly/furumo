package model

import (
	"strings"
	"testing"
)

// 主の画面は、表示するたびにサーバーから申込を読み込む（ほかの画面から戻ったときも）。申し込めるときは、外部システムの数え方で
// 2つの結果に分かれる。申込画面と確認画面は、操作のあとに主の画面へ戻る。
const tailPickSrc = `actor 利用者
shape 中 { }
system 外 as 中 { operation 数える query { result 多い; result 少ない } }
system サーバー as 中 {
  entity 申込 { external "この題材の操作では作らない"; state 状況: 未 { describe "申し込んでいない" } | 済 { describe "申し込んである" } | 停止 { describe "止めてある" } }
  entry 読む query by アプリ { given 申込: 申込 "申込"
    when 申込.状況 is 未 { call 外.数える() { when result 多い { result 空きが多かった } when result 少ない { result 空きが少なかった } } }
    when 申込.状況 is 済 { result 済だった } when 申込.状況 is 停止 { result 停止だった } }
  entry 申し込む command by アプリ { given 申込: 申込 "申込"
    when 申込.状況 is 未 { move 申込.状況: 未 to 済; result 申し込んだ } when 申込.状況 is 済 | 停止 { fail できない } }
  entry 確かめる query by アプリ { given 申込: 申込 "申込"
    when 申込.状況 is 済 | 停止 { result 確かめた } when 申込.状況 is 未 { fail まだ } }
  entry 止める command by 管理者 { given 申込: 申込 "申込"
    when 申込.状況 is 未 | 済 { move 申込.状況: 未 | 済 to 停止; result 止めた } when 申込.状況 is 停止 { result 止めた } }
}
system 管理者 as 中 { }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 表示: まだ { describe "読み込んでいない"; show "読み込み中と表示される" }
      | 読み込み中 { transient; leave to まだ; describe "読み込んでいる"; show "読み込み中と表示される" }
      | 多 { leave to まだ; describe "空きが多い"; show "申し込めると、空きが多いことが表示される" }
      | 少 { leave to まだ; describe "空きが少ない"; show "申し込めると、空きが少ないことが表示される" }
      | 済 { leave to まだ; describe "申し込んである"; show "申し込んであると表示される" }
      | 停止 { leave to まだ; describe "止めてある"; show "止めてあると表示される" }
    do 最初に読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() { when result 空きが多かった { move 表示: 読み込み中 to 多 } when result 空きが少なかった { move 表示: 読み込み中 to 少 }
        when result 済だった { move 表示: 読み込み中 to 済 } when result 停止だった { move 表示: 読み込み中 to 停止 } }
    }
    on 開く by 利用者 { when 表示 is 多 | 少 { go push 申込画面 } when 表示 is まだ | 読み込み中 | 済 | 停止 { ignore } }
    on 見る by 利用者 { when 表示 is 済 | 停止 { go push 確認画面 } when 表示 is まだ | 読み込み中 | 多 | 少 { ignore } }
  }
  screen 確認画面 {
    state 送信: 前 { describe "確かめる前"; show "確かめるボタンが表示される" } | 中 { leave to 前; describe "確かめている"; show "確かめていると表示される" }
    on 確かめる by 利用者 { when 送信 is 前 { move 送信: 前 to 中
      call サーバー.確かめる() { when result 確かめた { show "確かめたと表示される"; go back } when fail まだ { show "まだと表示される"; go back } } }
      when 送信 is 中 { ignore } }
  }
  screen 申込画面 {
    state 送信: 前 { describe "送る前"; show "申し込むボタンが表示される" } | 中 { leave to 前; describe "送っている"; show "送っていると表示される" }
    on 申し込む by 利用者 { when 送信 is 前 { move 送信: 前 to 中
      call サーバー.申し込む() { when result 申し込んだ { show "申し込んだと表示される"; go back } when fail できない { show "申し込めないと表示される"; go back } } }
      when 送信 is 中 { ignore } }
    on 戻る by 利用者 { when 送信 is 前 { go back } when 送信 is 中 { ignore } }
  }
}
usecase 申し込む by 利用者 { from アプリ.申込画面.申し込む {
  case 送信 is 前 { case サーバー.申し込む is 申し込んだ { scenario 申し込む { e2e } } case サーバー.申し込む is できない { scenario 申し込めない } }
  case 送信 is 中 { untested "押せない" } } }
usecase 戻る by 利用者 { from アプリ.申込画面.戻る { case 送信 is 前 { scenario 申し込まずに戻る { e2e } } case 送信 is 中 { untested "押せない" } } }
usecase 確かめる by 利用者 { from アプリ.確認画面.確かめる {
  case 送信 is 前 { case サーバー.確かめる is 確かめた { scenario 確かめる { e2e } } case サーバー.確かめる is まだ { scenario まだだった } }
  case 送信 is 中 { untested "押せない" } } }
`

// 戻った画面の読み込みの結果を、テストケースのデータに合うものに選び、事前条件に書いて、読み込んだあとの表示まで期待結果に書く。
// 前は、読み込みの結果が2つ以上あると、期待結果が「読み込み中と表示される」で終わっていた。
func TestTailPickApp(t *testing.T) {
	m := buildSrc(t, tailPickSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		// 申し込んだ: トリガーの呼び出しが書いた値（済）で決まる
		"|  |  | サーバーの「読む」の呼び出しが「済だった」を返す | 3. 申し込む | 1. 送っていると表示される<br>2. 申し込んだと表示される<br>3. 画面「主」へ戻る<br>4. 読み込み中と表示される<br>5. 申し込んであると表示される |",
		// できない: 手順で読んだ値（未）とは合わないので、手順の読み込みを外して、できないを返す値（済、停止）に合う最初の結果
		"|  |  | - サーバーの「申し込む」の呼び出しがエラー「できない」を返す<br>- サーバーの「読む」の呼び出しが「済だった」を返す | 3. 申し込む | 1. 送っていると表示される<br>2. 申し込めないと表示される<br>3. 画面「主」へ戻る<br>4. 読み込み中と表示される<br>5. 申し込んであると表示される |",
		// 戻るだけ: データを変えないので、合う結果が2つ（外部システムで分かれる）。手順で読んだときと同じ結果
		"|  |  | サーバーの「読む」の呼び出しが「空きが多かった」を返す | 3. 戻る | 1. 画面「主」へ戻る<br>2. 読み込み中と表示される<br>3. 申し込めると、空きが多いことが表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// E2Eテストでは、読み込みの結果を、テストケースのデータで選ぶ。中で呼んだ外部システムの結果は、その行の事前条件に書く。
// 選んだ結果の経路が始める前の値を絞るなら、事前条件のデータを絞る（確かめるは、済か停止で起きるが、戻ったあとに
// 「申し込んである」と表示するので、済だけにする）。
func TestTailPickE2E(t *testing.T) {
	m := buildSrc(t, tailPickSrc)
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"|  |  | 外の「数える」の呼び出しが「多い」を返す | 3. 戻る | 1. 画面「主」へ戻る<br>2. 読み込み中と表示される<br>3. 申し込めると、空きが多いことが表示される |",
		"| 1 | 確かめる | 申し込んである | 1. 起動する |",
		"| 3. 確かめる | 1. 確かめていると表示される<br>2. 確かめたと表示される<br>3. 画面「主」へ戻る<br>4. 読み込み中と表示される<br>5. 申し込んであると表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}
