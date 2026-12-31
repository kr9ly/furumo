package model

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 処理の単位の種類。resultかfailの文を書くかどうかが、これで決まる。
type unitKind int

const (
	unitReturns unitKind = iota // entryと、systemの直下のprocess。すべての経路をresultかfailの文で終わらせる
	unitScreen                  // on、do、screenの中のprocess。resultかfailの文を書かない
	unitOutcome                 // operationの結果の中。moveだけを書く
)

// 処理の単位1つだけを見て判定できる検査を行う。
func (m *Model) checkUnit(kind unitKind, at syntax.Item, label string, body []syntax.Item, sc scope) {
	m.checkBlock(body, sc, kind, false, nil)
	if kind != unitReturns {
		return
	}
	if !m.terminates(body, sc) {
		m.errf(at, "%s has a path that ends without returning anything. end every path with result or fail", label)
	}
	kinds := map[string]string{}
	m.collectReturns(body, sc, func(r *syntax.Return) {
		k := returnKind(r.Fail)
		if prev := kinds[r.Name]; prev != "" && prev != k {
			m.errf(r, "%s uses %q as both a result and a fail", label, r.Name)
		}
		kinds[r.Name] = k
	})
}

func returnKind(fail bool) string {
	if fail {
		return "fail"
	}
	return "result"
}

// アノテーションを除いた文の並び。アノテーションが無ければ、並びを写さずに返す（容量を長さで切るので、足すと写る）。
// 返した並びの要素は、書き換えない。
func statements(items []syntax.Item) []syntax.Item {
	plain := len(items) > 0
	for _, it := range items {
		if _, ok := it.(*syntax.Annotation); ok {
			plain = false
			break
		}
	}
	if plain {
		return items[:len(items):len(items)]
	}
	var out []syntax.Item
	for _, it := range items {
		if _, ok := it.(*syntax.Annotation); !ok {
			out = append(out, it)
		}
	}
	return out
}

// inCallは、itemsがcallの{ }の中身であること。
// outerは、itemsを囲むwhenの条件。入れ子のwhenは「両方」の意味なので、分岐の組み合わせのうち、囲むwhenで除いたものは調べない。
func (m *Model) checkBlock(items []syntax.Item, sc scope, kind unitKind, inCall bool, outer []syntax.Expr) {
	stmts := statements(items)
	for i, it := range stmts {
		last := i == len(stmts)-1
		if i > 0 {
			sc = m.afterStmt(sc, stmts[i-1])
		}
		switch it := it.(type) {
		case *syntax.Return:
			if kind == unitScreen {
				m.errf(it, "a process inside on, do, or screen does not write a result or fail statement")
			}
			if !last {
				m.errf(stmts[i+1], "no statement can follow a result or fail statement. a process ends with a result or fail statement")
			}
		case *syntax.Show, *syntax.Ignore, *syntax.Go, *syntax.Cancel:
			// 画面のための文。entryとsystemの直下のprocessは、画面を持たない。
			if kind == unitReturns {
				m.errf(it, "%s cannot be written in an entry or a process directly under a system. it is a statement for a screen", screenStmt(it))
			}
		case *syntax.Never:
			if len(stmts) > 1 {
				m.errf(it, "only an annotation can share a block with never")
			}
		case *syntax.When:
			if it.Outcome == "cancel" {
				m.checkCancelWhen(it, sc, kind, inCall)
				continue
			}
			if it.Outcome == "fail" && kind == unitReturns && !m.terminates(it.Body, sc) {
				m.errf(it, "the block of when fail %s does not end with a result or fail statement. write the name even when returning the received fail as is", it.Name)
			}
			inner := outer
			if it.Cond != nil {
				inner = append(outer[:len(outer):len(outer)], it.Cond)
			}
			m.checkBlock(it.Body, sc, kind, false, keepOuter(inner, it.Body, sc))
		case *syntax.Call:
			if it.Self && !last {
				m.errf(stmts[i+1], "no statement can follow call self. make it the last statement in the block")
			}
			m.checkCall(it, sc, kind)
			m.checkBlock(it.Body, sc, kind, true, keepOuter(outer, it.Body, sc))
		case *syntax.Tx:
			m.checkBlock(it.Body, sc, kind, false, keepOuter(outer, it.Body, sc))
		}
	}
	outer = keepOuter(outer, stmts, sc)
	for _, fork := range forks(stmts, sc) {
		m.checkFork(fork, sc, outer)
	}
}

