package model

import (
	"strings"
	"testing"
)

// given で受け取る entity に、create も external も無ければエラー。external は、entity の中か state の値の中に書く。
// given で受け取らない entity は、エラーにしない
func TestGivenEntityNeedsRecords(t *testing.T) {
	src := `
actor u
shape n { fail 通信エラー not applied }
system S as n {
  entity 会員 { DECL }
  entity 記録 {}
  entry 調べる query by u {
    given 会員: 会員 "会員"
    result ある
  }
  BODY
}
usecase c by u { from S.調べる { scenario 調べる } }
`
	for _, c := range []struct {
		name, decl, body string
		rejected         bool
	}{
		{"どちらも無い", "", "", true},
		{"entityのexternal", `external "別の仕様で作る"`, "", false},
		{"stateの値のexternal", `state 状態: 有効 | 停止 { external "運営者が止める" }`, "", false},
		{"createがある", "", `entry 作る command by u { create 会員: 会員 "新しい会員" result 作成した }`, false},
	} {
		s := strings.Replace(strings.Replace(src, "DECL", c.decl, 1), "BODY", strings.Replace(c.body, `" result`, "\"\n    result", 1), 1)
		rejected := false
		for _, d := range build(t, s) {
			if strings.Contains(d.Msg, `given "会員" reads entity "会員", but no record of it can exist`) {
				rejected = true
			}
			if strings.Contains(d.Msg, `entity "記録"`) {
				t.Errorf("%s: given で受け取らない entity を知らせた: %s", c.name, d.Msg)
			}
		}
		if rejected != c.rejected {
			t.Errorf("%s: rejected=%v, want %v", c.name, rejected, c.rejected)
		}
	}
}
