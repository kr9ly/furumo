package model

import (
	"github.com/kr9ly/furumo/internal/syntax"
)

// スライス1つのグラフから、後の処理が読むもの。後の処理は、グラフを直接読まない（キャッシュは、この値を保存する）。
// 例の経路は、文にしてから持つ。
type sliceResult struct {
	partial, bounded bool
	callBounded      bool // 同時に進む呼び出しの数の上限で、探索しなかったエッジがある
	limit            int

	reached       map[*syntax.State]int
	terminal      int
	terminalAt    []string
	terminalTrail []string

	broken   map[*syntax.Invariant]brokenResult
	dangling map[syntax.Item]map[string]exampleResult
	idem     map[*syntax.Entry]exampleResult
	nevers   map[*syntax.When]neverResult
	bads     map[syntax.Item]map[string]badResult
	startBad map[syntax.Item]map[string]string
	readers  map[*unit]bool

	// 呼び出しごとに、それを待つグラフで読むトリガーの名前と、キャンセルしたトリガーの名前
	known, stopped map[*syntax.Call]map[string]bool

	missing    map[*syntax.Value]leaveSite
	leftVals   map[*syntax.Value]bool
	hidVals    map[*syntax.Value]bool
	transients []transientResult
	// 値の中のstateの結果。呼ばれた state だけを求める（nestOf）。graph は、求めるためのグラフ
	nest          map[*syntax.State]nestResult
	nestUnchecked bool // 打ち切ったグラフか、値の中のstateを追っていない
	graph         *graph
	load          func() *graph // graph が無い（置き場から読んだ）ときに作る

	cuts map[string]*cut
}

// text は、state の例。
type exampleResult struct {
	text  string
	trail []string
}

type brokenResult struct {
	labels []string // 成り立たないまま終わるトリガー。名前の順
	first  string   // labels[0] の state の例
	trail  []string
}

type neverResult struct {
	label, text string
	trail       []string
}

type badResult struct {
	by    string // 値を変えたトリガー。無ければ ""
	trail []string
}

type transientResult struct {
	value *syntax.Value
	state *syntax.State
	text  string
	trail []string
}

type nestResult struct {
	seen map[int]bool    // グラフのノードで、そのstateが取った値
	left map[string]bool // 外側の値が変わったときに、取っていた値
}

// 全部のスライスの結果を、slices の順に返す。
func (m *Model) results() []*sliceResult {
	m.buildGraphs()
	if m.sliceResults == nil {
		for i, sl := range m.slices() {
			var e cacheEntry
			if m.cached != nil {
				e = m.cached[i]
			}
			r := e.result
			switch {
			case r == nil:
				r = m.resultOf(sl)
			case verifyCache:
				m.checkCached(e, m.resultOf(sl))
			}
			if r.graph == nil {
				r.load = func() *graph { return m.loadGraph(sl) }
			}
			m.sliceResults = append(m.sliceResults, r)
			m.addCuts(r.cuts)
		}
	}
	return m.sliceResults
}

func (m *Model) resultOf(sl *slice) *sliceResult {
	g := m.graphs[sl]
	if g == nil {
		return &sliceResult{}
	}
	sum := m.summarize(sl)
	r := &sliceResult{partial: g.partial, bounded: g.bounded, callBounded: g.callBounded, limit: g.limit,
		reached: sum.reached, terminal: sum.Terminal, terminalAt: sum.TerminalAt, readers: g.readers, startBad: g.startBad, cuts: g.cuts}
	if !g.partial && sum.Terminal > 0 {
		r.terminalTrail = g.trailTo(sum.terminal)
	}
	for inv, at := range g.broken {
		if r.broken == nil {
			r.broken = map[*syntax.Invariant]brokenResult{}
		}
		names := sortedKeys(at)
		r.broken[inv] = brokenResult{names, at[names[0]], g.trail(g.brokenAt[inv][names[0]])}
	}
	for at, msgs := range g.dangling {
		if r.dangling == nil {
			r.dangling = map[syntax.Item]map[string]exampleResult{}
		}
		r.dangling[at] = map[string]exampleResult{}
		for msg, ex := range msgs {
			r.dangling[at][msg] = exampleResult{ex.state, g.trail(ex.at)}
		}
	}
	for entry, text := range g.idem {
		if r.idem == nil {
			r.idem = map[*syntax.Entry]exampleResult{}
		}
		r.idem[entry] = exampleResult{text, g.trail(g.idemAt[entry])}
	}
	for wn, at := range g.nevers {
		if r.nevers == nil {
			r.nevers = map[*syntax.When]neverResult{}
		}
		label := sortedKeys(at)[0]
		r.nevers[wn] = neverResult{label, at[label], g.trail(g.neverAt[wn][label])}
	}
	for site, msgs := range g.bads {
		if r.bads == nil {
			r.bads = map[syntax.Item]map[string]badResult{}
		}
		r.bads[site] = map[string]badResult{}
		for msg, by := range msgs {
			r.bads[site][msg] = badResult{by, g.trail(g.badAt[site][msg])}
		}
	}
	if !g.partial && !g.bounded {
		r.known, r.stopped = map[*syntax.Call]map[string]bool{}, map[*syntax.Call]map[string]bool{}
		for _, c := range g.callOf {
			for _, u := range g.sl.units {
				addName(r.known, c, u.name)
			}
		}
		for c, names := range g.stopped {
			for n := range names {
				addName(r.stopped, c, n)
			}
		}
	}
	m.leaveResult(g, sl, r)
	r.transients = m.transientResults(g, sl)
	r.nestUnchecked = g.partial || g.nest == nil
	r.graph = g
	return r
}