// そのscreen、親のscreen、systemの直下の順に、policyの定義を探す。
func (m *Model) policy(name string, sc scope) *syntax.PolicyDef {
	for _, scr := range sc.sys.chain(sc.screen) {
		if p := scr.Policies[name]; p != nil {
			return p
		}
	}
	return sc.sys.Policies[name]
}

// 処理の中のresultかfailの文を集める。使っているpolicyの中のものも含める。
func (m *Model) collectReturns(items []syntax.Item, sc scope, fn func(*syntax.Return)) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Return:
			fn(it)
		case *syntax.When:
			m.collectReturns(it.Body, sc, fn)
		case *syntax.Call:
			m.collectReturns(it.Body, sc, fn)
		case *syntax.Tx:
			m.collectReturns(it.Body, sc, fn)
		case *syntax.PolicyUse:
			if p := m.policy(it.Name, sc); p != nil {
				m.collectReturns(p.Items, sc, fn)
			}
		}
	}
}

// ブロックのすべての経路が、resultかfailの文で終わるかどうかを返す。
// neverのブロックは発生しないので、終わるものとして数える。call selfは、再実行なので、終わるものとして数える。
func (m *Model) terminates(items []syntax.Item, sc scope) bool {
	stmts := statements(items)
	for _, it := range stmts {
		switch it := it.(type) {
		case *syntax.Return, *syntax.Never:
			return true
		case *syntax.Call:
			if it.Self {
				return true
			}
			branches, all := 0, true
			for _, b := range it.Body {
				switch b := b.(type) {
				case *syntax.When:
					if b.Outcome == "result" || b.Outcome == "fail" {
						branches++
						all = all && m.terminates(b.Body, sc)
					}
				case *syntax.PolicyUse:
					if p := m.policy(b.Name, sc); p != nil {
						for _, w := range p.Items {
							if w, ok := w.(*syntax.When); ok {
								branches++
								all = all && m.terminates(w.Body, sc)
							}
						}
					}
				}
			}
			if branches > 0 && all {
				return true
			}
		case *syntax.Tx:
			if m.terminates(it.Body, sc) {
				return true
			}
		}
	}
	for _, fork := range forks(stmts, sc) {
		all := true
		for _, w := range fork {
			all = all && m.terminates(w.Body, sc)
		}
		if all {
			return true
		}
	}
	return false
}

// 呼び出し先が返すもの、または呼び出し元が受け取るもの。
type outcome struct {
	kind string // "result"か"fail"
	from string // どこから来たか。エラーの文面に使う
}

// 呼び出し先が返すものを集める。ほかのsystemを呼ぶときは、shapeのfailと、systemの直下のfailも含める。
func (m *Model) expected(c *syntax.Call, sc scope) map[string]outcome {
	out := map[string]outcome{}
	add := func(r *syntax.Return) { out[r.Name] = outcome{returnKind(r.Fail), ""} }
	if len(c.Target) == 1 {
		chain := sc.sys.chain(sc.screen)
		p := sc.sys.Processes[c.Target[0]]
		psc := scope{sys: sc.sys, givens: sc.givens}
		for i := len(chain) - 1; i >= 0; i-- {
			if q := chain[i].Processes[c.Target[0]]; q != nil {
				p, psc.screen = q, chain[i]
			}
		}
		if d := sc.sys.decisionFor(c.Target[0], sc.screen); d != nil {
			for _, it := range d.Items {
				if o, ok := it.(*syntax.Outcome); ok {
					out[o.Name] = outcome{returnKind(o.Fail), ""}
				}
			}
			return out
		}
		if p == nil {
			return nil
		}
		m.collectReturns(p.Body, psc, add)
		return out
	}
	sys := m.Systems[c.Target[0]]
	if sys == nil {
		return nil
	}
	if e := sys.Entries[c.Target[1]]; e != nil {
		m.collectReturns(e.Body, scope{sys: sys}, add)
	} else if op := sys.Operations[c.Target[1]]; op != nil {
		for _, it := range op.Items {
			if o, ok := it.(*syntax.Outcome); ok {
				out[o.Name] = outcome{returnKind(o.Fail), ""}
			}
		}
	} else {
		return nil
	}
	if sys == sc.sys {
		return out
	}
	if shape := m.Shapes[sys.Shape]; shape != nil {
		for _, it := range shape.Items {
			if f, ok := it.(*syntax.ShapeFail); ok && !isNever(sys.Fails[f.Name]) {
				out[f.Name] = outcome{"fail", "the fail of shape \"" + sys.Shape + "\""}
			}
		}
	}
	for name, f := range sys.Fails {
		if !isNever(f) {
			out[name] = outcome{"fail", "the fail directly under system \"" + sys.Name + "\""}
		}
	}
	return out
}

