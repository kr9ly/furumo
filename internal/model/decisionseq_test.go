package model

import (
	"strings"
	"testing"
)

// サーバーは、予約を取り消すときに、最後の1件かを判断する（件数が2以上なら「まだ残る」、1なら「最後」）。
// 2つのシナリオの違いは、判断の結果だけ。
const decisionSeqSrc = `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない"; state 有無: 有る { describe "予約がある" } | 無い { describe "予約が無い" } }
  decision 最後か() { describe "最後の1件か"; result まだ残る; result 最後 }
  entry 取り消す command by 窓口 { describe "取り消す"; given 会員: 会員 "会員"
    call 最後か() { when result まだ残る { } when result 最後 { move 会員.有無: 有る | 無い to 無い } }
    result 取り消した }
}
values 件数 {
  item 件数: int 1..5 of サーバー.会員 { describe "件数"; example 1 }
  サーバー.最後か is まだ残る when 件数 >= 2
  サーバー.最後か is 最後 when 件数 is 1
}
usecase 取り消す { from サーバー.取り消す { case サーバー.最後か is まだ残る { scenario 残る } case サーバー.最後か is 最後 { scenario 最後 } } }
`

// 判断の結果を、シーケンス図の条件の箱にする。文は、値の層がその結果に書く条件の文。前は描かず、2つのシナリオの図が同じだった。
func TestDecisionSequenceBox(t *testing.T) {
	seq := renderDoc(buildSrc(t, decisionSeqSrc), "sequences")
	for _, want := range []string{
		"#### 1.1.1. 残る\n\n1. サーバーで取り消す。結果: 「取り消した」\n   - サーバーの側: 条件: 件数が2以上",
		"#### 1.1.2. 最後\n\n1. サーバーで取り消す。結果: 「取り消した」\n   - サーバーの側: 条件: 件数が1",
	} {
		if !strings.Contains(seq, want) {
			t.Errorf("%q が無い:\n%s", want, seq)
		}
	}
}
