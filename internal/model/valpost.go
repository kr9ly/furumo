package model

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// テスト仕様書の事後条件に添える、事後条件の値の文。
//
// 経路が着いた after（呼び出しの結果ごとの「項目 to 式」「項目 is 定数 when 条件」）を、経路の順に文にする。
// 出すのは、テストデータの「期待値:」の列と同じ項目（afterShown）。
// 同じ項目を2回変えたときは、終わったときの文だけを書く。

// 経路 trace が着いた after の文。値の層が無ければ nil。読むだけ。並行に呼んでよい。
func (m *Model) afterTexts(sq *sequence, p keptPath) []string {
	var out []string
	for _, t := range m.afterTextsAt(sq, p) {
		if !t.result {
			out = append(out, t.text)
		}
	}
	return out
}

// 経路 trace の、結果に付く値の文（期待結果の列に書く）を、結果が返った記録の trace の添字ごとに返す。
// 結果に付く値は、after の項目のデータソースが呼び出しそのもの（of system.呼び出し）のもの。読むだけ。並行に呼んでよい。
func (m *Model) resultValueTexts(sq *sequence, p keptPath) map[int][]string {
	var out map[int][]string
	for _, t := range m.afterTextsAt(sq, p) {
		if t.result {
			if out == nil {
				out = map[int][]string{}
			}
			out[t.at] = append(out[t.at], t.text)
		}
	}
	return out
}

// 値の層の事後条件の文1つと、その文の after を通った経路の記録の位置。
type afterText struct {
	text string
	at   int // after を通った、trace の添字（結果が返った記録）。同じ項目を2回変えたときは、終わったときの文と、その位置
	// 結果に付く値（項目のデータソースが呼び出しそのもの）か。期待結果の列に書く。偽なら、状態の変化で、事後条件に書く（2026-12-29）
	result bool
	// create の { } の値なら、作るレコードの名前と、作成の行の「:」のあとに書く形（数量は3）
	record, born string
}

