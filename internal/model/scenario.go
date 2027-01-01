package model

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// usecaseとscenarioの検査。
//
// usecaseは、1つのトリガーの経路に、名前を付ける。ここでは、トリガーの経路を1本ずつ探索し、
// 分岐のたびに、usecaseのcaseと照合する。経路は、フロー解析と同じ値の組み合わせを持って進むので、
// 前の文のあとでは通れない分岐先には入らない。

// usecaseの中の、いま読んでいる位置。
type ucPos struct {
	items  []syntax.Item
	idx    int
	parent *ucPos
}

// caseに一致しなかった経路の位置。どのscenarioにも入らない。
var deadPos = &ucPos{}

// アノテーションとfromをスキップする。ブロックの終わりなら、外側のブロックの続きへ進む。
func normPos(p *ucPos) *ucPos {
	for p != nil && p != deadPos {
		if p.idx >= len(p.items) {
			p = p.parent
			continue
		}
		switch p.items[p.idx].(type) {
		case *syntax.Annotation, *syntax.From:
			p = &ucPos{p.items, p.idx + 1, p.parent}
			continue
		}
		break
	}
	return p
}

func scenarioAt(p *ucPos) *syntax.Scenario {
	if p = normPos(p); p == nil || p == deadPos {
		return nil
	}
	s, _ := p.items[p.idx].(*syntax.Scenario)
	return s
}

// いまの位置から並んでいる、同じ条件についてのcaseを返す。2つ目の戻り値は、その次の位置。
func caseFork(p *ucPos) ([]*syntax.Case, int) {
	var fork []*syntax.Case
	i := p.idx
	for ; i < len(p.items); i++ {
		switch it := p.items[i].(type) {
		case *syntax.Annotation:
			continue
		case *syntax.Case:
			if it.Cond == nil {
				break // case leave rest は、別の画面から戻る経路の分岐（returnFork）でだけ読む
			}
			if len(fork) == 0 || samePath(fork[0].Cond.Path, it.Cond.Path) {
				fork = append(fork, it)
				continue
			}
		}
		break
	}
	return fork, i
}

// 経路が subject の分岐に来たときに、その分岐を聞くcaseの並びの位置。
// いまの位置の並びが別の条件を聞いていて、同じブロックの中で、あとに続く並びが subject を聞いていれば、その位置を返す。
// あいだの並びは、経路がその並びの聞く分岐を通らないものとして、素通りする。いまの位置の並びが subject を聞いていれば、nil。
// あいだの並びが聞く分岐を、経路がもう通っていれば（caseに無い分岐先として）、素通りしない。nil。
// 別の画面から戻る経路のcaseは、素通りしない。
func (w *walker) laterFork(st pstate, p *ucPos, subject string) *ucPos {
	m := w.f.m
	fork, next := caseFork(p)
	if len(fork) == 0 || m.returnCases()[fork[0]] != nil {
		return nil
	}
	if s := strings.Join(fork[0].Cond.Path, "."); s == subject || st.freeOn(s) != nil {
		return nil
	}
	for q := (&ucPos{p.items, next, p.parent}); q.idx < len(q.items); {
		f, n := caseFork(q)
		if len(f) == 0 || m.returnCases()[f[0]] != nil {
			return nil
		}
		s := strings.Join(f[0].Cond.Path, ".")
		if s == subject {
			return q
		}
		if st.freeOn(s) != nil {
			return nil
		}
		q = &ucPos{q.items, n, q.parent}
	}
	return nil
}

// 経路が、いまの位置のcaseの並びが聞く分岐を通らずに終わった。並びを素通りして、次の文の位置を返す。
// 並びが聞く分岐を、経路がcaseに無い分岐先として通っていれば（あとに並べたcaseの並びが聞く分岐を、先に通った）、
// そこで止まり、その分岐先を返す。分岐先の値に一致するcaseが無ければ、経路はcaseに無い分岐先に入っている。
func (w *walker) passForks(st pstate) (*ucPos, *freeBranch) {
	m := w.f.m
	p := st.pos
	for {
		q := normPos(p)
		if q == nil || q == deadPos {
			return p, nil
		}
		f, n := caseFork(q)
		if len(f) == 0 || m.returnCases()[f[0]] != nil {
			return q, nil
		}
		if fb := st.freeOn(strings.Join(f[0].Cond.Path, ".")); fb != nil {
			return q, fb
		}
		p = &ucPos{q.items, n, q.parent}
	}
}

// 経路がcaseに無い分岐先として通った、subject の分岐。無ければnil。
func (st pstate) freeOn(subject string) *freeBranch {
	for i := len(st.frees) - 1; i >= 0; i-- {
		if st.frees[i].subject == subject {
			return st.frees[i]
		}
	}
	return nil
}

func samePath(a, b []string) bool { return strings.Join(a, ".") == strings.Join(b, ".") }

// 別の画面から戻る経路のcase（case 画面.state is 値）が、いまの位置に並んでいれば、全部と、その次の位置を返す。
// 戻る先の画面は、1つの経路で1つなので、別々の画面のcaseを兄弟に並べたら、どれか1つの意味で読む。
// ほかのcaseと違い、対象（画面とstate）が違っても、1つの分岐にまとめる。
func (m *Model) returnFork(p *ucPos, sys *System) ([]*syntax.Case, int) {
	if sys == nil {
		return nil, p.idx
	}
	rc := m.returnCases()
	var fork []*syntax.Case
	i := p.idx
	for ; i < len(p.items); i++ {
		switch it := p.items[i].(type) {
		case *syntax.Annotation:
			continue
		case *syntax.Case:
			if it.LeaveRest || rc[it] != nil && sys.Screens[it.Cond.Path[0]] == rc[it] {
				fork = append(fork, it)
				continue
			}
		}
		break
	}
	return fork, i
}

// usecaseのcaseのうち、別の画面から戻る経路のcase（case 画面.state is 値）と、その画面。名前の解決の結果で決め、準備で1回作る。
// 「画面.state」の形でも、fromのトリガーから見えるgiven（画面のgiven、トリガーのgiven、entryの引数）に同じ名前が
// あれば、そのgivenのentityのstateの条件として読む。前は、名前の最初の部分が画面の名前かだけで見分けたので、
// 画面と同じ名前のgivenの条件を書くと、「画面に、そのstateが無い」のエラーになった。
func (m *Model) returnCases() map[*syntax.Case]*Screen {
	if m.retCases != nil {
		return m.retCases
	}
	m.mustNotPrepare(preparedDecls, "returnCases")
	out := map[*syntax.Case]*Screen{}
	var walk func(items []syntax.Item, sys *System, givens map[string]bool)
	walk = func(items []syntax.Item, sys *System, givens map[string]bool) {
		for _, it := range items {
			c, ok := it.(*syntax.Case)
			if !ok {
				continue
			}
			if a := c.Cond; a != nil && !c.Cancel && !c.LeaveRest && len(a.Path) == 2 && !givens[a.Path[0]] {
				if scr := sys.Screens[a.Path[0]]; scr != nil {
					out[c] = scr
				}
			}
			walk(c.Items, sys, givens)
		}
	}
	ctx := func(from *syntax.From) (*System, map[string]bool) {
		sys := m.Systems[from.Path[0]]
		if sys == nil {
			return nil, nil
		}
		givens := map[string]bool{}
		if body, _, sc, ok := m.trigger(from.Path); ok {
			for name := range sc.givens {
				givens[name] = true
			}
			for _, it := range body {
				if g, ok := it.(*syntax.Given); ok {
					givens[g.Name] = true
				}
			}
		}
		return sys, givens
	}
	for _, u := range m.Usecases {
		var sys *System
		var givens map[string]bool
		for _, it := range u.Items {
			from, ok := it.(*syntax.From)
			switch {
			case ok && len(from.Path) > 0 && from.HasBlock:
				if s, g := ctx(from); s != nil {
					walk(from.Items, s, g)
				}
			case ok && len(from.Path) > 0:
				sys, givens = ctx(from)
			case sys != nil:
				walk([]syntax.Item{it}, sys, givens)
			}
		}
	}
	m.retCases = out
	return out
}

// 探索している経路1本についての情報。
type pstate struct {
	env envSet
	// 経路の上で、ここまでに読んだ1件のgivenのレコード。別のentryが受け取るか作ったレコードも、集合の候補にする
	known  []knownRec
	pos    *ucPos
	last   *syntax.When // 最後に通った分岐先
	labels []string     // ここまでに一致したcase
	selfN  int
	depth  int
	// 状態遷移グラフを作るときに使うもの。
	path   string   // いま読んでいる場所。トリガー、givenの関連づけ、通ったprocessの呼び出し
	name   string   // 到達したresultかfailの名前
	got    recv     // いまの区切りで受け取った、呼び出し先が返したresultかfailの名前。経路の文に使う
	pend   []int32  // 呼び出し先が、あとで処理を実行するかもしれない呼び出し。番号で持つ
	cancel []string // 通ったcancelの文。トリガーの名前か、allなら"*"
	acted  bool     // トリガーの中で、stateを変えたか、呼び出しの結果を受け取った
	// 呼び出し先（entryかprocess）の中を読んでいる間だけ使う。opaqueは、経路が、stateの条件で決まらない分岐
	// （decisionかoperationの結果、インラインの処理の結果）を通った。byStateは、いま受ける結果に、stateの条件だけで着いた
	callee, opaque, byState bool
	pinned                  []string     // uniqueの関連端を付け替えた given。そのあとは、組が変わっても、付け替えたレコードを指す
	moved                   []string     // 経路の記録を取るとき、経路が変えたstateのキー（画面のstateを含む）。続きで、条件が成り立つようになったdoを選ぶ
	shown                   []string     // トリガーの中で、stateを変えて表示した、入れ子のscreen
	fin                     func(pstate) // トリガーが終わったときに呼ぶ。invariantを調べる
	tracks                  []invTrack   // 調べているinvariant
	// シーケンス図を作るときに使うもの。traceは、ここまでに起きたこと。scenは、経路が到達したscenario。
	trace   []traceEvent
	trOwn   *traceOwner // traceの並びの、末尾に足してよい持ち主（appendTrace）
	scen    *syntax.Scenario
	failed  bool // 最後に到達したのが、failの文
	failAt  *syntax.Return
	entered []string          // ここまでに中を読んだentry。同じentryを2回読むときに、givenを別のレコードにする
	named   map[string]string // 経路で先に読んだ given の説明。名前（fc.normで直したもの）から。書き換えるときは複製する
	hits    []covRef          // ここまでに通った、usecaseが聞いている分岐先。scenarioに到達したら、カバーしたと数える
	went    *syntax.Go        // トリガーの中で最後に通ったgo。トリガーが終わったあとに、遷移先の画面が自分で始める処理へ続けるのに使う
	// go back で戻った画面。usecaseが、戻る先の画面の離れたときの値をcaseに書いたときだけ。
	// トリガーが終わったあとに、戻った画面が自分で始める処理（読み込み直す）へ続けるのに使う
	back *Screen
	// 戻る先の画面のうち、caseに書いた画面（入れ子の画面なら、そのタブ）。戻ったときに表示されている画面を決める
	backScr *Screen
	// ここまでに通った、別の画面から戻る経路の値と、cancelの文で止められた呼び出し。scenarioに到達したら、カバーしたと数える
	leaveRefs []*syntax.Value
	leaveBys  []string // leaveRefsごとの、離れた操作。systemの直下のトリガーなら、その名前。分からないか、画面のトリガーなら""
	// go back で戻った画面の値が、別の画面から戻る経路の分岐に入らない経路（離れたときの値に leave to が無い）。分岐のあとの文へ進む。
	// scenarioに着かずに終わっても、欠落に数えない（戻る経路を分けるための from で、戻っても変わらない経路）
	returnRest bool
	cancelRefs []*syntax.Call
	// 別の画面から戻る経路で、scenarioに到達したあとに、戻った画面が自分で始める処理を読み始めた位置（traceの長さ）。0なら、読んでいない
	tailAt int
	// scenarioに到達したあと、ユースケースのトリガーが終わってから、画面が自分で始める処理（続き）を読み始めた位置。0なら、読んでいない。
	// 別の画面から戻る経路の、戻った画面の読み込み直しは、含まない（tailAtだけを立てる）
	contAt int
	// 最後に通った、usecaseのcaseに無い分岐先。scenarioに着かずに終わった経路を、coverage の neither に数えるのに使う
	free *freeBranch
	// ここまでに通った、usecaseのcaseに無い分岐先の全部。あとに並べたcaseの並びが聞く分岐を、先に通ったかを見るのに使う
	frees []*freeBranch
	// 経路が素通りしたcaseの並びが聞く条件。素通りしたあとに、その分岐を通ったら、経路はどのscenarioにも入らない
	passed []string
}

// usecaseのcaseに無い分岐先。
type freeBranch struct {
	subject, value string
	call           bool
	at             syntax.Item
	match          func(*syntax.Case) bool // 分岐先に一致するcase
}

// 経路の上のレコード1件。instは、経路の組み合わせのキーの先頭（同じレコードにした代表の名前）。
type knownRec struct {
	inst string
	e    *syntax.Entity
}

// 経路の上のレコードを足す。並びは共有するので、足すときは複製する。
func addKnown(known []knownRec, inst string, e *syntax.Entity) []knownRec {
	k := knownRec{inst, e}
	if slices.Contains(known, k) {
		return known
	}
	return append(slices.Clip(known), k)
}

// 読んでいるprocessの呼び出し。call selfで、最初から読み直すのに使う。
type frame struct {
	p   *syntax.Process
	fc  fctx
	k   func(pstate)
	ret func(string, pstate)
}

const (
	maxPaths = 100000
	maxSelf  = 3 // 1本の経路の中で、call selfを探索する回数の上限
	// アクターの操作のあとに続けて読む、画面が自分で始める処理（do）の数の上限。読み込みが失敗して、読み込み直して、のような繰り返しを止める
	maxDo = 3
)

type walker struct {
	same map[string]string // いま探索している、同じレコードにした given の組（keptPath.same）
	// 判断の結果の when で、本体が never のものに入った経路。値の層が、値の条件で起きうるかを解く（checkNeverValues）
	neverEnds []neverEnd
	// do の本体を読んでいるあいだの、その do が終わったあとの続き（continueDo）。when fail のブロックが終わると、
	// do の残りは読まないが、同じ画面のほかの do は続く。doSys は、その do の system。ほかの system の entry の中の
	// when fail は、entry を終えるだけなので、使わない
	doEnd    func(pstate)
	doSys    string
	f        *flow
	subjects map[string]bool
	caseHits map[*syntax.Case]int
	// caseの並びが聞く分岐で、caseに無い値を通った経路があったか（並びの最初のcaseごとに、その値の1つ）
	unlisted map[*syntax.Case]string
	scenHits map[*syntax.Scenario]int
	// caseには全部一致したが、scenarioに到達せずに終わった経路。
	loose   map[string]bool
	paths   int
	aborted bool
	// 状態遷移グラフを作るときに使うもの。
	// onEndは、経路が終わったときに呼ぶ。remoteは、ほかのsystemの呼び出しに到達したときに呼ぶ。
	onEnd   func(pstate)
	onNever func(*syntax.When, pstate)
	// caseの条件に出たstateの値のうち、describeの無いもの。
	undescribed map[*syntax.Value]bool
	missingDesc []*syntax.Value // いま照合している条件の、describeの無い値
	curSys      string          // いま照合している条件を見ているsystem
	curQuant    string          // いま照合している条件の、manyについての言い方。none、any、all
	curOwner    string          // いま照合している条件のstateの持ち主の文の頭（traceEvent.owner）

	// シナリオテスト仕様書のために、scenarioに到達した経路を、全部持つ。同じ中身の経路は、1本にまとめる。
	scenPaths map[*syntax.Scenario][]keptPath
	scenSeen  map[*syntax.Scenario]map[string]bool
	// 呼び出し先がentryなら、その中を続けて読む。usecaseの検査で使う。
	// 読まない場合は、entryを、結果を返す相手として扱う。結果ごとに、その先を読む。
	inline bool

	// scenarioのカバレッジ。usecaseが聞いている分岐ごとに、分岐先がscenarioに到達するかを数える。
	// curAtは、いま照合している分岐を書いた場所。callなら、呼び出しの文。
	// callOrderは、callごとの、受け取るブロックの名前の並び。分岐先を、furumospecに書いた順に並べるのに使う。
	callOrder map[string][]string
	points    map[string]*covPoint
	pointAt   []string
	curAt     syntax.Item

	// シーケンス図のために、経路で起きたことを記録する。scenarioごとに、最も短い経路を1本持つ。
	tracing   bool
	scenTrace map[*syntax.Scenario]keptPath
	// scenarioごとに、tailAtより前が同じ経路の、scenPathsでの位置。続きの分岐で、テストケースを増やさない
	tails map[*syntax.Scenario]map[string]int
	// scenarioごとに、tailAtより前が同じ経路の、続きの候補の全部
	tailAlts map[*syntax.Scenario]map[string][]keptPath
	// 読んだgivenの説明。名前（fc.normで直したもの）から。同じレコードかどうかの条件を、furumospecの名前を出さずに書くのに使う
	givenText map[string]string
	// 条件で選ぶ given の名前から、entity と、条件の関連端や項目と右辺の名前。仕様書の文の主語を作る
	condSubj     map[string]condSubject
	setKeys      map[string][]string
	givenEnts    map[string]*syntax.Entity // 経路が通った、画面を持たない system の entity の given（関係で決まるものを除く）
	createdNames map[string]bool           // create の { } で新しく作るレコードの名前
	// 読んだ、関係で決めた given（given 端末: キー.端末）。名前（fc.normで直したもの）から
	relText map[string]*relGiven
	// 関係で決めた given の、その関係の関連端のキー。名前（fc.normで直したもの）から
	relKeys map[string]string
	// 別の画面から戻る経路と、cancelの文の経路のうち、scenarioかuntestedに到達したもの。
	leaveHits  map[*syntax.Value]bool
	leaveByHit map[string]bool // 別の画面から戻る経路で、離れた操作が、systemの直下のトリガーだったもの
	cancelHits map[*syntax.Call]bool
	restHits   map[*syntax.Case][]restReturn // case leave rest ごとの、取った戻る先の画面の値（coverage に出す）
	remote     func(c *syntax.Call, sys *System, st pstate, fc fctx, whens []*syntax.When, outcome func(string, pstate), next func(pstate))
	// keptTrace が作った写し。並びの切り口ごと
	traceCopies map[traceCut][]traceEvent
}

// usecaseが聞いている分岐1つ。valuesは、経路が通った分岐先。現れた順。
type covPoint struct {
	subject string
	call    bool
	file    string
	line    int
	values  []string
	hit     map[string]int // 分岐先ごとの、scenarioに到達した経路の数
	skip    map[string]int // 分岐先ごとの、untestedに到達した経路の数
}

type covRef struct {
	p     *covPoint
	value string
}

// いま照合している分岐を、カバレッジの記録から探す。無ければ作る。分岐先も、無ければ足す。
func (w *walker) point(subject, value string, call bool) *covPoint {
	if w.points == nil || w.curAt == nil {
		return nil
	}
	file, line := w.curAt.Pos()
	key := fmt.Sprintf("%s\x00%s\x00%d", subject, file, line)
	p := w.points[key]
	if p == nil {
		p = &covPoint{subject: subject, call: call, file: file, line: line, hit: map[string]int{}, skip: map[string]int{}}
		w.points[key] = p
		w.pointAt = append(w.pointAt, key)
	}
	if !contains(p.values, value) {
		p.values = append(p.values, value)
	}
	return p
}

// 経路がscenarioかuntestedに到達した。通ってきた分岐先を、そこに到達したと数える。
func (w *walker) covered(st pstate, s *syntax.Scenario) {
	for i, v := range st.leaveRefs {
		if w.leaveHits != nil {
			w.leaveHits[v] = true
		}
		if w.leaveByHit != nil && st.leaveBys[i] != "" {
			w.leaveByHit[st.leaveBys[i]] = true
		}
	}
	for _, c := range st.cancelRefs {
		if w.cancelHits != nil {
			w.cancelHits[c] = true
		}
	}
	for _, r := range st.hits {
		if s.Untested {
			r.p.skip[r.value]++
		} else {
			r.p.hit[r.value]++
		}
	}
}

func (w *walker) end(st pstate) {
	if w.paths++; w.paths > maxPaths {
		w.aborted = true
		return
	}
	if w.onEnd != nil {
		w.onEnd(st)
		return
	}
	if st.scen != nil {
		w.keepTrace(st.scen, st)
		return
	}
	if st.pos != deadPos {
		// 経路が、いまの位置のcaseの並びが聞く分岐を通らずに終わった。並びを素通りして、次の文へ進む
		q, fb := w.passForks(st)
		if fb != nil && !anyCase(q, fb.match) {
			// 並びが聞く分岐を先に通っていて、その分岐先がcaseに無い。どのscenarioにも入らない。欠落は、カバレッジが出す
			w.freePoint(fb)
			return
		}
		st.pos = q
	}
	if s := scenarioAt(st.pos); s != nil {
		w.scenHits[s]++
		w.covered(st, s)
		w.keepTrace(s, st)
		return
	}
	labels := strings.Join(st.labels, " → ")
	if st.returnRest {
		return
	}
	if p := normPos(st.pos); p != nil && p != deadPos {
		// 別の画面から戻る経路のcaseだけを書いた位置で、戻らずに終わった経路（戻る操作が、ある値では何もしない）。
		// 戻る経路だけを検証する from なので、欠落に数えない。
		for _, sys := range w.f.m.Systems {
			if rf, _ := w.f.m.returnFork(p, sys); len(rf) > 0 {
				return
			}
		}
	}
	if st.pos == deadPos && st.last != nil {
		// caseに無い分岐先に入った。どのscenarioにも入らない。欠落は、カバレッジが出す。
		return
	}
	w.loose[labels] = true
	// caseに無い分岐先を通って、scenarioに着かずに終わった。coverage の neither に、その分岐先を数える
	if fb := st.free; fb != nil {
		w.freePoint(fb)
	}
}

// caseに無い分岐先を、カバレッジの分岐先に数える。
func (w *walker) freePoint(fb *freeBranch) {
	if w.points == nil || fb.at == nil {
		return
	}
	saved := w.curAt
	w.curAt = fb.at
	w.point(fb.subject, fb.value, fb.call)
	w.curAt = saved
}

// 位置のcaseの並びに、一致するcaseがあるか。
func anyCase(p *ucPos, match func(*syntax.Case) bool) bool {
	fork, _ := caseFork(p)
	for _, c := range fork {
		if match(c) {
			return true
		}
	}
	return false
}

