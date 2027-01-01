package model

import (
	"strings"
	"testing"
)

// 送っている途中でやめても、サーバーは写真を保存する。やめたあとに、もう1度送る。
const cancelResendSrc = `actor 利用者
shape 網 { fail 届かない not applied; fail 不明 maybe applied }
shape 端末の中 { }
system サーバー as 網 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 保存済み { describe "写真を保存した" } }
  entry 送る command(写真: 写真) by アプリ idempotent {
    when 写真.状況 is 保存済み { result 保存済みだった }
    when 写真.状況 is 無い { move 写真.状況: 無い to 保存済み; result 保存した }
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
          when fail 届かない { move 表示: 送信中 to 失敗 }
          when fail 不明 { move 表示: 送信中 to 失敗 }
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
usecase 送る by 利用者 {
  from アプリ.画面.送る {
    case 表示 is 初め {
      case サーバー.送る is 保存した { scenario 保存する { e2e } }
      case サーバー.送る is 保存済みだった | 届かない | 不明 { untested "省く" }
      case サーバー.送る is cancel { scenario やめる { e2e } }
    }
    case 表示 is 中断 {
      case サーバー.送る is 保存した | 保存済みだった { scenario やめたあとに送る { e2e } }
      case サーバー.送る is 届かない | 不明 { untested "省く" }
      case サーバー.送る is cancel { untested "省く" }
    }
  }
}
usecase やめる by 利用者 { from アプリ.画面.やめる; scenario やめるを押す }
usecase 受ける { from サーバー.送る { case 写真.状況 is 無い { scenario 受ける }; case 写真.状況 is 保存済み { scenario 2回目 } } }
`

// E2Eテストで、導いた手順の中で待つのをやめた呼び出しも、呼び出し先は処理を最後まで行う。その結果ごとに、テストケースを分ける（2026-12-27）。
// 前は、やめた呼び出しの処理をサーバーのデータに重ねず、「写真が無い」から、やめて、もう1度送ると「保存した」を返す、という
// 実行できないテストケースを載せていた。
func TestCancelVariants(t *testing.T) {
	m := buildSrc(t, cancelResendSrc)
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		// やめた送信が写真を保存したので、もう1度送ると、保存済みだった（完了の表示）
		"| 3-1 | やめたあとに送る |  | 1. 起動する | 1. 画面「画面」へ遷移する<br>2. 送るボタン |  |\n" +
			"|  |  | 写真が無い | 2. 送る | 送信中の表示 | 写真を保存した |\n" +
			"|  |  |  | 3. 応答が届く前に、やめる | やめた |  |\n" +
			"|  |  |  | 4. 送る | 1. 送信中の表示<br>2. 保存した | 変わらない |",
		// 始める前から保存してあった
		"| 3-2 |  | 写真を保存した | 1. 起動する | 1. 画面「画面」へ遷移する<br>2. 送るボタン |  |\n" +
			"|  |  |  | 2. 送る | 送信中の表示 | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "| 3-3 |") {
		t.Errorf("やめた送信が保存したのに、もう1度送ると保存する、というテストケースがある:\n%s", doc)
	}
	var notes []string
	for _, d := range m.diags {
		notes = append(notes, d.Msg)
	}
	if !strings.Contains(strings.Join(notes, "\n"), `scenario "やめたあとに送る": the steps derived for it and its path disagree. on the path, the trigger reads entity "写真" state "状況" as "無い", but the steps leave it "保存済み"`) {
		t.Errorf("載せなかったテストケースの警告が無い:\n%s", strings.Join(notes, "\n"))
	}
	// トリガーが、手順の終わりで待っている呼び出しを止める（「やめるを押す」）。止めた呼び出しも、結果ごとに分ける
	if !strings.Contains(doc, "| 1-1 | やめるを押す |") || !strings.Contains(doc, "| 1-2 |  |") {
		t.Errorf("やめるを押すが、止めた送信の結果ごとに分かれていない:\n%s", doc)
	}
}

// 送っているあいだに別の画面へ移って、送った画面が隠れる。待つのはやめるが、サーバーは処理を最後まで行う。
// 移った先の画面も、表示した時点で、同じ呼び出しをする。手順3の行の結果は、手順3で始めた呼び出しのもの。
const hiddenCallSrc = `actor 人
shape 中 { }
system サーバー as 中 {
  entity 記録 { external "この題材の操作では作らない"; state 有無: 無い { describe "記録が無い" } | 有る { describe "記録がある" } }
  entry 届ける command by アプリ {
    given 記録: 記録 "記録"
    when 記録.有無 is 無い { move 記録.有無: 無い to 有る; result 届いた }
    when 記録.有無 is 有る { result 届いていた }
  }
}
system アプリ as 中 {
  on 起動する by 人 { describe "起動する"; go replace 送る画面 }
  screen 送る画面 {
    state 表示: 前 { show "送るボタン" } | 中 { show "送信中"; leave to 前 } | 済み { show "送った" }
    on 送る by 人 {
      describe "送る"
      when 表示 is 前 { move 表示: 前 to 中; call サーバー.届ける() { when result 届いた { move 表示: 中 to 済み } when result 届いていた { move 表示: 中 to 済み } } }
      when 表示 is 中 | 済み { ignore }
    }
    on 別へ by 人 { describe "別の画面へ"; when 表示 is 中 { go push 別の画面 } when 表示 is 前 | 済み { ignore } }
  }
  screen 別の画面 {
    state 表示: 初め { show "別の画面" } | 中 { show "確かめ中" } | 済み { show "確かめた" }
    do 確かめる while 表示 is 初め {
      move 表示: 初め to 中
      call サーバー.届ける() { when result 届いた { move 表示: 中 to 済み } when result 届いていた { move 表示: 中 to 済み } }
    }
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 { from アプリ.別の画面.戻る { scenario 戻る { e2e } } }
`

func TestHiddenCallProcessed(t *testing.T) {
	m := buildSrc(t, hiddenCallSrc)
	doc := renderDoc(m, "scenario-tests")
	// 隠れた画面の呼び出しは、サーバーで記録を作る。あとの呼び出しは「届いていた」
	if !strings.Contains(doc, "| 記録が無い | 2. 送る | 送信中 | 記録がある |") {
		t.Errorf("隠れて待つのをやめた呼び出しの処理が、手順の行に無い:\n%s", doc)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc = renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "手順3で始めたサーバーの「届ける」の呼び出しが") {
		t.Errorf("同じ呼び出しが2つ進んでいるのに、どちらの結果かを書いていない:\n%s", doc)
	}
}
