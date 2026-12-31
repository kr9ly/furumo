package model

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// create の { } に書いた値の項目。作ったレコードの項目の値が、作成の位置で決まるので、その位置に起きる after
// （呼び出しの結果でなく、経路の記録の作成に付く）として扱う。条件の読み替え、事後条件、期待値は after と同じ。

var constantValue = regexp.MustCompile(`^-?[0-9]`)

// create の値の項目を after にする。resolvers はブロックの順の名前の解決。
func (m *Model) resolveCreated(resolvers []*vResolver) {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		types := map[string][]string{}
		walkLowerItems(body, func(it syntax.Item) {
			switch it := it.(type) {
			case *syntax.Given:
				if len(it.Type) > 0 {
					types[it.Name] = it.Type
				}
			case *syntax.Create:
				if len(it.Type) > 0 {
					types[it.Name] = it.Type
				}
			}
		})
		walkLowerItems(body, func(it syntax.Item) {
			mv, ok := it.(*syntax.Move)
			if !ok || len(mv.Fields) == 0 {
				return
			}
			name := mv.Target[0]
			ent, _ := m.entityQuiet(types[name], sc)
			if ent == nil {
				return
			}
			for i := range mv.Fields {
				m.resolveBornField(resolvers, mv, i, tr[0], ent)
			}
		})
	}
}

// create [*] の { } の値の項目を確かめる。作る entity の値の項目に、定数か、元の集合の同じ型の値の項目を書ける。
func (m *Model) checkCreateEachItems() {
	for _, c := range m.createEachStmts() {
		each := m.createEach[c]
		for i, f := range each.fields {
			if f.item {
				m.checkCreateEachItem(c, each, c.Inits[i])
			}
		}
	}
}

func (m *Model) checkCreateEachItem(c *syntax.Create, each *eachCreate, in syntax.Init) {
	report := func(format string, a ...any) { m.errf(c, format, a...) }
	if m.vals == nil {
		report("%q is not a state or a reference of entity %q, nor a value item of it", in.Name, each.dst.entity.Name)
		return
	}
	find := func(e *syntax.Entity, name string) (vItem, bool) {
		_, id, ok := m.bornItem(m.owner[e], e, name)
		if !ok {
			return vItem{}, false
		}
		return m.vals.items[id], true
	}
	it, ok := find(each.dst.entity, in.Name)
	if !ok {
		report("%q is not a value item of entity %q. write the item in values as \"item %s: ... of %s.%s\"", in.Name, each.dst.entity.Name, in.Name, m.owner[each.dst.entity], each.dst.entity.Name)
		return
	}
	// 右辺は、定数か「元の集合.値の項目」。名前が1つで終わらない右辺は、構文が式として読むことがある
	from, copied := strings.CutPrefix(in.Value, c.From+".")
	copied = copied && !strings.ContainsAny(from, " .()")
	switch {
	case len(in.Inner) > 0 || in.Operand != nil && !copied || it.kind == vMany:
		report("%q cannot be set in create [*] to %q. write a constant or \"%s.<value item>\"", in.Name, in.Value, c.From)
	case copied:
		src, ok := find(each.src.entity, from)
		if !ok {
			report("%q is not a value item of entity %q", from, each.src.entity.Name)
		} else if src.kind != it.kind || src.unit != it.unit || !slices.Equal(src.enum, it.enum) {
			report("%q cannot be set to %q. the two are different types", in.Name, in.Value)
		}
	case in.Str != nil:
		if it.kind != vText {
			report("%q is not a text. %s is a string", in.Name, in.Value)
		}
	case it.kind == vText:
		report("%q is a text. write a string in quotes, not %q", in.Name, in.Value)
	case it.kind == vEnum:
		if indexOf(it.enum, in.Value) < 0 {
			report("%q is not a value of %q%s", in.Value, it.name, nearName(in.Value, it.enum))
		}
	case !constantValue.MatchString(in.Value):
		report("%q cannot be set to %q. write a constant or \"%s.<value item>\"", in.Name, in.Value, c.From)
	}
}

