package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// after が書く、一意の組の項目1つ。
type uniqueWrite struct {
	name, field string // given の名前と、項目の名前
	value       string // 書く値の書き方。given の条件で言えない式なら空
}

// after を付けた、呼び出し先の system と名前。
func calleeOf(c *syntax.Call, fc fctx) (sys, callee string) {
	switch len(c.Target) {
	case 1:
		return fc.sc.sys.Name, c.Target[0]
	case 2:
		return c.Target[0], c.Target[1]
	}
	return "", ""
}

// after の一意の組の検査が読むもの（一意の組があるか、entry の中の result の文から entry を引く表）を作る。フロー解析が並行に読むので、先に作る。
func (m *Model) noteEntryReturns() {
	for _, s := range m.Systems {
		for _, e := range s.Entities {
			m.hasUnique = m.hasUnique || len(m.uniqueSets(e)) > 0
		}
	}
	m.returns = map[*syntax.Return][2]string{}
	for sysName, s := range m.Systems {
		for name, e := range s.Entries {
			walkLowerItems(m.entryBody(e), func(x syntax.Item) {
				if r, ok := x.(*syntax.Return); ok && !r.Fail {
					m.returns[r] = [2]string{sysName, name}
				}
			})
		}
	}
}

func (m *Model) entryReturn(it *syntax.Return) (sys, entry string, ok bool) {
	at, ok := m.returns[it]
	return at[0], at[1], ok
}

// sys の callee の結果 result（空ならどの結果でも）の after が書く、一意の組の項目。
func (f *flow) uniqueWrites(sys, callee, result string, fc fctx) []uniqueWrite {
	if !f.m.hasUnique || f.m.vals == nil || callee == "" {
		return nil
	}
	var out []uniqueWrite
	add := func(item []string, v *syntax.Operand) {
		if len(item) != 2 {
			return
		}
		if e := fc.sc.givens[item[0]]; e == nil || f.m.refs[e][item[1]] != nil || !f.m.inUnique(e, item[1]) {
			return
		}
		w := uniqueWrite{name: item[0], field: item[1]}
		if v != nil && v.Arith == nil && len(v.Terms) == 0 && !v.Count {
			switch {
			case len(v.Path) > 0:
				w.value = strings.Join(v.Path, ".")
			case v.Str != nil:
				w.value = *v.Str
			default:
				w.value = v.Lit
			}
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	read := func(items []syntax.Item) {
		for _, it := range items {
			a, ok := it.(*syntax.After)
			if !ok || len(a.Call) == 0 || a.Call[len(a.Call)-1] != callee || len(a.Call) == 2 && a.Call[0] != sys || result != "" && a.Result != result {
				continue
			}
			for _, x := range a.Items {
				switch x := x.(type) {
				case *syntax.AfterTo:
					add(x.Item, x.Value)
				case *syntax.AfterIs:
					add(x.Item, x.Value)
				}
			}
		}
	}
	read(f.m.vals.topDecls)
	for _, b := range f.m.vals.blocks {
		read(b.decl.Items)
	}
	return out
}

// after が一意の組の項目を変える前に、書く値で選んだ given が存在しないことを確かめているか。
// waits は、ほかの system から返る結果（after の前に確かめ直す位置が無い）。at は、エラーを出す文。
func (f *flow) checkAfterUnique(set envSet, sys, callee, result string, waits bool, at syntax.Item, fc fctx) {
	writes := f.uniqueWrites(sys, callee, result, fc)
	for _, wr := range writes {
		e := fc.sc.givens[wr.name]
		for _, unique := range f.m.uniqueSets(e) {
			if !slices.Contains(unique, wr.field) {
				continue
			}
			// 組のほかの項目は、レコードのいまの値を given の条件で言えないので、同じ after が書く必要がある
			own := ""
			values := map[string]string{}
			for _, x := range writes {
				if x.name == wr.name {
					values[x.field] = x.value
				}
			}
			for _, field := range unique {
				if f.m.refs[e][field] == nil && values[field] == "" && field != wr.field {
					own = field
				}
			}
			// 書かない項目は、given の条件が、レコードのいまの値（「明細.枝番」）を相手にしていればよい
			current := func(c syntax.GivenCond) bool { return values[c.Field] == "" && c.Name == wr.name+"."+c.Field }
			if own != "" {
				for _, name := range sortedKeys(fc.sc.givens) {
					if g := f.condGivens[fc.norm(name)]; g != nil && fc.sc.givens[name] == e && slices.ContainsFunc(g.Where, func(c syntax.GivenCond) bool { return c.Field == own && current(c) }) {
						own = ""
						break
					}
				}
			}
			rest := set
			for _, name := range sortedKeys(fc.sc.givens) {
				g := f.condGivens[fc.norm(name)]
				if waits || own != "" || g == nil || fc.sc.givens[name] != e || !f.checksMove(e, g, unique, wr.field, wr.value, fc) ||
					slices.ContainsFunc(g.Where, func(c syntax.GivenCond) bool {
						return f.m.refs[e][c.Field] == nil && c.Name != values[c.Field] && !current(c)
					}) {
					continue
				}
				rest = f.notChecked(rest, g, e, &syntax.Move{Target: []string{wr.name, wr.field}}, fc)
			}
			for _, k := range sortedKeys(rest) {
				how := "check that a given chosen by \"" + wr.field + " is " + wr.value + "\" is null. after waiting for another system, check it again"
				switch {
				case waits:
					how = "a check before the call is not enough, because another system is waited for. change it with an after on a decision that follows the check"
				case own != "":
					how = fmt.Sprintf("check that a given chosen by \"%s is %s.%s\", the value that the record already has, is null", own, wr.name, own)
				case wr.value == "":
					how = "no given can be chosen by the value this after writes. write an item or a constant"
				}
				f.badEnv, f.badKey = rest[k], ""
				f.bad(at, fc, "after changes %q, which is unique. a record with the same %s may already exist. %s", wr.field, strings.Join(unique, ", "), how)
				break
			}
		}
	}
}
