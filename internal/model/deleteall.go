package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 「delete all 名前.関連端」。関連端は、多重度 * の逆方向の関連端。指す先の entity の件のうち、もとの方向の関連端が名前のレコードを
// 指しているものを、全部消す。

// 名前と関連端を確かめる。消すレコードの entity と、もとの方向の関連端を返す。書けない形なら、エラーの文を返す。
func (m *Model) deleteAllTarget(e *syntax.Entity, path []string) (*refEnd, string) {
	if len(path) != 2 || e == nil {
		return nil, "\"delete all\" takes the name of a given or a created record and one of its inverse references"
	}
	r := m.refs[e][path[1]]
	switch {
	case r == nil || r.inverseOf == nil || !r.multi() || r.target == nil:
		return nil, "\"delete all\" takes an inverse reference of multiplicity *. \"" + path[1] + "\" is not one"
	case r.inverseOf.multi():
		return nil, "\"delete all\" cannot be written for a many-to-many reference. remove the records from \"" + path[1] + "\" instead"
	}
	return r, ""
}

// 消すレコードの候補。状態のグラフでは件の全部、1つのトリガーの解析では、その entity の given。
func (f *flow) recordsOf(e *syntax.Entity, fc fctx) []string {
	var out []string
	if f.graph != nil {
		for i := 0; i < f.graph.count[e]; i++ {
			out = append(out, f.graph.inst(e, i))
		}
		return out
	}
	seen := map[string]bool{}
	for _, name := range sortedKeys(fc.sc.givens) {
		if inst := fc.inst(name); fc.sc.givens[name] == e && !seen[inst] {
			seen[inst] = true
			out = append(out, inst)
		}
	}
	// 経路の探索は、ほかのentryが受け取るか作ったレコードも、候補にする
	for _, k := range fc.known {
		if k.e == e && !seen[k.inst] {
			seen[k.inst] = true
			out = append(out, k.inst)
		}
	}
	return out
}

func (f *flow) deleteAll(set envSet, it *syntax.Delete, fc fctx) envSet {
	r := f.m.deleteAlls[it]
	if r == nil {
		return set
	}
	target := fc.inst(it.Target[0])
	if f.graph == nil {
		// 1つのトリガーの解析は、名前の付いていないレコードを持たない。どの state を変えるトリガーかは、ここで記録する
		// （状態のグラフは、変える state で、トリガーを選ぶ）
		f.writeAll(r.target, fc)
	}
	for _, inst := range f.recordsOf(r.target, fc) {
		ic := itContext(fc, r.target, inst)
		exist, ev := f.key([]string{itName, syntax.ExistState}, ic)
		ref, rv := f.key([]string{itName, r.inverseOf.decl.Name}, ic)
		if ev == nil || rv == nil {
			continue
		}
		yes, no := valueIndex(ev.st, syntax.ExistYes), valueIndex(ev.st, syntax.ExistNo)
		set = f.expand(f.expand(set, exist), ref)
		deleted, kept := envSet{}, envSet{}
		for _, e := range set {
			if e.val(exist) == yes && pointsAt(rv, e.val(ref)) == target {
				deleted.add(e.with(exist, no))
			} else {
				kept.add(e)
			}
		}
		if len(deleted) > 0 {
			if f.quiet == 0 {
				mark(f.facts.left, ev.st, syntax.ExistYes)
			}
			if f.written == nil {
				f.written = map[*syntax.State]bool{}
			}
			f.written[ev.st] = true
			deleted = f.markDeleted(f.reset(deleted, f.recordKeys(itName, ic)), itName, ic)
		}
		for _, e := range deleted {
			kept.add(e)
		}
		set = kept
	}
	return set
}

// entity のレコードの削除が変える state を、このトリガーが変えるものとして記録する。
func (f *flow) writeAll(e *syntax.Entity, fc fctx) {
	if f.written == nil {
		f.written = map[*syntax.State]bool{}
	}
	if st := f.m.existStates[e]; st != nil {
		f.written[st] = true
		if f.quiet == 0 {
			mark(f.facts.left, st, syntax.ExistYes)
		}
	}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				f.written[it] = true
				for _, val := range it.Values {
					if f.quiet == 0 {
						mark(f.facts.left, it, val.Name)
					}
					walk(val.Items)
				}
			case *syntax.Many:
				walk(it.Items)
			case *syntax.Reference:
				if r := f.m.refs[e][it.Name]; r != nil && r.inverseOf == nil {
					if a := r.anchor(); a != nil {
						f.written[a] = true
					}
				}
			}
		}
	}
	walk(e.Items)
}

// 集合を受け取る given の名前を指す「delete all 一覧」と「move all 一覧.状態」。集合の件のうち、条件に合うものをまとめて消す、変える。

