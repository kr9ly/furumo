package model

import (
	"strings"
	"testing"
)

// setupで指したシナリオが、応答を待っているあいだの操作で終わる。E2Eテストの手順は、その続き（応答が届いて、詳細の画面へ
// 遷移する）から進む。前は、応答待ちの続きを、作った stepper でない stepper で読んで、続きの状態を受け取れず、
// アプリの起動からやり直していた。
// 続きで見えるもの（済み、詳細の画面への遷移）は、setupの行の期待結果に書く。
const setupWaitSrc = `
actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  entity 端末 exit keep { external "この題材の操作では作らない"; state 印: 無し { describe "印が無い" } | 有り { describe "印が有る" } }
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    given 自分: 端末 "この端末"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中" } | 済み { show "済み" }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 { ignore }
      when 表示 is まだ | 済み {
        move 表示: まだ | 済み to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 表示: 読み込み中 to 済み; go push 詳細 }
          when fail 通信できない { move 表示: 読み込み中 to まだ }
        }
      }
    }
    on 飾る by 人 { describe "飾る"; when 表示 is 読み込み中 { move 自分.印: 無し | 有り to 有り } when 表示 is まだ | 済み { move 自分.印: 無し | 有り to 有り } }
  }
  screen 詳細 {
    describe "詳細の画面"
    given 自分: 端末 "この端末"
    on 確かめる by 人 { describe "確かめる"; when 自分.印 is 有り { show "印が有ると表示" } when 自分.印 is 無し { show "印が無いと表示" } }
  }
}
usecase 飾る by 人 {
  from アプリ.一覧.飾る {
    case 表示 is 読み込み中 { scenario 読み込み中に飾る { e2e } }
    case 表示 is まだ | 済み { untested "ほかで見る" }
  }
}
usecase 確かめる by 人 {
  from アプリ.詳細.確かめる {
    case 自分.印 is 有り { scenario 飾ったあとに確かめる { e2e { setup 飾る.読み込み中に飾る } } }
    case 自分.印 is 無し { untested "ほかで見る" }
  }
}
`

func TestSetupEndingWhileWaitingContinues(t *testing.T) {
	m := buildSrc(t, setupWaitSrc)
	doc := renderDoc(m, "scenario-tests")
	at := strings.Index(doc, "| 飾ったあとに確かめる |")
	if at < 0 {
		t.Fatalf("テストケースが無い:\n%s", doc)
	}
	rest := doc[at:]
	if end := strings.Index(rest, "\n\n"); end >= 0 {
		rest = rest[:end]
	}
	if !strings.Contains(rest, "| 2. 確かめる |") || strings.Contains(rest, "アプリを起動する") {
		t.Errorf("setupのシナリオの続きから進んでいない:\n%s", rest)
	}
	if want := "| 1. 「読み込み中に飾る」を行う | 1. 済み<br>2. 詳細の画面へ遷移する |  |"; !strings.Contains(rest, want) {
		t.Errorf("setupの行の期待結果に、応答の続きが無い。%q が欲しい:\n%s", want, rest)
	}
}