func isNever(f *syntax.SystemFail) bool {
	if f == nil {
		return false
	}
	for _, it := range f.Items {
		if _, ok := it.(*syntax.Never); ok {
			return true
		}
	}
	return false
}

// 呼び出し元が受け取るものと、呼び出し先が返すものを照合する。
func (m *Model) checkCall(c *syntax.Call, sc scope, kind unitKind) {
	if c.Self {
		return
	}
	received := map[string]outcome{}
	results, fails, cancels := 0, 0, 0
	for _, it := range c.Body {
		switch it := it.(type) {
		case *syntax.When:
			if it.Outcome == "cancel" {
				if cancels++; cancels > 1 {
					m.errf(it, "when cancel is written twice")
				}
				if c.Self || c.Inline || len(c.Target) != 2 {
					m.errf(it, "when cancel can only be written in a call to another system. write it on the call to another system inside the process")
				}
				continue
			}
			if it.Outcome == "" {
				continue
			}
			if prev, dup := received[it.Name]; dup && prev.from != "" {
				m.errf(it, "%q is handled both by %s and elsewhere. it cannot be overwritten. to handle it differently, write it all out without using a policy", it.Name, prev.from)
			} else if dup {
				m.errf(it, "%q is handled twice", it.Name)
			}
			received[it.Name] = outcome{it.Outcome, ""}
			if it.Outcome == "fail" {
				fails++
			} else {
				results++
			}
		case *syntax.PolicyUse:
			p := m.policy(it.Name, sc)
			if p == nil {
				continue
			}
			for _, w := range p.Items {
				w, ok := w.(*syntax.When)
				if !ok {
					continue
				}
				if _, dup := received[w.Name]; dup {
					m.errf(it, "%q is handled both by policy %q and elsewhere. it cannot be overwritten. to handle it differently, write it all out without using a policy", w.Name, it.Name)
				}
				received[w.Name] = outcome{"fail", "policy \"" + it.Name + "\""}
				fails++
				if kind == unitReturns && !m.terminates(w.Body, sc) {
					m.errf(it, "when fail %s of policy %q does not end with a result or fail statement. in an entry or a process directly under a system, end the when fail block with a result or fail statement", w.Name, it.Name)
				}
				if kind == unitScreen {
					m.collectReturns(w.Body, sc, func(r *syntax.Return) {
						m.errf(it, "policy %q contains a result or fail statement. it cannot be used in a process inside on, do, or screen", it.Name)
					})
				}
			}
		}
	}
	if c.Inline {
		if fails > 0 && results == 0 {
			m.errf(c, "call %s has a when fail but no when result. name the success case too", c.Target[0])
		}
		return
	}
	expected := m.expected(c, sc)
	if expected == nil {
		return
	}
	target := strings.Join(c.Target, ".")
	expResults, expFails := 0, 0
	for _, o := range expected {
		if o.kind == "fail" {
			expFails++
		} else {
			expResults++
		}
	}
	// failが無く、結果が1つ以下の処理は、whenを書かずに次の文へ進める。
	if len(received) == 0 && expFails == 0 && expResults <= 1 {
		return
	}
	for _, name := range sortedKeys(expected) {
		exp := expected[name]
		got, ok := received[name]
		switch {
		case !ok && exp.from != "":
			m.errf(c, "call %s() does not handle %q, %s", target, name, exp.from)
		case !ok:
			m.errf(c, "call %s() does not handle the %s %q", target, exp.kind, name)
		case got.kind != exp.kind:
			m.errf(c, "call %s() handles %q as %s. the callee returns it as %s", target, name, got.kind, exp.kind)
		}
	}
	for _, name := range sortedKeys(received) {
		if _, ok := expected[name]; ok {
			continue
		}
		if from := received[name].from; from != "" {
			m.errf(c, "call %s() uses %s, which handles %q. the callee does not return this", target, from, name)
		} else {
			m.errf(c, "call %s() handles %q. the callee does not return this", target, name)
		}
	}
}

