package model

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kr9ly/furumo/internal/syntax"
)

// after の検査。
//
// 「項目 to 式」は、その結果に到達する経路の条件の中で、式が項目の範囲を出る値の組があるかを調べる。
// 「項目 is 定数 when 条件」は、同じ項目の行どうしの条件の、重なりと漏れを調べる（分岐点と同じ）。

// after の式を葉の木に直す。並行でない処理（compileValues）から呼ぶ。
// flush は、after 1つごとに呼ぶ（式を直せなかった文を、その after の行に出す）。
func (c *compiler) compileAfters(flush func(at syntax.Item)) {
	b := c.b
	for _, a := range b.afters {
		c.at = a.decl
		for i := range a.tos {
			t := &a.tos[i]
			it := &b.items[t.item]
			if it.kind == vMany {
				c.errf("%q is a many. after cannot change a many or its count. keep the count in an int item, and change that item", it.name)
				continue
			}
			// 文字列の範囲は文字の数なので、数の範囲の式は作らず、ここで比べる
			if it.kind == vText && (it.low != nil || it.high != nil) {
				c.textWrite(it, t.val)
				continue
			}
			unit := ""
			switch it.kind {
			case vMonth:
				unit = "month"
			case vDate:
				unit = "day"
			case vTime, vDatetime:
				unit = it.unit
			}
			step := func(o vOperand, sign int) vOperand {
				o.terms = append(append([]syntax.Term(nil), o.terms...), syntax.Term{Sign: sign, N: 1, Unit: unit})
				return o
			}
			c.divisors = nil
			// 式も範囲の端も定数なら（「数 to 0」と、定数の範囲）、比べた結果も定数（compare は、両辺が定数の比較をエラーにする）
			cmp := func(op string, l, r vOperand) *fNode {
				if f, ok := c.constCompare(op, l, r, it.kind, it.unit); ok {
					return f
				}
				return c.compare(op, l, r, "")
			}
			if it.high != nil {
				t.atHi = cmp("is", t.val, *it.high)
				t.hiEq = cmp("is", t.val, step(*it.high, 1))
				t.hiGt = cmp(">", t.val, *it.high)
				t.hiText = endPlus(b, it, *it.high, 1)
			}
			if it.low != nil {
				t.atLo = cmp("is", t.val, *it.low)
				t.loEq = cmp("is", t.val, step(*it.low, -1))
				t.loLt = cmp("<", t.val, *it.low)
				t.loText = endPlus(b, it, *it.low, -1)
			}
			if it.high == nil && it.low == nil && t.val.arith != nil && it.kind == vInt {
				// 範囲の端が無ければ、比べる式を作らないので、割る項を集めるために式だけ読む
				c.lin(t.val)
			}
			// 項目で割る割り算の、割る項が0になる式（経路から見た検査で、到達する経路の条件のもとで解く）
			for _, d := range c.divisors {
				if z, _, ok := divZero(b, d); ok {
					t.divZero = append(t.divZero, z)
					t.divs = append(t.divs, d)
				}
			}
			c.divisors = nil
			c.afterEq(t, it, unit)
			if a.born != nil && it.kind != vText {
				if i := indexOf(it.enum, t.val.lit); it.kind == vEnum && t.val.item < 0 && i >= 0 {
					// 列挙の定数は、比べる式でなく、値の集合の式にする
					t.bornEq = c.node(&vExpr{kind: exEnum, l: vOperand{item: t.item}, set: 1 << i})
					// 値の番号の定数として、あとの分岐の式に代入できる（valsubst.go）
					t.eqRef, t.eqC, t.eqOK = zeroRef, int64(i), true
				} else {
					t.bornEq = c.compare("is", vOperand{item: t.item}, t.val, "")
				}
			}
		}
		for i := range a.iss {
			is := &a.iss[i]
			is.f = c.node(is.expr)
			it := &b.items[is.item]
			unit := ""
			switch it.kind {
			case vMonth:
				unit = "month"
			case vDate:
				unit = "day"
			case vTime, vDatetime:
				unit = it.unit
			}
			t := vAfterTo{val: is.val}
			c.afterEq(&t, it, unit)
			is.eqRef, is.eqC, is.eqOK = t.eqRef, t.eqC, t.eqOK
		}
		flush(a.decl)
	}
}

