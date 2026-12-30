package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 条件で選ぶ given と、一意の組を持つレコードの create。
func TestGivenCondition(t *testing.T) {
	b, err := os.ReadFile("testdata/unique/fav.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	const (
		create  = "      create お気に入り { 会員 = 会員; 商品 = 商品 }\n"
		checked = "    when お気に入り is not null { fail 登録済み }\n    when お気に入り is null {\n" + create + "      result 登録完了\n    }\n"
		given   = "given お気に入り: お気に入り 0..1 { 会員 is 会員 and 商品 is 商品 }"
		missing = `a record of "お気に入り" with the same 会員, 商品 may already exist`
	)
	for _, c := range []struct{ name, old, new, want string }{
		{"確かめて作る", "", "", ""},
		{"確かめた given と別の名前で作る", create, strings.Replace(create, "create お気に入り", `create 新: お気に入り "新しいお気に入り"`, 1), ""},
		{"確かめないで作る", checked, create + "    result 登録完了\n", missing},
		{"同じ組を2回作る", create, create + strings.Replace(create, "create お気に入り", `create 新: お気に入り "もう1件"`, 1), missing},
		{"待ったあとに作る", create + "      result 登録完了\n", "      call 通知.送る() {\n        when result 送信完了 {\n  " + create + "          result 登録完了\n        }\n      }\n", missing},
		{"組が足りない", given, "given お気に入り: お気に入り 0..1 { 会員 is 会員 }", "exactly the names of one unique"},
		{"同じ名前が2回", given, "given お気に入り: お気に入り 0..1 { 会員 is 会員 and 会員 is 会員 }", "is written twice in the condition"},
		{"後ろの given", given, "given お気に入り: お気に入り 0..1 { 会員 is 会員 and 商品 is 別 }", "is not a given written before this one"},
		{"種類が違う", given, "given お気に入り: お気に入り 0..1 { 会員 is 商品 and 商品 is 会員 }", "points at entity"},
		{"説明を書く", given, given + ` "お気に入り"`, "takes no description"},
		{"関連端を付け替える", create, create + "      move お気に入り.商品: null to 商品\n", "is listed in unique"},
	} {
		src := string(b)
		if c.old != "" {
			if !strings.Contains(src, c.old) {
				t.Fatalf("%s: 置き換える文が無い", c.name)
			}
			src = strings.Replace(src, c.old, c.new, 1)
		}
		src += "\nsystem 通知 as ネットワーク越し {\n  describe \"通知\"\n  operation 送る command {\n    describe \"送る\"\n    result 送信完了\n  }\n}\n"
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		run([]string{"check", dir}, &out, &out)
		got := out.String()
		if c.want == "" && !strings.Contains(got, "no errors") || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s:\n%s", c.name, got)
		}
	}
}
