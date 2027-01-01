package model

import (
	"fmt"
	"strings"
	"testing"
)

// flow.go と existflow.go の文のうち、ほかのテストが見ていないもの。
func TestFlowMessages(t *testing.T) {
	// 同じ entity の given が多くて、状態遷移グラフも作らない形
	givens, moves := "", ""
	for i := range 12 {
		givens += fmt.Sprintf("    given m%d: 会員 \"m%d\"\n", i, i)
		if i > 0 {
			moves += fmt.Sprintf("    move m%d.状態: 有効 | 停止 to 停止\n", i)
		}
	}
	states, whens := "", ""
	for i := range 10 {
		states += fmt.Sprintf("    state s%d: a | b | c\n", i)
		whens += fmt.Sprintf("    when 箱.s%d is a { }\n    when 箱.s%d is b | c { }\n", i, i)
	}
	const member = "  entity 会員 { external \"外で登録する\"\n    state 状態: 有効 | 停止 }\n"
	const optional = "    given 会員: 会員 [0..1] \"会員\"\n"
	const grouped = "  entity 組 { external \"外で登録する\"\n    state s: a | b }\n  entity 会員 { external \"外で登録する\"\n    state 状態: 有効 | 停止\n    references 組: 組 [%s] \"入っている組\" }\n"
	spec := func(decls, body string) string {
		return "actor 人\nshape 中 { }\nsystem 外 as 中 { operation 呼ぶ command { result 済み } }\nsystem サーバー as 中 {\n" + decls +
			"  entry 作る command by 人 {\n    describe \"作る\"\n" + body + "    result 済み\n  }\n" +
			"}\n"
	}
	start := func(call, ref string) string {
		return spec(fmt.Sprintf(grouped, "0..1"), "    given 組: 組 \"組\"\n"+givens+"    move m0.状態: 有効 to 停止\n"+call+ref+moves)
	}
	for _, c := range []struct{ name, src, want string }{
		{"確かめずに消す", spec(member, optional+"    delete 会員\n"), `"会員" may be missing at this point, and this statement deletes it`},
		{"確かめずに読む", spec(member, optional+"    when 会員.状態 is 有効 { }\n    when 会員.状態 is 停止 { }\n"), `"会員" may be missing at this point, and "会員.状態" reads that record`},
		{"多重度1の関連端を決めずに作る", spec(fmt.Sprintf(grouped, "1"), optional+"    when 会員 is null { create 会員 { 状態 = 有効 } }\n    when 会員 is not null { }\n"), `"会員.組" has multiplicity 1, but the created record "会員" does not point at a record`},
		{"call selfの繰り返し", spec(member+"  process 切り替える(会員: 会員) {\n    describe \"切り替える\"\n    when 会員.状態 is 有効 { move 会員.状態: 有効 to 停止; call self }\n    when 会員.状態 is 停止 { move 会員.状態: 停止 to 有効; call self }\n  }\n", "    given 会員: 会員 \"会員\"\n    call 切り替える(会員)\n"), `repeating call self has a path back to the same state: "会員.状態" is`},
		{"call selfの繰り返しで、並べる値が無い", spec(member+"  process 切り替える() {\n    describe \"切り替える\"\n    when 会員.状態 is 有効 { move 会員.状態: 有効 to 停止; call self }\n    when 会員.状態 is 停止 { move 会員.状態: 停止 to 有効; call self }\n  }\n", "    given 会員: 会員 \"会員\"\n    call 切り替える()\n"), `repeating call self has a path back to the same state. the condition`},
		{"同じentityのgivenが多い", spec(member, givens+moves), "there are too many givens of the same entity"},
		{"値の組み合わせが多い", spec("  entity 箱 { external \"外で登録する\"\n"+states+"  }\n", "    given 箱: 箱 \"箱\"\n"+whens), "there are too many state combinations, so flow analysis for this trigger was skipped"},
		{"始まりから読む食い違い", start("", "    move m0.組: null to 組\n"), `"m0.状態" may be "停止" at this point, which is not written as a source value. this is read from the start of サーバー.作る, where nothing in its while or when rules it out. if it cannot happen, write`},
		{"始まりから読む食い違いで、除き方が添えてある", start("    call 外.呼ぶ() { when result 済み { } }\n", "    move m0.組: 組 to null\n"), `or "when m0.組 is 組" to split. this is read from the start of サーバー.作る, where nothing in its while or when rules it out`},
	} {
		if got := fromCondMsgs(t, c.src); !strings.Contains(got, c.want) {
			t.Errorf("%s: %s", c.name, got)
		}
	}
}
