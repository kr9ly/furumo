package model

import (
	"container/heap"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kr9ly/furumo/internal/syntax"
)

// シナリオのユースケースのトリガーに至るまでの、アクターの操作の並びを導く。
//
// シナリオは、ユースケースのトリガーを1つ指定しているだけで、そこに至る操作は書いていない。
// テスト仕様書とシーケンス図には、アクターが何をするかを、アプリの起動から順に並べる必要がある。
// 並びは、furumospecの画面の遷移（go）と、画面のstateの変化（move）から探す。いちばん短いものを選ぶ。
//
// 探す範囲。画面の重なりと、画面のstateと、画面を持つsystemのentityのstate（アプリの中のデータ）。
// entityのstateは、始める前は初期値（アプリを入れたばかり）。初期値でない値は、手順で作る。
// ほかのsystemのentityのstateは、たどらない。E2Eテストでは、テストケースのサーバーのデータで、呼び出しの結果を絞る（e2e.go）。

// 手順の1行。Noteがtrueの行は、アクターの操作ではなく、その時点で成り立っている条件。
type stepLine struct {
	Text   string
	Note   bool
	Actor  string     // 操作するアクター。条件の行では""
	Shows  []string   // この操作のあと、次の操作までに見えるもの。起きた順
	On     *syntax.On // 操作のトリガー
	Label  string     // アクターの名前を除いた、操作の文
	About  string     // 条件の行で、何についての条件か。呼び出しの結果なら、callAbout
	Result string     // 呼び出しの結果の行で、resultかfailの名前
	// 呼び出しの結果の行で、呼び出した相手のsystemと、呼び出しの文と、failか。シーケンス図で、注記ではなく、呼び出しの矢印と
	// 応答の矢印に描く（2026-12-28）
	CallTo, Callee string
	Fail           bool
	// E2Eテストで、テスト対象のentryが返す結果の行。サーバーのデータから決まるので、事前条件には書かない。
	// 戻った画面の読み込み直しの結果を、手順の前の行と合わせる（pickTail）ためだけに持つ
	Silent bool
	// Showsの文ごとに、それを表示するstate（stateの値の show でなければnil）。同じstateの表示が変わって戻ったかを見る（addShown）
	showSt []*syntax.State
	// 呼び出しの結果の条件の行で、呼び出しをした操作の行の番号と、結果を受け取った時点の行の番号（1から）。0なら分からない。
	// 同じ呼び出しが2つ以上同時に進んでいるとき、どの呼び出しの結果かを、始めた手順の番号で書くのに使う
	Issued, Recv int
	// この操作のあと、次の操作までに、画面が自分で始めた処理（do）。始めた順。名前は describe か、無ければ do の名前。
	// 表示した時点で始まる2つの do は、どちらが先に終わるかで、テストケースが分かれる。その順を事前条件に書くのに使う
	Dos []string
	// 操作の行で、操作をする前の画面のスタックと、操作を受けた画面（stepscreen.go）。入力欄のあるfurumospecでだけ持つ
	// （wantsScreens）。持たないときは nil。行は探索のたびに写すので、要らないときに行を大きくしない
	at *lineScreen
}

// 操作の行の、操作をする前の画面のスタックと、操作を受けた画面の名前（systemの直下の操作なら""）。
// スタックは書き換えずに写して足すので、共有したまま持つ
type lineScreen struct {
	stack []stepFrame
	scr   string
	// この操作の中で呼んだ呼び出し先（ほかのsystemの entry か operation と、自分の判断）。system と名前。呼んだ順。
	// 値の層が、導いた手順の行で、入力欄の値を読む呼び出しを探すのに使う（stepInputs）
	calls [][2]string
}

// 重なりの中の画面1つと、そのstateの値。
// 入れ子のscreenは、親のstateの値が、そのscreenを持つ値のあいだだけ、表示されている。onは、表示されている入れ子のscreen。
// valsのキーは、screenの名前とstateの名前。valKeyで作る。
type stepFrame struct {
	scr  string
	vals map[string]string
	on   map[string]bool
	// go push で離れたときの値（leave to で写す前）と、離れた操作の名前。別の画面から戻る経路の手順を探すのに使う
	left   map[string]string
	leftBy string
	// valsとonを、この状態だけが持っているか。falseなら、写した元と共有しているので、書く前にmutで写す
	own bool
	// 画面の1回を区別する番号。画面を開く（積む、置き換える、起動して表示する）たびに新しい番号になる。隠れて戻っても変わらない。
	// 状態のキーには入れない。テスト仕様書の手順ごとの画面の1回（stepScreen）を求めるのに使う
	id int64
}

// 画面の1回の番号を配る。番号は区別にだけ使い、出力には出さない（並行に探しても、出力は変わらない）
var frameIDs atomic.Int64

// valsとonに書く前に呼ぶ。写した元と共有していれば、写してから書く。
// 状態を写すたびに全部の画面の表を写すと、手順の探索のCPU時間の4分の1を、写すことに使っていた（2026-12-24）。
func (f *stepFrame) mut() {
	if f.own {
		return
	}
	vals := make(map[string]string, len(f.vals))
	for k, v := range f.vals {
		vals[k] = v
	}
	on := make(map[string]bool, len(f.on))
	for k := range f.on {
		on[k] = true
	}
	f.vals, f.on, f.own = vals, on, true
}

func valKey(scr, state string) string { return scr + "\x00" + state }

// screenが、この重なりの中で表示されているかどうか。
func (f *stepFrame) shows(scr string) bool { return f.scr == scr || f.on[scr] }

// 応答を待っている呼び出し。whensは、受け取りうる結果。contは、結果を1つ受け取ったあとの続き。
type stepWait struct {
	call  *syntax.Call
	whens []*syntax.When
	cont  func(wn *syntax.When, st stepState)
	sp    *stepper // 応答待ちを作った stepper。続きは、この stepper の上で動く（resume）
	// 呼び出しをしたトリガーの名前。続きの中で go push で離れたら、離れた操作はこのトリガー（leftBy）
	by string
	// 呼び出しをしたトリガーのある画面。その画面が隠れると、呼び出しはキャンセルされる。systemの直下なら""
	screen string
	// cancel の文でキャンセルされたときの続き（when cancel を読む）。when cancel が無ければnil
	stop func(st stepState)
	// 呼び出しをした操作の、手順の行の番号（1から）。そのときまでのアクターの操作の数
	row int
	// 呼び出しの前に、同じトリガーの fresh で付け替えたレコードの state。E2Eテストの再生で、この呼び出しの前に初期値にする
	fresh []*syntax.State
	// 呼び出しを始めた操作の行の位置（lineList の n）。応答のあとの続きで呼んだ呼び出しは、この行に記録する（markCall）
	at int
}

// 探索の途中の状態。stackは、表示した画面の重なり。最後が、いまアクティブな画面。
type stepState struct {
	stack []stepFrame
	wait  *stepWait
	lines *lineList
	acts  int // アクターの操作の数（systemが起こす on も数える）
	// 応答のあとの続きを読んでいるあいだ、その呼び出しを始めた操作の行の位置（stepWait の at）。0なら、いちばん最後の操作の行。
	// 続きで呼んだ呼び出しを、続きを読んでいる時点の最後の操作の行ではなく、始めた操作の行に記録する（markCall）。キーには入れない
	markAt int
	// いまのトリガーの fresh で付け替えたレコードの state。トリガーの始めに空にする（fire）。キーには入れない
	freshed []*syntax.State
	fails   int // 通ってきたfailの数
	races   int // 応答を待つ間にした、アクターの操作の数
	// systemが起こす on（時計、外部からの通知）の数。探索で、アクターの操作の数より先に比べる。
	// アクターの操作で作れる状態は、アクターの操作で作る（強制終了と同じ。テスト環境で発生させることは少ないほうがよい）
	sys int
	// カバーしたつながり（呼び出しの文、成功の結果、画面への遷移）の鍵。E2Eテストで実行するシナリオの候補を選ぶのに使う
	passed []string
	// 受け取った呼び出しの結果。E2Eテストで、手順を導き直さずに済むかを確認するのに使う（e2e.goのreuse）
	choices []stepChoice
	// go exit でアプリを閉じた。画面が無く、systemの直下の操作（起動する）で、また起動できる
	exited bool
	// 画面が無いときに、画面を作らないsystemの直下の操作（通知から同期する）で始まり、まだ画面が無い。
	// systemの直下の操作を、続けて起こせる。go back で画面が無くなった状態とは分ける（閉じる操作ではないので、起動へつながない）。
	// 画面のある状態を待ち行列に入れるときに消す（push）
	headless bool
	// E2Eテストで、手順の中で呼んだentryが書いた、サーバーのデータの値（e2e.goのat）。書き換えないで、写して足す
	srv map[*syntax.State]int
	// 探索が見つからずに終わった状態でだけ使う。上限で打ち切ったなら、その上限（探し尽くしていない）。0なら探し尽くした。
	// computeStepsIn が stepResult に写す
	capped int
	// 見つけた状態でだけ使う。書いた操作だけの、隠れた値を区別しない1回目の探索ではなく、探し直しで見つけた（search）
	retried bool
	// 見つけた状態でだけ使う。別の画面から戻る経路で、離れる前の状態を探した1つ目の探索が見つけた状態の、操作、
	// 応答を待たずにした操作、失敗の数（searchBack）。E2Eテストで、手順の操作に沿って探した結果を使うかを決めるのに比べる（reuseGuided）
	leaveAt [3]int
	// 画面を持つsystemのentityのstateの値。キーはentKey。初期値のものは持たない。
	// 同じ種類のentityは、givenが違っても1件とみなす（アプリの中のデータは、端末に1つ）
	ents map[string]string
	// トリガーの中で読んだ cancel の文。トリガーが終わったあとに、前から待っていた呼び出しに当てる（fire）。キーに入らない
	cancels []*syntax.Cancel
	// 自分のsystemの中の判断で選んだ結果（callは判断の呼び出し、whenは選んだ結果、rowは手順の行の番号）。値の層が読む。キーに入らない
	decided []stepChoice
	// 読んでいる途中の tx（外から順）。中で fail が起きたとき、中の呼び出しを待つのをやめたときに、中の遷移を戻す（txUndo）
	txs []stepTx
}

// 読んでいる途中の tx 1つ。中で変える state の、始まる時点の値（状態のグラフの txSave と同じく、tx の本体に書いた move の対象）。
type stepTx struct {
	item  *syntax.Tx
	saved []txSaved
}

// tx が始まる時点の値1つ。ent が nil なら、画面の値（frame は画面の重なりの位置、scr はそのときの画面）。
type txSaved struct {
	ent   *syntax.Entity
	sd    *syntax.State
	frame int
	scr   string
	key   string
	value string
}

// entityのstateを、手順の探索で区別するキー。
func entKey(e *syntax.Entity, state string) string { return e.Name + "." + state }

// 手順の中で、応答を待っていた呼び出しが受け取った結果1つ。atは、そのときの行の数。notesは、そのときに足した結果の行の数
type stepChoice struct {
	call    *syntax.Call
	when    *syntax.When
	results int
	at      int
	notes   int
	passed  int // そのときのpassedの数
	row     int // 手順の行の番号（1から）。そのときまでのアクターの操作の数。E2Eテストで行を書き直しても変わらない
	// 呼び出しをした操作の、手順の行の番号（1から）。応答を待つあいだに操作した手順では、rowより小さい
	issued int
	// 待つのをやめた呼び出し（when が nil）で、呼び出し先が処理を終えうる結果（cancel 以外の受け取りうる結果）。
	// 呼び出し先は、呼び出し元が待つのをやめても、処理を最後まで行う。どの結果で終えたかは、E2Eテストの当てはめ直しが決める
	others []*syntax.When
	// 呼び出しの前に、同じトリガーの fresh で付け替えたレコードの state（stepWait.fresh）
	fresh []*syntax.State
}

// カバーしたつながりを記録する。ほかの経路と並びを共有しないように、写してから足す。
func (s *stepState) pass(keys ...string) {
	s.passed = append(s.passed[:len(s.passed):len(s.passed)], keys...)
}

func (s stepState) top() *stepFrame {
	if len(s.stack) == 0 {
		return nil
	}
	return &s.stack[len(s.stack)-1]
}

// 状態を写す。画面の重なりと、stateの値は、写した先で書き換えてよい。
func (s stepState) clone() stepState {
	out := s
	out.stack = make([]stepFrame, len(s.stack))
	for i, f := range s.stack {
		// 表は共有する。写した元も、写した先も、書く前にmutで写す。
		if f.own {
			s.stack[i].own = false
		}
		f.own = false
		out.stack[i] = f
	}
	// 行の並びは共有する。足した行は書き換えないので、写さない。
	// entityのstateの表も共有する。書き換える所（setEnt、closeApp）は、どれも新しい表を作って入れ替える
	return out
}

func (s stepState) key() string {
	return s.keyWith(false, nil, nil)
}

// 行の並び。最後の行から、前の行を指す連結リストで持つ。nilは、行が無い並び。
// 状態を写すたびに、ほかの経路と共有したまま、行を1つ足せる。並びの容器で持っていたころは、操作を1つ足すたびに、
// 前の行を全部写していた。それが、手順の探索の割り当ての1割を占めていた（2026-12-25）。
// 足した行は書き換えない。書き換えるときは、showのように、その行から後ろを写し直す。
type lineList struct {
	l    stepLine
	prev *lineList
	n    int // この行までの行の数
}

func (p *lineList) len() int {
	if p == nil {
		return 0
	}
	return p.n
}

// linesを後ろに足した並びを返す。pは変えない。
func (p *lineList) add(lines ...stepLine) *lineList {
	for _, l := range lines {
		p = &lineList{l: l, prev: p, n: p.len() + 1}
	}
	return p
}

// 前から順の並びにする。行が無ければnil。
func (p *lineList) slice() []stepLine {
	if p == nil {
		return nil
	}
	out := make([]stepLine, p.n)
	for q := p; q != nil; q = q.prev {
		out[q.n-1] = q.l
	}
	return out
}

// 状態を区別するキー。leftがtrueなら、画面を離れたときの値と、離れた操作も区別する。
// ignoreにある画面のstate（valKey）は、区別しない（stepkey.go）。
//
// hiddenがnilでなければ、隠れた入れ子の画面（表示していない画面）のstateは、hiddenにあるものだけを区別する。
// nilなら、隠れた画面のstateも全部区別する。手順の探索は、ふつうは隠れた値を区別せず、見つからなければ区別して探し直す（search）
func (s stepState) keyWith(left bool, ignore, hidden map[string]bool) string {
	var b strings.Builder
	for _, f := range s.stack {
		b.WriteString(f.scr)
		b.WriteString("{")
		names := make([]string, 0, len(f.vals))
		for k := range f.vals {
			if ignore[k] {
				continue
			}
			if hidden != nil && !hidden[k] {
				if scr, _, _ := strings.Cut(k, "\x00"); scr != f.scr && !f.on[scr] {
					continue
				}
			}
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			b.WriteString(k + "=" + f.vals[k] + ",")
		}
		for _, k := range sortedKeys(f.on) {
			b.WriteString("+" + k)
		}
		// 離れたときの値と、離れた操作。leave to で同じ値に写っても、離れたときの値が違えば、別の状態として探す。
		// 1つにすると、先に見つけた経路（応答を待ってから離れたもの）だけが残り、待っているあいだに離れた経路を探さない。
		if left && f.left != nil {
			b.WriteString("<")
			for _, k := range sortedKeys(f.left) {
				b.WriteString(k + "=" + f.left[k] + ",")
			}
			b.WriteString(f.leftBy)
		}
		b.WriteString("}")
	}
	for _, k := range sortedKeys(s.ents) {
		b.WriteString("|" + k + "=" + s.ents[k])
	}
	if s.exited {
		b.WriteString("|exited")
	}
	if s.headless {
		b.WriteString("|headless")
	}
	if len(s.srv) > 0 {
		keys := make([]string, 0, len(s.srv))
		for st, i := range s.srv {
			if st.Kind == alwaysExistsKind && i == 1 {
				continue
			}
			keys = append(keys, fmt.Sprintf("%s@%p=%d", st.Name, st, i))
		}
		sort.Strings(keys)
		b.WriteString("|srv:" + strings.Join(keys, ","))
	}
	if s.wait != nil {
		_, line := s.wait.call.Pos()
		fmt.Fprintf(&b, "wait@%d", line)
	}
	// 読んでいる途中の tx。待つのをやめたときに戻す値が違えば、別の状態
	for _, t := range s.txs {
		_, line := t.item.Pos()
		fmt.Fprintf(&b, "|tx@%d", line)
		for _, v := range t.saved {
			fmt.Fprintf(&b, ",%d:%s=%s", v.frame, v.key, v.value)
		}
	}
	return b.String()
}

