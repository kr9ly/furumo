package model

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// assume に書く state の値（「assume 注文.クーポン is 使っている implies 使った回数 >= 1」）。
//
// state ごとに、名前の無い列挙の項目を1つ持つ（値は state の値。データソースは srcState）。列にも、条件の文にも出さない。
// 経路が state を読んでいれば（事前条件のデータ）、その項目を、読んだ値に固める葉（ピン）を、経路の条件に足す。
// 列挙の値には、state の値のあとに、隠れた値（stateHidden）を1つ足す。読んでいない経路では、項目は隠れた値も取れるので、
// state のテスト条件（「is 使っている」も「is not 使っていない」も）を満たさないとして読める。implies の左に書いた関係は、
// 読んでいない経路では効かない。隠れた値が無いと、値が1つだけの state（貸し出し中）は、読んでいない経路でもその値に決まる。
// 値のブロックに分岐の行の無い state も読む。分岐点（vl.points）とは別の表にする。分岐点にすると、行の無い分岐点として、
// 漏れと重なりの検査に掛かる。
// state は assume と、after の「項目 is 値 when 条件」の条件にだけ書ける（2026-12-30）。分岐の条件の行に書いたら、エラーにする。

// 経路が読んだ state の値。項目 item（srcState）が、集合 set のどれか。
// eq なら、given の名前を付けた項目 item が、名前を付けない項目と等しい（set は使わない。vShared.eqNode）。
type vPin struct {
	item int32
	set  uint64
	eq   bool
	// pair なら、given の名前を付けた2件の項目 item と other が、同じレコードの値（経路の「元 is 先」）
	other int32
	pair  bool
	// size が 0 でなければ、item は関連端の集合の一覧で、件数が 0（-1）か、1以上（1）
	size int8
	// member が空でなければ、item の集合の中に、この名前の given のレコードがある
	member string
	// at が 0 でなければ、item の要素 at 番が、member のレコード
	at int16
	// memberAll なら、集合の中の全部が、そのレコード（0件でもよい）
	memberAll bool
	// change が 0 でなければ、item の集合に、呼び出しより前に member を足した（1）か外した（-1）
	change int8
	// change のピンで、解くのが変える前の集合（足すレコードの条件を置かない）
	solveBefore bool
	// size のピンの件数のずれ（変化の分）
	delta int8
	// hidden のピンで、条件の文は出さないが、node が読む項目の列は出す
	readOnly bool
	// memberAll のピンで、呼び出しより前に集合に足したレコードの given の名前（\x00 でつなぐ）
	added string
	// node があれば、ほかの欄は使わず、この葉が成り立つ（条件で選んだ given の、項目の条件）
	node *fNode
	// node の項目を、列に出さない（2つの given の項目が同じ値という条件。読む経路だけが列に出す）
	hidden bool
}

// 名前 path（entity.state か system.entity.state）が state なら、その state と、値の名前の並びと、文に出す名前。
// state でなければ ok が偽。entity が2つの system にあるなどで決まらなければ、エラーにして ok を偽にする。
func (r *vResolver) findStateRef(at syntax.Item, path []string) (st *syntax.State, ok bool) {
	var sysNames []string
	p := path
	switch len(path) {
	case 3:
		sysNames, p = []string{path[0]}, path[1:]
	case 2:
		sysNames = sortedKeys(r.m.Systems)
	default:
		return nil, false
	}
	var found []*syntax.State
	for _, sn := range sysNames {
		sys := r.m.Systems[sn]
		if sys == nil {
			continue
		}
		ent := sys.Entities[p[0]]
		if ent == nil {
			continue
		}
		if s := findState(ent.Items, p[1]); s != nil {
			found = append(found, s)
		}
	}
	switch len(found) {
	case 0:
		return nil, false
	case 1:
		return found[0], true
	}
	r.errf(at, "entity %q is in more than one system. write system.%s", p[0], strings.Join(p, "."))
	return nil, false
}

