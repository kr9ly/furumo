package model

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 状態のグラフの検査のエラーに添える、初期の状態からの経路。
//
// ノードごとに、最初に着いたエッジ（inEdge）を、初期のノードまで遡る。グラフは幅優先で広げるので、いちばん短い経路の
// 1つになる。同じノードに着く経路はほかにもあるので、例の1つとして出す。
// エッジのラベル（g.names）は、トリガー、待っている呼び出しの結果を受け取る、呼び出し先があとで処理を実行する、
// 画面の切り替え、外からの変化を、決まった書き出しで持つ。ここで読み分けて、文にする。

// エラーを見つけた時点。nodeは、そのとき広げていたノード。stepは、そのとき読んでいた経路のラベル（トリガーか、結果を受け取る
// か、あとで処理を実行する）。nameは、その経路が着いたresultかfailの名前。
type trailAt struct {
	node int
	step string
	name string
	got  recv
}

const (
	labelReceive = "結果を受け取る: "
	labelLate    = "呼び出し先が処理を実行する: "
	labelActive  = "screenがアクティブになる: "
	labelBack    = "screenに戻る: "
	labelLeave   = "screenを離れる"
	labelExt     = "external: "
)

// 初期のノードから、ノードnodeまでの経路を、1行ずつの文にする。
func (g *graph) trailTo(node int) []string {
	return g.trailVia(node, map[int]bool{node: true})
}

// trailToと同じ。seenは、離れた画面を探して経路をつなぎ直したノード。同じノードを2度つながない。
func (g *graph) trailVia(node int, seen map[int]bool) []string {
	var edges []inEdge
	var head []string
	for steps := 0; node != 0 && steps < len(g.nodes); steps++ {
		in := g.in[node]
		if in.from < 0 {
			break
		}
		edges = append(edges, in)
		// スライスの外の画面から戻るエッジ（environment）は、画面の無いノードからも出る。そのノードが初期のノードなら、
		// 経路は、起動の前に画面に戻ることになる。戻った先と同じ値で、その画面を表示していたノードまでの経路に、
		// 画面を離れたことを足して、つなぎ直す。値が残るのは、そこで離れたからである
		if m := g.leftAt(in); m >= 0 && !seen[m] {
			seen[m] = true
			head = append(g.trailVia(m, seen), g.stepText(labelLeave, "", recv{}, nil, nil, false))
			break
		}
		node = in.from
	}
	// エッジの文は、出るノードの件の名前で書いてある。遷移先のノードは、入れ替えて代表にしたことがある。
	// 最後のノードの件の名前に揃える。後ろから、遷移先のノードの入れ替えを重ねていく。
	out := make([]string, len(edges))
	var perms []*perm
	for i, e := range edges {
		if p := g.made[e.to]; p != nil {
			perms = append(perms, p)
		}
		text := g.stepText(g.names[e.label], e.name, e.got, g.waitsBefore(e.gedge), g.nodes[e.to].waits, g.nodes[e.from].active != nil)
		for j := len(perms) - 1; j >= 0; j-- {
			text = perms[j].rep.Replace(text)
		}
		out[len(edges)-1-i] = text
	}
	return append(head, out...)
}

// 戻るエッジ e の、戻った先と同じ画面を表示し、同じ値を持つノード（待っている呼び出しは問わない）。いちばん番号の小さいもの。
// 戻るエッジでないとき、出るノードが画面を表示しているとき、見つからないときは-1。件の名前を入れ替えたノードは、名前が揃わないので探さない。
func (g *graph) leftAt(e inEdge) int {
	if !strings.HasPrefix(g.names[e.label], labelBack) || g.nodes[e.from].active != nil || g.made[e.to] != nil {
		return -1
	}
	to := g.nodes[e.to]
	for id, n := range g.nodes {
		if id != e.to && n.active == to.active && g.made[id] == nil && slices.Equal(n.env.v, to.env.v) {
			return id
		}
	}
	return -1
}

// エッジの出るノードの待っている呼び出しを、遷移先のノードと同じ件の名前で返す。
func (g *graph) waitsBefore(e gedge) []int32 {
	from := g.nodes[e.from].waits
	if p := g.made[e.to]; p != nil {
		return p.list(from)
	}
	return from
}

// エラーを見つけた時点までの経路。広げていたノードまでの経路に、そのとき読んでいた経路を足す。
func (g *graph) trail(at trailAt) []string {
	out := g.trailTo(at.node)
	if at.step != "" {
		out = append(out, g.stepText(at.step, at.name, at.got, nil, nil, false))
	}
	return out
}