// 経路 trace の値の層の事後条件の文を、文ごとに、その after を通った位置と一緒に返す。並びは afterTexts と同じ。
// サーバーの範囲のテスト仕様書で、外からの呼び出しごとに行を分けたテストケースは、この位置で、文を置く行を決める。
func (m *Model) afterTextsAt(sq *sequence, p keptPath) []afterText {
	trace := p.trace
	vl := m.vals
	if vl == nil || vl.all == nil {
		return nil
	}
	has := false
	for _, b := range vl.blocks {
		has = has || len(b.afters) > 0
	}
	if !has {
		return nil
	}
	var calls map[[2]string]bool
	var near map[int32]bool
	var items []int32
	var texts []afterText
	at := 0
	put := func(item int32, s string) {
		// 後で消すレコードの値は、事後条件に書かない
		if s == "" || m.itemAbsent(sq, &keptPath{trace: trace, origin: p.origin, vars: p.vars}, item, len(trace)) {
			return
		}
		for i, x := range items {
			if x == item {
				items = append(items[:i], items[i+1:]...)
				texts = append(texts[:i], texts[i+1:]...)
				break
			}
		}
		items = append(items, item)
		texts = append(texts, afterText{text: s, at: at, result: vl.items[item].src == srcCall})
	}
	w := &condWriter{vl: vl}
	// 「項目 is 値 when 条件」の行は、経路の分岐のテスト条件と両立する行だけにする（2026-12-29）。1つに決まれば値だけを書き、
	// 決まらなければ残った行で「AならX、BならY」と書く。どの行とも両立しなければ（起きない組）、全部の行で書く
	var pathF *fNode
	pathDone := false
	start := 0 // いま読んでいる after の呼び出しが始まった、trace の添字
	pinAt := map[int]*fNode{}
	k := &vChecker{vl: vl, b: vl.all}
	fits := func(f *fNode) bool {
		if !pathDone {
			pathDone = true
			// 経路が読んだ state の値も、条件に入れる（2026-12-30。前は記録だけを渡し、state の分岐が絞る条件に入らなかった）
			hits, _, _ := m.pathHitsOf(m.newPathMaps(), sq, &keptPath{trace: trace, origin: p.origin, vars: p.vars})
			conds := make([][]vDestCond, len(vl.points))
			for _, h := range hits {
				if conds[h.point] == nil {
					conds[h.point] = k.conds(vl.points[h.point])
				}
			}
			pathF = k.pathFormula(hits, conds)
		}
		// after の条件に書いた state は、呼び出しの前の値で決める。経路の始まりの値に、呼び出しより前の move を当てる（2026-12-30）
		pn, ok := pinAt[start]
		if !ok {
			pn = vl.allPins(m.statePins(sq, &keptPath{trace: trace, origin: movedOrigin(p, start), vars: p.vars}))
			pinAt[start] = pn
		}
		g := pathF
		if pn != nil {
			g = fAndOf(nonNil(g), pn)
		}
		if g == nil || f == nil {
			return true
		}
		return k.solve(k.withAssumes(fAndOf(g, f))).status != solveUnsat
	}
	// create の { } で決めた値。作ったレコードには作る前の値が無いので、足し引きする after は、決めた値に足し引きした値で書く
	born, bornNow := map[int32]vOperand{}, map[int32]bool{} // bornNow は、この経路で作ったレコードの項目
	fold := func(item int32, v vOperand) (vOperand, bool) {
		c, ok := born[item]
		if !ok {
			return v, false
		}
		self := func(o vOperand) bool { return o.item == item && o.arith == nil && len(o.terms) == 0 && !o.count }
		if a := v.arith; a != nil {
			switch {
			case len(v.terms) > 0 || !self(a.l) || a.op != '+' && a.op != '-':
				return v, false
			case a.op == '+' && c.item < 0 && c.lit == "0": // 0に項目を足した値は、その項目
				return a.r, true
			}
			return vOperand{item: -1, arith: &vArith{op: a.op, l: c, r: a.r}}, true
		}
		if v.item != item || v.count || len(v.terms) == 0 {
			return v, false
		}
		if c.item >= 0 || c.arith != nil {
			c.terms = append(slices.Clone(c.terms), v.terms...)
			return c, true
		}
		it := &vl.items[item]
		n, msg := parseConst(c.lit, it.kind, it.unit)
		if msg != "" {
			return v, false
		}
		for _, tm := range v.terms {
			if tm.Unit != "" {
				return v, false
			}
			n += int64(tm.Sign) * int64(tm.N)
		}
		return vOperand{item: -1, lit: formatValue(it, n)}, true
	}
	m.walkAftersSpan(sq, trace, func(a *vAfter, from, ei int) {
		at, start = ei, from
		if near == nil {
			calls = m.outgoingCalls()
			near = m.nearItems(calls)
		}
		shown := func(item int32) bool {
			// 結果に付く値は、テスト対象から外へ呼ぶ呼び出しのものも出す（アプリの範囲で、準備する応答の中身）
			if it := &vl.items[item]; it.src == srcCall && len(it.srcRefs) > 0 && calls[it.srcRefs[0]] {
				return true
			}
			return m.afterShown(item, calls, near)
		}
		for _, t := range a.tos {
			if !shown(t.item) {
				continue
			}
			if vl.items[t.item].src == srcCall {
				put(t.item, w.resultValue([]vAfterIs{{item: t.item, val: t.val}}))
				continue
			}
			if v, ok := fold(t.item, t.val); ok {
				t.val = v
			}
			// 作ったレコードの値は、定数か、ほかの項目で言えるあいだ、覚えておく
			delete(born, t.item)
			bornNow[t.item] = bornNow[t.item] || a.born != nil
			if bornNow[t.item] && !t.val.count && t.val.str == nil && !slices.Contains(operandItems(t.val, nil), t.item) && (t.val.item >= 0 || t.val.arith != nil || t.val.lit != "" && len(t.val.terms) == 0) {
				born[t.item] = t.val
			}
			put(t.item, w.afterTo(t, a))
			if a.born != nil && len(texts) > 0 && items[len(items)-1] == t.item {
				it := &vl.items[t.item]
				last := &texts[len(texts)-1]
				last.record = strings.TrimPrefix(a.decl.Call[1], "create ")
				name := it.name
				// 作成の行の中なので、レコードの名前は付けない
				if it.qual != "" {
					name = vl.items[it.base].name
				}
				last.born = name + "は" + w.operand(t.val, it, false)
			}
		}
		for i := 0; i < len(a.iss); i++ {
			item := a.iss[i].item
			if !shown(item) {
				continue
			}
			// 同じ項目の is の行は、続けて書いてある分を1つの文にする
			k := i
			for k+1 < len(a.iss) && a.iss[k+1].item == item {
				k++
			}
			var rows []vAfterIs
			for _, r := range a.iss[i : k+1] {
				if fits(r.f) {
					if v, ok := fold(item, r.val); ok {
						r.val = v
					}
					rows = append(rows, r)
				}
			}
			// 残った行の値が全部同じなら、値は1つに決まる（2026-12-30。休館中なら、本の条件によらず「載っていない」）
			same := len(rows) > 1
			for k := 1; same && k < len(rows); k++ {
				// 足す数（terms）まで比べる（「今日 + 7 day」と「今日 + 14 day」は違う値）
				same = reflect.DeepEqual(rows[k].val, rows[0].val)
			}
			switch {
			case len(rows) == 1 || same:
				one := rows[0]
				one.expr = nil
				rows = []vAfterIs{one}
			case len(rows) == 0:
				rows = a.iss[i : k+1]
			}
			delete(born, item)
			if vl.items[item].src == srcCall {
				put(item, w.resultValue(rows))
			} else {
				put(item, w.afterIs(rows))
			}
			i = k
		}
	})
	return texts
}

