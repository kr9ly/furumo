package model

import (
	"strings"
	"testing"
)

const two = `system A as 端末の中 { entity 品 { external "この題材の操作では作らない"; state 状況: 無い | ある }
	on 入れる by 利用者 { given c: 品 "入れる品"; when c.状況 is 無い { move c.状況: 無い to ある }; when c.状況 is ある { ignore } }
	on x by 利用者 {
	given a: 品 "1つ目"
	given b: 品 "2つ目"
`

func TestIdentityFindings(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"同じ1件の場合を報告に付ける", two + `when a.状況 is 無い or b.状況 is 無い { ignore }
			when a.状況 is ある and b.状況 is ある {
				move a.状況: ある to 無い
				move b.状況: ある to 無い } } }`,
			`"b.状況" may be "無い" at this point, which is not written as a source value. when "a" and "b" are the same instance`},
		{"片方だけの分岐", two + `when a is b { ignore } } }`,
			`no when matches this combination: "a" and "b" are different instance`},
		{"重複する分岐", two + `when a is b { ignore }
			when b is a { ignore }
			when a is not b { ignore } } }`,
			`this when matches the same combination as the when at line 23: "a" and "b" are same instance`},
		{"stateにis notは書けない", two + `when a.状況 is not ある { ignore } } }`,
			`"is not" can only be written between givens`},
		{"別のentityとの比較", `system A as 端末の中 { entity 箱 { state 中身: 空 | 有り }
			on x by 利用者 { given a: 倉庫.在庫 "1つ目"
				given c: 箱 "箱"
				when a is c { ignore }
				when a is not c { ignore } } }`,
			`"a" and "c" are different entities`},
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

func TestIdentityPasses(t *testing.T) {
	cases := map[string]string{
		"同じ1件の場合を分けて書く": two + `when a.状況 is 無い or b.状況 is 無い { ignore }
			when a.状況 is ある and b.状況 is ある {
				when a is b { move a.状況: ある to 無い }
				when b is not a {
					move a.状況: ある to 無い
					move b.状況: ある to 無い } } } }`,
		"同じ1件にならないと仮定する": two + `when a is b { never "別の在庫を指定する" }
			when a is not b {
				when a.状況 is 無い or b.状況 is 無い { ignore }
				when a.状況 is ある and b.状況 is ある {
					move a.状況: ある to 無い
					move b.状況: ある to 無い } } } }`,
		"processの引数で比べる": `system A as 端末の中 { screen S {
			process 比べる(x: 倉庫.在庫, y: 倉庫.在庫) {
				when x is y { }
				when x is not y { } }
			on x by 利用者 { given a: 倉庫.在庫 "1つ目"
				given b: 倉庫.在庫 "2つ目"
				call 比べる(a, b) } } }`,
		"caseで区別する": two + `when a is b { ignore }
			when a is not b { ignore } } }
			usecase U { from A.x
				case a is b { scenario 同じ }
				case a is not b { scenario 別 } }`,
	}
	for name, src := range cases {
		for _, d := range build(t, world+src) {
			t.Errorf("%s: %v", name, d)
		}
	}
}
