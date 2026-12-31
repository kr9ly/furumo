package model

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値が読む集合を受け取る given（[*]）のうち、値の層がまだ解けない形を、エラーにする。同じ entity の2つの集合は、件数と合計を
// 別々の値として解くので、「全部の注文より、未出荷の注文が多い」のような、起きない値を準備する。同じ entity の1件の given は、
// 経路の記録で、集合に入るかが分かる（memberPins）。値の項目の条件がある集合は、入るかが値で決まるので、解けない。
// 条件が、同じ state の違う値を言う given どうしは、同じレコードにならないので、エラーにしない。
func (m *Model) checkSharedSetGivens() {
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
		for i, set := range givens {
			if set.Mult != "*" {
				continue
			}
			if _, read := vl.collOf[set.Name]; !read {
				continue
			}
			e, _ := m.entityQuiet(set.Type, sc)
			for j, other := range givens {
				// 集合どうしは、1回だけ言う
				if i == j || other.Mult == "*" && j < i {
					if _, read := vl.collOf[other.Name]; i == j || read {
						continue
					}
				}
				if o, _ := m.entityQuiet(other.Type, sc); e == nil || o != e || disjointGivens(set, other) {
					continue
				}
				if other.Mult != "*" {
					if vl.setConds[set] != nil && vl.memberIf[memberIfKey{set, other.Name}] == nil {
						m.errf(other, "values read the set %q, and the given %q has the same entity. the set has a condition on a value item, and furumo can tell whether that record meets it only when the condition only compares. do not read the set in values", set.Name, other.Name)
					}
					continue
				}
				m.errf(other, "values read the set %q, and the given %q has the same entity. furumo does not yet relate them in values, so it could prepare values that cannot happen, such as a record that is missing from a set it belongs to. give the two conditions different values of one state, or do not read the set in values. to read both, split the records into sets whose state conditions do not overlap, and add or subtract their counts (\"furumo guide value-records\")", set.Name, other.Name)
			}
		}
	}
}

// 経路の2つ以上の操作が、同じ名前の集合を受け取る given を持つ名前。
func (m *Model) setNamesTwice(sq *sequence, p *keptPath) (twice map[string]bool) {
	if sq == nil {
		return nil
	}
	triggers := pathTriggers(sq, p)
	if len(triggers) < 2 {
		return nil
	}
	seen := map[string]string{} // 集合の名前ごとの、先に見た操作
	for _, tr := range triggers {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || g.Mult != "*" {
				return
			}
			name := triggerName(tr)
			if at, ok := seen[g.Name]; ok && at != name {
				if twice == nil {
					twice = map[string]bool{}
				}
				twice[g.Name] = true
			}
			seen[g.Name] = name
		})
	}
	return twice
}

// 関連端の集合「元.会員」に、1件の given が入るか。
type relationMember struct {
	record, field string
	in, stated    bool
}