// 見えるものを、最後の操作の行に記録する。ほかの経路と行を共有しているので、最後の操作の行から後ろを写し直して書く。
func (s *stepState) show(texts ...string) {
	items := make([]shownText, len(texts))
	for i, t := range texts {
		items[i] = shownText{t, nil}
	}
	s.showOf(items...)
}

// showと同じ。文ごとに、それを表示するstateを持つ。同じ文でも、同じstateの表示が別の文を経て戻ったときは書く（addShown）。
func (s *stepState) showOf(items ...shownText) {
	var after []*lineList // 最後の操作の行より後ろの行。後ろから順
	at := s.lines
	for at != nil && at.l.Note {
		after = append(after, at)
		at = at.prev
	}
	if at == nil {
		return
	}
	shows, sts := at.l.Shows, at.l.showSt
	copied := false
	// 同じ行の中で、すでに出た文は書かない。ユースケースのトリガーの行（testCaseのaddShown）と同じ規則。
	// 前は、直前と同じ文だけを省いていたので、画面にstateが2つある商品の詳しい説明では、2つのstateの初期値の文が、
	// 読み込みを始めたあとにもう1度並んだ。ユースケースのトリガーの行では1回なので、同じ画面を開く行が、テストによって違って見えた。
	// ただし、同じstateの表示が、別の文を経て戻ったときは、もう1度書く（主、送信中、主）。
	for _, it := range items {
		if it.text == "" {
			continue
		}
		// stateの、この行でいちばん最後に書いた文
		prev, seen := "", false
		for i := len(sts) - 1; i >= 0 && it.st != nil; i-- {
			if sts[i] == it.st {
				prev, seen = shows[i], true
				break
			}
		}
		if !addsShown(contains(shows, it.text), prev, seen, it.text) {
			continue
		}
		if !copied {
			// 足す文の数だけ、先に場所を取って写す（足すたびに並びを広げない）
			n := len(shows) + len(items)
			shows, sts, copied = append(make([]string, 0, n), shows...), append(make([]*syntax.State, 0, n), sts...), true
		}
		for len(sts) < len(shows) {
			sts = append(sts, nil)
		}
		shows, sts = append(shows, it.text), append(sts, it.st)
	}
	if !copied {
		return // 足す文が無い。行を写さない
	}
	l := at.l
	l.Shows, l.showSt = shows, sts
	p := &lineList{l: l, prev: at.prev, n: at.n}
	for i := len(after) - 1; i >= 0; i-- {
		p = &lineList{l: after[i].l, prev: p, n: after[i].n}
	}
	s.lines = p
}

// いまの処理を始めた操作の行の位置（lineList の n）。応答のあとの続きなら、呼び出しを始めた操作の行。
// そうでなければ、いちばん最後の操作の行。行が無ければ0。
func (s *stepState) opAt() int {
	if s.markAt > 0 {
		return s.markAt
	}
	at := s.lines
	for at != nil && at.l.Note {
		at = at.prev
	}
	return at.len()
}

// 呼び出し先を、いまの処理を始めた操作の行（opAt）に記録する（入力欄のあるfurumospecだけ。行が画面のスタックを持つときだけ）。
// markDo と同じく、その行から後ろを写し直して書く。
// 応答のあとの続きで呼んだ呼び出しは、続きを読んでいる時点の最後の操作の行ではなく、始めた操作の行に入る（2026-12-29）。
// 前は、応答を待つあいだに別の操作をすると、その操作の行に入り、値の層が、入れる行をその操作の前に足していた。
func (s *stepState) markCall(sys, name string) {
	target := s.opAt()
	var after []*lineList
	at := s.lines
	for at != nil && at.n > target {
		after = append(after, at)
		at = at.prev
	}
	if at == nil || at.l.at == nil {
		return
	}
	l := at.l
	ls := *l.at
	ls.calls = append(ls.calls[:len(ls.calls):len(ls.calls)], [2]string{sys, name})
	l.at = &ls
	p := &lineList{l: l, prev: at.prev, n: at.n}
	for i := len(after) - 1; i >= 0; i-- {
		p = &lineList{l: after[i].l, prev: p, n: after[i].n}
	}
	s.lines = p
}

// 画面が自分で始めた処理（do）を、最後の操作の行に記録する。showOf と同じく、最後の操作の行から後ろを写し直して書く。
func (s *stepState) markDo(label string) {
	var after []*lineList // 最後の操作の行より後ろの行。後ろから順
	at := s.lines
	for at != nil && at.l.Note {
		after = append(after, at)
		at = at.prev
	}
	if at == nil {
		return
	}
	l := at.l
	l.Dos = append(l.Dos[:len(l.Dos):len(l.Dos)], label)
	p := &lineList{l: l, prev: at.prev, n: at.n}
	for i := len(after) - 1; i >= 0; i-- {
		p = &lineList{l: after[i].l, prev: p, n: after[i].n}
	}
	s.lines = p
}

type stepper struct {
	// ほかの stepper が、この stepper の作った応答待ちの続きを読むとき（resume）と、起動からの記録を延ばすときに取る
	mu sync.Mutex
	// いま実行しているトリガーの名前。トリガーの本体を読み始めるとき（fire）と、応答待ちの続きを読むとき（resume）に立てる。
	// go push で離れたときの leftBy に入る
	acting string
	m      *Model
	sys    *System
	sink   func(stepState) // トリガーが終わった状態と、応答を待つ状態の、渡し先
	// 別の画面から戻る経路の手順を探している。画面を離れたときの値を区別し、systemの直下のアクターの操作を、
	// 画面を使っている途中にも起こす。ほかの手順では、どちらもしない。探す状態の数が増え、
	// 通知を開く操作のような近道が、ふつうの手順に混ざるため。
	returning bool
	// E2Eテストで、テスト対象のentryが返す結果を、テストケースのサーバーのデータから決める。nilなら、結果を選べるものとして扱う
	e2e *e2eCtx
	// 起動から探すふつうの探索の記録（steplog.go）。nilなら、記録を使わずに探す
	logs *stepLogs
	// 最後の探索が、見つからずに、上限で打ち切って終わったなら、その上限。そうでなければ0
	capped int
	// トリガーの一覧（trigsAt）と、トリガーの本体を読むスコープ（fire）を、画面の組ごとに覚える。stepperごと
	trigCache  map[string][]stepTrig
	scopeCache map[fireKey]scope
	// 状態のキーに、全部の画面のstateを入れる。検証モードで、外したキーの探索と比べるのに使う
	fullKey bool
	// 隠れた画面のstateも、状態のキーに入れる。キーから外した探索で見つからなかったときに、探し直す（search）
	keepHidden bool
	// アプリの強制終了を、手順に使う。書いた操作だけでは見つからなかったときに、探し直す（search）
	terminate bool
}

// 隠れた画面のstateのうち、状態のキーに入れるもの（stepkey.go）。検証モードで全部のstateで区別するときはnil
func (sp *stepper) hiddenKeys() map[string]bool {
	if sp.fullKey || sp.keepHidden {
		return nil
	}
	return map[string]bool{}
}

// 隠れた画面の値を全部キーに入れて探し直した回数（search）。テストと計測が読む
var hiddenRetries atomic.Int64

// 状態のキーに入れない画面のstate（stepkey.go）。手順をまとめて求める前に、systemごとに作ってある
func (sp *stepper) ignored() map[string]bool {
	if sp.fullKey {
		return nil
	}
	return sp.m.stepIgnore[sp.sys]
}

// fireのスコープを覚えるキー。スコープは、画面と、読む本体で決まる（givenは、画面と本体から足す）
type fireKey struct {
	screen *Screen
	body   *syntax.Item
}

// 画面を表示した時点の、stateの値。最初に書いた値が、初期値。
func (sp *stepper) open(name string) stepFrame {
	f := stepFrame{scr: name, vals: map[string]string{}, on: map[string]bool{}, own: true}
	if sp.m.wantsScreens() {
		f.id = frameIDs.Add(1)
	}
	sp.enter(&f, name)
	return f
}

// go backで戻る先の画面を、文にする。「注文の確認の画面へ戻る」。
// 戻る先は、重なりの中で、いまアクティブな画面の1つ下。重なりが分からなければ、「前の画面へ戻る」。
func (sp *stepper) backText(stack []stepFrame) string {
	if len(stack) < 2 {
		return backUnknown
	}
	name := stack[len(stack)-2].scr
	if scr := sp.sys.Screens[name]; scr != nil && scr.Def != nil {
		if text := describeIn(scr.Def.Items); text != "" {
			return text + "へ戻る"
		}
	}
	return "画面「" + name + "」へ戻る"
}

// 戻る先の画面が分からないときの、go backの文。経路（walker）も、この文を書く。
const backUnknown = "前の画面へ戻る"

// screenが表示された。stateを初期値にして、初期値が持つ入れ子のscreenも表示する。
func (sp *stepper) enter(f *stepFrame, name string) {
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	f.mut()
	for _, it := range scr.Def.Items {
		if st, ok := it.(*syntax.State); ok && len(st.Values) > 0 {
			f.vals[valKey(name, st.Name)] = st.Values[0].Name
			sp.nested(f, st, st.Values[0].Name, true)
		}
	}
}

// stateの値が持つ入れ子のscreenを、表示するか、表示をやめる。やめるときは、その中の入れ子のscreenも、やめる。
// 値の中のstate（一覧の中の「続き」など）も、その値になったときに初期値にし、値を離れたときに捨てる。
func (sp *stepper) nested(f *stepFrame, st *syntax.State, value string, show bool) {
	idx := valueIndex(st, value)
	if idx == absent {
		return
	}
	f.mut()
	fs := frameStore{sp, f}
	if show {
		enterValue(&sp.m.trans, fs, st, idx, fs.screens)
	} else {
		leaveValue(&sp.m.trans, fs, st, idx, fs.screens)
	}
}

// 入れ子の画面が隠れた。画面は履歴の並びに残り、stateの値は残る。値に leave to があれば、その先の値にする。
// 中の入れ子の画面も隠れる。
func (sp *stepper) hideScreen(f *stepFrame, name string) {
	f.mut()
	delete(f.on, name)
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	sp.hideStates(f, name, scr.Def.Items)
	sp.forgetInitial(f, name)
}

// 隠れた画面のstate（itemsにあるもの）に leave to を当てる。値の中のstateにも当てる。中の入れ子の画面も隠す。
func (sp *stepper) hideStates(f *stepFrame, name string, _ []syntax.Item) {
	scr := sp.sys.Screens[name]
	fs := frameStore{sp, f}
	for _, st := range sp.m.trans.byDepth[scr] {
		if cur, ok := fs.value(st); ok && cur != absent {
			for _, x := range sp.m.trans.inner[st.Values[cur]] {
				if x.st == nil {
					sp.hideScreen(f, x.scr)
				}
			}
		}
	}
	applyLeave(&sp.m.trans, fs, scr)
}

// 隠れた画面の値が、どれも初期値なら、値を持たない。表示し直すと初期値から始まるので、意味は同じ。
// 持つと、探索の状態が、一度表示したかどうかで分かれる。
func (sp *stepper) forgetInitial(f *stepFrame, name string) {
	init := stepFrame{vals: map[string]string{}, on: map[string]bool{}, own: true}
	sp.enter(&init, name)
	var keys []string
	for k, v := range f.vals {
		scr, _, _ := strings.Cut(k, "\x00")
		s := sp.sys.Screens[scr]
		if s == nil || !inChain(sp.sys.chain(s), sp.sys.Screens[name]) {
			continue
		}
		if iv, ok := init.vals[k]; !ok || iv != v {
			return
		}
		keys = append(keys, k)
	}
	for _, k := range keys {
		delete(f.vals, k)
	}
}

// 隠れた画面のstateが、leave to で別の値になった。その値の中のstateを初期値にする。中の入れ子の画面は、隠れたまま。
func (sp *stepper) innerInit(f *stepFrame, v *syntax.Value) {
	for _, x := range sp.m.trans.inner[v] {
		if x.st != nil {
			fs := frameStore{sp, f}
			fs.set(x.st, 0)
			enterValue(&sp.m.trans, fs, x.st, 0, nil)
		}
	}
}

// 入れ子の画面が表示された。隠れていた（値が残っている）なら、残した値から始まる。初めてなら、初期値から。
func (sp *stepper) reshow(f *stepFrame, name string) {
	f.mut()
	f.on[name] = true
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	kept := false
	for _, it := range scr.Def.Items {
		if sd, ok := it.(*syntax.State); ok && len(sd.Values) > 0 {
			_, has := f.vals[valKey(name, sd.Name)]
			kept = kept || has
		}
	}
	if !kept {
		sp.enter(f, name)
		return
	}
	for _, it := range scr.Def.Items {
		sd, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		idx := valueIndex(sd, f.vals[valKey(name, sd.Name)])
		if idx == absent {
			continue
		}
		for _, x := range sd.Values[idx].Items {
			if in, ok := x.(*syntax.Screen); ok {
				sp.reshow(f, in.Name)
			}
		}
	}
}

// 画面が隠れて、待っている呼び出しのトリガーの画面が表示されていなければ、呼び出しはキャンセルされる。
func (sp *stepper) dropHidden(st *stepState) {
	if st.wait == nil || st.wait.screen == "" {
		return
	}
	if top := st.top(); top != nil && !top.shows(st.wait.screen) {
		sp.abandon(st)
	}
}

// move … to 値 { 中 = 値 } で、入る値の中のstateに決めた値を入れる。フロー解析と同じく、値が変わらないmoveでも入れる。
// 中のstateの値が変わるので、前の値の入れ子を捨て、決めた値の入れ子を初期値にする。
func (sp *stepper) inits(f *stepFrame, sd *syntax.State, to int, inits []syntax.Init) {
	if len(inits) == 0 {
		return
	}
	f.mut()
	fs := frameStore{sp, f}
	changeValue(&sp.m.trans, fs, sd, to, to, inits, fs.screens)
}

// 手順の探索の、画面の値の置き場。画面のstateの値を、値の名前で持つ。値に入ると、中のstateの初期値を書く。
// 書く前に、呼ぶ側が f.mut() を呼んでおく。
type frameStore struct {
	sp *stepper
	f  *stepFrame
}

func (s frameStore) value(st *syntax.State) (int, bool) {
	owner := s.sp.screenOfState(st)
	if owner == "" {
		return 0, false
	}
	v, ok := s.f.vals[valKey(owner, st.Name)]
	if !ok {
		return 0, false
	}
	return valueIndex(st, v), true
}

func (s frameStore) set(st *syntax.State, v int) {
	if owner := s.sp.screenOfState(st); owner != "" {
		s.f.mut()
		s.f.vals[valKey(owner, st.Name)] = st.Values[v].Name
	}
}

func (s frameStore) drop(st *syntax.State) {
	if owner := s.sp.screenOfState(st); owner != "" {
		s.f.mut()
		delete(s.f.vals, valKey(owner, st.Name))
	}
}

func (frameStore) keepsInitial() bool { return true }

// 値の中の入れ子の画面が、隠れたか、表示された。
func (s frameStore) screens(scr string, shown bool) {
	if shown {
		s.sp.reshow(s.f, scr)
	} else {
		s.sp.hideScreen(s.f, scr)
	}
}

// stateの名前を、いまの文を書いたscreenから、外側のscreenへ順に探す。見つかったscreenの名前を返す。
func (sp *stepper) owner(f *stepFrame, sc scope, state string) (string, bool) {
	if f == nil {
		return "", false
	}
	for _, scr := range sc.sys.chain(sc.screen) {
		if scr.Def == nil {
			continue
		}
		if _, ok := f.vals[valKey(scr.Def.Name, state)]; ok {
			return scr.Def.Name, true
		}
	}
	return "", false
}

// 条件が、いまの画面のstateの値で、成り立つかどうかを返す。2つ目の戻り値は、判定できたかどうか。
// 画面のstateでないものについての条件は、判定できない。
func (sp *stepper) cond(e syntax.Expr, st stepState, sc scope) (holds, known bool) {
	switch e := e.(type) {
	case nil:
		return true, true
	case *syntax.Atom:
		if e.Quant == "" && len(e.Path) == 2 {
			if ent, sd := sp.entState(sc, e.Path); sd != nil {
				return contains(e.Values, st.ent(ent, sd)) != e.Not, true
			}
		}
		top := st.top()
		if top == nil || len(e.Path) != 1 || e.Quant != "" {
			return false, false
		}
		scr, ok := sp.owner(top, sc, e.Path[0])
		if !ok {
			return false, false
		}
		return contains(e.Values, top.vals[valKey(scr, e.Path[0])]) != e.Not, true
	case *syntax.Binary:
		l, lk := sp.cond(e.Left, st, sc)
		r, rk := sp.cond(e.Right, st, sc)
		switch e.Kind {
		case "and":
			if lk && !l || rk && !r {
				return false, true
			}
			return l && r, lk && rk
		case "or":
			if lk && l || rk && r {
				return true, true
			}
			return false, lk && rk
		}
	}
	return false, false
}

