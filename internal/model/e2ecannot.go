package model

import (
	"fmt"
	"sync/atomic"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 通しのテストケースを、手順を探す前に「通して作れない」と判定する。
//
// 通しの手順の探索は、範囲の中のentryの呼び出しの結果を、テストケースのサーバーの記録から選べるものに絞る（e2eCtx.resolve）。
// goal が求める画面のstateの値が、選べない結果の分岐の中でしか作れないなら、探し尽くしても goal に着かない。
// 探索は、そういうテストケースで、上限まで状態をたどって打ち切っていた。ここでは、それを探す前に判定する。
//
// 判定のしかた。
//  1. 選べる記録の範囲を広げる。テストケースの記録から始め、アプリが呼ぶentryの経路のうち、いまの範囲に合うものが
//     書く値（とexternalの値）を足す。足すものが無くなるまで繰り返す。探索が手順の中で選べる経路は、その時点の記録
//     （e2eCtx.at が重ねたもの）に合うものだけで、その記録は、この範囲の中に入る
//  2. goal が求める画面のstateの値を、手順の探索と同じところ（stepGoalOf）から取る。起点の画面のcaseの値と、
//     離れて戻る経路の、離れたときの値（leave to でその値になる値も含める）
//  3. 求める値ごとに、作れるかを見る。stateごとに、作れる値の集合を不動点で求める。初期値から始め、作れない結果の
//     分岐（範囲に合う経路が1本も無いentryの結果を受け取るwhen）の外にあるmoveのうち、遷移元が無いか、遷移元のどれかが
//     作れるものの行き先を足す。前は遷移元を見ず、取り消しの確認の画面のように、アクターの操作で作る値でも、その
//     遷移元（支払い待ち、発送前）が選べない結果の中でしか作れないものを、作れるとしていた（2026-12-25）
//  4. あるstateについて、求める値が1つも作れなければ、通して作れない
//
// 誤らない側に倒す。次の場合は判定せず、探索に任せる（作れるものとする）。
//   - setupで指したシナリオの続きから探すテストケース（始まりの状態に、もう値がある）
//   - systemの直下の操作から始まるシナリオ
//   - アプリのentityのstateについての要求
//   - 求める値が初期値のもの。値の中に入れ子のscreenか入れ子のstateを持つstate（goで値が変わる）。leave to で求める値になる値
//   - processとpolicyの中のmove。呼び出し元の分岐を見ずに、作れるものとして数える
//   - stateの名前を、画面から解決できないmove
//
// 判定で作れないとしたものは、探索で見つからなかったもの（打ち切りではない）として扱う。上限を外して探しても、
// 見つからない。確かめのモード（VerifyE2ECannot）は、判定したテストケースも探し、見つからないことを確かめる。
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
					if lt, ok := it.(*syntax.LeaveTo); ok && contains(r.values, lt.To) && !contains(values, v.Name) {
						values = append(values, v.Name)
					}
				}
			}
			wants = append(wants, want{st, values})
		}
	}
	if len(wants) == 0 {
		return false
	}
	c := &e2eReach{m: m, sys: sys, wide: m.widenOrigin(sys, e)}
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
	m    *Model
	sys  *System
	wide *e2eCtx
	made map[*syntax.State]map[string]bool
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

// アプリ（画面を持つsystem）が呼ぶ、範囲の中のentry。書いた順。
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
	if len(st.Values) == 0 || st.Values[0].Name == v {
		return true
	}
	for _, x := range st.Values {
		for _, it := range x.Items {
			switch it := it.(type) {
			case *syntax.State, *syntax.Screen:
				return true
			case *syntax.LeaveTo:
				if it.To == v {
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
	type edge struct {
		from []string
		to   string
	}
	var edges []edge
	anyMade := false // 解決できないmove。どの値も作れるものとする
	var walk func(scr *Screen, items []syntax.Item, blocked bool)
	walk = func(scr *Screen, items []syntax.Item, blocked bool) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if len(it.Target) != 1 || blocked {
					continue
				}
				resolved := false
				if scr != nil {
					for _, s := range c.sys.chain(scr) {
						if s.Def != nil && s.States[it.Target[0]] != nil {
							resolved = true
							if s.States[it.Target[0]] == st {
								edges = append(edges, edge{it.From, it.To})
							}
							break
						}
					}
				}
				anyMade = anyMade || !resolved
			case *syntax.When:
				walk(scr, it.Body, blocked)
			case *syntax.Tx:
				walk(scr, it.Body, blocked)
			case *syntax.Call:
				for _, b := range it.Body {
					switch w := b.(type) {
					case *syntax.When:
						walk(scr, w.Body, blocked || c.unpickable(it, w))
					case *syntax.PolicyUse:
						if p := c.m.policy(w.Name, scope{sys: c.sys, screen: scr}); p != nil {
							walk(scr, p.Items, blocked)
						}
					default:
						walk(scr, []syntax.Item{b}, blocked)
					}
				}
			}
		}
	}
	c.m.eachSystemBody(c.sys, func(scr *Screen, items []syntax.Item) {
		walk(scr, items, false)
	})
	made := map[string]bool{st.Values[0].Name: true}
	for _, x := range st.Values {
		if anyMade {
			made[x.Name] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			if made[e.to] {
				continue
			}
			ok := len(e.from) == 0
			for _, f := range e.from {
				ok = ok || made[f]
			}
			if ok {
				made[e.to], changed = true, true
			}
		}
	}
	c.made[st] = made
	return made[v]
}

// 範囲の中のentryの呼び出しが、結果 w を、広げた範囲のどの記録でも返さないか（e2eCtx.resolve が ok=false にするか）。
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

// 確かめのモード。判定で作れないとしたテストケースも探し、見つかればpanicする。上限は、ふだんの探索と同じ
// （判定しなかったときの探索と同じだけ探す）。探し尽くすまで探すのは、小さい題材のテスト（e2ecannot_test.go）。
var (
	verifyE2ECannot  bool
	e2eCannotChecked atomic.Int64
)

// VerifyE2ECannot は、テストが立てる。
func VerifyE2ECannot(on bool) { verifyE2ECannot = on }

// E2ECannotChecks は、確かめのモードで、判定したテストケースを探して確かめた回数。テストが、確かめが働いたかを見る。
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