// 経路のトリガーの given のうち、関連端の集合 set（「given の名前.関連端」で、相手の references の逆方向）の
// 相手と同じ entity のもの。集合に入るかは、given の条件（「関連端 is 元」と、型の「元.関連端」）か、経路の条件で決まる。
func (m *Model) relationMembers(sq *sequence, p *keptPath, set string) (out []relationMember) {
	owner, rel, ok := strings.Cut(set, ".")
	if !ok || strings.Contains(rel, ".") || sq == nil {
		return nil
	}
	for _, tr := range pathTriggers(sq, p) {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var givens []*syntax.Given
		var x *syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				givens = append(givens, g)
				if g.Name == owner {
					x = g
				}
			}
		})
		if x == nil {
			continue
		}
		e, _ := m.givenEntity(x, sc)
		r := m.refs[e][rel]
		// 多重度 * の references の逆方向は、入るかを any と none の条件で言う（件数と中身のピンが、別にある）
		if r == nil || r.inverseOf == nil || r.inverseOf.decl.Mult == "*" {
			continue
		}
		field := r.inverseOf.decl.Name
		for _, g := range givens {
			if g.Mult == "*" {
				continue
			}
			deleted := func() bool {
				return slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return deletedRecord(&ev) == g.Name })
			}
			// はじめから存在しないレコードは、入らない。経路の中で delete するレコードは、delete するまで存在する
			if ent, _ := m.givenEntity(g, sc); ent != r.target || recordAbsent(p, g.Name, len(p.trace)) && !deleted() {
				continue
			}
			// 無いかもしれないレコードは、経路が有ると言うまで、入らない
			if g.Mult == "0..1" && !recordPresent(p, g.Name) && !deleted() {
				continue
			}
			y := ""
			if len(g.Type) == 2 && g.Type[1] == field {
				y = g.Type[0]
			}
			for _, c := range g.Where {
				if c.Field == field {
					y = c.Name
				}
			}
			mem := relationMember{record: g.Name, field: field}
			switch {
			// 元を「g.関連端」で決めた形
			case y == owner || len(x.Type) == 2 && x.Type[0] == g.Name && x.Type[1] == field:
				mem.in, mem.stated = true, true
			case y != "":
				mem.in, mem.stated = sameEither(p.trace, owner, y)
			default:
				mem.in, mem.stated = sameEither(p.trace, g.Name+"."+field, owner)
				// 経路の条件が、指す先をほかの given と言えば、その given が元かで決まる
				for _, z := range givens {
					if mem.stated || z.Name == owner {
						continue
					}
					if ent, _ := m.givenEntity(z, sc); ent != e {
						continue
					}
					if same, ok := sameEither(p.trace, g.Name+"."+field, z.Name); ok && same {
						mem.in, mem.stated = sameEither(p.trace, owner, z.Name)
					}
				}
				// 経路が、はじめはどこも指していないと言う
				if !mem.stated && unlinkedAtStart(p.trace, g.Name, field) {
					mem.stated = true
				}
			}
			out = append(out, mem)
		}
	}
	return out
}

// 経路の条件が、record の関連端 field を、変える前に「is null」と言っているか。
func unlinkedAtStart(trace []traceEvent, record, field string) bool {
	for i := range trace {
		r := trace[i].rel()
		if r.unlinked == record+"."+field {
			return true
		}
		if r.changed != nil && (r.changeOwner == record || r.changeItem == record) {
			return false
		}
	}
	return false
}

// sameGiven は名前の順を見るので、両方の順で引く。
func sameEither(trace []traceEvent, a, b string) (same, decided bool) {
	if same, decided = sameGiven(trace, a, b); decided {
		return
	}
	return sameGiven(trace, b, a)
}

// 経路の判断か after が、集合 set を読むか。読まない経路には、件数の条件を足さない（テストデータに、関係の無い列が出る）。
func (m *Model) pathReadsSet(sq *sequence, p *keptPath, set string) bool {
	vl := m.vals
	parent := vl.collOf[set]
	reads := func(ids []int32) bool {
		return slices.ContainsFunc(ids, func(id int32) bool { return id >= 0 && (id == parent || vl.items[id].parent == parent) })
	}
	hits, reached, _ := m.pathHitsOf(m.newPathMaps(), sq, p)
	for _, h := range hits {
		var items []int32
		for _, row := range vl.points[h.point].rows {
			items = exprItems(row.expr, items)
		}
		if reads(items) {
			return true
		}
	}
	return slices.ContainsFunc(reached, func(a afterRef) bool { return reads(afterReads(vl.blocks[a.block].afters[a.idx])) })
}

// ev が1件のレコードの delete なら、その given の名前。
func deletedRecord(ev *traceEvent) string {
	if ev.kind != "move" || ev.moved != syntax.ExistNo {
		return ""
	}
	name, _ := strings.CutSuffix(ev.key, "."+syntax.ExistState)
	if name == ev.key {
		return ""
	}
	return name
}

// 集合 parent が、多重度 1 か 0..1 の references の逆方向か。
func (m *Model) singleRefSet(path string, parent int32) bool {
	end := m.vals.collEnd[parent]
	return end != nil && strings.Count(path, ".") == 1 && end.inverseOf != nil && end.inverseOf.decl.Mult != "*"
}

