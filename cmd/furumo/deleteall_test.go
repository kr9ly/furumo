package main

import (
	"bytes"
	"strings"
	"testing"
)

// 「delete all 名前.関連端」は、逆方向の関連端の先のレコードを全部消す。
func TestDeleteAll(t *testing.T) {
	var out bytes.Buffer
	run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/delete-all"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "「会員」のお気に入りが全部削除される") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"debug", "graph", "testdata/delete-all"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "graph 2: 3 node(s) (0 waiting), 6 edge(s)") {
		t.Errorf("%s", got)
	}
	out.Reset()
	run([]string{"check", "testdata/delete-all-bad"}, &out, &out)
	if got := out.String(); !strings.Contains(got, `"delete all" takes an inverse reference of multiplicity *. "お気に入り" is not one`) {
		t.Errorf("%s", got)
	}
}
