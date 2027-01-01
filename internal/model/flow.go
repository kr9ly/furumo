package model

import (
	"fmt"
	"math"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 1つのトリガーの中の、stateのフローを調べる。
//
// トリガーの中の文を順に読み、その時点でstateが取りうる値の組み合わせを、全部持って進む。
// 値は有限なので、近似はしない。トリガーに現れないstateは、どの値でもよいものとして、組み合わせに入れない。
// ほかのトリガーの割り込みは、ここでは扱わない。グラフを作る検査で扱う。

// stateの値の組み合わせ1つ。stateを参照する名前ごとに、値の番号を持つ。
// manyのstateは、「それぞれの値について、0件か、1件以上か」をビットで持つ。
//
// 名前には、フロー解析ごとに番号を振り、値は番号で引く配列に持つ。組み合わせの複製と、
// 同じ組み合わせかどうかの比較が、探索の時間の大半を占めるので、連想配列にはしない。
type env = *envData

type envData struct {
	tab *vartab
	v   []int16
}

// stateを参照する名前の番号。
type vartab struct {
	ids   map[string]int
	names []string
	// 状態のグラフで、トリガーの経路を読むあいだ、読んだキーを記録する（memoRun）。
	trace *readTrace
	// 値が「存在する」でも、ノードの区別では入っていないのと同じに扱うキー（alwaysExistsKind）
	alwaysExists []bool
	// alwaysExists が真の番号。遷移ごとに、名前の表の全部を調べないために持つ
	alwaysIdx []int
}

func (t *vartab) id(key string) int {
	if i, ok := t.ids[key]; ok {
		return i
	}
	i := len(t.names)
	t.ids[key] = i
	t.names = append(t.names, key)
	return i
}

const (
	// 親のstateがその値でないために、stateが存在しないことを表す。
	absent = -1
	// 組み合わせに、そのstateが入っていないことを表す。
	unset = math.MinInt16
)

// 1つの時点で持つ組み合わせの数の上限。超えたら、そのトリガーのフロー解析をやめる。
const maxEnvs = 20000

func (f *flow) newEnv() env {
	if f.tab == nil {
		f.tab = &vartab{ids: map[string]int{}}
	}
	return &envData{tab: f.tab}
}

// 組み合わせの値を読む。結果を決める読み方は、全部ここを通す（状態のグラフの覚え書きが、読んだキーを記録する）。
func (e env) get(key string) (int, bool) {
	i, ok := e.tab.ids[key]
	if t := e.tab.trace; t != nil {
		t.note(e.tab, key, i, ok)
	}
	if !ok || i >= len(e.v) || e.v[i] == unset {
		return 0, false
	}
	return int(e.v[i]), true
}

// 値を返す。入っていなければ0。
func (e env) val(key string) int {
	v, _ := e.get(key)
	return v
}

// 入っている名前を返す。
func (e env) keys() []string {
	out := make([]string, 0, len(e.v))
	for i, v := range e.v {
		if v != unset {
			out = append(out, e.tab.names[i])
		}
	}
	return out
}

func (e env) sortedKeys() []string {
	out := e.keys()
	sort.Strings(out)
	return out
}

// 同じ組み合わせなら同じになる文字列を返す。
func (e env) encode() string {
	n := len(e.v)
	for n > 0 && e.v[n-1] == unset {
		n--
	}
	buf := make([]byte, 2*n)
	for i := 0; i < n; i++ {
		buf[2*i] = byte(e.v[i])
		buf[2*i+1] = byte(uint16(e.v[i]) >> 8)
	}
	return string(buf)
}

// 組み合わせの一部を写した組み合わせを作るときに、名前で引き直さずに、番号のまま写してよいか。
// 2つが同じ名前の表を持ち、読んだキーを記録していない（tab.trace）とき。記録しているあいだは、名前で読む（getを通す）。
func copyByIndex(e, ne env) bool { return e.tab == ne.tab && e.tab.trace == nil }

// eの値のうち、keepが真を返すものだけを、作ったばかりの組み合わせneに、番号のまま写して返す。copyByIndexが真のときだけ使う。
// 名前で読んで put するのと同じ組み合わせになる（並びの長さも、最後に入れた番号まで）。
func keepByIndex(e, ne env, keep func(k string, v int16) bool) env {
	return keepByIndexAt(e, ne, func(i int, v int16) bool { return keep(e.tab.names[i], v) })
}

// keepByIndex と同じ。keep には、名前の代わりに番号を渡す（名前の表を引かずに決められるとき）。
func keepByIndexAt(e, ne env, keep func(i int, v int16) bool) env {
	last := -1
	var nv []int16
	for i, v := range e.v {
		if v == unset || !keep(i, v) {
			continue
		}
		if nv == nil {
			nv = make([]int16, len(e.v))
			for j := range nv {
				nv[j] = unset
			}
		}
		nv[i] = v
		last = i
	}
	if nv != nil {
		ne.v = nv[:last+1]
	}
	return ne
}

// 番号のまま写した組み合わせが、名前で写したものと同じかを確かめる（検証モード）。
func mustSameEnv(what string, got, want env) {
	if len(got.v) != len(want.v) {
		panic(fmt.Sprintf("%s: the env copied by index differs from the one copied by name: %v, %v", what, got.v, want.v))
	}
	for i := range got.v {
		if got.v[i] != want.v[i] {
			panic(fmt.Sprintf("%s: the env copied by index differs from the one copied by name: %v, %v", what, got.v, want.v))
		}
	}
}

// 書くキーは、読んだキーにも数える。状態のグラフの覚え書きは、結果を開始の組み合わせとの差分で持つので、今の値を読まずに
// 書く所（tx の取り消し、delete）があると、開始の値と同じ値を書いた結果が、違う値の組み合わせに当たったときに書かれない。
func (e env) noteWrite(key string, i int) {
	if t := e.tab.trace; t != nil {
		t.note(e.tab, key, i, true)
	}
}

// 値を1つ変えた組み合わせを、新しく作って返す。
func (e env) with(key string, value int) env {
	i := e.tab.id(key)
	e.noteWrite(key, i)
	n := len(e.v)
	if i >= n {
		n = i + 1
	}
	nv := make([]int16, n)
	copy(nv, e.v)
	for j := len(e.v); j < n; j++ {
		nv[j] = unset
	}
	nv[i] = int16(value)
	return &envData{tab: e.tab, v: nv}
}

// その場で値を入れる。作ったばかりの組み合わせにだけ使う。
func (e env) put(key string, value int) {
	i := e.tab.id(key)
	e.noteWrite(key, i)
	for len(e.v) <= i {
		e.v = append(e.v, unset)
	}
	e.v[i] = int16(value)
}

// その場で値を外す。作ったばかりの組み合わせにだけ使う。
func (e env) del(key string) {
	i, ok := e.tab.ids[key]
	if !ok {
		return
	}
	e.noteWrite(key, i)
	if i < len(e.v) {
		e.v[i] = unset
	}
}

// 名前がprefixで始まる値を外した組み合わせを、新しく作って返す。外すものが無ければ、eをそのまま返す。
// 読んだことにしない（状態のグラフの覚え書きが、読んだキーに数えない）。
func (e env) without(prefix string) env {
	var nv []int16
	for i, v := range e.v {
		if v != unset && strings.HasPrefix(e.tab.names[i], prefix) {
			if nv == nil {
				nv = append([]int16(nil), e.v...)
			}
			nv[i] = unset
		}
	}
	if nv == nil {
		return e
	}
	return &envData{tab: e.tab, v: nv}
}

type envSet map[string]env

func (s envSet) add(e env) { s[e.encode()] = e }

func (s envSet) addAll(other envSet) {
	for k, e := range other {
		s[k] = e
	}
}

// フロー解析が追跡しているstate1つ。
type fvar struct {
	st        *syntax.State
	many      bool
	prefix    string // entityのstateなら「givenの名前.」。screenのstateなら""
	parent    string // 入れ子のstateなら、親のstateのキー
	parentIdx int    // 親のstateが、どの値のときに存在するか
	// 関連端なら、その関連端。st は、指す先を値に持つ、作ったstate（flowref.go の refVar）
	ref *refEnd
	// 関係をたどった先のレコードのstateと関連端の、仕様書の文の主語（「まとめて使わなくする会員」の統合先）。経路の探索が決める。
	// ほかは""
	subj string
	// 関連端の値ごとの、仕様書の文の言い方（null は""）。経路の探索が決める
	vtext []string
	// 多重度 * のもとの方向の関連端の、含むかの変数なら、相手の件の名前（memberVar）。ほかは""
	member string
	// 関連端の値のうち、この関連端で決めた given（given 先: 会員.統合先 の 先）。その値は「指す先がある」と読む
	bound map[int]bool
	// このトリガーが作るレコードを指す値の番号
	unborn map[int]bool
}

// フロー解析で分かったことを、furumospecの全部について集めたもの。
// processは呼び出し箇所ごとに解析するので、到達するかどうかは、全部の呼び出し箇所を集計して決める。
type flowFacts struct {
	whenVisited map[*syntax.When]bool
	whenReached map[*syntax.When]bool
	moveVisited map[*syntax.Move]bool
	moveFrom    map[*syntax.Move]map[string]bool
	entered     map[*syntax.State]map[string]bool // moveで入った値
	left        map[*syntax.State]map[string]bool // moveで出た値
	leftVia     map[*syntax.State]map[string]bool // 外側の値が変わって無くなった、値の中のstateの値
	unknownVia  map[*syntax.State]bool            // 外側の値が変わったときに、値の中のstateの値が分からなかった
	bad         map[syntax.Item]map[string]bool
	// トリガーの始まり（最初のほかのsystemの呼び出しより前）のmoveの、遷移元の食い違い。文ごとに、文から、
	// その経路を読んだトリガーのラベルへ。状態のグラフで検査してから報告する（reportStartBads）
	startBad    map[syntax.Item]map[string]map[string]bool
	cycles      map[*syntax.Process]string
	skipped     map[syntax.Item]bool
	sameSkipped map[syntax.Item]bool
	navs        map[navEdge]bool // 到達したgoの文。トリガーごと
	// トップレベルのscreenを、goで離れるときの、そのscreenのstateの値。go backで戻ったときの値になる。
	// 値の組ごとに1つ。トリガーが読まないstateは、組に入らない（どの値でもよい）。
	leaves map[*Screen]map[string][]leaveVal
	// stateごとの、値が実際に変わった遷移。遷移元と遷移先の組ごとに、遷移を起こしたトリガーを持つ。
	trans map[*syntax.State]map[[2]string]map[string]bool
	// ほかのsystemの呼び出しを待ったあとのwhenとmove。読むstateと、そこを読んだトリガー。
	// 待っている間に、ほかのトリガーがそのstateを変えうるなら、到達しないwhenと、なりえない遷移元を報告しない。
	afterWait map[syntax.Item]map[*syntax.State]bool
	waitedBy  map[syntax.Item]map[string]bool
	// 1つのトリガーの解析で報告した、削除したレコードを指す関連端。状態のグラフが、同じものを重ねて出さない（dangling.go）
	dangling map[syntax.Item]map[string]bool
}

// ほかのフロー解析で分かったことを、統合する。トリガーごとの解析は並列に行い、あとでfurumospecに書いた順に統合する。
func (a *flowFacts) merge(b *flowFacts) {
	for site, msgs := range b.dangling {
		for msg := range msgs {
			a.addDangling(site, msg)
		}
	}
	for site, msgs := range b.startBad {
		if a.startBad[site] == nil {
			a.startBad[site] = map[string]map[string]bool{}
		}
		for msg, labels := range msgs {
			if a.startBad[site][msg] == nil {
				a.startBad[site][msg] = map[string]bool{}
			}
			for l := range labels {
				a.startBad[site][msg][l] = true
			}
		}
	}
	for site, sts := range b.afterWait {
		if a.afterWait[site] == nil {
			a.afterWait[site] = map[*syntax.State]bool{}
		}
		for st := range sts {
			a.afterWait[site][st] = true
		}
	}
	for site, labels := range b.waitedBy {
		if a.waitedBy[site] == nil {
			a.waitedBy[site] = map[string]bool{}
		}
		for l := range labels {
			a.waitedBy[site][l] = true
		}
	}
	for k := range b.whenVisited {
		a.whenVisited[k] = true
	}
	for k := range b.whenReached {
		a.whenReached[k] = true
	}
	for k := range b.moveVisited {
		a.moveVisited[k] = true
		if a.moveFrom[k] == nil {
			a.moveFrom[k] = map[string]bool{}
		}
	}
	for k, set := range b.moveFrom {
		if a.moveFrom[k] == nil {
			a.moveFrom[k] = map[string]bool{}
		}
		for v := range set {
			a.moveFrom[k][v] = true
		}
	}
	for st, set := range b.entered {
		for v := range set {
			mark(a.entered, st, v)
		}
	}
	for st, set := range b.left {
		for v := range set {
			mark(a.left, st, v)
		}
	}
	for st, set := range b.leftVia {
		for v := range set {
			mark(a.leftVia, st, v)
		}
	}
	for st := range b.unknownVia {
		a.unknownVia[st] = true
	}
	for scr, set := range b.leaves {
		if a.leaves[scr] == nil {
			a.leaves[scr] = map[string][]leaveVal{}
		}
		for k, vals := range set {
			a.leaves[scr][k] = vals
		}
	}
	for site, set := range b.bad {
		if a.bad[site] == nil {
			a.bad[site] = map[string]bool{}
		}
		for msg := range set {
			a.bad[site][msg] = true
		}
	}
	for p, where := range b.cycles {
		if a.cycles[p] == "" {
			a.cycles[p] = where
		}
	}
	for k := range b.skipped {
		a.skipped[k] = true
	}
	for k := range b.sameSkipped {
		a.sameSkipped[k] = true
	}
	for k := range b.navs {
		a.navs[k] = true
	}
	for st, byPair := range b.trans {
		if a.trans[st] == nil {
			a.trans[st] = map[[2]string]map[string]bool{}
		}
		for pair, set := range byPair {
			if a.trans[st][pair] == nil {
				a.trans[st][pair] = map[string]bool{}
			}
			for label := range set {
				a.trans[st][pair][label] = true
			}
		}
	}
}

func newFlowFacts() flowFacts {
	return flowFacts{
		whenVisited: map[*syntax.When]bool{},
		whenReached: map[*syntax.When]bool{},
		moveVisited: map[*syntax.Move]bool{},
		moveFrom:    map[*syntax.Move]map[string]bool{},
		entered:     map[*syntax.State]map[string]bool{},
		left:        map[*syntax.State]map[string]bool{},
		leftVia:     map[*syntax.State]map[string]bool{},
		unknownVia:  map[*syntax.State]bool{},
		bad:         map[syntax.Item]map[string]bool{},
		cycles:      map[*syntax.Process]string{},
		skipped:     map[syntax.Item]bool{},
		sameSkipped: map[syntax.Item]bool{},
		navs:        map[navEdge]bool{},
		leaves:      map[*Screen]map[string][]leaveVal{},
		trans:       map[*syntax.State]map[[2]string]map[string]bool{},
		afterWait:   map[syntax.Item]map[*syntax.State]bool{},
		startBad:    map[syntax.Item]map[string]map[string]bool{},
		waitedBy:    map[syntax.Item]map[string]bool{},
	}
}

type flow struct {
	condGivens map[string]*syntax.Given // 条件で選ぶ given。名前（fc.norm）から（condgiven.go）
	m          *Model
	// 読んでいる tx の入れ子の深さ。tx が始まる時点の値を写すキーの名前に使う
	txDepth int
	// 初期値ではなく、どの値でもよいものとして読むstate。グラフで、スライスの外のstateを読む、外から起きるentryに使う。
	free func(v *fvar) bool
	vars map[string]*fvar
	// vars のうち、件が集合に入っているかを持つキー（登録した順）。組み合わせのたびに vars の全部を回さないため
	flagKeys []string
	// vars のうち、関連端の指す先を持つキー（登録した順）
	refKeys []string
	stack   []*syntax.Process
	pending []envSet // call selfに到達した組み合わせ。processの呼び出しごと
	aborted bool
	quiet   int
	// when cancel を読んでいる間。遷移元が合わないことを、フロー解析では報告しない（グラフが報告する）
	lenient int
	// いま読んでいる経路が、ほかのsystemの呼び出しを待ったあとか
	// and の右に書いた「is not null」の名前。左の読みのエラーで、書く順を言う
	notNullRight []string
	waited       bool
	// いま読んでいる move の対象のキーを、トリガーが始まってから読んでも変えてもいないか（組み合わせにキーが無い）。
	// 待ったあとでも、始まりの値のままの食い違いは、始まりの食い違いとして状態のグラフで確かめる（2026-12-30）
	startVal bool
	badEnv   env    // 遷移元の食い違いを見つけたときの組み合わせ。状態のグラフが、報告の例に使う
	badKey   string // そのときの、食い違ったstateのキー。状態のグラフが、そのstateを変えたトリガーを探すのに使う
	tab      *vartab
	facts    *flowFacts // 分かったことの置き場所。トリガーごとに持ち、あとで統合する
	origins  bool       // stateごとに、事前条件のデータを持つ。経路ごとに、事前条件のデータの条件を出すのに使う
	label    string     // 読んでいるトリガーの名前
	ctx      string     // 同じレコードにしたgivenの組み合わせ。報告に付ける
	// 多重度 1 の関連端の先のレコードを読む所の候補を出した（mult1Candidates）
	unlinked bool
	// given の名前から、仕様書の文の主語（「givenの説明」、関係で決めた given は「元の説明」の関連端）。経路の探索だけが持つ
	subject func(name string) string
	written map[*syntax.State]bool
	created map[string]createdRecord // このトリガーで作ったレコード（印の名前から）
	reads   map[*syntax.State]bool   // 変数を持たずに読む state（create [*] の元の集合）
	deleted map[string]bool          // このトリガーで削除したレコード（印の名前）
	// 0..1 と書いた given のレコード。存在しないかもしれない
	optional map[string]bool
	called   map[*syntax.Entry]bool
	top      *Screen // 読んでいるトリガーがあるscreenを含む、トップレベルのscreen
	// グラフを作るときの設定。
	initial bool                     // 組み合わせに無いstateを、初期値として読む
	qualify map[*syntax.State]string // screenのstateのキー。screenをまたいで一意にする
	graph   *graph
	gos     []*syntax.Go
	goIndex map[*syntax.Go]int // goの文から、gosの番号へ
}

// いま読んでいる処理の文脈。
type fctx struct {
	sc    scope
	alias map[string]string // 引数の名前から、呼び出し元での名前へ
	site  syntax.Item       // 呼び出し先の中を読んでいるときの、呼び出し元のcall
	same  map[string]string // トリガーのgivenの名前から、同じレコードを指す代表の名前へ
	known []knownRec        // 経路の探索で、ここまでに読んだレコード（pstate.known）
}

// fresh の文で付け替えた、まだ何もしていない別のレコードの名前に付ける印。この印を含むキーの state は、初期値だけを取り、
// 事前条件のデータに入れない（ensure、split）
const freshMark = "\x02fresh"

// fresh の文のあとの fctx。given の名前を、文の位置ごとに決まる、別のレコードの名前に向ける。
func (fc fctx) freshen(it *syntax.Fresh) fctx {
	same := make(map[string]string, len(fc.same)+1)
	for k, v := range fc.same {
		same[k] = v
	}
	same[fc.norm(it.Name)] = fc.inst(it.Name) + freshSuffix(it)
	fc.same = same
	return fc
}

// fresh の文で付け替えたレコードのキーに付ける印。文の位置ごとに決まる
func freshSuffix(it *syntax.Fresh) string {
	file, line := it.Pos()
	return fmt.Sprintf("%s@%s:%d", freshMark, file, line)
}

// キーの名前に \x02 を使うのは freshMark だけなので、1バイトで探す（state のキーを作るたびに呼ぶ）
func isFreshKey(key string) bool { return strings.IndexByte(key, freshMark[0]) >= 0 }

// givenか引数の名前を、どの1件を指すかを表す名前にする。
func (fc fctx) inst(name string) string {
	name = fc.norm(name)
	if rep, ok := fc.same[name]; ok {
		return rep
	}
	return name
}

func (fc fctx) norm(name string) string {
	if a, ok := fc.alias[name]; ok {
		return a
	}
	return name
}

type returns map[string]envSet

func (r returns) add(name string, set envSet) {
	if r[name] == nil {
		r[name] = envSet{}
	}
	r[name].addAll(set)
}

func (r returns) merge(other returns) {
	for name, set := range other {
		r.add(name, set)
	}
}

// トリガー1つのフロー解析を行う。whileは、doの条件。
// 同じentityのgivenが複数あれば、同じレコードにする組み合わせごとに読む。
//
// ここでは、解析するトリガーを登録するだけにする。解析は、名前の解決が全部終わってから、並列に行う。
func (m *Model) flowUnit(at syntax.Item, label string, body []syntax.Item, while syntax.Expr, sc scope) {
	u := newUnit(at, label)
	u.body, u.while, u.sc = body, while, sc
	u.name = label[strings.LastIndex(label, ".")+1:]
	u.top = sc.sys.topOf(sc.screen)
	m.units = append(m.units, u)
}

// 登録したトリガーのフロー解析を、並列に行う。トリガーどうしは独立なので、結果をトリガーごとに集めて、
// furumospecに書いた順に統合する。並列数を変えても、結果は変わらない。
func (m *Model) runFlows() {
	results := make([]*flowFacts, len(m.units))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j] = m.flowOne(m.units[j])
			}
		}()
	}
	for j := range m.units {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	for _, facts := range results {
		m.flow.merge(facts)
	}
}

