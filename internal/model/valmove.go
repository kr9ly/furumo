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
		note := func(body []syntax.Item) {
			walkItems(body, func(it syntax.Item) {
				if mv, ok := it.(*syntax.Move); ok && len(mv.Target) >= 2 && !(len(mv.From) == 1 && mv.From[0] == syntax.Null) {
					path := strings.Join(mv.Target, ".")
					if mv.To != syntax.Null && !slices.Contains(out[path], mv.To) {
						out[path] = append(out[path], mv.To)
					} else if _, ok := out[path]; !ok {
						out[path] = []string{}
					}
				}
			})
		}
		for _, sname := range sortedKeys(m.Systems) {
			sys := m.Systems[sname]
			for _, ename := range sortedKeys(sys.Entries) {
				note(sys.Entries[ename].Body)
			}
			for _, pname := range sortedKeys(sys.Processes) {
				note(sys.Processes[pname].Body)
			}
		}
	}
	m.movedRefsMemo = out
	return out
}

// move で付け替えることのある関連端。同じ名前の別の entity の関連端と区別するため、given の entity からたどる。
func (m *Model) movedEnds() map[*refEnd]bool {
	if m.movedEndsMemo != nil {
		return m.movedEndsMemo
	}
	out := map[*refEnd]bool{}
	note := func(sys *System, body []syntax.Item) {
		sc := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
		walkItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				m.putGiven(sc, g)
			}
		})
		walkItems(body, func(it syntax.Item) {
			mv, ok := it.(*syntax.Move)
			if !ok || len(mv.Target) < 2 || len(mv.From) == 1 && mv.From[0] == syntax.Null {
				return
			}
			ent := sc.givens[mv.Target[0]]
			for i, name := range mv.Target[1:] {
				r := m.refs[ent][name]
				if r == nil {
					return
				}
				if i == len(mv.Target)-2 {
					out[r] = true
				}
				ent = r.target
			}
		})
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			note(sys, sys.Entries[ename].Body)
		}
		for _, pname := range sortedKeys(sys.Processes) {
			note(sys, sys.Processes[pname].Body)
		}
	}
	m.movedEndsMemo = out
	return out
}

// 経路のトリガーで、関係をたどる名前 path がたどる関連端。
func (m *Model) pathEnds(sq *sequence, p *keptPath, path string) (ends []*refEnd) {
	segs := strings.Split(path, ".")
	for _, tr := range pathTriggers(sq, p) {
		body, _, sc, ok := m.trigger(tr)
		if !ok {
			continue
		}
		for _, it := range body {
			g, ok := it.(*syntax.Given)
			if !ok || g.Name != segs[0] {
				continue
			}
			ent, _ := m.givenEntity(g, sc)
			for _, s := range segs[1:] {
				r := m.refs[ent][s]
				if r == nil {
					break
				}
				ends = append(ends, r)
				ent = r.target
			}
		}
	}
	return ends
}

// 経路の記録の位置 before で、関係をたどる名前 path が、始めと同じレコードを指していないかもしれないか。
// ほかの system を待ったあとは、path の関連端を付け替える操作が furumospec にあれば、指していないかもしれない。
func (m *Model) movedBefore(sq *sequence, p *keptPath, path string, before int) bool {
	ends := m.pathEnds(sq, p, path)
	if len(ends) == 0 {
		return false
	}
	movedEnds := m.movedEnds()
	moved := func(e *refEnd) bool { return movedEnds[e] }
	for _, ev := range p.trace[:before] {
		switch {
		case ev.kind == "call" && ev.callee != "" && ev.from != ev.to:
			if slices.ContainsFunc(ends, moved) {
				return true
			}
		// 2つの名前の move で遷移元が null のもの（結ぶだけ）は changeFrom が無い。長い名前の move には changeOwner も無い
		case ev.changed != nil && (ev.changeOwner == "" || ev.changeFrom != "") && slices.Contains(ends, ev.changed):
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
			path := m.vals.items[id].qual
			if strings.Contains(path, ".") && m.movedBefore(sq, p, path, before) {
				hit.why = fmt.Sprintf("reads %q after the path moves %q or calls another system. this is not supported yet. write the item with the given name of the record", m.vals.items[id].name, path)
				bad = append(bad, hit)
				return
			}
		}
	}
	m.pathHitsOf(pm, sq, p)
	return bad
}
