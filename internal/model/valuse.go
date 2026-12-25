package model

import "sort"

// ブロックが使う項目、rule、range を集める（vBlock の use、useRules、useRanges）。
// 使うのは、ブロックで宣言したものと、条件の行、assume、after、rule の中身、range の端、項目の範囲の端に出るもの。
// 一覧を使えば、その中の項目も使う。一覧の中の項目を使えば、その一覧も使う。
// トップレベルの assume は、使う項目に1つでも関わるものを、ブロックの assume に足す（足した assume の項目も使う）。
// どのブロックも使わないトップレベルの宣言は、指摘する。
func (m *Model) collectValueUses() {
	vl := m.vals
	n := len(vl.items)
	kids := make([][]int32, n)
	for i := range vl.items {
		if p := vl.items[i].parent; p >= 0 {
			kids[p] = append(kids[p], int32(i))
		}
	}
	usedItem := make([]bool, n)
	usedRule := make([]bool, len(vl.rules))
	usedRange := make([]bool, len(vl.ranges))
	top := vl.top
	top.use = append([]int32(nil), top.own...)
	for ri := range vl.rules {
		top.useRules = append(top.useRules, int32(ri))
	}
	for ri := range vl.ranges {
		top.useRanges = append(top.useRanges, int32(ri))
	}
	for _, b := range vl.blocks {
		u := &useWalk{vl: vl, kids: kids, item: make([]bool, n), rule: make([]bool, len(vl.rules)), rng: make([]bool, len(vl.ranges))}
		for _, i := range b.own {
			u.addItem(i)
		}
		for _, pi := range b.points {
			for _, row := range vl.points[pi].rows {
				u.expr(row.expr)
			}
		}
		for _, a := range b.assumes {
			u.expr(a)
		}
		for _, a := range b.afters {
			for _, t := range a.tos {
				u.addItem(t.item)
				u.operand(t.val)
			}
			for _, x := range a.iss {
				u.addItem(x.item)
				u.operand(x.val)
				u.expr(x.expr)
			}
		}
		// ブロックで宣言した rule と range は、使っていなくても、ブロックのものとして調べる
		for ri, rl := range vl.rules {
			if ruleIn(b, rl) {
				u.addRule(int32(ri))
			}
		}
		for ri, rg := range vl.ranges {
			if rangeIn(b, rg) {
				u.addRange(int32(ri))
			}
		}
		// トップレベルの assume は、使う項目に関わるものを足す。足すと使う項目が増えるので、増えなくなるまで回す
		added := make([]bool, len(top.assumes))
		for more := true; more; {
			more = false
			for ai, a := range top.assumes {
				if added[ai] || !u.touches(a) {
					continue
				}
				added[ai], more = true, true
				b.assumes = append(b.assumes, a)
				u.expr(a)
			}
		}
		b.use, b.useRules, b.useRanges = u.list(u.item), u.list(u.rule), u.list(u.rng)
		for _, i := range b.use {
			usedItem[i] = true
		}
		for _, i := range b.useRules {
			usedRule[i] = true
		}
		for _, i := range b.useRanges {
			usedRange[i] = true
		}
	}
	for _, i := range top.own {
		it := &vl.items[i]
		if it.parent < 0 && !usedItem[i] {
			what := "item"
			if it.bound {
				what = "bound"
			}
			m.notef(it.decl, "%s %q is declared at the top level, but no values block uses it", what, it.name)
		}
	}
	for _, ri := range top.useRules {
		if rl := vl.rules[ri]; !usedRule[ri] {
			m.notef(rl.decl, "rule %q is declared at the top level, but no values block uses it", rl.decl.Name)
		}
	}
	for _, ri := range top.useRanges {
		if rg := vl.ranges[ri]; !usedRange[ri] {
			m.notef(rg.decl, "range %q is declared at the top level, but no values block uses it", rg.decl.Name)
		}
	}
}

func ruleIn(b *vBlock, rl *vRule) bool {
	for _, d := range b.decl.Items {
		if d == rl.decl {
			return true
		}
	}
	return false
}

func rangeIn(b *vBlock, rg *vRange) bool {
	for _, d := range b.decl.Items {
		if d == rg.decl {
			return true
		}
	}
	return false
}

// 使うものをたどる。
type useWalk struct {
	vl   *valueLayer
	kids [][]int32
	item []bool
	rule []bool
	rng  []bool
}

func (u *useWalk) addItem(i int32) {
	if i < 0 || u.item[i] {
		return
	}
	u.item[i] = true
	it := &u.vl.items[i]
	if it.parent >= 0 {
		u.addItem(it.parent)
	}
	for _, k := range u.kids[i] {
		u.addItem(k)
	}
	if it.low != nil {
		u.operand(*it.low)
	}
	if it.high != nil {
		u.operand(*it.high)
	}
}

func (u *useWalk) operand(o vOperand) {
	if o.item >= 0 {
		u.addItem(o.item)
	}
}

func (u *useWalk) addRule(ri int32) {
	if ri < 0 || u.rule[ri] {
		return
	}
	u.rule[ri] = true
	rl := u.vl.rules[ri]
	u.expr(rl.body)
	for _, q := range rl.req {
		u.expr(q)
	}
}

func (u *useWalk) addRange(ri int32) {
	if ri < 0 || u.rng[ri] {
		return
	}
	u.rng[ri] = true
	rg := u.vl.ranges[ri]
	u.operand(rg.low)
	u.operand(rg.high)
}

func (u *useWalk) expr(x *vExpr) {
	if x == nil {
		return
	}
	u.expr(x.a)
	u.expr(x.b)
	u.operand(x.l)
	u.operand(x.r)
	switch x.kind {
	case exIn:
		u.addRange(x.rng)
	case exRule:
		u.addRule(x.rule)
		for _, a := range x.args {
			u.operand(a)
		}
	}
}

// 式が、使う項目に1つでも関わるか。
func (u *useWalk) touches(x *vExpr) bool {
	if x == nil {
		return false
	}
	if x.l.item >= 0 && u.item[x.l.item] || x.r.item >= 0 && u.item[x.r.item] {
		return true
	}
	for _, a := range x.args {
		if a.item >= 0 && u.item[a.item] {
			return true
		}
	}
	return u.touches(x.a) || u.touches(x.b)
}

func (u *useWalk) list(on []bool) []int32 {
	var out []int32
	for i, v := range on {
		if v {
			out = append(out, int32(i))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
