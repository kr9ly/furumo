package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 呼んだentryの中のdecisionの記録は、同じentryの中のcallの記録と、同じフラグ（inner）を持つ。
// fromは、decisionを書いたsystem。値の層は、テスト対象外のsystemの判断かを、fromで見分けられる。
func TestDecisionInner(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 中 { }
system アプリ as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace 予約 }
  screen 予約 {
    state 表示: 入力中 | 送信中 | 確定した | 満室
    on 確定する by 利用者 {
      when 表示 is 送信中 | 確定した | 満室 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 送信中
        call サーバー.確定する() {
          when result 確定した { move 表示: 送信中 to 確定した }
          when fail 満室 { move 表示: 送信中 to 満室 }
        }
      }
    }
  }
}
system 記録 as 中 {
  operation 記録する command { result 記録した }
}
system サーバー as 中 {
  decision 空きを確かめる() {
    result 空いている
    fail 満室
  }
  entry 確定する command by アプリ {
    call 空きを確かめる() {
      when result 空いている { call 記録.記録する() { when result 記録した { result 確定した } } }
      when fail 満室 { fail 満室 }
    }
  }
}
usecase U { from アプリ.予約.確定する
  case 表示 is 入力中 {
    case サーバー.確定する is 確定した { scenario 確定する }
    case サーバー.確定する is 満室 { scenario 満室 }
  }
  case 表示 is 送信中 | 確定した | 満室 { scenario 何もしない } }
` + decisionValues
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラーがある: %s", d.Error())
		}
	}
	found := 0
	for _, sq := range m.seqs {
		for _, p := range append([]keptPath{sq.path}, sq.all...) {
			var dec, rec *traceEvent
			for i := range p.trace {
				ev := &p.trace[i]
				switch {
				case ev.kind == "decision":
					dec = ev
				case ev.kind == "call" && ev.callee == "記録する":
					rec = ev
				}
			}
			if dec == nil {
				continue
			}
			found++
			if dec.from != "サーバー" || dec.callee != "空きを確かめる" {
				t.Errorf("%s: decisionの記録が違う: from=%q callee=%q", sq.scen.Name, dec.from, dec.callee)
			}
			if rec != nil && rec.inner != dec.inner {
				t.Errorf("%s: 同じentryの中のcallとdecisionで、innerが違う（call %v、decision %v）", sq.scen.Name, rec.inner, dec.inner)
			}
		}
	}
	if found == 0 {
		t.Errorf("経路に、decisionの記録が無い")
	}
}
