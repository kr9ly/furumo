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

// delete all と move all の操作も、元の集合が0件、1件、2件の行を持つ。値を写さないので、違う値は言わない。
// 集合を値の条件が読まない操作にも出る。
func TestBulkEachRows(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachbulk"))
	for _, want := range []string{
		"| 1 | 1-a | カートが「空にするカート」の明細が0件 | 0件 |",
		"| 1 | 1-c | カートが「空にするカート」の明細が2件 |",
		"| 1 | 1-c | 会員が「ログインしている会員」で出荷が「未出荷」の注文が2件 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "ごとにが違う") {
		t.Errorf("写す項目の無い文が出た:\n%s", doc)
	}
}

// 値の定義が1つも無くても、delete all の操作の行は出る。
func TestBulkEachRowsWithoutValues(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachnovalues"))
	if want := "| 1 | 1-c | カートが「空にするカート」の明細が2件 | 2件 |"; !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
}

// 2件以上の行には、条件に合わないレコードを1件入れる。0件と1件の行には入れない。
func TestBulkRowsHaveNonMatchingRecord(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachbulk"))
	for _, want := range []string{
		"| 1 | 1-b | カートが「空にするカート」の明細が1件 | 1件 | - |",
		"| 1 | 1-c | カートが「空にするカート」の明細が2件 | 2件 | 1件 |",
		"| (3) (4) | (3) | (3) (4) |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 値の条件の行が無いテストケースでも、経路の集合の条件（any は1件以上）が許さない件数の行は出さない。
func TestCreateEachRowsFollowSetCondition(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachany"))
	if strings.Contains(doc, "「カートの明細」が0件") {
		t.Errorf("1件以上の経路に、0件の行が出た:\n%s", doc)
	}
	if !strings.Contains(doc, "「カートの明細」が1件") {
		t.Errorf("1件の行が無い:\n%s", doc)
	}
}
