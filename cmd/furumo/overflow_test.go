package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// レコードの数の上限と、同時に進む呼び出しの数の上限に当たる形の、check と debug graph の出力を固定する。
// 出し直しは FURUMO_REGEN_OVERFLOW=1 go test -run TestRecordLimits .
func TestRecordLimits(t *testing.T) {
	dirs, err := filepath.Glob("testdata/overflow/*")
	if err != nil || len(dirs) == 0 {
		t.Fatal("testdata/overflow が無い", err)
	}
	for _, dir := range dirs {
		var out bytes.Buffer
		run([]string{"check", dir}, &out, &out)
		run([]string{"debug", "graph", dir}, &out, &out)
		got := strings.ReplaceAll(out.String(), dir+string(filepath.Separator), "")
		path := filepath.Join(dir, "expected.txt")
		if os.Getenv("FURUMO_REGEN_OVERFLOW") != "" {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s: 出力が変わった:\n%s", dir, got)
		}
	}
}
