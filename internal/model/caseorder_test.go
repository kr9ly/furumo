package model

import (
	"strings"
	"testing"
)

// 前のcaseの並びが聞く分岐で、caseに無い値を通った経路は、後ろのcaseに入らない。エラーの文で、直し方を言う。
func TestCaseAfterUnlistedValueHint(t *testing.T) {
	var msgs []string
	for _, d := range build(t, `actor 担当者

shape 内部 {
  fail 出荷済み not applied
}

system サーバー as 内部 {
  describe "サーバー"
  entity 注文 {
    state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" }
  }
  entry まとめる command by 担当者 {
    describe "注文をまとめる"
    given 取り下げる注文: 注文 "取り下げる注文"
    when 取り下げる注文.出荷 is 出荷済み { fail 出荷済み }
    when 取り下げる注文.出荷 is 未出荷 {
      call 金額を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
  decision 金額を判定する() {
    result 多い
    result 少ない
  }
}

values まとめる {
  item 合計: int 0..100000 of サーバー.注文 { describe "合計"; example 500 }
  サーバー.金額を判定する is 多い when 取り下げる注文.合計 >= 1000
  サーバー.金額を判定する is 少ない when 取り下げる注文.合計 < 1000
}

usecase まとめる by 担当者 {
  from サーバー.まとめる {
    case 取り下げる注文.出荷 is 出荷済み { scenario 出荷済み }
    case サーバー.金額を判定する is 多い { scenario 多い }
    case サーバー.金額を判定する is 少ない { scenario 少ない }
  }
}
`) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	want := `an earlier case asks "取り下げる注文.出荷", and a path where "取り下げる注文.出荷" is "未出荷" enters no case`
	if !strings.Contains(all, want) {
		t.Errorf("%q が出ない:\n%s", want, all)
	}
}