// 文の並びを、いまの状態から実行する。分岐があれば、分岐先ごとに続きを呼ぶ。
// kは、最後まで進んだときの続き。retは、resultかfailの文に到達したときの続き。
// トリガーが終わった状態と、応答を待つ状態で止まった状態は、sp.sinkへ渡す。sinkは、続きを呼ぶ時点のものを使う。
// 応答を待ったあとの続きは、別の探索の中で呼ばれるので、続きの中にsinkを持たせない。
func (sp *stepper) run(stmts []syntax.Item, i int, st stepState, sc scope, depth int, k func(stepState), ret func(string, stepState)) {
	if depth > 20 {
		return
	}
	for ; i < len(stmts); i++ {
		switch it := stmts[i].(type) {
		case *syntax.Never:
			return
		case *syntax.When:
			if it.Outcome != "" {
				continue
			}
			// 続けて並んだwhenは、同じ分岐。成り立つものを、全部たどる。判定できないものも、たどる。
			j := i
			for j < len(stmts) {
				if w, ok := stmts[j].(*syntax.When); !ok || w.Outcome != "" {
					break
				}
				j++
			}
			for _, x := range stmts[i:j] {
				w := x.(*syntax.When)
				if holds, known := sp.cond(w.Cond, st, sc); known && !holds {
					continue
				}
				sp.run(statements(w.Body), 0, st.clone(), sc, depth, func(s stepState) {
					sp.run(stmts, j, s, sc, depth, k, ret)
				}, ret)
			}
			return
		case *syntax.Move:
			if len(it.Target) == 2 {
				if ent, sd := sp.entState(sc, it.Target); sd != nil {
					cur := st.ent(ent, sd)
					if len(it.From) > 0 && !contains(it.From, cur) {
						return
					}
					st.moveEnt(&sp.m.trans, ent, sd, cur, it.To, it.Inits)
				}
				continue
			}
			top := st.top()
			if top == nil || len(it.Target) != 1 {
				continue
			}
			owner, ok := sp.owner(top, sc, it.Target[0])
			if !ok {
				continue
			}
			key := valKey(owner, it.Target[0])
			cur := top.vals[key]
			if len(it.From) > 0 && !contains(it.From, cur) {
				return // 遷移元に合わない。この経路は通らない
			}
			sd := sp.sys.Screens[owner].States[it.Target[0]]
			if conds := fromCondsOf(it, cur); conds != nil && sd != nil {
				if i := valueIndex(sd, cur); i != absent && !sp.condsHold(top, owner, sd.Values[i], conds) {
					return // 遷移元の値の、中のstateの条件に合わない
				}
			}
			if sd != nil && cur != it.To {
				sp.nested(top, sd, cur, false)
			}
			top.mut()
			top.vals[key] = it.To
			// 変更した先の値にshowがあれば、その時点で見えるものが変わる。
			if idx := valueIndex(sd, it.To); sd != nil && idx != absent {
				if cur != it.To {
					sp.nested(top, sd, it.To, true)
				}
				for _, y := range sd.Values[idx].Items {
					switch y := y.(type) {
					case *syntax.Show:
						st.show(y.Text)
					case *syntax.Screen:
						// 変更した先の値が入れ子のscreenを持てば、そのscreenが表示される。隠れていたなら、残した値で見える。
						if cur != it.To {
							st.show(sp.m.opened(sp.sys, y.Name)[0].label)
							st.showOf(sp.currentShows(top, y.Name)...)
						}
					}
				}
				sp.inits(top, sd, idx, it.Inits)
				inner := innerShows(sd.Values[idx], it.Inits)
				if cur != it.To || len(it.Inits) > 0 {
					st.showOf(inner...)
				}
				// 入った値に見えるものが無ければ、同じ親の値の中の、ほかのstateのいまの値が見える（経路の検査の siblingShows と同じ）
				if len(inner) == 0 && !hasShow(sd.Values[idx]) {
					st.showOf(sp.siblingShows(top, owner, sd)...)
				}
			}
			sp.dropHidden(&st)
		case *syntax.Cancel:
			st.cancels = append(st.cancels[:len(st.cancels):len(st.cancels)], it)
		case *syntax.Fresh:
			// E2Eテストで、付け替えた先は、まだ何もしていない別のレコード。サーバーのデータは件を持たないので、その entity の state を
			// 初期値にしたものとして書く。あとのトリガーが、手順の前から用意したデータの値で、このレコードを読まないように（2026-12-28）。
			// 再生（e2ereplay.go）のために、このあとの呼び出しにも持たせる（stepWait.fresh）
			if ent := sp.freshEntity(sc, it.Name); ent != nil {
				writes := map[*syntax.State]int{}
				var sts []*syntax.State
				for _, x := range ent.Items {
					if sd, ok := x.(*syntax.State); ok && len(sd.Values) > 0 {
						writes[sd] = 0
						sts = append(sts, sd)
					}
				}
				st.freshed = append(st.freshed[:len(st.freshed):len(st.freshed)], sts...)
				if sp.e2e != nil {
					st.srv = mergeWrites(st.srv, writes)
				}
			}
		case *syntax.Show:
			st.show(it.Text)
		case *syntax.Send:
			// ほかのsystemへの送信は、操作をした人には、その場で見えない。手順の行の期待結果に載せない。
			// 事後条件は、ユースケースのトリガーのあとで成り立っていることだけを書く。手順の行の変更（記録の変化）と同じく、載せない。
		case *syntax.Ignore:
			st.show("表示は変わらない")
		case *syntax.Go:
			switch it.To {
			case "screen":
				// 画面を離れると、待っている呼び出しは止まる。入れ子の画面への go は、離れない。
				if it.Mode != "" {
					sp.abandon(&st)
				}
				// replace は、いまの画面を無くしてから積む。push は、いまの画面を残して積む。
				if it.Mode == "replace" && len(st.stack) > 0 {
					st.stack = st.stack[:len(st.stack)-1]
				}
				if it.Mode == "reset" {
					st.stack = nil
				}
				if it.Mode == "push" {
					// push は、離れる画面を残す。画面が1つも無ければ（アプリを起動する前）、push できない。
					// アプリを使っているときの操作（プッシュ通知を開く）が、起動の操作に選ばれないようにする。
					if len(st.stack) == 0 {
						return
					}
					sp.leaveTop(st.top())
				}
				// 入れ子の画面（タブ）への go は、画面を積まない。親の画面の値を、その画面を含む値にする。
				// 入れ子の画面の state は、入るたびに初期値。
				if target := sp.sys.Screens[it.Screen]; it.Mode == "" && target != nil && target.Def != nil && sp.sys.topOf(target) != target && st.top() != nil {
					f := st.top()
					for sl := target.In; sl.State != nil; sl = sp.m.nest[sl.State] {
						owner := sp.screenOfState(sl.State)
						key := valKey(owner, sl.State.Name)
						if f.vals[key] == sl.Value {
							continue
						}
						sp.nested(f, sl.State, f.vals[key], false)
						f.mut()
						f.vals[key] = sl.Value
						sp.nested(f, sl.State, sl.Value, true)
					}
					sp.dropHidden(&st)
				} else {
					st.stack = append(st.stack[:len(st.stack):len(st.stack)], sp.open(it.Screen))
				}
				label := "画面「" + it.Screen + "」へ遷移する"
				if scr := sp.sys.Screens[it.Screen]; scr != nil && scr.Def != nil {
					if text := describeIn(scr.Def.Items); text != "" {
						label = text + "へ遷移する"
					}
				}
				st.show(label)
				// 入れ子の画面へのgoで、隠れていた画面を表示し直したなら、残した値で見える
				st.showOf(sp.currentShows(st.top(), it.Screen)...)
				st.pass(goStmtKey(it))
			case "back":
				sp.abandon(&st)
				if it.Screen != "" {
					// 下にあるその画面まで、上の画面を閉じる。重なりに無ければ、この経路は通らない。
					target := sp.sys.Screens[it.Screen]
					if target == nil {
						return
					}
					top := sp.sys.topOf(target).Def.Name
					at := -1
					for j := len(st.stack) - 2; j >= 0; j-- {
						if st.stack[j].scr == top {
							at = j
							break
						}
					}
					if at < 0 {
						return
					}
					st.stack = st.stack[:at+1]
					st.show(screenText(sp.sys, top) + "へ戻る")
					st.showOf(sp.leftShows(st.top())...)
					// 入れ子の画面（タブ）へ戻るなら、親の画面の値を、その画面を含む値にする。
					if target.Def.Name != top {
						f := st.top()
						for sl := target.In; sl.State != nil; sl = sp.m.nest[sl.State] {
							owner := sp.screenOfState(sl.State)
							key := valKey(owner, sl.State.Name)
							if f.vals[key] != sl.Value {
								sp.nested(f, sl.State, f.vals[key], false)
								f.mut()
								f.vals[key] = sl.Value
								sp.nested(f, sl.State, sl.Value, true)
							}
						}
					}
					continue
				}
				st.show(sp.backText(st.stack))
				if len(st.stack) > 0 {
					st.stack = st.stack[:len(st.stack)-1]
				}
				st.showOf(sp.leftShows(st.top())...)
			default:
				sp.abandon(&st)
				st.stack = nil
				st.exited = true
				sp.closeApp(&st)
				st.show("アプリを終了する")
			}
		case *syntax.Tx:
			at := i
			tx := it
			fails := txFails(it.Body)
			st.txs = append(st.txs[:len(st.txs):len(st.txs)], sp.txSave(st, it.Body, sc, it))
			sp.run(statements(it.Body), 0, st, sc, depth, func(s stepState) {
				s.txs = txDrop(s.txs, tx)
				sp.run(stmts, at+1, s, sc, depth, k, ret)
			}, func(name string, s stepState) {
				// 中で fail が起きると、中の遷移は起きなかったものとして読む（シナリオの経路と、状態のグラフと同じ）
				if fails[name] {
					sp.txUndo(&s, tx)
				}
				s.txs = txDrop(s.txs, tx)
				ret(name, s)
			})
			return
		case *syntax.Return:
			ret(it.Name, st)
			return
		case *syntax.Call:
			at := i
			sp.call(it, st, sc, depth, func(s stepState) { sp.run(stmts, at+1, s, sc, depth, k, ret) }, ret)
			return
		}
	}
	k(st)
}

// 呼び出しを1つ実行する。ほかのsystemの呼び出しは、応答を待つ状態で止める。nextは、呼び出しのあとの文への続き。
func (sp *stepper) call(c *syntax.Call, st stepState, sc scope, depth int, next func(stepState), ret func(string, stepState)) {
	if c.Self {
		return
	}
	whens, rest := sp.m.splitCall(c, sc)
	// 結果を1つ受け取ったあとを読む。when failのブロックが終わると、トリガーが終わる。
	outcome := func(wn *syntax.When, s stepState) {
		fail := wn.Outcome == "fail"
		if fail {
			s.fails++
		}
		sp.run(statements(wn.Body), 0, s, sc, depth, func(s2 stepState) {
			if fail {
				sp.sink(s2)
				return
			}
			next(s2)
		}, ret)
	}
	byName := func(name string, s stepState) {
		for _, wn := range whens {
			if wn.Name == name {
				outcome(wn, s)
				return
			}
		}
		next(s)
	}
	switch {
	case c.Inline:
		// その場に本体を書いた処理。結果は、その場の事情で決まる。受け取るブロックを、全部たどる。
		sp.run(statements(rest), 0, st, sc, depth, func(s stepState) {
			if len(whens) == 0 {
				next(s)
				return
			}
			for _, wn := range whens {
				outcome(wn, s.clone())
			}
		}, byName)
	case len(c.Target) == 1 && sc.sys.decisionFor(c.Target[0], sc.screen) != nil:
		// 自分のsystemの中の判断。どの結果になるかは、テストが値で決める。受け取るブロックを、全部たどる。待たない。
		if len(whens) == 0 {
			next(st)
			return
		}
		if sp.m.wantsScreens() {
			st.markCall(sc.sys.Name, c.Target[0])
		}
		for _, wn := range whens {
			s := st.clone()
			s.decided = append(s.decided[:len(s.decided):len(s.decided)], stepChoice{call: c, when: wn, row: st.acts, at: st.lines.len()})
			outcome(wn, s)
		}
	case len(c.Target) == 1:
		var p *syntax.Process
		for _, scr := range sc.sys.chain(sc.screen) {
			if q := scr.Processes[c.Target[0]]; q != nil && p == nil {
				p = q
			}
		}
		if p == nil {
			p = sc.sys.Processes[c.Target[0]]
		}
		if p == nil {
			next(st)
			return
		}
		sp.run(statements(p.Body), 0, st, sp.withGivens(sc, p.Body), depth+1, next, byName)
	case len(c.Target) == 2:
		if st.wait != nil && len(whens) > 0 {
			return // 応答を待つ呼び出しが2つ重なる場合は、たどらない
		}
		st.pass(callKey(c))
		if sp.m.wantsScreens() {
			st.markCall(c.Target[0], c.Target[1])
		}
		if len(whens) == 0 {
			if st.wait != nil {
				next(st) // 応答を待つ呼び出しが2つ重なる場合は、待たずに進む
				return
			}
			// when を書かない呼び出しも、応答を待つ。受け取ったら、次の文へ進む（状態のグラフと同じ）
			whens = []*syntax.When{sp.m.soleWhen(c)}
			outcome = func(_ *syntax.When, s stepState) { next(s) }
		}
		scr := ""
		if sc.screen != nil && sc.screen.Def != nil {
			scr = sc.screen.Def.Name
		}
		var stop func(stepState)
		if wc := cancelWhen(c); wc != nil {
			// when cancel に書けるのは move、when、never だけ。読み終えたら、トリガーは終わる
			stop = func(s stepState) {
				sp.run(statements(wc.Body), 0, s, sc, depth, func(s2 stepState) { sp.sink(s2) }, ret)
			}
		}
		st.wait = &stepWait{call: c, whens: whens, cont: outcome, sp: sp, by: sp.acting, screen: scr, stop: stop, row: st.acts, fresh: st.freshed, at: st.opAt()}
		sp.sink(st)
	}
}

// トリガーの本体を、いまの状態から実行して、進んだ先の状態を全部返す。nameは、トリガーの名前。scは、トリガーを書いた画面か system。
// 終わった状態と、応答を待つ状態で止まった状態の、両方を返す。
func (sp *stepper) fire(name string, body []syntax.Item, st stepState, sc scope) []stepState {
	var out []stepState
	sp.acting = trigPath(sp.sys, sc.screen, name)
	sp.sink = func(s stepState) { out = append(out, s) }
	start := st.clone()
	start.freshed = nil
	start.markAt = 0
	sp.run(statements(body), 0, start, sp.fireScope(sc, body), 0, func(s stepState) { sp.sink(s) }, func(string, stepState) {})
	return sp.applyCancels(st.wait, out)
}

// トリガーの本体を読むスコープ。fireに渡すスコープは、どれも、画面だけから作ったもの（trigsAt）か、
// systemだけのもの（起動の操作）なので、画面と本体で決まる。読むあいだに、スコープのgivenには書かない。
func (sp *stepper) fireScope(sc scope, body []syntax.Item) scope {
	if len(body) == 0 {
		return sp.withGivens(sc, body)
	}
	k := fireKey{sc.screen, &body[0]}
	if s, ok := sp.scopeCache[k]; ok {
		return s
	}
	s := sp.withGivens(sc, body)
	if sp.scopeCache == nil {
		sp.scopeCache = map[fireKey]scope{}
	}
	sp.scopeCache[k] = s
	return s
}

// 応答を待っている呼び出しが、結果を1つ受け取ったあとを実行して、進んだ先の状態を全部返す。
//
// 続きの中で go push で離れたら、離れた操作は、呼び出しをしたトリガー（w.by）。
// 続き（cont）は、応答待ちを作った stepper の上で動き、その stepper の sink に状態を渡す。ほかの stepper が作った
// 応答待ち（起動からの記録の状態、setupで指したシナリオが終わった状態）の続きを読むときは、作った stepper を
// ロックして、その sink を一時的に差し替える。前は、自分の sink を立てていたので、続きの状態を受け取れなかった。
func (sp *stepper) resume(w *stepWait, wn *syntax.When, st stepState) []stepState {
	st.markAt = w.at
	return sp.resumeWith(w, func() { w.cont(wn, st) })
}