// create [*] が写す元の項目を、集合の中の項目にする（条件が読まなくても、テストデータの列に出す）。
func (m *Model) registerCreateEachItems(resolvers []*vResolver) {
	if len(resolvers) == 0 {
		return
	}
	for _, c := range m.createEachStmts() {
		each := m.createEach[c]
		for _, f := range each.fields {
			if !f.item || f.from == "" {
				continue
			}
			if _, id, ok := m.bornItem(m.owner[each.src.entity], each.src.entity, f.from); ok {
				resolvers[0].collChild(c.From, id)
			}
		}
	}
}

// create [*] の文。書いた順。
func (m *Model) createEachStmts() []*syntax.Create {
	var cs []*syntax.Create
	for c := range m.createEach {
		cs = append(cs, c)
	}
	slices.SortFunc(cs, func(a, b *syntax.Create) int {
		_, x := a.Pos()
		_, y := b.Pos()
		return x - y
	})
	return cs
}

// テストデータの表の、create [*] が値を写す列。coll は元の集合、kid は写す項目。
type eachColumn struct {
	coll, kid int32
	target    string
	stmt      *syntax.Create
}

// トリガー path の create [*] が写す値の列。
func (m *Model) eachColumns(path []string) []eachColumn {
	if len(m.createEach) == 0 {
		return nil
	}
	body, _, _, ok := m.valueTrigger(path)
	if !ok {
		return nil
	}
	var out []eachColumn
	walkLowerItems(body, func(it syntax.Item) {
		c, ok := it.(*syntax.Create)
		if !ok || m.createEach[c] == nil {
			return
		}
		coll, ok := m.vals.collOf[c.From]
		if !ok {
			return
		}
		for _, f := range m.createEach[c].fields {
			if !f.item || f.from == "" {
				continue
			}
			for i, x := range m.vals.items {
				if x.parent == coll && m.vals.items[x.base].name == f.from {
					out = append(out, eachColumn{coll: coll, kid: int32(i), target: f.name, stmt: c})
					break
				}
			}
		}
	})
	return out
}

// 全部のトリガーの path。名前の順。
func (m *Model) allTriggers() [][]string {
	var triggers [][]string
	for _, sname := range slices.Sorted(maps.Keys(m.Systems)) {
		sys := m.Systems[sname]
		for _, n := range slices.Sorted(maps.Keys(sys.Entries)) {
			triggers = append(triggers, []string{sname, n})
		}
		for _, n := range slices.Sorted(maps.Keys(sys.Triggers)) {
			triggers = append(triggers, []string{sname, n})
		}
		for _, scr := range slices.Sorted(maps.Keys(sys.Screens)) {
			for _, n := range slices.Sorted(maps.Keys(sys.Screens[scr].Triggers)) {
				triggers = append(triggers, []string{sname, scr, n})
			}
		}
	}
	return triggers
}

func (m *Model) itemOfEntity(it vItem, sys string, ent *syntax.Entity) bool {
	return slices.ContainsFunc(it.srcRefs, func(r [2]string) bool {
		return r[0] == sys && m.Systems[sys].Entities[r[1]] == ent
	})
}

// entity ent の項目 field。どのブロックにあるかと、項目の番号。
func (m *Model) bornItem(sys string, ent *syntax.Entity, field string) (block int, id int32, ok bool) {
	vl := m.vals
	of := func(id int32) bool {
		it := vl.items[id]
		return it.name == field && m.itemOfEntity(it, sys, ent)
	}
	for bi, b := range vl.blocks {
		if i := slices.IndexFunc(b.own, of); i >= 0 {
			return bi, b.own[i], true
		}
	}
	// トップレベルの項目は、読むブロックに置く。どのブロックも読まなければ、置かない（block は -1）
	i := slices.IndexFunc(vl.top.own, of)
	if i < 0 {
		return -1, 0, false
	}
	id = vl.top.own[i]
	for bi, b := range vl.blocks {
		var items []int32
		for _, pt := range vl.points {
			if pt.block == int32(bi) {
				for _, r := range pt.rows {
					items = exprItems(r.expr, items)
				}
			}
		}
		for _, a := range b.afters {
			items = append(items, afterReads(a)...)
		}
		for _, x := range items {
			// 集合の中の項目と、given の名前を付けた項目は、元の項目が同じなら、この項目を読む
			it := vl.items[x]
			if x == id || it.name == field || (it.parent >= 0 || it.qual != "") && it.base == id {
				return bi, id, true
			}
		}
	}
	return -1, id, true
}

