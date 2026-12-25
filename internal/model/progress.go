package model

import (
	"fmt"
	"io"
	"sync"
	"time"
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
}

func newProgress(m *Model, sl *slice) *progress {
	labels, _ := m.stateLabels()
	return newProgressFor("building the state transition graph from %q: %d node(s) so far, %.1fs",
		"built the state transition graph from %q: %d node(s), %.1fs", labels[sl.root])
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
	line := fmt.Sprintf(format, p.subject, nodes, now.Sub(p.start).Seconds()) + "\n"
	progressOut.Lock()
	if progressOut.w != nil {
		io.WriteString(progressOut.w, line)
	}
	progressOut.Unlock()
	p.shown = true
}
