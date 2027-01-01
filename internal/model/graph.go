package model

import (
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 状態遷移グラフ。スライスごとに作る。
//
// ノードは、アクティブなscreen、stateの値の組み合わせ、待っている呼び出し。初期値のstateは、ノードに持たない。
// エッジは、トリガーの経路1本。ほかのsystemを呼び出す場所で、エッジを分ける。呼び出すところまでのエッジと、
// 結果を受け取ってからのエッジ。あいだのノードには、待っている呼び出しが付く。待っているノードからは、
// ほかのトリガーのエッジも出る。割り込みは、これにあたる。
// entityは、1つのトリガーが同時に使う最大の件数だけ持つ。givenは、そのどれかに関連づける。

const (
	maxBindings = 4096
	// 同時に進んでいる呼び出しの数の上限。待っている呼び出しを数える（呼び出し先があとで処理を実行するかもしれない
	// 呼び出しは、ノードに持たないので数えない）。2つあれば、割り込みと、同じトリガーが2本走る場合が出る。
	// 上限を上げると、ノードの数が、呼び出しの場所の数のべき乗で増える。
	maxInFlight = 2
	goKey       = "@go" // goの文を通った組み合わせに付けるマーカー
)

type gnode struct {
	active *Screen // アクティブなトップレベルのscreen。スライスのstateを持つscreenでなければnil
	env    env
	waits  []int32 // 待っている呼び出し。呼び出しの場所を表すキーの番号。並べ替えてある
}

type gedge struct {
	from, to int
	label    int32  // トリガーか、環境が起こす出来事。番号で持つ
	name     string // 到達したresultかfailの名前
}

// ノードに初めて着いたエッジ。gotは、そのエッジで受け取った、呼び出し先が返した名前
type inEdge struct {
	gedge
	got recv
	// 画面の無いノードから、スライスの外の画面から戻ったものとして出たエッジ（environment）。初期のノードからも出るので、
	// 経路の例にすると、起動の前に画面に戻ることになる。あとでほかのエッジが着いたら、そちらに替える
	bare bool
}

// 出るノードの中で、エッジの重なりを決めるもの
type outKey struct {
	to, label, name int32
}

// テストだけが立てる。エッジの全部を g.edges に残す。
var recordEdges bool

// 呼び出し先が返したresultかfailの名前。名前が無ければ空。
type recv struct {
	name string
	fail bool
}

// 経路を読んだ結果1つ。トリガーの終わりか、ほかのsystemの呼び出しで止まったところ。
type gresult struct {
	env    env
	wait   int32  // 呼び出しで止まったなら、その呼び出しのキーの番号。止まっていなければ0
	name   string // 到達したresultかfailの名前
	got    recv   // 受け取った、呼び出し先が返した名前（pstate.got）
	pend   []int32
	cancel []string
	// 結果を出した箇所の番号。1か所は、組み合わせを文字列にしたものの順に、まとめて出す（memoRunが並びを再現する）
	batch int32
}

type graph struct {
	// unitごとの、givenの割り当てと、そこから作る文字列。ノードに依らないので、unitごとに1回だけ作る（unitBinds）
	unitBinds map[*unit][]unitBind
	noWait    map[*unit]bool // ほかのsystemを呼ばないトリガー（waitless）
	// スライスの外のstateを、どの値でもよいものとして読んでいる間。invariantとneverを調べない。
	// その組み合わせは、スライスの外のstateについて実際には起きないものを含む。呼び出し元のスライスで調べる。
	freeing bool
	// トリガーの経路と、待っている呼び出しの続きの、結果の覚え書き（memoRun）。キーの前半ごとに、読んだキーで枝分かれする木。
	// キーの前半は、トリガー、givenの関連づけ、ほかに呼び出しが進んでいるかどうか（invariantを調べるか）。
	memo map[memoPrefix]*memoNode
	// 呼び出しを待っているあいだの値になりうるstateの値（waitVals）。呼び出しの番号ごと
	waitValCache map[int32]map[string]map[string]bool
	vparents     []varParent
	vunres       []int // 親の番号がまだ無い、vparentsの番号
	// applyLeafの作業用の領域
	leafOut  []gresult
	leafVals []int16
	leafEnvs []envData
	// 作業用の領域の、もう1組。settle の中で呼び出し先の処理を終える読み直し（finish.go）が、入れ替えて使う
	altOut  []gresult
	altVals []int16
	altEnvs []envData
	batch   int32
	// 検証のモード（VerifyGraphMemo）で使う。経路を読むあいだの記録、読み直しているか、見つけた食い違い
	events    *[]string
	replaying bool
	// dropOverflow が使う。ノードに持たないレコードの値の名前の先頭と、組み合わせの番号ごとに、その値の名前かどうか。
	// freshTab は、番号を調べた名前の表。表が違えば、調べ直す
	freshPrefix []string
	freshAt     []bool
	freshTab    *vartab
	// inSliceAt の結果。名前の番号ごとに、1はスライスの中、2は外、0はまだ求めていない
	sliceAt []int8
	// readsOutside の結果
	outside map[*unit]bool
	// dropOverflow が使う。名前の番号ごとの、関連端の変数と、指す先のノードに持たないレコードの名前
	overAt []overRef
	// checkDangling が使う。見る関連端と、そこまで調べた refKeys の数。名前の表が違えば、作り直す
	dang     []danglingRef
	dangSeen int
	dangTab  *vartab
	// entityごとの、件の名前。inst が、初めて使う番号まで作って覚える
	instNames map[*syntax.Entity][]string
	// 存在の state を持つ entity を指す関連端があるか。無ければ、指す先が無くなることは無い
	refsToExist bool
	memoFail    string
	// 覚え書きの実行のあいだの、結果を受け取ったあとの遷移元の食い違い。覚え書きを使うときに、添えるトリガーを求め直す
	badLog    *[]badCall
	wholeSeen map[string]bool
	m         *Model
	sl        *slice
	f         *flow
	w         *walker
	count     map[*syntax.Entity]int // entityごとの、ノードが持つ件数
	tops      map[*Screen]bool       // スライスのstateを持つ、トップレベルのscreen
	called    map[*syntax.Entry]bool // furumospecの中のトリガーが呼び出すentry。自分からは起きない
	byEntry   map[*syntax.Entry]*unit
	nodes     []gnode
	// 組み合わせの番号ごとの、stateの変数（g.f.vars を名前で引いたもの）。varAt が埋める。f.vars のキーは、登録したあと変わらない
	varIdx []*fvar
	// トップレベルの画面ごとの、それを持つsystem（sysOf）
	sysCache map[*Screen]*System
	nodes2   nodeIndex
	unitList map[*Screen][]*unit
	// 待っている呼び出しのキーごとの、結果を受け取るエッジのラベルと、その番号（番号は、初めてエッジを作るときに振る）
	recvLabels map[int32]struct {
		text string
		id   int32
	}
	envSeen   map[*Screen]bool
	keysAt    map[*Screen][]stateKey
	screenIDs map[*Screen]int32
	// 画面がアクティブになるエッジと、画面に戻るエッジのラベルの番号。ノードごとに名前を連結して引かないように、画面ごとに覚える
	activeIDs map[*Screen]int32
	backIDs   map[*Screen]int32
	kbuf      []int32
	vbuf      []int16
	// エッジは、全部は持たない。持つのは、ノードごとの初めて着いたエッジ（in）、ほかのノードへ出るエッジがあるか（out）、
	// 重ならないエッジの数（nedges）。重なりは、出るノードごとに調べる（outSeen）。エッジの全部を読む検査は無い
	nedges int
	out    []bool
	// 展開で上限に当たったか（cutSeen）と、当たったノード。上限に当たったノードは、先のエッジを作っていないことがあるので、
	// エッジの無いノードの警告に数えない
	cutSeen bool
	cutAt   map[int]bool
	outSeen map[outKey]struct{}
	// 重なりを調べるための、resultかfailの名前の番号。g.id とは別に振る（g.id の番号の順は、組み合わせに効く）
	resNames map[string]int32
	// あとで処理を実行するエッジを、見つけた時点より前のノードに足すとき、そのノードの展開ですでに足していれば、
	// 作るエッジは全部重なる。lateSelfは、展開しているノードが、あとで処理を実行するエッジを出す前に見つけたキー
	lateSelf  map[int32]bool
	inExpand  bool
	lateStart bool
	dupOnly   bool
	edges     []gedge // テストだけが使う（recordEdges）
	// transient の値のまま止まるノードを探すための記録（transient.go）。スライスに transient の値が無ければnil
	trans *transientTrack
	nest  *nestTrack // 値の中のstateが、親の値が出たときに、どの値だったか（nestleft.go）
	// 呼び出し元が待つのをやめたあとに、entryの残りを読む（finish.go）
	innerCalls map[*syntax.Call]bool
	finishes   map[int32]func(env)
	detaching  bool
	// 待っている呼び出しのキーと、エッジのラベルは、長い文字列になる。番号を振って、番号で扱う。0は使わない。
	ids     map[string]int32
	names   []string
	partial bool
	limit   int // 途中でやめた理由（limitEnvs など）
	// 待っている呼び出しのキーごとに、結果を受け取ってからの続き、呼び出し先があとで処理を実行する場合の続き、
	// 呼び出したトリガー。
	conts map[int32]func(env)
	// 待っている呼び出しのキーごとに、その呼び出しが中にある tx の、始まる時点の値を写したキーの名前の始まり（txTag）。
	// ノードを登録するときに、どの待ちも中にない tx の写しを外す（待ちをキャンセルした、アプリを終了した）
	txWaits map[int32][]string
	lates   map[int32]func(env)
	// 待っている呼び出しのキーごとに、cancelの文でキャンセルされたときに読む when cancel。
	aborts map[int32]func(env)
	// 待っている呼び出しのキーから、呼び出しの文へ。
	callOf map[int32]*syntax.Call
	// 待っているあいだに、cancelの文でキャンセルされた呼び出しと、go push で画面を離れてキャンセルされた呼び出し。
	// それを起こしたトリガーの名前を持つ。when cancel を求めるかどうかを決めるのに使う。
	stopped map[*syntax.Call]map[string]bool
	// go push で画面を離れたときの値。leftValsは、離れたことのある値。missingは、呼び出しを待っているあいだの値のまま
	// 離れたのに leave to が無い値と、その go の文。
	leftVals map[*syntax.Value]bool
	hidVals  map[*syntax.Value]bool // 入れ子の画面が隠れたときの値（hide.go）
	missing  map[*syntax.Value]leaveSite
	roots    map[int32]*unit
	// 待っている呼び出しのキーから、呼び出し先があとで処理を実行する場合のキーへ。
	// あとのキーは、呼び出し先と、渡したentityだけで決まる。呼び出し先がstateを変えないなら""。
	pendOf map[int32]int32
	// 呼び出し先が、あとで処理を実行するかもしれない呼び出し。ノードには持たず、どのノードからも、
	// 呼び出し先が処理を実行するエッジを出す（lateEdge）。値は、見つけたときに展開していたノードの番号。
	// それより前のノードには、まだそのエッジが無いので、あとで足す
	anyLate   map[int32]int
	expanding int
	perms     []*perm           // 同じentityの件の入れ替え
	sink      *[]gresult        // いま読んでいる経路の結果の置き場所
	cur       *unit             // いま読んでいる経路のトリガー
	existKeys map[string]string // レコードの名前から、存在するかのキー
	readers   map[*unit]bool    // checkReaders が、ノードの全部から読んだトリガー（スライスの外の、state を変えないもの）
	resumed   bool              // 結果を受け取ってからの続きを読んでいる
	txUndone  bool              // when cancel を、囲む tx を取り消した値で読んでいる。遷移元の食い違いの文に、そのことを書く
	busy      int               // いま読んでいる経路のほかに、進んでいる呼び出しの数
	bounded   bool              // 同時に進んでいる呼び出しの数の上限か、レコードの数の上限で、探索しなかったエッジがある
	// 同時に進む呼び出しの数の上限で、探索しなかったエッジがある（bounded のうち、この上限の分）
	callBounded bool
	untracked   map[string]bool // レコードの数の上限で、ノードにしなかった組み合わせ（overflow.go）
	// 上限で探索しなかったもの。system ごと（cut.go）
	cuts map[string]*cut
	// 待つ間にstateが変わったために、遷移元に合わなくなったmove。場所ごとの文から、その値に変えたトリガーのラベルへ
	bads map[syntax.Item]map[string]string
	// ノードごとの、初めて着いたエッジ。初期のノードと、まだ着いていないノードは from が -1。
	// 割り込みのエラーに、stateを変えたトリガーを添えるのと、経路の文に、遡る
	in []inEdge
	// いま着こうとしている経路の、呼び出し先が返した名前
	arriving recv
	// 結果を受け取ったあとの続きを読んでいるあいだの、受け取った名前。遷移元の食い違いの経路の、最後の行に使う。
	// 呼び出し先の中を読んでいるあいだ（まだ返していない）は空
	gotNow recv
	// トリガーの始まり（結果を受け取る前）の、遷移元の食い違い。場所ごとの文から、トリガーのラベルと組み合わせの文へ
	startBad map[syntax.Item]map[string]string
	// 成り立たないまま終わる経路のあるinvariantと、furumospecの中の処理だけで入るnever。
	// トリガーのラベルごとに、そのときのstateの例を持つ。
	broken map[*syntax.Invariant]map[string]string
	nevers map[*syntax.When]map[string]string
	// それぞれの例を見つけた時点。エラーに、初期の状態からの経路を添える（trail）
	brokenAt map[*syntax.Invariant]map[string]trailAt
	dangling map[syntax.Item]map[string]danglingEx // 削除したレコードを指したまま終わるトリガー
	neverAt  map[*syntax.When]map[string]trailAt
	idemAt   map[*syntax.Entry]trailAt
	badAt    map[syntax.Item]map[string]trailAt
	// いま読んでいる経路のラベル（トリガーか、結果を受け取るか、あとで処理を実行するか）。エラーの経路の最後の行になる
	step string
	// 呼び出し元が待つのをやめた呼び出しの、entryの残りを読んでいるあいだ（finishOne）は立てる。経路の最後の行は、
	// エッジのラベルと同じ形（もとのラベル、それまでに処理を終えた呼び出し、いま処理を終える呼び出し）になる。
	// 文字列は、エラーを記録するときにだけつなぐ（stepLabel）
	finOn             bool
	finBase, finPrior string
	finKey            int32
	// ノードごとの、作ったときに代表にするために使った入れ替え。無ければnil。初めて着いたエッジ（inEdge）は、
	// 入れ替える前の件の名前で書いてあるので、経路を文にするときに、入れ替えて揃える
	made []*perm
	// 2回実行すると、1回では到達しないstateになる、idempotentのentry。その例。
	idem map[*syntax.Entry]string
	invs map[*unit][]unitInv
	// ノードごとに調べるものを、アクティブなscreenで引けるようにしたもの。
	// キーがnilのものは、スライスのscreenがアクティブでないノードで調べる。
	unitsAt  map[*Screen][]*unit
	always   []*unit     // screenの外のトリガー。どのノードでも調べる
	targets  []navTarget // アクティブになりうるscreen。スライスのトップレベルのscreenと、その中のgoの遷移先
	statesAt map[*Screen][]*syntax.State
	entities []*syntax.State // entityのstate。どのノードでも調べる
}

type navTarget struct {
	sys *System
	scr *Screen
}

// goの文1つ。fromは、その文があるトリガーを含む、トップレベルのscreen。screenの外ならnil。
type navEdge struct {
	sys     *System
	from    *Screen
	stmt    *syntax.Go
	trigger string // goを書いたトリガー
}

// stateがどこにあるか。
type stateInfo struct {
	entity *syntax.Entity
	many   string  // manyの中のstateなら、manyの名前
	top    *Screen // screenのstateなら、トップレベルのscreen
}

func (m *Model) stateInfos() map[*syntax.State]stateInfo {
	if m.infos != nil {
		return m.infos
	}
	m.mustNotPrepare(preparedDecls, "stateInfos")
	m.infos = map[*syntax.State]stateInfo{}
	var walk func(e *syntax.Entity, many string, items []syntax.Item)
	walk = func(e *syntax.Entity, many string, items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.State:
				m.infos[it] = stateInfo{entity: e, many: many}
				for _, v := range it.Values {
					walk(e, many, v.Items)
				}
			case *syntax.Many:
				walk(e, it.Name, it.Items)
			}
		}
	}
	for _, sys := range m.Systems {
		for _, e := range sys.Entities {
			walk(e, "", e.Items)
		}
		for _, scr := range sys.Screens {
			top := sys.topOf(scr)
			for _, st := range scr.States {
				m.infos[st] = stateInfo{top: top}
			}
		}
	}
	for _, r := range m.directRefs() {
		m.infos[r.slot] = stateInfo{entity: r.from}
	}
	return m.infos
}

