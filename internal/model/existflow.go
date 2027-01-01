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
	// 関係で決める given は、指す先が無い組み合わせを残す（bindRelation と同じ）。そのとき、given の件は決まらないので、
	// その件が存在しないことを理由に外すと、指す先の件が1つも無い組み合わせで、トリガーが実行されなくなる
	link, none := "", func(env) bool { return false }
	if it.Optional != nil {
		if rel := f.m.relGivens[it.Optional]; rel != nil {
			path := []string{rel.base}
			for _, r := range rel.ends {
				path = append(path, r.decl.Name)
			}
			if k, lv := f.key(path, fc); lv != nil && lv.ref != nil {
				link, none = k, func(e env) bool { return e.val(k) == 0 }
				set = f.expand(set, link)
			}
		}
	}
	out := envSet{}
	for _, e := range f.expand(set, key) {
		if e.val(key) == want || none(e) {
			out.add(e)
		}
	}
	if !it.Yes {
		return f.markCreated(f.reset(out, f.recordKeys(it.Given, fc)), it, it.Given, fc)
	}
	return out
}

// ほかの system を呼んで待つあいだに、ほかのトリガーが、create で作る名前のレコードを作りうる。「存在しない」の
// 組み合わせに、「存在する」を足す。そのあとの create は、確かめ直していなければ checkCreateExists が報告する。
func (f *flow) createdWhileWaiting(set envSet, fc fctx) envSet {
	if f.graph != nil {
		return set
	}
	for _, name := range sortedKeys(fc.sc.givens) {
		if !f.m.createdByName[name] {
			continue
		}
		key, v := f.key([]string{name, syntax.ExistState}, fc)
		if v == nil {
			continue
		}
		no, yes := valueIndex(v.st, syntax.ExistNo), valueIndex(v.st, syntax.ExistYes)
		out := envSet{}
		for _, e := range f.expand(set, key) {
			out.add(e)
			if e.val(key) == no {
				out.add(e.with(key, yes))
			}
		}
		set = out
	}
	return set
}

// 名前の given のレコードを作る create は、無いことを確かめていない経路があればエラーにする。展開した
// 「存在しないこと」の文は、存在する組み合わせをここで外すので、後ろの move の遷移元の検査には届かない。
// 新しいレコードを作る create（entity を書いた形）は、ここで外すのが意味なので調べない。
// ほかの system を呼んで待ったあとも調べる（unique の組と同じく、読み直す）。状態遷移グラフは、待つあいだに
// 同じレコードが作られた経路をそこで終える近似のままにする。
func (f *flow) checkCreateExists(set envSet, it *syntax.Exists, fc fctx) {
	if f.graph != nil || len(it.Create.Type) > 0 {
		return
	}
	key, v := f.key([]string{it.Given, syntax.ExistState}, fc)
	if v == nil {
		return
	}
	absentValue := valueIndex(v.st, syntax.ExistNo)
	for _, e := range f.expand(set, key) {
		if e.val(key) != absentValue {
			f.badEnv, f.badKey = e, key
			f.bad(it.Create, fc, "%q may already exist at this point, and this statement creates it", it.Given)
			return
		}
	}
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
	// 削除の無い entity では、0..1 と書いていない given のレコードは存在する（関連端をたどって決めたものは、指されている。
	// 指していないことは、別に報告する）
	if !f.m.existTracked[st] && !f.optional[fc.inst(path[0])] {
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
			f.bad(at, fc, "%q may be missing at this point, and %q reads that record. write when %q is null before reading it%s", path[0], strings.Join(path, "."), path[0], f.orderHint(path[0]))
		}
	}
	return out
}

// 作ったレコードの印の始まり。名前は state のキーではない。
const createdKey = "created\x00"

// このトリガーで作ったレコード。
type createdRecord struct {
	at   syntax.Item // create の文
	name string
	fc   fctx
}

// 作ったレコードの組み合わせに、印を付ける。多重度 1 の関連端が決まっているかを、待つ所とトリガーの終わりで調べる。
// 状態のグラフは、組み合わせに持ち続けないので、付けない（1つのトリガーの解析で調べる）。
func (f *flow) markCreated(set envSet, at syntax.Item, name string, fc fctx) envSet {
	if f.graph != nil || len(f.m.refs) == 0 {
		return set
	}
	marker := createdKey + fc.inst(name)
	if f.created == nil {
		f.created = map[string]createdRecord{}
	}
	f.created[marker] = createdRecord{at, name, fc}
	out := envSet{}
	for _, e := range set {
		out.add(e.with(marker, 1))
	}
	return out
}

// 組み合わせで、レコード inst をこのトリガーで作ったか。印を付けるのは、1つのトリガーの解析だけ。
func createdIn(e env, inst string) bool {
	_, ok := e.get(createdKey + inst)
	return ok
}

// 作ったレコードの多重度 1 の関連端が、指していない組み合わせを報告する。when は、調べる所（待つ呼び出しか、トリガーの終わり）。
func (f *flow) checkCreated(set envSet, when string) {
	for _, marker := range sortedKeys(f.created) {
		c := f.created[marker]
		var refs []recordKey
		for _, k := range f.recordKeys(c.name, c.fc) {
			if k.v.ref != nil && k.v.member == "" && k.v.ref.decl.Mult == "1" {
				refs = append(refs, k)
			}
		}
		existKey, v := f.key([]string{c.name, syntax.ExistState}, c.fc)
		if v == nil {
			continue
		}
		for _, k := range sortedKeys(set) {
			e := set[k]
			if _, ok := e.get(marker); !ok || e.val(existKey) != valueIndex(v.st, syntax.ExistYes) {
				continue
			}
			for _, r := range refs {
				if e.val(r.key) == 0 {
					f.badEnv, f.badKey = e, r.key
					f.bad(c.at, c.fc, "%q has multiplicity 1, but the created record %q does not point at a record %s. set it in create { } or with move before that", c.name+"."+r.v.ref.decl.Name, c.name, when)
				}
			}
		}
	}
}
