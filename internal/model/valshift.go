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
}

// 並び ss の番号（1から）。
func (st *subTable) internShifts(ss []countShift) int32 {
	var b strings.Builder
	for _, s := range ss {
		fmt.Fprintf(&b, "%d.%d.%s,", s.item, s.k, s.words)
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
		cs = append(cs, modelChange{collChange{item: s.item}, s.words, ""})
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
	changes, _, early := m.collReads(sq, p)
	if len(early) == 0 {
		return nil
	}
	words := map[int]map[int32]string{}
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
	changes, _, early := m.collReads(sq, p)
	if len(early) == 0 {
		return
	}
	for i := range hits {
		var ss []countShift
		for _, r := range early {
			if r.before != readAt[i] {
				continue
			}
			all := changesOf(changes, r.parent)
			s := countShift{r.parent, netCount(all) - netCount(r.changes), m.earlyWords(all, r.changes)}
			if s.k != 0 && !slices.Contains(ss, s) {
				ss = append(ss, s)
			}
		}
		if len(ss) > 0 {
			hits[i].shift = m.vals.subs.internShifts(ss)
		}
	}
}

// 件数を計算に使わず、件数そのものを比べる式だけか。
func plainCounts(e *vExpr) bool {
	if e == nil {
		return true
	}
	switch e.kind {
	case exAnd, exOr, exNot:
		return plainCounts(e.a) && plainCounts(e.b)
	}
	return e.l.arith == nil && e.r.arith == nil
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
	if l.kind != lDiff {
		return n
	}
	c, words, by := l.c, "", int8(0)
	for _, s := range ss {
		if l.x.count && l.x.item == s.item {
			c, words, by = c+int64(s.k), s.words, s.k
		}
		if l.y.count && l.y.item == s.item {
			c, words, by = c-int64(s.k), s.words, s.k
		}
	}
	if c == l.c {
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
	return leaf(l)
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
