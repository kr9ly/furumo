package model

import (
	"fmt"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 経路から見た値の検査。
//
// usecase の検査が作った経路（m.seqs の all）を読み、経路が通った値の層の分岐（state の始める前の値と、呼び出しの結果）を、
// ブロックごとに（分岐点の番号, 行き先の集合）の並びにする。並びの条件の「かつ」が、その経路を通る値の範囲になる。
// 同じ並びの経路は、1回だけ解く（鍵は番号の並び）。手順の探索（起動から起点までの手順）は読まない。
//
// 調べるもの:
//   - 通れない経路: シナリオの全部の経路で、条件が成り立たない
//   - 例の値: ブロックの例の値の組が、どれかの成功の経路（fail を返さない経路）の条件を満たすか
//   - 同じ entity の given が2つある経路を通る、その entity の項目を使う呼び出しの結果の条件（どちらの1件の値か決まらない）

// 経路が通った分岐。dests は行き先の番号のビット。
type pathHit struct {
	point int32
	dests uint64
}

// ブロックごとの、経路の並び。
type blockPath struct {
	hits    []pathHit
	afters  []int32 // 経路が着いた after（ブロックの afters の番号）
	success bool
	seq     int // m.seqs の番号
	from    string
}

// 経路から分岐を読むための表。値のブロックの分岐点と after を、名前から引く。
type pathMaps struct {
	callPt  map[string]int32
	statePt map[*syntax.State]int32
	afterAt map[string][]afterRef
	// 同じ state を2つの given で読んだ分岐点と、その given の名前（報告のため）
	sharedPts   []int32
	sharedNames []string
}

type afterRef struct{ block, idx int32 }

func (m *Model) newPathMaps() *pathMaps {
	vl := m.vals
	pm := &pathMaps{callPt: map[string]int32{}, statePt: map[*syntax.State]int32{}, afterAt: map[string][]afterRef{}}
	for i, pt := range vl.points {
		if pt.state != nil {
			pm.statePt[pt.state] = int32(i)
		} else {
			pm.callPt[pt.call[0]+"\x00"+pt.call[1]] = int32(i)
		}
	}
	for bi, b := range vl.blocks {
		for ai, a := range b.afters {
			key := a.call[0] + "\x00" + a.call[1]
			pm.afterAt[key] = append(pm.afterAt[key], afterRef{int32(bi), int32(ai)})
		}
	}
	return pm
}

// 経路1本が通った値の層の分岐（全部のブロック）と、着いた after と、fail を返さずに終わったか。並行でない処理。
// 分岐の並びは、state の始める前の値（キーの順）のあとに、呼び出しの結果（経路の順）。
func (m *Model) pathHitsOf(pm *pathMaps, sq *sequence, p *keptPath) (hits []pathHit, reached []afterRef, success bool) {
	vl := m.vals
	// state の始める前の値。キーの順に並べる（map の順にしない）
	keys := make([]string, 0, len(p.origin))
	for k := range p.origin {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for ki, k := range keys {
		fv := p.vars[k]
		if fv == nil {
			continue
		}
		pi, ok := pm.statePt[fv.st]
		if !ok {
			continue
		}
		// 同じ state を、別の given（同じ entity の2件）で読んでいれば、項目がどちらの1件の値か決まらない。条件にしない
		shared := false
		for kj, k2 := range keys {
			if kj != ki && p.vars[k2] != nil && p.vars[k2].st == fv.st {
				shared = true
			}
		}
		if shared {
			if !containsInt32(pm.sharedPts, pi) {
				pm.sharedPts = append(pm.sharedPts, pi)
				var names []string
				for _, k2 := range keys {
					if p.vars[k2] != nil && p.vars[k2].st == fv.st {
						names = append(names, fmt.Sprintf("%q", strings.TrimSuffix(p.vars[k2].prefix, ".")))
					}
				}
				pm.sharedNames = append(pm.sharedNames, strings.Join(names, ", "))
			}
			continue
		}
		var bits uint64
		for v := range p.origin[k] {
			if v < 64 {
				bits |= 1 << uint(v)
			}
		}
		hits = append(hits, pathHit{point: pi, dests: bits})
	}
	// 呼び出しと、返った結果。呼び出しを積み、返った結果で取り出す
	type open struct{ sys, callee string }
	var stack []open
	success = true
	fromEntry := sq.from != nil && len(sq.from.Path) == 2 && m.Systems[sq.from.Path[0]] != nil && m.Systems[sq.from.Path[0]].Entries[sq.from.Path[1]] != nil
	for ei, e := range p.trace {
		switch e.kind {
		case "call":
			callee := e.callee
			// 起点の entry の呼び出しは、呼び出し先の名前を持たない。起点の名前で読む（アプリから呼ぶ経路と同じ分岐にする）
			if callee == "" && fromEntry && ei == 0 && e.to == sq.from.Path[0] {
				callee = sq.from.Path[1]
			}
			if callee != "" {
				stack = append(stack, open{e.to, callee})
			}
		case "return":
			if e.fail {
				success = false
			}
			for j := len(stack) - 1; j >= 0; j-- {
				if stack[j].sys != e.from {
					continue
				}
				top := stack[j]
				stack = stack[:j]
				for _, ar := range pm.afterAt[top.sys+"\x00"+top.callee] {
					if vl.blocks[ar.block].afters[ar.idx].result == e.label {
						reached = append(reached, ar)
					}
				}
				pi, ok := pm.callPt[top.sys+"\x00"+top.callee]
				if ok {
					if d := indexOf(vl.points[pi].dests, e.label); d >= 0 && d < 64 {
						hits = append(hits, pathHit{point: pi, dests: 1 << uint(d)})
					}
				}
				break
			}
		}
	}
	return hits, reached, success
}

// 分岐の並びのうち、1つのブロックのもの。
func blockHits(vl *valueLayer, hits []pathHit, bi int) []pathHit {
	var bh []pathHit
	for _, h := range hits {
		if vl.points[h.point].block == int32(bi) {
			bh = append(bh, h)
		}
	}
	return bh
}

// 経路を、ブロックごとの分岐の並びにする。並行でない処理。
func (m *Model) valuePaths() [][]blockPath {
	vl := m.vals
	pm := m.newPathMaps()
	out := make([][]blockPath, len(vl.blocks))
	defer func() {
		for i, pi := range pm.sharedPts {
			pt := vl.points[pi]
			m.notef(pt.at, "%q is read for two givens (%s) on a path of a usecase, so the values cannot tell which one its items belong to. the conditions of %q are not used on that path", pt.label, pm.sharedNames[i], pt.label)
		}
	}()
	for si := range m.seqs {
		sq := &m.seqs[si]
		paths := sq.all
		if len(paths) == 0 {
			paths = []keptPath{sq.path}
		}
		for pi := range paths {
			hits, reached, success := m.pathHitsOf(pm, sq, &paths[pi])
			from := ""
			if sq.from != nil {
				from = strings.Join(sq.from.Path, ".")
			}
			// ブロックごとに分ける
			for bi := range vl.blocks {
				bh := blockHits(vl, hits, bi)
				var ba []int32
				for _, ar := range reached {
					if ar.block == int32(bi) && !containsInt32(ba, ar.idx) {
						ba = append(ba, ar.idx)
					}
				}
				if len(bh) == 0 && len(ba) == 0 {
					continue
				}
				out[bi] = append(out[bi], blockPath{hits: bh, afters: ba, success: success, seq: si, from: from})
			}
		}
	}
	return out
}

// 経路が、同じ entity の given を2つ持つときの、その entity と given の名前。entity ごとに1つ。
type twoGivens struct {
	ent   *syntax.Entity
	names []string
}

// 経路が通るトリガー（起点と、続けて読んだ entry）の given から、同じ entity の given が2つあるものを集める。
func (m *Model) pathTwoGivens(sq *sequence, p *keptPath) []twoGivens {
	var triggers [][]string
	if sq.from != nil {
		triggers = append(triggers, sq.from.Path)
	}
	for _, e := range p.trace {
		if e.kind == "call" && e.entry && e.callee != "" {
			triggers = append(triggers, []string{e.to, e.callee})
		}
	}
	var out []twoGivens
	for _, tr := range triggers {
		body, _, sc, ok := m.trigger(tr)
		if !ok {
			continue
		}
		var tg []twoGivens
		for _, it := range body {
			g, ok := it.(*syntax.Given)
			if !ok {
				continue
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				continue
			}
			found := false
			for i := range tg {
				if tg[i].ent == ent {
					tg[i].names = append(tg[i].names, g.Name)
					found = true
				}
			}
			if !found {
				tg = append(tg, twoGivens{ent: ent, names: []string{g.Name}})
			}
		}
		for _, x := range tg {
			if len(x.names) >= 2 {
				out = append(out, x)
			}
		}
	}
	return out
}

// 経路から見た検査。usecase の検査のあとに、並行でない処理から呼ぶ。検査はブロックごとに並行に動かす。
func (m *Model) checkValuePaths() {
	if m.vals == nil || len(m.vals.blocks) == 0 {
		return
	}
	paths := m.valuePaths()
	// 同じ entity の given が2つある経路（呼び出しの結果の条件のエラー）は、並行の前に集める
	twoBy := make([][]twoGivens, len(m.seqs))
	for si := range m.seqs {
		sq := &m.seqs[si]
		all := sq.all
		if len(all) == 0 {
			all = []keptPath{sq.path}
		}
		for i := range all {
			twoBy[si] = append(twoBy[si], m.pathTwoGivens(sq, &all[i])...)
		}
	}
	entOf := func(it *vItem, b *vBlock) []*syntax.Entity {
		if it.parent >= 0 {
			it = &b.items[it.parent]
		}
		var out []*syntax.Entity
		if it.src != srcEntity {
			return nil
		}
		for _, r := range it.srcRefs {
			if sys := m.Systems[r[0]]; sys != nil && sys.Entities[r[1]] != nil {
				out = append(out, sys.Entities[r[1]])
			}
		}
		return out
	}
	blocks := m.vals.blocks
	results := make([][]vDiag, len(blocks))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j] = checkBlockPaths(m.vals, blocks[j], paths[j], m.seqs, twoBy, entOf)
			}
		}()
	}
	for j := range blocks {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	for _, ds := range results {
		for _, d := range ds {
			if d.note {
				m.notef(d.at, "%s", d.msg)
			} else {
				m.errf(d.at, "%s", d.msg)
			}
		}
	}
}

