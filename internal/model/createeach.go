package model

import (
	"slices"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 「create 名前: 種類 [*] from 集合 "説明" { … }」。集合の given の1件ごとに、1件ずつ作る。作ったレコードの集合は、
// 名前で move all と delete all に書ける。any、all、none の条件は、まだ扱わない（エラーにする）。
type eachCreate struct {
	stmt     *syntax.Create
	src, dst setOfRecords
	fields   []eachField
}

// { } の1つ。from は、元の集合の1件の名前（関連端か項目）。空なら、value を、どの件にも書く。
type eachField struct {
	name  string
	from  string
	value string
	// 値の層の項目。状態のグラフは読まない
	item bool
}

func (m *Model) resolveCreateEach(c *syntax.Create, sc scope) {
	if sc.screen != nil || sc.sets == nil {
		m.errf(c, "create [*] can be written only in an operation or an entry")
		return
	}
	src, ok := sc.sets[c.From]
	if !ok || src.entity == nil {
		m.errf(c, "\"%s\" is not a given of [*] written before this create", c.From)
		return
	}
	e, err := m.entityAt(c, c.Type, sc)
	if e == nil {
		m.report(err)
		return
	}
	switch {
	case m.owner[e] != sc.sys.Name:
		m.errf(c, "entity \"%s\" is owned by system \"%s\". its records cannot be created from system \"%s\"", e.Name, m.owner[e], sc.sys.Name)
		return
	case sc.sets[c.Name].entity != nil || sc.givens[c.Name] != nil:
		m.errf(c, "\"%s\" is already the name of a given or a created record", c.Name)
		return
	}
	each := &eachCreate{stmt: c, src: src}
	var written []string
	for _, in := range c.Inits {
		f, ok := m.resolveEachField(c, in, e, src, sc)
		if !ok {
			return
		}
		each.fields = append(each.fields, f)
		written = append(written, in.Name)
	}
	for _, name := range sortedKeys(m.refs[e]) {
		r := m.refs[e][name]
		if r.decl.Inverse == "" && r.decl.Mult == "1" && !slices.Contains(written, name) {
			m.errf(c, "\"%s.%s\" has multiplicity 1. set it in create { }", e.Name, name)
			return
		}
	}
	for _, group := range m.uniqueSets(e) {
		if !m.eachDistinct(each, group) {
			m.errf(c, "the records created by create [*] may have the same %s, which is unique in entity \"%s\". take one of them from \"%s\" so that no two records of \"%s\" share it, or use a record created here", quoted(group, " and "), e.Name, c.From, c.From)
			return
		}
		if !eachNew(each, group) {
			m.errf(c, "a record with the same %s may already exist. unique %s in entity \"%s\" can be kept by create [*] only when one of them is a record created here", quoted(group, " and "), quoted(group, ", "), e.Name)
			return
		}
	}
	_, line := c.Pos()
	flag := &syntax.State{Node: syntax.Node{Kind: "state", Line: line}, Name: memberState + c.Name + ":" + strconv.Itoa(line),
		Values: []*syntax.Value{{Name: syntax.ExistNo}, {Name: syntax.ExistYes}}}
	each.dst = setOfRecords{flag: flag, entity: e, given: &syntax.Given{Node: c.Node, Name: c.Name, Type: c.Type, Mult: "*", Text: c.Text, Created: true}}
	sc.sets[c.Name] = each.dst
	if m.createEach == nil {
		m.createEach = map[*syntax.Create]*eachCreate{}
	}
	m.createEach[c] = each
}

func (m *Model) resolveEachField(c *syntax.Create, in syntax.Init, e *syntax.Entity, src setOfRecords, sc scope) (eachField, bool) {
	f := eachField{name: in.Name, value: in.Value}
	path := strings.Split(in.Value, ".")
	fromSrc := len(path) == 2 && path[0] == c.From
	if len(in.Inner) > 0 {
		m.errf(c, "nested values cannot be written in create [*]")
		return f, false
	}
	if st := findState(e.Items, in.Name); st != nil {
		if valueIndex(st, in.Value) == absent {
			m.errf(c, "value \"%s\" does not exist in state \"%s\"", in.Value, st.Name)
			return f, false
		}
		return f, true
	}
	r := m.refs[e][in.Name]
	if r == nil {
		if !m.hasItemOf(m.owner[e], e.Name, in.Name) {
			m.errf(c, "\"%s\" is not a state, a reference or a value item of entity \"%s\"", in.Name, e.Name)
			return f, false
		}
		f.item = true
		if fromSrc {
			f.from = path[1]
		}
		return f, true
	}
	if r.decl.Inverse != "" || r.multi() {
		m.errf(c, "\"%s.%s\" cannot be set in create [*]", e.Name, in.Name)
		return f, false
	}
	if fromSrc {
		s := m.refs[src.entity][path[1]]
		switch {
		case s == nil || s.multi() || s.target != r.target:
			m.errf(c, "\"%s\" is not a reference of entity \"%s\" that points at entity \"%s\"", in.Value, src.entity.Name, r.target.Name)
		case r.decl.Mult == "1" && s.decl.Mult != "1":
			m.errf(c, "\"%s.%s\" has multiplicity 1, but \"%s\" may point at no record", e.Name, in.Name, in.Value)
		default:
			f.from = path[1]
			return f, true
		}
		return f, false
	}
	switch {
	case in.Value == syntax.Null && r.decl.Mult != "1":
	case sc.givens[in.Value] != r.target:
		m.errf(c, "\"%s\" is not a given or a created record of entity \"%s\"", in.Value, r.target.Name)
		return f, false
	}
	return f, true
}

// 同じ create [*] で作るレコードどうしが、組 group で重ならないか。組のどれかが、元の集合で2件が同じ値にならない名前なら、
// 重ならない。元の entity の unique の組のうち、ほかの名前を全部、集合の条件が1つの値に固定している名前がそれ。
func (m *Model) eachDistinct(c *eachCreate, group []string) bool {
	fixed := fixedNames(c.src.cond)
	for _, f := range c.fields {
		if f.from == "" || !slices.Contains(group, f.name) {
			continue
		}
		for _, u := range m.uniqueSets(c.src.entity) {
			if !slices.Contains(u, f.from) {
				continue
			}
			rest := slices.ContainsFunc(u, func(n string) bool { return n != f.from && !fixed[n] })
			if !rest {
				return true
			}
		}
	}
	return false
}

// もうあるレコードと重ならないのは、組のどれかが、同じ本体で作ったレコードを指すとき。
func eachNew(c *eachCreate, group []string) bool {
	return slices.ContainsFunc(c.fields, func(f eachField) bool {
		return f.from == "" && slices.Contains(group, f.name) && slices.Contains(c.stmt.Born, f.value)
	})
}

// 集合の条件が、1つの値（given か定数）に固定する名前。
func fixedNames(x syntax.Expr) map[string]bool {
	out := map[string]bool{}
	var walk func(x syntax.Expr)
	walk = func(x syntax.Expr) {
		switch x := x.(type) {
		case *syntax.Binary:
			if x.Kind == "and" {
				walk(x.Left)
				walk(x.Right)
			}
		case *syntax.Atom:
			if !x.Not && len(x.Path) == 1 && len(x.Values) == 1 {
				out[x.Path[0]] = true
			}
		}
	}
	walk(x)
	return out
}

// 作るレコードの、存在するかと、{ } で決める state と関連端のキー。
func (f *flow) createdKeys(c *eachCreate, inst string, fc fctx) []recordKey {
	ic := itContext(fc, c.dst.entity, inst)
	var out []recordKey
	for _, name := range append([]string{syntax.ExistState}, fieldNames(c.fields)...) {
		if k, v := f.key([]string{itName, name}, ic); v != nil {
			out = append(out, recordKey{k, v})
		}
	}
	return out
}

func fieldNames(fields []eachField) []string {
	var out []string
	for _, f := range fields {
		if !f.item {
			out = append(out, f.name)
		}
	}
	return out
}

// 元の集合の件ごとに、空いている件を1つ選んで作る。1つのトリガーの解析は、名前の付いていないレコードを持たないので、
// 変える state を記録するだけ。
func (f *flow) createEach(envs envSet, c *eachCreate, fc fctx) envSet {
	e := c.dst.entity
	exist := f.m.existStates[e]
	if f.written == nil {
		f.written = map[*syntax.State]bool{}
	}
	if exist != nil {
		f.written[exist] = true
		if f.quiet == 0 {
			mark(f.facts.entered, exist, syntax.ExistYes)
		}
	}
	for _, x := range c.fields {
		if x.item {
			continue
		}
		if st := findState(e.Items, x.name); st != nil {
			f.written[st] = true
			if f.graph == nil {
				f.setEdge(st, nil, st.Values[0].Name, x.value)
			}
		} else if a := f.m.refs[e][x.name].anchor(); a != nil {
			f.written[a] = true
		}
	}
	if f.graph == nil {
		// 元の集合の条件と、{ } で読む関連端を、読むものに記録する（スライスを分けない）
		f.readSet(c)
		return envs
	}
	if exist == nil {
		return envs
	}
	records := f.recordsOf(e, fc)
	for _, inst := range records {
		key, _ := f.register(inst+".", c.dst.flag, false)
		out := envSet{}
		for _, x := range envs {
			out.add(x.with(key, 0))
		}
		envs = out
	}
	for _, from := range f.recordsOf(c.src.entity, fc) {
		sc := itContext(fc, c.src.entity, from)
		in, out := f.splitSet(envs, c.src, sc)
		for _, inst := range records {
			ic := itContext(fc, e, inst)
			ek, ev := f.key([]string{itName, syntax.ExistState}, ic)
			if ev == nil {
				continue
			}
			no, yes := valueIndex(ev.st, syntax.ExistNo), valueIndex(ev.st, syntax.ExistYes)
			flag, _ := f.register(inst+".", c.dst.flag, false)
			free, used := envSet{}, envSet{}
			for _, x := range f.expand(in, ek) {
				if x.val(ek) == no {
					free.add(x)
				} else {
					used.add(x)
				}
			}
			if len(free) > 0 {
				made := envSet{}
				for _, x := range free {
					made.add(x.with(ek, yes).with(flag, 1))
				}
				for _, x := range f.setFields(made, c, sc, ic) {
					out.add(x)
				}
			}
			in = used
		}
		// 空きが無い組み合わせは、探索しない
		if len(in) > 0 {
			f.graph.cutRecords(e)
		}
		envs = out
	}
	return envs
}

// 元の集合が読む state と関連端を、このトリガーが読むものにする。
func (f *flow) readSet(c *eachCreate) {
	if f.reads == nil {
		f.reads = map[*syntax.State]bool{}
	}
	ent := c.src.entity
	add := func(name string) {
		if st := findState(ent.Items, name); st != nil {
			f.reads[st] = true
		} else if r := f.m.refs[ent][name]; r != nil && r.anchor() != nil {
			f.reads[r.anchor()] = true
		}
	}
	if st := f.m.existStates[ent]; st != nil {
		f.reads[st] = true
	}
	for _, a := range atoms(c.src.cond) {
		add(a.Path[0])
	}
	for _, x := range c.fields {
		if x.from != "" && !x.item {
			add(x.from)
		}
	}
}

// 作った件 ic の state と関連端を、{ } の値にする。src は、元の1件の文脈。
func (f *flow) setFields(envs envSet, c *eachCreate, src, ic fctx) envSet {
	for _, x := range c.fields {
		if x.item {
			continue
		}
		k, v := f.key([]string{itName, x.name}, ic)
		if v == nil {
			continue
		}
		if v.ref == nil {
			to := valueIndex(v.st, x.value)
			out := envSet{}
			for _, e := range envs {
				out.add(e.with(k, to))
			}
			envs = out
			if f.quiet == 0 {
				mark(f.facts.entered, v.st, x.value)
			}
			continue
		}
		if x.from == "" {
			to := f.refIndex(v, refValue(x.value, ic), ic)
			if to == absent {
				continue
			}
			out := envSet{}
			for _, e := range envs {
				out.add(e.with(k, to))
			}
			envs = out
			continue
		}
		sk, sv := f.key([]string{itName, x.from}, src)
		if sv == nil {
			continue
		}
		out := envSet{}
		for _, e := range f.expand(envs, sk) {
			to := f.refIndex(v, sv.st.Values[e.val(sk)].Name, ic)
			if to == absent {
				continue
			}
			out.add(e.with(k, to))
		}
		envs = out
	}
	return envs
}

// 事後条件の文（「…の明細」ごとに「注文の明細」が作成される: 商品は明細の商品）。
func (w *walker) createEachEvent(c *eachCreate, fc fctx) traceEvent {
	subj, ok := w.f.m.setSubject(c.src, func(name string) string { return w.subject(fc.norm(name)) })
	if !ok {
		subj = c.src.given.Name
	}
	label := subj + "ごとに「" + c.stmt.Text + "」が作成される"
	var values []string
	for _, x := range c.fields {
		if x.item {
			continue
		}
		if st := findState(c.dst.entity.Items, x.name); st != nil {
			if i := valueIndex(st, x.value); i != absent {
				values = append(values, orName(describeOf(st.Values[i]), x.value))
			}
		}
	}
	for _, x := range c.fields {
		if x.item || findState(c.dst.entity.Items, x.name) != nil {
			continue
		}
		switch {
		case x.from != "":
			values = append(values, x.name+"は"+c.src.entity.Name+"の"+x.from)
		case x.value == syntax.Null:
		default:
			values = append(values, x.name+"は"+w.subject(fc.norm(x.value)))
		}
	}
	// 値の項目は、書いた順に、関連端のあとに並べる。元のレコードから写す値は「数量は明細の数量」
	for _, x := range c.fields {
		switch {
		case !x.item:
		case x.from != "":
			values = append(values, x.name+"は"+c.src.entity.Name+"の"+x.from)
		default:
			values = append(values, x.name+"は"+x.value)
		}
	}
	if len(values) > 0 {
		label += ": " + strings.Join(values, "、")
	}
	ev := traceEvent{from: fc.sc.sys.Name, label: label, kind: "move"}
	ev.relw().each, ev.relw().remade = c.stmt, c.dst.entity
	if c.src.given.Set != nil {
		ev.relw().others = "条件に合わない" + c.src.entity.Name + "からは作成されない"
	}
	return ev
}

// 経路が create … [*] の文 s を通ったか。
func createsEach(p *keptPath, s *syntax.Create) bool {
	return slices.ContainsFunc(p.trace, func(e traceEvent) bool { return e.rel().each == s })
}

// メッセージに、名前を引用符つきで並べる。
func quoted(names []string, sep string) string {
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = strconv.Quote(n)
	}
	return strings.Join(out, sep)
}
