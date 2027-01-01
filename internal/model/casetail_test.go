package model

import (
	"strings"
	"testing"
)

// usecaseの case の中に scenario を書いた。そこから先の、同じトリガーの中の呼び出しの結果は 無い、有る、期限切れ の3つ。
const caseTailSrc = `shape 中 { }
system 窓口 as 中 { }
system 台帳 as 中 { operation 調べる query { result 無い; result 有る; fail 期限切れ } }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未払い { describe "まだ払っていない" } | 済み { describe "払った" } }
  entry 払う query by 窓口 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 済み { fail 払い済み }
    when 注文.状況 is 未払い {
      call 台帳.調べる() { when result 無い { result 払えた } when result 有る { result 払えた } when fail 期限切れ { fail 期限切れ } }
    }
  }
}
usecase 払う { from サーバー.払う
  case 注文.状況 is 未払い { scenario 払う } }
`

// case の中で scenario に到達したあとも、同じトリガーの中の分岐は、テストケースに分ける。
// case を書かずに scenario を書いたときと同じになる。前は、到達した時点からを続きとして、1本にまとめていた。
func TestCaseTailBranches(t *testing.T) {
	m := buildSrc(t, caseTailSrc)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"台帳の「調べる」の呼び出しが「無い」を返す",
		"台帳の「調べる」の呼び出しが「有る」を返す",
		"台帳の「調べる」の呼び出しがエラー「期限切れ」を返す",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("テストケースが無い: %s\n%s", want, doc)
		}
	}
}

// case の中の scenario のあとの判断の結果を、値のブロックの例が選ぶ。例（クーポンが有り）は「使える」の経路に入る。
const caseTailExampleSrc = `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { state 状況: 未払い { describe "まだ払っていない" } | 済み { describe "払った" } }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 済み { fail 払い済み }
    when 注文.状況 is 未払い {
      call 確かめる() {
        when result 無い { }
        when result 使える { }
        when fail 期限切れ { fail 期限切れ }
        
      }
      move 注文.状況: 未払い to 済み
      result 払えた
    }
  }
}
usecase 払う {
  from サーバー.払う
  case 注文.状況 is 未払い {  scenario 払う
    
  }
}
values v {
  item クーポン: 無し | 有り | 切れ of サーバー.注文 { example 有り }
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り 
  サーバー.確かめる is 期限切れ when クーポン is 切れ
}
`

// 前は、残った1本（無い）に例が入らず、「the examples … do not reach a result on any path」のエラーになった。
func TestCaseTailExample(t *testing.T) {
	got := diagLines(t, caseTailExampleSrc)
	if strings.Contains(got, "do not reach a result") {
		t.Errorf("例が経路に届かないエラーが出る:\n%s", got)
	}
}