// 1つのブロックの、経路から見た検査。読むだけ。
func checkBlockPaths(vl *valueLayer, b *vBlock, paths []blockPath, seqs []sequence, twoBy [][]twoGivens, entOf func(*vItem, *vBlock) []*syntax.Entity) []vDiag {
	k := &vChecker{vl: vl, b: b}
	// 分岐点ごとの、行き先の条件（何度も使うので先に作る）
	conds := make([][]vDestCond, len(vl.points))
	for _, pi := range b.points {
		conds[pi] = k.conds(vl.points[pi])
	}
	// 分岐の並びの鍵ごとに、1回だけ解く
	tab := &setTable{}
	var keyRes []solveResult
	var keyNode []*fNode
	pathRes := make([]int32, len(paths))
	for i, p := range paths {
		key := make([]uint64, 0, 2*len(p.hits))
		hs := append([]pathHit(nil), p.hits...)
		sort.Slice(hs, func(a, c int) bool {
			if hs[a].point != hs[c].point {
				return hs[a].point < hs[c].point
			}
			return hs[a].dests < hs[c].dests
		})
		for _, h := range hs {
			key = append(key, uint64(h.point), h.dests)
		}
		if id, ok := tab.find(key); ok {
			pathRes[i] = id
			continue
		}
		f := k.pathFormula(p.hits, conds)
		id := int32(len(keyRes))
		tab.insert(key, id)
		keyNode = append(keyNode, f)
		if f == nil {
			keyRes = append(keyRes, solveResult{status: solveSat})
		} else {
			keyRes = append(keyRes, k.solve(k.withAssumes(f)))
		}
		pathRes[i] = id
	}
	// 通れないシナリオ: シナリオの、このブロックの分岐を通る経路が、全部成り立たない
	type scenState struct {
		any, sat, unknown bool
		first             int
		unsat             int // 成り立たない経路の数
		firstUnsat        int
	}
	scen := map[int]*scenState{}
	var order []int
	for i, p := range paths {
		st := scen[p.seq]
		if st == nil {
			st = &scenState{first: i}
			scen[p.seq] = st
			order = append(order, p.seq)
		}
		st.any = true
		switch keyRes[pathRes[i]].status {
		case solveSat:
			st.sat = true
		case solveUnknown:
			st.unknown = true
		case solveUnsat:
			if st.unsat == 0 {
				st.firstUnsat = i
			}
			st.unsat++
		}
	}
	for _, si := range order {
		st := scen[si]
		if st.sat {
			if st.unsat > 0 {
				// 振る舞いの層は値を知らないので、値から見て起きない経路を作ることがある
				sq := &seqs[si]
				k.notef(sq.scen, "scenario %q has %d test case(s) that no values reach: %s cannot happen together under values %q", sq.scen.Name, st.unsat, k.hitsText(k.conflictHits(paths[st.firstUnsat].hits, conds)), b.decl.Name)
			}
			continue
		}
		sq := &seqs[si]
		p := paths[st.first]
		if st.unknown {
			k.notef(sq.scen, "could not decide whether values reach scenario %q: %s", sq.scen.Name, k.whyText(keyRes[pathRes[st.first]].why))
			continue
		}
		k.errf(sq.scen, "scenario %q has no values that reach it: %s cannot happen together under values %q", sq.scen.Name, k.hitsText(k.conflictHits(p.hits, conds)), b.decl.Name)
	}
	// 例の値: どれかの成功の経路の条件を満たすか（1本でもあればよい）
	if ex := k.exampleNode(); ex != nil {
		ok, unknown, first := false, false, -1
		for i, p := range paths {
			if !p.success || keyRes[pathRes[i]].status != solveSat {
				continue
			}
			if first < 0 {
				first = i
			}
			res := k.solve(k.withAssumes(fAndOf(nonNil(keyNode[pathRes[i]]), ex)))
			if res.status == solveSat {
				ok = true
				break
			}
			if res.status == solveUnknown {
				unknown = true
			}
		}
		if !ok && first >= 0 {
			at := k.firstExample()
			if unknown {
				k.notef(at, "could not decide whether the examples of values %q reach a result on a path", b.decl.Name)
			} else {
				k.errf(at, "the examples of values %q do not reach a result on any path. on the path from %q, %s. change an example", b.decl.Name, paths[first].from, k.exampleConflict(paths[first].hits, conds, ex))
			}
		}
	}
	// after: 結果に着く経路の条件の中で、式が項目の範囲を出るか。after ごとに、最初に見つかった1つを報告する
	afterDone := make([]bool, len(b.afters))
	type afterKey struct{ key, after int32 }
	var seen []afterKey
	for i, p := range paths {
		for _, ai := range p.afters {
			if afterDone[ai] || keyRes[pathRes[i]].status != solveSat {
				continue
			}
			ak := afterKey{pathRes[i], ai}
			dup := false
			for _, x := range seen {
				dup = dup || x == ak
			}
			if dup {
				continue
			}
			seen = append(seen, ak)
			n := len(k.out)
			k.afterOut(b.afters[ai], keyNode[pathRes[i]])
			if len(k.out) > n {
				afterDone[ai] = true
			}
		}
	}
	// 同じ entity の given が2つある経路を通る、その entity の項目を使う呼び出しの結果の条件
	reported := make([]bool, len(vl.points))
	var tmp []int32
	for _, p := range paths {
		tg := twoBy[p.seq]
		if len(tg) == 0 {
			continue
		}
		for _, h := range p.hits {
			pt := vl.points[h.point]
			if pt.state != nil || reported[h.point] {
				continue
			}
			for _, r := range pt.rows {
				if r.f == nil {
					continue
				}
				hit := false
				for _, it := range nodeItems(r.f, tmp[:0]) {
					for _, ent := range entOf(&b.items[it], b) {
						for _, g := range tg {
							if g.ent == ent && !reported[h.point] {
								reported[h.point] = true
								hit = true
								var qs []string
								for _, n := range g.names {
									qs = append(qs, fmt.Sprintf("%q", n))
								}
								k.errf(pt.at, "%q is called on a path with two givens of %q (%s), so the values cannot tell which one its items belong to. write the condition with a state branch instead", pt.label, g.ent.Name, strings.Join(qs, ", "))
							}
						}
					}
				}
				if hit {
					break
				}
			}
		}
	}
	return k.out
}

