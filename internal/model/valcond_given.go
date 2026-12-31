package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 条件で選ぶ given の、項目の条件（行番号 is 入力した行番号）。相手は、値の層の項目。
// 関連端の条件の相手は given で、graph の検査（unique.go）が確かめる。
func (m *Model) checkGivenItemConds() {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || len(g.Where) == 0 {
				return
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				return
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] == nil {
					m.checkGivenItemCond(g, c, tr[0], ent, body, sc)
				}
			}
		})
	}
}

func (m *Model) checkGivenItemCond(g *syntax.Given, c syntax.GivenCond, sys string, ent *syntax.Entity, body []syntax.Item, sc scope) {
	field, others, _ := m.givenCondRight(c, sys, ent, body, sc)
	// 項目が無いことは、graph の検査が言う
	if field < 0 {
		return
	}
	it := &m.vals.items[field]
	switch {
	case len(others) > 0:
		if givenCondOther(m.vals, field, others) < 0 {
			m.errf(g, "%q cannot be compared with %q of entity %q. the two are different types", c.Name, c.Field, ent.Name)
		}
	case it.kind == vEnum:
		if indexOf(it.enum, c.Name) < 0 {
			m.errf(g, "%q in the condition on %q is not a value of %q or a value item%s", c.Name, c.Field, it.name, nearName(c.Name, it.enum))
		}
	case !constantValue.MatchString(c.Name):
		m.errf(g, "%q in the condition on %q is not a constant or a value item. declare the value to compare with as an item in values", c.Name, c.Field)
	}
}

// 条件の左の項目（無ければ -1）と、右の名前の項目。
func (m *Model) givenCondItems(c syntax.GivenCond, sys string, ent *syntax.Entity) (field int32, others []int32) {
	field = -1
	if m.vals == nil {
		return field, nil
	}
	for i, it := range m.vals.items {
		if it.qual != "" {
			continue
		}
		if field < 0 && it.name == c.Field && m.itemOfEntity(it, sys, ent) {
			field = int32(i)
		}
		if it.name == c.Name {
			others = append(others, int32(i))
		}
	}
	return field, others
}

// givenCondItems に、右が「given の名前.項目の名前」の形を足したもの。その形なら、others はその given の entity の項目で、
// qual は given の名前。同じ名前の値の項目があれば、そちらを読む。
func (m *Model) givenCondRight(c syntax.GivenCond, sys string, ent *syntax.Entity, body []syntax.Item, sc scope) (field int32, others []int32, qual string) {
	field, others = m.givenCondItems(c, sys, ent)
	name, item, ok := strings.Cut(c.Name, ".")
	if len(others) > 0 || !ok || constantValue.MatchString(c.Name) {
		return field, others, ""
	}
	walkLowerItems(body, func(it syntax.Item) {
		if g, ok := it.(*syntax.Given); ok && g.Name == name && others == nil {
			if e, _ := m.entityQuiet(g.Type, sc); e != nil {
				if f, _ := m.givenCondItems(syntax.GivenCond{Field: item}, sys, e); f >= 0 {
					others, qual = []int32{f}, name
				}
			}
		}
	})
	return field, others, qual
}

// 右の名前の項目のうち、左の項目と型が同じもの。無ければ -1。
func givenCondOther(vl *valueLayer, field int32, others []int32) int32 {
	f := &vl.items[field]
	for _, o := range others {
		if vl.items[o].kind == f.kind && slices.Equal(vl.items[o].enum, f.enum) {
			return o
		}
	}
	return -1
}

