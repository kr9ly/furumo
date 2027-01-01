package model

import (
	"fmt"
	"maps"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 経路から見た値の検査。
//
// usecase の検査が作った経路（m.seqs の all）を読み、経路が通った値の層の分岐（state の事前条件のデータと、呼び出しの結果）を、
// （分岐点の番号, 分岐先の集合）の並びにする。並びの条件の「かつ」が、その経路を通る値の範囲になる。
// 並びは、全部のブロックの分岐を通す。トップレベルの項目を使うブロックの条件は、同じ項目でつながる。
// 同じ並びの経路は、1回だけ解く（鍵は番号の並び）。手順の探索（起動からユースケースのトリガーまでの手順）は読まない。
//
// 調べるもの:
//   - 通れない経路: シナリオの全部の経路で、条件が成り立たない
//   - 例の値: ブロックの例の値の組が、どれかの成功の経路（fail を返さない経路）の条件を満たすか
//   - 同じ entity の given が2つある経路を通る、その entity の項目を使う呼び出しの結果の条件（どちらの1件の値か決まらない）

// 経路が通った分岐。dests は分岐先の番号のビット。
type pathHit struct {
	point int32
	dests uint64
	// 同じ操作の中で、この分岐より前に着いた after の並びの番号（valueLayer.subs。valsubst.go）。
	// 分岐の条件は、その after を代入した式で読む。0なら代入しない
	sub int32
	// 同じ経路で、集合を変える前と後の両方で読むとき、変える前の分岐の件数のずれの番号（valshift.go）。0ならずらさない
	shift int32
	// shift が件数か要素をずらす（解く集合と読む時点の集合が違う）。偽なら、shift は読む時点を言う語だけ
	moved bool
}

// 値の層の経路1本。分岐は、全部のブロックのもの。
type valuePath struct {
	hits    []pathHit
	pins    []vPin     // 経路が読んだ、assume に書いた state の値（valstate.go）
	afters  []afterRef // 経路が着いた after
	success bool
	seq     int // m.seqs の番号
	from    string
	blocks  []int32 // 分岐か after のある、値のブロックの番号
	// 中身を変えた関連端の集合を読む分岐点と after（staleRead）
	stale []staleHit
}

// 経路の中で中身を変えた関連端の集合を読む、分岐点か after。
type staleHit struct {
	point int32 // after なら -1
	after afterRef
	path  string // 読んだ集合の名前の並び
	added bool   // 要素を読んだあとに、add する
	sum   bool   // 要素の合計を、計算に使って読む
	why   string // 集合のほかの、読めない理由（valmove.go）
}

// 経路から分岐を読むための表。値のブロックの分岐点と after を、名前から引く。
type pathMaps struct {
	callPt  map[string]int32
	statePt map[*syntax.State]int32
	afterAt map[string][]afterRef
	bornAt  map[*syntax.Init][]afterRef // create の値の項目の after
	// 同じ state を2つの given で読んだ分岐点と、その given の名前（報告のため）
	sharedPts   []int32
	sharedNames []string
	// nil でなければ、分岐点か after を読むたびに呼ぶ。before は、その値を読んだ呼び出しの、経路の記録の位置
	onRead func(point int32, after *afterRef, before int)
}

type afterRef struct{ block, idx int32 }

func (m *Model) newPathMaps() *pathMaps {
	vl := m.vals
	pm := &pathMaps{callPt: map[string]int32{}, statePt: map[*syntax.State]int32{}, afterAt: map[string][]afterRef{}, bornAt: map[*syntax.Init][]afterRef{}}
	for i, pt := range vl.points {
		if pt.variant {
			continue
		}
		if pt.state != nil {
			pm.statePt[pt.state] = int32(i)
		} else {
			pm.callPt[pt.call[0]+"\x00"+pt.call[1]] = int32(i)
		}
	}
	for bi, b := range vl.blocks {
		for ai, a := range b.afters {
			if a.variant {
				continue
			}
			if a.born != nil {
				pm.bornAt[a.born] = append(pm.bornAt[a.born], afterRef{int32(bi), int32(ai)})
				continue
			}
			key := a.call[0] + "\x00" + a.call[1]
			pm.afterAt[key] = append(pm.afterAt[key], afterRef{int32(bi), int32(ai)})
		}
	}
	return pm
}

// 経路1本が通った値の層の分岐（全部のブロック）と、着いた after と、fail を返さずに終わったか。並行でない処理。
// 分岐の並びは、state の事前条件のデータ（キーの順）のあとに、呼び出しの結果（経路の順）。
func (m *Model) pathHitsOf(pm *pathMaps, sq *sequence, p *keptPath) (hits []pathHit, reached []afterRef, success bool) {
	hits, reached, success, _ = m.pathHitsPos(pm, sq, p, nil)
	return
}

// テストケース c の分岐点ごとに、その分岐を含む行の番号（0から。caseOf の rowAt と rowTrace で引く）。
// 外からの呼び出しごとに行を分けたテストケースは、行ごとに期待結果が違う。判断の同値パーティションの期待結果は、その判断を含む行のもの。
// 同じ分岐点を2回通れば、最初のもの。行の分からない分岐（state の事前条件、導いた手順の中）は入れない
func (m *Model) hitRows(pm *pathMaps, sq *sequence, c *caseOf) map[int32]int {
	if len(c.rowTrace) == 0 || len(c.rowAt) < 2 {
		return nil
	}
	kp := keptPath{trace: c.rowTrace, origin: c.p.origin, vars: c.p.vars, setup: c.p.setup}
	var at []int
	hits, _, _, _ := m.pathHitsPos(pm, sq, &kp, &at)
	out := map[int32]int{}
	for i, h := range hits {
		if at[i] < 0 {
			continue
		}
		if _, ok := out[h.point]; ok {
			continue
		}
		row := -1
		for k, a := range c.rowAt {
			if a >= 0 && a <= at[i] && (row < 0 || a >= c.rowAt[row]) {
				row = k
			}
		}
		if row >= 0 {
			out[h.point] = row
		}
	}
	return out
}

// pathHitsOf と同じもの。afterPos は、着いた after ごとの、その after より前に並んだ分岐の数（経路の順。valsubst.go）。
// at が nil でなければ、分岐ごとの、経路の記録の位置を足す（state の事前条件は -1）。
func (m *Model) pathHitsPos(pm *pathMaps, sq *sequence, p *keptPath, at *[]int) (hits []pathHit, reached []afterRef, success bool, afterPos []int) {
	vl := m.vals
	// state の事前条件のデータ。キーの順に並べる（map の順にしない）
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
		if at != nil {
			*at = append(*at, -1)
		}
	}
	// 呼び出しと、返った結果。呼び出しを積み、返った結果で取り出す
	type open struct {
		sys, callee string
		at          int
	}
	var stack []open
	success = true
	// 分岐ごとの、値を読んだ呼び出しの位置。集合を変える経路でだけ持つ（shiftHits が使う）
	var readAt []int
	changing := pm.onRead == nil && len(vl.collOf) > 0 && slices.ContainsFunc(p.trace, func(ev traceEvent) bool {
		return ev.rel().changed != nil || ev.rel().cleared != "" || ev.rel().bulkDelete || deletedRecord(&ev) != ""
	})
	if changing {
		for range hits {
			readAt = append(readAt, -1)
		}
	}
	fromEntry := sq.from != nil && len(sq.from.Path) == 2 && m.Systems[sq.from.Path[0]] != nil && m.Systems[sq.from.Path[0]].Entries[sq.from.Path[1]] != nil
	for ei, e := range p.trace {
		switch e.kind {
		case "call":
			callee := e.callee
			// ユースケースのトリガーのentryの呼び出しは、呼び出し先の名前を持たない。トリガーの名前で読む（アプリから呼ぶ経路と同じ分岐にする）
			if callee == "" && fromEntry && ei == 0 && e.to == sq.from.Path[0] {
				callee = sq.from.Path[1]
			}
			if callee != "" {
				stack = append(stack, open{e.to, callee, ei})
			}
		case "move":
			if len(e.rel().fields) == 0 {
				continue
			}
			for _, ar := range pm.bornAt[&e.rel().fields[0]] {
				ar = m.afterVariantAt(sq, p, ar, ei)
				reached = append(reached, ar)
				afterPos = append(afterPos, len(hits))
				if pm.onRead != nil {
					pm.onRead(-1, &ar, ei)
				}
			}
		case "decision":
			// 自分の system の中の判断。呼び出しと返りの組は無く、記録1つに system、名前、結果がある
			key := e.from + "\x00" + e.callee
			// 判断の分岐を先に並べる。判断の after は、その判断の結果のあとに起きる
			if pi, ok := pm.callPt[key]; ok {
				pi = m.variantAt(sq, p, pi, ei)
				if d := indexOf(vl.points[pi].dests, e.label); d >= 0 && d < 64 {
					hits = append(hits, pathHit{point: pi, dests: 1 << uint(d)})
					if changing {
						readAt = append(readAt, ei)
					}
					if at != nil {
						*at = append(*at, ei)
					}
					if pm.onRead != nil {
						pm.onRead(pi, nil, ei)
					}
				}
			}
			for _, ar := range pm.afterAt[key] {
				if vl.blocks[ar.block].afters[ar.idx].result == e.label {
					ar = m.afterVariantAt(sq, p, ar, ei)
					reached = append(reached, ar)
					afterPos = append(afterPos, len(hits))
					if pm.onRead != nil {
						pm.onRead(-1, &ar, ei)
					}
				}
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
				// 呼び出しの結果の分岐を先に並べる。after は、その結果のあとに起きる
				pi, ok := pm.callPt[top.sys+"\x00"+top.callee]
				if ok {
					pi = m.variantAt(sq, p, pi, top.at)
					if d := indexOf(vl.points[pi].dests, e.label); d >= 0 && d < 64 {
						hits = append(hits, pathHit{point: pi, dests: 1 << uint(d)})
						if changing {
							readAt = append(readAt, top.at)
						}
						if at != nil {
							*at = append(*at, ei)
						}
						if pm.onRead != nil {
							pm.onRead(pi, nil, top.at)
						}
					}
				}
				for _, ar := range pm.afterAt[top.sys+"\x00"+top.callee] {
					if vl.blocks[ar.block].afters[ar.idx].result == e.label {
						ar = m.afterVariantAt(sq, p, ar, ei)
						reached = append(reached, ar)
						afterPos = append(afterPos, len(hits))
						if pm.onRead != nil {
							pm.onRead(-1, &ar, top.at)
						}
					}
				}
				break
			}
		}
	}
	m.vals.markSubs(hits, reached, afterPos)
	if changing {
		m.shiftHits(sq, p, hits, readAt)
	}
	return hits, reached, success, afterPos
}

