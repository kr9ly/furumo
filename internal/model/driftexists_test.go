package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const driftExistsSpec = `actor 人
shape 中 { }
system サーバー as 中 {
  entity 会員 {
    state 状態: 有効 | 停止
  }
  entry 止める command by 人 {
    given 会員: 会員 "対象の会員"
    when 会員.状態 is 停止 { fail 停止中 }
    when 会員.状態 is 有効 {
      move 会員.状態: 有効 to 停止
      result 済み
    }
  }
}
`

func entryHash(t *testing.T, src, name string) string {
	t.Helper()
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
		if it.Name == name {
			return it.Hash
		}
	}
	t.Fatalf("%s が無い", name)
	return ""
}

// モデルが足す存在の確認は、entry のハッシュに入れない。書く側が書いた条件と、given の受け取り方は入る。
func TestDriftHashExistence(t *testing.T) {
	const name = "サーバー.止める"
	external := strings.Replace(driftExistsSpec, "entity 会員 {", "entity 会員 {\n    external \"外で登録する\"", 1)
	base := entryHash(t, driftExistsSpec, name)
	if got := entryHash(t, external, name); got != base {
		t.Errorf("external を足すとハッシュが変わる: %s と %s", base, got)
	}
	given := `given 会員: 会員 "対象の会員"`
	for label, src := range map[string]string{
		"createを足す": strings.Replace(external, "result 済み", "create 控え: 会員 \"控え\" { 状態 = 停止 }\n      result 済み", 1),
		"deleteを足す": strings.Replace(external, "result 済み", "delete 会員\n      result 済み", 1),
		"[0..1]にする": strings.Replace(external, given, "given 会員: 会員 [0..1] \"対象の会員\"\n    when 会員 is null { fail 会員なし }", 1),
	} {
		if src == external {
			t.Fatalf("%s: 題材が変わっていない", label)
		}
		if entryHash(t, src, name) == base {
			t.Errorf("%s: ハッシュが変わらない", label)
		}
	}
	optional := strings.Replace(external, given, `given 会員: 会員 [0..1] "対象の会員"`, 1)
	if entryHash(t, optional, name) == base {
		t.Errorf("given を [0..1] にしてもハッシュが変わらない")
	}
}

// 説明の文字列を書き換えても、ハッシュは変わらない。
func TestDriftHashDescriptions(t *testing.T) {
	const name = "サーバー.止める"
	src := strings.Replace(driftExistsSpec, "entity 会員 {", "entity 会員 {\n    external \"外で登録する\"", 1)
	src = strings.Replace(src, "result 済み", "create 控え: 会員 \"控え\" { 状態 = 停止 }\n      result 済み", 1)
	src = strings.Replace(src, "when 会員.状態 is 停止 { fail 停止中 }", "when 会員.状態 is 停止 { never \"止めた会員は選べない\" }", 1)
	base := entryHash(t, src, name)
	for _, c := range [][2]string{
		{`"対象の会員"`, `"選んだ会員"`},
		{`create 控え: 会員 "控え"`, `create 控え: 会員 "写し"`},
		{`"止めた会員は選べない"`, `"画面に出ない"`},
	} {
		changed := strings.Replace(src, c[0], c[1], 1)
		if changed == src {
			t.Fatalf("題材が変わっていない: %s", c[0])
		}
		if got := entryHash(t, changed, name); got != base {
			t.Errorf("%s を書き換えるとハッシュが変わる", c[0])
		}
	}
}
