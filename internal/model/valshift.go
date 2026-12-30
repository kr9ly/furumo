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
}

// 並び ss の番号（1から）。
func (st *subTable) internShifts(ss []countShift) int32 {
	var b strings.Builder
	for _, s := range ss {
		fmt.Fprintf(&b, "%d.%d,", s.item, s.k)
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
			var all []collChange
			for _, c := range changes {
				if c.item == r.parent {
					all = append(all, c)
				}
			}
			s := countShift{r.parent, netCount(all) - netCount(r.changes)}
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
func (k *vChecker) shiftCounts(n *fNode, ss []countShift) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, c := range n.kids {
			ks[i] = k.shiftCounts(c, ss)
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
	c := l.c
	for _, s := range ss {
		if l.x.count && l.x.item == s.item {
			c += int64(s.k)
		}
		if l.y.count && l.y.item == s.item {
			c -= int64(s.k)
		}
	}
	if c == l.c {
		return n
	}
	l.c = c
	return leaf(l)
}