// 件 ic が、存在していて、集合の条件に合う組み合わせと、合わない組み合わせに分ける。値の項目の条件がある集合は、state の
// 条件に合っても、入らないことがある（両方に入れる）。
func (f *flow) splitByCondition(envs envSet, set setOfRecords, ic fctx, existing bool) (in, out envSet) {
	var x syntax.Expr
	if set.cond != nil {
		x = onIt(set.cond)
	}
	var exist string
	var yes int
	if existing {
		exist, yes = f.existKey(set.entity, ic)
	}
	if exist != "" {
		envs = f.expand(envs, exist)
	}
	if x != nil {
		for _, a := range atoms(x) {
			if k, v := f.key(a.Path, ic); v != nil {
				envs = f.expand(envs, k)
			}
		}
	}
	in, out = envSet{}, envSet{}
	for _, e := range envs {
		if exist != "" && e.val(exist) != yes || x != nil && !f.holds(e, x, ic) {
			out.add(e)
			continue
		}
		in.add(e)
		if set.byItem {
			out.add(e)
		}
	}
	return in, out
}

// 件が存在するかを持つキーと、存在する値。持たなければ ""。
func (f *flow) existKey(ent *syntax.Entity, ic fctx) (string, int) {
	if st := f.m.existStates[ent]; st != nil && f.m.existTracked[st] {
		if k, v := f.key([]string{itName, syntax.ExistState}, ic); v != nil {
			return k, valueIndex(v.st, syntax.ExistYes)
		}
	}
	return "", 0
}

// 集合に入った件が存在する組み合わせと、ほかに分ける。1つのトリガーの解析では、どの件が入るかを持たないので、条件で分ける。
func (f *flow) splitSet(envs envSet, set setOfRecords, ic fctx) (in, out envSet) {
	if f.graph == nil {
		return f.splitByCondition(envs, set, ic, true)
	}
	exist, yes := f.existKey(set.entity, ic)
	if exist != "" {
		envs = f.expand(envs, exist)
	}
	in, out = envSet{}, envSet{}
	for _, e := range envs {
		if f.isMember(e, set, ic) && (exist == "" || e.val(exist) == yes) {
			in.add(e)
		} else {
			out.add(e)
		}
	}
	return in, out
}

func (f *flow) deleteSet(envs envSet, it *syntax.Delete, set setOfRecords, fc fctx) envSet {
	if f.graph == nil {
		f.writeAll(set.entity, fc)
	}
	for _, inst := range f.recordsOf(set.entity, fc) {
		ic := itContext(fc, set.entity, inst)
		in, out := f.splitSet(envs, set, ic)
		if k, v := f.key([]string{itName, syntax.ExistState}, ic); v != nil && len(in) > 0 {
			gone := envSet{}
			for _, e := range in {
				gone.add(e.with(k, valueIndex(v.st, syntax.ExistNo)))
			}
			for _, e := range f.markDeleted(f.reset(gone, f.recordKeys(itName, ic)), itName, ic) {
				out.add(e)
			}
		}
		envs = out
	}
	return envs
}

func (f *flow) moveSet(envs envSet, mv *syntax.Move, set setOfRecords, fc fctx) envSet {
	st := findState(set.entity.Items, mv.Target[1])
	if st == nil {
		return f.moveSetRef(envs, mv, set, fc)
	}
	to := valueIndex(st, mv.To)
	if to == absent {
		return envs
	}
	if f.written == nil {
		f.written = map[*syntax.State]bool{}
	}
	f.written[st] = true
	records := f.recordsOf(set.entity, fc)
	if f.quiet == 0 && len(records) > 0 {
		f.facts.moveVisited[mv] = true
		if f.facts.moveFrom[mv] == nil {
			f.facts.moveFrom[mv] = map[string]bool{}
		}
	}
	// 状態遷移図と、入る遷移の検査には、書いた遷移元からの遷移を全部数える
	if f.graph == nil {
		for _, from := range mv.From {
			f.setEdge(st, mv, from, mv.To)
		}
	}
	for _, inst := range records {
		ic := itContext(fc, set.entity, inst)
		in, out := f.splitSet(envs, set, ic)
		k, v := f.key([]string{itName, st.Name}, ic)
		if v == nil {
			return envs
		}
		for _, e := range f.expand(in, k) {
			cur := e.val(k)
			if cur != absent && contains(mv.From, st.Values[cur].Name) {
				if f.quiet == 0 {
					f.facts.moveFrom[mv][st.Values[cur].Name] = true
				}
				f.setEdge(st, mv, st.Values[cur].Name, mv.To)
				e = e.with(k, to)
			}
			out.add(e)
		}
		envs = out
	}
	return envs
}

// 値が変わる遷移を、入る遷移と出る遷移として記録する。
func (f *flow) setEdge(st *syntax.State, mv *syntax.Move, from, to string) {
	if f.quiet > 0 || from == to {
		return
	}
	mark(f.facts.left, st, from)
	mark(f.facts.entered, st, to)
	if f.facts.trans[st] == nil {
		f.facts.trans[st] = map[[2]string]map[string]bool{}
	}
	pair := [2]string{from, to}
	if f.facts.trans[st][pair] == nil {
		f.facts.trans[st][pair] = map[string]bool{}
	}
	f.facts.trans[st][pair][f.label] = true
}

