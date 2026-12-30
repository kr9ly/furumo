package main

import (
	"bytes"
	"strings"
	"testing"
)

// 経路が読まない、集合のレコードの先の値は、同じ行の同じ項目の値にそろえる。要素が、値を出した given と同じレコードを指すことがある。
func TestSetUnreadHopValue(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/set-unread-hop"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "| 1 | 2 | (1, 2) |"; !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
}