func (m *Model) flowOne(u *unit) *flowFacts {
	facts := newFlowFacts()
	body, sc := u.body, u.sc
	u.givens = m.unitGivens(body, sc)
	parts, over := m.partitions(body, sc)
	if over && len(body) > 0 {
		facts.sameSkipped[body[0]] = true
	}
	for _, same := range parts {
		f := &flow{m: m, vars: map[string]*fvar{}, ctx: describeSame(same), top: u.top, facts: &facts, label: u.label}
		fc := fctx{sc: sc, alias: map[string]string{}, same: same}
		end, rets := f.run(body, f.start(sc, u.while, fc), fc)
		if f.created != nil {
			f.checkCreated(end, "when the trigger ends")
			for _, name := range sortedKeys(rets) {
				f.checkCreated(rets[name], "when the trigger ends")
			}
		}
		if f.deleted != nil {
			f.checkDeleted(end, u.at, fc)
			for _, name := range sortedKeys(rets) {
				f.checkDeleted(rets[name], u.at, fc)
			}
		}
		u.absorb(f)
		if f.aborted && len(body) > 0 {
			facts.skipped[body[0]] = true
		}
	}
	return &facts
}

// トリガーが始まる時点の組み合わせを返す。
// 入れ子のscreenのトリガーは、親のstateが、そのscreenを含む値のときにだけ発生する。
func (f *flow) start(sc scope, while syntax.Expr, fc fctx) envSet {
	start := f.newEnv()
	for _, scr := range sc.sys.chain(sc.screen) {
		for sl := scr.In; sl.State != nil; sl = f.m.nest[sl.State] {
			key, _ := f.register("", sl.State, false)
			start.put(key, valueIndex(sl.State, sl.Value))
		}
	}
	set := envSet{}
	set.add(start)
	if while != nil {
		set = f.filter(set, while, fc)
	}
	return set
}

