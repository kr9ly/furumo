package model

import (
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 前の手順が作ったレコードを、ユースケースのトリガーが1件の given で受け取る形。同じレコードかは、setup の結び方で
// 決まる（レコードの番号が同じ）。その given の値は、テストする人が準備する値でなく、作る手順の式で決まる。
// create の { } も after も書かない値は、何であっても条件が成り立つ行だけを出す（valchainfree.go）。

// 前の手順が作るレコード。
type madeRec struct {
	num  int    // 作る手順の番号
	name string // create の名前
}

// setup で行う手順が作るレコード。レコードの番号ごと。
func madeRecords(cs *caseSteps) map[string]madeRec {
	out := map[string]madeRec{}
	for i := range cs.prior {
		sp := &cs.prior[i]
		for j := range sp.trace {
			if name := madeRecord(&sp.trace[j]); name != "" && sp.others[name] != "" {
				out[sp.others[name]] = madeRec{sp.num, name}
			}
		}
	}
	return out
}

// 項目 it がトリガーの1件の given の値で、その given が前の手順の作るレコードなら、そのレコード。
func (m *Model) madeGivenItem(cs *caseSteps, made map[string]madeRec, it int32) (string, madeRec, bool) {
	vl := m.vals
	x := &vl.items[it]
	if x.src != srcEntity || x.parent >= 0 || x.kind == vMany || x.coll != "" || x.aux > 0 || x.hop != "" || len(x.srcRefs) != 1 {
		return "", madeRec{}, false
	}
	rec := vl.recordOfItem(&cs.trigger, it)
	mr, ok := made[rec]
	return rec, mr, ok && rec != ""
}

// 項目 it の値を、作る手順が書く式と、書く時点。書かなければ式は nil。ほかの書き込みが同じ項目にあれば、ok が偽。
// 前の手順が作る、別のレコードへの書き込みは、このレコードの値を変えない。
func (m *Model) receivedValue(steps []chainStep, made map[string]madeRec, mr madeRec, it int32, g *vBlock, tm *vTimes) (f *fNode, at int8, ok bool) {
	vl := m.vals
	base := vl.unqualified(it)
	for _, st := range steps {
		for _, ar := range st.afters {
			a := vl.blocks[ar.block].afters[ar.idx]
			for _, t := range a.tos {
				if a.born != nil || vl.unqualified(t.item) != base || st.num == mr.num && writesRecord(t, mr.name) {
					continue
				}
				another := false
				for _, o := range made {
					another = another || o != mr && st.num == o.num && writesRecord(t, o.name)
				}
				if !another {
					return nil, 0, false
				}
			}
			for _, is := range a.iss {
				if vl.unqualified(is.item) == base {
					return nil, 0, false
				}
			}
		}
	}
	f, at = m.writtenValue(steps, mr.num, mr.name, base, it, g, tm)
	if f == nil {
		// 値を書かない項目。範囲の端が定数でなければ、扱わない
		_, _, ok = vl.kidEnds(it)
		return nil, 0, ok
	}
	return f, at, true
}

// トリガーの、entity の1件の given が受け取るレコードの、create の名前と、値を書かない項目。1件の given の全部が、
// 前の手順が作るレコードを受け取り、まとまり g が読むその値を扱えるときだけ、ok が真。1件の given が無ければ、空で真。
func (m *Model) receivedRecords(cs *caseSteps, entity *syntax.Entity, steps []chainStep, g *vBlock, tm *vTimes) (map[string][]int32, bool) {
	sp := &cs.trigger
	if sp.seq == nil {
		return nil, false
	}
	var givens []string
	for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			return nil, false
		}
		walkLowerItems(body, func(x syntax.Item) {
			if gv, isGiven := x.(*syntax.Given); isGiven && gv.Set == nil && gv.Mult != "*" {
				if e, _ := m.givenEntity(gv, sc); e == entity {
					givens = append(givens, gv.Name)
				}
			}
		})
	}
	made := madeRecords(cs)
	out := map[string][]int32{}
	for _, name := range givens {
		rec := sp.named[name]
		mr, ok := made[rec]
		if !ok {
			// 作るレコードと別のレコードは、準備する given のまま。どのレコードか分からなければ、扱わない
			if rec == "" {
				return nil, false
			}
			continue
		}
		free := []int32{}
		for _, it := range g.use {
			if r, _, ok := m.madeGivenItem(cs, made, it); ok && r == rec {
				f, _, ok := m.receivedValue(steps, made, mr, it, g, tm)
				if !ok {
					return nil, false
				}
				if f == nil {
					free = append(free, it)
				}
			}
		}
		out[mr.name] = free
	}
	return out, true
}

