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
				note(m.entryBody(sys.Entries[ename]))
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
			note(sys, m.entryBody(sys.Entries[ename]))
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
		body, _, sc, ok := m.valueTrigger(tr)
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
		case ev.rel().changed != nil && (ev.rel().changeOwner == "" || ev.rel().changeFrom != "") && slices.Contains(ends, ev.rel().changed):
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
			// 呼び出しの結果の after は、返ったあとに読み書きする。その呼び出し自体を待ったことも数える
			if p.trace[before].kind == "call" {
				before++
			}
		} else {
			for _, row := range m.vals.points[point].rows {
				items = exprItems(row.expr, items)
			}
		}
		for _, id := range items {
			path := m.vals.items[id].qual
			if strings.Contains(path, ".") && m.movedBefore(sq, p, path, before) {
				hit.why = m.movedWhy(sq, p, m.vals.items[id].name, path, before)
				bad = append(bad, hit)
				return
			}
		}
	}
	m.pathHitsOf(pm, sq, p)
	return bad
}

// 読み替えた分岐点の鍵。path の項目を、given の項目にしたもの。
type variantKey struct {
	point int32
	given string
}

// 分岐点の行が読む、関係をたどる名前。
func (m *Model) movedPathsOf(pt *vPoint) (paths []string) {
	for _, row := range pt.rows {
		for _, id := range exprItems(row.expr, nil) {
			if q := m.vals.items[id].qual; strings.Contains(q, ".") && !slices.Contains(paths, q) {
				paths = append(paths, q)
			}
		}
	}
	return paths
}

