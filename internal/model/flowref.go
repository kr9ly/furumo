package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// フロー解析が読む関連端。関連端は、指す先を値に持つ state として、組み合わせに入れる。
// 値は、null、トリガーの given（同じレコードにした given は代表の名前）、どの given でもないレコード。

// どの given でもないレコードを表す値の名前。
const otherRecord = "another record"

// 関連端のキーを作る。値の並びは、最初に作った時点で、その位置で見える given から決める。
// 多重度が * の関連端を通るものは、いまは組み合わせに入れない（読む条件は、どの組み合わせでも成り立つものとして読む）。
func (f *flow) refVar(prefix string, path []string, w walked, fc fctx) (string, *fvar) {
	if w.multi {
		return "", nil
	}
	key := prefix + w.ref.decl.Name
	if v := f.vars[key]; v != nil {
		return key, v
	}
	st := &syntax.State{Name: w.ref.decl.Name, Values: []*syntax.Value{{Name: syntax.Null}}}
	seen := map[string]bool{}
	var names []string
	for name, e := range fc.sc.givens {
		if e != w.ref.target {
			continue
		}
		if n := fc.inst(name); !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		st.Values = append(st.Values, &syntax.Value{Name: n})
	}
	st.Values = append(st.Values, &syntax.Value{Name: otherRecord})
	v := &fvar{st: st, prefix: prefix, ref: w.ref}
	if f.subject != nil {
		v.subj = f.refSubject(path, fc)
		v.vtext = []string{""}
		for _, n := range names {
			v.vtext = append(v.vtext, f.subject(n))
		}
		v.vtext = append(v.vtext, "ほかの"+w.ref.target.Name)
	}
	f.vars[key] = v
	return key, v
}

// 関係をたどる名前（統合元.統合先）の、仕様書の文の主語（「まとめて使わなくする会員」の統合先）。
// 関連端を通らない名前（given の名前と many）は""。
func (f *flow) refSubject(path []string, fc fctx) string {
	if len(path) < 2 || fc.sc.givens[path[0]] == nil {
		return ""
	}
	e := fc.sc.givens[path[0]]
	out, through := f.subject(fc.norm(path[0])), false
	for _, seg := range path[1:] {
		r := f.m.refs[e][seg]
		if r == nil || r.target == nil {
			return ""
		}
		out += "の" + seg
		e, through = r.target, true
	}
	if !through {
		return ""
	}
	return out
}

// 関連端の値の集まりを、仕様書の文にする（「まとめて使わなくする会員」の統合先が無い）。
// 取りうる値の全部なら""（条件にならない）。多重度 1 の関連端は、null を取りうる値に数えない。
func refValuesText(v *fvar, set map[int]bool) string {
	subj := v.subj
	if subj == "" {
		subj = "「" + strings.TrimSuffix(v.prefix, ".") + "」の" + v.ref.decl.Name
	}
	first := 0
	if v.ref.decl.Mult == "1" {
		first = 1
	}
	all, none := true, true
	for i := first; i < len(v.st.Values); i++ {
		all = all && set[i]
		none = none && !set[i]
	}
	if all || none {
		return ""
	}
	var parts []string
	if set[0] && first == 0 {
		parts = append(parts, subj+"が無い")
	}
	some, every := []string{}, true
	for i := 1; i < len(v.st.Values); i++ {
		if !set[i] {
			every = false
			continue
		}
		t := v.st.Values[i].Name
		if i < len(v.vtext) {
			t = v.vtext[i]
		}
		some = append(some, t)
	}
	switch {
	case every && len(some) > 0:
		parts = append(parts, subj+"がある")
	case len(some) > 0:
		parts = append(parts, subj+"が"+strings.Join(some, "か"))
	}
	return strings.Join(parts, condOr)
}

// 関連端についての条件（is null、is not 統合先）の、取りうる値の集まり。
func refCondSet(v *fvar, a *syntax.Atom, fc fctx) map[int]bool {
	set := map[int]bool{}
	for i, val := range v.st.Values {
		match := false
		for _, x := range a.Values {
			match = match || refValue(x, fc) == val.Name
		}
		if match != a.Not {
			set[i] = true
		}
	}
	return set
}

// 関連端を変える move の、仕様書の文（「まとめて使わなくする会員」の統合先が「まとめたあとも使う会員」になる）。
func refMoveText(v *fvar, to int) string {
	subj := v.subj
	if subj == "" {
		subj = "「" + strings.TrimSuffix(v.prefix, ".") + "」の" + v.ref.decl.Name
	}
	if to == 0 {
		return subj + "が無くなる"
	}
	t := v.st.Values[to].Name
	if to < len(v.vtext) {
		t = v.vtext[to]
	}
	return subj + "が" + t + "になる"
}

// 関連端の値の名前を、組み合わせの値の名前にする。given の名前は、同じレコードにした代表の名前。
func refValue(name string, fc fctx) string {
	if name == syntax.Null {
		return name
	}
	return fc.inst(name)
}

