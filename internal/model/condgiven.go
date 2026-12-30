package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 条件で選ぶ given。存在するレコードは、条件の関連端が、条件の名前のレコードを指す。0..1 で存在しないのは、
// 条件に合うレコードが無いとき。項目の条件は、値の層が読む。
func (f *flow) bindCondition(cur envSet, g *syntax.Given, fc fctx) envSet {
	if f.condGivens == nil {
		f.condGivens = map[string]*syntax.Given{}
	}
	f.condGivens[fc.norm(g.Name)] = g
	e := fc.sc.givens[g.Name]
	for _, c := range g.Where {
		if f.m.refs[e][c.Field] != nil {
			cur = f.guardExist(cur, g, []string{c.Name}, fc)
		}
	}
	existKey, v := f.key([]string{g.Name, syntax.ExistState}, fc)
	if v == nil {
		return cur
	}
	yes := valueIndex(v.st, syntax.ExistYes)
	found, missing := envSet{}, envSet{}
	for _, x := range f.expand(cur, existKey) {
		if x.val(existKey) == yes {
			found.add(x)
		} else if g.Mult == "0..1" {
			missing.add(x)
		}
	}
	for _, c := range g.Where {
		key, v := f.key([]string{g.Name, c.Field}, fc)
		if v == nil || v.ref == nil {
			continue
		}
		idx := f.refIndex(v, fc.inst(c.Name), fc)
		if idx == absent {
			continue
		}
		next := envSet{}
		for _, x := range f.expand(found, key) {
			if x.val(key) == idx {
				next.add(x)
			}
		}
		found = next
	}
	// 状態のグラフは、ほかのレコードも持つ。条件に合うレコードがあれば、「無い」にならない
	if f.graph != nil {
		for i := 0; i < f.graph.count[e]; i++ {
			if inst := f.graph.inst(e, i); inst != fc.inst(g.Name) {
				missing = f.without(missing, g, inst, fc)
			}
		}
	}
	for _, x := range missing {
		found.add(x)
	}
	return found
}

// set から、レコード inst が存在して、given g の関連端の条件に全部合う組み合わせを外す。
func (f *flow) without(set envSet, g *syntax.Given, inst string, fc fctx) envSet {
	same := map[string]string{}
	for k, v := range fc.same {
		same[k] = v
	}
	same[fc.norm(g.Name)] = inst
	other := fc
	other.same = same
	existKey, v := f.key([]string{g.Name, syntax.ExistState}, other)
	if v == nil {
		return set
	}
	yes := valueIndex(v.st, syntax.ExistYes)
	rest, match := envSet{}, envSet{}
	for _, x := range f.expand(set, existKey) {
		if x.val(existKey) == yes {
			match.add(x)
		} else {
			rest.add(x)
		}
	}
	refs := false
	for _, c := range g.Where {
		key, v := f.key([]string{g.Name, c.Field}, other)
		if v == nil || v.ref == nil {
			continue
		}
		refs = true
		idx := f.refIndex(v, fc.inst(c.Name), fc)
		next := envSet{}
		for _, x := range f.expand(match, key) {
			if x.val(key) == idx {
				next.add(x)
			} else {
				rest.add(x)
			}
		}
		match = next
	}
	if !refs {
		return set
	}
	return rest
}

// 一意の組を持つ entity のレコードを作る前に、その組で選んだ given が存在しないことを確かめているか。
func (f *flow) checkCreateUnique(set envSet, it *syntax.Exists, fc fctx) {
	e := fc.sc.givens[it.Given]
	if e == nil {
		return
	}
	for _, unique := range f.m.uniqueSets(e) {
		var givens []string
		for _, name := range sortedKeys(fc.sc.givens) {
			g := f.condGivens[fc.norm(name)]
			if g != nil && fc.sc.givens[name] == e && f.checksUnique(e, g, unique, it.Create, fc) {
				givens = append(givens, name)
			}
		}
		rest := set
		for _, name := range givens {
			key, v := f.key([]string{name, syntax.ExistState}, fc)
			if v == nil {
				continue
			}
			yes := valueIndex(v.st, syntax.ExistYes)
			next := envSet{}
			for _, x := range f.expand(rest, key) {
				if x.val(key) == yes {
					next.add(x)
				}
			}
			rest = next
		}
		for _, k := range sortedKeys(rest) {
			f.badEnv, f.badKey = rest[k], ""
			f.bad(it, fc, "a record of %q with the same %s may already exist. before create, check that a given chosen by that condition is null",
				e.Name, strings.Join(unique, ", "))
			break
		}
	}
}

// given g の条件が、一意の組 unique で、create の値と同じ名前を比べているか。項目の条件の右側は入力の名前なので、比べない。
func (f *flow) checksUnique(e *syntax.Entity, g *syntax.Given, unique []string, c *syntax.Create, fc fctx) bool {
	if len(g.Where) != len(unique) {
		return false
	}
	for _, cond := range g.Where {
		if !slices.Contains(unique, cond.Field) {
			return false
		}
		for _, in := range c.Inits {
			if f.m.refs[e][cond.Field] != nil && in.Name == cond.Field && fc.norm(in.Value) != fc.norm(cond.Name) {
				return false
			}
		}
	}
	return true
}