// トップレベルのscreenごとに、中のscreenのものも含めて、stateを返す。
func (m *Model) topStates(sys *System) map[*Screen][]*syntax.State {
	if m.tops == nil {
		m.tops = map[*System]map[*Screen][]*syntax.State{}
	}
	if m.tops[sys] == nil {
		m.mustNotPrepare(preparedDecls, "topStates")
		out := map[*Screen][]*syntax.State{}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			top := sys.topOf(scr)
			for _, sname := range sortedKeys(scr.States) {
				out[top] = append(out[top], scr.States[sname])
			}
		}
		m.tops[sys] = out
	}
	return m.tops[sys]
}

// そのscreenを含む、トップレベルのscreenを返す。
func (s *System) topOf(scr *Screen) *Screen {
	for scr != nil && scr.Parent != "" && s.Screens[scr.Parent] != nil {
		scr = s.Screens[scr.Parent]
	}
	return scr
}

func (m *Model) buildGraph(sl *slice) *graph {
	labels, _ := m.stateLabels()
	g := &graph{
		m: m, sl: sl,
		count:     map[*syntax.Entity]int{},
		tops:      map[*Screen]bool{},
		called:    map[*syntax.Entry]bool{},
		byEntry:   map[*syntax.Entry]*unit{},
		screenIDs: map[*Screen]int32{},
		activeIDs: map[*Screen]int32{},
		backIDs:   map[*Screen]int32{},
		unitList:  map[*Screen][]*unit{},
		recvLabels: map[int32]struct {
			text string
			id   int32
		}{},
		envSeen:  map[*Screen]bool{},
		keysAt:   map[*Screen][]stateKey{},
		outSeen:  map[outKey]struct{}{},
		resNames: map[string]int32{"": 0},
		lateSelf: map[int32]bool{},
		ids:      map[string]int32{},
		names:    []string{""},
		conts:    map[int32]func(env){},
		lates:    map[int32]func(env){},
		aborts:   map[int32]func(env){},
		callOf:   map[int32]*syntax.Call{},
		stopped:  map[*syntax.Call]map[string]bool{},
		leftVals: map[*syntax.Value]bool{},
		hidVals:  map[*syntax.Value]bool{},
		missing:  map[*syntax.Value]leaveSite{},
		pendOf:   map[int32]int32{},
		anyLate:  map[int32]int{},
		roots:    map[int32]*unit{},
		bads:     map[syntax.Item]map[string]string{},
		startBad: map[syntax.Item]map[string]string{},
		broken:   map[*syntax.Invariant]map[string]string{},
		brokenAt: map[*syntax.Invariant]map[string]trailAt{},
		dangling: map[syntax.Item]map[string]danglingEx{},
		neverAt:  map[*syntax.When]map[string]trailAt{},
		idemAt:   map[*syntax.Entry]trailAt{},
		badAt:    map[syntax.Item]map[string]trailAt{},
		nevers:   map[*syntax.When]map[string]string{},
		idem:     map[*syntax.Entry]string{},
		invs:     map[*unit][]unitInv{},
		trans:    newTransientTrack(sl),
		nest:     newNestTrack(sl, m),
	}
	facts := newFlowFacts()
	g.f = &flow{m: m, vars: map[string]*fvar{}, quiet: 1, initial: true, qualify: labels, graph: g, facts: &facts}
	g.w = &walker{
		f:        g.f,
		subjects: map[string]bool{},
		caseHits: map[*syntax.Case]int{},
		scenHits: map[*syntax.Scenario]int{},
		loose:    map[string]bool{},
	}
	g.w.onNever = func(wn *syntax.When, st pstate) {
		if g.freeing {
			return
		}
		if g.events != nil {
			*g.events = append(*g.events, fmt.Sprintf("never %p %s", wn, g.cur.label))
		}
		if g.replaying {
			return
		}
		if g.nevers[wn] == nil {
			g.nevers[wn] = map[string]string{}
		}
		if label := g.cur.label; g.nevers[wn][label] == "" {
			if g.neverAt[wn] == nil {
				g.neverAt[wn] = map[string]trailAt{}
			}
			g.neverAt[wn][label] = trailAt{node: g.expanding, step: g.stepLabel(), got: st.got}
			for _, k := range sortedKeys(st.env) {
				g.quietRead(func() { g.nevers[wn][label] = g.f.describe(st.env[k]) })
				break
			}
		}
	}
	g.w.onEnd = func(st pstate) {
		if st.fin != nil {
			st.fin(st)
		}
		b := g.nextBatch()
		for _, k := range sortedKeys(st.env) {
			*g.sink = append(*g.sink, gresult{env: st.env[k], name: st.name, got: st.got, pend: st.pend, cancel: st.cancel, batch: b})
		}
	}
	g.w.remote = g.remote
	for _, u := range sl.units {
		per := map[*syntax.Entity]int{}
		for _, e := range u.givens {
			per[e]++
		}
		for e, n := range per {
			if n > g.count[e] {
				g.count[e] = n
			}
		}
	}
	g.widenForSets()
	g.widenForUnique(sl)
	infos := m.stateInfos()
	for st := range sl.states {
		if top := infos[st].top; top != nil {
			g.tops[top] = true
		}
	}
	// 自分からは起きないentryは、このスライスの中のトリガーが呼び出すものだけ。
	// 呼び出し元がスライスの外にあるentryは、このスライスの中では、いつでも起きるトリガーとして読む。
	// 待っている呼び出しの間にも起きる。サーバーのentityは、ほかの利用者の端末からも変わるため。
	// 読まないと、そのentryが変えるentityの値に、このスライスでは1度も着かない。
	g.byEntry = m.byEntry
	g.called = map[*syntax.Entry]bool{}
	for _, u := range sl.units {
		for e := range u.calls {
			g.called[e] = true
		}
	}
	g.unitsAt = map[*Screen][]*unit{}
	g.statesAt = map[*Screen][]*syntax.State{}
	for _, u := range sl.units {
		switch {
		case u.top == nil:
			g.always = append(g.always, u)
		case g.tops[u.top]:
			g.unitsAt[u.top] = append(g.unitsAt[u.top], u)
		default:
			g.unitsAt[nil] = append(g.unitsAt[nil], u)
		}
	}
	for _, st := range sl.ordered {
		if top := infos[st].top; top != nil {
			g.statesAt[top] = append(g.statesAt[top], st)
		} else {
			g.entities = append(g.entities, st)
		}
	}
	var tops []*Screen
	for top := range g.tops {
		tops = append(tops, top)
	}
	sort.Slice(tops, func(a, b int) bool { return tops[a].Def.Name < tops[b].Def.Name })
	for _, top := range tops {
		g.targets = append(g.targets, m.navTargets()[top]...)
	}
	g.buildPerms()
	for _, start := range g.starts(sl) {
		g.intern(gnode{env: start})
	}
	prog := newProgress(m, sl)
	for id := 0; !g.partial; {
		for ; id < len(g.nodes) && !g.partial; id++ {
			g.expand(id)
			g.checkLimits()
			prog.tick(len(g.nodes))
		}
		// 展開の途中で見つかった、あとで処理を実行する呼び出しを、それより前のノードにも足す。足すと、新しいノードが
		// できることがあるので、展開を続ける。グラフを作り直すと、時間が倍になった。
		backlog := false
		for _, key := range sortedLate(g.anyLate) {
			since := g.anyLate[key]
			if since == 0 {
				continue
			}
			backlog = true
			g.anyLate[key] = 0
			for n := 0; n < since && !g.partial; n++ {
				// 見つけたノードが、自分の展開で、このキーのエッジをもう出していれば、作るエッジは全部重なる。
				// 実行はして（報告の記録は同じにする）、エッジは足さない
				clear(g.outSeen)
				g.dupOnly = g.lateSelf[key] && n == since-1
				g.lateEdge(n, key)
				g.dupOnly = false
				g.checkLimits()
			}
		}
		if !backlog {
			break
		}
	}
	if !g.partial {
		g.checkIdempotent()
		g.checkReaders()
	}
	prog.done(len(g.nodes))
	return g
}

// 上限で打ち切ったかを調べる。ノードの数には上限を置かない。打ち切るのは、1つのトリガーの組み合わせ（maxEnvs）と、
// トリガーの本体を1回読むあいだに終わる経路の数（maxPaths）。どちらも、グラフを作る途中で、1回の実行が大きすぎる
// ことを表す。
func (g *graph) checkLimits() {
	switch {
	case g.partial:
	case g.f.aborted:
		g.partial, g.limit = true, limitEnvs
	case g.w.aborted:
		g.partial, g.limit = true, limitPaths
	}
}

// グラフを途中でやめた理由。
const (
	limitEnvs = iota + 1
	limitPaths
	limitBindings
)

// entityの件の名前を返す。件の入れ替えは、名前の文字列を置き換えて行う。
// ほかの名前の一部と重ならないように、前後を「<」と「>」で囲む。
// 状態遷移グラフの展開で、組み合わせの値ごとに呼ぶので、作った名前を覚える。verifyGraphMemo では、覚えた名前を、作り直した名前と比べる
func (g *graph) inst(e *syntax.Entity, i int) string {
	names := g.instNames[e]
	if i >= len(names) {
		for j := len(names); j <= i; j++ {
			names = append(names, g.instSlow(e, j))
		}
		if g.instNames == nil {
			g.instNames = map[*syntax.Entity][]string{}
		}
		g.instNames[e] = names
	}
	if verifyGraphMemo && names[i] != g.instSlow(e, i) {
		panic(fmt.Sprintf("inst: the remembered name differs from the one built again: %q, %q", names[i], g.instSlow(e, i)))
	}
	return names[i]
}

// inst と同じ。覚えずに作る。
func (g *graph) instSlow(e *syntax.Entity, i int) string {
	return "<" + g.m.owner[e] + "." + e.Name + "#" + strconv.Itoa(i+1) + ">"
}

// givenを、ノードが持つentityに関連づける方法の全部を返す。
func (g *graph) bindings(givens map[string]*syntax.Entity) []map[string]string {
	out := []map[string]string{{}}
	for _, name := range sortedKeys(givens) {
		e := givens[name]
		var next []map[string]string
		for _, base := range out {
			for i := 0; i < g.count[e]; i++ {
				b := make(map[string]string, len(base)+1)
				for k, v := range base {
					b[k] = v
				}
				b[name] = g.inst(e, i)
				next = append(next, b)
			}
		}
		if len(next) > maxBindings {
			if !g.partial {
				g.partial, g.limit = true, limitBindings
			}
			return out
		}
		if len(next) > 0 {
			out = next
		}
	}
	return out
}

// 「まだ何もしていない別のレコード」の名前。ノードが持つ件（count）の次の番号。ノードには入れない。
// トリガーがその件の state を読むと、組み合わせに無いので、初期値で入る（flow.split の initial）。
func (g *graph) freshInst(e *syntax.Entity) string {
	return g.inst(e, g.count[e])
}

// 呼び出しごとに別のレコードとして読む given を、ノードが持つ件のほかに、まだ何もしていない別のレコードにも結びつける。
// 件を足すと、組み合わせの数が掛け算で増える（ネットショップの見本の check が、0.5秒から142秒になった）。
// そこで、トリガーが変えない given だけ、別のレコードに結びつけ、終わったところで、その件の値を組み合わせから外す。
// 結びつけるのは、スライスの中のトリガーが呼んで、続けて読むentryだけ（deliver）。ノードから起きるトリガー
// （呼び出し元がスライスの外のentry、画面の操作）にも結びつけると、サーバーだけの大きい題材の check の命令数が
// 22%増えた。続けて読むentryだけなら、0.5%から1.5%。
// 作った鍵とは別の鍵を読む、のような経路を探す。別のレコードが初期値のほかの値を取る場合（ほかの利用者が作った鍵）は、
// 探さない。待つ呼び出しがあるトリガーと、manyのstateを持つentityは、外す時点が決まらないので、結びつけない。
// 1つの結びつけで、別のレコードにするgivenは1つだけ（結びつけの数を、givenの数だけ増やす）。
func (g *graph) withFresh(u *unit, binds []map[string]string) []map[string]string {
	if !g.waitless(u) {
		return binds
	}
	infos := g.m.stateInfos()
	written := map[*syntax.Entity]bool{}
	for st := range u.writes {
		if e := infos[st].entity; e != nil {
			written[e] = true
		}
	}
	for st := range u.reads {
		if info := infos[st]; info.entity != nil && info.many != "" {
			written[info.entity] = true
		}
	}
	// スライスの中のほかのトリガーが値を変えないentityは、件がいつも初期値なので、別のレコードと同じ経路になる。結びつけない。
	changed := map[*syntax.Entity]bool{}
	for _, o := range g.sl.units {
		if o == u {
			continue
		}
		for st := range o.writes {
			if e := infos[st].entity; e != nil {
				changed[e] = true
			}
		}
	}
	out := binds
	for _, name := range sortedKeys(u.givens) {
		e := u.givens[name]
		if written[e] || !changed[e] || g.count[e] == 0 {
			continue
		}
		for _, b := range binds {
			nb := make(map[string]string, len(b))
			for k, v := range b {
				nb[k] = v
			}
			nb[name] = g.freshInst(e)
			out = append(out, nb)
		}
	}
	return out
}

// 結びつけ b が、別のレコードにしたgivenの件の名前の頭（「<…#n>.」）。無ければ空。
func (g *graph) freshPrefixes(u *unit, b map[string]string) []string {
	var out []string
	for name, e := range u.givens {
		if b[name] == g.freshInst(e) {
			out = append(out, g.freshInst(e)+".")
		}
	}
	return out
}

// 別のレコードの値を、組み合わせから外す。
func dropFresh(e env, prefixes []string) env {
	for _, p := range prefixes {
		e = e.without(p)
	}
	return e
}

// トリガーの本体（呼ぶprocessの中を含む）に、ほかのsystemの呼び出しが無いか。entryを呼ぶと、その中を読むので、呼び出しとして数える。
func (g *graph) waitless(u *unit) bool {
	if v, ok := g.noWait[u]; ok {
		return v
	}
	ok := true
	seen := map[*syntax.Process]bool{}
	var walk func(items []syntax.Item, sc scope)
	walk = func(items []syntax.Item, sc scope) {
		walkItems(items, func(it syntax.Item) {
			c, isCall := it.(*syntax.Call)
			if !isCall || c.Self || c.Inline {
				return
			}
			if len(c.Target) == 2 {
				ok = false
				return
			}
			if p, def := g.f.findProcess(c.Target[0], sc); p != nil && !seen[p] {
				seen[p] = true
				psc := sc
				psc.screen = def
				walk(p.Body, psc)
			}
		})
	}
	walk(u.body, u.sc)
	if g.noWait == nil {
		g.noWait = map[*unit]bool{}
	}
	g.noWait[u] = ok
	return ok
}