// 多重度 * の references の逆方向の集合を読む経路で、同じ entity の given が入るかを言わなければ、エラーの文。
// 入るかは、any と none の条件か、add と remove で言う。
func (m *Model) manyUnstated(sq *sequence, p *keptPath, set string) string {
	owner, rel, ok := strings.Cut(set, ".")
	if !ok || strings.Contains(rel, ".") || sq == nil {
		return ""
	}
	for _, tr := range pathTriggers(sq, p) {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var givens []*syntax.Given
		var x *syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				givens = append(givens, g)
				if g.Name == owner {
					x = g
				}
			}
		})
		if x == nil {
			continue
		}
		e, _ := m.givenEntity(x, sc)
		r := m.refs[e][rel]
		if r == nil || r.inverseOf == nil || r.inverseOf.decl.Mult != "*" {
			continue
		}
		field := r.inverseOf.decl.Name
		for _, g := range givens {
			if g.Mult == "*" {
				continue
			}
			if ent, _ := m.givenEntity(g, sc); ent != r.target || recordAbsent(p, g.Name, len(p.trace)) {
				continue
			}
			other := g.Name + "." + field
			says := func(ev traceEvent) bool {
				r := ev.rel()
				none := r.member == "" && !r.nonEmpty
				return r.sized == other && (r.member == owner || none) || r.sized == set && (r.member == g.Name || none) ||
					r.excluded == [2]string{other, owner} || r.excluded == [2]string{set, g.Name} ||
					r.changed != nil && (r.changeOwner == owner && r.changeItem == g.Name || r.changeOwner == g.Name && r.changeItem == owner)
			}
			if !slices.ContainsFunc(p.trace, says) {
				return fmt.Sprintf("reads the set %q, and the path does not say whether the given %q is in it. split with \"when any %s is %s\"", set, g.Name, set, g.Name)
			}
		}
	}
	return ""
}

// 経路の、変化 cs のあとで、record が集合にあるか。
func (m *Model) inCollection(sq *sequence, p *keptPath, set string, parent int32, record string, cs []collChange) bool {
	for i := len(cs) - 1; i >= 0; i-- {
		if cs[i].item == parent && cs[i].member == record {
			return cs[i].add
		}
	}
	return slices.ContainsFunc(m.relationMembers(sq, p, set), func(x relationMember) bool { return x.record == record && x.in })
}

// 経路で、集合 set に入る given の名前（given の集合は経路の記録から、関連端の集合は given と経路の条件から）。
func (m *Model) membersOn(sq *sequence, p *keptPath, set string) []string {
	names := setMembers(p.trace, set)
	for _, x := range m.relationMembers(sq, p, set) {
		if x.in && !slices.Contains(names, x.record) {
			names = append(names, x.record)
		}
	}
	return names
}

// 2つの given の条件が、同じ項目の違う値を言うので、同じレコードにならないか。
func disjointGivens(a, b *syntax.Given) bool {
	av, bv := givenValues(a), givenValues(b)
	for field, x := range av {
		if y, ok := bv[field]; ok && !slices.ContainsFunc(x, func(v string) bool { return slices.Contains(y, v) }) {
			return true
		}
	}
	return false
}

// given の条件が「項目 is 値」で言う値（and でつないだもの）。
func givenValues(g *syntax.Given) map[string][]string {
	out := map[string][]string{}
	for _, c := range g.Where {
		out[c.Field] = []string{c.Name}
	}
	var walk func(x syntax.Expr)
	walk = func(x syntax.Expr) {
		switch x := x.(type) {
		case *syntax.Binary:
			if x.Kind == "and" {
				walk(x.Left)
				walk(x.Right)
			}
		case *syntax.Compare:
			if x.Op != "is" || x.Left == nil || len(x.Left.Path) != 1 {
				return
			}
			values := x.Values
			if r := x.Right; r != nil && len(r.Path) == 1 {
				values = []string{r.Path[0]}
			}
			if len(values) > 0 {
				out[x.Left.Path[0]] = values
			}
		}
	}
	walk(g.Set)
	return out
}

