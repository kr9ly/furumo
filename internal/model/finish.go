package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 呼び出し元（アプリのトリガー）が待つのをやめても、呼び出し先のentryの処理は続く。
//
// 画面が表示されなくなって、待っている呼び出しをキャンセルするとき、その呼び出しが、呼び出し先のentryの中の
// 呼び出し（entryの処理の途中）なら、キャンセルした時点で、entryの残りを最後まで読んだノードへ、1つのエッジを張る。
// 残りの中の呼び出しは待たずに読む（あとで実行する処理と同じ読み方）。entryが呼び出し元へ結果を返すところで止め、
// 返した結果は捨てる。結果が分かれれば、分かれた結果ごとにエッジを張る。
// 呼び出しがまだ届いていない（呼び出し元の呼び出しそのものを待っている）ときは、いままでどおり、あとで実行する処理にする。

// エッジのラベルの、もとのラベルと、処理を終えた呼び出しの区切り。
const finishSep = "\x00finish\x00"

// 呼び出しの文が、状態を変えるentryの中（entryを持つsystemのprocessの中を含む）にあるか。グラフごとに1回作る。
func (g *graph) innerCall(c *syntax.Call) bool {
	if c == nil {
		return false
	}
	if g.innerCalls == nil {
		g.innerCalls = map[*syntax.Call]bool{}
		var writes bool
		var walk func(items []syntax.Item)
		walk = func(items []syntax.Item) {
			for _, it := range items {
				switch it := it.(type) {
				case *syntax.Call:
					g.innerCalls[it] = writes
					walk(it.Body)
				case *syntax.When:
					walk(it.Body)
				case *syntax.Tx:
					walk(it.Body)
				}
			}
		}
		for _, sys := range g.m.Systems {
			if len(sys.Entries) == 0 {
				continue
			}
			for _, e := range sys.Entries {
				u := g.byEntry[e]
				writes = u != nil && len(u.writes) > 0
				walk(e.Body)
			}
			writes = true
			for _, p := range sys.Processes {
				walk(p.Body)
			}
		}
	}
	return g.innerCalls[c]
}

// キャンセルする待ちのうち、entryの処理の途中のものについて、残りを読んだ組み合わせと、ラベルに足す文を返す。
// 無ければ nil。
type finished struct {
	env   env
	label string
	pend  []int32
}

// base は、待つのをやめたエッジの、もとのラベル。
func (g *graph) finishInner(e env, keys []int32, busy int, base string) []finished {
	out := []finished{{env: e}}
	for _, key := range keys {
		var next []finished
		for _, f := range out {
			res := g.finishOne(key, f.env, busy, base, f.label)
			for _, r := range res {
				lab := f.label + finishSep + g.names[key]
				if r.got.name != "" {
					lab += finishSep + r.got.text()
				}
				// r.env は作業用の領域にあるので、次の finishOne で上書きされる。写してから持つ
				kept := &envData{tab: r.env.tab, v: slices.Clone(r.env.v)}
				next = append(next, finished{env: kept, label: lab, pend: append(append([]int32{}, f.pend...), r.pend...)})
			}
		}
		out = next
	}
	return out
}

func (g *graph) finishOne(key int32, e env, busy int, base, prior string) []gresult {
	if g.finishes == nil {
		g.finishes = map[int32]func(env){}
	}
	fkey := g.id(g.names[key] + "~finish")
	if g.finishes[fkey] == nil {
		g.roots[fkey] = g.rootOf(key)
		g.finishes[fkey] = func(e env) {
			saved, savedR := g.detaching, g.w.remote
			g.detaching, g.w.remote = true, nil
			g.runKey(key, e, g.conts)
			g.detaching, g.w.remote = saved, savedR
		}
	}
	cur, resumed, b := g.cur, g.resumed, g.busy
	on, sb, sp, sk := g.finOn, g.finBase, g.finPrior, g.finKey
	g.cur, g.resumed, g.busy = g.rootOf(key), true, busy
	g.finOn, g.finBase, g.finPrior, g.finKey = true, base, prior, key
	// settle は、覚え書きの結果を1つずつ読んでいるあいだに呼ばれる。その結果は作業用の領域（applyLeaf の scratch）にあり、
	// 次に覚え書きに当たると上書きされる。ここで読み直すあいだは、もう1組の領域を使う
	g.swapScratch()
	res := g.memoKey('F', fkey, e, g.finishes)
	g.swapScratch()
	g.cur, g.resumed, g.busy = cur, resumed, b
	g.finOn, g.finBase, g.finPrior, g.finKey = on, sb, sp, sk
	return res
}

// エラーの経路の最後の行にする、いま読んでいる経路のラベル。
func (g *graph) stepLabel() string {
	if g.finOn {
		return g.finBase + g.finPrior + finishSep + g.names[g.finKey]
	}
	return g.step
}

// 経路の文。もとのラベルの文のあとに、処理を終えた呼び出しを足す。
func (g *graph) finishText(label string) (string, string) {
	i := strings.Index(label, finishSep)
	if i < 0 {
		return label, ""
	}
	base := label[:i]
	parts := strings.Split(label[i+len(finishSep):], finishSep)
	var texts []string
	for j := 0; j < len(parts); j++ {
		key := g.ids[parts[j]]
		t := ", so " + quoteName(g.rootLabel(key)) + " stops waiting, and " + quoteName(g.callTargetRoot(key)) + " finishes its processing anyway"
		if j+1 < len(parts) && (strings.HasPrefix(parts[j+1], "result ") || strings.HasPrefix(parts[j+1], "fail ")) {
			t += " and ends with " + parts[j+1]
			j++
		}
		texts = append(texts, t)
	}
	return base, strings.Join(texts, "")
}

func quoteName(s string) string { return "\"" + s + "\"" }

// entryの中の呼び出しのキーから、そのentryの呼び出し（呼び出し元が待っていたもの）の相手を返す。
func (g *graph) callTargetRoot(key int32) string {
	n := withoutMembers(g.names[key])
	if i := strings.Index(n, "["); i > 0 {
		outer := n[:i]
		if j := strings.LastIndex(outer, ":"); j >= 0 {
			return outer[j+1:]
		}
	}
	return g.callTarget(key)
}

// 覚え書きの作業用の領域を、もう1組と入れ替える。
func (g *graph) swapScratch() {
	g.leafOut, g.altOut = g.altOut, g.leafOut
	g.leafVals, g.altVals = g.altVals, g.leafVals
	g.leafEnvs, g.altEnvs = g.altEnvs, g.leafEnvs
}
