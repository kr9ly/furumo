package model

import "time"

// 値の表の、日付の観点の行。
//
// 日付と時刻の足し引きを含む比べる式にだけ付ける。足し引きの無い比較（有効期限と注文した月）には付けない。
// 観点が見つけるのは日付の計算の誤りで、計算が無ければ、確かめるものが無い。比べる式（x - y <= c）の c は、
// 「より前」の比べ方でも0でなくなる（x < y は x - y <= -1）ので、書いた条件に、その2つの項目を足し引きして比べる式があるかで決める。
// 等号の点（x - y = c）を保ったまま、早いほうの項目を、例の値の近くで、境界をまたぐ値に動かす。
//   - monthend: 早いほうを、その月の最後の日にする（日の足し引き）
//   - leapday: 早いほうを、例の年から見て次のうるう年の2月28日にする（日の足し引き。足した結果が2月29日をまたぐ）
//   - newyear: 早いほうを、例の年の12月31日（月の項目なら12月）にする
//   - midnight: 早いほうを、例の日の23時59分（秒の項目なら59秒）にする（日時と時刻の項目）
// 比べる式には、足した単位が残らないので、日時の項目では、差が日の倍数なら日の観点も付け、0時またぎはいつも付ける。

type vAspectKey struct {
	atom   vAtomKey
	aspect string
}

// 比べる式 a の、日付の観点の行。
func (d *rowDeriver) dateRows(ci int, f *fNode, a vAtom, rows []vValRow) []vValRow {
	b := d.k.b
	l := a.l
	if l.c == 0 || l.x.item < 0 || l.y.item < 0 || l.x.count || l.y.count || a.quant >= 0 {
		return rows
	}
	xi, yi := &b.items[l.x.item], &b.items[l.y.item]
	if xi.kind != yi.kind || !d.shiftedPair(l.x.item, l.y.item) {
		return rows
	}
	// 等号の点で、早いほう
	e, gap := l.y, l.c
	if l.c < 0 {
		e, gap = l.x, -l.c
	}
	ei := &b.items[e.item]
	p := b.prep
	if !p.exHas[e.item] {
		return rows
	}
	ex := p.ex[e.item]
	type cand struct {
		name string
		v    int64
	}
	var cands []cand
	switch ei.kind {
	case vDate:
		t := time.Unix(ex*86400, 0).UTC()
		end := time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC)
		cands = append(cands, cand{"monthend", end.Unix() / 86400})
		cands = append(cands, cand{"leapday", leapEve(t.Year()).Unix() / 86400})
		cands = append(cands, cand{"newyear", time.Date(t.Year(), 12, 31, 0, 0, 0, 0, time.UTC).Unix() / 86400})
	case vMonth:
		cands = append(cands, cand{"newyear", ex/12*12 + 11})
	case vDatetime:
		unit := int64(60) // 1分の秒
		if ei.unit == "second" {
			unit = 1
		}
		t := time.Unix(ex*unit, 0).UTC()
		day := int64(86400) / unit
		at := func(u time.Time) int64 {
			return time.Date(u.Year(), u.Month(), u.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC).Unix() / unit
		}
		// 比べる式には、足した単位が残らない（24 hour と 1 day は同じ式）。差が日の倍数なら、日の観点も付ける
		if gap%day == 0 {
			cands = append(cands, cand{"monthend", at(time.Date(t.Year(), t.Month()+1, 0, 0, 0, 0, 0, time.UTC))})
			cands = append(cands, cand{"leapday", at(leapEve(t.Year()))})
			cands = append(cands, cand{"newyear", at(time.Date(t.Year(), 12, 31, 0, 0, 0, 0, time.UTC))})
		}
		last := time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 0, 0, time.UTC)
		if unit == 1 {
			last = last.Add(59 * time.Second)
		}
		cands = append(cands, cand{"midnight", last.Unix() / unit})
	case vTime:
		v := int64(23*60 + 59)
		if ei.unit == "second" {
			v = v*60 + 59
		}
		cands = append(cands, cand{"midnight", v})
	}
	for _, c := range cands {
		if hasAspect(xi, c.name) || hasAspect(yi, c.name) {
			continue
		}
		key := vAspectKey{atomKey(a, false), c.name}
		if d.seenAspect[key] {
			continue
		}
		fix := fAndOf(leaf(lit{kind: lDiff, x: e, y: zeroRef, c: c.v}), leaf(lit{kind: lDiff, x: zeroRef, y: e, c: -c.v}))
		r := d.solve(fAndOf(f, eqNode(a), fix))
		if r.status != solveSat {
			continue
		}
		d.seenAspect[key] = true
		rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimAspect, model: r.model, reads: d.readsOf(f), cites: []vCite{{kind: citeAspect, atom: a, end: c.name, item: e.item}}})
	}
	return rows
}

// 項目 x と y を、足し引き（単位の付いた項）をして比べる式が、分岐点の条件にあるか。
func (d *rowDeriver) shiftedPair(x, y int32) bool {
	if d.shifted == nil {
		d.shifted = d.k.vl.shiftedPairs()
	}
	return d.shifted[itemPair(x, y)]
}

// 足し引きして比べる項目の組。値の層で1回作る（並行でない処理から呼ぶ。ほかは読むだけ）。
func (vl *valueLayer) shiftedPairs() map[[2]int32]bool {
	if vl.shifted != nil {
		return vl.shifted
	}
	shifted := map[[2]int32]bool{}
	{
		var walk func(e *vExpr)
		walk = func(e *vExpr) {
			if e == nil {
				return
			}
			walk(e.a)
			walk(e.b)
			if e.kind != exCompare || e.l.item < 0 || e.r.item < 0 {
				return
			}
			shift := false
			for _, t := range append(append([]syntaxTerm(nil), e.l.terms...), e.r.terms...) {
				shift = shift || t.Unit != ""
			}
			if shift {
				shifted[itemPair(e.l.item, e.r.item)] = true
			}
		}
		for _, pt := range vl.points {
			for _, r := range pt.rows {
				walk(r.expr)
			}
		}
		for _, rl := range vl.rules {
			walk(rl.body)
		}
	}
	return shifted
}

func itemPair(x, y int32) [2]int32 {
	if x > y {
		x, y = y, x
	}
	return [2]int32{x, y}
}

// 例の年から見て次のうるう年（その年を含む）の2月28日。足した結果が2月29日をまたぐ。
func leapEve(year int) time.Time {
	for y := year; ; y++ {
		if y%4 == 0 && (y%100 != 0 || y%400 == 0) {
			return time.Date(y, 2, 28, 0, 0, 0, 0, time.UTC)
		}
	}
}