func valueIndex(st *syntax.State, name string) int {
	for i, v := range st.Values {
		if v.Name == name {
			return i
		}
	}
	return absent
}

func (f *flow) register(prefix string, st *syntax.State, many bool) (string, *fvar) {
	key := prefix + st.Name
	if q, ok := f.qualify[st]; ok && prefix == "" {
		key = q
	}
	if v := f.vars[key]; v != nil {
		return key, v
	}
	v := &fvar{st: st, many: many, prefix: prefix}
	f.vars[key] = v
	if st.Kind == alwaysExistsKind && f.tab != nil {
		i := f.tab.id(key)
		for len(f.tab.alwaysExists) <= i {
			f.tab.alwaysExists = append(f.tab.alwaysExists, false)
		}
		if !f.tab.alwaysExists[i] {
			f.tab.alwaysExists[i] = true
			f.tab.alwaysIdx = append(f.tab.alwaysIdx, i)
		}
	}
	if strings.HasPrefix(st.Name, memberState) {
		f.flagKeys = append(f.flagKeys, key)
	}
	if sl, ok := f.m.nest[st]; ok && !many {
		v.parent, _ = f.register(prefix, sl.State, false)
		v.parentIdx = valueIndex(sl.State, sl.Value)
	}
	return key, v
}

// 画面のstateの、組み合わせのキー。名前が重なるstateは、qualifyの名前。
func (f *flow) stateKey(st *syntax.State) string {
	if q, ok := f.qualify[st]; ok {
		return q
	}
	return st.Name
}

// stateを参照するパスを、組み合わせのキーにする。解決できないパスは、名前の解決が報告している。
// 関係をたどる名前（キー.端末.状態）は、そこで決めた given があればその名前に置き換える。無ければ、たどった関連端の名前を
// キーに残す（指す先を、ほかの given と別のレコードとして読む）。名前の最後が関連端なら、指す先を値に持つキー。
func (f *flow) key(path []string, fc fctx) (string, *fvar) {
	path = canonPath(path, fc.sc)
	prefix := ""
	if len(path) > 1 {
		prefix = fc.inst(path[0]) + "."
		for _, seg := range path[1 : len(path)-1] {
			prefix += seg + "."
		}
		if len(f.m.refs) > 0 && fc.sc.givens[path[0]] != nil {
			if w, err := f.m.walkPath(&syntax.Node{}, path, fc.sc); err == nil && w.ref != nil {
				return f.refVar(prefix, path, w, fc)
			}
		}
	}
	st, many, _ := f.m.stateQuiet(path, fc.sc)
	if st == nil {
		return "", nil
	}
	key, v := f.register(prefix, st, many)
	if f.subject != nil && v.subj == "" && len(f.m.refs) > 0 {
		v.subj = f.refSubject(path[:len(path)-1], fc)
	}
	return key, v
}

// 事前条件のデータを持つキー。originsのときに、stateのキーごとに、もう1つ持つ。
const originPrefix = "\x00"

// 組み合わせにそのstateが入っていなければ、取りうる値の数だけ組み合わせを分ける。
// originsのときは、分けた時点の値を、事前条件のデータとして、別のキーにも入れる。moveは、こちらを変えない。
func (f *flow) ensure(e env, key string) []env {
	if _, ok := e.get(key); ok {
		return []env{e}
	}
	out := f.split(e, key)
	if f.origins && !isFreshKey(key) {
		for _, ne := range out {
			ne.put(originPrefix+key, ne.val(key))
		}
	}
	return out
}

func (f *flow) split(e env, key string) []env {
	v := f.vars[key]
	// create も delete も無い entity のレコードは、外で作られうるので、存在するかは、初期値からの解析でもどちらの値でもありうる
	anyExist := v.st.Name == syntax.ExistState && !f.m.existTracked[v.st]
	if f.initial && (f.free == nil || !f.free(v)) && !anyExist || isFreshKey(key) {
		if v.parent == "" {
			return []env{e.with(key, 0)}
		}
		pe := f.ensure(e, v.parent)[0]
		if pe.val(v.parent) != v.parentIdx {
			return []env{pe.with(key, absent)}
		}
		return []env{pe.with(key, 0)}
	}
	// このトリガーで作ったばかりのレコードは、どの関連端からも指されていない（指していれば、削除のあとに残った関連端になる）
	if f.created != nil && v.ref != nil && v.member != "" && createdIn(e, v.member) {
		return []env{e.with(key, 0)}
	}
	if v.ref != nil && v.ref.decl.Mult == "1" {
		// 多重度 1 の関連端は、読む時点では必ず指している（null の値を取らない）
		out := make([]env, 0, len(v.st.Values)-1)
		for i := 1; i < len(v.st.Values); i++ {
			if f.created == nil || !createdIn(e, v.st.Values[i].Name) {
				out = append(out, e.with(key, i))
			}
		}
		return out
	}
	if v.parent != "" {
		var out []env
		for _, pe := range f.ensure(e, v.parent) {
			if pe.val(v.parent) != v.parentIdx {
				out = append(out, pe.with(key, absent))
				continue
			}
			for i := range v.st.Values {
				out = append(out, pe.with(key, i))
			}
		}
		return out
	}
	n := len(v.st.Values)
	if v.many {
		if n > 12 {
			f.aborted = true
			return []env{e.with(key, 0)}
		}
		n = 1 << n
	}
	out := make([]env, 0, n)
	for i := 0; i < n; i++ {
		if f.created == nil || v.ref == nil || v.member != "" || i == 0 || !createdIn(e, v.st.Values[i].Name) {
			out = append(out, e.with(key, i))
		}
	}
	return out
}

// 組み合わせのどれにも、キーが無いか（トリガーが始まってから、そのstateを読んでも変えてもいない）。
func untouched(set envSet, key string) bool {
	for _, e := range set {
		if _, ok := e.get(key); ok {
			return false
		}
	}
	return true
}

func (f *flow) expand(set envSet, key string) envSet {
	out := envSet{}
	for _, e := range set {
		for _, ne := range f.ensure(e, key) {
			out.add(ne)
		}
	}
	if len(out) > maxEnvs {
		f.aborted = true
	}
	return out
}

// 条件が成り立つ組み合わせだけを残す。
func (f *flow) filter(set envSet, cond syntax.Expr, fc fctx) envSet {
	for _, a := range atoms(cond) {
		if identity(a, fc.sc) {
			continue
		}
		if set2, ok := f.m.setAtoms[a]; ok {
			// 集合は、状態のグラフでだけ調べる。1つのトリガーの解析では、どちらの分岐も通る
			if f.graph != nil {
				set = f.expandSet(set, a, set2, fc)
			} else {
				f.readSetCond(a, set2)
			}
			continue
		}
		a = f.m.normAtom(a, fc.sc)
		if r, owner := f.memberTarget(canonPath(a.Path, fc.sc), fc); r != nil {
			for _, k := range f.memberKeys(a, r, owner, fc) {
				set = f.expand(set, k)
			}
			continue
		}
		if ir := f.inverseOf(a, fc); ir != nil {
			for i := range ir.insts {
				set = f.expand(set, ir.refs[i])
				if ir.states != nil {
					set = f.expand(set, ir.states[i])
				}
			}
			continue
		}
		if key, v := f.key(a.Path, fc); v != nil {
			set = f.expand(set, key)
		}
	}
	out := envSet{}
	for k, e := range set {
		if f.holds(e, cond, fc) {
			out[k] = e
		}
	}
	return out
}