// stmts[i]から始まる分岐を返す。stmts[i]がstateについてのwhenでなければnil。
// 分岐は、stateについてのwhenの並び。前のwhenまでに現れたstateを、1つも使わないwhenが来たら、
// そこから次の分岐が始まる。
// 関係をたどる名前は、関係で決めた given の名前に置き換えて比べる（canonPath）。
func forkAt(stmts []syntax.Item, i int, sc scope) []*syntax.When {
	var fork []*syntax.When
	used := map[string]bool{}
	for ; i < len(stmts); i++ {
		w, ok := stmts[i].(*syntax.When)
		if !ok || w.Cond == nil {
			break
		}
		paths := atomPaths(w.Cond, sc)
		shared := len(fork) == 0
		for _, p := range paths {
			shared = shared || used[p]
		}
		if !shared {
			break
		}
		for _, p := range paths {
			used[p] = true
		}
		fork = append(fork, w)
	}
	return fork
}

// 文の並びから、分岐を全部取り出す。
func forks(stmts []syntax.Item, sc scope) [][]*syntax.When {
	var out [][]*syntax.When
	for i := 0; i < len(stmts); i++ {
		if fork := forkAt(stmts, i, sc); fork != nil {
			out = append(out, fork)
			i += len(fork) - 1
		}
	}
	return out
}

func atoms(e syntax.Expr) []*syntax.Atom {
	switch e := e.(type) {
	case *syntax.Atom:
		return []*syntax.Atom{e}
	case *syntax.Binary:
		return append(atoms(e.Left), atoms(e.Right)...)
	}
	return nil
}

// 条件に現れるstateを、重複を除いて、名前の順に返す。
func atomPaths(e syntax.Expr, sc scope) []string {
	seen := map[string]bool{}
	for _, a := range atoms(e) {
		// 集合についての条件は、件の state を言う条件も、件があるかの条件と、同じ分岐になる
		if _, ok := sc.sets[a.Path[0]]; ok {
			seen[a.Path[0]] = true
			continue
		}
		seen[strings.Join(canonPath(a.Path, sc), ".")] = true
		// givenどうしの比較は、どちらの名前を左に書いても、同じ分岐になる。
		if a.Quant == "" && len(a.Path) == 1 && len(a.Values) == 1 {
			seen[pairKey(a)] = true
		}
	}
	return sortedKeys(seen)
}

// 分岐に現れるstate1つ。pointsは、そのstateが取りうるもの。
// manyのstateは、件数を持たずに、「それぞれの値について、0件か、1件以上か」で表す。
type axis struct {
	path   string
	prefix string
	st     *syntax.State
	many   bool
	values []string
	points int
	// 入れ子のstateで、親のstateも同じ分岐に現れる場合。
	// 親のstateがouterValueでない組み合わせでは、このstateは存在しない。
	// 存在しないことは、valuesの次の番号で表す。
	outer      int
	outerValue int
	// givenどうしの比較なら、比べる2つの名前。valuesは、同じレコードと、別のレコード。
	pair []string
	// 関連端なら true。values は、null（多重度 0..1 のとき）、指す先と同じ entity の given、どの given でもないレコード
	ref bool
	// 集合を受け取る given なら、件の種類。path は given の名前で、point は、含む種類のビットの並び
	kinds []setKind
}

func (ax axis) absent(point int) bool { return ax.outer >= 0 && point == len(ax.values) }

const maxCombos = 1 << 16

