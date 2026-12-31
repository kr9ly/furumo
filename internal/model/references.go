package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// レコードのあいだの関係。entity の中の「references 名前: 種類 多重度 [inverse もとの名前] "説明"」が、関連端を1つ宣言する。
// 関連端は、ほかのレコード（同じ種類を含む）を指す。逆方向（inverse）は、もとの方向から導く。値を変えられるのは、もとの方向だけ。

// 関連端。
type refEnd struct {
	decl   *syntax.Reference
	from   *syntax.Entity // 関連端を宣言した entity
	target *syntax.Entity // 指す先の entity。解決できなければ nil
	// 逆方向なら、もとの方向の関連端。もとの方向なら nil
	inverseOf *refEnd
	// もとの方向なら、逆方向として宣言した関連端。無ければ nil
	inverse *refEnd
	// setup の照合（prior.go）で、この関連端の値を比べるための、固定の state。値は「null」と「linked」。
	// 多重度 * なら、値は「含まない」と「含む」（相手ごとの変数を、まとめて1つの state として比べる）
	canon *syntax.State
	// もとの方向なら、スライスに入れるときの代わりの state（anchor）
	slot *syntax.State
	// 「subsets 名前」の相手。この関連端は、相手が指すレコードしか指さない
	subsetOf *refEnd
	// subsets を破ったことを報告する位置
	subsetInv *syntax.Invariant
}

// 多重度が * か（いくつものレコードを指す）。
func (r *refEnd) multi() bool { return r.decl.Mult == "*" }

// 関係で決めた given（given 端末: キー.端末）。base の given から、関連端を順にたどった先のレコード。
type relGiven struct {
	base   string
	ends   []*refEnd
	entity *syntax.Entity
}

// entity の関連端を表に入れる。名前が state、many、ほかの関連端と重なれば、エラーにする。
func (m *Model) addRefs(e *syntax.Entity) {
	names := map[string]syntax.Item{}
	for _, it := range e.Items {
		switch it := it.(type) {
		case *syntax.State:
			names[it.Name] = it
		case *syntax.Many:
			names[it.Name] = it
			if !hasState(it.Items) {
				if m.manyExist == nil {
					m.manyExist = map[*syntax.Many]*syntax.State{}
				}
				m.manyExist[it] = &syntax.State{Name: manyExistName, Values: []*syntax.Value{{Name: manyExistName, Items: []syntax.Item{&syntax.Describe{Text: it.Name}}}}}
			}
			for _, x := range it.Items {
				if r, ok := x.(*syntax.Reference); ok {
					m.errf(r, "references cannot be written inside many \"%s\". write it directly in entity \"%s\"", it.Name, e.Name)
				}
			}
		}
	}
	for _, it := range e.Items {
		r, ok := it.(*syntax.Reference)
		if !ok {
			continue
		}
		if first := names[r.Name]; first != nil {
			m.dup(r, "state, many, or reference", r.Name, first)
			continue
		}
		names[r.Name] = r
		if x := r.External; x != nil {
			switch {
			case externalOf(e) == nil:
				m.errf(x, "external on reference \"%s\" needs external in entity \"%s\"", r.Name, e.Name)
			case r.Inverse != "":
				m.errf(x, "external cannot be written on an inverse reference. write it on the reference \"%s\" is the inverse of", r.Name)
			case r.Mult == "1":
				m.errf(x, "external cannot be written on a [1] reference. it always points at a record")
			case r.Mult == "*":
				m.errf(x, "external cannot be written on a [*] reference. it starts with no records")
			}
		}
		if m.refs == nil {
			m.refs = map[*syntax.Entity]map[string]*refEnd{}
		}
		if m.refs[e] == nil {
			m.refs[e] = map[string]*refEnd{}
		}
		canon := &syntax.State{Name: r.Name, Values: []*syntax.Value{{Name: syntax.Null}, {Name: "linked"}}}
		if r.Mult == "*" {
			canon = &syntax.State{Name: r.Name, Values: []*syntax.Value{{Name: "含まない"}, {Name: "含む"}}}
		}
		m.refs[e][r.Name] = &refEnd{decl: r, from: e, canon: canon,
			slot: &syntax.State{Node: syntax.Node{Kind: "state", Line: r.Line, Path: r.Path}, Name: r.Name}}
	}
}

