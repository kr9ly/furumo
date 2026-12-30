package model

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// テストデータの行の「テスト条件」の列。この行の値が満たす条件を、テスト仕様書の条件の文と同じ作り方で書く。
//
// 書くのは、右の値の列を読めば、成り立つと確認できる文だけ。行を選んだ理由の分類（境界、範囲の端、優先順位など）は書かない。
// 検証する結果は、テスト仕様書の同じ番号のテストケースにあるので、書かない。
//   - 比べる式の点: 書いた条件の式の形で、差を数で書く（カートの数に1を足した数が、在庫数より1大きい）
//   - 範囲の端: 値そのもの（合計金額が0）。端がほかの項目なら、その項目との関係（新しい数が、カートの上限と同じ）
//   - 2つの誤りが重なる行: 重なっている条件を、両方
//   - 組み合わせ: 等号の点の文を並べる（内側の水準の式は書かない）
//   - 日付の切り替わり: 点の文と、切り替わりを値で確認できる文（年が違う）
//   - 値で決まらない結果の行と、例の値だけの行: 空

// 比べる式の、書いたときの左右（単位の付いた項を含む）。
type cmpSource struct {
	l, r vOperand
}

// 項目の組ごとの、比べる式の書き方。定数との比較は、相手を -1 にする。
func (vl *valueLayer) compareSources() map[[2]int32][]cmpSource {
	out := map[[2]int32][]cmpSource{}
	add := func(l, r vOperand) {
		out[itemPair(l.item, r.item)] = append(out[itemPair(l.item, r.item)], cmpSource{l, r})
	}
	var walk func(e *vExpr)
	walk = func(e *vExpr) {
		if e == nil {
			return
		}
		walk(e.a)
		walk(e.b)
		switch e.kind {
		case exCompare:
			add(e.l, e.r)
		case exIn:
			if e.rng >= 0 && int(e.rng) < len(vl.ranges) {
				rg := vl.ranges[e.rng]
				add(e.l, rg.low)
				add(e.l, rg.high)
			}
		}
	}
	for _, pt := range vl.points {
		for _, r := range pt.rows {
			walk(r.expr)
		}
	}
	return out
}

// テストデータの行の文を作る。節ごとに1つ。
type rowWriter struct {
	vl   *valueLayer
	w    *condWriter
	srcs map[[2]int32][]cmpSource
}

func newRowWriter(vl *valueLayer) *rowWriter {
	return &rowWriter{vl: vl, w: &condWriter{vl: vl}, srcs: vl.compareSources()}
}

