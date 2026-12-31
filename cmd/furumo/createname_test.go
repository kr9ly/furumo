package main

import (
	"bytes"
	"strings"
	"testing"
)

// 存在しないと確かめた given と同じ組のレコードは、その given の名前で作る
func TestCreateOtherName(t *testing.T) {
	want := `write "create 追加済み { … }"`
	if out := checkReplaced(t, "create-other-name"); !strings.Contains(out, want) {
		t.Errorf("no error\n%s", out)
	}
	out := checkReplaced(t, "create-other-name", `create 新しい明細: 明細 "追加した明細" {`, `create 追加済み {`)
	if strings.Contains(out, want) {
		t.Errorf("error with the name of the given\n%s", out)
	}
}

// 判断の結果の分岐の中で作ったレコードの項目は、after が読める。同じ entity の given が無くても同じ。
func TestCreateInBranchAfter(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"check", "testdata/create-in-branch"}, &out, &out); code != 0 {
		t.Errorf("exit %d\n%s", code, out.String())
	}
}