// 関連端の指す先の種類と、逆方向の相手を解決する。全部の system の entity を表に入れたあとに呼ぶ。
func (m *Model) resolveRefs() {
	var ents []*syntax.Entity
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		for _, en := range sortedKeys(sys.Entities) {
			ents = append(ents, sys.Entities[en])
		}
	}
	for _, e := range ents {
		sys := m.Systems[m.owner[e]]
		for _, name := range sortedKeys(m.refs[e]) {
			r := m.refs[e][name]
			t, err := m.entityAt(r.decl, r.decl.Type, scope{sys: sys})
			if err != nil {
				m.report(err)
				m.unresolvedRef = true
			}
			r.target = t
		}
	}
	for _, e := range ents {
		for _, name := range sortedKeys(m.refs[e]) {
			r := m.refs[e][name]
			if r.decl.Inverse == "" || r.target == nil {
				continue
			}
			orig := m.refs[r.target][r.decl.Inverse]
			switch {
			case orig == nil:
				m.errf(r.decl, "reference \"%s\" does not exist in entity \"%s\". inverse names the reference this one is the inverse of", r.decl.Inverse, r.target.Name)
			case orig.decl.Inverse != "":
				m.errf(r.decl, "\"%s\" is itself an inverse of \"%s\". inverse names a reference that is not an inverse", r.decl.Inverse, orig.decl.Inverse)
			case orig.target != nil && orig.target != e:
				m.errf(r.decl, "\"%s.%s\" points at entity \"%s\", not \"%s\". the inverse of a reference is declared in the entity it points at", r.target.Name, orig.decl.Name, orig.target.Name, e.Name)
			case orig.inverse != nil:
				m.errf(r.decl, "\"%s.%s\" already has an inverse \"%s\". declare one inverse for a reference", r.target.Name, orig.decl.Name, orig.inverse.decl.Name)
			default:
				r.inverseOf = orig
				r.slot = orig.slot
				orig.inverse = r
			}
		}
	}
	m.resolveSubsets(ents)
}

// 名前の並び（given.関連端.….state など）をたどった結果。
type walked struct {
	entity *syntax.Entity // 最後の名前の手前の entity（最後が関連端なら、その関連端を持つ entity）
	state  *syntax.State  // 最後の名前が state なら、その state
	ref    *refEnd        // 最後の名前が関連端なら、その関連端
	many   bool           // 途中に many を通ったか
	// 多重度が * の関連端を通ったか（最後の関連端を含む）。many と同じく、any、none、all を書く
	multi bool
}

