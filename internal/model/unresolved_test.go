package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 指す先の entity が宣言されていない関連端があっても、エラーを出して打ち切る。
func TestReferenceToUndeclaredEntity(t *testing.T) {
	paths, _ := filepath.Glob("testdata/unresolved/*.furumospec")
	if len(paths) == 0 {
		t.Fatal("題材が無い")
	}
	for _, p := range paths {
		t.Run(filepath.Base(p), func(t *testing.T) {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			f, errs := syntax.Parse(p, string(src))
			if len(errs) > 0 {
				t.Fatal(errs[0])
			}
			m, diags := Build([]*syntax.File{f})
			if m.Stopped() == "" {
				t.Errorf("打ち切っていない")
			}
			if len(diags) == 0 || !strings.Contains(diags[0].Error(), "does not exist in system") {
				t.Errorf("宣言の無い entity のエラーが無い: %v", diags)
			}
		})
	}
}