// 項目の条件を、葉の木にする。並行でない処理（compileValues のあと）から呼ぶ。
// 左の項目は、この given の名前を付けた項目。無ければ、その entity の given が1つのトリガーでは、名前を付けない項目。
func (m *Model) compileGivenConds() {
	vl := m.vals
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		itemsOf := map[*syntax.Given]map[string]int32{}
		count := map[*syntax.Entity]int{}
		var givens []*syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				ent, _ := m.entityQuiet(g.Type, sc)
				if ent != nil {
					count[ent]++
				}
				if len(g.Where) > 0 {
					givens = append(givens, g)
				}
			}
		})
		for _, g := range givens {
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				continue
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] != nil {
					continue
				}
				field, others, qual := m.givenCondRight(c, tr[0], ent, body, sc)
				if field < 0 {
					continue
				}
				left := field
				if q, ok := vl.qualOf[qualKey{field, g.Name}]; ok && !vl.aliased[q] {
					left = q
				} else if !ok && count[ent] > 1 {
					// この given の項目は、どの式も読まない
					continue
				}
				// 書けない相手は、checkGivenItemCond がエラーにしている
				if len(others) > 0 && givenCondOther(vl, field, others) < 0 || len(others) == 0 && vl.items[field].kind != vEnum && !constantValue.MatchString(c.Name) {
					continue
				}
				x := &vExpr{kind: exCompare, op: "is", l: vOperand{item: left}, r: vOperand{item: -1, lit: c.Name}}
				if o := givenCondOther(vl, field, others); o >= 0 {
					if q, ok := vl.qualOf[qualKey{o, qual}]; ok && qual != "" && !vl.aliased[q] {
						o = q
					}
					x.r = vOperand{item: o}
				} else if it := &vl.items[field]; it.kind == vEnum {
					d := indexOf(it.enum, c.Name)
					if d < 0 {
						continue
					}
					x = &vExpr{kind: exEnum, l: vOperand{item: left}, set: 1 << uint(d)}
				}
				comp := &compiler{b: vl.top}
				f := comp.node(x)
				if len(comp.errs) > 0 {
					m.errf(g, "%q in the condition on %q cannot be compared with entity %q", c.Name, c.Field, ent.Name)
					continue
				}
				// 範囲の外の定数に合うレコードは無い
				if x.r.item < 0 && (&vChecker{vl: vl, b: vl.top}).solve(f).status == solveUnsat {
					it := &vl.items[field]
					m.errf(g, "%q in the condition on %q is outside %s", c.Name, c.Field, (&vChecker{vl: vl, b: vl.top}).rangeText(it))
					continue
				}
				if itemsOf[g] == nil {
					itemsOf[g] = map[string]int32{}
				}
				itemsOf[g][c.Field] = left
				if vl.givenConds == nil {
					vl.givenConds = map[*syntax.Given][]*fNode{}
				}
				vl.givenConds[g] = append(vl.givenConds[g], f)
			}
		}
		m.pairGivens(givens, sc, itemsOf)
	}
}

// 同じ entity を、同じ組の条件で選ぶ given の2つ。
type givenPair struct {
	g1, g2 *syntax.Given
	// 同じレコードのときの条件（全部の項目が同じ値）と、違うレコードのときの条件（組の項目のどれかが違う）。無ければ nil
	same, differ *fNode
	// 経路が分けないときの条件（組の値が全部同じなら、全部の項目が同じ値）。関連端の条件の名前が違えば nil
	undivided *fNode
}

func (m *Model) pairGivens(givens []*syntax.Given, sc scope, itemsOf map[*syntax.Given]map[string]int32) {
	vl := m.vals
	for i, g1 := range givens {
		for _, g2 := range givens[i+1:] {
			e1, _ := m.entityQuiet(g1.Type, sc)
			e2, _ := m.entityQuiet(g2.Type, sc)
			if e1 == nil || e1 != e2 || len(g1.Where) != len(g2.Where) {
				continue
			}
			sameSet, sameRefs := true, true
			for _, c1 := range g1.Where {
				j := slices.IndexFunc(g2.Where, func(c syntax.GivenCond) bool { return c.Field == c1.Field })
				if j < 0 {
					sameSet = false
				} else if m.refs[e1][c1.Field] != nil && g2.Where[j].Name != c1.Name {
					sameRefs = false
				}
			}
			if !sameSet {
				continue
			}
			// 両方の given の名前を付けた項目が、同じ値であることの葉
			var all, keys []*fNode
			var ids []int32
			for k, id := range vl.qualOf {
				if k.qual == g1.Name {
					ids = append(ids, id)
				}
			}
			slices.Sort(ids)
			for _, a := range ids {
				base := vl.items[a].base
				b, ok := vl.qualOf[qualKey{base, g2.Name}]
				if !ok || vl.aliased[a] || vl.aliased[b] || vl.items[a].parent >= 0 || vl.items[a].kind == vMany ||
					!m.itemOfEntity(vl.items[base], m.owner[e1], e1) {
					continue
				}
				if f := vl.itemEq(a, b, 0); f != nil {
					all = append(all, f)
					if x, ok := itemsOf[g1][vl.items[base].name]; ok && x == a {
						keys = append(keys, f)
					}
				}
			}
			p := givenPair{g1: g1, g2: g2}
			if len(all) > 0 {
				p.same = fAndOf(all...)
			}
			if len(keys) > 0 {
				var not []*fNode
				for _, f := range keys {
					not = append(not, negNode(f, vl.top))
				}
				p.differ = fOrOf(not...)
			}
			if p.same != nil && sameRefs {
				if p.differ != nil {
					p.undivided = fOrOf(p.differ, p.same)
				} else if len(itemsOf[g1]) == 0 {
					// 関連端だけの組で、名前も同じなら、同じレコードを選ぶ
					p.undivided = p.same
				}
			}
			vl.givenPairs = append(vl.givenPairs, p)
		}
	}
}

