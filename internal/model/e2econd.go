package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテストで残すテストケースの条件（e2e のブロックの中の case）。2026-12-24に決めた。
//
// 条件は、経路の途中の when ではなく、テストケースが決まったあとの事実を指す。同じ state を見る when が経路の中に2か所あっても、
// どちらかを決めずに書ける。条件どうしは「かつ」で、並べる順に意味は無い。furumoは、テストケースを作ったあとで、
// 全部の条件が成り立つものだけを残す。経路を選び直したり、まとめたりはしない。
//   - case entity名.state is 値: テストケースの事前条件の、そのデータの値。setup や、ユースケースのトリガーより前の手順が書いたデータは、書いた値。
//     事前条件のデータが1つに決まらない（どの値でも通る）テストケースでは、取りうる値の全部が、条件の値に入っているときだけ成り立つ
//   - case 名前 is null / is not null: テストケースの事前条件で、given の名前のレコードが存在するか。トリガーの when と同じ形
//   - case system名.operation is 結果: テストケースの中（ユースケースのトリガーの経路、手順、setup で行ったテストケース）で、外部システムの
//     operation が返した結果。成功の結果（事前条件の欄に書かないもの）も指せる
//
// 限界: 同じ entity の2件（2つの given）にまたがる記録の条件は、どちらか1件でも合えば合う。同じ operation が、setup の中と
// ユースケースのトリガーの経路の両方で呼ばれて、結果が違うときも、どれか1つでも合えば合う（docs/views.md）。

// 条件1つを、何についての条件かに直したもの。
type e2eCond struct {
	c      *syntax.Case
	st     *syntax.State   // 記録の条件
	values map[int]bool    // 記録の条件の値
	op     string          // 外の結果の条件。"system\x00operation"
	names  map[string]bool // 外の結果の条件の、結果の名前
	record string          // レコードが存在するかの条件の、given の名前
	exists bool            // その条件が、存在する（is not null）か
}

// テストケース1つの事実。
type caseFacts struct {
	rec map[*syntax.State]map[int]bool
	ops map[string]map[string]bool
	// given の名前ごとの、レコードが存在するか
	records map[string]map[bool]bool
}

// e2e の条件を、名前を解決して返す。解決できなければ、エラーにして、その条件を返さない。report が false なら、エラーにしない。
func (m *Model) e2eConds(cases []*syntax.Case, report bool) []e2eCond {
	var out []e2eCond
	errf := func(at syntax.Item, format string, args ...any) {
		if report {
			m.errf(at, format, args...)
		}
	}
	for _, c := range cases {
		a := c.Cond
		if a != nil && len(a.Path) == 1 && a.Quant == "" && len(a.Values) == 1 && a.Values[0] == syntax.Null {
			out = append(out, e2eCond{c: c, record: a.Path[0], exists: a.Not})
			continue
		}
		if a == nil || len(a.Path) != 2 || a.Quant != "" || a.Not {
			errf(c, "an e2e condition is written as \"case entity.state is value\", \"case system.operation is result\", \"case name is null\" or \"case name is not null\"")
			continue
		}
		name := strings.Join(a.Path, ".")
		if sys := m.Systems[a.Path[0]]; sys != nil {
			if sys.Entries[a.Path[1]] != nil && m.hasContent(sys) {
				errf(c, "e2e condition %q names an entry of system %q, whose result the data decides. write a condition on the data instead, as in \"case 注文.状況 is …\"", name, sys.Name)
				continue
			}
			op := sys.Operations[a.Path[1]]
			if op == nil {
				errf(c, "e2e condition %q: system %q has no operation %q", name, sys.Name, a.Path[1])
				continue
			}
			valid := map[string]bool{}
			for _, it := range op.Items {
				if o, ok := it.(*syntax.Outcome); ok {
					valid[o.Name] = true
				}
			}
			if sh := m.Shapes[sys.Shape]; sh != nil {
				for _, it := range sh.Items {
					if f, ok := it.(*syntax.ShapeFail); ok {
						valid[f.Name] = true
					}
				}
			}
			names := map[string]bool{}
			ok := true
			for _, v := range a.Values {
				if !valid[v] {
					errf(c, "e2e condition %q: operation %q does not return %q. it returns: %s", name, a.Path[1], v, strings.Join(sortedKeys(valid), ", "))
					ok = false
				}
				names[v] = true
			}
			if ok {
				out = append(out, e2eCond{c: c, op: a.Path[0] + "\x00" + a.Path[1], names: names})
			}
			continue
		}
		st := m.entityState(a.Path[0], a.Path[1])
		if st == nil {
			errf(c, "e2e condition %q: there is no entity %q with state %q, and no system %q", name, a.Path[0], a.Path[1], a.Path[0])
			continue
		}
		values := map[int]bool{}
		ok := true
		for _, v := range a.Values {
			i := valueIndex(st, v)
			if i == absent {
				var have []string
				for _, x := range st.Values {
					have = append(have, x.Name)
				}
				errf(c, "e2e condition %q: state %q has no value %q. it has: %s", name, st.Name, v, strings.Join(have, ", "))
				ok = false
				continue
			}
			values[i] = true
		}
		if ok {
			out = append(out, e2eCond{c: c, st: st, values: values})
		}
	}
	return out
}

