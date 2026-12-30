package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// レコードが存在する（it.Yes）か、存在しない組み合わせだけを残す。存在しないレコードの値は、初期値と null にする。
func (f *flow) exists(set envSet, it *syntax.Exists, fc fctx) envSet {
	key, v := f.key([]string{it.Given, syntax.ExistState}, fc)
	if v == nil {
		return set
	}
	want := valueIndex(v.st, syntax.ExistNo)
	if it.Yes {
		want = valueIndex(v.st, syntax.ExistYes)
	}
	out := envSet{}
	for _, e := range f.expand(set, key) {
		if e.val(key) == want {
			out.add(e)
		}
	}
	if !it.Yes {
		return f.reset(out, f.recordKeys(it.Given, fc))
	}
	return out
}

// レコードの値のキー。
type recordKey struct {
	key string
	v   *fvar
}

// レコード name の、存在するかのほかの、state と関連端のキー。親の state は、中の state より前に並ぶ。
// ほかのレコードからこのレコードを指す関連端は、入れない。
func (f *flow) recordKeys(name string, fc fctx) []recordKey {
	ent := fc.sc.givens[name]
	if ent == nil {
		return nil
	}
	var out []recordKey
	add := func(key string, v *fvar) {
		if v != nil {
			out = append(out, recordKey{key, v})
		}
	}
	inst := fc.inst(name)
	var walk func(prefix string, many bool, items []syntax.Item)
	walk = func(prefix string, many bool, items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				if it.Name == syntax.ExistState {
					continue
				}
				add(f.register(prefix, it, many))
				for _, val := range it.Values {
					walk(prefix, many, val.Items)
				}
			case *syntax.Many:
				if st := f.m.manyExist[it]; st != nil {
					add(f.register(prefix+it.Name+".", st, true))
				}
				walk(prefix+it.Name+".", true, it.Items)
			case *syntax.Reference:
				r := f.m.refs[ent][it.Name]
				switch {
				case r == nil || r.target == nil:
				case r.multi():
					for _, member := range f.memberList(r, fc) {
						add(f.memberVar(inst, r, member))
					}
				default:
					add(f.key([]string{name, it.Name}, fc))
				}
			}
		}
	}
	walk(inst+".", false, ent.Items)
	return out
}

// delete のあと。レコードの state と関連端を、初期値と null に戻す。
func (f *flow) forget(set envSet, it *syntax.Forget, fc fctx) envSet {
	keys := f.recordKeys(it.Target, fc)
	for _, k := range keys {
		st := k.v.st
		if k.v.ref != nil {
			st = k.v.ref.anchor()
		} else if f.quiet == 0 {
			// 削除は、どの値からも出る遷移
			for _, val := range st.Values {
				mark(f.facts.left, st, val.Name)
			}
		}
		if st != nil {
			if f.written == nil {
				f.written = map[*syntax.State]bool{}
			}
			f.written[st] = true
		}
	}
	return f.reset(set, keys)
}

// レコードの値のキーを、初期値と null にする。
func (f *flow) reset(set envSet, keys []recordKey) envSet {
	out := envSet{}
	for _, e := range set {
		for _, k := range keys {
			idx := 0
			if k.v.parent != "" && e.val(k.v.parent) != k.v.parentIdx {
				idx = absent
			}
			e = e.with(k.key, idx)
		}
		out.add(e)
	}
	return out
}

// 存在しないかもしれないレコードを読む所で、存在しない組み合わせを報告して外す。path は、given か create の名前で始まる。
// 読むのは、そのレコードの state と関連端、名前を関連端の遷移先に書くこと。存在するかの条件（is null）は読まない。
func (f *flow) guardExist(set envSet, at syntax.Item, path []string, fc fctx) envSet {
	if len(f.m.existStates) == 0 || len(path) > 1 && path[1] == syntax.ExistState {
		return set
	}
	st := f.m.existStates[fc.sc.givens[path[0]]]
	// create も delete も無い entity のレコードは、いちど存在すれば消えないので、0..1 の given の分岐は、
	// 1つのトリガーの解析で調べる。状態のグラフは、待ったあとの存在するかを持たないので、調べない
	if st == nil || f.graph != nil && !f.m.existTracked[st] {
		return set
	}
	key, v := f.key([]string{path[0], syntax.ExistState}, fc)
	if v == nil {
		return set
	}
	yes := valueIndex(v.st, syntax.ExistYes)
	out := envSet{}
	for _, e := range f.expand(set, key) {
		if e.val(key) == yes {
			out.add(e)
			continue
		}
		if at != nil {
			f.badEnv, f.badKey = e, key
			f.bad(at, fc, "%q may be missing at this point, and %q reads that record. write when %q is null before reading it", path[0], strings.Join(path, "."), path[0])
		}
	}
	return out
}