// 行のテスト条件の文。
func (rw *rowWriter) rowCondition(r *vValRow) string {
	if r.aim == aimNever {
		return "実行不可能"
	}
	var changed *valueLayer
	if r.model != nil && len(r.model.changes) > 0 {
		// 集合の件数と中身は、呼び出しの時点の値なので、「〜の追加後」を付けて書く（件数は名前の前、要素は文の先頭）
		old := rw.vl
		defer func() { rw.vl, rw.w.vl = old, old }()
		changed = old.renamed(r.model.changes)
	}
	lead := ""
	// items を読む文を書く前に、書く値の層を選ぶ
	use := func(items ...int32) {
		if changed != nil {
			rw.vl, lead = changed.writerFor(items)
			rw.w.vl = rw.vl
		}
	}
	atomItems := func(as ...vAtom) []int32 {
		var out []int32
		for _, a := range as {
			// 変える前の条件の文は、atomSentence が語を付ける
			if rw.vl.origAtomBefore(a) != "" {
				continue
			}
			out = append(out, a.l.x.item, a.l.y.item)
		}
		return out
	}
	var parts []string
	add := func(s string) {
		for _, p := range strings.Split(s, "。") {
			if p != "" && !contains(parts, lead+p) {
				parts = append(parts, lead+p)
			}
		}
	}
	for _, c := range r.cites {
		switch c.kind {
		case citeAtom, citeAspect:
			use(atomItems(c.atom)...)
		case citeCombo:
			use(atomItems(c.atoms...)...)
		case citeEnd, citeText, citeAfterEnd:
			use(c.item)
		case citePrio:
			var items []int32
			if c.point >= 0 {
				for _, row := range rw.vl.points[c.point].rows {
					items = exprItems(row.expr, items)
				}
			}
			use(items...)
		}
		switch c.kind {
		case citeAtom:
			if c.atom.text != "" {
				add(c.atom.text)
				continue
			}
			add(rw.atomSentence(c.atom, c.atom.l.c-c.shift))
		case citeEnd:
			if c.end == "under" || c.end == "over" {
				add(rw.outsideSentence(r, c))
				continue
			}
			add(rw.atomSentence(c.atom, c.atom.l.c))
		case citeCombo:
			// 等号の点は等号の文、等号でない水準は不等式の文（どちらも、値の列を読めば確認できる）。
			// 定数との不等式は、等号の点で値が1つに決まる項目（「使った回数が0」）なら省き、同じ主語と向きでは、
			// いちばん強いものだけ残す（「0より大きい」と「1より大きい」なら、「1より大きい」の側）
			pinned := map[int32]bool{}
			for i, a := range c.atoms {
				if c.levels[i] && (a.l.x.item < 0) != (a.l.y.item < 0) {
					pinned[a.l.x.item] = true
					pinned[a.l.y.item] = true
				}
			}
			// 等号の点でない水準の式は、行の値の組で成り立つ向きに直してから文にする（計算のつながりの補助の項目は、
			// 値の組に無く、値の組からは向きを決められない）
			side := func(i int) vAtom {
				a := c.atoms[i]
				if i < len(c.holds) && !c.holds[i] {
					a.l.x, a.l.y, a.l.c = a.l.y, a.l.x, -a.l.c
				}
				return a
			}
			strongest := map[[2]string]int64{}
			for i := range c.atoms {
				if ic, ok := rw.innerConstOf(side(i), nil); ok && !c.levels[i] {
					k := [2]string{ic.subj, ic.op}
					if v, seen := strongest[k]; !seen || ic.op == ">" && ic.v > v || ic.op == "<" && ic.v < v {
						strongest[k] = ic.v
					}
				}
			}
			for i, a := range c.atoms {
				if c.levels[i] {
					add(rw.atomSentence(a, a.l.c))
					continue
				}
				if ic, ok := rw.innerConstOf(side(i), nil); ok {
					if pinned[ic.ref.item] || strongest[[2]string{ic.subj, ic.op}] != ic.v {
						continue
					}
					add(rw.innerConstText(ic))
					continue
				}
				add(rw.innerSentence(side(i), nil))
			}
		case citeAspect:
			add(rw.atomSentence(c.atom, c.atom.l.c))
			add(rw.aspectSentence(c))
		case citePrio:
			if c.own.point >= 0 {
				add(rw.hitSentence(c.own.point, firstBit(c.own.dests)))
			}
			add(rw.hitSentence(c.point, c.dest))
		case citeText:
			add(rw.textSentence(r, c))
		case citeAfterEnd:
			add(rw.afterEndSentence(c))
		}
	}
	for i, p := range r.premises {
		use(p.x.item, p.y.item)
		// 下の端と上の端が同じ値なら、1つの文にする（「割引の上限が59」）
		if i+1 < len(r.premises) {
			q := r.premises[i+1]
			if p.y.item >= 0 && p.x.item < 0 && q.x.item == p.y.item && q.y.item < 0 && q.c == -p.c {
				it := &rw.vl.items[q.x.item]
				add(it.name + "が" + formatValue(it, q.c))
				continue
			}
		}
		if i > 0 {
			o := r.premises[i-1]
			if o.y.item >= 0 && o.x.item < 0 && p.x.item == o.y.item && p.y.item < 0 && p.c == -o.c {
				continue
			}
		}
		add(rw.premiseSentence(p))
	}
	return strings.Join(parts, "。")
}

