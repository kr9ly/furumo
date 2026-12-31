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
	for _, key := range g.f.refKeys {
		v := g.f.vars[key]
		if v == nil || v.ref == nil || v.ref.target == nil {
			continue
		}
		x, ok := e.get(key)
		if !ok {
			continue
		}
		target := pointsAt(v, x)
		exist := g.m.existStates[v.ref.target]
		if target == "" || target == g.freshInst(v.ref.target) || exist == nil || !g.m.existTracked[exist] {
			continue
		}
		// 指す先の存在をこのスライスが持たなければ、組み合わせから削除されたかは分からない。関連端を付ける操作は
		// 指す先の存在を読むので、削除がこの関連端を残しうるスライスは、存在と、それを変える削除も持つ
		if !g.sl.states[exist] {
			continue
		}
		// 組み合わせに無い state は初期値（存在しない）
		existKey := g.existKeyOf(target)
		if x, ok := e.get(existKey); ok && x == valueIndex(exist, syntax.ExistYes) {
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
