package main

import (
	"bytes"
	"strings"
	"testing"
)

// テスト仕様書が、関連端の条件と move、関係で決めた given の条件を、関係の言い方で書く。
func TestReferencesInScenarioTests(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "会員サーバー", "testdata/references"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	for _, want := range []string{
		"| D1 | 「まとめて使わなくする会員」の統合先が無い |",
		"「まとめて使わなくする会員」の統合先が「まとめたあとも使う会員」になる",
		"| 統合していない会員を取得する | 「会員証の会員」の統合先が無い |",
		"- 「会員証の会員」の統合先がある<br>- 「会員証の会員」の統合先: 使える会員",
		"「数える会員」の統合元に、ほかの会員にまとめた会員が1件以上ある",
		"「数える会員」の統合元に、ほかの会員にまとめた会員が1件も無い",
	} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("%q が無い:\n%s", want, o.String())
		}
	}
	for _, bad := range []string{"状態「", "null", "another record"} {
		if strings.Contains(o.String(), bad) {
			t.Errorf("furumospecの名前 %q が出た:\n%s", bad, o.String())
		}
	}
}