// 分岐のwhenが、重複せず、すべての組み合わせに一致するかを検査する。
func (m *Model) checkFork(fork []*syntax.When, sc scope, outer []syntax.Expr) {
	fork, outer = m.canonFork(fork, outer, sc)
	var axes []axis
	total := 1
	var all []*syntax.Atom
	// 数えられない形は、調べなかったことを知らせる
	skip := func(format string, args ...any) {
		m.notef(fork[0], format+", so the check of this when for gaps and overlaps was skipped", args...)
	}
	tooMany := func() { skip("its conditions make more than %d combinations", maxCombos) }
	for _, w := range fork {
		all = append(all, atoms(w.Cond)...)
	}
	for _, a := range all {
		path := strings.Join(a.Path, ".")
		if set, ok := sc.sets[a.Path[0]]; ok {
			if slices.ContainsFunc(axes, func(ax axis) bool { return ax.path == a.Path[0] }) {
				continue
			}
			kinds := m.setKinds(a.Path[0], set, all, sc)
			if kinds == nil {
				m.notef(fork[0], "the conditions on %q read a many reference or a record beyond a reference, or make more than %d kinds of records, so the check of this when for gaps and overlaps was skipped", a.Path[0], maxSetKinds)
				return
			}
			ax := axis{path: a.Path[0], outer: -1, kinds: kinds, points: 1 << len(kinds)}
			if total *= ax.points; total > maxCombos {
				tooMany()
				return
			}
			axes = append(axes, ax)
			continue
		}
		same := identity(a, sc)
		if same {
			path = pairKey(a)
		}
		dup := false
		for _, ax := range axes {
			dup = dup || ax.path == path
		}
		if dup {
			continue
		}
		if same {
			total *= 2
			axes = append(axes, axis{path: path, values: []string{"same instance", "different instance"}, points: 2, outer: -1, pair: strings.Split(path, "=")})
			continue
		}
		if len(m.refs) > 0 && len(a.Path) > 1 && sc.givens[a.Path[0]] != nil {
			if w, err := m.walkPath(&syntax.Node{}, a.Path, sc); err == nil && w.ref != nil {
				if w.multi {
					// 多重度 * の関連端は、many と同じく「相手ごとに、含むか」で数える。相手は、この分岐の条件に書いた
					// given と、どれでもないレコード。右側を書かない none と any は、相手のどれかを含むか
					ax := axis{path: path, prefix: strings.Join(a.Path[:len(a.Path)-1], "."), many: true, ref: true, outer: -1, values: setAxisValues(all, path)}
					ax.points = 1 << len(ax.values)
					if len(ax.values) > 12 {
						skip("the conditions on %q name more than 12 records", path)
						return
					}
					if total *= ax.points; total > maxCombos {
						tooMany()
						return
					}
					axes = append(axes, ax)
					continue
				}
				ax := axis{path: path, prefix: strings.Join(a.Path[:len(a.Path)-1], "."), ref: true, outer: -1, values: refAxisValues(w.ref, sc)}
				ax.points = len(ax.values)
				if total *= ax.points; total > maxCombos {
					tooMany()
					return
				}
				axes = append(axes, ax)
				continue
			}
		}
		st, many, _ := m.stateQuiet(a.Path, sc)
		if st == nil {
			// 隠れた存在の state は、内部の名前を出さず、レコードの名前で言う
			skip("%q is not a state or a reference that can be counted", strings.TrimSuffix(path, "."+syntax.ExistState))
			return
		}
		ax := axis{path: path, prefix: strings.Join(a.Path[:len(a.Path)-1], "."), st: st, many: many, points: len(st.Values), outer: -1}
		for _, v := range st.Values {
			ax.values = append(ax.values, v.Name)
		}
		if many {
			if len(ax.values) > 12 {
				skip("%q is a many state with more than 12 values", path)
				return
			}
			ax.points = 1 << len(ax.values)
		}
		if total *= ax.points; total > maxCombos {
			tooMany()
			return
		}
		axes = append(axes, ax)
	}
	sort.Slice(axes, func(i, j int) bool { return axes[i].path < axes[j].path })
	for i := range axes {
		sl, ok := m.nest[axes[i].st]
		if !ok || axes[i].many || axes[i].kinds != nil {
			continue
		}
		for j := range axes {
			if axes[j].st == sl.State && axes[j].prefix == axes[i].prefix {
				axes[i].outer, axes[i].outerValue = j, valueIndex(sl.State, sl.Value)
				axes[i].points++
				total = total / (axes[i].points - 1) * axes[i].points
			}
		}
	}

	point := make([]int, len(axes))
	var uncovered []string
	overlap := map[[2]int]string{}
	for n := 0; n < total; n++ {
		rest := n
		for i, ax := range axes {
			point[i] = rest % ax.points
			rest /= ax.points
		}
		valid := true
		for i, ax := range axes {
			if ax.outer >= 0 && (point[ax.outer] == ax.outerValue) == ax.absent(point[i]) {
				valid = false
			}
			if ax.kinds != nil && !possibleSet(ax.kinds, point[i]) {
				valid = false
			}
		}
		if !valid {
			continue
		}
		// 囲むwhenで除いた組み合わせは、この分岐に来ない
		for _, o := range outer {
			if v, known := evalKnown(o, axes, point); known && !v {
				valid = false
			}
		}
		if !valid {
			continue
		}
		var hit []int
		for i, w := range fork {
			if eval(w.Cond, axes, point) {
				hit = append(hit, i)
			}
		}
		if len(hit) == 0 {
			uncovered = append(uncovered, describe(axes, point))
		}
		for i := 1; i < len(hit); i++ {
			key := [2]int{hit[0], hit[i]}
			if overlap[key] == "" {
				overlap[key] = describe(axes, point)
			}
		}
	}
	if len(uncovered) > 0 {
		m.errf(fork[0], "no when matches this combination: %s. add a branch, or write never with a reason if it cannot happen", sample(uncovered))
	}
	var keys [][2]int
	for k := range overlap {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i][1] != keys[j][1] {
			return keys[i][1] < keys[j][1]
		}
		return keys[i][0] < keys[j][0]
	})
	for _, k := range keys {
		_, line := fork[k[0]].Pos()
		m.errf(fork[k[1]], "this when matches the same combination as the when at line %d: %s", line, overlap[k])
	}
}

