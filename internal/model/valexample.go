package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// rule の example と example not が、rule の中身の式と前提（requires）に合うかを調べる。
// 中身の式は、引数に例の値を入れて、その場で評価する（値の組は並べない）。
// 中身の分からない rule を呼ぶ式は、評価できないので調べない。
// 自動機械を使うので、正規表現を作ったあと（buildRegexes のあと）に、並行でない処理から呼ぶ。

// 評価の値。text は s、それ以外は n。
type exValue struct {
	s     string
	n     int64
	isStr bool
}

// 評価の結果。known が偽なら、評価できなかった。
func (b *vBlock) evalExpr(e *vExpr, args []exValue, params []vItem, depth int) (val, known bool) {
	if e == nil || depth > 16 {
		return false, false
	}
	switch e.kind {
	case exAnd, exOr, exImplies:
		a, ka := b.evalExpr(e.a, args, params, depth)
		c, kc := b.evalExpr(e.b, args, params, depth)
		switch e.kind {
		case exAnd:
			if (ka && !a) || (kc && !c) {
				return false, true
			}
			return true, ka && kc
		case exOr:
			if (ka && a) || (kc && c) {
				return true, true
			}
			return false, ka && kc
		}
		if (ka && !a) || (kc && c) {
			return true, true
		}
		return false, ka && kc
	case exNot:
		v, k := b.evalExpr(e.a, args, params, depth)
		return !v, k
	case exMatches:
		v, ok := operandValue(e.l, args)
		if !ok || !v.isStr {
			return false, false
		}
		id := b.lookupStr(e.pattern)
		if id < 0 || int(id) >= len(b.regs) || b.regs[id] == nil || b.regs[id].solo == nil {
			return false, false
		}
		return b.regs[id].solo.matches(b.regs[id].soloAlpha, v.s), true
	case exCompare:
		if e.quant != "" {
			return false, false
		}
		l, ok1 := operandValue(e.l, args)
		r, ok2 := operandValue(e.r, args)
		if !ok1 || !ok2 {
			return false, false
		}
		if l.isStr || r.isStr {
			if !l.isStr || !r.isStr {
				return false, false
			}
			switch e.op {
			case "is":
				return l.s == r.s, true
			case "is not":
				return l.s != r.s, true
			}
			return false, false
		}
		ln, rn := l.n, r.n
		for _, t := range e.l.terms {
			ln += int64(t.Sign) * t.N
		}
		for _, t := range e.r.terms {
			rn += int64(t.Sign) * t.N
		}
		switch e.op {
		case "is":
			return ln == rn, true
		case "is not":
			return ln != rn, true
		case "<":
			return ln < rn, true
		case "<=":
			return ln <= rn, true
		case ">":
			return ln > rn, true
		case ">=":
			return ln >= rn, true
		}
	case exRule:
		if e.rule < 0 {
			return false, false
		}
		rl := b.rules[e.rule]
		var sub []exValue
		for _, a := range e.args {
			v, ok := operandValue(a, args)
			if !ok {
				return false, false
			}
			sub = append(sub, v)
		}
		if rl.body == nil {
			return false, false
		}
		return b.evalExpr(rl.body, sub, rl.params, depth+1)
	}
	return false, false
}

// 項の値。rule の引数か、定数か、それらの計算。項目は評価できない。計算の項の足し引き（terms）は、呼ぶ側が足す。
func operandValue(o vOperand, args []exValue) (exValue, bool) {
	if o.arith != nil {
		side := func(x vOperand) (int64, bool) {
			v, ok := operandValue(x, args)
			if !ok || v.isStr {
				return 0, false
			}
			n := v.n
			for _, t := range x.terms {
				n += int64(t.Sign) * t.N
			}
			return n, true
		}
		if o.arith.op == 's' {
			return exValue{}, false
		}
		if o.arith.rounds() {
			in := o.arith.l
			if in.arith == nil || in.arith.op != '/' {
				return exValue{}, false
			}
			x, ok1 := side(in.arith.l)
			y, ok2 := side(in.arith.r)
			if !ok1 || !ok2 {
				return exValue{}, false
			}
			v, ok := divValue(map[byte]uint8{'f': linkFloor, 'c': linkCeil, 'r': linkRound}[o.arith.op], x, y)
			return exValue{n: v}, ok
		}
		l, ok1 := side(o.arith.l)
		r, ok2 := side(o.arith.r)
		if !ok1 || !ok2 {
			return exValue{}, false
		}
		switch o.arith.op {
		case '+':
			return exValue{n: l + r}, true
		case '-':
			return exValue{n: l - r}, true
		case '%':
			if r == 0 {
				return exValue{}, false
			}
			return exValue{n: l - r*floorDiv(l, r)}, true
		case '/':
			return exValue{}, false
		}
		return exValue{n: l * r}, true
	}
	if o.item <= -2 {
		i := int(-2 - o.item)
		if i < len(args) {
			return args[i], true
		}
		return exValue{}, false
	}
	if o.item >= 0 {
		return exValue{}, false
	}
	if o.str != nil {
		return exValue{s: *o.str, isStr: true}, true
	}
	n, msg := parseConst(o.lit, vInt, "")
	return exValue{n: n}, msg == ""
}

// 文字列の番号を引く。無ければ -1（番号を足さない）。
func (b *vBlock) lookupStr(s string) int32 {
	for i, v := range b.strs {
		if v == s {
			return int32(i)
		}
	}
	return -1
}

// rule の例を調べる。
func (b *vBlock) checkRuleExamples() []vDiag {
	var diags []vDiag
	for _, rl := range b.rules {
		for _, it := range rl.decl.Items {
			ex, ok := it.(*syntax.ValueExample)
			if !ok || len(ex.Values) != len(rl.params) {
				continue
			}
			var args []exValue
			var shown []string
			good := true
			for i, v := range ex.Values {
				switch {
				case v.Str != nil:
					args = append(args, exValue{s: *v.Str, isStr: true})
					shown = append(shown, fmt.Sprintf("%q", *v.Str))
				case len(v.Path) == 0:
					n, msg := parseConst(v.Lit, rl.params[i].kind, rl.params[i].unit)
					if msg != "" {
						good = false
					}
					args = append(args, exValue{n: n})
					shown = append(shown, v.Lit)
				default:
					good = false
				}
			}
			if !good {
				continue
			}
			val := strings.Join(shown, ", ")
			if rl.body != nil {
				got, known := b.evalExpr(rl.body, args, rl.params, 0)
				if known && got == ex.Not {
					if ex.Not {
						diags = append(diags, vDiag{at: ex, msg: fmt.Sprintf("example not %s of rule %q satisfies the rule", val, rl.decl.Name)})
					} else {
						diags = append(diags, vDiag{at: ex, msg: fmt.Sprintf("example %s of rule %q does not satisfy the rule", val, rl.decl.Name)})
					}
				}
			}
			if ex.Not {
				continue
			}
			for _, q := range rl.req {
				got, known := b.evalExpr(q, args, rl.params, 0)
				if known && !got {
					diags = append(diags, vDiag{at: ex, msg: fmt.Sprintf("example %s of rule %q does not satisfy what it requires (%s)", val, rl.decl.Name, requiresName(b, q))})
				}
			}
		}
	}
	return diags
}

func requiresName(b *vBlock, q *vExpr) string {
	if q != nil && q.kind == exRule && q.rule >= 0 {
		return b.rules[q.rule].decl.Name
	}
	return "requires"
}
