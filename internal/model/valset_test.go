package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const setGivenSpec = `actor 担当者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 注文 { state 出荷: 未出荷 { describe "未出荷の注文" } | 出荷済み { describe "出荷した注文" } }
  decision 金額を判定する() { result 多い; result 少ない }
  entry 未出荷の注文をまとめる command by 担当者 {
    describe "未出荷の注文をまとめる"
    given 対象: 注文 [*] { 出荷 is 未出荷 }
    call 金額を判定する() {
      when result 多い { result 多い }
      when result 少ない { result 少ない }
    }
  }
}
values 注文の値 {
  item 合計: int 0..100000 of サーバー.注文 { describe "注文の合計"; example 500 }
  サーバー.金額を判定する is 多い when count 対象 >= 2 and sum 対象.合計 > 1000
  サーバー.金額を判定する is 少ない when count 対象 < 2 or sum 対象.合計 <= 1000
}
`

// 集合を受け取る given の名前は、件数と、中の項目の合計で読める。集合の given は、まだ全体ではエラー。
func TestValuesReadSetGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", setGivenSpec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note && !strings.Contains(d.Msg, "not supported yet") && !strings.Contains(d.Msg, "transition") {
			t.Errorf("集合を読めない: %s", d.Msg)
		}
	}
}

// 同じ名前の集合が、違う entity を指す操作があるときは、どの集合か決まらない。
func TestValuesSetGivenAmbiguous(t *testing.T) {
	src := strings.Replace(setGivenSpec, "  decision 金額を判定する", `  entity 返品 { state 受付: 受付中 { describe "受け付け中の返品" } }
  entry 返品をまとめる command by 担当者 {
    describe "返品をまとめる"
    given 対象: 返品 [*]
    result まとめた
  }
  decision 金額を判定する`, 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, `"対象" is a set of records in one operation and something else in another`) {
			return
		}
	}
	t.Error("どの集合か決まらない名前のエラーが出ない")
}