// 経路で、値の層がまだ解けない読み方をするもの。「delete all」で全部消した集合は、始めの件数のまま
// 解くので、起きない値を準備する。2件以上の given のレコードが入る集合の中の項目は、1件の値で2件分を満たすことがある。
func (m *Model) setReadBad(sq *sequence, p *keptPath) (bad []staleHit) {
	if m.vals == nil {
		return nil
	}
	twice := m.setNamesTwice(sq, p)
	if len(twice) == 0 && !slices.ContainsFunc(p.trace, func(ev traceEvent) bool {
		r := ev.rel()
		return r.cleared != "" || r.bulkDelete || len(r.members) > 0
	}) && !slices.ContainsFunc(m.vals.items, func(it vItem) bool { return it.hop != "" || it.coll != "" && strings.Contains(it.coll, ".") }) {
		return nil
	}
	sh := m.vals.vShared
	pm := m.newPathMaps()
	read := map[string]staleHit{} // この経路で読む集合ごとの、読む所
	readItems := map[int32]bool{}
	var hops []int32 // この経路で読む、集合のレコードから関連端をたどった先の項目
	pm.onRead = func(point int32, ar *afterRef, before int) {
		var items []int32
		hit := staleHit{point: point}
		if ar != nil {
			hit = staleHit{point: -1, after: *ar}
			items = afterReads(m.vals.blocks[ar.block].afters[ar.idx])
		} else {
			for _, row := range m.vals.points[point].rows {
				items = exprItems(row.expr, items)
			}
		}
		for _, id := range items {
			if id < 0 {
				continue
			}
			it := &sh.items[id]
			readItems[id] = true
			if it.coll != "" && it.hop != "" && !slices.Contains(hops, id) {
				hops = append(hops, id)
			}
			if it.coll == "" {
				continue
			}
			parent := id
			if it.parent >= 0 {
				parent = it.parent
			}
			trace := p.trace[:before]
			read[it.coll] = hit
			switch {
			// 一覧の項目は名前で1つなので、2つの操作の集合が、同じ件数と値になる
			case twice[it.coll]:
				hit.why = fmt.Sprintf("reads the set %q on a path through two operations that each have a given of [*] with that name. values treat both as one set. give each operation's set its own name, in its given and in the values rows that read it", it.coll)
			// 足す、外すレコードの、たどった先の値は、まだ解けない
			case it.hop != "" && slices.ContainsFunc(m.collReads(sq, p).changes, func(c collChange) bool {
				_, ok := m.vals.qualOf[qualKey{it.base, m.vals.hopQual(c.member, it.hop)}]
				return c.item == parent && !ok
			}):
				hit.why = fmt.Sprintf("reads %q from each record of a set on a path that adds a record to the set. values cannot yet read it from the added record", it.written)
			case it.hop != "" && m.writtenBefore(sq, p, before, it.base):
				hit.why = fmt.Sprintf("reads %q from each record of a set, and an \"after\" earlier on the path changes that item. values cannot yet read it from each record after the change", it.written)
			// 分岐点は、集合を空にして解く（shiftHits）。計算に使う式と、after の条件は、まだ置き換えない
			case (ar != nil || !m.plainPoint(point)) && m.clearedRead(trace, it.coll, sh.collEnd[parent]):
				hit.why = fmt.Sprintf("reads the set %q after \"delete all\" removes its records, in a calculation or in the condition of an \"after\". furumo does not yet count the set as empty there. compare the count or the sum alone", it.coll)
			case undecidedPair(p.trace, it.coll) != [2]string{}:
				pair := undecidedPair(p.trace, it.coll)
				hit.why = fmt.Sprintf("reads the set %q, and the path does not say whether the givens %q and %q are the same record. split with \"when %s is not %s\"", it.coll, pair[0], pair[1], pair[1], pair[0])
			case m.valueCondMembers(p.trace, it.coll) && (len(setMembers(p.trace, it.coll)) > 2 || removedFrom(trace, it.coll)):
				hit.why = fmt.Sprintf("reads the set %q, which has a condition on a value item and contains %s. furumo does not yet solve this with three or more records, or after one is deleted. do not read it in values", it.coll, quotedList(setMembers(p.trace, it.coll)))
			case m.unstatedMember(sq, p, it.coll) != "":
				record := m.unstatedMember(sq, p, it.coll)
				hit.why = fmt.Sprintf("reads the set %q, and the path does not say whether the given %q is in it. split with %s on the state that the condition of the set reads", it.coll, record, setSplitExample(p, it.coll, record))
			case len(m.relationMembers(sq, p, it.coll)) > 0 && m.relationBad(sq, p, it.coll) != "":
				hit.why = m.relationBad(sq, p, it.coll)
			case m.manyUnstated(sq, p, it.coll) != "":
				hit.why = m.manyUnstated(sq, p, it.coll)
			case it.parent >= 0 && it.kind == vText && len(m.membersOn(sq, p, it.coll)) > 1:
				hit.why = fmt.Sprintf("reads a text item of the set %q, which contains %s. furumo could count one of them for both. read only the count of the set", it.coll, quotedList(m.membersOn(sq, p, it.coll)))
			default:
				continue
			}
			bad = append(bad, hit)
			return
		}
	}
	hits, _, _ := m.pathHitsOf(pm, sq, p)
	// state の事前条件の分岐は、onRead を通らない
	for _, h := range hits {
		for _, row := range m.vals.points[h.point].rows {
			for _, id := range exprItems(row.expr, nil) {
				if id >= 0 && sh.items[id].coll != "" {
					if _, ok := read[sh.items[id].coll]; !ok {
						read[sh.items[id].coll] = staleHit{point: h.point}
					}
				}
			}
		}
	}
	bad = append(bad, m.setHopApart(sq, p, read, readItems, hops)...)
	return append(bad, m.setTwoWays(sq, p, read)...)
}

