package model

import (
	"fmt"
	"slices"
	"strings"
)

// 同じ経路で、add と remove の前と後の両方で、集合の件数を読む。
//
// 解く件数は、呼び出しの時点（変えたあと）の1つ。変える前の分岐は、件数の定数を、あとの変化の分だけずらして解く。
// 表に書く準備する件数は、この1つから、変化の分を引いて決まる。

// 集合 item の件数が、この分岐で読む時点では、呼び出しの時点より k 件少ない。
type countShift struct {
	item int32
	k    int8
	// その時点の件数を言う語「「X」の追加前の」
	words string
	// 解く集合に無くて、この読みの時点の集合にあるレコードの given の名前（\x00 でつなぐ）。要素を読む分岐だけ
	extra string
	// 「delete all」のあとに読む。件数と合計は0、any は偽、all は真
	emptied bool
}

// 並び ss の番号（1から）。
func (st *subTable) internShifts(ss []countShift) int32 {
	var b strings.Builder
	for _, s := range ss {
		fmt.Fprintf(&b, "%d.%d.%s.%s.%t,", s.item, s.k, s.words, s.extra, s.emptied)
	}
	key := b.String()
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.shiftIdx == nil {
		st.shiftIdx = map[string]int32{}
		st.shifts = [][]countShift{nil}
	}
	if n, ok := st.shiftIdx[key]; ok {
		return n
	}
	n := int32(len(st.shifts))
	st.shifts = append(st.shifts, ss)
	st.shiftIdx[key] = n
	return n
}

func (st *subTable) shiftsAt(n int32) []countShift {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.shifts[n]
}

func netCount(cs []collChange) (n int8) {
	for _, c := range cs {
		if c.add {
			n++
		} else {
			n--
		}
	}
	return n
}

func changesOf(changes []collChange, item int32) (out []collChange) {
	for _, c := range changes {
		if c.item == item {
			out = append(out, c)
		}
	}
	return out
}

// 集合の名前に、読む時点の語を付けた値の層。vl に付いている語（「追加後の」）は、ss の集合だけ替える。
func (vl *valueLayer) earlyLayer(ss []countShift) *valueLayer {
	plain := vl
	if vl.unrenamed != nil {
		plain = vl.unrenamed
	}
	var cs []modelChange
	for _, s := range ss {
		cs = append(cs, modelChange{collChange: collChange{item: s.item}, prefix: s.words, lead: strings.TrimSuffix(s.words, "の") + "に、"})
	}
	return plain.renamed(cs)
}

// 経路の全部の変化が all の集合を、変化が done まで進んだ時点で読むときの語。
func (m *Model) earlyWords(all, done []collChange) string {
	if len(done) == 0 {
		return m.changePrefix(all, "前", "の")
	}
	return m.changePrefix(done, "後", "の")
}

// 経路の、後の読みより前の時点で読む呼び出しと判断の位置ごとの、項目をその時点の語で呼ぶ Model。呼び出しの結果が返った位置にも置く。
// 無ければ nil。
func (m *Model) earlyModels(sq *sequence, p *keptPath) map[int]*Model {
	if m.vals == nil || len(m.vals.collOf) == 0 {
		return nil
	}
	c := m.collReads(sq, p)
	changes, early := c.changes, c.early
	words := map[int]map[int32]string{}
	// 「delete all」のあとの読みは、条件の文に「削除後の」を付ける
	if slices.ContainsFunc(p.trace, func(ev traceEvent) bool { r := ev.rel(); return r.cleared != "" || r.bulkDelete }) {
		for i, ev := range p.trace {
			if ev.kind != "call" && ev.kind != "decision" {
				continue
			}
			for _, parent := range sortedIDs(m.collParents()) {
				if m.clearedRead(p.trace[:i], m.vals.items[parent].coll, m.vals.collEnd[parent]) {
					if words[i] == nil {
						words[i] = map[int32]string{}
					}
					words[i][parent] = "削除後の"
					if !slices.ContainsFunc(changes, func(ch collChange) bool { return ch.item == parent }) {
						changes = append(changes, collChange{item: parent})
					}
				}
			}
		}
	}
	if len(early) == 0 && len(words) == 0 {
		return nil
	}
	for _, r := range early {
		if words[r.before] == nil {
			words[r.before] = map[int32]string{}
		}
		words[r.before][r.parent] = m.earlyWords(changesOf(changes, r.parent), r.changes)
	}
	out := map[int]*Model{}
	for at, w := range words {
		out[at] = m.renamedFor(sq, p, changes, w)
	}
	var calls []int
	for i, e := range p.trace {
		switch e.kind {
		case "call":
			calls = append(calls, i)
		case "return":
			for j := len(calls) - 1; j >= 0; j-- {
				if p.trace[calls[j]].to == e.from {
					if em := out[calls[j]]; em != nil {
						out[i] = em
					}
					calls = calls[:j]
					break
				}
			}
		}
	}
	return out
}

