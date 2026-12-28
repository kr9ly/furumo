package model

import (
	"fmt"
	"sync/atomic"

	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテストのテストケースを、手順を探す前に「E2Eテストとして実行不可能」と判定する。
//
// E2Eテストの手順の探索は、テスト対象のentryの呼び出しの結果を、テストケースのサーバーのデータから選べるものに絞る（e2eCtx.resolve）。
// goal が求める画面のstateの値が、選べない結果の分岐の中でしか作れないなら、探し尽くしても goal に到達しない。
// 探索は、そういうテストケースで、上限まで状態をたどって打ち切っていた。ここでは、それを探す前に判定する。
//
// 判定のしかた。
//  1. 選べる記録の範囲を広げる。テストケースの記録から始め、アプリが呼ぶentryの経路のうち、いまの範囲に合うものが
//     書く値（とexternalの値）を足す。足すものが無くなるまで繰り返す。探索が手順の中で選べる経路は、その時点の記録
//     （e2eCtx.at が重ねたもの）に合うものだけで、その記録は、この範囲の中に入る
//  2. goal が求める画面のstateの値を、手順の探索と同じところ（stepGoalOf）から取る。ユースケースのトリガーの画面のcaseの値と、
//     別の画面から戻る経路の、離れたときの値（leave to でその値になる値も含める）
//  3. 求める値ごとに、作れるかを見る。stateごとに、作れる値の集合を不動点で求める。初期値から始め、作れない結果の
//     分岐（範囲に合う経路が1本も無いentryの結果を受け取るwhen）の外にあるmoveのうち、遷移元が無いか、遷移元のどれかが
//     作れるものの遷移先を足す。前は遷移元を見ず、取り消しの確認の画面のように、アクターの操作で作る値でも、その
//     遷移元（支払い待ち、発送前）が選べない結果の中でしか作れないものを、作れるとしていた（2026-12-25）
//     moveを囲むwhenが、ほかのstateの、作れない値だけを見るなら、そのmoveは数えない。値の中のstateの初期値は、親の値に
//     入るmove（中のstateを決めないもの）か leave to があるときだけ作れる。前はどちらも見ず、画面のstateを値の中のstateで
//     分けた形（取消状態 を 注文の状況 が 支払い待ち か 発送前 のときだけ 取消確認中 にする）で、作れない値を作れるとして、
//     探索を上限まで回していた（2026-12-28）
//  4. あるstateについて、求める値が1つも作れなければ、E2Eテストとして実行不可能
//
// 誤らない側に倒す。次の場合は判定せず、探索に任せる（作れるものとする）。
//   - setupで指したシナリオの続きから探すテストケース（始まりの状態に、もう値がある）
//   - systemの直下の操作から始まるシナリオ
//   - アプリのentityのstateについての要求
//   - 求める値が、値の中にないstateの初期値のもの。値の中に入れ子のscreenか入れ子のstateを持つstate（goで値が変わる）。leave to で求める値になる値
//   - processとpolicyの中のmove。呼び出し元の分岐を見ずに、作れるものとして数える
//   - stateの名前を、画面から解決できないmove
//
// 判定で実行不可能だとしたものは、探索で見つからなかったもの（打ち切りではない）として扱う。上限を外して探しても、
// 見つからない。検証のモード（VerifyE2ECannot）は、判定したテストケースも探し、見つからないことを検証する。
func (m *Model) e2eCannot(sq sequence, e *e2eCtx) bool {
	if e.start != nil {
		return false
	}
	path := sq.from.Path
	sys := m.Systems[path[0]]
	if sys == nil || len(path) < 3 {
		return false
	}
	scr := sys.Screens[path[len(path)-2]]
	if scr == nil {
		return false
	}
	c := &e2eReach{m: m, sys: sys, wide: m.widenOrigin(sys, e)}
	if !c.screenMade(scr) {
		return true
	}
	g := m.stepGoalOf(sq, sys)
	type want struct {
		st     *syntax.State
		values []string
	}
	var wants []want
	for _, name := range sortedKeys(g.need) {
		for _, s := range sys.chain(scr) {
			if s.Def != nil && s.States[name] != nil {
				wants = append(wants, want{s.States[name], g.need[name]})
				break
			}
		}
	}
	if r := g.ret; r != nil && r.screen != "" {
		if rs := sys.Screens[r.screen]; rs != nil && rs.States[r.state] != nil {
			st := rs.States[r.state]
			values := append([]string(nil), r.values...)
			for _, v := range st.Values {
				for _, it := range v.Items {
					if lt, ok := it.(*syntax.LeaveTo); ok && lt.State == "" && contains(r.values, lt.To) && !contains(values, v.Name) {
						values = append(values, v.Name)
					}
				}
				// 値の中の値の leave to が、このstateの値を指す（leave to 状態: 値）。中がその値のときに、この値で離れた経路
				if !contains(values, v.Name) && c.m.leavesInto(v, st, r.values) {
					values = append(values, v.Name)
				}
			}
			wants = append(wants, want{st, values})
		}
	}
	if len(wants) == 0 {
		return false
	}
	for _, w := range wants {
		made := false
		for _, v := range w.values {
			if c.mayMake(w.st, v) {
				made = true
				break
			}
		}
		if !made {
			return true
		}
	}
	return false
}

type e2eReach struct {
	m       *Model
	sys     *System
	wide    *e2eCtx
	made    map[*syntax.State]map[string]bool
	busy    map[*syntax.State]bool // 作れる値の集合を求めている途中のstate（whenの条件の循環で使う）
	screens map[string]bool        // 行けるトップレベルの画面。nilなら、まだ求めていない
	// 本体を1回だけ歩いて集めたもの（collect）。歩くたびに、呼び出しの結果ごとに記録を選び直すので、1回にする。
	walked  bool
	moves   map[*syntax.State][]reachMove
	anyMove bool // 解決できないmove。どのstateのどの値も作れるものとする
	gos     []reachGo
	anyGo   bool // 遷移先の画面を解決できないgo。どの画面にも行けるものとする
}

// 値へのmove。fromが空なら、どこからでも。scrとwhensは、moveを書いた画面と、moveを囲む、画面の中のwhen（外側から）。
type reachMove struct {
	from  []string
	to    string
	scr   *Screen
	whens []*syntax.When
}

// 画面へのgo。fromは、goを書いた画面（systemの直下ならnil）。whensは、goを囲む、画面の中のwhen（外側から）。
type reachGo struct {
	from  *Screen
	to    *Screen
	whens []*syntax.When
}

// 作れない結果の分岐の外にあるmoveとgoを、1回の歩きで集める。
func (c *e2eReach) collect() {
	if c.walked {
		return
	}
	c.walked = true
	c.moves = map[*syntax.State][]reachMove{}
	// leave to で入る値の中のstateは、初期値になる。画面を離れて戻るのは、whenの条件を問わない
	for _, sn := range sortedKeys(c.sys.Screens) {
		for _, st := range c.sys.Screens[sn].States {
			for _, v := range st.Values {
				if lt := leaveToOf(v); lt != nil {
					dst := st
					if lt.State != "" {
						dst = c.m.trans.outer[lt]
					}
					if dst == nil {
						continue
					}
					if idx := valueIndex(dst, lt.To); idx != absent {
						c.enterNested(dst.Values[idx], nil, nil, nil)
					}
				}
			}
		}
	}
	c.walkOutside(func(scr *Screen, it syntax.Item, whens []*syntax.When) {
		switch it := it.(type) {
		case *syntax.Move:
			if len(it.Target) != 1 {
				return
			}
			if scr != nil {
				for _, s := range c.sys.chain(scr) {
					if s.Def != nil && s.States[it.Target[0]] != nil {
						st := s.States[it.Target[0]]
						ws := append([]*syntax.When(nil), whens...)
						c.moves[st] = append(c.moves[st], reachMove{it.From, it.To, scr, ws})
						// move … to 値 { 中 = 値 } は、中のstateのその値を作る。書いていない中のstateは、初期値になる
						if idx := valueIndex(st, it.To); idx != absent {
							c.enterNested(st.Values[idx], it.Inits, scr, ws)
						}
						return
					}
				}
			}
			c.anyMove = true
		case *syntax.Go:
			if it.To != "screen" {
				return
			}
			to := c.sys.Screens[it.Screen]
			if to == nil {
				c.anyGo = true
				return
			}
			c.gos = append(c.gos, reachGo{scr, to, append([]*syntax.When(nil), whens...)})
		}
	})
}

// 値 val に入ったときに、中のstateが取る値を、どこからでも作れるものとして足す。initsで決めた中のstateはその値、
// ほかは初期値。中の中も、同じく足す。
func (c *e2eReach) enterNested(val *syntax.Value, inits []syntax.Init, scr *Screen, whens []*syntax.When) {
	for _, x := range val.Items {
		inner, ok := x.(*syntax.State)
		if !ok || len(inner.Values) == 0 {
			continue
		}
		idx := 0
		var deeper []syntax.Init
		for _, in := range inits {
			if in.Name == inner.Name {
				if i := valueIndex(inner, in.Value); i != absent {
					idx, deeper = i, in.Inner
				}
			}
		}
		c.moves[inner] = append(c.moves[inner], reachMove{nil, inner.Values[idx].Name, scr, whens})
		c.enterNested(inner.Values[idx], deeper, scr, whens)
	}
}

// 手順の中の記録が取りうる値の範囲。1の繰り返し。
func (m *Model) widenOrigin(sys *System, e *e2eCtx) *e2eCtx {
	origin := map[*syntax.State]map[int]bool{}
	for st, set := range e.origin {
		cp := make(map[int]bool, len(set))
		for i := range set {
			cp[i] = true
		}
		origin[st] = cp
	}
	out := *e
	out.origin = origin
	called := m.appEntryCalls(sys)
	for changed := true; changed; {
		changed = false
		for _, c := range called {
			for _, p := range m.entryPaths(c[0], c[1]) {
				if !out.fits(p) {
					continue
				}
				for st, i := range p.writes {
					set, ok := origin[st]
					if !ok {
						continue // 範囲が絞っていないstate。どの値も選べる
					}
					if !set[i] {
						set[i], changed = true, true
					}
					for j, v := range st.Values {
						if externalValue(v) && !set[j] {
							set[j], changed = true, true
						}
					}
				}
			}
		}
	}
	return &out
}

// アプリ（画面を持つsystem）が呼ぶ、テスト対象のentry。書いた順。
func (m *Model) appEntryCalls(sys *System) [][2]string {
	var out [][2]string
	seen := map[[2]string]bool{}
	m.eachSystemBody(sys, func(_ *Screen, items []syntax.Item) {
		walkItems(items, func(it syntax.Item) {
			if c, ok := it.(*syntax.Call); ok && m.entryCall(c) {
				k := [2]string{c.Target[0], c.Target[1]}
				if !seen[k] {
					seen[k] = true
					out = append(out, k)
				}
			}
		})
	})
	return out
}

// systemの、トリガー、process、policyの本体を、全部呼ぶ。画面の外のものは、画面がnil。
func (m *Model) eachSystemBody(sys *System, fn func(scr *Screen, items []syntax.Item)) {
	body := func(t syntax.Item) []syntax.Item {
		switch t := t.(type) {
		case *syntax.On:
			return t.Body
		case *syntax.Do:
			return t.Body
		}
		return nil
	}
	for _, n := range sortedKeys(sys.Triggers) {
		fn(nil, body(sys.Triggers[n]))
	}
	for _, n := range sortedKeys(sys.Processes) {
		fn(nil, sys.Processes[n].Body)
	}
	for _, n := range sortedKeys(sys.Policies) {
		fn(nil, sys.Policies[n].Items)
	}
	for _, sn := range sortedKeys(sys.Screens) {
		s := sys.Screens[sn]
		for _, n := range sortedKeys(s.Triggers) {
			fn(s, body(s.Triggers[n]))
		}
		for _, n := range sortedKeys(s.Processes) {
			fn(s, s.Processes[n].Body)
		}
		for _, n := range sortedKeys(s.Policies) {
			fn(s, s.Policies[n].Items)
		}
	}
}

// 文の並びの中の、全部の文（whenの中、txの中、呼び出しの{ }の中を含む）。
func walkItems(items []syntax.Item, fn func(syntax.Item)) {
	for _, it := range items {
		fn(it)
		switch it := it.(type) {
		case *syntax.When:
			walkItems(it.Body, fn)
		case *syntax.Tx:
			walkItems(it.Body, fn)
		case *syntax.Call:
			walkItems(it.Body, fn)
		}
	}
}

// 画面のstate st を、値 v にできるか（3）。stateごとに、作れる値の集合を1回求めて覚える。
// 深さ優先で値ごとに求め、途中の結果を覚える形は、循環（A は B から、B は A か初期値から）のときに、作れる値を
// 作れないと覚えることがあるので、使わない。不動点は、whenの条件を見ないぶん、探索が作る値より広い。
func (c *e2eReach) mayMake(st *syntax.State, v string) bool {
	if len(st.Values) == 0 {
		return true
	}
	// 値の中のstateの初期値は、親の値に入ったときだけ作れる（collect が、入るmoveごとに足す）。親の値が初期値なら、始めから作れる
	sl, nested := c.m.nest[st]
	initMade := !nested || sl.State != nil && len(sl.State.Values) > 0 && sl.State.Values[0].Name == sl.Value
	if initMade && st.Values[0].Name == v {
		return true
	}
	for _, x := range st.Values {
		for _, it := range x.Items {
			switch it := it.(type) {
			case *syntax.State, *syntax.Screen:
				return true
			case *syntax.LeaveTo:
				if it.State == "" && it.To == v {
					return true
				}
			}
		}
	}
	if c.made == nil {
		c.made = map[*syntax.State]map[string]bool{}
	}
	if got, ok := c.made[st]; ok {
		return got[v]
	}
	// 値ごとの、そこへのmove（遷移元の値。空なら、どこからでも）。作れない結果の分岐の中のものは数えない。
	// moveを囲むwhenが、ほかのstateの、どれも作れない値だけを見るなら、そのmoveも数えない（取り消すボタンは、
	// 注文の状況が 支払い待ち か 発送前 のときだけ、取消状態を 取消確認中 にする。その値が作れなければ、取消確認中 も作れない）。
	// 同じstateを見るwhenは、遷移元と同じく、不動点の中で見る。
	c.collect()
	if c.busy == nil {
		c.busy = map[*syntax.State]bool{}
	}
	c.busy[st] = true
	type edge struct {
		from  []string
		to    string
		selfs [][]string // 同じstateを見るwhenごとの値（どのwhenも、値のどれかが作れれば通る）
	}
	var edges []edge
	for _, e := range c.moves[st] {
		ed := edge{from: e.from, to: e.to}
		blocked := false
		for _, w := range e.whens {
			gs, values, ok := c.guard(e.scr, w)
			switch {
			case !ok:
			case gs == st:
				ed.selfs = append(ed.selfs, values)
			case !c.busy[gs] && c.unmade(e.scr, w):
				blocked = true
			}
		}
		if !blocked {
			edges = append(edges, ed)
		}
	}
	made := map[string]bool{}
	if initMade {
		made[st.Values[0].Name] = true
	}
	for _, x := range st.Values {
		if c.anyMove {
			made[x.Name] = true
		}
	}
	anyOf := func(values []string) bool {
		for _, f := range values {
			if made[f] {
				return true
			}
		}
		return false
	}
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			if made[e.to] {
				continue
			}
			ok := len(e.from) == 0 || anyOf(e.from)
			for _, vs := range e.selfs {
				ok = ok && anyOf(vs)
			}
			if ok {
				made[e.to], changed = true, true
			}
		}
	}
	delete(c.busy, st)
	c.made[st] = made
	return made[v]
}