// entityの名前と、その中のstateの名前（入れ子のstateも含む）から、stateの宣言を返す。
func (m *Model) entityState(entity, state string) *syntax.State {
	var find func(items []syntax.Item) *syntax.State
	find = func(items []syntax.Item) *syntax.State {
		for _, it := range items {
			st, ok := it.(*syntax.State)
			if !ok {
				continue
			}
			if st.Name == state {
				return st
			}
			for _, v := range st.Values {
				if got := find(v.Items); got != nil {
					return got
				}
			}
		}
		return nil
	}
	for _, name := range sortedKeys(m.Systems) {
		if e := m.Systems[name].Entities[entity]; e != nil {
			if st := find(e.Items); st != nil {
				return st
			}
		}
	}
	return nil
}

// 条件が、テストケースについて成り立つか。2つ目の戻り値は、テストケースに、その条件についての事実があるか。
func (c e2eCond) holds(f caseFacts) (holds, about bool) {
	if c.record != "" {
		set, ok := f.records[c.record]
		if !ok {
			return false, false
		}
		return len(set) == 1 && set[c.exists], true
	}
	if c.st != nil {
		set, ok := f.rec[c.st]
		if !ok || len(set) == 0 {
			return false, false
		}
		for i := range set {
			if !c.values[i] {
				return false, true
			}
		}
		return true, true
	}
	got, ok := f.ops[c.op]
	if !ok {
		return false, false
	}
	for n := range got {
		if c.names[n] {
			return true, true
		}
	}
	return false, true
}

// E2Eテストのテストケース1つの事実を集める。事前条件のデータ（setup と、ユースケースのトリガーより前の手順が書いた値を重ねる）と、
// 外部システムの operation が返した結果（ユースケースのトリガーの経路、手順、setup で行ったテストケース）。
func (m *Model) factsOf(sq sequence, p keptPath, sr stepResult) caseFacts {
	f := caseFacts{rec: map[*syntax.State]map[int]bool{}, ops: map[string]map[string]bool{}}
	for st, set := range originByState(p, nil) {
		f.rec[st] = set
	}
	written := map[*syntax.State]int{}
	for _, s := range p.setup {
		for st, i := range s.writes {
			written[st] = i
		}
		m.addOps(f.ops, s.c.p.trace)
		for _, t := range s.traces {
			m.addOps(f.ops, t)
		}
	}
	for st, i := range m.stepWrites(sq, p, sr) {
		written[st] = i
	}
	for st, i := range written {
		f.rec[st] = map[int]bool{i: true}
	}
	f.records = map[string]map[bool]bool{}
	for key, set := range p.origin {
		name, ok := strings.CutSuffix(key, "."+syntax.ExistState)
		v := p.vars[key]
		if !ok || v == nil {
			continue
		}
		f.records[name] = map[bool]bool{}
		for i := range set {
			f.records[name][v.st.Values[i].Name == syntax.ExistYes] = true
		}
	}
	m.addOps(f.ops, p.trace)
	for _, t := range m.stepTraces(sq, p, sr) {
		m.addOps(f.ops, t)
	}
	return f
}

// 手順の中で呼んだ entry の経路と、手順が直接受け取った、外部システムの結果。
func (m *Model) stepTraces(sq sequence, p keptPath, sr stepResult) [][]traceEvent {
	_, e := m.e2eKey(sq, p, sr)
	if e == nil {
		return nil
	}
	var out [][]traceEvent
	r := m.replay(e, p, m.replayChoices(p, sr), sr.cancelPick)
	for ci, ch := range sr.choices {
		if ch.when == nil {
			continue // 待つのをやめた呼び出し。結果を受け取っていない
		}
		if !m.entryCall(ch.call) {
			if len(ch.call.Target) == 2 {
				out = append(out, []traceEvent{
					{kind: "call", from: sq.system, to: ch.call.Target[0], callee: ch.call.Target[1]},
					{kind: "return", from: ch.call.Target[0], to: sq.system, label: ch.when.Name, fail: ch.when.Outcome == "fail"},
				})
			}
			continue
		}
		if best := r.picks[ci]; best != nil {
			out = append(out, best.trace)
		}
	}
	return out
}

