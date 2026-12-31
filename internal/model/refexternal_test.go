package model

import (
	"strings"
	"testing"
)

// 関連端の external は、entity に external がある [0..1] の関連端にだけ書ける。
func TestReferenceExternalErrors(t *testing.T) {
	cases := []struct{ name, decl, want string }{
		{"entityにexternalが無い", `entity 端末 { references 鍵: 鍵 [0..1] "鍵" { external "理由" } } entity 鍵 { external "理由" }`,
			`external on reference "鍵" needs external in entity "端末"`},
		{"多重度1", `entity 端末 { external "理由" references 鍵: 鍵 [1] "鍵" { external "理由" } } entity 鍵 { external "理由" }`,
			`external cannot be written on a [1] reference`},
		{"逆方向", `entity 端末 { external "理由" references 鍵: 鍵 [0..1] "鍵" } entity 鍵 { external "理由" references 端末: 端末 [*] inverse 鍵 "端末" { external "理由" } }`,
			`external cannot be written on an inverse reference`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, "shape s { } system A as s { "+strings.ReplaceAll(c.decl, " references", "\n references")+" }") {
			msgs = append(msgs, d.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

// external を宣言しない [0..1] の関連端は、指す先が無い状態で始まる。宣言すれば、指している状態でも始まる。
// 置き場の結果は、宣言の有無で使い回さない。
func TestReferenceExternalStart(t *testing.T) {
	src := func(block string) map[string]string {
		return map[string]string{"a.furumospec": `actor 利用者
shape 遠い { }
system サーバー as 遠い {
  entity 鍵 { external "鍵は外で作る" }
  entity 端末 {
    external "端末は外で作る"
    references 鍵: 鍵 [0..1] "鍵"` + block + `
    state 状態: 未登録 | 登録済み
  }
  entry 登録する command(端末: 端末, 鍵: 鍵) by 利用者 {
    when 端末.状態 is 未登録 {
      move 端末.鍵: null to 鍵
      move 端末.状態: 未登録 to 登録済み
      result 登録した
    }
    when 端末.状態 is 登録済み { result 登録した }
  }
}
`}
	}
	defer VerifyCache(true)
	verifyCache = false
	cacheStore = &memoryStore{}
	const want = `"端末.鍵" may be`
	if got, _, _ := cacheRun(t, src("")); strings.Contains(got, want) {
		t.Errorf("宣言しない関連端が、何かを指して始まる:\n%s", got)
	}
	got, hits, _ := cacheRun(t, src(` { external "外で割り当てる" }`))
	if !strings.Contains(got, want) || hits != 0 {
		t.Errorf("宣言した関連端: hits=%d\n%s", hits, got)
	}
}
