package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// unreachableText の使い回し。同じ経路を2回読んだ結果と、使い回しを空にして解き直した結果が、同じ文になる。
// 使い回した2回目は、検証のモード（main_test.go で立てる）でも解き直して比べる。
func TestUnreachableTextMemo(t *testing.T) {
	// 優待会員は送料なし（同じ項目で決める）。「優待会員が送料込みで払う」は実行不可能
	spec := strings.Replace(neverValuesSpec, `when result 送料あり { never "優待会員は送料が要らない" }`, `when result 送料あり { move 注文.状況: 未払い to 支払い済み; result 優待で送料込み }`, 1)
	uc := strings.Replace(neverValuesUsecase, `case 店.会員の種類を確かめる is 優待会員 { scenario 優待会員が払う }`, `case 店.会員の種類を確かめる is 優待会員 {
        case 店.送料を確かめる is 送料あり { scenario 優待会員が送料込みで払う }
        case 店.送料を確かめる is 送料なし { scenario 優待会員が払う }
      }`, 1)
	f, errs := syntax.Parse("a.furumospec", spec+`values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 購入の回数 < 10
  店.送料を確かめる is 送料なし when 購入の回数 >= 10
}
`+uc)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	type read struct {
		sq sequence
		p  keptPath
	}
	var reads []read
	for _, sq := range m.seqs {
		paths := sq.all
		if len(paths) == 0 {
			paths = []keptPath{sq.path}
		}
		for _, p := range paths {
			reads = append(reads, read{sq, p})
		}
	}
	var first []string
	found := false
	for _, r := range reads {
		a, b := m.unreachableText(r.sq, r.p), m.unreachableText(r.sq, r.p)
		if a != b {
			t.Errorf("2回目の文が違う: %q と %q", a, b)
		}
		found = found || strings.HasPrefix(a, "実行不可能")
		first = append(first, a)
	}
	if !found {
		t.Fatal("実行不可能の文が1つも無い")
	}
	m.unreachMemo.Clear()
	for i, r := range reads {
		if got := m.unreachableText(r.sq, r.p); got != first[i] {
			t.Errorf("使い回しを空にして解き直した文が違う: %q と %q", got, first[i])
		}
	}
}
