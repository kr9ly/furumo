package model

import (
	"strings"
	"testing"
)

// 入れる値の範囲の1つ外だけを受ける分岐（1..20 で「20より大きい」）は、範囲外の値を処理する分岐が要るという検査に従って書いたもの。
// check は、その分岐のシナリオを、通れないシナリオにしない。テストデータには、範囲の1つ外の値（21）の行を出す。
func TestBranchOnlyOutsideRange(t *testing.T) {
	m := loadRefundWith(t, overOnlySpec)
	data := renderTestDataScope(t, m, []string{"S"})
	if !strings.Contains(data, "| 2 | 2-a | 大きさが21 | 21 |") {
		t.Errorf("範囲の1つ外の値の行が無い:\n%s", data)
	}
}

const overOnlySpec = `
actor 利用者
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