// given から始まる名前の並びをたどる。途中の名前は、関連端か many（many は最後の名前の1つ手前だけ）。
// 最後の名前は、state か関連端。エラーは、at の位置のものとして返す。並行に動く処理からも呼べる。
func (m *Model) walkPath(at syntax.Item, path []string, sc scope) (walked, error) {
	var w walked
	var lastMany *syntax.Many
	e := sc.givens[path[0]]
	if e == nil {
		return w, resolveErrf(at, "\"%s\" is not a given or a parameter", path[0])
	}
	items := e.Items
	for i := 1; i < len(path)-1; i++ {
		seg := path[i]
		if r := m.refs[e][seg]; r != nil && !w.many {
			if r.target == nil {
				return w, resolveErrf(at, "the entity of reference \"%s\" is not resolved", seg)
			}
			w.multi = w.multi || r.multi()
			e, items = r.target, r.target.Items
			continue
		}
		var mn *syntax.Many
		for _, it := range items {
			if c, ok := it.(*syntax.Many); ok && c.Name == seg {
				mn = c
			}
		}
		if mn == nil || i != len(path)-2 {
			if w.many {
				return w, resolveErrf(at, "a many state is referred to as \"….many.state\". \"%s\" is too long", strings.Join(path, "."))
			}
			return w, resolveErrf(at, "many or reference \"%s\" does not exist in entity \"%s\"", seg, e.Name)
		}
		items, w.many = mn.Items, true
		lastMany = mn
	}
	w.entity = e
	name := path[len(path)-1]
	if !w.many {
		if r := m.refs[e][name]; r != nil {
			if r.target == nil {
				return w, resolveErrf(at, "the entity of reference \"%s\" is not resolved", name)
			}
			w.ref = r
			w.multi = w.multi || r.multi()
			return w, nil
		}
	}
	if st := findState(items, name); st != nil {
		w.state = st
		return w, nil
	}
	if lastMany != nil && name == manyExistName {
		if st := m.manyExist[lastMany]; st != nil {
			w.state = st
			return w, nil
		}
	}
	return w, resolveErrf(at, "state \"%s\" does not exist in \"%s\"", name, strings.Join(path[:len(path)-1], "."))
}

// 型が「given の名前.関連端…」の given か。先頭が、この位置で見える given か引数の名前なら、関係で決める given として読む。
func isRelation(g *syntax.Given, sc scope) bool {
	return len(g.Type) >= 2 && sc.givens[g.Type[0]] != nil
}

// 関係で決める given を解決する。たどる関連端は、多重度が 1 か 0..1。
func (m *Model) relationOf(g *syntax.Given, sc scope) (*relGiven, error) {
	rel := &relGiven{base: g.Type[0]}
	e := sc.givens[g.Type[0]]
	for _, seg := range g.Type[1:] {
		r := m.refs[e][seg]
		if r == nil {
			return nil, resolveErrf(g, "reference \"%s\" does not exist in entity \"%s\"", seg, e.Name)
		}
		if r.target == nil {
			return nil, resolveErrf(g, "the entity of reference \"%s\" is not resolved", seg)
		}
		if r.multi() {
			return nil, resolveErrf(g, "\"%s\" points at any number of records (multiplicity *). a given is decided only through references of multiplicity 1 or 0..1", seg)
		}
		rel.ends = append(rel.ends, r)
		e = r.target
	}
	rel.entity = e
	return rel, nil
}

// given の entity。関係で決める given は、名前の解決で決めた entity。ほかは、型の名前から解決する。
// 名前の解決が終わったあとに呼ぶ。並行に動く処理からも呼べる。
func (m *Model) givenEntity(g *syntax.Given, sc scope) (*syntax.Entity, error) {
	if rel := m.relGivens[g]; rel != nil {
		return rel.entity, nil
	}
	return m.entityQuiet(g.Type, sc)
}

// null を書く所。多重度 1 の関連端は、読む時点では必ず指している。null は、最初に1回結ぶ move の遷移元にだけ書ける
const (
	nullInCond = iota
	nullInFrom
	nullInTo
)

