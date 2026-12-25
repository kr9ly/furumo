package model

import (
	"fmt"
	"sync/atomic"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 手順の探索のキーから外す、画面のstate。
//
// 手順の探索は、キーが同じ状態のうち、最初に取り出したものだけを広げる（stepSearch）。キーは、画面の重なりと、
// 画面のstateの値の全部で作っていた。そのため、互いに独立したstateを並べた画面（設定の切り替え）が1つあるだけで、
// その組み合わせを全部、違う状態としてたどり、関係の無いシナリオの手順まで、上限の中で見つからなくなった。
//
// ここでは、値がどうであっても、そこから先の手順に効かないstateを、furumospecから静的に求め、キーに入れない。
// 外せないstateは、次のもの。
//   - どれかのシナリオの goal が読むもの（起点のcaseの値、離れて戻る経路の値）
//   - 値の中に、入れ子のscreenか入れ子のstateを持つもの。表示している画面と、トリガーの一覧が変わる
//   - 画面が自分で始める処理（do）の条件が読むものと、doが書くもの。doが状態を変えるかで、アクターが操作するかが変わる
//   - 分岐（続けて並んだwhen）の中に、外せない効果があるときの、その分岐の条件が読むもの。外せない効果は、go、
//     ほかのsystemの呼び出し、アプリのentityの書き換え、外せないstateの書き換え、never、resultとfail、自分のentryの呼び出し
//   - 分岐が、そのstateの値を全部覆っていないときは、分岐のあとに外せない効果があれば、条件が読むもの。どの分岐にも
//     入らないと、あとが起きない
//   - moveの遷移元は、囲むwhenが同じ値に絞っていなければ、moveのあとに外せない効果があるときに、外せない
//
// 出力が変わらない理由。外すstateだけが違う2つの状態PとQは、同じトリガーが、同じ順で、同じ形の分岐で起き、
// 外すstateを除けば同じ状態へ進む。進んだ先の、取り出す順の並び（アクターの操作、応答を待たずにした操作、
// 失敗の数）の増え方も同じ。そして、並びは、親より小さくならない（前提。確かめのモードで見る）。
// このとき、Pを先に取り出したなら、Qから進んだ先は、どれも、Pから進んだ先（並びが同じか小さく、足した順が先）に
// 負けて、返されない。外したキーの探索が取り出す状態は、全部のstateで区別する探索が取り出す状態のうち、外すstateを
// 除いて初めて現れるものだけで、順も同じになる。goal は外すstateを読まないので、全部で区別する探索が最初に goal に
// 着く状態も、その組の最初のもの。つまり、返す状態は同じもので、手順の行（見えるもの）、受け取った結果、外したstateの
// 値まで同じ。変わるのは、取り出す違う状態の数だけで、上限の中で探せる範囲が広がる。
//
// 判定は静的なので、stateを読む構文を足したら、ここにも足す。確かめのモード（VerifyStepKey）は、テストのときに、
// どの探索も全部のstateで区別するキーでも探し、返した状態が同じかを比べる。
//
// 限界: 互いに独立したstateのそれぞれが、自分のgoや呼び出しを決める画面（切り替えが入のときだけ進めるボタン）は、
// どのstateも外せないので、組み合わせの数だけ状態をたどる。
func (m *Model) stepIgnoredStates(sys *System) map[string]bool {
	if len(sys.Screens) == 0 {
		return nil
	}
	a := &keyRel{m: m, sys: sys, keep: map[string]bool{}}
	all := map[string]bool{}
	for _, name := range sortedKeys(sys.Screens) {
		s := sys.Screens[name]
		if s.Def == nil {
			continue
		}
		for _, sn := range sortedKeys(s.States) {
			k := valKey(s.Def.Name, sn)
			all[k] = true
			for _, v := range s.States[sn].Values {
				for _, it := range v.Items {
					switch it.(type) {
					case *syntax.State, *syntax.Screen:
						a.keep[k] = true
					}
				}
			}
		}
	}
	a.goalReads()
	// アクターの操作のトリガー。doは、条件と書くものを、先に外せないものにする
	type trig struct {
		scr  *Screen
		body []syntax.Item
	}
	var ons []trig
	add := func(scr *Screen, t syntax.Item) {
		switch t := t.(type) {
		case *syntax.On:
			ons = append(ons, trig{scr, t.Body})
		case *syntax.Do:
			a.markAll(a.reads(scr, t.While))
			a.touches(scr, t.Body, map[any]bool{})
		}
	}
	for _, n := range sortedKeys(sys.Triggers) {
		add(nil, sys.Triggers[n])
	}
	for _, name := range sortedKeys(sys.Screens) {
		s := sys.Screens[name]
		for _, n := range sortedKeys(s.Triggers) {
			add(s, s.Triggers[n])
		}
	}
	for {
		a.changed = false
		for _, t := range ons {
			a.stmts(t.scr, t.body, false, nil, map[any]bool{})
		}
		if !a.changed {
			break
		}
	}
	out := map[string]bool{}
	for k := range all {
		if !a.keep[k] {
			out[k] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

type keyRel struct {
	m       *Model
	sys     *System
	keep    map[string]bool
	changed bool
}

// stateの名前を、文を書いたscreenから外側へ探す（stepper.owner と同じ順）。screenの外ならfalse。
func (a *keyRel) resolve(scr *Screen, name string) (string, bool) {
	if scr == nil {
		return "", false
	}
	for _, s := range a.sys.chain(scr) {
		if s.Def != nil && s.States[name] != nil {
			return valKey(s.Def.Name, name), true
		}
	}
	return "", false
}

func (a *keyRel) mark(k string) {
	if !a.keep[k] {
		a.keep[k] = true
		a.changed = true
	}
}

func (a *keyRel) markAll(ks []string) {
	for _, k := range ks {
		a.mark(k)
	}
}

// 条件が読む、画面のstate。
func (a *keyRel) reads(scr *Screen, e syntax.Expr) []string {
	var out []string
	var walk func(e syntax.Expr)
	walk = func(e syntax.Expr) {
		switch e := e.(type) {
		case *syntax.Atom:
			if len(e.Path) == 1 {
				if k, ok := a.resolve(scr, e.Path[0]); ok {
					out = append(out, k)
				}
			}
		case *syntax.Binary:
			walk(e.Left)
			walk(e.Right)
		}
	}
	walk(e)
	return out
}

// どれかのシナリオの goal が読むstate。手順の探索の goal（stepsTo の matches）と同じものを集める。
func (a *keyRel) goalReads() {
	for _, sq := range a.m.seqs {
		path := sq.from.Path
		if a.m.Systems[path[0]] != a.sys || len(path) < 3 {
			continue
		}
		scr := a.sys.Screens[path[len(path)-2]]
		if scr == nil {
			continue
		}
		items := sq.usecase.Items
		if sq.from.HasBlock {
			items = sq.from.Items
		}
		need, _ := stepNeeds(items, sq.scen, scr)
		for name := range need {
			if k, ok := a.resolve(scr, name); ok {
				a.mark(k)
			}
		}
		for name := range originNeeds(sq, a.sys, scr) {
			if k, ok := a.resolve(scr, name); ok {
				a.mark(k)
			}
		}
		if r := returnNeedOf(a.sys, items, sq.scen); r != nil && r.screen != "" {
			if k, ok := a.resolve(a.sys.Screens[r.screen], r.state); ok {
				a.mark(k)
			}
		}
		// 画面が自分で始める処理から始まるシナリオは、goal が do の条件を読む。do の条件は、もう外せないものにしてある
	}
}

// doの本体が読むものと書くものを、全部、外せないものにする。
func (a *keyRel) touches(scr *Screen, items []syntax.Item, seen map[any]bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.When:
			a.markAll(a.reads(scr, it.Cond))
			a.touches(scr, it.Body, seen)
		case *syntax.Move:
			if len(it.Target) == 1 {
				if k, ok := a.resolve(scr, it.Target[0]); ok {
					a.mark(k)
				}
			}
		case *syntax.Tx:
			a.touches(scr, it.Body, seen)
		case *syntax.Call:
			if p := a.process(scr, it); p != nil && !seen[p] {
				seen[p] = true
				a.touches(scr, p.Body, seen)
			}
			a.touches(scr, it.Body, seen)
		case *syntax.PolicyUse:
			if p := a.m.policy(it.Name, scope{sys: a.sys, screen: scr}); p != nil && !seen[p] {
				seen[p] = true
				a.touches(scr, p.Items, seen)
			}
		}
	}
}

// 呼び出しが指す、同じsystemのprocess（stepper.call と同じ順で探す）。
func (a *keyRel) process(scr *Screen, c *syntax.Call) *syntax.Process {
	if len(c.Target) != 1 {
		return nil
	}
	if scr != nil {
		for _, s := range a.sys.chain(scr) {
			if p := s.Processes[c.Target[0]]; p != nil {
				return p
			}
		}
	}
	return a.sys.Processes[c.Target[0]]
}

// 文の並びを、後ろから読む。そのあとの続きに外せない効果があるか（cont）を受け取り、この並びと続きを合わせて、
// 外せない効果があるかを返す。読みながら、外せない効果を決める条件のstateを、外せないものにする。
// guardsは、囲むwhenが絞った値（キーごと）。
func (a *keyRel) stmts(scr *Screen, items []syntax.Item, cont bool, guards map[string][]string, seen map[any]bool) bool {
	items = statements(items)
	eff := cont
	for j := len(items) - 1; j >= 0; j-- {
		switch it := items[j].(type) {
		case *syntax.When:
			if it.Outcome != "" {
				continue
			}
			start := j
			for start > 0 {
				w, ok := items[start-1].(*syntax.When)
				if !ok || w.Outcome != "" {
					break
				}
				start--
			}
			eff = a.group(scr, items[start:j+1], eff, guards, seen)
			j = start
		case *syntax.Move:
			if len(it.Target) != 1 {
				eff = true // アプリのentityの書き換え
				continue
			}
			k, ok := a.resolve(scr, it.Target[0])
			if !ok {
				continue
			}
			// 遷移元に合わなければ、この経路は通らない。囲むwhenが同じ値に絞っていれば、必ず合う
			if len(it.From) > 0 && eff {
				if g, ok := guards[k]; !ok || !subsetOf(g, it.From) {
					a.mark(k)
				}
			}
			eff = eff || a.keep[k]
		case *syntax.Go, *syntax.Never, *syntax.Return:
			eff = true
		case *syntax.Tx:
			eff = a.stmts(scr, it.Body, eff, guards, seen)
		case *syntax.Call:
			eff = a.call(scr, it, eff, seen) || eff
		}
	}
	return eff
}

// 続けて並んだwhen（1つの分岐）。
func (a *keyRel) group(scr *Screen, ws []syntax.Item, after bool, guards map[string][]string, seen map[any]bool) bool {
	local, any := false, false
	key, covered, simple := "", map[string]bool{}, true
	for _, x := range ws {
		w := x.(*syntax.When)
		g := guards
		if at, ok := w.Cond.(*syntax.Atom); ok && len(at.Path) == 1 && !at.Not && at.Quant == "" {
			if k, ok := a.resolve(scr, at.Path[0]); ok && (key == "" || key == k) {
				key = k
				for _, v := range at.Values {
					covered[v] = true
				}
				g = map[string][]string{}
				for gk, gv := range guards {
					g[gk] = gv
				}
				g[k] = at.Values
			} else {
				simple = false
			}
		} else {
			simple = false
		}
		// 分岐の中だけで、外せない効果があるか。続きを足して、あるか
		if a.stmts(scr, w.Body, false, g, seen) {
			local = true
		}
		if a.stmts(scr, w.Body, after, g, seen) {
			any = true
		}
	}
	exhaustive := simple && key != ""
	if exhaustive {
		if st := a.stateOf(key); st == nil {
			exhaustive = false
		} else {
			for _, v := range st.Values {
				exhaustive = exhaustive && covered[v.Name]
			}
		}
	}
	if local || (!exhaustive && after) {
		for _, x := range ws {
			a.markAll(a.reads(scr, x.(*syntax.When).Cond))
		}
	}
	return any
}

// 呼び出しの文。外せない効果があるかを返す。afterは、呼び出しのあとの続き。
func (a *keyRel) call(scr *Screen, c *syntax.Call, after bool, seen map[any]bool) bool {
	eff := false
	switch {
	case c.Self:
		return true // 手順の探索は、自分のentryの呼び出しをたどらない。この経路は止まる
	case len(c.Target) == 2 && !c.Inline:
		eff = true // ほかのsystemの呼び出し。応答を待つ
	}
	// 呼び出した先の本体（processとその場に書いた本体）は、どの分岐を通ったかで、受け取る結果が決まる。
	// 結果のあとが続くかも変わるので、続きに外せない効果があるものとして読む。
	if p := a.process(scr, c); p != nil && !seen[p] {
		seen[p] = true
		if a.stmts(scr, p.Body, true, nil, seen) {
			eff = true
		}
		delete(seen, p)
	}
	for _, it := range c.Body {
		switch w := it.(type) {
		case *syntax.When:
			if w.Outcome == "" {
				if a.stmts(scr, []syntax.Item{w}, true, nil, seen) {
					eff = true
				}
				continue
			}
			if a.stmts(scr, w.Body, after, nil, seen) {
				eff = true
			}
		case *syntax.PolicyUse:
			if p := a.m.policy(w.Name, scope{sys: a.sys, screen: scr}); p != nil {
				for _, y := range p.Items {
					if pw, ok := y.(*syntax.When); ok && a.stmts(scr, pw.Body, after, nil, seen) {
						eff = true
					}
				}
			}
		default:
			if c.Inline && a.stmts(scr, []syntax.Item{it}, true, nil, seen) {
				eff = true
			}
		}
	}
	return eff
}

func (a *keyRel) stateOf(k string) *syntax.State {
	for _, s := range a.sys.Screens {
		if s.Def == nil {
			continue
		}
		for name, st := range s.States {
			if valKey(s.Def.Name, name) == k {
				return st
			}
		}
	}
	return nil
}

func subsetOf(a, b []string) bool {
	for _, x := range a {
		if !contains(b, x) {
			return false
		}
	}
	return true
}

// 確かめのモード。外したキーで探すたびに、全部のstateで区別するキーでも探し、返した状態が同じかを比べる。
// どちらかが上限で打ち切ったときは、比べずに数える。進んだ先の並びが親より小さくならないこと（判定の前提）も見る。
var (
	verifyStepKey   bool
	stepKeyCompared atomic.Int64
	stepKeySkipped  atomic.Int64
)

// VerifyStepKey は、テストが立てる。比べた数と、打ち切りで比べなかった数は、StepKeyChecks で読む。
func VerifyStepKey(on bool) { verifyStepKey = on }

// StepKeyChecks は、確かめのモードで比べた探索の数と、打ち切りで比べなかった探索の数を返す。
func StepKeyChecks() (compared, skipped int64) {
	return stepKeyCompared.Load(), stepKeySkipped.Load()
}

// 外したキーで探した結果（st、ok、capped）を、全部のstateで区別するキーで、同じ starts と goal から探し直して比べる。
func (sp *stepper) checkFullKey(starts []stepState, goal func(stepState) bool, limit int, st stepState, ok, capped bool) {
	if !verifyStepKey || sp.fullKey || sp.backFirst || len(sp.ignored()) == 0 {
		return
	}
	if capped {
		stepKeySkipped.Add(1)
		return
	}
	alt := &stepper{m: sp.m, sys: sp.sys, returning: sp.returning, e2e: sp.e2e, fullKey: true}
	x := alt.newSearch(starts)
	x.limit = limit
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
	if !wok && x.capped {
		stepKeySkipped.Add(1)
		return
	}
	stepKeyCompared.Add(1)
	if a, b := stepStateText(st, ok), stepStateText(want, wok); a != b {
		panic(fmt.Sprintf("the step search without the ignored states differs from the one with all states in system %q:\n  ignored: %s\n  all:     %s", sp.sys.Name, a, b))
	}
}
