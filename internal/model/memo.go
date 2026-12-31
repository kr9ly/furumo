package model

import (
	"fmt"
	"sort"
	"strings"
)

// トリガーの経路を読んだ結果の覚え書き。
//
// 同じトリガー、同じgivenの割り当てで、読んだstateの値が同じなら、経路は同じに進み、同じ結果になる。
// 実行は決定的なので、読んだキーと値がそこまで同じなら、次に読むキーも同じになる。
// そこで、初めての実行で、組み合わせから読んだキーを記録し（readTrace）、キーと、そのときの値で枝分かれする木を作る。
// 次のノードでは、木を、そのノードの組み合わせの値でたどり、葉に着けば、覚えた結果を使う。
// 読まなかったstateの値が違うだけのノードでは、実行し直さない。
//
// 結果は、開始の組み合わせとの差分で覚え、使うときに、そのノードの組み合わせに当てる。
// 値が変わったstateの入れ子のstateは、無くなる（moveと同じ）。入れ子のstateは読まずに消すので、差分を当てる側で消す。
// 結果の並びは、実行したときと同じにする。経路が終わるたびに、組み合わせを、文字列にしたもので並べて出すので
// （batch）、差分を当てたあとも、batchの中で同じように並べ直す。

// 実行の中で、組み合わせから読んだキー。envData.getが記録する。
type readTrace struct {
	seen  []bool
	order []int
	names []string // 番号の無い名前（まだどの組み合わせにも入っていないstate）
	named map[string]bool
	pause int // 報告の文を作るあいだは、記録しない
}

func (t *readTrace) note(tab *vartab, key string, i int, ok bool) {
	if t.pause > 0 {
		return
	}
	if !ok {
		if !t.named[key] {
			if t.named == nil {
				t.named = map[string]bool{}
			}
			t.named[key] = true
			t.names = append(t.names, key)
		}
		return
	}
	for len(t.seen) <= i {
		t.seen = append(t.seen, false)
	}
	if !t.seen[i] {
		t.seen[i] = true
		t.order = append(t.order, i)
	}
}

// 報告の文だけに使う読み方のあいだ、記録を止める。
func (g *graph) quietRead(fn func()) {
	if t := g.f.tab; t != nil && t.trace != nil {
		t.trace.pause++
		defer func() { t.trace.pause-- }()
	}
	fn()
}

// 木の節。leafがあれば葉。無ければ、idx（番号の無い名前ならname）の値で枝分かれする。
type memoNode struct {
	idx  int
	name string
	kids []memoKid
	leaf *memoLeaf
}

type memoKid struct {
	v int16
	n *memoNode
}

// 値 v の子。無ければ nil。子の数は小さい（見本と大きい題材で最大10）ので、mapでなく配列を順に探す
func (n *memoNode) child(v int16) *memoNode {
	for _, k := range n.kids {
		if k.v == v {
			return k.n
		}
	}
	return nil
}

type memoLeaf struct {
	// 実行が上限に当たった
	cut bool
	res []memoRes
	// 実行の中で見つけた、結果を受け取ったあとの遷移元の食い違い。添えるトリガーは、ノードの来歴で決まるので、
	// 覚え書きを使うノードでも、まだ見つかっていなければ、求め直す（実行したときと同じ）
	bads []badCall
	// 検証のモードだけで使う。初めての実行の、開始の組み合わせ、読んだキー、記録
	start  env
	read   map[string]bool
	events []string
}

// 結果1つ。開始の組み合わせとの差分。
type memoRes struct {
	idx     []int32
	val     []int16
	cascade []int32 // 値が変わったstate。その入れ子のstateを消す
	wait    int32
	name    string
	got     recv
	pend    []int32
	cancel  []string
	batch   int32
}

func rawAt(e env, i int) int16 {
	if i < len(e.v) {
		return e.v[i]
	}
	return unset
}

func (n *memoNode) value(e env) int16 {
	if n.idx >= 0 {
		return rawAt(e, n.idx)
	}
	if i, ok := e.tab.ids[n.name]; ok {
		return rawAt(e, i)
	}
	return unset
}