// 経路が、2つの given を同じレコードと分けたか（same）、違うレコードと分けたか（differ）。
func givenSplit(sq *sequence, p *keptPath, n1, n2 string) (same, differ bool) {
	rep := func(n string) string {
		if r, ok := p.same[n]; ok {
			return r
		}
		return n
	}
	x, y := min(n1, n2), max(n1, n2)
	for _, ev := range p.trace {
		switch {
		case ev.rel().same == [2]string{n1, n2} || ev.rel().same == [2]string{n2, n1}:
			return true, false
		case ev.kind == "given" && ev.rel().same[0] == "" && ev.to == "same\x00"+x+"="+y:
			differ = true
		}
	}
	if differ {
		return false, true
	}
	return rep(n1) == rep(n2), false
}

// 経路が通るトリガーの、条件で選ぶ given のうち、レコードがある経路のもの。項目の条件を固める。
func (m *Model) givenPins(sq *sequence, p *keptPath) (out []vPin) {
	if len(m.vals.givenConds) == 0 {
		return nil
	}
	for _, tr := range pathTriggers(sq, p) {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok && len(m.vals.givenConds[g]) > 0 && recordPresent(p, g.Name) && !emptySet(p, g) {
				for _, f := range m.vals.givenConds[g] {
					// 集合の条件は、テスト条件の文に出さない（条件は、given の主語が言う）
					out = append(out, vPin{node: f, hidden: g.Mult == "*"})
				}
			}
		})
	}
	for _, pr := range m.vals.givenPairs {
		if !recordPresent(p, pr.g1.Name) || !recordPresent(p, pr.g2.Name) || !m.hasGiven(sq, p, pr.g1) {
			continue
		}
		same, differ := givenSplit(sq, p, pr.g1.Name, pr.g2.Name)
		f := pr.undivided
		if same {
			f = pr.same
		} else if differ {
			f = pr.differ
		}
		if f != nil {
			out = append(out, vPin{node: f, hidden: true})
		}
	}
	return out
}

func (m *Model) hasGiven(sq *sequence, p *keptPath, g *syntax.Given) bool {
	for _, tr := range pathTriggers(sq, p) {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		found := false
		walkLowerItems(body, func(it syntax.Item) { found = found || it == syntax.Item(g) })
		if found {
			return true
		}
	}
	return false
}

// 経路の始まりで、given の名前 name のレコードが、あると決まっているか。存在を分けない given は、いつもある。
func recordPresent(p *keptPath, name string) bool {
	for key, v := range p.vars {
		if v.st.Name != syntax.ExistState || v.prefix != name+"." {
			continue
		}
		set := p.origin[key]
		yes := slices.IndexFunc(v.st.Values, func(x *syntax.Value) bool { return x.Name == syntax.ExistYes })
		return len(set) == 1 && set[yes]
	}
	return true
}

// 見ている範囲のトリガーの、項目の条件の葉。
func (m *Model) givenCondNodes() (out []*fNode) {
	if len(m.vals.givenConds) == 0 {
		return nil
	}
	for _, tr := range m.allTriggers() {
		if !m.inScope(tr[0]) {
			continue
		}
		if body, _, _, ok := m.valueTrigger(tr); ok {
			walkLowerItems(body, func(it syntax.Item) {
				if g, ok := it.(*syntax.Given); ok {
					out = append(out, m.vals.givenConds[g]...)
				}
			})
		}
	}
	return out
}