// 経路 trace が着いた after を、経路の順に渡す。読むだけ。並行に呼んでよい。
func (m *Model) walkAfters(sq *sequence, trace []traceEvent, f func(a *vAfter)) {
	m.walkAftersAt(sq, trace, func(a *vAfter, _ int) { f(a) })
}

// walkAfters と同じ。after と一緒に、その結果が返った記録の、trace の添字を渡す。
func (m *Model) walkAftersAt(sq *sequence, trace []traceEvent, f func(a *vAfter, ei int)) {
	m.walkAftersSpan(sq, trace, func(a *vAfter, _, ei int) { f(a, ei) })
}

// walkAftersAt と同じ。呼び出しが始まった記録の添字（from）も渡す。
func (m *Model) walkAftersSpan(sq *sequence, trace []traceEvent, f func(a *vAfter, from, ei int)) {
	vl := m.vals
	type open struct {
		sys, callee string
		at          int
	}
	var stack []open
	fromEntry := sq != nil && sq.from != nil && len(sq.from.Path) == 2 && m.Systems[sq.from.Path[0]] != nil && m.Systems[sq.from.Path[0]].Entries[sq.from.Path[1]] != nil
	for ei := range trace {
		e := &trace[ei] // 記録は大きいので、写さない
		switch e.kind {
		case "move":
			if len(e.rel().fields) == 0 {
				continue
			}
			for bi, b := range vl.blocks {
				for ai, a := range b.afters {
					if !a.variant && a.born == &e.rel().fields[0] {
						ar := m.afterVariantAt(sq, &keptPath{trace: trace}, afterRef{int32(bi), int32(ai)}, ei)
						f(b.afters[ar.idx], ei, ei)
					}
				}
			}
		case "call":
			callee := e.callee
			if callee == "" && fromEntry && ei == 0 && e.to == sq.from.Path[0] {
				callee = sq.from.Path[1]
			}
			if callee != "" {
				stack = append(stack, open{e.to, callee, ei})
			}
		case "decision":
			// 自分の system の中の判断は、呼び出しと結果が1つの記録にある。積んで、すぐ結果として読む
			stack = append(stack, open{e.from, e.callee, ei})
			fallthrough
		case "return":
			for j := len(stack) - 1; j >= 0; j-- {
				if stack[j].sys != e.from {
					continue
				}
				top := stack[j]
				stack = stack[:j]
				key := [3]string{top.sys, top.callee, e.label}
				hit := func(bi, ai int) {
					ar := m.afterVariantAt(sq, &keptPath{trace: trace}, afterRef{int32(bi), int32(ai)}, ei)
					f(vl.blocks[bi].afters[ar.idx], top.at, ei)
				}
				for bi, b := range vl.blocks {
					if b.byCall != nil {
						for _, ai := range b.byCall[key] {
							hit(bi, int(ai))
						}
						continue
					}
					for ai, a := range b.afters {
						if !a.variant && a.call[0] == key[0] && a.call[1] == key[1] && a.result == key[2] {
							hit(bi, ai)
						}
					}
				}
				break
			}
		}
	}
}

