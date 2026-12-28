package model

import (
	"strings"
	"testing"
)

// 待っているあいだの値は、結果を受け取るブロックの move の遷移元のうち、トリガーが呼び出しまでに入れた値と、
// do の while に書いた値（2026-12-28）。
func waitValueMsgs(t *testing.T, src string) string {
	t.Helper()
	var msgs []string
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	return strings.Join(msgs, "\n")
}

const waitValueHead = `actor 利用者
shape 端末の中 { }
shape ネットワーク越し { fail 通信エラー }
system サーバー as ネットワーク越し {
  operation 次のページを取得する query { result 次ページあり; result 次ページなし }
  operation 送る command { result 済み }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }
  on 通知を開く by 利用者 { go push 通知 }
  screen 通知 {
    show "通知が表示される"
    on 戻るボタンを押す by 利用者 { go back }
  }
`

// 結果を受け取るブロックが、待つためではない兄弟の値（次ページあり）を変える。次ページあり には leave to を求めない。
func TestWaitValueSiblingNotWaiting(t *testing.T) {
	all := waitValueMsgs(t, waitValueHead+`
  screen 一覧 {
    state 次ページ: 次ページあり { show "一覧が表示される" } | 次ページなし { show "一覧が最後まで表示される" }
    state 追加読み込み状態: 追加なし { show "読み込んでいない" }
      | 追加読み込み中 { show "続きを読み込んでいると表示される"; transient; leave to 追加なし }
    on 下までスクロールする by 利用者 {
      when 次ページ is 次ページなし { ignore }
      when 次ページ is 次ページあり {
        when 追加読み込み状態 is 追加読み込み中 { ignore }
        when 追加読み込み状態 is 追加なし {
          move 追加読み込み状態: 追加なし to 追加読み込み中
          call サーバー.次のページを取得する() {
            when result 次ページあり { move 追加読み込み状態: 追加読み込み中 to 追加なし }
            when result 次ページなし { move 次ページ: 次ページあり to 次ページなし; move 追加読み込み状態: 追加読み込み中 to 追加なし }
            when fail 通信エラー { move 追加読み込み状態: 追加読み込み中 to 追加なし }
          }
        }
      }
    }
  }
}
`)
	if strings.Contains(all, `may be "次ページあり"`) {
		t.Errorf("待つためではない値に leave to を求めた:\n%s", all)
	}
	// 入れて待つ値（追加読み込み中）を、leave to を外して書くと、いままでどおり求める
	all = waitValueMsgs(t, strings.Replace(waitValueHead+`
  screen 一覧 {
    state 次ページ: 次ページあり { show "一覧が表示される" } | 次ページなし { show "一覧が最後まで表示される" }
    state 追加読み込み状態: 追加なし { show "読み込んでいない" }
      | 追加読み込み中 { show "続きを読み込んでいると表示される"; transient; leave to 追加なし }
    on 下までスクロールする by 利用者 {
      when 次ページ is 次ページなし { ignore }
      when 次ページ is 次ページあり {
        when 追加読み込み状態 is 追加読み込み中 { ignore }
        when 追加読み込み状態 is 追加なし {
          move 追加読み込み状態: 追加なし to 追加読み込み中
          call サーバー.次のページを取得する() {
            when result 次ページあり { move 追加読み込み状態: 追加読み込み中 to 追加なし }
            when result 次ページなし { move 次ページ: 次ページあり to 次ページなし; move 追加読み込み状態: 追加読み込み中 to 追加なし }
            when fail 通信エラー { move 追加読み込み状態: 追加読み込み中 to 追加なし }
          }
        }
      }
    }
  }
}
`, "; leave to 追加なし", "", 1))
	if !strings.Contains(all, `"追加読み込み状態" may be "追加読み込み中"`) {
		t.Errorf("入れて待つ値に leave to を求めない:\n%s", all)
	}
}

// do の while で待つ値は、ほかのトリガーが入れた値でも、待っているあいだの値。
func TestWaitValueDoWhile(t *testing.T) {
	all := waitValueMsgs(t, waitValueHead+`
  screen 一覧 {
    state 状態: 入力中 { show "入力欄が表示される" } | 送信中 { show "送っていると表示される" } | 完了 { show "送ったと表示される" }
    on 確定する by 利用者 {
      when 状態 is 入力中 { move 状態: 入力中 to 送信中 }
      when 状態 is 送信中 | 完了 { ignore }
    }
    do 送る while 状態 is 送信中 {
      call サーバー.送る() {
        when result 済み { move 状態: 送信中 to 完了 }
        when fail 通信エラー { move 状態: 送信中 to 入力中 }
      }
    }
  }
}
`)
	if !strings.Contains(all, `"状態" may be "送信中"`) {
		t.Errorf("while で待つ値に leave to を求めない:\n%s", all)
	}
}

// 検査しない形: ほかのトリガーが move で入れた値を、while も move も無しに呼び出しを始めるトリガーが待つ。
// その値は待っているあいだの値に数えず、leave to の書き落としを報告しない（docs/checks.md）。
func TestWaitValueEnteredElsewhereNotReported(t *testing.T) {
	all := waitValueMsgs(t, waitValueHead+`
  screen 一覧 {
    state 状態: 入力中 { show "入力欄が表示される" } | 送信中 { show "送っていると表示される" } | 完了 { show "送ったと表示される" }
    on 確定する by 利用者 {
      when 状態 is 入力中 { move 状態: 入力中 to 送信中 }
      when 状態 is 送信中 | 完了 { ignore }
    }
    on 送るボタンを押す by 利用者 {
      when 状態 is 送信中 {
        call サーバー.送る() {
          when result 済み { move 状態: 送信中 to 完了 }
          when fail 通信エラー { move 状態: 送信中 to 入力中 }
        }
      }
      when 状態 is 入力中 | 完了 { ignore }
    }
  }
}
`)
	if strings.Contains(all, `may be "送信中"`) {
		t.Errorf("検査しないと決めた形で、leave to を求めた:\n%s", all)
	}
}