func nonNil(f *fNode) *fNode {
	if f == nil {
		return nTrue
	}
	return f
}

// 分岐の並びの条件の「かつ」。値で決まらない行き先（external）や、行の無い行き先を含む分岐は、条件にしない。
func (k *vChecker) pathFormula(hits []pathHit, conds [][]vDestCond) *fNode {
	var parts []*fNode
	for _, h := range hits {
		if f := k.hitFormula(h, conds); f != nil {
			parts = append(parts, f)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

func (k *vChecker) hitFormula(h pathHit, conds [][]vDestCond) *fNode {
	cs := conds[h.point]
	var ors []*fNode
	for d := range cs {
		if h.dests&(1<<uint(d)) == 0 {
			continue
		}
		if cs[d].ext || cs[d].f == nil {
			return nil
		}
		ors = append(ors, cs[d].f)
	}
	if len(ors) == 0 || len(ors) == len(cs) {
		return nil
	}
	return fOrOf(ors...)
}

// 成り立たない並びから、矛盾する分岐の組を探す。2つの組で矛盾すればその2つ、無ければ、成り立たなくなるところまで全部。
func (k *vChecker) conflictHits(hits []pathHit, conds [][]vDestCond) []pathHit {
	var used []pathHit
	for i, h := range hits {
		f := k.hitFormula(h, conds)
		if f == nil {
			continue
		}
		if k.solve(k.withAssumes(f)).status == solveUnsat {
			return []pathHit{h}
		}
		for j := 0; j < i; j++ {
			g := k.hitFormula(hits[j], conds)
			if g == nil {
				continue
			}
			if k.solve(k.withAssumes(fAndOf(g, f))).status == solveUnsat {
				return []pathHit{hits[j], h}
			}
		}
		used = append(used, h)
		if pf := k.pathFormula(used, conds); pf != nil && k.solve(k.withAssumes(pf)).status == solveUnsat {
			return used
		}
	}
	return hits
}

// 分岐の並びを文にする。
func (k *vChecker) hitsText(hits []pathHit) string {
	var parts []string
	for _, h := range hits {
		pt := k.vl.points[h.point]
		var ds []string
		for d, name := range pt.dests {
			if h.dests&(1<<uint(d)) != 0 {
				ds = append(ds, name)
			}
		}
		verb := "is"
		if pt.state == nil {
			verb = "returns"
		}
		parts = append(parts, fmt.Sprintf("%q %s %s", pt.label, verb, strings.Join(ds, " or ")))
	}
	return strings.Join(parts, " and ")
}

// ブロックの例の値を、項目をその値に決める式にする。例が1つも無ければ nil。
func (k *vChecker) exampleNode() *fNode {
	b := k.b
	p := b.prep
	var parts []*fNode
	for _, i := range b.use {
		it := &b.items[i]
		ref := vref{item: i}
		eq := func(r vref, v int64) *fNode {
			return fAndOf(leaf(lit{kind: lDiff, x: r, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: r, c: -v}))
		}
		var n *fNode
		switch {
		case it.kind == vMany:
			if p.cntHas[i] {
				parts = append(parts, eq(vref{item: int32(i), count: true}, p.cnt[i]))
			}
			continue
		case it.kind == vText:
			if p.texHas[i] && p.texID[i] >= 0 {
				n = leaf(lit{kind: lOpaque, key: opaqueKey{kind: 3, a: int32(i), b: p.texID[i]}, pos: true})
			}
		case it.kind == vEnum && !it.ordered:
			if p.exHas[i] {
				n = leaf(lit{kind: lEnum, x: ref, set: 1 << uint(p.ex[i])})
			}
		default:
			if p.exHas[i] {
				n = eq(ref, p.ex[i])
			}
		}
		if n == nil {
			continue
		}
		if it.parent >= 0 {
			// 一覧の中の項目の例は、全部の要素の値
			n = leaf(lit{kind: lQuant, all: true, q: n, many: it.parent})
		}
		parts = append(parts, n)
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// ブロックで宣言した項目に書いた、最初の例の行。無ければブロック。
func (k *vChecker) firstExample() syntax.Item {
	for _, i := range k.b.own {
		if d := k.b.items[i].decl; d != nil {
			for _, x := range d.Items {
				if ex, ok := x.(*syntax.ValueExample); ok {
					return ex
				}
			}
		}
	}
	return k.b.decl
}

// 例の値で入れない分岐を、経路の順に探して、文にする。
func (k *vChecker) exampleConflict(hits []pathHit, conds [][]vDestCond, ex *fNode) string {
	for _, h := range hits {
		f := k.hitFormula(h, conds)
		if f == nil {
			continue
		}
		if k.solve(k.withAssumes(fAndOf(f, ex))).status == solveUnsat {
			return fmt.Sprintf("with the examples, %s", k.hitsText([]pathHit{h})) + " cannot happen"
		}
	}
	return "the examples do not satisfy the conditions of the path together"
}
