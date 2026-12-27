package model

import (
	"testing"
)

// 外からの呼び出しごとに行を分けた仕様書（倉庫の範囲）では、1つのテストケースに、呼び出しごとの行がある。
// 行ごとに、その行が始まる経路の記録の位置を持つ。値の層が、判断を含む行の期待結果を引くのに使う。
func TestCaseRowAt(t *testing.T) {
	m := buildSrc(t, minlastSpec)
	if err := m.SetScope([]string{"倉庫"}); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sq := range m.seqs {
		if sq.scen.Name != "最後の一つを出す" {
			continue
		}
		for _, c := range m.casesOf(sq) {
			found = true
			want := []string{"一つ減らす", "残りを見る"}
			if len(c.rowAt) != len(want) {
				t.Fatalf("行の数が %d（rowAt=%v）。2つのはず", len(c.rowAt), c.rowAt)
			}
			for k, at := range c.rowAt {
				if at < 0 || at >= len(c.rowTrace) {
					t.Fatalf("行 %d の位置が %d", k, at)
				}
				if ev := c.rowTrace[at]; ev.kind != "call" || ev.to != "倉庫" || ev.callee != want[k] {
					t.Errorf("行 %d の位置の出来事が %s %s→%s %s。倉庫の「%s」の呼び出しのはず", k, ev.kind, ev.from, ev.to, ev.callee, want[k])
				}
			}
		}
	}
	if !found {
		t.Fatal("シナリオ「最後の一つを出す」のテストケースが無い")
	}
}
