package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 削除したレコードを指したまま残る関連端。削除する操作が、指していたレコードを自分で削除するか、関連端を付け替える。
// 名前の付いていないレコードの関連端は、1つのトリガーの解析では分からないので、状態のグラフで、削除するトリガーが終わった
// 時点の組み合わせを調べる。削除されたレコードの関連端は null に戻るので、指している関連端の持ち主は、存在する。

const danglingMessage = "%q still points at a deleted record when this trigger ends. point it at another record or set it to null with move, or delete the record that has it"

// このトリガーで削除したレコードの印の始まり。名前は state のキーではない。
const deletedKey = "deleted\x00"

// レコードを削除した組み合わせに、印を付ける。状態のグラフは、エッジの先のノードで調べるので、付けない。
func (f *flow) markDeleted(set envSet, name string, fc fctx) envSet {
	if f.graph != nil || len(f.m.refs) == 0 {
		return set
	}
	marker := deletedKey + fc.inst(name)
	if f.deleted == nil {
		f.deleted = map[string]bool{}
	}
	f.deleted[marker] = true
	out := envSet{}
	for _, e := range set {
		out.add(e.with(marker, 1))
	}
	return out
}

// 1つのトリガーの解析で、削除したレコードを指したまま終わる関連端を報告する。トリガーが値を知っている関連端（読んだもの、
// 関係で決めた given の関連端）だけを調べる。状態のグラフが打ち切る形でも見つかる。
func (f *flow) checkDeleted(set envSet, at syntax.Item, fc fctx) {
	for _, marker := range sortedKeys(f.deleted) {
		target := strings.TrimPrefix(marker, deletedKey)
		for _, k := range sortedKeys(set) {
			e := set[k]
			if _, ok := e.get(marker); !ok {
				continue
			}
			for _, key := range e.sortedKeys() {
				v := f.vars[key]
				if v == nil || v.ref == nil || pointsAt(v, e.val(key)) != target {
					continue
				}
				if x, ok := e.get(v.prefix + syntax.ExistState); ok && x == 0 {
					continue
				}
				name := v.ref.from.Name + "." + v.ref.decl.Name
				f.facts.addDangling(at, fmt.Sprintf(danglingMessage, name))
				f.bad(at, fc, danglingMessage, name)
			}
		}
	}
}

func (a *flowFacts) addDangling(at syntax.Item, msg string) {
	if a.dangling == nil {
		a.dangling = map[syntax.Item]map[string]bool{}
	}
	if a.dangling[at] == nil {
		a.dangling[at] = map[string]bool{}
	}
	a.dangling[at][msg] = true
}

// 関連端の値が指すレコードの名前。指していなければ""。
func pointsAt(v *fvar, cur int) string {
	if v.member != "" {
		if cur == 1 {
			return v.member
		}
		return ""
	}
	if cur > 0 && cur < len(v.st.Values) {
		return v.st.Values[cur].Name
	}
	return ""
}

type danglingEx struct {
	state string
	at    trailAt
}

// エッジの先のノード n で、削除したレコードを指している関連端を覚える。呼び出しを待っているノードは、トリガーの途中なので
// 調べない。出るノードですでに指したままのものは、このトリガーが残したのではないので、除く。name は、そのエッジで着いた result か fail の名前。
func (g *graph) checkDangling(from int, n gnode, name string) {
	u := g.cur
	if len(g.m.refs) == 0 || u == nil || g.replaying || len(n.waits) > 0 {
		return
	}
	e := n.env
	// 関連端のキーだけを見る。見つかる食い違いは、キーの順に依らない（文は関連端ごとで、例はこの組み合わせ）
	refs := g.danglingRefs(e.tab)
	for ri := range refs {
		r := &refs[ri]
		x, ok := r.get(e)
		if !ok {
			continue
		}
		key, v, exist := r.key, r.v, r.exist
		target := pointsAt(v, x)
		if target == "" || target == r.fresh {
			continue
		}
		// 指す先の存在をこのスライスが持たなければ、組み合わせから削除されたかは分からない。関連端を付ける操作は
		// 指す先の存在を読むので、削除がこの関連端を残しうるスライスは、存在と、それを変える削除も持つ
		if !g.sl.states[exist] {
			continue
		}
		// 組み合わせに無い state は初期値（存在しない）
		existKey := g.existKeyOf(target)
		if x, ok := r.existValue(e, x, existKey); ok && x == valueIndex(exist, syntax.ExistYes) {
			continue
		}
		if before := g.nodes[from]; len(before.waits) == 0 {
			x, ok := before.env.get(existKey)
			if cur, known := before.env.get(key); known && pointsAt(v, cur) == target && !(ok && x == valueIndex(exist, syntax.ExistYes)) {
				continue
			}
		}
		ref := v.ref.from.Name + "." + v.ref.decl.Name
		msg := fmt.Sprintf(danglingMessage, ref)
		if g.dangling[u.at] == nil {
			g.dangling[u.at] = map[string]danglingEx{}
		}
		if _, ok := g.dangling[u.at][msg]; ok {
			continue
		}
		ex := danglingEx{at: trailAt{node: g.expanding, step: g.stepLabel(), name: name}}
		g.quietRead(func() { ex.state = g.f.describe(e) })
		g.dangling[u.at][msg] = ex
	}
}

