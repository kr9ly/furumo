package model

import (
	"fmt"
	"slices"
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
	var names []string
	if f.graph != nil {
		// 状態のグラフでは、関連端が指せるのは、グラフが持つ件と、まだ何もしていない別のレコードだけ。初期値は null
		// （レコードは初期値の state で最初から在り、関連端はまだ結んでいない）
		for i := 0; i <= f.graph.count[w.ref.target]; i++ {
			names = append(names, f.graph.inst(w.ref.target, i))
		}
	} else {
		seen := map[string]bool{}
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
	}
	if f.graph == nil {
		// どの given でもないレコードは1番。given は2番から。あとで読む given は、出てきた時点で足す（refIndex）
		st.Values = append(st.Values, &syntax.Value{Name: otherRecord})
	}
	v := &fvar{st: st, prefix: prefix, ref: w.ref}
	if f.subject != nil {
		v.subj = f.refSubject(path, fc)
		v.vtext = []string{""}
		if f.graph == nil {
			v.vtext = append(v.vtext, "ほかの"+w.ref.target.Name)
		}
	}
	for _, n := range names {
		f.addRefValue(v, n, fc)
	}
	f.vars[key] = v
	f.refKeys = append(f.refKeys, key)
	return key, v
}

// 関係をたどる名前（統合元.統合先）の、仕様書の文の主語（「まとめて使わなくする会員」の統合先）。
// 関連端を通らない名前（given の名前と many）は""。
func (f *flow) refSubject(path []string, fc fctx) string {
	if len(path) < 2 || fc.sc.givens[path[0]] == nil {
		return ""
	}
	e := fc.sc.givens[path[0]]
	// 集合に入るかを調べるときは、件を itName で読む。その件が given なら、主語は given の名前で作る
	name := path[0]
	if name == itName {
		name = fc.inst(itName)
	}
	out, through := f.subject(fc.norm(name)), false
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
	for i := range v.bound {
		if set[i] {
			// 関係で決めた given を指す、は「指す先がある」と同じ
			set = map[int]bool{0: set[0]}
			for j := 1; j < len(v.st.Values); j++ {
				set[j] = true
			}
		}
	}
	first := 0
	if v.ref.decl.Mult == "1" {
		first = 1
	}
	all, none := true, true
	for i := first; i < len(v.st.Values); i++ {
		all = all && (set[i] || v.unborn[i])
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
			// 作るレコードを指していないことは、何も言わない
			every = every && v.unborn[i]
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
	to := f.refIndex(v, refValue(mv.To, fc), fc)
	if to == absent {
		return set
	}
	set = f.guardNull(set, mv, mv.Target, fc)
	if fc.sc.givens[mv.To] != nil {
		set = f.guardExist(set, mv, []string{mv.To}, fc)
	}
	for _, from := range mv.From {
		if from != syntax.Others {
			f.refIndex(v, refValue(from, fc), fc)
		}
	}
	if f.quiet == 0 {
		f.facts.moveVisited[mv] = true
		if f.facts.moveFrom[mv] == nil {
			f.facts.moveFrom[mv] = map[string]bool{}
		}
	}
	// 多重度 1 の関連端は、ふつうは null を取らない。遷移元に null を書いた move は、最初に結ぶ所なので、null からも読む
	firstLink := v.ref.decl.Mult == "1" && contains(mv.From, syntax.Null)
	f.startVal = untouched(set, key)
	defer func() { f.startVal = false }()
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
	if st := v.ref.anchor(); st != nil {
		if f.written == nil {
			f.written = map[*syntax.State]bool{}
		}
		f.written[st] = true
	}
	target := strings.Join(mv.Target, ".")
	out := envSet{}
	// 食い違いは、見つけた順に覚える。順番が実行ごとに変わらないように、組み合わせの順に読む
	for _, k := range sortedKeys(expanded) {
		e := expanded[k]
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
		// others は、並べたもののほかの、どのレコードでも。指していないこと（null）は、含まない
		if !ok && name != syntax.Null && contains(mv.From, syntax.Others) {
			ok = true
			if f.quiet == 0 {
				f.facts.moveFrom[mv][syntax.Others] = true
			}
		}
		if !ok {
			f.badEnv, f.badKey = e, key
			if f.waited && f.graph == nil {
				f.bad(mv, fc, "%q may be %q at this point, which is not written as a source value. %s", target, f.refName(v, name, fc), refMoveHint(target, mv.From))
			} else {
				f.bad(mv, fc, "%q may be %q at this point, which is not written as a source value", target, f.refName(v, name, fc))
			}
		}
		out.add(e.with(key, to))
	}
	return out
}

// 外の system を呼んだあとの関連端の move の食い違いに添える、書き方。このあとの食い違いは状態のグラフで確かめないので、
// 起きないなら書く側が条件で除く。関連端は、state と違って、ほかのレコードを遷移元に並べられない。
func refMoveHint(target string, from []string) string {
	var not []string
	for _, x := range from {
		not = append(not, target+" is not "+x)
	}
	return fmt.Sprintf("to change it from any record, add \"others\" to the source values. if it cannot happen, write \"when %s { never \"...\" }\" before this move, or \"when %s is %s\" to split", strings.Join(not, " and "), target, from[0])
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
	idx := f.refIndex(v, fc.inst(name), fc)
	if idx == absent {
		return cur
	}
	out := envSet{}
	for _, e := range f.expand(cur, key) {
		if x := e.val(key); x == idx || x == 0 {
			// 始めに指していないレコードは、そのあとで関連端を変えても、待っても、無いまま。読む所で guardNull が報告する。
			// 状態のグラフは、組み合わせに持ち続けない
			if x == 0 && f.graph == nil {
				e = e.with(noRecordKey+fc.inst(name), 1)
			}
			out.add(e)
		}
	}
	return out
}

// 多重度 0..1 の関連端の先のレコードを読む所で、関連端が null の組み合わせを報告して外す。
// 読むのは、関係をたどる名前（統合元.統合先.状態）と、関係で決めた given（given 前のキー: 端末.いまの認証キー の 前のキー.状態）。
// 多重度 1 の関連端が指していないことは、状態のグラフが検査する。
// 条件が読むレコードの存在を確かめる。and は左から読み、右の読みは、左が成り立つ組み合わせだけを対象にする
// （when 届け先 is not null and 届け先.種類 is 自宅）。or と not の中の条件は、守りにしない。
func (f *flow) guardCond(set envSet, at syntax.Item, cond syntax.Expr, fc fctx) envSet {
	if b, ok := cond.(*syntax.Binary); ok && b.Kind == "and" {
		outer := f.notNullRight
		f.notNullRight = append(notNullNames(b.Right), outer...)
		set = f.guardCond(set, at, b.Left, fc)
		f.notNullRight = outer
		return f.guardCond(f.filter(set, b.Left, fc), at, b.Right, fc)
	}
	for _, a := range atoms(cond) {
		if !identity(a, fc.sc) {
			set = f.guardNull(set, at, a.Path, fc)
		}
	}
	return set
}

// 条件の中の「名前 is not null」の名前。
func notNullNames(cond syntax.Expr) []string {
	var out []string
	for _, a := range atoms(cond) {
		switch {
		case len(a.Path) == 2 && a.Path[1] == syntax.ExistState:
			if len(a.Values) == 1 && (a.Values[0] == syntax.ExistYes) != a.Not {
				out = append(out, a.Path[0])
			}
		case len(a.Values) == 1 && a.Values[0] == syntax.Null && a.Not:
			out = append(out, strings.Join(a.Path, "."))
		}
	}
	return out
}

// 右に書いた「is not null」が守るはずだった読みなら、左に書くことを言う。
func (f *flow) orderHint(name string) string {
	if slices.Contains(f.notNullRight, name) {
		return fmt.Sprintf(". \"and\" is read from left to right: write \"%s is not null\" on the left", name)
	}
	return ""
}

func (f *flow) guardNull(set envSet, at syntax.Item, path []string, fc fctx) envSet {
	path = canonPath(path, fc.sc)
	set = f.guardExist(set, at, path, fc)
	if len(f.m.refs) == 0 {
		return set
	}
	// 多重度 1 の関連端が指していないことは、状態のグラフ（初期値は null）でだけ起きる
	guarded := func(r *refEnd) bool {
		return r.decl.Mult == "0..1" || r.decl.Mult == "1" && f.initial
	}
	var refs [][]string
	var given []string // 関係で決めた given で、始めに指していなければ読めないもの
	var walkRel func(name string)
	walkRel = func(name string) {
		rel := fc.sc.rels[name]
		if rel == nil {
			return
		}
		walkRel(rel.base)
		p := []string{rel.base}
		for i, r := range rel.ends {
			p = append(p, r.decl.Name)
			if !guarded(r) {
				continue
			}
			// 最後の関連端は、bindRelation の印で調べる。途中の関連端と、状態のグラフは、始めの値のままのときだけ調べる
			if i == len(rel.ends)-1 && f.graph == nil {
				given = append(given, name)
			} else if !fc.sc.changed(p) {
				refs = append(refs, append([]string(nil), p...))
			}
		}
	}
	walkRel(path[0])
	for i := 1; i < len(path)-1; i++ {
		w, err := f.m.walkPath(&syntax.Node{}, path[:i+1], fc.sc)
		if err == nil && w.ref != nil && guarded(w.ref) {
			refs = append(refs, path[:i+1])
		}
	}
	if !f.initial && at != nil && !f.waited {
		// 1つのトリガーの中では、多重度 1 の関連端は指している。トリガーの始まりの時点で指していないことがあるかは、
		// 状態のグラフが確かめる（reportStartBads）。ここでは候補として出す
		f.mult1Candidates(at, path, fc)
	}
	for _, name := range given {
		marker := noRecordKey + fc.inst(name)
		out := envSet{}
		for k, e := range set {
			if _, ok := e.get(marker); !ok {
				out[k] = e
				continue
			}
			if at != nil {
				rel := fc.sc.rels[name]
				p := []string{rel.base}
				for _, r := range rel.ends {
					p = append(p, r.decl.Name)
				}
				f.badEnv, f.badKey = e, ""
				f.noRecord(at, fc, rel.ends[len(rel.ends)-1], p, path)
			}
		}
		set = out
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
				f.noRecord(at, fc, v.ref, p, path)
			}
		}
		set = out
	}
	return set
}

