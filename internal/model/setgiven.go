package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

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
	sc.sets[g.Name] = e
	return nil
}

func (m *Model) checkSetGiven(g *syntax.Given, sc scope) {
	e := sc.sets[g.Name]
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
