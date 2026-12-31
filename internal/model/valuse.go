package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// ブロックが使う項目、rule、range を集める（vBlock の use、useRules、useRanges）。
// 使うのは、ブロックで宣言したものと、条件の行、assume、after、rule の中身、range の端、項目の範囲の端に出るもの。
// 一覧を使えば、その中の項目も使う。一覧の中の項目を使えば、その一覧も使う。
// トップレベルの assume は、使う項目に1つでも関わるものを、ブロックの assume に足す（足した assume の項目も使う）。
// どのブロックも使わないトップレベルの宣言は、警告する。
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
	top.useRules, top.useRanges = top.ownRules, top.ownRanges
	for _, b := range vl.blocks {
		u := &useWalk{vl: vl, kids: kids, item: map[int32]bool{}, rule: map[int32]bool{}, rng: map[int32]bool{}}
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
			if a.unread {
				continue
			}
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
		for _, ri := range b.ownRules {
			u.addRule(ri)
		}
		for _, ri := range b.ownRanges {
			u.addRange(ri)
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
		b.use, b.useRules, b.useRanges = sortedIDs(u.item), sortedIDs(u.rule), sortedIDs(u.rng)
		for _, i := range b.use {
			usedItem[i] = true
			// given の名前や、関連端の先として読む項目は、もとの項目を使っている
			if base := vl.items[i].base; base >= 0 && int(base) < n {
				usedItem[base] = true
			}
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

// 使うものをたどる。値の層の全体の数に比例しないよう、たどったものだけを map で持つ。
type useWalk struct {
	vl   *valueLayer
	kids [][]int32
	item map[int32]bool
	rule map[int32]bool
	rng  map[int32]bool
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
	if o.arith != nil {
		u.operand(o.arith.l)
		u.operand(o.arith.r)
		return
	}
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
	// 項は、式の種類ごとに使う欄だけを読む（使わない欄の番号は0のまま）
	switch x.kind {
	case exCompare:
		u.operand(x.l)
		u.operand(x.r)
	case exEnum, exMatches:
		u.operand(x.l)
	case exIn:
		u.operand(x.l)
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
	switch x.kind {
	case exCompare:
		if u.item[x.l.item] || u.item[x.r.item] {
			return true
		}
	case exEnum, exMatches, exIn:
		if u.item[x.l.item] {
			return true
		}
	case exRule:
		for _, a := range x.args {
			if u.item[a.item] {
				return true
			}
		}
	}
	return u.touches(x.a) || u.touches(x.b)
}

func sortedIDs(on map[int32]bool) []int32 {
	out := make([]int32, 0, len(on))
	for i := range on {
		out = append(out, i)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// 全部のブロックを合わせたもの（vl.all）を作る。使う項目、分岐点、トップレベルの assume を合わせる。
// トップレベルの assume は、使うブロックごとに葉の木に直してあるので、元の式が同じものは1つにする。
// ブロックの中に書いた assume は、そのブロックだけのもの。vl.all には入れず、ブロックの ownAsm に置く
// （経路の条件を解くときに、経路が値を読むブロックのものだけを足す。pathFormula）。
func (vl *valueLayer) joinBlocks() {
	all := &vBlock{vShared: vl.vShared, decl: &syntax.Values{}}
	seen := map[*vExpr]bool{}
	items := map[int32]bool{}
	top := map[*vExpr]bool{}
	for _, a := range vl.top.assumes {
		top[a] = true
	}
	for _, b := range vl.blocks {
		all.points = append(all.points, b.points...)
		for _, i := range b.use {
			items[i] = true
		}
		var own []*fNode
		for i, f := range b.assumeF {
			if i < len(b.assumes) && !top[b.assumes[i]] {
				own = append(own, f)
				continue
			}
			if i < len(b.assumes) {
				if seen[b.assumes[i]] {
					continue
				}
				seen[b.assumes[i]] = true
			}
			all.assumeF = append(all.assumeF, f)
		}
		if len(own) > 0 {
			b.ownAsm = fAndOf(own...)
		}
	}
	all.use = sortedIDs(items)
	vl.all = all
	vl.groupBlocks()
}

// ブロックを、使う項目でつながったまとまりにする（vl.groups）。2つ以上のブロックのまとまりは、合わせたものを作る。
func (vl *valueLayer) groupBlocks() {
	n := len(vl.blocks)
	par := make([]int32, n)
	for i := range par {
		par[i] = int32(i)
	}
	var find func(int32) int32
	find = func(x int32) int32 {
		if par[x] != x {
			par[x] = find(par[x])
		}
		return par[x]
	}
	first := map[int32]int32{} // 項目から、最初に使ったブロック
	for bi, b := range vl.blocks {
		for _, i := range b.use {
			if fb, ok := first[i]; ok {
				if ra, rb := find(fb), find(int32(bi)); ra != rb {
					par[rb] = ra
				}
			} else {
				first[i] = int32(bi)
			}
		}
	}
	vl.groupOf = make([]int32, n)
	vl.groups = nil
	members := map[int32][]int32{}
	var roots []int32
	for bi := range vl.blocks {
		r := find(int32(bi))
		if members[r] == nil {
			roots = append(roots, r)
		}
		members[r] = append(members[r], int32(bi))
	}
	for gi, r := range roots {
		ms := members[r]
		for _, bi := range ms {
			vl.groupOf[bi] = int32(gi)
			vl.blocks[bi].gid = int32(gi)
		}
		if len(ms) == 1 {
			vl.groups = append(vl.groups, vl.blocks[ms[0]])
			continue
		}
		g := &vBlock{vShared: vl.vShared, gid: int32(gi)}
		var names []string
		seen := map[*vExpr]bool{}
		items, rules, ranges := map[int32]bool{}, map[int32]bool{}, map[int32]bool{}
		for _, bi := range ms {
			b := vl.blocks[bi]
			names = append(names, b.decl.Name)
			g.own = append(g.own, b.own...)
			g.points = append(g.points, b.points...)
			g.rowF = append(g.rowF, b.rowF...)
			for _, i := range b.use {
				items[i] = true
			}
			for _, i := range b.useRules {
				rules[i] = true
			}
			for _, i := range b.useRanges {
				ranges[i] = true
			}
			for i, f := range b.assumeF {
				if i < len(b.assumes) {
					if seen[b.assumes[i]] {
						continue
					}
					seen[b.assumes[i]] = true
				}
				g.assumeF = append(g.assumeF, f)
			}
		}
		g.use, g.useRules, g.useRanges = sortedIDs(items), sortedIDs(rules), sortedIDs(ranges)
		// 文に出す名前は、まとまりのブロックの名前を並べたもの
		g.decl = &syntax.Values{Name: strings.Join(names, ", ")}
		vl.groups = append(vl.groups, g)
	}
}
