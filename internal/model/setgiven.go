package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合を受け取る given と、その entity。
type setOfRecords struct {
	given  *syntax.Given
	entity *syntax.Entity
}

// 集合を受け取る given（given 一覧: 会員 [*] { 状態 is 確定 }）を sc.sets に足す。並行に動く処理からも呼べる（m を変えない）。
// 条件は、checkSetGiven が確かめる。
func (m *Model) setGiven(g *syntax.Given, sc scope) error {
	if sc.screen != nil {
		return resolveErrf(g, "a given of [*] cannot be written in a screen. write it in an operation or an entry")
	}
	e, err := m.entityAt(g, g.Type, sc)
	if e == nil {
		return err
	}
	if sc.sets == nil {
		return resolveErrf(g, "a given of [*] can be written only in an operation or an entry")
	}
	sc.sets[g.Name] = setOfRecords{g, e}
	return nil
}

func (m *Model) checkSetGiven(g *syntax.Given, sc scope) {
	e := sc.sets[g.Name].entity
	if e == nil || g.Set == nil {
		return
	}
	inner := sc.child()
	inner.givens[g.Name] = e
	delete(inner.sets, g.Name)
	m.resolveSetCond(g, g.Set, g.Name, e, inner)
}

// 条件の左の名前は、受け取るレコードのもの。「一覧の名前.左の名前」にして、ふつうの条件と同じ検査をする。
func (m *Model) resolveSetCond(g *syntax.Given, x syntax.Expr, set string, e *syntax.Entity, sc scope) {
	switch x := x.(type) {
	case *syntax.Binary:
		m.resolveSetCond(g, x.Left, set, e, sc)
		m.resolveSetCond(g, x.Right, set, e, sc)
	case *syntax.Atom:
		name := strings.Join(x.Path, ".")
		switch {
		case x.Quant != "":
			m.errf(g, "%s cannot be written in the condition of a given. %q is the name of a state, a reference or an item of entity %q", x.Quant, name, e.Name)
		case x.Not && m.refs[e][x.Path[0]] == nil:
			m.errf(g, "\"is not\" cannot be written for %q. list the other values with |", name)
		case len(x.Path) == 1 && m.hasItemOf(m.owner[e], e.Name, name):
			// 項目の条件の相手は、値の層が確かめる
		case m.refs[e][x.Path[0]] == nil && findState(e.Items, x.Path[0]) == nil:
			m.errf(g, "\"%s\" is not a state, a reference or a value item of entity \"%s\"", name, e.Name)
		default:
			y := *x
			y.Path = append([]string{set}, x.Path...)
			m.resolveExpr(g, &y, sc)
		}
	}
}

// 集合についての条件（any 一覧、none 一覧、all 一覧.状態 is 確定、any 一覧 is 会員）を確かめる。
func (m *Model) resolveSetAtom(at syntax.Item, a *syntax.Atom, e *syntax.Entity, sc scope) {
	set, name := a.Path[0], strings.Join(a.Path, ".")
	switch {
	case a.Quant == "":
		m.errf(at, "\"%s\" is a set of records. write none, any, or all at the start of the condition", set)
	case len(a.Values) == 0 && len(a.Path) > 1:
		m.errf(at, "%s without \"is\" can be written only as \"any %s\" or \"none %s\"", a.Quant, set, set)
	case len(a.Values) > 0 && len(a.Path) == 1:
		if i := slices.IndexFunc(a.Values, func(v string) bool { return sc.givens[v] != e }); i >= 0 {
			m.errf(at, "\"%s\" is not a given of entity \"%s\", which \"%s\" contains", a.Values[i], e.Name, set)
		}
	case len(a.Path) > 1:
		inner := sc.child()
		inner.givens[set] = e
		delete(inner.sets, set)
		y := *a
		y.Quant = ""
		if findState(e.Items, a.Path[1]) == nil && m.refs[e][a.Path[1]] == nil {
			m.errf(at, "\"%s\" is not a state or a reference of entity \"%s\"", name, e.Name)
			return
		}
		m.resolveExpr(at, &y, inner)
	}
}

