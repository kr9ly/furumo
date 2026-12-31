package model

import (
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 前の手順が集合 coll を変えるのが、条件に合うレコードを作ることだけなら、作るレコードを返す。
// 作るレコードは、トリガーの時点の集合の要素の、終わりの k 個にする。最初の集合は、その前の要素である。始めに置くと、
// 「条件に合うレコードが1件以上ある」の行が要素の1番に置くレコードと重なる。件数は解くまで決まらないので、件数ごとの
// 「または」にする。
//
// 作るレコードの項目の値は、create の { } と after が書く。書かない項目は free に入れる（valchainfree.go）。扱わない形は
// ok が偽（表の下で、つながないと言う）。
func (m *Model) createdOnly(coll int32, cs *caseSteps, steps []chainStep, g *vBlock, tm *vTimes, priorReads map[int32]bool) (made *fNode, free []freeKid, k int, ok bool) {
	vl := m.vals
	it := &vl.items[coll]
	if priorReads[coll] || !it.setGiven() {
		return nil, nil, 0, false
	}
	ents, _, _, found := m.setEntities(coll)
	if !found {
		return nil, nil, 0, false
	}
	entity, rels, states, ok := m.setRelations(it.coll)
	if !ok {
		return nil, nil, 0, false
	}
	// トリガーの1件の given が作るレコードと同じ種類なら、前の手順が作ったレコードを受け取る形だけを扱う
	received, ok := m.receivedRecords(cs, entity, steps, g, tm)
	if !ok {
		return nil, nil, 0, false
	}
	// 集合の中の項目
	var kids []int32
	for i := range vl.items {
		if x := &vl.items[i]; x.parent == coll && x.aux == 0 {
			if x.kind == vText {
				return nil, nil, 0, false
			}
			kids = append(kids, int32(i))
		}
	}
	var records [][]*fNode // 作るレコードごとの、項目の式（要素の番号を付ける前）
	names := map[string]bool{}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			return nil, nil, 0, false
		}
		creates := map[string]*syntax.Create{}
		for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
			body, _, sc, found := m.valueTrigger(tr)
			// 作るほかに、集合を変える文があれば、扱わない
			if !found || m.changeIn(withoutDeletes(withoutCreates(body)), sc, ents) != "" {
				return nil, nil, 0, false
			}
			walkLowerItems(body, func(x syntax.Item) {
				if c, isCreate := x.(*syntax.Create); isCreate {
					creates[c.Name] = c
				}
			})
		}
		for j := range sp.trace {
			name := madeRecord(&sp.trace[j])
			if name == "" {
				continue
			}
			e, _ := m.stepRecord(sp, name)
			if e == nil || e != entity && ents[e] {
				return nil, nil, 0, false
			}
			if e != entity {
				continue
			}
			c := creates[name]
			if c == nil || c.Mult != "" {
				return nil, nil, 0, false
			}
			// 作るレコードが state の条件に合うかは、create の { } の値で決まる。書いていなければ、扱わない
			match := true
			for _, st := range states {
				i := slices.IndexFunc(c.Inits, func(in syntax.Init) bool { return in.Name == st[0] })
				if i < 0 {
					return nil, nil, 0, false
				}
				match = match && c.Inits[i].Value == st[1]
			}
			if !match {
				// given が受け取るレコードは、トリガーの経路が集合に含まれると言う
				if _, ok := received[name]; ok {
					return nil, nil, 0, false
				}
				continue
			}
			names[name] = true
			for _, r := range rels {
				// 作るレコードの関連端が、条件の相手と同じレコードを指す
				same := slices.ContainsFunc(c.Inits, func(in syntax.Init) bool { return in.Name == r[0] && in.Value == r[1] })
				a, b := sp.named[r[1]], cs.trigger.named[r[1]]
				if !same || a != b && (a != "" && b != "" || sp.setup) {
					return nil, nil, 0, false
				}
			}
			k++
			if k > maxCopies {
				return nil, nil, 0, false
			}
			var values []*fNode
			for _, kid := range kids {
				f := m.createdValue(steps, sp.num, name, kid, g, tm)
				if f == nil {
					// 値を書かない項目。範囲の端が定数でなければ、扱わない
					if _, _, ok := vl.kidEnds(kid); !ok {
						return nil, nil, 0, false
					}
					fk := freeKid{coll: coll, kid: kid, i: k - 1}
					// このレコードを受け取る given の項目は、要素の項目と同じ値
					for _, it := range received[name] {
						if vl.unqualified(it) == vl.unqualified(vl.items[kid].base) {
							fk.same = append(fk.same, it)
						}
					}
					free = append(free, fk)
					continue
				}
				values = append(values, f)
			}
			records = append(records, values)
		}
	}
	if k == 0 {
		return nil, nil, 0, false
	}
	// 作ったレコードのほかに、前の手順が同じ entity の値を書けば、扱わない
	written := vl.writtenBesides(steps, slices.Collect(maps.Keys(names)))
	if m.writesEntity(written, entity) {
		return nil, nil, 0, false
	}
	// 作るレコードと別の、準備する1件の given が集合に含まれるなら、含むのは、作る要素でない要素
	var prepared []string
	if cs.trigger.seq != nil && cs.trigger.state != nil {
		for _, x := range m.setMembers(cs.trigger.seq, cs.trigger.state)[coll] {
			if _, ok := received[x.name]; !ok && !madeName(cs, x.name) {
				prepared = append(prepared, x.name)
			}
		}
	}
	count := vref{item: coll, count: true}
	var by []*fNode
	for n := k; n <= maxCopies; n++ {
		parts := []*fNode{eqNode(vAtom{l: lit{kind: lDiff, x: count, y: zeroRef, c: int64(n)}, quant: -1})}
		for i, values := range records {
			for _, f := range values {
				parts = append(parts, copyNode(vl, f, coll, int16(n-k+i+1)))
			}
		}
		for _, f := range free {
			for _, it := range f.same {
				parts = append(parts, vl.sameValue(it, vref{item: f.kid, copy: int16(n - k + f.i + 1)}))
			}
		}
		if len(prepared) > 0 {
			parts = append(parts, vl.preparedMembers(prepared, coll, kids, n, k)...)
		}
		by = append(by, fAndOf(parts...))
	}
	for i := range free {
		free[i].k = k
	}
	return fOrOf(by...), free, k, true
}