// 分岐点 pi の分岐先 d の、行の式の文（priority の否定は足さない）。分岐先の行が2つ以上なら「または」でつなぐ。
func (rw *rowWriter) hitSentence(pi, d int32) string {
	if pi < 0 || int(pi) >= len(rw.vl.points) || d < 0 {
		return ""
	}
	pt := rw.vl.points[pi]
	var alts []string
	for _, row := range pt.rows {
		if row.dest != d || row.expr == nil {
			continue
		}
		// and は sentence が「で」でつなぐ（同じ主語の名前を付けた条件は、主語を1つにする）
		alts = append(alts, rw.w.sentence(row.expr, false))
	}
	if len(alts) != 1 {
		// 分岐先に入る書き方が2つ以上あると、この行の値がどれを満たすかを、文だけで言えない
		return strings.Join(alts, condOr)
	}
	return alts[0]
}

// 比べる式 a の、x - y = c の点の文。
func (rw *rowWriter) atomSentence(a vAtom, c int64) string {
	vl := rw.vl
	// 同じ操作の中で after が変えた値の条件は、判断から見た値（代入の前の点）で書き、どの呼び出しのあとかを添える
	if o, oc, ar, ok := vl.origAtom(a, c); ok {
		if words := vl.origAtomBefore(a); words != "" {
			// 集合を変える前の件数。名前に付けた「追加後の」を、この葉の語に替える
			item := o.quant
			if item < 0 {
				for _, r := range []vref{o.l.x, o.l.y} {
					switch {
					case r.item < 0:
					case r.count:
						item = r.item
					case vl.countedColl(r) >= 0:
						item = vl.countedColl(r)
					default:
						// 要素の合計の項目は、その集合
						if aux := vl.items[r.item].aux; aux > 0 && vl.links[aux-1].kind == linkListSum {
							item = vl.links[aux-1].many
						}
					}
				}
			}
			old := rw.vl
			by, lead := vl.earlyLayer([]countShift{{item: item, words: words}}).writerFor([]int32{o.l.x.item, o.l.y.item})
			rw.vl, rw.w.vl = by, by
			defer func() { rw.vl, rw.w.vl = old, old }()
			return lead + rw.atomSentence(o, oc)
		}
		return afterPrefix(vl.blocks[ar.block].afters[ar.idx].label) + rw.atomSentence(o, oc)
	}
	x, y := a.l.x, a.l.y
	inList := a.quant >= 0
	// 定数で割った余り（x - k·floor(x / k)）は、余りの文にする
	if k, ok := vl.remainderOf(x, y); ok && !inList {
		return fmt.Sprintf("%sを%dで割った余りが%d", vl.refName(x), k, c)
	}
	if k, ok := vl.remainderOf(y, x); ok && !inList {
		return fmt.Sprintf("%sを%dで割った余りが%d", vl.refName(y), k, -c)
	}
	if x.item < 0 || y.item < 0 {
		// 定数との比較。項目の値は v
		ref, v := x, c
		if x.item < 0 {
			ref, v = y, -c
		}
		if ref.item < 0 {
			return ""
		}
		it := &vl.items[ref.item]
		if ref.count {
			return rw.quantify(a, vl.items[ref.item].name+"が"+fmt.Sprintf("%d件", v), true)
		}
		subj := rw.w.name(vOperand{item: ref.item}, inList)
		for _, s := range rw.srcs[itemPair(ref.item, -1)] {
			side := s.l
			if side.item < 0 {
				side = s.r
			}
			if side.item == ref.item && len(side.terms) > 0 {
				add, ok := termsValue(side.terms, it)
				if ok {
					subj = rw.w.operand(side, it, inList)
					v += add
				}
				break
			}
		}
		return rw.quantify(a, subj+"が"+formatValue(it, v), true)
	}
	// 項目どうし。書いた式の左右で書く
	l, r := vOperand{item: x.item, count: x.count}, vOperand{item: y.item, count: y.count}
	delta := c
	for _, s := range rw.srcs[itemPair(x.item, y.item)] {
		if s.l.item < 0 || s.r.item < 0 {
			continue
		}
		la, ok1 := termsValue(s.l.terms, rw.w.item(s.l))
		rb, ok2 := termsValue(s.r.terms, rw.w.item(s.r))
		if !ok1 || !ok2 {
			continue
		}
		l, r = s.l, s.r
		if s.l.item == x.item {
			delta = c + la - rb
		} else {
			delta = -c + la - rb
		}
		break
	}
	// 計算の式（補助の項目）は、書いた式の左右が引けない。計算の側を主語にする
	if l.item == x.item && vl.items[y.item].aux > 0 && vl.items[x.item].aux == 0 {
		l, r, delta = r, l, -c
	}
	of := rw.w.item(l)
	if l.item >= 0 && rw.vl.items[l.item].parent >= 0 {
		// 一覧の中の項目は、その項目の型で書く（日付なら「今日の1日前」）
		of = &rw.vl.items[l.item]
	}
	timeKind := of != nil && (of.kind == vMonth || of.kind == vDate || of.kind == vTime || of.kind == vDatetime)
	if timeKind {
		// 月、日、時刻は、足し引きをまとめて、2つの項目の差で書く（「入庫した時刻の31分後」）
		if l.item == x.item {
			delta = c
		} else {
			delta = -c
		}
		l.terms, r.terms = nil, nil
	}
	ls := rw.w.operand(l, of, inList)
	rs := rw.w.operand(r, of, inList)
	var pred string
	// 名詞で終わる述語か（「…の1日後」）。「と同じ」と「より…大きい」は、名詞で終わらない
	noun := false
	mag := func(n int64) string {
		if of == nil {
			return fmt.Sprint(n)
		}
		switch of.kind {
		case vMonth:
			return fmt.Sprintf("%dか月", n)
		case vDate:
			return fmt.Sprintf("%d日", n)
		case vTime, vDatetime:
			if of.unit == "second" {
				return fmt.Sprintf("%d秒", n)
			}
			return fmt.Sprintf("%d分", n)
		}
		return fmt.Sprint(n)
	}
	switch {
	case delta == 0:
		pred = rs + "と同じ"
	case timeKind && delta > 0:
		pred, noun = rs+"の"+mag(delta)+"後", true
	case timeKind:
		pred, noun = rs+"の"+mag(-delta)+"前", true
	case delta > 0:
		pred = rs + "より" + mag(delta) + "大きい"
	default:
		pred = rs + "より" + mag(-delta) + "小さい"
	}
	sep := "が"
	if inList {
		sep = "が"
	}
	return rw.quantify(a, ls+sep+pred, noun)
}

