package model

import "github.com/kr9ly/furumo/internal/syntax"

// レコードの数の上限を超える create。
//
// 状態のグラフが持つレコードの数は、entity ごとに決まっている（1つのトリガーが持つ given の数の最大）。create は、書いた
// 振る舞いとしては、レコードの数で失敗しない。そこで、空きが無いときは、作るレコードをノードに持たないレコード（freshInst）に
// 向けて、残りの文を読む。トリガーの終わりで、そのレコードの値を外す。残るレコードの関連端がそのレコードを指したままの
// 組み合わせは、ノードにしない（指す先の値が無いので、そこからの操作は正しく読めない）。

// 作るレコードの空きが無い組み合わせ full を、返す。待ったあとは、トリガーの始めに決めたレコードが存在すれば、空きが無いとする
// （ほかに空きがあっても、選び直さない）。始めは、ほかのレコードを選ぶ組み合わせがあるので、全部のレコードが存在するときだけ。
func (g *graph) noRoom(full envSet, e *syntax.Entity) envSet {
	if g.resumed {
		return full
	}
	out := envSet{}
	for k, x := range full {
		used := true
		for i := 0; i < g.count[e]; i++ {
			v, ok := x.get(g.inst(e, i) + "." + syntax.ExistState)
			used = used && ok && g.m.existStates[e].Values[v].Name == syntax.ExistYes
		}
		if used {
			out[k] = x
		}
	}
	if len(out) > 0 {
		g.cutRecords(e)
	}
	return out
}

// fc の given を、ノードに持たないレコードに向けた fc。
func (g *graph) overflowed(fc fctx, name string) fctx {
	same := map[string]string{}
	for k, v := range fc.same {
		same[k] = v
	}
	same[fc.norm(name)] = g.freshInst(fc.sc.givens[name])
	fc.same = same
	return fc
}

// 呼び出しの続きの名前に足す文。ノードに持たないレコードに向けた given があれば、続きを分ける。
func (g *graph) overflowName(fc fctx) string {
	name := ""
	for _, n := range sortedKeys(fc.same) {
		for e := range g.m.existStates {
			if fc.same[n] == g.freshInst(e) {
				name += "!" + n + "=" + fc.same[n]
			}
		}
	}
	return name
}

// トリガーが終わる組み合わせから、ノードに持たないレコードの値を外す。そのレコードを指す関連端が残る組み合わせは、
// ノードにしない（false）。そのことを数える。
func (g *graph) dropOverflow(x env) (env, bool) {
	for e := range g.m.existStates {
		x = dropFresh(x, []string{g.freshInst(e) + "."})
	}
	for _, key := range x.sortedKeys() {
		v := g.f.vars[key]
		if v == nil || v.ref == nil || g.m.existStates[v.ref.target] == nil || pointsAt(v, x.val(key)) != g.freshInst(v.ref.target) {
			continue
		}
		if g.untracked == nil {
			g.untracked = map[string]bool{}
		}
		g.untracked[x.encode()] = true
		g.bounded = true
		g.cutRecords(v.ref.target)
		return x, false
	}
	return x, true
}
