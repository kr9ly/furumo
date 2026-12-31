package model

import (
	"strings"
	"testing"
)

// create [*] のテストケースは、元の集合が0件、1件、2件以上の行を持つ。2件の行は、写す項目の値が違う。
// いまある行が満たす件数は、重ねて足さない。
func TestCreateEachRows(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachrows"))
	want := "| 1 | 1-d | カートが「注文するカート」の明細が2件で、明細ごとに数量が違う | (3) (4) |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
	if n := strings.Count(doc, "| 0件 |"); n == 0 || strings.Contains(doc, "明細が1件 |") {
		t.Errorf("0件の行が無いか、1件の行が重なった:\n%s", doc)
	}
}

// 条件が2件を許さなければ、2件の行は出さず、coverage が知らせる。
func TestCreateEachRowsUnmet(t *testing.T) {
	m := loadDirFiles(t, "testdata/eachlimit")
	if doc := renderValueTests(t, m); strings.Contains(doc, "ごとに数量が違う") {
		t.Errorf("2件の行が出た:\n%s", doc)
	}
	var unmet []string
	for _, c := range m.ValueCoverage() {
		unmet = append(unmet, c.EachUnmet...)
	}
	if len(unmet) != 1 {
		t.Errorf("unmet = %v", unmet)
	}
}

// 1件が1以上を足す合計が1以下なら、2件以上は無い。探索の上限で止まったことにしない。
func TestSumUpperBoundsCount(t *testing.T) {
	m := loadDirFiles(t, "testdata/sumlimit")
	if doc := renderValueTests(t, m); strings.Contains(doc, "上限で止まった") {
		t.Errorf("打ち切りになった:\n%s", doc)
	}
}
