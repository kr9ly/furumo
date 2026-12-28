package model

import (
	"strings"
	"testing"
)

// 遷移元の値に、中のstateの条件を書く（move 読み込み状態: 読み込み済み { 内容 is 有 } to 読み込み前）。2026-12-28。
// 読み直す は、内容 が 有 のときだけ、読み込み済み から出る。空 は、画面を表示しているあいだ、そのまま。
const fromCondSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 品 { state 在庫: 無い { describe "在庫が無い" } | 有る { describe "在庫がある" } }
  entry 読む query by アプリ { given 品: 品 "品"
    when 品.在庫 is 無い { result 在庫なし } when 品.在庫 is 有る { result 在庫あり } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される" }
      | 読み込み済み { describe "読み込んだ"
          state 内容: 空 { describe "在庫が無い"; show "在庫が無いと表示される" } | 有 { describe "在庫がある"; show "在庫があると表示される" } }
    on 読み直す by 利用者 {
      when 読み込み状態 is 読み込み済み { when 内容 is 有 { call 戻す() } when 内容 is 空 { ignore } }
      when 読み込み状態 is 読み込み前 | 読み込み中 { ignore }
    }
    process 戻す() { move 読み込み状態: 読み込み済み { 内容 is 有 } to 読み込み前 }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.読む() { when result 在庫なし { move 読み込み状態: 読み込み中 to 読み込み済み { 内容 = 空 } } when result 在庫あり { move 読み込み状態: 読み込み中 to 読み込み済み { 内容 = 有 } } }
    }
  }
}
`

func fromCondMsgs(t *testing.T, src string) string {
	t.Helper()
	var msgs []string
	for _, d := range buildAll(t, src) {
		msgs = append(msgs, d.Error())
	}
	return strings.Join(msgs, "\n")
}

func TestFromCond(t *testing.T) {
	all := fromCondMsgs(t, fromCondSrc)
	if strings.Contains(all, "not written") || strings.Contains(all, "error") && !strings.Contains(all, "warning") {
		t.Errorf("報告がある:\n%s", all)
	}
	// 空 のときは、親の値が出ない。空 には、出る遷移が無い
	if want := `"内容" has no outgoing transition from "空"`; !strings.Contains(all, want) {
		t.Errorf("%q が無い:\n%s", want, all)
	}
	if strings.Contains(all, `"内容" has no outgoing transition from "有"`) {
		t.Errorf("出る値に警告した:\n%s", all)
	}
}

func TestFromCondChecks(t *testing.T) {
	cases := []struct{ name, old, new, want string }{
		{"条件に合わない値で来る", "when 内容 is 有 { call 戻す() } when 内容 is 空 { ignore }", "when 内容 is 有 | 空 { call 戻す() }",
			`"内容" may be "空" at this point, which is not written in the condition on source value "読み込み済み"`},
		{"中に無いstate", "{ 内容 is 有 } to 読み込み前", "{ 中身 is 有 } to 読み込み前", `state "中身" does not exist inside value "読み込み済み"`},
		{"中のstateに無い値", "{ 内容 is 有 } to 読み込み前", "{ 内容 is 多い } to 読み込み前", `value "多い" does not exist in state "内容"`},
	}
	for _, c := range cases {
		if !strings.Contains(fromCondSrc, c.old) {
			t.Fatalf("%s: 置き換える文が無い", c.name)
		}
		all := fromCondMsgs(t, strings.Replace(fromCondSrc, c.old, c.new, 1))
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}