// systemの本体の、作れない結果の分岐（unpickable）の外にあるmoveとgoを、全部 fn に渡す。scrは、その文を書いた画面
// （systemの直下のトリガー、process、policyならnil）。whensは、その文を囲む、stateの条件のwhen（外側から）。
func (c *e2eReach) walkOutside(fn func(scr *Screen, it syntax.Item, whens []*syntax.When)) {
	var walk func(scr *Screen, items []syntax.Item, whens []*syntax.When)
	walk = func(scr *Screen, items []syntax.Item, whens []*syntax.When) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move, *syntax.Go:
				fn(scr, it, whens)
			case *syntax.When:
				walk(scr, it.Body, append(whens[:len(whens):len(whens)], it))
			case *syntax.Tx:
				walk(scr, it.Body, whens)
			case *syntax.Call:
				for _, b := range it.Body {
					switch w := b.(type) {
					case *syntax.When:
						if !c.unpickable(it, w) {
							walk(scr, w.Body, whens)
						}
					case *syntax.PolicyUse:
						if p := c.m.policy(w.Name, scope{sys: c.sys, screen: scr}); p != nil {
							walk(scr, p.Items, whens)
						}
					default:
						walk(scr, []syntax.Item{b}, whens)
					}
				}
			}
		}
	}
	c.m.eachSystemBody(c.sys, func(scr *Screen, items []syntax.Item) {
		walk(scr, items, nil)
	})
}