// 集合に入る1件の given と、集合のレコードが、同じ相手を指す関連端（「商品 is 商品」）の先の項目を、
// given を通さずに読む経路。値の層は、集合のレコードの値と結び付けないので、起きない値を準備する。
func (m *Model) setHopApart(sq *sequence, p *keptPath, read map[string]staleHit, readItems map[int32]bool, hops []int32) (bad []staleHit) {
	if sq == nil {
		return nil
	}
	sh := m.vals.vShared
	for _, id := range hops {
		it := sh.items[id]
		members := m.membersOn(sq, p, it.coll)
		for _, tr := range pathTriggers(sq, p) {
			body, _, _, ok := m.valueTrigger(tr)
			if !ok {
				continue
			}
			walkLowerItems(body, func(x syntax.Item) {
				g, ok := x.(*syntax.Given)
				if !ok || !slices.Contains(members, g.Name) {
					return
				}
				if q, ok := sh.qualOf[qualKey{it.base, sh.hopQual(g.Name, it.hop)}]; ok && readItems[q] {
					return
				}
				// 足すか消すレコードは、件数の変化の側で、given の値を使う
				if slices.ContainsFunc(m.collReads(sq, p).changes, func(c collChange) bool { return c.item == sh.items[id].parent && c.member == g.Name }) {
					return
				}
				for _, c := range g.Where {
					if c.Field != it.hop {
						continue
					}
					target := c.Name
					direct := readItems[it.base]
					if q, ok := sh.qualOf[qualKey{it.base, target}]; ok && readItems[q] {
						direct = true
					}
					hit, ok := read[it.coll]
					if !direct || !ok {
						continue
					}
					name := sh.items[it.base].name
					hit.why = fmt.Sprintf("reads %q of %q and of each record of the set %q, which contains the given %q with the same %q. values treat them as two values. read it as %q", name, target, it.coll, g.Name, it.hop, g.Name+"."+it.hop+"."+name)
					bad = append(bad, hit)
				}
			})
		}
	}
	return bad
}

// 同じレコードを、[*] の given（「カート is カート」の条件）と、関連端の集合（「カート.明細」）の両方で読む経路。
// 値の層は2つを別の集合にするので、片方にだけレコードがある、起きない値を準備する。
func (m *Model) setTwoWays(sq *sequence, p *keptPath, read map[string]staleHit) (bad []staleHit) {
	if sq == nil || len(read) < 2 {
		return nil
	}
	for _, tr := range pathTriggers(sq, p) {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok || g.Mult != "*" {
				return
			}
			hit, ok := read[g.Name]
			if !ok {
				return
			}
			e, _ := m.givenEntity(g, sc)
			for _, c := range andParts(g.Set) {
				cmp, ok := c.(*syntax.Compare)
				if !ok || cmp.Left == nil || len(cmp.Left.Path) != 1 || cmp.Op != "is" {
					continue
				}
				owner := ""
				switch {
				case cmp.Right != nil && len(cmp.Right.Path) == 1:
					owner = cmp.Right.Path[0]
				case len(cmp.Values) == 1:
					owner = cmp.Values[0]
				default:
					continue
				}
				r := m.refs[e][cmp.Left.Path[0]]
				if r == nil || r.inverse == nil {
					continue
				}
				path := owner + "." + r.inverse.decl.Name
				if _, ok := read[path]; ok {
					hit.why = fmt.Sprintf("reads the records of %q both as the set %q and through the given %q of [*]. values treat them as two sets, so it could prepare values that cannot happen. write every values row with one of the two", path, path, g.Name)
					bad = append(bad, hit)
				}
			}
		})
	}
	return bad
}

