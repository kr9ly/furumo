package model

import (
	"strings"
	"testing"
)

func TestCreateOfRecordThatMayExist(t *testing.T) {
	const head = `actor 人
shape 中 { }
system 外 as 中 { operation 呼ぶ command { result 済み } }
system サーバー as 中 {
  entity 会員 { external "外で登録する"
    state 状態: 有効 | 停止 }
  entry 作る command by 人 {
    describe "作る"
    given 会員: 会員 [0..1] "会員"
`
	const tail = `    result 済み
  }
}
`
	const want = `"会員" may already exist at this point, and this statement creates it`
	for _, c := range []struct {
		name, body string
		error      bool
	}{
		{"確かめない", "    create 会員 { 状態 = 有効 }\n", true},
		{"2回続けて作る", "    when 会員 is null { create 会員 { 状態 = 有効 } }\n    create 会員 { 状態 = 有効 }\n", true},
		{"ある分岐で作る", "    when 会員 is not null { create 会員 { 状態 = 有効 } }\n    when 会員 is null { }\n", true},
		{"呼び出しのあとで確かめずに作る", "    call 外.呼ぶ() { when result 済み { } }\n    create 会員 { 状態 = 有効 }\n", true},
		{"確かめてから呼び出して、確かめ直さずに作る", "    when 会員 is null {\n      call 外.呼ぶ() { when result 済み { } }\n      create 会員 { 状態 = 有効 }\n    }\n    when 会員 is not null { }\n", true},
		{"呼び出しのあとで確かめ直して作る", "    call 外.呼ぶ() { when result 済み { } }\n    when 会員 is null { create 会員 { 状態 = 有効 } }\n    when 会員 is not null { }\n", false},
		{"無い分岐で作る", "    when 会員 is null { create 会員 { 状態 = 有効 } }\n    when 会員 is not null { }\n", false},
	} {
		got := fromCondMsgs(t, head+c.body+tail)
		if found := strings.Contains(got, want); found != c.error {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}