// 両辺が項目を含まない定数（計算でない）なら、比べた結果の葉（nTrue か nFalse）。ほかは ok が偽。
func (c *compiler) constCompare(op string, l, r vOperand, k vKind, u string) (*fNode, bool) {
	val := func(o vOperand) (int64, bool) {
		if o.item >= 0 || o.arith != nil || o.str != nil || o.count {
			return 0, false
		}
		v, ok := c.constValue(o, k, u)
		if !ok {
			return 0, false
		}
		t, ok := c.termsValue(o.terms, k, u, o.lit)
		return v + t, ok
	}
	a, ok1 := val(l)
	bv, ok2 := val(r)
	if !ok1 || !ok2 {
		return nil, false
	}
	var res bool
	switch op {
	case "is":
		res = a == bv
	case ">":
		res = a > bv
	case "<":
		res = a < bv
	default:
		return nil, false
	}
	if res {
		return nTrue, true
	}
	return nFalse, true
}

// 範囲の端の1つ外を、文に出す形にする。端が項目なら「"名前" + 1」。端の足し引きも含める（端が「名前 - 1」なら「"名前"」）。
func endPlus(b *vBlock, it *vItem, o vOperand, d int64) string {
	if o.item >= 0 {
		n := d
		for _, t := range o.terms {
			v, _ := termValue(t, it.kind, it.unit)
			n += v
		}
		unit := map[vKind]string{vMonth: " month", vDate: " day", vTime: " " + it.unit, vDatetime: " " + it.unit}[it.kind]
		switch {
		case n > 0:
			return fmt.Sprintf("%q + %d%s", b.items[o.item].name, n, unit)
		case n < 0:
			return fmt.Sprintf("%q - %d%s", b.items[o.item].name, -n, unit)
		}
		return fmt.Sprintf("%q", b.items[o.item].name)
	}
	v, msg := parseConst(o.lit, it.kind, it.unit)
	if msg != "" {
		return o.lit
	}
	for _, t := range o.terms {
		n, _ := termValue(t, it.kind, it.unit)
		v += n
	}
	return formatValue(it, v+d)
}

// 経路の条件のもとで、after の式が範囲を出るか。出る値の組があれば文を返す。
func (k *vChecker) afterOut(a *vAfter, cond *fNode) {
	b := k.b
	for _, t := range a.tos {
		it := &b.items[t.item]
		divOK := true
		for i, z := range t.divZero {
			res := k.solve(k.withAssumes(fAndOf(nonNil(cond), z)))
			if res.status == solveSat {
				c := &compiler{b: b}
				k.errf(t.decl, "%s, %q can be 0, and the expression of %q divides by it, when %s. narrow the condition that leads to %s, or write the case of 0 as another result", a.what(), c.name(t.divs[i]), it.name, k.modelText(res.model), a.leadsTo())
				divOK = false
				break
			}
		}
		if !divOK {
			continue
		}
		for _, side := range []struct {
			eq, gt *fNode
			text   string
		}{{t.hiEq, t.hiGt, t.hiText}, {t.loEq, t.loLt, t.loText}} {
			if side.gt == nil {
				continue
			}
			res := k.solve(k.withAssumes(fAndOf(nonNil(cond), side.eq)))
			what := side.text
			if res.status != solveSat {
				res = k.solve(k.withAssumes(fAndOf(nonNil(cond), side.gt)))
				if side.gt == t.hiGt {
					what = "more than " + endPlus(b, it, *it.high, 0)
				} else {
					what = "less than " + endPlus(b, it, *it.low, 0)
				}
			}
			switch res.status {
			case solveSat:
				k.errf(t.decl, "%s, %q can become %s, outside %s, when %s. add a branch that handles it, or narrow the condition that leads to %s", a.what(), it.name, what, k.rangeText(it), k.modelText(res.model), a.leadsTo())
				return
			case solveUnknown:
				k.notef(t.decl, "could not decide whether %q stays in %s %s: %s", it.name, k.rangeText(it), a.what(), k.whyOf(res))
				return
			}
		}
	}
}

