package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// usecaseが聞いている分岐の、分岐先ごとに、scenarioに到達する経路があるかを出す。
// 経路の本数では数えない。あとの分岐で経路が増えても、欠落は1つ。
// untestedと書いた分岐先は、欠落に数えない。文書にも出さない。
func TestCoverage(t *testing.T) {
	src := `actor 利用者
shape 外 { }
shape 中 { }
system 倉庫 as 外 {
  operation 引き当てる query {
    result 引き当てた
    fail 在庫が無い
    fail 壊れている
  }
}
system 店 as 中 {
  entity 注文 {
    state 状況: 受付 | 確定
  }
  entry 注文を確定する query by 利用者 {
    given 注文: 注文 "指定された注文"
    when 注文.状況 is 確定 { fail 確定できない }
    when 注文.状況 is 受付 { }
    call 倉庫.引き当てる() {
      when result 引き当てた { }
      when fail 在庫が無い { fail 在庫切れ }
      when fail 壊れている { fail 在庫切れ }
    }
    call 急ぎかを見る {
      when result 急ぎ { }
      when result ふつう { }
    }
    result 確定した
  }
}
usecase 注文の確定 {
  from 店.注文を確定する
  case 注文.状況 is 受付 {
    case 倉庫.引き当てる is 引き当てた { scenario 在庫を引き当てて確定する }
    case 倉庫.引き当てる is 在庫が無い { scenario 在庫切れで断念する }
    case 倉庫.引き当てる is 壊れている { untested "テスト環境の倉庫でこの状況を起こせない" }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := []Coverage{{
		Usecase: "注文の確定",
		From:    "店.注文を確定する",
		Points: []CoveragePoint{
			{File: "a.furumospec", Line: 17, Subject: "注文.状況", Covered: []string{"受付"}, Missing: []string{"確定"}},
			{File: "a.furumospec", Line: 19, Subject: "倉庫.引き当てる", Call: true, Covered: []string{"引き当てた", "在庫が無い"}, Untested: []string{"壊れている"}},
		},
		// usecaseが聞いていない分岐（急ぎかを見る）で分かれた経路は、同じscenarioに流れ込む。scenarioに着いたあとの、
		// 同じトリガーの中の分岐なので、経路を分けて数える。
		Scenarios: []CoverageScenario{
			{File: "a.furumospec", Line: 34, Name: "在庫を引き当てて確定する", Paths: 2},
			{File: "a.furumospec", Line: 35, Name: "在庫切れで断念する", Paths: 1},
		},
	}}
	if got := m.Coverage(); !reflect.DeepEqual(got, want) {
		t.Errorf("カバレッジが違う。\n得た: %+v\nはず: %+v", got, want)
	}
	if len(m.seqs) != 2 {
		t.Errorf("文書に出すscenarioが%d個ある。untestedを除いた2個のはず", len(m.seqs))
	}
}

// 1つのfailの名前に、stateを変えずに返す経路と、変えてから返す経路があれば、警告する。
func TestFailWithAndWithoutChange(t *testing.T) {
	src := `actor 利用者
shape 外 { }
shape 中 { }
system 倉庫 as 外 {
  entity 在庫 {
    state 状態: ある | 引き当て済み
  }
  operation 引き当てる command(在庫: 在庫) {
    result 引き当てた { move 在庫.状態: ある to 引き当て済み }
    fail 在庫が無い
  }
  operation 記録する query {
    result 記録した
    fail 書けない
  }
}
system 店 as 中 {
  entry 注文を確定する query by 利用者 {
    given 在庫: 倉庫.在庫 "注文の商品の在庫"
    call 倉庫.引き当てる(在庫) {
      when result 引き当てた { }
      when fail 在庫が無い { fail %s }
    }
    call 倉庫.記録する() {
      when result 記録した { }
      when fail 書けない { fail 失敗 }
    }
    result 確定した
  }
}`
	const want = `a.furumospec:18: warning: fail "失敗" of entry "注文を確定する" has both a path that returns without changing state and one that returns after changing it. the caller cannot tell from this name alone whether it is safe to retry. states changed: 在庫.状態`
	for _, c := range []struct {
		name string
		hit  bool
	}{{"失敗", true}, {"在庫切れ", false}} {
		found := false
		for _, d := range buildAll(t, strings.Replace(src, "%s", c.name, 1)) {
			found = found || d.Error() == want
		}
		if found != c.hit {
			t.Errorf("引き当ての失敗を「%s」で返すとき、指摘の有無が%v。%vのはず", c.name, found, c.hit)
		}
	}
}

// usecaseのcaseに無い分岐先を通って、scenarioに着かずに終わった経路は、その分岐先を neither に数える。
// 前は、警告（ends without reaching a scenario）だけが出て、neither は0だった。
func TestCoverageCountsLoosePath(t *testing.T) {
	m := buildSrc(t, `shape 中 { }
system 窓口 as 中 { }
system 決済 as 中 { operation 請求する query { result できた; fail 断られた } }
system 台帳 as 中 { operation 調べる query { result 有る; fail 無い } }
system サーバー as 中 {
  entry 払う command by 窓口 {
    call 台帳.調べる() { when result 有る { } when fail 無い { fail 台帳に無い } }
    call 決済.請求する() { when result できた { result 払えた } when fail 断られた { fail 断られた } }
  }
}
usecase 払う {
  from サーバー.払う
  case 決済.請求する is できた { scenario 払う }
  case 決済.請求する is 断られた { scenario 断られる }
}
`)
	var missing []string
	for _, c := range m.Coverage() {
		for _, p := range c.Points {
			for _, v := range p.Missing {
				missing = append(missing, p.Subject+" "+v)
			}
		}
	}
	if len(missing) != 1 || missing[0] != "台帳.調べる 無い" {
		t.Errorf("neither = %v, want [台帳.調べる 無い]", missing)
	}
}