// 関連端の条件の値（is null、is 統合先）と、move の遷移元と遷移先を確かめる。値は null か、指す先と同じ entity の given か引数。
func (m *Model) checkRefValues(at syntax.Item, path []string, r *refEnd, values []string, sc scope, where int) {
	for _, v := range values {
		if v == syntax.Null {
			name := strings.Join(path, ".")
			switch {
			case r.decl.Mult == "0..1":
			case r.decl.Mult == "1" && where == nullInFrom:
			case r.decl.Mult == "1" && where == nullInCond:
				m.errf(at, "\"%s\" has multiplicity 1: it always points at a record where it is read. null cannot be compared with it", name)
			case r.decl.Mult == "1":
				m.errf(at, "\"%s\" has multiplicity 1: it always points at a record once linked. null can be written only as a source value of move", name)
			default:
				m.errf(at, "\"%s\" has multiplicity %s. null can be written only for a reference of multiplicity 0..1 or 1", name, r.decl.Mult)
			}
			continue
		}
		if v == syntax.Others && where == nullInFrom {
			continue
		}
		// 指す先が宣言されていないエラーは出した
		if r.target == nil {
			continue
		}
		g := sc.givens[v]
		switch {
		case g == nil:
			m.errf(at, "\"%s\" is a reference. compare it with null or with a given of entity \"%s\". \"%s\" is not a given or a parameter", strings.Join(path, "."), r.target.Name, v)
		case g != r.target:
			m.errf(at, "\"%s\" points at entity \"%s\". \"%s\" is a given of entity \"%s\"", strings.Join(path, "."), r.target.Name, v, g.Name)
		}
	}
}

// 関連端を変える move（move 統合元.統合先: null to 統合先）を確かめる。
func (m *Model) resolveRefMove(mv *syntax.Move, w walked, sc scope) {
	r, name := w.ref, strings.Join(mv.Target, ".")
	if r.inverseOf != nil {
		m.errf(mv, "\"%s\" is the inverse of \"%s.%s\". an inverse cannot be changed. change \"%[2]s.%[3]s\"", name, r.target.Name, r.inverseOf.decl.Name)
		return
	}
	if w.multi {
		m.errf(mv, "\"%s\" goes through a reference of multiplicity *. move changes a reference that points at one record", name)
		return
	}
	if mv.All {
		m.errf(mv, "\"%s\" is not a many state. all cannot be written", name)
	}
	if owner := m.owner[w.entity]; owner != sc.sys.Name {
		m.errf(mv, "\"%s\" is a reference of an entity owned by system \"%s\". it cannot be changed from system \"%s\". to change it, call an entry or operation of system \"%[2]s\"", name, owner, sc.sys.Name)
	}
	if len(mv.FromConds) > 0 || len(mv.Inits) > 0 {
		m.errf(mv, "\"%s\" is a reference. conditions or values in { } cannot be written for it", name)
	}
	m.checkRefValues(mv, mv.Target, r, mv.From, sc, nullInFrom)
	m.checkRefValues(mv, mv.Target, r, []string{mv.To}, sc, nullInTo)
}

// 関連端についての条件（when 統合元.統合先 is null、case any 会員.統合元 is 統合元）を確かめる。
func (m *Model) resolveRefCond(at syntax.Item, a *syntax.Atom, w walked, sc scope) {
	name := strings.Join(a.Path, ".")
	if w.multi && a.Quant == "" {
		m.errf(at, "\"%s\" points at any number of records (multiplicity *). write none, any, or all at the start of the condition", name)
	}
	if !w.multi && a.Quant != "" {
		m.errf(at, "\"%s\" points at one record. %s cannot be written", name, a.Quant)
	}
	m.checkRefValues(at, a.Path, w.ref, a.Values, sc, nullInCond)
}

// 名前の解決のあとに、given を sc に足す（フロー解析、経路の探索、状態のグラフが、文を読む順に足す）。
// 関係で決める given は、たどった関係も sc.rels に足す。
func (m *Model) putGiven(sc scope, g *syntax.Given) {
	// 集合を受け取る given は、レコードの名前にしない
	if sc.givens[g.Name] != nil || g.Mult == "*" {
		return
	}
	if e, _ := m.givenEntity(g, sc); e != nil {
		sc.givens[g.Name] = e
		sc.noteAbsent(g)
	}
	if rel := m.relGivens[g]; rel != nil && sc.rels != nil {
		sc.rels[g.Name] = rel
	}
}

