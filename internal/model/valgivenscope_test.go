package model

import (
	"strings"
	"testing"
)

// assume の「名前.項目」は、その名前の given がある操作にだけ当たる。名前を付けない項目に置き換えても、
// 同じ entity の別の名前の given を持つ操作には当たらない。指す先が無い経路にも当たらない。
func TestAssumeOfNamedGivenIsScoped(t *testing.T) {
	doc := renderTests(t, loadDirFiles(t, "testdata/qualassume"))
	apply, release, ok := strings.Cut(doc, "## 2.")
	if !ok {
		t.Fatalf("解除の節が無い:\n%s", doc)
	}
	if strings.Contains(apply, "49以下") {
		t.Errorf("名前の given が無い操作に、assume が当たった:\n%s", apply)
	}
	if n := strings.Count(release, "残りが49以下"); n != 2 {
		t.Errorf("指す先がある2つの経路の事前条件に出るはず（%d件）:\n%s", n, release)
	}
}