// 定数との比較の、等号の点でない水準。項目 ref（書いた式の足し引きを含む主語 subj）が、v より小さい（op が "<"）か大きい（">"）。
type innerConst struct {
	ref  vref
	subj string
	op   string
	v    int64
}

// 比べる式 a（x - y <= c）の、等号の点でない側を、行の値の組 m で決める。x - y > c は y - x < -c にする。
func innerSide(a vAtom, m *vModel) (x, y vref, c int64) {
	x, y, c = a.l.x, a.l.y, a.l.c
	if m != nil && !atomHolds(m, a.l) {
		x, y, c = y, x, -c
	}
	return x, y, c
}

// 定数との比較なら、その中身。
func (rw *rowWriter) innerConstOf(a vAtom, m *vModel) (innerConst, bool) {
	x, y, c := innerSide(a, m)
	if (x.item < 0) == (y.item < 0) {
		return innerConst{}, false
	}
	ref, v, op := x, c, "<"
	if x.item < 0 {
		ref, v, op = y, -c, ">"
	}
	it := &rw.vl.items[ref.item]
	subj := rw.w.name(vOperand{item: ref.item}, false)
	if ref.count {
		subj = it.name
	} else {
		for _, s := range rw.srcs[itemPair(ref.item, -1)] {
			side := s.l
			if side.item < 0 {
				side = s.r
			}
			if side.item == ref.item && len(side.terms) > 0 {
				if add, ok := termsValue(side.terms, it); ok {
					subj = rw.w.operand(side, it, false)
					v += add
				}
				break
			}
		}
	}
	return innerConst{ref: ref, subj: subj, op: op, v: v}, true
}

