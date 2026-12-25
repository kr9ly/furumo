package model

import (
	"strings"
	"testing"
)

// decisionの宣言と、呼び出しの名前の解決、受けていない結果の検査。
func TestDecisionResolve(t *testing.T) {
	const head = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 予約 { state 状況: 仮 | 確定 }
  decision 空きを確かめる() {
    describe "部屋数と予約数から、空きがあるかを確かめる"
    result 空いている
    fail 満室
  }
`
	entry := func(call string) string {
		return head + `  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
` + call + `
    }
  }
}
`
	}
	cases := []struct {
		name, src string
		want      []string
	}{
		{"全部の結果を受ける", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }`), nil},
		{"受けていない結果", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
      }`), []string{`call 空きを確かめる() does not handle the fail "満室"`}},
		{"無い結果を受ける", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
        when fail 休館 { fail 休館 }
      }`), []string{`call 空きを確かめる() handles "休館". the callee does not return this`}},
		{"引数", entry(`      call 空きを確かめる(予約) {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }`), []string{`decision "空きを確かめる" takes 0 argument(s). 1 given`}},
		{"when cancel", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
        when cancel { }
      }`), []string{`a call of decision "空きを確かめる" cannot be cancelled`}},
		{"policy", head + `  policy 満室なら { when fail 満室 { fail 満室 } }
  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
      call 空きを確かめる() {
        policy 満室なら
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
      }
    }
  }
}
`, []string{`a call of decision "空きを確かめる" cannot use a policy`}},
		{"同じ名前のprocess", head + `  process 空きを確かめる() { result 空いている }
}
`, []string{`process or decision`}},
		{"結果が1つ", `shape 中 { }
system サーバー as 中 {
  decision 決める() { result はい }
}
`, []string{`decision "決める" lists 1 outcome(s). a decision lists two or more results and fails that it chooses between`}},
		{"同じ結果を2つ", `shape 中 { }
system サーバー as 中 {
  decision 決める() {
    result はい
    result はい
    fail いいえ
  }
}
`, []string{`decision "決める" lists "はい" twice`}},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		for _, want := range c.want {
			if !strings.Contains(all, want) {
				t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, want, all)
			}
		}
		if len(c.want) == 0 && all != "" {
			t.Errorf("%s: 報告がある:\n%s", c.name, all)
		}
	}
}
