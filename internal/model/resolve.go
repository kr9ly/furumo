package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 処理の中から参照できる名前。
type scope struct {
	sys    *System
	screen *Screen
	givens map[string]*syntax.Entity
	// 関係で決めた given（given 端末: キー.端末）。名前から、たどった関係へ。nil の scope もある（関係を読まない所）
	rels map[string]*relGiven
	// 関連端を move で変えたあと（now。名前から、指す given の名前。"" は分からない）と、ほかの system を待ったあと（stale）。afterStmt
	now       map[string]string
	stale     bool
	inProcess bool
	// 集合を受け取る given（[*]）。名前から entity へ。レコードの given とは別に持つ
	sets map[string]setOfRecords
	// トリガーの始めに無いかもしれないレコードの名前。create が作るもの（始めには無い）は true、
	// [0..1] の given（無いことがある）は false
	absent map[string]bool
}

// given を sc.givens に入れるときに、始めに無いかもしれないレコードを覚える。状態のグラフは scope を
// 並行に読むので、givens を書く所のほかでは書かない。
func (s scope) noteAbsent(g *syntax.Given) {
	if s.absent != nil && (g.Created || g.Mult == "0..1") {
		s.absent[g.Name] = g.Created
	}
}

func (s scope) child() scope {
	g := make(map[string]*syntax.Entity, len(s.givens))
	for k, v := range s.givens {
		g[k] = v
	}
	s.givens = g
	r := make(map[string]*relGiven, len(s.rels))
	for k, v := range s.rels {
		r[k] = v
	}
	s.rels = r
	s.sets = maps.Clone(s.sets)
	s.absent = maps.Clone(s.absent)
	return s
}

func (m *Model) resolveSystem(sys *System) {
	base := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}, sets: map[string]setOfRecords{}, absent: map[string]bool{}}
	for _, name := range sortedKeys(sys.Entries) {
		e := sys.Entries[name]
		m.checkBy(e, e.By)
		sc := base.child()
		errs := m.errorCount()
		m.addParams(e, e.Params, sc)
		m.resolveBody(e.Body, sc)
		m.noteUnresolved(errs, e, e.Body)
		m.checkUnit(unitReturns, e, "entry \""+name+"\"", e.Body, sc)
		m.flowUnit(e, sys.Name+"."+name, e.Body, nil, sc)
	}
	for _, name := range sortedKeys(sys.Operations) {
		m.resolveOperation(sys.Operations[name], base)
	}
	for _, name := range sortedKeys(sys.Processes) {
		m.resolveProcess(sys.Processes[name], base, unitReturns)
	}
	for _, name := range sortedKeys(sys.Policies) {
		m.resolveBody(sys.Policies[name].Items, base.child())
	}
	m.resolveTriggers(sys.Triggers, base)
	for _, name := range sortedKeys(sys.Screens) {
		scr := sys.Screens[name]
		sc := m.screenScope(sys, scr)
		for _, inv := range scr.Invariants {
			m.resolveExpr(inv, inv.Expr, sc)
		}
		for _, pname := range sortedKeys(scr.Policies) {
			m.resolveBody(scr.Policies[pname].Items, sc.child())
		}
		for _, pname := range sortedKeys(scr.Processes) {
			m.resolveProcess(scr.Processes[pname], sc, unitScreen)
		}
		m.resolveTriggers(scr.Triggers, sc)
	}
}

// screenの中から参照できる名前を作る。
// 親のscreenのgivenと引数は、入れ子のscreenからも参照できる。遠い親から順に追加する。
func (m *Model) screenScope(sys *System, scr *Screen) scope {
	sc, errs := m.screenScopeQuiet(sys, scr)
	m.report(errs...)
	// 関係で決める given を表に入れる。たどる元の given は、できあがった sc にある
	for _, s := range sys.chain(scr) {
		for _, g := range s.Givens {
			if isRelation(g, sc) {
				if rel, err := m.relationOf(g, sc); err == nil {
					m.relGivens[g] = rel
				}
			}
		}
	}
	return sc
}

