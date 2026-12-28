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

// 入れ子が2レベル（読み込み済み の中の 有無 の あり の中の 次ページ）。外側の外側が出るトリガーが、中も中の中も読まないとき、
// 中の中の値も、フロー解析では分からない。状態遷移グラフで決める（2026-12-28）。
// 再読み込む は 次ページ がどちらでも出す。確定 は 確認中 のときだけ出し、確認中 になるのは 次ページ が あり のときだけ。
const nestLeftDeepSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み済み { describe "読み込んだ"
          state 有無: あり { describe "有る"; show "一覧が表示される"
                         state 次ページ: あり { describe "続きがある"; show "続きの表示がある" } | なし { describe "最後まで読んだ"; show "続きが無い表示がある" } }
                    | なし { describe "無い"; show "無いと表示される" } }
    do 読み込む while 読み込み状態 is 読み込み前 { move 読み込み状態: 読み込み前 to 読み込み済み { 有無 = あり } }
    on スクロールする by 利用者 {
      when 読み込み状態 is 読み込み前 { ignore }
      when 読み込み状態 is 読み込み済み {
        when 有無 is なし { ignore }
        when 有無 is あり { when 次ページ is あり { move 次ページ: あり to なし } when 次ページ is なし { ignore } }
      }
    }
    on 再読み込みボタンを押す by 利用者 {
      when 読み込み状態 is 読み込み前 { ignore }
      when 読み込み状態 is 読み込み済み { move 読み込み状態: 読み込み済み to 読み込み前 }
    }
  }
}
`

func TestNestedLeftTwoLevels(t *testing.T) {
	var msgs []string
	for _, d := range buildAll(t, nestLeftDeepSrc) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	if strings.Contains(all, `"次ページ" has no outgoing transition`) {
		t.Errorf("外側の外側が出るのに、中の中の値に警告した:\n%s", all)
	}
	// 外側の外側が、中の中が あり のときだけ出るなら、なし には警告する（トリガーが中の中を読むので、フロー解析で決まる）
	src := strings.Replace(nestLeftDeepSrc, "when 読み込み状態 is 読み込み済み { move 読み込み状態: 読み込み済み to 読み込み前 }",
		"when 読み込み状態 is 読み込み済み { when 有無 is なし { ignore } when 有無 is あり { when 次ページ is なし { ignore } when 次ページ is あり { move 読み込み状態: 読み込み済み to 読み込み前 } } }", 1)
	msgs = nil
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	all = strings.Join(msgs, "\n")
	if want := `"次ページ" has no outgoing transition from "なし"`; !strings.Contains(all, want) {
		t.Errorf("%q が無い:\n%s", want, all)
	}
	if strings.Contains(all, `"次ページ" has no outgoing transition from "あり"`) {
		t.Errorf("出るときの値に警告した:\n%s", all)
	}
	// 出すトリガー（確定）は 確認 だけを読む。確認中 になるのは 次ページ が あり のときだけ。グラフで決める
	src = strings.Replace(nestLeftDeepSrc, "                    | なし { describe \"無い\"; show \"無いと表示される\" } }",
		"                    | なし { describe \"無い\"; show \"無いと表示される\" }\n          state 確認: なし { describe \"確かめていない\" } | 確認中 { describe \"確かめている\"; show \"問いが表示される\" } }", 1)
	src = strings.Replace(src, "when 有無 is あり { when 次ページ is あり { move 次ページ: あり to なし } when 次ページ is なし { ignore } }",
		"when 有無 is あり { when 次ページ is あり { when 確認 is なし { move 次ページ: あり to なし } when 確認 is 確認中 { ignore } } when 次ページ is なし { ignore } }", 1)
	src = strings.Replace(src, "when 読み込み状態 is 読み込み済み { move 読み込み状態: 読み込み済み to 読み込み前 }",
		`when 読み込み状態 is 読み込み済み {
        when 確認 is 確認中 { move 読み込み状態: 読み込み済み to 読み込み前 }
        when 確認 is なし { when 有無 is なし { ignore } when 有無 is あり { when 次ページ is あり { move 確認: なし to 確認中 } when 次ページ is なし { ignore } } }
      }`, 1)
	if !strings.Contains(src, "state 確認") || !strings.Contains(src, "when 確認 is 確認中 { move 読み込み状態") {
		t.Fatal("題材の置き換えが当たらない")
	}
	msgs = nil
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	all = strings.Join(msgs, "\n")
	if want := `"次ページ" has no outgoing transition from "なし"`; !strings.Contains(all, want) {
		t.Errorf("%q が無い:\n%s", want, all)
	}
	if strings.Contains(all, `"次ページ" has no outgoing transition from "あり"`) {
		t.Errorf("グラフで出るときの値に警告した:\n%s", all)
	}
}
