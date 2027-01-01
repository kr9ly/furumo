package model

import (
	"strings"
	"testing"
)

// 値の中の値の leave to が、外側のstateの値を指す（leave to 読み込み状態: 読み込み前）。2026-12-28。
// 在庫がある（有）ときだけ、ほかの画面から戻ると読み込み直す。読み込み済み は leave to を持たない。
const outerLeaveSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 品 { external "この題材の操作では作らない"; state 在庫: 無い { describe "在庫が無い" } | 有る { describe "在庫がある" } }
  entry 読む query by アプリ { given 品: 品 "品"
    when 品.在庫 is 無い { result 在庫なし } when 品.在庫 is 有る { result 在庫あり } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  on 通知を開く by 利用者 { go push 詳細 }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み中 { leave to 読み込み前; describe "読み込んでいる"; show "読み込み中と表示される" }
      | 読み込み済み { describe "読み込んだ"
          state 内容: 空 { describe "在庫が無い"; show "在庫が無いと表示される" }
                    | 有 { leave to 読み込み状態: 読み込み前; describe "在庫がある"; show "在庫があると表示される" } }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.読む() { when result 在庫なし { move 読み込み状態: 読み込み中 to 読み込み済み { 内容 = 空 } } when result 在庫あり { move 読み込み状態: 読み込み中 to 読み込み済み { 内容 = 有 } } }
    }
  }
  screen 詳細 { show "詳細が表示される"; on 戻る by 利用者 { go back } }
}
usecase 戻る by 利用者 { from アプリ.詳細.戻る {
  case 主.内容 is 有 by アプリ.通知を開く { scenario 在庫があるときに通知を開いて戻る } } }
`

// 有 で離れて戻ると、読み込み状態 が 読み込み前 になり、読み込み直す。期待結果に、読み込み中の表示と、読み込んだ結果が出る。
func TestOuterLeaveReloads(t *testing.T) {
	m := buildSrc(t, outerLeaveSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if want := "| 3. 戻る | 1. 画面「主」へ戻る<br>2. 読み込み中と表示される<br>3. 在庫があると表示される |"; !strings.Contains(doc, want) {
		t.Errorf("戻ったときに読み込み直さない。want %q:\n%s", want, doc)
	}
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "leave to") && !d.Note || strings.Contains(d.Msg, "while a call is waiting") {
			t.Errorf("報告がある: %v", d)
		}
	}
}

func TestOuterLeaveChecks(t *testing.T) {
	cases := []struct{ name, old, new, want string }{
		{"囲まないstateの名前", "leave to 読み込み状態: 読み込み前", "leave to 内容: 空",
			`"内容" is not a state that contains value "有" of "内容"`},
		{"外側のstateに無い値", "leave to 読み込み状態: 読み込み前", "leave to 読み込み状態: 無い",
			`state "読み込み状態" has no value "無い"`},
		{"外側の値にも leave to", `| 読み込み済み { describe "読み込んだ"`, `| 読み込み済み { leave to 読み込み前; describe "読み込んだ"`,
			`value "読み込み済み", which contains "内容", also has leave to. write leave to in only one of them`},
		{"leave to を持つ値を指す", "leave to 読み込み状態: 読み込み前", "leave to 読み込み状態: 読み込み中",
			`"読み込み中" also has leave to`},
		{"同じstateに無い値は、外側の書き方を案内する", "leave to 読み込み状態: 読み込み前", "leave to 読み込み前",
			`state "内容" has no value "読み込み前". leave to names a value of the same state. to name a value of a state that contains this value, write "leave to <state>: <value>"`},
	}
	for _, c := range cases {
		src := strings.Replace(outerLeaveSrc, c.old, c.new, 1)
		var msgs []string
		for _, d := range build(t, src) {
			msgs = append(msgs, d.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}
