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

// external を宣言した [*] の関連端は、空でも、含んでいても始まる。宣言しなければ、空で始まる。「subsets」の相手も
// 宣言した関連端なら、相手に含まれるレコードだけを指して始まる。
func TestReferenceExternalSet(t *testing.T) {
	src := func(groups, main, check string) string {
		return `actor 利用者
shape 遠い { }
system サーバー as 遠い {
  entity グループ { external "外で作る" }
  entity 会員 {
    external "外で作る"
    references グループ: グループ [*] "グループ"` + groups + `
    references 主: グループ [0..1] subsets グループ "主なグループ"` + main + `
    state 状況: 前 | 後
  }
  entry 調べる command(会員: 会員, グループ: グループ) by 利用者 {
    move 会員.状況: 前 | 後 to 後
` + check + `
  }
}
`
	}
	const ext = ` { external "外で決める" }`
	const some = `    when any 会員.グループ { never "含まない" }
    when none 会員.グループ { result 調べた }`
	const sub = `    when 会員.主 is null { result 調べた }
    when 会員.主 is not null {
      when none 会員.グループ { never "主なグループは、グループに含まれる" }
      when any 会員.グループ { result 調べた }
    }`
	run := func(s string) string {
		var msgs []string
		for _, d := range build(t, s) {
			msgs = append(msgs, d.Msg)
		}
		return strings.Join(msgs, "\n")
	}
	if got := run(src("", "", some)); strings.Contains(got, "never") {
		t.Errorf("宣言しない [*] が、空でなく始まる:\n%s", got)
	}
	if got := run(src(ext, "", some)); !strings.Contains(got, "never") {
		t.Errorf("宣言した [*] が、空でだけ始まる:\n%s", got)
	}
	if got := run(src(ext, ext, sub)); got != "" {
		t.Errorf("相手に無いレコードを指して始まる:\n%s", got)
	}
}