// 経路の分岐 hits に、件数のずれを付ける。readAt は、分岐ごとの、値を読んだ呼び出しの、経路の記録の位置。
func (m *Model) shiftHits(sq *sequence, p *keptPath, hits []pathHit, readAt []int) {
	c := m.collReads(sq, p)
	emptied := slices.ContainsFunc(p.trace, func(ev traceEvent) bool { r := ev.rel(); return r.cleared != "" || r.bulkDelete })
	if len(c.early) == 0 && !emptied {
		return
	}
	for i := range hits {
		var ss []countShift
		// readAt が -1 の分岐は、経路の記録より前の読みなので、まだ何も消えていない
		if emptied && readAt[i] >= 0 {
			for _, parent := range m.emptiedColls(p.trace[:readAt[i]], hits[i].point) {
				ss = append(ss, countShift{item: parent, words: "削除後の", emptied: true})
				hits[i].moved = true
			}
		}
		for _, r := range c.reads {
			if r.before != readAt[i] {
				continue
			}
			k, extra := c.offset(r)
			s := countShift{item: r.parent, k: k, words: m.earlyWords(changesOf(c.changes, r.parent), r.changes)}
			// 要素を読むなら、解く集合に無いレコードも見る
			if slices.ContainsFunc(c.reads, func(e collRead) bool { return e.before == r.before && e.parent == r.parent && e.elems }) {
				s.extra = strings.Join(extra, "\x00")
			}
			// 変える前の集合を解くときは、ずらさない読みにも、読む時点の語が要る
			if (s.k != 0 || s.extra != "" || c.solveBefore[r.parent]) && !slices.Contains(ss, s) {
				ss = append(ss, s)
				hits[i].moved = hits[i].moved || s.k != 0 || s.extra != ""
			}
		}
		if len(ss) > 0 {
			hits[i].shift = m.vals.subs.internShifts(ss)
		}
	}
}

// 件数や要素を計算に使わず、比べるだけの式か。要素の項目の合計（sum 端.項目）は、比べるだけならよい。中の文字列の項目を読む式（中身の分からない条件になる）も除く。
func (vl *valueLayer) plainReads(e *vExpr) bool {
	if e == nil {
		return true
	}
	switch e.kind {
	case exAnd, exOr, exNot:
		return vl.plainReads(e.a) && vl.plainReads(e.b)
	}
	for _, it := range exprItems(e, nil) {
		if vl.items[it].parent >= 0 && vl.items[it].kind == vText {
			return false
		}
	}
	// 件数は、足し引きと定数倍の計算に使ってもよい（ずらす分が定数になる。shiftCounts）。合計は、そのまま比べるだけ
	var linear func(o vOperand) bool
	linear = func(o vOperand) bool {
		a := o.arith
		if a == nil {
			return true
		}
		constant := func(o vOperand) bool { return o.arith == nil && o.item == -1 && !o.count }
		switch a.op {
		case '+', '-':
			return linear(a.l) && linear(a.r)
		case '*':
			return constant(a.l) && linear(a.r) || constant(a.r) && linear(a.l)
		}
		return false
	}
	bare := func(o vOperand) bool {
		return o.arith != nil && o.arith.op == 's' && o.arith.l.arith == nil || linear(o)
	}
	// 1つの計算に使う件数は、1つの集合まで（文に付ける、読む時点の語が1つに決まる）
	counted := int32(-1)
	var one func(o vOperand) bool
	one = func(o vOperand) bool {
		if a := o.arith; a != nil {
			return one(a.l) && one(a.r)
		}
		if !o.count {
			return true
		}
		if counted >= 0 && counted != o.item {
			return false
		}
		counted = o.item
		return true
	}
	if (e.l.arith != nil || e.r.arith != nil) && !(one(e.l) && one(e.r)) {
		return false
	}
	return bare(e.l) && bare(e.r)
}

