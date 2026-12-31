package model

import (
	"math/big"
	"slices"
	"sort"

	"github.com/kr9ly/furumo/internal/syntax"
)

// スライス。状態遷移グラフを作る単位。
//
// グラフは、furumospecの全部で1つ作らない。調べるstateごとに、そのstateの遷移に影響するstateだけを集めて作る。
// 集め方は、次の繰り返し。stateを変えるトリガーを集める。そのトリガーが読むstateと変えるstateを集める。
// stateを読むだけのトリガーの方向へは、たどらない。全部のトリガーが読むstateがあっても、スライスはつながらない。

// トリガー1つが、読むstateと変えるstate。フロー解析が集める。
type unit struct {
	at     syntax.Item
	label  string
	name   string                 // トリガーの名前。systemとscreenを付けないもの
	reads  map[*syntax.State]bool // 条件か遷移に現れるstate。変えるstateも含む
	writes map[*syntax.State]bool
	many   map[*syntax.State]bool
	count  map[*syntax.State]int // 同じstateを、何件ぶん使うか
	calls  map[*syntax.Entry]bool
	// グラフを作るときに、トリガーをもう一度読むためのもの。
	body   []syntax.Item
	while  syntax.Expr
	sc     scope
	givens map[string]*syntax.Entity
	top    *Screen // トリガーがあるscreenを含む、トップレベルのscreen。screenの外ならnil
	// フロー解析を途中でやめたかどうか。やめていれば、読むstateと変えるstateが足りないことがある。
	partial bool
	// 多重度 1 の関連端の先のレコードを読む。始まりの時点で指していないことがあるかを、状態のグラフが確かめる（checkReaders）
	unlinked bool
	refs     map[*refEnd]bool // 読むか変える関連端
}

func newUnit(at syntax.Item, label string) *unit {
	return &unit{
		at: at, label: label,
		reads:  map[*syntax.State]bool{},
		writes: map[*syntax.State]bool{},
		many:   map[*syntax.State]bool{},
		count:  map[*syntax.State]int{},
		calls:  map[*syntax.Entry]bool{},
	}
}

// フロー解析1回ぶんの結果を、トリガーの情報に追加する。
func (u *unit) absorb(f *flow) {
	count := map[*syntax.State]int{}
	for _, v := range f.vars {
		if v.ref != nil {
			if u.refs == nil {
				u.refs = map[*refEnd]bool{}
			}
			u.refs[v.ref] = true
			// 関連端は、宣言した entity の state と同じスライスに入れる（sliceState）
			if st := v.ref.anchor(); st != nil {
				u.reads[st] = true
			}
			continue
		}
		u.reads[v.st] = true
		if v.many {
			u.many[v.st] = true
		}
		count[v.st]++
	}
	for st, n := range count {
		if n > u.count[st] {
			u.count[st] = n
		}
	}
	for st := range f.reads {
		u.reads[st] = true
	}
	for st := range f.written {
		u.writes[st] = true
	}
	for e := range f.called {
		u.calls[e] = true
	}
	u.partial = u.partial || f.aborted
	u.unlinked = u.unlinked || f.unlinked
}

// スライス1つ。
type Slice struct {
	States   []string // 含まれるstate。「entity.state」か「screen.state」
	Triggers []string // stateを変えるトリガー
	Size     string   // stateの組み合わせの数の上限
	Partial  bool     // フロー解析を省略したトリガーを含む
}

// スライス1つの中身。
type slice struct {
	states  map[*syntax.State]bool
	ordered []*syntax.State // furumospecに書いた順
	root    *syntax.State   // スライスの起点にしたstate。報告の場所に使う
	units   []*unit         // furumospecに書いた順
	// go push で画面を離れるだけで、スライスのstateを変えないトリガー。unitsに含む。
	// 読むstateへは、スライスを広げない。グラフでは、スライスの外のstateを、どの値でもよいものとして読む。
	leavers map[*unit]bool
	// 規則で外したentry（dropUnobserved）。このスライスのグラフでは、これらが変えるstateの変化を読まない
	dropped []*unit
}