// 応答を待っている呼び出しの続き（受け取った結果のあと、キャンセルされたあと）を読む。runは、続きを読む関数。
func (sp *stepper) resumeWith(w *stepWait, run func()) []stepState {
	var out []stepState
	owner := sp
	if w.sp != nil && w.sp != sp {
		owner = w.sp
		owner.mu.Lock()
		defer owner.mu.Unlock()
		saved := owner.sink
		defer func() { owner.sink = saved }()
	}
	owner.sink = func(s stepState) { out = append(out, s) }
	saved := owner.acting
	owner.acting = w.by
	run()
	owner.acting = saved
	return out
}

// トリガーが読んだ cancel の文を、トリガーを起こす前から待っていた呼び出し（prev）に当てる。キャンセルしたら、
// その呼び出しの when cancel を読む（状態遷移グラフの arrive と同じく、キャンセルしたトリガーが終わったあとに読む）。
func (sp *stepper) applyCancels(prev *stepWait, outs []stepState) []stepState {
	var res []stepState
	for _, s := range outs {
		cs := s.cancels
		s.cancels = nil
		w := s.wait
		if len(cs) == 0 || w == nil || w != prev || !sp.cancels(cs, w) {
			res = append(res, s)
			continue
		}
		sp.abandon(&s)
		if w.stop == nil {
			res = append(res, s)
			continue
		}
		s.markAt = w.at
		res = append(res, sp.resumeWith(w, func() { w.stop(s) })...)
	}
	return res
}

// cancel の文のどれかが、待っている呼び出しのトリガーを止めるか。手順の探索が待つのは、アプリのトリガーの呼び出しだけ。
func (sp *stepper) cancels(cs []*syntax.Cancel, w *stepWait) bool {
	name := w.by[strings.LastIndex(w.by, ".")+1:]
	for _, c := range cs {
		if sp.m.stops(c, sp.sys.Screens[w.screen], name, false) {
			return true
		}
	}
	return false
}

// systemが起こす on（時計、外部からの通知）の手順の行の頭に付ける文言と、その行があるテスト仕様書の冒頭に足す文。
// 文言は、この2つで替える
const (
	systemOnMark  = "（テスト環境で発生させる）"
	systemOnIntro = systemOnMark + "の行はテストする人の操作ではない。テスト環境で時計を進めたり通知を送ったりして発生させる。"
)

// アクターの操作と、systemが起こす on を、手順の行にする。waitingは、応答を待つ間の操作。
func (sp *stepper) act(on *syntax.On, waiting bool) stepLine {
	label := orName(describeIn(on.Body), on.Name)
	text := sp.m.partyText(on.By) + "が" + label
	if sp.m.Actors[on.By] == nil {
		// systemが起こす on は、テストをする人の操作ではない。テスト環境で発生させることを、行の頭に書く
		text = systemOnMark + text
		label = text
	}
	if waiting {
		text, label = "応答が届く前に、"+text, "応答が届く前に、"+label
	}
	return stepLine{Text: text, Actor: on.By, Label: label, On: on}
}

// 画面のトリガーを、名前の順に返す。onは、アクターの操作と、systemが起こす on（時計、外部からの通知）の両方。
func (sp *stepper) triggers(scr string) (ons []*syntax.On, dos []*syntax.Do) {
	triggers := sp.sys.Triggers
	if scr != "" {
		s := sp.sys.Screens[scr]
		if s == nil {
			return nil, nil
		}
		triggers = s.Triggers
	}
	// 試作: systemの直下の操作（起動の操作を含む）は、名前の順ではなく、furumospecに書いた順（ファイル、行）に並べる
	names := sortedKeys(triggers)
	sort.SliceStable(names, func(i, j int) bool {
		if scr != "" {
			return false
		}
		pi, li := triggers[names[i]].Pos()
		pj, lj := triggers[names[j]].Pos()
		if pi != pj {
			return pi < pj
		}
		return li < lj
	})
	for _, name := range names {
		switch t := triggers[name].(type) {
		case *syntax.On:
			ons = append(ons, t)
		case *syntax.Do:
			dos = append(dos, t)
		}
	}
	return ons, dos
}

// 起動から、ゴールの状態に至る、いちばん短い手順を探す。
//
// goalは、探している状態かどうかを返す。見つからなければ、2つ目の戻り値がfalse。
// 短さは、アクターの操作の数で比べる。同じなら、通ったfailの数が少ないほう。
//
// 書いた操作だけで見つからなければ、アプリの強制終了を手順に使って探し直す。アプリは、どの状態からでも終了しうる
// （環境が起こす出来事）。書いた操作で作れる状態は、書いた操作で作る。上限で打ち切ったなら、探し直さない。
func (sp *stepper) search(goal func(stepState) bool) (stepState, bool) {
	st, ok := sp.searchWritten(goal)
	if ok || sp.terminate || sp.fullKey || sp.capped != 0 || len(sp.sys.Screens) == 0 || sp.e2e.guided() {
		return st, ok
	}
	logs := sp.logs
	sp.terminate, sp.logs = true, nil
	st, ok = sp.searchWritten(goal)
	sp.terminate, sp.logs = false, logs
	st.retried = ok
	return st, ok
}

// searchと同じ。強制終了を手順に使うかは、sp.terminateで決まる。
func (sp *stepper) searchWritten(goal func(stepState) bool) (stepState, bool) {
	st, ok := sp.search1(goal)
	// 上限で打ち切ったなら、探し直さない（打ち切りを報告する）。手順の操作に沿って探すときは、探し直さない（reuseGuided）
	if ok || sp.keepHidden || sp.fullKey || sp.capped != 0 || sp.e2e.guided() {
		return st, ok
	}
	// 隠れた画面の値をキーから外したので、隠れた値が goal に効く状態を見落としたかもしれない。値を全部キーに入れて、
	// 起動からの記録を使わずに探し直す
	hiddenRetries.Add(1)
	logs := sp.logs
	sp.keepHidden, sp.logs = true, nil
	st, ok = sp.search1(goal)
	sp.keepHidden, sp.logs = false, logs
	st.retried = ok
	return st, ok
}

func (sp *stepper) search1(goal func(stepState) bool) (stepState, bool) {
	// E2Eテストで、setupで指したシナリオを事前に実行するときは、そのシナリオが終わった状態から始める。
	if sp.e2e != nil && sp.e2e.start != nil {
		return sp.searchFrom([]stepState{sp.e2e.start.clone()}, goal)
	}
	// 始まりは、systemの直下の、アクターの操作。アプリの起動にあたる。
	if sp.logs != nil && sp.e2e == nil && !sp.returning {
		l := sp.logs.of(sp.m, sp.sys)
		st, ok := l.find(goal)
		sp.capped = 0
		if !ok && l.search.capped {
			sp.capped = l.search.limit
		}
		if verifyStepKey {
			sp.checkFullKey(sp.launches(stepState{}), goal, maxStepPopsLogged, st, ok, sp.capped != 0)
		}
		if verifyStepLog {
			fresh := &stepper{m: sp.m, sys: sp.sys}
			x := fresh.newSearch(fresh.launches(stepState{}))
			x.limit = maxStepPopsLogged
			want, wok := stepState{}, false
			for {
				cur, more := x.next()
				if !more {
					break
				}
				if goal(cur) {
					want, wok = cur, true
					break
				}
			}
			if !ok && !wok && (sp.capped != 0) != x.capped {
				sp.logs.noteFail(fmt.Sprintf("step log and a fresh search disagree on whether the search stopped at the limit in system %q", sp.sys.Name))
			}
			if a, b := stepStateText(st, ok), stepStateText(want, wok); a != b {
				sp.logs.noteFail(fmt.Sprintf("step log differs from a fresh search in system %q:\n  log:   %s\n  fresh: %s", sp.sys.Name, a, b))
			}
		}
		return st, ok
	}
	return sp.searchFrom(sp.launches(stepState{}), goal)
}

// 画面が無い状態（起動する前か、go exit で閉じたあと）から、systemの直下のアクターの操作を1つ起こした状態を、全部返す。
func (sp *stepper) launches(cur stepState) []stepState {
	var out []stepState
	ons, _ := sp.triggers("")
	for _, on := range ons {
		// アプリを閉じる操作は、画面が無いときには行えない。起動の操作に使わない。
		// systemが起こす on は、起動の操作に使わない。起動するのは、アクター
		if sp.closes(on) || sp.m.Actors[on.By] == nil {
			continue
		}
		st := cur.clone()
		// 起動の操作は、終了している状態から起きる。閉じずに画面が無いだけなら、先に終了したものとして読む（relaunch と同じ）
		if !cur.exited && sp.launcher(on) {
			sp.abandon(&st)
			sp.closeApp(&st)
		}
		st.exited, st.headless = false, true
		st.acts++
		l := sp.act(on, false)
		if sp.m.wantsScreens() {
			l.at = &lineScreen{stack: cur.stack}
		}
		st.lines = st.lines.add(l)
		out = append(out, sp.fire(on.Name, on.Body, st, scope{sys: sp.sys})...)
	}
	return out
}

// 画面を持たないsystemの、systemの直下のアクターの操作。
func (sp *stepper) systemTrigs() []stepTrig {
	if trigs, ok := sp.trigCache[""]; ok {
		return trigs
	}
	var trigs []stepTrig
	ons, _ := sp.triggers("")
	for _, on := range ons {
		trigs = append(trigs, stepTrig{sc: scope{sys: sp.sys}, on: on})
	}
	if sp.trigCache == nil {
		sp.trigCache = map[string][]stepTrig{}
	}
	sp.trigCache[""] = trigs
	return trigs
}

// アプリを強制終了した状態。待っている呼び出しを全部キャンセルし、画面を無くし、exit reset のentityを初期値に戻す。
// 行は主語を書かない。環境が起こす出来事で、アクターの操作ではない。
func (sp *stepper) terminateApp(cur stepState) stepState {
	st := cur.clone()
	st.acts++
	text := "アプリを強制終了する"
	if cur.wait != nil {
		st.races++
		text = "応答が届く前に、" + text
	}
	l := stepLine{Text: text, Label: text}
	if sp.m.wantsScreens() {
		l.at = &lineScreen{stack: cur.stack}
	}
	st.lines = st.lines.add(l)
	sp.abandon(&st)
	st.stack, st.exited, st.headless = nil, true, false
	sp.closeApp(&st)
	return st
}

// 画面のトリガー1つ。
type stepTrig struct {
	sc scope
	on *syntax.On
	do *syntax.Do
}

// いちばん上の画面と、その中で表示されている入れ子のscreenの、トリガーを集める。
// systemsがtrueなら、systemの直下のアクターの操作も加える。画面を使っている途中に起こすもの（プッシュ通知を開く、など）。
// 状態のグラフでも、systemの直下のトリガーは、どのノードからも起きる。
func (sp *stepper) trigsAt(top *stepFrame, systems bool) []stepTrig {
	names := append([]string{top.scr}, sortedKeys(top.on)...)
	key := strings.Join(names, "\x00")
	if systems {
		key += "\x00+"
	}
	if trigs, ok := sp.trigCache[key]; ok {
		return trigs
	}
	var trigs []stepTrig
	defer func() {
		if sp.trigCache == nil {
			sp.trigCache = map[string][]stepTrig{}
		}
		sp.trigCache[key] = trigs
	}()
	for _, name := range names {
		sc := sp.withGivens(scope{sys: sp.sys, screen: sp.sys.Screens[name]}, nil)
		ons, dos := sp.triggers(name)
		for _, on := range ons {
			trigs = append(trigs, stepTrig{sc: sc, on: on})
		}
		for _, do := range dos {
			trigs = append(trigs, stepTrig{sc: sc, do: do})
		}
	}
	ons, _ := sp.triggers("")
	for _, on := range ons {
		// systemの直下の操作のうち、アプリを閉じるもの（本体が go exit で終わるもの）は、画面を使っている途中に、いつでも行える。
		// ほかの直下の操作（通知を開く）は、別の画面から戻る経路のときだけ混ぜる。ふつうの手順に、近道が混ざらないように。
		if systems || sp.closes(on) {
			trigs = append(trigs, stepTrig{sc: scope{sys: sp.sys}, on: on})
		}
	}
	return trigs
}

// アクターの操作を1つ起こした状態を、全部返す。応答を待つ間にも、起こせる。
func (sp *stepper) actorMoves(cur stepState, trigs []stepTrig) []stepState {
	var out []stepState
	for _, t := range trigs {
		if t.on == nil {
			continue
		}
		st := cur.clone()
		st.acts++
		if cur.wait != nil {
			st.races++
		}
		if sp.m.Actors[t.on.By] == nil {
			st.sys++
		}
		l := sp.act(t.on, cur.wait != nil)
		if sp.m.wantsScreens() {
			l.at = &lineScreen{stack: cur.stack}
			if t.sc.screen != nil && t.sc.screen.Def != nil {
				l.at.scr = t.sc.screen.Def.Name
			}
		}
		st.lines = st.lines.add(l)
		if t.sc.screen == nil {
			sp.relaunch(t.on, &st)
		}
		out = append(out, sp.fire(t.on.Name, t.on.Body, st, t.sc)...)
	}
	return out
}

// startsから、goalに至る、いちばん短い手順を探す。
func (sp *stepper) searchFrom(starts []stepState, goal func(stepState) bool) (stepState, bool) {
	var again []stepState // 検証モードで、同じところから探し直す
	if verifyStepKey {
		for _, s := range starts {
			again = append(again, s.clone())
		}
	}
	x := sp.newSearch(starts)
	sp.capped = 0
	for {
		cur, ok := x.next()
		if !ok {
			sp.capped = 0
			if x.capped {
				sp.capped = x.limit
			}
			sp.checkFullKey(again, goal, x.limit, stepState{}, false, x.capped)
			return stepState{}, false
		}
		if goal(cur) {
			sp.checkFullKey(again, goal, x.limit, cur, true, false)
			return cur, true
		}
	}
}

// 探索の上限。取り出した、違う状態の数（同じキーで捨てたものは数えない）。起動から探すふつうの探索は、記録を1つ作って
// 使い回すので（steplog.go）、上限を大きくしても、どのシナリオも見つかるかぎり、時間は変わらない。
// 記録を使わない探索（E2Eテストのテストケース、別の画面から戻る経路、setupの続き）は、テストケースやシナリオごとに探すので、
// 上限を小さくしておく。E2Eテストとして実行不可能な組み合わせは、探し尽くすまでに数万から数十万の違う状態をたどることがある。
// 変数なのは、テストが小さくして、打ち切ったときの報告を検証するため。
var (
	maxStepPopsLogged = 50000
	maxStepPops       = 1500
)

// 探索1つ。取り出す順は、systemが起こす on が少ないもの、アクターの操作が少ないもの、失敗が少ないもの、応答を待たずに操作することが少ないもの。
// 並びが同じものは、足した順。next は、同じキーの状態を捨てて、次の状態を返す。返した状態を広げるのは、次に next を
// 呼んだとき（goal に合って止まるなら、広げない。前と同じ）。
//
// 同じキーの状態は、待ち行列に入れるときにも捨てる。同じキーの状態のうち、返すのは、取り出す順で最初のものだけ。
// 入れようとする状態は、足した順がいちばん後ろなので、同じキーの状態がもう取り出されているか、待ち行列にある状態の
// 並び（操作、応答を待たずにした操作、失敗の数）が、入れようとする状態のもの以下なら、返されることはない。
// 捨てても、返す状態とその順は変わらない。待ち行列には、あとで捨てるだけの状態がたまらない。
type stepSearch struct {
	sp      *stepper
	queue   *stepQueue
	keys    map[string]*stepMark // 入れたキーと、そのキーの状態のうち、取り出す順で最初のもの
	limit   int                  // 取り出す、違う状態の数の上限
	capped  bool                 // 上限で打ち切った（取り出していない、違う状態が残っていた）
	n       int                  // 取り出した、違う状態の数
	pending *stepState           // 返したが、まだ広げていない状態
	ignore  map[string]bool      // キーに入れない画面のstate
	hidden  map[string]bool      // 隠れた画面のstateのうち、キーに入れるもの。nilなら全部入れる
	parent  *stepState           // 広げている状態。検証モードで、進んだ先の並びが小さくならないかを見る
}

// 入れたキー1つのフラグ。taken は、そのキーの状態を、もう取り出した。
type stepMark struct {
	sys, acts, races, fails int
	taken                   bool
}