// ノード1つから出るエッジを、全部作る。
func (g *graph) expand(id int) {
	g.expanding = id
	g.cutSeen = false
	defer func() {
		if g.cutSeen {
			if g.cutAt == nil {
				g.cutAt = map[int]bool{}
			}
			g.cutAt[id] = true
		}
	}()
	clear(g.outSeen)
	g.inExpand, g.lateStart = true, false
	n := g.nodes[id]
	// トリガーが起きるエッジ。待っているノードからも出る。
	units, ok := g.unitList[n.active]
	if !ok {
		units = append(append([]*unit{}, g.always...), g.unitsAt[n.active]...)
		g.unitList[n.active] = units
	}
	for _, u := range units {
		if e, ok := u.at.(*syntax.Entry); ok && g.called[e] {
			continue
		}
		binds := g.bindsOf(u)
		// 起動の操作は、終了している状態から起きる。グラフは終了している状態を持たないので、終了と起動を1つのエッジで読む。
		// 終了すると exit reset のstateは初期値に戻るので、戻してから読む（待ちのキャンセルは arrive）
		nenv := n.env
		if g.launcher(u) {
			nenv = g.dropReset(n.env, u.sc.sys)
		}
		for bi := range binds {
			ub := &binds[bi]
			b, label := ub.b, ub.label
			// トリガーの名前の置き換え（alias）は、呼び出し先やprocessの中で、新しい対応を作って書く。
			// トリガーの本体の対応は空のままなので、作らない（書けばpanicする）
			fc := fctx{sc: u.sc, same: b}
			if !g.canStart(u, nenv, fc) {
				continue
			}
			g.cur, g.resumed, g.busy, g.step = u, false, len(n.waits), label
			// 呼び出し元がこのスライスの外にあるentryは、ほかのスライスで待ちながら読まれていれば、
			// ここでは中の呼び出しを待たずに、1つのエッジで最後まで読む。
			// 待ちながら読むと、その待ちと、このスライスの待ちの組み合わせが、掛け算で増える。
			saved := g.w.remote
			if e, ok := u.at.(*syntax.Entry); ok && g.m.called[e] && g.m.waited[e] {
				g.w.remote = nil
			}
			free := g.readsFree(u)
			if free {
				g.f.free = func(v *fvar) bool { return !g.sl.states[sliceState(v)] }
				g.freeing = true
			}
			busy := 0
			if g.busy > 0 {
				busy = 1
			}
			prefix := ub.key[busy]
			res := g.memoRun(ub.mkey[busy], nenv, func() {
				// 始まりの組み合わせは、覚え書きが読んだキーに入るように、記録しながら作り直す。
				// 入れ子の画面の親のstateとdoの条件を読み、組み合わせに無いstateを初期値で足す。
				freeFn := g.f.free
				g.f.free = nil
				start := g.start(u, nenv, fc)
				g.f.free = freeFn
				var tracks []invTrack
				if !free {
					tracks = g.track(nil, u, fc, start)
				}
				st := pstate{env: start, path: label, fin: func(s pstate) { g.finish(s, u) }, tracks: tracks}
				g.w.walk(statements(u.body), 0, st, fc, nil, g.w.end, func(name string, s pstate) {
					s.name = name
					g.w.end(s)
				})
			}, func() string { return prefix + nenv.encode() })
			g.w.remote = saved
			if free {
				g.f.free, g.freeing = nil, false
			}
			if ub.lid == 0 {
				ub.lid = g.id(label)
			}
			lid := ub.lid
			for _, r := range res {
				if free {
					r.env = g.inSlice(r.env)
				}
				g.arrive(id, u, lid, r, 0)
			}
		}
	}
	// 待っている呼び出しの結果を受け取るエッジ。
	for i, key := range n.waits {
		if i > 0 && n.waits[i-1] == key {
			continue
		}
		rl := g.recvLabels[key]
		if rl.text == "" {
			rl.text = labelReceive + withoutMembers(g.names[key])
		}
		g.cur, g.resumed, g.busy, g.step = g.rootOf(key), true, len(n.waits)-1, rl.text
		res := g.memoKey('w', key, n.env, g.conts)
		if rl.id == 0 {
			rl.id = g.id(rl.text)
		}
		g.recvLabels[key] = rl
		lid := rl.id
		for _, r := range res {
			g.arrive(id, g.cur, lid, r, key)
		}
	}
	// 呼び出し先が、あとで処理を実行するエッジ。応答が届かなかった呼び出しの相手は、あとでいつ処理をしてもよいので、
	// フラグをノードに持たずに、どのノードからも、いつでも起きるものとして読む。何回でも起きる、と読むので、実際より広い。
	// アプリから見れば、同じ会員の別の端末がその処理を起こした場合と区別がつかない。相手の中の呼び出しは待たずに、
	// 1つのエッジで読む（中の待ちは、その相手をふつうに呼び出す経路で調べている）。
	// フラグをノードに持つと、そのフラグが、ほかのstate（届け先の選択の画面の値など）と掛け算になっていた。
	g.lateStart = true
	for _, key := range sortedLate(g.anyLate) {
		g.lateEdge(id, key)
	}
	g.environment(id)
	g.inExpand = false
}

// ノード1つから、呼び出し先があとで処理を実行するエッジを出す。
func (g *graph) lateEdge(id int, key int32) {
	n := g.nodes[id]
	g.cur, g.resumed, g.busy, g.step = g.rootOf(key), true, len(n.waits), labelLate+withoutMembers(g.names[key])
	saved := g.w.remote
	g.w.remote = nil
	res := g.memoKey('L', key, n.env, g.lates)
	g.w.remote = saved
	lid := g.id(labelLate + withoutMembers(g.names[key]))
	for _, r := range res {
		g.arrive(id, g.cur, lid, r, 0)
	}
}

func sortedLate(m map[int32]int) []int32 {
	var out []int32
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out
}

// 画面 s の、prefix で始まるラベルの番号。番号は、初めて引いたときに振る（g.id と同じ順）。
func (g *graph) labelID(ids map[*Screen]int32, prefix string, s *Screen) int32 {
	if id, ok := ids[s]; ok {
		return id
	}
	id := g.id(prefix + s.Def.Name)
	ids[s] = id
	return id
}

// 文字列の番号を返す。
func (g *graph) id(s string) int32 {
	if i, ok := g.ids[s]; ok {
		return i
	}
	i := int32(len(g.names))
	g.ids[s] = i
	g.names = append(g.names, s)
	return i
}

// unitのgivenの割り当て1つと、expandで使う文字列。
type unitBind struct {
	b     map[string]string
	label string    // エッジのラベル。同じentityを2件以上使うスライスでは、割り当てを添える
	key   [2]string // 経路の結果を覚えるキーの前半。ほかに呼び出しが進んでいないとき、進んでいるとき
	mkey  [2]memoPrefix
	lid   int32 // labelの番号。初めてエッジを作るときに振る（番号を振る時点は、前と同じ）
}

// unitの割り当ての一覧を返す。初めて呼んだときに作って、覚えておく。
// g.countは、グラフを広げ始める前に決まるので、そのあとに呼べば、作り直さなくてよい。
// 大きいスライスでは、ノードごとに割り当てと文字列を作り直すのに、expandの1割を使っていた（2026-12-25）。
func (g *graph) bindsOf(u *unit) []unitBind {
	if bs, ok := g.unitBinds[u]; ok {
		return bs
	}
	many := false
	for _, c := range g.count {
		many = many || c > 1
	}
	var bs []unitBind
	for _, b := range g.bindings(u.givens) {
		text := bindingText(b)
		label := u.label
		if many && len(b) > 0 {
			label += " [" + text + "]"
		}
		if g.trans != nil && g.m.userLike(u.at) {
			g.trans.user[label] = true
		}
		bs = append(bs, unitBind{b: b, label: label, key: [2]string{fmt.Sprintf("t%p|%s|%v|", u, text, false), fmt.Sprintf("t%p|%s|%v|", u, text, true)},
			mkey: [2]memoPrefix{{kind: 't', u: u, bind: text}, {kind: 't', u: u, bind: text, busy: true}}})
	}
	if g.unitBinds == nil {
		g.unitBinds = map[*unit][]unitBind{}
	}
	g.unitBinds[u] = bs
	return bs
}

func bindingText(b map[string]string) string {
	var parts []string
	for _, name := range sortedKeys(b) {
		parts = append(parts, name+"="+b[name])
	}
	return strings.Join(parts, ", ")
}

// 経路を読み、結果を集める。
// トリガー（と、それが呼び出すentry）が、スライスの外のstateを読むかどうか。
// ノードの展開のたびに呼ぶので、トリガーごとに1回だけ求める。verifyGraphMemo では、覚えた値を、求め直した値と比べる
func (g *graph) readsOutside(u *unit) bool {
	r, ok := g.outside[u]
	if !ok {
		r = g.readsOutsideSlow(u)
		if g.outside == nil {
			g.outside = map[*unit]bool{}
		}
		g.outside[u] = r
	}
	if verifyGraphMemo && r != g.readsOutsideSlow(u) {
		panic(fmt.Sprintf("readsOutside: the remembered result differs from the one built again: %q", u.label))
	}
	return r
}

// readsOutside と同じ。覚えずに求める。
func (g *graph) readsOutsideSlow(u *unit) bool {
	for st := range u.reads {
		if !g.sl.states[st] {
			return true
		}
	}
	return false
}

// トリガーが、スライスの外のstateを、どの値でもよいものとして読むか。読んだあとは、組み合わせから外す。
// 呼び出し元がこのスライスの外にあるentryと、go push で離れるだけのトリガー。
// 待っている呼び出しの続きでは、外のstateの食い違いを調べない（mismatch）。
func (g *graph) readsFree(u *unit) bool {
	if u == nil {
		return false
	}
	if e, ok := u.at.(*syntax.Entry); ok && g.m.called[e] && g.m.waited[e] {
		return g.readsOutside(u)
	}
	return g.sl.leavers[u] && g.readsOutside(u)
}

// 組み合わせから、スライスの外のstateを外す。
func (g *graph) inSlice(e env) env {
	ne := g.f.newEnv()
	if !copyByIndex(e, ne) {
		return g.inSliceByName(e)
	}
	ne = keepByIndexAt(e, ne, func(i int, _ int16) bool { return g.inSliceAt(e, i) })
	if verifyGraphMemo {
		mustSameEnv("inSlice", ne, g.inSliceByName(e))
	}
	return ne
}

// 組み合わせの番号 i の state が、スライスの中か。番号ごとに1回だけ求める。名前の変数が、まだ登録されていないときは、覚えない
func (g *graph) inSliceAt(e env, i int) bool {
	if i < len(g.sliceAt) && g.sliceAt[i] != 0 {
		return g.sliceAt[i] == 1
	}
	v := g.varAt(e, i)
	if v == nil {
		return true
	}
	for len(g.sliceAt) <= i {
		g.sliceAt = append(g.sliceAt, 0)
	}
	g.sliceAt[i] = 2
	if g.sl.states[sliceState(v)] {
		g.sliceAt[i] = 1
	}
	return g.sliceAt[i] == 1
}

// inSlice と同じ。名前で読んで、名前で入れる。
func (g *graph) inSliceByName(e env) env {
	ne := g.f.newEnv()
	for _, k := range e.keys() {
		if v := g.f.vars[k]; v != nil && !g.sl.states[sliceState(v)] {
			continue
		}
		ne.put(k, e.val(k))
	}
	return ne
}

// 待っている呼び出しのキーの続き（tableに登録したもの）を、覚え書きで引くか、読む。
// 続きが、入れ替えた件で登録してあれば、入れ替えた組み合わせで引き、結果を戻す。
func (g *graph) memoKey(kind byte, key int32, e env, table map[int32]func(env)) []gresult {
	orig, p := g.origin(key, table)
	run := table[orig]
	if run == nil {
		return nil
	}
	x := e
	if p != nil {
		x = p.env(e)
	}
	res := g.memoRun(memoPrefix{kind: kind, n: orig, busy: g.busy > 0}, x, func() { run(x) }, func() string {
		return fmt.Sprintf("%c%d|%v|", kind, key, g.busy > 0) + e.encode()
	})
	if p == nil {
		return res
	}
	out := make([]gresult, len(res))
	for i, r := range res {
		out[i] = p.inv.result(r)
	}
	return out
}

// 結果を出す箇所の番号を、新しく振る。
func (g *graph) nextBatch() int32 {
	g.batch++
	return g.batch
}

func (g *graph) collect(run func()) []gresult {
	var out []gresult
	prev := g.sink
	g.sink = &out
	run()
	g.sink = prev
	return out
}

// トリガーが、そのノードで起きるなら、始まりの組み合わせを返す。起きなければnil。
// startと同じ判定で、組み合わせの集まりを作らない。
func (g *graph) canStart(u *unit, e env, fc fctx) bool {
	if u.while != nil {
		return g.start(u, e, fc) != nil
	}
	f := g.f
	if u.top != nil && g.tops[u.top] {
		for _, scr := range u.sc.sys.chain(u.sc.screen) {
			for sl := scr.In; sl.State != nil; sl = g.m.nest[sl.State] {
				key, _ := f.register("", sl.State, false)
				e = f.ensure(e, key)[0]
				if e.val(key) != valueIndex(sl.State, sl.Value) {
					return false
				}
			}
		}
	}
	return true
}

func (g *graph) start(u *unit, e env, fc fctx) envSet {
	f := g.f
	if u.top != nil && g.tops[u.top] {
		for _, scr := range u.sc.sys.chain(u.sc.screen) {
			for sl := scr.In; sl.State != nil; sl = g.m.nest[sl.State] {
				key, _ := f.register("", sl.State, false)
				e = f.ensure(e, key)[0]
				if e.val(key) != valueIndex(sl.State, sl.Value) {
					return nil
				}
			}
		}
	}
	set := envSet{}
	set.add(e)
	if u.while != nil {
		set = f.filter(set, u.while, fc)
	}
	if len(set) == 0 {
		return nil
	}
	return set
}

// 経路が、ほかのsystemの呼び出しに到達したときに呼ばれる。そこで経路を止めて、待っているノードへのエッジにする。
// 結果を受け取ってからの続きは、呼び出しの場所ごとに1つ持つ。
func (g *graph) remote(c *syntax.Call, sys *System, st pstate, fc fctx, whens []*syntax.When, outcome func(string, pstate), next func(pstate)) {
	_, line := c.Pos()
	// 待つ前に、このトリガーが成り立たなくしたinvariantを、キーに含める。続きは、キーごとに1つ持つので、
	// 経路ごとに違うことは、キーに入れておく。
	tracks, mine := g.suspend(st)
	name := st.path + "@" + strconv.Itoa(line) + ":" + strings.Join(c.Target, ".") + mine
	// 続きは、キーごとに1つ持つので、呼び出し先の中でstateの条件で決まらない分岐を通った経路は、分ける
	if st.opaque {
		name += "?"
	}
	if len(g.m.existStates) > 0 {
		name += g.overflowName(fc)
	}
	if len(g.m.starSets) == 0 {
		g.suspendAt(c, sys, st, fc, whens, outcome, next, name, nil, tracks)
		return
	}
	// 集合に入っている件は、続きごとに持つ。同じトリガーが同時に進んでも、続きは、自分の始めに入っていた件を読む
	for _, group := range g.byMembers(st.env) {
		part := st
		part.env = group.envs
		g.suspendAt(c, sys, part, fc, whens, outcome, next, name+group.name(), group.flags, tracks)
	}
}

