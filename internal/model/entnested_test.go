package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// アプリのentityの値の中のstateを、手順の探索が持つ。前は、entityの直下のstateだけを持ったので、
// 値の中のstateを読む条件が判定できず、その値にする操作を手順に入れなかった。
const entityNestedSrc = `
actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  entity 下書き exit keep {
    state 段階: 空 { describe "何も選んでいない" }
              | 選んだ {
                  describe "商品を選んだ"
                  state 方法: 未 { describe "支払い方法を選んでいない" } | カード { describe "カードを選んだ" }
                }
  }
  on 起動する by 利用者 {
    describe "アプリを起動する"
    go replace 注文
  }
  screen 注文 {
    describe "注文の画面"
    given 下書き: 下書き "端末の下書き"
    show "注文の画面"
    on 選ぶ by 利用者 {
      describe "商品を選ぶ"
      when 下書き.段階 is 空 { move 下書き.段階: 空 to 選んだ }
      when 下書き.段階 is 選んだ { ignore }
    }
    on 取り消す by 利用者 {
      describe "選んだ商品を取り消す"
      when 下書き.段階 is 選んだ { move 下書き.段階: 選んだ to 空 }
      when 下書き.段階 is 空 { ignore }
    }
    on カードで選ぶ by 利用者 {
      describe "商品をカードで選ぶ"
      when 下書き.段階 is 空 { move 下書き.段階: 空 to 選んだ { 方法 = カード } }
      when 下書き.段階 is 選んだ { ignore }
    }
    on カードにする by 利用者 {
      describe "カードを選ぶ"
      when 下書き.段階 is 選んだ {
        when 下書き.方法 is 未 { move 下書き.方法: 未 to カード }
        when 下書き.方法 is カード { ignore }
      }
      when 下書き.段階 is 空 { ignore }
    }
    on 確定する by 利用者 {
      describe "確定する"
      when 下書き.段階 is 選んだ {
        when 下書き.方法 is カード { show "確定した" }
        when 下書き.方法 is 未 { show "支払い方法を選ぶように表示される" }
      }
      when 下書き.段階 is 空 { ignore }
    }
  }
}
usecase 注文する by 利用者 {
  from アプリ.起動する { scenario 起動する }
  from アプリ.注文.選ぶ {
    case 下書き.段階 is 空 { scenario 選ぶ }
    case 下書き.段階 is 選んだ { scenario 選び直す }
  }
  from アプリ.注文.取り消す {
    case 下書き.段階 is 選んだ { scenario 取り消す }
    case 下書き.段階 is 空 { scenario 選ぶ前に取り消す }
  }
  from アプリ.注文.カードで選ぶ {
    case 下書き.段階 is 空 { scenario カードで選ぶ }
    case 下書き.段階 is 選んだ { scenario カードで選び直す }
  }
  from アプリ.注文.カードにする {
    case 下書き.段階 is 選んだ {
      case 下書き.方法 is 未 { scenario カードにする }
      case 下書き.方法 is カード { scenario カードにし直す }
    }
    case 下書き.段階 is 空 { scenario 選ぶ前にカードにする }
  }
  from アプリ.注文.確定する {
    case 下書き.段階 is 選んだ {
      case 下書き.方法 is カード { scenario 確定する }
      case 下書き.方法 is 未 { scenario 方法を選ばずに確定する }
    }
    case 下書き.段階 is 空 { scenario 選ぶ前に確定する }
  }
}
`

func TestStepsReadEntityNestedState(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", entityNestedSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := map[string]string{
		"カードにし直す":     "利用者がアプリを起動する / 利用者が商品をカードで選ぶ / 利用者がカードを選ぶ",
		"確定する":        "利用者がアプリを起動する / 利用者が商品をカードで選ぶ / 利用者が確定する",
		"方法を選ばずに確定する": "利用者がアプリを起動する / 利用者が商品を選ぶ / 利用者が確定する",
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

// 親の値が変わると、前の値の中のstateは持たない（入り直すと初期値）。値が変わらないmoveでも、決めた中の値は入れる。
func TestMoveEntDropsInner(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", entityNestedSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	e := m.Systems["アプリ"].Entities["下書き"]
	outer, inner := findState(e.Items, "段階"), findState(e.Items, "方法")
	var s stepState
	s.moveEnt(&m.trans, e, outer, "空", "選んだ", []syntax.Init{{Name: "方法", Value: "カード"}})
	if got := s.ent(e, inner); got != "カード" {
		t.Fatalf("決めた中の値=%q、want カード", got)
	}
	s.moveEnt(&m.trans, e, outer, "選んだ", "空", nil)
	if len(s.ents) != 0 {
		t.Fatalf("初期値に戻した状態が値を持つ: %v", s.ents)
	}
	s.moveEnt(&m.trans, e, outer, "空", "選んだ", nil)
	s.moveEnt(&m.trans, e, inner, "未", "カード", nil)
	s.moveEnt(&m.trans, e, outer, "選んだ", "選んだ", []syntax.Init{{Name: "方法", Value: "未"}})
	if got := s.ent(e, inner); got != "未" {
		t.Fatalf("値が変わらないmoveで決めた中の値=%q、want 未", got)
	}
}