func (sp *stepper) newSearch(starts []stepState) *stepSearch {
	x := &stepSearch{sp: sp, queue: &stepQueue{}, keys: map[string]*stepMark{}, limit: maxStepPops, ignore: sp.ignored(), hidden: sp.hiddenKeys()}
	if sp.e2e != nil && sp.e2e.limit > 0 {
		x.limit = sp.e2e.limit
	}
	for _, s := range starts {
		x.push(s)
	}
	return x
}

func (x *stepSearch) push(s stepState) {
	if p := x.parent; verifyStepKey && p != nil && (s.sys < p.sys || s.acts < p.acts || s.races < p.races || s.fails < p.fails) {
		panic(fmt.Sprintf("a step search state has a smaller order than the state it came from (acts %d<-%d, races %d<-%d, fails %d<-%d). leaving states out of the key assumes it never does", s.acts, p.acts, s.races, p.races, s.fails, p.fails))
	}
	if len(s.stack) > 0 {
		s.headless = false
	}
	if x.sp.e2e.guided() && !x.sp.e2e.follows(s) {
		return
	}
	key := s.keyWith(x.sp.returning, x.ignore, x.hidden)
	if m := x.keys[key]; m != nil {
		if m.taken || !takenBefore(s, m) {
			return
		}
		m.sys, m.acts, m.races, m.fails = s.sys, s.acts, s.races, s.fails
	} else {
		x.keys[key] = &stepMark{sys: s.sys, acts: s.acts, races: s.races, fails: s.fails}
	}
	x.queue.seq++
	heap.Push(x.queue, queuedStep{s, key, x.queue.seq})
}

// sを、フラグの状態より先に取り出すか。並びが同じなら、あとから足したsが後ろ。
func takenBefore(s stepState, m *stepMark) bool {
	if s.sys != m.sys {
		return s.sys < m.sys
	}
	if s.acts != m.acts {
		return s.acts < m.acts
	}
	if s.races != m.races {
		return s.races < m.races
	}
	return s.fails < m.fails
}

func (x *stepSearch) next() (stepState, bool) {
	if x.pending != nil {
		cur := *x.pending
		x.pending = nil
		x.parent = &cur
		x.expand(cur)
		x.parent = nil
	}
	for x.queue.Len() > 0 {
		q := heap.Pop(x.queue).(queuedStep)
		m := x.keys[q.key]
		if m.taken {
			continue // 同じキーの、先に取り出す順の状態を、あとから入れた
		}
		if x.n >= x.limit {
			x.capped = true
			return stepState{}, false
		}
		m.taken = true
		x.n++
		x.pending = &q.s
		return q.s, true
	}
	return stepState{}, false
}

// 状態1つから、次の状態を全部、待ち行列に足す。
func (x *stepSearch) expand(cur stepState) {
	sp := x.sp
	top := cur.top()
	if top == nil && len(sp.sys.Screens) == 0 {
		// 画面を持たないsystem（サーバーだけのfurumospecの呼び出し側）。起動も閉じるも無く、systemの直下のアクターの操作を、
		// いつでも起こせる操作として並べる
		sp.successors(cur, sp.systemTrigs(), x.push)
		return
	}
	if sp.terminate && (top != nil || cur.wait != nil) {
		x.push(sp.terminateApp(cur))
	}
	if top == nil {
		// 画面が無いまま、systemの直下の操作（通知から同期する）が呼び出しを待っている。応答を受け取り、続きを読む。
		// 待っているあいだのアクターの操作は足さない
		if cur.wait != nil {
			sp.successors(cur, nil, x.push)
			return
		}
		// go exit で閉じたアプリか、画面を作らないsystemの直下の操作が終わったアプリで、systemの直下の操作を起こす。
		// furumoは、閉じる操作を足さない（2026-12-24）。
		if cur.exited || cur.headless {
			for _, s := range sp.launches(cur) {
				x.push(s)
			}
		}
		return
	}
	sp.successors(cur, sp.trigsAt(top, sp.returning), x.push)
}

// 画面のある状態1つから、次の状態を全部、emitに渡す。応答の続き、画面が自分で始める処理、アクターの操作（trigs）。
func (sp *stepper) successors(cur stepState, trigs []stepTrig, emit func(stepState)) {
	if cur.wait != nil {
		// 応答が届く。受け取りうる結果ごとに、続きをたどる。
		w := cur.wait
		results := 0
		for _, wn := range w.whens {
			if wn.Outcome == "result" {
				results++
			}
		}
		for _, wn := range w.whens {
			var notes []stepLine
			var passed []string
			var writes map[*syntax.State]int
			handled := false
			if sp.e2e != nil {
				var ok bool
				ok, handled, notes, passed, writes = sp.e2e.at(cur.srv).resolve(w.call, wn, results)
				if !ok {
					continue // テストケースのサーバーのデータでは、この結果にならない
				}
			}
			s := cur.clone()
			s.srv = mergeWrites(cur.srv, writes)
			s.wait = nil
			if wn.Outcome == "result" {
				s.pass(resultKey(w.call, wn.Name))
			}
			s.pass(passed...)
			before := s.lines.len()
			choice := stepChoice{call: w.call, when: wn, results: results, at: before, passed: len(s.passed), row: cur.acts, issued: w.row, fresh: w.fresh}
			// 結果の行は、失敗を返す場合と、成功の結果が2つ以上ある場合に書く。
			if handled {
				s.lines = s.lines.add(timedNotes(notes, w.row, cur.acts)...)
			} else if wn.Outcome == "fail" {
				s.lines = s.lines.add(stepLine{Text: callText(sp.m.partyText(w.call.Target[0]), sp.m.remoteText(w.call.Target), 0, wn.Name, true, false), Note: true, About: callAbout(sp.m.partyText(w.call.Target[0]), sp.m.remoteText(w.call.Target)), Result: wn.Name, Issued: w.row, Recv: cur.acts, CallTo: w.call.Target[0], Callee: sp.m.remoteText(w.call.Target), Fail: true})
			} else if results > 1 {
				s.lines = s.lines.add(stepLine{Text: callText(sp.m.partyText(w.call.Target[0]), sp.m.remoteText(w.call.Target), 0, wn.Name, false, false), Note: true, About: callAbout(sp.m.partyText(w.call.Target[0]), sp.m.remoteText(w.call.Target)), Result: wn.Name, Issued: w.row, Recv: cur.acts, CallTo: w.call.Target[0], Callee: sp.m.remoteText(w.call.Target)})
			}
			choice.notes = s.lines.len() - before
			s.choices = append(s.choices[:len(s.choices):len(s.choices)], choice)
			for _, r := range sp.resume(w, wn, s) {
				emit(r)
			}
		}
	}
	// 画面が自分で始める処理が、いまの状態から始まって、状態を変えるなら、アクターが操作する前に、それが起きる。
	// 状態を変えない処理は、一定の間隔で繰り返すもの。その状態のまま、アクターが操作できる。
	pending := false
	if cur.wait == nil {
		// 画面が自分で始める処理。条件が成り立っていれば、始まる。
		for _, t := range trigs {
			if t.do == nil {
				continue
			}
			if holds, known := sp.cond(t.do.While, cur, t.sc); known && holds {
				for _, s := range sp.fire(t.do.Name, t.do.Body, cur, t.sc) {
					if s.key() != cur.key() {
						pending = true
						s.markDo(orName(describeIn(t.do.Body), t.do.Name))
					}
					emit(s)
				}
			}
		}
	}
	// アクターの操作。応答を待つ間にも、起こせる。
	if !pending {
		for _, s := range sp.actorMoves(cur, trigs) {
			emit(s)
		}
	}
}

// 状態sで、画面が自分で始める処理のうち、状態を変えるものが始まらないか。始まるなら、アクターはまだ操作できない。
// 応答を待っているあいだは、処理は始まらない（successors と同じ）。
func (sp *stepper) settled(s stepState) bool {
	top := s.top()
	if s.wait != nil || top == nil {
		return true
	}
	for _, t := range sp.trigsAt(top, sp.returning) {
		if t.do == nil {
			continue
		}
		if holds, known := sp.cond(t.do.While, s, t.sc); known && holds {
			for _, x := range sp.fire(t.do.Name, t.do.Body, s, t.sc) {
				if x.key() != s.key() {
					return false
				}
			}
		}
	}
	return true
}

// 別の画面から戻る経路の手順を探す。別の画面から戻る経路でなければ、ふつうに探す。
//
// 2つの段階に分ける。1つ目は、次の1歩で、離れる画面を、求める値のまま go push で離れる状態を探す。次の1歩は、
// ふつうの探索が広げるもの（応答の続き、画面が自分で始める処理、アクターの操作）に、systemの直下のアクターの操作
// （通知を開く）を足したもの。応答を受け取った続きの中や、画面が自分で始める処理の中で離れる形も、ここで拾う。
// 離れた操作（leftBy）は、go push を書いたトリガー（続きなら、呼び出しをしたトリガー）。
// 2つ目は、離れたあとの状態から、goalに至る手順を探す。1つにまとめて探すと、画面を離れたときの値と、
// systemの直下の操作（どの画面からでも起こせる）の分だけ、探す状態が掛け算で増え、上限の手数で打ち切られる。
// 1つ目の段階で最初に見つけた状態から、2つ目の段階で至れなければ、導けないものとする。
//
// 1つ目の段階は、ふつうの探索と同じ設定で探すので、起動からの記録を使う。goal は記録の状態を広げるだけで、書き換えない
// （広げるのは写した状態。記録の状態の続きは、記録の stepper の上で読む）。
func (sp *stepper) searchBack(goal func(stepState) bool, ret *returnNeed, deep bool) (stepState, bool) {
	if !sp.returning {
		return sp.search(goal)
	}
	sp.returning = false
	st, found := sp.search(func(s stepState) bool { return len(sp.leavesFrom(s, ret)) > 0 })
	sp.returning = true
	if !found {
		return stepState{}, false
	}
	got, ok := sp.searchFrom(sp.leavesFrom(st, ret), goal)
	got.retried, got.leaveAt = st.retried, [3]int{st.acts, st.races, st.fails}
	return got, ok
}

// 状態sから次の1歩で、別の画面から戻る経路の画面を、求める値のまま、離れた操作（leftByOK）で go push で離れた状態を、全部返す。
func (sp *stepper) leavesFrom(s stepState, ret *returnNeed) []stepState {
	topName := sp.sys.topOf(sp.sys.Screens[ret.screen]).Def.Name
	top := s.top()
	if top == nil || top.scr != topName {
		return nil
	}
	key := valKey(ret.screen, ret.state)
	at := len(s.stack) - 1
	var out []stepState
	sp.successors(s, sp.trigsAt(top, true), func(x stepState) {
		if len(x.stack) <= at+1 {
			return
		}
		f := x.stack[at]
		if f.scr != topName || f.left == nil || !contains(ret.values, f.left[key]) || !sp.leftByOK(ret, f) {
			return
		}
		out = append(out, x)
	})
	return out
}

// シナリオのユースケースのトリガーに至る手順を返す。最後の行が、ユースケースのトリガー。
//
// pathは、usecaseのfromに書いたトリガー。needは、始まりの時点で、画面のstateが取っている必要のある値。
// 手順を導けないトリガーでは、2つ目の戻り値がfalse。entryと、systemの直下のトリガーと、入れ子のscreenのトリガーが、これにあたる。
// backがtrueなら、ユースケースのトリガーの経路が、画面を書かない go back で戻る。戻る先の画面が下にある状態を先に探し、
// 無ければ、下に画面が無い状態でもよいとして探し直す。
func (m *Model) stepsTo(path []string, need map[string][]string, entNeed []entityNeed, ret *returnNeed, back bool, e2e *e2eCtx, logs *stepLogs) ([]stepLine, string, []string, []stepChoice, bool, stepState) {
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 {
		return nil, "", nil, nil, false, stepState{}
	}
	// 入れ子のscreenのトリガーは、パスの最後から2つ目が、そのscreenの名前。
	name := path[len(path)-2]
	scr := sys.Screens[name]
	if scr == nil {
		return nil, "", nil, nil, false, stepState{}
	}
	sp := &stepper{m: m, sys: sys, returning: ret != nil && ret.screen != "" && sys.Screens[ret.screen] != nil, e2e: e2e, logs: logs}
	sc := sp.withGivens(scope{sys: sys, screen: scr}, nil)
	trigger := scr.Triggers[path[len(path)-1]]
	deep := false // ユースケースのトリガーが、go back 画面 で戻る
	if _, t := m.fromTrigger(path); t != nil {
		for _, g := range t.backs {
			deep = deep || g.Screen != ""
		}
	}
	// 別の画面から戻る経路の case に by が無いとき、離れる操作は、経路の検査（checkStopCases）が by を求めないことから、
	// 戻る先の画面を、トリガーがある画面へ go push で離れる操作の1つ（returnLeavers。go back 画面 で戻るなら、遷移先を問わない）。
	// 手順も、その操作で離れたものだけを受ける。受けないと、トリガーがある画面へ直接離れない操作（policyの中の go push で
	// ほかの画面へ離れる、など）を経由した手順を選び、経路の検査が見ている離れ方と食い違う。
	if ret != nil && ret.by == "" && sp.returning {
		to := sys.topOf(scr)
		if deep {
			to = nil
		}
		owner := sys.Screens[ret.screen]
		if names := m.returnLeavers(sys, owner, owner.States[ret.state], ret.values, to); len(names) == 1 {
			r := *ret
			r.by = names[0]
			ret = &r
		}
	}
	matches := func(s stepState) bool {
		top := s.top()
		if top == nil || !top.shows(name) {
			return false
		}
		for state, values := range need {
			if owner, ok := sp.owner(top, sc, state); ok && !contains(values, top.vals[valKey(owner, state)]) {
				return false
			}
		}
		// トリガーの経路が読む、アプリのentityのstate。
		if !entityNeedsMet(entNeed, s) {
			return false
		}
		// 別の画面から戻る経路: 1つ下の画面が、その値のときに離れたものであること。
		if ret != nil && ret.screen != "" && sys.Screens[ret.screen] != nil {
			if len(s.stack) < 2 {
				return false
			}
			topName := sys.topOf(sys.Screens[ret.screen]).Def.Name
			below := s.stack[len(s.stack)-2]
			if deep {
				// go back 画面 で戻る: 重なりの中の、いちばん上にあるその画面。
				for j := len(s.stack) - 2; j >= 0; j-- {
					if s.stack[j].scr == topName {
						below = s.stack[j]
						break
					}
				}
			}
			if below.scr != topName || below.left == nil || !contains(ret.values, below.left[valKey(ret.screen, ret.state)]) {
				return false
			}
			if !sp.leftByOK(ret, below) {
				return false
			}
		}
		return true
	}
	// E2Eテストでは、手順が残したサーバーのデータが、トリガーの経路が読むデータと食い違わない状態だけをゴールにする
	if e2e.agreeing() {
		base := matches
		matches = func(s stepState) bool { return base(s) && e2e.agrees(s) }
	}
	switch t := trigger.(type) {
	case *syntax.On:
		// systemが起こす on（時計、外部からの通知）も、アクターの操作と同じ状態から起こす（2026-12-28）
		// アクターの操作は、画面が自分で始める処理が始まったあとに行う（successors と同じ）。始まる前の状態を選ぶと、
		// 処理が始まる前の一瞬に操作する手順になり、前の行の期待結果も空になる
		on := matches
		matches = func(s stepState) bool { return on(s) && sp.settled(s) }
		// 応答を待っている状態は、応答が届いたあとの状態でも操作できるなら、選ばない。応答が届く前に操作する手順は、
		// それでしか着かないときだけにする。処理が始まったあとの状態は、応答を待っている状態から先に着くので、
		// 選ばないと、待っているあいだに操作する手順になる
		settledOn := matches
		matches = func(s stepState) bool {
			if !settledOn(s) {
				return false
			}
			if s.wait == nil {
				return true
			}
			later := false
			for _, wn := range s.wait.whens {
				r := s.clone()
				r.wait = nil
				for _, x := range sp.resume(s.wait, wn, r) {
					later = later || x.wait == nil && settledOn(x)
				}
			}
			return !later
		}
		st, ok := stepState{}, false
		if back && (ret == nil || ret.screen == "") {
			// 下に画面が無いと、go back の期待結果に戻る先を書けない（前の画面が無い）
			st, ok = sp.searchBack(func(s stepState) bool { return len(s.stack) >= 2 && matches(s) }, ret, deep)
		}
		if !ok {
			st, ok = sp.searchBack(matches, ret, deep)
		}
		if !ok {
			return nil, "", nil, nil, false, stepState{capped: sp.capped}
		}
		l := sp.act(t, st.wait != nil)
		if m.wantsScreens() {
			l.at = &lineScreen{stack: st.stack, scr: name}
		}
		return st.lines.add(l).slice(), sp.backText(st.stack), st.passed, st.choices, true, st
	case *syntax.Do:
		// 画面が自分で始める処理。条件が成り立つ状態に至った時点で、始まる。最後のアクターの操作が、ユースケースのトリガーになる。
		st, ok := sp.searchBack(func(s stepState) bool {
			if s.wait != nil || !matches(s) {
				return false
			}
			holds, known := sp.cond(t.While, s, sc)
			return known && holds
		}, ret, deep)
		if !ok {
			return nil, "", nil, nil, false, stepState{capped: sp.capped}
		}
		return st.lines.slice(), sp.backText(st.stack), st.passed, st.choices, true, st
	}
	return nil, "", nil, nil, false, stepState{}
}

