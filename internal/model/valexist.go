package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層の、存在しないレコード。
//
// 0..1 の given、create の前、delete のあとのレコードには、項目の値が無い。値の層の項目は経路によらず式に入るので、
// そのまま解くと、存在しないレコードの値が条件に出る。読む経路はエラーにする。

// テストデータの、レコードが存在しない項目の欄
const absentCell = "存在しない"

// 経路の記録の位置 before で、given の名前 name のレコードが存在しないと決まっているか。
func recordAbsent(p *keptPath, name string, before int) bool {
	for key, v := range p.vars {
		if v.st.Name != syntax.ExistState || v.prefix != name+"." {
			continue
		}
		set := movedOrigin(*p, before)[key]
		yes := slices.IndexFunc(v.st.Values, func(x *syntax.Value) bool { return x.Name == syntax.ExistYes })
		return len(set) > 0 && !set[yes]
	}
	return false
}

// 項目の値を持つレコードの、経路の given の名前。決まらなければ空。
func (m *Model) itemGiven(id int32, gs []twoGivens) string {
	it := &m.vals.items[id]
	if it.coll != "" {
		return ""
	}
	if it.qual != "" {
		name, _, _ := strings.Cut(it.qual, ".")
		return name
	}
	for _, r := range m.vals.rootOf(id).srcRefs {
		sys := m.Systems[r[0]]
		if sys == nil {
			continue
		}
		for _, g := range gs {
			if g.ent == sys.Entities[r[1]] && len(g.names) == 1 {
				return g.names[0]
			}
		}
	}
	return ""
}

// 経路の記録の位置 before で、項目 id の値を持つレコードが存在しないと決まっているか。
func (m *Model) itemAbsent(sq *sequence, p *keptPath, id int32, before int) bool {
	if len(m.existStates) == 0 {
		return false
	}
	name := m.itemGiven(id, m.pathGivens(sq, p))
	return name != "" && recordAbsent(p, name, before)
}

// 経路で、存在しないレコードの項目を読むもの。
func (m *Model) absentBad(sq *sequence, p *keptPath) (bad []staleHit) {
	if m.vals == nil || len(m.existStates) == 0 {
		return nil
	}
	var gs []twoGivens
	pm := m.newPathMaps()
	pm.onRead = func(point int32, ar *afterRef, before int) {
		var items []int32
		hit := staleHit{point: point}
		if ar != nil {
			// create の値の項目は定数で、何も読まない
			if m.vals.blocks[ar.block].afters[ar.idx].born != nil {
				return
			}
			hit = staleHit{point: -1, after: *ar}
			items = afterReads(m.vals.blocks[ar.block].afters[ar.idx])
		} else {
			// 経路と合わない有無を言う行は、この経路では読まない
			known := map[int32]uint64{}
			for _, pin := range m.existPins(p) {
				known[pin.item] = pin.set
			}
			for _, row := range m.vals.points[point].rows {
				if x, truth := reduceExist(m.vals, row.expr, known); truth != 0 {
					items = exprItems(x, items)
				}
			}
		}
		if gs == nil {
			gs = m.pathGivens(sq, p)
		}
		for _, id := range items {
			if id < 0 {
				continue
			}
			name := m.itemGiven(id, gs)
			if name != "" && recordAbsent(p, name, before) {
				hit.why = fmt.Sprintf("reads %q where %q does not exist. read it only on a branch where the record exists (\"is not null\"), or after it is created", m.vals.items[id].name, name)
				bad = append(bad, hit)
				return
			}
		}
	}
	m.pathHitsOf(pm, sq, p)
	return bad
}

// 経路が通った分岐先の行が、「is null」と「is not null」の両方を書いていて、経路が有無を言わないもの。
func (m *Model) unsaidNullBad(p *keptPath, hits []pathHit) (bad []staleHit) {
	if m.vals == nil || len(m.vals.existOf) == 0 {
		return nil
	}
	known := map[int32]uint64{}
	for _, pin := range m.existPins(p) {
		known[pin.item] = pin.set
	}
	for _, h := range hits {
		pt := m.vals.points[h.point]
		for dest, name := range unsaidNulls(m.vals, pt, known) {
			if name == "" || h.dests&(1<<uint(dest)) == 0 {
				continue
			}
			bad = append(bad, staleHit{point: h.point, why: fmt.Sprintf("is %q has rows with both \"%s is null\" and \"%s is not null\", and this path does not say which. write \"when %s is null\" in the trigger to split the paths", pt.dests[dest], name, name, name)})
		}
	}
	return bad
}