// ここから下は、状態のグラフが、集合についての条件を、その時点の値で調べる所。集合は、entity の件のうち、存在して、given の
// 条件に合うもの。ノードには何も持たない。値の項目の条件は、状態のグラフでは調べられないので、まだ扱わない。

// 件 inst を、itName の名前の given として読む文脈。
func itContext(fc fctx, e *syntax.Entity, inst string) fctx {
	givens := maps.Clone(fc.sc.givens)
	givens[itName] = e
	fc.sc.givens = givens
	same := maps.Clone(fc.same)
	if same == nil {
		same = map[string]string{}
	}
	same[itName] = inst
	fc.same = same
	return fc
}

// 条件の名前を書けない、件を指す名前。
const itName = "\x07件"

// 件についての条件。左の名前は、その件のもの。
func onIt(x syntax.Expr) syntax.Expr {
	switch x := x.(type) {
	case *syntax.Binary:
		return &syntax.Binary{Kind: x.Kind, Left: onIt(x.Left), Right: onIt(x.Right)}
	case *syntax.Atom:
		y := *x
		y.Path = append([]string{itName}, x.Path...)
		return &y
	}
	return x
}

// 集合についての条件 a が、件ごとに調べる条件。given の条件と、a が件の state か関連端を言うなら、その条件。
func setConds(a *syntax.Atom, set setOfRecords) (in, about syntax.Expr) {
	if set.given.Set != nil {
		in = onIt(set.given.Set)
	}
	if len(a.Path) > 1 {
		y := *a
		y.Quant, y.Path = "", a.Path[1:]
		about = onIt(&y)
	}
	return in, about
}

// 集合についての条件が読むキーを、組み合わせに展開する。
func (f *flow) expandSet(envs envSet, a *syntax.Atom, set setOfRecords, fc fctx) envSet {
	e := set.entity
	in, about := setConds(a, set)
	st := f.m.existStates[e]
	for i := 0; i < f.graph.count[e]; i++ {
		ic := itContext(fc, e, f.graph.inst(e, i))
		for _, x := range []syntax.Expr{in, about} {
			if x == nil {
				continue
			}
			for _, at := range atoms(x) {
				if key, v := f.key(at.Path, ic); v != nil {
					envs = f.expand(envs, key)
				}
			}
		}
		if st != nil && f.m.existTracked[st] {
			if key, v := f.key([]string{itName, syntax.ExistState}, ic); v != nil {
				envs = f.expand(envs, key)
			}
		}
	}
	return envs
}

// 組み合わせ x で、集合についての条件が成り立つか。
func (f *flow) setHolds(x env, a *syntax.Atom, set setOfRecords, fc fctx) bool {
	e := set.entity
	in, about := setConds(a, set)
	st := f.m.existStates[e]
	found, all := false, true
	for i := 0; i < f.graph.count[e]; i++ {
		if st != nil && f.m.existTracked[st] && !f.graph.exists(x, e, i) {
			continue
		}
		ic := itContext(fc, e, f.graph.inst(e, i))
		if in != nil && !f.holds(x, in, ic) {
			continue
		}
		// any 一覧 is 会員 は、その件が、書いた given のどれかと同じ件か
		ok := true
		switch {
		case about != nil:
			ok = f.holds(x, about, ic)
		case len(a.Values) > 0:
			ok = slices.ContainsFunc(a.Values, func(v string) bool { return fc.inst(v) == ic.inst(itName) })
		}
		found = found || ok
		all = all && ok
	}
	switch a.Quant {
	case "none":
		return !found
	case "any":
		return found
	}
	return all
}

// all が成り立たない形（合う件と合わない件）を探索するには、2件が要る。
func (g *graph) widenForSets() {
	for _, set := range g.m.setAtoms {
		if n := g.count[set.entity]; n > 0 && n < 2 {
			g.count[set.entity] = 2
		}
	}
}