func (f *flow) holds(e env, cond syntax.Expr, fc fctx) bool {
	switch c := cond.(type) {
	case *syntax.Binary:
		l, r := f.holds(e, c.Left, fc), f.holds(e, c.Right, fc)
		switch c.Kind {
		case "and":
			return l && r
		case "or":
			return l || r
		}
		return !l || r
	case *syntax.Atom:
		if identity(c, fc.sc) {
			return (fc.inst(c.Path[0]) == fc.inst(c.Values[0])) != c.Not
		}
		if set, ok := f.m.setAtoms[c]; ok {
			if f.graph == nil {
				return f.knownSetHolds(e, c, set, fc)
			}
			return f.setHolds(e, c, set, fc)
		}
		c = f.m.normAtom(c, fc.sc)
		if r, owner := f.memberTarget(canonPath(c.Path, fc.sc), fc); r != nil {
			return f.memberHolds(e, c, r, owner, fc)
		}
		if ir := f.inverseOf(c, fc); ir != nil {
			return f.inverseHolds(e, ir, c, fc)
		}
		key, v := f.key(c.Path, fc)
		if v == nil {
			return true
		}
		cur := e.val(key)
		if v.ref != nil {
			return f.refHolds(v, cur, c, fc)
		}
		if !v.many {
			return cur != absent && contains(c.Values, v.st.Values[cur].Name)
		}
		anyIn, allIn := false, true
		for i, val := range v.st.Values {
			if cur&(1<<i) == 0 {
				continue
			}
			if contains(c.Values, val.Name) {
				anyIn = true
			} else {
				allIn = false
			}
		}
		switch c.Quant {
		case "none":
			return !anyIn
		case "any":
			return anyIn
		}
		return allIn
	}
	return true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (f *flow) bad(at syntax.Item, fc fctx, format string, args ...any) {
	if (f.quiet > 0 || f.lenient > 0) && f.graph == nil {
		return
	}
	msg := fmt.Sprintf(format, args...)
	site := at
	if fc.site != nil {
		path, line := at.Pos()
		site = fc.site
		msg = fmt.Sprintf("in the callee's move (%s:%d), %s", path, line, msg)
	}
	if f.graph != nil {
		f.graph.mismatch(site, msg, f.badEnv)
		return
	}
	if f.ctx != "" {
		msg += ". " + f.ctx
	}
	// トリガーの始まりの食い違いは、状態のグラフで検査してから報告する。
	if (!f.waited || f.startVal) && f.label != "" && (strings.HasPrefix(format, "%q may be %q at this point") || strings.HasPrefix(format, "%q may not exist at this point") || strings.HasPrefix(format, mult1Unlinked) || format == memberAlready || format == memberMissing) {
		if f.facts.startBad[site] == nil {
			f.facts.startBad[site] = map[string]map[string]bool{}
		}
		if f.facts.startBad[site][msg] == nil {
			f.facts.startBad[site][msg] = map[string]bool{}
		}
		f.facts.startBad[site][msg][f.label] = true
		return
	}
	if f.facts.bad[site] == nil {
		f.facts.bad[site] = map[string]bool{}
	}
	f.facts.bad[site][msg] = true
}

// 遷移を、組み合わせの全部に適用する。遷移元はアサーションなので、合わない組み合わせがあれば報告する。
func (f *flow) move(set envSet, mv *syntax.Move, fc fctx) envSet {
	key, v := f.key(mv.Target, fc)
	if v != nil && v.ref != nil {
		return f.refMove(set, mv, key, v, fc)
	}
	if v == nil || valueIndex(v.st, mv.To) == absent {
		return set
	}
	set = f.guardNull(set, mv, mv.Target, fc)
	facts := f.facts
	if f.written == nil {
		f.written = map[*syntax.State]bool{}
	}
	f.written[v.st] = true
	if f.quiet == 0 {
		facts.moveVisited[mv] = true
		if facts.moveFrom[mv] == nil {
			facts.moveFrom[mv] = map[string]bool{}
		}
	}
	seen := func(name string) {
		if f.quiet == 0 {
			facts.moveFrom[mv][name] = true
		}
	}
	// 値が変わる遷移を、入る遷移と出る遷移として記録する。同じ値への遷移は数えない。
	edge := func(st *syntax.State, from, to string) {
		if f.quiet > 0 || from == to {
			return
		}
		mark(facts.left, st, from)
		mark(facts.entered, st, to)
		// 状態遷移図には、遷移元に書いた値からの遷移だけを描く。書いていない値からの遷移は、エラーとして報告する。
		if !contains(mv.From, from) {
			return
		}
		if facts.trans[st] == nil {
			facts.trans[st] = map[[2]string]map[string]bool{}
		}
		pair := [2]string{from, to}
		if facts.trans[st][pair] == nil {
			facts.trans[st][pair] = map[string]bool{}
		}
		facts.trans[st][pair][f.label] = true
	}
	target := strings.Join(mv.Target, ".")
	to := valueIndex(v.st, mv.To)
	out := envSet{}
	f.startVal = untouched(set, key)
	defer func() { f.startVal = false }()
	for _, e := range f.expand(set, key) {
		cur := e.val(key)
		if v.many {
			next := cur
			for i, val := range v.st.Values {
				if cur&(1<<i) != 0 && contains(mv.From, val.Name) {
					seen(val.Name)
					edge(v.st, val.Name, mv.To)
					next = next&^(1<<i) | 1<<to
				}
			}
			out.add(e.with(key, next))
			continue
		}
		if cur == absent {
			parent := f.vars[v.parent]
			f.badEnv, f.badKey = e, key
			f.bad(mv, fc, "%q may not exist at this point. %q may not be %q", target, parent.st.Name, parent.st.Values[v.parentIdx].Name)
			out.add(e)
			continue
		}
		name := v.st.Values[cur].Name
		if conds := fromCondsOf(mv, name); conds != nil && contains(mv.From, name) {
			// 遷移元の値に、中のstateの条件がある（2026-12-28）。組み合わせを、中の値で分けて確かめる
			var okEnvs []env
			for _, x := range f.condSplit([]env{e}, v.prefix, v.st.Values[cur], conds) {
				if x.ok {
					okEnvs = append(okEnvs, x.e)
					continue
				}
				f.badEnv, f.badKey = x.e, x.key
				f.bad(mv, fc, "%q may be %q at this point, which is not written in the condition on source value %q", strings.Join(append(mv.Target[:len(mv.Target)-1:len(mv.Target)-1], x.st.Name), "."), x.st.Values[x.e.val(x.key)].Name, name)
				okEnvs = append(okEnvs, x.e)
			}
			if len(okEnvs) > 1 {
				// 分けた組み合わせごとに、この先を読む
				rest := envSet{}
				for _, x := range okEnvs[1:] {
					rest.add(x)
				}
				out.addAll(f.move(rest, mv, fc))
			}
			e = okEnvs[0]
			seen(name)
		} else if contains(mv.From, name) {
			seen(name)
		} else {
			f.badEnv, f.badKey = e, key
			switch {
			case v.st.Name != syntax.ExistState:
				f.bad(mv, fc, "%q may be %q at this point, which is not written as a source value", target, name)
			case name == syntax.ExistNo:
				f.bad(mv, fc, "%q may be missing at this point, and this statement deletes it", strings.Join(mv.Target[:len(mv.Target)-1], "."))
			default:
				f.bad(mv, fc, "%q may already exist at this point, and this statement creates it", strings.Join(mv.Target[:len(mv.Target)-1], "."))
			}
		}
		edge(v.st, name, mv.To)
		if cur != to && f.quiet == 0 {
			f.markLeftVia(graphStore{f, e, v.prefix}, v.st.Values[cur])
		}
		ne := e.with(key, to)
		if cur != to {
			// 値が変わると、元の値の入れ子のstateは無くなる。新しい値の入れ子のstateは、初期値になる。
			leaveValue(&f.m.trans, graphStore{f, ne, v.prefix}, v.st, cur, nil)
		}
		for _, it := range v.st.Values[to].Items {
			inner, ok := it.(*syntax.State)
			if !ok {
				continue
			}
			ck, _ := f.register(v.prefix, inner, false)
			init, given := 0, false
			var deeper []syntax.Init
			for _, in := range mv.Inits {
				if in.Name == inner.Name {
					if idx := valueIndex(inner, in.Value); idx != absent {
						init, given, deeper = idx, true, in.Inner
						if f.quiet == 0 {
							mark(facts.entered, inner, in.Value)
						}
					}
				}
			}
			changed := cur != to
			if cur == to && given {
				// 値が変わらない move で中のstateを決めた値にするとき、中のstateの前の値の中は無くなる
				gs := graphStore{f, ne, v.prefix}
				// 持っていなければ、初期値（親の値は変わらないので、中のstateは存在する）
				old, ok := gs.value(inner)
				if !ok {
					old = 0
				}
				changed = old != init
				if old != init {
					leaveValue(&f.m.trans, gs, inner, old, nil)
					// 中のstateは、前の値から出た。出る遷移に数える（transient の検査と、出る遷移の無い値の警告）。
					// 前は数えず、親の値を同じ値に移して中を決める書き方で、中の値に出る遷移が無いと報告していた（2026-12-28）
					if f.quiet == 0 && old >= 0 && old < len(inner.Values) {
						mark(facts.left, inner, inner.Values[old].Name)
					}
				}
			}
			if cur != to || given {
				ne.put(ck, init)
				f.written[inner] = true // 親の値に入ると、中のstateも決まる
			}
			if changed {
				// 中のstateの値の中のstate（入れ子が2レベル以上）も、初期値になる（changeValue と同じ）。前は1レベルだけ書き、
				// 組み合わせに残っていた前の値を読んで、入ったばかりの値の中のstateを、初期値でない値として報告していた（2026-12-28）
				f.initNested(ne, v.prefix, inner.Values[init])
			}
			if len(deeper) > 0 {
				// 中の中のstateに決めた値（{ 商品の有無 = あり { 注文可否 = 注文不可 } }。2026-12-28）
				f.applyInits(ne, v.prefix, inner.Values[init], deeper, changed)
			}
		}
		out.add(ne)
	}
	return out
}

// 値 val に入ったとき、その中のstateを、中の中まで初期値にする。
func (f *flow) initNested(e env, prefix string, val *syntax.Value) {
	for _, it := range val.Items {
		inner, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		ck, _ := f.register(prefix, inner, false)
		e.put(ck, 0)
		f.written[inner] = true
		f.initNested(e, prefix, inner.Values[0])
	}
}

// 値valの中のstateに、決めた値（inits）を入れる。値が変われば、前の値の中は無くなり、決めた値の中は初期値になる。中の中も。
// freshなら、valに入ったばかりで、中のstateは初期値を入れただけ。初期値から出たとは数えない。
func (f *flow) applyInits(e env, prefix string, val *syntax.Value, inits []syntax.Init, fresh bool) {
	gs := graphStore{f, e, prefix}
	for _, it := range val.Items {
		inner, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		for _, in := range inits {
			if in.Name != inner.Name {
				continue
			}
			idx := valueIndex(inner, in.Value)
			if idx == absent {
				continue
			}
			ck, _ := f.register(prefix, inner, false)
			old, ok := gs.value(inner)
			if !ok {
				old = 0
			}
			if old != idx {
				if old >= 0 && old < len(inner.Values) {
					leaveValue(&f.m.trans, gs, inner, old, nil)
					if f.quiet == 0 && !fresh {
						mark(f.facts.left, inner, inner.Values[old].Name)
					}
				}
				e.put(ck, idx)
				f.initNested(e, prefix, inner.Values[idx])
			}
			if f.quiet == 0 {
				mark(f.facts.entered, inner, in.Value)
			}
			f.written[inner] = true
			f.applyInits(e, prefix, inner.Values[idx], in.Inner, fresh || old != idx)
		}
	}
}

// 値 val から出るとき、その中のstateの、そのときの値を記録する（中の中も）。
func (f *flow) markLeftVia(gs graphStore, val *syntax.Value) {
	for _, it := range val.Items {
		inner, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		i, ok := gs.value(inner)
		if !ok || i < 0 || i >= len(inner.Values) {
			f.markUnknownVia(inner)
			continue
		}
		mark(f.facts.leftVia, inner, inner.Values[i].Name)
		f.markLeftVia(gs, inner.Values[i])
	}
}

// 値の中のstateの値が分からないまま、外側の値から出る。そのstateと、その値の中のstate（中の中も）を、値の分からなかったstateにする。
// 中の値が分からなければ、中の中の値も分からない（2026-12-28）
func (f *flow) markUnknownVia(st *syntax.State) {
	f.facts.unknownVia[st] = true
	for _, v := range st.Values {
		for _, it := range v.Items {
			if inner, ok := it.(*syntax.State); ok {
				f.markUnknownVia(inner)
			}
		}
	}
}

func mark(set map[*syntax.State]map[string]bool, st *syntax.State, value string) {
	if set[st] == nil {
		set[st] = map[string]bool{}
	}
	set[st][value] = true
}

// キーkのstateが、キーouterのstateの値の中に書かれているかどうかを返す。
func (f *flow) inside(k, outer string) bool {
	for v := f.vars[k]; v != nil && v.parent != ""; v = f.vars[v.parent] {
		if v.parent == outer {
			return true
		}
	}
	return false
}

// 文の並びを読む。戻り値は、最後まで進んだ組み合わせと、resultかfailの文に到達した組み合わせ。
func (f *flow) run(items []syntax.Item, cur envSet, fc fctx) (envSet, returns) {
	rets := returns{}
	stmts := statements(items)
	for i := 0; i < len(stmts) && !f.aborted; i++ {
		switch it := stmts[i].(type) {
		case *syntax.Given:
			f.m.putGiven(fc.sc, it)
			if it.Mult == "0..1" {
				if f.optional == nil {
					f.optional = map[string]bool{}
				}
				f.optional[fc.inst(it.Name)] = true
			}
			if it.Mult == "*" {
				cur = f.bindSet(cur, it.Name, fc)
			} else if len(f.m.starSets) > 0 {
				cur = f.bindLaterGiven(cur, it.Name, fc)
			}
			if rel := f.m.relGivens[it]; rel != nil {
				cur = f.bindRelation(cur, it.Name, rel, fc)
			}
			if len(it.Where) > 0 {
				cur = f.bindCondition(cur, it, fc)
			}
		case *syntax.When:
			if it.Cond == nil {
				continue
			}
			fork := forkAt(stmts, i, fc.sc)
			next := envSet{}
			waited, anyWaited := f.waited, false
			for _, w := range fork {
				f.waited = waited
				if waited {
					for _, a := range atoms(w.Cond) {
						f.noteAfterWait(w, a.Path, fc)
					}
				}
				in := f.guardCond(cur, w, w.Cond, fc)
				branch := f.filter(in, w.Cond, fc)
				if len(cur) > 0 && f.quiet == 0 {
					f.facts.whenVisited[w] = true
					if len(branch) > 0 {
						f.facts.whenReached[w] = true
					}
				}
				ft, r := f.run(w.Body, branch, fc)
				next.addAll(ft)
				rets.merge(r)
				anyWaited = anyWaited || f.waited
			}
			f.waited = anyWaited
			cur, i = next, i+len(fork)-1
			for _, w := range fork {
				fc.sc = f.m.afterStmt(fc.sc, w)
			}
		case *syntax.Move:
			if set, ok := f.m.setMoves[it]; ok {
				cur = f.moveSet(cur, it, set, fc)
				continue
			}
			if f.waited {
				f.noteAfterWait(it, it.Target, fc)
			}
			f.checkMoveUnique(cur, it, fc)
			cur = f.move(cur, it, fc)
			fc.sc = f.m.afterStmt(fc.sc, it)
		case *syntax.SetChange:
			cur = f.setChange(cur, it, fc)
		case *syntax.Exists:
			if it.Create != nil {
				f.checkCreateUnique(cur, it, fc)
				f.checkCreateExists(cur, it, fc)
			}
			cur = f.exists(cur, it, fc)
		case *syntax.Create:
			if c := f.m.createEach[it]; c != nil {
				cur = f.createEach(cur, c, fc)
			}
		case *syntax.Delete:
			if set, ok := f.m.setDeletes[it]; ok {
				cur = f.deleteSet(cur, it, set, fc)
			} else if it.All {
				cur = f.deleteAll(cur, it, fc)
			}
		case *syntax.Forget:
			cur = f.markDeleted(f.forget(cur, it, fc), it.Target, fc)
		case *syntax.Call:
			ft, r := f.call(it, cur, fc)
			cur = ft
			rets.merge(r)
			fc.sc = f.m.afterStmt(fc.sc, it)
		case *syntax.Tx:
			// 中で fail が起きると、中の遷移は起きなかったものとして読む（シナリオの経路と同じ）。
			// 始まる時点の値を隠したキーに写しておき、fail で返す組み合わせを、その値に戻す
			keys := f.txKeys(it.Body, fc)
			if len(keys) == 0 {
				ft, r := f.run(it.Body, cur, fc)
				cur = ft
				rets.merge(r)
				fc.sc = f.m.afterStmt(fc.sc, it)
				break
			}
			tag := fmt.Sprintf("%sflow%d\x00", txPrefix, f.txDepth)
			f.txDepth++
			ft, r := f.run(it.Body, f.txSave(cur, keys, tag), fc)
			f.txDepth--
			cur = f.txEnd(ft, keys, tag, false)
			fails := txFails(it.Body)
			for name, set := range r {
				rets.add(name, f.txEnd(set, keys, tag, fails[name]))
			}
			fc.sc = f.m.afterStmt(fc.sc, it)
		case *syntax.Return:
			if sys, entry, ok := f.m.entryReturn(it); ok {
				f.checkAfterUnique(cur, sys, entry, it.Name, false, it, fc)
			}
			rets.add(it.Name, cur)
			cur = envSet{}
		case *syntax.Never:
			cur = envSet{}
		case *syntax.Go:
			cur = f.goStmt(it, cur, fc)
		}
	}
	return cur, rets
}

func (f *flow) call(c *syntax.Call, cur envSet, fc fctx) (envSet, returns) {
	rets := returns{}
	if c.Self {
		if n := len(f.pending); n > 0 {
			f.pending[n-1].addAll(cur)
		}
		return envSet{}, rets
	}
	whens, rest := f.m.splitCall(c, fc.sc)
	if len(f.m.refs) > 0 && len(c.Target) == 2 && !c.Inline {
		fc.sc = fc.sc.waited()
	}
	if f.created != nil && len(c.Target) == 2 && !c.Inline {
		f.checkCreated(cur, "before the trigger waits for another system")
	}
	plain := cur
	branch := func(string) envSet { return cur }
	switch {
	case c.Inline:
		ft, r := f.run(rest, cur, fc)
		rets.merge(r)
		plain = ft
		branch = func(string) envSet { return ft }
	case len(c.Target) == 1 && fc.sc.sys.decisionFor(c.Target[0], fc.sc.screen) != nil:
		// 自分のsystemの中の判断。stateを変えずに、宣言した結果のどれにも分かれる。どれになるかは、値の層が決める。
		// 待つ呼び出しではない（f.waitedを立てない）。
		plain = envSet{}
	case len(c.Target) == 1:
		p, def := f.findProcess(c.Target[0], fc.sc)
		if p == nil {
			break
		}
		ft, prets := f.process(p, def, c.Args, cur, fc)
		plain = envSet{}
		plain.addAll(ft)
		for _, set := range prets {
			plain.addAll(set)
		}
		branch = func(name string) envSet {
			if set := prets[name]; set != nil {
				return set
			}
			return envSet{}
		}
	case len(c.Target) == 2:
		sys := f.m.Systems[c.Target[0]]
		if sys != nil && sys.Entries[c.Target[1]] != nil {
			if f.called == nil {
				f.called = map[*syntax.Entry]bool{}
			}
			f.called[sys.Entries[c.Target[1]]] = true
		}

		if sys == nil || sys.Operations[c.Target[1]] == nil {
			break // entryは、呼び出し元のgivenとつながっていないので、呼び出し元のstateを変えない
		}
		plain, branch = f.operation(sys, sys.Operations[c.Target[1]], c, cur, fc)
	}
	// キャンセルされうる呼び出しのwhen cancelは、呼び出しを待っている時点の組み合わせから読む。
	// キャンセルされたあとは、トリガーが終わる。キャンセルされない呼び出しのwhen cancelは、別の検査が警告する。
	//
	// キャンセルは、ほかのトリガー（cancel の文、go push）が起こし、when cancel はそのあとに読む。そのトリガーが
	// stateを変えていることがあるので、when cancel が移すstateは、どの値でもよいものとして読む。
	// 待つ間に変わった値が遷移元に合わないことは、状態遷移グラフが報告する。
	if w := cancelWhen(c); w != nil && len(f.m.cancels[c]) > 0 {
		// 呼び出しが tx の中なら、中の遷移を取り消してから読む（2026-12-27）
		start := f.txUndoSet(cur)
		f.moved(w.Body, fc, func(key string, v *fvar) {
			next := envSet{}
			for _, e := range f.expand(start, key) {
				if e.val(key) == absent {
					next.add(e)
					continue
				}
				for i := range v.st.Values {
					next.add(e.with(key, i))
				}
			}
			start = next
		})
		f.lenient++
		_, r := f.run(w.Body, start, fc)
		f.lenient--
		rets.merge(r)
	}
	// ほかのsystemを呼んだあとは、待っている間に、ほかのトリガーがstateを変えうる。
	if len(c.Target) == 2 {
		f.waited = true
		if !c.Inline {
			plain = f.createdWhileWaiting(plain, fc)
			arrived := branch
			branch = func(name string) envSet { return f.createdWhileWaiting(arrived(name), fc) }
		}
	}
	if len(whens) == 0 {
		return plain, rets
	}
	out := envSet{}
	for _, w := range whens {
		if sys, callee := calleeOf(c, fc); callee != "" {
			f.checkAfterUnique(branch(w.Name), sys, callee, w.Name, len(c.Target) == 2 && !c.Inline, w, fc)
		}
		ft, r := f.run(w.Body, branch(w.Name), fc)
		rets.merge(r)
		// when failのブロックが終わると、トリガーが終わる。先の文へは進まない。
		// entryとsystemの直下のprocessでは、resultかfailの文で終わることを、別の検査で確認している。
		if w.Outcome != "fail" {
			out.addAll(ft)
		}
	}
	return out, rets
}

// goの文を読む。画面遷移は、スライスの依存に数えない。screenだけを頂点にした、別のグラフで調べる。
// 状態遷移グラフを作るときは、通った組み合わせにフラグを付ける。遷移先のノードは、トリガーを読み終えてから決める。
func (f *flow) goStmt(g *syntax.Go, cur envSet, fc fctx) envSet {
	if len(cur) == 0 {
		return cur
	}
	// 入れ子のscreenへのgoは、親のstateのmoveとして読む。親のstateが、このトリガーから見える場合だけ。
	// 見えない（ほかのトップレベルのscreenの中の、入れ子のscreenへ行く）なら、画面遷移として読む。
	nested := false
	for _, mv := range f.m.goMoves[g] {
		if st, _, _ := f.m.stateQuiet(mv.Target, fc.sc); st != f.m.goMove[mv] {
			break
		}
		cur = f.move(cur, mv, fc)
		nested = true
	}
	if f.graph == nil {
		f.facts.navs[navEdge{sys: fc.sc.sys, from: f.top, stmt: g, trigger: f.label}] = true
		if g.To == "screen" && !nested && g.Mode == "push" {
			f.leave(cur, fc)
		}
		return cur
	}
	// 文ごとに番号を1つ振る。読むたびに足すと、番号が組み合わせの値の幅を越える。
	if f.goIndex == nil {
		f.goIndex = map[*syntax.Go]int{}
	}
	idx := f.goIndex[g]
	if idx == 0 {
		f.gos = append(f.gos, g)
		idx = len(f.gos)
		f.goIndex[g] = idx
	}
	out := envSet{}
	for _, e := range cur {
		out.add(e.with(goKey, idx))
	}
	return out
}

// 遷移元の値の、中のstateの条件で分けた組み合わせ1つ。okでなければ、合わないstate（st、キーkey）を持つ。
type condEnv struct {
	e   env
	ok  bool
	st  *syntax.State
	key string
}

// 組み合わせを、値vの中のstateの条件（conds）で分ける。中のstateの値が分からなければ、取りうる値で分ける。
func (f *flow) condSplit(envs []env, prefix string, v *syntax.Value, conds []syntax.NestCond) []condEnv {
	out := make([]condEnv, 0, len(envs))
	for _, e := range envs {
		out = append(out, condEnv{e: e, ok: true})
	}
	for _, c := range conds {
		var inner *syntax.State
		for _, it := range v.Items {
			if s, ok := it.(*syntax.State); ok && s.Name == c.Name {
				inner = s
			}
		}
		if inner == nil {
			continue
		}
		ck, _ := f.register(prefix, inner, false)
		var next []condEnv
		for _, x := range out {
			if !x.ok {
				next = append(next, x)
				continue
			}
			for _, ne := range f.ensure(x.e, ck) {
				i := ne.val(ck)
				if i < 0 || i >= len(inner.Values) || !contains(c.Values, inner.Values[i].Name) {
					next = append(next, condEnv{ne, false, inner, ck})
					continue
				}
				if len(c.Inner) == 0 {
					next = append(next, condEnv{e: ne, ok: true})
					continue
				}
				next = append(next, f.condSplit([]env{ne}, prefix, inner.Values[i], c.Inner)...)
			}
		}
		out = next
	}
	return out
}

// 画面を離れたときに、外側のstateを指す leave to を当てた組み合わせ。外側のstateの値を変え、中のstateを無くす。
// 同じstateの leave to は、呼ぶ側が leftValue で当てる（外側の値は leave to を持たないので、順は問わない）。
func (f *flow) outerLeft(e env, top *Screen) env {
	if len(f.m.trans.outer) == 0 {
		return e
	}
	for _, scr := range append([]*Screen{top}, f.m.trans.nested[top]...) {
		for _, st := range f.m.trans.byDepth[scr] {
			// 変数を足さない（register は、このフロー解析の変数の表を変える）
			key := f.stateKey(st)
			cur, ok := e.get(key)
			if !ok || cur < 0 {
				continue
			}
			dst, to := f.m.trans.leaveDest(st, cur)
			if dst == st {
				continue
			}
			dkey := f.stateKey(dst)
			dv := f.vars[dkey]
			if dv == nil {
				continue
			}
			if dcur, ok := e.get(dkey); ok && dcur != to {
				e = e.with(dkey, to)
				leaveValue(&f.m.trans, graphStore{f, e, dv.prefix}, dst, dcur, nil)
			}
		}
	}
	return e
}

// 値の組の1つ。stateと、値の番号。absentは、親のstateがその値でないために、存在しないこと。
type leaveVal struct {
	st  *syntax.State
	val int
}

// トップレベルのscreenを、goで離れる。離れるときの、そのscreenのstateの値を記録する。
// systemの直下のトリガー（起動、通知を開く）のgoは、記録しない。どの画面からでも起きるが、新しく画面を開くもので、
// 全部の値を記録すると、どの画面も、戻ったときにどの値でもよくなる。
// go push で離れるときの値に leave to があれば、記録するのは、その先の値。
func (f *flow) leave(cur envSet, fc fctx) {
	top := f.top
	if top == nil {
		return
	}
	infos := f.m.stateInfos()
	if f.facts.leaves[top] == nil {
		f.facts.leaves[top] = map[string][]leaveVal{}
	}
	for _, e := range cur {
		e = f.outerLeft(e, top)
		// 鍵は、stateの名前と値の番号。名前の順に並べるので、実行ごとに変わらない。
		var vals []leaveVal
		var names []string
		for _, k := range e.keys() {
			if v := f.vars[k]; v != nil && v.prefix == "" && !v.many && infos[v.st].top == top {
				val := leftValue(v.st, e.val(k))
				vals = append(vals, leaveVal{v.st, val})
				names = append(names, fmt.Sprintf("%s=%d;", k, val))
			}
		}
		sort.Strings(names)
		key := strings.Join(names, "")
		f.facts.leaves[top][key] = vals
	}
}

// ほかのsystemのoperationを呼んだあとの組み合わせを返す。
// 結果ごとに、呼び出し先のmoveを適用する。maybe appliedのfailは、呼び出し先が処理を実行していない場合と、
// どれかの結果で終了した場合の両方を含める。
func (f *flow) operation(sys *System, op *syntax.Operation, c *syntax.Call, cur envSet, fc fctx) (envSet, func(string) envSet) {
	octx, outcomes, results, maybe := f.opInfo(sys, op, c, fc)
	apply := func(o *syntax.Outcome) envSet {
		ft, _ := f.run(o.Body, cur, octx)
		return ft
	}
	branch := func(name string) envSet {
		if o := outcomes[name]; o != nil {
			return apply(o)
		}
		if !maybe[name] {
			return cur
		}
		out := envSet{}
		out.addAll(cur)
		f.quiet++
		for _, o := range outcomes {
			out.addAll(apply(o))
		}
		f.quiet--
		return out
	}
	plain := cur
	if len(results) == 1 {
		plain = apply(results[0])
	}
	return plain, branch
}

// operationを呼び出す場所について、結果のブロックを読むための文脈、結果の一覧、resultの一覧、
// maybe appliedのfailの名前を返す。
func (f *flow) opInfo(sys *System, op *syntax.Operation, c *syntax.Call, fc fctx) (fctx, map[string]*syntax.Outcome, []*syntax.Outcome, map[string]bool) {
	octx := fctx{sc: scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: f.m.newRels(), sets: f.m.newSets(), absent: map[string]bool{}}, alias: map[string]string{}, site: c, same: fc.same}
	for i, p := range op.Params {
		if e, _ := f.m.entityQuiet(p.Type, octx.sc); e != nil {
			octx.sc.givens[p.Name] = e
		}
		if i < len(c.Args) {
			octx.alias[p.Name] = fc.norm(c.Args[i])
		}
	}
	outcomes := map[string]*syntax.Outcome{}
	var results []*syntax.Outcome
	for _, it := range op.Items {
		if o, ok := it.(*syntax.Outcome); ok {
			outcomes[o.Name] = o
			if !o.Fail {
				results = append(results, o)
			}
		}
	}
	return octx, outcomes, results, f.m.maybeFails(sys)
}