// remoteの続き。名前 name の呼び出しで、経路を止める。flags は、続きが読む、集合に入っている件。
func (g *graph) suspendAt(c *syntax.Call, sys *System, st pstate, fc fctx, whens []*syntax.When, outcome func(string, pstate), next func(pstate), name string, flags []string, tracks []invTrack) {
	key := g.id(name)
	if g.conts[key] == nil {
		g.roots[key] = g.cur
		g.callOf[key] = c
		base := st
		base.pend, base.cancel, base.selfN = nil, nil, 0
		base.got = recv{}
		base.acted = true
		base.tracks = tracks
		g.conts[key] = func(e env) {
			s := base
			s.env = envSet{}
			s.env.add(withFlags(e, flags))
			s.tracks = g.resume(base.tracks, s.env)
			g.deliver(c, sys, s, fc, key, whens, outcome, next)
		}
		if w := cancelWhen(c); w != nil {
			g.aborts[key] = func(e env) {
				set := envSet{}
				set.add(withFlags(e, flags))
				// 待つ間にstateが変わっていれば、遷移元に合わないことを報告する。結果を受け取ったあとと同じ。
				// 待つのをやめた呼び出しが tx の中なら、中の遷移を取り消してから読む（2026-12-27）
				undone := g.f.txUndoSet(set)
				txUndone := g.txUndone
				g.txUndone = strings.Join(sortedKeys(undone), "\x01") != strings.Join(sortedKeys(set), "\x01")
				set = undone
				resumed := g.resumed
				g.resumed = true
				ft, _ := g.f.run(w.Body, set, fc)
				g.resumed = resumed
				g.txUndone = txUndone
				b := g.nextBatch()
				for _, k := range sortedKeys(ft) {
					*g.sink = append(*g.sink, gresult{env: ft[k], batch: b})
				}
			}
		}
		if pname := g.pendKey(c, sys, fc); pname != "" {
			pkey := g.id(pname)
			g.pendOf[key] = pkey
			if g.lates[pkey] == nil {
				g.roots[pkey] = g.cur
				g.lates[pkey] = func(e env) { g.late(c, sys, e, fc, pname) }
			}
		}
	}
	if _, ok := g.txWaits[key]; !ok {
		for _, e := range st.env {
			if tags := txTags(e); len(tags) > 0 {
				if g.txWaits == nil {
					g.txWaits = map[int32][]string{}
				}
				g.txWaits[key] = tags
			}
			break
		}
	}
	b := g.nextBatch()
	for _, k := range sortedKeys(st.env) {
		*g.sink = append(*g.sink, gresult{env: st.env[k], wait: key, got: st.got, pend: st.pend, cancel: st.cancel, batch: b})
	}
}

// 呼び出し先があとで処理を実行する場合のキーを返す。呼び出し先がstateを変えないなら""。
func (g *graph) pendKey(c *syntax.Call, sys *System, fc fctx) string {
	if op := sys.Operations[c.Target[1]]; op != nil {
		changes := false
		for _, it := range op.Items {
			if o, ok := it.(*syntax.Outcome); ok && hasMove(o.Body) {
				changes = true
			}
		}
		if !changes {
			return ""
		}
		args := make([]string, len(c.Args))
		for i, a := range c.Args {
			args[i] = fc.inst(a)
		}
		return strings.Join(c.Target, ".") + "(" + strings.Join(args, ", ") + ")"
	}
	if u := g.byEntry[sys.Entries[c.Target[1]]]; u != nil && len(u.writes) > 0 {
		return strings.Join(c.Target, ".")
	}
	return ""
}

// 呼び出しの結果を受け取って、続きを読む。呼び出し先の処理は、この時点で実行されたものとして読む。
// maybe appliedのfailは、呼び出し先が処理を実行しない場合と、あとで実行するかもしれない場合に分ける。
func (g *graph) deliver(c *syntax.Call, sys *System, s pstate, fc fctx, key int32, whens []*syntax.When, outcome func(string, pstate), next func(pstate)) {
	f := g.f
	maybe := g.m.maybeFails(sys)
	// 宣言に無い名前は、shapeのfail。
	unknown := func(name string) {
		s := s
		s.got = recv{name, true}
		g.gotNow = s.got
		defer func() { g.gotNow = recv{} }()
		outcome(name, s)
		if pkey := g.pendOf[key]; maybe[name] && pkey != 0 {
			s2 := s
			s2.pend = append(append([]int32{}, s.pend...), pkey)
			outcome(name, s2)
		}
	}
	if op := sys.Operations[c.Target[1]]; op != nil {
		s = s.unsure()
		octx, outcomes, results, _ := f.opInfo(sys, op, c, fc)
		apply := func(o *syntax.Outcome) envSet {
			ft, _ := f.run(o.Body, s.env, octx)
			return ft
		}
		if len(whens) == 0 {
			if len(results) == 1 {
				s.got = recv{results[0].Name, results[0].Fail}
				g.gotNow = s.got
				s.env = apply(results[0])
			}
			next(s)
			g.gotNow = recv{}
			return
		}
		for _, wn := range whens {
			if o := outcomes[wn.Name]; o != nil {
				s2 := s
				s2.got = recv{o.Name, o.Fail}
				g.gotNow = s2.got
				if s2.env = apply(o); len(s2.env) > 0 {
					outcome(wn.Name, s2)
				}
				g.gotNow = recv{}
				continue
			}
			unknown(wn.Name)
		}
		return
	}
	entry := sys.Entries[c.Target[1]]
	u := g.byEntry[entry]
	if entry == nil || u == nil || len(s.path) > 2000 {
		if len(whens) == 0 {
			next(s)
		}
		for _, wn := range whens {
			outcome(wn.Name, s)
		}
		return
	}
	// entryを、最後まで読む。entryのgivenは、呼び出し元のgivenとつながっていないので、関連づけ方の全部を読む。
	// entryの中の呼び出しも、待っているノードになる。
	received := map[string]bool{}
	for _, wn := range whens {
		received[wn.Name] = true
	}
	declared := map[string]bool{}
	fails := map[string]bool{}
	g.m.collectReturns(entry.Body, u.sc, func(r *syntax.Return) {
		declared[r.Name] = true
		fails[r.Name] = fails[r.Name] || r.Fail
	})
	// 呼び出し元が引数で渡したgivenは、呼び出し元と同じ1件に結びつける（2026-12-28）
	fixed := map[string]string{}
	for i, p := range entry.Params {
		if i < len(c.Args) {
			if inst := fc.inst(c.Args[i]); strings.HasPrefix(inst, "<") {
				fixed[p.Name] = inst
			}
		}
	}
	for _, b := range g.withFresh(u, g.bindings(u.givens)) {
		if !sameFixed(b, fixed) {
			continue
		}
		fresh := g.freshPrefixes(u, b)
		se := s
		se.path = g.names[key] + "[" + bindingText(b) + "]"
		se.callee, se.opaque = s.callee || neverOnResult(whens), false
		ectx := fctx{sc: u.sc, alias: map[string]string{}, same: b}
		se.tracks = g.track(s.tracks, u, ectx, s.env)
		g.w.walk(statements(u.body), 0, se, ectx, nil, func(pstate) {}, func(name string, s2 pstate) {
			// 呼び出したentryが終わった時点で、entryのinvariantを調べる。
			s2.name = name
			g.finish(s2, u)
			s2.name, s2.tracks = "", untrack(s2.tracks, u)
			s2.path = s.path
			byState := s2.callee && !s2.opaque
			s2.callee, s2.opaque = s.callee, s.opaque || s.callee && s2.opaque
			if len(fresh) > 0 {
				dropped := envSet{}
				for _, e := range s2.env {
					dropped.add(dropFresh(e, fresh))
				}
				s2.env = dropped
			}
			s2.got = recv{name, fails[name]}
			g.gotNow = s2.got
			if g.detaching && g.cur != nil && fc.sc.sys == g.cur.sc.sys {
				// 呼び出し元は、もう待っていない。結果を返さずに終える
				g.w.end(s2)
				g.gotNow = recv{}
				return
			}
			switch {
			case len(whens) == 0:
				next(s2)
			case received[name]:
				s2.byState = byState
				outcome(name, s2)
			}
			g.gotNow = recv{}
		})
	}
	for _, wn := range whens {
		if !declared[wn.Name] {
			unknown(wn.Name)
		}
	}
}

// 呼び出し先が、あとで処理を実行する場合を読む。結果は、誰も受け取らない。
func (g *graph) late(c *syntax.Call, sys *System, e env, fc fctx, key string) {
	f := g.f
	set := envSet{}
	set.add(e)
	if op := sys.Operations[c.Target[1]]; op != nil {
		octx, outcomes, _, _ := f.opInfo(sys, op, c, fc)
		for _, name := range sortedKeys(outcomes) {
			got := recv{name, outcomes[name].Fail}
			g.gotNow = got
			ft, _ := f.run(outcomes[name].Body, set, octx)
			g.gotNow = recv{}
			b := g.nextBatch()
			for _, k := range sortedKeys(ft) {
				*g.sink = append(*g.sink, gresult{env: ft[k], got: got, batch: b})
			}
		}
		return
	}
	entry := sys.Entries[c.Target[1]]
	u := g.byEntry[entry]
	if u == nil {
		return
	}
	fails := map[string]bool{}
	g.m.collectReturns(entry.Body, u.sc, func(r *syntax.Return) { fails[r.Name] = fails[r.Name] || r.Fail })
	for _, b := range g.bindings(u.givens) {
		ectx := fctx{sc: u.sc, alias: map[string]string{}, same: b}
		st := pstate{env: set, path: key + "~[" + bindingText(b) + "]", fin: func(s pstate) { g.finish(s, u) }, tracks: g.track(nil, u, ectx, set)}
		g.w.walk(statements(u.body), 0, st, ectx, nil, func(pstate) {}, func(name string, s2 pstate) {
			s2.got = recv{name, fails[name]}
			g.gotNow = s2.got
			g.w.end(s2)
			g.gotNow = recv{}
		})
	}
}

// 組み合わせ e が、reach のどれかと同じか。encode の文字列を作らずに、末尾の unset を除いた値の並びを比べる。
// verifyGraphMemo では、encode の文字列で比べた結果と同じことを確かめる
func reached(reach []env, e env) bool {
	found := slices.ContainsFunc(reach, func(r env) bool { return slices.Equal(setValues(r), setValues(e)) })
	if verifyGraphMemo {
		if want := slices.ContainsFunc(reach, func(r env) bool { return r.encode() == e.encode() }); want != found {
			panic(fmt.Sprintf("reached: the result differs from the one compared by encoded strings: %v", e.v))
		}
	}
	return found
}

// 値の並びから、末尾の unset を除いたもの。
func setValues(e env) []int16 {
	n := len(e.v)
	for n > 0 && e.v[n-1] == unset {
		n--
	}
	return e.v[:n]
}

// idempotentと宣言したentryを調べる。
//
// 冪等とは、2回実行したあとのstateが、1回で到達できるstateのどれかになること。
// 1回目が途中で失敗して、2回目が先へ進むのは、冪等のうち。2回目のあとのstateが、1回で最後まで進んだ場合と同じになる。
// 進んでいる呼び出しの無いノードの全部から、同じgivenの関連づけで、続けて2回読む。あいだに、ほかのトリガーは挟まない。
func (g *graph) checkIdempotent() {
	type end struct {
		name string
		env  env
	}
units:
	for _, u := range g.sl.units {
		entry, ok := u.at.(*syntax.Entry)
		// スライスの外のstateを読むentryは、ここでは調べない。呼び出し元のスライスで、読むstateを全部持って調べる。
		if !ok || !entry.Idempotent || g.readsOutside(u) {
			continue
		}
		// 1回の実行の結果は、開始のenvとgivenの割り当て、それにentryが読んだstateの値だけで決まる。fc.aliasは、
		// 実行の中で書き換えない。2回目の実行の開始のenvは、ほかのノードのenvと同じことが多く、読むstateも少ないので、
		// グラフの経路と同じ覚え書き（memoRun）で使い回す。
		// 大きいスライスでは、この検査が、グラフを作る時間の半分を占めていた（2026-12-25）。
		binds := g.bindings(u.givens)
		// 状態を変える entry を呼ぶ entry は、呼んだ先の処理まで読む。フロー解析（f.run）は、entry の呼び出しを
		// 読まないので、呼んだ先で重ねて進む分が数えられない
		forwards := g.m.callsWritingEntry(u)
		once := func(e env, fc fctx, bi int) []end {
			res := g.memoRun(memoPrefix{kind: 'i', u: u, n: int32(bi)}, e, func() {
				if forwards {
					g.runThrough(u, e, fc)
					return
				}
				set := envSet{}
				set.add(e)
				g.resumed = false
				ft, rets := g.f.run(u.body, set, fc)
				b := g.nextBatch()
				for _, k := range sortedKeys(ft) {
					*g.sink = append(*g.sink, gresult{env: ft[k], batch: b})
				}
				for _, name := range sortedKeys(rets) {
					b := g.nextBatch()
					for _, k := range sortedKeys(rets[name]) {
						*g.sink = append(*g.sink, gresult{env: rets[name][k], name: name, batch: b})
					}
				}
			}, func() string { return fmt.Sprintf("i%p|%d|", u, bi) + e.encode() })
			out := make([]end, len(res))
			for i, r := range res {
				out[i] = end{r.name, r.env}
			}
			return out
		}
		// 1回目の実行の結果の組み合わせ。ノードと割り当てごとに使い直す
		var reach []env
		for ni, n := range g.nodes {
			if len(n.waits) > 0 {
				continue
			}
			for bi, b := range binds {
				// このentryは、もう警告した。調べを打ち切って、次のunitへ進む。
				if g.idem[entry] != "" {
					continue units
				}
				fc := fctx{sc: u.sc, alias: map[string]string{}, same: b}
				first := once(n.env, fc, bi)
				reach = reach[:0]
				for _, r := range first {
					reach = append(reach, g.normalize(r.env))
				}
				for _, r1 := range first {
					for _, r2 := range once(r1.env, fc, bi) {
						after := g.normalize(r2.env)
						if reached(reach, after) {
							continue
						}
						g.idemAt[entry] = trailAt{node: ni}
						g.idem[entry] = fmt.Sprintf("starting state: %s. the first run ends with %q, the second with %q. state after the second run: %s", g.describe(gnode{env: n.env}), r1.name, r2.name, g.describe(gnode{env: after}))
						break
					}
					if g.idem[entry] != "" {
						break
					}
				}
			}
		}
	}
}

// entry u の本体を、組み合わせ e から、呼び出し先の処理を待たずに実行したものとして最後まで読み、終わりを
// g.sink に出す。never と invariant の報告は、ここではしない（ノードの展開が調べる）。
func (g *graph) runThrough(u *unit, e env, fc fctx) {
	set := envSet{}
	set.add(e)
	g.cur, g.resumed, g.busy = u, false, 0
	key := g.id(u.label)
	remote, onEnd, replaying := g.w.remote, g.w.onEnd, g.replaying
	defer func() { g.w.remote, g.w.onEnd, g.replaying = remote, onEnd, replaying }()
	g.replaying = true
	out := func(name string, s pstate) {
		b := g.nextBatch()
		for _, k := range sortedKeys(s.env) {
			*g.sink = append(*g.sink, gresult{env: s.env[k], name: name, batch: b})
		}
	}
	g.w.onEnd = func(s pstate) { out(s.name, s) }
	g.w.remote = func(c *syntax.Call, sys *System, st pstate, cfc fctx, whens []*syntax.When, outcome func(string, pstate), next func(pstate)) {
		g.deliver(c, sys, st, cfc, key, whens, outcome, next)
	}
	g.w.walk(statements(u.body), 0, pstate{env: set, path: u.label}, fc, nil, func(s pstate) { out("", s) }, out)
}

// トリガーに適用されるinvariant1つ。screenのinvariantは、そのscreenがアクティブな間だけ調べる。
type unitInv struct {
	inv    *syntax.Invariant
	screen bool
	// 「subsets」を破っていないかを調べる。inv は、報告の位置にだけ使う
	subset *refEnd
}

// 調べているinvariant1つ。トリガーか、呼び出したentryが始まったときに作り、終わったときに調べる。
//
// invariantは、ほかのトリガーが成り立たなくすることがある。待つ間に、別のトリガーが途中で失敗して終わった場合が、
// これにあたる。報告するのは、このトリガーが成り立たなくした場合だけにする。
// 待つたびに区切り、区切りの始まりで成り立っていて、終わりで成り立たなくなっていれば、このトリガーが成り立たなくした。
type invTrack struct {
	owner *unit
	ui    unitInv
	fc    fctx
	pre   bool // いまの区切りの始まりで、すでに成り立っていなかった
	mine  bool // 前の区切りで、このトリガーが成り立たなくした
}