func quotedList(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	return strings.Join(q, " and ")
}

// 経路で、集合 set に入る1件の given の名前。同じレコードだと決まる given は、1つにする。
func setMembers(trace []traceEvent, set string) (names []string) {
	for _, ev := range trace {
		for _, x := range ev.rel().members {
			if x.set.Name != set || !x.in {
				continue
			}
			if !slices.ContainsFunc(names, func(n string) bool { same, _ := sameGiven(trace, n, x.record); return same }) {
				names = append(names, x.record)
			}
		}
	}
	return names
}

// trace の「delete all」が、集合 coll のレコードを消したかもしれないか。関連端の集合は、同じ端で、持ち主が別のレコードだと
// 決まらなければ、消したとする。
func (m *Model) clearedRead(trace []traceEvent, coll string, end *refEnd) bool {
	owner, _, isEnd := cutLast(coll)
	for _, ev := range trace {
		r := ev.rel()
		if r.bulkDelete && r.bulk.Name == coll {
			return true
		}
		c := r.cleared
		if c == "" {
			continue
		}
		if !isEnd && slices.ContainsFunc(r.from, func(g *syntax.Given) bool { return g.Name == coll }) {
			return true
		}
		from, _, ok := cutLast(c)
		if !ok || !isEnd || end == nil || m.collEnd(c) != end {
			continue
		}
		if same, decided := sameGiven(trace, from, owner); same || !decided {
			return true
		}
	}
	return false
}

func cutLast(path string) (head, last string, ok bool) {
	i := strings.LastIndexByte(path, '.')
	if i < 0 {
		return "", path, false
	}
	return path[:i], path[i+1:], true
}

// 経路が集合 set に入るかを言わない、1件の given の名前。集合の条件が読む state の値を、経路の条件が決めていないと、テスト
// データを準備する人は、そのレコードを集合に入れるかを決められない。無ければ空。
func (m *Model) relationBad(sq *sequence, p *keptPath, set string) string {
	owner, _, _ := strings.Cut(set, ".")
	for _, x := range m.relationMembers(sq, p, set) {
		if !x.stated {
			return fmt.Sprintf("reads the set %q, and the path does not say whether the given %q is in it. split with \"when %s.%s is %s\"", set, x.record, x.record, x.field, owner)
		}
	}
	// 2件が同じレコードかを言わないと、件数が決まらない
	names := m.membersOn(sq, p, set)
	for i, a := range names {
		for _, b := range names[i+1:] {
			if _, decided := sameEither(p.trace, a, b); !decided {
				return fmt.Sprintf("reads the set %q, and the path does not say whether the givens %q and %q are the same record. split with \"when %s is not %s\"", set, a, b, b, a)
			}
		}
	}
	return ""
}

func (m *Model) unstatedMember(sq *sequence, p *keptPath, set string) string {
	for _, ev := range p.trace {
		for _, x := range ev.rel().members {
			if x.set.Name == set && !m.membershipStated(p, x.set, x.record) && !m.sameReferenceConds(sq, p, x.set, x.record) {
				return x.record
			}
		}
	}
	return ""
}

// 集合の条件が読む state の値を、経路の条件（when）が言っているか。値が1つの state は、言わなくて
// よい。集合の条件が「項目 is 値」と and のほかの形なら、言っていないとする。
func (m *Model) membershipStated(p *keptPath, set *syntax.Given, record string) bool {
	if !isAndOfValues(set.Set) {
		return false
	}
	for field := range givenValues(set) {
		stated := false
		for key, v := range p.vars {
			if v.prefix != record+"." || v.st.Name != field {
				continue
			}
			stated = len(v.st.Values) == 1 || slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.kind == "given" && ev.key == key })
		}
		if !stated {
			return false
		}
	}
	return true
}

