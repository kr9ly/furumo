package model

import (
	"strings"
	"testing"
)

// 写真を送る呼び出しを、やめるボタンで止める。サーバーは、検査を呼んでから保存する。
const cancelPrecondSrc = `actor 利用者
shape 中 { }
shape 端末の中 { }
system 検査 as 中 { operation 調べる command { result 通った; fail 止められた } }
system サーバー as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 検査中 { describe "写真を検査している" } | 済み { describe "写真を保存した" } }
  entry 送る command(写真: 写真) by アプリ {
    when 写真.状況 is 済み | 検査中 { result 受付済みだった }
    when 写真.状況 is 無い {
      move 写真.状況: 無い to 検査中
      call 検査.調べる() { when result 通った { }; when fail 止められた { move 写真.状況: 検査中 to 無い; fail 止められた } }
      move 写真.状況: 検査中 to 済み
      result 保存した
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 画面 }
  screen 画面 {
    given 写真: サーバー.写真 "送る写真"
    state 表示: 初め { describe "送る前"; show "送るボタン" } | 送信中 { describe "送信中"; show "送信中の表示" } | 完了 { describe "完了"; show "保存した" } | 中断 { describe "中断"; show "やめた" } | 失敗 { describe "失敗"; show "送れない" }
    on 送る by 利用者 {
      when 表示 is 初め | 中断 {
        move 表示: 初め | 中断 to 送信中
        call サーバー.送る(写真) {
          when result 保存した { move 表示: 送信中 to 完了 }
          when result 受付済みだった { move 表示: 送信中 to 完了 }
          when fail 止められた { move 表示: 送信中 to 失敗 }
          when cancel { move 表示: 送信中 to 中断 }
        }
      }
      when 表示 is 送信中 | 完了 | 失敗 { never "ボタンが無い" }
    }
    on やめる by 利用者 { when 表示 is 送信中 { cancel 送る }; when 表示 is 初め | 完了 | 中断 | 失敗 { never "ボタンが無い" } }
  }
}
usecase 送る by 利用者 {
  from アプリ.画面.送る {
    case 表示 is 初め { case サーバー.送る is 保存した | 受付済みだった { scenario 保存する { e2e { case 写真.状況 is 無い } } }; case サーバー.送る is 止められた { scenario 止められる { e2e { case 写真.状況 is 無い } } }; case サーバー.送る is cancel { scenario やめる { e2e { case 写真.状況 is 無い } } } }
    case 表示 is 中断 { case サーバー.送る is 保存した { scenario やめたあとに送る { e2e } }; case サーバー.送る is 受付済みだった | 止められた { untested "省く" }; case サーバー.送る is cancel { untested "省く" } }
  }
}
usecase やめる by 利用者 { from アプリ.画面.やめる; scenario やめるを押す { e2e } }
`

// 待つのをやめた呼び出しの、呼び出し先が返した結果（cancelled の return）を、シーケンス図の応答の矢印にしない。
// トリガーを受けたサーバーが呼んだ外部システムの結果は、キャンセルする操作の行ではなく、トリガーの行の事前条件に書く。
func TestCancelledReturnViews(t *testing.T) {
	m := buildSrc(t, cancelPrecondSrc)
	seq := renderDoc(m, "sequences")
	i := strings.Index(seq, "#### 1.1.3. やめる")
	if i < 0 {
		t.Fatalf("シーケンス図に、やめるの節が無い:\n%s", seq)
	}
	sec := seq[i:]
	sec = sec[:5+strings.Index(sec[5:], "####")]
	if !strings.Contains(sec, "5. サーバーで送る\n") || strings.Contains(sec, "サーバーで送る。結果") {
		t.Errorf("キャンセルする操作の前に、サーバーの応答がある:\n%s", sec)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "| 検査の「調べる」の呼び出しがエラー「止められた」を返す | 2. 送る | 送信中の表示 |  |"
	if !strings.Contains(doc, want) {
		t.Errorf("トリガーの行に、検査の結果の事前条件が無い:\n%s", doc)
	}
}