// 分岐の並びのうち、1つのまとまり（vl.groups）のもの。
func groupHits(vl *valueLayer, hits []pathHit, gi int) []pathHit {
	var bh []pathHit
	for _, h := range hits {
		if vl.groupOf[vl.points[h.point].block] == int32(gi) {
			bh = append(bh, h)
		}
	}
	return bh
}

// 経路を、全部のブロックの分岐の並びにする。並行でない処理。
func (m *Model) valuePaths() []valuePath {
	vl := m.vals
	pm := m.newPathMaps()
	var out []valuePath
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
			_, stale := m.collChanges(sq, &paths[pi])
			stale = append(stale, m.movedBad(sq, &paths[pi])...)
			stale = append(stale, m.absentBad(sq, &paths[pi])...)
			stale = append(stale, m.setReadBad(sq, &paths[pi])...)
			hits, reached, success := m.pathHitsOf(pm, sq, &paths[pi])
			if len(hits) == 0 && len(reached) == 0 {
				continue
			}
			stale = append(stale, m.unsaidNullBad(&paths[pi], hits)...)
			from := ""
			if sq.from != nil {
				from = strings.Join(sq.from.Path, ".")
			}
			vp := valuePath{hits: hits, pins: m.statePins(sq, &paths[pi]), success: success, seq: si, from: from, stale: stale}
			for _, ar := range reached {
				if !containsAfter(vp.afters, ar) {
					vp.afters = append(vp.afters, ar)
				}
			}
			for _, h := range hits {
				if bi := vl.points[h.point].block; !containsInt32(vp.blocks, bi) {
					vp.blocks = append(vp.blocks, bi)
				}
			}
			for _, ar := range vp.afters {
				if !containsInt32(vp.blocks, ar.block) {
					vp.blocks = append(vp.blocks, ar.block)
				}
			}
			out = append(out, vp)
		}
	}
	return out
}

func containsAfter(list []afterRef, x afterRef) bool {
	for _, y := range list {
		if y == x {
			return true
		}
	}
	return false
}

// 経路の given の、entity と given の名前。entity ごとに1つ。
type twoGivens struct {
	ent   *syntax.Entity
	names []string
	// create で名前を付けて作るレコード。given の名前を付けた項目と同じく読める。名前を付けない項目の、相手には数えない
	born []string
}

