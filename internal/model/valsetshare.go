package model

import (
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合を受け取る given（[*]）を値が読むのに、同じ entity のほかの given がある操作は、エラーにする。
// ほかの given のレコードが集合に入っているかどうかを、値の層はまだ結び付けない。件数と合計を別々の値として解くので、
// 「全部の注文より、未出荷の注文が多い」「未出荷の注文が0件で、取り下げる注文が未出荷」のような、起きない値を準備する。
// レコードを delete したあとの件数も同じで、集合を始めの件数で解く。
// 条件が、同じ state の違う値を言う given どうしは、同じレコードにならないので、エラーにしない。
func (m *Model) checkSharedSetGivens() {
	vl := m.vals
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