// 結果に付く値（項目 is 定数 when 条件）の、同じ項目の行どうしの重なりと漏れ。
func (k *vChecker) afterIs(a *vAfter) {
	b := k.b
	done := make([]bool, len(a.iss))
	for i := range a.iss {
		if done[i] {
			continue
		}
		var group []int
		for j := i; j < len(a.iss); j++ {
			if a.iss[j].item == a.iss[i].item {
				group = append(group, j)
				done[j] = true
			}
		}
		name := b.items[a.iss[i].item].name
		label := fmt.Sprintf("%q after %q is %q", name, strings.Join(a.decl.Call, "."), a.result)
		var negs []*fNode
		for x := 0; x < len(group); x++ {
			gx := a.iss[group[x]]
			negs = append(negs, negNode(gx.f, b))
			for y := x + 1; y < len(group); y++ {
				gy := a.iss[group[y]]
				// 同じ値の行は、重なってもよい。足す数（「今日 + 7 day」の 7 day）と計算も比べる
				if reflect.DeepEqual(gx.val, gy.val) {
					continue
				}
				both := []*fNode{gx.f, gy.f}
				if sr := stateRead(b.items, gx.f, gy.f); sr != nil {
					both = append(both, sr)
				}
				res := k.solve(k.withAssumes(fAndOf(both...)))
				switch res.status {
				case solveSat:
					k.errf(gy.decl, "the conditions of %s %s and %s overlap, for example when %s. narrow the conditions", label, operandText(b, gx.val), operandText(b, gy.val), k.modelText(res.model))
				case solveUnknown:
					k.notef(gy.decl, "could not decide whether the conditions of %s overlap: %s", label, k.whyOf(res))
				}
			}
		}
		var rowsF []*fNode
		for _, g := range group {
			rowsF = append(rowsF, a.iss[g].f)
		}
		if sr := stateRead(b.items, rowsF...); sr != nil {
			negs = append(negs, sr)
		}
		res := k.solve(k.withAssumes(fAndOf(negs...)))
		switch res.status {
		case solveSat:
			k.errf(a.iss[group[0]].decl, "the conditions of %s do not cover every value, for example when %s. write a condition that handles it", label, k.modelText(res.model))
		case solveUnknown:
			k.notef(a.iss[group[0]].decl, "could not decide whether the conditions of %s cover every value: %s", label, k.whyOf(res))
		}
	}
}

func operandText(b *vBlock, o vOperand) string {
	var s string
	switch {
	case o.item >= 0 && o.count:
		s = fmt.Sprintf("count %q", b.items[o.item].name)
	case o.item >= 0:
		s = fmt.Sprintf("%q", b.items[o.item].name)
	case o.str != nil:
		s = fmt.Sprintf("%q", *o.str)
	case o.arith != nil && o.arith.rounds():
		s = roundName(o.arith.op) + "(" + operandText(b, o.arith.l) + ")"
	case o.arith != nil:
		s = operandText(b, o.arith.l) + " " + string(o.arith.op) + " " + operandText(b, o.arith.r)
	default:
		s = o.lit
	}
	for _, t := range o.terms {
		op := "+"
		if t.Sign < 0 {
			op = "-"
		}
		s += fmt.Sprintf(" %s %d", op, t.N)
		if t.Unit != "" {
			s += " " + t.Unit
		}
	}
	return s
}

// range の検査と、range が仮定に足すもの（下 <= 上。..< なら 下 < 上）。並行でない処理から呼ぶ。
// 両端が定数の範囲は、使う項目の型で読み、下の端が上の端より後ならエラーにする。time の範囲は日をまたがない。
func (c *compiler) compileRanges() []vDiag {
	b := c.b
	var diags []vDiag
	for _, ri := range b.useRanges {
		rg := b.ranges[ri]
		op := "<="
		if rg.decl.Exclusive {
			op = "<"
		}
		if rg.low.item >= 0 || rg.high.item >= 0 {
			c.at = rg.decl
			b.assumeF = append(b.assumeF, c.compare(op, rg.low, rg.high, ""))
			continue
		}
		it := b.rangeUser(int32(ri))
		if it == nil {
			// 使う項目が無ければ、定数の書き方で型を決める（時刻だけ。日またぎを見つけるため）
			if !strings.Contains(rg.low.lit, ":") || strings.Contains(rg.low.lit, "T") {
				continue
			}
			unit := "minute"
			if strings.Count(rg.low.lit, ":") == 2 {
				unit = "second"
			}
			it = &vItem{kind: vTime, unit: unit}
		}
		lo, m1 := parseConst(rg.low.lit, it.kind, it.unit)
		hi, m2 := parseConst(rg.high.lit, it.kind, it.unit)
		if m1 != "" || m2 != "" {
			continue
		}
		if lo < hi || (lo == hi && !rg.decl.Exclusive) {
			continue
		}
		msg := fmt.Sprintf("range %q has its lower end %s after its upper end %s", rg.decl.Name, rg.low.lit, rg.high.lit)
		if it.kind == vTime {
			msg += ". a range of time does not cross midnight. write it as two comparisons joined by or, or with datetime"
		}
		diags = append(diags, vDiag{at: rg.decl, msg: msg})
	}
	return diags
}

