package model

import (
	"strings"
	"testing"
)

// 主の画面の読み込み状態の 読み込み済み が leave to を持ち、値の中のstate 内容 を持つ。内容の値は leave to を持たない。
const nestedLeaveSrc = `actor 利用者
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
      | 読み込み済み { leave to 読み込み前; describe "読み込んだ"
          state 内容: 空 { describe "在庫が無い"; show "在庫が無いと表示される" } | 有 { describe "在庫がある"; show "在庫があると表示される" } }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.読む() { when result 在庫なし { move 読み込み状態: 読み込み中 to 読み込み済み; move 内容: 空 to 空 } when result 在庫あり { move 読み込み状態: 読み込み中 to 読み込み済み; move 内容: 空 to 有 } }
    }
  }
  screen 詳細 { show "詳細が表示される"; on 戻る by 利用者 { go back } }
}
usecase 戻る by 利用者 { from アプリ.詳細.戻る {
  case 主.内容 is 有 by アプリ.通知を開く { scenario 在庫があるときに通知を開いて戻る } } }
`

// 値の中のstateの値で書いた、別の画面から戻る経路の case（case 主.内容 is 有 by アプリ.通知を開く）は、外側の値（読み込み済み）の
// leave to の経路を通る。coverage は、その経路をカバーしたと数える。前は、case に書いた値だけを見て、leave to が無いので数えず、
// 「通知を開く で離れて戻るシナリオが無い」と報告していた。
func TestNestedLeaveCovered(t *testing.T) {
	m := buildSrc(t, nestedLeaveSrc)
	for _, r := range m.Reminders() {
		t.Errorf("報告がある: %s", r.Text)
	}
}

// 読み直すボタンは、内容が 有 のときだけ、読み込み状態を 読み込み済み から出す。内容が 空 のときは、親の値が出ないので、
// 空 は、画面を表示しているあいだ、そのまま（leave to は外側の 読み込み済み にある）。有 は、親が出るので出られる。
// 前は、親の値から出られれば、中の値は全部出られるものとして、空 にも警告しなかった。
const nestedStaySrc = `actor 利用者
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
      | 読み込み済み { leave to 読み込み前; describe "読み込んだ"
          state 内容: 空 { describe "在庫が無い"; show "在庫が無いと表示される" } | 有 { describe "在庫がある"; show "在庫があると表示される" } }
    on 読み直す by 利用者 {
      when 読み込み状態 is 読み込み済み { when 内容 is 有 { move 読み込み状態: 読み込み済み to 読み込み前 } when 内容 is 空 { ignore } }
      when 読み込み状態 is 読み込み前 | 読み込み中 { ignore }
    }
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

func TestNestedValueStays(t *testing.T) {
	m := buildSrc(t, nestedStaySrc)
	want := `"内容" has no outgoing transition from "空" other than leave to. while the screen is shown, "内容" stays "空"`
	found := false
	for _, d := range m.diags {
		if strings.Contains(d.Msg, `"内容" has no outgoing transition from "有"`) {
			t.Errorf("親が出る値に警告した: %s", d.Msg)
		}
		found = found || d.Note && d.Msg == want
	}
	if !found {
		t.Errorf("%q が無い", want)
	}
}

// 親の値（読み込み済み）が leave to のほかに出られないときは、親の値の警告だけを出す。中の値（空、有）には重ねて出さない。
// 前は、親の警告に加えて、中の値ごとに「出る遷移が無い」と出ていた（同じことを3回言う）。
func TestNestedValueUnderStayingParent(t *testing.T) {
	m := buildSrc(t, nestedLeaveSrc)
	parent := false
	for _, d := range m.diags {
		if strings.Contains(d.Msg, `"内容" has no outgoing transition`) {
			t.Errorf("中の値に重ねて警告した: %s", d.Msg)
		}
		parent = parent || strings.Contains(d.Msg, `"読み込み状態" has no outgoing transition from "読み込み済み" other than leave to`)
	}
	if !parent {
		t.Errorf("親の値の警告が無い")
	}
}
