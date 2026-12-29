package model

import (
	"fmt"
	"strings"
)

// テスト仕様書の事後条件に添える、事後条件の値の文。
//
// 経路が着いた after（呼び出しの結果ごとの「項目 to 式」「項目 is 定数 when 条件」）を、経路の順に文にする。
// 出すのは、テストデータの「期待値:」の列と同じ項目（afterShown）。
// 同じ項目を2回変えたときは、終わったときの文だけを書く。

// 経路 trace が着いた after の文。値の層が無ければ nil。読むだけ。並行に呼んでよい。
func (m *Model) afterTexts(sq *sequence, trace []traceEvent) []string {
	var out []string
	for _, t := range m.afterTextsAt(sq, trace) {
		out = append(out, t.text)
	}
	return out
}

// 値の層の事後条件の文1つと、その文の after を通った経路の記録の位置。
type afterText struct {
	text string
	at   int // after を通った、trace の添字（結果が返った記録）。同じ項目を2回変えたときは、終わったときの文と、その位置
}

// 経路 trace の値の層の事後条件の文を、文ごとに、その after を通った位置と一緒に返す。並びは afterTexts と同じ。
// サーバーの範囲のテスト仕様書で、外からの呼び出しごとに行を分けたテストケースは、この位置で、文を置く行を決める。
func (m *Model) afterTextsAt(sq *sequence, trace []traceEvent) []afterText {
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
		if s == "" {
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
		texts = append(texts, afterText{s, at})
	}
	w := &condWriter{vl: vl}
	m.walkAftersAt(sq, trace, func(a *vAfter, ei int) {
		at = ei
		if near == nil {
			calls = m.outgoingCalls()
			near = m.nearItems(calls)
		}
		shown := func(item int32) bool { return m.afterShown(item, calls, near) }
		for _, t := range a.tos {
			if shown(t.item) {
				put(t.item, w.afterTo(t))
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
			put(item, w.afterIs(a.iss[i:k+1]))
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
	vl := m.vals
	type open struct{ sys, callee string }
	var stack []open
	fromEntry := sq != nil && sq.from != nil && len(sq.from.Path) == 2 && m.Systems[sq.from.Path[0]] != nil && m.Systems[sq.from.Path[0]].Entries[sq.from.Path[1]] != nil
	for ei, e := range trace {
		switch e.kind {
		case "call":
			callee := e.callee
			if callee == "" && fromEntry && ei == 0 && e.to == sq.from.Path[0] {
				callee = sq.from.Path[1]
			}
			if callee != "" {
				stack = append(stack, open{e.to, callee})
			}
		case "decision":
			// 自分の system の中の判断は、呼び出しと結果が1つの記録にある。積んで、すぐ結果として読む
			stack = append(stack, open{e.from, e.callee})
			fallthrough
		case "return":
			for j := len(stack) - 1; j >= 0; j-- {
				if stack[j].sys != e.from {
					continue
				}
				top := stack[j]
				stack = stack[:j]
				for _, b := range vl.blocks {
					for _, a := range b.afters {
						if a.call[0] == top.sys && a.call[1] == top.callee && a.result == e.label {
							f(a, ei)
						}
					}
				}
				break
			}
		}
	}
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

// 「項目 to 式」の文。「使った回数が1増える」「カートの数が0になる」「カートの数が、新しい数になる」。
func (w *condWriter) afterTo(t vAfterTo) string {
	it := &w.vl.items[t.item]
	v := t.val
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
		return it.name + "が" + w.operand(a.r, it, false) + "だけ" + dir
	}
	val := w.operand(v, it, false)
	if v.item >= 0 || len(v.terms) > 0 || v.arith != nil {
		return it.name + "が" + val + "になる"
	}
	return it.name + "が" + val + "になる"
}

// 同じ項目の「項目 is 定数 when 条件」の行を1つにした文。「返却までの日数が、会員の種類が学生なら21、一般なら14」。
func (w *condWriter) afterIs(rows []vAfterIs) string {
	it := &w.vl.items[rows[0].item]
	if len(rows) == 1 && rows[0].expr == nil {
		return it.name + "が" + w.operand(rows[0].val, it, false) + "になる"
	}
	var parts []string
	subj := ""
	for _, r := range rows {
		val := w.operand(r.val, it, false)
		if r.expr == nil {
			parts = append(parts, "ほかは"+val)
			continue
		}
		cond := w.sentence(r.expr, false)
		// 同じ項目の列挙で分ける行は、2つ目から主語を省く（「会員の種類が学生なら21、一般なら14」）
		s := ""
		if r.expr.kind == exEnum && r.expr.l.item >= 0 {
			s = w.name(r.expr.l, false) + "が"
		}
		if s != "" && s == subj && strings.HasPrefix(cond, s) {
			cond = strings.TrimPrefix(cond, s)
		}
		subj = s
		parts = append(parts, cond+"なら"+val)
	}
	// 主語のあとの読点は残す。主語と述語の組が2つある文（「返却までの日数が、会員の種類が学生なら21、一般なら14」）
	return it.name + "が、" + strings.Join(parts, "、")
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