// 関係で決めた given が、始めにレコードを指していない組み合わせの印。名前は state のキーではない。
const noRecordKey = "no record\x00"

// 指していない関連端 p の先を、path が読むことの報告。
func (f *flow) noRecord(at syntax.Item, fc fctx, r *refEnd, p, path []string) {
	if r.decl.Mult == "1" {
		f.bad(at, fc, mult1Unlinked, strings.Join(p, "."), strings.Join(path, "."), strings.Join(p, "."))
		return
	}
	f.bad(at, fc, "%q may point at no record at this point, and %q reads that record. write when %q is null before reading it%s", strings.Join(p, "."), strings.Join(path, "."), strings.Join(p, "."), f.orderHint(strings.Join(p, ".")))
}

// 逆方向の関連端についての条件（any 会員.統合元.状態 is 統合済み、any 会員.統合元 is 元）を読む。
// 逆方向は、ノードに持たない。グラフが持つ件ごとに、もとの方向の関連端がその given を指すかを見て、導く。
// 読めない形（グラフでない、given.逆方向.state か given.逆方向 でない）なら nil。
type inverseRead struct {
	r      *refEnd  // もとの方向
	insts  []string // もとの方向を持つ件
	refs   []string // 件ごとの、もとの方向の関連端のキー
	states []string // 件ごとの、読む state のキー（given.逆方向 なら nil）
	vars   []*fvar  // states のキーの変数
	refv   []*fvar  // refs のキーの変数
	// もとの方向が多重度 * なら true。refs は、件ごとの「self を含むか」の変数（memberVar）
	member bool
}

