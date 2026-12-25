package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// after の検査。
//
// 「項目 to 式」は、その結果に着く経路の条件の中で、式が項目の範囲を出る値の組があるかを調べる。
// 「項目 is 定数 when 条件」は、同じ項目の行どうしの条件の、重なりと漏れを調べる（分岐点と同じ）。

// after の式を葉の木に直す。並行でない処理（compileValues）から呼ぶ。
func (c *compiler) compileAfters() {
	b := c.b
	for _, a := range b.afters {
		c.at = a.decl
		for i := range a.tos {
			t := &a.tos[i]
			it := &b.items[t.item]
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
			if it.high != nil {
				t.hiEq = c.compare("is", t.val, step(*it.high, 1), "")
				t.hiGt = c.compare(">", t.val, *it.high, "")
				t.hiText = endPlus(b, it, *it.high, 1)
			}
			if it.low != nil {
				t.loEq = c.compare("is", t.val, step(*it.low, -1), "")
				t.loLt = c.compare("<", t.val, *it.low, "")
				t.loText = endPlus(b, it, *it.low, -1)
			}
		}
		for i := range a.iss {
			a.iss[i].f = c.node(a.iss[i].expr)
		}
	}
}

// 範囲の端の1つ外を、文に出す形にする。端が bound なら「"名前" + 1」。
func endPlus(b *vBlock, it *vItem, o vOperand, d int64) string {
	if o.item >= 0 {
		sign := "+"
		if d < 0 {
			sign = "-"
		}
		return fmt.Sprintf("%q %s 1", b.items[o.item].name, sign)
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
					what = "more than " + strings.TrimSuffix(strings.TrimSuffix(side.text, " + 1"), "")
				} else {
					what = "less than " + side.text
				}
			}
			switch res.status {
			case solveSat:
				k.errf(t.decl, "after %q is %q, %q can become %s, outside %s, when %s. add a branch that receives it, or narrow the condition that leads to %q", strings.Join(a.decl.Call, "."), a.result, it.name, what, k.rangeText(it), k.modelText(res.model), a.result)
				return
			case solveUnknown:
				k.notef(t.decl, "could not decide whether %q stays in %s after %q is %q: %s", it.name, k.rangeText(it), strings.Join(a.decl.Call, "."), a.result, k.whyText(res.why))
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
				if sameOperand(gx.val, gy.val) {
					continue
				}
				res := k.solve(k.withAssumes(fAndOf(gx.f, gy.f)))
				switch res.status {
				case solveSat:
					k.errf(gy.decl, "the conditions of %s %s and %s overlap, for example when %s. narrow the conditions", label, operandText(b, gx.val), operandText(b, gy.val), k.modelText(res.model))
				case solveUnknown:
					k.notef(gy.decl, "could not decide whether the conditions of %s overlap: %s", label, k.whyText(res.why))
				}
			}
		}
		res := k.solve(k.withAssumes(fAndOf(negs...)))
		switch res.status {
		case solveSat:
			k.errf(a.iss[group[0]].decl, "the conditions of %s do not cover every value, for example when %s. write a condition that receives it", label, k.modelText(res.model))
		case solveUnknown:
			k.notef(a.iss[group[0]].decl, "could not decide whether the conditions of %s cover every value: %s", label, k.whyText(res.why))
		}
	}
}

func sameOperand(a, b vOperand) bool {
	if a.item != b.item || a.lit != b.lit || (a.str == nil) != (b.str == nil) {
		return false
	}
	return a.str == nil || *a.str == *b.str
}

func operandText(b *vBlock, o vOperand) string {
	switch {
	case o.item >= 0:
		return fmt.Sprintf("%q", b.items[o.item].name)
	case o.str != nil:
		return fmt.Sprintf("%q", *o.str)
	}
	return o.lit
}
