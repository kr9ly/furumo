package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func cacheFiles(t *testing.T, dir string) int {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "??", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(paths)
}

// check、coverage、views を続けて実行すると、同じ置き場を使い、出力は置き場を使わないときと同じ。
func TestDiskCacheAcrossCommands(t *testing.T) {
	const root = "../../samples/meeting-room/spec"
	commands := [][]string{{"check", root}, {"coverage", root}, {"views", "scenario-tests", root}, {"views", "test-design", "-system", "サーバー", root}}
	output := func(args []string) string {
		var out, errOut bytes.Buffer
		run(args, &out, &errOut)
		return out.String() + errOut.String()
	}
	var want []string
	for _, c := range commands {
		want = append(want, output(c))
	}
	cacheDir = t.TempDir()
	defer func() { cacheDir = "" }()
	for round := range 2 {
		for i, c := range commands {
			if got := output(c); got != want[i] {
				t.Errorf("%d 回目の %v の出力が、置き場を使わないときと違う:\n%s\n---\n%s", round+1, c, got, want[i])
			}
		}
	}
	if cacheFiles(t, cacheDir) == 0 {
		t.Errorf("置き場にファイルが無い")
	}
	output([]string{"cache", "clean"})
	if n := cacheFiles(t, cacheDir); n != 0 {
		t.Errorf("clean のあとに %d 件残っている", n)
	}
	output([]string{"check", "-no-cache", root})
	if n := cacheFiles(t, cacheDir); n != 0 {
		t.Errorf("-no-cache で %d 件書いた", n)
	}
	if _, err := os.Stat(cacheDir); err != nil {
		t.Error(err)
	}
}
