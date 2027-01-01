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
		if len(ps) != 1 || ps[0].num != 2 || ps[0].label != "確定する" || len(ps[0].trace) != 1 {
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

// E2Eテストで、導いた手順の中で呼んだ entry の経路には、選んだ経路の state の事前条件のデータ（記録が無い）を付ける。
func TestDerivedStepPathsEntryState(t *testing.T) {
	m := buildE2E(t, `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 記録 { external "この題材の操作では作らない"; state 有無: 無い { describe "記録が無い" } | 有る { describe "記録がある" } }
  entry 書く command by アプリ { given 記録: 記録 "書く記録"
    when 記録.有無 is 無い { move 記録.有無: 無い to 有る; result 書いた } when 記録.有無 is 有る { result 済みだった } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 { state 書いた: まだ { describe "まだ"; show "主" } | 送信中 { describe "送っている"; show "送信中" } | 済み { describe "書いた"; show "書いた" }
    on 押す by 利用者 { when 書いた is 済み | 送信中 { ignore } when 書いた is まだ { move 書いた: まだ to 送信中
      call サーバー.書く() { when result 書いた { move 書いた: 送信中 to 済み } when result 済みだった { move 書いた: 送信中 to 済み } } } }
    on 見る by 利用者 { when 書いた is 済み { show "見えた" } when 書いた is まだ | 送信中 { ignore } }
  }
}
usecase 見る by 利用者 { from アプリ.主.見る { case 書いた is 済み { scenario 見える { e2e } } case 書いた is まだ | 送信中 { untested "題材の外" } } }
usecase 押す by 利用者 { from アプリ.主.押す { case 書いた is まだ { case サーバー.書く is 書いた { scenario 書けた } case サーバー.書く is 済みだった { scenario 済み } } case 書いた is 済み | 送信中 { scenario 押せない } } }
`)
	for _, sq := range m.seqs {
		if sq.scen.Name != "見える" {
			continue
		}
		p, sr, ok := m.casePath(sq, m.casePaths(sq)[0])
		if !ok {
			t.Fatal("手順を導けない")
		}
		ps := m.derivedStepPaths(sq, p, sr)
		if len(ps) != 1 || ps[0].num != 2 || ps[0].label != "押す" || ps[0].state == nil {
			t.Fatalf("手順の経路: %+v", ps)
		}
		found := false
		for k, set := range ps[0].state.origin {
			if v := ps[0].state.vars[k]; v != nil && v.st.Name == "有無" && len(set) == 1 && set[0] {
				found = true
			}
		}
		if !found {
			t.Errorf("記録が無い、の事前条件のデータが無い: %+v", ps[0].state.origin)
		}
		return
	}
	t.Fatal("scenarioが無い")
}
