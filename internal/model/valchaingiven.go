package model

import "github.com/kr9ly/furumo/internal/syntax"

// 前の手順が作ったレコードを、ユースケースのトリガーが1件の given で受け取る形。同じレコードかは、setup の結び方で
// 決まる（レコードの番号が同じ）。その given の値は、テストする人が準備する値でなく、作る手順の式で決まる。
// create の { } も after も書かない値があれば、つながない。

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

// 項目 it の値を、作る手順が書く式と、書く時点。書かないか、ほかの書き込みが同じ項目にあれば nil。前の手順が作る、
// 別のレコードへの書き込みは、このレコードの値を変えない。
func (m *Model) receivedValue(steps []chainStep, made map[string]madeRec, mr madeRec, it int32, g *vBlock, tm *vTimes) (*fNode, int8) {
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
					return nil, 0
				}
			}
			for _, is := range a.iss {
				if vl.unqualified(is.item) == base {
					return nil, 0
				}
			}
		}
	}
	return m.writtenValue(steps, mr.num, mr.name, base, it, g, tm)
}

// トリガーの、entity の1件の given が受け取るレコードの、create の名前。1件の given の全部が、前の手順が作るレコードを
// 受け取り、まとまり g が読むその値が全部決まるときだけ、ok が真。1件の given が無ければ、空で真。
func (m *Model) receivedRecords(cs *caseSteps, entity *syntax.Entity, steps []chainStep, g *vBlock, tm *vTimes) (map[string]bool, bool) {
	sp := &cs.trigger
	if sp.seq == nil {
		return nil, false
	}
	var givens []string
	for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
		body, _, sc, ok := m.trigger(tr)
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
	out := map[string]bool{}
	for _, name := range givens {
		rec := sp.named[name]
		mr, ok := made[rec]
		if !ok {
			return nil, false
		}
		for _, it := range g.use {
			if r, _, ok := m.madeGivenItem(cs, made, it); ok && r == rec {
				if f, _ := m.receivedValue(steps, made, mr, it, g, tm); f == nil {
					return nil, false
				}
			}
		}
		out[mr.name] = true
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
		f, at := m.receivedValue(steps, made, mr, it, g, tm)
		if f == nil {
			continue
		}
		if ch.madeItems == nil {
			ch.madeItems = map[int32]bool{}
		}
		ch.madeItems[it] = true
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
