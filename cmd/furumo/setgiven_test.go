package main

import (
	"bytes"
	"strings"
	"testing"
)

// 集合を受け取る given の条件と、集合についての条件を確かめる。
func TestSetGivenConditions(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/set-given"}, &out, &out)
	got := out.String()
	for _, want := range []string{
		`a given of [*] is not supported yet`,
		`value "停止" does not exist in state "状態"`,
		`"名前" is not a state, a reference or a value item of entity "会員"`,
		`any cannot be written in the condition of a given`,
		`"一覧" is a set of records`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}

// 状態のグラフは、集合についての条件を、その時点の値で調べる。ノードには何も足さない。
func TestSetGivenIsReadInTheGraph(t *testing.T) {
	for dir, want := range map[string]string{
		"set-given-s1":  "graph 1: 3 node(s) (0 waiting), 6 edge(s)",
		"set-given-s1w": "graph 1: 6 node(s) (3 waiting), 16 edge(s)",
	} {
		var out bytes.Buffer
		run([]string{"debug", "graph", "testdata/" + dir}, &out, &out)
		if got := out.String(); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", dir, got)
		}
	}
}