func (f *flow) inverseOf(a *syntax.Atom, fc fctx) *inverseRead {
	if len(f.m.refs) == 0 || len(a.Path) < 2 || len(a.Path) > 3 || fc.sc.givens[a.Path[0]] == nil {
		return nil
	}
	inv := f.m.refs[fc.sc.givens[a.Path[0]]][a.Path[1]]
	if inv == nil || inv.inverseOf == nil || inv.target == nil {
		return nil
	}
	orig := inv.inverseOf
	ir := &inverseRead{r: orig}
	var st *syntax.State
	if len(a.Path) == 3 {
		if st = findState(inv.target.Items, a.Path[2]); st == nil {
			return nil
		}
	}
	// 件は、グラフでは件の全部。グラフでない解析では、その位置で見える given と、どれでもないレコード（"*"）
	self := fc.inst(a.Path[0])
	for _, x := range f.memberList(inv, fc) {
		if f.graph == nil && x == self {
			// グラフでない解析は、自分自身を逆方向の候補にしない（自分を自分の統合元に持つ形）。候補にすると、どちらが
			// 満たすかで組み合わせが分かれ、経路の事前条件のデータが和になって、setup の照合が読めない。グラフは全部の件を読む
			continue
		}
		var key string
		var v *fvar
		if orig.multi() {
			ir.member = true
			key, v = f.memberVar(x, orig, fc.inst(a.Path[0]))
		} else {
			key, v = f.refVar(x+".", []string{x, orig.decl.Name}, walked{entity: inv.target, ref: orig}, fc)
		}
		if v == nil {
			return nil
		}
		ir.insts, ir.refs, ir.refv = append(ir.insts, x), append(ir.refs, key), append(ir.refv, v)
		if st != nil {
			sk, sv := f.register(x+".", st, false)
			ir.states, ir.vars = append(ir.states, sk), append(ir.vars, sv)
		}
	}
	return ir
}