// 分岐を1つ通ったことを、usecaseに照合する。
// 経路がscenarioに到達するか、caseに無い分岐先に入ったら、そこで経路を終える。その場合、2つ目の戻り値がtrueになる。
// siblingsは、同じcallの受け取るブロックの全部。stateについての分岐ならnil。
// textは、条件を人が読む文にしたもの。作れなければ""。
func (w *walker) event(st pstate, wn *syntax.When, siblings []*syntax.When, subject, value, text string, match func(*syntax.Case) bool) (pstate, bool) {
	w.subjects[subject] = true
	st.last = wn
	p := normPos(st.pos)
	if p == nil || p == deadPos {
		return st, false
	}
	fork, next := caseFork(p)
	if rf, rnext := w.f.m.returnFork(p, w.f.m.Systems[w.curSys]); len(rf) > 0 && wn.Outcome == "" && wn.Cond == nil {
		// 別の画面から戻る経路のcase。別々の画面のcaseも、1つの分岐として読む。case leave rest は、どの画面の値も取りうる
		fork, next = nil, rnext
		for _, c := range rf {
			if c.LeaveRest || strings.Join(c.Cond.Path, ".") == subject {
				fork = append(fork, c)
			}
		}
		if len(fork) == 0 {
			return st, false
		}
	} else if q := w.laterFork(st, p, subject); q != nil && anyCase(q, match) {
		// いまの位置のcaseの並びが聞く分岐を通らずに、あとに並べたcaseの並びが聞く分岐に来て、その並びのcaseに一致した。
		// あいだの並びを素通りする。一致しなければ、caseの無い分岐として読む（あとで、あいだの並びが聞く分岐を通りうる）
		for r := p; r.idx < q.idx; {
			f, n := caseFork(r)
			st.passed = append(st.passed[:len(st.passed):len(st.passed)], strings.Join(f[0].Cond.Path, "."))
			r = &ucPos{r.items, n, r.parent}
		}
		p = q
		fork, next = caseFork(p)
	} else if len(fork) == 0 || fork[0].Cond == nil || strings.Join(fork[0].Cond.Path, ".") != subject {
		// usecaseにcaseが無い分岐。どの分岐先でもよい。scenarioに着かずに終われば、この分岐先を、どこにも到達しないものとして数える
		fb := &freeBranch{subject, value, wn.Outcome != "", w.curAt, match}
		if contains(st.passed, subject) {
			// 素通りしたcaseの並びが聞く分岐を、あとで通った。どのscenarioにも入らない。欠落は、カバレッジが出す
			w.freePoint(fb)
			st.pos, st.free = deadPos, nil
			w.end(st)
			return st, true
		}
		if w.points != nil && w.curAt != nil {
			st.free = fb
		}
		st.frees = append(st.frees[:len(st.frees):len(st.frees)], fb)
		return st, false
	}
	// カバレッジのために、分岐先を記録する。manyについての条件は、件数の言い方を付けて区別する。
	covValue := value
	if w.curQuant != "" && wn.Outcome == "" {
		covValue = w.curQuant + " " + value
	}
	pt := w.point(subject, covValue, wn.Outcome != "")
	st.pos, st.free = deadPos, nil
	for _, c := range fork {
		if match(c) {
			if pt != nil {
				st.hits = append(st.hits[:len(st.hits):len(st.hits)], covRef{pt, covValue})
			}
			w.caseHits[c]++
			st.pos = &ucPos{c.Items, 0, &ucPos{p.items, next, p.parent}}
			st.labels = append(st.labels[:len(st.labels):len(st.labels)], "\""+subject+"\" is \""+value+"\"")
			plain := false
			if wn.Outcome == "result" {
				plain = true
				for _, other := range siblings {
					plain = plain && (other == wn || other.Outcome != "result")
				}
			}
			remote := wn.Outcome != "" && strings.Contains(subject, ".")
			cond := pathCond{subject: subject, value: value, call: wn.Outcome != "", text: text, quant: w.curQuant}
			// 条件を見て分かれた点を、流れのその位置に置く。
			// 置かないと、条件を見たあとの処理が、理由なしに始まるように見える。
			// ほかのsystemの呼び出しの結果は、返ってくる矢印として、すでに流れにある。
			if !remote && !plain {
				st = st.traced(w, traceEvent{from: w.curSys, label: cond.sentence(), kind: "cond", owner: w.curOwner})
			}
			if w.undescribed != nil && wn.Outcome == "" {
				for _, v := range w.missingDesc {
					w.undescribed[v] = true
				}
			}
			break
		}
	}
	if st.pos == deadPos && len(fork) > 0 && fork[0].Cond != nil && strings.Join(fork[0].Cond.Path, ".") == subject {
		if w.unlisted == nil {
			w.unlisted = map[*syntax.Case]string{}
		}
		if old, ok := w.unlisted[fork[0]]; !ok || value < old {
			w.unlisted[fork[0]] = value
		}
	}
	if s := scenarioAt(st.pos); s != nil && w.tracing {
		// scenarioに到達した。シーケンス図には、トリガーの終わりまでを描くので、caseとの照合をやめて、先を読み続ける。
		// 同じトリガーの中で、このあとに分かれる経路（呼び出しの結果ごと）は、テストケースに分ける。caseを書いた位置で、
		// 分けるかどうかが変わらないようにする（caseを書かずにscenarioを書いたときと同じ）。
		// 続き（トリガーが終わったあとに、画面が自分で始める処理）は、分けない。続きの始まり（tailAt）は、
		// トリガーが終わって画面の処理を読み始めるときに立てる（continueDo、cancelOp）。
		w.scenHits[s]++
		w.covered(st, s)
		st.scen, st.pos = s, nil
		return st, false
	}
	if st.pos == deadPos || scenarioAt(st.pos) != nil {
		w.end(st)
		return st, true
	}
	return st, false
}

// whenの値のうち、usecaseのcaseが一部だけを書いているときの、分け方。cは、その値を書いたcase。どのcaseにも無い値は、cがnil。
type casePart struct {
	values []string
	c      *syntax.Case
}

// usecaseの、いまの位置のcaseが、whenの値の一部だけを書いていれば、値の分け方を返す。
// whenと同じ値を書いたcaseがあれば、分けない。否定と件数の条件は、分けない。
func (w *walker) caseSplit(st pstate, a *syntax.Atom, subject string) []casePart {
	if a.Not || a.Quant != "" || len(a.Values) < 2 {
		return nil
	}
	p := normPos(st.pos)
	if p == nil || p == deadPos {
		return nil
	}
	fork, _ := caseFork(p)
	if len(fork) > 0 && strings.Join(fork[0].Cond.Path, ".") != subject {
		// あとに並べたcaseの並びが、この分岐を聞いていれば、その並びで分ける
		if q := w.laterFork(st, p, subject); q != nil {
			fork, _ = caseFork(q)
		}
	}
	if len(fork) == 0 || strings.Join(fork[0].Cond.Path, ".") != subject {
		return nil
	}
	var parts []casePart
	taken := map[string]bool{}
	for _, c := range fork {
		if c.Cond.Not || c.Cond.Quant != "" {
			return nil
		}
		if sameChoice(c.Cond, a) && len(c.Cond.Values) == len(a.Values) {
			return nil // whenと同じ値を書いたcaseがある
		}
		sub := len(c.Cond.Values) > 0
		for _, v := range c.Cond.Values {
			sub = sub && contains(a.Values, v)
		}
		if sub {
			parts = append(parts, casePart{c.Cond.Values, c})
			for _, v := range c.Cond.Values {
				taken[v] = true
			}
		}
	}
	if len(parts) == 0 {
		return nil
	}
	var rest []string
	for _, v := range a.Values {
		if !taken[v] {
			rest = append(rest, v)
		}
	}
	if len(rest) > 0 {
		parts = append(parts, casePart{rest, nil})
	}
	return parts
}

// 経路で起きたこと1つ。kindは、"call"、"return"、"send"、"note"、"show"、"cond"、"self"、"move"、"given"、"decision"。
// "decision"は、自分のsystemの中の判断（from）の結果。calleeがdecisionの名前、labelが結果の名前。値の層が読む。図と仕様書には書かない。
// "cond"は、条件を見て分かれた点。"self"は、systemが自分で始める処理。
// "move"は、stateの変更。"given"は、経路が通った条件。どちらも、シーケンス図には書かない。シナリオテスト仕様書に書く。
type traceEvent struct {
	from, to string
	label    string
	kind     string
	fail     bool   // 返ってきたのがfail
	key      string // "move"と"given"で、対象のstate。1つに決まらなければ""
	// 関係の欄。ほとんどの記録では空なので、まとめて、あるときだけ持つ。経路の記録は、値で何度も複製する
	r       *traceRel
	moved   string // "move"で、変えた先の値
	inner   bool   // 呼び出したentryの中で起きたこと
	many    bool   // "move"と"given"で、対象がmanyのstate
	file    string // "call"と"send"で、その文を書いた場所。シナリオテスト仕様書の列を、furumospecに書いた順に並べるのに使う
	line    int
	entry   bool   // "call"で、呼び出し先のentryの中を、続けて読んでいる
	callee  string // "call"で、ほかのsystemの呼び出し先の名前（entryかoperation）
	direct  bool   // "return"で、entryの中を読まずに返ってきたfail。呼び出しそのものが届かなかった場合など
	applied bool   // "return"で、entryが結果まで動いたあとに返ってきた、maybe appliedのfail
	// "return"で、呼び出し元が待つのをやめた（cancelの文）あとに、entryが処理を終えて返した結果。呼び出し元は受け取らない。
	// 呼ばれた側から見れば、ふつうの結果
	cancelled bool
	results   int           // "call"で、呼び出し先が返しうるresultの数。2つ以上なら、どのresultを返すかを事前条件に書く
	steady    bool          // "show"で、stateの値かscreenの直下のshow。見えているあいだ続くもの。トリガーの中のshowは、その時点で1回だけ見せるもの
	inits     []syntax.Init // "move"で、入る値の中のstateに決めた値（move … to 支払い済み { 方法 = カード }）。画面のstateの move も持つ
	always    bool          // "given"で、stateの全部の値を並べた条件。どの値でも成り立つ
	on        *syntax.On    // "op"で、ユースケースのトリガーのあとに入れた、呼び出しをキャンセルする操作。どのシナリオも行わない操作を数えるのに使う
	state     *syntax.State // "show"で、stateの値の show なら、そのstate。期待結果で、同じstateの表示が変わって戻ったかを見る。
	// "move"で、画面のstateを変えたなら、そのstate（key は "" のまま。moved と inits も持つ）。テスト仕様書の手順ごとの画面の値を、
	// 経路の記録から当てるのに使う（stepscreen.go の traceFrames）
	gvals    []string // "given"で、1つのstateについての、2つ以上の値を書いた条件の値（driftの文を、経路が通った値に絞る）
	gstate   *syntax.State
	gsubject string
	// "cond"で、条件のstateの持ち主を言う、文の頭。画面のstateなら「（画面の説明）で、」、givenのentityなら「（givenの説明）は、」。
	// 分からなければ""。シーケンス図の事前条件の注記に添える（2026-12-28）
	owner string
	// "note"で、画面を遷移させたgoの文（遷移、戻る、アプリの終了）。テスト仕様書の手順ごとの画面の1回を求めるのに使う（stepScreens）
	went *syntax.Go
}

// 経路の記録の、関係の欄。
type traceRel struct {
	// 条件の変数が無い条件（集合の条件、含むかの条件）の文が呼び名で言うレコード（given の名前）
	names []string
	// "move"が create … [*] なら、その文。テストデータは、この記録がある経路の行にだけ、作るレコードの値を出す
	each *syntax.Create
	// "move"が、条件に合うレコードの全部を対象にする操作なら、対象でないレコードについての文。事後条件に続けて書く
	others string
	// "given"で、集合を受け取る given についての条件（none 一覧、all 一覧.状態 is 確定）。経路は、この条件が成り立つ側を通る。
	// 条件の Path の先頭が given の名前
	set *syntax.Atom
	// set が「1件以上ある」か「1件も無い」の条件のとき、その文の主語。経路が消したレコードの分を足した件数の文を、仕様書で作る
	countSubject string
	// "move"がレコードの削除なら、消した件が入っていた、集合を受け取る given。関連端の先を全部消すときは、どの件かが
	// 決まらないので、その entity の集合の given の全部
	from []*syntax.Given
	// "move"が「move all 一覧.状態」か「delete all 一覧」なら、その集合を受け取る given。bulkDelete は delete all
	bulk       *syntax.Given
	bulkDelete bool
	// "move"が、from の付く削除のとき、消した件の given の名前
	record string
	// "member"（文書に出さない記録）の、1件の given が集合に入るか。state、関連端、存在の条件の分だけで決める
	members []setMember
	// "member"で、始めに無いので集合の候補にしなかった組。同じ組で2回分けないために持つ
	absent []setMember
	// "move"が create … [*] か delete all なら、まとめて作るか消すレコードの種類。存在の state の遷移は記録に無いので、ここで持つ
	remade *syntax.Entity
	// "move"が「delete all 名前.関連端」なら、空になる集合の名前
	cleared string
	// "given"で、2つのgivenが同じレコードだという条件（「元 is 先」）のとき、その2つの名前
	same [2]string
	// 「社員.本人 is not 会員」のように、関係をたどった先と given が別のレコードだという条件の、2つの名前
	differ [2]string
	// "given"で、関連端がレコードを指しているという条件（「会員.統合先 is not null」）のとき、その名前の並び
	linked string
	// "given"で、関連端がレコードを指していないという条件（「会員.所属 is null」）のとき、その名前の並び
	unlinked string
	// 「none 端 is given」「not any 端 is given」の条件のとき、その名前の並びと given の名前。given は集合に入らない
	excluded [2]string
	// "given"で、多重度 * の関連端が空か（none）空でないか（any）の条件のとき、その名前の並びと、空でないか
	sized    string
	nonEmpty bool
	// 「any 端 is given」「all 端 is given」の条件のとき、その given の名前。all なら memberAll
	member    string
	memberAll bool
	// "move"で、中身を変えた関連端（add、remove、関連端の move）
	changed *refEnd
	// "move"がレコードの作成なら、create の { } に書いた項目の値（state と関連端のほか）。値の層が読む
	fields []syntax.Init
	// "move"が add か remove なら、足すか外す given の名前、持ち主の given の名前、足すかどうか
	changeItem  string
	changeOwner string
	changeAdd   bool
	// "move"が多重度 0..1 か 1 の関連端の move のとき、外す先の given の名前。given でなければ "?"。
	// このとき changeOwner はレコードの given、changeItem は指す先の given の名前
	changeFrom string
}

var noTraceRel traceRel

// 読むための関係の欄。無ければ、全部が空。
func (e *traceEvent) rel() *traceRel {
	if e.r == nil {
		return &noTraceRel
	}
	return e.r
}

// 書くための関係の欄。記録を作るときだけに使う（複製した記録は、同じものを指す）。
func (e *traceEvent) relw() *traceRel {
	if e.r == nil {
		e.r = &traceRel{}
	}
	return e.r
}

// 2つの経路のうち、図にするほうを選ぶ。failを受け取る回数が少ないほうを選ぶ。同じなら、短いほう（showの行は数えない）。
// usecaseが聞いていない分岐では、resultの側を通る経路が、scenarioの名前に合うことが多い。
func betterTrace(a, b []traceEvent) bool {
	count := func(t []traceEvent) int {
		n := 0
		for _, ev := range t {
			if ev.fail {
				n++
			}
		}
		return n
	}
	if fa, fb := count(a), count(b); fa != fb {
		return fa < fb
	}
	// 次に、短いほう。見えるもの（show）の行は数えない。値の中の show が増えたかで、選ぶ経路が変わらないように
	steps := func(t []traceEvent) int {
		n := 0
		for _, ev := range t {
			if ev.kind != "show" && ev.kind != "siblings" && ev.kind != "member" {
				n++
			}
		}
		return n
	}
	return steps(a) < steps(b)
}

func (ev traceEvent) at(it syntax.Item) traceEvent {
	ev.file, ev.line = it.Pos()
	return ev
}

func (st pstate) traced(w *walker, ev ...traceEvent) pstate {
	if w.tracing {
		st.trace, st.trOwn = appendTrace(st.trace, st.trOwn, ev)
	}
	return st
}

// 経路の記録（pstate.trace）の並びの持ち主。経路を写した pstate は、同じ並びを共有する。末尾に足してよいのは、並びの
// いまの長さ（n）まで記録を持つ経路だけで、足すと n が延びる。ほかの経路は、新しい並びに写してから足す。
// 前は、出来事のたびに記録を全部写していて、経路の長さの2乗の写しになった。
// 足した経路と足す前の経路は、同じ並びの、長さの違う切り口になる。並びの先頭のアドレスを鍵にする所（dropKey、setup）が
// 前と同じ鍵を作るように、長く持つ所（keptPath、entryPath）には、keepTrace で、切り口ごとに1つの写しを渡す。
type traceOwner struct {
	base *traceEvent
	n    int
}

func appendTrace(t []traceEvent, own *traceOwner, ev []traceEvent) ([]traceEvent, *traceOwner) {
	if len(ev) == 0 {
		return t, own
	}
	if own != nil && len(t) > 0 && own.base == &t[0] && own.n == len(t) && cap(t)-len(t) >= len(ev) {
		t = append(t, ev...)
		own.n = len(t)
		return t, own
	}
	nt := make([]traceEvent, len(t), max(2*(len(t)+len(ev)), 8))
	copy(nt, t)
	nt = append(nt, ev...)
	return nt, &traceOwner{&nt[0], len(nt)}
}

// 経路の記録 t を、長く持つための写しにする。同じ並びの同じ長さの切り口には、同じ写しを返す（前の、出来事ごとに写した並びと
// 同じく、同じ記録を共有する経路が、同じ先頭のアドレスを持つ）。写しは、ほかの経路が末尾に足しても変わらない。
func (w *walker) keptTrace(t []traceEvent) []traceEvent {
	if len(t) == 0 {
		return t
	}
	k := traceCut{&t[0], len(t)}
	if c, ok := w.traceCopies[k]; ok {
		return c
	}
	c := append(make([]traceEvent, 0, len(t)), t...)
	if w.traceCopies == nil {
		w.traceCopies = map[traceCut][]traceEvent{}
	}
	w.traceCopies[k] = c
	return c
}

type traceCut struct {
	base *traceEvent
	n    int
}

// caseに一致した条件1つ。callは、呼び出しの結果についての条件。

type pathCond struct {
	subject, value string
	call           bool
	text           string // 値のdescribeから作った文。describeの無い値があれば""
	quant          string // manyについての条件のnone、any、all
}

// 存在するかの条件の文。subject は、「」で囲んだレコードの言い方。
func existText(subject string, exists bool) string {
	if exists {
		return subject + "が存在する"
	}
	return subject + "が存在しない"
}

// 条件を、人が読む文にする。
func (c pathCond) sentence() string {
	if name, ok := strings.CutSuffix(c.subject, "."+syntax.ExistState); ok && !c.call && c.text == "" {
		return existText("「"+name+"」", c.value == syntax.ExistYes)
	}
	switch {
	case c.text != "":
		return c.text
	case c.call:
		if parts := strings.SplitN(c.subject, ".", 2); len(parts) == 2 {
			return parts[0] + "の「" + parts[1] + "」の結果が「" + c.value + "」"
		}
		return "「" + c.subject + "」の結果が「" + c.value + "」"
	}
	// 値の条件の無い集合（state の条件の無い given を、any と none で分ける経路）は、件数だけを言う
	if c.value == "" {
		switch c.quant {
		case "none":
			return "「" + c.subject + "」が1件も無い"
		case "any":
			return "「" + c.subject + "」が1件以上ある"
		}
	}
	// describeの無い値は、stateの名前と値で書く。複数の値を受ける分岐は、「A」か「B」と書く。
	values := "「" + strings.ReplaceAll(c.value, " | ", "」か「") + "」"
	switch c.quant {
	case "none":
		return "状態「" + c.subject + "」が" + values + "のものが1件も無い"
	case "any":
		return "状態「" + c.subject + "」が" + values + "のものが1件以上ある"
	case "all":
		return "状態「" + c.subject + "」が全部" + values
	}
	return "状態「" + c.subject + "」が" + values
}

// scenarioに到達した経路1本について、文書に書くもの。
// originは、stateのキーごとの、事前条件のデータの集合。この経路を通るのは、事前条件のデータが、この中にあるとき。
// 経路が見ていないstateは、入っていない。
type keptPath struct {
	// 集合を受け取る given の呼び名が言うレコード
	setKeys map[string][]string
	// 呼び名が自分の名前でない given（関係で決めた、条件で選ぶ）の、呼び名が言うレコード
	relNames map[string][]string
	trace    []traceEvent
	origin   map[string]map[int]bool
	vars     map[string]*fvar
	// scenarioに到達したあとの続き（戻った画面の読み込み直し、キャンセルする操作）の分岐を1本にしたとき、
	// tailAtより前が同じ経路の候補の全部。仕様書を作るときに、手順の前の行と合うものを選ぶ（pickTail）
	tailAt int
	prefix string
	alts   []keptPath
	contAt int // scenarioに到達したあとの続き（pstate.contAt）を読み始めた位置。0なら、続きは無い
	// E2Eテストで、setupで指したシナリオの、どのテストケースを行うか。setupを書いた順。setupを行わなければnil
	setup []setupCase
	// givenの名前から、その説明。同じ種類のentityの2件の条件を、事前条件で区別するのに使う
	givens map[string]string
	// 関係で決めた given の名前から、仕様書の文の主語（「会員証の会員」の統合先）
	relSubj map[string]string
	// 関係で決めた given の名前から、その関係を操作が変えたあとの事後条件の主語（「…端末」のいまの認証キーだった認証キー）
	relWas map[string]string
	// 条件で選ぶ given の主語の材料。主語が言う関連端の条件は、事前条件の行にしない
	condSubj map[string]condSubject
	// 関係で決めた given の名前から、その関係の関連端のキー。操作がその関連端を変えたかを、経路の記録で見る
	relKeys map[string]string
	// 同じレコードにして探索した given の組（given の名前から代表の名前）。経路の条件に「元 is 先」が無くても、この経路は同じレコードのときだけ通る
	same map[string]string
	// 経路が通った、画面を持たない system の entity の given（名前から entity）。setup の given の結び方が使う
	givenEnts map[string]*syntax.Entity
}

// 経路の、先頭の n 個の記録まで。続きの記録と、続きの候補は持たない。given の説明などの、主語の材料は残す
// （残さないと、事前条件が、説明でなく given の名前を言う）。
func (p keptPath) truncated(n int) keptPath {
	p.trace = p.trace[:n]
	p.tailAt, p.contAt, p.prefix, p.alts = 0, 0, "", nil
	return p
}

// 関係で決めた given の、操作がその関係を変えたあとの主語（「（もとの given の説明）の（references の名前）だった（指す先の
// entity の名前）」）。「前の」を付ける形は、references の名前（いまの認証キー）と語がぶつかるので採らない（2026-12-30）。
func (w *walker) relWas() map[string]string {
	if len(w.relText) == 0 {
		return nil
	}
	out := make(map[string]string, len(w.relText))
	for name, rel := range w.relText {
		out[name] = w.subject(name) + "だった" + rel.entity.Name
	}
	return out
}

// 事前条件のデータ（v の値が set のどれか）が、given の主語の条件と同じことを言うか。
func (p keptPath) saidBySubject(v *fvar, set map[int]bool) bool {
	if v.ref == nil || len(set) != 1 {
		return false
	}
	c := p.condSubj[strings.TrimSuffix(v.prefix, ".")]
	i := slices.Index(c.fields, v.ref.decl.Name)
	if i < 0 {
		return false
	}
	rep := func(name string) string {
		if r, ok := p.same[name]; ok {
			return r
		}
		return name
	}
	for val := range set {
		return rep(v.st.Values[val].Name) == rep(c.names[i])
	}
	return false
}

// given の、仕様書の文の主語。関係で決めた given は「元の説明」の関連端。ほかは「説明」（説明が無ければ「名前」）。
func (p keptPath) subjectOf(name string) string {
	if s := p.relSubj[name]; s != "" {
		return s
	}
	return "「" + orName(p.givens[name], name) + "」"
}