// そのsystemのshapeにある、maybe appliedのfailの名前を返す。
func (m *Model) maybeFails(sys *System) map[string]bool {
	maybe := map[string]bool{}
	if shape := m.Shapes[sys.Shape]; shape != nil {
		for _, it := range shape.Items {
			if sf, ok := it.(*syntax.ShapeFail); ok && sf.Applied == "maybe" {
				maybe[sf.Name] = true
			}
		}
	}
	return maybe
}

func (f *flow) findProcess(name string, sc scope) (*syntax.Process, *Screen) {
	for _, scr := range sc.sys.chain(sc.screen) {
		if p := scr.Processes[name]; p != nil {
			return p, scr
		}
	}
	return sc.sys.Processes[name], nil
}

// processを、呼び出し箇所の組み合わせから読む。call selfは、到達した組み合わせから、もう一度最初から読む。
// 組み合わせは有限なので、新しい組み合わせが出なくなったところで終わる。
func (f *flow) process(p *syntax.Process, def *Screen, args []string, cur envSet, fc fctx) (envSet, returns) {
	rets := returns{}
	for _, on := range f.stack {
		if on == p {
			return cur, rets
		}
	}
	pfc := f.processCtx(p, def, args, fc)
	f.stack = append(f.stack, p)
	defer func() { f.stack = f.stack[:len(f.stack)-1] }()

	out := envSet{}
	envs := map[string]env{}
	edges := map[string][]string{}
	seen := map[string]bool{}
	var queue []string
	for k, e := range cur {
		envs[k] = e
		queue = append(queue, k)
	}
	sort.Strings(queue)
	for len(queue) > 0 && !f.aborted {
		k := queue[0]
		queue = queue[1:]
		if seen[k] {
			continue
		}
		seen[k] = true
		f.pending = append(f.pending, envSet{})
		one := envSet{}
		one[k] = envs[k]
		ft, r := f.run(p.Body, one, pfc)
		again := f.pending[len(f.pending)-1]
		f.pending = f.pending[:len(f.pending)-1]
		out.addAll(ft)
		rets.merge(r)
		next := make([]string, 0, len(again))
		for nk, ne := range again {
			envs[nk] = ne
			next = append(next, nk)
		}
		sort.Strings(next)
		edges[k] = next
		queue = append(queue, next...)
		if len(seen) > maxEnvs {
			f.aborted = true
		}
	}
	if f.quiet == 0 && f.facts.cycles[p] == "" {
		if k, ok := findCycle(edges); ok {
			f.facts.cycles[p] = f.describe(envs[k])
		}
	}
	return out, rets
}

