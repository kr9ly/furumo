package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 同じ入力を何回実行しても、報告と文書が同じになる。Goは map を回す順を実行のたびに変えるので、順に依る所があれば、
// 出力が変わる。大きい見本（samples/shop）は、時間がかかるので回数を2回にする。
func TestSameOutputEveryRun(t *testing.T) {
	for _, dir := range cacheDirs(t) {
		sources := sampleSources(t, dir)
		if parseSources(sources) == nil {
			continue
		}
		if raceEnabled && isShopSample(dir) {
			continue
		}
		runs := 4
		restore := func() {}
		if dir == "../../samples/shop/spec" {
			runs = 2
			restore = suspendForShop(dir)
		}
		var want map[string]string
		for i := range runs {
			m, diags := Build(parseSources(sources))
			got := map[string]string{}
			var out []string
			for _, d := range diags {
				out = append(out, d.Error())
				out = append(out, d.Trail...)
			}
			got["check"] = strings.Join(out, "\n")
			// system を指定しない文書（E2Eテスト）と、system ごとの文書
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
					got[d.ID+" "+strings.Join(scope, ",")] = string(data)
				}
			}
			if i == 0 {
				want = got
				continue
			}
			for _, id := range sortedKeys(want) {
				if got[id] != want[id] {
					t.Errorf("%s の %s が、%d 回目で変わった:\n%s", dir, id, i+1, firstDifference(want[id], got[id]))
				}
			}
		}
		restore()
	}
}

func firstDifference(a, b string) string {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return x[i] + "\n" + y[i]
		}
	}
	return "行の数が違う"
}
