package model

import (
	"strings"
	"testing"
)

// 確定 は 確認 だけを読んで、読み込み状態 を 読み込み済み から出す。確認中 になるのは 内容 が 有 のときだけなので、
// 空 のときに親が出ることは無い。フロー解析は、確定 が 内容 を読まないので分からない。状態遷移グラフで決める（2026-12-28）。
const nestLeftSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み済み { describe "読み込んだ"
          state 内容: 有 { describe "有る"; show "有ると表示される" } | 空 { describe "無い"; show "無いと表示される" }
          state 確認: なし { describe "確かめていない" } | 確認中 { describe "確かめている"; show "確かめる問いが表示される" } }
    do 読み込む while 読み込み状態 is 読み込み前 { move 読み込み状態: 読み込み前 to 読み込み済み }
    on 消す by 利用者 {
      when 読み込み状態 is 読み込み前 { ignore }
      when 読み込み状態 is 読み込み済み {
        when 確認 is 確認中 { ignore }
        when 確認 is なし { when 内容 is 有 { move 確認: なし to 確認中 } when 内容 is 空 { ignore } }
      }
    }
    on 減らす by 利用者 {
      when 読み込み状態 is 読み込み前 { ignore }
      when 読み込み状態 is 読み込み済み {
        when 確認 is 確認中 { ignore }
        when 確認 is なし { when 内容 is 有 { move 内容: 有 to 空 } when 内容 is 空 { ignore } }
      }
    }
    on 確定 by 利用者 {
      when 読み込み状態 is 読み込み前 { ignore }
      when 読み込み状態 is 読み込み済み {
        when 確認 is なし { ignore }
        when 確認 is 確認中 { move 読み込み状態: 読み込み済み to 読み込み前 }
      }
    }
  }
}
`

func TestNestedLeftFromGraph(t *testing.T) {
	var msgs []string
	for _, d := range buildAll(t, nestLeftSrc) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	if want := `"内容" has no outgoing transition from "空"`; !strings.Contains(all, want) {
		t.Errorf("%q が無い:\n%s", want, all)
	}
	if strings.Contains(all, `"内容" has no outgoing transition from "有"`) {
		t.Errorf("親が出るときの値に警告した:\n%s", all)
	}
}
