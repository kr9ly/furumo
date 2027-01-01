package model

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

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

// dropOverflow が読む索引を作る。グラフは並行に作るので、その前に呼ぶ
func (m *Model) overflowIndex() {
	m.existByName, m.refsToExist = map[string]*syntax.Entity{}, false
	for e := range m.existStates {
		m.existByName[m.owner[e]+"."+e.Name] = e
	}
	for _, ends := range m.refs {
		for _, r := range ends {
			m.refsToExist = m.refsToExist || m.existStates[r.target] != nil
		}
	}
}

// name が、ノードに持たないレコード（freshInst）の値の名前か。名前は「<system.entity#番号>.」で始まる
func (g *graph) isFresh(name string) bool {
	end := strings.Index(name, ">.")
	if end < 0 || name[0] != '<' {
		return false
	}
	record := name[1:end]
	mark := strings.LastIndexByte(record, '#')
	if mark < 0 {
		return false
	}
	e := g.m.existByName[record[:mark]]
	return e != nil && record[mark+1:] == strconv.Itoa(g.count[e]+1)
}

// トリガーが終わる組み合わせから、ノードに持たないレコードの値を外す。そのレコードを指す関連端が残る組み合わせは、
// ノードにしない（false）。そのことを数える。
// 名前を調べた結果は、組み合わせの番号ごとに覚える。verifyGraphMemo では、覚えずに外した結果と比べる
func (g *graph) dropOverflow(x env) (env, bool) {
	if g.freshTab != x.tab {
		g.freshTab, g.freshAt, g.overAt = x.tab, g.freshAt[:0], g.overAt[:0]
	}
	names := x.tab.names
	for i := len(g.freshAt); i < len(names); i++ {
		g.freshAt = append(g.freshAt, g.isFresh(names[i]))
	}
	orig := x
	var nv []int16
	for i, v := range x.v {
		if v != unset && g.freshAt[i] {
			if nv == nil {
				nv = append([]int16(nil), x.v...)
			}
			nv[i] = unset
		}
	}
	if nv != nil {
		x = &envData{tab: x.tab, v: nv}
	}
	if verifyGraphMemo {
		want := orig
		for e := range g.m.existStates {
			want = dropFresh(want, []string{g.freshInst(e) + "."})
		}
		mustSameEnv("dropOverflow", x, want)
	}
	// 指す先が無くなる関連端のうち、名前の順で最初のものの entity を数える
	first := ""
	var target *syntax.Entity
	if !g.m.refsToExist {
		return x, true
	}
	for i, val := range x.v {
		if val == unset {
			continue
		}
		r := g.overRefAt(x, i)
		if verifyGraphMemo {
			g.mustSameOverRef(x, i, r)
		}
		if r.v == nil || pointsAt(r.v, int(val)) != r.fresh {
			continue
		}
		if key := names[i]; target == nil || key < first {
			first, target = key, r.v.ref.target
		}
	}
	if target == nil {
		return x, true
	}
	if g.untracked == nil {
		g.untracked = map[string]bool{}
	}
	g.untracked[x.encode()] = true
	g.bounded = true
	g.cutRecords(target)
	return x, false
}

// 名前の番号1つについて、指す先が無くなることがあるかを覚えたもの。
type overRef struct {
	known bool
	v     *fvar  // 存在の state を持つ entity を指す関連端の変数。ほかは nil
	fresh string // v の指す先の、ノードに持たないレコードの名前
}

// 組み合わせの番号 i の overRef。名前の変数が、まだ登録されていないときは、覚えない
func (g *graph) overRefAt(x env, i int) overRef {
	if i < len(g.overAt) && g.overAt[i].known {
		return g.overAt[i]
	}
	v := g.varAt(x, i)
	if v == nil {
		return overRef{}
	}
	r := g.overRefOf(v)
	for len(g.overAt) <= i {
		g.overAt = append(g.overAt, overRef{})
	}
	g.overAt[i] = r
	return r
}

func (g *graph) overRefOf(v *fvar) overRef {
	if v.ref == nil || g.m.existStates[v.ref.target] == nil {
		return overRef{known: true}
	}
	return overRef{known: true, v: v, fresh: g.freshInst(v.ref.target)}
}

// 覚えた値が、名前で引いて作り直した値と同じことを確かめる。
func (g *graph) mustSameOverRef(x env, i int, got overRef) {
	var want overRef
	if v := g.f.vars[x.tab.names[i]]; v != nil {
		want = g.overRefOf(v)
	}
	if got.v != want.v || got.fresh != want.fresh {
		panic(fmt.Sprintf("dropOverflow: the remembered reference differs from the one built again: %q", x.tab.names[i]))
	}
}