// processの中を読むための文脈を作る。引数の名前は、呼び出し元での名前に関連づける。
func (f *flow) processCtx(p *syntax.Process, def *Screen, args []string, fc fctx) fctx {
	psc := scope{sys: fc.sc.sys, givens: map[string]*syntax.Entity{}, rels: f.m.newRels(), inProcess: true, absent: map[string]bool{}}
	if def != nil {
		psc, _ = f.m.screenScopeQuiet(fc.sc.sys, def)
		psc.inProcess = true
	}
	pfc := fctx{sc: psc, alias: map[string]string{}, site: fc.site, same: fc.same}
	for i, prm := range p.Params {
		if e, _ := f.m.entityQuiet(prm.Type, psc); e != nil {
			psc.givens[prm.Name] = e
		}
		if i < len(args) {
			pfc.alias[prm.Name] = fc.norm(args[i])
		}
	}
	return pfc
}

// call selfのつながりの中に、同じ組み合わせへ戻る経路があれば、その組み合わせを返す。
func findCycle(edges map[string][]string) (string, bool) {
	const (
		white = iota
		gray
		black
	)
	color := map[string]int{}
	var visit func(k string) (string, bool)
	visit = func(k string) (string, bool) {
		color[k] = gray
		for _, n := range edges[k] {
			if color[n] == gray {
				return n, true
			}
			if color[n] == white {
				if found, ok := visit(n); ok {
					return found, true
				}
			}
		}
		color[k] = black
		return "", false
	}
	for _, k := range sortedKeys(edges) {
		if color[k] == white {
			if found, ok := visit(k); ok {
				return found, true
			}
		}
	}
	return "", false
}

