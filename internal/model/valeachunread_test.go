package model

import (
	"strings"
	"testing"
)

// 成功の条件が元の集合を読まなくても、create [*] が値を写す行は、元の集合の値と、作るレコードの値を出す。
func TestCreateEachUnreadSource(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachunread"))
	for _, want := range []string{"| 利用回数が99 | 99 | (3) | (3) |", "| 利用回数が100 | 100 | - | - |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