// まとまり g の、前の手順が作ったレコードの値を、作る手順の式とつなぐ。
func (m *Model) linkMadeGivens(ch *vChain, cs *caseSteps, steps []chainStep, g *vBlock, tm *vTimes) {
	made := madeRecords(cs)
	if len(made) == 0 {
		return
	}
	for name, rec := range cs.trigger.named {
		if _, ok := made[rec]; ok {
			if ch.madeGivens == nil {
				ch.madeGivens = map[string]bool{}
			}
			ch.madeGivens[name] = true
		}
	}
	for _, it := range g.use {
		_, mr, ok := m.madeGivenItem(cs, made, it)
		if !ok {
			continue
		}
		f, at, ok := m.receivedValue(steps, made, mr, it, g, tm)
		if !ok {
			continue
		}
		if ch.madeItems == nil {
			ch.madeItems = map[int32]bool{}
		}
		ch.madeItems[it] = true
		if f == nil {
			ch.free = append(ch.free, freeKid{coll: -1, kid: it})
			if ch.freeGivens == nil {
				ch.freeGivens = map[int32]bool{}
			}
			ch.freeGivens[it] = true
			continue
		}
		tm.ends[it] = append(tm.ends[it], at)
		ch.made = append(ch.made, f)
		m.sumKids(f, -1, ch)
	}
}

// 項目 it が、受け取る given の項目の、名前を付けない元の項目か。作る手順の after は、元の項目に値を書く。
func (ch *vChain) receivedAs(vl *valueLayer, it int32) bool {
	for i := range ch.madeItems {
		if i != it && vl.unqualified(i) == it {
			return true
		}
	}
	return false
}

// まとまり g が、前の手順が作ったレコードの値を読むか。
func (m *Model) readsReceived(cs *caseSteps, g *vBlock) bool {
	made := madeRecords(cs)
	return slices.ContainsFunc(g.use, func(it int32) bool {
		_, _, ok := m.madeGivenItem(cs, made, it)
		return ok
	})
}

// トリガーの given の名前 name が、前の手順が作るレコードか。
func madeName(cs *caseSteps, name string) bool {
	_, ok := madeRecords(cs)[cs.trigger.named[name]]
	return ok
}

// 準備する given のレコードが、集合の、作る要素（終わりの k 個）でない要素であることの式。given ごとに、件数が n の
// ときの式を足す。値の項目の無い集合は、件数が足りることだけを言う。
func (vl *valueLayer) preparedMembers(names []string, coll int32, kids []int32, n, k int) []*fNode {
	count := vref{item: coll, count: true}
	out := []*fNode{leaf(lit{kind: lDiff, x: zeroRef, y: count, c: -int64(k + len(names))})}
	for _, name := range names {
		var same []int32
		for _, kid := range kids {
			same = append(same, vl.changedRecord(kid, name))
		}
		if len(kids) == 0 {
			continue
		}
		var by []*fNode
		for i := 1; i <= n-k; i++ {
			var parts []*fNode
			for j, kid := range kids {
				if same[j] != kid {
					parts = append(parts, vl.sameValue(same[j], vref{item: kid, copy: int16(i)}))
				}
			}
			by = append(by, fAndOf(parts...))
		}
		out = append(out, fOrOf(by...))
	}
	return out
}