// 経路の始まりの state の値に、trace の添字 end より前の move を当てたもの。move が無ければ p.origin をそのまま返す。
func movedOrigin(p keptPath, end int) map[string]map[int]bool {
	out := p.origin
	copied := false
	for _, ev := range p.trace[:min(end, len(p.trace))] {
		if ev.kind != "move" || ev.key == "" || ev.moved == "" || ev.many {
			continue
		}
		fv := p.vars[ev.key]
		if fv == nil {
			continue
		}
		idx := -1
		for i, v := range fv.st.Values {
			if v.Name == ev.moved {
				idx = i
			}
		}
		if idx < 0 {
			continue
		}
		if !copied {
			out = make(map[string]map[int]bool, len(p.origin))
			for k, v := range p.origin {
				out[k] = v
			}
			copied = true
		}
		out[ev.key] = map[int]bool{idx: true}
	}
	return out
}

// 経路 trace が着いた after が書く項目（一覧の中の項目は、一覧の番号）。値の層が無ければ nil。
func (m *Model) afterItems(sq *sequence, trace []traceEvent) []int32 {
	vl := m.vals
	if vl == nil || vl.all == nil {
		return nil
	}
	var out []int32
	add := func(id int32) {
		if p := vl.items[id].parent; p >= 0 {
			id = p
		}
		out = appendUnique(out, id)
	}
	m.walkAfters(sq, trace, func(a *vAfter) {
		for _, t := range a.tos {
			add(t.item)
		}
		for _, t := range a.iss {
			add(t.item)
		}
	})
	return out
}

// 「項目 to 式」の文。「使った回数が1増える」「カートの数が0になる」。右側が呼び出しの前の値で、読み手が変えたあとの値と
// 取り違える場合は、「前の」を付けて、主語のあとに読点を打つ（「「統合先の会員」の会員番号が、「統合元の会員」の前の会員番号になる」）。
func (w *condWriter) afterTo(t vAfterTo, a *vAfter) string {
	it := &w.vl.items[t.item]
	v := t.val
	w.prior = w.priorItems(t, a)
	defer func() { w.prior = nil }()
	ga := "が"
	if w.prior != nil {
		ga = "が、"
	}
	// 自分に定数を足し引きする式は、増える、減る
	if v.item == t.item && len(v.terms) == 1 && v.terms[0].Unit == "" {
		n := v.terms[0].N
		if v.terms[0].Sign < 0 {
			return it.name + "が" + fmt.Sprint(n) + "減る"
		}
		return it.name + "が" + fmt.Sprint(n) + "増える"
	}
	// 自分に項目を足し引きする式は、「借りている冊数が借りる冊数だけ増える」
	if a := v.arith; a != nil && len(v.terms) == 0 && (a.op == '+' || a.op == '-') && a.l.item == t.item && a.l.arith == nil && len(a.l.terms) == 0 && !a.l.count {
		dir := "増える"
		if a.op == '-' {
			dir = "減る"
		}
		return it.name + ga + w.operand(a.r, it, false) + "だけ" + dir
	}
	return it.name + ga + w.operand(v, it, false) + "になる"
}

// t の右側の項目のうち、「前の」を付けるもの。別のレコードの値（given の名前が違う）と、同じ after が、左側の値を使って
// 書きかえる項目（2つの項目の入れ替え）。無ければ nil。
func (w *condWriter) priorItems(t vAfterTo, a *vAfter) map[int32]bool {
	var out map[int32]bool
	qual := w.vl.items[t.item].qual
	for _, x := range operandItems(t.val, nil) {
		if x == t.item {
			continue
		}
		q := w.vl.items[x].qual
		swapped := false
		for _, u := range a.tos {
			swapped = swapped || u.item == x && containsInt32(operandItems(u.val, nil), t.item)
		}
		if swapped || q != "" && qual != "" && q != qual {
			if out == nil {
				out = map[int32]bool{}
			}
			out[x] = true
		}
	}
	return out
}

// 同じ項目の「項目 is 定数 when 条件」の行を1つにした文。「返却までの日数が、会員の種類が学生なら21、一般なら14」。
func (w *condWriter) afterIs(rows []vAfterIs) string {
	it := &w.vl.items[rows[0].item]
	val := func(r vAfterIs) string { return w.operand(r.val, it, false) }
	if len(rows) == 1 && rows[0].expr == nil {
		return it.name + "が" + val(rows[0]) + "になる"
	}
	// 主語のあとの読点は残す。主語と述語の組が2つある文（「返却までの日数が、会員の種類が学生なら21、一般なら14」）
	return it.name + "が、" + w.afterIsParts(rows, val)
}