func (g *graph) broken1(t invTrack, set envSet) bool {
	for _, k := range sortedKeys(set) {
		e := set[k]
		if t.ui.screen && e.val(goKey) != 0 {
			continue // goでscreenを離れた
		}
		if t.ui.subset != nil {
			if g.outsideSubset(e, t.ui.subset, t.fc) {
				return true
			}
			continue
		}
		one := envSet{}
		one.add(e)
		if len(g.f.filter(one, t.ui.inv.Expr, t.fc)) == 0 {
			return true
		}
	}
	return false
}

// トリガーか、呼び出したentryのinvariantを、調べるものに足す。
// 調べるのは、中に書いたinvariantと、トリガーのあるscreenと親のscreenのinvariant。
func (g *graph) track(tracks []invTrack, u *unit, fc fctx, start envSet) []invTrack {
	list := g.invsOf(u)
	if len(list) == 0 {
		return tracks
	}
	out := append([]invTrack{}, tracks...)
	for _, ui := range list {
		t := invTrack{owner: u, ui: ui, fc: fc}
		t.pre = g.broken1(t, start)
		out = append(out, t)
	}
	return out
}

func untrack(tracks []invTrack, u *unit) []invTrack {
	if len(tracks) == 0 {
		return tracks
	}
	var out []invTrack
	for _, t := range tracks {
		if t.owner != u {
			out = append(out, t)
		}
	}
	return out
}

// 呼び出しで待つ前に、区切りを閉じる。2つ目の戻り値は、キーに含める文字列。
func (g *graph) suspend(st pstate) ([]invTrack, string) {
	if len(st.tracks) == 0 {
		return nil, ""
	}
	out := append([]invTrack{}, st.tracks...)
	mark := ""
	for i := range out {
		if !out[i].mine && !out[i].pre && g.broken1(out[i], st.env) {
			out[i].mine = true
		}
		if out[i].mine {
			mark += "!" + strconv.Itoa(i)
		}
	}
	return out, mark
}

// 結果を受け取ったところで、新しい区切りを始める。
func (g *graph) resume(tracks []invTrack, start envSet) []invTrack {
	if len(tracks) == 0 {
		return tracks
	}
	out := append([]invTrack{}, tracks...)
	for i := range out {
		out[i].pre = g.broken1(out[i], start)
	}
	return out
}

// トリガーか、呼び出したentryが終わった時点で、そのinvariantを調べる。
func (g *graph) finish(st pstate, u *unit) {
	// ほかの呼び出しが進んでいる間は、調べない。途中のトリガーが、あとで成り立たせることがある。
	// 進んでいる呼び出しが無くなった時点で終わるトリガーが、調べる。
	if g.busy > 0 {
		return
	}
	for _, t := range st.tracks {
		if t.owner != u || (t.pre && !t.mine) || !g.broken1(t, st.env) {
			continue
		}
		inv := t.ui.inv
		if g.events != nil {
			*g.events = append(*g.events, fmt.Sprintf("broken %p %s %s", inv, u.label, st.name))
		}
		if g.replaying {
			continue
		}
		if g.broken[inv] == nil {
			g.broken[inv] = map[string]string{}
		}
		label := u.label
		if st.name != "" {
			label += " → " + st.name
		}
		if g.broken[inv][label] == "" {
			if g.brokenAt[inv] == nil {
				g.brokenAt[inv] = map[string]trailAt{}
			}
			g.brokenAt[inv][label] = trailAt{node: g.expanding, step: g.stepLabel(), name: st.name, got: st.got}
			for _, k := range sortedKeys(st.env) {
				g.quietRead(func() {
					if t.ui.subset != nil {
						g.broken[inv][label] = g.f.describe(st.env[k])
					} else {
						g.broken[inv][label] = g.describeAtoms(st.env[k], inv.Expr, t.fc)
					}
				})
				break
			}
		}
	}
}

func (g *graph) invsOf(u *unit) []unitInv {
	list, ok := g.invs[u]
	if !ok {
		for _, it := range statements(u.body) {
			if inv, ok := it.(*syntax.Invariant); ok {
				list = append(list, unitInv{inv: inv})
			}
		}
		for _, scr := range u.sc.sys.chain(u.sc.screen) {
			for _, inv := range scr.Invariants {
				list = append(list, unitInv{inv: inv, screen: true})
			}
		}
		list = append(list, g.m.subsetChecks(u)...)
		g.invs[u] = list
	}
	return list
}

// 条件に現れるstateの値を、furumospecに書いた名前で、文にする。
func (g *graph) describeAtoms(e env, cond syntax.Expr, fc fctx) string {
	var parts []string
	seen := map[string]bool{}
	for _, a := range atoms(cond) {
		name := strings.Join(a.Path, ".")
		if seen[name] || identity(a, fc.sc) {
			continue
		}
		seen[name] = true
		key, v := g.f.key(a.Path, fc)
		if v == nil {
			continue
		}
		if text := describeValue(name, v, g.f.ensure(e, key)[0].val(key)); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, ", ")
}

// 待つ間にstateが変わったために、遷移元に合わなくなったmoveを記録する。
// 結果を受け取る前のmoveは、フロー解析がすでに調べているので、記録しない。
// 結果を受け取る前（トリガーの始まり）の食い違いは、別に、その時点の組み合わせとトリガーと一緒に記録する。
// フロー解析が見つけたものを、実際に起きるかどうか検査するのに使う（reportStartBads）。
func (g *graph) mismatch(site syntax.Item, msg string, e env) {
	if g.events != nil {
		*g.events = append(*g.events, fmt.Sprintf("mismatch %p %v %v %s", site, g.resumed, g.gotNow, msg))
	}
	if g.replaying {
		return
	}
	// スライスの外のstateを、どの値でもよいものとして読んでいる間は、そのstateの食い違いを調べない。
	// 外のstateを持つスライスで調べる（invariantとneverと同じ）
	// 待っている呼び出しの続きでは、外のstateは、待つあいだに組み合わせから外れていて、初期値で読まれる。
	// トリガーが書いた値と合わないのは、読み方のせいなので、調べない
	if g.freeing || g.resumed {
		if v := g.f.vars[g.f.badKey]; v != nil && !g.sl.states[sliceState(v)] && (g.freeing || g.readsFree(g.cur)) {
			return
		}
	}
	if !g.resumed {
		if g.cur == nil {
			return
		}
		if g.startBad[site] == nil {
			g.startBad[site] = map[string]string{}
		}
		if _, ok := g.startBad[site][msg]; !ok {
			ex := ""
			if e != nil {
				g.quietRead(func() { ex = g.f.describe(e) })
			}
			g.startBad[site][msg] = g.cur.label + "\x00" + ex
		}
		return
	}
	if g.txUndone {
		msg += txUndoneNote
	}
	if g.badLog != nil {
		*g.badLog = append(*g.badLog, badCall{site, msg, g.f.badKey, g.gotNow})
	}
	g.noteBad(badCall{site, msg, g.f.badKey, g.gotNow})
}

// 割り込みの遷移元の食い違いを、場所ごとの文ごとに覚える。添えるトリガー（changer）は、展開しているノードから遡って求める。
// 見つからなかったら空にしておき、あとのノードで見つかれば書き直す。
func (g *graph) noteBad(c badCall) {
	if g.bads[c.site] == nil {
		g.bads[c.site] = map[string]string{}
	}
	if old, ok := g.bads[c.site][c.msg]; !ok || old == "" {
		g.quietRead(func() { g.bads[c.site][c.msg] = g.changer(c.key) })
		if g.badAt[c.site] == nil {
			g.badAt[c.site] = map[string]trailAt{}
		}
		// 添えるトリガーを見つけたノード（見つからなければ、初めてのノード）の経路を添える
		if _, had := g.badAt[c.site][c.msg]; !had || g.bads[c.site][c.msg] != "" {
			g.badAt[c.site][c.msg] = trailAt{node: g.expanding, step: g.stepLabel(), got: c.got}
		}
	}
}

// フロー解析が始まりの食い違いとした文のうち、グラフの文 gmsg で始まるもの（関連端の除く書き方が付いた文）と、トリガーの名前。
func startValueBad(msgs map[string]map[string]bool, gmsg string) (string, []string) {
	for _, fmsg := range sortedKeys(msgs) {
		if strings.HasPrefix(fmsg, gmsg) {
			return fmsg, sortedKeys(msgs[fmsg])
		}
	}
	return "", nil
}

// 結果を受け取ったあとの、遷移元の食い違い1つ。
type badCall struct {
	site syntax.Item
	msg  string
	key  string // 食い違ったstateのキー
	got  recv   // そのときに受け取っていた、呼び出し先が返した名前
}

// 経路の結果から、遷移先のノードを作って、エッジを張る。
// waitは、結果を受け取った呼び出し。遷移先のノードからは外す。
func (g *graph) arrive(from int, u *unit, label int32, r gresult, wait int32) {
	n := g.nodes[from]
	name := r.name
	e := r.env
	// 待っている呼び出しが無くなる組み合わせから、ノードに持たないレコードを外す。待っている呼び出しがあるあいだは、
	// その続きが読むので、残す。覚え書きの結果を当てたあとの、ここで外す
	if r.wait == 0 && len(g.m.existStates) > 0 && len(without(n.waits, wait)) == 0 {
		var ok bool
		if e, ok = g.dropOverflow(e); !ok {
			return
		}
	}
	// 集合に入っている件は、区切りの中でだけ読む。待っている呼び出しの分は、呼び出しのキーが持つ
	if len(g.m.starSets) > 0 {
		e = g.clearSets(e)
	}
	code := e.val(goKey)
	if code != 0 {
		e = e.with(goKey, 0)
		e.del(goKey)
	}
	waits := without(n.waits, wait)
	for _, p := range r.pend {
		g.addLate(p)
	}
	// cancelの文で、待っている呼び出しをキャンセルする。
	var cancelled []int32
	if len(r.cancel) > 0 && u != nil {
		var keep []int32
		for _, key := range waits {
			root := g.rootOf(key)
			hit := false
			_, entry := root.at.(*syntax.Entry)
			for _, key := range r.cancel {
				hit = hit || (root.sc.sys == u.sc.sys && ((key == "*" && !entry) || key == triggerKey(root.sc.screen, root.name)))
			}
			if hit {
				cancelled = append(cancelled, key)
			} else {
				keep = append(keep, key)
			}
		}
		waits = keep
	}
	// 起動の操作のエッジは、終了を含む。終了すると、そのsystemのトリガーの待ちは、全部キャンセルされる（go exit と同じ）。
	// 受け取りの続き（wait が0でない）は、起動の操作が始まったときに、もうキャンセルしてある
	if wait == 0 && u != nil && g.launcher(u) {
		var keep []int32
		for _, key := range waits {
			if root := g.rootOf(key); root != nil && root.sc.sys == u.sc.sys {
				cancelled = append(cancelled, key)
			} else {
				keep = append(keep, key)
			}
		}
		waits = keep
	}
	// 待っていたのが、呼び出し先の entry の中の呼び出しなら、止めるのは、アプリがその entry を待っている呼び出し
	callers := make([]int32, len(cancelled))
	for i, key := range cancelled {
		callers[i] = g.callerKey(key)
	}
	for _, key := range callers {
		if c := g.callAt(key); c != nil && u != nil {
			addName(g.stopped, c, u.name)
		}
	}
	// cancelの文でキャンセルした呼び出しは、画面のstateが残るので、when cancel を読む。
	envs := []env{e}
	for _, key := range callers {
		if orig, _ := g.origin(key, g.aborts); g.aborts[orig] == nil {
			continue
		}
		var next []env
		for _, x := range envs {
			for _, res := range g.collect(func() { g.runKey(key, x, g.aborts) }) {
				next = append(next, res.env)
			}
		}
		envs = next
	}
	g.arriving = r.got
	for _, e := range envs {
		g.arrived(from, n, u, label, name, e, code, waits, cancelled, r.wait)
	}
	g.arriving = recv{}
}

// arriveの続き。cancelの文のwhen cancelを読んだあとの組み合わせから、遷移先のノードを作る。
func (g *graph) arrived(from int, n gnode, u *unit, label int32, name string, e env, code int, waits, cancelled []int32, wait int32) {
	if wait != 0 {
		if len(waits) >= maxInFlight {
			g.bounded, g.callBounded = true, true
			g.cutOf(g.cur.sc.sys.Name).calls = true
			g.cutSeen = true
			return
		}
		waits = with(waits, wait)
	}
	if code == 0 {
		g.settle(from, gnode{n.active, e, waits}, n.active, cancelled, label, name)
		return
	}
	gs := g.f.gos[code-1]
	sys := u.sc.sys
	switch gs.To {
	case "screen":
		target := sys.Screens[gs.Screen]
		top := sys.topOf(target)
		// go push でトップレベルの画面を離れる。離れるときの値と、呼び出しを待っているあいだの値を記録する。
		if gs.Mode == "push" && n.active != nil && top != n.active {
			g.pushLeave(n.active, e, waits, wait, gs)
		}
		if target == nil || !g.tops[top] {
			// スライスの外の画面へ移る。いまの画面は表示されなくなるので、そのトリガーの待ちはキャンセルされる。
			g.settle(from, gnode{nil, g.dropScreen(e), waits}, nil, cancelled, label, name)
			return
		}
		g.settle(from, gnode{top, g.activate(n.active, e, sys, target), waits}, g.left(n.active, sys, target), cancelled, label, name)
	case "back":
		e = g.dropScreen(e)
		if gs.Screen != "" {
			// go back 画面: 戻る先は1つに決まる。戻った先のstateは、go back と同じく、離れたときの値。
			// 入れ子の画面（タブ）へ戻るなら、親のstateを、その画面を含む値にする。
			target := sys.Screens[gs.Screen]
			top := sys.topOf(target)
			if target == nil || !g.tops[top] {
				g.settle(from, gnode{nil, e, waits}, nil, cancelled, label, name)
				return
			}
			for _, back := range g.returned(top, e) {
				if target != top {
					back = g.activate(top, back, sys, target)
				}
				g.settle(from, gnode{top, back, waits}, nil, cancelled, label, name)
			}
			return
		}
		// どのscreenに戻るかは追わない。スライスのscreenのどれかか、それ以外に戻る。
		// 戻った先のstateは、離れたときの値。そのscreenをgoで離れるときに、なりうる値のどれか（フロー解析が記録する）。
		g.settle(from, gnode{nil, e, waits}, nil, cancelled, label, name)
		for _, t := range g.targets {
			if top := t.sys.topOf(t.scr); top == t.scr && top != n.active {
				for _, back := range g.returned(top, e) {
					g.settle(from, gnode{top, back, waits}, nil, cancelled, label, name)
				}
			}
		}
	default:
		e = g.dropScreen(e)
		if gs.To == "exit" {
			e = g.dropReset(e, sys)
			// アプリを閉じると、そのsystemのトリガーの待ちは、画面のトリガーも、systemの直下のトリガーも、全部キャンセルされる。
			// ほかのsystemのentryどうしの待ちは、そのまま。
			var keep []int32
			cancelled = append([]int32{}, cancelled...)
			for _, key := range waits {
				if root := g.rootOf(key); root != nil && root.sc.sys == sys {
					cancelled = append(cancelled, key)
				} else {
					keep = append(keep, key)
				}
			}
			waits = keep
		}
		g.settle(from, gnode{nil, e, waits}, nil, cancelled, label, name)
	}
}

// go exit でアプリを閉じたとき、exit reset のentityのstateを落とす（初期値に戻す）。exit keep のものは残す。
func (g *graph) dropReset(e env, sys *System) env {
	reset := g.m.trans.resets[sys]
	if len(reset) == 0 {
		return e
	}
	ne := g.f.newEnv()
	for _, k := range e.keys() {
		if v := g.f.vars[k]; v != nil && reset[v.st] {
			continue
		}
		ne.put(k, e.val(k))
	}
	return ne
}

