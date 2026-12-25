package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 離れて戻る経路で、画面を離れるのが、応答を受け取った続きの中（go push を、受け取るブロックに書いた）のもの。
// 離れた操作は、呼び出しをしたトリガー（開く）。手順は、開いて、応答が届いて詳細の画面へ遷移し、戻る。
const leaveInContSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" }
    state 印: 無し { show "印は無し" } | 有り { show "印が有る" }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 { ignore }
      when 表示 is まだ | 済み {
        move 表示: まだ | 済み to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 表示: 読み込み中 | まだ to 済み; go push 詳細 }
          when fail 通信できない { move 表示: 読み込み中 | まだ to まだ }
        }
      }
    }
    on 飾る by 人 { describe "飾る"; when 印 is 無し { move 印: 無し to 有り } when 印 is 有り { ignore } }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.表示 is 済み by アプリ.一覧.開く { scenario 開いて戻る }
  }
}
`

// 画面が自分で始める処理（do）の、応答の続きの中で離れるもの。離れた操作は、その do。
const leaveInDoSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" } | 失敗 { show "失敗" }
    do 読み込む while 表示 is まだ {
      describe "読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み; go push 詳細 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.表示 is 済み by アプリ.一覧.読み込む { scenario 読んで戻る }
  }
}
`

func leaveContDoc(t *testing.T, src string) string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note || strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("指摘: %v", d)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	return renderDoc(m, "scenario-tests")
}

func TestReturnStepsLeaveInContinuation(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"by あり", leaveInContSrc},
		{"by 無し", strings.Replace(leaveInContSrc, " by アプリ.一覧.開く {", " {", 1)},
	} {
		doc := leaveContDoc(t, tc.src)
		for _, want := range []string{
			"| 2. 開く | 1. 読み込み中<br>2. 済み<br>3. 詳細の画面へ遷移する |  |",
			"| 3. 戻る | 1. 一覧の画面へ戻る<br>2. 済み | 変わらない |",
		} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s: %q がテスト仕様書に無い:\n%s", tc.name, want, doc)
			}
		}
		if strings.Contains(doc, "応答が届く前に") {
			t.Errorf("%s: 応答を待たずに離れる手順になった:\n%s", tc.name, doc)
		}
	}
}

func TestReturnStepsLeaveInDo(t *testing.T) {
	doc := leaveContDoc(t, leaveInDoSrc)
	if want := "| 1. アプリを起動する | 1. 一覧の画面へ遷移する<br>2. まだ<br>3. 読み込み中<br>4. 済み<br>5. 詳細の画面へ遷移する |  |\n|  |  |  | 2. 戻る | 1. 一覧の画面へ戻る<br>2. 済み | 変わらない |"; !strings.Contains(doc, want) {
		t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
	}
}

// アプリを閉じているときの操作（通知から起動する。go replace で画面を作る）を、使っている途中に起こすと、
// アプリを終了させて起動し直したものとして読む。重なりが無くなるので、下の入力の画面へは戻れない。
// 前は、重なりを残したまま、いちばん上の画面だけを替え、起動したあとに入力の画面へ戻る手順を導いていた。
const relaunchSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 記録 { }
  entry 保存する command() by アプリ {
    given r: 記録 "保存する記録"
    result 保存した
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 入力 }
  on 通知から起動する by 人 { describe "アプリを閉じているときに、通知を開いて起動する"; go replace 詳細 }
  on 通知を開く by 人 { describe "アプリを使っているときに、通知を開く"; go push 通知 }
  screen 入力 {
    describe "入力の画面"
    state 表示: 入力中 { show "入力欄" } | 送信中 { show "送信中"; leave to 入力中 }
    on 保存する by 人 {
      describe "保存する"
      when 表示 is 送信中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 送信中
        call サーバー.保存する() {
          when result 保存した { move 表示: 送信中 to 入力中 }
          when fail 通信できない { move 表示: 送信中 to 入力中 }
        }
      }
    }
  }
  screen 通知 { describe "通知の画面"; on 次へ by 人 { describe "次へ"; go push 中 } }
  screen 中 { describe "中の画面"; on 詳細へ by 人 { describe "詳細へ"; go push 詳細 } }
  screen 詳細 { describe "詳細の画面"; on 戻る by 人 { describe "戻る"; go back 入力 } }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 入力.表示 is 送信中 by アプリ.通知を開く { scenario 送信中に通知を開いて戻る }
  }
}
`

func TestReturnStepsRelaunchDropsStack(t *testing.T) {
	doc := leaveContDoc(t, relaunchSrc)
	for _, want := range []string{
		"| 3. 応答が届く前に、アプリを使っているときに、通知を開く | 通知の画面へ遷移する |  |",
		"| 4. 次へ | 中の画面へ遷移する |  |",
		"| 5. 詳細へ | 詳細の画面へ遷移する |  |",
		"| 6. 戻る | 1. 入力の画面へ戻る<br>2. 入力欄 | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "通知を開いて起動する") {
		t.Errorf("起動し直したあとに、前の重なりの画面へ戻った:\n%s", doc)
	}
}
