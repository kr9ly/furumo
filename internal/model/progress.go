package model

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 状態のグラフを作るのに時間がかかっているスライスの、途中経過。
//
// ノードの数に上限を置かないので、大きいスライスは数秒以上かかる。1つのスライスに progressAfter 以上かかったら、
// スライスの起点、ノードの数、経過時間を、progressEvery ごとに1行ずつ出し、終わったときにも1行出す。
// 出し先は SetProgress で決める（コマンドが標準エラーを渡す）。決めていなければ出さない（テストは出さない）。
// スライスは並列に作るので、1行ずつ、ロックを取って書く。Modelには書かない。

const (
	progressAfter = 2 * time.Second
	progressEvery = 3 * time.Second
)

// progressLargeNodes は、1つのスライスのノードがこの数を超えたら、終わらないかもしれないことを1回だけ知らせる値
// （2027-01-01 に決定）。打ち切りの上限ではなく、探索は続く。根拠は、確かめた題材で、終わるグラフの最大が
// 169万ノードだったことだけ。テストだけが小さくする。
var progressLargeNodes = 2000000

var progressOut struct {
	sync.Mutex
	w io.Writer
}

// SetProgress は、状態のグラフの途中経過の出し先を決める。nilなら出さない。
func SetProgress(w io.Writer) {
	progressOut.Lock()
	progressOut.w = w
	progressOut.Unlock()
}

type progress struct {
	running, finished string // 途中と、終わったときの文。主語（%q）、数（%d）、秒（%.1f）の順
	subject           string
	start             time.Time
	next              time.Time // 次に出す時刻
	shown             bool      // 1行でも出したか
	ticks             int
	active            bool
	large             func() string // progressLargeNodes を超えたときの文を作る。nilなら出さない。出したらnilにする
}

func newProgress(g *graph) *progress {
	labels, _ := g.m.stateLabels()
	p := newProgressFor("building the state transition graph from %q: %d node(s) so far, %.1fs",
		"built the state transition graph from %q: %d node(s), %.1fs", labels[g.sl.root])
	p.large = func() string { return g.largeNotice(p.subject) }
	return p
}

// グラフが大きくなったときの文。その時点で分かっている事実だけを並べる。
func (g *graph) largeNotice(subject string) string {
	text := fmt.Sprintf("the state transition graph from %q has passed %d node(s) and may not finish", subject, progressLargeNodes)
	free := 0
	for _, u := range g.sl.units {
		if e, ok := u.at.(*syntax.Entry); ok && !g.m.called[e] && callsSystem(u.body, u.sc.sys, map[*syntax.Process]bool{}) {
			free++
		}
	}
	switch {
	case free == 1:
		text += ". 1 entry in it calls another system and has no caller in the furumospec, so it is explored while it waits"
	case free > 1:
		text += fmt.Sprintf(". %d entries in it call another system and have no caller in the furumospec, so they are explored while they wait", free)
	}
	byCount := map[int][]string{}
	for e, n := range g.count {
		if n > 1 {
			byCount[n] = append(byCount[n], fmt.Sprintf("%q", e.Name))
		}
	}
	var records []string
	for _, n := range slices.Sorted(maps.Keys(byCount)) {
		slices.Sort(byCount[n])
		records = append(records, fmt.Sprintf("%d records of %s", n, strings.Join(byCount[n], ", ")))
	}
	if len(records) > 0 {
		text += ". it keeps " + strings.Join(records, " and ")
	}
	return text + `. if it is stopped now, no diagnostic is printed. see "furumo guide check"`
}

// 文の並びに、ほかの system の呼び出しがあるか。process の中も見る。
func callsSystem(items []syntax.Item, sys *System, seen map[*syntax.Process]bool) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Call:
			if len(it.Target) == 2 && !it.Inline || callsSystem(it.Body, sys, seen) {
				return true
			}
			if len(it.Target) == 1 && sys != nil {
				if p := sys.Processes[it.Target[0]]; p != nil && !seen[p] {
					seen[p] = true
					if callsSystem(p.Body, sys, seen) {
						return true
					}
				}
			}
		case *syntax.When:
			if callsSystem(it.Body, sys, seen) {
				return true
			}
		case *syntax.Tx:
			if callsSystem(it.Body, sys, seen) {
				return true
			}
		}
	}
	return false
}

func newProgressFor(running, finished, subject string) *progress {
	progressOut.Lock()
	active := progressOut.w != nil
	progressOut.Unlock()
	now := time.Now()
	return &progress{running: running, finished: finished, subject: subject, start: now, next: now.Add(progressAfter), active: active}
}

// ノードを1つ広げるたびに呼ぶ。時刻は、256回に1回だけ読む。
func (p *progress) tick(nodes int) {
	if !p.active {
		return
	}
	if p.large != nil && nodes > progressLargeNodes {
		p.line(p.large())
		p.large = nil
	}
	if p.ticks++; p.ticks&255 != 0 {
		return
	}
	if now := time.Now(); now.After(p.next) {
		p.write(p.running, nodes, now)
		p.next = now.Add(progressEvery)
	}
}

// グラフを作り終えたときに呼ぶ。途中経過を出したスライスだけ、1行出す。
func (p *progress) done(nodes int) {
	if p.active && p.shown {
		p.write(p.finished, nodes, time.Now())
	}
}

func (p *progress) write(format string, nodes int, now time.Time) {
	p.line(fmt.Sprintf(format, p.subject, nodes, now.Sub(p.start).Seconds()))
}

func (p *progress) line(text string) {
	progressOut.Lock()
	if progressOut.w != nil {
		io.WriteString(progressOut.w, text+"\n")
	}
	progressOut.Unlock()
	p.shown = true
}