// checkDangling が見る関連端のキー1つ。指す先の存在をスライスが持ちうるものだけを持つ。名前を引いた番号は覚える
type danglingRef struct {
	key   string
	v     *fvar
	exist *syntax.State // 指す先の entity の、存在の state
	fresh string        // ノードに持たないレコードの名前
	id    int           // key の番号。名前の表に、まだ無ければ -1
	// 関連端の値ごとの、指す先の存在のキーの番号+1。0は、まだ引いていない
	existIDs []int
}

// g.f.refKeys のうち、checkDangling が見るもの。refKeys と名前の表が伸びた分だけを足す
func (g *graph) danglingRefs(tab *vartab) []danglingRef {
	if g.dangTab != tab {
		g.dangTab, g.dangSeen, g.dang = tab, 0, g.dang[:0]
	}
	for ; g.dangSeen < len(g.f.refKeys); g.dangSeen++ {
		key := g.f.refKeys[g.dangSeen]
		v := g.f.vars[key]
		if v == nil || v.ref == nil || v.ref.target == nil {
			continue
		}
		exist := g.m.existStates[v.ref.target]
		if exist == nil || !g.m.existTracked[exist] {
			continue
		}
		g.dang = append(g.dang, danglingRef{key: key, v: v, exist: exist, fresh: g.freshInst(v.ref.target), id: -1})
	}
	return g.dang
}

// e.get(r.key) と同じ。
func (r *danglingRef) get(e env) (int, bool) {
	if e.tab.trace != nil {
		return e.get(r.key)
	}
	if r.id < 0 {
		i, ok := e.tab.ids[r.key]
		if !ok {
			return 0, false
		}
		r.id = i
	}
	x := rawAt(e, r.id)
	if verifyGraphMemo {
		mustSameGet("checkDangling", e, r.key, x)
	}
	if x == unset {
		return 0, false
	}
	return int(x), true
}

// e.get(key) と同じ。key は、関連端の値が val のときの、指す先の存在のキー。
func (r *danglingRef) existValue(e env, val int, key string) (int, bool) {
	if e.tab.trace != nil {
		return e.get(key)
	}
	for len(r.existIDs) <= val {
		r.existIDs = append(r.existIDs, 0)
	}
	if r.existIDs[val] == 0 {
		i, ok := e.tab.ids[key]
		if !ok {
			return 0, false
		}
		r.existIDs[val] = i + 1
	}
	x := rawAt(e, r.existIDs[val]-1)
	if verifyGraphMemo {
		mustSameGet("checkDangling", e, key, x)
	}
	if x == unset {
		return 0, false
	}
	return int(x), true
}

// 番号で引いた値が、名前で引いた値と同じことを確かめる。
func mustSameGet(what string, e env, key string, got int16) {
	want, ok := e.get(key)
	if ok != (got != unset) || ok && want != int(got) {
		panic(fmt.Sprintf("%s: the value read by index differs from the one read by name: %q, %d, %d", what, key, got, want))
	}
}

// レコードの、存在するかのキー。エッジのたびに文字列をつながないように、覚える。
func (g *graph) existKeyOf(record string) string {
	k, ok := g.existKeys[record]
	if !ok {
		if g.existKeys == nil {
			g.existKeys = map[string]string{}
		}
		k = record + "." + syntax.ExistState
		g.existKeys[record] = k
	}
	return k
}