// screenScopeと同じ名前を作る。エラーは報告せずに返す。並行に動く処理からも呼べる。
func (m *Model) screenScopeQuiet(sys *System, scr *Screen) (scope, []error) {
	sc := scope{sys: sys, screen: scr, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}, absent: map[string]bool{}}
	var errs []error
	chain := sys.chain(scr)
	for i := len(chain) - 1; i >= 0; i-- {
		errs = append(errs, m.paramsQuiet(chain[i].Def, chain[i].Def.Params, sc)...)
		for _, g := range chain[i].Givens {
			if i > 0 && sc.givens[g.Name] != nil {
				continue // 親の側のエラーは、親のscreenで報告する
			}
			if err := m.givenQuiet(g, sc); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return sc, errs
}

// いままでに報告したエラーの数（警告は数えない）。
func (m *Model) errorCount() int {
	n := 0
	for _, d := range m.diags {
		if !d.Note {
			n++
		}
	}
	return n
}

// トリガーを解決するあいだに、名前のエラーが増えていれば、そのトリガーと中の文の位置を覚える。フロー解析と状態のグラフは、
// 解決できなかった名前を条件や値として読み、名前のエラーとは別の、誤った報告を重ねる。その報告を出さない（dropUnresolvedReports）。
func (m *Model) noteUnresolved(before int, at syntax.Item, body []syntax.Item) {
	if m.errorCount() == before {
		return
	}
	if m.unresolved == nil {
		m.unresolved = map[string]bool{}
	}
	var walk func(it syntax.Item)
	walk = func(it syntax.Item) {
		path, line := it.Pos()
		m.unresolved[fmt.Sprintf("%s\x00%d", path, line)] = true
		var inner []syntax.Item
		switch it := it.(type) {
		case *syntax.When:
			inner = it.Body
		case *syntax.Call:
			inner = it.Body
		case *syntax.Tx:
			inner = it.Body
		}
		for _, x := range inner {
			walk(x)
		}
	}
	walk(at)
	for _, it := range body {
		walk(it)
	}
}

// fromから後ろの報告のうち、名前を解決できなかったトリガーの中の位置のものを外す。
func (m *Model) dropUnresolvedReports(from int) {
	if len(m.unresolved) == 0 {
		return
	}
	kept := m.diags[:from]
	for _, d := range m.diags[from:] {
		if !m.unresolved[fmt.Sprintf("%s\x00%d", d.Path, d.Line)] {
			kept = append(kept, d)
		}
	}
	m.diags = kept
}

func (m *Model) resolveTriggers(triggers map[string]syntax.Item, sc scope) {
	for _, name := range sortedKeys(triggers) {
		switch t := triggers[name].(type) {
		case *syntax.On:
			m.checkBy(t, t.By)
			tsc := sc.child()
			errs := m.errorCount()
			m.resolveBody(t.Body, tsc)
			m.noteUnresolved(errs, t, t.Body)
			m.checkUnit(unitScreen, t, "", t.Body, tsc)
			m.flowUnit(t, m.triggerLabel(sc, name), t.Body, nil, tsc)
		case *syntax.Do:
			errs := m.errorCount()
			m.resolveWhile(t, t.While, sc)
			tsc := sc.child()
			m.resolveBody(t.Body, tsc)
			m.noteUnresolved(errs, t, t.Body)
			m.checkUnit(unitScreen, t, "", t.Body, tsc)
			m.flowUnit(t, m.triggerLabel(sc, name), t.Body, t.While, tsc)
		}
	}
}

// do の while を解決する。while は本体より前に読むので、本体の given は見えない。system の直下の do には画面が無いので、
// while に state を書けない。どちらも、いまのエラーに、理由と書き方を足す。
func (m *Model) resolveWhile(do *syntax.Do, e syntax.Expr, sc scope) {
	if b, ok := e.(*syntax.Binary); ok {
		m.resolveWhile(do, b.Left, sc)
		m.resolveWhile(do, b.Right, sc)
		return
	}
	a, ok := e.(*syntax.Atom)
	if !ok || identity(a, sc) {
		m.resolveExpr(do, e, sc)
		return
	}
	noScreen := ""
	if sc.screen == nil {
		noScreen = ". a do directly in a system has no screen, so its while cannot name a state. write the do in a screen and name the entity with a given of the screen, or read the entity with when inside the do"
	}
	switch {
	case len(a.Path) >= 2 && sc.givens[a.Path[0]] == nil && bodyGiven(do.Body, a.Path[0]):
		only := ", so it can name only the states of the screen and the givens and parameters of the screen"
		if noScreen != "" {
			only = noScreen
		}
		m.errf(do, "\"%s\" in the while of do \"%s\" is a given written in its body. a while is read before the body%s", a.Path[0], do.Name, only)
	case len(a.Path) >= 2 && sc.givens[a.Path[0]] == nil && noScreen != "":
		m.errf(do, "\"%s\" is not a given or a parameter%s", a.Path[0], noScreen)
	case len(a.Path) == 1 && noScreen != "":
		m.errf(do, "state \"%s\" cannot be referred to in the while of do \"%s\"%s", a.Path[0], do.Name, noScreen)
	default:
		m.resolveExpr(do, e, sc)
	}
}

// 本体の最上位に、その名前の given があるか。
func bodyGiven(body []syntax.Item, name string) bool {
	for _, it := range body {
		if g, ok := it.(*syntax.Given); ok && g.Name == name {
			return true
		}
	}
	return false
}

// トリガーを、「system.screen.トリガー」か「system.トリガー」の名前にする。
func (m *Model) triggerLabel(sc scope, name string) string {
	if sc.screen != nil {
		return sc.sys.Name + "." + sc.screen.Def.Name + "." + name
	}
	return sc.sys.Name + "." + name
}

func (m *Model) resolveProcess(p *syntax.Process, sc scope, kind unitKind) {
	sc = sc.child()
	sc.inProcess = true
	m.addParams(p, p.Params, sc)
	// processはトリガーではないので、終わった時点が無い。invariantは、それを呼ぶトリガーか、screenに書く。
	for _, it := range p.Body {
		if inv, ok := it.(*syntax.Invariant); ok {
			m.errf(inv, "invariant cannot be written inside a process. write it at the top of the body of the entry, on, or do that calls it, or directly under screen")
		}
	}
	m.resolveBody(p.Body, sc)
	m.checkUnit(kind, p, "process \""+p.Name+"\"", p.Body, sc)
}

func (m *Model) resolveOperation(op *syntax.Operation, sc scope) {
	// 相手のstateを変える呼び出しは、テスト仕様書の期待結果に「…に『…』を頼む」と載る。書き落とすと、頼んだことが
	// 黙って仕様書から消えるので、省略を許さない（2026-12-24）。
	switch op.Effect {
	case "":
		m.errf(op, "operation %q needs %s or %s after its name. write %s if the call changes something in the other system, or %s if it only reads", op.Name, syntax.OpCommand, syntax.OpQuery, syntax.OpCommand, syntax.OpQuery)
	case syntax.OpQuery:
		for _, it := range op.Items {
			if o, ok := it.(*syntax.Outcome); ok && hasMove(o.Body) {
				m.errf(o, "operation %q is a %s, which only reads, but its %s %q moves a state. write %s instead", op.Name, syntax.OpQuery, outcomeWord(o), o.Name, syntax.OpCommand)
				break
			}
		}
	}
	sc = sc.child()
	m.addParams(op, op.Params, sc)
	for _, it := range op.Items {
		if o, ok := it.(*syntax.Outcome); ok {
			m.resolveBody(o.Body, sc)
			m.checkUnit(unitOutcome, o, "", o.Body, sc)
		}
	}
}

// 発生元が、actorかsystemとして宣言されているかを検査する。
func (m *Model) checkBy(at syntax.Item, by string) {
	if m.Actors[by] == nil && m.Systems[by] == nil {
		m.errf(at, "the by source \"%s\" is neither an actor nor a system", by)
	}
}

func (m *Model) addParams(at syntax.Item, params []syntax.Param, sc scope) {
	m.report(m.paramsQuiet(at, params, sc)...)
}

func (m *Model) paramsQuiet(at syntax.Item, params []syntax.Param, sc scope) []error {
	var errs []error
	for _, p := range params {
		e, err := m.entityAt(at, p.Type, sc)
		if err != nil {
			errs = append(errs, err)
		}
		if e != nil {
			sc.givens[p.Name] = e
		}
	}
	return errs
}

func (m *Model) addGiven(g *syntax.Given, sc scope) {
	rel, err := m.givenRel(g, sc)
	if err != nil {
		m.report(err)
	}
	if g.Mult == "*" {
		m.checkSetGiven(g, sc)
	}
	if rel != nil {
		m.relGivens[g] = rel
	}
}

func (m *Model) givenQuiet(g *syntax.Given, sc scope) error {
	_, err := m.givenRel(g, sc)
	return err
}

// given を sc に足す。関係で決める given なら、たどった関係も返す。並行に動く処理からも呼べる（m を変えない）。
func (m *Model) givenRel(g *syntax.Given, sc scope) (*relGiven, error) {
	if sc.givens[g.Name] != nil || sc.sets[g.Name].entity != nil {
		return nil, resolveErrf(g, "\"%s\" is duplicate. give given and parameter names different names", g.Name)
	}
	if g.Mult == "*" {
		return nil, m.setGiven(g, sc)
	}
	if isRelation(g, sc) {
		rel, err := m.relationOf(g, sc)
		if rel != nil {
			sc.givens[g.Name] = rel.entity
			if sc.rels != nil {
				sc.rels[g.Name] = rel
			}
		}
		return rel, err
	}
	if len(g.Where) > 0 {
		return nil, m.conditionGiven(g, sc)
	}
	if g.Text == "" {
		return nil, resolveErrf(g, "given needs a description, in quotes, of which one it refers to")
	}
	e, err := m.entityAt(g, g.Type, sc)
	if e != nil {
		sc.givens[g.Name] = e
		sc.noteAbsent(g)
	}
	return nil, err
}

// 「entity」か「system.entity」を解決する。
func (m *Model) entity(at syntax.Item, typ []string, sc scope) *syntax.Entity {
	e, err := m.entityAt(at, typ, sc)
	if err != nil {
		m.report(err)
	}
	return e
}

// エラーを報告せずに、entityを解決する。解決できない名前は、名前の解決がすでに報告している。並行に動く処理からも呼べる。
func (m *Model) entityQuiet(typ []string, sc scope) (*syntax.Entity, error) {
	return m.entityAt(&quietAt, typ, sc)
}

// エラーを捨てる解決で、位置に使う。呼ぶたびに作らない。
var quietAt syntax.Node

// entityを解決する。エラーは、atの位置のものとして返す。
func (m *Model) entityAt(at syntax.Item, typ []string, sc scope) (*syntax.Entity, error) {
	sys, name := sc.sys, typ[0]
	switch len(typ) {
	case 1:
	case 2:
		if sys = m.Systems[typ[0]]; sys == nil {
			return nil, resolveErrf(at, "system \"%s\" does not exist", typ[0])
		}
		name = typ[1]
	default:
		return nil, resolveErrf(at, "an entity is referred to as \"name\" or \"system.name\". \"%s\" is too long", strings.Join(typ, "."))
	}
	e := sys.Entities[name]
	if e == nil {
		return nil, resolveErrf(at, "entity \"%s\" does not exist in system \"%s\"", name, sys.Name)
	}
	return e, nil
}

func (m *Model) resolveBody(items []syntax.Item, sc scope) { m.resolveItems(items, sc, false) }

// fresh の文のあとの文の並び（そこから呼ぶ process の中を含む）に、その given を引数で渡す呼び出しか送信があるか。
// 画面の process は、画面の given を名前のまま使えるので、引数で渡さなくても、同じ名前で数える。
func (m *Model) freshPasses(items []syntax.Item, name string, sc scope, seen map[*syntax.Process]bool) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Call:
			if len(it.Target) == 2 && contains(it.Args, name) {
				return true
			}
			if len(it.Target) == 1 {
				p := sc.sys.Processes[it.Target[0]]
				for _, scr := range sc.sys.chain(sc.screen) {
					if scr.Processes[it.Target[0]] != nil {
						p = scr.Processes[it.Target[0]]
					}
				}
				if p != nil && !seen[p] {
					seen[p] = true
					inner := name
					for j, a := range it.Args {
						if a == name && j < len(p.Params) {
							inner = p.Params[j].Name
						}
					}
					if m.freshPasses(p.Body, inner, sc, seen) {
						return true
					}
				}
			}
			if m.freshPasses(it.Body, name, sc, seen) {
				return true
			}
		case *syntax.Send:
			if contains(it.Args, name) {
				return true
			}
		case *syntax.When:
			if m.freshPasses(it.Body, name, sc, seen) {
				return true
			}
		case *syntax.Tx:
			if m.freshPasses(it.Body, name, sc, seen) {
				return true
			}
		}
	}
	return false
}

