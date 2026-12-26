package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面を持たないsystem（サーバーだけのfurumospecの呼び出し側）でも、手順を導く。entityの初期値から、
// systemの直下のアクターの操作を並べて、ユースケースのトリガーが求める値を作る。
// 前は、閉じる操作（go exit）が無いので、起動からの手順を作れないと警告した。
const screenlessSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 中 { }
system アプリ as 中 {
  describe "アプリ"
  entity 端末 {
    state ログイン: 未 { describe "ログインしていない" } | 済 { describe "ログインした" }
  }
  on ログインする by 利用者 {
    describe "ログインする"
    given 端末: 端末 "この端末"
    when 端末.ログイン is 未 {
      call サーバー.ログインする() {
        when result ログインできた { move 端末.ログイン: 未 to 済 }
        when fail 届かない { show "ログインできなかった" }
      }
    }
    when 端末.ログイン is 済 { ignore }
  }
  on 注文する by 利用者 {
    describe "注文する"
    given 端末: 端末 "この端末"
    when 端末.ログイン is 済 {
      call サーバー.注文する() {
        when result 注文できた { show "注文できた" }
        when fail 届かない { show "注文できなかった" }
        when fail ログインしていない { show "ログインしてください" }
      }
    }
    when 端末.ログイン is 未 { never "ログインしないと注文ボタンは出ない" }
  }
}
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity セッション {
    state 状態: 無い { describe "セッションが無い" } | ある { describe "セッションがある" }
  }
  entity 注文 {
    state 状況: 無い { describe "注文が無い" } | 受付済み { describe "注文を受け付けた" }
  }
  entry ログインする command by アプリ {
    given セッション: セッション "利用者のセッション"
    when セッション.状態 is 無い { move セッション.状態: 無い to ある; result ログインできた }
    when セッション.状態 is ある { result ログインできた }
  }
  entry 注文する command by アプリ {
    given セッション: セッション "利用者のセッション"
    given 注文: 注文 "新しい注文"
    when セッション.状態 is 無い { fail ログインしていない }
    when セッション.状態 is ある {
      when 注文.状況 is 無い { move 注文.状況: 無い to 受付済み; result 注文できた }
      when 注文.状況 is 受付済み { never "新しい注文" }
    }
  }
}
usecase 注文する by 利用者 {
  from サーバー.注文する
  case セッション.状態 is ある { scenario ログインしてから注文する }
  case セッション.状態 is 無い { scenario ログインせずに注文する }
}
usecase アプリで注文する by 利用者 {
  from アプリ.注文する
  case サーバー.注文する is 注文できた { scenario アプリで注文する }
  case サーバー.注文する is 届かない { scenario 届かない }
  case サーバー.注文する is ログインしていない { scenario ログインしていない }
}
`

func TestStepsInScreenlessSystem(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", screenlessSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := map[string]string{
		"アプリで注文する":  "利用者がログインする / 利用者が注文する",
		"届かない":      "利用者がログインする / 利用者が注文する",
		"ログインしていない": "利用者がログインする / 利用者が注文する",
	}
	for _, sq := range m.seqs {
		w, has := want[sq.scen.Name]
		if !has {
			continue
		}
		delete(want, sq.scen.Name)
		lines, ok := m.stepsOf(sq)
		if got := stepsText(lines); !ok || got != w {
			t.Errorf("%s: 手順=%q（導けた=%v）、want %q", sq.scen.Name, got, ok, w)
		}
	}
	if len(want) > 0 {
		t.Fatalf("scenarioが無い: %v", want)
	}
}