// 名前の並びの途中の関係のたどりを、そこで決めた given の名前に置き換える（キー.端末.状態 は 端末.状態）。
// 置き換えるのは、たどった先をさらに読む所だけ。関連端そのもの（キー.端末）は置き換えない。置き換えなければ path を返す。
func canonPath(path []string, sc scope) []string {
	// 多く呼ばれるので、置き換えの無い形は、呼び出し先を作らずに返せるように、分ける
	if len(path) < 3 {
		return path
	}
	return canonRelPath(path, sc)
}

func canonRelPath(path []string, sc scope) []string {
	if len(sc.rels) == 0 && len(sc.now) == 0 {
		return path
	}
next:
	for changed := true; changed && len(path) >= 3; {
		changed = false
		for n := len(path) - 1; n >= 2 && len(sc.now) > 0; n-- {
			if to, ok := sc.now[strings.Join(path[:n], ".")]; ok {
				if to == "" {
					return path
				}
				path = append([]string{to}, path[n:]...)
				changed = true
				continue next
			}
		}
		if sc.stale {
			return path
		}
		best, bestLen := "", 0
		for name, rel := range sc.rels {
			n := len(rel.ends)
			if rel.base != path[0] || n+1 >= len(path) {
				continue
			}
			match := true
			for i, r := range rel.ends {
				match = match && path[1+i] == r.decl.Name
			}
			if match && (n > bestLen || n == bestLen && name < best) {
				best, bestLen = name, n
			}
		}
		if best != "" {
			path = append([]string{best}, path[1+bestLen:]...)
			changed = true
		}
	}
	return path
}

// 分岐の検査（checkFork）で、関連端が取りうる値。null（多重度 0..1 のとき）、指す先と同じ entity の given、どの given でもないレコード。
// 多重度 1 の関連端は、読む時点では必ず指しているので、null を取らない。
func refAxisValues(r *refEnd, sc scope) []string {
	var out []string
	if r.decl.Mult == "0..1" {
		out = append(out, syntax.Null)
	}
	for _, name := range sortedKeys(sc.givens) {
		if sc.givens[name] == r.target {
			out = append(out, name)
		}
	}
	return append(out, otherRecord)
}

// 分岐の when と、囲む when の条件の、関係をたどる名前を、関係で決めた given の名前に置き換えたものを返す。
// 置き換えるものが無ければ、そのまま返す。
func (m *Model) canonFork(fork []*syntax.When, outer []syntax.Expr, sc scope) ([]*syntax.When, []syntax.Expr) {
	if len(sc.rels) == 0 && len(sc.now) == 0 && !hasEmptyAtom(fork) {
		return fork, outer
	}
	nf := make([]*syntax.When, len(fork))
	for i, w := range fork {
		c := *w
		c.Cond = m.canonExpr(w.Cond, sc)
		nf[i] = &c
	}
	no := make([]syntax.Expr, len(outer))
	for i, o := range outer {
		no[i] = m.canonExpr(o, sc)
	}
	return nf, no
}

func (m *Model) canonExpr(e syntax.Expr, sc scope) syntax.Expr {
	switch e := e.(type) {
	case *syntax.Atom:
		c := *m.normAtom(e, sc)
		c.Path = canonPath(c.Path, sc)
		return &c
	case *syntax.Binary:
		c := *e
		c.Left, c.Right = m.canonExpr(e.Left, sc), m.canonExpr(e.Right, sc)
		return &c
	}
	return e
}

// 関連端を、スライス（グラフが一緒に持つ state のまとまり）に入れるときの代わりの state。関連端は、組み合わせごとに作る
// state（refVar）なので、スライスの元になる state の一覧に無い。関連端ごとに1つ持つ。同じ entity の state とまとめると、
// その state を読むだけの画面のスライスに、関係の無い関連端を書くトリガーが入り、グラフが何倍にもなる。
// 値は持たない。逆方向の関連端は、もとの方向の代わりの state を使う。
func (r *refEnd) anchor() *syntax.State { return r.slot }

