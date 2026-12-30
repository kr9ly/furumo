package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 外で作られるレコードの、多重度 1 の関連端は、存在するレコードを指す。
func TestExternallyCreatedRecordHasReferences(t *testing.T) {
	b, err := os.ReadFile("testdata/unique/fav.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(b), "  entity お気に入り {\n", "  entity お気に入り {\n    external \"別の画面で登録する\"\n", 1)
	i := strings.LastIndex(src, "\n}")
	src = src[:i] + `
  entry お気に入りを見る query by 利用者 {
    describe "お気に入りを見る"
    given お気に入り: お気に入り "見るお気に入り"
    when お気に入り.会員.状態 is 有効 { result 表示 }
  }` + src[i:]
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	run([]string{"check", dir}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors") {
		t.Errorf("%s", got)
	}
}