// usecaseの中で、scenarioに至るまでのcaseが、画面のstateについて求めている値を集める。
// 同じstateについてのcaseが重なっていれば、両方に入っている値だけを残す。
func stepNeeds(items []syntax.Item, scen *syntax.Scenario, scr *Screen) (map[string][]string, bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Scenario:
			if it == scen {
				return map[string][]string{}, true
			}
		case *syntax.Case:
			need, ok := stepNeeds(it.Items, scen, scr)
			if !ok {
				continue
			}
			if a := it.Cond; a != nil && len(a.Path) == 1 && scr != nil && scr.States[a.Path[0]] != nil && !a.Not && a.Quant == "" {
				values := a.Values
				if prev, has := need[a.Path[0]]; has {
					values = nil
					for _, v := range a.Values {
						if contains(prev, v) {
							values = append(values, v)
						}
					}
				}
				need[a.Path[0]] = values
			}
			return need, true
		}
	}
	return nil, false
}

// どのテストケースの手順にも出てこない、アクターの操作。
type UnusedOperation struct {
	Path string
	File string
	Line int
}

// アクターの操作のうち、どのscenarioの手順にも出てこないものを返す。
// usecaseのトリガーでもなく、ほかのトリガーへ至る途中でも通らない操作は、テスト仕様書のどこにも載らない。
// usecaseが1つも無いsystemの操作は、返さない。
func (m *Model) UnusedOperations() []UnusedOperation {
	used := map[*syntax.On]bool{}
	systems := map[string]bool{}
	for _, sq := range m.seqs {
		systems[sq.from.Path[0]] = true
		if lines, ok := m.stepsOf(sq); ok {
			for _, l := range lines {
				if l.On != nil {
					used[l.On] = true
				}
			}
		}
		// ユースケースのトリガーのあとに入れた、呼び出しをキャンセルする操作も、そのシナリオが行う。
		for _, p := range sq.all {
			for _, ev := range p.trace {
				if ev.on != nil {
					used[ev.on] = true
				}
			}
		}
		// 手順を導けなくても、ユースケースのトリガーそのものは、テストケースに載る。
		if sys := m.Systems[sq.from.Path[0]]; sys != nil {
			triggers := sys.Triggers
			if n := len(sq.from.Path); n > 2 && sys.Screens[sq.from.Path[n-2]] != nil {
				triggers = sys.Screens[sq.from.Path[n-2]].Triggers
			}
			if on, ok := triggers[sq.from.Path[len(sq.from.Path)-1]].(*syntax.On); ok {
				used[on] = true
			}
		}
	}
	var out []UnusedOperation
	add := func(prefix string, triggers map[string]syntax.Item) {
		for _, name := range sortedKeys(triggers) {
			if on, ok := triggers[name].(*syntax.On); ok && m.Actors[on.By] != nil && !used[on] {
				file, line := on.Pos()
				out = append(out, UnusedOperation{prefix + "." + name, file, line})
			}
		}
	}
	for _, sname := range sortedKeys(m.Systems) {
		if !systems[sname] {
			continue
		}
		sys := m.Systems[sname]
		add(sname, sys.Triggers)
		for _, scr := range sortedKeys(sys.Screens) {
			add(sname+"."+scr, sys.Screens[scr].Triggers)
		}
	}
	return out
}

type stepResult struct {
	lines   []stepLine
	back    string // ユースケースのトリガーの時点で、go backが戻る先の画面の文
	ok      bool
	passed  []string // ユースケースのトリガーより前にカバーしたつながり
	choices []stepChoice
	// ユースケースのトリガーをする直前の状態。setupで指されたときに、そのシナリオが終わった状態を求めるのに使う（setupEnd）
	end stepState
	// 導けなかったのが、探索の上限で打ち切ったためなら、その上限（探し尽くしていない）。そうでなければ0
	capped int
	// E2Eテストで、データに合う手順を探し直して、見つからなかったとき（e2eCompute）。上限で打ち切ったなら、その上限。
	// 探す状態が尽きたなら-1。探し直さなかったか、見つかったなら0。載せなかったテストケースの警告の文を選ぶ
	agreeSearch int
	// E2Eテストで、待つのをやめた呼び出しの結果の名前（replayChoices の when が nil の呼び出しの順）。nil なら、成功の結果から、
	// データに合うものを選ぶ。テストケースを、結果の組み合わせごとに分けるときに、テスト仕様書の側が入れる
	cancelPick []string
}

// 画面の操作から始まるscenarioのうち、アプリの起動からの手順を導けないものを、警告する。
// 手順が無いと、テスト仕様書には、ユースケースのトリガーの1行しか載らない。その操作をする状態を、どう作るかが分からない。
func (m *Model) checkSteps() {
	m.deriveAllSteps()
	defer m.checkReplays()
	for _, sq := range m.seqs {
		sys := m.Systems[sq.from.Path[0]]
		if sys == nil || len(sq.from.Path) < 2 {
			continue
		}
		if len(sq.from.Path) == 2 {
			// systemの直下の操作（起動する）。手順が要るのは、アプリのentityの値を、閉じてまた起動する前に作るときだけ。
			if _, ok := sys.Triggers[sq.from.Path[1]].(*syntax.On); !ok {
				continue
			}
		}
		r := m.stepResultOf(sq)
		if r.ok {
			continue
		}
		// caseのbyの誤りをエラーにしたなら、導けないのはその結果。エラーを直せば導けるので、重ねて警告しない
		if _, bad := m.underBadBy(sq.from.Items, sq.scen); bad {
			continue
		}
		// 画面のあるsystemでは、アプリの強制終了を手順に使っても探した（search）
		// 画面を持たないsystemには、起動もアプリも無い。手順は、entityの初期値から探す
		from, ops := "from launching the app ", "no sequence of actor operations"
		if len(sys.Screens) > 0 {
			ops += ", with or without the app being terminated in between,"
		} else {
			from, ops = "", ops+", starting from the first values of the entities,"
		}
		msg := fmt.Sprintf("the steps %sto scenario %q could not be derived. %s was found that reaches the state in which %q starts. the scenario test spec shows only the trigger of the usecase", from, sq.scen.Name, ops, strings.Join(sq.from.Path, "."))
		if r.capped > 0 {
			// 探索の上限で打ち切った。探し尽くしていないので、導けないとは限らない
			msg = fmt.Sprintf("the steps %sto scenario %q could not be derived within the search limit. the search for the state in which %q starts stopped after %d states, so such steps may still exist. the scenario test spec shows only the trigger of the usecase", from, sq.scen.Name, strings.Join(sq.from.Path, "."), r.capped)
		}
		// 起動の操作のシナリオで、exit reset のentityの初期値でない値を求めるなら、起きない。起動は終了のあとに起き、終了すると初期値に戻る
		if needs := entityNeeds(sq, sys); len(sq.from.Path) == 2 && r.capped == 0 && m.trans.launcher[sys.Triggers[sq.from.Path[1]].(*syntax.On)] {
			var texts []string
			for _, en := range needs {
				if en.e.Exit == syntax.ExitReset && !contains(en.values, en.sd.Values[0].Name) {
					texts = append(texts, en.e.Name+"."+en.sd.Name+" is "+strings.Join(en.values, " | "))
				}
			}
			if len(texts) > 0 {
				msg = fmt.Sprintf("scenario %q never happens. it needs %s when %q starts, but %q launches the app, which happens only after the app has ended, and when the app ends, entities with exit reset go back to their first values. the branch of the trigger for it does not run either. write never in that branch and remove the case", sq.scen.Name, strings.Join(texts, " and "), strings.Join(sq.from.Path, "."), strings.Join(sq.from.Path, "."))
				m.notef(sq.scen, "%s", msg)
				continue
			}
		}
		m.notef(sq.scen, "%s", msg)
	}
}

// 全部のscenarioの手順を、並列に求めて、持っておく。scenarioどうしの探索は独立なので、並列数を変えても、結果は変わらない。
// 探索が遅延で作る表（triggerInfos、screenOfState）は、並列に読むので、先に作っておく。
// 同じscenarioのシーケンスが2つあれば、m.seqsで先にあるほうで求める（直列に求めていた頃と同じ）。
func (m *Model) deriveAllSteps() {
	if m.steps == nil {
		m.steps = map[*syntax.Scenario]stepResult{}
	}
	// 手順の探索のキーに入れない画面のstate。並行の処理が読むので、先に作る
	if m.stepIgnore == nil {
		m.stepIgnore = map[*System]map[string]bool{}
		for _, name := range sortedKeys(m.Systems) {
			if ig := m.stepIgnoredStates(m.Systems[name]); ig != nil {
				m.stepIgnore[m.Systems[name]] = ig
			}
		}
	}
	var todo []sequence
	seen := map[*syntax.Scenario]bool{}
	for _, sq := range m.seqs {
		if _, done := m.steps[sq.scen]; done || seen[sq.scen] {
			continue
		}
		seen[sq.scen] = true
		todo = append(todo, sq)
	}
	results := make([]stepResult, len(todo))
	// 起動から探すふつうの探索は、どのシナリオも同じ状態の並びをたどるので、記録を1つ作って使い回す
	logs := newStepLogs()
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j] = m.computeStepsIn(todo[j], nil, logs)
			}
		}()
	}
	for j := range todo {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	if verifyStepLog {
		logs.checkUnchanged()
	}
	if logs.fail != "" {
		panic(logs.fail)
	}
	for j, sq := range todo {
		m.steps[sq.scen] = results[j]
	}
}

// 起動からの手順を導けなかったことを、テスト仕様書とシーケンス図に書く文。
const underivedText = "起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする"

// 画面の操作から始まるscenarioで、起動からの手順を導けなかったか。checkStepsが警告するものと同じ。
func (m *Model) underived(sq sequence) bool {
	if !m.inScope(sq.system) || len(sq.from.Path) < 3 {
		return false
	}
	_, ok := m.stepsOf(sq)
	return !ok
}

// シーケンスの、ユースケースのトリガーに至る手順を返す。
func (m *Model) stepsOf(sq sequence) ([]stepLine, bool) {
	r := m.stepResultOf(sq)
	return r.lines, r.ok
}

func (m *Model) stepResultOf(sq sequence) stepResult {
	if r, ok := m.steps[sq.scen]; ok {
		return r
	}
	r := m.computeSteps(sq)
	if m.steps == nil {
		m.steps = map[*syntax.Scenario]stepResult{}
	}
	m.steps[sq.scen] = r
	return r
}

// 手順を求める。Modelに書き込まない（deriveAllStepsが並列に呼ぶ）。
func (m *Model) computeSteps(sq sequence) stepResult {
	return m.computeStepsWith(sq, nil)
}

// 手順を求める。e2eがあれば、テスト対象のentryが返す結果を、テストケースのサーバーのデータから決める。
func (m *Model) computeStepsWith(sq sequence, e2e *e2eCtx) stepResult {
	return m.computeStepsIn(sq, e2e, nil)
}

// 手順を求める。logsがあれば、起動から探すふつうの探索に、その記録を使う。
func (m *Model) computeStepsIn(sq sequence, e2e *e2eCtx, logs *stepLogs) stepResult {
	lines, back, passed, choices, ok, end := m.deriveSteps(sq, e2e, logs)
	capped := 0
	if !ok {
		capped = end.capped
	}
	// 持っておく状態は、表を共有するフラグを付けておく。あとで並列に写しても、写すときにフラグを書き換えない。
	end = end.clone()
	if !ok {
		back = backUnknown
	}
	return stepResult{lines: lines, back: back, ok: ok, passed: passed, choices: choices, end: end, capped: capped}
}

// ユースケースのトリガーの中のgo backの文を、戻る先の画面の名前で書き直す。経路の出来事を、順に1つずつ渡す。
// 書き直すのは、経路の中の最初のgo backだけ。それより前に、goで別の画面へ遷移していれば、重なりが変わっているので、書き直さない。
// 手順を導けないときと、トリガーがあるsystemを見ていないときも、戻る先が分からないので、そのまま返す。
func (m *Model) backLabel(sq sequence) func(kind, label string) string {
	return m.backLabelOf(sq, m.stepResultOf(sq))
}

// backLabelと同じ。手順は、rで渡したものを使う。
func (m *Model) backLabelOf(sq sequence, r stepResult) func(kind, label string) string {
	back := backUnknown
	if m.inScope(sq.system) {
		back = r.back
	}
	done := false
	return func(kind, label string) string {
		if done || kind != "note" {
			return label
		}
		done = true
		if label != backUnknown {
			return label // goで別の画面へ遷移したか、アプリを終了した
		}
		return back
	}
}

// 手順のうち、ユースケースのトリガーより前の行を返す。2つ目の戻り値は、トリガーの行の文。経路が画面の自分で始める処理から始まるときは""。
// 経路がアクターの操作から始まっていれば、手順の最後の行が、その操作にあたる。
// 画面が自分で始める処理から始まっていれば、手順の全部が、その前に来る。
func (m *Model) priorSteps(sq sequence) ([]stepLine, string, bool) {
	return m.priorStepsOf(sq, m.stepResultOf(sq))
}

// priorStepsと同じ。手順は、rで渡したものを使う。
func (m *Model) priorStepsOf(sq sequence, r stepResult) ([]stepLine, string, bool) {
	steps, ok := r.lines, r.ok
	if !ok || len(steps) == 0 {
		return nil, "", ok
	}
	if tr := sq.path.trace; len(tr) > 0 && tr[0].kind == "call" && m.Actors[tr[0].from] != nil {
		return steps[:len(steps)-1], steps[len(steps)-1].Label, true
	}
	// systemが起こす on のユースケースのトリガー。手順の最後の行が、その on にあたる
	if tr, last := sq.path.trace, steps[len(steps)-1]; len(tr) > 0 && tr[0].kind == "call" && last.On != nil && last.On.By == tr[0].from {
		return steps[:len(steps)-1], last.Label, true
	}
	return steps, "", true
}

