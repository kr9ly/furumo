package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 見本と題材の出力に、内部の名前が出ないこと。内部の名前は、制御文字で始まるか、存在の state の名前を含む。
// 期待値のファイル（回帰テストの題材の expected、見本の docs）は、ファイルの文字を調べる。出力が期待値と同じことは、
// TestCorpus と TestSamples が確かめる。期待値の無い題材（エラーになる題材も含む）は、check と coverage を実行して調べる
func TestNoInternalNamesInOutput(t *testing.T) {
	state := strings.TrimPrefix(syntax.ExistState, "\x07")
	check := func(where, text string) {
		for _, line := range strings.Split(text, "\n") {
			if strings.ContainsFunc(line, func(r rune) bool { return r < ' ' && r != '\t' }) || strings.Contains(line, "."+state) {
				t.Errorf("%s の出力に内部の名前がある: %q", where, line)
				return
			}
		}
	}
	walk := func(root string, f func(path string)) {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				f(p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	scan := func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		check(path, string(data))
	}
	walk("testdata/corpus/expected", scan)
	found := map[string]bool{}
	for _, root := range []string{"../../samples", "testdata", "../../internal/model/testdata"} {
		walk(root, func(p string) {
			switch {
			// large-shop は置き換える前のネットショップの見本で、出力の文は見本と重なるので読まない
			case strings.HasPrefix(p, "testdata/corpus/"), strings.HasPrefix(p, "testdata/large-shop/"):
			case strings.HasSuffix(p, ".furumospec"):
				found[filepath.Dir(p)] = true
			case root == "../../samples" && strings.Contains(p, "/docs/"):
				scan(p)
			}
		})
	}
	var dirs []string
	for dir := range found {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		if raceEnabled && dir == "../../samples/shop/spec" {
			continue
		}
		// ネットショップの見本は大きいので、検証モードを切る。検証は TestShopSampleVerified がする
		restore := func() {}
		if dir == "../../samples/shop/spec" {
			restore = model.SuspendVerify()
		}
		for _, command := range []string{"check", "coverage"} {
			var out, errOut bytes.Buffer
			run([]string{command, dir}, &out, &errOut)
			check(command+" "+dir, out.String())
			check(command+" "+dir, errOut.String())
		}
		restore()
	}
}
