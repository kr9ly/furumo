package model

import (
	"fmt"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 削除したレコードを指したまま残る関連端。削除する操作が、指していたレコードを自分で削除するか、関連端を付け替える。
// 名前の付いていないレコードの関連端は、1つのトリガーの解析では分からないので、状態のグラフで、削除するトリガーが終わった
// 時点の組み合わせを調べる。削除されたレコードの関連端は null に戻るので、指している関連端の持ち主は、存在する。

type danglingEx struct {
	state string
	at    trailAt
}

// エッジの先のノード n で、削除したレコードを指している関連端を覚える。呼び出しを待っているノードは、トリガーの途中なので
// 調べない。name は、そのエッジで着いた result か fail の名前。
func (g *graph) checkDangling(n gnode, name string) {
	u := g.cur
	if len(g.m.refs) == 0 || u == nil || g.replaying || len(n.waits) > 0 {
		return
	}
	e := n.env
	for _, key := range e.sortedKeys() {
		v := g.f.vars[key]
		if v == nil || v.ref == nil || v.ref.target == nil {
			continue
		}
		target := ""
		if cur := e.val(key); v.member != "" {
			if cur == 1 {
				target = v.member
			}
		} else if cur > 0 && cur < len(v.st.Values) {
			target = v.st.Values[cur].Name
		}
		exist := g.m.existStates[v.ref.target]
		if target == "" || target == g.freshInst(v.ref.target) || exist == nil || !g.m.existTracked[exist] {
			continue
		}
		// 組み合わせに無い state は初期値（存在しない）
		if x, ok := e.get(target + "." + syntax.ExistState); ok && x == valueIndex(exist, syntax.ExistYes) {
			continue
		}
		ref := v.ref.from.Name + "." + v.ref.decl.Name
		msg := fmt.Sprintf("%q still points at a deleted record when this trigger ends. point it at another record or set it to null with move, or delete the record that has it", ref)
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
