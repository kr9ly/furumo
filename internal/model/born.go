package model

import (
	"slices"
	"sort"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 外で作られて存在するようになったレコード（組み合わせ e の、存在するかのキー existKey）の関連端を決めた組み合わせを、全部返す。
// 多重度 1 は、存在するレコードのどれかを指す。0..1 は、external を宣言した関連端なら null かそのどれか、
// 宣言していなければ null。unique の組が、ほかの存在するレコードと
// 同じになる組み合わせは、返さない。多重度 * の関連端は、空のまま。
func (g *graph) born(e env, existKey string) []env {
	v := g.f.vars[existKey]
	var ent *syntax.Entity
	self := -1
	for x, st := range g.m.existStates {
		if st != v.st {
			continue
		}
		ent = x
		for i := 0; i < g.count[x]; i++ {
			if g.inst(x, i)+"." == v.prefix {
				self = i
			}
		}
	}
	if ent == nil || self < 0 {
		return []env{e}
	}
	return g.pointRefs(e, ent, self, sortedKeys(g.m.refs[ent]))
}

// ent の self 番のレコードの、names の関連端を決めた組み合わせを、全部返す。
func (g *graph) pointRefs(e env, ent *syntax.Entity, self int, names []string) []env {
	out := []env{e}
	prefix := g.inst(ent, self) + "."
	for _, name := range names {
		r := g.m.refs[ent][name]
		if r.decl.Inverse != "" || r.decl.Mult == "*" || r.decl.Mult == "0..1" && r.decl.External == nil || r.target == nil {
			continue
		}
		var next []env
		for _, x := range out {
			key, rv := g.f.refVar(prefix, nil, walked{ref: r}, fctx{})
			if r.decl.Mult == "0..1" {
				next = append(next, x)
			}
			for i := 0; i < g.count[r.target]; i++ {
				if !g.exists(x, r.target, i) {
					continue
				}
				if idx := valueIndex(rv.st, g.inst(r.target, i)); idx != absent {
					next = append(next, g.set(x, key, idx))
				}
			}
		}
		out = next
	}
	kept := out[:0]
	for _, x := range out {
		if !g.sharesUnique(x, ent, self) {
			kept = append(kept, x)
		}
	}
	return kept
}

// 組み合わせ e で、entity ent の i 番のレコードが存在するか。存在するかをノードに持たなければ、存在する。
func (g *graph) exists(e env, ent *syntax.Entity, i int) bool {
	st := g.m.existStates[ent]
	if st == nil || !g.m.existTracked[st] {
		return true
	}
	key, _ := g.f.register(g.inst(ent, i)+".", st, false)
	x := g.f.ensure(e, key)[0]
	return st.Values[x.val(key)].Name == syntax.ExistYes
}

// self 番のレコードと、unique の組が同じ、ほかの存在するレコードがあるか。null を含む組は、同じとしない。
func (g *graph) sharesUnique(e env, ent *syntax.Entity, self int) bool {
	for _, set := range g.m.uniqueSets(ent) {
		for i := 0; i < g.count[ent]; i++ {
			if i == self || !g.exists(e, ent, i) {
				continue
			}
			same := true
			for _, name := range set {
				r := g.m.refs[ent][name]
				if r == nil {
					same = false
					break
				}
				a, av := g.f.refVar(g.inst(ent, self)+".", nil, walked{ref: r}, fctx{})
				b, bv := g.f.refVar(g.inst(ent, i)+".", nil, walked{ref: r}, fctx{})
				p := pointsAt(av, g.f.ensure(e, a)[0].val(a))
				same = same && p != syntax.Null && p == pointsAt(bv, g.f.ensure(e, b)[0].val(b))
			}
			if same {
				return true
			}
		}
	}
	return false
}

// 始めから存在する、外で作られるレコード（create も delete も無く、存在するかをノードに持たない entity）の、スライスが
// 読むか変える関連端。entity と、関連端の名前の順。
func (g *graph) outsideRefs(sl *slice) ([]*syntax.Entity, map[*syntax.Entity][]string) {
	used := map[*syntax.Entity]map[string]bool{}
	for _, u := range sl.units {
		for r := range u.refs {
			e := r.from
			st := g.m.existStates[e]
			if externalOf(e) == nil || st != nil && g.m.existTracked[st] || r.inverseOf != nil || r.target == nil {
				continue
			}
			if used[e] == nil {
				used[e] = map[string]bool{}
			}
			used[e][r.decl.Name] = true
		}
	}
	var ents []*syntax.Entity
	names := map[*syntax.Entity][]string{}
	for e := range used {
		ents = append(ents, e)
		names[e] = sortedKeys(used[e])
	}
	sort.Slice(ents, func(a, b int) bool { return ents[a].Path+ents[a].Name < ents[b].Path+ents[b].Name })
	return ents, names
}

// 始めから存在する、外で作られるレコードが、unique の組を全部違えて関連端を指せるように、指す先の件数を増やす。
// 多重度 0..1 を含む組は、null があるので増やさない。自分の entity を指す組は、増やすと自分の件数も増えるので、除く。
func (g *graph) widenForUnique(sl *slice) {
	ents, used := g.outsideRefs(sl)
	for changed := true; changed; {
		changed = false
		for _, e := range ents {
			for _, set := range g.m.uniqueSets(e) {
				combos, targets := 1, []*syntax.Entity(nil)
				for _, name := range set {
					r := g.m.refs[e][name]
					if r == nil || r.decl.Mult != "1" || r.target == e || !slices.Contains(used[e], name) {
						targets = nil
						break
					}
					targets = append(targets, r.target)
					combos *= g.count[r.target]
				}
				if len(targets) == 0 || combos >= g.count[e] {
					continue
				}
				// 件数の少ない指す先を、1件増やす
				least := targets[0]
				for _, t := range targets[1:] {
					if g.count[t] < g.count[least] {
						least = t
					}
				}
				g.count[least]++
				changed = true
			}
		}
	}
}

// グラフの始めの組み合わせを、全部返す。外で作られるレコードのうち、始めから存在するものは、スライスが読むか変える
// 関連端が、pointRefs の規則で決まる値を持つ。指し方が1つも無ければ、null のままにする。
func (g *graph) starts(sl *slice) []env {
	ents, used := g.outsideRefs(sl)
	out := []env{g.f.newEnv()}
	for _, e := range ents {
		names := used[e]
		for i := 0; i < g.count[e]; i++ {
			var next []env
			for _, x := range out {
				if pointed := g.pointRefs(x, e, i, names); len(pointed) > 0 {
					next = append(next, pointed...)
				} else {
					next = append(next, x)
				}
			}
			out = next
		}
	}
	return out
}