// スライスを作る。ほかのスライスに含まれるスライスは、作らない。
//
// stateを頂点にして、「stateを変えるトリガーが読むstate」へのエッジを張る。互いに到達できるstateを
// 1つにまとめ、ほかのまとまりから到達されないまとまりを起点にする。起点から到達できるstateが、スライス1つになる。
// furumospecの大きさに対して、ほぼ線形の時間で終わる。
func (m *Model) slices() []*slice {
	if m.sliceCache != nil {
		return m.sliceCache
	}
	m.mustNotPrepare(preparedFlows, "slices")
	m.readSubsets()
	// スライスの依存の頂点は、state と、関連端の代わりの state。代わりは後ろに置く（起点には、書いた state が先に選ばれる）
	states := slices.Clone(m.states)
	for _, r := range m.directRefs() {
		states = append(states, r.slot)
	}
	idx := make(map[*syntax.State]int, len(states))
	for i, st := range states {
		idx[st] = i
	}
	byEntry := map[*syntax.Entry]*unit{}
	order := make(map[*unit]int, len(m.units))
	for i, u := range m.units {
		order[u] = i
		if e, ok := u.at.(*syntax.Entry); ok {
			byEntry[e] = u
		}
	}
	// furumospecの中のトリガーが呼び出すentry。
	callers := map[*syntax.Entry]bool{}
	for _, u := range m.units {
		for e := range u.calls {
			callers[e] = true
		}
	}
	// トリガーと、そのトリガーが呼び出すentry。最初の要素は、トリガー自身。
	members := make(map[*unit][]*unit, len(m.units))
	for _, u := range m.units {
		seen := map[*unit]bool{}
		var add func(x *unit)
		add = func(x *unit) {
			if seen[x] {
				return
			}
			seen[x] = true
			members[u] = append(members[u], x)
			for e := range x.calls {
				if cu := byEntry[e]; cu != nil {
					add(cu)
				}
			}
		}
		add(u)
	}
	writers := make([][]*unit, len(states))
	for _, u := range m.units {
		for st := range u.writes {
			if i, ok := idx[st]; ok {
				writers[i] = append(writers[i], u)
			}
		}
	}
	// cancelの文で、ほかのトリガーの待っている呼び出しを止めるトリガー。止めると when cancel が state を変えるので、
	// 止められるトリガーが変えるstateを変えるものとして、そのスライスに入れる。
	for _, u := range m.units {
		stmts := cancelStmts(u.body)
		if len(stmts) == 0 {
			continue
		}
		for _, x := range m.units {
			_, entry := x.at.(*syntax.Entry)
			if x == u || entry || x.sc.sys != u.sc.sys {
				continue
			}
			hit := false
			for _, c := range stmts {
				hit = hit || m.stops(c, x.sc.screen, x.name, entry)
			}
			if !hit {
				continue
			}
			for st := range x.writes {
				if i, ok := idx[st]; ok {
					writers[i] = append(writers[i], u)
				}
			}
		}
	}
	// go exit でアプリを閉じるトリガーと、起動の操作（グラフは、終了と起動を1つのエッジで読む）。閉じると exit reset の
	// entityのstateが初期値に戻るので、同じsystemの exit reset のentityのstateのスライスに入れる。
	// 閉じるトリガーは、そのstateを変えるもの（writers）として入れる。読むstateがふつう無いので、スライスは広がらない。
	// 起動の操作は、ログインしているかなど、多くのstateを読むので、go push で離れるトリガーと同じく、読むstateへは
	// スライスを広げない（closersAt。グラフでは、スライスの外のstateを、どの値でもよいものとして読む）。
	// 広げると、ネットショップの見本で、ログインのスライスと注文の手続きのスライスが1つになり、命令数が3.5倍になった。
	// go exit の無いsystemだけ（下）。
	closersAt := map[*syntax.State][]*unit{}
	for _, u := range m.units {
		on, ok := u.at.(*syntax.On)
		launch := ok && u.sc.screen == nil && m.trans.launcher[on]
		// go exit のあるsystemでは、起動の操作をスライスに足さない。終了してから起動する経路は、閉じるトリガー（同じスライスに入る）と
		// 起動の操作の2つのエッジで、同じ状態に着く。足すと、ネットショップの見本でエッジが1割、命令数が1割増えた
		if launch && m.hasExit(u.sc.sys) {
			launch = false
			if !exits(u.body) {
				continue
			}
		}
		if !exits(u.body) && !launch {
			continue
		}
		add := func(i int) {
			if launch {
				closersAt[states[i]] = append(closersAt[states[i]], u)
			} else {
				writers[i] = append(writers[i], u)
			}
		}
		for _, en := range sortedKeys(u.sc.sys.Entities) {
			ent := u.sc.sys.Entities[en]
			if ent.Exit != syntax.ExitReset {
				continue
			}
			var walk func(items []syntax.Item)
			walk = func(items []syntax.Item) {
				for _, it := range items {
					if st, ok := it.(*syntax.State); ok {
						if i, ok := idx[st]; ok {
							add(i)
						}
						for _, v := range st.Values {
							walk(v.Items)
						}
					}
				}
			}
			walk(ent.Items)
		}
		// 閉じると、待っている呼び出しはキャンセルされる。待つトリガーが exit keep のentityのstateを途中の値にしていれば、
		// そのあとで起動しても、その値のまま残る。それを調べるため、同じsystemの、ほかのsystemを呼んで待ちうるトリガーが
		// 変える exit keep のstateのスライスにも入れる。閉じるトリガーは読むstateがふつう無いので、スライスは広がらない
		for _, x := range m.units {
			if x.sc.sys != u.sc.sys || !waitsRemote(x.body) {
				continue
			}
			for st := range x.writes {
				if e := m.stateInfos()[st].entity; e != nil && e.Exit == syntax.ExitKeep {
					if i, ok := idx[st]; ok {
						add(i)
					}
				}
			}
		}
	}
	// go push でトップレベルの画面を離れるトリガー。離れると、待っている呼び出しが止まり、leave to が state を変えるので、
	// その画面のstateを持つスライスに入れる。leave to の書き落としを、グラフで調べるため。
	// ただし、そのトリガーが読むstateへは、スライスを広げない。広げると、タブを持つ画面では、どのタブの一覧から
	// 詳細へ進む操作も、ホームの全部のstateを読むので、全部のタブと、ログインまでが1つのスライスになる。
	// 読むstateは、グラフで、どの値でもよいものとして読む（離れられる側に倒す）。
	leaversAt := map[*syntax.State][]*unit{}
	topStates := map[*Screen][]*syntax.State{}
	for _, u := range m.units {
		if u.top == nil || !m.pushesOut(u) {
			continue
		}
		if topStates[u.top] == nil {
			topStates[u.top] = m.topStates(u.sc.sys)[u.top]
			if topStates[u.top] == nil {
				topStates[u.top] = []*syntax.State{}
			}
		}
		for _, st := range topStates[u.top] {
			if i, ok := idx[st]; ok && len(writers[i]) > 0 {
				leaversAt[st] = append(leaversAt[st], u)
			}
		}
	}
	for st, us := range closersAt {
		if i := idx[st]; len(writers[i]) > 0 {
			leaversAt[st] = append(leaversAt[st], us...)
		}
	}
	// 呼び出し元のあるentryのうち、stateを変えるトリガーから呼ばれるもの。そのトリガーのスライスに、entryと、entryが読むstateが入る。
	// そういうentryが読むstateは、entryが変えるstateのスライスへは、たどらない。そこでは、外のstateを、どの値でもよいものとして読む。
	// たどると、確定のentryがカートの中身を変えるので、カートの画面のスライスに、確定が読む注文、届け先、商品が全部入る。
	covered := map[*unit]bool{}
	for _, u := range m.units {
		if e, ok := u.at.(*syntax.Entry); (ok && callers[e]) || len(u.writes) == 0 {
			continue
		}
		for _, x := range members[u][1:] {
			covered[x] = true
		}
	}
	adj := make([][]int, len(states))
	stamp := make([]int, len(states))
	for i := range states {
		for _, w := range writers[i] {
			if covered[w] {
				continue
			}
			for _, u := range members[w] {
				for st := range u.reads {
					if j, ok := idx[st]; ok && stamp[j] != i+1 {
						stamp[j] = i + 1
						adj[i] = append(adj[i], j)
					}
				}
			}
		}
	}
	comp := components(adj)
	hasIn := map[int]bool{}
	for i, list := range adj {
		for _, j := range list {
			if comp[i] != comp[j] {
				hasIn[comp[j]] = true
			}
		}
	}
	done := map[int]bool{}
	// 到達したかどうかは、起点ごとの番号で持つ。起点ごとに配列を作り直すと、起点の数とstateの数の積の手間になる。
	reach := make([]int, len(states))
	// 起点の state から到達できる state のスライスを作る。mark は、呼ぶたびに違う番号
	mark := 0
	build := func(seeds []int) *slice {
		mark++
		var stack, visited []int
		for _, i := range seeds {
			if reach[i] != mark {
				reach[i] = mark
				stack = append(stack, i)
				visited = append(visited, i)
			}
		}
		for len(stack) > 0 {
			x := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, j := range adj[x] {
				if reach[j] != mark {
					reach[j] = mark
					stack = append(stack, j)
					visited = append(visited, j)
				}
			}
		}
		sort.Ints(visited)
		sl := &slice{states: map[*syntax.State]bool{}, root: states[seeds[0]]}
		used := map[*unit]bool{}
		for _, j := range visited {
			sl.states[states[j]] = true
			// 関連端の代わりの state は値を持たないので、ノードに持つ state の一覧には入れない
			if j < len(m.states) {
				sl.ordered = append(sl.ordered, states[j])
			}
			for _, w := range writers[j] {
				for _, u := range members[w] {
					if !used[u] {
						used[u] = true
						sl.units = append(sl.units, u)
					}
				}
			}
		}
		for _, j := range visited {
			for _, u := range leaversAt[states[j]] {
				if !used[u] {
					used[u] = true
					sl.units = append(sl.units, u)
					if sl.leavers == nil {
						sl.leavers = map[*unit]bool{}
					}
					sl.leavers[u] = true
				}
			}
		}
		return sl
	}
	sortUnits := func(sl *slice) {
		sort.Slice(sl.units, func(a, b int) bool { return order[sl.units[a]] < order[sl.units[b]] })
	}
	for i := range states {
		if hasIn[comp[i]] || done[comp[i]] {
			continue
		}
		done[comp[i]] = true
		sl := build([]int{i})
		// 関連端だけが起点で、変えるトリガーが無ければ、調べるものが無い
		if i >= len(m.states) && len(sl.units) == 0 {
			continue
		}
		sortUnits(sl)
		m.sliceCache = append(m.sliceCache, sl)
	}
	for _, u := range m.uncheckedTriggers(m.sliceCache) {
		var seeds []int
		for _, x := range members[u] {
			for st := range x.reads {
				if j, ok := idx[st]; ok {
					seeds = append(seeds, j)
				}
			}
		}
		if len(seeds) == 0 {
			continue
		}
		slices.Sort(seeds)
		seeds = slices.Compact(seeds)
		// 読む state を全部持つスライスに足す。どのトリガーも変えない state は、足りなくても、スライスに足せる。
		// 全部持つスライスが無ければ、読む state を起点にしたスライスを作る
		var into *slice
		for _, sl := range m.sliceCache {
			if !slices.ContainsFunc(seeds, func(j int) bool { return len(writers[j]) > 0 && !sl.states[states[j]] }) {
				into = sl
				break
			}
		}
		if into == nil {
			into = build(seeds)
			m.sliceCache = append(m.sliceCache, into)
		}
		for _, j := range seeds {
			if st := states[j]; !into.states[st] {
				into.states[st] = true
				if j < len(m.states) {
					into.ordered = append(into.ordered, st)
				}
			}
		}
		slices.SortFunc(into.ordered, func(a, b *syntax.State) int { return idx[a] - idx[b] })
		if !slices.Contains(into.units, u) {
			into.units = append(into.units, u)
			sortUnits(into)
		}
	}
	m.dropUnobserved(m.sliceCache, callers)
	if m.sliceCache == nil {
		m.sliceCache = []*slice{} // スライスが1つも無いことも、作ったものとして覚える
	}
	return m.sliceCache
}