// whenが、画面のstateを1つだけ見る条件で、書いた値がどれも作れないか。分からなければ偽。
func (c *e2eReach) unmade(scr *Screen, w *syntax.When) bool {
	st, values, ok := c.guard(scr, w)
	if !ok {
		return false
	}
	for _, v := range values {
		if c.mayMake(st, v) {
			return false
		}
	}
	return true
}

// whenが、画面のstateを1つだけ見る条件（state is 値 | 値）なら、そのstateと値。
func (c *e2eReach) guard(scr *Screen, w *syntax.When) (*syntax.State, []string, bool) {
	a, ok := w.Cond.(*syntax.Atom)
	if !ok || scr == nil || len(a.Path) != 1 || a.Not || a.Quant != "" {
		return nil, nil, false
	}
	for _, s := range c.sys.chain(scr) {
		if s.Def != nil && s.States[a.Path[0]] != nil {
			return s.States[a.Path[0]], a.Values, true
		}
	}
	return nil, nil, false
}

// 画面 scr に、手順の中で行けるか。トップレベルの画面ごとに、行ける画面の集合を不動点で1回求めて覚える。
// systemの直下のトリガー、process、policyの中のgoは、どこからでも起きるものとする（processを呼ぶ画面を見ない。
// 行ける画面を多めに数えるので、誤らない側）。画面の中のgoは、その画面に行けるときだけ数える。
// 作れない結果の分岐の中のgoと、作れない画面のstateの値だけを見るwhenの中のgoは数えない（返品を申し込める注文を
// 表示しているときだけ、返品の申し込みの画面へ行ける。その値が作れなければ、返品の申し込みの画面にも行けない）。入れ子の画面は、トップレベルの親で見る（値で決まる入れ子は、mayMakeが見ない
// のと同じく、親に行ければ行けるものとする）。遷移先の画面を解決できないgoがあれば、全部の画面に行けるものとする。
func (c *e2eReach) screenMade(scr *Screen) bool {
	top := func(s *Screen) string {
		for s != nil && s.Parent != "" && c.sys.Screens[s.Parent] != nil {
			s = c.sys.Screens[s.Parent]
		}
		if s == nil || s.Def == nil {
			return ""
		}
		return s.Def.Name
	}
	if c.screens == nil {
		c.collect()
		type edge struct{ from, to string } // fromが""なら、どこからでも
		var edges []edge
		all := c.anyGo
		for _, g := range c.gos {
			blocked := false
			for _, w := range g.whens {
				blocked = blocked || c.unmade(g.from, w)
			}
			if !blocked {
				edges = append(edges, edge{top(g.from), top(g.to)})
			}
		}
		c.screens = map[string]bool{}
		for changed := true; changed; {
			changed = false
			for _, e := range edges {
				if !c.screens[e.to] && (e.from == "" || c.screens[e.from]) {
					c.screens[e.to], changed = true, true
				}
			}
		}
		if all {
			for name := range c.sys.Screens {
				c.screens[name] = true
			}
		}
	}
	return c.screens[top(scr)]
}

