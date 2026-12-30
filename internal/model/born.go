package model

import "github.com/kr9ly/furumo/internal/syntax"

// 外で作られて存在するようになったレコード（組み合わせ e の、存在するかのキー existKey）の関連端を決めた組み合わせを、全部返す。
// 多重度 1 は、存在するレコードのどれかを指す。0..1 は、null か、そのどれか。unique の組が、ほかの存在するレコードと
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
	out := []env{e}
	if ent == nil || self < 0 {
		return out
	}
	for _, name := range sortedKeys(g.m.refs[ent]) {
		r := g.m.refs[ent][name]
		if r.decl.Inverse != "" || r.decl.Mult == "*" || r.target == nil {
			continue
		}
		var next []env
		for _, x := range out {
			key, rv := g.f.refVar(v.prefix, nil, walked{ref: r}, fctx{})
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