// 項目 r の値が、集合 coll の件数を何倍して足したものか。足し引きの補助の項目は、項をたどる。
func (vl *valueLayer) countCoef(r vref, coll int32) int64 {
	if r.item < 0 {
		return 0
	}
	if r.count {
		if r.item == coll {
			return 1
		}
		return 0
	}
	aux := vl.items[r.item].aux
	if aux == 0 || vl.links[aux-1].kind != linkSum {
		return 0
	}
	n := int64(0)
	for _, t := range vl.links[aux-1].ts {
		n += t.k * vl.countCoef(t.ref, coll)
	}
	return n
}

// 式が、要素の合計を読むか。
func readsSum(e *vExpr) bool {
	if e == nil {
		return false
	}
	switch e.kind {
	case exAnd, exOr, exNot, exImplies:
		return readsSum(e.a) || readsSum(e.b)
	}
	var has func(o vOperand) bool
	has = func(o vOperand) bool {
		return o.arith != nil && (o.arith.op == 's' || has(o.arith.l) || has(o.arith.r))
	}
	return has(e.l) || has(e.r)
}

// 集合の中の条件 n の葉に、変更の前の条件の葉であることを覚えさせる。
func (k *vChecker) beforeNode(n *fNode, s countShift, point int32) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, c := range n.kids {
			ks[i] = k.beforeNode(c, s, point)
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fTrue, fFalse:
		return n
	}
	l := n.lit
	if l.kind == lDiff && l.sub == 0 {
		l.sub = k.vl.subs.addProv(litProv{x: l.x, y: l.y, c: l.c, point: point, before: s.words, coll: s.item + 1})
		// 同じ値の点でも、変える前の条件の点と後の条件の点は、別の境界値
		l.subAt = -200 - s.item
	}
	return leaf(l)
}

// 集合の中の条件 n を、given の名前 member のレコードの項目の条件にする。
func (k *vChecker) recordNode(n *fNode, coll int32, member string) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, c := range n.kids {
			ks[i] = k.recordNode(c, coll, member)
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fTrue, fFalse:
		return n
	}
	l := n.lit
	rename := func(r *vref) {
		if r.item >= 0 && k.vl.items[r.item].parent == coll {
			r.item = k.vl.changedRecord(r.item, member)
		}
	}
	rename(&l.x)
	rename(&l.y)
	if l.kind == lDiff {
		l.ops = (&compiler{b: k.b}).opsOf(l.x, l.y)
	}
	if l.req != nil {
		l.req = k.recordNode(l.req, coll, member)
	}
	return leaf(l)
}

// 式 n の件数を、ss の分だけ少ない件数にする。葉は x - y <= c なので、x なら c に足し、y なら引く。
func (k *vChecker) shiftCounts(n *fNode, ss []countShift, point int32) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, c := range n.kids {
			ks[i] = k.shiftCounts(c, ss, point)
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fTrue, fFalse:
		return n
	}
	l := n.lit
	if l.kind == lQuant {
		// 外す前の集合の any は、外したあとの集合の any か、外すレコード。all は、両方とも
		for _, s := range ss {
			if l.many == s.item && s.emptied {
				if l.all {
					return nTrue
				}
				return nFalse
			}
			if l.many != s.item || s.extra == "" {
				continue
			}
			// 文は、集合を変える前の条件として書く（どちらで成り立たせたかは、解き方で、条件ではない）。
			// 両方の葉が、元の条件の葉を覚える（origAtom）
			q := k.beforeNode(l.q, s, point)
			in := l
			in.q = q
			alts := []*fNode{leaf(in)}
			for _, member := range strings.Split(s.extra, "\x00") {
				alts = append(alts, k.recordNode(q, s.item, member))
			}
			if l.all {
				return fAndOf(alts...)
			}
			return fOrOf(alts...)
		}
		return n
	}
	if l.kind != lDiff {
		return n
	}
	c, words, by := l.c, "", int8(0)
	x, y := l.x, l.y
	for _, s := range ss {
		if s.emptied {
			for _, r := range []*vref{&x, &y} {
				if k.vl.readsColl(*r, s.item) {
					*r, words, by = zeroRef, s.words, -1
				}
			}
			continue
		}
		if n := k.vl.countCoef(l.x, s.item); n != 0 {
			c, words, by = c+n*int64(s.k), s.words, s.k
		}
		if n := k.vl.countCoef(l.y, s.item); n != 0 {
			c, words, by = c-n*int64(s.k), s.words, s.k
		}
		// 合計は、足すレコードの値を足した合計の項目にする
		for _, r := range []*vref{&x, &y} {
			if sum, ok := k.sumAfter(*r, s); ok {
				r.item, words, by = sum, s.words, s.k
			}
		}
	}
	if c == l.c && x == l.x && y == l.y {
		return n
	}
	// 文は、ずらす前の葉（読む時点の件数）で書く（origAtom）
	if l.sub == 0 {
		l.sub = k.vl.subs.addProv(litProv{x: l.x, y: l.y, c: l.c, point: point, before: words})
	}
	// 同じ件数の点でも、前の読みの点と後の読みの点は、別の境界値
	if l.subAt == 0 {
		l.subAt = -100 - int32(by)
	}
	l.c = c
	if x == zeroRef && y == zeroRef {
		// 両辺が定数になった式は、値で決まる（0 - 0 <= c）
		if c >= 0 {
			return nTrue
		}
		return nFalse
	}
	if x != l.x || y != l.y {
		l.x, l.y = x, y
		l.ops = (&compiler{b: k.b}).opsOf(x, y)
	}
	return leaf(l)
}