// 画面のスライスから、呼び出し元の無いentry（配送や決済から呼ばれるもの）のうち、スライスの中で誰も見ていない
// stateだけを変えるものを外す。
//
// 見ているstateは、画面のトリガーが読むstateと、そのトリガーが呼ぶentryが読むstate。ただし、呼ばれるentryが、そのentityを作る側
// （トップレベルのstateを、初期値から動かす。注文を確定する、など）なら、そのentityのstateは、見ているものに数えない。
// 作る側が見るのは、まだ作られていないこと（初期値）だけで、作られたあとの変化（支払われた、発送した、など）は、
// 作る側の画面の値に関わらない。呼び出し元の無いentryは、作られたあとの値からしか起きない。
//
// 外すと、注文の確認の画面のスライスは、確定とライフサイクルのentryの組み合わせが無くなり、作り切れる。
// 失うのは、確定の途中（確定が中で呼び出しを待っているあいだ）に、ライフサイクルのentryが割り込む組み合わせ。
// 外したentryは、ほかのスライス（注文詳細など）に残っていなければならない。どこにも残らないentryは、外さない。
// 画面のトリガーを持たないスライス（サーバーだけを書いた題材）では、外さない。そこでは、entryどうしを調べる。
func (m *Model) dropUnobserved(sls []*slice, callers map[*syntax.Entry]bool) {
	infos := m.stateInfos()
	drops := make([]map[*unit]bool, len(sls))
	kept := map[*unit]bool{}
	for i, sl := range sls {
		screen := false
		for _, u := range sl.units {
			if _, ok := u.at.(*syntax.Entry); !ok && u.top != nil {
				screen = true
			}
		}
		// このスライスの画面のトリガーが呼ぶentry。ほかの画面から呼ばれて、このスライスでは、いつでも起きるものとして
		// 読むentry（注文を取り消す、など）は、見る側に数えない。
		calledHere := map[*syntax.Entry]bool{}
		for _, u := range sl.units {
			if _, isEntry := u.at.(*syntax.Entry); !isEntry {
				for e := range u.calls {
					calledHere[e] = true
				}
			}
		}
		observed := map[*syntax.State]bool{}
		for _, u := range sl.units {
			e, isEntry := u.at.(*syntax.Entry)
			switch {
			case !isEntry:
				for st := range u.reads {
					observed[st] = true
				}
			case calledHere[e]:
				creates := m.createdEntities(u)
				for st := range u.reads {
					if !creates[infos[st].entity] {
						observed[st] = true
					}
				}
			}
		}
		for _, u := range sl.units {
			e, ok := u.at.(*syntax.Entry)
			if !ok || callers[e] {
				continue
			}
			drop := screen && len(u.writes) > 0
			for st := range u.writes {
				if sl.states[st] && observed[st] {
					drop = false
				}
			}
			if drop {
				if drops[i] == nil {
					drops[i] = map[*unit]bool{}
				}
				drops[i][u] = true
			} else {
				kept[u] = true
			}
		}
	}
	for i, sl := range sls {
		if len(drops[i]) == 0 {
			continue
		}
		var units []*unit
		for _, u := range sl.units {
			if drops[i][u] && kept[u] {
				sl.dropped = append(sl.dropped, u)
				continue
			}
			units = append(units, u)
		}
		sl.units = units
	}
}