// 経路が通るトリガー（ユースケースのトリガーと、続けて読んだ entry）。
func pathTriggers(sq *sequence, p *keptPath) [][]string {
	var triggers [][]string
	if sq.from != nil {
		triggers = append(triggers, sq.from.Path)
	}
	for _, e := range p.trace {
		if e.kind == "call" && e.entry && e.callee != "" {
			triggers = append(triggers, []string{e.to, e.callee})
		}
	}
	return triggers
}

func triggerName(tr []string) string { return strings.Join(tr, ".") }

// 1つのトリガーの given を、entity ごとに集めたもの。body はトリガーの本体（無いトリガーは nil）。
type triggerGivens struct {
	body  []syntax.Item
	sc    scope
	byEnt []twoGivens
}

func givensKey(tr []string) (k [3]string) {
	copy(k[:], tr)
	return k
}

func (m *Model) triggerGivens(tr []string) triggerGivens {
	body, _, sc, ok := m.valueTrigger(tr)
	if !ok {
		return triggerGivens{}
	}
	var tg []twoGivens
	for _, it := range body {
		g, ok := it.(*syntax.Given)
		if !ok {
			continue
		}
		ent, _ := m.givenEntity(g, sc)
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
	walkLowerItems(body, func(it syntax.Item) {
		c, ok := it.(*syntax.Create)
		if !ok || len(c.Type) == 0 || c.Mult == "*" {
			return
		}
		ent, _ := m.entityQuiet(c.Type, sc)
		if ent == nil {
			return
		}
		found := false
		for i := range tg {
			if tg[i].ent == ent {
				tg[i].born = append(tg[i].born, c.Name)
				found = true
			}
		}
		// 同じ entity の given が無くても、作ったレコードの名前は、項目の持ち主になる
		if !found {
			tg = append(tg, twoGivens{ent: ent, born: []string{c.Name}})
		}
	})
	for i := range tg {
		tg[i].names = slices.Clip(tg[i].names)
	}
	return triggerGivens{body, sc, tg}
}

// 経路が通るトリガー（ユースケースのトリガーと、続けて読んだ entry）の given を、トリガーと entity ごとに集める。
func (m *Model) pathGivens(sq *sequence, p *keptPath) []twoGivens {
	var out []twoGivens
	for _, tr := range pathTriggers(sq, p) {
		tg, ok := m.givensOf[givensKey(tr)]
		if !ok {
			tg = m.triggerGivens(tr)
		}
		if tg.body == nil {
			continue
		}
		byEnt := slices.Clip(tg.byEnt)
		body, sc := tg.body, tg.sc
		for _, v := range m.valueRelGivens(body, sc) {
			if !m.linkedOn(p, v.need) {
				continue
			}
			i := slices.IndexFunc(byEnt, func(t twoGivens) bool { return t.ent == v.ent })
			if i < 0 {
				byEnt = append(byEnt, twoGivens{ent: v.ent, names: []string{v.name}})
			} else {
				byEnt = slices.Clone(byEnt)
				byEnt[i].names = append(slices.Clip(byEnt[i].names), v.name)
			}
		}
		out = append(out, byEnt...)
	}
	return out
}

// 経路から見た検査。usecase の検査のあとに、並行でない処理から呼ぶ。
// 経路の条件は、経路が通る全部のブロックの分岐の「かつ」で解く（トップレベルの項目で、ブロックの条件がつながる）。
// 並びの鍵ごとの解は、鍵を分けて並行に求める。通れないシナリオは、全部の解を読んで、並行でない処理で決める。
// 例の値、after、同じ entity の given が2つある経路は、ブロックごとに並行に調べる。
func (m *Model) checkValuePaths() {
	if m.vals == nil || len(m.vals.blocks) == 0 || m.vals.broken {
		return
	}
	vl := m.vals
	paths := m.valuePaths()
	// 経路の given（名前を付けた項目と、同じ entity の given が2つある経路のエラー）は、並行の前に集める
	twoBy := make([][]twoGivens, len(m.seqs))
	for si := range m.seqs {
		sq := &m.seqs[si]
		all := sq.all
		if len(all) == 0 {
			all = []keptPath{sq.path}
		}
		for i := range all {
			twoBy[si] = append(twoBy[si], m.pathGivens(sq, &all[i])...)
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
	nevers, neverPaths := m.neverValuePaths()
	all := paths
	if len(neverPaths) > 0 {
		all = append(paths[:len(paths):len(paths)], neverPaths...)
	}
	ps := vl.solvePaths(all)
	k := &vChecker{vl: vl, b: vl.all}
	m.checkNeverValues(k, ps, len(paths), nevers, neverPaths)
	for _, d := range ps.scenarios(k, paths, m.seqs) {
		m.reportValue(d)
	}
	for _, d := range vl.sameNameItems(ps, paths) {
		m.reportValue(d)
	}
	blocks := vl.blocks
	idxs := make([][]int, len(blocks)) // ブロックごとの、そのブロックを通る経路の番号
	for i, p := range paths {
		for _, bi := range p.blocks {
			idxs[bi] = append(idxs[bi], i)
		}
	}
	results := make([][]vDiag, len(blocks))
	parallelDo(len(blocks), func(j int) {
		results[j] = checkBlockPaths(vl, blocks[j], ps, paths, idxs[j], twoBy, entOf)
	})
	for _, ds := range results {
		for _, d := range ds {
			m.reportValue(d)
		}
	}
}

// 位置と文を、報告に書く。並行でない処理から呼ぶ。
func (m *Model) reportValue(d vDiag) {
	if d.note {
		m.notef(d.at, "%s", d.msg)
	} else {
		m.errf(d.at, "%s", d.msg)
	}
}

// n 個の仕事を、GOMAXPROCS 個のゴルーチンで並行に行う。f は、結果を i 番目の要素に書くだけにする。
func parallelDo(n int, f func(i int)) {
	jobs := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < runtime.GOMAXPROCS(0); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				f(j)
			}
		}()
	}
	for j := 0; j < n; j++ {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
}

// 経路の解。並びの鍵ごとに1回だけ解いたもの。
type pathSolved struct {
	conds   [][]vDestCond // 分岐点ごとの、分岐先の条件
	pathRes []int32       // 経路ごとの、鍵の番号
	keyRes  []solveResult
	keyNode []*fNode
	// 鍵ごとの、代入できない after（同じ操作の中で値を変えた after が、等式にできない）。無ければ nil
	keyBad []*afterRef
}

// 並びの鍵を集め、鍵ごとに並行に解く。
func (vl *valueLayer) solvePaths(paths []valuePath) *pathSolved {
	k := &vChecker{vl: vl, b: vl.all}
	ps := &pathSolved{conds: make([][]vDestCond, len(vl.points)), pathRes: make([]int32, len(paths))}
	for pi := range vl.points {
		ps.conds[pi] = k.conds(vl.points[pi])
	}
	tab := &setTable{}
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
			key = append(key, uint64(h.point)|uint64(h.sub)<<32, h.dests)
			if h.shift != 0 {
				key = append(key, 1<<62|uint64(h.shift))
			}
		}
		for _, pn := range p.pins {
			key = append(key, 1<<63|uint64(pn.item), pn.set)
		}
		if id, ok := tab.find(key); ok {
			ps.pathRes[i] = id
			continue
		}
		id := int32(len(ps.keyNode))
		tab.insert(key, id)
		f := k.pathFormula(p.hits, ps.conds)
		ps.keyBad = append(ps.keyBad, k.hitsBad(p.hits))
		if pn := k.pinNode(p.pins); pn != nil {
			f = fAndOf(nonNil(f), pn)
		}
		ps.keyNode = append(ps.keyNode, f)
		ps.pathRes[i] = id
	}
	ps.keyRes = make([]solveResult, len(ps.keyNode))
	// 鍵を、ゴルーチンの数より少し多い組に分けて解く。組ごとに検査の作業領域（文字列の言語の表）を使い回す
	const chunk = 16
	parallelDo((len(ps.keyNode)+chunk-1)/chunk, func(c int) {
		kc := &vChecker{vl: vl, b: vl.all}
		for i := c * chunk; i < len(ps.keyNode) && i < (c+1)*chunk; i++ {
			if f := ps.keyNode[i]; f == nil {
				ps.keyRes[i] = solveResult{status: solveSat}
			} else {
				ps.keyRes[i] = kc.solve(kc.withAssumes(f))
				if ps.keyRes[i].status == solveUnsat {
					if r, ok := kc.solveOutside(f); ok {
						ps.keyRes[i] = r
					}
				}
			}
		}
	})
	return ps
}