func (m *Model) deriveSteps(sq sequence, e2e *e2eCtx, logs *stepLogs) ([]stepLine, string, []string, []stepChoice, bool, stepState) {
	path := sq.from.Path
	sys := m.Systems[path[0]]
	if sys == nil {
		return nil, "", nil, nil, false, stepState{}
	}
	// systemの直下の、アクターの操作。アプリの起動にあたる。それ自体が、手順の1つ目になる。
	if len(path) == 2 {
		on, ok := sys.Triggers[path[1]].(*syntax.On)
		if !ok {
			return nil, "", nil, nil, false, stepState{}
		}
		sp := &stepper{m: m, sys: sys, e2e: e2e, logs: logs}
		// トリガーの経路が、アプリのentityの初期値でない値を読むなら、その値を作ってからアプリを閉じ、また起動する。
		// 画面が無く、その値を取る状態を探して、ユースケースのトリガーをつなぐ。見つからなければ、導けない。
		needs := entityNeeds(sq, sys)
		if e2e != nil && e2e.ent != nil {
			needs = e2e.ent
		}
		initial := stepState{}
		// E2Eテストで、setupで指したシナリオを事前に実行するときは、そのシナリオが終わった状態から始める
		if e2e != nil && e2e.start != nil {
			initial = e2e.start.clone()
		}
		// 起動の操作でなく、画面を積む操作（アプリを使っているときに通知を開く）は、画面を表示している状態で起こす。
		// 画面が1つも無いときの go push は通らないので、画面が無い状態からは探さない。
		// 同じ操作が、別の分岐で go replace か go reset で画面を作るなら（起動していなければ起動する）、画面が無い状態からも探す。
		// どちらの状態になるかは、トリガーの経路が読むアプリのentityの値で決まる
		if push, creates := screenGos(on); push && !sp.launcher(on) {
			// 画面の操作と同じく、画面が自分で始める処理が始まったあとに起こす（2026-12-28。前は、起動の直後の、
			// 読み込みが始まる前の状態から通知を開く手順になり、起動の行の期待結果が読み込み中で終わった）
			inUse := func(s stepState) bool {
				return s.top() != nil && s.wait == nil && sp.settled(s) && entityNeedsMet(needs, s) && e2e.agrees(s)
			}
			goal := inUse
			if creates {
				if initial.top() == nil && initial.wait == nil && entityNeedsMet(needs, initial) && e2e.agrees(initial) {
					return []stepLine{sp.act(on, false)}, backUnknown, nil, nil, true, initial
				}
				goal = func(s stepState) bool {
					return inUse(s) || s.top() == nil && (s.exited || s.headless) && s.wait == nil && entityNeedsMet(needs, s) && e2e.agrees(s)
				}
			}
			if e2e != nil && e2e.start != nil && inUse(initial) {
				return []stepLine{sp.act(on, false)}, backUnknown, nil, nil, true, initial
			}
			st, found := sp.search(goal)
			if !found {
				return nil, "", nil, nil, false, stepState{capped: sp.capped}
			}
			l := sp.act(on, false)
			if m.wantsScreens() {
				l.at = &lineScreen{stack: st.stack}
			}
			return st.lines.add(l).slice(), backUnknown, st.passed, st.choices, true, st
		}
		// setupが終わった状態で、アプリが画面を表示していれば、先に閉じる
		if entityNeedsMet(needs, initial) && (initial.wait == nil || len(sys.Screens) == 0) && (initial.top() == nil || len(sys.Screens) == 0) && e2e.agrees(initial) {
			return []stepLine{sp.act(on, false)}, backUnknown, nil, nil, true, initial
		}
		screenless := len(sys.Screens) == 0
		// 画面が無く、呼び出しを待っていない状態を探す（go exit で閉じたあと、強制終了のあと、画面を作らない直下の操作のあと）。
		// 画面を持たないsystemは、閉じない。entityの初期値から、systemの直下の操作を並べて、その値を取る状態を探す。
		// 画面を持たないsystemでは、応答を待つあいだにも操作できる（画面のあるsystemの、画面の操作と同じ）。そのときの行は
		// 「応答が届く前に、…」
		st, found := sp.search(func(s stepState) bool {
			return s.top() == nil && (s.exited || s.headless || screenless) && (s.wait == nil || screenless) && entityNeedsMet(needs, s) && e2e.agrees(s)
		})
		if !found {
			return nil, "", nil, nil, false, stepState{capped: sp.capped}
		}
		return st.lines.add(sp.act(on, st.wait != nil)).slice(), backUnknown, st.passed, st.choices, true, st
	}
	if len(path) < 3 {
		return nil, "", nil, nil, false, stepState{}
	}
	g := m.stepGoalOf(sq, sys)
	if e2e != nil && e2e.ent != nil {
		g.ent = e2e.ent
	}
	return m.stepsTo(path, g.need, g.ent, g.ret, backsFirst(sq.path.trace), e2e, logs)
}

// 画面の操作から始まるシナリオの、手順の探索が、goal で求めるもの。トリガーがある画面のstateの値（キーはstateの名前）と、
// アプリのentityのstateの値と、別の画面から戻る経路の、離れたときの値。E2Eテストとして実行可能かの判定（e2ecannot.go）と、キーから外すstateの
// 判定（stepkey.go）も、ここから読む。
type stepGoal struct {
	need map[string][]string
	ent  []entityNeed
	ret  *returnNeed
}

func (m *Model) stepGoalOf(sq sequence, sys *System) stepGoal {
	path := sq.from.Path
	items := sq.usecase.Items
	if sq.from.HasBlock {
		items = sq.from.Items
	}
	scr := sys.Screens[path[len(path)-2]]
	need, ok := stepNeeds(items, sq.scen, scr)
	if !ok {
		need = map[string][]string{}
	}
	// caseを書いていなくても、経路が通るのは、ユースケースのトリガーが受け付ける値から始めたときだけ。
	// whenの条件と、neverで外した値は、経路の事前条件のデータに現れている。両方あれば、両方に入っている値だけを残す。
	for state, values := range originNeeds(sq, sys, scr) {
		if prev, has := need[state]; has {
			var both []string
			for _, v := range values {
				if contains(prev, v) {
					both = append(both, v)
				}
			}
			values = both
		}
		need[state] = values
	}
	return stepGoal{need: need, ent: entityNeeds(sq, sys), ret: m.returnNeedOf(sys, items, sq.scen)}
}

// 別の画面から戻る経路のcase（case 画面.state is 値）が求める、1つ下の画面の、離れたときの値。
type returnNeed struct {
	screen, state string
	values        []string
	by            string // 離れる操作。画面まで含めて書いたもの（trigPath）。caseにbyが無ければ""（stepsTo が、離れる操作が1つなら、それにする）
}

// 画面fが、別の画面から戻る経路の離れた操作で離れたか。byが無ければ（離れる操作を決めていなければ）、どれでもよい。
func (sp *stepper) leftByOK(ret *returnNeed, f stepFrame) bool {
	return ret.by == "" || f.leftBy == ret.by
}

// scenarioに至るまでのcaseのうち、別の画面から戻る経路のものを返す。無ければnil。
// 別の画面から戻る経路のcaseは「画面.state」。「system.呼び出し」のcaseも2つの部分から成るので、画面の名前で見分ける。
// 見分けないと、離れて戻るcaseの中に書いた呼び出しの結果のcaseを、離れたときのテスト条件と取り違え、
// 離れたときの値を問わない手順（読み込みを終えてから離れる）を導いていた。
func (m *Model) returnNeedOf(sys *System, items []syntax.Item, scen *syntax.Scenario) *returnNeed {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Scenario:
			if it == scen {
				return &returnNeed{}
			}
		case *syntax.Case:
			r := m.returnNeedOf(sys, it.Items, scen)
			if r == nil {
				continue
			}
			if a := it.Cond; r.screen == "" && m.returnCases()[it] != nil && sys.Screens[a.Path[0]] == m.returnCases()[it] {
				r.screen, r.state, r.values = a.Path[0], a.Path[1], a.Values
				if len(it.By) > 0 {
					r.by = byPath(it)
				}
			}
			return r
		}
	}
	return nil
}

// scenarioに流れ込む経路の、事前条件のデータから、画面のstateごとに、始まりの時点で取っている必要のある値を求める。
// 経路が複数あれば、どれかの経路が通る値を全部残す。どの値から始めても通るstateは、絞らないので返さない。
// 対象は、ユースケースのトリガーがあるscreenと、その外側のscreenのstate。キーは、stateの名前。
func originNeeds(sq sequence, sys *System, scr *Screen) map[string][]string {
	if scr == nil || len(sq.all) == 0 {
		return nil
	}
	// 経路のキーは、screenのstateでは名前だけなので、stateの定義で、どのscreenのものかを確認する。
	owned := map[*syntax.State]string{}
	for _, s := range sys.chain(scr) {
		for name, st := range s.States {
			if _, dup := owned[st]; !dup {
				owned[st] = name
			}
		}
	}
	sets := map[*syntax.State]map[int]bool{}
	open := map[*syntax.State]bool{} // どれかの経路で、事前条件のデータを問わないstate
	var order []*syntax.State
	for _, p := range sq.all {
		seen := map[*syntax.State]bool{}
		for key, set := range p.origin {
			v := p.vars[key]
			if v == nil || v.many || v.prefix != "" {
				continue
			}
			if _, ok := owned[v.st]; !ok {
				continue
			}
			seen[v.st] = true
			if sets[v.st] == nil {
				sets[v.st] = map[int]bool{}
				order = append(order, v.st)
			}
			for i := range set {
				sets[v.st][i] = true
			}
		}
		// 経路が事前条件のデータを読んでいないstateは、どの値から始めても、その経路が通る。
		for st := range owned {
			if !seen[st] {
				open[st] = true
			}
		}
	}
	out := map[string][]string{}
	for _, st := range order {
		set := sets[st]
		if open[st] || set[absent] || len(set) >= len(st.Values) {
			continue
		}
		var values []string
		for i, v := range st.Values {
			if set[i] {
				values = append(values, v.Name)
			}
		}
		out[owned[st]] = values
	}
	return out
}

// 探索の待ち行列。手順の短いものから取り出す。
type queuedStep struct {
	s   stepState
	key string
	seq int
}

type stepQueue struct {
	items []queuedStep
	seq   int
}

func (q *stepQueue) Len() int { return len(q.items) }
func (q *stepQueue) Less(i, j int) bool {
	a, b := q.items[i], q.items[j]
	if a.s.sys != b.s.sys {
		return a.s.sys < b.s.sys
	}
	if a.s.acts != b.s.acts {
		return a.s.acts < b.s.acts
	}
	// 応答を待ってから操作する手順を、待たずに操作する手順より、先に選ぶ。失敗の数より先に比べる。
	// 待たずに操作する手順は、それでしか作れない状態（離れて戻る、cancel）のためのもの。待って作れるなら、待つ。
	// 前は失敗の数を先に比べたので、読み込みの応答に失敗が混ざる手順より、読み込み中のまま次の操作をする手順が選ばれ、
	// 手順の行の期待結果が「読み込み中と表示される」で切れた（マイページのタブを押す、の15行のうち2行）。
	if a.s.races != b.s.races {
		return a.s.races < b.s.races
	}
	if a.s.fails != b.s.fails {
		return a.s.fails < b.s.fails
	}
	return a.seq < b.seq
}
func (q *stepQueue) Swap(i, j int) { q.items[i], q.items[j] = q.items[j], q.items[i] }
func (q *stepQueue) Push(x any)    { q.items = append(q.items, x.(queuedStep)) }
func (q *stepQueue) Pop() any {
	last := q.items[len(q.items)-1]
	q.items = q.items[:len(q.items)-1]
	return last
}

// go push で離れる画面のstateを、leave to の先の値にする。go back で戻ったときには、その値になっている。
func (sp *stepper) leaveTop(f *stepFrame) {
	if f == nil {
		return
	}
	f.mut()
	f.left = make(map[string]string, len(f.vals))
	for k, v := range f.vals {
		f.left[k] = v
	}
	f.leftBy = sp.acting
	for _, key := range sortedKeys(f.vals) {
		parts := strings.SplitN(key, "\x00", 2)
		scr := sp.sys.Screens[parts[0]]
		if scr == nil || len(parts) < 2 {
			continue
		}
		sd := scr.States[parts[1]]
		cur, ok := f.vals[key]
		if sd == nil || !ok {
			continue
		}
		idx := valueIndex(sd, cur)
		dst, to := sp.m.trans.leaveDest(sd, idx)
		dkey := key
		if dst != sd {
			// 外側のstateを指す leave to。外側のstateの値を変え、中のstateを無くす
			dkey = valKey(parts[0], dst.Name)
			if owner := sp.screenOfState(dst); owner != "" {
				dkey = valKey(owner, dst.Name)
			}
			dcur, ok := f.vals[dkey]
			if !ok {
				continue
			}
			sd, cur, idx = dst, dcur, valueIndex(dst, dcur)
		}
		if to != idx && to != absent {
			sp.nested(f, sd, cur, false)
			f.mut()
			f.vals[dkey] = sd.Values[to].Name
			sp.nested(f, sd, sd.Values[to].Name, true)
		}
	}
}

// 戻った画面の、離れたときから leave to で変わった値の show。経路の検査（returnCase）が、戻ったときに書くものと同じ。
func (sp *stepper) leftShows(f *stepFrame) []shownText {
	if f == nil || f.left == nil {
		return nil
	}
	var out []shownText
	for _, key := range sortedKeys(f.vals) {
		if f.vals[key] == f.left[key] {
			continue
		}
		parts := strings.SplitN(key, "\x00", 2)
		scr := sp.sys.Screens[parts[0]]
		if scr == nil || len(parts) < 2 || scr.States[parts[1]] == nil {
			continue
		}
		sd := scr.States[parts[1]]
		if idx := valueIndex(sd, f.vals[key]); idx != absent {
			for _, x := range sd.Values[idx].Items {
				if sh, ok := x.(*syntax.Show); ok {
					out = append(out, shownText{sh.Text, sd})
				}
			}
		}
	}
	return out
}

// 画面を、文書に出す言い方にする。説明があれば、説明。
func screenText(sys *System, name string) string {
	if scr := sys.Screens[name]; scr != nil && scr.Def != nil {
		if text := describeIn(scr.Def.Items); text != "" {
			return text
		}
	}
	return "画面「" + name + "」"
}

// stateを持つscreenの名前を返す。
func (sp *stepper) screenOfState(st *syntax.State) string {
	if scr := sp.m.screenOfState(sp.sys, st); scr != nil {
		return scr.Def.Name
	}
	return ""
}

// entityのstateの、いまの値。持っていなければ、初期値（最初に書いた値）。
func (s stepState) ent(e *syntax.Entity, sd *syntax.State) string {
	if v, ok := s.ents[entKey(e, sd.Name)]; ok {
		return v
	}
	return initialEnt(sd)
}

// entityのstateの初期値。始めから存在するレコードの存在は、「存在する」。
func initialEnt(sd *syntax.State) string {
	if sd.Kind == alwaysExistsKind {
		return sd.Values[1].Name
	}
	return sd.Values[0].Name
}

// entityのstateを変える。初期値に戻したら、持たない（同じ状態が、同じキーになるように）。
func (s *stepState) setEnt(e *syntax.Entity, sd *syntax.State, v string) {
	k := entKey(e, sd.Name)
	ents := make(map[string]string, len(s.ents)+1)
	for x, y := range s.ents {
		ents[x] = y
	}
	if v == initialEnt(sd) {
		delete(ents, k)
	} else {
		ents[k] = v
	}
	s.ents = ents
}

// entityのstateを、curからtoへ変える。値が変わったら、前の値の中のstateを捨てる（入る値の中のstateは初期値から）。
// move … to 値 { 中 = 値 } の中のstateは、フロー解析と同じく、値が変わらないmoveでも入れる。
func (s *stepState) moveEnt(t *transDecls, e *syntax.Entity, sd *syntax.State, cur, to string, inits []syntax.Init) {
	from, idx := valueIndex(sd, cur), valueIndex(sd, to)
	if idx == absent {
		s.setEnt(e, sd, to)
		return
	}
	changeValue(t, entStore{s, e}, sd, from, idx, inits, nil)
}

// 手順の探索の、アプリのentityの値の置き場。初期値の値は持たない（setEnt）。
type entStore struct {
	s *stepState
	e *syntax.Entity
}

func (x entStore) value(st *syntax.State) (int, bool) {
	v, ok := x.s.ents[entKey(x.e, st.Name)]
	if !ok {
		return 0, false
	}
	return valueIndex(st, v), true
}

func (x entStore) set(st *syntax.State, v int) { x.s.setEnt(x.e, st, st.Values[v].Name) }

func (x entStore) drop(st *syntax.State) {
	if _, has := x.s.ents[entKey(x.e, st.Name)]; has {
		x.s.setEnt(x.e, st, st.Values[0].Name)
	}
}

func (entStore) keepsInitial() bool { return false }

// 「given.state」が指す、画面を持つsystemのentityのstate（値の中のstateも含む）。指していなければ、nil。
func (sp *stepper) entState(sc scope, path []string) (*syntax.Entity, *syntax.State) {
	e := sc.givens[path[0]]
	if e == nil || sp.sys.Entities[e.Name] != e {
		return nil, nil
	}
	if sd := findState(e.Items, path[1]); sd != nil && len(sd.Values) > 0 {
		return e, sd
	}
	return nil, nil
}

// スコープに、画面（と外側の画面）のgivenと、本体に書いたgivenを足す。このsystemのentityを指すものだけ。
// fresh の文が指す given の entity。手順の探索のスコープは、自分の system の entity の given しか持たないので、
// ほかの system の entity（サーバーのレコード）の given は、画面の given の型から引く。
func (sp *stepper) freshEntity(sc scope, name string) *syntax.Entity {
	if e := sc.givens[name]; e != nil {
		return e
	}
	for _, scr := range sc.sys.chain(sc.screen) {
		for _, gv := range scr.Givens {
			if gv.Name == name {
				e, _ := sp.m.givenEntity(gv, sc)
				return e
			}
		}
	}
	return nil
}

