package main

import (
	"bytes"
	"strings"
	"testing"
)

// create と delete を書いた furumospec は、エラーが無い。まだ作っていないレコードと削除したレコードは初期値を持つので、
// 状態のグラフのノードは増えない。
func TestCreateAndDelete(t *testing.T) {
	for dir, want := range map[string]string{
		"favorite": "graph 2: 2 node(s) (0 waiting), 4 edge(s)",
		"group":    "graph 2: 5 node(s) (0 waiting), 15 edge(s)",
	} {
		var o, e bytes.Buffer
		if code := run([]string{"check", "testdata/existence/" + dir}, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s%s", dir, code, o.String(), e.String())
		}
		o.Reset()
		if code := run([]string{"debug", "graph", "testdata/existence/" + dir}, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s", dir, code, e.String())
		}
		if !strings.Contains(o.String(), want) {
			t.Errorf("%s: %q が無い:\n%s", dir, want, o.String())
		}
	}
}
