package model

import (
	"strings"
	"testing"
)

// not appliedと宣言したfailを、変更のあとに書くと、エラー。txで取り消した変更と、maybe appliedのfailは、対象でない。
func TestFailNotAppliedAfterChange(t *testing.T) {
	const head = `actor 利用者
shape 遠い { fail 条件不足 not applied
  fail 不明 maybe applied }
system 店 as 遠い {
  entity 申請 {
    external "別で登録する"
    state 受付: 未受付 | 受付済み
  }
  entry 申請する command by 利用者 {
    given 申請: 申請 "申請"
`
	const move = "move 申請.受付: 未受付 | 受付済み to 受付済み\n"
	cases := map[string]struct {
		body string
		want bool
	}{
		"変更のあと":      {move + "fail 条件不足 }", true},
		"変更の前":       {"fail 条件不足 }", false},
		"maybe":      {move + "fail 不明 }", false},
		"txで取り消す":    {"tx {\n" + move + "fail 条件不足 }\n }", false},
		"processの変更": {"call 受け付ける(申請) { when result した { fail 条件不足 } } }\n process 受け付ける(申請: 申請) { " + move + "result した }", true},
	}
	for name, c := range cases {
		var msgs []string
		for _, d := range build(t, head+c.body+"\n}\n") {
			msgs = append(msgs, d.Msg)
		}
		got := strings.Join(msgs, "\n")
		if strings.Contains(got, "is declared not applied") != c.want {
			t.Errorf("%s: エラー=%v。報告:\n%s", name, !c.want, got)
		}
	}
}
