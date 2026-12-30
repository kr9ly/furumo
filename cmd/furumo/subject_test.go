package main

import (
	"bytes"
	"strings"
	"testing"
)

// 条件で選ぶ given の仕様書の主語は、条件の関連端や項目の名前を言う。主語に含まれる関連端は、事前条件と事後条件の行にしない。
func TestConditionGivenSubject(t *testing.T) {
	for dir, want := range map[string]string{
		"pair":  "| 会員が「ログインしている会員」で商品が「お気に入りに入れる商品」のお気に入りが作成される |",
		"item":  "番号が「入力した会員番号」の会員が作成される",
		"const": "番号が1で種別が一般の会員が存在しない",
	} {
		var out bytes.Buffer
		run([]string{"views", "scenario-tests", "testdata/unique-subject/" + dir}, &out, &out)
		if got := out.String(); !strings.Contains(got, want) {
			t.Errorf("%s:\n%s", dir, got)
		}
		if strings.Contains(out.String(), "のお気に入りの会員が") {
			t.Errorf("%s: 主語が言う条件が、事前条件の行にある\n%s", dir, out.String())
		}
	}
}

// 主語の材料は名前で引くので、ほかのトリガーの同じ名前の given のものが残ると、主語が互いを指して終わらない。
func TestSubjectNamesDoNotCrossTriggers(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/subject-names"}, &out, &out)
	if got := out.String(); !strings.Contains(got, "2 error(s)") {
		t.Error(got)
	}
}