// path の先を付け替える move の、遷移先の given の名前。
func (m *Model) targetsOf(path string) (out []string) {
	last := path[strings.LastIndexByte(path, '.')+1:]
	refs := m.movedRefs()
	for _, name := range sortedKeys(refs) {
		if name[strings.LastIndexByte(name, '.')+1:] != last {
			continue
		}
		for _, g := range refs[name] {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
	}
	return out
}

// 読み替えた after の鍵。
type afterVariantKey struct {
	after afterRef
	given string
}

// 関係をたどる名前を1つ読む分岐点と after を、遷移先の given ごとに複製し、項目をその given の項目にする。
func (m *Model) movedVariants() {
	vl := m.vals
	if len(m.movedRefs()) == 0 {
		return
	}
	n := len(vl.points)
	for i := 0; i < n; i++ {
		pt := vl.points[i]
		if pt.state != nil {
			continue
		}
		paths := m.movedPathsOf(pt)
		if len(paths) != 1 {
			continue
		}
		for _, g := range m.targetsOf(paths[0]) {
			item := vl.itemOfGiven(paths[0], g)
			c := *pt
			c.variant = true
			c.rows = slices.Clone(pt.rows)
			for r := range c.rows {
				c.rows[r].expr = rewriteItems(c.rows[r].expr, item)
				c.rows[r].quals = slices.Clone(c.rows[r].quals)
				for k, q := range c.rows[r].quals {
					c.rows[r].quals[k] = item(q)
				}
			}
			j := int32(len(vl.points))
			vl.points = append(vl.points, &c)
			b := vl.blocks[pt.block]
			b.points = append(b.points, j)
			if vl.variants == nil {
				vl.variants = map[variantKey]int32{}
			}
			vl.variants[variantKey{int32(i), g}] = j
		}
	}
	for bi, b := range vl.blocks {
		n := len(b.afters)
		for ai := 0; ai < n; ai++ {
			m.afterVariants(afterRef{int32(bi), int32(ai)})
		}
	}
}

// 項目の番号を、path の項目なら given g の項目にする。
func (vl *valueLayer) itemOfGiven(path, g string) func(int32) int32 {
	return func(id int32) int32 {
		if id >= 0 && vl.items[id].qual == path {
			return vl.addQual(vl.items[id].base, g)
		}
		return id
	}
}

func (m *Model) movedPathsOfAfter(a *vAfter) (paths []string) {
	for _, id := range afterReads(a) {
		if id < 0 {
			continue
		}
		if q := m.vals.items[id].qual; strings.Contains(q, ".") && !slices.Contains(paths, q) {
			paths = append(paths, q)
		}
	}
	return paths
}

func (m *Model) afterVariants(ar afterRef) {
	vl := m.vals
	b := vl.blocks[ar.block]
	a := b.afters[ar.idx]
	paths := m.movedPathsOfAfter(a)
	if len(paths) != 1 {
		return
	}
	for _, g := range m.targetsOf(paths[0]) {
		item := vl.itemOfGiven(paths[0], g)
		c := *a
		c.variant = true
		c.tos = slices.Clone(a.tos)
		for i := range c.tos {
			c.tos[i].item = item(c.tos[i].item)
			c.tos[i].val = rewriteOperand(c.tos[i].val, item)
		}
		c.iss = slices.Clone(a.iss)
		for i := range c.iss {
			c.iss[i].item = item(c.iss[i].item)
			c.iss[i].val = rewriteOperand(c.iss[i].val, item)
			c.iss[i].expr = rewriteItems(c.iss[i].expr, item)
		}
		c.quals = slices.Clone(a.quals)
		for k, q := range c.quals {
			c.quals[k] = item(q)
		}
		if vl.afterVariants == nil {
			vl.afterVariants = map[afterVariantKey]int32{}
		}
		vl.afterVariants[afterVariantKey{ar, g}] = int32(len(b.afters))
		b.afters = append(b.afters, &c)
	}
}

// 式の項目を item で置き換えた写し。
func rewriteItems(e *vExpr, item func(int32) int32) *vExpr {
	if e == nil {
		return nil
	}
	c := *e
	c.a, c.b = rewriteItems(e.a, item), rewriteItems(e.b, item)
	c.l, c.r = rewriteOperand(e.l, item), rewriteOperand(e.r, item)
	c.args = slices.Clone(e.args)
	for i := range c.args {
		c.args[i] = rewriteOperand(c.args[i], item)
	}
	return &c
}

func rewriteOperand(o vOperand, item func(int32) int32) vOperand {
	if o.arith != nil {
		a := *o.arith
		a.l, a.r = rewriteOperand(a.l, item), rewriteOperand(a.r, item)
		o.arith = &a
	}
	o.item = item(o.item)
	return o
}

// 経路の記録の位置 before で読む分岐点 pi の、読み替えた分岐点。読み替えなければ pi。
func (m *Model) variantAt(sq *sequence, p *keptPath, pi int32, before int) int32 {
	vl := m.vals
	if len(vl.variants) == 0 {
		return pi
	}
	paths := m.movedPathsOf(vl.points[pi])
	if len(paths) != 1 {
		return pi
	}
	if given, ok := m.givenAt(sq, p, paths[0], before); ok {
		if j, ok := vl.variants[variantKey{pi, given}]; ok {
			return j
		}
	}
	return pi
}

// 経路の記録の位置 before で path が指しているレコードの given の名前。分からなければ偽。
// ほかの system を待ったあとは、同じ経路の move が最後の関連端を付け替えるまで分からない。途中の関連端を付け替える操作が
// あれば、待っているあいだに持ち主が変わりうるので、そのあとも分からない。
func (m *Model) givenAt(sq *sequence, p *keptPath, path string, before int) (string, bool) {
	ends := m.pathEnds(sq, p, path)
	if len(ends) == 0 {
		return "", false
	}
	movedEnds := m.movedEnds()
	middleMoves := slices.ContainsFunc(ends[:len(ends)-1], func(e *refEnd) bool { return movedEnds[e] })
	given := ""
	for _, ev := range p.trace[:before] {
		switch {
		case ev.kind == "call" && ev.callee != "" && ev.from != ev.to:
			if middleMoves {
				return "", false
			}
			given = ""
		case ev.rel().changed != nil && ev.rel().changed == ends[len(ends)-1]:
			given = ev.rel().changeItem
		case ev.rel().changed != nil && slices.Contains(ends, ev.rel().changed):
			return "", false
		}
	}
	return given, given != ""
}

// 経路の after ar が読み書きする、読み替えた after。読み替えなければ ar。位置は movedBad と同じで、呼び出しの結果の after は返ったあと。
func (m *Model) afterVariantAt(sq *sequence, p *keptPath, ar afterRef, before int) afterRef {
	vl := m.vals
	if len(vl.afterVariants) == 0 || sq == nil {
		return ar
	}
	paths := m.movedPathsOfAfter(vl.blocks[ar.block].afters[ar.idx])
	if len(paths) != 1 {
		return ar
	}
	if p.trace[before].kind == "call" {
		before++
	}
	if given, ok := m.givenAt(sq, p, paths[0], before); ok {
		if j, ok := vl.afterVariants[afterVariantKey{ar, given}]; ok {
			ar.idx = j
		}
	}
	return ar
}

// 関係をたどる名前 path が、付け替えることのある関連端をたどるか。
func (m *Model) pathMayMove(path string) bool {
	moved := m.movedEnds()
	if len(moved) == 0 {
		return false
	}
	segs := strings.Split(path, ".")
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			sc := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
			for _, it := range m.entryBody(sys.Entries[ename]) {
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
					if moved[r] {
						return true
					}
					ent = r.target
				}
			}
		}
	}
	return false
}

// 付け替えたあとか、待ったあとに読む項目 name の、直し方。path は name の中の、関係をたどる名前。
func (m *Model) movedWhy(sq *sequence, p *keptPath, name, path string, before int) string {
	ends := m.pathEnds(sq, p, path)
	waited := slices.ContainsFunc(p.trace[:before], func(ev traceEvent) bool {
		return ev.kind == "call" && ev.callee != "" && ev.from != ev.to
	})
	if !waited || len(ends) == 0 {
		return fmt.Sprintf("reads %q after a move changes the record that %q points at. write the item with the given name of the record it reads", name, path)
	}
	segs := strings.Split(path, ".")
	head := segs[0] + "." + segs[1]
	rest := strings.TrimPrefix(name, head+".")
	return fmt.Sprintf("reads %q after the path waits for another system, and another operation can move %q while it waits. to read the record at the start, write \"given 名前: %s\" and read \"名前.%s\". to read the record after the wait, write a given of entity %q, split with \"when %s is 名前\", and read \"名前.%s\"",
		name, path, head, rest, ends[0].target.Name, head, rest)
}