// record の given の条件が、集合の条件を全部そのまま書いていて、どれも関連端の条件（move が変えないもの）。
// その record は集合に入っている。
func (m *Model) sameReferenceConds(sq *sequence, p *keptPath, set *syntax.Given, record string) bool {
	for _, tr := range pathTriggers(sq, p) {
		body, _, sc, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		var g *syntax.Given
		walkLowerItems(body, func(it syntax.Item) {
			if x, ok := it.(*syntax.Given); ok && x.Name == record {
				g = x
			}
		})
		if g == nil {
			continue
		}
		ent, _ := m.givenEntity(g, sc)
		var written func(x syntax.Expr) bool
		written = func(x syntax.Expr) bool {
			switch x := x.(type) {
			case *syntax.Binary:
				return x.Kind == "and" && written(x.Left) && written(x.Right)
			case *syntax.Compare:
				if x.Op != "is" || x.Left == nil || len(x.Left.Path) != 1 || x.Right == nil {
					return false
				}
				field := x.Left.Path[0]
				if _, moved := m.movedRefs()[record+"."+field]; moved || m.refs[ent][field] == nil {
					return false
				}
				return slices.ContainsFunc(g.Where, func(c syntax.GivenCond) bool {
					return c.Field == field && c.Name == strings.Join(x.Right.Path, ".")
				})
			}
			return false
		}
		return set.Set != nil && written(set.Set)
	}
	return false
}

func isAndOfValues(x syntax.Expr) bool {
	switch x := x.(type) {
	case nil:
		return true
	case *syntax.Binary:
		return x.Kind == "and" && isAndOfValues(x.Left) && isAndOfValues(x.Right)
	case *syntax.Compare:
		// 大小の比較は値の項目の条件で、memberIf が解く
		return x.Op == "is" && x.Left != nil && len(x.Left.Path) == 1 || slices.Contains([]string{"<", "<=", ">", ">="}, x.Op)
	}
	return false
}

// 書く人の直し方の例（"when 古い注文.出荷 is …"）。集合の条件の項目ごとに1つ。
func setSplitExample(p *keptPath, set, record string) string {
	var parts []string
	for _, ev := range p.trace {
		for _, x := range ev.rel().members {
			if x.set.Name != set || x.record != record {
				continue
			}
			for _, field := range slices.Sorted(maps.Keys(givenValues(x.set))) {
				parts = append(parts, fmt.Sprintf("\"when %s.%s is …\"", record, field))
			}
			if len(parts) > 0 {
				return strings.Join(parts, " and ")
			}
		}
	}
	return "\"when\""
}

// 集合 set に入る given のうち、同じレコードかを経路が言っていない2件。無ければ空。
func undecidedPair(trace []traceEvent, set string) [2]string {
	names := setMembers(trace, set)
	for i, a := range names {
		for _, b := range names[i+1:] {
			if _, decided := sameGiven(trace, a, b); !decided {
				return [2]string{a, b}
			}
		}
	}
	return [2]string{}
}

// 集合 set が値の項目の条件を持ち、経路で1件の given が入りうるか。
func (m *Model) valueCondMembers(trace []traceEvent, set string) bool {
	return slices.ContainsFunc(trace, func(ev traceEvent) bool {
		return slices.ContainsFunc(ev.rel().members, func(x setMember) bool {
			return x.in && x.set.Name == set && m.vals.setConds[x.set] != nil
		})
	})
}

// trace の削除が、集合 set に入っていたレコードを消したか。
func removedFrom(trace []traceEvent, set string) bool {
	return slices.ContainsFunc(trace, func(ev traceEvent) bool {
		return ev.rel().record != "" && slices.ContainsFunc(ev.rel().from, func(g *syntax.Given) bool { return g.Name == set })
	})
}

// 分岐点 point の行の全部が、件数と合計を計算に使わないか。
func (m *Model) plainPoint(point int32) bool {
	return !slices.ContainsFunc(m.vals.points[point].rows, func(r vRow) bool { return !emptiable(r.expr) })
}

// 経路の記録の添字 before より前の after が、項目 base（given の名前を付けたものも）を書くか。
func (m *Model) writtenBefore(sq *sequence, p *keptPath, before int, base int32) bool {
	items := m.vals.items
	writes := func(id int32) bool { return id == base || items[id].qual != "" && items[id].base == base }
	for _, x := range m.assignedAfters(sq, p) {
		if x.at >= before {
			continue
		}
		if slices.ContainsFunc(x.a.tos, func(t vAfterTo) bool { return writes(t.item) }) || slices.ContainsFunc(x.a.iss, func(t vAfterIs) bool { return writes(t.item) }) {
			return true
		}
	}
	return false
}
