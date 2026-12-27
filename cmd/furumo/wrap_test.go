package main

import (
	"strings"
	"testing"
)

// 文を when で囲んだだけの行は、drift の説明で1行にまとめる。中身の新しい行は、そのまま残す。
func TestGroupWraps(t *testing.T) {
	removed := []string{
		"when 状況 is 受付済み > move 状況: 受付済み to 取り消し済み",
		"when 状況 is 受付済み > result 取り消した",
		"call 確かめる() > when fail 期限 > fail 過ぎた",
	}
	added := []string{
		"when 状況 is 受付済み | 支払い済み > when 状況 is 受付済み > move 状況: 受付済み to 取り消し済み",
		"when 状況 is 受付済み | 支払い済み > when 状況 is 受付済み > result 取り消した",
		"when 状況 is 受付済み | 支払い済み > call 期限を確かめる()",
		"when 状況 is 受付済み | 支払い済み > call 確かめる() > when fail 期限 > fail 過ぎた",
	}
	a, r, w := groupWraps(added, removed)
	if got := strings.Join(w, "\n"); got != "wrapped in: when 状況 is 受付済み | 支払い済み (3 statements)" {
		t.Errorf("まとめた行= %q", got)
	}
	if len(r) != 0 || len(a) != 1 || a[0] != "when 状況 is 受付済み | 支払い済み > call 期限を確かめる()" {
		t.Errorf("残った行: added %q, removed %q", a, r)
	}
	// 外したときは、unwrapped from。1行だけの組はまとめない
	a, r, w = groupWraps(removed[:1], added[:2])
	if len(w) != 0 || len(a) != 1 || len(r) != 2 {
		t.Errorf("1行の組: wraps %q, added %q, removed %q", w, a, r)
	}
	a, r, w = groupWraps(removed[:2], added[:2])
	if got := strings.Join(w, "\n"); got != "unwrapped from: when 状況 is 受付済み | 支払い済み (2 statements)" || len(a)+len(r) != 0 {
		t.Errorf("外した行: wraps %q, added %q, removed %q", w, a, r)
	}
}