func sample(list []string) string {
	if len(list) <= 3 {
		return strings.Join(list, ", ")
	}
	return fmt.Sprintf("%s, and %d more", strings.Join(list[:3], ", "), len(list)-3)
}

func describe(axes []axis, point []int) string {
	var parts []string
	for i, ax := range axes {
		if ax.absent(point[i]) {
			continue
		}
		if ax.kinds != nil {
			parts = append(parts, describeSet(ax, point[i]))
			continue
		}
		if ax.pair != nil {
			parts = append(parts, "\""+ax.pair[0]+"\" and \""+ax.pair[1]+"\" are "+ax.values[point[i]])
			continue
		}
		// レコードの有無の条件は、内部の state と値の名前でなく、furumospecの書き方で言う
		if name, ok := strings.CutSuffix(ax.path, "."+syntax.ExistState); ok && !ax.many {
			op := " is null"
			if ax.values[point[i]] == syntax.ExistYes {
				op = " is not null"
			}
			parts = append(parts, "\""+name+"\""+op)
			continue
		}
		if !ax.many {
			parts = append(parts, "\""+ax.path+"\" is \""+ax.values[point[i]]+"\"")
			continue
		}
		if ax.ref {
			// 多重度 * の関連端は、相手ごとに、含むか
			for j, v := range ax.values {
				if v == anyRecord {
					// 右側を書かない none と any だけの分岐は、集合が空か
					if point[i]&(1<<j) != 0 {
						parts = append(parts, "\""+ax.path+"\" contains a record")
					} else {
						parts = append(parts, "\""+ax.path+"\" contains no record")
					}
					continue
				}
				if point[i]&(1<<j) != 0 {
					parts = append(parts, "\""+ax.path+"\" contains \""+v+"\"")
				} else {
					parts = append(parts, "\""+ax.path+"\" does not contain \""+v+"\"")
				}
			}
			continue
		}
		var present []string
		for j, v := range ax.values {
			if point[i]&(1<<j) != 0 {
				present = append(present, v)
			}
		}
		if len(present) == 0 {
			parts = append(parts, "\""+ax.path+"\" has none")
		} else {
			parts = append(parts, "\""+ax.path+"\" has \""+strings.Join(present, "\" and \"")+"\"")
		}
	}
	return strings.Join(parts, ", and ")
}

