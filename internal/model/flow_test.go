package model

import (
	"strings"
	"testing"
)

func TestFlowFindings(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"遷移元に無い値", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p | q { move s: p to r }
				when s is r { ignore } }
			on y by 利用者 { when s is p { move s: p to q }
				when s is q | r { ignore } } } }`, `"s" may be "q" at this point, which is not written as a source value. it happens when A.S.x starts in this state: "A.S.s" is "q"`},
		{"前の文で変わった値", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p { move s: p to q
					move s: p to r }
				when s is q | r { ignore } } } }`, `"s" may be "q" at this point`},
		{"存在しない入れ子のstate", `system A as 端末の中 { screen S { state s: p | q { state u: a | b }
			on x by 利用者 { move u: a | b to a } } }`, `"u" may not exist at this point. "s" may not be "q"`},
		{"到達しないwhen", `system A as 端末の中 { screen S { state s: p | q
			on x by 利用者 { when s is p { move s: p to q
					when s is p { ignore }
					when s is q { ignore } }
				when s is q { ignore } } } }`, "this when is unreachable"},
		{"ならない遷移元", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p { move s: p | q to r }
				when s is q | r { ignore } } } }`, `the source value "q" cannot occur at this point`},
		{"呼び出し先の遷移元", `system A as 端末の中 { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			call 倉庫.引き当てる(在庫) { when result 引き当てた { }
				when fail 在庫が無い { } when fail 届かない { } when fail 成否不明 { } } } }`,
			`in the callee's move (a.furumospec:13), "在庫.状況" may be "無い" at this point`},
		{"動いたかもしれないfailのあとの再実行", `system A as 端末の中 { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			when 在庫.状況 is 無い { ignore }
			when 在庫.状況 is ある {
				call 試す {
					call 倉庫.引き当てる(在庫) { when result 引き当てた { }
						when fail 在庫が無い { } when fail 届かない { }
						when fail 成否不明 {
							call 倉庫.引き当てる(在庫) { when result 引き当てた { }
								when fail 在庫が無い { } when fail 届かない { } when fail 成否不明 { } }
						} }
				} } } }`, `a.furumospec:25: in the callee's move (a.furumospec:13), "在庫.状況" may be "無い" at this point`},
		{"循環", `system A as 端末の中 { screen S { state s: p | q
			process f() { when s is p { move s: p to q
					call self }
				when s is q { move s: q to p
					call self } }
			on x by 利用者 { call f() } } }`, "repeating call self has a path back to the same state"},
		{"入れ子のscreenのトリガーは、親の値の中でだけ発生する", `system A as 端末の中 { screen 親 {
			state ページ: 一 { screen 子 } | 二 }
			screen 子 { on x by 利用者 {
				when ページ is 一 { ignore }
				when ページ is 二 { ignore } } } }`, "a.furumospec:22: warning: this when is unreachable"},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, world+c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

func TestFlowPasses(t *testing.T) {
	cases := map[string]string{
		// トリガーの始まりの食い違いは、状態のグラフで確かめてから報告する。qに1度も着かなければ、報告しない。
		"着かない値は遷移元に書かなくてよい": `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p | q { move s: p to r }
				when s is r { ignore } } } }`,
		"前の文の遷移を追う": `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p { move s: p to q
					move s: q to r }
				when s is q | r { ignore } } } }`,
		"入る入れ子のstate": `system A as 端末の中 { screen S { state s: p | q { state u: a | b }
			on x by 利用者 { when s is q { ignore }
				when s is p { move s: p to q { u = b }
					move u: b to a } } } }`,
		"failのブロックで終わる": `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is q | r { ignore }
				when s is p { move s: p to q
					call 確かめる { when result 良い { }
						when fail 駄目 { move s: q to r } }
					move s: q to p } } } }`,
		"呼び出し先の変化を追う": `system A as 端末の中 { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			when 在庫.状況 is 無い { ignore }
			when 在庫.状況 is ある {
				call 倉庫.引き当てる(在庫) { when result 引き当てた {
						when 在庫.状況 is 無い { ignore }
						when 在庫.状況 is ある { never "引き適用したあとは無い" } }
					when fail 在庫が無い { } when fail 届かない { } when fail 成否不明 { } } } } }`,
		"進むcall self": `system A as 端末の中 { screen S { state s: p | q | r
			process f() { when s is p { move s: p to q
					call self }
				when s is q { move s: q to r
					call self }
				when s is r { } }
			on x by 利用者 { call f() } } }`,
		"親のstateと入れ子のstateを混ぜた分岐": `system A as 端末の中 { screen S { state s: p | q { state u: a | b }
			on x by 利用者 { when s is p { ignore }
				when s is q and u is a { ignore }
				when s is q and u is b { ignore } } } }`,
	}
	for name, src := range cases {
		for _, d := range build(t, world+src) {
			t.Errorf("%s: %v", name, d)
		}
	}
}

func TestEdgeFindings(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"入る遷移の無い値", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p { move s: p to q }
				when s is q | r { ignore } } } }`, `a.furumospec:18: warning: "s" has no incoming transition into "r", and no external either`},
		{"manyの最初の値", `system A as 端末の中 { entity 箱 { many 中身 { state 状態: 仮 | 確定 } }
			on x by 利用者 { given 箱: 箱 "箱"
				move all 箱.中身.状態: 仮 to 確定 } }`, `many "状態" has no incoming transition into "仮", and no external either. this value cannot have children`},
		{"出る遷移の無い値", `system A as 端末の中 { screen S { state s: p | q
			on x by 利用者 { when s is p { move s: p to q }
				when s is q { ignore } } } }`, `a.furumospec:18: warning: "s" has no outgoing transition from "q"`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range buildAll(t, world+c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

func TestEdgePasses(t *testing.T) {
	cases := map[string]string{
		"externalの値": `system A as 端末の中 { screen S { state s: p | q { external "外で変わる" } | r { external "外で変わる" }
			on x by 利用者 { when s is p | q | r { ignore } } } }`,
		"値を指定して入る入れ子のstate": `system A as 端末の中 { screen S { state s: p | q { state u: a | b }
			on x by 利用者 { when s is p { move s: p to q { u = b } }
				when s is q { move s: q to p } } } }`,
		"親の値から出られる入れ子のstate": `system A as 端末の中 { screen S { state s: p | q { state u: a | b }
			on x by 利用者 { when s is p { move s: p to q }
				when s is q and u is a { move u: a to b }
				when s is q and u is b { move s: q to p } } } }`,
	}
	for name, src := range cases {
		for _, d := range buildAll(t, world+src) {
			if (strings.Contains(d.Msg, `"s" has no`) || strings.Contains(d.Msg, `"u" has no`)) && !strings.Contains(d.Msg, "what is visible during this value is not decided") {
				t.Errorf("%s: %v", name, d)
			}
		}
	}
}