// entryが作るentity。トップレベルのstate（値の中のstateでないもの）を、初期値から動かすmoveがあるもの。
func (m *Model) createdEntities(u *unit) map[*syntax.Entity]bool {
	infos := m.stateInfos()
	byName := map[string][]*syntax.State{}
	for st := range u.writes {
		if _, nested := m.nest[st]; !nested && len(st.Values) > 0 {
			byName[st.Name] = append(byName[st.Name], st)
		}
	}
	out := map[*syntax.Entity]bool{}
	seen := map[*syntax.Process]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if len(it.Target) == 0 {
					continue
				}
				for _, st := range byName[it.Target[len(it.Target)-1]] {
					if contains(it.From, st.Values[0].Name) && infos[st].entity != nil {
						out[infos[st].entity] = true
					}
				}
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				// 自分のsystemのprocessの中も読む（注文を確定する entry は、注文を始める process の中で注文を動かす）
				if len(it.Target) == 1 && u.sc.sys != nil {
					if p := u.sc.sys.Processes[it.Target[0]]; p != nil && !seen[p] {
						seen[p] = true
						walk(p.Body)
					}
				}
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(u.body)
	return out
}

// 有向グラフの頂点を、互いに到達できるまとまりに分ける。戻り値は、頂点ごとのまとまりの番号。
func components(adj [][]int) []int {
	n := len(adj)
	index := make([]int, n)
	low := make([]int, n)
	comp := make([]int, n)
	on := make([]bool, n)
	for i := range comp {
		comp[i] = -1
	}
	var stack []int
	next, count := 1, 0
	// 再帰を使わない。furumospecが大きいと、依存の連鎖が長くなる。
	type frame struct{ v, edge int }
	for root := 0; root < n; root++ {
		if index[root] != 0 {
			continue
		}
		work := []frame{{root, 0}}
		index[root], low[root] = next, next
		next++
		stack = append(stack, root)
		on[root] = true
		for len(work) > 0 {
			fr := &work[len(work)-1]
			if fr.edge < len(adj[fr.v]) {
				w := adj[fr.v][fr.edge]
				fr.edge++
				if index[w] == 0 {
					index[w], low[w] = next, next
					next++
					stack = append(stack, w)
					on[w] = true
					work = append(work, frame{w, 0})
				} else if on[w] && index[w] < low[fr.v] {
					low[fr.v] = index[w]
				}
				continue
			}
			v := fr.v
			work = work[:len(work)-1]
			if len(work) > 0 {
				if p := work[len(work)-1].v; low[v] < low[p] {
					low[p] = low[v]
				}
			}
			if low[v] == index[v] {
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					on[w] = false
					comp[w] = count
					if w == v {
						break
					}
				}
				count++
			}
		}
	}
	return comp
}