// 判断の結果の when の本体に never と書いた経路のうち、never と書いた結果そのものが値のブロックに条件を持つもの（2026-12-29）。
// 経路の最後の分岐が、その判断のその結果のものを返す。ほかの system の entry の結果の never は、entry の中の呼び出しが判断だけで、
// 値の条件を持つ判断を通る経路を返す（2027-01-01）。entry の中に判断でない呼び出しがあれば、調べていないと警告する。値の条件を
// 持たない結果（ほかの system の operation の結果など）は、値の層では決まらないので、読まない。返す2つは同じ長さで、i 番目の
// 経路は i 番目の never のもの
func (m *Model) neverValuePaths() ([]neverEnd, []valuePath) {
	if len(m.neverEnds) == 0 {
		return nil, nil
	}
	vl := m.vals
	pm := m.newPathMaps()
	var nevers []neverEnd
	var out []valuePath
	unchecked := map[*syntax.Never]bool{}
	for i := range m.neverEnds {
		ne := &m.neverEnds[i]
		sq := &sequence{usecase: ne.u, from: ne.from}
		var at []int
		hits, _, _, _ := m.pathHitsPos(pm, sq, &ne.p, &at)
		if len(hits) == 0 {
			continue
		}
		if sys, entry, callAt := m.returnedEntry(ne.p.trace); entry != nil {
			if !valueDecided(vl, hits, at, callAt) {
				continue
			}
			if m.callsBesidesDecisions(sys, entry) {
				if !unchecked[ne.nv] {
					unchecked[ne.nv] = true
					m.notef(ne.nv, "the never on the result %q of %q is not checked against values. the result is decided inside the entry, which calls something other than a decision", ne.result, ne.target)
				}
				continue
			}
		} else {
			last := hits[len(hits)-1]
			lp := vl.points[last.point]
			if lp.label != ne.target {
				continue
			}
			own := false
			for d, name := range lp.dests {
				own = own || name == ne.result && last.dests&(1<<uint(d)) != 0
			}
			if !own {
				continue
			}
		}
		nevers = append(nevers, *ne)
		out = append(out, valuePath{hits: hits, pins: m.statePins(sq, &ne.p), seq: -1})
	}
	return nevers, out
}

// never と書いた組み合わせを、値の条件が通すかを報告する。ps は、scenario の経路（先頭の n 本）のあとに neverPaths を
// 並べて、1回で解いたもの。1つの never に経路が複数入れば、成り立つものが1本でもあればエラー、無くて解けないものが
// あれば警告にする（通ったことにしない）
func (m *Model) checkNeverValues(k *vChecker, ps *pathSolved, n int, nevers []neverEnd, neverPaths []valuePath) {
	type verdict struct {
		sat, unknown int // 成り立つ経路と、解けない経路の番号（neverPaths の中）。無ければ -1
	}
	got := map[*syntax.Never]*verdict{}
	var order []*syntax.Never
	for i, ne := range nevers {
		v := got[ne.nv]
		if v == nil {
			v = &verdict{-1, -1}
			got[ne.nv] = v
			order = append(order, ne.nv)
		}
		switch ps.keyRes[ps.pathRes[n+i]].status {
		case solveSat:
			if v.sat < 0 {
				v.sat = i
			}
		case solveUnknown:
			if v.unknown < 0 {
				v.unknown = i
			}
		}
	}
	for _, nv := range order {
		v := got[nv]
		if v.sat < 0 && v.unknown < 0 {
			if m.neverRuledOut == nil {
				m.neverRuledOut = map[*syntax.Never]bool{}
			}
			m.neverRuledOut[nv] = true
		}
		switch {
		case v.sat >= 0:
			hits := neverPaths[v.sat].hits
			m.errf(nv, "a combination written as never has values that reach it: %s, under %s. write how the result is handled, or a condition in the values that rules this combination out", k.hitsText(hits), k.blocksText(hits))
		case v.unknown >= 0:
			hits := neverPaths[v.unknown].hits
			m.notef(nv, "could not decide whether values reach the combination written as never: %s: %s", k.hitsText(hits), k.whyOf(ps.keyRes[ps.pathRes[n+v.unknown]]))
		}
	}
}

// 分岐が出る値のブロックの名前（文に出すもの）。「values "a"」「values "a" and "b"」。
func (k *vChecker) blocksText(hits []pathHit) string {
	var names []string
	for _, h := range hits {
		n := fmt.Sprintf("%q", k.vl.blocks[k.vl.points[h.point].block].decl.Name)
		if !containsString(names, n) {
			names = append(names, n)
		}
	}
	return "values " + joinAnd(names)
}

