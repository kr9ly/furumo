package main

import (
	"bytes"
	"strings"
	"testing"
)

// 指す先が無いことがある関係の given は、指す先のレコードが1件も無いときも、トリガーが実行される
func TestRelationGivenWithoutTarget(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/relation-given-null"}, &out, &out)
	if !strings.Contains(out.String(), "a combination written as never is entered") {
		t.Fatalf("missing never error\n%s", out.String())
	}
}
