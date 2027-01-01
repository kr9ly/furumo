package model

import (
	"strings"
	"testing"
)

// 一覧の画面が、同じ種類の下書きを2件持ち、1件を詳細の画面の引数で渡す。
const screenRecordsSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  entity 下書き exit keep { external "この題材の操作では作らない"; state 状態: まだ { describe "下書きがまだ" } | 済み { describe "下書きを保存した" } }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 { given 下書き: 下書き "見ている下書き"; given 別: 下書き "別の下書き"
    show "一覧"
    on 開く by 利用者 { go push 詳細(別) }
    on 見る by 利用者 { when 下書き.状態 is まだ { show "まだ" } when 下書き.状態 is 済み { show "保存済み" } }
  }
  screen 詳細(d: 下書き) {
    show "詳細"
    on 保存する by 利用者 { when d.状態 is まだ { move d.状態: まだ to 済み; go back } when d.状態 is 済み { ignore } }
    on 戻る by 利用者 { go back }
  }
}
usecase 見る by 利用者 { from アプリ.一覧.見る { case 下書き.状態 is まだ { scenario まだを見る } case 下書き.状態 is 済み { scenario 保存済みを見る } } }
usecase 保存 by 利用者 { from アプリ.詳細.保存する { case d.状態 is まだ { scenario 保存する } case d.状態 is 済み { scenario もう保存してある } } }
`

// アプリの1つの画面が、同じ種類の entity を2件以上持つとき、check が警告する。アプリの同じ種類の entity は1件として読むので、
// テスト仕様書は2件を区別しない。
func TestScreenRecordsWarning(t *testing.T) {
	m := buildSrc(t, screenRecordsSrc)
	found := 0
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "records of entity") {
			found++
			if !strings.Contains(d.Msg, `screen "一覧" has 2 records of entity "下書き"`) {
				t.Errorf("警告の文: %v", d)
			}
		}
	}
	if found != 1 {
		t.Errorf("警告が %d。一覧の画面の1つのはず: %v", found, m.diags)
	}
}

// サーバーの entity を2件持つ画面と、引数で1件だけ受ける画面は、警告しない。
func TestScreenRecordsNoWarning(t *testing.T) {
	src := strings.Replace(screenRecordsSrc, `given 別: 下書き "別の下書き"`, `given 別2: 下書き2 "別の何か"`, 1)
	src = strings.Replace(src, `go push 詳細(別)`, `go push 詳細(下書き)`, 1)
	src = strings.Replace(src, "  on 起動する", "  entity 下書き2 exit keep { external \"この題材の操作では作らない\"; state 状態: まだ { describe \"まだ\" } | 済み { describe \"済み\" } }\n  on 起動する", 1)
	m := buildSrc(t, src)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "records of entity") {
			t.Errorf("警告した: %v", d)
		}
	}
}
