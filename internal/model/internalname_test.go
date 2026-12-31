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