// r が、集合 s の要素の合計の項目なら、s.extra のレコードを足した合計の項目（sumAfterItems が作る）。
func (k *vChecker) sumAfter(r vref, s countShift) (int32, bool) {
	if s.extra == "" || r.item < 0 || r.count {
		return 0, false
	}
	aux := k.vl.items[r.item].aux
	if aux == 0 {
		return 0, false
	}
	if ln := &k.vl.links[aux-1]; ln.kind != linkListSum || ln.many != s.item {
		return 0, false
	}
	members := strings.Split(s.extra, "\x00")
	slices.Sort(members)
	id, ok := k.vl.sumAfter[sumKey{r.item, strings.Join(members, "\x00")}]
	return id, ok
}

// テストデータの行 md の値を言う文を、行の集合の変化を言う語（「「X」の追加後の」）を付けた名前で書く。items は文が読む項目。
func (rw *rowWriter) atRow(md *vModel, items []int32, write func() string) string {
	if md == nil || len(md.changes) == 0 {
		return write()
	}
	old := rw.vl
	by, lead := old.renamed(md.changes).writerFor(items)
	rw.vl, rw.w.vl = by, by
	defer func() { rw.vl, rw.w.vl = old, old }()
	return lead + write()
}

// atRow に渡す、葉が読む項目。変える前の条件の葉は、atomSentence が語を付けるので、渡さない。
func (rw *rowWriter) rowItems(a vAtom) []int32 {
	if rw.vl.origAtomBefore(a) != "" {
		return nil
	}
	return []int32{a.l.x.item, a.l.y.item}
}

// r が、集合 coll の件数か、要素の合計か。
func (vl *valueLayer) readsColl(r vref, coll int32) bool {
	if r.item < 0 {
		return false
	}
	if r.count {
		return r.item == coll
	}
	aux := vl.items[r.item].aux
	return aux > 0 && vl.links[aux-1].kind == linkListSum && vl.links[aux-1].many == coll
}

// 分岐点 point の行が読む集合のうち、trace の「delete all」で空になるもの。
func (m *Model) emptiedColls(trace []traceEvent, point int32) (out []int32) {
	sh := m.vals.vShared
	var items []int32
	for _, row := range m.vals.points[point].rows {
		items = exprItems(row.expr, items)
	}
	for _, id := range items {
		if id < 0 || sh.items[id].coll == "" {
			continue
		}
		parent := id
		if p := sh.items[id].parent; p >= 0 {
			parent = p
		}
		if m.clearedRead(trace, sh.items[id].coll, sh.collEnd[parent]) && !slices.Contains(out, parent) {
			out = append(out, parent)
		}
	}
	return out
}

// 式の件数と合計が、計算に使われていないか。空になる集合の値を、0に置き換えられる形。
func emptiable(e *vExpr) bool {
	if e == nil {
		return true
	}
	switch e.kind {
	case exAnd, exOr, exNot, exImplies:
		return emptiable(e.a) && emptiable(e.b)
	}
	bare := func(o vOperand) bool {
		return o.arith == nil || o.arith.op == 's' && o.arith.l.arith == nil
	}
	return bare(e.l) && bare(e.r)
}

// 値が読む集合の一覧の項目。
func (m *Model) collParents() map[int32]bool {
	out := map[int32]bool{}
	for _, id := range m.vals.collOf {
		out[id] = true
	}
	return out
}