// 本体から、create の文と、create が作る文（作ったレコードの関連端と state の move）を除く。
func withoutCreates(body []syntax.Item) []syntax.Item {
	born := map[string]bool{}
	walkLowerItems(body, func(x syntax.Item) {
		if c, ok := x.(*syntax.Create); ok {
			born[c.Name] = true
		}
	})
	return dropItems(body, func(x syntax.Item) bool {
		switch x := x.(type) {
		case *syntax.Create:
			return true
		case *syntax.Move:
			return x.Created || born[x.Target[0]]
		}
		return false
	})
}

// 手順 num で作るレコード name の、集合の中の項目 kid の値の式。create の { } か、同じ手順の after が書く。
// after が書けば、そちらがあとの値。書かなければ nil。
func (m *Model) createdValue(steps []chainStep, num int, name string, kid int32, g *vBlock, tm *vTimes) *fNode {
	out, _ := m.writtenValue(steps, num, name, m.vals.unqualified(m.vals.items[kid].base), kid, g, tm)
	return out
}

// 手順 num で作るレコード name の、元の項目 base の値を、項目 item に置いた式と、書く時点。
func (m *Model) writtenValue(steps []chainStep, num int, name string, base, item int32, g *vBlock, tm *vTimes) (*fNode, int8) {
	vl := m.vals
	var out *fNode
	var at int8
	for _, born := range []bool{true, false} {
		for _, st := range steps {
			if st.num != num {
				continue
			}
			for _, ar := range st.afters {
				a := vl.blocks[ar.block].afters[ar.idx]
				if (a.born != nil) != born || born && strings.TrimPrefix(a.decl.Call[1], "create ") != name {
					continue
				}
				for _, t := range a.tos {
					if vl.unqualified(t.item) == base && (born || writesRecord(t, name)) {
						x := t
						x.item = item
						out, at = tm.afterEqNode(g, &x, st.at), st.at
					}
				}
			}
		}
	}
	return out, at
}

// 作るレコードの式が読む、ほかの集合の要素の項目を ch.madeKids に入れる（合計が読む、前の手順の集合の項目）。
func (m *Model) sumKids(f *fNode, coll int32, ch *vChain) {
	vl := m.vals
	for _, k := range nodeItems(f, nil) {
		it := &vl.items[k]
		if it.parent < 0 || it.parent == coll || it.aux > 0 || slices.Contains(ch.madeKids[it.parent], k) {
			continue
		}
		if ch.madeKids == nil {
			ch.madeKids = map[int32][]int32{}
		}
		ch.madeKids[it.parent] = append(ch.madeKids[it.parent], k)
	}
}

// after の書き先が、レコード name の項目か（「新しい注文.合計」）。
func writesRecord(t vAfterTo, name string) bool {
	return t.decl != nil && len(t.decl.Item) == 2 && t.decl.Item[0] == name
}