// 条件で選ぶ given の主語の材料。names は、条件の右辺の名前（正規の名前）。右辺が値の項目なら、texts がその言い方。
type condSubject struct {
	entity               string
	fields, names, texts []string
}

func (c condSubject) has(field string) bool { return slices.Contains(c.fields, field) }

// given の、仕様書の文の主語（keptPath.subjectOf と同じ形）。
func (w *walker) subject(name string) string {
	if rel := w.relText[name]; rel != nil {
		out := w.subject(rel.base)
		for _, r := range rel.ends {
			out += "の" + r.decl.Name
		}
		return out
	}
	if c, ok := w.condSubj[name]; ok {
		parts := make([]string, len(c.fields))
		for i, field := range c.fields {
			value := c.texts[i]
			if value == "" {
				value = w.subject(c.names[i])
			}
			parts[i] = field + "が" + value
		}
		return strings.Join(parts, "で") + "の" + c.entity
	}
	return "「" + orName(w.givenText[name], name) + "」"
}

// 集合の条件の文が呼び名で言うレコード（given の名前）。集合に説明があれば、文は説明で呼ぶので、無い。
func (w *walker) setNames(set setOfRecords, fc fctx) []string {
	var out []string
	w.f.m.setSubject(set, func(name string) string {
		out = append(out, w.namesOf(fc.norm(name), nil)...)
		return ""
	})
	return out
}

// given の呼び名（subject）が言うレコード。関係で決めた given はもとの given、条件で選ぶ given は条件の相手の given、
// ほかは自分。
func (w *walker) namesOf(name string, out []string) []string {
	if rel := w.relText[name]; rel != nil {
		return w.namesOf(rel.base, out)
	}
	if c, ok := w.condSubj[name]; ok {
		for i := range c.fields {
			if c.texts[i] == "" {
				out = w.namesOf(c.names[i], out)
			}
		}
		return out
	}
	return append(out, name)
}

// 呼び名が自分の名前でない given の、呼び名が言うレコード。
func (w *walker) relNames() map[string][]string {
	if len(w.relText) == 0 && len(w.condSubj) == 0 {
		return nil
	}
	out := make(map[string][]string, len(w.relText)+len(w.condSubj))
	for name := range w.relText {
		out[name] = w.namesOf(name, nil)
	}
	for name := range w.condSubj {
		out[name] = w.namesOf(name, nil)
	}
	return out
}

func (w *walker) relSubjects() map[string]string {
	if len(w.relText) == 0 && len(w.condSubj) == 0 {
		return nil
	}
	out := make(map[string]string, len(w.relText)+len(w.condSubj))
	for name := range w.relText {
		out[name] = w.subject(name)
	}
	for name := range w.condSubj {
		out[name] = w.subject(name)
	}
	return out
}

func copyStrings(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// 経路の終わりの組み合わせから、stateごとに、事前条件のデータの集合を作る。
func (w *walker) origins(st pstate) map[string]map[int]bool {
	out := map[string]map[int]bool{}
	for _, e := range st.env {
		for _, k := range e.keys() {
			if strings.HasPrefix(k, originPrefix) {
				key := k[len(originPrefix):]
				// create で作るレコードは、始める前に無いことを、テストする人が準備しない
				if name, ok := strings.CutSuffix(key, "."+syntax.ExistState); ok && w.createdNames[name] {
					continue
				}
				if out[key] == nil {
					out[key] = map[int]bool{}
				}
				out[key][e.val(k)] = true
			}
		}
	}
	return out
}

func (w *walker) keepTrace(s *syntax.Scenario, st pstate) {
	if !w.tracing {
		return
	}
	if w.scenSeen != nil {
		var b strings.Builder
		for _, ev := range st.trace {
			fmt.Fprintf(&b, "%s|%s|%s|%s|%v\n", ev.kind, ev.from, ev.to, ev.label, ev.fail)
			// 消した件が入っていた集合が違う経路は、文が同じでも、別の経路にする（値の層が、件数を分けて解く）
			for _, g := range ev.rel().from {
				fmt.Fprintf(&b, "|%p", g)
			}
			for _, x := range ev.rel().members {
				fmt.Fprintf(&b, "|%p %s %t", x.set, x.record, x.in)
			}
		}
		if w.scenSeen[s] == nil {
			w.scenSeen[s] = map[string]bool{}
		}
		kept := keptPath{trace: w.keptTrace(st.trace), origin: w.origins(st), vars: w.f.vars, contAt: st.contAt, givens: copyStrings(w.givenText), relSubj: w.relSubjects(), relNames: w.relNames(), setKeys: maps.Clone(w.setKeys), condSubj: maps.Clone(w.condSubj), relWas: w.relWas(), relKeys: copyStrings(w.relKeys), same: w.same, givenEnts: w.givenEnts}
		switch sig := b.String(); {
		case st.tailAt > 0 && st.scen != nil:
			// scenarioに到達したあとの続き（戻った画面の読み込み直し）の分岐は、1本にする。失敗の少ないほうを残す。
			var pb strings.Builder
			for _, ev := range st.trace[:st.tailAt] {
				fmt.Fprintf(&pb, "%s|%s|%s|%s|%v\n", ev.kind, ev.from, ev.to, ev.label, ev.fail)
			}
			if w.tails == nil {
				w.tails = map[*syntax.Scenario]map[string]int{}
			}
			if w.tails[s] == nil {
				w.tails[s] = map[string]int{}
			}
			kept.tailAt, kept.prefix = st.tailAt, pb.String()
			if w.tailAlts == nil {
				w.tailAlts = map[*syntax.Scenario]map[string][]keptPath{}
			}
			if w.tailAlts[s] == nil {
				w.tailAlts[s] = map[string][]keptPath{}
			}
			w.tailAlts[s][kept.prefix] = append(w.tailAlts[s][kept.prefix], kept)
			if at, ok := w.tails[s][pb.String()]; ok {
				if betterTrace(st.trace, w.scenPaths[s][at].trace) {
					w.scenPaths[s][at] = kept
				}
			} else {
				w.tails[s][pb.String()] = len(w.scenPaths[s])
				w.scenPaths[s] = append(w.scenPaths[s], kept)
			}
		case !w.scenSeen[s][sig]:
			w.scenSeen[s][sig] = true
			w.scenPaths[s] = append(w.scenPaths[s], kept)
		}
	}
	if old, ok := w.scenTrace[s]; ok && !betterTrace(st.trace, old.trace) {
		return
	}
	best := keptPath{trace: w.keptTrace(st.trace), contAt: st.contAt}
	if st.tailAt > 0 && st.scen != nil {
		var pb strings.Builder
		for _, ev := range st.trace[:st.tailAt] {
			fmt.Fprintf(&pb, "%s|%s|%s|%s|%v\n", ev.kind, ev.from, ev.to, ev.label, ev.fail)
		}
		best.tailAt, best.prefix = st.tailAt, pb.String()
	}
	w.scenTrace[s] = best
}

// callのブロックを、受け取るブロックと、それ以外の文に分ける。
// policyの中のブロックも、そこに書いたものとして扱う。
func (m *Model) splitCall(c *syntax.Call, sc scope) (whens []*syntax.When, rest []syntax.Item) {
	for _, it := range c.Body {
		switch it := it.(type) {
		case *syntax.When:
			// when cancel は、結果の受け取りではない。キャンセルされたときに読むもので、cancelWhen で取り出す。
			if it.Outcome == "cancel" {
				continue
			}
			if it.Outcome != "" {
				whens = append(whens, it)
				continue
			}
			rest = append(rest, it)
		case *syntax.PolicyUse:
			if p := m.policy(it.Name, sc); p != nil {
				for _, pw := range p.Items {
					if pw, ok := pw.(*syntax.When); ok {
						whens = append(whens, pw)
					}
				}
			}
		default:
			rest = append(rest, it)
		}
	}
	return whens, rest
}

// 文の並びを、経路1本ずつに分けて探索する。kは、最後まで進んだときの続き。
// retは、resultかfailの文に到達したときの続き。
func (w *walker) walk(stmts []syntax.Item, i int, st pstate, fc fctx, fr *frame, k func(pstate), ret func(string, pstate)) {
	f := w.f
	for ; i < len(stmts); i++ {
		if w.aborted || f.aborted {
			return
		}
		// 待ったあとは、条件で選んだ given が指すレコードを、その時点の値で決め直す（condgiven.go）。決め直すのは、
		// レコードがあるかを読む分岐と create の前。create の途中（関連端を決める前）には、決め直さない
		if len(f.condGivens) > 0 && f.graph != nil && f.graph.resumed && f.readsExistence(stmts[i], fc) {
			if forks := f.graph.rebind(st.env, fc, st.pinned, false); forks != nil {
				for _, b := range forks {
					s := st
					s.env = b.env
					w.walk(stmts, i, s, b.fc, fr, k, ret)
				}
				return
			}
		}
		fc.known = st.known
		// 次の文から後の文脈（関連端の move と待ち）
		nfc := f.m.nextCtx(fc, stmts[i])
		switch it := stmts[i].(type) {
		case *syntax.Fresh:
			// given を、まだ何もしていない別のレコードに付け替える（2026-12-28）。同じ文の並びの残りと、そこから呼ぶ
			// process と entry は、別のレコードを読む。別のレコードの state は初期値だけを取り、事前条件のデータに入れない。
			// 状態遷移グラフ（onEnd がある）では、読み飛ばす。前のレコードのまま読むので、取りうる値は多めになる
			if w.onEnd == nil {
				fc = fc.freshen(it)
			}
		case *syntax.Given:
			if it.Mult == "*" {
				f.m.putSet(fc.sc, it)
				// 集合の一覧を読む値の条件の文は、集合の呼び名で言う。呼び名が言うレコードを持つ
				if i := slices.IndexFunc(f.m.starSets, func(s setOfRecords) bool { return s.given == it }); i >= 0 && it.Set != nil {
					if w.setKeys == nil {
						w.setKeys = map[string][]string{}
					}
					w.setKeys[it.Name] = w.setNames(f.m.starSets[i], fc)
				}
				st.env = f.bindSet(st.env, it.Name, fc)
				if w.tracing && w.splitMembers(stmts, i, st, fc, fr, k, ret) {
					return
				}
				continue
			}
			// 集合を結ぶときに、あとで書く given を指す条件の文を作る。文の主語に説明を使うので、先に覚える
			if len(f.m.starSets) > 0 {
				for _, later := range stmts[i+1:] {
					if g, ok := later.(*syntax.Given); ok && g.Text != "" {
						if w.givenText == nil {
							w.givenText = map[string]string{}
						}
						name := fc.norm(g.Name)
						w.givenText[name] = orName(st.named[namedKey(name, g)], g.Text)
					}
				}
			}
			if len(f.m.starSets) > 0 {
				f.m.putGiven(fc.sc, it)
				if e := fc.sc.givens[it.Name]; e != nil {
					st.known = addKnown(st.known, fc.inst(it.Name), e)
				}
				st.env = f.bindLaterGiven(st.env, it.Name, fc)
				if w.tracing && w.splitMembers(stmts, i, st, fc, fr, k, ret) {
					return
				}
			}
			// 主語の材料は、名前で引く。ほかのトリガーの同じ名前の given のものを残さない
			delete(w.relText, fc.norm(it.Name))
			delete(w.relKeys, fc.norm(it.Name))
			delete(w.condSubj, fc.norm(it.Name))
			delete(w.setKeys, it.Name)
			delete(w.createdNames, fc.norm(it.Name))
			if it.Created {
				if w.createdNames == nil {
					w.createdNames = map[string]bool{}
				}
				w.createdNames[fc.norm(it.Name)] = true
			}
			if it.Text != "" {
				if w.givenText == nil {
					w.givenText = map[string]string{}
				}
				// 同じ名前の given は同じレコードなので、経路で先に読んだ entry の説明で呼ぶ。entity が違えば別のレコード
				name := fc.norm(it.Name)
				key := namedKey(name, it)
				if st.named[key] == "" {
					named := maps.Clone(st.named)
					if named == nil {
						named = map[string]string{}
					}
					named[key] = it.Text
					st.named = named
				}
				w.givenText[name] = st.named[key]
			}
			if e, _ := f.m.givenEntity(it, fc.sc); e != nil && f.m.recordEntities[e] && f.m.relGivens[it] == nil {
				if w.givenEnts == nil {
					w.givenEnts = map[string]*syntax.Entity{}
				}
				w.givenEnts[fc.norm(it.Name)] = e
			}
			if rel := f.m.relGivens[it]; rel != nil {
				if w.relText == nil {
					w.relText, w.relKeys = map[string]*relGiven{}, map[string]string{}
				}
				// 説明を書いた given は、説明で呼ぶ
				if it.Text == "" {
					w.relText[fc.norm(it.Name)] = rel
				}
				path := []string{rel.base}
				for _, r := range rel.ends {
					path = append(path, r.decl.Name)
				}
				if key, v := f.key(path, fc); v != nil && v.ref != nil {
					w.relKeys[fc.norm(it.Name)] = key
				}
			}
			if len(f.m.refs) > 0 {
				f.subject = w.subject
			}
			f.m.putGiven(fc.sc, it)
			// 説明を書いた条件つきの given は、説明で呼ぶ
			if len(it.Where) > 0 && it.Text == "" {
				c := condSubject{entity: it.Type[len(it.Type)-1]}
				for _, cond := range it.Where {
					c.fields = append(c.fields, cond.Field)
					c.names = append(c.names, fc.norm(cond.Name))
					text := ""
					if f.m.refs[fc.sc.givens[it.Name]][cond.Field] == nil {
						ent := fc.sc.givens[it.Name]
						if given, item, dotted := strings.Cut(cond.Name, "."); dotted {
							text = w.subject(fc.norm(given)) + "の" + item
						} else if constant, ok := f.m.conditionConstText(f.m.owner[ent], ent, cond.Field, cond.Name); ok {
							text = constant
						} else {
							text = "「" + f.m.itemLabel(cond.Name) + "」"
						}
					}
					c.texts = append(c.texts, text)
				}
				if w.condSubj == nil {
					w.condSubj = map[string]condSubject{}
				}
				w.condSubj[fc.norm(it.Name)] = c
			}
			if rel := f.m.relGivens[it]; rel != nil {
				st.env = f.bindRelation(st.env, it.Name, rel, fc)
			}
			if len(it.Where) > 0 {
				// 状態のグラフの始めは、ほかの件への結び方があるので、ふつうは bindCondition が組み合わせを絞る。全部の件が
				// 埋まっていて、条件に合うレコードが無いときだけ、ノードに持たないレコードに結ぶ
				if f.graph != nil && !f.graph.resumed {
					f.noteCondition(it, fc)
					if forks := f.graph.rebind(st.env, fc, st.pinned, true); forks != nil {
						for _, b := range forks {
							s := st
							s.env = b.env
							w.walk(stmts, i, s, b.fc, fr, k, ret)
						}
						return
					}
				}
				st.env = f.bindCondition(st.env, it, fc)
			}
		case *syntax.Exists:
			before := st.env
			if it.Create != nil {
				f.checkCreateUnique(before, it, fc)
			}
			st.env = f.exists(st.env, it, fc)
			// 作るレコードは、トリガーの始めに決める。状態のグラフで、そのレコードがもう存在して空きが無い組み合わせは、
			// ノードに持たないレコードに向けて、残りの文を読む（overflow.go）
			if !it.Yes && f.graph != nil {
				full := st
				full.env = f.graph.noRoom(f.exists(before, &syntax.Exists{Node: it.Node, Given: it.Given, Yes: true}, fc), fc.sc.givens[it.Given])
				if len(full.env) > 0 {
					over := f.graph.overflowed(nfc, it.Given)
					full.env = f.exists(full.env, it, over)
					w.walk(stmts, i+1, full, over, fr, k, ret)
				}
			}
		case *syntax.Create:
			if c := f.m.createEach[it]; c != nil {
				st.env = f.createEach(st.env, c, fc)
				st.acted = true
				if w.tracing {
					st = st.traced(w, w.createEachEvent(c, fc))
				}
			}
		case *syntax.Delete:
			if set, ok := f.m.setDeletes[it]; ok {
				st.env = f.deleteSet(st.env, it, set, fc)
				st.acted = true
				if w.tracing {
					st = st.traced(w, w.setChangeEvent(set, "が全部削除される", true, fc))
				}
			} else if it.All && f.m.deleteAlls[it] != nil {
				st.env = f.deleteAll(st.env, it, fc)
				st.acted = true
				if w.tracing {
					label := w.subject(fc.norm(it.Target[0])) + "の" + it.Target[1] + "が全部削除される"
					ev := traceEvent{from: fc.sc.sys.Name, label: label, kind: "move"}
					ev.relw().cleared = fc.norm(it.Target[0]) + "." + it.Target[1]
					ev.relw().others = othersUnchanged(f.m.deleteAlls[it].target)
					ev.relw().remade = f.m.deleteAlls[it].target
					// どの件が消えるかは決まらないので、その entity の集合は、抜けた件が決まらないとする
					for _, set := range f.m.starSets {
						if set.entity == f.m.deleteAlls[it].target {
							ev.relw().from = append(ev.relw().from, set.given)
						}
					}
					st = st.traced(w, ev)
				}
			}
		case *syntax.Forget:
			st.env = f.forget(st.env, it, fc)
			st.acted = true
		case *syntax.SetChange:
			st.env = f.setChange(st.env, it, fc)
			st.acted = true
			if w.tracing {
				st = st.traced(w, w.setEvent(it, fc))
			}
		case *syntax.Move:
			if set, ok := f.m.setMoves[it]; ok {
				st.env = f.moveSet(st.env, it, set, fc)
				st.acted = true
				if w.tracing {
					rest := ""
					if d := findState(set.entity.Items, it.Target[1]); d != nil {
						to := it.To
						if i := valueIndex(d, it.To); i != absent {
							to = orName(describeOf(d.Values[i]), it.To)
						}
						rest = "の全部が" + to + "になる"
					} else if it.To == syntax.Null {
						rest = "の全部の" + it.Target[1] + "が無くなる"
					} else {
						rest = "の全部の" + it.Target[1] + "が" + w.subject(fc.norm(it.To)) + "になる"
					}
					st = st.traced(w, w.setChangeEvent(set, rest, false, fc))
				}
				continue
			}
			f.checkMoveUnique(st.env, it, fc)
			if f.graph != nil && f.movesUnique(it, fc) != nil {
				st.pinned = append(slices.Clip(st.pinned), fc.norm(it.Target[0]))
			}
			// 削除する件が集合に入っている組み合わせと、入っていない組み合わせは、経路を分けて読む
			var from []*syntax.Given
			if len(f.m.starSets) > 0 && it.To == syntax.ExistNo {
				groups := f.byMembership(st.env, it.Target[0], fc)
				if len(groups) > 1 {
					for _, group := range groups {
						s := st
						s.env = group.envs
						w.walk(stmts, i, s, fc, fr, k, ret)
					}
					return
				}
				if len(groups) == 1 {
					from = groups[0].from
				}
			}
			st.env = f.move(st.env, it, fc)
			st.acted = true

			// stateの変更は、検査のための内部のモデル。文書の流れには書かない。
			// 変更した先の値にshowがあれば、その時点で見えるものが変わるので、それを記録する。
			if w.tracing {
				ev := w.moveEvent(it, fc)
				if len(from) > 0 {
					ev.relw().from, ev.relw().record = from, fc.norm(it.Target[0])
				}
				st = st.traced(w, ev)
				if k, _ := f.key(it.Target, fc); k != "" && !contains(st.moved, k) {
					st.moved = append(st.moved[:len(st.moved):len(st.moved)], k)
				}
			}
			if _, v := f.key(it.Target, fc); v != nil {
				if idx := valueIndex(v.st, it.To); idx != absent {
					for _, x := range v.st.Values[idx].Items {
						switch x := x.(type) {
						case *syntax.Show:
							st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: x.Text, kind: "show", steady: true, state: v.st})
						case *syntax.Screen:
							// 変更した先の値が入れ子のscreenを持てば、そのscreenが表示される。
							st = st.traced(w, f.m.opened(fc.sc.sys, x.Name)...)
							st.shown = append(append([]string(nil), st.shown...), x.Name)
						}
					}
					// 値の中のstateの値（初期値か、move で決めた値）の show も見える
					inner := innerShows(v.st.Values[idx], it.Inits)
					for _, x := range inner {
						st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: x.text, kind: "show", steady: true, state: x.st})
					}
					// 入った値に見えるものが無ければ、同じ親の値の中の、ほかのstateのいまの値が見える（2026-12-28）
					// 画面のstateだけ（entity のstateには show が無い）
					if len(inner) == 0 && v.prefix == "" && !hasShow(v.st.Values[idx]) {
						shows, known := f.siblingShows(st.env, v)
						if !known {
							// 値の分からない兄弟がある（トリガーが読んでいない）。テスト仕様書は、手順の終わりの状態から
							// トリガーを実行し直した結果で、印のあいだを埋める（siblingExpect）。シーケンス図は、値の分かる兄弟の show だけを描く
							st = st.traced(w, traceEvent{from: fc.sc.sys.Name, kind: "siblings", state: v.st})
						}
						for _, x := range shows {
							st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: x.text, kind: "show", steady: true, state: x.st})
						}
						if !known {
							st = st.traced(w, traceEvent{from: fc.sc.sys.Name, kind: "siblings", label: "end", state: v.st})
						}
					}
				}
			}
		case *syntax.Show:
			st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: it.Text, kind: "show"})
		case *syntax.Ignore:
			// 操作を受けても、何も変えない。見えるものが変わらないことを、流れに書く。
			st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: "表示は変わらない", kind: "show"})
		case *syntax.Send:
			if len(it.Target) == 2 {
				st = st.traced(w, traceEvent{from: fc.sc.sys.Name, to: it.Target[0], label: f.m.remoteText(it.Target), kind: "send"}.at(it))
			}
		case *syntax.Never:
			return
		case *syntax.Go:
			st.env = f.goStmt(it, st.env, fc)
			st.went = it
			switch it.To {
			case "screen":
				// 遷移先の画面は、説明があれば、説明で書く。
				label := "画面「" + it.Screen + "」へ遷移する"
				if scr := fc.sc.sys.Screens[it.Screen]; scr != nil && scr.Def != nil {
					if text := describeIn(scr.Def.Items); text != "" {
						label = text + "へ遷移する"
					}
				}
				// 文を書いた場所は、E2Eテストで実行するシナリオの候補を選ぶときに、遷移を1つずつ数えるのに使う。
				st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: label, kind: "note", went: it}.at(it))
				// 遷移した先で、最初に見えるもの。screenの直下のshowと、stateの初期値のshow。
				for _, x := range initialShows(fc.sc.sys, it.Screen) {
					st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: x.text, kind: "show", steady: true, state: x.st})
				}
			case "back":
				label := backUnknown
				if it.Screen != "" {
					label = screenText(fc.sc.sys, it.Screen) + "へ戻る"
				}
				st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: label, kind: "note", went: it})
				if w.returnCase(st, fc, it, func(s pstate) { w.walk(stmts, i+1, s, nfc, fr, k, ret) }) {
					return
				}
			default:
				st = st.traced(w, traceEvent{from: fc.sc.sys.Name, label: "アプリを終了する", kind: "note", went: it})
			}
		case *syntax.Cancel:
			// 止めるトリガーの鍵（triggerKey）。cancel all は "*"。
			key := f.m.cancelTo[it]
			if it.All {
				key = "*"
			}
			st.cancel = append(st.cancel[:len(st.cancel):len(st.cancel)], key)
		case *syntax.Return:
			st.failed = it.Fail
			if it.Fail {
				st.failAt = it
			}
			ret(it.Name, st)
			return
		case *syntax.Tx:
			after := i + 1
			// 中で fail が起きると、中の遷移は起きなかったものとして読む。始まる時点の値を、隠したキーに写しておき、fail で戻す。
			// 状態のグラフでは、tx の中でほかのsystemを待つと、待っているノードができる。ノードは隠したキーも持つ。
			// 結果を受け取ってからの続きは、呼び出しの場所ごとに1つなので、キーの名前は、経路によらず tx の位置で決める
			keys := w.f.txKeys(it.Body, fc)
			tag := fmt.Sprintf("%s%d\x00", txPrefix, len(st.trace))
			if w.remote != nil {
				tag = txTag(it, st.env)
			}
			start := len(st.trace)
			st.env = w.f.txSave(st.env, keys, tag)
			w.walk(statements(it.Body), 0, st, fc, fr, func(s pstate) {
				s.env = w.f.txEnd(s.env, keys, tag, false)
				w.walk(stmts, after, s, nfc, fr, k, ret)
			}, func(name string, s pstate) {
				s.env = w.f.txEnd(s.env, keys, tag, s.failed)
				if s.failed {
					s.trace = dropOwnMoves(s.trace, start, fc.sc.sys.Name)
				}
				ret(name, s)
			})
			return
		case *syntax.When:
			if it.Cond == nil {
				continue
			}
			fork := forkAt(stmts, i, fc.sc)
			after := i + len(fork)
			nfc := nfc
			for _, wn := range fork {
				nfc = f.m.nextCtx(nfc, wn)
			}
			for _, wn := range fork {
				// 指す先が無いかもしれないレコードを読む組み合わせは、条件を満たさない。状態のグラフでは報告する
				in := st.env
				var at syntax.Item
				if f.graph != nil {
					at = wn
				}
				if len(f.m.refs) > 0 || len(f.m.existStates) > 0 {
					in = f.guardCond(in, at, wn.Cond, fc)
				}
				branch := f.filter(in, wn.Cond, fc)
				if len(branch) == 0 {
					continue
				}
				if isNeverBlock(wn.Body) {
					// トリガーの先頭のneverは、環境についての仮定。エッジを作らない。
					// トリガーの中でstateを変えたあとのneverに入るなら、furumospecの中の処理だけで、その組み合わせに入っている。
					if w.onNever != nil && st.acted {
						s := st
						s.env = branch
						w.onNever(wn, s)
					}
					continue
				}
				s := st
				s.env = branch
				if w.tracing {
					// and でつないだ条件は、条件ごとに1つずつ記録する。stateごとに、事前条件のデータの条件に直せる
					// （画面のstateの条件は、手順を導けたときに、手順が作る）
					for _, c := range andParts(wn.Cond) {
						// 経路で分かっているレコードが、どの組み合わせでも満たす集合の条件は、事前条件に書かない
						if f.knownSatisfies(s.env, c, fc) {
							continue
						}
						s = s.traced(w, w.givenEvent(c, fc))
					}
				}
				if a, ok := wn.Cond.(*syntax.Atom); ok {
					path := append([]string{fc.norm(a.Path[0])}, a.Path[1:]...)
					// usecaseが、このwhenの値の一部だけをcaseに書いている。値ごとに、経路を分ける。
					// 「確認 | 失敗」のwhenを、「確認」のcaseと「失敗」のcaseに分けて、別のscenarioにできる。
					if parts := w.caseSplit(s, a, strings.Join(path, ".")); len(parts) > 0 {
						for _, part := range parts {
							narrow := *a
							narrow.Values = part.values
							s2 := s
							s2.env = f.filter(branch, &narrow, fc)
							if len(s2.env) == 0 {
								continue
							}
							s2, done := w.partEvent(s2, wn, &narrow, part.c, fc, fork[0])
							if !done {
								w.walk(statements(wn.Body), 0, s2, fc, fr, func(s3 pstate) { w.walk(stmts, after, s3, nfc, fr, k, ret) }, ret)
							}
						}
						continue
					}
					var done bool
					if s, done = w.atomEvent(s, wn, a, fc, fork[0]); done {
						continue
					}
				} else if atoms, _ := andAtoms(wn.Cond); len(atoms) > 0 {
					// andでつないだ条件。stateの条件ごとに、いまの位置のcaseの対象に合うものから順に、分岐として読む。
					// 「甲 is はい and 乙 is 内」は、「甲 is はい」のcaseの中の「乙 is 内」のcaseにも、「乙 is 内」のcaseにも入る。
					// 値を2つ以上書いた条件を、caseが値ごとに書いていれば、1つだけの条件のwhenと同じく、値ごとに経路を分ける。
					// 分けたら、事前条件に出す条件の文（直前に置いた、条件を見た点）も、分けた値の文にする。
					gi := len(s.trace) - 1
					var step func(s pstate, atoms []*syntax.Atom, cond syntax.Expr)
					step = func(s pstate, atoms []*syntax.Atom, cond syntax.Expr) {
						i := w.atomFor(s, atoms, fc)
						if i < 0 {
							w.walk(statements(wn.Body), 0, s, fc, fr, func(s2 pstate) { w.walk(stmts, after, s2, nfc, fr, k, ret) }, ret)
							return
						}
						a := atoms[i]
						rest := append(atoms[:i:i], atoms[i+1:]...)
						path := append([]string{fc.norm(a.Path[0])}, a.Path[1:]...)
						if parts := w.caseSplit(s, a, strings.Join(path, ".")); len(parts) > 0 {
							for _, part := range parts {
								narrow := *a
								narrow.Values = part.values
								s2 := s
								s2.env = f.filter(s.env, &narrow, fc)
								if len(s2.env) == 0 {
									continue
								}
								c2 := replaceAtom(cond, a, &narrow)
								if w.tracing && gi >= 0 {
									s2.trace = append([]traceEvent(nil), s2.trace...)
									s2.trace[gi].label = w.condText(c2, fc)
								}
								if s2, done := w.partEvent(s2, wn, &narrow, part.c, fc, fork[0]); !done {
									step(s2, rest, c2)
								}
							}
							return
						}
						if s, done := w.atomEvent(s, wn, a, fc, fork[0]); !done {
							step(s, rest, cond)
						}
					}
					step(s, atoms, wn.Cond)
					continue
				}
				w.walk(statements(wn.Body), 0, s, fc, fr, func(s2 pstate) { w.walk(stmts, after, s2, nfc, fr, k, ret) }, ret)
			}
			return
		case *syntax.Call:
			after := i + 1
			w.call(it, st, fc, fr, func(s pstate) { w.walk(stmts, after, s, nfc, fr, k, ret) }, ret)
			return
		}
		fc.sc = nfc.sc
	}
	k(st)
}

