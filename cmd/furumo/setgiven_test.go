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

// given の条件には、値の項目の大小の比較も書ける。state と関連端の条件とは、and でつなぐ。
func TestSetGivenItemComparisons(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/set-given-item"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "no errors.") {
		t.Errorf("%s", got)
	}
}

// 集合に入るレコードは、given の文の位置で決まる。条件が読む state は、調べる時点の値を読む。外を呼んで待つトリガーは、
// 入っているレコードを、ノードに持つ。
func TestSetGivenIsReadInTheGraph(t *testing.T) {
	for dir, want := range map[string]string{
		"set-given-s1":  "graph 1: 3 node(s) (0 waiting), 6 edge(s)",
		"set-given-s1w": "graph 1: 10 node(s) (7 waiting), 29 edge(s)",
		"set-start-t1":  "graph 1: 3 node(s) (0 waiting), 6 edge(s)",
		"set-start-t1w": "graph 1: 18 node(s) (15 waiting), 40 edge(s)",
		"set-start-t2":  "graph 1: 2 node(s) (0 waiting), 2 edge(s)",
		"set-start-t2w": "graph 1: 7 node(s) (5 waiting), 10 edge(s)",
	} {
		var out bytes.Buffer
		run([]string{"debug", "graph", "testdata/" + dir}, &out, &out)
		if got := out.String(); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", dir, got)
		}
	}
}

// when の検査は、集合を、含む件の種類の組として数える。given の条件に合わない種類は、含まれない。
func TestSetGivenForks(t *testing.T) {
	for dir, want := range map[string][]string{
		"set-given-fork-miss": {`no when matches this combination: "一覧" contains a record.`},
		"set-given-fork-ov": {
			`no when matches this combination: "一覧" contains no record.`,
			`this when matches the same combination as the when at line 24: "一覧" contains a record whose "進み" is "確定"`,
		},
		"set-given-fork-st":  nil,
		"set-given-fork-ref": {`no when matches this combination: "一覧" contains a record whose "会員" is "another record"`},
	} {
		var out bytes.Buffer
		run([]string{"check", "testdata/" + dir}, &out, &out)
		got := out.String()
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", dir, w, got)
			}
		}
		if want == nil && strings.Contains(got, "no when matches") {
			t.Errorf("%s:\n%s", dir, got)
		}
	}
}

// 集合についての条件の、仕様書の文。主語は given の条件から作る。
func TestSetGivenSentences(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/set-given-text"}, &out, &out)
	got := out.String()
	for _, want := range []string{
		"会員が「ログインしている会員」で進みが「確定」の注文が1件以上ある",
		"会員が「ログインしている会員」で進みが「確定」の注文が1件も無い",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
}
