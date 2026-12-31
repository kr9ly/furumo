package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

func (f *flow) noteCondition(g *syntax.Given, fc fctx) {
	if f.condGivens == nil {
		f.condGivens = map[string]*syntax.Given{}
	}
	f.condGivens[fc.norm(g.Name)] = g
}

// 条件で選ぶ given。存在するレコードは、条件の関連端が、条件の名前のレコードを指す。0..1 で存在しないのは、
// 条件に合うレコードが無いとき。項目の条件は、値の層が読む。
func (f *flow) bindCondition(cur envSet, g *syntax.Given, fc fctx) envSet {
	f.noteCondition(g, fc)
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
		f.checkCreateName(set, it, e, unique, givens, fc)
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
		// create が値を書く項目は、given の条件の相手も、その値にする
		written := ""
		for _, in := range it.Create.Inits {
			if f.m.refs[e][in.Name] == nil && slices.Contains(unique, in.Name) {
				written += fmt.Sprintf(". choose the given by \"%s is %s\", the value that create writes", in.Name, in.Value)
			}
		}
		for _, k := range sortedKeys(rest) {
			f.badEnv, f.badKey = rest[k], ""
			f.bad(it, fc, "a record of %q with the same %s may already exist. before create, check that a given chosen by that condition is null. after waiting for another system, check it again%s",
				e.Name, strings.Join(unique, ", "), written)
			break
		}
	}
}

// 存在しないと確かめた given と同じ組のレコードは、その given の名前で作る。別の名前で作ると、同じレコードかが
// 書いたものから決まらず、仕様書に2件として出る。
func (f *flow) checkCreateName(set envSet, it *syntax.Exists, e *syntax.Entity, unique, givens []string, fc fctx) {
	if len(set) == 0 || slices.ContainsFunc(givens, func(name string) bool { return fc.norm(name) == fc.norm(it.Given) }) {
		return
	}
	for _, name := range givens {
		key, v := f.key([]string{name, syntax.ExistState}, fc)
		if v == nil {
			continue
		}
		no := valueIndex(v.st, syntax.ExistNo)
		expanded := f.expand(set, key)
		missing := true
		for _, x := range expanded {
			missing = missing && x.val(key) == no
		}
		if !missing {
			continue
		}
		for _, k := range sortedKeys(expanded) {
			f.badEnv, f.badKey = expanded[k], ""
			f.bad(it, fc, "create %q makes a record with the same %s as %q, which is null at this point. write \"create %s { … }\" to create the record that given chooses",
				it.Given, strings.Join(unique, ", "), name, name)
			break
		}
		return
	}
}

// given g の条件が、一意の組 unique で、create の値と同じ名前を比べているか。値の項目を create が書かなければ、
// 条件の相手は問わない（新しい値はシステムが決める）。
func (f *flow) checksUnique(e *syntax.Entity, g *syntax.Given, unique []string, c *syntax.Create, fc fctx) bool {
	if len(g.Where) != len(unique) {
		return false
	}
	for _, cond := range g.Where {
		if !slices.Contains(unique, cond.Field) {
			return false
		}
		for _, in := range c.Inits {
			if in.Name != cond.Field {
				continue
			}
			same := fc.norm(in.Value) == fc.norm(cond.Name)
			if f.m.refs[e][cond.Field] == nil {
				same = in.Value == cond.Name || in.Str != nil && *in.Str == cond.Name
			}
			if !same {
				return false
			}
		}
	}
	return true
}

// 組み合わせの一部と、その組み合わせで読むときの文脈。
type rebound struct {
	env envSet
	fc  fctx
}

// 条件で選んだ given は、その組のレコードを指す。ほかの呼び出しが、待つあいだに、同じ組のレコードをほかの件に作ることも、
// given の件をほかの組に使うこともあるので、組み合わせごとに、指す件を決め直す。全部の given がいまの件のままなら nil。
// overflowOnly は、ノードに持たないレコードに変わる組み合わせだけを分ける（残りは、いまの件のまま）。
func (g *graph) rebind(set envSet, fc fctx, pinned []string, overflowOnly bool) []rebound {
	f := g.f
	for _, name := range sortedKeys(fc.sc.givens) {
		given := f.condGivens[fc.norm(name)]
		e := fc.sc.givens[name]
		// 存在するかをノードに持たない entity は、読むたびにどちらでもありうるので、決め直さない
		if given == nil || slices.Contains(pinned, fc.norm(name)) || !g.m.existTracked[g.m.existStates[e]] || !g.refCondition(e, given) {
			continue
		}
		cur := fc.inst(name)
		by := map[string]envSet{}
		for _, k := range sortedKeys(set) {
			x := set[k]
			to := g.denotes(x, given, e, cur, fc)
			if overflowOnly && to != g.freshInst(e) {
				to = cur
			}
			if by[to] == nil {
				by[to] = envSet{}
			}
			by[to].add(x)
		}
		if len(by) == 0 || len(by) == 1 && by[cur] != nil {
			continue
		}
		var out []rebound
		for _, to := range sortedKeys(by) {
			same := map[string]string{}
			for k, v := range fc.same {
				same[k] = v
			}
			same[fc.norm(name)] = to
			nfc := fc
			nfc.same = same
			out = append(out, rebound{by[to], nfc})
		}
		return out
	}
	return nil
}

func (g *graph) refCondition(e *syntax.Entity, given *syntax.Given) bool {
	return slices.ContainsFunc(given.Where, func(c syntax.GivenCond) bool { return g.m.refs[e][c.Field] != nil })
}