// 通れないシナリオ: シナリオの、値の層の分岐を通る経路が、全部成り立たない。
func (ps *pathSolved) scenarios(k *vChecker, paths []valuePath, seqs []sequence) []vDiag {
	type scenState struct {
		sat, unknown bool
		first        int
		unsat        int // 成り立たない経路の数
		firstUnsat   int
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
		switch ps.keyRes[ps.pathRes[i]].status {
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
		sq := &seqs[si]
		if st.sat {
			if st.unsat > 0 {
				// 振る舞いの層は値を知らないので、値から見て起きない経路を作ることがある
				ch := k.conflictHits(paths[st.firstUnsat].hits, ps.conds)
				k.notef(sq.scen, "scenario %q has %d test case(s) that no values reach: %s%s", sq.scen.Name, st.unsat, k.conflictText(ch), k.badAfterNote(ps.keyBad[ps.pathRes[st.firstUnsat]]))
			}
			continue
		}
		if st.unknown {
			k.notef(sq.scen, "could not decide whether values reach scenario %q: %s", sq.scen.Name, k.whyOf(ps.keyRes[ps.pathRes[st.first]]))
			continue
		}
		ch := k.conflictHits(paths[st.first].hits, ps.conds)
		k.errf(sq.scen, "scenario %q has no values that reach it: %s%s", sq.scen.Name, k.conflictText(ch), k.badAfterNote(ps.keyBad[ps.pathRes[st.first]]))
	}
	return k.out
}

// 同じ経路で読まれる2つのブロックに、同じ名前で同じデータソース（sameSource）の、別の項目があれば警告する。
// 共有するつもりで、トップレベルに書き忘れた形。たまたま同じ名前の別の値もありうるので、エラーにしない。
// 読まれる項目は、経路の条件の式に出る項目。並びの鍵ごとに1回だけ調べ、組ごとに最初の経路で1回だけ警告する。
func (vl *valueLayer) sameNameItems(ps *pathSolved, paths []valuePath) []vDiag {
	owner := map[int32]int32{} // ブロックで宣言した項目（一覧の中を除く）から、ブロックの番号
	for bi, b := range vl.blocks {
		for _, i := range b.own {
			if vl.items[i].parent < 0 {
				owner[i] = int32(bi)
			}
		}
	}
	if len(owner) == 0 {
		return nil
	}
	var out []vDiag
	done := map[[2]int32]bool{}
	keyDone := make([]bool, len(ps.keyNode))
	for i, p := range paths {
		key := ps.pathRes[i]
		if keyDone[key] || ps.keyNode[key] == nil || len(p.blocks) < 2 {
			continue
		}
		keyDone[key] = true
		its := nodeItems(ps.keyNode[key], nil)
		sort.Slice(its, func(a, c int) bool { return its[a] < its[c] })
		for x := 0; x < len(its); x++ {
			bx, ok := owner[its[x]]
			if !ok {
				continue
			}
			for y := x + 1; y < len(its); y++ {
				by, ok := owner[its[y]]
				if !ok || bx == by || its[x] == its[y] {
					continue
				}
				a, c := &vl.items[its[x]], &vl.items[its[y]]
				pair := [2]int32{its[x], its[y]}
				if done[pair] || a.name != c.name || !sameSource(a, c) {
					continue
				}
				done[pair] = true
				// 後に書いたブロックの項目の位置に、そのブロックを先に書く
				out = append(out, vDiag{at: c.decl, note: true, msg: fmt.Sprintf("item %q of values %q and item %q of values %q have the same name and the same source, and are read on the same path from %q. they are two different items. if they are the same value, declare it once at the top level", c.name, vl.blocks[by].decl.Name, a.name, vl.blocks[bx].decl.Name, p.from)})
			}
		}
	}
	return out
}

// 2つの項目のデータソースが同じか。entity の組は、片方がもう片方に含まれれば同じとみなす
// （カートの明細を、片方は of サーバー.カート、もう片方は of サーバー.カート, サーバー.商品 と書いた形も拾う）。
// 呼び出し、environment、system、by は、同じときだけ。
func sameSource(a, c *vItem) bool {
	if a.src != c.src || a.srcBy != c.srcBy {
		return false
	}
	if a.src != srcEntity {
		return len(a.srcRefs) == len(c.srcRefs) && refsIn(a.srcRefs, c.srcRefs)
	}
	return refsIn(a.srcRefs, c.srcRefs) || refsIn(c.srcRefs, a.srcRefs)
}

// x の全部が y にあるか。
func refsIn(x, y [][2]string) bool {
	for _, r := range x {
		found := false
		for _, q := range y {
			found = found || r == q
		}
		if !found {
			return false
		}
	}
	return true
}

// 1つのブロックの、経路から見た検査（例の値、after、同じ entity の given が2つある経路）。読むだけ。
// idxs は、このブロックを通る経路の番号。経路の条件は、全部のブロックの分岐の「かつ」（ps）。
func checkBlockPaths(vl *valueLayer, b *vBlock, ps *pathSolved, paths []valuePath, idxs []int, twoBy [][]twoGivens, entOf func(*vItem, *vBlock) []*syntax.Entity) []vDiag {
	// 解くときの assume は、トップレベルのもの（経路の条件に、ほかのブロックの項目が出る）。ブロックの中に書いた assume は、
	// 経路の条件（pathFormula）が、経路が値を読むブロックのものを足してある
	asm := vl.all
	if b.ownAsm != nil {
		// このブロックの検査（例の値、after）には、このブロックの中に書いた assume も効く
		asm = &vBlock{vShared: vl.vShared, decl: vl.all.decl, assumeF: append(append([]*fNode(nil), vl.all.assumeF...), b.ownAsm)}
	}
	k := &vChecker{vl: vl, b: b, asm: asm}
	conds := ps.conds
	keyRes, keyNode, pathRes := ps.keyRes, ps.keyNode, ps.pathRes
	// 例の値: どれかの成功の経路の条件を満たすか（1本でもあればよい）
	plain := k.exampleNode()
	if plain != nil || k.hasUnique() {
		ok, unknown, first := false, false, -1
		var firstEx *fNode
		for _, i := range idxs {
			p := &paths[i]
			if !p.success || keyRes[pathRes[i]].status != solveSat {
				continue
			}
			ex := k.pathExample(plain, keyNode[pathRes[i]])
			if ex == nil {
				continue
			}
			if first < 0 {
				first, firstEx = i, ex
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
				k.errf(at, "the examples of values %q do not reach a result on any path. on the path from %q, %s. change an example", b.decl.Name, paths[first].from, k.exampleConflict(paths[first].hits, conds, firstEx))
			}
		}
	}
	// after: 結果に到達する経路の条件の中で、式が項目の範囲を出るか。after ごとに、最初に見つかった1つを報告する
	afterDone := make([]bool, len(b.afters))
	type afterKey struct{ key, after int32 }
	var seen []afterKey
	bi := int32(-1)
	for i, x := range vl.blocks {
		if x == b {
			bi = int32(i)
		}
	}
	for _, i := range idxs {
		p := &paths[i]
		// この経路で作ったレコードの項目のうち、作った値のままのもの
		var born map[int32]*fNode
		for _, ar := range p.afters {
			ai := ar.idx
			a := vl.blocks[ar.block].afters[ai]
			var created []*fNode
			if a.born == nil && len(born) > 0 {
				for _, id := range slices.Sorted(maps.Keys(born)) {
					created = append(created, born[id])
				}
			}
			for _, t := range a.tos {
				switch {
				case t.bornEq != nil:
					if born == nil {
						born = map[int32]*fNode{}
					}
					born[t.item] = t.bornEq
				default:
					delete(born, t.item)
				}
			}
			if ar.block != bi || afterDone[ai] || keyRes[pathRes[i]].status != solveSat {
				continue
			}
			ak := afterKey{pathRes[i], ai}
			dup := false
			for _, x := range seen {
				dup = dup || x == ak
			}
			if dup && created == nil {
				continue
			}
			seen = append(seen, ak)
			n := len(k.out)
			cond := keyNode[pathRes[i]]
			if created != nil {
				cond = fAndOf(append(created, nonNil(cond))...)
			}
			k.afterOut(b.afters[ai], cond)
			if len(k.out) > n {
				afterDone[ai] = true
			}
		}
	}
	// given の名前を付けた項目（その entity の given の名前でなければエラー）と、同じ entity の given が2つある経路で
	// 名前を付けない項目（どちらの1件の値か決まらないので、エラー）。呼び出しの結果の条件と after の行を調べる。分岐点と after ごとに1つ
	reported := map[int32]bool{}
	afterRep := make([]bool, len(b.afters))
	for _, i := range idxs {
		p := &paths[i]
		gs := twoBy[p.seq]
		for _, h := range p.hits {
			pt := vl.points[h.point]
			if pt.block != bi || pt.state != nil || reported[h.point] {
				continue
			}
			// 名前を付けた項目を先に照らす（名前を付けない項目に置き換えたものも、quals に残っている）
			var items []int32
			for _, r := range pt.rows {
				items = append(items, r.quals...)
			}
			for _, r := range pt.rows {
				items = exprItems(r.expr, items)
			}
			if msg := givenItemsMsg(b, items, gs, entOf); msg != "" {
				reported[h.point] = true
				k.errf(pt.at, "%q is called on a path where %s", pt.label, msg)
			}
		}
		for _, ar := range p.afters {
			if ar.block != bi || afterRep[ar.idx] {
				continue
			}
			a := b.afters[ar.idx]
			items := append(append([]int32(nil), a.quals...), afterReads(a)...)
			if msg := givenItemsMsg(b, items, gs, entOf); msg != "" {
				afterRep[ar.idx] = true
				k.errf(a.decl, "%s is reached on a path where %s", a.what(), msg)
			}
		}
	}
	// 中身を変えた関連端の集合を読む分岐点と after。分岐点と after ごとに1つ
	staleRep := map[staleHit]bool{}
	for _, i := range idxs {
		for _, h := range paths[i].stale {
			at, what := syntax.Item(nil), ""
			switch {
			case h.point >= 0 && vl.points[h.point].block == bi:
				at, what = vl.points[h.point].at, fmt.Sprintf("%q", vl.points[h.point].label)
			case h.point < 0 && h.after.block == bi:
				a := b.afters[h.after.idx]
				at, what = a.decl, a.what()
			default:
				continue
			}
			h.path = ""
			if staleRep[h] {
				continue
			}
			staleRep[h] = true
			if h.why != "" {
				k.errf(at, "%s %s", what, h.why)
				continue
			}
			if h.added {
				k.errf(at, "%s reads the records of a reference with any or all before an add on the same path. the records before an add cannot be read, only their count. read them after the change, or use count", what)
				continue
			}
			if h.sum {
				k.errf(at, "%s reads a sum in a calculation at a time when the records of the reference differ from the ones at another read on the same path. before and after a change, only the sum of one item compared as it is can be read. write the condition as \"sum reference.item\" compared with a number, or read the sum only after every change", what)
				continue
			}
			k.errf(at, "%s reads the records of a reference on a path that changes it before the call. this is not supported in this form. when the change is made through another given, write a condition with \"is\" or \"is not\" between the two givens before the change. every change must come before every read", what)
		}
	}
	return k.out
}

// after の行が読む項目。
func afterReads(a *vAfter) []int32 {
	var items []int32
	for _, t := range a.tos {
		items = operandItems(t.val, append(items, t.item))
	}
	for _, x := range a.iss {
		items = exprItems(x.expr, operandItems(x.val, append(items, x.item)))
	}
	return items
}

// 項目の並び items のうち、経路の given（gs）で読めないものの文。無ければ空。
// given の名前を付けた項目は、その entity の given に、その名前が無ければ読めない。名前を付けない項目は、その entity の given が
// 2つ以上あれば読めない（どちらの1件の値か決まらない）。
func givenItemsMsg(b *vBlock, items []int32, gs []twoGivens, entOf func(*vItem, *vBlock) []*syntax.Entity) string {
	for _, id := range items {
		it := &b.items[id]
		if it.coll != "" {
			// 集合は、もとの given の経路でだけ読める
			from, _, _ := strings.Cut(it.coll, ".")
			if !slices.ContainsFunc(gs, func(g twoGivens) bool { return contains(g.names, from) }) {
				return fmt.Sprintf("%q is not a given there. %q reads it", from, it.written)
			}
			continue
		}
		ents := entOf(it, b)
		if len(ents) == 0 {
			continue
		}
		if it.qual != "" {
			found := false
			var names []string
			for _, g := range gs {
				for _, e := range ents {
					if g.ent == e {
						names = append(names, g.names...)
						found = found || contains(g.names, it.qual) || contains(g.born, it.qual)
					}
				}
			}
			if !found && strings.Contains(it.qual, ".") {
				return fmt.Sprintf("%q cannot be followed there. %q reads it. from a given of the path, only a reference of multiplicity 1, or one of multiplicity 0..1 after a condition says that it points at a record (\"is not null\"), can be followed. write a given for the record, as \"given 名前: %s\"", it.qual, it.written, it.qual)
			}
			if !found {
				var qs []string
				for _, n := range names {
					if !contains(qs, fmt.Sprintf("%q", n)) {
						qs = append(qs, fmt.Sprintf("%q", n))
					}
				}
				if len(qs) == 0 {
					return fmt.Sprintf("%q is not a given, and no given of %q is there. %q reads it", it.qual, ents[0].Name, it.written)
				}
				return fmt.Sprintf("%q is not a given of %q. %q reads it. the givens of %q are %s", it.qual, ents[0].Name, it.written, ents[0].Name, strings.Join(qs, ", "))
			}
			continue
		}
		for _, g := range gs {
			if len(g.names) < 2 {
				continue
			}
			for _, e := range ents {
				if g.ent == e {
					var qs []string
					for _, n := range g.names {
						qs = append(qs, fmt.Sprintf("%q", n))
					}
					return fmt.Sprintf("%q has two givens (%s), so the values cannot tell which one %q belongs to. write the given name before the item, as \"%s.%s\"", e.Name, strings.Join(qs, ", "), it.name, g.names[0], it.name)
				}
			}
		}
	}
	return ""
}

// 式と項に出る項目を、out に足す。
func exprItems(x *vExpr, out []int32) []int32 {
	if x == nil {
		return out
	}
	out = exprItems(x.b, exprItems(x.a, out))
	switch x.kind {
	case exCompare:
		out = operandItems(x.r, operandItems(x.l, out))
	case exEnum, exMatches, exIn:
		out = operandItems(x.l, out)
	case exRule:
		for _, a := range x.args {
			out = operandItems(a, out)
		}
	}
	return out
}

func operandItems(o vOperand, out []int32) []int32 {
	if o.arith != nil {
		return operandItems(o.arith.r, operandItems(o.arith.l, out))
	}
	if o.item >= 0 {
		out = append(out, o.item)
	}
	return out
}

func nonNil(f *fNode) *fNode {
	if f == nil {
		return nTrue
	}
	return f
}

// 分岐の並びの条件の「かつ」。値で決まらない分岐先（external）や、行の無い分岐先を含む分岐は、条件にしない。
func (k *vChecker) pathFormula(hits []pathHit, conds [][]vDestCond) *fNode {
	var parts []*fNode
	var blocks []int32
	for _, h := range hits {
		if f := k.hitFormula(h, conds); f != nil {
			parts = append(parts, f)
			blocks = appendUnique(blocks, k.vl.points[h.point].block)
		}
	}
	// 経路が値を読むブロックの中に書いた assume
	for _, bi := range blocks {
		if a := k.vl.blocks[bi].ownAsm; a != nil {
			parts = append(parts, a)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// 分岐1つの、経路の式の条件。分岐先が1つなら、priority で前に並ぶ分岐先の条件の否定を足す（2026-12-29。テストデータの行の
// hitCond と同じ読み方。相手が順を決める priority … external は足さない）。分岐先の条件の重なりの検査は、conds をそのまま読む。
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
	if len(ors) == 1 {
		if pt := k.vl.points[h.point]; pt.prioX == "" {
			for _, p := range pt.prio {
				if h.dests&(1<<uint(p)) != 0 {
					break
				}
				if cs[p].f != nil {
					ors[0] = fAndOf(ors[0], negNode(cs[p].f, k.b))
				}
			}
		}
	}
	return k.substHit(h, fOrOf(ors...), false)
}

// 成り立たない並びから、矛盾する分岐の組を探す。2つの組で矛盾すればその2つ、無ければ、成り立たなくなるところまで全部。
func (k *vChecker) conflictHits(hits []pathHit, conds [][]vDestCond) []pathHit {
	fs := make([]*fNode, len(hits))
	for i, h := range hits {
		fs[i] = k.hitFormula(h, conds)
	}
	var used []int
	for i, h := range hits {
		f := fs[i]
		if f == nil {
			continue
		}
		if a := k.vl.blocks[k.vl.points[h.point].block].ownAsm; a != nil {
			f = fAndOf(f, a)
		}
		if k.solve(k.withAssumes(f)).status == solveUnsat {
			return []pathHit{h}
		}
		for j := 0; j < i; j++ {
			if fs[j] == nil {
				continue
			}
			if k.solve(k.withAssumes(fAndOf(fs[j], f))).status == solveUnsat {
				return []pathHit{hits[j], h}
			}
		}
		used = append(used, i)
		var parts []*fNode
		var blocks []int32
		for _, u := range used {
			parts = append(parts, fs[u])
			blocks = appendUnique(blocks, k.vl.points[hits[u].point].block)
		}
		for _, bi := range blocks {
			if a := k.vl.blocks[bi].ownAsm; a != nil {
				parts = append(parts, a)
			}
		}
		if k.solve(k.withAssumes(fAndOf(parts...))).status == solveUnsat {
			var out []pathHit
			for _, u := range used {
				out = append(out, hits[u])
			}
			return out
		}
	}
	return hits
}

// 同じ操作の中で値を変えた after を、あとの条件に代入できなかったときの文。無ければ空。
func (k *vChecker) badAfterNote(ar *afterRef) string {
	if ar == nil {
		return ""
	}
	a := k.vl.blocks[ar.block].afters[ar.idx]
	return fmt.Sprintf(". after %q is %q changes a value that a later condition in the same operation reads, but the new value is not an expression furumo can carry, so that condition reads the value before the operation", a.call[0]+"."+a.call[1], a.result)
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
	var parts []*fNode
	for _, i := range k.b.use {
		// given の名前を付けた項目には当てない。例の値は項目に1つで、2つの given に当てると、同じ値になる
		// 関連端の集合の中の項目にも当てない。例の値は1件の値で、全部の件に当てると、any と all の条件が満たせない
		if k.b.items[i].qual != "" || k.b.items[i].coll != "" {
			continue
		}
		if n := k.exampleOfItem(i); n != nil {
			parts = append(parts, n)
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// 項目1つを、例の値に決める式。例が無ければ nil。
func (k *vChecker) exampleOfItem(i int32) *fNode {
	b := k.b
	p := b.prep
	it := &b.items[i]
	ref := vref{item: i}
	eq := func(r vref, v int64) *fNode {
		return fAndOf(leaf(lit{kind: lDiff, x: r, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: r, c: -v}))
	}
	var n *fNode
	switch {
	case it.kind == vMany:
		if p.cntHas[i] {
			return eq(vref{item: i, count: true}, p.cnt[i])
		}
		return nil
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
		return nil
	}
	if it.parent >= 0 {
		// 一覧の中の項目の例は、全部の要素の値
		n = leaf(lit{kind: lQuant, all: true, q: n, many: it.parent})
	}
	return n
}

// 経路の例の値の式。plain は exampleNode の式。unique の項目は、経路が読む given の名前を付けた項目のどれか1件が例の値で、
// ほかの件は別の値（uniqueAssumes）。どの件に当てるかは決めない。どちらも無ければ nil。
func (k *vChecker) pathExample(plain, path *fNode) *fNode {
	var parts []*fNode
	if plain != nil {
		parts = append(parts, plain)
	}
	if path != nil && k.hasUnique() {
		read := nodeItems(path, nil)
		slices.Sort(read)
		copies := map[int32][]*fNode{}
		var bases []int32
		for _, i := range slices.Compact(read) {
			it := &k.b.items[i]
			// 名前を付けない項目を読む経路は、plain が当てている
			if it.unique == nil || it.qual == "" || containsInt32(read, it.base) {
				continue
			}
			if n := k.exampleOfItem(i); n != nil {
				if copies[it.base] == nil {
					bases = append(bases, it.base)
				}
				copies[it.base] = append(copies[it.base], n)
			}
		}
		for _, b := range bases {
			parts = append(parts, fOrOf(copies[b]...))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

func (k *vChecker) hasUnique() bool {
	for _, i := range k.b.use {
		if it := &k.b.items[i]; it.unique != nil && it.qual != "" {
			return true
		}
	}
	return false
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

// 範囲の中では成り立たない経路を、入れる整数の項目の範囲の1つ外の値（under、over）で解き直す。その項目の範囲を外して解く（solveOpen）。
// 範囲外の値だけを受ける分岐（1..20 で「20より大きい」）は、範囲外の値を処理する分岐が要るという検査に従って書いたもの。
// untested で外した観点は使わない。成り立つ組があれば、その結果。
func (k *vChecker) solveOutside(f *fNode) (solveResult, bool) {
	b := k.b
	for _, x := range nodeItems(f, nil) {
		it := &b.items[x]
		if it.src != srcBy || it.kind != vInt || it.parent >= 0 {
			continue
		}
		for _, side := range []struct {
			aspect string
			end    *vOperand
			delta  int64
		}{{"under", it.low, -1}, {"over", it.high, 1}} {
			if side.end == nil || hasAspect(it, side.aspect) {
				continue
			}
			ref, c, ok := k.endRef(it, side.end)
			if !ok {
				continue
			}
			if r := k.solveOpen(f, x, ref, c+side.delta); r.status == solveSat {
				return r, true
			}
		}
	}
	return solveResult{}, false
}

// 項目 x の範囲を外し、x を ref + v に決めて、f を解く。計算のつながり（「残高 + 金額」）の中の x も、その値になる。
func (k *vChecker) solveOpen(f *fNode, x int32, ref vref, v int64) solveResult {
	g := fAndOf(f, eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: x}, y: ref, c: v}, quant: -1}))
	return solveFormulaOpen(k.b, k.withAssumes(g), maxSolveSteps, &k.tc, -1, 0, nil, nil, x)
}

// 両立しない分岐の文。分岐が1つだけなら、相手は値のブロックの範囲と assume と、経路の state の値なので、そう書く
// （「… cannot happen together」だけでは、何と両立しないかが読めない）。
func (k *vChecker) conflictText(ch []pathHit) string {
	if len(ch) == 1 {
		return fmt.Sprintf("%s cannot happen under the ranges and assume of %s, with the state values on the path", k.hitsText(ch), k.blocksText(ch))
	}
	return fmt.Sprintf("%s cannot happen together under %s", k.hitsText(ch), k.blocksText(ch))
}

// テストケースを作った続き（scenarioに到達したあとの読み込み直し）を、値の層が読む経路にも選ぶ（2026-12-30）。
// テストケースは、続きの候補（alts）から1つを選び直して作る（testCaseRows の pickTailWith）。値の層は、選び直す前の経路の記録から、
// 通った分岐（hits）と state の値を読んでいたので、テストケースの事前条件と、テストデータの値が食い違った（空のカートの読み込み直しの
// 経路から値を取り、事前条件の「カートに商品が入っている」に、テストデータが「明細が0件」になった）。
// テストケースを作った記録（rowTrace）と、続きの部分が同じ候補を選ぶ。合う候補が無い経路は、そのまま。
func pickedTails(paths []keptPath, rowTrace []traceEvent) []keptPath {
	var tail []traceEvent
	for _, p := range paths {
		if p.tailAt <= 0 || len(p.alts) < 2 {
			continue
		}
		for _, a := range p.alts {
			if len(a.trace) == len(rowTrace) && reflect.DeepEqual(a.trace, rowTrace) && p.tailAt <= len(a.trace) {
				tail = a.trace[p.tailAt:]
				break
			}
		}
		if tail != nil {
			break
		}
	}
	if tail == nil {
		return paths
	}
	out := make([]keptPath, len(paths))
	for i, p := range paths {
		out[i] = p
		if p.tailAt <= 0 || len(p.alts) < 2 {
			continue
		}
		for _, a := range p.alts {
			if p.tailAt <= len(a.trace) && len(a.trace)-p.tailAt == len(tail) && reflect.DeepEqual(a.trace[p.tailAt:], tail) {
				if a.vars == nil {
					a.vars = p.vars
				}
				a.alts, a.setup, a.tailAt, a.prefix, a.contAt, a.givens = p.alts, p.setup, p.tailAt, p.prefix, p.contAt, p.givens
				out[i] = a
				break
			}
		}
	}
	return out
}

// 経路の最後が、ほかの system の entry の中を読んで返った結果なら、その system と entry と、呼び出しを記録した位置。そうでなければ nil。
func (m *Model) returnedEntry(trace []traceEvent) (*System, *syntax.Entry, int) {
	last := len(trace) - 1
	if last < 0 || trace[last].kind != "return" || trace[last].direct {
		return nil, nil, 0
	}
	depth := 0
	for i := last - 1; i >= 0; i-- {
		switch ev := trace[i]; {
		case ev.kind == "return" && !ev.direct:
			depth++
		case ev.kind == "call":
			if depth > 0 {
				depth--
				continue
			}
			if !ev.entry {
				return nil, nil, 0
			}
			if sys := m.Systems[ev.to]; sys != nil {
				return sys, sys.Entries[ev.callee], i
			}
			return nil, nil, 0
		}
	}
	return nil, nil, 0
}

// 位置 after より後の分岐に、値の条件を持つ判断があるか（state の分岐は数えない）。
func valueDecided(vl *valueLayer, hits []pathHit, at []int, after int) bool {
	for i, h := range hits {
		if at[i] > after && vl.points[h.point].state == nil {
			return true
		}
	}
	return false
}

// entry の中に、判断でない呼び出しがあるか。あれば、結果は値の条件だけでは決まらない。
func (m *Model) callsBesidesDecisions(sys *System, e *syntax.Entry) bool {
	other := false
	walkLowerItems(m.entryBody(e), func(it syntax.Item) {
		c, ok := it.(*syntax.Call)
		if !ok {
			return
		}
		other = other || len(c.Target) != 1 || sys.Decisions[c.Target[0]] == nil
	})
	return other
}
