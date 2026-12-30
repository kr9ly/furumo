package model

import (
	"slices"
)

// create の { } で値を決めた項目を読む条件は、作る前の事前条件では、その値を言う（作ったレコードは、まだ無い）。
// 「紹介した会員のポイントが、登録する会員のポイントより大きい」を、「紹介した会員のポイントが1以上」にする。
// 作ったあとの after も、式を順に代入する。条件で値が変わる after が、作ったレコードの項目を書いたときは、値が1つに
// 決まらないので、条件の文に「（作成のあと）」を添える。

// 条件の文 t を、作成の値で言い直す。afters は、条件を読む前に着いた after（着いた順）。言うことが無くなれば（両辺が同じ値）偽。
// 作ったレコードの項目を読まない文は、そのまま返す。
func (m *Model) bornText(afters []*vAfter, t condText) (condText, bool) {
	if t.expr == nil || len(t.reads) == 0 {
		return t, true
	}
	born := map[int32]bool{}
	for _, a := range afters {
		if a.born != nil {
			for _, to := range a.tos {
				born[to.item] = true
			}
		}
	}
	if len(born) == 0 {
		return t, true
	}
	vl := m.vals
	x, changed := t.expr, false
	for i := len(afters) - 1; i >= 0; i-- {
		a := afters[i]
		reads := vl.readsOf(x)
		for _, is := range a.iss {
			if born[is.item] && containsInt32(reads, is.item) {
				t.text = "（作成のあと）" + t.text
				return t, true
			}
		}
		x = mapExpr(x, func(o vOperand) vOperand {
			if o.arith != nil || o.count || o.item < 0 || !born[o.item] {
				return o
			}
			for _, to := range a.tos {
				if to.item == o.item {
					changed = true
					v := to.val
					v.terms = append(slices.Clone(v.terms), o.terms...)
					return v
				}
			}
			return o
		})
	}
	if !changed {
		return t, true
	}
	if x.kind == exCompare {
		x.l, x.r = vl.foldOperand(x.l, x.r), vl.foldOperand(x.r, x.l)
		// 両辺が同じものになった条件（「紹介者のポイントが、紹介者のポイント以下」）と、定数どうしの条件は、言うことが無い
		if x.l.arith == nil && x.r.arith == nil && x.l.item == x.r.item && x.l.lit == x.r.lit && slices.Equal(x.l.terms, x.r.terms) || x.l.item < 0 && x.r.item < 0 && x.l.arith == nil && x.r.arith == nil {
			return t, false
		}
		// 定数は右に書く
		if x.l.item < 0 && x.l.arith == nil {
			if op, ok := map[string]string{"<": ">", "<=": ">=", ">": "<", ">=": "<=", "is": "is", "is not": "is not"}[x.op]; ok {
				x.l, x.r, x.op = x.r, x.l, op
			}
		}
	}
	by, lead := vl.writerFor(exprItems(x, nil))
	w := &condWriter{vl: by}
	t.step = w.hasBy(x)
	t.text, t.expr, t.reads = lead+w.sentence(x, t.step), x, vl.readsOf(x)
	return t, true
}

// 定数どうしの足し引きと掛け算を計算する。項目の単位は、other の項目から取る。計算できなければ、そのまま返す。
func (vl *valueLayer) foldOperand(o, other vOperand) vOperand {
	var it *vItem
	walkArith(other, func(p vOperand) {
		if p.item >= 0 && it == nil {
			it = &vl.items[p.item]
		}
	})
	if it == nil || it.kind != vInt {
		return o
	}
	var eval func(p vOperand) (int64, bool)
	eval = func(p vOperand) (int64, bool) {
		var n int64
		switch {
		case p.arith != nil:
			l, lok := eval(p.arith.l)
			r, rok := eval(p.arith.r)
			if !lok || !rok {
				return 0, false
			}
			switch p.arith.op {
			case '+':
				n = l + r
			case '-':
				n = l - r
			case '*':
				n = l * r
			default:
				return 0, false
			}
		case p.item < 0 && p.lit != "" && p.str == nil:
			v, msg := parseConst(p.lit, it.kind, it.unit)
			if msg != "" {
				return 0, false
			}
			n = v
		default:
			return 0, false
		}
		for _, tm := range p.terms {
			if tm.Unit != "" {
				return 0, false
			}
			n += int64(tm.Sign) * int64(tm.N)
		}
		return n, true
	}
	if n, ok := eval(o); ok {
		return vOperand{item: -1, lit: formatValue(it, n)}
	}
	return o
}