// 定数との比較の文。整数は、値をそのまま言う（「在庫数が2以上」。範囲の端と同じなら「在庫数が0」）。
func (rw *rowWriter) innerConstText(ic innerConst) string {
	it := &rw.vl.items[ic.ref.item]
	if ic.ref.count {
		// x < v か x > v の形
		if e, ok := rw.vl.countAtEnd(ic.ref.item, ic.op, ic.v); ok {
			return fmt.Sprintf("%sが%d件", ic.subj, e)
		}
		if ic.op == "<" {
			return fmt.Sprintf("%sが%d件以下", ic.subj, ic.v-1)
		}
		return fmt.Sprintf("%sが%d件以上", ic.subj, ic.v+1)
	}
	if it.kind == vInt || it.kind == vEnum && it.ordered {
		n, pred := ic.v+1, "以上"
		if ic.op == "<" {
			n, pred = ic.v-1, "以下"
		}
		// 主語が項目そのもので、範囲の端と同じ値なら、その値だけで言う
		if ic.subj == it.name {
			end := it.high
			if ic.op == "<" {
				end = it.low
			}
			if end != nil && end.item < 0 && len(end.terms) == 0 {
				if e, msg := parseConst(end.lit, vInt, ""); msg == "" && e == n {
					return ic.subj + "が" + formatValue(it, n)
				}
			}
		}
		return ic.subj + "が" + formatValue(it, n) + pred
	}
	timeKind := it.kind == vMonth || it.kind == vDate || it.kind == vTime || it.kind == vDatetime
	return join(ic.subj, comparePred(ic.op, formatValue(it, ic.v), timeKind, false), false, false)
}

// 比べる式 a（x - y <= c）の、等号の点でない水準の文。等号の点の文（atomSentence）と同じ式の形と言い方で、
// 「より1小さい」の先を「より2以上小さい」と書く。差の無い式は、書いた式の形のまま（「カートの数に1を足した数が、在庫数より小さい」）。
// 組み合わせの水準は、等号の点か、そうでないかの2つなので、どちらの側（x - y < c か、x - y > c か）かは、行の値の組 m で決める。
func (rw *rowWriter) innerSentence(a vAtom, m *vModel) string {
	if ic, ok := rw.innerConstOf(a, m); ok {
		return rw.innerConstText(ic)
	}
	x, y, c := innerSide(a, m)
	if x.item < 0 && y.item < 0 {
		return ""
	}
	// 項目どうし。D = 左辺 - 右辺。等号の点は D = delta。この側は、左辺が x なら D < delta、y なら D > delta
	l, r := vOperand{item: x.item, count: x.count}, vOperand{item: y.item, count: y.count}
	delta, less := c, true
	for _, s := range rw.srcs[itemPair(x.item, y.item)] {
		if s.l.item < 0 || s.r.item < 0 {
			continue
		}
		la, ok1 := termsValue(s.l.terms, rw.w.item(s.l))
		rb, ok2 := termsValue(s.r.terms, rw.w.item(s.r))
		if !ok1 || !ok2 {
			continue
		}
		l, r = s.l, s.r
		if s.l.item == x.item {
			delta = c + la - rb
		} else {
			delta, less = -c+la-rb, false
		}
		break
	}
	if l.item == x.item && rw.vl.items[y.item].aux > 0 && rw.vl.items[x.item].aux == 0 {
		l, r, delta, less = r, l, -c, false
	}
	of := rw.w.item(l)
	if l.item >= 0 && rw.vl.items[l.item].parent >= 0 {
		// 一覧の中の項目は、その項目の型で書く（日付なら「今日の1日前」）
		of = &rw.vl.items[l.item]
	}
	timeKind := of != nil && (of.kind == vMonth || of.kind == vDate || of.kind == vTime || of.kind == vDatetime)
	if timeKind {
		// 月、日、時刻は、足し引きをまとめて、2つの項目の差で書く
		if l.item == x.item {
			delta = c
		} else {
			delta = -c
		}
		l.terms, r.terms = nil, nil
	}
	ls := rw.w.operand(l, of, false)
	rs := rw.w.operand(r, of, false)
	mag := func(n int64) string {
		if of != nil {
			switch of.kind {
			case vMonth:
				return fmt.Sprintf("%dか月", n)
			case vDate:
				return fmt.Sprintf("%d日", n)
			case vTime, vDatetime:
				if of.unit == "second" {
					return fmt.Sprintf("%d秒", n)
				}
				return fmt.Sprintf("%d分", n)
			}
		}
		return fmt.Sprint(n)
	}
	small, big := "小さい", "大きい"
	if timeKind {
		small, big = "前", "後"
	}
	var pred string
	switch {
	case delta == 0 && less:
		pred = comparePred("<", rs, timeKind, true)
	case delta == 0:
		pred = comparePred(">", rs, timeKind, true)
	case less && delta < 0:
		// D <= delta - 1: 点の「より k 小さい」の先
		pred = rs + "より" + mag(-delta+1) + "以上" + small
	case !less && delta > 0:
		pred = rs + "より" + mag(delta+1) + "以上" + big
	case less && delta == 1:
		pred = comparePred("<=", rs, timeKind, true)
	case !less && delta == -1:
		pred = comparePred(">=", rs, timeKind, true)
	case less:
		// D <= delta - 1（delta が2以上）: 左辺は、右辺より delta - 1 大きい数まで
		pred = rs + "より" + mag(delta-1) + big + "数以下"
	default:
		pred = rs + "より" + mag(-delta-1) + small + "数以上"
	}
	if timeKind {
		pred = strings.Replace(strings.Replace(pred, "数以下", "と同じか前", 1), "数以上", "と同じか後", 1)
		if strings.HasPrefix(pred, rs+"より") {
			pred = rs + "の" + strings.TrimPrefix(pred, rs+"より")
		}
	}
	return ls + "が" + pred
}

