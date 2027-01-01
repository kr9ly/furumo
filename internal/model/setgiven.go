package model

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合を受け取る given と、その entity。
type setOfRecords struct {
	flag   *syntax.State
	given  *syntax.Given
	entity *syntax.Entity
	// given の条件のうち、state と関連端の条件。無ければ nil
	cond syntax.Expr
	// given の条件に、値の項目の条件もある。state と関連端の条件に合う件が、集合に入るとは限らない
	byItem bool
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
	_, line := g.Pos()
	// 集合に入っているかは、件ごとに、given の文の位置で決めて、組み合わせに持つ
	flag := &syntax.State{Node: syntax.Node{Kind: "state", Line: line}, Name: memberState + g.Name + ":" + strconv.Itoa(line),
		Values: []*syntax.Value{{Name: syntax.ExistNo}, {Name: syntax.ExistYes}}}
	set := setOfRecords{given: g, entity: e, flag: flag}
	if g.Set != nil {
		var atoms []*syntax.Atom
		set.cond, atoms, _ = m.splitSetCond(g, g.Set, e, sc)
		set.byItem = countCompares(g.Set) > len(atoms)
	}
	sc.sets[g.Name] = set
	return nil
}

func (m *Model) checkSetGiven(g *syntax.Given, sc scope) {
	set := sc.sets[g.Name]
	e := set.entity
	if e == nil {
		return
	}
	if !slices.ContainsFunc(m.starSets, func(s setOfRecords) bool { return s.given == g }) {
		m.starSets = append(m.starSets, set)
	}
	if g.Set == nil {
		return
	}
	_, atoms, errs := m.splitSetCond(g, g.Set, e, sc)
	for _, err := range errs {
		m.report(err)
	}
	inner := sc.child()
	inner.givens[g.Name] = e
	delete(inner.sets, g.Name)
	for _, a := range atoms {
		// 条件の左の名前は、受け取るレコードのもの。「一覧の名前.左の名前」にして、ふつうの条件と同じ検査をする
		y := *a
		y.Path = append([]string{g.Name}, a.Path...)
		m.resolveExpr(g, &y, inner)
	}
}

// given の条件を、state と関連端の条件（状態のグラフが読む）に分ける。値の項目の比較は、値の層が確かめるので、除く。
// 返すのは、state と関連端の条件をつないだもの（無ければ nil）、その1つずつ、書けない形のエラー。m は変えない。
func (m *Model) splitSetCond(g *syntax.Given, x syntax.Expr, e *syntax.Entity, sc scope) (syntax.Expr, []*syntax.Atom, []error) {
	switch x := x.(type) {
	case *syntax.Binary:
		if x.Kind != "and" && x.Kind != "or" {
			break
		}
		l, la, le := m.splitSetCond(g, x.Left, e, sc)
		r, ra, re := m.splitSetCond(g, x.Right, e, sc)
		atoms, errs := append(la, ra...), append(le, re...)
		switch {
		case l != nil && r != nil:
			return &syntax.Binary{Kind: x.Kind, Left: l, Right: r}, atoms, errs
		case x.Kind == "or" && (l != nil || r != nil):
			errs = append(errs, resolveErrf(g, "\"or\" cannot join a condition on a state or a reference with a condition on a value item. write them with \"and\", or use two givens"))
		}
		if l == nil {
			l = r
		}
		return l, atoms, errs
	case *syntax.Compare:
		left := x.Left
		if left == nil || left.Arith != nil || left.Count || len(left.Terms) > 0 || len(left.Path) == 0 {
			return nil, nil, nil // 値の計算。値の層が確かめる
		}
		name := strings.Join(left.Path, ".")
		if x.Quant != "" {
			return nil, nil, []error{resolveErrf(g, "%s cannot be written in the condition of a given. %q is the name of a state, a reference or an item of entity %q", x.Quant, name, e.Name)}
		}
		if len(left.Path) == 1 && m.hasItemOf(m.owner[e], e.Name, name) {
			return nil, nil, nil
		}
		if m.refs[e][left.Path[0]] == nil && findState(e.Items, left.Path[0]) == nil {
			return nil, nil, []error{resolveErrf(g, "\"%s\" is not a state, a reference or a value item of entity \"%s\"", name, e.Name)}
		}
		if x.Op != "is" && x.Op != "is not" {
			return nil, nil, []error{resolveErrf(g, "%q cannot be written for %q. a state or a reference is compared with \"is\"", x.Op, name)}
		}
		a := &syntax.Atom{Kind: "is", Path: left.Path, Values: x.Values, Not: x.Op == "is not"}
		if r := x.Right; r != nil {
			if r.Arith != nil || r.Count || len(r.Terms) > 0 || len(r.Path) == 0 {
				return nil, nil, []error{resolveErrf(g, "write a value of the state or the name of a given on the right of %q", name)}
			}
			a.Values = []string{strings.Join(r.Path, ".")}
		}
		if a.Not && m.refs[e][left.Path[0]] == nil {
			return nil, nil, []error{resolveErrf(g, "\"is not\" cannot be written for %q. list the other values with |", name)}
		}
		return a, []*syntax.Atom{a}, nil
	}
	return nil, nil, []error{resolveErrf(g, "the condition of a given of [*] takes only comparisons joined with \"and\" or \"or\"")}
}

