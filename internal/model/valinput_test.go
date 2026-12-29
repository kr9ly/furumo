package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const inputSpec = `actor 会員
shape 端末の中 { }
system アプリ as 端末の中 {
  screen チャージ {
    describe "チャージの画面"
    %INPUT%
    state 状態: 入力中 { describe "金額を入れている" } | 完了 { describe "チャージした" }
    on チャージボタンを押す by 会員 {
      when 状態 is 入力中 {
        call サーバー.チャージする() {
          when result チャージした { move 状態: 入力中 to 完了 }
          when fail 上限超過 { }
        }
      }
    }
  }
}
system サーバー as 端末の中 {
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 超える }
  entry チャージする command by アプリ {
    describe "チャージする"
    call 確かめる() { when result よい { result チャージした } when fail 超える { fail 上限超過 } }
  }
}
usecase チャージ {
  from アプリ.チャージ.チャージボタンを押す
  case サーバー.確かめる is よい { scenario チャージする }
  case サーバー.確かめる is 超える { scenario 上限で断る }
}
values チャージ {
  item チャージ金額: int 1..100 by アプリ { describe "チャージする金額"; example 10 }
  item 備考: 有り | 無し by アプリ { describe "備考" }
  item 上限: int 0..100 of environment { describe "上限"; example 50 }
  item 明細: many 0..3 by アプリ {
    describe "明細"
    example count 1
    item 数: int 0..9 { describe "数"; example 1 }
  }
  item 手数料: int 0..9 by サーバー { describe "手数料"; example 1 }
  サーバー.確かめる is よい when チャージ金額 <= 上限
  サーバー.確かめる is 超える when チャージ金額 > 上限
}
values 別 {
  item 上限: int 0..9 of environment { describe "別の上限"; example 1 }
}
`

func inputDiags(t *testing.T, input string) []string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", strings.Replace(inputSpec, "%INPUT%", input, 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	var out []string
	for _, d := range diags {
		if d.Line == 6 || d.Line == 7 && strings.Contains(d.Msg, "field") {
			kind := "error"
			if d.Note {
				kind = "warning"
			}
			out = append(out, kind+": "+d.Msg)
		}
	}
	return out
}

// 入力欄のデータ項目は、values の項目で、画面の system か画面の操作の by が入れるもの。
// 画面から呼び出す entry が読まなければ、警告する。
func TestInputCheck(t *testing.T) {
	for _, c := range []struct{ input, want string }{
		{`input チャージ金額 "チャージする金額の欄"`, ""},
		{`input チャージ.チャージ金額 "チャージする金額の欄"`, ""},
		{`input 金額 "金額の欄"`, `error: data item "金額" is not in any values block`},
		{`input 別.チャージ金額 "金額の欄"`, `error: data item "チャージ金額" is not in values block "別"`},
		{`input 上限 "上限の欄"`, `error: data item "上限" is in more than one values block (チャージ, 別). write the block's name before it, as チャージ.上限`},
		{`input チャージ.上限 "上限の欄"`, `error: data item "上限" is not entered by anyone`},
		{`input 明細.数 "数の欄"`, `error: data item "明細.数" is inside a list`},
		{`input 手数料 "手数料の欄"`, `error: data item "手数料" is entered by "サーバー", but screen "チャージ" belongs to system "アプリ" and its operations are by "会員"`},
		{`input 備考 "備考の欄"`, `warning: no entry that screen "チャージ" calls reads data item "備考"`},
		{"input チャージ金額 \"金額の欄\"\n    input 備考 \"金額の欄\"", `error: screen "チャージ" has two fields named "金額の欄"`},
	} {
		got := inputDiags(t, c.input)
		if c.want == "" {
			if len(got) > 0 {
				t.Errorf("%s: 報告が出た: %v", c.input, got)
			}
			continue
		}
		if len(got) == 0 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%s: got %v, want %q", c.input, got, c.want)
		}
	}
}