// range を in で使う、最初の項目。
func (b *vBlock) rangeUser(ri int32) *vItem {
	var found *vItem
	var walk func(e *vExpr)
	walk = func(e *vExpr) {
		if e == nil || found != nil {
			return
		}
		if e.kind == exIn && e.rng == ri && e.l.item >= 0 {
			found = &b.items[e.l.item]
			return
		}
		walk(e.a)
		walk(e.b)
	}
	for _, ri := range b.useRules {
		walk(b.rules[ri].body)
	}
	for _, a := range b.assumes {
		walk(a)
	}
	for _, e := range b.rowExprs {
		walk(e)
	}
	return found
}

// 「項目 to 式」の、結果のあとの値の等式の形（vAfterTo の eqRef と eqC）。整数として解く型だけ。
// 式の誤りは、範囲の端と比べる式を作るところで報告するので、ここでは報告しない。
func (c *compiler) afterEq(t *vAfterTo, it *vItem, unit string) {
	errs := len(c.errs)
	divs := c.divisors
	defer func() { c.errs, c.divisors = c.errs[:errs], divs }()
	v := t.val
	switch it.kind {
	case vInt:
		f, ok := c.lin(v)
		if !ok {
			return
		}
		switch {
		case len(f.ts) == 0:
			t.eqRef, t.eqC = zeroRef, f.c
		case len(f.ts) == 1 && f.ts[0].k == 1:
			t.eqRef, t.eqC = f.ts[0].ref, f.c
		default:
			r, ok := c.auxOf(linkSum, f.ts, f.c)
			if !ok {
				return
			}
			t.eqRef = r
		}
		t.eqOK = true
	case vMonth, vDate, vTime, vDatetime:
		if v.arith != nil {
			return
		}
		n, ok := c.termsValue(v.terms, it.kind, unit, "the value")
		if !ok {
			return
		}
		if v.item >= 0 {
			t.eqRef, t.eqC, t.eqOK = vref{item: v.item}, n, true
			return
		}
		x, msg := parseConst(v.lit, it.kind, unit)
		if msg != "" {
			return
		}
		t.eqRef, t.eqC, t.eqOK = zeroRef, x+n, true
	}
}

// 長さの範囲がある文字列の項目 it に v を書くと、範囲を出ることがあれば、エラーにする。
// 分岐の条件で長さが絞られていても、見ない（書く項目の範囲で比べる）。
func (c *compiler) textWrite(it *vItem, v vOperand) {
	lo, hi, ok := textLength(it)
	if !ok {
		c.errf("%q has a length range written with names. after can write it only when both ends are numbers", it.name)
		return
	}
	if v.count || v.arith != nil || len(v.terms) > 0 || v.item < 0 && v.str == nil || v.item >= 0 && c.b.items[v.item].kind != vText {
		c.errf("%q is a text item. after can write only a string or a text item to it", it.name)
		return
	}
	if v.str != nil {
		if n := utf8.RuneCountInString(*v.str); n < lo || hi >= 0 && n > hi {
			c.errf("%q is written %q, whose length %d is outside %s", it.name, *v.str, n, lengthText(lo, hi))
		}
		return
	}
	src := &c.b.items[v.item]
	slo, shi, ok := textLength(src)
	if !ok || slo < lo || hi >= 0 && (shi < 0 || shi > hi) {
		from := "a length range written with names"
		if ok {
			from = "length " + lengthText(slo, shi)
		}
		c.errf("%q is written from %q, which has %s, but %q has length %s. a length narrowed by the condition of a branch is not read. give %q a range that covers %q", it.name, src.name, from, it.name, lengthText(lo, hi), it.name, src.name)
	}
}

// 文字列の項目の、文字の数の範囲。上の端が無ければ hi は -1。端を数で書いていなければ ok が偽。
func textLength(it *vItem) (lo, hi int, ok bool) {
	end := func(o *vOperand, none int) (int, bool) {
		if o == nil {
			return none, true
		}
		if o.item >= 0 || len(o.terms) > 0 {
			return 0, false
		}
		n, err := strconv.Atoi(o.lit)
		return n, err == nil
	}
	lo, a := end(it.low, 0)
	hi, b := end(it.high, -1)
	return lo, hi, a && b
}

func lengthText(lo, hi int) string {
	if hi < 0 {
		return fmt.Sprintf("%d..", lo)
	}
	return fmt.Sprintf("%d..%d", lo, hi)
}
