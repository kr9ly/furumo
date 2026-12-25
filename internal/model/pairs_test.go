package model

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 同じ表の中に、事前条件と手順が同じで、期待結果か事後条件が違うテストケースが2つあってはいけない。
// 同じ状態で、同じ操作をすれば、同じ結果になる（2026-12-24、ユーザーの指摘）。あれば、furumoの読み方の抜けか、
// furumospecに書いていない条件がある。見本の3種類の仕様書で、常に0であることを検証する（書く側への警告にはしない）。
func TestNoResultOnlyDifference(t *testing.T) {
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	for _, dir := range []string{"meeting-room/spec", "meeting-room/change/spec", "order-payment/spec", "order-payment-app/spec"} {
		var files []*syntax.File
		paths, _ := filepath.Glob(filepath.Join("../../samples", dir, "*.furumospec"))
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			f, errs := syntax.Parse(p, string(src))
			if len(errs) > 0 {
				t.Fatal(errs[0])
			}
			files = append(files, f)
		}
		m, _ := Build(files)
		scopes := [][]string{nil}
		for _, n := range sortedKeys(m.Systems) {
			if m.hasContent(m.Systems[n]) {
				scopes = append(scopes, []string{n})
			}
		}
		for _, sc := range scopes {
			if err := m.SetScope(sc); err != nil {
				t.Fatal(err)
			}
			tables := map[*syntax.From]map[string]string{}
			for _, sq := range m.seqs {
				if m.scope == nil && !m.listed(sq.scen) {
					continue
				}
				if tables[sq.from] == nil {
					tables[sq.from] = map[string]string{}
				}
				seen := tables[sq.from]
				for _, c := range m.casesOf(sq) {
					var pre []string
					for _, x := range c.conds {
						pre = append(pre, string(rune('0'+x.row))+x.text)
					}
					sort.Strings(pre)
					key := strings.Join(pre, "\x00") + "\x00" + c.cells[0]
					result := c.cells[1] + "\x00" + c.cells[2]
					if prev, ok := seen[key]; ok && prev != result {
						t.Errorf("%s %v %s: 事前条件と手順が同じで、結果が違うテストケースがある:\n%q\n%q", dir, sc, sq.scen.Name, prev, result)
					}
					seen[key] = result
				}
			}
		}
	}
}