func memoLookup(n *memoNode, e env) *memoLeaf {
	for n != nil {
		if n.leaf != nil {
			return n.leaf
		}
		n = n.child(n.value(e))
	}
	return nil
}

// 木に、実行1回の結果を足す。木の上で、すでに枝分かれしているキーは、実行が読んでいなくても、そのまま条件にする
// （条件が増えるだけで、誤った結果にはならない）。残りの読んだキーは、番号の順に並べる。
func memoInsert(root **memoNode, e env, t *readTrace, leaf *memoLeaf) {
	used := map[int]bool{}
	usedName := map[string]bool{}
	if *root == nil {
		*root = buildChain(e, restKeys(e, t, used, usedName), leaf)
		return
	}
	for n := *root; ; {
		if n.leaf != nil {
			return // 同じ条件の葉がある。引けたはずなので、起きない
		}
		if n.idx >= 0 {
			used[n.idx] = true
		} else {
			usedName[n.name] = true
		}
		v := n.value(e)
		child := n.child(v)
		if child == nil {
			n.kids = append(n.kids, memoKid{v, buildChain(e, restKeys(e, t, used, usedName), leaf)})
			return
		}
		n = child
	}
}

type memoKey struct {
	idx  int
	name string
}

func restKeys(e env, t *readTrace, used map[int]bool, usedName map[string]bool) []memoKey {
	var idxs []int
	for _, i := range t.order {
		if !used[i] {
			idxs = append(idxs, i)
		}
	}
	sort.Ints(idxs)
	var out []memoKey
	for _, i := range idxs {
		out = append(out, memoKey{idx: i})
	}
	var names []string
	for _, name := range t.names {
		if usedName[name] {
			continue
		}
		// 実行のあいだに番号が付いた名前は、番号で引く
		if i, ok := e.tab.ids[name]; ok {
			if !used[i] && (i >= len(t.seen) || !t.seen[i]) {
				used[i] = true
				out = append(out, memoKey{idx: i})
			}
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out = append(out, memoKey{idx: -1, name: name})
	}
	return out
}

func buildChain(e env, keys []memoKey, leaf *memoLeaf) *memoNode {
	if len(keys) == 0 {
		return &memoNode{leaf: leaf}
	}
	n := &memoNode{idx: keys[0].idx, name: keys[0].name}
	n.kids = []memoKid{{n.value(e), buildChain(e, keys[1:], leaf)}}
	return n
}

// 覚え書きのキーの前半。種類（tはトリガー、wは結果を受け取ってからの続き、Lはあとで処理を実行する場合、
// iは冪等性の検査）と、トリガーとgivenの割り当て（t、i）か、待っている呼び出しのキーの番号（w、L）、
// ほかに呼び出しが進んでいるか。
type memoPrefix struct {
	kind byte
	u    *unit
	bind string
	n    int32
	busy bool
}

// 番号で引く、stateの親。
type varParent struct {
	parent int // 親のstateの番号。無ければ-1
	pidx   int // 親が、どの値のときに存在するか
	// 親のstateがあるのに、まだ番号が無い。親の値は、どの組み合わせにも入っていないので、初期値として名前で引く
	unresolved bool
}

func (g *graph) parents() []varParent {
	tab := g.f.tab
	if len(g.vparents) == len(tab.names) {
		return g.vparents
	}
	for i := len(g.vparents); i < len(tab.names); i++ {
		vp := varParent{parent: -1}
		if v := g.f.vars[tab.names[i]]; v != nil && v.parent != "" {
			vp.pidx = v.parentIdx
			vp.unresolved = true
			g.vunres = append(g.vunres, i)
		}
		g.vparents = append(g.vparents, vp)
	}
	// 親の番号は、子より後に振られることがある（件の入れ替えで、入れ子のstateの名前だけを先に登録したとき）。
	// 名前が増えるたびに、まだ番号の無い親を引き直す。
	keep := g.vunres[:0]
	for _, i := range g.vunres {
		if p, ok := tab.ids[g.f.vars[tab.names[i]].parent]; ok {
			g.vparents[i].parent, g.vparents[i].unresolved = p, false
		} else {
			keep = append(keep, i)
		}
	}
	g.vunres = keep
	return g.vparents
}

// 番号iのstateが、番号pのstateの値の中に書かれているか。親の表 ps（parents）は、呼び出し元が1回だけ引いて渡す。
func insideIn(ps []varParent, i, p int) bool {
	if i >= len(ps) {
		return false
	}
	for q := ps[i].parent; q >= 0; q = ps[q].parent {
		if q == p {
			return true
		}
	}
	return false
}

// 組み合わせに入っていないstateの値（初期値か、親の値が違うためにabsent）。
func (g *graph) initialAt(v []int16, i int) int16 {
	return g.initialIn(g.parents(), v, i)
}

// initialAt と同じ。親の表 ps を、呼び出し元が1回だけ引いて渡す（組み合わせの全部の番号を読む所で使う）。
func (g *graph) initialIn(ps []varParent, v []int16, i int) int16 {
	if i >= len(ps) {
		return 0
	}
	var pv int16
	switch p := ps[i].parent; {
	case ps[i].unresolved:
		pv = g.initialNamed(v, g.f.vars[g.f.tab.names[i]].parent)
	case p < 0:
		return 0
	default:
		pv = unset
		if p < len(v) {
			pv = v[p]
		}
		if pv == unset {
			pv = g.initialIn(ps, v, p)
		}
	}
	if int(pv) != ps[i].pidx {
		return absent
	}
	return 0
}

// 番号の無いstateの値。どの組み合わせにも入っていないので、初期値（親の値によってはabsent）。
func (g *graph) initialNamed(v []int16, name string) int16 {
	fv := g.f.vars[name]
	if fv == nil || fv.parent == "" {
		return 0
	}
	var pv int16
	if p, ok := g.f.tab.ids[fv.parent]; ok {
		pv = unset
		if p < len(v) {
			pv = v[p]
		}
		if pv == unset {
			pv = g.initialAt(v, p)
		}
	} else {
		pv = g.initialNamed(v, fv.parent)
	}
	if int(pv) != fv.parentIdx {
		return absent
	}
	return 0
}

func (g *graph) toMemo(start env, r gresult) memoRes {
	m := memoRes{wait: r.wait, name: r.name, got: r.got, pend: r.pend, cancel: r.cancel, batch: r.batch}
	n := len(start.v)
	if len(r.env.v) > n {
		n = len(r.env.v)
	}
	for i := 0; i < n; i++ {
		a, b := rawAt(start, i), rawAt(r.env, i)
		if a == b {
			continue
		}
		m.idx = append(m.idx, int32(i))
		m.val = append(m.val, b)
		if b == unset {
			continue
		}
		old := a
		if old == unset {
			old = g.initialAt(start.v, i)
		}
		if old != b {
			m.cascade = append(m.cascade, int32(i))
		}
	}
	return m
}

func (g *graph) fromMemo(start env, m memoRes) gresult {
	return g.fromMemoIn(start, m, false)
}

// scratchなら、組み合わせを作業用の領域（leafVals、leafEnvs）に作る。次にapplyLeafを呼ぶまでしか使えない。
func (g *graph) fromMemoIn(start env, m memoRes, scratch bool) gresult {
	var nv []int16
	need := len(start.v)
	for _, i := range m.idx {
		need = max(need, int(i)+1)
	}
	if scratch {
		if cap(g.leafVals)-len(g.leafVals) < need {
			g.leafVals = make([]int16, 0, max(1<<14, need))
		}
		at := len(g.leafVals)
		g.leafVals = g.leafVals[:at+need]
		nv = g.leafVals[at : at+len(start.v) : at+need]
	} else {
		nv = make([]int16, len(start.v), need)
	}
	copy(nv, start.v)
	if len(m.cascade) > 0 {
		ps := g.parents()
	keys:
		for i := range nv {
			if nv[i] == unset {
				continue
			}
			for _, j := range m.idx {
				if int(j) == i {
					continue keys
				}
			}
			for _, p := range m.cascade {
				if insideIn(ps, i, int(p)) {
					nv[i] = unset
					continue keys
				}
			}
		}
	}
	for k, i := range m.idx {
		for len(nv) <= int(i) {
			nv = append(nv, unset)
		}
		nv[i] = m.val[k]
	}
	for len(nv) > 0 && nv[len(nv)-1] == unset {
		nv = nv[:len(nv)-1]
	}
	var e env
	if scratch {
		if len(g.leafEnvs) == cap(g.leafEnvs) {
			g.leafEnvs = make([]envData, 0, 1024)
		}
		g.leafEnvs = append(g.leafEnvs, envData{tab: start.tab, v: nv})
		e = &g.leafEnvs[len(g.leafEnvs)-1]
	} else {
		e = &envData{tab: start.tab, v: nv}
	}
	return gresult{env: e, wait: m.wait, name: m.name, got: m.got, pend: m.pend, cancel: m.cancel, batch: m.batch}
}

// 葉の結果を、組み合わせに当てる。batchの中は、組み合わせを文字列にしたもので並べる（実行したときと同じ）。
//
// scratchなら、結果の並びと組み合わせを、作業用の領域に作る。結果は、次にapplyLeafを呼ぶまでに使い終える
// （展開の中で、遷移先のノードを登録するときに写す。internは並びを写し、ほかは読むか、写しを作る）。
// 冪等性の検査は、結果を次の実行の開始の組み合わせにするので、使わない。
func (g *graph) applyLeaf(start env, leaf *memoLeaf, scratch bool) []gresult {
	var out []gresult
	if scratch {
		g.leafVals, g.leafEnvs = g.leafVals[:0], g.leafEnvs[:0]
		if cap(g.leafOut) < len(leaf.res) {
			g.leafOut = make([]gresult, len(leaf.res))
		}
		out = g.leafOut[:len(leaf.res)]
	} else {
		out = make([]gresult, len(leaf.res))
	}
	inOrder := true
	for i, m := range leaf.res {
		out[i] = g.fromMemoIn(start, m, scratch)
		if i > 0 && m.batch <= leaf.res[i-1].batch {
			inOrder = false
		}
	}
	// 結果は、batchの順に出る。どのbatchも結果が1つなら、並べ直さなくてよい
	if inOrder {
		return out
	}
	keys := make([]string, len(leaf.res))
	for i := range out {
		keys[i] = out[i].env.encode()
	}
	idx := make([]int, len(out))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		ra, rb := out[idx[a]], out[idx[b]]
		if ra.batch != rb.batch {
			return ra.batch < rb.batch
		}
		return keys[idx[a]] < keys[idx[b]]
	})
	sorted := make([]gresult, len(out))
	for i, j := range idx {
		sorted[i] = out[j]
	}
	return sorted
}

