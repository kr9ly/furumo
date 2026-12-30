package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層の、関係をたどる名前（会員.届け先.距離）と、関連端の move。
//
// 関係をたどる名前は、その文の位置で指している先のレコードの値を読む。値の層の項目は、位置によらず1つなので、
// 付け替えたあとや、ほかの system を待ったあとに読むと、付け替える前のレコードの値として扱われる。黙って違う値を
// 出さないように、この読み方はエラーにして、given の名前で書き分けさせる。

// move で付け替える、1件を指す関連端の名前（「会員.届け先」）から、遷移先の given の名前。無ければ nil。
// null から結ぶだけの move は入れない。結ぶ前は指す先が無く、付け替える前の値を読むことが無い。
func (m *Model) movedRefs() map[string][]string {
	if m.movedRefsMemo != nil {
		return m.movedRefsMemo
	}
	out := map[string][]string{}
	if len(m.refs) > 0 {
		for _, sname := range sortedKeys(m.Systems) {
			sys := m.Systems[sname]
			for _, ename := range sortedKeys(sys.Entries) {
				walkItems(sys.Entries[ename].Body, func(it syntax.Item) {
					if mv, ok := it.(*syntax.Move); ok && len(mv.Target) == 2 && !(len(mv.From) == 1 && mv.From[0] == syntax.Null) {
						path := strings.Join(mv.Target, ".")
						if mv.To != syntax.Null && !slices.Contains(out[path], mv.To) {
							out[path] = append(out[path], mv.To)
						} else if _, ok := out[path]; !ok {
							out[path] = []string{}
						}
					}
				})
			}
		}
	}
	m.movedRefsMemo = out
	return out
}

// 項目 id が、move する関連端をたどる名前の項目なら、その名前。
func (m *Model) movedPath(id int32) (string, bool) {
	q := m.vals.items[id].qual
	_, ok := m.movedRefs()[q]
	return q, ok
}

// 経路の記録の位置 before で、関連端 path が、始めのレコードを指したままでないかもしれないか。
func movedBefore(p *keptPath, path string, before int) bool {
	for _, ev := range p.trace[:before] {
		switch {
		case ev.kind == "call" && ev.callee != "" && ev.from != ev.to:
			return true
		case ev.changed != nil && ev.changeFrom != "" && ev.changeOwner+"."+ev.changed.decl.Name == path:
			return true
		}
	}
	return false
}

// 経路で、move する関連端をたどる名前の項目を、読めない位置で読むもの。
func (m *Model) movedBad(sq *sequence, p *keptPath) (bad []staleHit) {
	if m.vals == nil || len(m.movedRefs()) == 0 {
		return nil
	}
	pm := m.newPathMaps()
	pm.onRead = func(point int32, ar *afterRef, before int) {
		var items []int32
		hit := staleHit{point: point}
		if ar != nil {
			hit = staleHit{point: -1, after: *ar}
			items = afterReads(m.vals.blocks[ar.block].afters[ar.idx])
		} else {
			for _, row := range m.vals.points[point].rows {
				items = exprItems(row.expr, items)
			}
		}
		for _, id := range items {
			path, ok := m.movedPath(id)
			if ok && movedBefore(p, path, before) {
				hit.why = fmt.Sprintf("reads %q after the path moves %q or calls another system. this is not supported yet. write the item with the given name of the record", m.vals.items[id].name, path)
				bad = append(bad, hit)
				return
			}
		}
	}
	m.pathHitsOf(pm, sq, p)
	return bad
}
