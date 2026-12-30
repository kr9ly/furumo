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
		"member": "graph 1: 4 node(s) (0 waiting), 8 edge(s)",
		// 待ったあとの create が、もう作れないレコードに当たった呼び出しは、そこで終わる。待ったまま残らない
		"create-after-wait": "graph 2: 6 node(s) (4 waiting), 8 edge(s)",
		"favorite":          "graph 2: 2 node(s) (0 waiting), 4 edge(s)",
		"group":             "graph 2: 5 node(s) (0 waiting), 15 edge(s)",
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

// 関連端を move で変えたあとは、関係をたどる名前は、遷移先のレコードを指す。
func TestRelationReadAfterMove(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"check", "testdata/relations-after-move"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s%s", code, o.String(), e.String())
	}
	// 変える前のレコードとして読むと、「遷移元が起きない」の警告が出る
	if out := o.String() + e.String(); strings.Contains(out, "cannot occur") {
		t.Errorf("変える前のレコードとして読んだ:\n%s", out)
	}
}
