package model

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 回帰テストの題材（cmd/furumo/testdata/corpus）を、検証のモードで組み立てる（TestMain が有効にする）。
// 使い回した結果を求め直して比べ、違えば止まる。cmd/furumo のテストは検証のモードを使わないので、ここで見る。
// tx を使う題材で、tx が始まる時点の値を写す場所の選び方を、覚え書きが読んだことにしていなかったのを見つけた（2026-12-29）。
func TestCorpusVerified(t *testing.T) {
	root := "../../cmd/furumo/testdata/corpus"
	dirs := map[string]bool{}
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == "expected" {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".furumospec") {
			dirs[filepath.Dir(p)] = true
		}
		return nil
	})
	var list []string
	for d := range dirs {
		list = append(list, d)
	}
	sort.Strings(list)
	if len(list) == 0 {
		t.Fatal("題材が無い")
	}
	for _, d := range list {
		paths, _ := filepath.Glob(filepath.Join(d, "*.furumospec"))
		var files []*syntax.File
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			f, errs := syntax.Parse(p, string(src))
			if len(errs) > 0 {
				t.Fatalf("%s: %v", p, errs[0])
			}
			files = append(files, f)
		}
		Build(files)
	}
}