// 組み合わせ x で、条件で選ぶ given が指す件。条件に合うレコードがあれば、その件。無ければ、いまの件が空いていれば
// いまの件、そうでなければ、空いている件か、ノードに持たない件。
func (g *graph) denotes(x env, given *syntax.Given, e *syntax.Entity, cur string, fc fctx) string {
	matches := func(inst string, i int) bool {
		if !g.exists(x, e, i) {
			return false
		}
		for _, c := range given.Where {
			r := g.m.refs[e][c.Field]
			if r == nil {
				continue
			}
			key, v := g.f.refVar(inst+".", nil, walked{ref: r}, fctx{})
			if pointsAt(v, g.f.ensure(x, key)[0].val(key)) != fc.inst(c.Name) {
				return false
			}
		}
		return true
	}
	free := ""
	curFree := cur == g.freshInst(e)
	for i := 0; i < g.count[e]; i++ {
		inst := g.inst(e, i)
		if matches(inst, i) {
			return inst
		}
		if !g.exists(x, e, i) {
			if inst == cur {
				curFree = true
			}
			if free == "" {
				free = inst
			}
		}
	}
	switch {
	case curFree:
		return cur
	case free != "":
		return free
	}
	return g.freshInst(e)
}

// 決め直しをする文。条件の分岐と、create の始めと、unique の関連端の move と、条件で選んだ given の move と、
// unique の項目を after で変える呼び出し。
func (f *flow) readsExistence(it syntax.Item, fc fctx) bool {
	switch it := it.(type) {
	case *syntax.When:
		return true
	case *syntax.Exists:
		return it.Create != nil
	case *syntax.Move:
		return f.movesUnique(it, fc) != nil || !it.Created && len(it.Target) > 1 && f.condGivens[fc.norm(it.Target[0])] != nil
	case *syntax.Call:
		sys, callee := calleeOf(it, fc)
		return len(f.uniqueWrites(sys, callee, "", fc)) > 0
	case *syntax.Return:
		sys, entry, ok := f.m.entryReturn(it)
		return ok && len(f.uniqueWrites(sys, entry, it.Name, fc)) > 0
	}
	return false
}

// mv が unique の組の関連端を付け替える move なら、そのレコードの entity。ほかは nil。
func (f *flow) movesUnique(mv *syntax.Move, fc fctx) *syntax.Entity {
	if mv.Created || len(mv.Target) != 2 || mv.To == syntax.Null {
		return nil
	}
	e := fc.sc.givens[mv.Target[0]]
	if e == nil || f.m.refs[e][mv.Target[1]] == nil || !f.m.inUnique(e, mv.Target[1]) {
		return nil
	}
	return e
}

// unique の組の関連端を付け替える前に、付け替えたあとの組のレコードが無いことを確かめているか。付け替えたあとの組は、
// 付け替える関連端は行き先、ほかの関連端は付け替えるレコードがいま指しているもの。
func (f *flow) checkMoveUnique(set envSet, mv *syntax.Move, fc fctx) {
	e := f.movesUnique(mv, fc)
	if e == nil {
		return
	}
	field := mv.Target[1]
	for _, unique := range f.m.uniqueSets(e) {
		if !slices.Contains(unique, field) {
			continue
		}
		rest := set
		for _, name := range sortedKeys(fc.sc.givens) {
			g := f.condGivens[fc.norm(name)]
			if g == nil || fc.sc.givens[name] != e || !f.checksMove(e, g, unique, field, mv.To, fc) {
				continue
			}
			rest = f.notChecked(rest, g, e, mv, fc)
		}
		for _, k := range sortedKeys(rest) {
			f.badEnv, f.badKey = rest[k], ""
			f.bad(mv, fc, "moving %q may make two records of %q with the same %s. before move, check that a given chosen by that condition is null. after waiting for another system, check it again",
				strings.Join(mv.Target, "."), e.Name, strings.Join(unique, ", "))
			break
		}
	}
}

// given g の条件の並びが unique と同じで、付け替える関連端の相手が、move の行き先か。
func (f *flow) checksMove(e *syntax.Entity, g *syntax.Given, unique []string, field, to string, fc fctx) bool {
	if len(g.Where) != len(unique) {
		return false
	}
	for _, c := range g.Where {
		if !slices.Contains(unique, c.Field) || c.Field == field && fc.norm(c.Name) != fc.norm(to) {
			return false
		}
	}
	return true
}

// set のうち、given g が「無い」と確かめた組み合わせ（g が存在せず、ほかの関連端の相手が、付け替えるレコードの
// 指している先と同じ）を外した残り。
func (f *flow) notChecked(set envSet, g *syntax.Given, e *syntax.Entity, mv *syntax.Move, fc fctx) envSet {
	existKey, v := f.key([]string{g.Name, syntax.ExistState}, fc)
	if v == nil {
		return set
	}
	yes := valueIndex(v.st, syntax.ExistYes)
	rest, missing := envSet{}, envSet{}
	for _, x := range f.expand(set, existKey) {
		if x.val(existKey) == yes {
			rest.add(x)
		} else {
			missing.add(x)
		}
	}
	for _, c := range g.Where {
		if c.Field == mv.Target[1] || f.m.refs[e][c.Field] == nil {
			continue
		}
		key, v := f.key([]string{mv.Target[0], c.Field}, fc)
		if v == nil || v.ref == nil {
			return set
		}
		idx := f.refIndex(v, fc.inst(c.Name), fc)
		next := envSet{}
		for _, x := range f.expand(missing, key) {
			if idx != absent && x.val(key) == idx {
				next.add(x)
			} else {
				rest.add(x)
			}
		}
		missing = next
	}
	return rest
}
