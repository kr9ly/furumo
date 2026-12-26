package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// move … to 値 { 中 = 値 } で決めた中のstateの値を、手順の探索も、フロー解析と同じに読む。
// 決めた値への手順は導け、決めなかった値（初期値）への手順は導けない。
func TestStepsReadMoveInits(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: 入力 { describe "入力中"; show "入力欄" }
              | 失敗 { describe "失敗"; show "失敗"
                  state 理由: 不明 { describe "理由が分からない"; show "不明" } | 通信 { describe "通信の失敗"; show "通信" }
                }
    on 送る by 利用者 {
      describe "送る"
      when 表示 is 入力 { move 表示: 入力 to 失敗 { 理由 = 通信 } }
      when 表示 is 失敗 { ignore }
    }
    on 選ぶ by 利用者 {
      describe "選ぶ"
      when 表示 is 入力 { ignore }
      when 表示 is 失敗 {
        when 理由 is 通信 { show "通信をやり直す" }
        when 理由 is 不明 { show "最初から" }
      }
    }
  }
}
usecase 選ぶ by 利用者 {
  from アプリ.一覧.選ぶ
  case 表示 is 失敗 {
    case 理由 is 通信 { scenario 通信の失敗で選ぶ }
    case 理由 is 不明 { scenario 不明の失敗で選ぶ }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := map[string]string{"通信の失敗で選ぶ": "利用者がアプリを起動する / 利用者が送る / 利用者が選ぶ"}
	seen := map[string]bool{}
	for _, sq := range m.seqs {
		name := sq.scen.Name
		seen[name] = true
		lines, ok := m.stepsOf(sq)
		if w, has := want[name]; has {
			if got := stepsText(lines); !ok || got != w {
				t.Errorf("%s: 手順=%q（導けた=%v）、want %q", name, got, ok, w)
			}
		} else if ok {
			t.Errorf("%s: 送るは理由を通信にするので、導けないはず。手順=%q", name, stepsText(lines))
		}
	}
	if !seen["通信の失敗で選ぶ"] || !seen["不明の失敗で選ぶ"] {
		t.Fatalf("scenarioが無い: %v", seen)
	}
}
