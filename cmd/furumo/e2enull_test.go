package main

import (
	"strings"
	"testing"
)

// e2e の case に、レコードが存在するかを書ける
func TestE2ECaseNull(t *testing.T) {
	if out := checkReplaced(t, "e2e-null"); !strings.Contains(out, "no errors") {
		t.Errorf("is not null\n%s", out)
	}
	out := checkReplaced(t, "e2e-null", "{ case お気に入り is not null } }", "{ case お気に入り is null } }")
	if !strings.Contains(out, "meets the conditions") {
		t.Errorf("no test case is null\n%s", out)
	}
}
