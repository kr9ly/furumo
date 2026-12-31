package model

import "github.com/kr9ly/furumo/internal/syntax"

// 「references 名前: 種類 [..] subsets 相手 "説明"」。関連端は、同じレコードの相手の関連端が指すレコードしか指さない。
// 状態のグラフで、トリガーが終わった時点を調べる。調べ方は invariant と同じで、始まりの時点ですでに破れている
// 組み合わせ（外で作られた値）は、報告しない。

func (m *Model) resolveSubsets(ents []*syntax.Entity) {
	for _, e := range ents {
		for _, name := range sortedKeys(m.refs[e]) {
			r := m.refs[e][name]
			want := r.decl.Subsets
			if want == "" || r.target == nil {
				continue
			}
			sup := m.refs[e][want]
			switch {
			case sup == nil:
				m.errf(r.decl, "reference \"%s\" does not exist in entity \"%s\". subsets names a reference of the same entity", want, e.Name)
			case sup == r:
				m.errf(r.decl, "\"%s.%s\" cannot be a subset of itself", e.Name, name)
			case !sup.multi():
				m.errf(r.decl, "\"%s.%s\" points at one record. subsets names a reference of multiplicity [*]", e.Name, want)
			case sup.target != nil && sup.target != r.target:
				m.errf(r.decl, "\"%s.%s\" points at entity \"%s\", but \"%s.%s\" points at entity \"%s\"", e.Name, want, sup.target.Name, e.Name, name, r.target.Name)
			default:
				r.subsetOf = sup
			}
		}
	}
	for _, e := range ents {
		for _, name := range sortedKeys(m.refs[e]) {
			r := m.refs[e][name]
			if r.subsetOf == nil {
				continue
			}
			seen := map[*refEnd]bool{}
			cycle := false
			for x := r; x != nil; x = x.subsetOf {
				if seen[x] {
					cycle = x == r
					break
				}
				seen[x] = true
			}
			if cycle {
				m.errf(r.decl, "subsets makes a cycle at \"%s.%s\"", e.Name, name)
				r.subsetOf = nil
				continue
			}
			m.subsetRefs = append(m.subsetRefs, r)
			// 報告の位置。グラフは並行に作るので、ここで作っておく
			r.subsetInv = &syntax.Invariant{Node: r.decl.Node}
			if m.subsetInvs == nil {
				m.subsetInvs = map[*syntax.Invariant]*refEnd{}
			}
			m.subsetInvs[r.subsetInv] = r
		}
	}
}

// どちらかの関連端を変えるトリガーは、両方を読む（同じスライスに入れる）。
func (m *Model) readSubsets() {
	for _, u := range m.units {
		for _, r := range m.subsetRefs {
			a, b := r.anchor(), r.subsetOf.anchor()
			if a != nil && b != nil && (u.writes[a] || u.writes[b]) {
				u.reads[a], u.reads[b] = true, true
			}
		}
	}
}

// トリガーが終わった時点で調べる「subsets」。どちらかの関連端を変えるトリガーが対象。
func (m *Model) subsetChecks(u *unit) []unitInv {
	var out []unitInv
	for _, r := range m.subsetRefs {
		a, b := r.anchor(), r.subsetOf.anchor()
		if a == nil || b == nil || !u.writes[a] && !u.writes[b] {
			continue
		}
		out = append(out, unitInv{inv: r.subsetInv, subset: r})
	}
	return out
}

// 組み合わせ x で、あるレコードの r が、r.subsetOf に無いレコードを指すか。
func (g *graph) outsideSubset(x env, r *refEnd, fc fctx) bool {
	st := g.m.existStates[r.from]
	for i := 0; i < g.count[r.from]; i++ {
		if st != nil && g.m.existTracked[st] && !g.exists(x, r.from, i) {
			continue
		}
		rec := g.inst(r.from, i)
		sup := g.pointed(x, rec, r.subsetOf, fc)
		for name := range g.pointed(x, rec, r, fc) {
			if !sup[name] {
				return true
			}
		}
	}
	return false
}

// レコード rec の関連端 r が指すレコードの名前。組み合わせに無いキーは、初期値（指していない）。
func (g *graph) pointed(x env, rec string, r *refEnd, fc fctx) map[string]bool {
	out := map[string]bool{}
	value := func(owner string, ref *refEnd) string {
		ic := itContext(fc, ref.from, owner)
		k, v := g.f.key([]string{itName, ref.decl.Name}, ic)
		if v == nil || v.ref == nil {
			return syntax.Null
		}
		i, ok := x.get(k)
		if !ok || i < 0 || i >= len(v.st.Values) {
			return syntax.Null
		}
		return v.st.Values[i].Name
	}
	member := func(owner string, ref *refEnd, other string) bool {
		k, _ := g.f.memberVar(owner, ref, other)
		i, ok := x.get(k)
		return ok && i == 1
	}
	for i := 0; i < g.count[r.target]; i++ {
		other := g.inst(r.target, i)
		if st := g.m.existStates[r.target]; st != nil && g.m.existTracked[st] && !g.exists(x, r.target, i) {
			continue
		}
		switch {
		case r.inverseOf != nil && r.inverseOf.multi():
			out[other] = member(other, r.inverseOf, rec)
		case r.inverseOf != nil:
			out[other] = value(other, r.inverseOf) == rec
		case r.multi():
			out[other] = member(rec, r, other)
		default:
			out[other] = value(rec, r) == other
		}
		if !out[other] {
			delete(out, other)
		}
	}
	return out
}