// inCallは、itemsがcallの{ }の直下であること。policyの名前は、そこにだけ書ける。
func (m *Model) resolveItems(items []syntax.Item, sc scope, inCall bool) {
	// describeは、entry、on、doの本体の先頭の階層にだけ書ける。whenやcallのブロックの中には書けない。
	// invariantも、本体の先頭の階層にだけ書ける。検査は、トリガーが終わった時点で、本体の先頭の階層と、screenの直下のものを検査する。
	nested := func(body []syntax.Item) {
		for _, x := range body {
			switch x := x.(type) {
			case *syntax.Describe:
				m.errf(x, "describe cannot be written here. write it outside a block, at the top of the body of an entry, on, or do")
			case *syntax.Invariant:
				m.errf(x, "invariant cannot be written inside when, call, or tx. write it at the top of the body of an entry, on, or do, or directly under screen")
			}
		}
	}
	for i, it := range items {
		switch it := it.(type) {
		case *syntax.Given:
			m.addGiven(it, sc)
		case *syntax.Invariant:
			m.resolveExpr(it, it.Expr, sc)
		case *syntax.When:
			if it.Cond != nil {
				m.resolveExpr(it, it.Cond, sc)
			}
			nested(it.Body)
			m.resolveBody(it.Body, sc)
		case *syntax.Move:
			if set, ok := sc.sets[it.Target[0]]; ok {
				m.resolveSetMove(it, set, sc)
				continue
			}
			m.resolveMove(it, sc)
		case *syntax.SetChange:
			m.resolveSetChange(it, sc)
		case *syntax.Call:
			m.resolveCall(it, sc)
			nested(it.Body)
			m.resolveItems(it.Body, sc, true)
		case *syntax.Send:
			if len(it.Target) != 2 {
				m.errf(it, "the destination of send is another system. write \"send system.name()\"")
				continue
			}
			m.resolveRemote(it, it.Target, it.Args, sc)
		case *syntax.Cancel:
			if !it.All {
				m.resolveCancel(it, sc)
			}
		case *syntax.Create:
			if it.Mult == "*" {
				m.resolveCreateEach(it, sc)
			}
		case *syntax.Delete:
			if !it.All {
				continue
			}
			if set, ok := sc.sets[it.Target[0]]; ok && len(it.Target) == 1 {
				m.resolveSetDelete(it, set, sc)
				continue
			}
			var e *syntax.Entity
			if len(it.Target) == 2 {
				e = sc.givens[it.Target[0]]
			}
			r, msg := m.deleteAllTarget(e, it.Target)
			if msg != "" {
				m.errf(it, "%s", msg)
				continue
			}
			if m.deleteAlls == nil {
				m.deleteAlls = map[*syntax.Delete]*refEnd{}
			}
			m.deleteAlls[it] = r
		case *syntax.Fresh:
			if m.freshSuffixes == nil {
				m.freshSuffixes = map[string]string{}
			}
			m.freshSuffixes[freshSuffix(it)] = it.Name
			if sc.givens[it.Name] == nil {
				m.errf(it, "%s %q: there is no given with this name. %s points a given of this screen or this trigger at an untouched record", syntax.KwFresh, it.Name, syntax.KwFresh)
			} else if !m.freshPasses(items[i+1:], it.Name, sc, map[*syntax.Process]bool{}) {
				// 付け替えが効くのは、同じ文の並びの残りと、そこから呼ぶ process と entry だけ。when のブロックの中で書いて、
				// ブロックの外で呼ぶ形を、黙って通さない（2026-12-28）
				m.errf(it, "%s %q has no effect: no call after it in the same block passes %q. write %s in the same block as the call, before it", syntax.KwFresh, it.Name, it.Name, syntax.KwFresh)
			}
		case *syntax.PolicyUse:
			if !inCall {
				m.errf(it, "policy %q is used outside a call. write it inside the { } of the call whose fails it handles", it.Name)
			}
			found := sc.sys.Policies[it.Name] != nil
			for _, scr := range sc.sys.chain(sc.screen) {
				found = found || scr.Policies[it.Name] != nil
			}
			if !found {
				m.errf(it, "policy \"%s\" has no definition. define it in the system, this screen, or a parent screen", it.Name)
			}
		case *syntax.Go:
			m.resolveGo(it, sc)
		case *syntax.Tx:
			nested(it.Body)
			m.resolveBody(it.Body, sc)
		}
	}
	// 上の解決で決まった指す先を読むので、あとで記録する
	for _, it := range items {
		m.recordLifecycle(it, sc)
	}
}

