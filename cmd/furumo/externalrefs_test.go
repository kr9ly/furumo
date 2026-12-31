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

// 指す先が create だけの entity なら、多重度 1 で指すレコードは、始めは存在せず、指す先ができたあとに外で作られる。
// お気に入りの「非表示」に到達するのは、外で作られたお気に入りを開いたときだけ。
func TestExternalRecordWaitsForItsTarget(t *testing.T) {
	var out, graph bytes.Buffer
	run([]string{"check", "testdata/external-refs/target-create"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors") {
		t.Error(got)
	}
	run([]string{"debug", "graph", "testdata/external-refs/target-create"}, &graph, &graph)
	if got := graph.String(); !strings.Contains(got, "サーバー.お気に入り.表示") || strings.Contains(got, "values that appear in no node") {
		t.Error(got)
	}
}

// 外で作られる2件のレコードが unique の組を違えられないときは、指す先の件数を増やす。
func TestExternalRecordsGetDistinctUniqueValues(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/external-refs/widen"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors") {
		t.Error(got)
	}
}
