package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 状態遷移グラフで、値の中のstateが、親の値が出たときにどの値だったかを求めるための記録（2026-12-28）。
// 出る遷移の警告は、中の値を、親の値がその中の値のときに出れば、出られるものとする。フロー解析はトリガーごとに読むので、
// トリガーが中のstateを読まないと、中の値が分からない。グラフのノードは、トリガーをまたいだ組み合わせを持つ。
//
// グラフを作るあいだは、値を読まずに、エッジの組だけを残す（読むと、覚え書きの記録に入るため。transientTrack と同じ）。
// 画面を離れる、画面に戻る、画面がアクティブになるエッジは、残さない（leave to は、出る遷移に数えない）。
type nestTrack struct {
	edges [][2]int32
	label map[int32]bool // ラベルの番号ごとに、残すエッジか
}

// スライスに、値の中のstate（manyでないもの）と、その親のstateが両方あれば、記録を作る。
func newNestTrack(sl *slice, m *Model) *nestTrack {
	for _, st := range sl.ordered {
		if p, ok := m.nest[st]; ok && p.State != nil && sl.states[p.State] {
			return &nestTrack{label: map[int32]bool{}}
		}
	}
	return nil
}

func (nt *nestTrack) observe(g *graph, from, to int, label int32) {
	if from == to {
		return
	}
	keep, ok := nt.label[label]
	if !ok {
		l := g.names[label]
		keep = !strings.HasPrefix(l, labelActive) && !strings.HasPrefix(l, labelBack) && !strings.HasPrefix(l, labelLeave)
		nt.label[label] = keep
	}
	if keep {
		nt.edges = append(nt.edges, [2]int32{int32(from), int32(to)})
	}
}

// stの値のうち、グラフのどれかのエッジで、親の値がその値を中に持つ値から別の値へ変わったときに、stがその値だったもの。
// 2つ目の戻り値は、stを持つ全部のスライスのグラフを、打ち切らずに作ったか。falseなら、1つ目は使えない。
// 求めるのは、フロー解析で中の値が分からなかったstateだけ（呼ばれたstateごとに1回）。
func (m *Model) nestedLeft(st *syntax.State) (map[string]bool, bool) {
	if m.nestDone == nil {
		m.nestLeft = map[*syntax.State]map[string]bool{}
		m.nestDone = map[*syntax.State]bool{}
	}
	if done, ok := m.nestDone[st]; ok {
		return m.nestLeft[st], done
	}
	left := map[string]bool{}
	seen := map[int]bool{} // グラフのノードで、stが取った値。取らない値（初期値のまま入らない、など）は、グラフでは決めない
	done := false
	sls := m.slices()
	for i, r := range m.results() {
		if !sls[i].states[st] {
			continue
		}
		if r.nestUnchecked {
			done = false
			break
		}
		done = true
		n := r.nestOf(st)
		for v := range n.seen {
			seen[v] = true
		}
		for v := range n.left {
			left[v] = true
		}
	}
	for i, v := range st.Values {
		if !seen[i] {
			left[v.Name] = true
		}
	}
	m.nestLeft[st], m.nestDone[st] = left, done
	return left, done
}

// 値の中のstateが取った値と、外側の値が変わったときに取っていた値を、スライスのグラフから集める。
func (r *sliceResult) nestOf(st *syntax.State) nestResult {
	if n, ok := r.nest[st]; ok {
		return n
	}
	g := r.graph
	if g == nil {
		g = r.load()
	}
	left, seen := map[string]bool{}, map[int]bool{}
	keys := map[*Screen][][2]stateKey{} // アクティブな画面ごとの、stのキーと親のキー
	pairsAt := func(active *Screen) [][2]stateKey {
		pairs, ok := keys[active]
		if !ok {
			for _, sk := range g.stateKeys(active) {
				if sk.st != st || sk.many {
					continue
				}
				if v := g.f.vars[sk.key]; v != nil && v.parent != "" && g.f.vars[v.parent] != nil {
					pairs = append(pairs, [2]stateKey{sk, {st: g.f.vars[v.parent].st, key: v.parent}})
				}
			}
			keys[active] = pairs
		}
		return pairs
	}
	for _, n := range g.nodes {
		for _, pk := range pairsAt(n.active) {
			if g.valueAt(n, pk[1]) == g.f.vars[pk[0].key].parentIdx {
				seen[g.valueAt(n, pk[0])] = true
			}
		}
	}
	for _, e := range g.nest.edges {
		nf, nt := g.nodes[e[0]], g.nodes[e[1]]
		if nf.active != nt.active {
			continue
		}
		for _, pk := range pairsAt(nf.active) {
			v := g.f.vars[pk[0].key]
			pf := g.valueAt(nf, pk[1])
			if pf != v.parentIdx || g.valueAt(nt, pk[1]) == pf {
				continue
			}
			if i := g.valueAt(nf, pk[0]); i >= 0 && i < len(st.Values) {
				left[st.Values[i].Name] = true
			}
		}
	}
	if r.nest == nil {
		r.nest = map[*syntax.State]nestResult{}
	}
	r.nest[st] = nestResult{seen, left}
	return r.nest[st]
}