// systemのどこかに、go backがあるかどうか。フロー解析が到達したgoの文から、グラフを作る前に求めておく。
func (m *Model) hasBack(sys *System) bool { return m.backs[sys] }

// go backで、トップレベルのscreenに戻ったときの組み合わせを返す。eは、screenのstateを落としたもの。
// 戻った先のstateは、そのscreenをgoで離れるときの値の組のどれか。組に無いstate（離れるトリガーが読まないもの）は、どの値でもよい。
// goで離れることの無いscreenへは、戻らない。
func (g *graph) returned(top *Screen, e env) []env {
	var out []env
	var states []*syntax.State
	for _, st := range g.statesAt[top] {
		states = append(states, st)
	}
	// 親のstateから先に決める。入れ子のstateは、親がその値のときにだけ存在する。
	depth := func(st *syntax.State) int {
		d := 0
		for sl, ok := g.m.nest[st]; ok; sl, ok = g.m.nest[sl.State] {
			d++
		}
		return d
	}
	sort.SliceStable(states, func(i, j int) bool { return depth(states[i]) < depth(states[j]) })
	for _, k := range sortedKeys(g.m.flow.leaves[top]) {
		vals := g.m.flow.leaves[top][k]
		fixed := map[*syntax.State]int{}
		for _, lv := range vals {
			fixed[lv.st] = lv.val
		}
		envs := []env{e}
		for _, st := range states {
			key, v := g.f.register("", st, false)
			var next []env
			for _, x := range envs {
				if v.parent != "" && g.f.ensure(x, v.parent)[0].val(v.parent) != v.parentIdx {
					next = append(next, x.with(key, absent))
					continue
				}
				if val, ok := fixed[st]; ok {
					next = append(next, x.with(key, val))
					continue
				}
				// leave to のある値のまま戻ることは無い。その先の値になっている。
				for i, v := range st.Values {
					if leaveToOf(v) == nil {
						next = append(next, x.with(key, i))
					}
				}
			}
			envs = next
		}
		out = append(out, envs...)
	}
	return out
}

// 遷移のあとも表示され続けるトップレベルのscreenを返す。入れ子のscreenへ遷移して、親がアクティブなままの場合だけ。
func (g *graph) left(active *Screen, sys *System, target *Screen) *Screen {
	if top := sys.topOf(target); active == top && target != top {
		return top
	}
	return nil
}

// 遷移先のノードを確定して、エッジを張る。stayは、遷移のあとも表示され続けるscreen。
// 表示されなくなったscreenのトリガーが待っている呼び出しは、キャンセルされる。
// キャンセルされた呼び出しの呼び出し先は、あとで処理を実行するかもしれない。それを覚える（addLate）。
func (g *graph) settle(from int, n gnode, stay *Screen, cancelled []int32, label int32, name string) {
	var keep []int32
	for _, key := range n.waits {
		root := g.rootOf(key)
		if top := root.top; top != nil && g.tops[top] && (top != stay || !g.shown(root, n.env)) {
			cancelled = append(cancelled, key)
		} else {
			keep = append(keep, key)
		}
	}
	n.waits = keep
	// 同じトップレベルの画面の中で、入れ子の画面が隠れた（タブを替えた）。値は残し、leave to があればその先にする。
	// トップレベルの画面を開き直した（stayがnil）なら、隠れたのではなく、作り直した
	if fn := g.nodes[from]; n.active != nil && fn.active == n.active && stay == n.active {
		n.env = g.hide(fn.env, n.env, n.active, cancelled, label)
	}
	// entryの処理の途中でキャンセルした呼び出しは、entryの残りを最後まで読んだノードへ張る。あとで実行する処理にはしない
	var inner, outer []int32
	for _, key := range cancelled {
		if g.innerCall(g.callAt(key)) {
			inner = append(inner, key)
		} else {
			outer = append(outer, key)
		}
	}
	if len(inner) == 0 {
		g.link(from, n, label, name)
	} else {
		for _, f := range g.finishInner(n.env, inner, len(keep), g.names[label]) {
			for _, p := range f.pend {
				g.addLate(p)
			}
			g.link(from, gnode{n.active, f.env, n.waits}, g.id(g.names[label]+f.label), name)
		}
	}
	for _, key := range outer {
		if pkey := g.pendFor(key); pkey != 0 {
			g.addLate(pkey)
		}
	}
}

// 呼び出し先があとで処理を実行するかもしれない呼び出しを、覚える。フラグはノードに持たない。
// どのノードからも処理を実行するエッジを出す（expand、lateEdge）。
func (g *graph) addLate(pkey int32) {
	if _, ok := g.anyLate[pkey]; !ok {
		g.anyLate[pkey] = g.expanding + 1
		g.lateSelf[pkey] = g.inExpand && !g.lateStart
	}
}

// トリガーのあるscreenが、その組み合わせで表示されているかどうかを返す。
// 入れ子のscreenは、親のstateが、そのscreenを含む値のときにだけ表示される。
func (g *graph) shown(u *unit, e env) bool {
	for _, scr := range u.sc.sys.chain(u.sc.screen) {
		for sl := scr.In; sl.State != nil; sl = g.m.nest[sl.State] {
			key, _ := g.f.register("", sl.State, false)
			if g.f.ensure(e, key)[0].val(key) != valueIndex(sl.State, sl.Value) {
				return false
			}
		}
	}
	return true
}

// 並べ替えてある一覧から、keyを1つ外す。
func without(list []int32, key int32) []int32 {
	out := make([]int32, 0, len(list))
	done := key == 0
	for _, k := range list {
		if !done && k == key {
			done = true
			continue
		}
		out = append(out, k)
	}
	return out
}

// 並べ替えてある一覧に、keyを足す。
func with(list []int32, key int32) []int32 {
	out := append(append([]int32{}, list...), key)
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out
}

// screenへ遷移したあとの組み合わせを返す。
// トップレベルのscreenへ遷移すると、stateは初期値になる。同じscreenへの遷移でも同じ。
// 入れ子のscreenへ遷移するときは、親がアクティブなら、親のstateを保ち、そのscreenを含む値に、親のstateを遷移させる。
func (g *graph) activate(active *Screen, e env, sys *System, target *Screen) env {
	top := sys.topOf(target)
	if active != top || target == top {
		e = g.dropScreen(e)
	}
	var slots []slot
	for sl := target.In; sl.State != nil; sl = g.m.nest[sl.State] {
		slots = append(slots, sl)
	}
	for i := len(slots) - 1; i >= 0; i-- {
		key, _ := g.f.register("", slots[i].State, false)
		e = g.set(e, key, valueIndex(slots[i].State, slots[i].Value))
	}
	return e
}

// 環境が起こすエッジを作る。画面遷移と、externalの値へのエッジ。
// manyの子は、最初は1件も無い。externalの値の子ができるエッジが、ここで作られる。
//
// 画面遷移は、スライスの依存に数えていない。スライスのscreenは、どのノードからでもアクティブになり、
// いつでも離れられるものとして読む。実際の画面遷移は、screenだけを頂点にしたグラフで調べる。
func (g *graph) environment(id int) {
	n := g.nodes[id]
	f := g.f
	for _, t := range g.targets {
		e := g.activate(n.active, n.env, t.sys, t.scr)
		g.settle(id, gnode{t.sys.topOf(t.scr), e, n.waits}, g.left(n.active, t.sys, t.scr), nil, g.labelID(g.activeIDs, labelActive, t.scr), "")
	}
	// スライスの外のトリガーのgo backで、スライスのscreenに戻る。戻った先のstateは、離れたときの値。
	for _, t := range g.targets {
		top := t.sys.topOf(t.scr)
		if top != t.scr || top == n.active || !g.m.hasBack(t.sys) {
			continue
		}
		for _, back := range g.returned(top, g.dropScreen(n.env)) {
			g.settle(id, gnode{top, back, n.waits}, nil, nil, g.labelID(g.backIDs, labelBack, top), "")
		}
	}
	if n.active != nil {
		g.settle(id, gnode{nil, g.dropScreen(n.env), n.waits}, nil, nil, g.id(labelLeave), "")
	}
	// externalの値への変化。stateとキーの並びは、アクティブなscreenごとに1回だけ作る（stateKeys）。
	// externalの値を持たないstateは、エッジを作らないので飛ばす。ただし、アクティブなscreenごとの最初のノードでは、
	// 全部のstateを読む。読むときに組み合わせの名前に番号が振られ（ensure）、番号の順は組み合わせに効くので、
	// 振る時点を前と同じにする。2回目からは、どのキーにも番号がある。
	first := !g.envSeen[n.active]
	g.envSeen[n.active] = true
	for _, sk := range g.stateKeys(n.active) {
		if !first && len(sk.ext) == 0 {
			continue
		}
		e := f.ensure(n.env, sk.key)[0]
		cur := e.val(sk.key)
		if cur == absent {
			continue
		}
		for j, i := range sk.ext {
			if sk.many {
				if cur&(1<<i) == 0 {
					g.link(id, gnode{n.active, e.with(sk.key, cur|1<<i), n.waits}, g.id(sk.labels[j]), "")
				}
			} else if cur != i {
				ne := g.set(e, sk.key, i)
				if sk.st.Name == syntax.ExistState {
					for _, born := range g.born(ne, sk.key) {
						g.link(id, gnode{n.active, born, n.waits}, g.id(sk.labels[j]), "")
					}
					continue
				}
				g.link(id, gnode{n.active, ne, n.waits}, g.id(sk.labels[j]), "")
			}
		}
	}
}

// ノードに存在しうるstateの、組み合わせのキー。statesOfの順に、entityのstateは件の順に並べる。
type stateKey struct {
	st     *syntax.State
	key    string
	many   bool
	ext    []int    // externalの値の番号
	labels []string // externalの値へ変わるエッジのラベル
}

// アクティブなscreenがactiveのノードの、stateのキーの並び。初めて求めるときに、キーを登録する（register）。
func (g *graph) stateKeys(active *Screen) []stateKey {
	if sks, ok := g.keysAt[active]; ok {
		return sks
	}
	infos := g.m.stateInfos()
	var sks []stateKey
	for _, st := range g.statesOf(gnode{active: active}) {
		info := infos[st]
		var prefixes []string
		switch {
		case info.entity != nil:
			for i := 0; i < g.count[info.entity]; i++ {
				p := g.inst(info.entity, i) + "."
				if info.many != "" {
					p += info.many + "."
				}
				prefixes = append(prefixes, p)
			}
		case info.top == active:
			prefixes = []string{""}
		}
		for _, p := range prefixes {
			key, _ := g.f.register(p, st, info.many != "")
			sk := stateKey{st: st, key: key, many: info.many != ""}
			for i, v := range st.Values {
				if isExternal(v) {
					sk.ext = append(sk.ext, i)
					sk.labels = append(sk.labels, labelExt+key+"が"+v.Name)
				}
			}
			sks = append(sks, sk)
		}
	}
	g.keysAt[active] = sks
	return sks
}

// そのノードに存在しうるstateを返す。entityのstateと、アクティブなscreenのstate。
func (g *graph) statesOf(n gnode) []*syntax.State {
	if n.active == nil {
		return g.entities
	}
	return append(append([]*syntax.State{}, g.entities...), g.statesAt[n.active]...)
}

// stateの値を変える。値が変わると、元の値の中のstateは無くなる。
func (g *graph) set(e env, key string, value int) env {
	e = g.f.ensure(e, key)[0]
	cur := e.val(key)
	if cur == value {
		return e
	}
	ne := e.with(key, value)
	if v := g.f.vars[key]; v != nil && !v.many {
		leaveValue(&g.m.trans, graphStore{g.f, ne, v.prefix}, v.st, cur, nil)
	}
	return ne
}

// 状態遷移グラフの、値の置き場。組み合わせのキーと値の番号。初期値は持たない（normalize）。
// 読んだことにしない（覚え書きが、読んだキーに数えない）。前の実装は、キーを全部見て、中のキーを外していた。
type graphStore struct {
	f      *flow
	e      env
	prefix string
}

func (s graphStore) key(st *syntax.State) string {
	if s.prefix == "" {
		if q, ok := s.f.qualify[st]; ok {
			return q
		}
	}
	return s.prefix + st.Name
}

// 値は get で読む。leave や値の中の state の初期化は、前の値で結果が変わるので、状態のグラフの覚え書きが、読んだキーに
// 数える必要がある。
func (s graphStore) value(st *syntax.State) (int, bool) { return s.e.get(s.key(st)) }

func (s graphStore) set(st *syntax.State, v int) { s.e.put(s.key(st), v) }

func (s graphStore) drop(st *syntax.State) { s.e.del(s.key(st)) }

func (graphStore) keepsInitial() bool { return false }

// screenのstateを、全部無くす。アクティブなscreenが変わるときに使う。
func (g *graph) dropScreen(e env) env {
	ne := g.f.newEnv()
	if !copyByIndex(e, ne) {
		return g.dropScreenByName(e)
	}
	ne = keepByIndexAt(e, ne, func(i int, _ int16) bool {
		v := g.varAt(e, i)
		return v == nil || v.prefix != ""
	})
	if verifyGraphMemo {
		mustSameEnv("dropScreen", ne, g.dropScreenByName(e))
	}
	return ne
}

// dropScreen と同じ。名前で読んで、名前で入れる。
func (g *graph) dropScreenByName(e env) env {
	ne := g.f.newEnv()
	for _, k := range e.keys() {
		if v := g.f.vars[k]; v != nil && v.prefix == "" {
			continue
		}
		ne.put(k, e.val(k))
	}
	return ne
}

// 初期値と同じstateを、組み合わせから除く。初期値は、ノードに持たない。
func (g *graph) normalize(e env) env {
	ne := g.f.newEnv()
	if !copyByIndex(e, ne) {
		return g.normalizeByName(e)
	}
	ps := g.parents()
	ne = keepByIndexAt(e, ne, func(i int, val int16) bool { return val != g.initialIn(ps, e.v, i) })
	if verifyGraphMemo {
		mustSameEnv("normalize", ne, g.normalizeByName(e))
	}
	return ne
}

// normalize と同じ。名前で読んで、名前で入れる。
func (g *graph) normalizeByName(e env) env {
	ne := g.f.newEnv()
	for _, k := range e.keys() {
		if val := e.val(k); val != g.initial(e, k) {
			ne.put(k, val)
		}
	}
	return ne
}

// 組み合わせの番号 i のstateの変数。名前の表（g.f.vars）を引いた結果を、番号ごとに覚える。まだ登録されていない名前はnilで、覚えない。
func (g *graph) varAt(e env, i int) *fvar {
	if i < len(g.varIdx) {
		if v := g.varIdx[i]; v != nil {
			return v
		}
	}
	v := g.f.vars[e.tab.names[i]]
	if v != nil {
		for len(g.varIdx) <= i {
			g.varIdx = append(g.varIdx, nil)
		}
		g.varIdx[i] = v
	}
	return v
}

func (g *graph) initial(e env, key string) int {
	v := g.f.vars[key]
	if v == nil || v.parent == "" {
		return 0
	}
	pv, ok := e.get(v.parent)
	if !ok {
		pv = g.initial(e, v.parent)
	}
	if pv != v.parentIdx {
		return absent
	}
	return 0
}

// ノードのキーを作る。同じノードなら、同じキーになる。
func (g *graph) nodeKey(n gnode) string {
	buf := make([]byte, 0, 16)
	if n.active != nil {
		buf = strconv.AppendInt(buf, int64(g.screenID(n.active)), 10)
	}
	for _, w := range n.waits {
		buf = strconv.AppendInt(append(buf, 'w'), int64(w), 10)
	}
	env := n.env
	if len(env.tab.alwaysExists) > 0 {
		e := &envData{tab: env.tab, v: append([]int16(nil), env.v...)}
		for _, i := range env.tab.alwaysIdx {
			if i < len(e.v) && e.v[i] == 1 {
				e.v[i] = unset
			}
		}
		env = e
	}
	return string(append(buf, '|')) + env.encode()
}