// 逆方向の条件の判定。件のうち、もとの方向の関連端が a.Path[0] の given を指すものを、逆方向の集合として読む。
func (f *flow) inverseHolds(e env, ir *inverseRead, a *syntax.Atom, fc fctx) bool {
	self := fc.inst(a.Path[0])
	anyIn, allIn := false, true
	for i, x := range ir.insts {
		cur := e.val(ir.refs[i])
		if ir.member {
			if cur != 1 {
				continue
			}
		} else if cur < 0 || cur >= len(ir.refv[i].st.Values) || ir.refv[i].st.Values[cur].Name != self {
			continue
		}
		// 右側を書かない none と any は、件があるかだけを見る
		in := len(a.Values) == 0
		if in {
		} else if ir.states != nil {
			if sv := e.val(ir.states[i]); sv >= 0 && sv < len(ir.vars[i].st.Values) {
				in = contains(a.Values, ir.vars[i].st.Values[sv].Name)
			}
		} else {
			for _, v := range a.Values {
				in = in || refValue(v, fc) == x
			}
		}
		if in {
			anyIn = true
		} else {
			allIn = false
		}
	}
	switch a.Quant {
	case "none":
		return !anyIn
	case "any":
		return anyIn
	}
	return allIn
}

// 多重度 1 の関連端が、まだ指していないときに読む経路の報告の文。
const mult1Unlinked = "%q may not point at a record yet at this point, and %q reads that record. %q has multiplicity 1: link it with move before any path reads it"

// 多重度 1 の関連端の先のレコードを読む所を、トリガーの始まりの食い違いの候補にする（状態のグラフが確かめる）。
func (f *flow) mult1Candidates(at syntax.Item, path []string, fc fctx) {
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
			if r.decl.Mult == "1" {
				refs = append(refs, append([]string(nil), p...))
			}
		}
	}
	walkRel(path[0])
	for i := 1; i < len(path)-1; i++ {
		w, err := f.m.walkPath(&syntax.Node{}, path[:i+1], fc.sc)
		if err == nil && w.ref != nil && w.ref.decl.Mult == "1" {
			refs = append(refs, path[:i+1])
		}
	}
	for _, p := range refs {
		f.unlinked = true
		f.badEnv, f.badKey = nil, ""
		f.bad(at, fc, mult1Unlinked, strings.Join(p, "."), strings.Join(path, "."), strings.Join(p, "."))
	}
}

// state を変えないトリガー（照会）は、スライスに入らず、グラフが読まない。そのうち、多重度 1 の関連端の先のレコードを読むもの
// （unit.unlinked）を、スライスの state だけを読むなら、ノードの全部から読む。関連端がまだ指していないノードから読めば、
// 食い違い（mult1Unlinked）として覚え、reportStartBads が報告する。
func (g *graph) checkReaders() {
	for _, u := range g.m.units {
		if !u.unlinked || len(u.writes) > 0 || len(u.reads) == 0 {
			continue
		}
		inside := true
		for st := range u.reads {
			inside = inside && (g.sl.states[st] || !g.m.writtenAnywhere(st))
		}
		for _, x := range g.sl.units {
			inside = inside && x != u
		}
		if !inside {
			continue
		}
		if g.readers == nil {
			g.readers = map[*unit]bool{}
		}
		g.readers[u] = true
		binds := g.bindings(u.givens)
		// ここでは待つ所で区切らず、呼び出しのあとの読みまで続ける。グラフのノードは足さない
		saved := g.w.remote
		g.w.remote = nil
		var texts []string
		for _, b := range binds {
			texts = append(texts, bindingText(b))
		}
		for _, n := range g.nodes {
			if len(n.waits) > 0 {
				continue
			}
			for i, b := range binds {
				g.cur, g.resumed = u, false
				// 読む値が同じノードは、同じ食い違いになる。覚え書きに当たれば、読み直さない
				g.memoRun(memoPrefix{kind: 'r', u: u, bind: texts[i]}, n.env, func() {
					fc := fctx{sc: u.sc, alias: map[string]string{}, same: b}
					set := envSet{}
					set.add(n.env)
					g.w.walk(statements(u.body), 0, pstate{env: set, path: u.label}, fc, nil, func(pstate) {}, func(string, pstate) {})
				}, func() string { return "r" + u.label + "|" + texts[i] + "|" + n.env.encode() })
			}
		}
		g.w.remote = saved
	}
}

