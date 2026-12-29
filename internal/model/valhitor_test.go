package model

import (
	"strings"
	"testing"
)

// priority で前にある分岐先に、行が2つあるとき、その否定を引く文は、2つの行の文を「。または」でつなぐ（読点を付けない）。
func TestHitSentenceOrWithoutComma(t *testing.T) {
	spec := strings.Replace(prioNegSpec,
		"  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数\n",
		"  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数\n  サーバー.確かめる is 期限切れ when クーポン is 有り and 金額 > 90\n", 1)
	doc := renderScoped(t, spec, "サーバー", (*Model).valueTestsDoc)
	if strings.Contains(doc, "。または、") {
		t.Errorf("行の文が「。または、」でつながっている:\n%s", doc)
	}
	if !strings.Contains(doc, "。または") {
		t.Errorf("2つの行の文をつなぐ「。または」が無い:\n%s", doc)
	}
}