// 集合についての条件（any 一覧、none 一覧、all 一覧.状態 is 確定、any 一覧 is 会員）を確かめる。
func (m *Model) resolveSetAtom(at syntax.Item, a *syntax.Atom, e *syntax.Entity, sc scope) {
	set, name := a.Path[0], strings.Join(a.Path, ".")
	// 作った集合についての条件は、元の集合で決まる。仕様書の事前条件に書けないので、まだ扱わない
	if s := sc.sets[set]; s.given != nil && s.given.Created {
		m.errf(at, "a condition on \"%s\", a set made by create [*], is not supported. write the condition on the set it is made from", set)
		return
	}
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
	if set.cond != nil {
		in = onIt(set.cond)
	}
	if len(a.Path) > 1 {
		y := *a
		y.Quant, y.Path = "", a.Path[1:]
		about = onIt(&y)
	}
	return in, about
}

// 件が集合に入っているかを持つ state の名前の、始め。
const memberState = "\x07in:"

// 名前の解決のあとに作ったスコープ（usecase を読むもの）にも、集合の名前を足す。
func (m *Model) putSet(sc scope, g *syntax.Given) {
	if _, ok := sc.sets[g.Name]; ok || sc.sets == nil {
		return
	}
	for _, set := range m.starSets {
		if set.given == g {
			sc.sets[g.Name] = set
		}
	}
}

// given の文の位置で、状態のグラフの件ごとに、集合に入るかを決める。入る件は、存在していて、条件に合う件。値の項目の条件が
// ある集合は、条件に合う件も、入らないことがある。
func (f *flow) bindSet(envs envSet, name string, fc fctx) envSet {
	set, ok := fc.sc.sets[name]
	if !ok || set.entity == nil {
		return envs
	}
	for _, inst := range f.recordsOf(set.entity, fc) {
		envs = f.bindMember(envs, set, inst, fc, f.graph != nil)
	}
	return envs
}

// exist なら、存在する件だけが入る。given の件は、存在する件なので、見ない（存在するかの分岐は、このあとで読む）。
func (f *flow) bindMember(envs envSet, set setOfRecords, inst string, fc fctx, exist bool) envSet {
	key, _ := f.register(inst+".", set.flag, false)
	// 1つのトリガーの解析は、値の項目の条件を見ない（値の層が解く）
	if f.graph == nil {
		set.byItem = false
	}
	in, out := f.splitByCondition(envs, set, itContext(fc, set.entity, inst), exist)
	envs = envSet{}
	for _, e := range in {
		envs.add(e.with(key, 1))
	}
	for _, e := range out {
		envs.add(e.with(key, 0))
	}
	return envs
}