func (f *flow) describe(e env) string {
	var parts []string
	// 存在しないレコードは、値を並べない
	var missing []string
	if f.m.existStates != nil {
		for _, k := range e.sortedKeys() {
			if v := f.vars[k]; v != nil && v.st.Name == syntax.ExistState && v.st.Values[e.val(k)].Name == syntax.ExistNo {
				missing = append(missing, strings.TrimSuffix(k, syntax.ExistState))
			}
		}
	}
	for _, k := range e.sortedKeys() {
		v := f.vars[k]
		if slices.ContainsFunc(missing, func(p string) bool { return strings.HasPrefix(k, p) && (v == nil || v.st.Name != syntax.ExistState) }) {
			continue
		}
		// 始めから存在し、無くならないレコードは、存在することを例に書かない
		if v != nil && v.st.Kind == alwaysExistsKind {
			continue
		}
		if text := describeValue(k, v, e.val(k)); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, ", ")
}

// state1つの値を、文にする。存在しないstateなら""。
// エラーの文面にだけ使う。furumospecから生成する文書には使わない。
func describeValue(name string, v *fvar, cur int) string {
	if v == nil || cur == absent {
		return ""
	}
	if v.member != "" {
		// 多重度 * の関連端が、相手を含むか（"<S.会員#1>.グループ" contains "<S.グループ#1>"）
		owner, member := strings.TrimSuffix(v.prefix, ".")+"."+v.ref.decl.Name, v.member
		if member == "*" {
			member = otherRecord
		}
		if cur == 1 {
			return "\"" + owner + "\" contains \"" + member + "\""
		}
		return "\"" + owner + "\" does not contain \"" + member + "\""
	}
	if v.st.Name == syntax.ExistState {
		record := "\"" + strings.TrimSuffix(name, "."+syntax.ExistState) + "\""
		if v.st.Values[cur].Name == syntax.ExistNo {
			return record + " does not exist"
		}
		return record + " exists"
	}
	if !v.many {
		return "\"" + name + "\" is \"" + v.st.Values[cur].Name + "\""
	}
	var present []string
	for i, val := range v.st.Values {
		if cur&(1<<i) != 0 {
			present = append(present, val.Name)
		}
	}
	if len(present) == 0 {
		return "\"" + name + "\" has none"
	}
	return "\"" + name + "\" has \"" + strings.Join(present, "\" and \"") + "\""
}

func (m *Model) notef(at syntax.Item, format string, args ...any) {
	m.errf(at, format, args...)
	d := m.diags[len(m.diags)-1]
	d.Note = true
	d.Annotations = directAnnotations(at)
}

// E2Eテストの話の警告。notef と同じに、指しているもののアノテーションを添え、scenario の e2e に書いたアノテーションも添える。
// block は、e2e のブロックの番号（1から）。0なら、scenario の全部の e2e のもの。どの警告がE2Eテストの話かは、警告を出す所で決める
func (m *Model) notefE2E(at syntax.Item, sc *syntax.Scenario, block int, format string, args ...any) {
	m.notef(at, format, args...)
	d := m.diags[len(m.diags)-1]
	d.Annotations = append(d.Annotations, e2eAnnotations(sc, block)...)
}

// scenario の e2e に書いたアノテーション。block は、e2e のブロックの番号（1から）。0なら、全部の e2e のもの。
func e2eAnnotations(sc *syntax.Scenario, block int) []*syntax.Annotation {
	if sc == nil {
		return nil
	}
	var out []*syntax.Annotation
	if block > 0 {
		if block <= len(sc.E2EBlocks) {
			for _, it := range sc.E2EBlocks[block-1].Items {
				if a, ok := it.(*syntax.Annotation); ok {
					out = append(out, a)
				}
			}
		}
		return out
	}
	for _, it := range sc.Items {
		if e, ok := it.(*syntax.E2E); ok {
			out = append(out, directAnnotations(e)...)
		}
	}
	return out
}

// 警告が指しているもののブロックに、直接書いてあるアノテーションを返す。入れ子のブロックの中のものは、含めない。
// アノテーションは、それを囲むブロックのものについての話。警告が指しているものにブロックが無ければ、何も返さない。
// 意図どおりとして残す警告には、理由をアノテーションで書く。検査は、警告を消さずに、それを添えて報告する。
func directAnnotations(at syntax.Item) []*syntax.Annotation {
	v := reflect.ValueOf(at)
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	var out []*syntax.Annotation
	for _, name := range []string{"Items", "Body"} {
		f := v.FieldByName(name)
		if !f.IsValid() || f.Type() != itemsType {
			continue
		}
		for _, it := range f.Interface().([]syntax.Item) {
			if a, ok := it.(*syntax.Annotation); ok {
				out = append(out, a)
			}
		}
	}
	return out
}

// フロー解析で分かったことを報告する。
func (m *Model) reportFlow() {
	for site, msgs := range m.flow.bad {
		for msg := range msgs {
			// どの組み合わせでも起きる食い違いは、「同じインスタンスなら」を添えた行を重ねて出さない
			if i := strings.LastIndex(msg, `. when "`); i >= 0 && strings.HasSuffix(msg, " are the same instance") && msgs[msg[:i]] {
				continue
			}
			m.errf(site, "%s", msg)
		}
	}
	for w := range m.flow.whenVisited {
		if m.flow.whenReached[w] || isNeverBlock(w.Body) {
			continue
		}
		if m.changedWhileWaiting(w) {
			continue
		}
		m.notef(w, "this when is unreachable. the condition cannot hold after the earlier statements run")
	}
	for mv := range m.flow.moveVisited {
		if m.goMove[mv] != nil || m.changedWhileWaiting(mv) {
			continue
		}
		if len(mv.Target) > 0 && mv.Target[len(mv.Target)-1] == syntax.ExistState {
			continue
		}
		for _, from := range mv.From {
			if !m.flow.moveFrom[mv][from] {
				m.notef(mv, "the source value %q cannot occur at this point", from)
			}
		}
	}
	for p, where := range m.flow.cycles {
		// process が state を読まなければ、並べる値が無い
		if where != "" {
			where = ": " + where
		}
		m.notef(p, "repeating call self has a path back to the same state%s. the condition for it to end cannot be determined from the furumospec", where)
	}
	m.reportNeverChanged(m.reportEdges())
	m.reportNavigation()
	for at := range m.flow.sameSkipped {
		m.notef(at, "there are too many givens of the same entity, so the check for the same-instance case was skipped. only the case where all are different instances was checked")
	}
	for at := range m.flow.skipped {
		m.notef(at, "there are too many state combinations, so flow analysis for this trigger was skipped")
	}
}

// 入る遷移の無い値と、出る遷移の無い値を報告する。
// 初期値とexternalの値は、遷移が無くてもその値になるので、入る遷移を求めない。
// manyの子は、最初は1件も無いので、最初の値にも入る遷移を求める。
// externalの値へは、どの値からも遷移するので、ほかの値にexternalがあれば、出られるものとする。
// 入れ子のstateの値は、自分のmoveで出るか、親の値が、中がその値のときに出れば、出られるものとする（2026-12-28）。
// 前は、親の値から出られれば、中の値は全部出られるものとしていた。カートの画面の 読み込み済み を、中の state（カートの内容）に分けると、
// 空 のときには親が出ないのに、警告が出なくなった（分ける前は 空 に出ていた）。中の値が分からない組み合わせ（unknownVia）は、前のまま。
//
// leave to は、画面を離れたときの遷移。leave to の先の値へは、入る遷移があるものとする。
// exit reset のentityのstateは、go exit のあるsystemなら、閉じると初期値に戻るので、初期値でない値からは出られるものとする。
//
// leave to のほかに出る遷移の無い値は、画面を表示しているあいだは出られないので、そのことを書いて警告する。
// 外側の値だけが leave to を持つ中の値も、戻ったときは外側の leave to が当たるので、同じ文で警告する。
// transient を書いた値に出る遷移が無ければ、宣言と両立しないので、エラーにする。
func (m *Model) reportEdges() map[*syntax.State]bool {
	// 出る遷移の無い値を知らせた state
	stuck := map[*syntax.State]bool{}
	infos := m.stateInfos()
	// go exit のあるsystemの、exit reset のentity
	resets := map[*syntax.State]bool{}
	for _, name := range sortedKeys(m.Systems) {
		if sys := m.Systems[name]; m.hasExit(sys) {
			for st := range m.trans.resets[sys] {
				resets[st] = true
			}
		}
	}
	// 値の中のstateで、それを持つ親の値に、leave to のほかに出る遷移が無い（親の値に「画面を表示しているあいだ止まる」と警告する）か
	parentStays := func(st *syntax.State) bool {
		sl, ok := m.nest[st]
		if !ok || sl.State == nil {
			return false
		}
		i := valueIndex(sl.State, sl.Value)
		if i == absent || m.leaves(sl.State, sl.Value) || i > 0 && infos[sl.State].many == "" && resets[sl.State] {
			return false
		}
		// 親の値の警告が「画面を表示しているあいだ止まる」と言うとき（leave to のほかに出られない）だけ。entity の state の終わりの値
		// （届いた注文の中の、返金済み）は、中の値ごとに意味が違うので、重ねて出す
		return !isTransient(sl.State.Values[i]) && (leaveToOf(sl.State.Values[i]) != nil || m.leaveOuter(sl.State))
	}
	for _, st := range m.states {
		if st.Name == syntax.ExistState {
			continue
		}
		many := infos[st].many != ""
		leaveTargets := map[string]bool{}
		for _, v := range st.Values {
			if lt := leaveToOf(v); lt != nil && lt.State == "" {
				leaveTargets[lt.To] = true
			}
		}
		// 値の中の値の leave to が、このstateの値を指す（leave to 状態: 値）
		for lt, dst := range m.trans.outer {
			if dst == st {
				leaveTargets[lt.To] = true
			}
		}
		for i, v := range st.Values {
			switch {
			case isExternal(v) || m.flow.entered[st][v.Name] || leaveTargets[v.Name]:
			case many && i == 0:
				m.notef(v, "many %q has no incoming transition into %q, and no external either. this value cannot have children", st.Name, v.Name)
			case i > 0:
				m.notef(v, "%q has no incoming transition into %q, and no external either", st.Name, v.Name)
			}
			switch {
			case m.leaves(st, v.Name):
			case i > 0 && !many && resets[st]:
				// アプリを閉じると、exit reset のentityのstateは初期値に戻る。閉じることを、出る遷移に数える
			case isTransient(v):
				// 止まっていてはいけないと宣言したのに、出る遷移が無い。leave to は、画面を離れたときだけの遷移なので、数えない
				stuck[st] = true
				m.errf(transientOf(v), "%q is declared transient, but %q has no outgoing transition from %q", v.Name, st.Name, v.Name)
			case parentStays(st):
				// 中のstateを持つ親の値に、出る遷移が無い。親の値の警告が、画面を表示しているあいだ止まることを言っているので、中の値には重ねて出さない
			case leaveToOf(v) != nil || m.leaveOuter(st):
				stuck[st] = true
				m.notef(v, "%q has no outgoing transition from %q other than leave to. while the screen is shown, %q stays %q", st.Name, v.Name, st.Name, v.Name)
			default:
				stuck[st] = true
				m.notef(v, "%q has no outgoing transition from %q", st.Name, v.Name)
			}
		}
	}
	return stuck
}

