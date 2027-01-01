package model

import (
	"strings"
	"testing"
)

// 一覧の中の日付の比べ方は、日付の言い方で書く（「今日の1日前」「今日以後」）。前は、数の言い方（「今日より1小さい」「今日以上」）だった。
func TestListDateWording(t *testing.T) {
	m := loadRefundWith(t, listDateSpec)
	data := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(data, "用意できた予約に、最後の日が今日の1日前の用意できた予約が1件以上ある") {
		t.Errorf("一覧の中の日付の境界値の文が違う:\n%s", data)
	}
	doc := renderTestDesign(t, m, []string{"サーバー"})
	for _, want := range []string{"用意できた予約に、最後の日が今日より前の用意できた予約が1件も無い", "用意できた予約に、最後の日が今日より前の用意できた予約が1件以上ある"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const listDateSpec = `
shape 中 { }
system 外 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 探す() { result 無かった; result 有った }
  entry 取り消す command by 外 { given 会員: 会員 "会員"
    call 探す() { when result 無かった { result 期限切れは無かった } when result 有った { result 期限切れを取り消した } } }
}
values 期限 {
  item 今日: date of environment { example 2027-01-15 }
  item 用意できた予約: many 0..5 of サーバー.会員 {
    item 最後の日: date { example 2027-01-20 }
    example count 1
  }
  サーバー.探す is 無かった when all 用意できた予約.最後の日 >= 今日
  サーバー.探す is 有った when any 用意できた予約.最後の日 < 今日
}
usecase 取り消す { from サーバー.取り消す { case サーバー.探す is 無かった { scenario 無い } case サーバー.探す is 有った { scenario 有る } } }
`