func (m *Model) hasTrigger(sys *System, name string) bool {
	if sys.Triggers[name] != nil || sys.Entries[name] != nil {
		return true
	}
	for _, scr := range sys.Screens {
		if scr.Triggers[name] != nil {
			return true
		}
	}
	return false
}

func (m *Model) resolveGo(g *syntax.Go, sc scope) {
	if g.To == "back" && g.Screen != "" {
		if sc.sys.Screens[g.Screen] == nil {
			m.errf(g, "screen \"%s\" does not exist in system \"%s\"", g.Screen, sc.sys.Name)
		}
		return
	}
	if g.To != "screen" {
		return
	}
	scr := sc.sys.Screens[g.Screen]
	if scr == nil {
		m.errf(g, "screen \"%s\" does not exist in system \"%s\"", g.Screen, sc.sys.Name)
		return
	}
	m.checkArgs(g, "screen", g.Screen, g.Args, len(scr.Def.Params), sc)
	// 同じトップレベルの画面の中の入れ子の画面へのgoは、親のstateを移すだけなので、push も replace も書かない。
	// それ以外は、トップレベルの画面を離れるので、離れた画面を残すか無くすかを書く。
	nested := sc.screen != nil && scr.Parent != "" && sc.sys.topOf(scr) == sc.sys.topOf(sc.screen)
	switch {
	case nested && g.Mode != "":
		m.errf(g, "%q is a screen nested in the current screen. write \"go %s\" without push, replace, or reset", g.Screen, g.Screen)
	case !nested && g.Mode == "":
		m.errf(g, "go to screen %q must say push, replace, or reset. write \"go push %s\" to keep this screen for go back, \"go replace %s\" to close it, or \"go reset %s\" to close every screen", g.Screen, g.Screen, g.Screen, g.Screen)
	}
	// 入れ子のscreenへのgoは、親のstateを、そのscreenを含む値へ移す。遷移元は、どの値でもよい。
	var slots []slot
	for sl := scr.In; sl.State != nil; sl = m.nest[sl.State] {
		slots = append([]slot{sl}, slots...)
	}
	if len(slots) == 0 || m.goMoves[g] != nil {
		return
	}
	if m.goMoves == nil {
		m.goMoves, m.goMove = map[*syntax.Go][]*syntax.Move{}, map[*syntax.Move]*syntax.State{}
	}
	for _, sl := range slots {
		mv := &syntax.Move{Node: syntax.Node{Kind: "move", Line: g.Line, Path: g.Path}, Target: []string{sl.State.Name}, To: sl.Value}
		for _, v := range sl.State.Values {
			mv.From = append(mv.From, v.Name)
		}
		m.goMoves[g] = append(m.goMoves[g], mv)
		m.goMove[mv] = sl.State
	}
}