func (m *Model) leaves(st *syntax.State, value string) bool {
	if m.flow.left[st][value] {
		return true
	}
	for _, v := range st.Values {
		if v.Name != value && isExternal(v) {
			return true
		}
	}
	if m.flow.leftVia[st][value] {
		return true
	}
	sl, ok := m.nest[st]
	if !ok || !m.flow.unknownVia[st] || !m.leaves(sl.State, sl.Value) {
		return false
	}
	// 親の値が出たときの中の値が、フロー解析では分からない（トリガーが中のstateを読まない）。状態遷移グラフは、
	// トリガーをまたいだ組み合わせを持つので、グラフのエッジで決める（2026-12-28）。グラフを打ち切ったスライスにあれば、
	// 親が出られれば出られるものとする（前の近似）
	if left, done := m.nestedLeft(st); done {
		return left[value]
	}
	return true
}

// 値の中のstateで、外側のどれかの値が leave to を持つか。
func (m *Model) leaveOuter(st *syntax.State) bool {
	for x := st; ; {
		sl, ok := m.nest[x]
		if !ok || sl.State == nil {
			return false
		}
		if i := valueIndex(sl.State, sl.Value); i != absent && leaveToOf(sl.State.Values[i]) != nil {
			return true
		}
		x = sl.State
	}
}

func isExternal(v *syntax.Value) bool {
	for _, it := range v.Items {
		if _, ok := it.(*syntax.External); ok {
			return true
		}
	}
	return false
}

func isNeverBlock(items []syntax.Item) bool {
	for _, it := range statements(items) {
		if _, ok := it.(*syntax.Never); ok {
			return true
		}
	}
	return false
}

// 文の並びの中で、moveが移すstateの全部を、fnに渡す。manyのstateは渡さない。
func (f *flow) moved(items []syntax.Item, fc fctx, fn func(key string, v *fvar)) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Move:
			if set, ok := f.m.setMoves[it]; ok {
				for _, inst := range f.recordsOf(set.entity, fc) {
					if key, v := f.key([]string{itName, it.Target[1]}, itContext(fc, set.entity, inst)); v != nil {
						fn(key, v)
					}
				}
				continue
			}
			if key, v := f.key(it.Target, fc); v != nil && !v.many {
				fn(key, v)
			}
		case *syntax.When:
			f.moved(it.Body, fc, fn)
		case *syntax.Create:
			if c := f.m.createEach[it]; c != nil {
				for _, inst := range f.recordsOf(c.dst.entity, fc) {
					for _, k := range f.createdKeys(c, inst, fc) {
						fn(k.key, k.v)
					}
				}
			}
		case *syntax.Delete:
			e := f.m.setDeletes[it].entity
			if r := f.m.deleteAlls[it]; r != nil {
				e = r.target
			}
			if e != nil {
				for _, inst := range f.recordsOf(e, fc) {
					if key, v := f.key([]string{itName, syntax.ExistState}, itContext(fc, e, inst)); v != nil {
						fn(key, v)
					}
				}
			}
		case *syntax.Forget:
			for _, k := range f.recordKeys(it.Target, fc) {
				if k.v.ref == nil && !k.v.many {
					fn(k.key, k.v)
				}
			}
		}
	}
}

// go push で画面を離れたあとの、stateの値の番号を返す。値に leave to があれば、その先の値。
// 外側のstateを指す leave to は、ここでは読まない（transDecls.leaveDest）。
func leftValue(st *syntax.State, idx int) int {
	if idx < 0 || idx >= len(st.Values) {
		return idx
	}
	if lt := leaveToOf(st.Values[idx]); lt != nil && lt.State == "" {
		if to := valueIndex(st, lt.To); to != absent {
			return to
		}
	}
	return idx
}

// 値の leave to を返す。無ければnil。
func leaveToOf(v *syntax.Value) *syntax.LeaveTo {
	for _, it := range v.Items {
		if lt, ok := it.(*syntax.LeaveTo); ok {
			return lt
		}
	}
	return nil
}

// ほかのsystemの呼び出しを待ったあとの箇所が読むstateを、記録する。
func (f *flow) noteAfterWait(site syntax.Item, path []string, fc fctx) {
	if f.quiet > 0 {
		return
	}
	_, v := f.key(path, fc)
	if v == nil {
		return
	}
	if f.facts.afterWait[site] == nil {
		f.facts.afterWait[site] = map[*syntax.State]bool{}
		f.facts.waitedBy[site] = map[string]bool{}
	}
	f.facts.afterWait[site][v.st] = true
	f.facts.waitedBy[site][f.label] = true
}

// 呼び出しを待ったあとの箇所で、待っている間にほかのトリガーが、そこで読むstateを変えうるか。
// そうなら、1つのトリガーの中だけで見て「到達しない」「なりえない」とは言えない（状態遷移グラフが調べる）。
func (m *Model) changedWhileWaiting(site syntax.Item) bool {
	sts := m.flow.afterWait[site]
	if len(sts) == 0 {
		return false
	}
	for _, u := range m.units {
		for st := range sts {
			if !u.writes[st] {
				continue
			}
			// 待っているトリガー自身しか変えないなら、待っている間には変わらない。
			if len(m.flow.waitedBy[site]) != 1 || !m.flow.waitedBy[site][u.label] {
				return true
			}
		}
	}
	return false
}

// トリガーの始まりの、moveの遷移元の食い違いを報告する。
//
// フロー解析は、トリガーの始まりで、whileとwhenで絞っていないstateを、どの値でもよいものとして読む。stateどうしの関係
// （表示が「まだ」のときは、お気に入りは「入れ中」にならない）を知らないので、実際には起きない組み合わせも報告する。
// そのトリガーを入れた状態のグラフを打ち切らずに作れていれば、グラフが、実際に着いたノードからそのトリガーを読んで
// 同じ食い違いを見つけたものだけを報告する。グラフは実際より広く読む近似を入れてあるので、グラフが着かない組み合わせは、
// 実際にも起きない。見つけたときの、トリガーと値を添える。
// グラフで検査できないもの（打ち切ったグラフ、どのスライスにも入らないトリガー、スライスの外のstateを読むトリガー、
// 規則で外したentryが読むstateを変えるスライス）は、フロー解析の結果をそのまま報告し、直し方を添える。
func (m *Model) reportStartBads() {
	byLabel := map[string]*unit{}
	for _, u := range m.units {
		byLabel[u.label] = u
	}
	found := map[syntax.Item]map[string]string{}
	// 待ったあとの続きで、グラフが例を見つけた食い違い。グラフが、変えたトリガーを添えて報告する
	resumed := map[syntax.Item][]string{}
	for _, r := range m.results() {
		for site, msgs := range r.bads {
			for msg := range msgs {
				resumed[site] = append(resumed[site], msg)
			}
		}
		for site, msgs := range r.startBad {
			if found[site] == nil {
				found[site] = map[string]string{}
			}
			for msg, ex := range msgs {
				if _, ok := found[site][msg]; !ok {
					found[site][msg] = ex
				}
			}
		}
	}
	for site, msgs := range m.flow.startBad {
		for msg, labels := range msgs {
			verified := true
			for l := range labels {
				verified = verified && m.verifiable(byLabel[l])
			}
			if !verified {
				byGraph := false
				for _, gmsg := range resumed[site] {
					byGraph = byGraph || strings.HasPrefix(msg, gmsg)
				}
				if byGraph {
					continue
				}
				names := sortedKeys(labels)
				// 関連端の move には、除く書き方がもう添えてある（refMoveHint）
				if strings.Contains(msg, "if it cannot happen") {
					m.errf(site, "%s. this is read from the start of %s, where nothing in its while or when rules it out", msg, strings.Join(names, ", "))
					continue
				}
				m.errf(site, "%s. this is read from the start of %s, where nothing in its while or when rules it out. if it cannot happen, write \"when ... { never \"...\" }\" before this move", msg, strings.Join(names, ", "))
				continue
			}
			for gmsg, ex := range found[site] {
				if !strings.HasPrefix(msg, gmsg) {
					continue
				}
				label, state, _ := strings.Cut(ex, "\x00")
				if state == "" {
					state = "all states are at their initial value"
				}
				m.errf(site, "%s. it happens when %s starts in this state: %s", msg, label, state)
				break
			}
		}
	}
}

// トリガーの始まりを、状態のグラフで検査できるか。トリガーが入っていて、打ち切らずに作ったグラフがあり、
// トリガーが読むstateが全部そのスライスに入っていて、規則で外したentryが、そのstateを変えないこと。
func (m *Model) verifiable(u *unit) bool {
	if u == nil || u.partial {
		return false
	}
	results := m.results()
	for i, sl := range m.slices() {
		r := results[i]
		in := r.readers[u]
		for _, x := range sl.units {
			in = in || x == u
		}
		if !in {
			continue
		}
		// レコードの数の上限で探索しなかったエッジがあるグラフは、検査に使う。探索していないことは not searched の行が言う。
		// 外すと、create のある furumospec は、ほとんどのスライスで上限に当たり、始まりの値のままの食い違いを全部報告する
		if r.partial || r.callBounded {
			continue
		}
		ok := true
		for st := range u.reads {
			// 照会（checkReaders）は、どのトリガーも変えない state を、スライスの外でも読む（いつも初期値）
			ok = ok && (sl.states[st] || r.readers[u] && !m.writtenAnywhere(st))
		}
		for _, d := range sl.dropped {
			for st := range d.writes {
				ok = ok && !u.reads[st]
			}
		}
		if ok {
			return true
		}
	}
	return false
}