// もとの方向の関連端を、system、entity、関連端の名前の順で返す。
func (m *Model) directRefs() []*refEnd {
	var out []*refEnd
	for _, sysName := range sortedKeys(m.Systems) {
		sys := m.Systems[sysName]
		for _, en := range sortedKeys(sys.Entities) {
			refs := m.refs[sys.Entities[en]]
			for _, name := range sortedKeys(refs) {
				if refs[name].inverseOf == nil {
					out = append(out, refs[name])
				}
			}
		}
	}
	return out
}

// 組み合わせの変数が、スライスのどの state に当たるか。
func sliceState(v *fvar) *syntax.State {
	if v.ref != nil {
		return v.ref.anchor()
	}
	return v.st
}

// 右側を書かない none と any（none 注文.明細、any 消す.会員）を、読める形にする。many は、その many の最初の state の
// 値の全部を書いた条件にする（子は、どの state もどれかの値を持つので、1件も無いことと同じ）。それ以外はそのまま返す。
func (m *Model) normAtom(a *syntax.Atom, sc scope) *syntax.Atom {
	if len(a.Values) > 0 || len(a.Path) < 2 || sc.givens[a.Path[0]] == nil {
		return a
	}
	e := sc.givens[a.Path[0]]
	for _, seg := range a.Path[1 : len(a.Path)-1] {
		r := m.refs[e][seg]
		if r == nil || r.target == nil {
			return a
		}
		e = r.target
	}
	last := a.Path[len(a.Path)-1]
	for _, it := range e.Items {
		mn, ok := it.(*syntax.Many)
		if !ok || mn.Name != last {
			continue
		}
		if st := m.manyExist[mn]; st != nil {
			// state を持たない many は、件があるかだけを持つ state（manyExist）で読む
			c := *a
			c.Path = append(append([]string(nil), a.Path...), st.Name)
			c.Values = []string{st.Values[0].Name}
			return &c
		}
		for _, x := range mn.Items {
			if st, ok := x.(*syntax.State); ok {
				c := *a
				c.Path = append(append([]string(nil), a.Path...), st.Name)
				c.Values = nil
				for _, v := range st.Values {
					c.Values = append(c.Values, v.Name)
				}
				return &c
			}
		}
	}
	return a
}

// 分岐に、右側を書かない none か any があるか。
func hasEmptyAtom(fork []*syntax.When) bool {
	for _, w := range fork {
		for _, a := range atoms(w.Cond) {
			if len(a.Values) == 0 {
				return true
			}
		}
	}
	return false
}

// add と remove（多重度 * の関連端に、1件を足すか外す）を確かめる。対象は、多重度 * のもとの方向の関連端。
// 1件は、指す先と同じ entity の given か引数。
func (m *Model) resolveSetChange(c *syntax.SetChange, sc scope) {
	name := strings.Join(c.Target, ".")
	verb := "remove"
	if c.Add {
		verb = "add"
	}
	if len(c.Target) < 2 || sc.givens[c.Target[0]] == nil {
		m.errf(c, "%s changes a reference of multiplicity *. write \"%s record to given.reference\"", verb, verb)
		return
	}
	w, err := m.walkPath(c, c.Target, sc)
	if err != nil {
		m.report(err)
		return
	}
	switch {
	case w.ref == nil:
		m.errf(c, "%q is not a reference. %s changes a reference of multiplicity *", name, verb)
		return
	case w.ref.decl.Mult != "*":
		m.errf(c, "%q has multiplicity %s. %s changes a reference of multiplicity *. to change it, write move", name, w.ref.decl.Mult, verb)
		return
	case w.ref.inverseOf != nil:
		m.errf(c, "%q is the inverse of \"%s.%s\". an inverse cannot be changed. change \"%[2]s.%[3]s\"", name, w.ref.target.Name, w.ref.inverseOf.decl.Name)
		return
	}
	if owner := m.owner[w.entity]; owner != sc.sys.Name {
		m.errf(c, "%q is a reference of an entity owned by system \"%s\". it cannot be changed from system \"%s\". to change it, call an entry or operation of system \"%[2]s\"", name, owner, sc.sys.Name)
	}
	switch g := sc.givens[c.Item]; {
	case g == nil:
		m.errf(c, "%q is not a given or a parameter. %s takes a record of entity %q", c.Item, verb, w.ref.target.Name)
	case g != w.ref.target:
		m.errf(c, "%q points at entity %q. %q is a given of entity %q", name, w.ref.target.Name, c.Item, g.Name)
	}
}