// 項目の条件の定数を、条件の文と同じ書き方にする（given の主語の文）。field は entity の項目の名前。
// 定数でない（相手が項目の名前）か、書けない定数なら偽。
func (m *Model) conditionConstText(sys string, ent *syntax.Entity, field, constant string) (string, bool) {
	i, others := m.givenCondItems(syntax.GivenCond{Field: field, Name: constant}, sys, ent)
	if i < 0 || len(others) > 0 {
		return "", false
	}
	it := &m.vals.items[i]
	if it.kind == vEnum {
		return constant, indexOf(it.enum, constant) >= 0
	}
	v, msg := parseConst(constant, it.kind, it.unit)
	if msg != "" {
		return "", false
	}
	return formatValue(it, v), true
}

// 項目の条件の左の項目に、given の名前を付けた項目を作る。どの式も読まない given でも、比べる相手と同じ値にする項目が要る。
// 名前の解決の終わり（aliasQuals の前）に呼ぶ。同じ entity の given が1つのトリガーでは、aliasQuals が名前を付けない項目にする。
func (m *Model) resolveGivenCondItems(resolvers []*vResolver) {
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok || len(resolvers) == 0 {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || len(g.Where) == 0 {
				return
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				return
			}
			for _, c := range g.Where {
				if m.refs[ent][c.Field] != nil {
					continue
				}
				bi, _, ok := m.bornItem(tr[0], ent, c.Field)
				if !ok {
					continue
				}
				resolvers[max(bi, 0)].operand(g, &syntax.Operand{Path: []string{g.Name, c.Field}})
				// 相手が「given の名前.項目」なら、その項目も作る
				if _, others, qual := m.givenCondRight(c, tr[0], ent, body, sc); qual != "" && len(others) > 0 {
					resolvers[max(bi, 0)].operand(g, &syntax.Operand{Path: strings.SplitN(c.Name, ".", 2)})
				}
			}
		})
	}
}

// 集合を受け取る given の条件のうち、値の項目の比較を、その集合の中の項目の式にする。名前の解決の中で呼ぶ
// （使う項目を作る）。state と関連端の比較は、状態のグラフが読むので飛ばす。
func (m *Model) resolveSetConds(resolvers []*vResolver) {
	defer m.qualifySetCondItems()
	defer m.qualifyHopItems()
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok || len(resolvers) == 0 {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || g.Set == nil {
				return
			}
			ent, _ := m.entityQuiet(g.Type, sc)
			if ent == nil {
				return
			}
			// 値の項目の比較だけを残した式。state と関連端の比較は落とす
			var values func(x syntax.Expr) (syntax.Expr, int)
			values = func(x syntax.Expr) (syntax.Expr, int) {
				switch x := x.(type) {
				case *syntax.Binary:
					l, i := values(x.Left)
					rv, j := values(x.Right)
					switch {
					case l != nil && rv != nil:
						return &syntax.Binary{Kind: x.Kind, Left: l, Right: rv}, max(i, j)
					case x.Kind != "and": // 値の項目と state の or は、状態のグラフの検査がエラーにする
						return nil, 0
					case l != nil:
						return l, i
					}
					return rv, j
				case *syntax.Compare:
					if x.Left == nil || len(x.Left.Path) != 1 {
						return nil, 0
					}
					bi, _, ok := m.bornItem(tr[0], ent, x.Left.Path[0])
					if !ok {
						return nil, 0
					}
					y := *x
					y.Left = &syntax.Operand{Path: []string{g.Name, x.Left.Path[0]}}
					return &y, max(bi, 0)
				}
				return nil, 0
			}
			if x, bi := values(g.Set); x != nil {
				if m.vals.setConds == nil {
					m.vals.setConds = map[*syntax.Given]*vExpr{}
				}
				m.vals.setConds[g] = resolvers[bi].expr(g, x)
			}
		})
	}
}

// 値の条件がある集合と同じ種類の1件の given には、条件が読む項目を、値が読まなくても足す。
// そのレコードが集合に入るかは、この項目の値で決まるので、テストする人が準備する列にする。
func (m *Model) qualifySetCondItems() {
	vl := m.vals
	for _, tr := range m.allTriggers() {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var givens []*syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				givens = append(givens, g)
			}
		})
		for _, set := range givens {
			x := vl.setConds[set]
			if x == nil {
				continue
			}
			e, _ := m.entityQuiet(set.Type, sc)
			for _, other := range givens {
				if o, _ := m.entityQuiet(other.Type, sc); o != e || other.Mult == "*" {
					continue
				}
				for _, id := range exprItems(x, nil) {
					if id >= 0 && vl.items[id].parent >= 0 {
						vl.addQual(vl.items[id].base, other.Name)
					}
				}
			}
		}
	}
}

