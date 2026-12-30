package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合を受け取る given（[*]）を値が読むのに、同じ entity のほかの given がある操作は、エラーにする。
// ほかの given のレコードが集合に入っているかどうかを、値の層はまだ結び付けない。件数と合計を別々の値として解くので、
// 「全部の注文より、未出荷の注文が多い」「未出荷の注文が0件で、取り下げる注文が未出荷」のような、起きない値を準備する。
// レコードを delete したあとの件数も同じで、集合を始めの件数で解く。
// 条件が、同じ state の違う値を言う given どうしは、同じレコードにならないので、エラーにしない。
func (m *Model) checkSharedSetGivens() {
	vl := m.vals
	used := map[string]bool{} // 値が読む集合の given の名前で、前のトリガーにあったもの
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.trigger(tr)
		if !ok {
			continue
		}
		var givens []*syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				givens = append(givens, g)
			}
		})
		for i, set := range givens {
			if set.Mult != "*" {
				continue
			}
			if _, read := vl.collOf[set.Name]; !read {
				continue
			}
			// 一覧の項目は名前で1つなので、手順をまたぐと、2つの操作の集合が同じ件数と値になる
			if used[set.Name] {
				m.errf(set, "the set name %q is used in two operations, and values treat both as one set. give each set its own name", set.Name)
			}
			used[set.Name] = true
			e, _ := m.entityQuiet(set.Type, sc)
			for j, other := range givens {
				// 集合どうしは、1回だけ言う
				if i == j || other.Mult == "*" && j < i {
					if _, read := vl.collOf[other.Name]; i == j || read {
						continue
					}
				}
				if o, _ := m.entityQuiet(other.Type, sc); e == nil || o != e || disjointGivens(set, other) {
					continue
				}
				m.errf(other, "values read the set %q, and the given %q has the same entity. furumo does not yet relate them in values, so it could prepare values that cannot happen, such as a record that is missing from a set it belongs to. give the two conditions different values of one state, or do not read the set in values", set.Name, other.Name)
			}
		}
		m.checkMemberGivens(givens, sc)
	}
}

// 値が関連端の集合「元.会員」を読むのに、その集合に入ると決まる given がある操作は、エラーにする。会員の「グループ」が 元 だと
// 条件で言う形と、元 を「一件.グループ」と決める形。件数と合計が、その1件を含まない値で解かれる。
func (m *Model) checkMemberGivens(givens []*syntax.Given, sc scope) {
	for _, x := range givens {
		e, _ := m.givenEntity(x, sc)
		for _, rel := range sortedKeys(m.refs[e]) {
			r := m.refs[e][rel]
			if _, read := m.vals.collOf[x.Name+"."+rel]; !read || r.inverseOf == nil {
				continue
			}
			field := r.inverseOf.decl.Name
			for _, g := range givens {
				in := len(x.Type) == 2 && x.Type[0] == g.Name && x.Type[1] == field
				for _, c := range g.Where {
					in = in || c.Field == field && c.Name == x.Name
				}
				if in {
					m.errf(g, "values read %q, and the given %q is one of its records. furumo does not yet relate them in values, so it could prepare values that cannot happen, such as an empty %q. do not read it in values", x.Name+"."+rel, g.Name, x.Name+"."+rel)
				}
			}
		}
	}
}

// 2つの given の条件が、同じ項目の違う値を言うので、同じレコードにならないか。
func disjointGivens(a, b *syntax.Given) bool {
	av, bv := givenValues(a), givenValues(b)
	for field, x := range av {
		if y, ok := bv[field]; ok && !slices.ContainsFunc(x, func(v string) bool { return slices.Contains(y, v) }) {
			return true
		}
	}
	return false
}

// given の条件が「項目 is 値」で言う値（and でつないだもの）。
func givenValues(g *syntax.Given) map[string][]string {
	out := map[string][]string{}
	for _, c := range g.Where {
		out[c.Field] = []string{c.Name}
	}
	var walk func(x syntax.Expr)
	walk = func(x syntax.Expr) {
		switch x := x.(type) {
		case *syntax.Binary:
			if x.Kind == "and" {
				walk(x.Left)
				walk(x.Right)
			}
		case *syntax.Compare:
			if x.Op != "is" || x.Left == nil || len(x.Left.Path) != 1 {
				return
			}
			values := x.Values
			if r := x.Right; r != nil && len(r.Path) == 1 {
				values = []string{r.Path[0]}
			}
			if len(values) > 0 {
				out[x.Left.Path[0]] = values
			}
		}
	}
	walk(g.Set)
	return out
}

// 経路で、「delete all」で全部消したあとの集合を読むもの。値の層は、集合を始めの件数のまま解くので、起きない値を準備する。
// 消す前に読む分岐は、そのまま解ける。
func (m *Model) deletedSetBad(sq *sequence, p *keptPath) (bad []staleHit) {
	if m.vals == nil || !slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.rel().cleared != "" || ev.rel().bulkDelete }) {
		return nil
	}
	sh := m.vals.vShared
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
			if id < 0 {
				continue
			}
			it := &sh.items[id]
			if it.coll == "" {
				continue
			}
			parent := id
			if it.parent >= 0 {
				parent = it.parent
			}
			if m.clearedRead(p.trace[:before], it.coll, sh.collEnd[parent]) {
				hit.why = fmt.Sprintf("reads the set %q after \"delete all\" removes its records. furumo does not yet count the set as empty there. read the set before \"delete all\"", it.coll)
				bad = append(bad, hit)
				return
			}
		}
	}
	m.pathHitsOf(pm, sq, p)
	return bad
}

// trace の「delete all」が、集合 coll のレコードを消したかもしれないか。関連端の集合は、同じ端で、持ち主が別のレコードだと
// 決まらなければ、消したとする。
func (m *Model) clearedRead(trace []traceEvent, coll string, end *refEnd) bool {
	owner, _, isEnd := cutLast(coll)
	for _, ev := range trace {
		r := ev.rel()
		if r.bulkDelete && r.bulk.Name == coll {
			return true
		}
		c := r.cleared
		if c == "" {
			continue
		}
		if !isEnd && slices.ContainsFunc(r.from, func(g *syntax.Given) bool { return g.Name == coll }) {
			return true
		}
		from, _, ok := cutLast(c)
		if !ok || !isEnd || end == nil || m.collEnd(c) != end {
			continue
		}
		if same, decided := sameGiven(trace, from, owner); same || !decided {
			return true
		}
	}
	return false
}

func cutLast(path string) (head, last string, ok bool) {
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		return "", path, false
	}
	return path[:i], path[i+1:], true
}
