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
// 多重度 1 の関連端と、
// 経路の条件が指していると決めた 0..1 の関連端（is not null か、is given）。

// 名前を付けていない関係の given。name は「キー.端末」、base は「キー」の given。
type vRelGiven struct {
	name string
	ent  *syntax.Entity
	base *syntax.Given
	ends []string
	// 経路の条件が指していると決めていなければ読めない、多重度 0..1 の関連端までの名前の並び（「会員.統合先」）
	need []string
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
			var need []string
			for i, s := range segs[1:] {
				r := m.refs[ent][s]
				if r == nil || r.multi() {
					ent = nil
					break
				}
				if r.decl.Mult != "1" {
					need = append(need, strings.Join(segs[:i+2], "."))
				}
				ent = r.target
			}
			if ent != nil {
				out = append(out, vRelGiven{name: path, ent: ent, base: g, ends: segs[1:], need: need})
			}
		}
	}
	return out
}

// 経路の条件が、need の関連端の全部が指していると決めているか。
func (m *Model) linkedOn(p *keptPath, need []string) bool {
	for _, path := range need {
		name := path
		if names := m.relGivenNames(path); len(names) == 1 {
			name = names[0]
		}
		if !slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.linked == path || ev.same[0] == name }) {
			return false
		}
	}
	return true
}