// state の列挙の項目。初めて読む state なら作る。
func (r *vResolver) stateItem(st *syntax.State, name string) int32 {
	sh := r.b.vShared
	if sh.stateOf == nil {
		sh.stateOf = map[*syntax.State]int32{}
	}
	if id, ok := sh.stateOf[st]; ok {
		return id
	}
	it := vItem{name: name, kind: vEnum, parent: -1, src: srcState}
	decl := &syntax.ValueItem{Name: name, Type: &syntax.ValueType{Kind: "enum"}}
	for _, v := range st.Values {
		it.enum = append(it.enum, v.Name)
		ev := &syntax.EnumValue{Name: v.Name}
		// 条件の文は、state の値の describe で書く（事前条件と同じ言い方）
		if text := describeOf(v); text != "" {
			ev.Items = append(ev.Items, &syntax.Describe{Text: text})
		}
		decl.Type.Enum = append(decl.Type.Enum, ev)
	}
	it.enum = append(it.enum, stateHidden)
	it.decl = decl
	id := int32(len(sh.items))
	sh.items = append(sh.items, it)
	sh.stateOf[st] = id
	return id
}

// 経路が読んだ state の値のうち、assume に書いた state のもの。キーの順。
// 同じ state を別の given（同じ entity の2件）で読んでいれば、どちらの値か決まらないので、固めない。
// sq があれば、given の名前を付けた項目が、名前を付けない項目と等しいことのピンも足す（qualPins）。
func (m *Model) statePins(sq *sequence, p *keptPath) []vPin {
	vl := m.vals
	if vl == nil {
		return nil
	}
	pins := append(m.stateOnlyPins(p), m.sizePins(sq, p)...)
	pins = append(pins, m.existPins(p)...)
	pins = append(pins, vl.givenScopePins(p)...)
	if sq != nil {
		pins = append(pins, m.givenPins(sq, p)...)
	}
	if sq != nil && len(vl.eqNode) > 0 {
		return append(append(pins, m.qualPins(sq, p)...), m.samePins(p)...)
	}
	return pins
}