// スライスの一覧を返す。
func (m *Model) Slices() []Slice {
	labels, screens := m.stateLabels()
	var out []Slice
	for _, sl := range m.slices() {
		s := Slice{}
		for _, st := range sl.ordered {
			if st.Name != syntax.ExistState {
				s.States = append(s.States, labels[st])
			}
		}
		sort.Strings(s.States)
		used := map[*unit]bool{}
		for _, u := range sl.units {
			used[u] = true
			s.Triggers = append(s.Triggers, u.label)
			s.Partial = s.Partial || u.partial
		}
		sort.Strings(s.Triggers)
		s.Size = m.sliceSize(sl.states, used, screens).String()
		out = append(out, s)
	}
	return out
}

// スライスのstateの組み合わせの数の上限を返す。
// entityのstateは積。screenのstateは、アクティブなscreenが1つなので、トップレベルのscreenごとの積の和。
func (m *Model) sliceSize(states map[*syntax.State]bool, used map[*unit]bool, screens map[*syntax.State]string) *big.Int {
	roots := map[*syntax.State]bool{}
	for st := range states {
		for {
			sl, ok := m.nest[st]
			if !ok {
				break
			}
			st = sl.State
		}
		roots[st] = true
	}
	entity := big.NewInt(1)
	perScreen := map[string]*big.Int{}
	for st := range roots {
		size := stateSize(st)
		count, many := 1, false
		for u := range used {
			if u.count[st] > count {
				count = u.count[st]
			}
			many = many || u.many[st]
		}
		if many {
			size = new(big.Int).Lsh(big.NewInt(1), uint(len(st.Values)))
		}
		size = new(big.Int).Exp(size, big.NewInt(int64(count)), nil)
		if top, ok := screens[st]; ok {
			if perScreen[top] == nil {
				perScreen[top] = big.NewInt(1)
			}
			perScreen[top].Mul(perScreen[top], size)
			continue
		}
		entity.Mul(entity, size)
	}
	if len(perScreen) == 0 {
		return entity
	}
	sum := big.NewInt(0)
	for _, n := range perScreen {
		sum.Add(sum, n)
	}
	return entity.Mul(entity, sum)
}

