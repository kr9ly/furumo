package model

import (
	"strings"
	"testing"
)

// 確定している途中に通知を開いて、確認の画面が隠れる。待つのをやめても、サーバーは注文を確定するので、通知で開いた詳細の画面の
// 読み込みは「支払い済みだった」を返す。範囲を渡さない手順（結果を選べるものとして扱ったもの）は、先に書いた「未払いだった」を
// 選んでいるので、そのままは使えない。
const e2eGuideSrc = `actor 利用者
shape 網 { fail 届かない not applied }
shape 端末の中 { }
system サーバー as 網 {
  entity 注文 { state 状況: 未払い { describe "支払っていない注文" } | 支払い済み { describe "支払った注文" } }
  entry 確定する command(注文: 注文) by アプリ {
    when 注文.状況 is 未払い { move 注文.状況: 未払い to 支払い済み; result 確定した }
    when 注文.状況 is 支払い済み { fail 届かない }
  }
  entry 読む query(注文: 注文) by アプリ {
    when 注文.状況 is 未払い { result 未払いだった }
    when 注文.状況 is 支払い済み { result 支払い済みだった }
  }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 確認 }
  on 通知を開く by 利用者 { go push 詳細 }
  screen 確認 {
    given 注文: サーバー.注文 "確定する注文"
    state 表示: 確認中 { describe "確認している"; show "確定するボタン" } | 確定中 { transient; leave to 確認中; describe "確定している途中"; show "確定中の表示" } | 完了 { describe "確定した"; show "確定した" }
    on 確定する by 利用者 {
      when 表示 is 確認中 {
        move 表示: 確認中 to 確定中
        call サーバー.確定する(注文) {
          when result 確定した { move 表示: 確定中 to 完了 }
          when fail 届かない { move 表示: 確定中 to 確認中 }
        }
      }
      when 表示 is 確定中 | 完了 { never "ボタンが無い" }
    }
  }
  screen 詳細 {
    given 注文: サーバー.注文 "通知の注文"
    state 表示: まだ { describe "読み込む前"; show "空の画面" } | 読み込み中 { leave to まだ; describe "読み込み中"; show "読み込み中の表示" } | 未払い { leave to まだ; describe "未払いを表示"; show "未払い" } | 支払い済み { leave to まだ; describe "支払い済みを表示"; show "支払い済み" } | 失敗 { leave to まだ; describe "読めない"; show "読めない" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む(注文) {
        when result 未払いだった { move 表示: 読み込み中 to 未払い }
        when result 支払い済みだった { move 表示: 読み込み中 to 支払い済み }
        when fail 届かない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 戻る by 利用者 { go back }
  }
}
usecase 確定する by 利用者 {
  from アプリ.確認.確定する {
    case サーバー.確定する is 確定した { scenario 確定する }
    case サーバー.確定する is 届かない { scenario 届かない }
  }
}
usecase 離れて戻る by 利用者 {
  from アプリ.詳細.戻る {
    case 確認.表示 is 確定中 { scenario 確定している途中に通知を開いて戻る { e2e } }
  }
}
usecase 通知 by 利用者 { from アプリ.通知を開く { scenario 通知を開く } }
usecase 起動 by 利用者 { from アプリ.起動する { scenario 起動する } }
usecase 確定を受ける { from サーバー.確定する { case 注文.状況 is 未払い { scenario 受ける }; case 注文.状況 is 支払い済み { scenario 2回目 } } }
usecase 読むを受ける { from サーバー.読む { case 注文.状況 is 未払い { scenario 未払い }; case 注文.状況 is 支払い済み { scenario 支払い済み } } }
`

// E2Eテストの手順を、範囲を渡さない手順のアクターの操作に沿って、データを当てて探す（reuseGuided）。起動から探し直したときと
// 同じ手順になることは、検証のモード（VerifyE2EGuide）が確かめる。ここでは、その道を通って、読み込みの結果が、確定したあとの
// データのものになることを見る。
func TestE2EGuidedSteps(t *testing.T) {
	before := E2EGuideChecks()
	m := buildSrc(t, e2eGuideSrc)
	doc := renderDoc(m, "scenario-tests")
	want := "| 1-1 | 確定している途中に通知を開いて戻る |  | 1. 起動する | 1. 画面「確認」へ遷移する<br>2. 確定するボタン |  |\n" +
		"|  |  | 支払っていない注文 | 2. 確定する | 確定中の表示 | 支払った注文 |\n" +
		"|  |  |  | 3. 応答が届く前に、通知を開く | 1. 画面「詳細」へ遷移する<br>2. 空の画面<br>3. 読み込み中の表示<br>4. 支払い済み |  |\n"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	if n := E2EGuideChecks() - before; n == 0 {
		t.Errorf("アクターの操作に沿って探した手順を、起動から探し直して比べていない")
	}
}
