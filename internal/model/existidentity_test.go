package model

import (
	"regexp"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 始めから存在するレコードの存在の値を、ノードと手順の探索の区別から外しても、区別に数えるときと同じ文書になり、
// 報告も、同じ state を2回数えた分と、state の例の文のほかは同じ。
func TestExistIdentityOutputs(t *testing.T) {
	defer func() { countExistInIdentity = false }()
	// 状態の例は、まとめたノードのうち始めに着いたものを言うので、経路の文と数は比べない
	count := regexp.MustCompile(`there are \d+ node\(s\)`)
	example := regexp.MustCompile(`(\. it happens| example:|\. state at that point).*`)
	for _, dir := range append(cacheDirs(t), "../../cmd/furumo/testdata/external-refs/read", "../../cmd/furumo/testdata/external-refs/widen", "../../cmd/furumo/testdata/unique-full", "../../cmd/furumo/testdata/unique-wait") {
		sources := sampleSources(t, dir)
		if parseSources(sources) == nil || dir == "../../samples/shop/spec" {
			continue
		}
		var got [2]map[string]string
		for i, on := range []bool{false, true} {
			countExistInIdentity = on
			m, diags := Build(parseSources(sources))
			out := map[string]string{}
			var lines []string
			for _, d := range diags {
				first, _, _ := strings.Cut(d.Error(), "\n")
				lines = append(lines, example.ReplaceAllString(count.ReplaceAllString(first, "there are N node(s)"), ""))
			}
			out["check"] = strings.Join(lines, "\n")
			scopes := [][]string{nil}
			for _, name := range sortedKeys(m.Systems) {
				scopes = append(scopes, []string{name})
			}
			for _, scope := range scopes {
				if err := m.SetScope(scope); err != nil {
					continue
				}
				for _, d := range m.Views() {
					_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "mermaid", Seq: "mermaid"})
					out[d.ID+" "+strings.Join(scope, ",")] = string(data)
				}
			}
			got[i] = out
		}
		for _, id := range sortedKeys(got[1]) {
			if got[0][id] != got[1][id] {
				t.Errorf("%s の %s が、存在の値を区別に数えるときと違う:\n%s", dir, id, firstDifference(got[1][id], got[0][id]))
			}
		}
	}
}
