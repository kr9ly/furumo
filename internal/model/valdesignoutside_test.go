package model

import (
	"strings"
	"testing"
)

// 範囲の1つ外だけを受ける分岐（大きさが21以上）の境界値分析。条件の境界の相手は、範囲の1つ外の値の行（21）。
// 範囲の上の端は、テストしないと書いていないので、テスト対象外の同値パーティションと組にしない。
func TestBoundaryOutsideOnlyBranch(t *testing.T) {
	doc := renderScoped(t, outsideOnlySpec, "S", (*Model).testDesignDoc)
	if !strings.Contains(doc, "| 大きさ | 大きさが20 | 有効: 大きさ（送れた、1） | 大きさが21 | 無効: 大きさ | 1-a、2-a |") {
		t.Errorf("条件の境界の相手に、範囲の1つ外の値が無い:\n%s", doc)
	}
	if strings.Contains(doc, "| 大きさの上限 |") {
		t.Errorf("テストしないと書いていない上の端を、テスト対象外と組にしている:\n%s", doc)
	}
	if !strings.Contains(doc, "| 大きさの下限 | 大きさが1 |") {
		t.Errorf("下の端の行が無い:\n%s", doc)
	}
	// 範囲の上の端（100）が分岐の境目（20）と違えば、上の端の1つ外（101）は、それを受ける分岐の無効同値パーティションと組にする。
	// 範囲の中（21から100）にも誤りになる値があるので、範囲の組の有効同値パーティションの期待結果は、範囲だけでは決まらない
	wide := renderScoped(t, strings.Replace(outsideOnlySpec, "int 1..20", "int 1..100", 1), "S", (*Model).testDesignDoc)
	if !strings.Contains(wide, "| 大きさの上限 | 大きさが100 | 有効: 大きさ | 大きさが101 | 無効: 大きさ |") {
		t.Errorf("上の端の1つ外を受ける同値パーティションと組になっていない:\n%s", wide)
	}
	if !strings.Contains(wide, "| 有効: 大きさ | 大きさが1から100まで | 値の範囲だけでは決まらない。ほかのテスト条件による |") {
		t.Errorf("範囲の中に誤りになる値があるのに、範囲の組の期待結果が決まっている:\n%s", wide)
	}
	if !strings.Contains(doc, "| 有効: 大きさ（送れた、2） | 大きさが1から20まで | 「送れた」を返す |") {
		t.Errorf("範囲の1つ外だけで誤りになる項目の、範囲の組の期待結果が「送れた」でない:\n%s", doc)
	}
}

const outsideOnlySpec = `actor 利用者
shape 中 { }
system S as 中 {
  decision 判断() { result 入る; fail 大きすぎる }
  entry 送る command by 利用者 { call 判断() { when result 入る { result 送れた }; when fail 大きすぎる { fail 大きすぎる } } }
}
usecase 送る { from S.送る { case S.判断 is 入る { scenario 送れる }; case S.判断 is 大きすぎる { scenario 大きすぎる } } }
values v {
  item 大きさ: int 1..20 by 利用者 { example 5; untested under "無い" }
  S.判断 is 入る when 大きさ <= 20
  S.判断 is 大きすぎる when 大きさ > 20
}
`
