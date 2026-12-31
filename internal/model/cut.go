package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 状態のグラフが、上限で探索しなかったもの。上限は、同時に進む呼び出しの数（maxInFlight）と、entity ごとのレコードの数の2つ。
type cut struct {
	calls   bool
	records map[*syntax.Entity]int // 上限に当たった entity の、グラフが持つレコードの数
}

func (g *graph) cutOf(sys string) *cut {
	if g.cuts == nil {
		g.cuts = map[string]*cut{}
	}
	c := g.cuts[sys]
	if c == nil {
		c = &cut{records: map[*syntax.Entity]int{}}
		g.cuts[sys] = c
	}
	return c
}

func (g *graph) cutRecords(e *syntax.Entity) {
	g.cutSeen = true
	c := g.cutOf(g.m.owner[e])
	c.records[e] = max(c.records[e], g.count[e])
}

// グラフ1つの分を、Model に足す。件数は、グラフの中の最大。
func (m *Model) addCuts(cuts map[string]*cut) {
	for sys, c := range cuts {
		if m.cuts == nil {
			m.cuts = map[string]*cut{}
		}
		t := m.cuts[sys]
		if t == nil {
			t = &cut{records: map[*syntax.Entity]int{}}
			m.cuts[sys] = t
		}
		t.calls = t.calls || c.calls
		for e, n := range c.records {
			t.records[e] = max(t.records[e], n)
		}
	}
}

// 探索しなかったものを、system ごとに1行で返す。エラーでも警告でもない。
func (m *Model) Cuts() []string {
	var out []string
	for _, sys := range slices.Sorted(maps.Keys(m.cuts)) {
		c := m.cuts[sys]
		var ents []*syntax.Entity
		for e := range c.records {
			ents = append(ents, e)
		}
		slices.SortFunc(ents, func(a, b *syntax.Entity) int { return strings.Compare(a.Name, b.Name) })
		var records []string
		for _, e := range ents {
			unit := "record"
			if c.records[e] > 1 {
				unit = "records"
			}
			records = append(records, fmt.Sprintf("%d %s of %q", c.records[e], unit, e.Name))
		}
		text := ""
		if c.calls {
			text = fmt.Sprintf("more than %d calls in progress at the same time", maxInFlight)
		}
		if len(records) > 0 {
			r := "more than " + strings.Join(records, " or ")
			if text != "" {
				r = text + ", or " + r + ","
			}
			text = r
		}
		out = append(out, fmt.Sprintf("system %q: paths with %s were not searched", sys, text))
	}
	return out
}