// 関連端の値の名前を、報告の文の名前にする。状態のグラフの値は件の名前（<S.会員#1>）なので、その経路でその件に結んだ
// given の名前（同じ件に2つ以上なら、名前の順で最初のもの）に戻す。どの given でもなければ、どの given でもないレコード。
// フロー解析の候補（reportStartBads）と同じ文にするため。
func (f *flow) refName(v *fvar, name string, fc fctx) string {
	if f.graph == nil || name == syntax.Null {
		return name
	}
	for _, g := range sortedKeys(fc.sc.givens) {
		if fc.sc.givens[g] == v.ref.target && fc.inst(g) == name {
			return g
		}
	}
	return otherRecord
}

// どれかのトリガーが変える state か。変えない state は、いつも初期値。
func (m *Model) writtenAnywhere(st *syntax.State) bool {
	for _, u := range m.units {
		if u.writes[st] {
			return true
		}
	}
	return false
}

// 関連端の値の一覧に、given（同じレコードにした代表の名前）を足す。番号を返す。
func (f *flow) addRefValue(v *fvar, name string, fc fctx) int {
	v.st.Values = append(v.st.Values, &syntax.Value{Name: name})
	i := len(v.st.Values) - 1
	if f.subject != nil {
		v.vtext = append(v.vtext, f.subject(name))
	}
	// このトリガーの create が作るレコードの名前は、始まりの時点で指していることが無い
	for g, created := range fc.sc.absent {
		if created && fc.inst(g) == name {
			if v.unborn == nil {
				v.unborn = map[int]bool{}
			}
			v.unborn[i] = true
		}
	}
	for g, rel := range fc.sc.rels {
		if len(rel.ends) == 1 && rel.ends[0] == v.ref && fc.inst(rel.base)+"." == v.prefix && fc.inst(g) == name {
			if v.bound == nil {
				v.bound = map[int]bool{}
			}
			v.bound[i] = true
		}
	}
	return i
}

// 関連端の値の番号。経路の探索は given を読む順に足すので、関連端を初めて読んだあとに読んだ given は、一覧に無い。
// そのときは、その given が指す先と同じ entity なら、一覧に足す。状態のグラフの一覧は、件で決まっているので足さない。
func (f *flow) refIndex(v *fvar, name string, fc fctx) int {
	if i := valueIndex(v.st, name); i != absent || f.graph != nil || name == syntax.Null {
		return i
	}
	for g, e := range fc.sc.givens {
		if e == v.ref.target && fc.inst(g) == name {
			return f.addRefValue(v, name, fc)
		}
	}
	return absent
}

// 多重度 * のもとの方向の関連端（会員.グループ）は、含むかを「持ち主、関連端、相手」ごとの2値の変数で持つ。
// 値は 0 が含まない、1 が含む。グラフでない解析では、どの given でもないレコードを含むかを、相手 "*" の変数で持つ。
const memberMark = "→"

// 含むかの変数のキーと変数。owner は持ち主の件の名前（given の代表の名前か、グラフの件）、member は相手。
func (f *flow) memberVar(owner string, r *refEnd, member string) (string, *fvar) {
	key := owner + "." + r.decl.Name + memberMark + member
	if v := f.vars[key]; v != nil {
		return key, v
	}
	st := &syntax.State{Name: r.decl.Name, Values: []*syntax.Value{{Name: "含まない"}, {Name: "含む"}}}
	v := &fvar{st: st, prefix: owner + ".", ref: r, member: member}
	if f.subject != nil && f.graph == nil {
		v.subj = f.subject(owner) + "の" + r.decl.Name
		other := "ほかの" + r.target.Name
		if member != "*" {
			other = f.subject(member)
		}
		v.vtext = []string{"", other}
	}
	f.vars[key] = v
	f.refKeys = append(f.refKeys, key)
	return key, v
}