// エッジ1本を文にする。gotは、呼び出し先が返した名前。from、toは、エッジの前後のノードの待っている呼び出し。
// 新しく待ちに入った呼び出しを書く。前のノードで待っている呼び出しがあれば、トリガーは、その待ちのあいだに起きた
// （割り込み）と書く。
// fromActive は、エッジの出るノードで、アプリの画面がアクティブか。起動の操作のエッジで、アプリが終了したことを書くのに使う。
func (g *graph) stepText(label, name string, got recv, from, to []int32, fromActive bool) string {
	var text string
	label, finishing := g.finishText(label)
	ends := ""
	if name != "" {
		ends = fmt.Sprintf(" and ends with %q", name)
	}
	switch {
	case strings.HasPrefix(label, labelReceive):
		key := g.ids[strings.TrimPrefix(label, labelReceive)]
		if got.name != "" {
			text = fmt.Sprintf("%q returns %s to %q", g.callTarget(key), got.text(), g.rootLabel(key))
		} else {
			text = fmt.Sprintf("the result of %q arrives at %q", g.callTarget(key), g.rootLabel(key))
		}
		if name != "" {
			text += fmt.Sprintf(", which ends with %q", name)
		}
	case strings.HasPrefix(label, labelLate):
		text = fmt.Sprintf("%q does its processing later, after its response did not arrive", strings.TrimPrefix(label, labelLate))
		if got.name != "" {
			text += ", and ends with " + got.text()
		}
	case strings.HasPrefix(label, labelActive):
		text = fmt.Sprintf("screen %q becomes active", strings.TrimPrefix(label, labelActive))
	case strings.HasPrefix(label, labelBack):
		text = fmt.Sprintf("goes back to screen %q", strings.TrimPrefix(label, labelBack))
	case label == labelLeave:
		text = "the screen is left"
	case strings.HasPrefix(label, labelExt):
		rest := strings.TrimPrefix(label, labelExt)
		if i := strings.LastIndex(rest, "が"); i >= 0 {
			if record, ok := strings.CutSuffix(rest[:i], "."+syntax.ExistState); ok {
				text = fmt.Sprintf("outside the furumospec, %q is created", record)
				break
			}
			text = fmt.Sprintf("outside the furumospec, %q becomes %q", rest[:i], rest[i+len("が"):])
		} else {
			text = "outside the furumospec, " + rest
		}
	default:
		text = fmt.Sprintf("%q runs", label) + ends
		// 起動の操作は、終了している状態から起きる。画面があるか、待ちがあるノードからのエッジは、
		// furumospecに書いた操作によらずにアプリが終了し、そのあとで起動したもの
		if g.launchLabel(label) && (fromActive || len(from) > 0) {
			text = fmt.Sprintf("the app is terminated and %q launches it again", label) + ends
		}
		if len(from) > 0 {
			var pending []string
			for _, k := range from {
				pending = append(pending, fmt.Sprintf("%q", g.callTarget(k)))
			}
			text = "while waiting for " + strings.Join(pending, " and ") + ", " + text
		}
	}
	text += finishing
	var waits []string
	for _, k := range to {
		if !hasKey(from, k) {
			waits = append(waits, fmt.Sprintf("%q", g.callTarget(k)))
		}
	}
	if len(waits) > 0 {
		text += ", then waits for " + strings.Join(waits, " and ")
	}
	return text
}

// 「result "名前"」か「fail "名前"」。
func (r recv) text() string {
	if r.fail {
		return fmt.Sprintf("fail %q", r.name)
	}
	return fmt.Sprintf("result %q", r.name)
}

func hasKey(list []int32, k int32) bool {
	for _, x := range list {
		if x == k {
			return true
		}
	}
	return false
}

// 待っている呼び出しの、呼び出し先（system.entry か system.operation）。
func (g *graph) callTarget(key int32) string {
	if c := g.callAt(key); c != nil {
		return strings.Join(c.Target, ".")
	}
	return g.names[key]
}

// 待っている呼び出しをしたトリガー。
func (g *graph) rootLabel(key int32) string {
	if u := g.rootOf(key); u != nil {
		return u.label
	}
	return g.names[key]
}

// 直前に書き足した報告に、経路を添える。
func (m *Model) trail(steps []string) {
	m.diags[len(m.diags)-1].Trail = steps
}

// 割り込みの食い違いに添える、stateを変えた出来事の名前。トリガーなら、その名前のまま。
func (g *graph) changerText(label string, got recv) string {
	label, finishing := g.finishText(label)
	text := g.changerBase(label, got)
	if finishing != "" {
		text += " (" + strings.TrimPrefix(finishing, ", ") + ")"
	}
	return text
}

func (g *graph) changerBase(label string, got recv) string {
	switch {
	case strings.HasPrefix(label, labelReceive):
		key := g.ids[strings.TrimPrefix(label, labelReceive)]
		if got.name != "" {
			return fmt.Sprintf("%q returning %s to %q", g.callTarget(key), got.text(), g.rootLabel(key))
		}
		return fmt.Sprintf("the result of %q arriving at %q", g.callTarget(key), g.rootLabel(key))
	case strings.HasPrefix(label, labelLate):
		return fmt.Sprintf("%q doing its processing later", strings.TrimPrefix(label, labelLate))
	case strings.HasPrefix(label, labelActive):
		return fmt.Sprintf("screen %q becoming active", strings.TrimPrefix(label, labelActive))
	case strings.HasPrefix(label, labelBack):
		return fmt.Sprintf("going back to screen %q", strings.TrimPrefix(label, labelBack))
	case label == labelLeave:
		return "leaving the screen"
	case strings.HasPrefix(label, labelExt):
		rest := strings.TrimPrefix(label, labelExt)
		if i := strings.LastIndex(rest, "が"); i >= 0 {
			if record, ok := strings.CutSuffix(rest[:i], "."+syntax.ExistState); ok {
				return fmt.Sprintf("a change outside the furumospec (%q being created)", record)
			}
			return fmt.Sprintf("a change outside the furumospec (%q becoming %q)", rest[:i], rest[i+len("が"):])
		}
		return "a change outside the furumospec"
	}
	return label
}

// 経路の文のラベルが、systemの直下の起動の操作か（「system.操作」）。
func (g *graph) launchLabel(label string) bool {
	sysName, name, ok := strings.Cut(label, ".")
	if !ok || strings.Contains(name, ".") {
		return false
	}
	sys := g.m.Systems[sysName]
	if sys == nil {
		return false
	}
	on, ok := sys.Triggers[name].(*syntax.On)
	return ok && g.m.trans.launcher[on]
}