// stateの条件1つを、分岐を1つ通ったこととして、usecaseに照合する。
func (w *walker) atomEvent(s pstate, wn *syntax.When, a *syntax.Atom, fc fctx, at *syntax.When) (pstate, bool) {
	path := append([]string{fc.norm(a.Path[0])}, a.Path[1:]...)
	value := strings.Join(a.Values, " | ")
	if identity(a, fc.sc) {
		value = fc.norm(a.Values[0]) + "と同じレコード"
		if a.Not {
			value = fc.norm(a.Values[0]) + "とは別のレコード"
		}
	}
	text, missing := w.describeCond(a, fc)
	w.missingDesc, w.curSys, w.curQuant, w.curAt = missing, fc.sc.sys.Name, a.Quant, at
	// 存在するかの条件の文は、主語を含むので、頭に持ち主を付けない
	exist := len(path) == 2 && path[1] == syntax.ExistState && len(a.Values) == 1
	if exist {
		text = existText(w.subject(path[0]), (a.Values[0] == syntax.ExistYes) != a.Not)
	}
	if w.tracing && !exist {
		w.curOwner = w.condOwner(path, fc)
		defer func() { w.curOwner = "" }()
	}
	return w.event(s, wn, nil, strings.Join(path, "."), value, text, func(c *syntax.Case) bool {
		return c.Cond.Quant == a.Quant && c.Cond.Not == a.Not && (sameChoice(c.Cond, a) || coversChoice(c.Cond, a))
	})
}

// 条件のstateの持ち主を言う、文の頭（traceEvent.owner）。givenのentityのstateなら「（givenの説明）は、」、画面のstateなら
// 「（そのstateを持つ画面の説明）で、」。どちらでもなければ""。
func (w *walker) condOwner(path []string, fc fctx) string {
	if fc.sc.sys == nil {
		return ""
	}
	if len(path) >= 2 {
		if w.relText[path[0]] != nil {
			return w.subject(path[0]) + "は"
		}
		text, ok := w.givenText[path[0]]
		if !ok {
			// 画面のgiven。トリガーの中のgivenは、読んだときに givenText に入る
			for _, scr := range fc.sc.sys.chain(fc.sc.screen) {
				for _, g := range scr.Givens {
					if g.Name == path[0] {
						text, ok = g.Text, true
					}
				}
			}
		}
		if !ok {
			return ""
		}
		if text == "" {
			text = "「" + path[0] + "」"
		}
		return text + "は"
	}
	for _, scr := range fc.sc.sys.chain(fc.sc.screen) {
		if scr.States[path[0]] != nil {
			return screenText(fc.sc.sys, scr.Def.Name) + "で"
		}
	}
	return ""
}

// stateの条件の値の一部（narrow）を、それを書いたcase（cがnilなら、どのcaseにも無い値）に照合する。
func (w *walker) partEvent(s pstate, wn *syntax.When, narrow *syntax.Atom, c *syntax.Case, fc fctx, at *syntax.When) (pstate, bool) {
	path := append([]string{fc.norm(narrow.Path[0])}, narrow.Path[1:]...)
	text, missing := w.describeCond(narrow, fc)
	w.missingDesc, w.curSys, w.curQuant, w.curAt = missing, fc.sc.sys.Name, narrow.Quant, at
	if w.tracing {
		w.curOwner = w.condOwner(path, fc)
		defer func() { w.curOwner = "" }()
	}
	return w.event(s, wn, nil, strings.Join(path, "."), strings.Join(narrow.Values, " | "), text, func(c2 *syntax.Case) bool { return c != nil && c2 == c })
}

// 条件の中のoldを、newに置き換えた条件を返す。もとの条件は変えない。
func replaceAtom(e syntax.Expr, old, new *syntax.Atom) syntax.Expr {
	switch e := e.(type) {
	case *syntax.Atom:
		if e == old {
			return new
		}
	case *syntax.Binary:
		return &syntax.Binary{Kind: e.Kind, Left: replaceAtom(e.Left, old, new), Right: replaceAtom(e.Right, old, new)}
	}
	return e
}

// andでつないだ条件を、stateの条件に分ける。andでつないでいなければ、atomsは空。
// orとimpliesでつないだ部分は分けられない。その中のstateの条件は、joinedに入る。
func andAtoms(e syntax.Expr) (atoms, joined []*syntax.Atom) {
	b, ok := e.(*syntax.Binary)
	if !ok {
		return nil, nil
	}
	var leaf func(e syntax.Expr, inAnd bool)
	leaf = func(e syntax.Expr, inAnd bool) {
		switch e := e.(type) {
		case *syntax.Atom:
			if inAnd {
				atoms = append(atoms, e)
			} else {
				joined = append(joined, e)
			}
		case *syntax.Binary:
			leaf(e.Left, inAnd && e.Kind == "and")
			leaf(e.Right, inAnd && e.Kind == "and")
		}
	}
	leaf(b, true)
	if b.Kind != "and" {
		atoms = nil
	}
	return atoms, joined
}

// atomsのうち、usecaseのいまの位置のcaseが対象にするstateの条件を返す。無ければ-1。
func (w *walker) atomFor(st pstate, atoms []*syntax.Atom, fc fctx) int {
	p := normPos(st.pos)
	if p == nil || p == deadPos {
		return -1
	}
	fork, _ := caseFork(p)
	if len(fork) == 0 || fork[0].Cond == nil {
		return -1
	}
	subject := strings.Join(fork[0].Cond.Path, ".")
	for i, a := range atoms {
		if strings.Join(append([]string{fc.norm(a.Path[0])}, a.Path[1:]...), ".") == subject {
			return i
		}
	}
	// あとに並べたcaseの並びが聞く条件
	for i, a := range atoms {
		if w.laterFork(st, p, strings.Join(append([]string{fc.norm(a.Path[0])}, a.Path[1:]...), ".")) != nil {
			return i
		}
	}
	return -1
}

// caseの条件が、whenの条件と同じ分岐先を参照しているかどうかを返す。
// manyについての条件は、値の並びが同じとき。そうでなければ、caseの値が、whenの値に含まれるとき。
// caseの値が、whenの値を全部含むか。別々のwhenで受けた値を、caseの | で1つのテストにまとめる（呼び出しの結果の名前と同じ）。
// 否定と件数の条件は、値の集合で比べられないので、含めない。
func coversChoice(c, w *syntax.Atom) bool {
	if c.Not || c.Quant != "" || w.Not || w.Quant != "" {
		return false
	}
	for _, v := range w.Values {
		if !contains(c.Values, v) {
			return false
		}
	}
	return true
}

func sameChoice(c, w *syntax.Atom) bool {
	for _, v := range c.Values {
		if !contains(w.Values, v) {
			return false
		}
	}
	return c.Quant == "" || len(c.Values) == len(w.Values)
}

func (w *walker) call(c *syntax.Call, st pstate, fc fctx, fr *frame, next func(pstate), ret func(string, pstate)) {
	f := w.f
	if c.Self {
		if st.selfN++; fr == nil || st.selfN > maxSelf {
			return
		}
		w.walk(statements(fr.p.Body), 0, st, fr.fc, fr, fr.k, fr.ret)
		return
	}
	whens, rest := f.m.splitCall(c, fc.sc)
	if len(f.m.refs) > 0 && len(c.Target) == 2 && !c.Inline {
		fc.sc = fc.sc.waited()
	}
	target := strings.Join(c.Target, ".")
	var dec *syntax.Decision
	if len(c.Target) == 1 && !c.Inline {
		if dec = fc.sc.sys.decisionFor(c.Target[0], fc.sc.screen); dec != nil {
			// decisionの結果は、usecaseと値の層で「system.名前」と書く。名前1つのprocessの結果と取り違えない。
			target = fc.sc.sys.Name + "." + c.Target[0]
		}
	}
	if w.points != nil && len(whens) > 0 {
		file, line := c.Pos()
		key := fmt.Sprintf("%s\x00%s\x00%d", target, file, line)
		if w.callOrder == nil {
			w.callOrder = map[string][]string{}
		}
		if w.callOrder[key] == nil {
			for _, wn := range whens {
				w.callOrder[key] = append(w.callOrder[key], wn.Name)
			}
		}
	}
	// 結果を1つ受け取ったあとを読む。
	remote := len(c.Target) == 2 && !c.Inline
	inlined, direct := false, false // 呼び出し先のentryの中を読んでいる。entryの中を読まずに返ってきた結果を扱っている
	applied := false                // entryが結果まで動いたあとに返ってきた、maybe appliedのfailを扱っている
	outcome := func(name string, s pstate) {
		if remote && w.tracing && !inlined {
			// 呼び出し先がentryなら、その結果を返す経路を1本、あいだに挟む。
			s = s.traced(w, f.m.entryTrace(c.Target, name)...)
			s = s.traced(w, w.operationMoves(c, name, fc)...)
		}
		var wn *syntax.When
		for _, x := range whens {
			if x.Name == name {
				wn = x
			}
		}
		if remote {
			s = s.traced(w, traceEvent{from: c.Target[0], to: fc.sc.sys.Name, label: name, kind: "return", fail: wn != nil && wn.Outcome == "fail", direct: direct, applied: applied})
		}
		if wn == nil {
			next(s)
			return
		}
		w.curSys, w.curQuant, w.curAt = fc.sc.sys.Name, "", c
		// 呼び出し先の中のstateの条件だけで着いた結果に書いたneverは、stateの組み合わせのneverと同じに報告する
		if w.onNever != nil && s.byState && s.acted && isNeverBlock(wn.Body) {
			w.onNever(wn, s)
		}
		s.byState = false
		if c.Inline && w.tracing {
			// インラインの処理の結果は、要求の中身や、その場の事情で決まる。テストでは、準備するものにあたる。
			// resultが1つだけの処理が、そのresultを返したときは、書かない。
			others := 0
			for _, x := range whens {
				if x != wn && x.Outcome == "result" {
					others++
				}
			}
			if wn.Outcome != "result" || others > 0 {
				s = s.traced(w, traceEvent{from: fc.sc.sys.Name, to: "call\x00" + target, label: pathCond{subject: target, value: name, call: true}.sentence(), kind: "given"})
			}
		}
		if w.tracing && w.scenSeen != nil && isNeverBlock(wn.Body) {
			// 「ここではこの結果を返さない」と書いた。結果を受け取ったところまでの経路を覚える。usecase の case に合うかは問わない
			for _, it := range wn.Body {
				if nv, ok := it.(*syntax.Never); ok {
					w.neverEnds = append(w.neverEnds, neverEnd{nv: nv, target: target, result: name, p: keptPath{trace: w.keptTrace(s.trace), origin: w.origins(s), vars: w.f.vars}})
				}
			}
		}
		s, done := w.event(s, wn, whens, target, name, "", func(cs *syntax.Case) bool { return contains(cs.Cond.Values, name) })

		if done {
			return
		}
		w.walk(statements(wn.Body), 0, s, fc, fr, func(s2 pstate) {
			if wn.Outcome == "fail" {
				// when failのブロックが終わると、トリガーが終わる。画面が自分で始めた処理（do）なら、その do が終わり、
				// 同じ画面のほかの do へ続く（2026-12-27）。前は経路を終えていたので、表示した時点で始まった2つの do の、
				// 先の do が失敗すると、あとの do の表示が期待結果から抜け、scenario に着かない経路として警告していた
				if w.doEnd != nil && fc.sc.sys.Name == w.doSys {
					w.doEnd(s2)
					return
				}
				w.end(s2)
				return
			}
			next(s2)
		}, ret)
	}
	each := func(s pstate) {
		if len(whens) == 0 {
			next(s)
			return
		}
		for _, wn := range whens {
			outcome(wn.Name, s)
		}
	}
	switch {
	case c.Inline:
		w.walk(statements(rest), 0, st, fc, fr, func(s pstate) { each(s.unsure()) }, ret)
	case dec != nil:
		// 宣言した結果ごとに分かれる。矢印は置かない。値の層が、どの結果になったかを読む記録を1つ置く。
		for _, it := range dec.Items {
			if o, ok := it.(*syntax.Outcome); ok {
				outcome(o.Name, st.unsure().traced(w, traceEvent{from: fc.sc.sys.Name, kind: "decision", callee: c.Target[0], label: o.Name, fail: o.Fail}))
			}
		}
	case len(c.Target) == 1:
		p, def := f.findProcess(c.Target[0], fc.sc)
		if st.depth++; p == nil || st.depth > 30 {
			next(st)
			return
		}
		_, line := c.Pos()
		st.path += fmt.Sprintf("/%d", line)
		callee, opaque := st.callee, st.opaque
		back := func(s pstate) pstate {
			s.callee, s.opaque = callee, opaque || callee && s.opaque
			return s
		}
		nfr := &frame{p: p, fc: f.processCtx(p, def, c.Args, fc), k: func(s pstate) { next(back(s)) }, ret: func(name string, s pstate) {
			byState := s.callee && !s.opaque
			s = back(s)
			s.byState = byState
			outcome(name, s)
		}}
		st.callee, st.opaque = callee || neverOnResult(whens), false
		w.walk(statements(p.Body), 0, st, nfr.fc, nfr, nfr.k, nfr.ret)
	case len(c.Target) == 2:
		sys := f.m.Systems[c.Target[0]]
		inlined = w.inline && w.remote == nil && sys != nil && sys.Entries[c.Target[1]] != nil && st.depth < 30
		st = st.traced(w, traceEvent{from: fc.sc.sys.Name, to: c.Target[0], label: f.m.remoteText(c.Target), kind: "call", entry: inlined, callee: c.Target[1], results: f.m.resultCount(c, fc.sc)}.at(c))
		if w.remote == nil {
			var finish func(pstate, func(pstate))
			// 呼び出し元が待つのをやめても、entryは処理を最後まで続ける。返す結果は捨てる。
			// stateを変えないentryは、処理を終えても、処理をしていない場合と同じ。読まない（結果の数だけ経路が分かれる）
			if inlined && f.m.entryWrites(sys.Entries[c.Target[1]]) {
				finish = func(s pstate, k func(pstate)) {
					body, efc, s := w.enterEntry(c, sys, s, fc)
					s.depth++
					done := func(s2 pstate) {
						s2.failed = false
						s2.depth--
						k(s2)
					}
					w.walk(statements(body), 0, s, efc, nil, done, func(name string, s2 pstate) {
						fail := false
						for _, wn := range whens {
							if wn.Name == name {
								fail = wn.Outcome == "fail"
							}
						}
						done(s2.traced(w, traceEvent{from: c.Target[0], to: fc.sc.sys.Name, label: name, kind: "return", fail: fail, cancelled: true}))
					})
				}
			}
			w.cancelCase(c, st, fc, finish)
		}
		if w.remote != nil && sys != nil {
			w.remote(c, sys, st, fc, whens, outcome, next)
			return
		}
		if inlined {
			// 呼び出し先のentryの中を、続けて読む。entryが結果を返したら、呼び出した側の、その結果のブロックへ進む。
			body, efc, st := w.enterEntry(c, sys, st, fc)
			// shapeのfailは、entryの中からは返らない。呼び出しそのものについてのfail。
			// not appliedなら、entryは動いていない。maybe appliedなら、動いていない場合と、どれかの結果まで動いた場合がある。
			maybe := f.m.maybeFails(sys)
			var shapeFails []string
			if shape := f.m.Shapes[sys.Shape]; shape != nil {
				for _, it := range shape.Items {
					if sf, ok := it.(*syntax.ShapeFail); ok {
						shapeFails = append(shapeFails, sf.Name)
					}
				}
			}
			handled := func(name string) bool {
				for _, wn := range whens {
					if wn.Name == name {
						return true
					}
				}
				return false
			}
			// 先に、呼び出しが届かなかった場合を読む。そのあとで、entryの中を読む。
			for _, name := range shapeFails {
				if handled(name) {
					direct = true
					outcome(name, st)
					direct = false
				}
			}
			st.depth++
			back := func(name string, s pstate) {
				s.failed = false
				s.depth--
				if name == "" {
					next(s)
					return
				}
				outcome(name, s)
				// stateを変えないentryは、処理をしたあとで応答が届かなくても、処理をしていない場合と同じ。読まない。
				if !f.m.entryWrites(sys.Entries[c.Target[1]]) {
					return
				}
				for _, mf := range shapeFails {
					if maybe[mf] && handled(mf) {
						applied = true
						outcome(mf, s)
						applied = false
					}
				}
			}
			w.walk(statements(body), 0, st, efc, nil, func(s pstate) { back("", s) }, back)
			return
		}
		if sys == nil || sys.Operations[c.Target[1]] == nil {
			each(st)
			return
		}
		plain, branch := f.operation(sys, sys.Operations[c.Target[1]], c, st.env, fc)
		st = st.unsure()
		if len(whens) == 0 {
			st.env = plain
			// 受け取るブロックが無いcall。resultが1つなら、その名前で返ってくる。
			label := ""
			for _, it := range sys.Operations[c.Target[1]].Items {
				if o, ok := it.(*syntax.Outcome); ok && !o.Fail {
					label = o.Name
				}
			}
			if w.tracing {
				st = st.traced(w, w.operationMoves(c, label, fc)...)
			}
			next(st.traced(w, traceEvent{from: c.Target[0], to: fc.sc.sys.Name, label: label, kind: "return"}))
			return
		}
		for _, wn := range whens {
			s := st
			if s.env = branch(wn.Name); len(s.env) > 0 {
				outcome(wn.Name, s)
			}
		}
	default:
		each(st)
	}
}