// 含むかの変数の値の集まりを、仕様書の文にする（「追加する会員」のグループに「追加先のグループ」が含まれる）。
func memberText(v *fvar, set map[int]bool) string {
	if set[0] == set[1] || len(v.vtext) < 2 {
		return ""
	}
	if set[1] {
		return v.subj + "に" + v.vtext[1] + "が含まれる"
	}
	return v.subj + "に" + v.vtext[1] + "が含まれない"
}

// 持ち主の、多重度 * の関連端の相手の一覧。グラフでは件の全部。ほかでは、その位置で見える同じ種類の given と "*"。
func (f *flow) memberList(r *refEnd, fc fctx) []string {
	var out []string
	if f.graph != nil {
		for i := 0; i <= f.graph.count[r.target]; i++ {
			out = append(out, f.graph.inst(r.target, i))
		}
		return out
	}
	seen := map[string]bool{}
	for _, g := range sortedKeys(fc.sc.givens) {
		if fc.sc.givens[g] == r.target {
			if n := fc.inst(g); !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return append(out, "*")
}

// 名前の最後が、多重度 * のもとの方向の関連端なら、その関連端と持ち主の件の名前。ほかは nil。
func (f *flow) memberTarget(path []string, fc fctx) (*refEnd, string) {
	if len(f.m.refs) == 0 || len(path) != 2 || fc.sc.givens[path[0]] == nil {
		return nil, ""
	}
	r := f.m.refs[fc.sc.givens[path[0]]][path[1]]
	if r == nil || !r.multi() || r.inverseOf != nil || r.target == nil {
		return nil, ""
	}
	return r, fc.inst(path[0])
}

// 含むかの条件の、読む変数のキーの全部。
func (f *flow) memberKeys(a *syntax.Atom, r *refEnd, owner string, fc fctx) []string {
	var keys []string
	if len(a.Values) == 0 {
		for _, m := range f.memberList(r, fc) {
			k, _ := f.memberVar(owner, r, m)
			keys = append(keys, k)
		}
		return keys
	}
	for _, v := range a.Values {
		k, _ := f.memberVar(owner, r, fc.inst(v))
		keys = append(keys, k)
	}
	return keys
}

// 含むかの条件（any 会員.グループ is 先、none 消す.会員 の もとの方向、右側を書かない none と any）。
func (f *flow) memberHolds(e env, a *syntax.Atom, r *refEnd, owner string, fc fctx) bool {
	keys := f.memberKeys(a, r, owner, fc)
	anyIn, allIn := false, true
	for _, k := range keys {
		if e.val(k) == 1 {
			anyIn = true
		} else {
			allIn = false
		}
	}
	switch a.Quant {
	case "none":
		return !anyIn
	case "any":
		return anyIn
	}
	return allIn
}

// add と remove。add の前は含まない、remove の前は含む。そうでない組み合わせは、遷移元の食い違いとして報告する。
func (f *flow) setChange(set envSet, c *syntax.SetChange, fc fctx) envSet {
	r, owner := f.memberTarget(canonPath(c.Target, fc.sc), fc)
	if r == nil {
		return set
	}
	set = f.guardExist(set, c, c.Target, fc)
	set = f.guardExist(set, c, []string{c.Item}, fc)
	key, _ := f.memberVar(owner, r, fc.inst(c.Item))
	if st := r.anchor(); st != nil {
		if f.written == nil {
			f.written = map[*syntax.State]bool{}
		}
		f.written[st] = true
	}
	want, next, format := 0, 1, memberAlready
	if !c.Add {
		want, next, format = 1, 0, memberMissing
	}
	target := strings.Join(c.Target, ".")
	out := envSet{}
	for _, e := range f.expand(set, key) {
		if e.val(key) != want {
			f.badEnv, f.badKey = e, key
			f.bad(c, fc, format, target, c.Item)
		}
		out.add(e.with(key, next))
	}
	return out
}

// add と remove の、遷移元の食い違いの文。
const (
	memberAlready = "%q may already contain %q at this point"
	memberMissing = "%q may not contain %q at this point"
)
