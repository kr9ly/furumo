package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値に transient を書いたか。2つ目からは checkTransients がエラーにする。
func isTransient(v *syntax.Value) bool {
	return transientOf(v) != nil
}

func transientOf(v *syntax.Value) *syntax.Transient {
	for _, it := range v.Items {
		if t, ok := it.(*syntax.Transient); ok {
			return t
		}
	}
	return nil
}

// transient を、1つの値に2回書いたらエラーにする。
func (m *Model) checkTransients() {
	for _, st := range m.states {
		for _, v := range st.Values {
			seen := false
			for _, it := range v.Items {
				if t, ok := it.(*syntax.Transient); ok {
					if seen {
						m.errf(t, "transient is written twice in %q", v.Name)
					}
					seen = true
				}
			}
		}
	}
}

// 状態遷移グラフで、transient の値のまま止まるノードを探すための記録。スライスのstateに transient の値が無ければ作らない。
//
// 止まったノード: transient の値を取り、待っている呼び出しが無く、出るエッジのうち、値から出すものに数えるエッジの
// どれも、その値を変えず、待っている呼び出しのあるノードにも着かないもの。値から出すものに数えないのは、利用者の操作
// （アクターのon）、呼び出し元がfurumospecの中に無いentry（外からの知らせや期限。利用者の操作と同じ扱い）、
// 画面を離れる、画面に戻る、画面がアクティブになる（起動する）のエッジ。
//
// グラフを作るあいだは、値を読まずに、数えるエッジの組だけを残す（読むと、覚え書きの記録に入るため）。
// 作り終えてから、reportTransients が、ノードの値を読んで判定する。
type transientTrack struct {
	user  map[string]bool // 値から出すものに数えないトリガーのラベル（bindsOf が足す）
	edges [][2]int32      // 値から出すものに数えるエッジの、出るノードと着くノード
	label map[int32]bool  // ラベルの番号ごとに、数えるエッジか。初めて見たときに決める
}

// スライスのstateに、transient の値があれば、記録を作る。
func newTransientTrack(sl *slice) *transientTrack {
	for _, st := range sl.ordered {
		for _, v := range st.Values {
			if isTransient(v) {
				return &transientTrack{user: map[string]bool{}, label: map[int32]bool{}}
			}
		}
	}
	return nil
}

// トリガーが、値から出すものに数えないものか。アクターのonと、entry（グラフのエッジになるentryは、呼び出し元がfurumospecの中に無いもの）。
func (m *Model) userLike(at syntax.Item) bool {
	switch t := at.(type) {
	case *syntax.On:
		return m.Actors[t.By] != nil
	case *syntax.Entry:
		return true
	}
	return false
}

// エッジを残すかを決めて、残す。link が、重ならないエッジごとに呼ぶ。
func (tt *transientTrack) observe(g *graph, from, to int, label int32) {
	if from == to {
		return
	}
	count, ok := tt.label[label]
	if !ok {
		// 呼び出し元が待つのをやめたあと、呼び出し先が処理を終えるエッジは、もとのラベルが数えないものでも数える
		l, finishing := g.finishText(g.names[label])
		count = finishing != "" || !strings.HasPrefix(l, labelActive) && !strings.HasPrefix(l, labelBack) && !strings.HasPrefix(l, labelLeave) && !tt.user[l]
		tt.label[label] = count
	}
	if count {
		tt.edges = append(tt.edges, [2]int32{int32(from), int32(to)})
	}
}

// ノードの、stateのキーの値。入っていなければ初期値（summarize と同じ求め方）。
func (g *graph) valueAt(n gnode, sk stateKey) int {
	// グラフを作り終えたあとに読む（覚え書きの記録に入れなくてよい）。番号で読み、初期値も番号で求める
	if i, known := n.env.tab.ids[sk.key]; known {
		if raw := rawAt(n.env, i); raw != unset {
			return int(raw)
		}
		if n.env.tab == g.f.tab {
			return int(g.initialAt(n.env.v, i))
		}
		return g.initial(n.env, sk.key)
	}
	return g.f.ensure(n.env, sk.key)[0].val(sk.key)
}

// transient の値のまま止まるノードを、値ごとに1つ警告する。例のノードは、スライスの順、ノードの番号の順で最初のもの。
func (m *Model) reportTransients() {
	labels, _ := m.stateLabels()
	done := map[*syntax.Value]bool{}
	for _, r := range m.results() {
		for _, t := range r.transients {
			if done[t.value] {
				continue
			}
			done[t.value] = true
			m.notef(t.value, "%q can stay %q, which is declared transient: no call is waiting and nothing in progress moves it out. example: %s", labels[t.state], t.value.Name, t.text)
			m.trail(t.trail)
		}
	}
}

// スライスのグラフで、transient の値のまま止まるノード。値ごとに、ノードの番号の順で最初のもの。
func (m *Model) transientResults(g *graph, sl *slice) []transientResult {
	if g.trans == nil || g.partial {
		return nil
	}
	var res []transientResult
	done := map[*syntax.Value]bool{}
	type cand struct {
		sk stateKey
		v  int
	}
	cands := func(n gnode) []cand {
		var out []cand
		for _, sk := range g.stateKeys(n.active) {
			if sk.many {
				continue
			}
			v := g.valueAt(n, sk)
			if v >= 0 && v < len(sk.st.Values) && isTransient(sk.st.Values[v]) && !done[sk.st.Values[v]] {
				out = append(out, cand{sk, v})
			}
		}
		return out
	}
	// 出るエッジのうち、値から出すものに数えるもの
	out := map[int32][]int32{}
	for _, e := range g.trans.edges {
		out[e[0]] = append(out[e[0]], e[1])
	}
	for id, n := range g.nodes {
		if len(n.waits) > 0 {
			continue
		}
		for _, c := range cands(n) {
			moved := false
			for _, to := range out[int32(id)] {
				tn := g.nodes[to]
				if len(tn.waits) > 0 {
					moved = true
					break
				}
				// 遷移先のアクティブな画面に、そのstateのキーが無ければ（画面のstateで、画面が替わった）、値から出たものとする
				found := false
				for _, sk := range g.stateKeys(tn.active) {
					if sk.key == c.sk.key {
						found = true
						moved = moved || g.valueAt(tn, sk) != c.v
					}
				}
				if !found || moved {
					moved = true
					break
				}
			}
			if moved {
				continue
			}
			val := c.sk.st.Values[c.v]
			done[val] = true
			var text string
			g.quietRead(func() { text = g.describe(n) })
			res = append(res, transientResult{val, c.sk.st, text, g.trailTo(id)})
		}
	}
	return res
}