// 経路の結果を、覚え書きで引くか、実行して覚える。prefixは、トリガー、givenの割り当て、ほかに呼び出しが進んでいるか
// のように、組み合わせのほかに結果を決めるもの。runは、組み合わせeから経路を読み、結果をg.sinkに出す。
//
// whole は、ノードの組み合わせの全体を含むキー。結果を受け取ったあとの遷移元の食い違いに添えるトリガー（changer）は、
// 見つからなければ、あとのノードで求め直す。求め直すのは、wholeが初めてのときだけにする。組み合わせの全体で実行を
// 覚えていたときに、実行し直したノードと同じにするため。食い違いが無い経路では、呼ばない。
func (g *graph) memoRun(prefix memoPrefix, e env, run func(), whole func() string) []gresult {
	if g.memo == nil {
		g.memo = map[memoPrefix]*memoNode{}
	}
	root := g.memo[prefix]
	if leaf := memoLookup(root, e); leaf != nil {
		g.cutSeen = g.cutSeen || leaf.cut
		res := g.applyLeaf(e, leaf, prefix.kind != 'i' && !noLeafScratch)
		if len(leaf.bads) > 0 {
			if k := whole(); !g.wholeSeen[k] {
				g.wholeSeen[k] = true
				for _, c := range leaf.bads {
					g.noteBad(c)
				}
			}
		}
		if verifyGraphMemo {
			g.verifyMemo(prefix, e, leaf, res, run)
		}
		return res
	}
	tab := e.tab
	if tab.trace != nil {
		panic("graph: memoRun is nested")
	}
	t := &readTrace{}
	tab.trace = t
	var events []string
	if verifyGraphMemo {
		g.events = &events
	}
	var bads []badCall
	g.badLog = &bads
	// 経路の数の上限（maxPaths）は、1回の実行ごとに数える。グラフ全体で数えると、実行の回数が増えるだけで
	// 打ち切られ、ノードの上限より先に効いていた。覚え書きが当たる回数で、打ち切られるかどうかが変わらないようにする。
	g.w.paths = 0
	cutBefore := g.cutSeen
	g.cutSeen = false
	res := g.collect(run)
	tab.trace = nil
	g.events = nil
	g.badLog = nil
	leaf := &memoLeaf{bads: bads, cut: g.cutSeen}
	g.cutSeen = g.cutSeen || cutBefore
	if len(bads) > 0 {
		if g.wholeSeen == nil {
			g.wholeSeen = map[string]bool{}
		}
		g.wholeSeen[whole()] = true
	}
	for _, r := range res {
		leaf.res = append(leaf.res, g.toMemo(e, r))
	}
	if verifyGraphMemo {
		leaf.start, leaf.events = e, events
		leaf.read = map[string]bool{}
		for _, i := range t.order {
			leaf.read[tab.names[i]] = true
		}
		for _, name := range t.names {
			leaf.read[name] = true
		}
	}
	memoInsert(&root, e, t, leaf)
	g.memo[prefix] = root
	return res
}