// state を持たない many が、件があるかだけを持つ state の名前と値の名前。名前に使えない文字で始めて、書いた名前と重ならない。
const manyExistName = "\x04件"

func hasState(items []syntax.Item) bool {
	for _, it := range items {
		if _, ok := it.(*syntax.State); ok {
			return true
		}
	}
	return false
}

// 分岐の検査で、多重度 * の関連端の軸の相手。分岐の条件にその名前で書いた given と、どれでもないレコード。
func setAxisValues(all []*syntax.Atom, path string) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range all {
		if strings.Join(a.Path, ".") != path {
			continue
		}
		for _, v := range a.Values {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	// どれでもないレコードは、右側を書かない none と any があるときだけ数える。given を書いた条件は、ほかのレコードを読まない
	for _, a := range all {
		if strings.Join(a.Path, ".") == path && len(a.Values) == 0 {
			if len(out) == 0 {
				return []string{anyRecord}
			}
			return append(out, otherRecord)
		}
	}
	return out
}

// 同じトリガーの、同じ種類の entity の given が2つ以上あり、説明が同じなら、エラーにする。テスト仕様書の文（「会員」: …）と
// テストデータの見出し（「会員」の会員番号）で、どちらのレコードかを区別できない。関係で決めた given（説明を書かない）は、
// 同じ given から同じ関係をたどったものが2つあれば、主語（「…」の統合先）が同じになるので、同じくエラーにする。
func (m *Model) checkGivenTexts() {
	reported := map[[2]*syntax.Given]bool{}
	for _, u := range m.units {
		var givens []*syntax.Given
		if u.sc.sys != nil {
			for _, scr := range u.sc.sys.chain(u.sc.screen) {
				givens = append(givens, scr.Givens...)
			}
		}
		var walk func(items []syntax.Item)
		walk = func(items []syntax.Item) {
			for _, it := range items {
				switch it := it.(type) {
				case *syntax.Given:
					givens = append(givens, it)
				case *syntax.When:
					walk(it.Body)
				case *syntax.Call:
					walk(it.Body)
				case *syntax.Tx:
					walk(it.Body)
				}
			}
		}
		walk(u.body)
		byText := map[string]*syntax.Given{}
		for _, g := range givens {
			var k string
			if rel := m.relGivens[g]; rel != nil {
				k = "rel\x00" + strings.Join(g.Type, ".")
			} else if e := u.sc.givens[g.Name]; e != nil && g.Text != "" {
				k = fmt.Sprintf("%p\x00%s", e, g.Text)
			} else {
				continue
			}
			first := byText[k]
			if first == nil {
				byText[k] = g
				continue
			}
			if first == g || reported[[2]*syntax.Given{first, g}] {
				continue
			}
			reported[[2]*syntax.Given{first, g}] = true
			if m.relGivens[g] != nil {
				m.errf(g, "given %q and given %q are decided by the same relation %q. they are the same record, and the test specs cannot tell them apart. write one given", first.Name, g.Name, strings.Join(g.Type, "."))
				continue
			}
			m.errf(g, "given %q and given %q are records of entity %q with the same description %q. the test specs and test data cannot tell the two records apart. give them different descriptions", first.Name, g.Name, u.sc.givens[g.Name].Name, g.Text)
		}
	}
}

// 分岐の検査で、右側を書かない none と any だけの、多重度 * の関連端の軸の値（集合が空でないか）。
const anyRecord = "\x05any record"
