package model

import (
	"strings"
	"testing"
)

// チャージの金額は、入れる値の範囲（1000から50000）の外を、範囲外の分岐で受ける。チャージしたあとの残高には上限がある。
const chargeLimitSpec = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 会員 { }
  decision チャージ可否を判定する() {
    describe "チャージしたあとの残高が上限を超えないかを確かめる"
    result チャージ可
    fail 金額が範囲外
    fail 残高の上限超過
  }
  entry チャージする command by 呼ぶ側 {
    given 会員: 会員 "チャージする会員"
    call チャージ可否を判定する() {
      when result チャージ可 { result チャージ完了 }
      when fail 金額が範囲外 { fail 金額が範囲外 }
      when fail 残高の上限超過 { fail 残高の上限超過 }
    }
  }
}
usecase チャージする {
  from サーバー.チャージする {
    case サーバー.チャージ可否を判定する is チャージ可 { scenario チャージする }
    case サーバー.チャージ可否を判定する is 金額が範囲外 { scenario 範囲外の金額はチャージできない }
    case サーバー.チャージ可否を判定する is 残高の上限超過 { scenario 上限を超えるとチャージできない }
  }
}
values チャージ {
  item 残高: int 0.. of サーバー.会員 { example 30000 }
  item チャージ金額: int 1000..50000 by 呼ぶ側 { example 10000 }
  サーバー.チャージ可否を判定する is 金額が範囲外 when チャージ金額 < 1000 or チャージ金額 > 50000
  サーバー.チャージ可否を判定する is 残高の上限超過 when 残高 + チャージ金額 > 100000
  サーバー.チャージ可否を判定する is チャージ可 when チャージ金額 >= 1000 and チャージ金額 <= 50000 and 残高 + チャージ金額 <= 100000
  priority サーバー.チャージ可否を判定する: 金額が範囲外, 残高の上限超過
  after サーバー.チャージする is チャージ完了 { 残高 to 残高 + チャージ金額 }
}
`

// priority の2つの条件を両方満たす行は、範囲の中では経路の条件が成り立たないテストケース（範囲外の分岐）でも、
// 範囲の1つ外の値で、経路の条件と後ろの条件を両方満たす。計算のつながりの中の値も、範囲の1つ外の値で計算する。
func TestPrioRowOutsideRange(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, chargeLimitSpec), []string{"サーバー"})
	want := "| 2 | 2-a | チャージ金額が999以下。または、チャージ金額が50001以上。残高にチャージ金額を足した数が、100000より大きい | 99002 | 999 | - |"
	if !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}
