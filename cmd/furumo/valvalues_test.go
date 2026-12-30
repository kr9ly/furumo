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

// 集合のレコードの先の項目として使う、トップレベルの項目は、使っていないと言わない。
func TestTopItemUsedThroughSet(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"check", "testdata/top-item-through-set"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String() + errOut.String(); strings.Contains(all, "no values block uses it") {
		t.Errorf("使っている項目に警告が出る:\n%s", all)
	}
}
