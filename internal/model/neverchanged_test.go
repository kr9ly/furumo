package model

import (
	"strings"
	"testing"
)

func TestNeverChangedWarning(t *testing.T) {
	const base = `actor 利用者
shape 越し { fail 届かない not applied }
system サーバー as 越し {
  entity 会員 { external "別の画面で作る"; references グループ: グループ [*] "グループ" }
  entity グループ { external "別の画面で作る" }
  entity 記録 {
    references 会員: 会員 [1] "会員"
    ITEMS
  }
  entry 作る command by 利用者 {
    given 会員: 会員 "会員"
    given グループ: グループ "グループ"
    create 記録: 記録 "記録" { 会員 = 会員 INIT }
    AFTER
    result 作った
  }
  OTHER
}
`
	cases := []struct {
		name, items, init, after, other, values string
		want                                    bool
	}{
		{name: "作るだけ", want: true},
		{name: "消す", other: `entry 消す command by 利用者 { given 記録: 記録 "記録"; delete 記録; result 消した }`},
		{name: "関連端の付け替え", other: `entry 移す command by 利用者 { given 記録: 記録 "記録"; given 先: 会員 "移す先"; move 記録.会員: others to 先; result 移した }`},
		{name: "指された側の add は数えない", other: `entry 足す command by 利用者 { given 会員: 会員 "会員"; given 先: グループ "先"; when any 会員.グループ is 先 { fail 追加済み } when none 会員.グループ is 先 { add 先 to 会員.グループ; result 足した } }`, want: true},
		{name: "state の遷移", items: `state 進み: 新 { describe "新" } | 旧 { describe "旧" }`, init: `; 進み = 新`, after: `move 記録.進み: 新 to 旧`},
		{name: "state の値の警告があれば重ねない", items: `state 進み: 新 { describe "新" }`, init: `; 進み = 新`},
		{name: "理由を書いても知らせる", items: `@note "作ったら変えない"`, want: true},
		{name: "after で項目を変える", other: `entry 数える command by 利用者 { given 記録: 記録 "記録"; result 数えた }`,
			values: `values 数える { item 回数: int 0.. of サーバー.記録 { describe "回数"; example 1 }
  after サーバー.数える is 数えた { 回数 to 回数 + 1 } }`},
		{name: "作る操作の after は初期値", want: true,
			values: `values 数える { item 回数: int 0.. of サーバー.記録 { describe "回数"; example 1 }
  after サーバー.作る is 作った { 記録.回数 to 1 } }`},
		{name: "作る操作の after でも、前からあるレコードに書けば変える", items: "", other: "",
			after: "", values: `values 数える { item 回数: int 0.. of サーバー.グループ { describe "回数"; example 1 }
  after サーバー.作る is 作った { グループ.回数 to グループ.回数 + 1 } }`, want: true},
	}
	for _, c := range cases {
		src := strings.NewReplacer("ITEMS", c.items, "INIT", c.init, "AFTER", c.after, "OTHER", c.other).Replace(base) + c.values
		got := false
		for _, d := range buildAll(t, src) {
			if !d.Note {
				t.Fatalf("%s: %s", c.name, d.Error())
			}
			if strings.Contains(d.Msg, `is created, but no operation changes or deletes it`) {
				got = true
				if c.name == "理由を書いても知らせる" && len(d.Annotations) != 1 {
					t.Errorf("%s: annotations = %d", c.name, len(d.Annotations))
				}
			}
		}
		if got != c.want {
			t.Errorf("%s: warned = %v, want %v", c.name, got, c.want)
		}
	}
}