// 条件で選ぶ集合 name の entity と、条件の「関連端 is given」の組と、「state is 値」の組。ほかの形の条件があれば
// ok が偽。
func (m *Model) setRelations(name string) (entity *syntax.Entity, rels, states [][2]string, ok bool) {
	for _, set := range m.starSets {
		if set.given.Name != name {
			continue
		}
		entity, rels, states = set.entity, nil, nil
		var walk func(x syntax.Expr) bool
		walk = func(x syntax.Expr) bool {
			switch x := x.(type) {
			case nil:
				return true
			case *syntax.Binary:
				return x.Kind == "and" && walk(x.Left) && walk(x.Right)
			case *syntax.Compare:
				if x.Op != "is" || x.Right == nil || len(x.Right.Path) != 1 || len(x.Left.Path) != 1 {
					return false
				}
				if m.refs[set.entity][x.Left.Path[0]] == nil {
					states = append(states, [2]string{x.Left.Path[0], x.Right.Path[0]})
					return true
				}
				rels = append(rels, [2]string{x.Left.Path[0], x.Right.Path[0]})
				return true
			}
			return false
		}
		if !walk(set.given.Set) {
			return nil, nil, nil, false
		}
	}
	return entity, rels, states, entity != nil
}

// ev が1件のレコードの create なら、その名前。
func madeRecord(ev *traceEvent) string {
	if ev.kind != "move" || ev.moved != syntax.ExistYes {
		return ""
	}
	name, found := strings.CutSuffix(ev.key, "."+syntax.ExistState)
	if !found {
		return ""
	}
	return name
}

// 値の組から、集合 coll の要素の終わりの k 個（前の手順が作るレコード）を除く。
func withoutCreated(vl *valueLayer, md *vModel, coll int32, k int) *vModel {
	out := *md
	n := 0
	for _, a := range md.ints {
		if a.ref.item == coll && a.ref.count && a.ref.copy == 0 {
			n = int(a.v)
		}
	}
	filter := func(as []vAssign) []vAssign {
		var kept []vAssign
		for _, a := range as {
			switch {
			case a.ref.item == coll && a.ref.count:
				a.v -= int64(k)
			case a.ref.copy > 0 && vl.items[a.ref.item].parent == coll:
				if int(a.ref.copy) > n-k {
					continue
				}
			}
			kept = append(kept, a)
		}
		return kept
	}
	out.ints, out.enums = filter(md.ints), filter(md.enums)
	return &out
}

// 値の組から、集合の件数より後ろの要素を除く。作るレコードの式は件数ごとの「または」なので、どの件数でも使わない要素の
// 値が組に残り、要素の条件を見るときにレコードとして数えてしまう。
func withinCount(vl *valueLayer, md *vModel, colls map[int32]int) *vModel {
	n := map[int32]int64{}
	for _, a := range md.ints {
		if _, ok := colls[a.ref.item]; ok && a.ref.count && a.ref.at == 0 && a.ref.copy == 0 {
			n[a.ref.item] = a.v
		}
	}
	filter := func(as []vAssign) []vAssign {
		var kept []vAssign
		for _, a := range as {
			if a.ref.copy > 0 {
				if c, ok := n[vl.items[a.ref.item].parent]; ok && int64(a.ref.copy) > c {
					continue
				}
			}
			kept = append(kept, a)
		}
		return kept
	}
	out := *md
	out.ints, out.enums = filter(md.ints), filter(md.enums)
	return &out
}