// 呼び出しの結果を受けるwhenに、neverがあるか。無ければ、呼び出し先の中の分岐を覚えない（覚えると、
// 状態遷移グラフの待っているノードが、分岐の通り方で分かれる）
func neverOnResult(whens []*syntax.When) bool {
	return slices.ContainsFunc(whens, func(wn *syntax.When) bool { return isNeverBlock(wn.Body) })
}

// stateの条件で決まらない分岐を通った。呼び出し先の中を読んでいるときだけ覚える。
func (s pstate) unsure() pstate {
	s.opaque = s.opaque || s.callee
	return s
}

// 呼び出し先のentryの中を読む準備。entryの本体と、文脈と、entryに入ったことを記録した経路を返す。
func (w *walker) enterEntry(c *syntax.Call, sys *System, st pstate, fc fctx) ([]syntax.Item, fctx, pstate) {
	f := w.f
	target := strings.Join(c.Target, ".")
	body, _, sc, _ := f.m.trigger(c.Target)
	efc := fctx{sc: sc, alias: map[string]string{}}
	// 引数は、呼び出した側の1件。
	for i, prm := range sys.Entries[c.Target[1]].Params {
		if i < len(c.Args) {
			efc.alias[prm.Name] = fc.norm(c.Args[i])
			// fresh の文で付け替えた引数は、付け替えた先の、まだ何もしていない別のレコード
			if inst := fc.inst(c.Args[i]); isFreshKey(inst) {
				efc.alias[prm.Name] = inst
			}
		}
	}
	// entryのgivenは、その呼び出しに関わる1件。1本の経路の中のentryどうしは、名前が同じなら同じレコード。
	// 呼び出した側の範囲に同じ名前があれば別のレコードなので、名前を分ける（引数で渡したレコードは、aliasで同じになる）。
	// 1本の経路で、同じentryを2回呼び出したときも、別のレコードとして読む。同じレコードかどうかは、furumospecから決まらない。
	// 同じレコードに決めると、2回目の呼び出しが、1回目と同じ結果にしかならず、通れるはずの経路が無くなる。
	times := 1
	for _, name := range st.entered {
		if name == target {
			times++
		}
	}
	st.entered = append(st.entered[:len(st.entered):len(st.entered)], target)
	for _, it := range body {
		g, ok := it.(*syntax.Given)
		if !ok {
			continue
		}
		name := g.Name
		if fc.sc.givens[g.Name] != nil {
			name = sys.Name + "の" + name
		}
		if times > 1 {
			name = fmt.Sprintf("%s（%d回目）", name, times)
		}
		if name != g.Name {
			efc.alias[g.Name] = name
		}
	}
	return body, efc, st
}

// fromが参照するトリガーを返す。見つからないことは、名前の解決が報告している。
func (m *Model) trigger(path []string) (body []syntax.Item, while syntax.Expr, sc scope, ok bool) {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 2 {
		return nil, nil, sc, false
	}
	last := path[len(path)-1]
	sc = scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}, sets: map[string]setOfRecords{}, absent: map[string]bool{}}
	var t syntax.Item
	if len(path) == 2 {
		if e := sys.Entries[last]; e != nil {
			for _, p := range e.Params {
				if ent, _ := m.entityQuiet(p.Type, sc); ent != nil {
					sc.givens[p.Name] = ent
				}
			}
			return e.Body, nil, sc, true
		}
		t = sys.Triggers[last]
	} else if scr := sys.Screens[path[len(path)-2]]; scr != nil {
		sc, _ = m.screenScopeQuiet(sys, scr)
		t = scr.Triggers[last]
	}
	switch t := t.(type) {
	case *syntax.On:
		return t.Body, nil, sc, true
	case *syntax.Do:
		return t.Body, t.While, sc, true
	}
	return nil, nil, sc, false
}

// usecaseのcaseとscenarioを、トリガーの経路に照合する。
func (m *Model) checkUsecase(u *syntax.Usecase) {
	if u.By != "" && m.Actors[u.By] == nil {
		m.errf(u, "usecase %q's by %q is not an actor. the primary actor of a usecase is an actor", u.Name, u.By)
	}
	m.checkScenarioNames(u.Items, map[string]*syntax.Scenario{})
	// ユースケースのトリガーを集める。ブロックを持つfromは、1つのusecaseに複数書ける。ブロックを持たないfromは、1つだけ。
	var froms []*syntax.From
	blocks, rest := 0, 0
	for _, it := range u.Items {
		switch it := it.(type) {
		case *syntax.From:
			froms = append(froms, it)
			if it.HasBlock {
				blocks++
			}
		case *syntax.Case, *syntax.Scenario:
			rest++
		}
	}
	switch {
	case len(froms) == 0:
		m.errf(u, "usecase %q has no from. write the trigger to start from", u.Name)
	case blocks == 0 && len(froms) > 1:
		m.errf(froms[1], "usecase %q has two froms. to write multiple triggers, make a block per trigger with \"from trigger { ... }\"", u.Name)
	case blocks > 0 && (blocks < len(froms) || rest > 0):
		m.errf(u, "usecase %q mixes a from with a block and a from without one. write every case and scenario inside a from block", u.Name)
	case blocks == 0:
		m.checkFrom(u, froms[0], u.Items)
	default:
		for _, fr := range froms {
			for _, it := range fr.Items {
				if inner, ok := it.(*syntax.From); ok {
					m.errf(inner, "a from cannot be written inside a from block")
				}
			}
			m.checkFrom(u, fr, fr.Items)
		}
	}
}

// ユースケースのトリガー1つについて、caseとscenarioを、トリガーの経路に照合する。itemsは、そのトリガーについてのcaseとscenario。
func (m *Model) checkFrom(u *syntax.Usecase, from *syntax.From, items []syntax.Item) {
	body, while, sc, ok := m.trigger(from.Path)
	if !ok {
		return
	}
	// usecaseは、アクターの操作か、ほかのsystemからの呼び出しから始まる。systemが自分で始める処理は、トリガーに書けない。
	// テスト仕様書の手順には、テストをする人の操作を書く。自分で始まる処理は、それを始めさせる操作から書く。
	if m.isDo(from.Path) {
		m.errf(from, "from %q is a do, which the system starts by itself. write the actor\x27s on that leads to it. the paths continue into the do", strings.Join(from.Path, "."))
		return
	}
	w := &walker{
		subjects:    map[string]bool{},
		caseHits:    map[*syntax.Case]int{},
		scenHits:    map[*syntax.Scenario]int{},
		loose:       map[string]bool{},
		tracing:     true,
		scenTrace:   map[*syntax.Scenario]keptPath{},
		scenPaths:   map[*syntax.Scenario][]keptPath{},
		scenSeen:    map[*syntax.Scenario]map[string]bool{},
		points:      map[string]*covPoint{},
		undescribed: map[*syntax.Value]bool{},
		leaveHits:   map[*syntax.Value]bool{},
		leaveByHit:  map[string]bool{},
		cancelHits:  map[*syntax.Call]bool{},
		restHits:    map[*syntax.Case][]restReturn{},
	}
	// 流れの最初の行。トリガーを起こす。doは、systemが自分で起こす。
	sysName, trigName := from.Path[0], orName(describeIn(body), from.Path[len(from.Path)-1])
	by := m.triggerBy(from.Path)
	first := []traceEvent{{from: by, to: sysName, label: trigName, kind: "call"}}
	if by == "" {
		// doは、systemが自分で始める。screenを表示した時点で始まるdoなら、そのscreenを表示させたactorの操作を、最初に置く。
		// 表示したあとの、別の時点で始まるdoには、置かない。30秒ごとに繰り返す処理が、これにあたる。
		first = []traceEvent{{from: sysName, label: trigName, kind: "self"}}
		if m.startsOnOpen(sc, while) {
			first = append(m.originOf(from.Path), first...)
		}
	}
	// 同じentityのgivenが複数あれば、同じレコードにする組み合わせごとに、経路を探索する。
	parts, _ := m.partitions(body, sc)
	aborted := false
	for _, same := range parts {
		facts := newFlowFacts()
		f := &flow{m: m, vars: map[string]*fvar{}, quiet: 1, facts: &facts, origins: true, qualify: m.screenStateKeys()}
		fc := fctx{sc: sc, alias: map[string]string{}, same: same}
		w.f, w.inline, w.same = f, true, same
		st := pstate{env: f.start(sc, while, fc), pos: &ucPos{items: items}, trace: first}
		if s := scenarioAt(st.pos); s != nil {
			// 分岐を1つも聞かないusecase。全部の経路が、このscenarioに入る。
			w.scenHits[s]++
			st.scen, st.pos = s, nil
		}
		w.walk(statements(body), 0, st, fc, nil, func(s pstate) { m.continueDo(w, s, fc, 0) }, func(name string, s pstate) {
			// entryが結果を返す。
			w.end(s.traced(w, traceEvent{from: sysName, to: by, label: name, kind: "return", fail: s.failed}))
		})
		aborted = aborted || f.aborted
	}
	// 表示を見るactor。トリガーを起こしたactorか、そのscreenを操作するactor。
	viewer := by
	if u.By != "" {
		viewer = u.By // usecaseの主役
	} else if m.Actors[viewer] == nil {
		viewer = m.viewerOf(sc)
	}
	m.checkStopCases(from, items)
	m.keepSequences(u, from, items, w, sysName, viewer)
	m.keepCoverage(u, from, items, w)
	for _, ne := range w.neverEnds {
		ne.u, ne.from = u, from
		m.neverEnds = append(m.neverEnds, ne)
	}
	if m.leaveCovered == nil {
		m.leaveCovered, m.cancelCovered = map[*syntax.Value]bool{}, map[*syntax.Call]bool{}
	}
	for v := range w.leaveHits {
		m.leaveCovered[v] = true
	}
	if m.leaveByCovered == nil {
		m.leaveByCovered = map[string]bool{}
	}
	for name := range w.leaveByHit {
		m.leaveByCovered[name] = true
	}
	for c := range w.cancelHits {
		m.cancelCovered[c] = true
	}
	if w.aborted || aborted {
		m.notef(u, "there are too many paths, so the check for usecase %q was skipped", u.Name)
		return
	}
	// 経路の途中でcaseに無い分岐先に入ると、その先は読まない。条件が経路に現れるかどうかは、
	// トリガーの文を全部読んで決める。
	m.collectSubjects(body, sc, map[*syntax.Process]bool{}, w.subjects)
	m.reportUsecase(u, items, w, true)
	if len(w.loose) > 0 {
		m.notef(u, "usecase %q has a path that ends without reaching a scenario%s", u.Name, example(w.loose))
	}
	for v := range w.undescribed {
		if path, _ := v.Pos(); path == "" {
			continue // furumo が作った値（関連端の値、state を持たない many の件）。文は関係の言い方で書く
		}
		if !m.undescribed[v] {
			m.undescribed[v] = true
			m.notef(v, "value %q appears in a condition of a usecase's case. it has no describe, so the state's name appears as is in the document generated from the furumospec", v.Name)
		}
	}
}

// 経路の途中で、screenが表示された。いまの組み合わせに、そのscreenのstateを初期値で足して、条件に合うものを返す。
// 組み合わせを作り直さない。作り直すと、ここまでに見たデータの条件と、事前条件のデータが、失われる。
func (m *Model) enterScreen(f *flow, cur envSet, sc scope, while syntax.Expr, same map[string]string) envSet {
	out := envSet{}
	for _, e := range cur {
		for _, scr := range sc.sys.chain(sc.screen) {
			for sl := scr.In; sl.State != nil; sl = f.m.nest[sl.State] {
				key, _ := f.register("", sl.State, false)
				e = e.with(key, valueIndex(sl.State, sl.Value))
			}
		}
		if sc.screen != nil && sc.screen.Def != nil {
			for _, it := range sc.screen.Def.Items {
				if sd, ok := it.(*syntax.State); ok && len(sd.Values) > 0 {
					key, _ := f.register("", sd, false)
					e = e.with(key, 0)
				}
			}
		}
		out.add(e)
	}
	if while != nil {
		out = f.filter(out, while, fctx{sc: sc, alias: map[string]string{}, same: same})
	}
	return out
}

// パスが指すトリガーが、doかどうか。
func (m *Model) isDo(path []string) bool {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 2 {
		return false
	}
	triggers := sys.Triggers
	if len(path) > 2 {
		scr := sys.Screens[path[len(path)-2]]
		if scr == nil {
			return false
		}
		triggers = scr.Triggers
	}
	_, ok := triggers[path[len(path)-1]].(*syntax.Do)
	return ok
}

// アクターの操作が終わったあとに、画面が自分で始める処理へ、経路を続ける。
//
// usecaseのfromには、アクターの操作を書く。画面を表示させる操作のあとには、表示した画面が自分で始める処理（do）が続く。
// usecaseが、その処理の中の分岐を聞いていることがある。「起動して、空きの読み込みが成功した場合」が、これにあたる。
// scenarioに到達していても、続ける（続き）。続きの中の分岐では、テストケースを分けない（keepTrace）。
//
// 続ける先は2通り。goで遷移した先の画面の、表示した時点で始まるdo。
// 同じ画面のstateを変えた結果、条件が成り立つようになったdo。読み込み直す操作が、これにあたる。
func (m *Model) continueDo(w *walker, st pstate, fc fctx, depth int) {
	// scenarioに到達したあとも、画面が自分で始める処理まで読む（続き）。遷移した先で読み込んだあとの表示が、
	// テスト仕様書の期待結果に載る。前は、到達したら終えていたので、期待結果が「読み込み中と表示される」で切れていた（2026-12-24）。
	// 続きの中の分岐では、テストケースを分けない。失敗の少ない経路を1つ載せる（keepTrace、pickTail）。
	// 別の画面から戻る経路は、戻った画面の処理を、上限に関わらず1回読む。
	if st.back == nil {
		if depth >= maxDo || st.pos == deadPos {
			w.end(st)
			return
		}
		if st.scen == nil {
			s := scenarioAt(st.pos)
			if s == nil && normPos(st.pos) == nil {
				w.end(st)
				return
			}
			if s != nil {
				if !w.tracing {
					w.end(st)
					return
				}
				w.scenHits[s]++
				w.covered(st, s)
				st.scen, st.pos = s, nil
			}
		}
	}
	sys := fc.sc.sys
	type next struct {
		do  *syntax.Do
		sc  scope
		env envSet
	}
	var nexts []next
	opened := false // 画面を表示した時点で始まるdo（遷移した先、表示した入れ子の画面）
	if st.back != nil {
		for _, sname := range sortedKeys(sys.Screens) {
			scr := sys.Screens[sname]
			if sys.topOf(scr) != st.back {
				continue
			}
			// 表示されていない入れ子の画面（隣のタブ）の do は、起きない。caseに書いた画面と、その外側と内側の画面だけ。
			if st.backScr != nil && !related(sys, scr, st.backScr) {
				continue
			}
			ssc, _ := m.screenScopeQuiet(sys, scr)
			for _, name := range sortedKeys(scr.Triggers) {
				if do, ok := scr.Triggers[name].(*syntax.Do); ok && do.While != nil {
					if env := w.f.filter(st.env, do.While, fctx{sc: ssc, alias: map[string]string{}, same: fc.same}); len(env) > 0 {
						nexts = append(nexts, next{do, ssc, env})
					}
				}
			}
		}
	} else if g := st.went; g != nil {
		opened = true
		// 遷移先の画面と、その画面のstateの初期値が表示する入れ子の画面（タブ）の、表示した時点で始まるdo。
		// 前は、遷移先の画面の直下のdoだけを続けていた。ホームへ遷移すると、初期値の探すのタブが開いて読み込みを始めるが、
		// その読み込みの結果を、usecaseのcaseに書けなかった（2026-12-24）。
		if g.To == "screen" && sys.Screens[g.Screen] != nil {
			for _, name := range initialScreens(sys, g.Screen) {
				scr := sys.Screens[name]
				sc, _ := m.screenScopeQuiet(sys, scr)
				for _, tn := range sortedKeys(scr.Triggers) {
					if do, ok := scr.Triggers[tn].(*syntax.Do); ok && m.startsOnOpen(sc, do.While) {
						nexts = append(nexts, next{do, sc, m.enterScreen(w.f, st.env, sc, do.While, fc.same)})
					}
				}
			}
		}
	} else if len(st.shown) > 0 {
		opened = true
		// stateを変えて表示した入れ子のscreenと、その初期値が表示する入れ子のscreenの、表示した時点で始まるdo。
		var shown []string
		for _, name := range st.shown {
			for _, n := range initialScreens(sys, name) {
				if !contains(shown, n) {
					shown = append(shown, n)
				}
			}
		}
		for _, name := range shown {
			scr := sys.Screens[name]
			if scr == nil {
				continue
			}
			sc, _ := m.screenScopeQuiet(sys, scr)
			for _, tn := range sortedKeys(scr.Triggers) {
				if do, ok := scr.Triggers[tn].(*syntax.Do); ok && m.startsOnOpen(sc, do.While) {
					nexts = append(nexts, next{do, sc, m.enterScreen(w.f, st.env, sc, do.While, fc.same)})
				}
			}
		}
	} else if fc.sc.screen != nil && st.acted {
		// 条件が成り立つようになったdoだけ。経路が変えたstateを、条件が読むもの。経路が変えていないstateだけを読む条件は、
		// トリガーの前から成り立っていたなら、doはトリガーの前に始まっている（2026-12-26）。前は、経路が見ていない画面の
		// stateをどの値でもよいものとして読み、関係の無い読み込みのdoが、トリガーの続きに入った
		moved := map[string]bool{}
		for _, k := range st.moved {
			moved[k] = true
		}
		for _, scr := range sys.chain(fc.sc.screen) {
			for _, name := range sortedKeys(scr.Triggers) {
				if do, ok := scr.Triggers[name].(*syntax.Do); ok && do.While != nil {
					if !w.f.readsAny(do.While, fc, moved) {
						continue
					}
					if env := w.f.filter(st.env, do.While, fc); len(env) > 0 {
						nexts = append(nexts, next{do, fc.sc, env})
					}
				}
			}
		}
	}
	if len(nexts) == 0 {
		w.end(st)
		return
	}
	// 表示した時点で始まるdoは、どれも始まる。1つ目が終わったあとの続きで、残りのdoの条件を、成り立つようになったものとして読む
	var openKeys []string
	if opened {
		for _, n := range nexts {
			openKeys = append(openKeys, w.f.readKeys(n.do.While, fctx{sc: n.sc, alias: map[string]string{}, same: fc.same})...)
		}
	}
	for _, n := range nexts {
		s := st
		for _, k := range openKeys {
			if !contains(s.moved, k) {
				s.moved = append(s.moved[:len(s.moved):len(s.moved)], k)
			}
		}
		if (st.back != nil || st.scen != nil) && s.tailAt == 0 {
			s.tailAt = len(s.trace)
		}
		if st.back == nil && st.scen != nil && s.contAt == 0 {
			s.contAt = len(s.trace)
		}
		s.env, s.went, s.acted, s.shown, s.back = n.env, nil, false, nil, nil
		s = s.traced(w, traceEvent{from: sys.Name, label: orName(describeIn(n.do.Body), n.do.Name), kind: "self"})
		fc2 := fctx{sc: n.sc, alias: map[string]string{}, same: fc.same}
		cont := func(s2 pstate) { m.continueDo(w, s2, fc2, depth+1) }
		savedEnd, savedSys := w.doEnd, w.doSys
		w.doEnd, w.doSys = cont, sys.Name
		w.walk(statements(n.do.Body), 0, s, fc2, nil, cont, func(string, pstate) {})
		w.doEnd, w.doSys = savedEnd, savedSys
	}
}

// 条件が読むstateのキー。
func (f *flow) readKeys(e syntax.Expr, fc fctx) []string {
	var out []string
	var walk func(e syntax.Expr)
	walk = func(e syntax.Expr) {
		switch e := e.(type) {
		case *syntax.Atom:
			if k, _ := f.key(e.Path, fc); k != "" {
				out = append(out, k)
			}
		case *syntax.Binary:
			walk(e.Left)
			walk(e.Right)
		}
	}
	walk(e)
	return out
}

// 条件が、keysのstateを1つでも読むか。stateを読まない条件（値の比較だけ）は、読むものとする。
func (f *flow) readsAny(e syntax.Expr, fc fctx, keys map[string]bool) bool {
	found, atoms := false, 0
	var walk func(e syntax.Expr)
	walk = func(e syntax.Expr) {
		switch e := e.(type) {
		case *syntax.Atom:
			atoms++
			if k, _ := f.key(e.Path, fc); k != "" && keys[k] {
				found = true
			}
		case *syntax.Binary:
			walk(e.Left)
			walk(e.Right)
		default:
			atoms++
			found = true
		}
	}
	walk(e)
	return found || atoms == 0
}

// 経路の集合から、最も短いものを例として文にする。
func example(set map[string]bool) string {
	keys := sortedKeys(set)
	short := keys[0]
	for _, k := range keys {
		if len(k) < len(short) {
			short = k
		}
	}
	switch {
	case short == "" && len(keys) == 1:
		return ""
	case short == "":
		return fmt.Sprintf(". there are %d such paths", len(keys))
	case len(keys) == 1:
		return ". case so far: " + short
	}
	return fmt.Sprintf(". there are %d such paths. example: %s", len(keys), short)
}

// collectSubjectsが、orでつないだwhenの中にだけ現れるstateに付ける接頭辞。caseには書けないが、エラーの文で、書き直し方を言う。
const joinedKey = "\x00or "

// トリガーの中の、caseに書ける条件を集める。
// whenのstateと、結果を受け取るcallの名前。呼んでいるprocessの中も含める。
// orでつないだwhenの中のstateは、joinedKeyを付けて入れる。
func (m *Model) collectSubjects(items []syntax.Item, sc scope, seen map[*syntax.Process]bool, out map[string]bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.When:
			if a, ok := it.Cond.(*syntax.Atom); ok {
				out[strings.Join(a.Path, ".")] = true
			}
			atoms, joined := andAtoms(it.Cond)
			for _, a := range atoms {
				out[strings.Join(a.Path, ".")] = true
			}
			for _, a := range joined {
				out[joinedKey+strings.Join(a.Path, ".")] = true
			}
			m.collectSubjects(it.Body, sc, seen, out)
		case *syntax.Tx:
			m.collectSubjects(it.Body, sc, seen, out)
		case *syntax.Call:
			whens, rest := m.splitCall(it, sc)
			if len(whens) > 0 {
				if len(it.Target) == 1 && !it.Inline && sc.sys.decisionFor(it.Target[0], sc.screen) != nil {
					out[sc.sys.Name+"."+it.Target[0]] = true
				} else {
					out[strings.Join(it.Target, ".")] = true
				}
			}
			m.collectSubjects(rest, sc, seen, out)
			for _, wn := range whens {
				m.collectSubjects(wn.Body, sc, seen, out)
			}
			if len(it.Target) != 1 || it.Inline || it.Self {
				continue
			}
			f := &flow{m: m}
			if p, def := f.findProcess(it.Target[0], sc); p != nil && !seen[p] {
				seen[p] = true
				psc := sc
				psc.screen = def
				m.collectSubjects(p.Body, psc, seen, out)
			}
		}
	}
}