// 区別から外した存在の値は、あとから同じノードに着いた組み合わせが持っていれば、ノードに足す。state の例の文が、
// 存在の値を区別に数えていたときと同じように「存在する」を言う。
func (g *graph) addAlwaysExists(id int, e env) {
	at := g.nodes[id].env
	var v []int16
	for _, i := range e.tab.alwaysIdx {
		if i < len(e.v) && e.v[i] == 1 && (i >= len(at.v) || at.v[i] == unset) {
			if v == nil {
				v = append([]int16(nil), at.v...)
			}
			for len(v) <= i {
				v = append(v, unset)
			}
			v[i] = 1
		}
	}
	if v != nil {
		g.nodes[id].env = &envData{tab: at.tab, v: v}
	}
}

// ノードに持つ組み合わせ。normalized（区別に使う値）に、区別から外した存在の値を戻す。
func keepAlwaysExists(e env, normalized []int16) []int16 {
	out := append([]int16(nil), normalized...)
	for _, i := range e.tab.alwaysIdx {
		if i < len(e.v) && e.v[i] == 1 {
			for len(out) <= i {
				out = append(out, unset)
			}
			out[i] = 1
		}
	}
	return out
}

// ノードを登録して、番号を返す。同じentityの件を入れ替えただけのノードは、同じノードにする。
func (g *graph) intern(n gnode) int {
	if n.env.tab.trace != nil {
		panic("graph: intern while a trigger is being read")
	}
	if g.txWaits != nil {
		n.env = g.dropDoneTx(n.env, n.waits)
	}
	v := g.normalizeVals(n.env)
	g.kbuf = g.nodeVec(g.kbuf, n.active, n.waits, v)
	if id, ok := g.nodes2.find(g.kbuf); ok {
		if len(g.perms) == 0 {
			g.addAlwaysExists(id, n.env)
		}
		return id
	}
	n.env = &envData{tab: n.env.tab, v: keepAlwaysExists(n.env, v)}
	own := append([]int32(nil), g.kbuf...)
	if len(g.perms) == 0 {
		g.nodes2.add(own, len(g.nodes))
		return g.addNode(n, nil)
	}
	// 入れ替えの全部を試して、キーが最も小さいものを代表にする。
	key := g.nodeKey(n)
	best, bestKey := n, key
	var bestPerm *perm
	for _, p := range g.perms {
		c := gnode{n.active, p.env(n.env), p.list(n.waits)}
		if k := g.nodeKey(c); k < bestKey {
			best, bestKey, bestPerm = c, k, p
		}
	}
	if bestPerm == nil {
		g.nodes2.add(own, len(g.nodes))
		return g.addNode(n, nil)
	}
	bv := g.nodeVec(nil, best.active, best.waits, g.normalizeVals(best.env))
	if id, ok := g.nodes2.find(bv); ok {
		g.nodes2.add(own, id)
		return id
	}
	g.nodes2.add(bv, len(g.nodes))
	g.nodes2.add(own, len(g.nodes))
	return g.addNode(best, bestPerm)
}

// 初期値と同じstateを除いた、組み合わせの値の並び（normalizeと同じ）。g.vbufに作って返す。
// ノードを登録するときに使う。経路を読み終えたあとなので、読んだキーを記録しなくてよい。
func (g *graph) normalizeVals(e env) []int16 {
	out := g.vbuf[:0]
	last := 0
	ps := g.parents()
	for i, val := range e.v {
		if val == unset {
			out = append(out, unset)
			continue
		}
		// 入れ子でないstateの初期値は0。組み合わせの番号の大半なので、呼び出さずに比べる
		init := int16(0)
		if i < len(ps) && (ps[i].parent >= 0 || ps[i].unresolved) {
			init = g.initialIn(ps, e.v, i)
		}
		if val == init || val == 1 && i < len(e.tab.alwaysExists) && e.tab.alwaysExists[i] {
			out = append(out, unset)
			continue
		}
		out = append(out, val)
		last = len(out)
	}
	g.vbuf = out
	return out[:last]
}

// tx が始まる時点の値を写したキーのうち、ノードのどの待ちも中にない tx のものを外す。
// 待ちをキャンセルしたか、アプリを終了して、tx を最後まで読まずにトリガーが終わったとき。中の遷移は、fail と同じく取り消す
// （2026-12-27）。when cancel を書いた呼び出しは、読む前に取り消してある（aborts）
func (g *graph) dropDoneTx(e env, waits []int32) env {
	tags := txTags(e)
	sort.SliceStable(tags, func(i, j int) bool { return txLess(tags[j], tags[i]) })
	for _, tag := range tags {
		live := false
		for _, w := range waits {
			// 件を入れ替えたキーは、登録したキーに戻して引く（tag は件の名前を含まない）
			if orig, _ := g.origin(w, g.conts); contains(g.txWaits[orig], tag) {
				live = true
				break
			}
		}
		if !live {
			for _, k := range e.keys() {
				if strings.HasPrefix(k, tag) {
					if v, ok := e.get(k); ok {
						e = e.with(k[len(tag):], v-txShift)
					}
				}
			}
			e = e.without(tag)
		}
	}
	return e
}

// when cancel の遷移元の食い違いが、囲む tx を取り消したためのときに、文の終わりに足す。
const txUndoneNote = ". the call is inside a tx, and cancelling it rolls back the moves in the tx, so when cancel reads the values from before the tx"

// ノードを足す。
func (g *graph) addNode(best gnode, bestPerm *perm) int {
	g.nodes = append(g.nodes, best)
	g.made = append(g.made, bestPerm)
	g.in = append(g.in, inEdge{gedge: gedge{from: -1}})
	g.out = append(g.out, false)
	return len(g.nodes) - 1
}

// ノードfromに初めて着いた経路（inEdge）が、ノードnodeを通るか。
func (g *graph) reachedVia(from, node int) bool {
	for steps := 0; from >= 0 && steps <= len(g.nodes); steps++ {
		if from == node {
			return true
		}
		from = g.in[from].from
	}
	return false
}

func (g *graph) link(from int, n gnode, label int32, name string) {
	e := gedge{from, g.intern(n), label, name}
	if g.dupOnly {
		return
	}
	if len(g.m.existStates) > 0 {
		g.checkDangling(from, n, name)
	}
	nid, ok := g.resNames[name]
	if !ok {
		nid = int32(len(g.resNames))
		g.resNames[name] = nid
	}
	k := outKey{int32(e.to), label, nid}
	if _, ok := g.outSeen[k]; ok {
		return
	}
	g.outSeen[k] = struct{}{}
	g.nedges++
	if e.to != from {
		g.out[from] = true
		if in := g.in[e.to]; in.from < 0 {
			g.in[e.to] = inEdge{e, g.arriving, g.nodes[from].active == nil && strings.HasPrefix(g.names[label], labelBack)}
		} else if in.bare && !(g.nodes[from].active == nil && strings.HasPrefix(g.names[label], labelBack)) && !g.reachedVia(from, e.to) {
			g.in[e.to] = inEdge{e, g.arriving, false}
		}
	}
	if g.trans != nil {
		g.trans.observe(g, from, e.to, label)
	}
	if g.nest != nil {
		g.nest.observe(g, from, e.to, label)
	}
	if recordEdges {
		g.edges = append(g.edges, e)
	}
}

// 展開しているノードに着くまでの経路を、初めて着いたエッジで遡って、stateのキーの値を変えた、いちばん近いエッジの
// ラベルを返す。見つからなければ""。割り込みのエラーで、どのトリガーが待っている間にstateを変えたかを添える。
// 経路は1本だけ（初めて着いたもの）なので、ほかの経路で変えたトリガーは出ない。
// 件の入れ替えで代表にしたノード（made）は、出るノードと件の名前が違う。遡るたびに、キーを出るノードの名前に直す。
// 返すラベルは、展開しているノードの件の名前に揃える。
func (g *graph) changer(key string) string {
	node := g.expanding
	var perms []*perm
	for steps := 0; steps < len(g.nodes); steps++ {
		in := g.in[node]
		if in.from < 0 {
			return ""
		}
		e := in.gedge
		after, _ := g.nodes[e.to].env.get(key)
		p := g.made[e.to]
		if p != nil {
			key = p.inv.rep.Replace(key)
			perms = append(perms, p)
		}
		before, _ := g.nodes[e.from].env.get(key)
		if before != after {
			text := g.changerText(g.names[e.label], in.got)
			for i := len(perms) - 1; i >= 0; i-- {
				text = perms[i].rep.Replace(text)
			}
			return text
		}
		node = e.from
	}
	return ""
}

// グラフの要約。
type GraphSummary struct {
	States     []string
	Nodes      int
	Waiting    int // 待っている呼び出しのあるノードの数
	Edges      int
	Partial    bool                  // 上限を超えたので、途中でやめた
	Untracked  int                   // レコードの数の上限で、ノードにしなかった組み合わせの数
	Unreached  []string              // どのノードにも現れない値。「state: 値」
	Terminal   int                   // ほかのノードへ出るエッジの無いノードの数
	TerminalAt []string              // その例
	terminal   int                   // 例の最初のノード
	reached    map[*syntax.State]int // stateごとの、どれかのノードに現れた値。ビットで持つ
}

// スライスごとにグラフを作り、要約を返す。ほかのスライスに含まれるスライスは、作らない。
func (m *Model) Graphs() []GraphSummary {
	var out []GraphSummary
	for _, sl := range m.slices() {
		out = append(out, m.summarize(sl))
	}
	return out
}

func (m *Model) summarize(sl *slice) GraphSummary {
	labels, _ := m.stateLabels()
	{
		g := m.graphOf(sl)
		s := GraphSummary{Nodes: len(g.nodes), Edges: g.nedges, Partial: g.partial, Untracked: len(g.untracked)}
		for _, n := range g.nodes {
			if len(n.waits) > 0 {
				s.Waiting++
			}
		}
		for _, st := range sl.ordered {
			if st.Name != syntax.ExistState {
				s.States = append(s.States, labels[st])
			}
		}
		reached := map[*syntax.State]int{}
		// アクティブな画面ごとに、stateのキーの番号を1回だけ引く（ノードごとに名前で引かない）。番号の無いキーは-1
		idxAt := map[*Screen][]int{}
		for _, n := range g.nodes {
			sks := g.stateKeys(n.active)
			idx, ok := idxAt[n.active]
			if !ok {
				idx = make([]int, len(sks))
				for k, sk := range sks {
					idx[k] = -1
					if i, known := g.f.tab.ids[sk.key]; known {
						idx[k] = i
					}
				}
				idxAt[n.active] = idx
			}
			for k, sk := range sks {
				var cur int
				if i := idx[k]; i >= 0 && n.env.tab == g.f.tab {
					if raw := rawAt(n.env, i); raw != unset {
						cur = int(raw)
					} else {
						// 入っていないstateは初期値（ensureと同じ値。組み合わせを作らずに求める）
						cur = int(g.initialAt(n.env.v, i))
					}
				} else if c, ok := n.env.get(sk.key); ok {
					cur = c
				} else if _, known := n.env.tab.ids[sk.key]; known {
					cur = g.initial(n.env, sk.key)
				} else {
					cur = g.f.ensure(n.env, sk.key)[0].val(sk.key)
				}
				switch {
				case cur == absent:
				case sk.many:
					reached[sk.st] |= cur
				default:
					reached[sk.st] |= 1 << cur
				}
			}
		}
		s.reached = reached
		for _, st := range sl.ordered {
			if st.Name == syntax.ExistState {
				continue
			}
			for i, v := range st.Values {
				if reached[st]&(1<<i) == 0 {
					s.Unreached = append(s.Unreached, labels[st]+": "+v.Name)
				}
			}
		}
		for id, ok := range g.out {
			if !ok && !g.cutAt[id] {
				s.Terminal++
				if len(s.TerminalAt) == 0 {
					s.terminal = id
				}
				if len(s.TerminalAt) < 3 {
					s.TerminalAt = append(s.TerminalAt, g.describe(g.nodes[id]))
				}
			}
		}
		return s
	}
}

func (g *graph) describe(n gnode) string {
	text := g.f.describe(n.env)
	if text == "" {
		text = "all states are at their initial value"
	}
	for i, w := range n.waits {
		if i == 0 {
			text += ". waiting call(s): "
		} else {
			text += ", "
		}
		text += withoutMembers(g.names[w])
	}
	if n.active != nil {
		return "in screen \"" + n.active.Def.Name + "\", " + text
	}
	return text
}

// スライスのグラフを返す。
func (m *Model) graphOf(sl *slice) *graph {
	return m.loadGraph(sl)
}

// 全部のスライスのグラフを作る。スライスどうしは独立なので、並列に作る。
//
// グラフを作る処理は、Modelを読むだけにする。furumospecの全体から作る索引は、先に全部作っておく。
// トリガーのスコープに、あとから追加されるgivenも、先に追加しておく。
func (m *Model) buildGraphs() {
	if m.graphs != nil {
		return
	}
	m.graphs = map[*slice]*graph{}
	sls := m.slices()
	// ここから並行の処理の前までは、グラフのために1回だけ作る索引（called、byEntry、waited、backs）と、
	// unitのスコープへのgivenの追加（fillGivens）。並行に動くbuildGraphは、これを読むだけにする。
	// 準備（prepareFlows）に移さないのは、fillGivensがunitのスコープを書き換えるため。準備に移すと、
	// フロー解析のあと、グラフより前に動く検査（reportFlowなど）が、givenを足したあとのスコープを読むことになる。
	m.called, m.byEntry = map[*syntax.Entry]bool{}, map[*syntax.Entry]*unit{}
	// どれかのスライスで、呼び出し元と一緒に読まれるentry。そのスライスでは、中の呼び出しを待ちながら読み、
	// ほかの処理の割り込みを探索する。
	m.backs = map[*System]bool{}
	for nav := range m.flow.navs {
		if nav.stmt.To == "back" {
			m.backs[nav.sys] = true
		}
	}
	m.waited = map[*syntax.Entry]bool{}
	for _, sl := range sls {
		for _, u := range sl.units {
			for e := range u.calls {
				m.waited[e] = true
			}
		}
	}
	for _, u := range m.units {
		for e := range u.calls {
			m.called[e] = true
		}
		if e, ok := u.at.(*syntax.Entry); ok {
			m.byEntry[e] = u
		}
		m.fillGivens(u.body, u.sc)
	}
	need := m.lookupCache(sls)
	built := make([]*graph, len(sls))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				built[j] = m.buildGraph(sls[j])
			}
		}()
	}
	for j := range sls {
		if need[j] {
			jobs <- j
		}
	}
	close(jobs)
	wg.Wait()
	for j, sl := range sls {
		if built[j] == nil {
			continue
		}
		if built[j].memoFail != "" {
			panic(built[j].memoFail)
		}
		m.graphs[sl] = built[j]
	}
}

// トリガーの中に書いたgivenを、スコープに追加する。呼び出すprocessの中のgivenは、processのスコープに入るので、ここでは追加しない。
func (m *Model) fillGivens(items []syntax.Item, sc scope) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Given:
			m.putGiven(sc, it)
		case *syntax.When:
			m.fillGivens(it.Body, sc)
		case *syntax.Tx:
			m.fillGivens(it.Body, sc)
		case *syntax.Call:
			m.fillGivens(it.Body, sc)
		}
	}
}

