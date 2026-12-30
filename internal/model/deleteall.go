package model

import "github.com/kr9ly/furumo/internal/syntax"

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