// given の名前を付けた項目のうち、経路のトリガーで、その名前がその entity のただ1つの given であるもの。名前を付けない項目は、
// その given のレコードの値なので、2つは等しい。番号の順。
func (m *Model) qualPins(sq *sequence, p *keptPath) []vPin {
	vl := m.vals
	if len(vl.eqNode) == 0 {
		return nil
	}
	gs := m.pathGivens(sq, p)
	var ids []int32
	for id := range vl.eqNode {
		q := vl.items[id].qual
		for _, r := range vl.rootOf(id).srcRefs {
			sys := m.Systems[r[0]]
			if sys == nil || sys.Entities[r[1]] == nil {
				continue
			}
			for _, g := range gs {
				if g.ent == sys.Entities[r[1]] && len(g.names) == 1 && g.names[0] == q && !containsInt32(ids, id) {
					ids = append(ids, id)
				}
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]vPin, len(ids))
	for i, id := range ids {
		out[i] = vPin{item: id, eq: true}
	}
	return out
}

func (m *Model) stateOnlyPins(p *keptPath) []vPin {
	vl := m.vals
	if len(vl.stateOf) == 0 {
		return nil
	}
	keys := make([]string, 0, len(p.origin))
	for k := range p.origin {
		if fv := p.vars[k]; fv != nil {
			if _, ok := vl.stateOf[fv.st]; ok {
				keys = append(keys, k)
			}
		}
	}
	sort.Strings(keys)
	var out []vPin
	for _, k := range keys {
		fv := p.vars[k]
		shared := false
		for _, k2 := range keys {
			shared = shared || k2 != k && p.vars[k2].st == fv.st
		}
		if shared {
			continue
		}
		var set uint64
		for v := range p.origin[k] {
			if v < 64 {
				set |= 1 << uint(v)
			}
		}
		out = append(out, vPin{item: vl.stateOf[fv.st], set: set})
	}
	return out
}

// ピンの葉。assume を読むブロックの assume に出る state だけ（ほかの state を固めても、答えは変わらない）。
func (k *vChecker) pinNode(pins []vPin) *fNode {
	if len(pins) == 0 {
		return nil
	}
	ab := k.b
	if k.asm != nil {
		ab = k.asm
	}
	var parts []*fNode
	for _, p := range pins {
		if p.node != nil {
			parts = append(parts, p.node)
			continue
		}
		if p.pair {
			parts = append(parts, k.vl.samePair[[2]int32{p.item, p.other}])
			continue
		}
		if p.change != 0 {
			// 足したあとの集合には、足したレコードがある。外したあとの集合の条件は無い
			if p.change > 0 && !p.solveBefore {
				if n := k.vl.memberNode[memberKey{p.item, p.member, false}]; n != nil {
					parts = append(parts, n)
				}
				if n := k.vl.sizeNode[sizeKey{p.item, 1, 0}]; n != nil {
					parts = append(parts, n)
				}
			}
			continue
		}
		if p.added != "" {
			if n := k.vl.allOrAdded(p); n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.at != 0 {
			if n := k.vl.memberAt[memberAtKey{p.item, p.member, p.at}]; n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.member != "" {
			if n := k.vl.memberNode[memberKey{p.item, p.member, p.memberAll}]; n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.size != 0 {
			parts = append(parts, k.vl.sizeNode[sizeKey{p.item, p.size, p.delta}])
			continue
		}
		if p.eq {
			parts = append(parts, k.vl.eqNode[p.item])
			continue
		}
		used := false
		for _, a := range ab.assumeF {
			used = used || containsInt32(nodeItems(a, nil), p.item)
		}
		if used {
			parts = append(parts, leaf(lit{kind: lEnum, x: vref{item: p.item}, set: p.set}))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// 経路が読んでいない state の、隠れた値の名前。書く側の名前と重ならない。
const stateHidden = "\x00"

// state の値の名前が無いときの文。
func stateValueErr(it *vItem, v string) string {
	ent, st, _ := strings.Cut(it.name, ".")
	if i := strings.LastIndex(it.name, "."); i >= 0 {
		ent, st = it.name[:i], it.name[i+1:]
		if j := strings.LastIndex(ent, "."); j >= 0 {
			ent = ent[j+1:]
		}
	}
	return fmt.Sprintf("entity %q has no value %q in state %q. it has: %s", ent, v, st, strings.Join(it.enum[:len(it.enum)-1], ", "))
}

// assume から来る、テストケースの事前条件の文。`state is 値 implies 条件` の形で、経路が読んだ state の値（ピン）が
// 左を満たすものの、右の条件。右に出る項目が、見ている範囲で準備できる項目（テストデータの列と同じ線引き）のときだけ。
// state を含まない assume は出さない（どのテストケースでも同じ関係なので、テストデータの値が満たしていればよい）。読むだけ。
func (m *Model) assumeCondTexts(p *keptPath, written map[*syntax.State]bool) []condText {
	vl := m.vals
	if vl == nil || len(vl.stateOf)+len(vl.relAssumeOf)+len(vl.givenScope) == 0 {
		return nil
	}
	pins := m.statePins(nil, p)
	if len(pins) == 0 {
		return nil
	}
	// 前の手順が書いた state の項目
	byWrite := map[int32]bool{}
	for st := range written {
		if id, ok := vl.stateOf[st]; ok {
			byWrite[id] = true
		}
	}
	pinOf := func(item int32) (uint64, bool) {
		if byWrite[item] {
			return 0, false
		}
		for _, pn := range pins {
			if pn.item == item {
				return pn.set, true
			}
		}
		return 0, false
	}
	// 左が、state のテスト条件だけの and で、全部がピンで成り立つか
	var holds func(x *vExpr) bool
	holds = func(x *vExpr) bool {
		switch x.kind {
		case exAnd:
			return holds(x.a) && holds(x.b)
		case exEnum:
			if x.l.item < 0 || vl.items[x.l.item].src != srcState {
				return false
			}
			set, ok := pinOf(x.l.item)
			return ok && set&^x.set == 0
		}
		return false
	}
	var calls map[[2]string]bool
	var near map[int32]bool
	var out []condText
	w := &condWriter{vl: vl}
	// state を書いた assume は、トップレベルにだけ書ける
	for _, b := range []*vBlock{vl.top} {
		for _, x := range b.assumes {
			if x == nil || x.kind != exImplies || !holds(x.a) {
				continue
			}
			if near == nil {
				calls = m.outgoingCalls()
				near = m.nearItems(calls)
			}
			ok := true
			walkOperands(vl, x.b, func(o vOperand) {
				if o.item < 0 {
					return
				}
				it := &vl.items[o.item]
				root := o.item
				if it.parent >= 0 {
					root = it.parent
				}
				if !near[root] || !m.providable(&vl.items[root], calls) {
					ok = false
				}
			})
			if !ok {
				continue
			}
			step := w.hasBy(x.b)
			t := condText{text: existSubjects(w.sentence(x.b, step), p), step: step, reads: vl.readsOf(x.b)}
			dup := false
			for _, c := range out {
				dup = dup || c.same(t)
			}
			if !dup {
				out = append(out, t)
			}
		}
	}
	return out
}

// state の値（ピン）で左が成り立つ `state is 値 implies 条件` の、右の条件が読む項目（一覧の中の項目は、一覧の番号）。
func (vl *valueLayer) pinnedAssumeItems(pins []vPin) []int32 {
	if vl.top == nil || len(pins) == 0 {
		return nil
	}
	var holds func(x *vExpr) bool
	holds = func(x *vExpr) bool {
		switch x.kind {
		case exAnd:
			return holds(x.a) && holds(x.b)
		case exEnum:
			if x.l.item < 0 || vl.items[x.l.item].src != srcState {
				return false
			}
			for _, pn := range pins {
				if pn.item == x.l.item {
					return pn.set&^x.set == 0
				}
			}
		}
		return false
	}
	var out []int32
	for _, x := range vl.top.assumes {
		if x == nil || x.kind != exImplies || !holds(x.a) {
			continue
		}
		for _, it := range vl.readsOf(x.b) {
			out = appendUnique(out, it)
		}
	}
	return out
}

// 経路が同じレコードと読んだ2つの given の、項目どうしが同じ値であることのピン。
func (m *Model) samePins(p *keptPath) []vPin {
	vl := m.vals
	if len(vl.samePair) == 0 {
		return nil
	}
	var out []vPin
	// 経路が同じレコードにした given の組（同じ種類の given が2つあるとき）。条件の文で読まなくても、値は同じ
	rep := func(name string) string {
		if r, ok := p.same[name]; ok {
			return r
		}
		return name
	}
	if len(p.same) > 0 {
		for k := range vl.samePair {
			if rep(vl.items[k[0]].qual) == rep(vl.items[k[1]].qual) {
				out = append(out, vPin{item: k[0], other: k[1], pair: true})
			}
		}
		slices.SortFunc(out, func(a, b vPin) int { return cmp.Or(cmp.Compare(a.item, b.item), cmp.Compare(a.other, b.other)) })
	}
	for _, ev := range p.trace {
		if ev.rel().same[0] == "" {
			continue
		}
		for i := range vl.items {
			a := int32(i)
			if vl.items[a].qual != ev.rel().same[0] {
				continue
			}
			b, ok := vl.qualOf[qualKey{vl.items[a].base, ev.rel().same[1]}]
			if !ok {
				continue
			}
			pin := vPin{item: min(a, b), other: max(a, b), pair: true}
			if vl.samePair[[2]int32{pin.item, pin.other}] != nil && !slices.Contains(out, pin) {
				out = append(out, pin)
			}
		}
	}
	return out
}

// 経路が読んだ state の値の全部を固める葉（pinNode と違い、assume に出るかで選ばない）。after の条件に書いた state を、
// 経路が読んだ値で決めるのに使う（2026-12-30）。
func (vl *valueLayer) allPins(pins []vPin) *fNode {
	var parts []*fNode
	for _, p := range pins {
		if p.node != nil {
			parts = append(parts, p.node)
			continue
		}
		if p.pair {
			parts = append(parts, vl.samePair[[2]int32{p.item, p.other}])
			continue
		}
		if p.change != 0 {
			if p.change > 0 && !p.solveBefore {
				if n := vl.memberNode[memberKey{p.item, p.member, false}]; n != nil {
					parts = append(parts, n)
				}
				parts = append(parts, vl.sizeNode[sizeKey{p.item, 1, 0}])
			}
			continue
		}
		if p.added != "" {
			if n := vl.allOrAdded(p); n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.at != 0 {
			if n := vl.memberAt[memberAtKey{p.item, p.member, p.at}]; n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.member != "" {
			if n := vl.memberNode[memberKey{p.item, p.member, p.memberAll}]; n != nil {
				parts = append(parts, n)
			}
			continue
		}
		if p.size != 0 {
			parts = append(parts, vl.sizeNode[sizeKey{p.item, p.size, p.delta}])
			continue
		}
		if p.eq {
			parts = append(parts, vl.eqNode[p.item])
			continue
		}
		parts = append(parts, leaf(lit{kind: lEnum, x: vref{item: p.item}, set: p.set}))
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// 式 fs に出る state の項目を、隠れた値を除いた値に固める葉。after の行どうしの重なりと漏れは、その after に着く経路が
// state を読む値で解く（2026-12-30）。読まない経路（隠れた値）を、覆うべき組に数えない。
func stateRead(items []vItem, fs ...*fNode) *fNode {
	seen := map[int32]bool{}
	var parts []*fNode
	for _, f := range fs {
		for _, it := range nodeItems(f, nil) {
			if seen[it] || items[it].src != srcState {
				continue
			}
			seen[it] = true
			set := uint64(1)<<uint(len(items[it].enum)-1) - 1
			parts = append(parts, leaf(lit{kind: lEnum, x: vref{item: it}, set: set}))
		}
	}
	if len(parts) == 0 {
		return nil
	}
	return fAndOf(parts...)
}

// 経路の「any 端」「none 端」などの条件が決めた、集合の件数と中身のピンと、呼び出しより前の変化のピン。条件は変える前の
// 集合について言うので、件数は変化の分をずらす。
func (m *Model) sizePins(sq *sequence, p *keptPath) []vPin {
	vl := m.vals
	var out []vPin
	// 集合が無ければ、件数のピンは無い
	if len(vl.collOf) == 0 {
		return nil
	}
	add := func(pin vPin) {
		if !slices.Contains(out, pin) {
			out = append(out, pin)
		}
	}
	var reads collPath
	if sq != nil {
		reads = m.collReads(sq, p)
	}
	changes := reads.changes
	delta := map[int32]int8{}
	// 集合に入る1件の given: 集合にはそのレコードがあり、件数は入るレコードの数より少なくない。delete したレコードは、
	// 消したあとの集合を解くなら、無い
	removed := func(id int32, record string) bool {
		return !reads.solveBefore[id] && slices.ContainsFunc(changes, func(c collChange) bool { return c.item == id && !c.add && c.member == record })
	}
	members := map[int32][]string{}
	condMembers := map[*syntax.Given][]string{}
	for _, ev := range p.trace {
		for _, x := range ev.rel().members {
			id, ok := vl.collOf[x.set.Name]
			// 値の項目の条件がある集合は、レコードが条件を満たすときだけ、集合にある
			if ok && x.in && vl.setConds[x.set] != nil {
				if n := vl.memberIf[memberIfKey{x.set, x.record}]; n != nil && !recordAbsent(p, x.record, len(p.trace)) {
					add(vPin{node: n, hidden: true, readOnly: true})
					for _, other := range condMembers[x.set] {
						if same, _ := sameGiven(p.trace, other, x.record); same {
							continue
						}
						if n := vl.memberIfPair[memberIfPairKey{x.set, min(other, x.record), max(other, x.record)}]; n != nil {
							add(vPin{node: n, hidden: true, readOnly: true})
						}
					}
					if !slices.Contains(condMembers[x.set], x.record) {
						condMembers[x.set] = append(condMembers[x.set], x.record)
					}
				}
				continue
			}
			if !ok || !x.in || recordAbsent(p, x.record, len(p.trace)) && !removed(id, x.record) || removed(id, x.record) {
				continue
			}
			same := func(n string) bool { same, _ := sameGiven(p.trace, n, x.record); return same }
			if !slices.ContainsFunc(members[id], same) {
				members[id] = append(members[id], x.record)
			}
		}
	}
	// 関連端の集合は、経路の記録でなく、given と経路の条件で決まる
	for _, path := range sortedKeys(vl.collOf) {
		id := vl.collOf[path]
		rm := m.relationMembers(sq, p, path)
		if len(rm) == 0 || !m.pathReadsSet(sq, p, path) {
			continue
		}
		for _, x := range rm {
			if x.in && !removed(id, x.record) && !slices.Contains(members[id], x.record) {
				members[id] = append(members[id], x.record)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(members)) {
		names := members[id]
		add(vPin{item: id, size: 1, delta: int8(min(len(names), maxChanges+2)) - 1})
		// 1件なら、どれかの要素。2件以上は、同じ要素が2件分を満たさないように、番号ごとに別の要素にする
		for i, name := range names[:min(len(names), maxCopies)] {
			pin := vPin{item: id, member: name}
			if len(names) > 1 {
				pin.at = int16(i + 1)
			}
			add(pin)
		}
	}
	for _, c := range changes {
		pin := vPin{item: c.item, member: c.member, change: -1, solveBefore: reads.solveBefore[c.item]}
		if c.add {
			pin.change = 1
			delta[c.item]++
		} else {
			delta[c.item]--
		}
		add(pin)
	}
	// 変える前の集合を解くなら、件数と中身の条件は、ずらさない
	for id := range reads.solveBefore {
		delta[id] = 0
	}
	// 足したあとの集合は、足した件数より少なくない
	for _, c := range changes {
		if n := delta[c.item]; n > 0 {
			add(vPin{item: c.item, size: 1, delta: n - 1})
		}
	}
	// 経路が通った、集合を受け取る given についての条件。any は1件以上、none は0件。all は、0件でも成り立つ
	for i, ev := range p.trace {
		a := ev.rel().set
		if a == nil {
			continue
		}
		if id, ok := vl.collOf[a.Path[0]]; ok {
			// このあとで delete するレコードがあれば、ここでの件数は、解く件数より多い。ピンは足さない
			if !reads.solveBefore[id] && slices.ContainsFunc(p.trace[i:], func(ev traceEvent) bool {
				return ev.rel().record != "" && slices.ContainsFunc(ev.rel().from, func(g *syntax.Given) bool { return g.Name == a.Path[0] })
			}) {
				continue
			}
			switch a.Quant {
			case "any":
				add(vPin{item: id, size: 1})
			case "none":
				add(vPin{item: id, size: -1})
			}
		}
	}
	for _, ev := range p.trace {
		id, ok := vl.collOf[ev.rel().sized]
		if !ok {
			continue
		}
		removed := slices.ContainsFunc(changes, func(c collChange) bool { return c.item == id && !c.add && c.member == ev.rel().member })
		switch {
		case ev.rel().memberAll:
		case !ev.rel().nonEmpty:
			if delta[id] < 0 {
				continue
			}
			add(vPin{item: id, size: -1, delta: delta[id]})
		case 1+delta[id] >= 1:
			add(vPin{item: id, size: 1, delta: delta[id]})
		}
		if ev.rel().memberAll {
			// 集合の全部が1つのレコードなら、変える前の件数は1以下
			if n := 1 + delta[id]; n >= 0 {
				add(vPin{item: id, size: -1, delta: n})
			}
		}
		if ev.rel().member != "" && !removed {
			pin := vPin{item: id, member: ev.rel().member, memberAll: ev.rel().memberAll}
			if ev.rel().memberAll {
				var names []string
				for _, c := range changes {
					if c.item == id && c.add && !reads.solveBefore[id] {
						names = append(names, c.member)
					}
				}
				pin.added, pin.delta = strings.Join(names, "\x00"), delta[id]
			}
			add(pin)
		}
	}
	return out
}