func (m *Model) checkArgs(at syntax.Item, kind, name string, args []string, want int, sc scope) {
	if len(args) != want {
		m.errf(at, "%s \"%s\" takes %d argument(s). %d given", kind, name, want, len(args))
	}
	for _, a := range args {
		if sc.givens[a] == nil {
			m.errf(at, "argument \"%s\" is not a given or a parameter", a)
		}
	}
}

func (m *Model) resolveCall(c *syntax.Call, sc scope) {
	switch {
	case c.Self:
		if !sc.inProcess {
			m.errf(c, "call self can only be written inside a process")
		}
	case c.Inline:
	case len(c.Target) == 1:
		name := c.Target[0]
		p := sc.sys.Processes[name]
		chain := sc.sys.chain(sc.screen)
		for i := len(chain) - 1; i >= 0; i-- {
			if chain[i].Processes[name] != nil {
				p = chain[i].Processes[name]
			}
		}
		if d := sc.sys.decisionFor(name, sc.screen); d != nil {
			m.checkArgs(c, "decision", name, c.Args, 0, sc)
			for _, it := range c.Body {
				switch it := it.(type) {
				case *syntax.When:
					if it.Outcome == "cancel" {
						m.errf(it, "a call of decision %q cannot be cancelled. it decides inside this system without waiting", name)
					}
				case *syntax.PolicyUse:
					m.errf(it, "a call of decision %q cannot use a policy. a policy handles the results of a call to another system", name)
				}
			}
			return
		}
		if p == nil {
			m.errf(c, "process \"%s\" has no definition. for an inline process, write \"call %s { }\" without \"( )\"", name, name)
			return
		}
		m.checkArgs(c, "process", name, c.Args, len(p.Params), sc)
	case len(c.Target) == 2:
		m.resolveRemote(c, c.Target, c.Args, sc)
	default:
		m.errf(c, "a call destination is referred to as \"name\" or \"system.name\". \"%s\" is too long", strings.Join(c.Target, "."))
	}
}

// 「system.operation」を解決する。
func (m *Model) resolveRemote(at syntax.Item, target, args []string, sc scope) {
	sys := m.Systems[target[0]]
	if sys == nil {
		m.errf(at, "system \"%s\" does not exist", target[0])
		return
	}
	if e := sys.Entries[target[1]]; e != nil {
		m.checkArgs(at, "entry", target[1], args, len(e.Params), sc)
		return
	}
	if op := sys.Operations[target[1]]; op != nil {
		m.checkArgs(at, "operation", target[1], args, len(op.Params), sc)
		return
	}
	m.errf(at, "\"%s\" is neither an entry nor an operation in system \"%s\"", target[1], sys.Name)
}