// 関連端についての条件（is null、is 統合先、is not …）。
func (f *flow) refHolds(v *fvar, cur int, c *syntax.Atom, fc fctx) bool {
	if cur < 0 || cur >= len(v.st.Values) {
		return false
	}
	name := v.st.Values[cur].Name
	match := false
	for _, x := range c.Values {
		match = match || refValue(x, fc) == name
	}
	return match != c.Not
}

// 関連端を変える move。遷移元はアサーションなので、合わない組み合わせがあれば報告する。
func (f *flow) refMove(set envSet, mv *syntax.Move, key string, v *fvar, fc fctx) envSet {
	to := valueIndex(v.st, refValue(mv.To, fc))
	if to == absent {
		return set
	}
	if f.quiet == 0 {
		f.facts.moveVisited[mv] = true
		if f.facts.moveFrom[mv] == nil {
			f.facts.moveFrom[mv] = map[string]bool{}
		}
	}
	// 多重度 1 の関連端は、ふつうは null を取らない。遷移元に null を書いた move は、最初に結ぶ所なので、null からも読む
	firstLink := v.ref.decl.Mult == "1" && contains(mv.From, syntax.Null)
	expanded := envSet{}
	for _, e := range set {
		if _, ok := e.get(key); !ok && firstLink {
			ne := e.with(key, 0)
			if f.origins && !isFreshKey(key) {
				ne.put(originPrefix+key, 0)
			}
			expanded.add(ne)
		}
		for _, ne := range f.ensure(e, key) {
			expanded.add(ne)
		}
	}
	target := strings.Join(mv.Target, ".")
	out := envSet{}
	for _, e := range expanded {
		cur := e.val(key)
		name := v.st.Values[cur].Name
		ok := false
		for _, from := range mv.From {
			if refValue(from, fc) == name {
				ok = true
				if f.quiet == 0 {
					f.facts.moveFrom[mv][from] = true
				}
			}
		}
		if !ok {
			f.badEnv, f.badKey = e, key
			f.bad(mv, fc, "%q may be %q at this point, which is not written as a source value", target, name)
		}
		out.add(e.with(key, to))
	}
	return out
}

// 関係で決める given（given 端末: キー.端末）を読んだ所。関連端の値を、その given にする。
// 関連端がほかの given か、どの given でもないレコードを指す組み合わせは、その given と食い違うので外す。
// 多重度 0..1 の関連端が null の組み合わせは残す（その given は無い。読む所で guardNull が報告する）。
func (f *flow) bindRelation(cur envSet, name string, rel *relGiven, fc fctx) envSet {
	path := []string{rel.base}
	for _, r := range rel.ends {
		path = append(path, r.decl.Name)
	}
	key, v := f.key(path, fc)
	if v == nil || v.ref == nil {
		return cur
	}
	idx := valueIndex(v.st, fc.inst(name))
	if idx == absent {
		return cur
	}
	out := envSet{}
	for _, e := range f.expand(cur, key) {
		if x := e.val(key); x == idx || x == 0 {
			out.add(e)
		}
	}
	return out
}

// 多重度 0..1 の関連端の先のレコードを読む所で、関連端が null の組み合わせを報告して外す。
// 読むのは、関係をたどる名前（統合元.統合先.状態）と、関係で決めた given（given 前のキー: 端末.いまの認証キー の 前のキー.状態）。
// 多重度 1 の関連端が指していないことは、状態のグラフが検査する。
func (f *flow) guardNull(set envSet, at syntax.Item, path []string, fc fctx) envSet {
	path = canonPath(path, fc.sc)
	var refs [][]string
	var walkRel func(name string)
	walkRel = func(name string) {
		rel := fc.sc.rels[name]
		if rel == nil {
			return
		}
		walkRel(rel.base)
		p := []string{rel.base}
		for _, r := range rel.ends {
			p = append(p, r.decl.Name)
			if r.decl.Mult == "0..1" {
				refs = append(refs, append([]string(nil), p...))
			}
		}
	}
	walkRel(path[0])
	for i := 1; i < len(path)-1; i++ {
		w, err := f.m.walkPath(&syntax.Node{}, path[:i+1], fc.sc)
		if err == nil && w.ref != nil && w.ref.decl.Mult == "0..1" {
			refs = append(refs, path[:i+1])
		}
	}
	for _, p := range refs {
		key, v := f.key(p, fc)
		if v == nil || v.ref == nil {
			continue
		}
		out := envSet{}
		for k, e := range f.expand(set, key) {
			if e.val(key) != 0 {
				out[k] = e
				continue
			}
			if at != nil {
				f.badEnv, f.badKey = e, key
				f.bad(at, fc, "%q may point at no record at this point, and %q reads that record. write when %q is null before reading it", strings.Join(p, "."), strings.Join(path, "."), strings.Join(p, "."))
			}
		}
		set = out
	}
	return set
}
