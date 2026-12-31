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
		given   = "given お気に入り: お気に入り [0..1] { 会員 is 会員 and 商品 is 商品 }"
		missing = `a record of "お気に入り" with the same 会員, 商品 may already exist`
	)
	for _, c := range []struct{ name, old, new, want string }{
		{"確かめて作る", "", "", ""},
		{"確かめた given と別の名前で作る", create, strings.Replace(create, "create お気に入り", `create 新: お気に入り "新しいお気に入り"`, 1), `write "create お気に入り { … }"`},
		{"確かめないで作る", checked, create + "    result 登録完了\n", missing},
		{"同じ組を2回作る", create, create + strings.Replace(create, "create お気に入り", `create 新: お気に入り "もう1件"`, 1), missing},
		{"待ったあとに作る", create + "      result 登録完了\n", "      call 通知.送る() {\n        when result 送信完了 {\n  " + create + "          result 登録完了\n        }\n      }\n", missing},
		{"組が足りない", given, "given お気に入り: お気に入り [0..1] { 会員 is 会員 }", "exactly the names of one unique"},
		{"同じ名前が2回", given, "given お気に入り: お気に入り [0..1] { 会員 is 会員 and 会員 is 会員 }", "is written twice in the condition"},
		{"後ろの given", given, "given お気に入り: お気に入り [0..1] { 会員 is 会員 and 商品 is 別 }", "is not a given written before this one"},
		{"種類が違う", given, "given お気に入り: お気に入り [0..1] { 会員 is 商品 and 商品 is 会員 }", "points at entity"},
		{"説明を条件の前に書く", given, strings.Replace(given, "[0..1] ", `[0..1] "お気に入り" `, 1), ""},
		{"説明を条件の後ろに書く", given, given + ` "お気に入り"`, "write the description before the condition"},
		{"確かめずに関連端を付け替える", create, create + "      move お気に入り.商品: null to 商品\n", "may make two records of"},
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

// 項目の unique。create で項目の値を書いても、その項目で選んだ given が無いことを確かめていれば通る。
func TestGivenConditionByItem(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 { state 状態: 有効 { describe "有効な会員" } }
  entry 登録する command by 利用者 {
    describe "登録する"
    given 会員: 会員 [0..1] { 番号 is 入力した番号 }
    when 会員 is not null { fail 登録済み }
    when 会員 is null {
      create 会員 { 状態 = 有効 }
      result 登録完了
    }
  }
}

item 番号: int 1.. of サーバー.会員 { example 1; unique }
`
	for _, c := range []struct{ old, want string }{
		{"", ""},
		{"    when 会員 is not null { fail 登録済み }\n    when 会員 is null {\n      create 会員 { 状態 = 有効 }\n      result 登録完了\n    }\n", "with the same 番号 may already exist"},
	} {
		text := src
		if c.old != "" {
			text = strings.Replace(src, c.old, "    create 会員 { 状態 = 有効 }\n    result 登録完了\n", 1)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		run([]string{"check", dir}, &out, &out)
		got := out.String()
		if c.want == "" && strings.Contains(got, "may already exist") || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%q:\n%s", c.want, got)
		}
	}
}

// 待ったあとに読み直す given は、その組のレコードを指す。件が2つ以上でも、同じ組のレコードは2つできない。
func TestGivenConditionAfterWait(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/unique-wait"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"debug", "graph", "testdata/unique-wait"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "29 node(s) (23 waiting), 409 edge(s)") {
		t.Errorf("%s", got)
	}
}

// お気に入りの件が埋まっていても、条件に合うレコードが無い組は、無いレコードとして探索する。
func TestGivenConditionWithNoFreeRecord(t *testing.T) {
	var out bytes.Buffer
	run([]string{"debug", "graph", "testdata/unique-full"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "graph 2: 5 node(s) (0 waiting), 40 edge(s)") {
		t.Errorf("%s", got)
	}
}