// stateが取りうるものの数を返す。値の中のstateも数える。値の中のscreenは数えない。
func stateSize(st *syntax.State) *big.Int {
	n := big.NewInt(0)
	for _, v := range st.Values {
		inner := big.NewInt(1)
		for _, it := range v.Items {
			if s, ok := it.(*syntax.State); ok {
				inner.Mul(inner, stateSize(s))
			}
		}
		n.Add(n, inner)
	}
	return n
}

// stateごとの表示の名前と、screenのstateが属するトップレベルのscreenを返す。
func (m *Model) stateLabels() (map[*syntax.State]string, map[*syntax.State]string) {
	if m.labels != nil {
		return m.labels, m.labelTops
	}
	m.mustNotPrepare(preparedDecls, "stateLabels")
	labels := map[*syntax.State]string{}
	screens := map[*syntax.State]string{}
	m.labels, m.labelTops = labels, screens
	var walk func(prefix string, items []syntax.Item)
	walk = func(prefix string, items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				labels[it] = prefix + it.Name
				for _, v := range it.Values {
					walk(prefix, v.Items)
				}
			case *syntax.Many:
				walk(prefix+it.Name+".", it.Items)
			}
		}
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entities) {
			walk(sname+"."+ename+".", sys.Entities[ename].Items)
		}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			top := scr
			for top.Parent != "" && sys.Screens[top.Parent] != nil {
				top = sys.Screens[top.Parent]
			}
			for _, st := range scr.States {
				labels[st] = sname + "." + name + "." + st.Name
				screens[st] = sname + "." + top.Def.Name
			}
		}
	}
	for _, r := range m.directRefs() {
		labels[r.slot] = m.owner[r.from] + "." + r.from.Name + "." + r.decl.Name
	}
	return labels, screens
}