// 名前1つのdecisionを持つsystemの名前。無ければ""。
func (m *Model) decisionNamed(name string) string {
	if strings.Contains(name, ".") {
		return ""
	}
	for _, sname := range sortedKeys(m.Systems) {
		if m.Systems[sname].Decisions[name] != nil {
			return sname
		}
	}
	return ""
}

// orでつないだwhenを、caseが分けられないことを言う文。
const orHint = ", which a case cannot split. rewrite it with whens that each check one state, nesting one inside another"

// 一致する経路の無いcaseとscenarioを報告する。
// 外側のcaseに経路が無ければ、内側は報告しない。
func (m *Model) reportUsecase(u *syntax.Usecase, items []syntax.Item, w *walker, live bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Case:
			hit := w.caseHits[it] > 0
			if it.LeaveRest {
				if live && !hit {
					m.notef(it, "\"case leave rest\" takes no path. the other cases already take every value with leave to that a screen is left in and comes back")
				}
				m.reportUsecase(u, it.Items, w, live && hit)
				continue
			}
			subject := strings.Join(it.Cond.Path, ".")
			switch {
			case !live:
			case !w.subjects[subject] && m.decisionNamed(subject) != "":
				m.errf(it, "%q is a decision. a case names its result with the system's name, as in \"case %s.%s is …\"", subject, m.decisionNamed(subject), subject)
			case !w.subjects[subject] && w.subjects[joinedKey+subject]:
				m.errf(it, "%q is checked on this trigger's path only in a when joined with or%s", subject, orHint)
			case !w.subjects[subject]:
				if name, ok := strings.CutSuffix(subject, "."+syntax.ExistState); ok {
					m.errf(it, "no when on this trigger's path asks whether %q is null. a case can only name a condition from a when on the path%s", name, m.entityWhileHint(subject))
				} else {
					m.errf(it, "%q is not on this trigger's path. a case can only name a state from a when on the path, or the name a call receives as its result%s", subject, m.entityWhileHint(subject))
				}
			case !hit && w.subjects[joinedKey+subject]:
				m.errf(it, "no path matches this case. no path beyond the cases so far takes the branch where %q is %q. it is also checked in a when joined with or%s", subject, strings.Join(it.Cond.Values, " | "), orHint)
			case !hit:
				m.errf(it, "no path matches this case. no path beyond the cases so far takes the branch where %q is %q%s", subject, strings.Join(it.Cond.Values, " | "), unlistedHint(items, it, w))
			}
			m.reportUsecase(u, it.Items, w, live && hit)
		case *syntax.Scenario:
			if live && w.scenHits[it] == 0 && it.Untested {
				m.errf(it, "no path reaches this untested")
			} else if live && w.scenHits[it] == 0 {
				m.errf(it, "no path reaches scenario %q", it.Name)
			}
		}
	}
}

// 前に書いたcaseの並びが、別の条件を聞いていて、経路がそのcaseに無い値で終わったときの、直し方。
func unlistedHint(items []syntax.Item, at *syntax.Case, w *walker) string {
	for _, it := range items {
		if it == syntax.Item(at) {
			break
		}
		c, ok := it.(*syntax.Case)
		if !ok || c.Cond == nil || samePath(c.Cond.Path, at.Cond.Path) {
			continue
		}
		if value, ok := w.unlisted[c]; ok {
			subject := strings.Join(c.Cond.Path, ".")
			return fmt.Sprintf(". an earlier case asks %q, and a path where %q is %q enters no case. add a case for that value, or write this case before it", subject, subject, value)
		}
	}
	return ""
}

// トリガーを起こすものを返す。onとentryは、byの発生元。doは、systemが自分で起こすので""。
func (m *Model) triggerBy(path []string) string {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 2 {
		return ""
	}
	last := path[len(path)-1]
	var t syntax.Item
	if len(path) == 2 {
		if e := sys.Entries[last]; e != nil {
			return e.By
		}
		t = sys.Triggers[last]
	} else if scr := sys.Screens[path[len(path)-2]]; scr != nil {
		t = scr.Triggers[last]
	}
	if on, ok := t.(*syntax.On); ok {
		return on.By
	}
	return ""
}

// scenarioごとの経路。シナリオごとの流れの文書を作るのに使う。
type sequence struct {
	usecase *syntax.Usecase
	scen    *syntax.Scenario
	path    keptPath
	all     []keptPath // このscenarioに流れ込む経路の全部。同じ中身のものは、1本にまとめてある
	paths   int        // このscenarioに流れ込む経路の数
	system  string     // ユースケースのトリガーがあるsystem
	viewer  string     // 表示を見るactor。いなければ""
	from    *syntax.From
	trigger string // ユースケースのトリガーを、文書に出す言い方にしたもの
	// 入れ子の setup を展開した手順の、指したシナリオ。自分の setup を行わない経路でテストケースを作る。
	// bareBlock は、経路を選ぶ e2e のブロックの番号（1から。0なら選ばない）
	bare      bool
	bareBlock int
}

// usecaseのscenarioを、furumospecに書いた順に、経路と一緒に覚える。
func (m *Model) keepSequences(u *syntax.Usecase, from *syntax.From, items []syntax.Item, w *walker, system, viewer string) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Case:
			m.keepSequences(u, from, it.Items, w, system, viewer)
		case *syntax.Scenario:
			if it.Untested {
				// シナリオテストにしないと決めた場合。文書には出さない。経路は、coverage が untested を引くためにだけ残す
				if kept, ok := w.scenTrace[it]; ok {
					m.untestedSeqs = append(m.untestedSeqs, sequence{usecase: u, scen: it, path: kept, all: w.scenPaths[it], from: from})
				}
				continue
			}
			if kept, ok := w.scenTrace[it]; ok {
				paths := w.scenPaths[it]
				if alts := w.tailAlts[it]; alts != nil {
					paths = append([]keptPath(nil), paths...)
					for i := range paths {
						paths[i].alts = alts[paths[i].prefix]
					}
					kept.alts = alts[kept.prefix]
				}
				body, _, _, _ := m.trigger(from.Path)
				if len(kept.trace) > 0 && m.Actors[kept.trace[0].from] != nil && !m.shows(kept.trace) && !m.cancelsWithWhen(from.Path) {
					m.notef(it, "scenario %q starts from an operation by actor %q and ends without showing the actor anything. write what is visible with show", it.Name, kept.trace[0].from)
				}
				m.seqs = append(m.seqs, sequence{u, it, kept, paths, len(w.scenPaths[it]), system, viewer, from, orName(describeIn(body), from.Path[len(from.Path)-1]), false, 0})
			}
		}
	}
}

// 呼び出したentryが、その結果を返す経路を1本、探して返す。シーケンス図で、呼び出しと結果のあいだに挟む。
// entryの中の分岐は、返ってくる結果から決まる。同じ結果を返す経路が複数あれば、最も短いものを返す。
func (m *Model) entryTrace(target []string, name string) []traceEvent {
	sys := m.Systems[target[0]]
	if sys == nil || sys.Entries[target[1]] == nil {
		return nil
	}
	key := strings.Join(target, ".") + ">" + name
	if trace, ok := m.entryTraces[key]; ok {
		return trace
	}
	if m.entryTraces == nil {
		m.entryTraces = map[string][]traceEvent{}
	}
	m.entryTraces[key] = nil // 呼び出しが循環しているときに、止める
	u := m.byEntry[sys.Entries[target[1]]]
	if u == nil {
		return nil
	}
	facts := newFlowFacts()
	f := &flow{m: m, vars: map[string]*fvar{}, quiet: 1, facts: &facts}
	w := &walker{
		f:         f,
		subjects:  map[string]bool{},
		caseHits:  map[*syntax.Case]int{},
		scenHits:  map[*syntax.Scenario]int{},
		loose:     map[string]bool{},
		tracing:   true,
		scenTrace: map[*syntax.Scenario]keptPath{},
	}
	fc := fctx{sc: u.sc, alias: map[string]string{}}
	var best []traceEvent
	found := false
	w.walk(statements(u.body), 0, pstate{env: f.start(u.sc, nil, fc)}, fc, nil, func(pstate) {}, func(got string, s pstate) {
		if got == name && (!found || betterTrace(s.trace, best)) {
			best, found = s.trace, true
		}
	})
	// 呼び出したentryの中で起きたこと、と分かるようにする。
	best = append([]traceEvent(nil), best...)
	for i := range best {
		best[i].inner = true
	}
	m.entryTraces[key] = best
	return best
}

// 呼び出したoperationが、その結果を返すときに行うmoveを返す。
func (w *walker) operationMoves(c *syntax.Call, name string, fc fctx) []traceEvent {
	sys := w.f.m.Systems[c.Target[0]]
	if sys == nil || sys.Operations[c.Target[1]] == nil {
		return nil
	}
	octx, outcomes, _, _ := w.f.opInfo(sys, sys.Operations[c.Target[1]], c, fc)
	o := outcomes[name]
	if o == nil {
		return nil
	}
	var out []traceEvent
	for _, st := range statements(o.Body) {
		if mv, ok := st.(*syntax.Move); ok {
			out = append(out, w.moveEvent(mv, octx))
		}
	}
	return out
}

// stateの変更1つを、経路の記録にする。文は、シナリオテスト仕様書に、期待する状態の変更として書く。
// screenのstateの変更は、文を""にする。利用者に見えるのは、変更した先の値のshowのほう。
func (w *walker) moveEvent(mv *syntax.Move, fc fctx) traceEvent {
	ev := traceEvent{from: fc.sc.sys.Name, kind: "move"}
	key, v := w.f.key(mv.Target, fc)
	if v != nil && v.prefix == "" && !v.many {
		// 画面のstate。組み合わせのキーは持たせない（事前条件と事後条件に出ない）
		ev.state, ev.moved, ev.inits = v.st, mv.To, mv.Inits
		return ev
	}
	if v == nil || v.prefix == "" {
		return ev
	}
	ev.key, ev.many, ev.moved, ev.inits = key, v.many, mv.To, mv.Inits
	if len(mv.Fields) > 0 {
		ev.relw().fields = mv.Fields
	}
	if v.st.Name == syntax.ExistState {
		ev.label = w.subject(fc.norm(mv.Target[0])) + "が作成される"
		if mv.To == syntax.ExistNo {
			ev.label = w.subject(fc.norm(mv.Target[0])) + "が削除される"
		}
		return ev
	}
	if v.ref != nil {
		ev.relw().changed = v.ref
		if path := canonPath(mv.Target, fc.sc); len(path) == 2 {
			ev.relw().changeOwner = path[0]
			if mv.To != syntax.Null {
				ev.relw().changeItem = mv.To
			}
			switch {
			case len(mv.From) == 1 && mv.From[0] == syntax.Null:
			case len(mv.From) == 1 && fc.sc.givens[mv.From[0]] != nil:
				ev.relw().changeFrom = mv.From[0]
			default:
				ev.relw().changeFrom = "?"
			}
		}
		// 作成で結ぶ関連端のうち、主語の条件に含まれるものは、「（主語）が作成される」の行が言っている
		if len(mv.Target) == 2 && mv.Created && w.condSubj[fc.norm(mv.Target[0])].has(mv.Target[1]) {
			return ev
		}
		if to := w.f.refIndex(v, refValue(mv.To, fc), fc); to != absent {
			ev.label = refMoveText(v, to)
		}
		return ev
	}
	from := "「" + strings.Join(mv.From, "」か「") + "」"
	// manyの子の変更は、値のdescribeが全部あれば、describeで書く（「仮の明細の全部が確定した明細になる」）。
	// 事前条件の件数の言い方と同じく、furumospecの名前を出さない
	if v.many && v.st != nil {
		desc := func(name string) string {
			if idx := valueIndex(v.st, name); idx != absent {
				return describeOf(v.st.Values[idx])
			}
			return ""
		}
		var froms []string
		ok := desc(mv.To) != ""
		for _, f := range mv.From {
			d := desc(f)
			ok = ok && d != ""
			froms = append(froms, d)
		}
		if ok {
			to, fs := desc(mv.To), strings.Join(froms, "か")
			switch {
			case mv.All:
				ev.label = fs + "の全部が" + to + "になる"
			case len(mv.From) == 0:
				ev.label = to + "が1件増える"
			default:
				ev.label = fs + "の1件が" + to + "になる"
			}
			return ev
		}
	}
	switch {
	case v.many && mv.All:
		ev.label = "状態「" + key + "」が" + from + "のものが全部「" + mv.To + "」になる"
	case v.many && len(mv.From) == 0:
		ev.label = "状態「" + key + "」が「" + mv.To + "」のものが1件増える"
	case v.many:
		ev.label = "状態「" + key + "」が" + from + "のものの1件が「" + mv.To + "」になる"
	default:
		ev.label = "状態「" + key + "」が「" + mv.To + "」になる"
		if idx := valueIndex(v.st, mv.To); idx != absent {
			ev.label = orName(describeOf(v.st.Values[idx]), ev.label)
		}
	}
	return ev
}

// 経路が通った条件を、経路の記録にする。文は、シナリオテスト仕様書に、前提として書く。
func (w *walker) givenEvent(e syntax.Expr, fc fctx) traceEvent {
	ev := traceEvent{from: fc.sc.sys.Name, kind: "given", label: w.condText(e, fc)}
	// stateについての条件は、keyを入れる。1つのstateに決まらなければ"*"。
	// シナリオテスト仕様書は、stateについての条件を、事前条件のデータの条件に直して書く。
	ev.key = "*"
	if a, ok := e.(*syntax.Atom); ok {
		if _, isSet := w.f.m.setAtoms[a]; isSet {
			ev.relw().set = a
			ev.relw().names = w.setNames(w.f.m.setAtoms[a], fc)
			if (a.Quant == "any" || a.Quant == "none") && len(a.Path) == 1 && len(a.Values) == 0 {
				ev.relw().countSubject, _ = w.f.m.setSubject(w.f.m.setAtoms[a], func(name string) string { return w.subject(fc.norm(name)) })
			}
			return ev
		}
	}
	if a, ok := e.(*syntax.Atom); ok && len(a.Path) == 2 && a.Quant != "" && fc.sc.givens[a.Path[0]] != nil && w.setCondText(a, fc) != "" {
		ev.relw().names = w.namesOf(fc.norm(a.Path[0]), nil)
		// 含むかの条件は、含むレコードも呼び名で言う。「AかB」の文は、どちらも必ず言うことにはならない
		if len(a.Values) == 1 {
			ev.relw().names = w.namesOf(fc.norm(a.Values[0]), ev.relw().names)
		}
	}
	if a, ok := e.(*syntax.Atom); ok && identity(a, fc.sc) {
		ev.key, ev.to = "", "same\x00"+pairKey(a)
		if !a.Not {
			ev.relw().same = [2]string{a.Path[0], a.Values[0]}
		}
	} else if ok {
		// 関係をたどった先と given の「is」（キー.端末 is 指定）も、2つが同じレコードだという条件
		if len(a.Path) > 1 && len(a.Values) == 1 && !a.Not && a.Quant == "" && fc.sc.givens[a.Values[0]] != nil {
			name := strings.Join(a.Path, ".")
			if names := w.f.m.relGivenNames(name); len(names) == 1 {
				name = names[0]
			}
			ev.relw().same = [2]string{name, a.Values[0]}
		}
		if len(a.Path) > 1 && a.Not && a.Quant == "" && len(a.Values) == 1 && fc.sc.givens[a.Values[0]] != nil {
			ev.relw().differ = [2]string{strings.Join(a.Path, "."), a.Values[0]}
		}
		if len(a.Path) > 1 && a.Not && a.Quant == "" && len(a.Values) == 1 && a.Values[0] == syntax.Null {
			ev.relw().linked = strings.Join(a.Path, ".")
		}
		if len(a.Path) > 1 && !a.Not && a.Quant == "" && len(a.Values) == 1 && a.Values[0] == syntax.Null {
			ev.relw().unlinked = strings.Join(a.Path, ".")
		}
		if len(a.Path) > 1 && (a.Quant == "none" && len(a.Values) == 0 || a.Quant == "any" && !a.Not) {
			ev.relw().sized, ev.relw().nonEmpty = strings.Join(a.Path, "."), a.Quant == "any"
			if a.Quant == "any" && len(a.Values) == 1 && fc.sc.givens[a.Values[0]] != nil {
				ev.relw().member = a.Values[0]
			}
		}
		if len(a.Path) > 1 && (a.Quant == "none" && !a.Not || a.Quant == "any" && a.Not) && len(a.Values) == 1 && fc.sc.givens[a.Values[0]] != nil {
			ev.relw().excluded = [2]string{strings.Join(a.Path, "."), a.Values[0]}
		}
		if len(a.Path) > 1 && a.Quant == "all" && !a.Not && len(a.Values) == 1 && fc.sc.givens[a.Values[0]] != nil {
			ev.relw().sized, ev.relw().member, ev.relw().memberAll = strings.Join(a.Path, "."), a.Values[0], true
		}
		var v *fvar
		if ev.key, v = w.f.key(a.Path, fc); v != nil {
			ev.many = v.many
			ev.always = !v.many && a.Quant == "" && !a.Not && len(a.Values) == len(v.st.Values)
			if !v.many && a.Quant == "" && !a.Not && len(a.Values) > 1 {
				ev.gvals, ev.gstate = a.Values, v.st
				ev.gsubject = strings.Join(append([]string{fc.norm(a.Path[0])}, a.Path[1:]...), ".")
			}
		}
	}
	return ev
}

// 条件を、人が読む文にする。値のdescribeがあれば、その文で書く。
func (w *walker) condText(e syntax.Expr, fc fctx) string {
	return w.condTextIn(e, fc, false)
}

// 状態の条件の文を、句点で切ってつなぐ語。文頭の接続詞のあとには読点を打たない（読点の9つのルールのどれにも当たらない。2026-12-29）。
const (
	condOr  = "。または"
	condAnd = "。かつ"
)

// inAndは、andでつないだ条件の片方であること。値を2つ以上書いた条件の、値ごとの説明の文を「か、」でつなぎ、
// 「。または」でつながない。「甲である。かつ丙が一。または丙が二」は、どこまでがandの片方か読めない。
func (w *walker) condTextIn(e syntax.Expr, fc fctx, inAnd bool) string {
	switch e := e.(type) {
	case *syntax.Atom:
		join := condOr
		if inAnd {
			join = "か、"
		}
		if len(e.Path) == 2 && e.Path[1] == syntax.ExistState && len(e.Values) == 1 {
			return existText(w.subject(fc.norm(e.Path[0])), (e.Values[0] == syntax.ExistYes) != e.Not)
		}
		if t := w.setCondText(e, fc); t != "" {
			return t
		}
		if _, v := w.f.key(e.Path, fc); v != nil && v.ref != nil {
			return refValuesText(v, refCondSet(v, e, fc))
		}
		if text, _ := w.describeCondJoin(e, fc, join); text != "" {
			return text
		}
		subject := strings.Join(append([]string{fc.norm(e.Path[0])}, e.Path[1:]...), ".")
		if identity(e, fc.sc) {
			// givenの説明があれば、説明で書く。前は、furumospecの名前（「前のいつもの」が「届け先」とは別のレコード）が、
			// テスト仕様書の事前条件にそのまま出た（2026-12-24、ネットショップのE2Eテストの仕様書を読んで見つかった）。
			subj, other := w.subject(fc.norm(e.Path[0])), w.subject(fc.norm(e.Values[0]))
			if e.Not {
				return subj + "が" + other + "とは別のレコード"
			}
			return subj + "が" + other + "と同じレコード"
		}
		return pathCond{subject: subject, value: strings.Join(e.Values, " | "), quant: e.Quant}.sentence()
	case *syntax.Binary:
		sep := condAnd
		if e.Kind == "or" {
			sep = condOr
		}
		return w.condTextIn(e.Left, fc, e.Kind == "and") + sep + w.condTextIn(e.Right, fc, e.Kind == "and")
	}
	return ""
}

// stateの値の説明を返す。describeが無ければ""。
func describeOf(v *syntax.Value) string { return describeIn(v.Items) }

// ブロックに書いた説明を返す。describeが無ければ""。
func describeIn(items []syntax.Item) string {
	for _, it := range items {
		if d, ok := it.(*syntax.Describe); ok {
			return d.Text
		}
	}
	return ""
}

// 説明があれば説明を、無ければ名前を返す。文書に出す言い方。
func orName(text, name string) string {
	if text != "" {
		return text
	}
	return name
}

// systemを、文書に出す言い方にする。actorの名前は、そのまま返す。
func (m *Model) partyText(name string) string {
	if sys := m.Systems[name]; sys != nil {
		return orName(sys.Describe, name)
	}
	return name
}

// 「system.名前」で呼び出すentryかoperationを、文書に出す言い方にする。
func (m *Model) remoteText(target []string) string {
	if sys := m.Systems[target[0]]; sys != nil && len(target) == 2 {
		if e := sys.Entries[target[1]]; e != nil {
			return orName(describeIn(e.Body), target[1])
		}
		if op := sys.Operations[target[1]]; op != nil {
			return orName(describeIn(op.Items), target[1])
		}
	}
	return target[len(target)-1]
}

// stateについての条件を、値のdescribeから、人が読む文にする。describeの無い値があれば""を返す。
// 2つ目の戻り値は、describeの無い値。usecaseがその条件を聞いていたときに、警告する。
// manyの値のdescribeは、「出庫済みの商品」のような、名詞の形で書いてある。件数の言い方を足して、文にする。
func (w *walker) describeCond(a *syntax.Atom, fc fctx) (string, []*syntax.Value) {
	return w.describeCondJoin(a, fc, condOr)
}

// joinは、manyでない条件の、値ごとの説明の文をつなぐ語。
func (w *walker) describeCondJoin(a *syntax.Atom, fc fctx, join string) (string, []*syntax.Value) {
	if identity(a, fc.sc) {
		return "", nil
	}
	_, v := w.f.key(a.Path, fc)
	if v == nil {
		return "", nil
	}
	var texts []string
	var missing []*syntax.Value
	for _, name := range a.Values {
		idx := valueIndex(v.st, name)
		if idx == absent {
			return "", nil
		}
		if text := describeOf(v.st.Values[idx]); text != "" {
			texts = append(texts, text)
		} else {
			missing = append(missing, v.st.Values[idx])
		}
	}
	if len(missing) > 0 {
		return "", missing
	}
	if !v.many {
		return strings.Join(texts, join), nil
	}
	what := strings.Join(texts, "か、")
	switch a.Quant {
	case "none":
		return what + "が1件も無い", nil
	case "any":
		return what + "が1件以上ある", nil
	}
	return "全部が" + what, nil
}

