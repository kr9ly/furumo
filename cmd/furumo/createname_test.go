package main

import (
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