// グラフを作って分かったことを報告する。
func (m *Model) reportGraphs() {
	labels, _ := m.stateLabels()
	infos := m.stateInfos()
	seen := map[syntax.Item]map[string]bool{}
	done := map[syntax.Item]bool{}
	// stateは、複数のスライスに入ることがある。どれかのグラフで現れた値は、到達できる。
	reached := map[*syntax.State]int{}
	unknown := map[*syntax.State]bool{}
	// レコードの数の上限で探索しなかった経路のあるスライスの state は、着かない理由が経路が無いことだと言えない
	limited := map[*syntax.State]map[string]bool{}
	results := m.results()
	for i, sl := range m.slices() {
		g := results[i]
		for _, st := range sl.ordered {
			reached[st] |= g.reached[st]
			unknown[st] = unknown[st] || g.partial
			for _, c := range g.cuts {
				for e, n := range c.records {
					if limited[st] == nil {
						limited[st] = map[string]bool{}
					}
					limited[st][fmt.Sprintf("more than %d record(s) of %q", n, e.Name)] = true
				}
			}
		}
		// 件が1つも現れないスライス（どのトリガーもstateを変えない）では、トリガーが動かない。警告は書いたものについての事実にならない。
		appeared := false
		for _, st := range sl.ordered {
			appeared = appeared || g.reached[st] != 0
		}
		if !g.partial && g.terminal > 0 && appeared {
			m.notef(sl.root, "there are %d node(s) with no outgoing edge. no trigger continues from there. example: %s", g.terminal, strings.Join(g.terminalAt, " / "))
			m.trail(g.terminalTrail)
		}
		for inv, at := range g.broken {
			if done[inv] {
				continue
			}
			done[inv] = true
			names := at.labels
			more := ""
			if len(names) > 1 {
				more = fmt.Sprintf(". it also happens in %d other way(s) of ending", len(names)-1)
			}
			if r := m.subsetInvs[inv]; r != nil {
				m.errf(inv, "there is a path where the trigger ends while \"%s.%s\", declared \"subsets %s\", has a record that is not in \"%s.%s\". trigger: %s. state at that point: %s%s", r.from.Name, r.decl.Name, r.subsetOf.decl.Name, r.from.Name, r.subsetOf.decl.Name, names[0], at.first, more)
			} else {
				m.errf(inv, "there is a path where the trigger ends while this invariant does not hold. trigger: %s. state at that point: %s%s", names[0], at.first, more)
			}
			m.trail(at.trail)
		}
		for at, msgs := range m.flow.dangling {
			if seen[at] == nil {
				seen[at] = map[string]bool{}
			}
			for msg := range msgs {
				seen[at][msg] = true
			}
		}
		for at, msgs := range g.dangling {
			for _, msg := range sortedKeys(msgs) {
				if seen[at][msg] {
					continue
				}
				if seen[at] == nil {
					seen[at] = map[string]bool{}
				}
				seen[at][msg] = true
				m.errf(at, "%s. state at that point: %s", msg, msgs[msg].text)
				m.trail(msgs[msg].trail)
			}
		}
		for entry, ex := range g.idem {
			if !done[entry] {
				done[entry] = true
				m.errf(entry, "running entry %q, declared idempotent, twice reaches a state that cannot be reached by running it once. %s", entry.Name, ex.text)
				m.trail(ex.trail)
			}
		}
		for wn, at := range g.nevers {
			if done[wn] {
				continue
			}
			done[wn] = true
			m.errf(wn, "a combination written as never is entered by the processing in the furumospec alone. trigger: %s. state at that point: %s", at.label, at.text)
			m.trail(at.trail)
		}
		if g.partial {
			var names []string
			for _, st := range sl.ordered {
				names = append(names, labels[st])
			}
			why := map[int]string{
				limitEnvs:     fmt.Sprintf("there are too many state combinations in one run of a trigger (more than %d)", maxEnvs),
				limitPaths:    fmt.Sprintf("there are too many paths in one run of a trigger (more than %d)", maxPaths),
				limitBindings: fmt.Sprintf("there are too many ways to relate the givens of a trigger to instances (more than %d)", maxBindings),
			}[g.limit]
			m.notef(sl.root, "%s, so the check that builds the state transition graph was skipped. states that depend on each other: %s", why, sample(names))
		}
		for site, msgs := range g.bads {
			for msg, bad := range msgs {
				by := bad.by
				known := false
				for old := range m.flow.bad[site] {
					known = known || strings.HasPrefix(old, msg)
				}
				if known || seen[site][msg] {
					continue
				}
				if seen[site] == nil {
					seen[site] = map[string]bool{}
				}
				seen[site][msg] = true
				if strings.HasSuffix(msg, txUndoneNote) {
					m.errf(site, "%s", msg)
					m.trail(bad.trail)
					continue
				}
				if by != "" {
					// トリガーの始まりのエラー（reportStartBads）と同じ形で、そうなる経路を1つ添える（2026-12-24）。
					// 前は、どのトリガーがstateを変えたかが無く、書く人が実験して確認していた。
					m.errf(site, "%s. it happens when %s changes the state while waiting for the call to another system", msg, by)
					m.trail(bad.trail)
					continue
				}
				// 変えたトリガーが無く、フロー解析が始まりの値のままの食い違いとしたもの（待つ前に読んでも変えてもいない）は、
				// トリガーが始まったときの値のまま食い違う
				if fmsg, labels := startValueBad(m.flow.startBad[site], msg); fmsg != "" {
					m.errf(site, "%s. it happens when %s starts with this value, and nothing changes it while waiting for the call to another system", fmsg, strings.Join(labels, ", "))
					m.trail(bad.trail)
					continue
				}
				m.errf(site, "%s. this happens when another trigger changes the state while waiting for the call to another system", msg)
				m.trail(bad.trail)
			}
		}
	}
	// 到達できない値。入る遷移の無い値は、フロー解析がすでに警告している。
	// 親の値に到達できないstateの値も、重ねて警告しない。
	for _, st := range m.states {
		if unknown[st] || st.Name == syntax.ExistState {
			continue
		}
		if sl, ok := m.nest[st]; ok && infos[st].many == "" && reached[sl.State]&(1<<valueIndex(sl.State, sl.Value)) == 0 {
			continue
		}
		if reached[st] == 0 {
			// どの値も、どのノードにも無い。どのトリガーもこのentityのstateを変えないと、グラフに件が現れない。
			// 調べていないので、到達できないとは言えない。値を変えるトリガーが無いことは、フロー解析が値ごとに警告している。
			continue
		}
		for i, v := range st.Values {
			if reached[st]&(1<<i) != 0 || !(isExternal(v) || m.flow.entered[st][v.Name]) {
				continue
			}
			if cut := limited[st]; len(cut) > 0 {
				m.notef(v, "no node has %q become %q. paths with %s were not searched, so whether it happens is not decided", st.Name, v.Name, strings.Join(sortedKeys(cut), ", "))
				continue
			}
			m.notef(v, "no node has %q become %q. there is a transition into it, but no path reaches the branch that moves it there", st.Name, v.Name)
		}
	}
}

// 待っている呼び出しのキーから、呼び出しの文を返す。
func (g *graph) callAt(key int32) *syntax.Call {
	if c := g.callOf[key]; c != nil {
		return c
	}
	for _, p := range g.perms {
		if c := g.callOf[p.key(key)]; c != nil {
			return c
		}
	}
	return nil
}

func addName(m map[*syntax.Call]map[string]bool, c *syntax.Call, name string) {
	if m[c] == nil {
		m[c] = map[string]bool{}
	}
	m[c][name] = true
}

// go push でトップレベルの画面を離れる。eは、離れる前の組み合わせ。ownは、離れるトリガー自身の待ち。
// 呼び出しを待っているあいだの値は、待っているトリガーが変えるstateの、そのときの値。画面を離れると呼び出しは止まるので、
// その値のまま残らないように、leave to を書いてあるかを調べる。
func (g *graph) pushLeave(active *Screen, e env, waits []int32, own int32, gs *syntax.Go) {
	for _, st := range g.statesAt[active] {
		if v := g.valueOf(e, st); v != nil {
			g.leftVals[v] = true
		}
	}
	for _, key := range waits {
		root := g.rootOf(key)
		if key == own || root == nil || root.top != active {
			continue
		}
		for _, v := range g.waitingIn(key, active, e) {
			if site := (leaveSite{gs: gs}); leaveToOf(v) == nil && (!g.missing[v].set() || site.before(g.missing[v])) {
				g.missing[v] = site
			}
		}
	}
}

// 呼び出しを待っているあいだの値。結果を受け取るブロックの move の遷移元に書いた、画面のstateの値のうち、
// いまの組み合わせの値。待つための値（読み込み中、送信中）が、これにあたる。
func (g *graph) waitingIn(key int32, active *Screen, e env) []*syntax.Value {
	vals := g.waitVals(key)
	if vals == nil {
		return nil
	}
	var out []*syntax.Value
	for _, st := range g.statesAt[active] {
		if vals[st.Name] == nil {
			continue
		}
		if v := g.valueOf(e, st); v != nil && vals[st.Name][v.Name] {
			out = append(out, v)
		}
	}
	return out
}

// 呼び出しを待っているあいだの値になりうる、stateの名前と値の名前。呼び出し（key）だけで決まるので、グラフごとに1回だけ作る。
// 結果を受け取るブロックの move の遷移元に書いた値のうち、トリガーが呼び出しまでに入れた値（enteredBefore）。
func (g *graph) waitVals(key int32) map[string]map[string]bool {
	if vals, ok := g.waitValCache[key]; ok {
		if verifyGraphMemo && !sameValNames(vals, g.waitValsOf(key)) {
			panic(fmt.Sprintf("the remembered waiting values of call %d differ from the ones found again", key))
		}
		return vals
	}
	vals := g.waitValsOf(key)
	if g.waitValCache == nil {
		g.waitValCache = map[int32]map[string]map[string]bool{}
	}
	g.waitValCache[key] = vals
	return vals
}

// stateの名前から値の名前への2つの表が、同じ組を持つか。
func sameValNames(a, b map[string]map[string]bool) bool {
	if (a == nil) != (b == nil) || len(a) != len(b) {
		return false
	}
	for st, vs := range a {
		if len(b[st]) != len(vs) {
			return false
		}
		for v := range vs {
			if !b[st][v] {
				return false
			}
		}
	}
	return true
}

func (g *graph) waitValsOf(key int32) map[string]map[string]bool {
	c := g.callAt(key)
	if c == nil {
		return nil
	}
	from := map[string]map[string]bool{} // stateの名前から、遷移元の値へ
	// 結果を受け取るブロックから呼ぶ process の中の move も数える（失敗したら読み込み直す、など）
	root := g.rootOf(key)
	seen := map[*syntax.Process]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Call:
				if p := g.processOf(root, it); p != nil && !seen[p] {
					seen[p] = true
					walk(p.Body)
				}
			case *syntax.Move:
				if len(it.Target) == 1 {
					if from[it.Target[0]] == nil {
						from[it.Target[0]] = map[string]bool{}
					}
					for _, f := range it.From {
						from[it.Target[0]][f] = true
					}
				}
			case *syntax.When:
				if it.Outcome != "cancel" {
					walk(it.Body)
				}
			}
		}
	}
	walk(c.Body)
	entered := g.enteredBefore(root, c)
	if entered == nil {
		return from
	}
	vals := map[string]map[string]bool{}
	for st, vs := range from {
		for v := range vs {
			if entered[st][v] {
				if vals[st] == nil {
					vals[st] = map[string]bool{}
				}
				vals[st][v] = true
			}
		}
	}
	return vals
}

// 呼び出しを待つために入った値。トリガーの本体を、呼び出しまで順に読み、その途中の move の遷移先（入れ子の値の初期値の
// 指定も）と、do の while に書いた値を集める（2026-12-28）。呼び出しが見つからなければ nil（絞らない）。
func (g *graph) enteredBefore(root *unit, c *syntax.Call) map[string]map[string]bool {
	if root == nil {
		return nil
	}
	put := func(m map[string]map[string]bool, st, v string) {
		if m[st] == nil {
			m[st] = map[string]bool{}
		}
		m[st][v] = true
	}
	var inits func(m map[string]map[string]bool, ins []syntax.Init)
	inits = func(m map[string]map[string]bool, ins []syntax.Init) {
		for _, in := range ins {
			put(m, in.Name, in.Value)
			inits(m, in.Inner)
		}
	}
	clone := func(m map[string]map[string]bool) map[string]map[string]bool {
		out := make(map[string]map[string]bool, len(m))
		for k, vs := range m {
			out[k] = make(map[string]bool, len(vs))
			for v := range vs {
				out[k][v] = true
			}
		}
		return out
	}
	start := map[string]map[string]bool{}
	if do, ok := root.at.(*syntax.Do); ok && do.While != nil {
		for _, a := range atoms(do.While) {
			if len(a.Path) == 1 {
				for _, v := range a.Values {
					put(start, a.Path[0], v)
				}
			}
		}
	}
	var found map[string]map[string]bool
	seen := map[*syntax.Process]bool{}
	var walk func(items []syntax.Item, m map[string]map[string]bool) bool
	walk = func(items []syntax.Item, m map[string]map[string]bool) bool {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if len(it.Target) == 1 {
					put(m, it.Target[0], it.To)
				}
				inits(m, it.Inits)
			case *syntax.When:
				if walk(it.Body, clone(m)) {
					return true
				}
			case *syntax.Tx:
				if walk(it.Body, m) {
					return true
				}
			case *syntax.Call:
				if it == c {
					found = m
					return true
				}
				if p := g.processOf(root, it); p != nil && !seen[p] {
					seen[p] = true
					if walk(p.Body, clone(m)) {
						return true
					}
				}
				if walk(it.Body, clone(m)) {
					return true
				}
			}
		}
		return false
	}
	walk(root.body, start)
	return found
}

// 画面のstateの、組み合わせの中の値を返す。stateが存在しなければnil。
func (g *graph) valueOf(e env, st *syntax.State) *syntax.Value {
	key, _ := g.f.register("", st, false)
	idx := g.f.ensure(e, key)[0].val(key)
	if idx < 0 || idx >= len(st.Values) {
		return nil
	}
	return st.Values[idx]
}

// 呼び出しを待っているノードの、待っているあいだの値（waitingIn）。systemの直下のトリガーの go push は、
// どの画面のどの値からでも離れるので、スライスに入っていなければ、これらの値の全部に leave to を求める。
func (g *graph) waitingValues() map[*Screen]map[*syntax.Value]bool {
	out := map[*Screen]map[*syntax.Value]bool{}
	for _, n := range g.nodes {
		if n.active == nil {
			continue
		}
		for _, key := range n.waits {
			root := g.rootOf(key)
			if root == nil || root.top != n.active {
				continue
			}
			for _, v := range g.waitingIn(key, n.active, n.env) {
				if out[n.active] == nil {
					out[n.active] = map[*syntax.Value]bool{}
				}
				out[n.active][v] = true
			}
		}
	}
	return out
}

// トリガーの中の call が、同じsystemのprocessを呼ぶなら、そのprocess。トリガーの画面から外側の画面、systemの順に探す。
func (g *graph) processOf(u *unit, c *syntax.Call) *syntax.Process {
	if u == nil || c.Self || len(c.Target) != 1 {
		return nil
	}
	for _, scr := range u.sc.sys.chain(u.sc.screen) {
		if p := scr.Processes[c.Target[0]]; p != nil {
			return p
		}
	}
	return u.sc.sys.Processes[c.Target[0]]
}

// 待っている呼び出しのキーが、呼び出し先の entry の中の呼び出しなら、その entry を待っている呼び出し（呼び出し元の
// トリガーの中の call）のキーを返す。そうでなければ、そのまま。entry の中の呼び出しのキーの名前は、呼び出し元の
// 呼び出しのキーの名前に、entry の given の関連づけ（「[」から）と中の呼び出しを足したもの（remote）。
func (g *graph) callerKey(key int32) int32 {
	name := g.names[key]
	for i := 0; i < len(name); i++ {
		if name[i] != '[' {
			continue
		}
		if id, ok := g.ids[name[:i]]; ok && g.conts[id] != nil {
			return id
		}
	}
	return key
}

// systemの直下の、起動の操作か（go replace か go reset で画面を作り、go push しない）。
func (g *graph) launcher(u *unit) bool {
	on, ok := u.at.(*syntax.On)
	return ok && u.sc.screen == nil && g.m.trans.launcher[on]
}

// 結びつけ b が、引数で決まった結びつけ fixed と合うか。
func sameFixed(b, fixed map[string]string) bool {
	for name, inst := range fixed {
		if v, ok := b[name]; ok && v != inst {
			return false
		}
	}
	return true
}