// 事後条件の値が、範囲の端に着く文（「事後条件の使った回数が0」「事後条件の使った回数が、使える回数と同じ」）。
func (rw *rowWriter) afterEndSentence(c vCite) string {
	it := &rw.vl.items[c.item]
	end := it.low
	if c.end == "max" {
		end = it.high
	}
	if end == nil {
		return ""
	}
	subj := "期待値の" + it.name
	if end.item >= 0 {
		return subj + "が" + rw.w.operand(*end, it, false) + "と同じ"
	}
	return subj + "が" + rw.w.operand(*end, it, false)
}

// 単位の付いた項の和（項目の単位で）。
func termsValue(ts []syntaxTerm, it *vItem) (int64, bool) {
	var n int64
	for _, t := range ts {
		if it == nil {
			return 0, false
		}
		v, msg := termValue(t, it.kind, it.unit)
		if msg != "" {
			return 0, false
		}
		n += v
	}
	return n, true
}

// 一覧の中の式は「…の明細がある」にする。noun は、文が名詞で終わるか（「数が3」「期限の1日後」）。
// 形容詞（「より1大きい」）と「と同じ」で終わる文には「の」を付けない。
func (rw *rowWriter) quantify(a vAtom, s string, noun bool) string {
	if a.quant < 0 {
		return s
	}
	list := rw.vl.items[a.quant].name
	if rw.vl.items[a.quant].setGiven() {
		// 主語が条件の付いた名前なので、件を後ろに言う（「出荷が「未出荷」の注文に、合計が0のものがある」）
		if noun {
			s += "の"
		}
		return list + "に、" + s + "ものがある"
	}
	if !noun {
		return s + list + "がある"
	}
	return s + "の" + list + "がある"
}

