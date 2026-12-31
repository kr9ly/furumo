package model

import (
	"strings"
	"testing"
)

// 成功の条件が元の集合を読まなくても、create [*] が値を写す行は、元の集合の値と、作るレコードの値を出す。
func TestCreateEachUnreadSource(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachunread"))
	for _, want := range []string{"| 利用回数が99 | 99 | (3) | - | (3) |", "| 利用回数が100 | 100 | - | - | - |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 値の条件が1つも無く create [*] で値を写すだけの操作も、節と行を出す。
func TestCreateEachOnlyOperation(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachonly"))
	for _, want := range []string{"| 1 | 1-a | カートが「注文するカート」の明細が0件 | 0件 | - | 0件 |", "| (3) (4) | (3) | (3) (4) |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
