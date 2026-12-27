package model

import (
	"strings"
	"testing"
)

// 送っている途中でやめても、サーバーは処理を最後まで行う。写真が大きすぎれば、保存しない。やめたあとに、もう1度送る。
const cancelDecisionSrc = `actor 利用者
shape 網 { }
shape 端末の中 { }
system サーバー as 網 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 保存済み { describe "写真を保存した" } }
  decision 大きさを確かめる() { describe "大きさを確かめる"; result 受け付けられる; fail 大きすぎる }
  entry 送る command(写真: 写真) by アプリ idempotent {
    when 写真.状況 is 保存済み { result 保存済みだった }
    when 写真.状況 is 無い {
      call 大きさを確かめる() { when result 受け付けられる { } when fail 大きすぎる { fail 大きすぎる } }
      move 写真.状況: 無い to 保存済み; result 保存した
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 画面 }
  screen 画面 {
    given 写真: サーバー.写真 "送る写真"
    state 表示: 初め { describe "送る前"; show "送るボタン" } | 送信中 { describe "送信中"; show "送信中の表示" } | 完了 { describe "完了"; show "保存した" } | 失敗 { describe "失敗"; show "送れない" } | 中断 { describe "中断"; show "やめた" }
    on 送る by 利用者 {
      when 表示 is 初め | 中断 {
        move 表示: 初め | 中断 to 送信中
        call サーバー.送る(写真) {
          when result 保存した { move 表示: 送信中 to 完了 }
          when result 保存済みだった { move 表示: 送信中 to 完了 }
          when fail 大きすぎる { move 表示: 送信中 to 失敗 }
          when cancel { move 表示: 送信中 to 中断 }
        }
      }
      when 表示 is 送信中 | 完了 | 失敗 { never "ボタンが無い" }
    }
    on やめる by 利用者 {
      when 表示 is 送信中 { cancel 送る }
      when 表示 is 初め | 完了 | 中断 | 失敗 { never "ボタンが無い" }
    }
  }
}
values 受け付け {
  bound 上限: int of サーバー { describe "大きさの上限"; example 20 }
  item 大きさ: int 1.. by 利用者 { describe "写真の大きさ"; untested under "大きさが0の写真は無い"; example 5 }
  サーバー.大きさを確かめる is 受け付けられる when 大きさ <= 上限
  サーバー.大きさを確かめる is 大きすぎる when 大きさ > 上限
}
usecase 送る by 利用者 {
  from アプリ.画面.送る {
    case 表示 is 初め {
      case サーバー.送る is 保存した { scenario 保存する { e2e } }
      case サーバー.送る is 保存済みだった | 大きすぎる { untested "省く" }
      case サーバー.送る is cancel { scenario やめる }
    }
    case 表示 is 中断 {
      case サーバー.送る is 保存した | 保存済みだった { scenario やめたあとに送る { e2e } }
      case サーバー.送る is 大きすぎる { untested "省く" }
      case サーバー.送る is cancel { untested "省く" }
    }
  }
}
usecase やめる by 利用者 { from アプリ.画面.やめる; scenario やめるを押す }
usecase 受ける { from サーバー.送る { case 写真.状況 is 無い { case サーバー.大きさを確かめる is 受け付けられる { scenario 受ける } case サーバー.大きさを確かめる is 大きすぎる { scenario 大きすぎる } }; case 写真.状況 is 保存済み { scenario 2回目 } } }
`

// E2Eテストで、待つのをやめた呼び出しの処理が値で決まる結果（大きすぎる）で終わる組では、その結果になる値の条件を、
// 呼び出しをした行に書く（ユースケースのトリガーの前の、結果を受け取った呼び出しと同じ）。前は、どの組の行にも書かなかった。
// 値で決まる失敗が2つ以上あると、行の文が同じになり、1つのテストケースにまとまっていた。
func TestCancelDecisionRow(t *testing.T) {
	m := buildSrc(t, cancelDecisionSrc)
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		// やめた送信が保存した組
		"| 3-1 | やめたあとに送る |  | 1. 起動する | 1. 画面「画面」へ遷移する<br>2. 送るボタン |  |\n" +
			"|  |  | 写真が無い | 2. 送る。大きさは、上限以下 | 送信中の表示 | 写真を保存した |",
		// やめた送信が大きすぎて保存しなかった組
		"| 3-3 |  | 写真が無い | 1. 起動する | 1. 画面「画面」へ遷移する<br>2. 送るボタン |  |\n" +
			"|  |  |  | 2. 送る。大きさは、上限より大きい | 送信中の表示 | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	// テストデータも、やめた送信の結果に合う値（手順2の大きさが、上限より大きい）
	td := renderDoc(m, "test-data")
	if !strings.Contains(td, "| 3-3 | 3-3-a |  | 20 | 21 | 5 |") {
		t.Errorf("やめた送信が大きすぎた組の値が違う:\n%s", td)
	}
}