// 経路の中の、外部システムの operation の呼び出しと、返った結果を、ops に足す。
func (m *Model) addOps(ops map[string]map[string]bool, trace []traceEvent) {
	var stack []traceEvent
	for _, ev := range trace {
		switch ev.kind {
		case "call":
			stack = append(stack, ev)
		case "return":
			for i := len(stack) - 1; i >= 0; i-- {
				c := stack[i]
				if c.to != ev.from || c.from != ev.to {
					continue
				}
				stack = stack[:i]
				if sys := m.Systems[c.to]; sys != nil && !m.hasContent(sys) && c.callee != "" && sys.Operations[c.callee] != nil {
					k := c.to + "\x00" + c.callee
					if ops[k] == nil {
						ops[k] = map[string]bool{}
					}
					ops[k][ev.label] = true
				}
				break
			}
		}
	}
}

// E2Eテストのテストケースにする経路から、e2e の条件に合わないものを外す。
func (m *Model) filterE2E(sq sequence, paths []keptPath, blk *syntax.E2EBlock) []keptPath {
	conds := m.e2eConds(blk.Conds, false)
	if len(conds) == 0 || len(conds) != len(blk.Conds) {
		return paths
	}
	var out []keptPath
	for _, q := range paths {
		p, sr, ok := m.casePath(sq, q)
		if !ok {
			continue
		}
		f := m.factsOf(sq, p, sr)
		all := true
		for _, c := range conds {
			if h, _ := c.holds(f); !h {
				all = false
				break
			}
		}
		if all {
			out = append(out, q)
		}
	}
	return out
}

// e2e の条件を検査する。名前の誤り、どのテストケースにも関わらない条件、合うテストケースが1つも無いシナリオ。
func (m *Model) checkE2EConds() {
	seen := map[*syntax.Scenario]bool{}
	for _, sq := range m.seqs {
		if seen[sq.scen] {
			continue
		}
		seen[sq.scen] = true
		for b, blk := range sq.scen.E2EBlocks {
			m.checkE2EBlock(sq, b+1, blk)
		}
	}
}

// e2e のブロック1つの条件を検査する。エラーは、条件の行か、ブロックの行を指す。
func (m *Model) checkE2EBlock(sq sequence, b int, blk *syntax.E2EBlock) {
	{
		if len(blk.Conds) == 0 {
			return
		}
		conds := m.e2eConds(blk.Conds, true)
		if len(conds) != len(blk.Conds) || m.calledInside(sq.from) {
			return
		}
		var facts []caseFacts
		for _, q := range m.unfilteredPaths(sq, b) {
			p, sr, ok := m.casePath(sq, q)
			if !ok {
				continue
			}
			if _, cells := m.testCase(sq, p); cells == nil {
				continue
			}
			facts = append(facts, m.factsOf(sq, p, sr))
		}
		if len(facts) == 0 {
			return
		}
		bad := false
		for _, c := range conds {
			about := c.record == ""
			for _, f := range facts {
				_, a := c.holds(f)
				about = about || a
			}
			if !about {
				m.errf(c.c, "e2e condition on %q is not about any end-to-end test case of scenario %q: no test case starts from whether that record exists. name a given of the trigger", c.record, sq.scen.Name)
				return
			}
		}
		for _, c := range conds {
			about := false
			for _, f := range facts {
				_, a := c.holds(f)
				about = about || a
			}
			if !about {
				bad = true
				name := strings.Join(c.c.Cond.Path, ".")
				if c.st != nil {
					m.errf(c.c, "e2e condition %q is not about any end-to-end test case of scenario %q: no test case starts from that data. a condition names the data its test cases start from, or an operation of an external system that they call", name, sq.scen.Name)
				} else {
					m.errf(c.c, "e2e condition %q is not about any end-to-end test case of scenario %q: no test case calls it. a condition names the data its test cases start from, or an operation of an external system that they call", name, sq.scen.Name)
				}
			}
		}
		if bad {
			return
		}
		for _, f := range facts {
			all := true
			for _, c := range conds {
				h, _ := c.holds(f)
				all = all && h
			}
			if all {
				return
			}
		}
		{
			var have []string
			for _, c := range conds {
				vals := map[string]bool{}
				if c.record != "" {
					for _, f := range facts {
						for yes := range f.records[c.record] {
							if yes {
								vals["not null"] = true
							} else {
								vals["null"] = true
							}
						}
					}
					have = append(have, fmt.Sprintf("%s is %s", c.record, strings.Join(sortedKeys(vals), " | ")))
					continue
				}
				for _, f := range facts {
					if c.st != nil {
						for i := range f.rec[c.st] {
							vals[c.st.Values[i].Name] = true
						}
					} else {
						for n := range f.ops[c.op] {
							vals[n] = true
						}
					}
				}
				list := sortedKeys(vals)
				sort.Strings(list)
				have = append(have, fmt.Sprintf("%s is %s", strings.Join(c.c.Cond.Path, "."), strings.Join(list, " | ")))
			}
			m.errf(blk, "no end-to-end test case of scenario %q meets the conditions of this e2e block. its test cases have: %s", sq.scen.Name, strings.Join(have, "; "))
		}
	}
}
