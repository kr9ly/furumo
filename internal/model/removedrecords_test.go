package model

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// setupが作ったレコードを経路が消すと、消す前の集合の件数に足す。集合の条件が、関連端とgivenの比べ方のandでなければ、足さない。
func TestRemovedRecordsCountInSet(t *testing.T) {
	paths, err := filepath.Glob("../../samples/meeting-room/change/spec/*.furumospec")
	if err != nil || len(paths) == 0 {
		t.Fatalf("題材が無い: %v", err)
	}
	sort.Strings(paths)
	const given = `"社員の予約" { 会員 is 会員 }`
	build := func(cond string) string {
		var files []*syntax.File
		replaced := false
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			text := string(src)
			if strings.Contains(text, given) {
				text, replaced = strings.Replace(text, given, cond, 1), true
			}
			f, errs := syntax.Parse(filepath.Base(p), text)
			if len(errs) > 0 {
				t.Fatalf("構文のエラー: %v", errs[0])
			}
			files = append(files, f)
		}
		if !replaced {
			t.Fatalf("題材に %q が無い", given)
		}
		m, diags := Build(files)
		for _, d := range diags {
			if !d.Note {
				t.Fatalf("エラー: %v", d.Msg)
			}
		}
		return testsText(t, m)
	}
	for _, c := range []struct{ name, cond, want string }{
		{"関連端の比べ方", given, "「社員の予約」が2件以上ある"},
		{"orの条件", `"社員の予約" { 会員 is 会員 or 会員 is 会員 }`, "「社員の予約」が1件以上ある"},
	} {
		doc := build(c.cond)
		// setupのあとに取り消すボタンを押す行
		var row string
		for _, line := range strings.Split(doc, "\n") {
			if strings.Contains(line, "| 2. 取り消すボタンを押す |") {
				row = line
				break
			}
		}
		if !strings.Contains(row, "| "+c.want+" |") {
			t.Errorf("%s: 事前条件が %q でない: %q", c.name, c.want, row)
		}
	}
}