// 囲むwhenの条件を、分岐の組み合わせで評価する。andでつないだstateの条件だけを読む。この分岐に現れないstateを読むか、
// ほかの形の条件なら、分からない（2つ目がfalse）。
func evalKnown(e syntax.Expr, axes []axis, point []int) (bool, bool) {
	switch e := e.(type) {
	case *syntax.Binary:
		if e.Kind != "and" {
			return false, false
		}
		l, lk := evalKnown(e.Left, axes, point)
		r, rk := evalKnown(e.Right, axes, point)
		switch {
		case lk && !l || rk && !r:
			return false, true
		case lk && rk:
			return true, true
		}
		return false, false
	case *syntax.Atom:
		if e.Quant != "" || e.Not {
			return false, false
		}
		path := strings.Join(e.Path, ".")
		for _, ax := range axes {
			if ax.path == path && ax.pair == nil && !ax.many {
				return eval(e, axes, point), true
			}
		}
	}
	return false, false
}

// 囲むwhenの条件のうち、itemsの中で値が変わりうるstateを読むものを外す。moveで変えるstateと、
// 同じsystemのprocessを呼ぶとき（中で変えうる）の全部。
func keepOuter(outer []syntax.Expr, items []syntax.Item, sc scope) []syntax.Expr {
	if len(outer) == 0 {
		return nil
	}
	moved := map[string]bool{}
	all := false
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				moved[strings.Join(it.Target, ".")] = true
			case *syntax.When:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			case *syntax.Call:
				if len(it.Target) == 1 && !it.Inline && sc.sys.decisionFor(it.Target[0], sc.screen) == nil {
					all = true
				}
				walk(it.Body)
			}
		}
	}
	walk(items)
	if all {
		return nil
	}
	var out []syntax.Expr
	for _, o := range outer {
		keep := true
		for _, a := range atoms(o) {
			keep = keep && !moved[strings.Join(a.Path, ".")]
		}
		if keep {
			out = append(out, o)
		}
	}
	return out
}

func eval(e syntax.Expr, axes []axis, point []int) bool {
	switch e := e.(type) {
	case *syntax.Binary:
		l, r := eval(e.Left, axes, point), eval(e.Right, axes, point)
		switch e.Kind {
		case "and":
			return l && r
		case "or":
			return l || r
		}
		return !l || r
	case *syntax.Atom:
		if i := slices.IndexFunc(axes, func(ax axis) bool { return ax.kinds != nil && ax.path == e.Path[0] }); i >= 0 {
			return evalSet(e, axes[i].kinds, point[i])
		}
		path := strings.Join(e.Path, ".")
		if e.Quant == "" && len(e.Path) == 1 && len(e.Values) == 1 {
			for i, ax := range axes {
				if ax.pair != nil && ax.path == pairKey(e) {
					return (point[i] == 0) != e.Not
				}
			}
		}
		for i, ax := range axes {
			if ax.path != path || ax.pair != nil {
				continue
			}
			in := func(v string) bool {
				if len(e.Values) == 0 {
					return true // 右側を書かない none と any は、相手のどれかを含むか
				}
				for _, x := range e.Values {
					if x == v {
						return true
					}
				}
				return false
			}
			if ax.absent(point[i]) {
				return false
			}
			if ax.ref && !ax.many {
				return in(ax.values[point[i]]) != e.Not
			}
			if !ax.many {
				return in(ax.values[point[i]])
			}
			anyIn, allIn := false, true
			for j, v := range ax.values {
				if point[i]&(1<<j) == 0 {
					continue
				}
				if in(v) {
					anyIn = true
				} else {
					allIn = false
				}
			}
			switch e.Quant {
			case "none":
				return !anyIn
			case "any":
				return anyIn
			}
			return allIn
		}
	}
	return false
}