// 「move all 一覧.状態: 値 to 値」を確かめる。
func (m *Model) resolveSetMove(mv *syntax.Move, set setOfRecords, sc scope) {
	e, name := set.entity, strings.Join(mv.Target, ".")
	var st *syntax.State
	if len(mv.Target) == 2 {
		st = findState(e.Items, mv.Target[1])
	}
	switch {
	case !mv.All:
		m.errf(mv, "\"%s\" is a set of records. write \"move all\"", mv.Target[0])
		return
	case st == nil && len(mv.Target) == 2 && m.refs[e][mv.Target[1]] != nil && m.refs[e][mv.Target[1]].inverseOf == nil && !m.refs[e][mv.Target[1]].multi():
		m.resolveSetRefMove(mv, set, sc)
		return
	case st == nil:
		m.errf(mv, "\"move all\" on a set of records takes a state or a reference of entity \"%s\". \"%s\" is neither", e.Name, name)
		return
	case m.owner[e] != sc.sys.Name:
		m.errf(mv, "\"%s\" is a state of an entity owned by system \"%s\". it cannot be changed from system \"%s\"", name, m.owner[e], sc.sys.Name)
		return
	case len(mv.FromConds) > 0 || len(mv.Inits) > 0:
		m.errf(mv, "conditions or values in { } cannot be written for \"move all\" on a set of records")
		return
	}
	for _, v := range append(slices.Clone(mv.From), mv.To) {
		if valueIndex(st, v) == absent {
			m.errf(mv, "value \"%s\" does not exist in state \"%s\"", v, st.Name)
			return
		}
	}
	if m.setMoves == nil {
		m.setMoves = map[*syntax.Move]setOfRecords{}
	}
	m.setMoves[mv] = set
}

// 「move all 一覧.関連端: 遷移元 to 値」を確かめる。遷移元と値は、1件の関連端の move と同じ。
func (m *Model) resolveSetRefMove(mv *syntax.Move, set setOfRecords, sc scope) {
	e, name := set.entity, strings.Join(mv.Target, ".")
	r := m.refs[e][mv.Target[1]]
	switch {
	case m.owner[e] != sc.sys.Name:
		m.errf(mv, "\"%s\" is a reference of an entity owned by system \"%s\". it cannot be changed from system \"%s\"", name, m.owner[e], sc.sys.Name)
		return
	case len(mv.FromConds) > 0 || len(mv.Inits) > 0:
		m.errf(mv, "conditions or values in { } cannot be written for \"move all\" on a set of records")
		return
	}
	m.checkRefValues(mv, mv.Target, r, mv.From, sc, nullInFrom)
	m.checkRefValues(mv, mv.Target, r, []string{mv.To}, sc, nullInTo)
	if m.setMoves == nil {
		m.setMoves = map[*syntax.Move]setOfRecords{}
	}
	m.setMoves[mv] = set
}

// 「delete all 一覧」を確かめる。
func (m *Model) resolveSetDelete(it *syntax.Delete, set setOfRecords, sc scope) {
	if m.owner[set.entity] != sc.sys.Name {
		m.errf(it, "\"%s\" contains records owned by system \"%s\". they cannot be deleted from system \"%s\"", it.Target[0], m.owner[set.entity], sc.sys.Name)
		return
	}
	if m.setDeletes == nil {
		m.setDeletes = map[*syntax.Delete]setOfRecords{}
	}
	m.setDeletes[it] = set
}

// 集合の件の関連端を付け替える。遷移元に合わない件は、state の move all と同じで、変えない。
func (f *flow) moveSetRef(envs envSet, mv *syntax.Move, set setOfRecords, fc fctx) envSet {
	// 1つのトリガーの解析は、名前の付いていないレコードを持たない。変える関連端は、件が無くても記録する
	// （状態のグラフは、変える関連端で、トリガーを選ぶ）
	if st := f.m.refs[set.entity][mv.Target[1]].anchor(); st != nil {
		if f.written == nil {
			f.written = map[*syntax.State]bool{}
		}
		f.written[st] = true
	}
	records := f.recordsOf(set.entity, fc)
	if f.quiet == 0 && len(records) > 0 {
		f.facts.moveVisited[mv] = true
		if f.facts.moveFrom[mv] == nil {
			f.facts.moveFrom[mv] = map[string]bool{}
		}
	}
	for _, inst := range records {
		ic := itContext(fc, set.entity, inst)
		in, out := f.splitSet(envs, set, ic)
		k, v := f.key([]string{itName, mv.Target[1]}, ic)
		if v == nil || v.ref == nil {
			return envs
		}
		to := f.refIndex(v, refValue(mv.To, ic), ic)
		if to == absent {
			return envs
		}
		for _, e := range f.expand(in, k) {
			name := v.st.Values[e.val(k)].Name
			from := ""
			for _, x := range mv.From {
				if x != syntax.Others && refValue(x, ic) == name {
					from = x
				}
			}
			if from == "" && name != syntax.Null && contains(mv.From, syntax.Others) {
				from = syntax.Others
			}
			if from != "" {
				if f.quiet == 0 {
					f.facts.moveFrom[mv][from] = true
				}
				e = e.with(k, to)
			}
			out.add(e)
		}
		envs = out
	}
	return envs
}
