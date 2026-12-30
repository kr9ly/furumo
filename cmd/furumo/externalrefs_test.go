package main

import (
	"bytes"
	"strings"
	"testing"
)

// 外で作られるレコードのうち、始めから存在するものの関連端は、存在するレコードを指している。
// 関係の先を読んでも、外を呼んで待ったあとに付け替えても、null にならない。
func TestExternalRecordsFromStartHaveReferences(t *testing.T) {
	for _, d := range []string{"read", "wait"} {
		var out bytes.Buffer
		run([]string{"check", "testdata/external-refs/" + d}, &out, &out)
		if got := out.String(); !strings.Contains(got, "no errors") {
			t.Errorf("%s:\n%s", d, got)
		}
	}
}