// 文の並びの中のcancelの文。
func cancelStmts(items []syntax.Item) []*syntax.Cancel {
	var out []*syntax.Cancel
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Cancel:
				out = append(out, it)
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(items)
	return out
}

// どのスライスにも入らないトリガーのうち、呼び出しの結果を受け取ったあとの never か、呼び出しと invariant を
// 持つもの、状態を変える entry を呼ぶ idempotent の entry。そのまま置くと、どのグラフも本体を読まないので、書いた never と invariant と idempotent が検査されない。そういう
// トリガーは move を書かないので、never が調べられる対象になるのは呼び出しの結果を受け取ったあとだけで、
// invariant を成り立たなくできるのは呼んだ先だけである。
func (m *Model) uncheckedTriggers(sls []*slice) []*unit {
	in := map[*unit]bool{}
	for _, sl := range sls {
		for _, u := range sl.units {
			in[u] = true
		}
	}
	byEntry := map[*syntax.Entry]*unit{}
	for _, u := range m.units {
		if e, ok := u.at.(*syntax.Entry); ok {
			byEntry[e] = u
		}
	}
	var out []*unit
	for _, u := range m.units {
		if !in[u] && len(u.writes) == 0 && (m.neverAfterCall(u, byEntry) || len(u.calls) > 0 && m.hasInvariant(u) || idempotentEntry(u) && m.callsWritingEntry(u)) {
			out = append(out, u)
		}
	}
	return out
}

func idempotentEntry(u *unit) bool {
	e, ok := u.at.(*syntax.Entry)
	return ok && e.Idempotent
}

// トリガーが、状態を変える entry（query でない entry）を呼ぶか。呼ぶ process の中の呼び出しも含む。
func (m *Model) callsWritingEntry(u *unit) bool {
	for e := range u.calls {
		if m.entryWrites(e) {
			return true
		}
	}
	return false
}

// トリガーの本体か、トリガーのある screen と親の screen に、invariant があるか。
func (m *Model) hasInvariant(u *unit) bool {
	for _, it := range statements(u.body) {
		if _, ok := it.(*syntax.Invariant); ok {
			return true
		}
	}
	for _, scr := range u.sc.sys.chain(u.sc.screen) {
		if len(scr.Invariants) > 0 {
			return true
		}
	}
	return false
}

