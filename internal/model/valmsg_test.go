package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// after の行き先に一覧を書くと、その after の行に、1回だけ言う。前は、値のブロックの行に、同じ文が6回出た
// （範囲の端ごとに比べる式を作り、そのたびに「count か any、all で比べる」と言った）。after の行き先には count を書けない。
func TestAfterToManyOnce(t *testing.T) {
	src := strings.Replace(orLimitSpec, "  item 件数: int 0..5 of サーバー.会員 { describe \"件数\"; example 1 }",
		"  item 件数: int 0..5 of サーバー.会員 { describe \"件数\"; example 1 }\n  item 一覧: many 0..5 of サーバー.会員 { item 日: int 0..9 { example 1 }; example count 1 }\n  after サーバー.予約する is 予約した { 一覧 to 一覧 + 1 }", 1)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	n := 0
	for _, d := range diags {
		if strings.Contains(d.Error(), "is a many") {
			n++
			if !strings.Contains(d.Error(), `"一覧" is a many. after cannot change a many or its count`) {
				t.Errorf("文が違う: %v", d)
			}
		}
	}
	if n != 1 {
		t.Errorf("一覧についての文が %d 回。1回にする: %v", n, diags)
	}
}