func (sp *stepper) withGivens(sc scope, body []syntax.Item) scope {
	g := map[string]*syntax.Entity{}
	for k, v := range sc.givens {
		g[k] = v
	}
	add := func(gv *syntax.Given) {
		if len(gv.Type) == 1 && g[gv.Name] == nil {
			if e := sp.sys.Entities[gv.Type[0]]; e != nil {
				g[gv.Name] = e
			}
		}
	}
	for _, scr := range sc.sys.chain(sc.screen) {
		// 画面の引数も、画面のgivenと同じに読む（screenScope と同じ）
		if scr.Def != nil {
			for _, prm := range scr.Def.Params {
				if len(prm.Type) == 1 && g[prm.Name] == nil {
					if e := sp.sys.Entities[prm.Type[0]]; e != nil {
						g[prm.Name] = e
					}
				}
			}
		}
		for _, gv := range scr.Givens {
			add(gv)
		}
	}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Given:
				add(it)
			case *syntax.When:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			case *syntax.Call:
				walk(it.Body)
			}
		}
	}
	walk(body)
	sc.givens = g
	return sc
}

// トリガーの経路が、事前条件のデータを読む、画面を持つsystemのentityのstateと、取っている必要のある値。
type entityNeed struct {
	e      *syntax.Entity
	sd     *syntax.State
	values []string
}

// scenarioに流れ込む経路の、事前条件のデータから、画面を持つsystemのentityのstateごとに、取っている必要のある値を求める。
// originNeedsと同じ決め方。どの値から始めても通るstateは返さない。
func entityNeeds(sq sequence, sys *System) []entityNeed {
	return entityNeedsOf(sq.all, sys)
}

// entityNeedsと同じ。経路の並びを渡す。テストケース1つの経路だけを渡せば、そのテストケースが要る値。
func entityNeedsOf(paths []keptPath, sys *System) []entityNeed {
	owner := map[*syntax.State]*syntax.Entity{}
	var walk func(e *syntax.Entity, items []syntax.Item)
	walk = func(e *syntax.Entity, items []syntax.Item) {
		for _, it := range items {
			if sd, ok := it.(*syntax.State); ok {
				owner[sd] = e
				for _, v := range sd.Values {
					walk(e, v.Items)
				}
			}
		}
	}
	for _, e := range sys.Entities {
		walk(e, e.Items)
	}
	if len(owner) == 0 || len(paths) == 0 {
		return nil
	}
	sets := map[*syntax.State]map[int]bool{}
	open := map[*syntax.State]bool{}
	var order []*syntax.State
	for _, p := range paths {
		seen := map[*syntax.State]bool{}
		for key, set := range p.origin {
			v := p.vars[key]
			if v == nil || v.many || v.prefix == "" || owner[v.st] == nil {
				continue
			}
			seen[v.st] = true
			if sets[v.st] == nil {
				sets[v.st] = map[int]bool{}
				order = append(order, v.st)
			}
			for i := range set {
				sets[v.st][i] = true
			}
		}
		for st := range owner {
			if !seen[st] {
				open[st] = true
			}
		}
	}
	var out []entityNeed
	for _, st := range order {
		set := sets[st]
		if open[st] || set[absent] || len(set) >= len(st.Values) {
			continue
		}
		var values []string
		for i, v := range st.Values {
			if set[i] {
				values = append(values, v.Name)
			}
		}
		out = append(out, entityNeed{owner[st], st, values})
	}
	return out
}

// 状態が、トリガーの経路が読むアプリのentityの値を、全部取っているか。
func entityNeedsMet(needs []entityNeed, s stepState) bool {
	for _, en := range needs {
		if !contains(en.values, s.ent(en.e, en.sd)) {
			return false
		}
	}
	return true
}

// systemに、到達するgo exitがあるか。
func (m *Model) hasExit(sys *System) bool {
	for nav := range m.flow.navs {
		if nav.sys == sys && nav.stmt.To == "exit" {
			return true
		}
	}
	return false
}

// entityの exit keep / exit reset を検査する（2026-12-24）。
// go exit がある system の、stateを持つentityには、閉じたあとにstateが残るかを書かせる。furumoは、残るとも、消えるとも読まない。
// 画面を持たない system（サーバー）は閉じないので、書けない。go exit が無い system に書いてあっても、エラーにしない
// （あとで閉じる操作を足すことがある）。画面のstateは、閉じると画面ごと無くなるので、書かせない。
func (m *Model) checkExits() {
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		exit := m.hasExit(sys)
		// 起動の操作があれば、アプリは、furumospecに書いた操作によらずに終了し、そのあとで起動しうる（2026-12-26）
		launcher := ""
		for _, tn := range sortedKeys(sys.Triggers) {
			if on, ok := sys.Triggers[tn].(*syntax.On); ok && m.trans.launcher[on] && launcher == "" {
				launcher = on.Name
			}
		}
		why := fmt.Sprintf("system %q has go exit", name)
		if !exit {
			why = fmt.Sprintf("system %q has operation %q that launches the app, and the app can end at any time, without an operation in the furumospec", name, launcher)
		}
		for _, en := range sortedKeys(sys.Entities) {
			e := sys.Entities[en]
			switch {
			case e.Exit != "" && len(sys.Screens) == 0:
				m.errf(e, "entity %q has exit %s, but system %q has no screen, so it is never closed. remove exit %s", e.Name, e.Exit, name, e.Exit)
			case e.Exit == "" && (exit || launcher != "") && entityHasState(e):
				m.errf(e, "entity %q needs exit %s or exit %s after its name, because %s. write exit %s if its states stay as they were when the app ends, or exit %s if they go back to their first values",
					e.Name, syntax.ExitKeep, syntax.ExitReset, why, syntax.ExitKeep, syntax.ExitReset)
			}
		}
	}
}

func entityHasState(e *syntax.Entity) bool {
	for _, it := range e.Items {
		if _, ok := it.(*syntax.State); ok {
			return true
		}
	}
	return false
}

// go exit でアプリを閉じたとき、exit reset のentityのstateを初期値に戻す。
func (sp *stepper) closeApp(st *stepState) {
	if len(st.ents) == 0 {
		return
	}
	ents := map[string]string{}
	for k, v := range st.ents {
		name, _, _ := strings.Cut(k, ".")
		if e := sp.sys.Entities[name]; e != nil && e.Exit == syntax.ExitReset {
			continue
		}
		ents[k] = v
	}
	st.ents = ents
}

// systemの直下の操作を、画面がある途中に起こすとき、それが起動の操作なら、アプリを終了させてから起こしたものとして読む。
// systemの直下の on は、どのノードからでも起きる。アプリは、どの状態からでも終了しうる（環境が起こす出来事）。起動の操作は、終了している状態から起きる。画面があるときの起動の操作は、先に終了したものとして読む
// （docs/vocabulary.md）。終了させるので、画面の重なりと、待っている呼び出しは無くなり、exit reset の entity は
// 初期値に戻る。前は、重なりを残したまま、いちばん上の画面だけを go replace で替えていたので、別の画面から戻る経路の手順が、
// アプリを閉じているときの操作（通知から起動する）のあとに、下の画面へ戻っていた。
// furumoは、閉じる操作を手順に足さない（go exit で閉じたあとの起動と同じ）。
func (sp *stepper) relaunch(on *syntax.On, st *stepState) {
	if len(st.stack) == 0 || !sp.launcher(on) {
		return
	}
	sp.abandon(st)
	st.stack, st.exited = nil, false
	sp.closeApp(st)
}

// systemの直下の操作が、起動の操作か。本体が go push で画面を積まず、go replace か go reset で画面を作るもの。
// go push は、画面がある途中にだけ行える（プッシュ通知を開く、など）。閉じる操作（go exit）は、起動の操作ではない。
func (sp *stepper) launcher(on *syntax.On) bool { return sp.m.trans.launcher[on] }

// systemの直下の操作が、アプリを閉じるものか。本体の経路が、全部 go exit で終わる（画面が無くなる）もの。
// 閉じる操作は、アプリを開いているときだけ行える。開いていないときの起動の操作とは、読み分ける（2026-12-24）。
func (sp *stepper) closes(on *syntax.On) bool { return sp.m.trans.closer[on] }

// 画面が表示された時点で見えるもの（initialShows と同じ順）。stateの値は、frameにある値（隠れていた画面なら残した値）。
// frameに無ければ初期値。
// 値vの中のstateが、条件（{ 取消状態 is 取消中 }）に合うか。中の中も。
func (sp *stepper) condsHold(f *stepFrame, owner string, v *syntax.Value, conds []syntax.NestCond) bool {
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
		cur := f.vals[valKey(owner, inner.Name)]
		if !contains(c.Values, cur) {
			return false
		}
		if len(c.Inner) > 0 {
			if i := valueIndex(inner, cur); i != absent && !sp.condsHold(f, owner, inner.Values[i], c.Inner) {
				return false
			}
		}
	}
	return true
}

// 値の中のstate sdと同じ親の値の中にある、ほかのstateの、いまの値の show。さらに中のstateも、いまの値で、定義の順にたどる。
func (sp *stepper) siblingShows(f *stepFrame, owner string, sd *syntax.State) []shownText {
	sl, ok := sp.m.nest[sd]
	if !ok {
		return nil
	}
	var out []shownText
	var inside func(val *syntax.Value, skip *syntax.State)
	inside = func(val *syntax.Value, skip *syntax.State) {
		for _, x := range val.Items {
			inner, ok := x.(*syntax.State)
			if !ok || inner == skip || len(inner.Values) == 0 {
				continue
			}
			idx := valueIndex(inner, f.vals[valKey(owner, inner.Name)])
			if idx == absent {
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
		inside(sl.State.Values[i], sd)
	}
	return out
}

func (sp *stepper) currentShows(f *stepFrame, name string) []shownText {
	var out []shownText
	var walk func(name string, depth int)
	walk = func(name string, depth int) {
		scr := sp.sys.Screens[name]
		if scr == nil || scr.Def == nil || depth > len(sp.sys.Screens) {
			return
		}
		for _, t := range screenShows(sp.sys, name) {
			out = append(out, shownText{t, nil})
		}
		// 値の中のstateの、いまの値の show も、中の中までたどる。前は1レベル目の値だけを見て、値の中のstateに show を
		// 移した画面（検索の 商品の有無）で、戻ったときの期待結果から、その show が消えた（2026-12-28）
		var state func(st *syntax.State)
		state = func(st *syntax.State) {
			if len(st.Values) == 0 {
				return
			}
			idx := 0
			if f != nil {
				if i := valueIndex(st, f.vals[valKey(name, st.Name)]); i != absent {
					idx = i
				}
			}
			for _, x := range st.Values[idx].Items {
				switch x := x.(type) {
				case *syntax.Show:
					out = append(out, shownText{x.Text, st})
				case *syntax.Screen:
					walk(x.Name, depth+1)
				case *syntax.State:
					state(x)
				}
			}
		}
		for _, it := range scr.Def.Items {
			if st, ok := it.(*syntax.State); ok {
				state(st)
			}
		}
	}
	walk(name, 0)
	return out
}

// 経路が、最初の画面遷移として、画面を書かない go back で戻るか。期待結果の戻る先を、手順の画面の重なりから書き直す場合（backLabelOf）と同じ。
func backsFirst(trace []traceEvent) bool {
	for _, ev := range trace {
		if ev.kind == "note" {
			return ev.label == backUnknown
		}
	}
	return false
}

// 待つのをやめた呼び出しの、呼び出し先が処理を終えうる結果。成功の結果を先に、書いた順に並べる。
func cancelOthers(whens []*syntax.When) []*syntax.When {
	var out []*syntax.When
	for _, fail := range []bool{false, true} {
		for _, wn := range whens {
			if wn.Outcome != "cancel" && (wn.Outcome == "fail") == fail {
				out = append(out, wn)
			}
		}
	}
	return out
}

// 呼び出しの結果の条件の行に、呼び出しをした行と、受け取った行の番号を付ける。写してから付ける（呼び出し元の並びを書き換えない）。
func timedNotes(notes []stepLine, issued, recv int) []stepLine {
	out := make([]stepLine, len(notes))
	for i, l := range notes {
		l.Issued, l.Recv = issued, recv
		out[i] = l
	}
	return out
}

// 待っている呼び出しを、結果を受け取らずに無くす（cancel の文、画面を離れた、画面が隠れた、アプリを終了した）。
// 待つのをやめても、呼び出し先のテスト対象の entry は、処理を最後まで行う。E2Eテストでは、そのデータの変化を
// あとの手順に重ねる（2026-12-27）。探索の中では、成功の結果から、書いた順に、データに合う1つを選ぶ。どの結果で終えたかの
// 組み合わせごとのテストケースは、テスト仕様書の側が分ける（cancelVariants）。
func (sp *stepper) abandon(st *stepState) {
	w := st.wait
	st.wait = nil
	// 待つのをやめた呼び出しを囲む tx の、中の遷移を戻す（状態のグラフの dropDoneTx と同じ。待ちが無くなった tx は取り消す）
	for len(st.txs) > 0 {
		sp.txUndo(st, st.txs[len(st.txs)-1].item)
		st.txs = st.txs[: len(st.txs)-1 : len(st.txs)-1]
	}
	// データを変えない呼び出し（読み込み）は、待つのをやめても、あとの手順にもテストケースにも関わらない。記録しない
	if w == nil || !sp.m.entryCall(w.call) || !sp.m.callWrites(w.call) {
		return
	}
	ch := stepChoice{call: w.call, at: st.lines.len(), passed: len(st.passed), row: st.acts, issued: w.row, others: cancelOthers(w.whens)}
	if sp.e2e != nil {
		st.srv = mergeWrites(st.srv, sp.e2e.at(st.srv).cancelWrites(ch))
	}
	st.choices = append(st.choices[:len(st.choices):len(st.choices)], ch)
}

// tx が始まる時点の、本体に書いた move の対象の値を写す。入れ子の tx の move も含める（状態のグラフの txKeys と同じ）。
// 画面の値は、いまアクティブな画面のもの（move を読むときと同じ）。many の state は写さない。
func (sp *stepper) txSave(st stepState, body []syntax.Item, sc scope, item *syntax.Tx) stepTx {
	tx := stepTx{item: item}
	seen := map[string]bool{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if len(it.Target) == 2 {
					if ent, sd := sp.entState(sc, it.Target); sd != nil && !seen[entKey(ent, sd.Name)] {
						seen[entKey(ent, sd.Name)] = true
						tx.saved = append(tx.saved, txSaved{ent: ent, sd: sd, frame: -1, key: entKey(ent, sd.Name), value: st.ent(ent, sd)})
					}
					continue
				}
				top := st.top()
				if top == nil || len(it.Target) != 1 {
					continue
				}
				owner, ok := sp.owner(top, sc, it.Target[0])
				if !ok {
					continue
				}
				key := valKey(owner, it.Target[0])
				if seen[key] {
					continue
				}
				seen[key] = true
				tx.saved = append(tx.saved, txSaved{sd: sp.sys.Screens[owner].States[it.Target[0]], frame: len(st.stack) - 1, scr: top.scr, key: key, value: top.vals[key]})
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
	return tx
}

// tx の中の遷移を戻す。item より内側の tx（あとに始まったもの）も、内から戻す。画面の値は、その画面がまだ同じ位置にあるときだけ戻す。
func (sp *stepper) txUndo(st *stepState, item *syntax.Tx) {
	at := -1
	for i := len(st.txs) - 1; i >= 0; i-- {
		if st.txs[i].item == item {
			at = i
			break
		}
	}
	if at < 0 {
		return
	}
	copied := false
	for i := len(st.txs) - 1; i >= at; i-- {
		for _, v := range st.txs[i].saved {
			if v.ent != nil {
				if st.ent(v.ent, v.sd) != v.value {
					st.setEnt(v.ent, v.sd, v.value)
				}
				continue
			}
			if v.frame < 0 || v.frame >= len(st.stack) || st.stack[v.frame].scr != v.scr {
				continue
			}
			if !copied {
				// 画面の重なりを写す（表は共有し、書く前に mut で写す）。写す前の状態と、並びを共有しない
				*st = st.clone()
				copied = true
			}
			f := &st.stack[v.frame]
			cur := f.vals[v.key]
			if cur == v.value {
				continue
			}
			if v.sd != nil {
				sp.nested(f, v.sd, cur, false)
			}
			f.mut()
			if v.value == "" {
				delete(f.vals, v.key)
			} else {
				f.vals[v.key] = v.value
			}
			if v.sd != nil {
				sp.nested(f, v.sd, v.value, true)
			}
		}
	}
	st.txs = st.txs[: at+1 : at+1]
}

// item の tx を、読んでいる途中の並びから外す（その内側も）。並びは写してから縮める。
func txDrop(txs []stepTx, item *syntax.Tx) []stepTx {
	for i := len(txs) - 1; i >= 0; i-- {
		if txs[i].item == item {
			return txs[:i:i]
		}
	}
	return txs
}
