package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// レコードの数の上限で次のレコードを作れない state は、次に起きるトリガーが無い state として数えない。
// 探索していないことは、上限の行が言う。
func TestNoTerminalWarningAtRecordLimit(t *testing.T) {
	paths, _ := filepath.Glob("testdata/cutterminal/*.furumospec")
	var files []*syntax.File
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, errs := syntax.Parse(filepath.Base(p), string(b))
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		if strings.Contains(d.Error(), "no outgoing edge") {
			t.Errorf("上限の state を数えている: %v", d)
		}
	}
	if cuts := strings.Join(m.Cuts(), "\n"); !strings.Contains(cuts, "were not searched") {
		t.Errorf("上限の行が無い: %q", cuts)
	}
}