// 日付の切り替わりの文。値の列で確認できる形にする。
func (rw *rowWriter) aspectSentence(c vCite) string {
	vl := rw.vl
	x, y := c.atom.l.x, c.atom.l.y
	if x.item < 0 || y.item < 0 {
		return ""
	}
	e := vl.items[c.item].name
	// 2つの項目は、宣言の順に並べる
	if y.item < x.item {
		x, y = y, x
	}
	switch c.end {
	case "newyear":
		return vl.items[x.item].name + "と" + vl.items[y.item].name + "の年が違う"
	case "monthend":
		return e + "が、月の最後の日"
	case "leapday":
		return e + "が、うるう年の2月28日"
	case "midnight":
		return vl.items[x.item].name + "と" + vl.items[y.item].name + "の日付が違う"
	}
	return ""
}

// 入れる整数の、範囲の1つ外の文。端が項目なら、その項目との差で書く。
func (rw *rowWriter) outsideSentence(r *vValRow, c vCite) string {
	vl := rw.vl
	it := &vl.items[c.item]
	end := it.low
	if c.end == "over" {
		end = it.high
	}
	if end != nil && end.item >= 0 && len(end.terms) == 0 {
		if c.end == "over" {
			return it.name + "が" + vl.items[end.item].name + "より1大きい"
		}
		return it.name + "が" + vl.items[end.item].name + "より1小さい"
	}
	if v, ok := modelInt(r.model, vref{item: c.item}); ok {
		return it.name + "が" + formatValue(it, v)
	}
	return ""
}

// 文字列の行の文。文字の数と、正規表現に当てはまるか。
func (rw *rowWriter) textSentence(r *vValRow, c vCite) string {
	vl := rw.vl
	it := &vl.items[c.item]
	s, ok := "", false
	if r.model != nil {
		for _, t := range r.model.texts {
			if t.item == c.item {
				s, ok = t.s, true
			}
		}
	}
	if !ok {
		return ""
	}
	n := utf8.RuneCountInString(s)
	re := ""
	if i := strings.Index(c.end, "/"); i >= 0 {
		re = strings.TrimSuffix(c.end[i+1:], "/")
	}
	switch {
	case c.end == "empty":
		return it.name + "が空の文字列"
	case strings.HasPrefix(c.end, "len "):
		return fmt.Sprintf("%sが%d文字で、正規表現 `%s` に当てはまる", it.name, n, re)
	case strings.HasPrefix(c.end, "one "):
		return fmt.Sprintf("%sが%d文字で、正規表現 `%s` に当てはまらない", it.name, n, re)
	case strings.HasPrefix(c.end, "other char"):
		return fmt.Sprintf("%sが正規表現 `%s` に当てはまらない", it.name, re)
	case strings.HasPrefix(c.end, "example "):
		name := strings.TrimPrefix(strings.TrimPrefix(c.end, "example "), "not ")
		not := strings.HasPrefix(c.end, "example not ")
		for _, rl := range vl.rules {
			if rl.decl.Name == name {
				e := &vExpr{kind: exRule, rule: ruleIndex(vl, rl), args: []vOperand{{item: c.item}}}
				if not {
					// 「ナンバーが「…」を満たさない」
					s, p, _ := rw.w.ruleParts(&vExpr{kind: exNot, a: e})
					return s + p
				}
				return rw.w.rule(e)
			}
		}
		// rule が見つからないことは無い（行は rule の名前から作る）
		if not {
			return "「" + name + "」を満たさない"
		}
		return name
	}
	return ""
}

func ruleIndex(vl *valueLayer, rl *vRule) int32 {
	for i, x := range vl.rules {
		if x == rl {
			return int32(i)
		}
	}
	return -1
}

// 例の無い境界の条件の文。
func (rw *rowWriter) premiseSentence(p vPremise) string {
	vl := rw.vl
	if p.x.item >= 0 && p.y.item < 0 {
		it := &vl.items[p.x.item]
		return it.name + "が" + formatValue(it, p.c) + "以下"
	}
	if p.y.item >= 0 && p.x.item < 0 {
		it := &vl.items[p.y.item]
		return it.name + "が" + formatValue(it, -p.c) + "以上"
	}
	return ""
}