// テスト対象のentryの呼び出しが、結果 w を、広げた範囲のどの記録でも返さないか（e2eCtx.resolve が ok=false にするか）。
func (c *e2eReach) unpickable(call *syntax.Call, w *syntax.When) bool {
	if w.Outcome == "" || w.Outcome == "cancel" || !c.m.entryCall(call) {
		return false
	}
	best, returns := c.wide.pick(call, w)
	if !returns && w.Outcome == "fail" {
		return false // shapeのfail。データでは起こさない
	}
	return best == nil
}

// 検証のモード。判定で実行不可能だとしたテストケースも探し、見つかればpanicする。上限は、ふだんの探索と同じ
// （判定しなかったときの探索と同じだけ探す）。探し尽くすまで探すのは、小さい題材のテスト（e2ecannot_test.go）。
var (
	verifyE2ECannot  bool
	e2eCannotChecked atomic.Int64
)

// VerifyE2ECannot は、テストが立てる。
func VerifyE2ECannot(on bool) { verifyE2ECannot = on }

// E2ECannotChecks は、検証のモードで、判定したテストケースを探して検証した回数。テストが、検証が働いたかを見る。
func E2ECannotChecks() int64 { return e2eCannotChecked.Load() }

func (m *Model) checkE2ECannot(sq sequence, e *e2eCtx, limit int) {
	if !verifyE2ECannot {
		return
	}
	ec := *e
	ec.limit = limit
	r := m.computeStepsWith(sq, &ec)
	e2eCannotChecked.Add(1)
	if r.ok {
		panic(fmt.Sprintf("an e2e test case of scenario %q was judged impossible to set up before the search, but the search found its steps", sq.scen.Name))
	}
}