func (m *Model) resolveBornField(resolvers []*vResolver, mv *syntax.Move, i int, sys string, ent *syntax.Entity) {
	in := mv.Fields[i]
	name := mv.Target[0]
	at := &syntax.AfterTo{Node: mv.Node, Item: []string{name, in.Name}}
	report := func(format string, a ...any) { m.errf(at, format, a...) }
	if m.vals == nil {
		report("%q is not a state or a reference of entity %q, nor a value item of it", in.Name, ent.Name)
		return
	}
	bi, id, ok := m.bornItem(sys, ent, in.Name)
	if !ok {
		report("%q is not a state or a reference of entity %q, nor a value item of it. write the item in values as \"item %s: ... of %s.%s\"", in.Name, ent.Name, in.Name, sys, ent.Name)
		return
	}
	it := m.vals.items[id]
	v := vOperand{item: -1, lit: in.Value}
	// 値の項目の名前を書いた形。作るレコードの値は、その項目の値
	source := false
	if in.Str == nil && in.Operand == nil && !(it.kind == vEnum && indexOf(it.enum, in.Value) >= 0) {
		m.valueItems(func(x *syntax.ValueItem) { source = source || x.Name == in.Value })
	}
	switch {
	case len(in.Inner) > 0:
		report("%q is a value item. it takes one value, without { }", in.Name)
		return
	case it.kind == vMany:
		report("%q is a many. create cannot set a many or its count", in.Name)
		return
	case in.Operand != nil:
		if it.kind == vText || it.kind == vEnum {
			report("%q cannot be set to an expression. write a constant or a value item", in.Name)
			return
		}
	case source:
	case in.Str != nil:
		if it.kind != vText {
			report("%q is not a text. %s is a string", in.Name, in.Value)
			return
		}
		v = vOperand{item: -1, str: in.Str}
	case it.kind == vText:
		report("%q is a text. write a string in quotes, not %q", in.Name, in.Value)
		return
	case it.kind == vEnum:
		if indexOf(it.enum, in.Value) < 0 {
			report("%q is not a value of %q%s", in.Value, it.name, nearName(in.Value, it.enum))
			return
		}
	case !constantValue.MatchString(in.Value):
		report("create sets a value item to a constant or a value item. %q of %q is neither", in.Value, strings.Join([]string{name, in.Name}, "."))
		return
	}
	// どのブロックも読まない項目の値も、期待値に出す。置き先を選ばずに、全部のブロックに置く
	targets := []int{bi}
	if bi < 0 {
		targets = targets[:0]
		for i := range resolvers {
			targets = append(targets, i)
		}
	}
	unread := bi < 0
	for _, bi := range targets {
		r := resolvers[bi]
		n := m.errCount()
		x := r.operand(at, &syntax.Operand{Path: at.Item})
		if x.item < 0 || m.errCount() != n {
			return
		}
		v := v
		if in.Operand != nil {
			v = r.operand(at, in.Operand)
			if m.errCount() != n {
				return
			}
		}
		if source {
			y := r.operand(at, &syntax.Operand{Path: []string{in.Value}})
			if y.item < 0 || m.errCount() != n {
				return
			}
			if s := r.b.items[y.item]; s.kind != it.kind || s.unit != it.unit || !slices.Equal(s.enum, it.enum) {
				report("%q cannot be set to %q. the two are different types", in.Name, in.Value)
				return
			}
			v = y
		}
		decl := &syntax.After{Node: mv.Node, Call: []string{sys, fmt.Sprintf("create %s", name)}}
		r.b.afters = append(r.b.afters, &vAfter{decl: decl, call: [2]string{sys, ""}, born: &mv.Fields[0], unread: unread, tos: []vAfterTo{{decl: at, item: x.item, val: v}}})
	}
}

// エラーの文で、条件を狭める先。
func (a *vAfter) leadsTo() string {
	if a.born != nil {
		return "the create"
	}
	return fmt.Sprintf("%q", a.result)
}

// エラーの文で、after を指す語。
func (a *vAfter) what() string {
	if a.born != nil {
		// decl は内部で作った形（呼び出しの名前は "create 名前"）なので、そのまま出さない
		return fmt.Sprintf("the create of %q", strings.TrimPrefix(a.decl.Call[1], "create "))
	}
	return fmt.Sprintf("after %q is %q", strings.Join(a.decl.Call, "."), a.result)
}
