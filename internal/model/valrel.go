package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層の、関係をたどった項目（「キー.端末.番号」）。
//
// 同じ関係で決めた given（given 持ち主: キー.端末）があれば、その given の名前を付けた項目（「持ち主.番号」）として読む。
// 無ければ、関係の名前の並び（「キー.端末」）を given の名前と同じように項目の前に付けた名前にする。そのときたどれるのは、
// 多重度 1 の関連端だけ（0..1 は、指していると決めた経路かを、値の層はまだ調べない）。

// 名前を付けていない関係の given。name は「キー.端末」、base は「キー」の given。
type vRelGiven struct {
	name string
	ent  *syntax.Entity
	base *syntax.Given
	ends []string
}

// 名前の並び path（「キー.端末」）と同じ関係で決めた given の名前。名前の順。
func (m *Model) relGivenNames(path string) []string {
	var out []string
	for g, rel := range m.relGivens {
		name := rel.base
		for _, e := range rel.ends {
			name += "." + e.decl.Name
		}
		if name == path && !slices.Contains(out, g.Name) {
			out = append(out, g.Name)
		}
	}
	slices.Sort(out)
	return out
}

// トリガーの body の given からたどれる、値の行と after が読む、名前を付けていない関係。名前の順。
func (m *Model) valueRelGivens(body []syntax.Item, sc scope) []vRelGiven {
	if m.vals == nil {
		return nil
	}
	var paths []string
	for k := range m.vals.qualOf {
		if strings.Contains(k.qual, ".") && !slices.Contains(paths, k.qual) {
			paths = append(paths, k.qual)
		}
	}
	slices.Sort(paths)
	var out []vRelGiven
	for _, path := range paths {
		segs := strings.Split(path, ".")
		for _, it := range body {
			g, ok := it.(*syntax.Given)
			if !ok || g.Name != segs[0] {
				continue
			}
			ent, _ := m.givenEntity(g, sc)
			for _, s := range segs[1:] {
				r := m.refs[ent][s]
				if r == nil || r.decl.Mult != "1" {
					ent = nil
					break
				}
				ent = r.target
			}
			if ent != nil {
				out = append(out, vRelGiven{name: path, ent: ent, base: g, ends: segs[1:]})
			}
		}
	}
	return out
}