// screenのstateの値に、見えるものが書いてあるかを調べる。
//
// 値に、show、入れ子のscreen、入れ子のstateのどれも無ければ、その値の間に何が見えるかが、決まっていない。
// ただし、値の中に2つ以上並べたstateの値は、調べない。
// 画面の振る舞いを一覧にした文書を作って、人が読んで見つける案があった。文書は作らず、検査にした。
func (m *Model) checkUnseen() {
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			if scr.Def == nil {
				continue
			}
			var walk func(items []syntax.Item, inValue bool)
			walk = func(items []syntax.Item, inValue bool) {
				// 値の中に並べたstateの値は、見えるものが無ければ、ほかのstateのいまの値が見えている（2026-12-28）。
				// 更新状態 の 更新なし のように、兄弟の show が見えるもの全部を言う値には、show を書かないのが、ふつうの書き方になる
				states := 0
				for _, it := range items {
					if _, ok := it.(*syntax.State); ok {
						states++
					}
				}
				for _, it := range items {
					st, ok := it.(*syntax.State)
					if !ok {
						continue
					}
					for _, v := range st.Values {
						seen := false
						for _, x := range v.Items {
							switch x.(type) {
							case *syntax.Show, *syntax.Screen, *syntax.State:
								seen = true
							}
						}
						if !seen && !(inValue && states > 1) {
							m.notef(v, "value %q of %q in screen %q has no show. what is visible during this value is not decided", v.Name, st.Name, name)
						}
						walk(v.Items, true)
					}
				}
			}
			walk(scr.Def.Items, false)
		}
	}
}

// 画面のための文の、キーワードを返す。
func screenStmt(it syntax.Item) string {
	switch it := it.(type) {
	case *syntax.Show:
		return it.Kind
	case *syntax.Ignore:
		return it.Kind
	case *syntax.Go:
		return it.Kind
	case *syntax.Cancel:
		return it.Kind
	}
	return ""
}

// when cancelを書いた場所と、中に書いた文を調べる。
// 中には、move、when、neverだけを書ける。キャンセルは、go push で離れた画面が裏にあるあいだにも起きるので、
// 画面のための文（go、show）は書けない。callとsendは、キャンセルの時点で新しく処理を始めることになるので、書けない。
func (m *Model) checkCancelWhen(w *syntax.When, sc scope, kind unitKind, inCall bool) {
	if !inCall {
		m.errf(w, "when cancel can only be written inside the { } of a call")
		return
	}
	if kind == unitReturns {
		m.errf(w, "when cancel cannot be written in an entry or a process directly under a system. a call there is not cancelled")
		return
	}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		stmts := statements(items)
		for _, it := range stmts {
			switch it := it.(type) {
			case *syntax.Move, *syntax.Show:
				// show は、止められたときに見えるもの。cancel の文で止められたときは、画面は表にある
			case *syntax.Never:
				if len(stmts) > 1 {
					m.errf(it, "only an annotation can share a block with never")
				}
			case *syntax.When:
				if it.Cond == nil {
					m.errf(it, "when %s cannot be written in when cancel. write only move, show, when, and never", it.Outcome)
					continue
				}
				walk(it.Body)
			case *syntax.Given, *syntax.Describe, *syntax.Invariant:
				// ほかの検査が、書ける場所を報告する
			default:
				m.errf(it, "%s cannot be written in when cancel. write only move, show, when, and never", kindOf(it))
			}
		}
		for _, fork := range forks(stmts, sc) {
			m.checkFork(fork, sc, nil)
		}
	}
	walk(w.Body)
}

// 文の種類の名前を返す。
func kindOf(it syntax.Item) string {
	switch it := it.(type) {
	case *syntax.Call:
		return it.Kind
	case *syntax.Send:
		return it.Kind
	case *syntax.Go:
		return it.Kind
	case *syntax.Show:
		return it.Kind
	case *syntax.Ignore:
		return it.Kind
	case *syntax.Return:
		return it.Kind
	case *syntax.Cancel:
		return it.Kind
	case *syntax.Tx:
		return it.Kind
	case *syntax.PolicyUse:
		return it.Kind
	}
	return "this statement"
}