// まとまり gi の集合にレコードを作る手順で、作るレコードの項目を書く after か、値の分岐がある、ほかのまとまり。
// その集合を手順のあいだでつなげる（createdOnly が通る）ときだけ返す。つながないのに取り込むと、値を書くだけの手順の列と
// 期待値が、このまとまりの表に出る。all は前の手順ごとの、全部のまとまりの after。
func (m *Model) sourceGroups(gi int, cs *caseSteps, all []chainStep, trigHits []pathHit, priorReads map[int32]bool) []int {
	vl := m.vals
	var out []int
	// 前の手順が作ったレコードを受け取る given の値を書く after が、ほかのまとまりにあれば、取り込む
	made := madeRecords(cs)
	for _, it := range vl.groups[gi].use {
		_, mr, ok := m.madeGivenItem(cs, made, it)
		if !ok {
			continue
		}
		if f, _, _ := m.receivedValue(all, made, mr, it, vl.groups[gi], &vTimes{}); f == nil {
			continue
		}
		for _, st := range all {
			for _, ar := range st.afters {
				a := vl.blocks[ar.block].afters[ar.idx]
				if h := int(vl.groupOf[ar.block]); h != gi && !slices.Contains(out, h) && slices.ContainsFunc(a.tos, func(t vAfterTo) bool { return vl.unqualified(t.item) == vl.unqualified(it) }) {
					out = append(out, h)
				}
			}
		}
	}
	for _, c := range vl.stepItemsUsed(trigHits, nil) {
		if x := &vl.items[c]; x.kind != vMany || x.coll == "" {
			continue
		}
		// このまとまりの after だけで値が決まるなら、ほかは要らない
		read := map[int32]bool{}
		for _, i := range vl.groups[gi].use {
			if vl.items[i].parent == c {
				read[vl.unqualified(vl.items[i].base)] = true
			}
		}
		if _, _, _, ok := m.createdOnly(c, cs, all, vl.groups[gi], &vTimes{}, priorReads); !ok {
			continue
		}
		for _, st := range all {
			for _, h := range st.hits {
				if g := int(vl.groupOf[vl.points[h.point].block]); g != gi && !slices.Contains(out, g) {
					out = append(out, g)
				}
			}
			for _, ar := range st.afters {
				a := vl.blocks[ar.block].afters[ar.idx]
				h := int(vl.groupOf[ar.block])
				if h == gi || a.born != nil || slices.Contains(out, h) {
					continue
				}
				for _, t := range a.tos {
					if t.decl != nil && len(t.decl.Item) == 2 && read[vl.unqualified(t.item)] {
						out = append(out, h)
						break
					}
				}
			}
		}
	}
	return out
}

// 前の手順の after が書く項目のうち、create の { } と、作るレコード names への書き込みを除いたもの。
func (vl *valueLayer) writtenBesides(steps []chainStep, names []string) map[int32]bool {
	written := map[int32]bool{}
	for _, st := range steps {
		for _, ar := range st.afters {
			a := vl.blocks[ar.block].afters[ar.idx]
			if a.born != nil {
				continue
			}
			for _, t := range a.tos {
				if !slices.ContainsFunc(names, func(n string) bool { return writesRecord(t, n) }) {
					written[t.item] = true
				}
			}
			for _, is := range a.iss {
				written[is.item] = true
			}
		}
	}
	return written
}

// 前の手順が、entity のレコードを作るか（made）、削除するか（deleted）。
func (m *Model) priorRecords(cs *caseSteps, entity *syntax.Entity) (made, deleted []string) {
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			continue
		}
		for j := range sp.trace {
			for _, x := range []struct {
				name string
				to   *[]string
			}{{madeRecord(&sp.trace[j]), &made}, {deletedRecord(&sp.trace[j]), &deleted}} {
				if x.name == "" {
					continue
				}
				if e, _ := m.stepRecord(sp, x.name); e == entity || e == nil {
					*x.to = append(*x.to, x.name)
				}
			}
		}
	}
	return made, deleted
}

// 前の手順が、集合 c のレコードを削除するか、作るだけなら、つなぐ材料を ch に入れて linked を呼ぶ。両方をするときは、
// 両方がつなげるときだけ。片方だけでは、削除するレコードが最初の集合に無いか、作るレコードが数に入らない。
func (m *Model) linkChangedSet(ch *vChain, c int32, cs *caseSteps, steps []chainStep, g *vBlock, tm *vTimes, wrote, priorReads map[int32]bool, linked func()) {
	vl := m.vals
	var made, deleted []string
	if vl.items[c].setGiven() {
		for _, set := range m.starSets {
			if set.given.Name == vl.items[c].coll {
				made, deleted = m.priorRecords(cs, set.entity)
				break
			}
		}
	}
	// 作るレコードへの書き込みは、削除する側の判定では、書き込みに数えない
	others := wrote
	if len(made) > 0 {
		others = vl.writtenBesides(steps, made)
	}
	names, removed := m.removedOnly(c, cs, others, priorReads)
	f, free, k, created := m.createdOnly(c, cs, steps, g, tm, priorReads)
	if !removed && !created || len(made) > 0 && !created || len(deleted) > 0 && !removed {
		return
	}
	linked()
	if removed {
		if ch.removed == nil {
			ch.removed = map[int32][]includedGiven{}
		}
		ch.removed[c] = names
	}
	if created {
		ch.free = append(ch.free, free...)
		if ch.created == nil {
			ch.created = map[int32]int{}
		}
		ch.created[c] = k
		ch.made = append(ch.made, f)
		m.sumKids(f, c, ch)
	}
}