// テストが立てる。覚え書きの結果を、作業用の領域を使わずに作る。作業用の領域が上書きされていないかを、比べて検証する。
var noLeafScratch bool

// 検証のモード。覚え書きを使ったときも実行し、差分を当てた結果と、記録が同じかを比べる。
// 実行のあいだは、報告の記録（g.bads など）を書かずに、記録の並びだけを取る。
var verifyGraphMemo bool

// VerifyGraphMemo は、テストが立てる。グラフの覚え書きを使うたびに実行し直して、結果が同じかを検証する。
// 違えば、グラフを作り終えたところでpanicする。
func VerifyGraphMemo(on bool) { verifyGraphMemo = on }

func (g *graph) verifyMemo(prefix memoPrefix, e env, leaf *memoLeaf, got []gresult, run func()) {
	var events []string
	g.events = &events
	g.replaying = true
	paths := g.w.paths
	g.w.paths = 0
	want := g.collect(run)
	g.w.paths = paths
	g.replaying = false
	g.events = nil
	why := ""
	switch {
	case len(want) != len(got):
		why = fmt.Sprintf("%d result(s) by running, %d by the memo", len(want), len(got))
	default:
		for i := range want {
			a, b := want[i], got[i]
			if a.env.encode() != b.env.encode() || a.wait != b.wait || a.name != b.name || a.got != b.got || fmt.Sprint(a.pend) != fmt.Sprint(b.pend) || fmt.Sprint(a.cancel) != fmt.Sprint(b.cancel) {
				why = fmt.Sprintf("result %d differs: running gives %s, the memo gives %s", i, g.f.describe(a.env), g.f.describe(b.env))
				break
			}
		}
	}
	if why == "" && strings.Join(events, "\n") != strings.Join(leaf.events, "\n") {
		why = fmt.Sprintf("the records differ: running gives %q, the first run gave %q", events, leaf.events)
	}
	if why == "" || g.memoFail != "" {
		return
	}
	// 開始の組み合わせで違うキーと、初めての実行がそれを読んだか。
	var diffs []string
	n := len(e.v)
	if len(leaf.start.v) > n {
		n = len(leaf.start.v)
	}
	for i := 0; i < n; i++ {
		if rawAt(e, i) != rawAt(leaf.start, i) {
			name := e.tab.names[i]
			diffs = append(diffs, fmt.Sprintf("%s (%d, first run %d, read: %v)", name, rawAt(e, i), rawAt(leaf.start, i), leaf.read[name]))
		}
	}
	label := ""
	if g.cur != nil {
		label = g.cur.label
	}
	g.memoFail = fmt.Sprintf("graph memo is wrong for trigger %q (%q): %s. keys that differ from the first run: %s", label, fmt.Sprintf("%c %p %s %d %v", prefix.kind, prefix.u, prefix.bind, prefix.n, prefix.busy), why, strings.Join(diffs, "; "))
}
