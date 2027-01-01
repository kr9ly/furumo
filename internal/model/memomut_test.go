package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の中のstateの初期化と leave は、前の値で結果が変わる。覚え書きが、その値を読んだキーに数えていないと、
// 前の値が違う組み合わせに、同じ結果を当てる。ネットショップの題材の文を1行消すと現れた形（検証のモードでpanicする）。
func TestGraphMemoReadsPreviousValue(t *testing.T) {
	paths, _ := filepath.Glob("../../cmd/furumo/testdata/large-shop/*.furumospec")
	var files []*syntax.File
	removed := false
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		const line = "move 読み込み状態: 読み込み前 | おすすめの読み込み失敗 to 読み込み中\n"
		if strings.HasSuffix(p, "app-products.furumospec") && strings.Contains(s, line) {
			s, removed = strings.Replace(s, line, "\n", 1), true
		}
		f, errs := syntax.Parse(filepath.Base(p), s)
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files = append(files, f)
	}
	if !removed {
		t.Fatal("消す行が無い")
	}
	Build(files)
}
