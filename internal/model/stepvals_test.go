package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 導いた手順の、行ごとの経路。取り消しの手順（起動する、確定する）の、確定するの行で、自分のsystemの判断「確かめる」が
// 「足りる」を選んだことを、手順の行の番号（2）と一緒に返す。
func TestDerivedStepPaths(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", `actor 店員
shape 中 { }
system レジ as 中 {
  entity 会計 exit keep { state 状況: 未確定 { describe "会計が確定していない" } | 済み { describe "会計が確定している" } | 取消済み { describe "会計を取り消してある" } }
  decision 確かめる() { result 足りる; fail 足りない }
  on 起動する by 店員 { go replace 主画面 }
  screen 主画面 {
  show "主画面が表示される"
  on 確定する by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 未確定 {
      call 確かめる() {
        when result 足りる { move 会計.状況: 未確定 to 済み; show "確定したと表示される" }
        when fail 足りない { show "足りないと表示される" }
      }
    }
    when 会計.状況 is 済み | 取消済み { ignore }
  }
  on 取り消す by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 済み { move 会計.状況: 済み to 取消済み; show "取り消したと表示される" }
    when 会計.状況 is 未確定 | 取消済み { ignore }
  }
}
}
usecase 取り消し by 店員 {
  from レジ.主画面.取り消す {
    case 会計.状況 is 済み { scenario 取り消す }
    case 会計.状況 is 未確定 | 取消済み { scenario 取り消せない }
  }
}
`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	// 判断の値の行が無いエラーは、ここでは見ない（手順は導く）
	m, _ := Build([]*syntax.File{f})
	for _, sq := range m.seqs {
		if sq.scen.Name != "取り消す" {
			continue
		}
		ps := m.derivedStepPaths(sq, sq.path, m.stepResultOf(sq))
		if len(ps) != 1 || ps[0].num != 2 || len(ps[0].trace) != 1 {
			t.Fatalf("手順の経路: %+v", ps)
		}
		ev := ps[0].trace[0]
		if ev.kind != "decision" || ev.callee != "確かめる" || ev.label != "足りる" {
			t.Errorf("判断の記録: %+v", ev)
		}
		return
	}
	t.Fatal("scenarioが無い")
}