// トリガーの本体と、その中で呼ぶ process、policy、entry に、呼び出しのあとの never があるか。
func (m *Model) neverAfterCall(u *unit, byEntry map[*syntax.Entry]*unit) bool {
	type visit struct {
		at    any
		after bool
	}
	seen := map[visit]bool{}
	var walk func(items []syntax.Item, sc scope, after bool) bool
	enter := func(at any, items []syntax.Item, sc scope, after bool) bool {
		if seen[visit{at, after}] {
			return false
		}
		seen[visit{at, after}] = true
		return walk(items, sc, after)
	}
	walk = func(items []syntax.Item, sc scope, after bool) bool {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.When:
				if after && it.Cond != nil && isNeverBlock(it.Body) || walk(it.Body, sc, after) {
					return true
				}
			case *syntax.Tx:
				if walk(it.Body, sc, after) {
					return true
				}
			case *syntax.PolicyUse:
				if p := m.policy(it.Name, sc); p != nil && enter(p, p.Items, sc, after) {
					return true
				}
			case *syntax.Call:
				remote := len(it.Target) == 2
				if len(it.Target) == 1 && sc.sys != nil {
					if p := sc.sys.Processes[it.Target[0]]; p != nil && enter(p, p.Body, sc, after) {
						return true
					}
				}
				// 呼び先の entry の本体
				for e := range u.calls {
					if remote && e.Name == it.Target[1] && byEntry[e] != nil && byEntry[e].sc.sys.Name == it.Target[0] &&
						enter(e, byEntry[e].body, byEntry[e].sc, after) {
						return true
					}
				}
				if walk(it.Body, sc, after || remote) {
					return true
				}
				after = after || remote
			}
		}
		return false
	}
	return walk(u.body, u.sc, false)
}

// 文の並びに、ほかのsystemの呼び出し（応答を待ちうるもの）があるか。
func waitsRemote(items []syntax.Item) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Call:
			if len(it.Target) == 2 || waitsRemote(it.Body) {
				return true
			}
		case *syntax.When:
			if waitsRemote(it.Body) {
				return true
			}
		case *syntax.Tx:
			if waitsRemote(it.Body) {
				return true
			}
		}
	}
	return false
}

// 文の並びに、go exit があるか。
func exits(items []syntax.Item) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Go:
			if it.To == "exit" {
				return true
			}
		case *syntax.When:
			if exits(it.Body) {
				return true
			}
		case *syntax.Call:
			if exits(it.Body) {
				return true
			}
		case *syntax.Tx:
			if exits(it.Body) {
				return true
			}
		}
	}
	return false
}

// トリガーが、go push でトップレベルの画面を離れることがあるか。
func (m *Model) pushesOut(u *unit) bool {
	found := false
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Go:
				found = found || (it.Mode == "push" && m.leavesTop(u.sc.sys, u.top, it))
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(u.body)
	return found
}

// usecaseの探索（シナリオテスト仕様書、E2Eテストの手順）で使う、画面のstateのキー。
// 探索の組み合わせは、画面のstateを、名前だけのキーで持つ。別の画面に同じ名前のstateがあると（ログインの画面と、
// 探すのタブの「表示」）、1つのキーに重なり、遷移した先のstateが、前の画面の値で読まれる。
// scenarioに着いたあとの続きで、遷移した先の画面のdoを読むようになって、遷移した先の読み込みの成功の経路が消えた（2026-12-24）。
// 名前が重なるstateだけを、systemと画面の名前で区別する。重ならないものは、検査のメッセージに出る名前を変えないために、名前のまま。
func (m *Model) screenStateKeys() map[*syntax.State]string {
	if m.screenKeys != nil {
		return m.screenKeys
	}
	m.mustNotPrepare(preparedDecls, "screenStateKeys")
	labels, _ := m.stateLabels()
	count := map[string]int{}
	for _, sys := range m.Systems {
		for _, scr := range sys.Screens {
			for _, st := range scr.States {
				count[st.Name]++
			}
		}
	}
	m.screenKeys = map[*syntax.State]string{}
	for _, sys := range m.Systems {
		for _, scr := range sys.Screens {
			for _, st := range scr.States {
				if count[st.Name] > 1 {
					m.screenKeys[st] = labels[st]
				}
			}
		}
	}
	return m.screenKeys
}
