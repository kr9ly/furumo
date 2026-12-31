package model

import (
	"strings"
	"testing"
)

// when の抜けと重なりの文は、レコードの有無を furumospec の書き方（is null、is not null）で言う。
// 内部の state と値の名前は出さない
func TestWhenMessagesSayNull(t *testing.T) {
	src := `
actor u
shape n { fail 通信エラー not applied }
system S as n {
  entity 予約 { external "別の仕様で作る" }
  entry 調べる query by u {
    given 予約: 予約 [0..1] "予約"
    WHENS
  }
}
usecase c by u { from S.調べる { scenario 調べる } }
`
	for _, c := range []struct{ name, whens, want string }{
		{"抜け", "when 予約 is not null { result ある }", `no when matches this combination: "予約" is null.`},
		{"重なり", "when 予約 is null { result 無い }\n    when 予約 is null { result 無い }\n    when 予約 is not null { result ある }", `this when matches the same combination as the when at line 8: "予約" is null`},
	} {
		found := false
		for _, d := range build(t, strings.Replace(src, "WHENS", c.whens, 1)) {
			found = found || strings.Contains(d.Msg, c.want)
			if strings.Contains(d.Msg, "\a") {
				t.Errorf("%s: 内部の名前が出ている: %q", c.name, d.Msg)
			}
		}
		if !found {
			t.Errorf("%s: %q を含むエラーが無い", c.name, c.want)
		}
	}
}
