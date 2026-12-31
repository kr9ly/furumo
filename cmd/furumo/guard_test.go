package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// src を、置き換えて検査した出力
func checkReplaced(t *testing.T, dir string, pairs ...string) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("testdata", dir, "a.furumospec"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for i := 0; i < len(pairs); i += 2 {
		if !strings.Contains(s, pairs[i]) {
			t.Fatalf("%q is not in the spec", pairs[i])
		}
		s = strings.Replace(s, pairs[i], pairs[i+1], 1)
	}
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "a.furumospec"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	run([]string{"check", d}, &out, &out)
	return out.String()
}

// and は左から読み、右の読みは、左が成り立つときだけのもの
func TestAndGuard(t *testing.T) {
	if out := checkReplaced(t, "and-guard"); !strings.Contains(out, "no errors") {
		t.Errorf("left side does not guard\n%s", out)
	}
	out := checkReplaced(t, "and-guard", "when 届け先 is not null and 届け先.種類 is 自宅", "when 届け先.種類 is 自宅 and 届け先 is not null")
	if !strings.Contains(out, `write "届け先 is not null" on the left`) {
		t.Errorf("swapped form\n%s", out)
	}
	// 分岐の漏れは、いままでどおり
	out = checkReplaced(t, "and-guard", "    when 届け先 is not null and 届け先.種類 is 勤務先 { result 勤務先 }\n", "")
	if strings.Contains(out, "no errors") {
		t.Errorf("missing branch\n%s", out)
	}
}