// 1つのトリガーの解析で、集合の given よりあとに書いた given の件を、集合に入るか決める。状態のグラフは、given の文の位置で、
// 全部の件を決めてある。
func (f *flow) bindLaterGiven(envs envSet, name string, fc fctx) envSet {
	e := fc.sc.givens[name]
	if f.graph != nil || e == nil || len(fc.sc.sets) == 0 {
		return envs
	}
	for _, set := range sortedKeys(fc.sc.sets) {
		if s := fc.sc.sets[set]; s.entity == e {
			envs = f.bindMember(envs, s, fc.inst(name), fc, false)
		}
	}
	return envs
}

// 組み合わせ x で、件 ic が集合に入っているか。
func (f *flow) isMember(x env, set setOfRecords, ic fctx) bool {
	key, _ := f.register(ic.inst(itName)+".", set.flag, false)
	v, ok := x.get(key)
	return ok && v == 1
}

// 集合についての条件が読むキーを、組み合わせに展開する。
func (f *flow) expandSet(envs envSet, a *syntax.Atom, set setOfRecords, fc fctx) envSet {
	e := set.entity
	_, about := setConds(a, set)
	st := f.m.existStates[e]
	for i := 0; i < f.graph.count[e]; i++ {
		ic := itContext(fc, e, f.graph.inst(e, i))
		for _, x := range []syntax.Expr{about} {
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

// 集合についての条件が読む state と関連端を、このトリガーが読むものにする。1つのトリガーの解析は、集合の条件の分岐を
// 値で分けないので、変数が作られない。記録しないと、状態遷移グラフのスライスに、条件が読む state が入らない。
func (f *flow) readSetCond(a *syntax.Atom, set setOfRecords) {
	if f.reads == nil {
		f.reads = map[*syntax.State]bool{}
	}
	e := set.entity
	// path は、レコードからの名前の並び。関連端の先の state まで読む
	add := func(path []string) {
		if st := findState(e.Items, path[0]); st != nil {
			f.reads[st] = true
		} else if r := f.m.refs[e][path[0]]; r != nil {
			if st := r.anchor(); st != nil {
				f.reads[st] = true
			}
			if len(path) > 1 && r.target != nil {
				if st := findState(r.target.Items, path[1]); st != nil {
					f.reads[st] = true
				}
			}
		}
	}
	if st := f.m.existStates[e]; st != nil && f.m.existTracked[st] {
		f.reads[st] = true
	}
	for _, x := range atoms(set.cond) {
		add(x.Path)
	}
	if len(a.Path) > 1 {
		add(a.Path[1:])
	}
}

// 組み合わせ x で、集合についての条件が成り立つか。
func (f *flow) setHolds(x env, a *syntax.Atom, set setOfRecords, fc fctx) bool {
	e := set.entity
	_, about := setConds(a, set)
	st := f.m.existStates[e]
	found, all := false, true
	for i := 0; i < f.graph.count[e]; i++ {
		if st != nil && f.m.existTracked[st] && !f.graph.exists(x, e, i) {
			continue
		}
		ic := itContext(fc, e, f.graph.inst(e, i))
		if !f.isMember(x, set, ic) {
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
	widen := func(set setOfRecords) {
		if g.count[set.entity] < 2 {
			g.count[set.entity] = 2
		}
	}
	for _, set := range g.m.setAtoms {
		widen(set)
	}
	for _, set := range g.m.setMoves {
		widen(set)
	}
	// 元の集合の件の数だけ作れるように、作る側も同じ件数を持つ
	for _, c := range g.m.createEach {
		widen(c.src)
		widen(c.dst)
		if g.count[c.dst.entity] < g.count[c.src.entity] {
			g.count[c.dst.entity] = g.count[c.src.entity]
		}
	}
	for _, set := range g.m.setDeletes {
		widen(set)
	}
}

// 集合の中の件の種類。when の検査は、集合を、含む種類の組として数える。
type setKind struct {
	// 件についての条件が言う state と関連端の名前から、その件の値へ。関連端の値は、null、given の名前、ほかのレコード
	states map[string]string
	// 条件に書いた given の名前（any 一覧 is 会員）。どの given でもなければ ""
	given string
}

// 1つの分岐の条件が、集合 name について区別する、件の種類。state でないものを言う条件があるか、種類が多すぎれば nil。
func (m *Model) setKinds(name string, set setOfRecords, all []*syntax.Atom, sc scope) []setKind {
	// 作った集合についての条件は、resolveSetAtom がエラーにする。抜けは重ねて言わない
	if set.given.Created {
		return nil
	}
	e := set.entity
	kinds := []setKind{{states: map[string]string{}}}
	var givens []string
	for _, a := range all {
		if a.Path[0] != name {
			continue
		}
		if len(a.Path) == 1 {
			for _, v := range a.Values {
				if !slices.Contains(givens, v) {
					givens = append(givens, v)
				}
			}
			continue
		}
		field := a.Path[1]
		var values []string
		if st := findState(e.Items, field); st != nil {
			for _, v := range st.Values {
				values = append(values, v.Name)
			}
		} else if r := m.refs[e][field]; r != nil && !r.multi() {
			values = refAxisValues(r, sc)
		} else {
			return nil
		}
		if len(a.Path) > 2 {
			return nil
		}
		if _, ok := kinds[0].states[field]; ok {
			continue
		}
		var next []setKind
		for _, k := range kinds {
			for _, v := range values {
				states := maps.Clone(k.states)
				states[field] = v
				next = append(next, setKind{states: states})
			}
		}
		kinds = next
		if len(kinds) > maxSetKinds {
			return nil
		}
	}
	var out []setKind
	for _, k := range kinds {
		// given の条件に合わない種類の件は、集合に入らない
		if match, known := k.matches(set.cond); known && !match {
			continue
		}
		out = append(out, k)
		for _, g := range givens {
			out = append(out, setKind{k.states, g})
		}
	}
	if len(out) > maxSetKinds {
		return nil
	}
	return out
}

const maxSetKinds = 12

func countCompares(x syntax.Expr) int {
	switch x := x.(type) {
	case *syntax.Binary:
		return countCompares(x.Left) + countCompares(x.Right)
	case nil:
		return 0
	}
	return 1
}

// この種類の件が、条件 x に合うか。件の state だけでは決まらなければ、2つ目が false。
func (k setKind) matches(x syntax.Expr) (bool, bool) {
	switch x := x.(type) {
	case *syntax.Binary:
		l, lk := k.matches(x.Left)
		r, rk := k.matches(x.Right)
		if x.Kind == "or" {
			return lk && l || rk && r, lk && l || rk && r || lk && rk
		}
		return l && r, lk && !l || rk && !r || lk && rk
	case *syntax.Atom:
		if v, ok := k.states[x.Path[0]]; ok && len(x.Path) == 1 {
			return slices.Contains(x.Values, v) != x.Not, true
		}
	}
	return false, false
}

// 1つの given のレコードは、集合に1件しか無い。
func possibleSet(kinds []setKind, point int) bool {
	seen := map[string]bool{}
	for j, k := range kinds {
		if point&(1<<j) == 0 || k.given == "" {
			continue
		}
		if seen[k.given] {
			return false
		}
		seen[k.given] = true
	}
	return true
}

// 含む種類の組が point の集合で、集合についての条件 a が成り立つか。
func evalSet(a *syntax.Atom, kinds []setKind, point int) bool {
	found, all := false, true
	for j, k := range kinds {
		if point&(1<<j) == 0 {
			continue
		}
		ok := true
		switch {
		case len(a.Path) > 1:
			ok = slices.Contains(a.Values, k.states[a.Path[1]]) != a.Not
		case len(a.Values) > 0:
			ok = slices.Contains(a.Values, k.given)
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

func describeSet(ax axis, point int) string {
	var parts []string
	for j, k := range ax.kinds {
		if point&(1<<j) == 0 {
			continue
		}
		var words []string
		word := "a record"
		if k.given != "" {
			word = "\"" + k.given + "\""
		}
		for _, name := range sortedKeys(k.states) {
			words = append(words, "\""+name+"\" is \""+k.states[name]+"\"")
		}
		if len(words) > 0 {
			word += " whose " + strings.Join(words, " and ")
		}
		parts = append(parts, word)
	}
	if len(parts) == 0 {
		return "\"" + ax.path + "\" contains no record"
	}
	return "\"" + ax.path + "\" contains " + strings.Join(parts, " and ")
}

// 削除する件が集合に入っているかが同じ組み合わせ。from は、入っている集合の given。
type membership struct {
	from []*syntax.Given
	envs envSet
}

// 組み合わせを、given name の件が、どの集合に入っているかで分ける。
func (f *flow) byMembership(envs envSet, name string, fc fctx) []membership {
	e := fc.sc.givens[name]
	if e == nil {
		return nil
	}
	var out []membership
	at := map[string]int{}
	for _, key := range sortedKeys(envs) {
		x := envs[key]
		var from []*syntax.Given
		sig := ""
		for _, set := range f.m.starSets {
			if set.entity != e {
				continue
			}
			if v, ok := x.get(fc.inst(name) + "." + set.flag.Name); ok && v == 1 {
				from = append(from, set.given)
				sig += set.flag.Name
			}
		}
		i, ok := at[sig]
		if !ok {
			i = len(out)
			at[sig] = i
			out = append(out, membership{from: from, envs: envSet{}})
		}
		out[i].envs.add(x)
	}
	return out
}

// 集合を受け取る given の、仕様書の文の主語（「会員が「ログインしている会員」で進みが「確定」の注文」）。条件で選ぶ given の主語と
// 同じ作り方。givenText は、条件の相手の given の、仕様書の文の名前。条件を主語にできなければ、2つ目が false。
// 値の層の列の見出しとテスト条件の文も、これを呼ぶ。
func (m *Model) setSubject(set setOfRecords, givenText func(name string) string) (string, bool) {
	// 説明を書いた集合（create [*] で作った集合も）は、説明で呼ぶ
	if set.given.Text != "" {
		return "「" + set.given.Text + "」", true
	}
	// and は「で」、or は「か」でつなぐ。and の中の or は、どこまでが or かが読めないので、主語にしない
	var parts, fields []string
	var add func(x syntax.Expr) bool
	add = func(x syntax.Expr) bool {
		switch x := x.(type) {
		case nil:
			return true
		case *syntax.Binary:
			return x.Kind == "and" && add(x.Left) && add(x.Right)
		case *syntax.Compare:
			part, ok := m.setSubjectPart(x, set.entity, givenText)
			parts = append(parts, part)
			if ok {
				fields = append(fields, x.Left.Path[0])
			}
			return ok
		}
		return false
	}
	sep := "で"
	if b, ok := set.given.Set.(*syntax.Binary); ok && b.Kind == "or" {
		sep = "か"
		var or func(x syntax.Expr) bool
		or = func(x syntax.Expr) bool {
			if b, ok := x.(*syntax.Binary); ok && b.Kind == "or" {
				return or(b.Left) && or(b.Right)
			}
			c, ok := x.(*syntax.Compare)
			return ok && add(c)
		}
		if !or(b) {
			return "", false
		}
	} else if !add(set.given.Set) {
		return "", false
	}
	if len(parts) == 0 {
		return set.entity.Name, true
	}
	// 「か」でつなぐ、同じ項目の条件は、項目の名前を1回だけ言う（「進みが「取消」か「確定」の注文」）
	for i := len(parts) - 1; i > 0 && sep == "か"; i-- {
		if fields[i] == fields[i-1] {
			parts[i] = strings.TrimPrefix(parts[i], fields[i]+"が")
		}
	}
	return joinSubject(parts, sep) + set.entity.Name, true
}

// 条件の文を、entity の名前の前に置く形につなぐ。「より大きい」「ではない」のように「い」で終わる文は、「の」を付けず、
// 次の条件には「く」でつなぐ。
func joinSubject(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		adjective := strings.HasSuffix(p, "い")
		switch {
		case i == len(parts)-1 && adjective:
			out += p
		case i == len(parts)-1:
			out += p + "の"
		case adjective && sep == "で":
			out += strings.TrimSuffix(p, "い") + "く"
		default:
			out += p + sep
		}
	}
	return out
}

func (m *Model) setSubjectPart(x *syntax.Compare, e *syntax.Entity, givenText func(string) string) (string, bool) {
	if x.Left == nil || len(x.Left.Path) != 1 || x.Left.Arith != nil || x.Left.Count || len(x.Left.Terms) > 0 {
		return "", false
	}
	field := x.Left.Path[0]
	values := x.Values
	if r := x.Right; r != nil {
		switch {
		case r.Arith != nil || r.Count || len(r.Terms) > 0:
			return "", false
		case r.Str != nil:
			return "", false
		case r.Lit != "":
			values = []string{r.Lit}
		default:
			values = []string{strings.Join(r.Path, ".")}
		}
	}
	quoted := func() string {
		out := make([]string, len(values))
		for i, v := range values {
			out[i] = "「" + v + "」"
		}
		return strings.Join(out, "か")
	}
	switch {
	case m.refs[e][field] != nil:
		if x.Op != "is" || len(values) != 1 || values[0] == syntax.Null {
			return "", false
		}
		return field + "が" + givenText(values[0]), true
	case findState(e.Items, field) != nil:
		return field + "が" + quoted(), x.Op == "is"
	}
	if len(values) != 1 {
		return "", false
	}
	text, ok := m.conditionConstText(m.owner[e], e, field, values[0])
	if !ok {
		return "", false
	}
	it := m.vals.items[firstItem(m.givenCondItems(syntax.GivenCond{Field: field, Name: values[0]}, m.owner[e], e))]
	timeKind := it.kind == vMonth || it.kind == vDate || it.kind == vTime || it.kind == vDatetime
	return field + "が" + comparePred(x.Op, text, timeKind, false), true
}

func firstItem(i int32, _ []int32) int32 { return i }

// 集合のレコードがn件以上あるという文。
func atLeastText(subj string, n int) string {
	return fmt.Sprintf("%sが%d件以上ある", subj, n)
}

// 集合のレコードがちょうどn件あるという文。
func exactCountText(subj string, n int) string {
	return fmt.Sprintf("%sが%d件だけある", subj, n)
}

// 集合についての条件の文。文の形は、多重度 * の関連端についての条件と同じ。主語にできなければ ""。
func (w *walker) givenSetText(a *syntax.Atom, set setOfRecords, fc fctx) string {
	subj, ok := w.f.m.setSubject(set, func(name string) string { return w.subject(fc.norm(name)) })
	if !ok {
		return ""
	}
	switch {
	case len(a.Path) == 2:
		st := findState(set.entity.Items, a.Path[1])
		if st == nil {
			return ""
		}
		// all は、残りの値のレコードが1件も無い、と書く（関連端の集合の文と同じ形）
		quant, values := a.Quant, a.Values
		if quant == "all" {
			var rest []string
			for _, v := range st.Values {
				if !slices.Contains(a.Values, v.Name) {
					rest = append(rest, v.Name)
				}
			}
			if len(rest) > 0 {
				quant, values = "none", rest
			}
		}
		var texts []string
		for _, name := range values {
			t := name
			if quant != "all" {
				if i := valueIndex(st, name); i != absent {
					t = orName(describeOf(st.Values[i]), name)
				}
			} else {
				t = "「" + name + "」"
			}
			texts = append(texts, t)
		}
		what := strings.Join(texts, "か、")
		switch quant {
		case "none":
			return subj + "に、" + what + "が1件も無い"
		case "any":
			return subj + "に、" + what + "が1件以上ある"
		}
		return subj + "の全部が、" + what
	case len(a.Path) > 2:
		return ""
	case len(a.Values) == 0:
		if a.Quant == "none" {
			return subj + "が1件も無い"
		}
		return atLeastText(subj, 1)
	}
	var names []string
	for _, v := range a.Values {
		names = append(names, w.subject(fc.norm(v)))
	}
	if a.Quant == "none" {
		return subj + "に" + strings.Join(names, "か") + "が含まれない"
	}
	return subj + "に" + strings.Join(names, "か") + "が含まれる"
}

// 集合に入っている件を、全部「入っていない」にする。
func (g *graph) clearSets(e env) env {
	for _, key := range g.f.flagKeys {
		if x, ok := e.get(key); ok && x != 0 {
			e = e.with(key, 0)
		}
	}
	return e
}

// 経路の探索で、集合の条件が成り立ちうるか。探索は、経路で読んでいないレコードを知らないので、経路で分かっている
// レコードが打ち消す場合だけ、偽にする。含まれて存在すると分かるレコードが条件に合えば、「1件も無い」は成り立たない。
// 含まれて存在すると分かるレコードが条件に合わないと分かれば、「全部」は成り立たない。
func (f *flow) knownSetHolds(x env, a *syntax.Atom, set setOfRecords, fc fctx) bool {
	switch a.Quant {
	case "none":
		return !f.knownMember(x, a, set, fc, true)
	case "all":
		return !f.knownMember(x, a, set, fc, false)
	}
	return true
}

// 集合の条件「1件以上ある」が、経路で分かっているレコードで、どの組み合わせでも満たされるか。
func (f *flow) knownSatisfies(envs envSet, cond syntax.Expr, fc fctx) bool {
	a, ok := cond.(*syntax.Atom)
	if !ok || f.graph != nil || a.Quant != "any" || len(envs) == 0 {
		return false
	}
	set, ok := f.m.setAtoms[a]
	if !ok {
		return false
	}
	for _, x := range envs {
		if !f.knownMember(x, a, set, fc, true) {
			return false
		}
	}
	return true
}

// 経路で分かっているレコードのうち、集合に含まれて存在すると分かり、条件 a に合うと分かる（want が偽なら、合わないと分かる）
// ものがあるか。
func (f *flow) knownMember(x env, a *syntax.Atom, set setOfRecords, fc fctx, want bool) bool {
	_, about := setConds(a, set)
	for _, inst := range f.recordsOf(set.entity, fc) {
		ic := itContext(fc, set.entity, inst)
		if !f.isMember(x, set, ic) {
			continue
		}
		if key, yes := f.existKey(set.entity, ic); key != "" {
			if v, ok := x.get(key); !ok || v != yes {
				continue
			}
		}
		matches, known := true, true
		switch {
		case about != nil:
			for _, at := range atoms(about) {
				if key, v := f.key(at.Path, ic); v != nil {
					_, ok := x.get(key)
					known = known && ok
				}
			}
			matches = known && f.holds(x, about, ic)
		case len(a.Values) > 0:
			matches = slices.ContainsFunc(a.Values, func(v string) bool { return fc.inst(v) == ic.inst(itName) })
		}
		if known && matches == want {
			return true
		}
	}
	return false
}