// 結果に付く値の文（期待結果の列に書く。2026-12-29）。状態の変化ではないので「になる」を付けない。列挙の値は「」で囲む。
// 「載った冊数は1」「一覧の本は「載っている」」。条件で決まらなければ「貸出期間は、会員の種類が学生なら21、一般なら14」。
func (w *condWriter) resultValue(rows []vAfterIs) string {
	it := &w.vl.items[rows[0].item]
	val := func(r vAfterIs) string {
		v := w.operand(r.val, it, false)
		if it.kind == vEnum {
			v = "「" + v + "」"
		}
		return v
	}
	if len(rows) == 1 && rows[0].expr == nil {
		return it.name + "は" + val(rows[0])
	}
	return it.name + "は、" + w.afterIsParts(rows, val)
}

// 「AならX、BならY」の部分。同じ項目の列挙で分ける行は、2つ目から主語を省く（「会員の種類が学生なら21、一般なら14」）。
func (w *condWriter) afterIsParts(rows []vAfterIs, val func(vAfterIs) string) string {
	var parts []string
	subj := ""
	for _, r := range rows {
		if r.expr == nil {
			parts = append(parts, "ほかは"+val(r))
			continue
		}
		cond := w.sentence(r.expr, false)
		s := ""
		if r.expr.kind == exEnum && r.expr.l.item >= 0 {
			s = w.name(r.expr.l, false) + "が"
		}
		if s != "" && s == subj && strings.HasPrefix(cond, s) {
			cond = strings.TrimPrefix(cond, s)
		}
		subj = s
		parts = append(parts, cond+"なら"+val(r))
	}
	return strings.Join(parts, "、")
}

// 呼び出し先1つを呼ぶ system。
type vCallers struct {
	from  []string
	entry bool // 呼び出し先が entry
}

// 全部の経路の記録から、呼び出し先ごとの呼び出し元を集める。範囲によらないので、1回だけ作る。並行でない処理。
// テスト対象からテスト対象外へ呼ぶ呼び出し（outgoingCalls）を、テストケースごとに経路を読み直さずに求めるのに使う。
func (m *Model) collectCallers() {
	vl := m.vals
	if vl == nil {
		return
	}
	out := map[[2]string]*vCallers{}
	for _, sq := range m.seqs {
		for _, p := range sq.all {
			for _, ev := range p.trace {
				if ev.kind != "call" || ev.callee == "" || m.Systems[ev.from] == nil || m.Systems[ev.to] == nil {
					continue
				}
				key := [2]string{ev.to, ev.callee}
				c := out[key]
				if c == nil {
					c = &vCallers{}
					out[key] = c
				}
				c.entry = c.entry || ev.entry
				if !contains(c.from, ev.from) {
					c.from = append(c.from, ev.from)
				}
			}
		}
	}
	vl.callers = out
}

// 事後条件の値を、見ているテスト対象の文書（テスト仕様書の事後条件、テストデータの「期待値:」の列）に出す項目か。
// テスト対象で準備できる項目で、テスト対象のテストが値を決める分岐点の条件に出る項目（テストデータの列と同じ線引き）と、
// テスト対象のsystemが返す値（of system.呼び出し）。返す値は、準備するものではなく、テスト対象のテストが検証するもの。
func (m *Model) afterShown(item int32, calls map[[2]string]bool, near map[int32]bool) bool {
	vl := m.vals
	if item < 0 || int(item) >= len(vl.items) {
		return false
	}
	it := &vl.items[item]
	if it.parent >= 0 {
		it = &vl.items[it.parent]
	}
	if it.src == srcCall && len(it.srcRefs) > 0 && m.inScope(it.srcRefs[0][0]) {
		return true
	}
	return near[item] && m.providable(it, calls)
}

// after を、呼び出し先と結果で引く表にする。経路のたびに全部の after を読まないため。名前の解決が終わってから、
// 経路を読む前に呼ぶ。このあと足す after は、項目を読み替えた複製（variant）だけで、表に入れない。
func (m *Model) indexAfters() {
	if m.vals == nil {
		return
	}
	// 経路のたびに集め直さないように、トリガーの given も先に集める
	m.givensOf = map[[3]string]triggerGivens{}
	for _, tr := range m.allTriggers() {
		m.givensOf[givensKey(tr)] = m.triggerGivens(tr)
	}
	for _, b := range m.vals.blocks {
		b.byCall = map[[3]string][]int32{}
		for ai, a := range b.afters {
			if !a.variant {
				key := [3]string{a.call[0], a.call[1], a.result}
				b.byCall[key] = append(b.byCall[key], int32(ai))
			}
		}
	}
}
