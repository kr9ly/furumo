package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// systemの直下の操作で、起動していれば go push で画面を積むもの（アプリを使っているときに通知を開く）。
// 2つ目の題材は、同じ操作が、起動していなければ go replace で起動する。
const pushStepsSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  entity 実行 exit reset { external "この題材の操作では作らない"; state 起動: していない { describe "起動していない" } | している { describe "起動している" } }
  on 起動する by 利用者 { given 実行: 実行 "いまの起動"
    when 実行.起動 is している { never "起動している" }
    when 実行.起動 is していない { move 実行.起動: していない to している; go replace 一覧 } }
  on 通知を開く by 利用者 { given 実行: 実行 "いまの起動"
    when 実行.起動 is していない { never "起動していないときは、別の操作" }
    when 実行.起動 is している { go push トーク } }
  screen 一覧 { show "一覧"; on 閉じる by 利用者 { go exit } }
  screen トーク { show "トーク"; on 戻る by 利用者 { go back } }
}
usecase 通知 by 利用者 { from アプリ.通知を開く; scenario 通知を開く }
usecase 起動 by 利用者 { from アプリ.起動する; scenario 起動する }
usecase 閉じる by 利用者 { from アプリ.一覧.閉じる; scenario 閉じる }
`

const pushOrLaunchSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  entity 実行 exit reset { external "この題材の操作では作らない"; state 起動: していない { describe "起動していない" } | している { describe "起動している" } }
  on 通知を開く by 利用者 { given 実行: 実行 "いまの起動"
    when 実行.起動 is していない { move 実行.起動: していない to している; go replace 一覧 }
    when 実行.起動 is している { go push トーク } }
  screen 一覧 { show "一覧"; on 閉じる by 利用者 { go exit } }
  screen トーク { show "トーク"; on 戻る by 利用者 { go back } }
}
usecase 通知 by 利用者 { from アプリ.通知を開く
  case 実行.起動 is していない { scenario 起動していないときに通知を開く }
  case 実行.起動 is している { scenario 起動しているときに通知を開く } }
usecase 閉じる by 利用者 { from アプリ.一覧.閉じる; scenario 閉じる }
`

// 起動の操作でない、systemの直下の go push の操作は、起動して画面を表示してから行う。
// 前は、起動の操作として、画面が無い状態から探し、「起動は終了のあとに起きる」と警告した。
func TestSystemPushStepsFromAppInUse(t *testing.T) {
	steps := func(src, scen string) []string {
		t.Helper()
		f, errs := syntax.Parse("a.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if !d.Note || strings.Contains(d.Error(), scen) {
				t.Fatalf("報告: %v", d)
			}
		}
		for _, sq := range m.seqs {
			if sq.scen.Name != scen {
				continue
			}
			r := m.stepResultOf(sq)
			if !r.ok {
				t.Fatalf("%sの手順を導けない", scen)
			}
			var out []string
			for _, l := range r.lines {
				out = append(out, l.Label)
			}
			return out
		}
		t.Fatalf("%sが無い", scen)
		return nil
	}
	for _, c := range []struct{ src, scen, want string }{
		{pushStepsSrc, "通知を開く", "起動する / 通知を開く"},
		{pushOrLaunchSrc, "起動しているときに通知を開く", "通知を開く / 通知を開く"},
		{pushOrLaunchSrc, "起動していないときに通知を開く", "通知を開く"},
	} {
		if got := strings.Join(steps(c.src, c.scen), " / "); got != c.want {
			t.Errorf("%sの手順が「%s」。「%s」のはず", c.scen, got, c.want)
		}
	}
}
