package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// drift の文とエラーの文に、内部の名前を出さない。
func TestDriftExistsLine(t *testing.T) {
	for _, yes := range []bool{true, false} {
		got := existsLine(&syntax.Exists{Given: "注文", Yes: yes})
		if strings.ContainsAny(got, "{\x07") || !strings.HasPrefix(got, "注文 is ") {
			t.Errorf("存在の条件の行: %q", got)
		}
	}
}

// 未決事項の一覧の、存在するかの条件は、事前条件と同じ言い方にする。
func TestPlaceCondExists(t *testing.T) {
	e := &syntax.Atom{Path: []string{"予約", syntax.ExistState}, Values: []string{syntax.ExistNo}}
	if got := placeCond(e) + afterCond(e, "とき"); got != "「予約」が存在しないとき" {
		t.Errorf("存在の条件: %q", got)
	}
}

// 経路を途中で切っても、事前条件の主語は given の説明を使う。
func TestTruncatedPathKeepsGivens(t *testing.T) {
	p := keptPath{trace: make([]traceEvent, 3), givens: map[string]string{"予約": "選んだ予約"}, tailAt: 2, contAt: 2}
	got := p.truncated(2)
	if len(got.trace) != 2 || got.tailAt != 0 || got.contAt != 0 || got.subjectOf("予約") != "「選んだ予約」" {
		t.Errorf("切った経路: %d %d %d %s", len(got.trace), got.tailAt, got.contAt, got.subjectOf("予約"))
	}
}