func (m *Model) resolveExpr(at syntax.Item, e syntax.Expr, sc scope) {
	switch e := e.(type) {
	case *syntax.Binary:
		m.resolveExpr(at, e.Left, sc)
		m.resolveExpr(at, e.Right, sc)
	case *syntax.Atom:
		if set, ok := sc.sets[e.Path[0]]; ok {
			if m.setAtoms == nil {
				m.setAtoms = map[*syntax.Atom]setOfRecords{}
			}
			m.setAtoms[e] = set
			m.resolveSetAtom(at, e, set.entity, sc)
			return
		}
		if len(e.Values) == 0 {
			if n := m.normAtom(e, sc); n != e {
				m.resolveExpr(at, n, sc)
				return
			}
			if w, err := m.walkPath(at, e.Path, sc); err == nil && w.ref != nil && w.multi {
				return // 多重度 * の関連端が空か、1件以上あるか
			}
			m.errf(at, "%s without \"is\" can be written only for a many or a reference of multiplicity *. %q is neither", e.Quant, strings.Join(e.Path, "."))
			return
		}
		if identity(e, sc) {
			if e.Path[0] == e.Values[0] {
				m.errf(at, "\"%s\" is being compared with itself", e.Path[0])
			} else if sc.givens[e.Path[0]] != sc.givens[e.Values[0]] {
				m.errf(at, "\"%s\" and \"%s\" are different entities. whether they are the same one can only be compared between givens of the same entity", e.Path[0], e.Values[0])
			}
			return
		}
		if len(e.Path) > 1 && sc.givens[e.Path[0]] != nil {
			if w, err := m.walkPath(at, e.Path, sc); err == nil && w.ref != nil {
				m.resolveRefCond(at, e, w, sc)
				return
			}
		}
		if e.Not {
			m.errf(at, "\"is not\" can only be written between givens. both \"%s\" and \"%s\" must be a given or a parameter", strings.Join(e.Path, "."), e.Values[0])
			return
		}
		st, many := m.state(at, e.Path, sc)
		if st == nil {
			return
		}
		if many && e.Quant == "" {
			m.errf(at, "\"%s\" is a many state. write none, any, or all at the start of the condition", strings.Join(e.Path, "."))
		}
		if !many && e.Quant != "" {
			m.errf(at, "\"%s\" is not a many state. %s cannot be written", strings.Join(e.Path, "."), e.Quant)
		}
		m.checkValueNames(at, st, e.Values)
	}
}

func (m *Model) resolveMove(mv *syntax.Move, sc scope) {
	if len(mv.Target) > 1 && sc.givens[mv.Target[0]] != nil {
		if w, err := m.walkPath(mv, mv.Target, sc); err == nil && w.ref != nil {
			m.resolveRefMove(mv, w, sc)
			return
		}
	}
	st, many := m.state(mv, mv.Target, sc)
	if st == nil {
		return
	}
	if len(mv.Target) > 1 {
		if owner := m.owner[sc.givens[mv.Target[0]]]; owner != sc.sys.Name {
			m.errf(mv, "\"%s\" is a state of an entity owned by system \"%s\". it cannot be changed from system \"%s\". to change it, call an entry or operation of system \"%[2]s\"", strings.Join(mv.Target, "."), owner, sc.sys.Name)
		}
	}
	if many && !mv.All {
		m.errf(mv, "\"%s\" is a many state. write \"move all\"", strings.Join(mv.Target, "."))
	}
	if !many && mv.All {
		m.errf(mv, "\"%s\" is not a many state. all cannot be written", strings.Join(mv.Target, "."))
	}
	from := mv.From
	if i := slices.Index(from, syntax.Others); i >= 0 && valueIndex(st, syntax.Others) == absent {
		m.errf(mv, "\"%s\" can be written only as a source value of a move of a reference. list the values of \"%s\"", syntax.Others, st.Name)
		from = slices.Delete(slices.Clone(from), i, i+1)
	}
	m.checkValueNames(mv, st, from)
	m.checkValueNames(mv, st, []string{mv.To})
	for _, fc := range mv.FromConds {
		if i := valueIndex(st, fc.Value); i != absent {
			m.checkNestConds(mv, st.Values[i], fc.Conds)
		}
	}
	if len(mv.Inits) == 0 {
		return
	}
	inner := map[string]*syntax.State{}
	for _, v := range st.Values {
		if v.Name != mv.To {
			continue
		}
		for _, it := range v.Items {
			if s, ok := it.(*syntax.State); ok {
				inner[s.Name] = s
			}
		}
	}
	for _, init := range mv.Inits {
		s := inner[init.Name]
		if s == nil {
			m.errf(mv, "state \"%s\" does not exist inside value \"%s\"", init.Name, mv.To)
			continue
		}
		m.checkValueNames(mv, s, []string{init.Value})
		if i := valueIndex(s, init.Value); i != absent {
			m.checkInits(mv, s.Values[i], init.Inner)
		}
	}
}

