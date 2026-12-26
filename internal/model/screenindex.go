package model

// 画面遷移の辺。トップレベルの画面から、トップレベルの画面へ。go push か go replace で離れるもの。
type screenEdge struct {
	from, to *Screen
	push     bool
}

// systemの、トップレベルの画面のあいだの画面遷移の索引。checkBacks と returnable が使う。
// 辺は、画面のトリガーの go push と go replace のうち、その画面を離れるもの。systemの直下のトリガーと go reset は入れない。
// 画面ごとに、下にありうる画面や、進んだ先の画面の集まりを全部持つと、画面が go push の輪でつながっているとき、
// 大きさの和が画面の数の2乗になる。ここでは、問われた画面ごとに、1回だけ辺をたどる。
type screenIndex struct {
	out, in map[*Screen][]screenEdge
	// トリガーを、ある画面ごとに。systemの直下のトリガーは、キーがnil
	byTop map[*Screen][]*trigInfo
	// go back（画面を書かないもの）を持つ画面から、go replace の辺を逆にたどって着く画面。
	// そこから go replace だけで、離れた画面のすぐ上にいるまま、go back に着く
	nearBack map[*Screen]bool
	// go back 画面 を持つ画面。戻る先のトップレベルの画面ごと
	backers map[*Screen][]*Screen
	aboves  map[*Screen]map[*Screen]bool
	reaches map[*Screen]map[*Screen]bool
}

func (m *Model) screenIndex(sys *System) *screenIndex {
	if m.screenIdx == nil {
		m.screenIdx = map[*System]*screenIndex{}
	}
	if idx, ok := m.screenIdx[sys]; ok {
		return idx
	}
	idx := &screenIndex{out: map[*Screen][]screenEdge{}, in: map[*Screen][]screenEdge{}, byTop: map[*Screen][]*trigInfo{}, backers: map[*Screen][]*Screen{},
		aboves: map[*Screen]map[*Screen]bool{}, reaches: map[*Screen]map[*Screen]bool{}}
	var nearHolders []*Screen
	seenBack := map[[2]*Screen]bool{}
	for _, t := range m.triggerInfos(sys) {
		idx.byTop[t.top] = append(idx.byTop[t.top], t)
		if t.top == nil {
			continue
		}
		for _, g := range t.gos {
			if (g.Mode != "push" && g.Mode != "replace") || !m.leavesTop(sys, t.top, g) {
				continue
			}
			to := sys.topOf(sys.Screens[g.Screen])
			if to == nil {
				continue
			}
			e := screenEdge{t.top, to, g.Mode == "push"}
			idx.out[t.top] = append(idx.out[t.top], e)
			idx.in[to] = append(idx.in[to], e)
		}
		for _, g := range t.backs {
			if g.Screen == "" {
				nearHolders = append(nearHolders, t.top)
				continue
			}
			if sys.Screens[g.Screen] == nil {
				continue
			}
			to := sys.topOf(sys.Screens[g.Screen])
			if k := [2]*Screen{to, t.top}; !seenBack[k] {
				seenBack[k] = true
				idx.backers[to] = append(idx.backers[to], t.top)
			}
		}
	}
	idx.nearBack = idx.reverse(nearHolders, false)
	m.screenIdx[sys] = idx
	return idx
}

// startsから、辺を逆にたどって着く画面（startsを含む）。pushがfalseなら、go replace の辺だけをたどる。
func (idx *screenIndex) reverse(starts []*Screen, push bool) map[*Screen]bool {
	seen := map[*Screen]bool{}
	queue := append([]*Screen(nil), starts...)
	for _, s := range starts {
		seen[s] = true
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, e := range idx.in[s] {
			if (push || !e.push) && !seen[e.from] {
				seen[e.from] = true
				queue = append(queue, e.from)
			}
		}
	}
	return seen
}

// 画面toが下にありうる画面の集まり。toの go push の遷移先から、辺をたどって着く画面。
func (idx *screenIndex) above(to *Screen) map[*Screen]bool {
	if s, ok := idx.aboves[to]; ok {
		return s
	}
	seen := map[*Screen]bool{}
	var queue []*Screen
	for _, e := range idx.out[to] {
		if e.push && !seen[e.to] {
			seen[e.to] = true
			queue = append(queue, e.to)
		}
	}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, e := range idx.out[s] {
			if !seen[e.to] {
				seen[e.to] = true
				queue = append(queue, e.to)
			}
		}
	}
	idx.aboves[to] = seen
	return seen
}

// 画面topへ go back 画面 で戻る画面に、辺をたどって着く画面の集まり。
func (idx *screenIndex) reachBackTo(top *Screen) map[*Screen]bool {
	if s, ok := idx.reaches[top]; ok {
		return s
	}
	s := idx.reverse(idx.backers[top], true)
	idx.reaches[top] = s
	return s
}