// resolveSetConds の式を、集合の全部の件が満たす葉の木にする。式の全体を1件ごとの条件にするので、or も書ける。
func (m *Model) compileSetConds() {
	vl := m.vals
	// 集合の条件で、たどる先が1件の given に決まる項目は、全部のレコードでその given の値と同じ
	for _, f := range m.hopFixes() {
		g, many := f.set, vl.collOf[f.set.Name]
		other := f.base
		if q, ok := vl.qualOf[qualKey{f.base, f.given}]; ok && !vl.aliased[q] {
			other = q
		}
		if eq := vl.itemEq(f.child, other, 0); eq != nil {
			if vl.givenConds == nil {
				vl.givenConds = map[*syntax.Given][]*fNode{}
			}
			vl.givenConds[g] = append(vl.givenConds[g], leaf(lit{kind: lQuant, all: true, q: eq, many: many}))
		}
	}
	for g, x := range vl.setConds {
		many, ok := vl.collOf[g.Name]
		if !ok {
			continue
		}
		comp := &compiler{b: vl.top}
		comp.inQuant++
		q := comp.element(x)
		if len(comp.errs) > 0 {
			m.errf(g, "a condition of the given %q cannot be applied to each record", g.Name)
			continue
		}
		if vl.givenConds == nil {
			vl.givenConds = map[*syntax.Given][]*fNode{}
		}
		vl.givenConds[g] = append(vl.givenConds[g], leaf(lit{kind: lQuant, all: true, q: q, many: many}))
		if vl.setElems == nil {
			vl.setElems = map[*syntax.Given]*fNode{}
		}
		vl.setElems[g] = q
	}
}

// 1件についての条件 e の葉の木。件どうしをまたがないように、比較ごとに any や all を付けない。
func (c *compiler) element(e *vExpr) *fNode {
	switch e.kind {
	case exAnd:
		return fAndOf(c.element(e.a), c.element(e.b))
	case exOr:
		return &fNode{op: fOr, kids: []*fNode{c.element(e.a), c.element(e.b)}}
	case exCompare:
		return c.compare(e.op, e.l, e.r, "all")
	}
	return c.node(e)
}

// 経路が「none 名前」を通った集合。件が無いので、集合の条件は当てない。
func emptySet(p *keptPath, g *syntax.Given) bool {
	return g.Mult == "*" && slices.ContainsFunc(p.trace, func(ev traceEvent) bool {
		a := ev.rel().set
		return a != nil && a.Quant == "none" && a.Path[0] == g.Name
	})
}

// 集合のレコードからたどった先の項目 child が、集合の条件（「商品 is 商品」）で、1件の given のレコードの値に決まるもの。
type hopFix struct {
	set         *syntax.Given
	child, base int32
	given       string // child と同じ値の given の名前。たどる先が given より先なら、続きを付けた名前
}

func (m *Model) hopFixes() (out []hopFix) {
	vl := m.vals
	for _, tr := range m.allTriggers() {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var givens []*syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				givens = append(givens, g)
			}
		})
		for _, set := range givens {
			if set.Mult != "*" || set.Set == nil {
				continue
			}
			var walk func(x syntax.Expr)
			walk = func(x syntax.Expr) {
				if b, ok := x.(*syntax.Binary); ok && b.Kind == "and" {
					walk(b.Left)
					walk(b.Right)
					return
				}
				c, ok := x.(*syntax.Compare)
				if !ok || c.Op != "is" || c.Left == nil || c.Right == nil || len(c.Left.Path) == 0 || len(c.Right.Path) != 1 {
					return
				}
				name := c.Right.Path[0]
				if !slices.ContainsFunc(givens, func(g *syntax.Given) bool { return g.Name == name && g.Mult != "*" }) {
					return
				}
				path := strings.Join(c.Left.Path, ".")
				for i := range vl.items {
					child := &vl.items[i]
					if child.coll != set.Name || child.hop != path && !strings.HasPrefix(child.hop, path+".") {
						continue
					}
					out = append(out, hopFix{set, int32(i), child.base, name + strings.TrimPrefix(child.hop, path)})
				}
			}
			walk(set.Set)
		}
	}
	return out
}

// 集合の条件で値が決まる項目は、given の名前を付けた項目を、値が読まなくても足す（テストする人が準備する列）。
func (m *Model) qualifyHopItems() {
	for _, f := range m.hopFixes() {
		m.vals.addQual(f.base, f.given)
	}
}