// 中の中のstateに決めた値（{ 商品の有無 = あり { 注文可否 = 注文不可 } }）を確かめる。
func (m *Model) checkInits(mv *syntax.Move, v *syntax.Value, inits []syntax.Init) {
	for _, in := range inits {
		var s *syntax.State
		for _, it := range v.Items {
			if x, ok := it.(*syntax.State); ok && x.Name == in.Name {
				s = x
			}
		}
		if s == nil {
			m.errf(mv, "state \"%s\" does not exist inside value \"%s\"", in.Name, v.Name)
			continue
		}
		m.checkValueNames(mv, s, []string{in.Value})
		if i := valueIndex(s, in.Value); i != absent {
			m.checkInits(mv, s.Values[i], in.Inner)
		}
	}
}

// 遷移元の値の中のstateの条件（{ 取消状態 is 取消中 }）を確かめる。中の中も。
func (m *Model) checkNestConds(at syntax.Item, v *syntax.Value, conds []syntax.NestCond) {
	for _, c := range conds {
		var inner *syntax.State
		for _, it := range v.Items {
			if s, ok := it.(*syntax.State); ok && s.Name == c.Name {
				inner = s
			}
		}
		if inner == nil {
			m.errf(at, "state \"%s\" does not exist inside value \"%s\"", c.Name, v.Name)
			continue
		}
		m.checkValueNames(at, inner, c.Values)
		if len(c.Inner) > 0 {
			if i := valueIndex(inner, c.Values[0]); i != absent {
				m.checkNestConds(at, inner.Values[i], c.Inner)
			}
		}
	}
}

// 遷移元の値 value に書いた、中のstateの条件。無ければnil。
func fromCondsOf(mv *syntax.Move, value string) []syntax.NestCond {
	for _, fc := range mv.FromConds {
		if fc.Value == value {
			return fc.Conds
		}
	}
	return nil
}

func (m *Model) checkValueNames(at syntax.Item, st *syntax.State, names []string) {
	for _, n := range names {
		found := false
		for _, v := range st.Values {
			found = found || v.Name == n
		}
		if !found {
			m.errf(at, "value \"%s\" does not exist in state \"%s\"", n, st.Name)
		}
	}
}

// stateを参照するパスを解決する。screenのstateは名前だけで参照し、そのscreenと親のscreenから探す。
// 親から、入れ子のscreenのstateは参照できない。entityのstateは
// 「given.state」か「given.many.state」で参照する。関連端をたどって「given.関連端.state」とも書ける。
// 2つ目の戻り値は、manyのstateか、多重度が * の関連端を通ったか（どちらも、any、none、all を書く）。
func (m *Model) state(at syntax.Item, path []string, sc scope) (*syntax.State, bool) {
	st, many, err := m.stateAt(at, path, sc)
	if err != nil {
		m.report(err)
	}
	return st, many
}

// エラーを報告せずに、stateを解決する。解決できない名前は、名前の解決がすでに報告している。並行に動く処理からも呼べる。
func (m *Model) stateQuiet(path []string, sc scope) (*syntax.State, bool, error) {
	return m.stateAt(&syntax.Node{}, path, sc)
}

// stateを解決する。エラーは、atの位置のものとして返す。
func (m *Model) stateAt(at syntax.Item, path []string, sc scope) (*syntax.State, bool, error) {
	if len(path) == 1 {
		if sc.screen == nil {
			return nil, false, resolveErrf(at, "state \"%s\" cannot be referred to here. outside a screen, refer to it as \"given name.state name\"", path[0])
		}
		for _, scr := range sc.sys.chain(sc.screen) {
			if st := scr.States[path[0]]; st != nil {
				return st, false, nil
			}
		}
		return nil, false, resolveErrf(at, "state \"%s\" does not exist in screen \"%s\" or any parent screen", path[0], sc.screen.Def.Name)
	}
	// 関連端の無い「given.state」は、多く読まれるので、名前の並びをたどらずに引く
	if len(m.refs) == 0 && len(path) == 2 {
		if e := sc.givens[path[0]]; e != nil {
			if st := findState(e.Items, path[1]); st != nil {
				return st, false, nil
			}
		}
	}
	w, err := m.walkPath(at, path, sc)
	if err != nil {
		return nil, false, err
	}
	if w.ref != nil {
		return nil, false, resolveErrf(at, "\"%s\" is a reference, not a state", strings.Join(path, "."))
	}
	return w.state, w.many || w.multi, nil
}

// fromが参照するトリガーを検査する。caseの条件は、経路を探索する検査で検査する。
func (m *Model) resolveUsecase(u *syntax.Usecase) {
	for _, it := range u.Items {
		f, ok := it.(*syntax.From)
		if !ok {
			continue
		}
		sys := m.Systems[f.Path[0]]
		if sys == nil {
			m.errf(f, "system \"%s\" does not exist", f.Path[0])
			continue
		}
		last := f.Path[len(f.Path)-1]
		switch len(f.Path) {
		case 1:
			m.errf(f, "write from as \"system.entry\" or \"system.screen.trigger\"")
		case 2:
			if sys.Entries[last] == nil && sys.Triggers[last] == nil {
				m.errf(f, "\"%s\" is neither an entry nor a trigger directly under system \"%s\"", last, sys.Name)
			}
		default:
			var scr *Screen
			for i, name := range f.Path[1 : len(f.Path)-1] {
				next := sys.Screens[name]
				if next == nil {
					m.errf(f, "screen \"%s\" does not exist in system \"%s\"", name, sys.Name)
					scr = nil
					break
				}
				if i > 0 && next.Parent != scr.Def.Name {
					m.errf(f, "screen \"%s\" is not inside screen \"%s\"", name, scr.Def.Name)
				}
				scr = next
			}
			if scr != nil && scr.Triggers[last] == nil {
				m.errf(f, "trigger \"%s\" does not exist in screen \"%s\"", last, scr.Def.Name)
			}
		}
	}
}