// doのトリガーから始まるusecaseについて、そのscreenを表示させる、actorのトリガーを探す。
// 流れのトリガーを、利用者の操作にするために使う。
//
// 入れ子のscreenは、親のstateが、そのscreenを含む値に遷移したときに表示される。その遷移を起こすトリガーを探す。
// トップレベルのscreenは、goで表示される。見つからなければ、親のscreenについて、同じことを探す。
func (m *Model) originOf(path []string) []traceEvent {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 {
		return nil
	}
	byLabel := map[string]*unit{}
	for _, u := range m.units {
		byLabel[u.label] = u
	}
	for scr := sys.Screens[path[len(path)-2]]; scr != nil; scr = sys.Screens[scr.Parent] {
		labels := map[string]bool{}
		if scr.In.State != nil {
			for pair, set := range m.flow.trans[scr.In.State] {
				if pair[1] == scr.In.Value {
					for label := range set {
						labels[label] = true
					}
				}
			}
		}
		for nav := range m.flow.navs {
			if nav.sys == sys && nav.stmt.To == "screen" && sys.Screens[nav.stmt.Screen] == scr {
				labels[nav.trigger] = true
			}
		}
		// actorが起こすトリガーだけを残す。actorごとに、トリガーの名前をまとめる。
		names := map[string][]string{}
		for _, label := range sortedKeys(labels) {
			u := byLabel[label]
			if u == nil {
				continue
			}
			if on, ok := u.at.(*syntax.On); ok && m.Actors[on.By] != nil {
				names[on.By] = append(names[on.By], orName(describeIn(u.body), u.name))
			}
		}
		if len(names) == 0 {
			continue
		}
		actor := sortedKeys(names)[0]
		// 画面を表示させる操作が複数あれば、「A」か「B」と書く。1つなら、そのまま書く。
		label := names[actor][0]
		if len(names[actor]) > 1 {
			label = "「" + strings.Join(names[actor], "」か「") + "」"
		}
		return []traceEvent{{from: actor, to: sys.Name, label: label, kind: "call"}}
	}
	return nil
}

// doの条件が、screenを表示した時点で成り立つかどうかを返す。screenのstateが初期値のときに、条件が成り立つかを見る。
func (m *Model) startsOnOpen(sc scope, while syntax.Expr) bool {
	if while == nil {
		return true
	}
	facts := newFlowFacts()
	f := &flow{m: m, vars: map[string]*fvar{}, quiet: 1, initial: true, facts: &facts}
	return len(f.start(sc, while, fctx{sc: sc, alias: map[string]string{}})) > 0
}

// そのscreenを操作するactorを返す。systemが自分で始める処理の結果を、誰が見るのかを決めるのに使う。
// トリガーのあるscreenと親のscreenのonのうち、actorが起こすものを探す。無ければ、systemのほかのscreenとonを探す。
func (m *Model) viewerOf(sc scope) string {
	find := func(triggers map[string]syntax.Item) string {
		for _, name := range sortedKeys(triggers) {
			if on, ok := triggers[name].(*syntax.On); ok && m.Actors[on.By] != nil {
				return on.By
			}
		}
		return ""
	}
	for _, scr := range sc.sys.chain(sc.screen) {
		if by := find(scr.Triggers); by != "" {
			return by
		}
	}
	if sc.screen == nil {
		return ""
	}
	for _, name := range sortedKeys(sc.sys.Screens) {
		if by := find(sc.sys.Screens[name].Triggers); by != "" {
			return by
		}
	}
	return find(sc.sys.Triggers)
}

// 流れの中に、actorに見えるものがあるかどうかを返す。showと、画面遷移と、actorへ返る結果を数える。
func (m *Model) shows(trace []traceEvent) bool {
	for _, ev := range trace {
		if ev.kind == "show" || ev.kind == "siblings" || ev.kind == "note" || ev.kind == "return" && m.Actors[ev.to] != nil {
			return true
		}
	}
	return false
}

// 入れ子のscreenが表示されたときに見えるものを、流れの行にして返す。
// screenを表示することと、そのscreenのstateの初期値のshow。
// screenの直下に書いたshowの文を、書いた順に返す。そのscreenが表示されているあいだ、stateの値に依らずに見えるもの。
func screenShows(sys *System, name string) []string {
	scr := sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return nil
	}
	var out []string
	for _, it := range scr.Def.Items {
		if sh, ok := it.(*syntax.Show); ok {
			out = append(out, sh.Text)
		}
	}
	return out
}

func (m *Model) opened(sys *System, name string) []traceEvent {
	label := "画面「" + name + "」を表示する"
	scr := sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return []traceEvent{{from: sys.Name, label: label, kind: "show"}}
	}
	if d := describeIn(scr.Def.Items); d != "" {
		label = d + "を表示する"
	}
	out := []traceEvent{{from: sys.Name, label: label, kind: "show"}}
	for _, x := range initialShows(sys, name) {
		out = append(out, traceEvent{from: sys.Name, label: x.text, kind: "show", steady: true, state: x.st})
	}
	return out
}

// 値が、show か入れ子のscreenを持つか。
func hasShow(v *syntax.Value) bool {
	for _, x := range v.Items {
		switch x.(type) {
		case *syntax.Show, *syntax.Screen:
			return true
		}
	}
	return false
}

// 値の中のstate vと同じ親の値の中にある、ほかのstateの、いまの値の show。さらに中のstateも、いまの値で、定義の順にたどる。
// 組み合わせによって値が違うか、値が分からないstateは出さず、2つ目の戻り値をfalseにする。
func (f *flow) siblingShows(envs envSet, v *fvar) ([]shownText, bool) {
	sl, ok := f.m.nest[v.st]
	if !ok || v.many {
		return nil, true
	}
	known := true
	var out []shownText
	var inside func(val *syntax.Value, skip *syntax.State)
	inside = func(val *syntax.Value, skip *syntax.State) {
		for _, x := range val.Items {
			inner, ok := x.(*syntax.State)
			if !ok || inner == skip || len(inner.Values) == 0 {
				continue
			}
			key, _ := f.register(v.prefix, inner, false)
			idx := absent
			for _, e := range envs {
				i, ok := e.get(key)
				if !ok || i < 0 || (idx != absent && i != idx) {
					idx = absent
					break
				}
				idx = i
			}
			if idx == absent {
				known = false
				continue
			}
			for _, y := range inner.Values[idx].Items {
				if sh, ok := y.(*syntax.Show); ok {
					out = append(out, shownText{sh.Text, inner})
				}
			}
			inside(inner.Values[idx], nil)
		}
	}
	if i := valueIndex(sl.State, sl.Value); i != absent {
		inside(sl.State.Values[i], v.st)
	}
	return out, known
}

// 値に入った時点で見える、値の中のstateの show。中のstateは初期値か、move … to 値 { 中 = 値 } で決めた値。
// さらに中のstateも、同じ順でたどる。
func innerShows(v *syntax.Value, inits []syntax.Init) []shownText {
	var out []shownText
	for _, x := range v.Items {
		inner, ok := x.(*syntax.State)
		if !ok || len(inner.Values) == 0 {
			continue
		}
		iv := inner.Values[0]
		var deeper []syntax.Init
		for _, in := range inits {
			if in.Name == inner.Name {
				if i := valueIndex(inner, in.Value); i != absent {
					iv, deeper = inner.Values[i], in.Inner
				}
			}
		}
		for _, y := range iv.Items {
			if sh, ok := y.(*syntax.Show); ok {
				out = append(out, shownText{sh.Text, inner})
			}
		}
		out = append(out, innerShows(iv, deeper)...)
	}
	return out
}

// screenが表示された時点で見えるものを、見える順に返す。screenの直下のshow、stateの初期値のshowの順。
// 初期値が入れ子のscreenを持てば、その入れ子のscreenの分も、同じ順で続ける。
// goで遷移した時点と、入れ子のscreenが表示された時点の、両方がこれを使う。同じshowを2回出さない。
func initialShows(sys *System, name string) []shownText {
	var out []shownText
	var walk func(name string, depth int)
	walk = func(name string, depth int) {
		scr := sys.Screens[name]
		if scr == nil || scr.Def == nil || depth > len(sys.Screens) {
			return
		}
		for _, t := range screenShows(sys, name) {
			out = append(out, shownText{t, nil})
		}
		for _, it := range scr.Def.Items {
			st, ok := it.(*syntax.State)
			if !ok || len(st.Values) == 0 {
				continue
			}
			for _, x := range st.Values[0].Items {
				switch x := x.(type) {
				case *syntax.Show:
					out = append(out, shownText{x.Text, st})
				case *syntax.Screen:
					walk(x.Name, depth+1)
				}
			}
		}
	}
	walk(name, 0)
	return out
}

// screenが表示された時点で表示されているscreenを、そのscreenから順に返す。stateの初期値が入れ子のscreenを持てば、
// それも続ける（initialShowsと同じたどり方）。
func initialScreens(sys *System, name string) []string {
	var out []string
	var walk func(name string, depth int)
	walk = func(name string, depth int) {
		scr := sys.Screens[name]
		if scr == nil || scr.Def == nil || depth > len(sys.Screens) || contains(out, name) {
			return
		}
		out = append(out, name)
		for _, it := range scr.Def.Items {
			st, ok := it.(*syntax.State)
			if !ok || len(st.Values) == 0 {
				continue
			}
			for _, x := range st.Values[0].Items {
				if x, ok := x.(*syntax.Screen); ok {
					walk(x.Name, depth+1)
				}
			}
		}
	}
	walk(name, 0)
	return out
}

// entryが返すfailごとに、stateを変えずに返す経路と、変えてから返す経路の、両方があるかを調べる。
//
// 両方があると、呼び出し元は、そのfailの名前だけでは、再実行してよいかを判断できない。
// 何も変わっていない場合と、途中まで進んだ場合に、同じ名前が付いている。
// 見るのは、entityのstate。呼び出したoperationが変えるものも含む。
func (m *Model) checkFailStates() {
	for _, u := range m.units {
		e, ok := u.at.(*syntax.Entry)
		if !ok {
			continue
		}
		facts := newFlowFacts()
		f := &flow{m: m, vars: map[string]*fvar{}, quiet: 1, facts: &facts}
		w := &walker{
			f:         f,
			subjects:  map[string]bool{},
			caseHits:  map[*syntax.Case]int{},
			scenHits:  map[*syntax.Scenario]int{},
			loose:     map[string]bool{},
			tracing:   true,
			scenTrace: map[*syntax.Scenario]keptPath{},
		}
		fc := fctx{sc: u.sc, alias: map[string]string{}}
		clean := map[string]bool{}            // stateを変えずに返す経路があるfail
		dirty := map[string]map[string]bool{} // stateを変えてから返す経路があるfail。変えたstateのキーを持つ
		notApplied := m.notAppliedFails(u.sc.sys)
		reported := map[string]bool{} // not appliedの名前で、変更のあとに返すとエラーにしたもの
		w.walk(statements(u.body), 0, pstate{env: f.start(u.sc, nil, fc)}, fc, nil, func(pstate) {}, func(name string, s pstate) {
			if w.paths++; w.paths > maxPaths {
				w.aborted = true
			}
			if !s.failed {
				return
			}
			changed := false
			var own []string // このentryが自分で変えたもの
			for _, ev := range s.trace {
				if ev.kind == "move" && ev.from == u.sc.sys.Name && !ev.inner {
					if what := changedName(ev); what != "" {
						own = append(own, what)
					}
				}
				if ev.kind == "move" && ev.key != "" && !ev.inner {
					changed = true
					if dirty[name] == nil {
						dirty[name] = map[string]bool{}
					}
					dirty[name][ev.key] = true
				}
			}
			if !changed {
				clean[name] = true
			}
			if len(own) > 0 && notApplied[name] && s.failAt != nil {
				reported[name] = true
				slices.Sort(own)
				m.errf(s.failAt, "\"fail %s\" is declared not applied in shape %q, but this path has already changed %s before it. write the fail before the change, or use a fail name that the shape does not declare", name, u.sc.sys.Shape, strings.Join(slices.Compact(own), ", "))
			}
		})
		if w.aborted {
			continue
		}
		for _, name := range sortedKeys(dirty) {
			if clean[name] && !reported[name] {
				m.notef(e, "fail %q of entry %q has both a path that returns without changing state and one that returns after changing it. the caller cannot tell from this name alone whether it is safe to retry. states changed: %s", name, e.Name, strings.Join(sortedKeys(dirty[name]), ", "))
			}
		}
	}
}

// systemのshapeで、not appliedと宣言したfailの名前。
func (m *Model) notAppliedFails(sys *System) map[string]bool {
	out := map[string]bool{}
	if shape := m.Shapes[sys.Shape]; shape != nil {
		for _, it := range shape.Items {
			if sf, ok := it.(*syntax.ShapeFail); ok && sf.Applied == "not" {
				out[sf.Name] = true
			}
		}
	}
	return out
}

// 変更の記録を、メッセージで言う名前にする。レコードの有無のキーは、内部の名前を出さない。変更でなければ ""。
func changedName(ev traceEvent) string {
	rel := ev.rel()
	switch {
	case ev.key != "":
		if record, ok := strings.CutSuffix(ev.key, "."+syntax.ExistState); ok {
			return "the record \"" + record + "\""
		}
		return "\"" + ev.key + "\""
	case rel.each != nil:
		return "the records of \"" + rel.each.Name + "\""
	case rel.bulk != nil:
		return "the records of \"" + rel.bulk.Name + "\""
	case rel.cleared != "":
		return "the records of \"" + rel.cleared + "\""
	}
	return ""
}

// usecaseの中で、scenarioの名前が重ならないことを検査する。fromとcaseのブロックの中も見る。
// マーカーの名前は「usecase名.scenario名」なので、重なると、driftが2つを1つの項目として扱い、片方を検証するテストが無くても報告しない。
func (m *Model) checkScenarioNames(items []syntax.Item, seen map[string]*syntax.Scenario) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Scenario:
			if it.Untested {
				continue
			}
			if first := seen[it.Name]; first != nil {
				path, line := first.Pos()
				m.errf(it, "duplicate scenario %q in this usecase. the other one is at %s:%d. a marker cannot tell them apart. to test both cases with one test, write the case values together with \"|\"", it.Name, path, line)
				continue
			}
			seen[it.Name] = it
		case *syntax.From:
			m.checkScenarioNames(it.Items, seen)
		case *syntax.Case:
			m.checkScenarioNames(it.Items, seen)
		}
	}
}

// 画面のstateの値 sd.Values[idx] を持って画面を離れ、戻ったときに当たる leave to を持つ値。その値が leave to を持てば、その値。
// 持たなければ、値の中のstateを外側へたどり、leave to を持ついちばん外側の値（戻ったときは、外側から当てる。returnCase）。
// どこにも無ければ nil。
func (m *Model) leaveValueOf(sd *syntax.State, idx int) (*syntax.State, int) {
	if leaveToOf(sd.Values[idx]) != nil {
		return sd, idx
	}
	var out *syntax.State
	at := absent
	for x := sd; ; {
		sl, ok := m.nest[x]
		if !ok || sl.State == nil {
			break
		}
		if i := valueIndex(sl.State, sl.Value); i != absent && leaveToOf(sl.State.Values[i]) != nil {
			out, at = sl.State, i
		}
		x = sl.State
	}
	return out, at
}

// go back の時点で、usecaseのいまの位置に、戻る先の画面の値についてのcase（case 画面.state is 値）があれば、
// caseごとに経路を分ける。戻った画面のstateは、離れたときの値を leave to で写した値になる。
// 経路を分けたら、続きをkで読んで、trueを返す。caseが無ければ、falseを返す（戻る先を追わない）。
func (w *walker) returnCase(st pstate, fc fctx, g *syntax.Go, k func(pstate)) bool {
	p := normPos(st.pos)
	if p == nil || p == deadPos {
		return false
	}
	sys := fc.sc.sys
	fork, rnext := w.f.m.returnFork(p, sys)
	if len(fork) == 0 {
		return false
	}
	f := w.f
	// 戻る先の画面を離れて、どの画面へ来たか。go back 画面 なら、遷移先を問わない
	var dest *Screen
	if fc.sc.screen != nil && g.Screen == "" {
		dest = sys.topOf(fc.sc.screen)
	}
	// 離れたときの値に leave to が無い経路（戻っても画面が変わらない）は、分岐に入れず、分岐のあとの文へ進む。
	// 戻る先の画面と値は追わない（分岐が無いときと同じ）。leave to をE2Eテストのカバレッジが知らせることと、別の画面から戻る経路の case は、leave to のある
	// 値の経路を分けるためのもの。戻る先の画面を数えずに、この経路を1本置く（近似。戻る先の画面の値が、どれも
	// leave to を持つときにも置く）。
	rest := st
	rest.pos, rest.returnRest = &ucPos{p.items, rnext, p.parent}, true
	k(rest)
	// 戻る先の画面の値1つについての経路。caseのcに一致したものとして、続きをkで読む。
	one := func(c *syntax.Case, scr *Screen, sd *syntax.State, name string, idx int) {
		subject := scr.Def.Name + "." + sd.Name
		s := st
		// 戻ったときに当たる leave to を持つ値を、別の画面から戻る経路としてカバーしたと数える。値の中のstateの値が leave to を
		// 持たなければ、外側の値の leave to が当たる（下の outers）。前は、caseに書いた値だけを見ていて、値の中のstateの値で
		// 書いた case（case カート.内容 is 注文不可 by …）が、外側の値（読み込み済み）の経路を通るのに、coverage が数えなかった
		if lst, lidx := w.f.m.leaveValueOf(sd, idx); lst != nil {
			s.leaveRefs = append(s.leaveRefs[:len(s.leaveRefs):len(s.leaveRefs)], lst.Values[lidx])
			s.leaveBys = append(s.leaveBys[:len(s.leaveBys):len(s.leaveBys)], w.f.m.systemLeaver(sys, scr, lst, lst.Values[lidx].Name, c))
		}
		w.curSys, w.curQuant, w.curAt = sys.Name, "", c
		text := fmt.Sprintf("%sを離れたときに状態「%s」が「%s」", orName(describeIn(scr.Def.Items), scr.Def.Name), sd.Name, name)
		if d := describeOf(sd.Values[idx]); d != "" {
			text = fmt.Sprintf("%sを離れたときに「%s」", orName(describeIn(scr.Def.Items), scr.Def.Name), d)
		}
		s, done := w.event(s, &syntax.When{}, nil, subject, name, text, func(c2 *syntax.Case) bool { return c2 == c })
		if done {
			return
		}
		// 戻った画面のstateのキー。いまの画面に同じ名前のstateがあれば、戻ったあとは、戻った画面のものとして読む。
		key := f.stateKey(sd)
		old := f.vars[key]
		// 中のstateの変数は、親の変数のキーと、親の値を持つ（register と同じ）。前は持たず、戻ったあとの読み込み直しで、
		// 値の中の値の中のstate（入れ子が2レベル）を move すると、無いことの報告が親の変数を引けずに panic した
		inner := &fvar{st: sd}
		f.vars[key] = inner
		to := leftValue(sd, idx)
		// 値の中のstateなら、外側のstateは、その値を中に持つ値のまま。戻ったときの do の条件を、その値で読む。
		type outer struct {
			key string
			old *fvar
			val int
		}
		var outers []outer
		var outerStates []*syntax.State
		for x := sd; ; {
			sl, ok := w.f.m.nest[x]
			if !ok || sl.State == nil {
				break
			}
			okey := f.stateKey(sl.State)
			outers = append(outers, outer{okey, f.vars[okey], valueIndex(sl.State, sl.Value)})
			outerStates = append(outerStates, sl.State)
			ov := &fvar{st: sl.State}
			inner.parent, inner.parentIdx = okey, valueIndex(sl.State, sl.Value)
			f.vars[okey] = ov
			inner = ov
			x = sl.State
		}
		// 外側の値に leave to があれば、外側から当てる。外側の値が変われば、中のstateは無くなる。
		// 前は、中の値の leave to だけを当て、外側を中を持つ値のままにしていた（戻ったあとの読み込み直しが起きなかった）。
		shownSt, shownIdx := sd, to
		for j := len(outers) - 1; j >= 0; j-- {
			if lv := leftValue(outerStates[j], outers[j].val); lv != outers[j].val && lv != absent {
				outers[j].val = lv
				for i := 0; i < j; i++ {
					outers[i].val = absent
				}
				to = absent
				shownSt, shownIdx = outerStates[j], lv
				break
			}
		}
		// 値の leave to が外側のstateを指せば（leave to 読み込み状態: 読み込み前）、その外側のstateの値へ移る。中のstateは無くなる
		if dst, lv := w.f.m.trans.leaveDest(sd, idx); dst != sd && to != absent {
			for j := range outerStates {
				if outerStates[j] == dst {
					outers[j].val = lv
					for i := 0; i < j; i++ {
						outers[i].val = absent
					}
					to = absent
					shownSt, shownIdx = dst, lv
					break
				}
			}
		}
		env := envSet{}
		for _, e := range s.env {
			e = e.with(key, to)
			for _, o := range outers {
				e = e.with(o.key, o.val)
			}
			env.add(e)
		}
		s.env, s.back, s.backScr, s.went = env, sys.topOf(scr), scr, nil
		for _, x := range shownSt.Values[shownIdx].Items {
			if sh, ok := x.(*syntax.Show); ok {
				s = s.traced(w, traceEvent{from: sys.Name, label: sh.Text, kind: "show", steady: true, state: shownSt})
			}
		}
		k(s)
		if old != nil {
			f.vars[key] = old
		} else {
			delete(f.vars, key)
		}
		for _, o := range outers {
			if o.old != nil {
				f.vars[o.key] = o.old
			} else {
				delete(f.vars, o.key)
			}
		}
	}
	// 兄弟に並んだcaseは、戻る先の画面ごとに、どれか1つ。書いていない画面と値の経路は、作らない（欠落は、E2Eテストのカバレッジが知らせる）。
	// case leave rest は、兄弟のcaseが取らない、leave to のある値の経路を全部取る（restCases）。
	var rests []*syntax.Case
	for _, c := range fork {
		if c.LeaveRest {
			rests = append(rests, c)
			continue
		}
		scr := sys.Screens[c.Cond.Path[0]]
		sd := scr.States[c.Cond.Path[1]]
		if sd == nil {
			continue
		}
		for _, name := range c.Cond.Values {
			if idx := valueIndex(sd, name); idx != absent {
				one(c, scr, sd, name, idx)
			}
		}
	}
	for _, c := range rests {
		for _, r := range w.f.m.restReturns(sys, fork, dest) {
			if w.restHits != nil {
				w.restHits[c] = append(w.restHits[c], r)
			}
			one(c, r.scr, r.sd, r.sd.Values[r.idx].Name, r.idx)
		}
	}
	return true
}

// case leave rest が取る、戻る先の画面の値1つ。
type restReturn struct {
	scr *Screen
	sd  *syntax.State
	idx int
	n   int // 離れる操作の数
}

