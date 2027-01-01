package model

import (
	"strings"
	"testing"
)

// 経路が読んだ state の値（予約が無い）で、assume が件数を0に決める。判断の条件（件数が2以上）は、その値と両立しないので、
// テストケースに「実行不可能」を付ける。理由の文に、state の値も書く。
func TestUnreachableWithStateValue(t *testing.T) {
	doc := renderScoped(t, unreachStateSpec, "サーバー", (*Model).testsDoc)
	if !strings.Contains(doc, "実行不可能（「予約が無い」と「件数が2以上」は両立しない）") {
		t.Errorf("state の値と両立しない判断の条件に、実行不可能が付いていない:\n%s", doc)
	}
}

const unreachStateSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない"; state 有無: 無い { describe "予約が無い" } | 有る { describe "予約がある"; external "予約する" } }
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 上限 }
  entry 予約する command by 窓口 { describe "予約する"; given 会員: 会員 "会員"
    call 確かめる() { when result よい { } when fail 上限 { fail 上限 } }
    when 会員.有無 is 無い { result 最初 }
    when 会員.有無 is 有る { result 追加 } }
}
item 件数: int 0..5 of サーバー.会員 { describe "件数"; example 2 }
assume 会員.有無 is 無い implies 件数 is 0
values 件数 {
  サーバー.確かめる is よい when 件数 >= 2
  サーバー.確かめる is 上限 when 件数 < 2
}
usecase 予約 { from サーバー.予約する { case サーバー.確かめる is よい { scenario できる } case サーバー.確かめる is 上限 { scenario 断る } } }
`