// shapeのfailに、not appliedかmaybe appliedが書いてあるかを検査する。
// 書くのは、そのshapeのsystemに、stateを変更するentryかoperation（moveがあるか、commandと書いたもの）があるときだけ。
func (m *Model) checkApplied() {
	for _, name := range sortedKeys(m.Shapes) {
		shape := m.Shapes[name]
		changer := ""
		for _, sname := range sortedKeys(m.Systems) {
			if sys := m.Systems[sname]; sys.Shape == name && changer == "" && changesState(sys) {
				changer = sname
			}
		}
		for _, it := range shape.Items {
			f, ok := it.(*syntax.ShapeFail)
			if !ok {
				continue
			}
			if changer != "" && f.Applied == "" {
				m.errf(f, "shape \"%s\"'s fail \"%s\" needs not applied or maybe applied. system \"%s\" has an entry or operation that changes state", name, f.Name, changer)
			}
			if changer == "" && f.Applied != "" {
				m.errf(f, "shape \"%s\"'s fail \"%s\" does not take %s applied. this shape's system has no entry or operation that changes state", name, f.Name, f.Applied)
			}
		}
	}
}

// 外から呼ばれるentryかoperationに、moveがあるかどうかを返す。
// entryが呼ぶprocessの中のmoveも数える。
func changesState(sys *System) bool {
	for _, op := range sys.Operations {
		if op.Effect == syntax.OpCommand {
			return true
		}
		for _, it := range op.Items {
			if o, ok := it.(*syntax.Outcome); ok && hasMove(o.Body) {
				return true
			}
		}
	}
	if len(sys.Entries) == 0 {
		return false
	}
	for _, e := range sys.Entries {
		if e.Effect == syntax.OpCommand || hasMove(e.Body) {
			return true
		}
	}
	for _, p := range sys.Processes {
		if hasMove(p.Body) {
			return true
		}
	}
	return false
}

func hasMove(items []syntax.Item) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Move, *syntax.SetChange:
			return true
		case *syntax.When:
			if hasMove(it.Body) {
				return true
			}
		case *syntax.Call:
			if hasMove(it.Body) {
				return true
			}
		case *syntax.Tx:
			if hasMove(it.Body) {
				return true
			}
		}
	}
	return false
}

// resultかfailか。エラーの文に使う。
func outcomeWord(o *syntax.Outcome) string {
	if o.Fail {
		return "fail"
	}
	return "result"
}

// entryに、commandかqueryが書いてあるかを検査する（2026-12-24）。operationと同じ規則。
// queryのentryは、moveを持てない（呼ぶprocessと、その中のtxも数える）。commandのoperationやentryを呼べない。
// 相手のstateを変えることを頼むentryは、読むだけではない。idempotentは、commandのentryにだけ意味がある。
func (m *Model) checkEntryEffects() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, name := range sortedKeys(sys.Entries) {
			e := sys.Entries[name]
			switch e.Effect {
			case "":
				m.errf(e, "entry %q needs %s or %s after its name. write %s if the call changes something in this system or another, or %s if it only reads", name, syntax.OpCommand, syntax.OpQuery, syntax.OpCommand, syntax.OpQuery)
			case syntax.OpQuery:
				if m.entryMoves(e) {
					m.errf(e, "entry %q is a %s, which only reads, but it moves a state, counting the processes it calls. write %s instead", name, syntax.OpQuery, syntax.OpCommand)
				} else if target := m.commandCallIn(sys, e.Body, map[*syntax.Process]bool{}); target != "" {
					m.errf(e, "entry %q is a %s, which only reads, but it calls %q, which is a %s. write %s instead", name, syntax.OpQuery, target, syntax.OpCommand, syntax.OpCommand)
				}
				if e.Idempotent {
					m.errf(e, "entry %q is a %s, which only reads, so idempotent has no meaning. remove idempotent", name, syntax.OpQuery)
				}
			}
		}
	}
}

// 文の中で、commandのoperationかentryを呼んでいれば、その呼び出し先（system.名前）を返す。呼ぶprocessの中も見る。
func (m *Model) commandCallIn(sys *System, items []syntax.Item, seen map[*syntax.Process]bool) string {
	for _, it := range items {
		var inner []syntax.Item
		switch it := it.(type) {
		case *syntax.Call:
			switch {
			case len(it.Target) == 2 && !it.Inline:
				if to := m.Systems[it.Target[0]]; to != nil {
					if op := to.Operations[it.Target[1]]; op != nil && op.Effect == syntax.OpCommand {
						return strings.Join(it.Target, ".")
					}
					if en := to.Entries[it.Target[1]]; en != nil && en.Effect == syntax.OpCommand {
						return strings.Join(it.Target, ".")
					}
				}
			case len(it.Target) == 1:
				if p := sys.Processes[it.Target[0]]; p != nil && !seen[p] {
					seen[p] = true
					if t := m.commandCallIn(sys, p.Body, seen); t != "" {
						return t
					}
				}
			}
			inner = it.Body
		case *syntax.When:
			inner = it.Body
		case *syntax.Tx:
			inner = it.Body
		case *syntax.Send:
			continue
		}
		if t := m.commandCallIn(sys, inner, seen); t != "" {
			return t
		}
	}
	return ""
}