// case leave rest が取る経路。leave to のある値のうち、兄弟の別の画面から戻る経路の case が書いていないもので、その値のまま、
// 戻る先の画面を、画面destへ go push で離れる操作があるもの（returnLeavers。destがnilなら遷移先を問わない）。
// 兄弟の case が by で離れる操作を決めていても、その画面と値は兄弟が取ったものとする（leave to についてE2Eテストのカバレッジが知らせるのと同じく、値ごと）。
func (m *Model) restReturns(sys *System, fork []*syntax.Case, dest *Screen) []restReturn {
	taken := map[string]bool{}
	for _, c := range fork {
		if c.LeaveRest || c.Cond == nil {
			continue
		}
		for _, v := range c.Cond.Values {
			taken[c.Cond.Path[0]+"\x00"+c.Cond.Path[1]+"\x00"+v] = true
		}
	}
	var out []restReturn
	// 値の中のstate（続き、など）も数える。case には、そのstateを持つ画面の名前で書く
	var walk func(sd *syntax.State)
	walk = func(sd *syntax.State) {
		scr := m.screenOfState(sys, sd)
		for idx, v := range sd.Values {
			if scr != nil && scr.Def != nil && leaveToOf(v) != nil && !taken[scr.Def.Name+"\x00"+sd.Name+"\x00"+v.Name] {
				if n := len(m.returnLeavers(sys, scr, sd, []string{v.Name}, dest)); n > 0 {
					out = append(out, restReturn{scr, sd, idx, n})
				}
			}
			for _, it := range v.Items {
				if in, ok := it.(*syntax.State); ok {
					walk(in)
				}
			}
		}
	}
	for _, name := range sortedKeys(sys.Screens) {
		if scr := sys.Screens[name]; scr.Def != nil {
			for _, sn := range sortedKeys(scr.States) {
				walk(scr.States[sn])
			}
		}
	}
	return out
}

// ほかのsystemの呼び出しで、usecaseのいまの位置に「case 呼び出し is cancel」があれば、cancelの文で止められた経路を足す。
// キャンセルする操作は、応答が届く前に起きる、同じアクターの操作。キャンセルする操作を読んでから、when cancel を読み、トリガーが終わる。
func (w *walker) cancelCase(c *syntax.Call, st pstate, fc fctx, finish func(pstate, func(pstate))) {
	cw := cancelWhen(c)
	p := normPos(st.pos)
	if cw == nil || p == nil || p == deadPos {
		return
	}
	fork, _ := caseFork(p)
	target := strings.Join(c.Target, ".")
	if len(fork) == 0 || strings.Join(fork[0].Cond.Path, ".") != target {
		return
	}
	m := w.f.m
	sys := fc.sc.sys
	for _, cs := range fork {
		if !cs.Cancel {
			continue
		}
		t := m.cancelTrigger(sys, c, cs)
		if t == nil {
			continue
		}
		cs := cs
		on, _ := t.item.(*syntax.On)
		proceed := func(s pstate) {
			s.cancelRefs = append(s.cancelRefs[:len(s.cancelRefs):len(s.cancelRefs)], c)
			w.curSys, w.curQuant, w.curAt = sys.Name, "", c
			s, done := w.event(s, &syntax.When{Outcome: "cancel"}, nil, target, "cancel", "", func(c2 *syntax.Case) bool { return c2 == cs })
			if done {
				return
			}
			// キャンセルする操作の中の分岐（検索の結果など）は、テストケースを分けない。失敗の少ない1本にする。
			// 確かめたいのは、止まった呼び出しの when cancel で、キャンセルする操作の結果ではない。
			if s.tailAt == 0 {
				s.tailAt = len(s.trace)
			}
			if on == nil {
				return
			}
			w.cancelOp(c, cw, on, t, s, fc)
		}
		// 呼び出し先のentryは、呼び出し元が待つのをやめても、残りの処理を最後まで実行したものとして読む（docs/checks.md）
		if finish != nil {
			finish(st, proceed)
		} else {
			proceed(st)
		}
	}
}

// キャンセルする操作を読み、止まった呼び出しの when cancel を読んで、トリガーを終える。
func (w *walker) cancelOp(c *syntax.Call, cw *syntax.When, on *syntax.On, t *cancelTrig, s pstate, fc fctx) {
	m := w.f.m
	sys := fc.sc.sys
	label := "応答が届く前に、" + orName(describeIn(on.Body), on.Name)
	opAt := len(s.trace)
	s = s.traced(w, traceEvent{from: on.By, to: sys.Name, label: label, kind: "op", on: on})
	tsc := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}, sets: map[string]setOfRecords{}, absent: map[string]bool{}}
	if t.screen != nil {
		tsc, _ = m.screenScopeQuiet(sys, t.screen)
	}
	tfc := fctx{sc: tsc, alias: map[string]string{}, same: fc.same}
	w.walk(statements(on.Body), 0, s, tfc, nil, func(s2 pstate) {
		s2 = s2.traced(w, traceEvent{from: sys.Name, label: m.partyText(c.Target[0]) + "の「" + m.remoteText(c.Target) + "」の呼び出しが止まる", kind: "cond"})
		// 待つのをやめた呼び出しが tx の中なら、中の遷移を取り消してから、when cancel を読む
		s2 = w.txCancel(s2, sys.Name, opAt)
		w.walk(statements(cw.Body), 0, s2, fc, nil, func(s3 pstate) { w.end(s3) }, func(string, pstate) {})
	}, func(string, pstate) {})
}

// cancelの文で呼び出しを止めるトリガー。caseにbyがあれば、それ。無ければ、止めるトリガーが1つのときだけ、それ。
type cancelTrig struct {
	item   syntax.Item
	screen *Screen
}

func (m *Model) cancelTrigger(sys *System, c *syntax.Call, cs *syntax.Case) *cancelTrig {
	names := map[string]bool{} // 止めるトリガーを、画面まで含めて書いたもの（trigPath）
	for _, cc := range m.cancels[c] {
		names[trigPath(sys, cc.screen, cc.trigger)] = true
	}
	want := ""
	switch {
	case len(cs.By) > 0:
		want = byPath(cs)
		if !names[want] {
			return nil
		}
	case len(names) == 1:
		for n := range names {
			want = n
		}
	default:
		return nil
	}
	for _, t := range m.triggerInfos(sys) {
		if trigPath(sys, t.screen, t.name) != want {
			continue
		}
		if t.screen != nil {
			return &cancelTrig{t.screen.Triggers[t.name], t.screen}
		}
		return &cancelTrig{sys.Triggers[t.name], nil}
	}
	return nil
}

// 見えるものの文1つと、それを表示するstate（stateの値の show でなければnil）。
type shownText struct {
	text string
	st   *syntax.State
}

// 同じ行の期待結果に、文を足すか。同じ文がまだ無ければ足す。同じ文がすでにあっても、同じstateの表示が、
// 別の文を経て、その文に戻ったときは足す（主、送信中、主）。同じstateが同じ文のまま出し直したときは、足さない。
// lastは、stateごとに、この行でいちばん最後に見えた文。
func addShown(list []string, last map[*syntax.State]string, text string, st *syntax.State) ([]string, bool) {
	prev, seen := "", false
	if st != nil {
		prev, seen = last[st]
		last[st] = text
	}
	if text == "" || !addsShown(contains(list, text), prev, seen, text) {
		return list, false
	}
	return append(list, text), true
}

// 文を足すか。containedは、同じ文がもう行にあるか。prevとseenは、同じstateの、この行でいちばん最後の文。
func addsShown(contained bool, prev string, seen bool, text string) bool {
	return !contained || seen && prev != text
}

// 経路に無い呼び出しが、画面の do の中にあり、その do の while が entity の state を読むとき、理由を言う文。
// 画面を表示した時点で始まる do は、while を画面の初期値で読んで決める。entity の state も初期値として読むので、
// 残っている entity の値で while が成り立つ do は、経路に入らない。
func (m *Model) entityWhileHint(subject string) string {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, scrName := range sortedKeys(sys.Screens) {
			scr := sys.Screens[scrName]
			for _, tn := range sortedKeys(scr.Triggers) {
				do, ok := scr.Triggers[tn].(*syntax.Do)
				if !ok || do.While == nil || !callsTarget(do.Body, subject) {
					continue
				}
				for _, c := range conjunctAtoms(do.While) {
					if len(c.Path) >= 2 {
						return fmt.Sprintf(". do %q has the call, but its while reads entity state %q, and a do that starts when the screen opens is decided with the initial values. read the entity with when inside the do", do.Name, strings.Join(c.Path, "."))
					}
				}
			}
		}
	}
	return ""
}

// 本体のどこかに、targetを呼び出すcallがあるか。
func callsTarget(items []syntax.Item, target string) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Call:
			if strings.Join(it.Target, ".") == target || callsTarget(it.Body, target) {
				return true
			}
		case *syntax.When:
			if callsTarget(it.Body, target) {
				return true
			}
		case *syntax.Tx:
			if callsTarget(it.Body, target) {
				return true
			}
		}
	}
	return false
}

// 条件の中の、state についての条件の全部（and と or をたどる）。
func conjunctAtoms(e syntax.Expr) []*syntax.Atom {
	switch e := e.(type) {
	case *syntax.Binary:
		return append(conjunctAtoms(e.Left), conjunctAtoms(e.Right)...)
	case *syntax.Atom:
		return []*syntax.Atom{e}
	}
	return nil
}

// tx の中で、自分の system が move する state のキー（when、call の受け取り、入れ子の tx の中も）。
func (f *flow) txKeys(body []syntax.Item, fc fctx) []string {
	var out []string
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if key, v := f.key(it.Target, fc); v != nil && !v.many && !contains(out, key) {
					out = append(out, key)
				}
			case *syntax.Forget:
				for _, k := range f.recordKeys(it.Target, fc) {
					if !k.v.many && !contains(out, k.key) {
						out = append(out, k.key)
					}
				}
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(body)
	return out
}

// tx が始まる時点の値を写したキーの名前の始まり。state のキーではない。報告の文にも出さない。
const txPrefix = "tx\x00"

// tx が始まる時点の値は、この数を足して写す。状態のグラフは、初期値（0か、absent）と同じ値をノードから落とすので、
// 写した値が初期値と同じにならないようにする。txKeys は many の state を含まないので、値は小さい
const txShift = 1000

// 状態のグラフで、tx が始まる時点の値を写すキーの名前の始まり。tx の位置で決める。
// 同じ行に入れ子の tx があるときは、外の tx がもう使っている名前を避ける。
// 空いているかは、その場所のキーを get で読んで決める。状態のグラフの覚え書きは、get で読んだキーだけを結果を決めるものとして
// 覚える。前は、入っている名前の一覧（keys）から探していて、読んだことにならなかった。別の tx が場所を使っている組み合わせと、
// 使っていない組み合わせで、覚え書きが同じ結果を当て、使う場所が実行と食い違った
func txTag(it *syntax.Tx, set envSet) string {
	path, line := it.Pos()
	var e env
	for _, x := range set {
		e = x
		break
	}
	for n := 0; ; n++ {
		tag := fmt.Sprintf("%s%s:%d:%d\x00", txPrefix, path, line, n)
		used := false
		if e != nil {
			for _, name := range e.tab.names {
				if strings.HasPrefix(name, tag) {
					if _, ok := e.get(name); ok {
						used = true
					}
				}
			}
		}
		if !used {
			return tag
		}
	}
}

// 組み合わせが持つ、tx が始まる時点の値を写したキーの名前の始まり（txTag の形）。
func txTags(e env) []string {
	var out []string
	for _, k := range e.keys() {
		if !strings.HasPrefix(k, txPrefix) {
			continue
		}
		if i := strings.IndexByte(k[len(txPrefix):], 0); i >= 0 {
			if tag := k[:len(txPrefix)+i+1]; !contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	return out
}

// tx が始まる時点の値を、tagを付けたキーに写す。値が決まっていないキーは、先に分ける（読む）。
func (f *flow) txSave(set envSet, keys []string, tag string) envSet {
	out := envSet{}
	for _, e := range set {
		es := []env{e}
		for _, k := range keys {
			var next []env
			for _, x := range es {
				next = append(next, f.ensure(x, k)...)
			}
			es = next
		}
		for _, x := range es {
			for _, k := range keys {
				v, _ := x.get(k)
				x = x.with(tag+k, v+txShift)
			}
			out.add(x)
		}
	}
	return out
}

// tx が終わったときに、写したキーを外す。undoなら、写した値に戻してから外す。
func (f *flow) txEnd(set envSet, keys []string, tag string, undo bool) envSet {
	out := envSet{}
	for _, e := range set {
		x := e
		if undo {
			for _, k := range keys {
				if v, ok := x.get(tag + k); ok {
					x = x.with(k, v-txShift)
				}
			}
		}
		out.add(x.without(tag))
	}
	return out
}

// tx の中の呼び出しを待つのをやめたとき（cancel の文、アプリの終了）、中の遷移を取り消す。fail と同じく、起きなかったものとして読む
// （2026-12-27）。組み合わせが持つ全部の tx の写しを、始まる時点の値に戻して外す。入れ子なら、外の tx の値が残るように、内から戻す。
func txUndoAll(e env) env {
	tags := txTags(e)
	sort.SliceStable(tags, func(i, j int) bool { return txLess(tags[j], tags[i]) })
	for _, tag := range tags {
		for _, k := range e.keys() {
			if strings.HasPrefix(k, tag) {
				if v, ok := e.get(k); ok {
					e = e.with(k[len(tag):], v-txShift)
				}
			}
		}
		e = e.without(tag)
	}
	return e
}

func (f *flow) txUndoSet(set envSet) envSet {
	out := envSet{}
	for _, e := range set {
		out.add(txUndoAll(e))
	}
	return out
}

// tx の写しの名前の、外から内への順。名前の終わりの数（シナリオの経路は始まった位置、状態のグラフは行と番号、フロー解析は深さ）で比べる。
func txLess(a, b string) bool {
	na, nb := txRank(a), txRank(b)
	for i := 0; i < len(na) && i < len(nb); i++ {
		if na[i] != nb[i] {
			return na[i] < nb[i]
		}
	}
	return len(na) < len(nb)
}

func txRank(tag string) []int {
	body := strings.TrimSuffix(strings.TrimPrefix(tag, txPrefix), "\x00")
	parts := strings.Split(body, ":")
	if len(parts) >= 2 {
		parts = parts[len(parts)-2:]
	}
	var out []int
	for _, p := range parts {
		n, _ := strconv.Atoi(strings.TrimPrefix(p, "flow"))
		out = append(out, n)
	}
	return out
}

// tx の中に書いた fail の名前。
func txFails(body []syntax.Item) map[string]bool {
	out := map[string]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Return:
				if it.Fail {
					out[it.Name] = true
				}
			case *syntax.When:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	walk(body)
	return out
}

// 経路の記録から、fromより後ろの、自分の system の move を外す（tx の中の失敗で取り消した遷移）。
// 待つのをやめた呼び出しを囲む tx の、中の遷移を取り消す。値を始まる時点に戻し、経路の記録から、tx の始まりからやめる操作（opAt）
// までの、自分のsystemの遷移を外す（fail のときと同じく、事後条件に書かない）。
func (w *walker) txCancel(s pstate, sys string, opAt int) pstate {
	from := -1
	for _, e := range s.env {
		for _, tag := range txTags(e) {
			// シナリオの経路の tx の写しの名前は、始まった位置
			if n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(tag, txPrefix), "\x00")); err == nil && (from < 0 || n < from) {
				from = n
			}
		}
		break
	}
	if from < 0 {
		return s
	}
	s.env = w.f.txUndoSet(s.env)
	if from < opAt && opAt <= len(s.trace) {
		s.trace = append(dropOwnMoves(s.trace[:opAt], from, sys), s.trace[opAt:]...)
	}
	return s
}

func dropOwnMoves(trace []traceEvent, from int, sys string) []traceEvent {
	out := append([]traceEvent(nil), trace[:from]...)
	for _, ev := range trace[from:] {
		if ev.kind == "move" && ev.from == sys && !ev.inner {
			continue
		}
		out = append(out, ev)
	}
	return out
}

// and でつないだ条件を、1つずつに分ける。and でなければ、そのもの1つ。
func andParts(e syntax.Expr) []syntax.Expr {
	if b, ok := e.(*syntax.Binary); ok && b.Kind == "and" {
		return append(andParts(b.Left), andParts(b.Right)...)
	}
	return []syntax.Expr{e}
}

// 結果の when の本体の never に入った経路。target と result は、受け取った呼び出しの相手と結果の名前。
type neverEnd struct {
	target, result string
	nv             *syntax.Never
	p              keptPath
	u              *syntax.Usecase
	from           *syntax.From
}

// add と remove の、経路の記録（事後条件の文）。
func (w *walker) setEvent(c *syntax.SetChange, fc fctx) traceEvent {
	ev := traceEvent{from: fc.sc.sys.Name, kind: "move"}
	r, owner := w.f.memberTarget(canonPath(c.Target, fc.sc), fc)
	if r == nil {
		return ev
	}
	key, _ := w.f.memberVar(owner, r, fc.inst(c.Item))
	subj := w.subject(fc.norm(c.Target[0])) + "の" + r.decl.Name
	ev.key, ev.relw().changed = key, r
	ev.relw().changeItem, ev.relw().changeOwner, ev.relw().changeAdd = c.Item, c.Target[0], c.Add
	if c.Add {
		ev.moved, ev.label = "含む", subj+"に"+w.subject(fc.norm(c.Item))+"が追加される"
	} else {
		ev.moved, ev.label = "含まない", subj+"から"+w.subject(fc.norm(c.Item))+"が削除される"
	}
	return ev
}

// 多重度 * の関連端（逆方向を含む）と many についての条件の文。ほかの条件なら""。
//   - 右側を書かない none と any: 「消すグループ」の会員が1件も無い、1件以上ある
//   - 含むか: 「追加する会員」のグループに「追加先のグループ」が含まれる、含まれない
func (w *walker) setCondText(a *syntax.Atom, fc fctx) string {
	m := w.f.m
	if set, ok := m.setAtoms[a]; ok {
		return w.givenSetText(a, set, fc)
	}
	if len(m.refs) == 0 || len(a.Path) < 2 || len(a.Path) > 3 || a.Quant == "" || fc.sc.givens[a.Path[0]] == nil {
		return ""
	}
	r := m.refs[fc.sc.givens[a.Path[0]]][a.Path[1]]
	if r == nil || !r.multi() || r.target == nil {
		return ""
	}
	subj := w.subject(fc.norm(a.Path[0])) + "の" + r.decl.Name
	if len(a.Path) == 3 {
		// 多重度 * の関連端の先のレコードの state（「数える会員」の統合元に、統合済みの会員が1件以上ある）
		st := findState(r.target.Items, a.Path[2])
		if st == nil {
			return ""
		}
		var texts []string
		for _, name := range a.Values {
			t := name
			if i := valueIndex(st, name); i != absent {
				t = orName(describeOf(st.Values[i]), name)
			}
			texts = append(texts, t)
		}
		what := strings.Join(texts, "か、")
		switch a.Quant {
		case "none":
			return subj + "に、" + what + "が1件も無い"
		case "any":
			return subj + "に、" + what + "が1件以上ある"
		}
		return subj + "の全部が、" + what
	}
	if len(a.Values) == 0 {
		if a.Quant == "none" {
			return subj + "が1件も無い"
		}
		return subj + "が1件以上ある"
	}
	var names []string
	for _, v := range a.Values {
		names = append(names, w.subject(fc.norm(v)))
	}
	if a.Quant == "none" {
		return subj + "に" + strings.Join(names, "か") + "が含まれない"
	}
	return subj + "に" + strings.Join(names, "か") + "が含まれる"
}

// 集合のレコードをまとめて消すか変える文の、経路の記録。どの件かは決まらないので、その entity の集合は、出入りが決まらないとする。
func (w *walker) setChangeEvent(set setOfRecords, rest string, deletes bool, fc fctx) traceEvent {
	subj, ok := w.f.m.setSubject(set, func(name string) string { return w.subject(fc.norm(name)) })
	if !ok {
		subj = set.given.Name
	}
	ev := traceEvent{from: fc.sc.sys.Name, label: subj + rest, kind: "move"}
	ev.relw().bulk, ev.relw().bulkDelete = set.given, deletes
	if deletes {
		ev.relw().remade = set.entity
	}
	if set.given.Set != nil {
		ev.relw().others = othersUnchanged(set.entity)
	}
	return ev
}

// 条件に合うレコードの全部を対象にする操作の、対象でないレコードについての文。テストする人は、条件に合わない
// レコードが処理されないことを確かめる。
func othersUnchanged(e *syntax.Entity) string {
	return "ほかの" + e.Name + "は変わらない"
}

// 1件の given が集合に入るかの、1つ分。
type setMember struct {
	set    *syntax.Given
	record string
	in     bool
}

// レコードの存在を持つキーと、存在するときの値。
type existFlag struct {
	key string
	yes int
}

// まだ記録していない、集合と1件の given の組があれば、入るかで経路を分けて、記録を足し、同じ文を読み直す。読み直したら true。
func (w *walker) splitMembers(stmts []syntax.Item, i int, st pstate, fc fctx, fr *frame, k func(pstate), ret func(string, pstate)) bool {
	recorded := map[setMember]bool{}
	for _, ev := range st.trace {
		for _, x := range ev.rel().members {
			recorded[setMember{set: x.set, record: x.record}] = true
		}
		for _, x := range ev.rel().absent {
			recorded[x] = true
		}
	}
	var pairs []setMember
	var keys []string
	var exists []existFlag // pairsのレコードが存在するかのキーと、存在するときの値。存在を持たないentityはキーが空
	for _, name := range sortedKeys(fc.sc.sets) {
		set := fc.sc.sets[name]
		for _, record := range sortedKeys(fc.sc.givens) {
			pair := setMember{set: set.given, record: fc.norm(record)}
			// どのレコードが入るかは、トリガーの始めで決まる。これから作るレコードは、始めに無いので入らない
			if fc.sc.givens[record] != set.entity || recorded[pair] || fc.sc.absent[record] {
				continue
			}
			key := fc.inst(record) + "." + set.flag.Name
			if !slices.ContainsFunc(sortedKeys(st.env), func(e string) bool { _, ok := st.env[e].get(key); return !ok }) {
				var exist existFlag
				if k, v := w.f.key([]string{record, syntax.ExistState}, fc); v != nil {
					exist = existFlag{k, valueIndex(v.st, syntax.ExistYes)}
					if _, may := fc.sc.absent[record]; may {
						st.env = w.f.expand(st.env, k)
					}
				}
				pairs, keys, exists = append(pairs, pair), append(keys, key), append(exists, exist)
			}
		}
	}
	if len(pairs) == 0 {
		return false
	}
	var order []string
	groups := map[string]envSet{}
	ins := map[string][]setMember{}
	outs := map[string][]setMember{}
	for _, e := range sortedKeys(st.env) {
		x := st.env[e]
		sig := ""
		var members, absents []setMember
		for j, key := range keys {
			// 始めに無いほうの [0..1] の given は、どの集合の候補にもしない
			if f := exists[j]; f.key != "" {
				if v, ok := x.get(f.key); ok && v != f.yes {
					sig += "-"
					absents = append(absents, pairs[j])
					continue
				}
			}
			v, _ := x.get(key)
			pair := pairs[j]
			pair.in = v == 1
			members = append(members, pair)
			sig += strconv.FormatBool(pair.in)
		}
		if groups[sig] == nil {
			groups[sig], ins[sig], outs[sig], order = envSet{}, members, absents, append(order, sig)
		}
		groups[sig].add(x)
	}
	for _, sig := range order {
		s := st
		s.env = groups[sig]
		ev := traceEvent{from: fc.sc.sys.Name, kind: "member"}
		ev.relw().members, ev.relw().absent = ins[sig], outs[sig]
		w.walk(stmts, i, s.traced(w, ev), fc, fr, k, ret)
	}
	return true
}

// pstate.named の鍵。given の名前と、entity（関係で決める given は、たどる名前）。
func namedKey(name string, g *syntax.Given) string {
	return name + "\x00" + strings.Join(g.Type, ".")
}
