package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/view"
)

// テスト設計仕様書（種類 test-design）。操作ごとに、同値分割と境界値分析の表を出す。
//
// 同値パーティションは、値の条件の行から作る。成功で終わるテストケースが通る行き先の条件は、and で分けて、
// 1つずつ有効同値パーティションにする。誤りで終わるテストケースだけが通る行き先の条件は、分けずに1つの
// 無効同値パーティションにする（and の片方だけでは、その誤りにならない）。名前は、条件に出る項目の名前。
// 有効と無効の組は、同じ名前で並ぶ。並びは、操作が確かめる順（テストケースの経路の分岐の順）。
//
// 境界値分析は、2値。同値パーティションの組ごとに、テストデータの境界の行から、有効の側と無効の側の
// 境界値を1つずつ取る。入れる値の範囲の端は、範囲の外を無効同値パーティションにした組の境界。
//
// -system を付けたときだけ出す（同値分割は、操作を受ける system の側で決まる）。

const designIntro = "操作ごとに、値のテスト条件を、同値分割と境界値分析で示す。テストケースはシナリオテスト仕様書に、具体的な値はテストデータにある。境界値分析の「テストデータ」の列は、境界値を持つテストデータの行（テストデータの「行」の列の値）"

func (m *Model) testDesignDoc() view.Doc {
	d, _ := m.testDesignDocOf(nil)
	return d
}

// group の usecase だけのテスト設計仕様書。g が nil なら、全部の usecase。同値パーティションの数も返す。
func (m *Model) testDesignDocOf(g *Group) (view.Doc, int) {
	kind, _ := m.testsKind()
	d := view.Doc{
		ID:      "test-design",
		Title:   "テスト設計仕様書（" + kind + "）",
		Intro:   []string{designIntro},
		Readers: "テストを設計する人、仕様を確かめる人",
		Purpose: "値の境界で、どちらの結果になるかを、要件と見比べて確かめる。テストケースが、どの同値パーティションと境界値を確かめるかを見る",
	}
	if m.vals == nil || m.scope == nil {
		return d, 0
	}
	secs := m.valueRows(g)
	rw := newRowWriter(m.vals)
	calls := m.outgoingCalls()
	near := m.nearItems(calls)
	group := map[string]int{}
	total := 0
	for _, s := range secs {
		var sq *sequence
		for i := range m.seqs {
			if m.seqs[i].from == s.from {
				sq = &m.seqs[i]
				break
			}
		}
		if sq == nil {
			continue
		}
		// テストデータに行の無い節（見ている範囲で用意する値が無い）は、出さない
		ids := map[[2]int]string{}
		if _, tbl := m.valueTable(s, rw, calls, near, ids); tbl == nil || len(tbl.Rows) == 0 {
			continue
		}
		parts := m.equivPartitions(s, calls, near)
		if len(parts) == 0 {
			continue
		}
		total += len(parts)
		blocks := []view.Block{{Title: "同値分割", Table: partitionTable(parts)}}
		if bt := m.boundaryTable(s, parts, rw, ids); len(bt.Rows) > 0 {
			blocks = append(blocks, view.Block{Title: "境界値分析", Table: bt})
		}
		u := sq.usecase
		i, ok := group[u.Name]
		if !ok {
			i = len(d.Blocks)
			group[u.Name] = i
			d.Blocks = append(d.Blocks, view.Block{Title: u.Name})
		}
		if s.from.HasBlock {
			d.Blocks[i].Sub = append(d.Blocks[i].Sub, view.Block{Title: "操作: " + sq.trigger, Sub: blocks})
			continue
		}
		d.Blocks[i].Sub = blocks
	}
	return d, total
}

// 同値パーティション1つ。
type vPartition struct {
	valid  bool
	key    string  // 名前の元の項目の集まり（組を見つける鍵）
	name   string  // 項目の名前を「と」でつないだもの
	items  []vref  // 名前の元の項目（出てくる順）
	text   string  // 条件の文
	expect string  // 期待結果
	rng    int32   // 範囲の組なら、その項目。ほかは -1
	skip   *string // テストしない理由（範囲の外）
}

func (p *vPartition) label() string {
	if p.valid {
		return "有効: " + p.name
	}
	if p.skip != nil {
		return "無効: " + p.name + "（テストしない）"
	}
	return "無効: " + p.name
}

// 節の同値パーティション。並びは、操作が確かめる順で、組（同じ名前）ごとに有効、無効。
func (m *Model) equivPartitions(s vSectionRows, calls map[[2]string]bool, near map[int32]bool) []vPartition {
	vl := m.vals
	w := &condWriter{vl: vl}
	var order []int32
	seenPt := map[int32]bool{}
	for _, c := range s.cases {
		for _, h := range c.hits {
			if !seenPt[h.point] {
				seenPt[h.point] = true
				order = append(order, h.point)
			}
		}
	}
	// 行き先を通るテストケース。成功で終わるものがあれば有効、誤りで終わるものだけなら無効
	through := func(p, d int32) (succ, fail int) {
		succ, fail = -1, -1
		for ci, c := range s.cases {
			for _, h := range c.hits {
				if h.point == p && h.dests&(1<<uint(d)) != 0 {
					if c.succ && succ < 0 {
						succ = ci
					}
					if !c.succ && fail < 0 {
						fail = ci
					}
				}
			}
		}
		return succ, fail
	}
	var list []vPartition
	seen := map[string]bool{}
	// 見ている範囲で用意できる項目だけの条件（テストデータの列と同じ線引き）
	inScope := func(p vPartition) bool {
		for _, r := range p.items {
			i := r.item
			if pa := vl.items[i].parent; pa >= 0 {
				i = pa
			}
			if !near[i] || !m.providable(&vl.items[i], calls) {
				return false
			}
		}
		return true
	}
	add := func(p vPartition) {
		k := p.text + "\x00" + p.expect
		if p.key == "" || seen[k] || !inScope(p) {
			return
		}
		seen[k] = true
		list = append(list, p)
	}
	for _, pi := range order {
		pt := vl.points[pi]
		// 全部の行き先が有効で、期待結果も同じ分岐点は、値で振る舞いが分かれない（どの値でも同じ結果）。表に出さない
		same, exp := true, "\x00"
		for _, r := range pt.rows {
			if r.expr == nil || r.bad {
				continue
			}
			succ, fail := through(pi, r.dest)
			switch {
			case succ < 0 && fail >= 0:
				same = false
			case succ >= 0 && exp == "\x00":
				exp = s.cases[succ].expect
			case succ >= 0 && exp != s.cases[succ].expect:
				same = false
			}
		}
		if same {
			continue
		}
		for _, r := range pt.rows {
			if r.expr == nil || r.bad {
				continue
			}
			succ, fail := through(pi, r.dest)
			switch {
			case succ >= 0:
				for _, x := range conjuncts(r.expr) {
					p := m.partitionOf(w, x)
					p.valid, p.expect = true, s.cases[succ].expect
					add(p)
				}
			case fail >= 0:
				p := m.partitionOf(w, r.expr)
				p.expect = s.cases[fail].expect
				add(p)
			}
		}
	}
	// 入れる値の範囲の外を、テストしないと書いた項目
	succExpect := ""
	for _, c := range s.cases {
		if c.succ {
			succExpect = c.expect
			break
		}
	}
	for _, i := range m.sectionInputs(s) {
		it := &vl.items[i]
		var under, over *string
		for _, u := range it.untested {
			reason := u.Reason
			switch u.Aspect {
			case "under":
				under = &reason
			case "over":
				over = &reason
			}
		}
		if under == nil && over == nil || it.low == nil && it.high == nil {
			continue
		}
		name := it.name
		key := refKey([]vref{{item: i}})
		valid := vPartition{valid: true, key: key + "\x00範囲", name: name, items: []vref{{item: i}}, rng: i,
			text: name + "が" + endWord(vl, it.low) + "から" + endWord(vl, it.high) + "まで", expect: succExpect}
		list = append(list, valid)
		var outs []string
		reason := ""
		if under != nil && it.low != nil {
			outs = append(outs, endWord(vl, it.low)+"より小さい")
			reason = *under
		}
		if over != nil && it.high != nil {
			outs = append(outs, endWord(vl, it.high)+"より大きい")
			if reason == "" {
				reason = *over
			}
		}
		if len(outs) > 0 {
			outs[0] = name + "が" + outs[0]
		}
		if len(outs) == 0 {
			continue
		}
		inv := vPartition{key: valid.key, name: name, items: valid.items, rng: i, text: strings.Join(outs, "か、"),
			expect: "テストしない: " + reason, skip: &reason}
		list = append(list, inv)
	}
	return groupPartitions(list)
}

// 組（同じ鍵）ごとに、最初に出てきた順で並べ、組の中は有効を先にする。
func groupPartitions(list []vPartition) []vPartition {
	first := map[string]int{}
	for i, p := range list {
		if _, ok := first[p.key]; !ok {
			first[p.key] = i
		}
	}
	sort.SliceStable(list, func(a, b int) bool {
		fa, fb := first[list[a].key], first[list[b].key]
		if fa != fb {
			return fa < fb
		}
		return list[a].valid && !list[b].valid
	})
	return list
}

// 条件1つの同値パーティション（有効か無効かと、期待結果は、呼び出し元が決める）。
func (m *Model) partitionOf(w *condWriter, x *vExpr) vPartition {
	var refs []vref
	walkOperands(m.vals, x, func(o vOperand) {
		if o.item < 0 {
			return
		}
		r := vref{item: o.item, count: o.count}
		for _, e := range refs {
			if e == r {
				return
			}
		}
		refs = append(refs, r)
	})
	return vPartition{key: refKey(refs), name: m.refsName(refs), items: refs, text: w.sentence(x, false), rng: -1}
}

// 項目の集まりの鍵（並びに依らない）。
func refKey(refs []vref) string {
	var ks []string
	for _, r := range refs {
		k := string(rune(r.item + 1))
		if r.count {
			k += "#"
		}
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, ",")
}

// 項目の名前を「と」でつなぐ。一覧の中の項目は「明細の数」、件数は「明細の件数」。
func (m *Model) refsName(refs []vref) string {
	var ns []string
	for _, r := range refs {
		n := strings.ReplaceAll(m.vals.items[r.item].name, ".", "の")
		if r.count {
			n += "の件数"
		}
		ns = append(ns, n)
	}
	return strings.Join(ns, "と")
}

// 範囲の端の語（定数か、項目の名前）。
func endWord(vl *valueLayer, o *vOperand) string {
	if o == nil {
		return ""
	}
	if o.item >= 0 && len(o.terms) == 0 {
		return vl.items[o.item].name
	}
	return o.lit
}

// 節の行が読む、入れる値（by）の項目。一覧の中の項目は除く。
func (m *Model) sectionInputs(s vSectionRows) []int32 {
	vl := m.vals
	read := map[int32]bool{}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, i := range r.reads {
				it := &vl.items[i]
				if it.src == srcBy && it.parent < 0 && it.aux == 0 {
					read[i] = true
				}
			}
		}
	}
	return sortedIDs(read)
}

func partitionTable(parts []vPartition) *view.Table {
	t := &view.Table{Columns: []string{"同値パーティション", "条件", "期待結果"}}
	for i := range parts {
		p := &parts[i]
		t.Rows = append(t.Rows, []string{p.label(), p.text, p.expect})
	}
	return t
}

// 境界値の1つ（テストデータの行の、1つの元）。
type vBoundVal struct {
	text string
	id   string
}

// 境界値分析の表。組ごとに1行（範囲の組は、下の端と上の端で2行）。
func (m *Model) boundaryTable(s vSectionRows, parts []vPartition, rw *rowWriter, ids map[[2]int]string) *view.Table {
	vl := m.vals
	t := &view.Table{Columns: []string{"境界", "境界値", "同値パーティション", "境界値", "同値パーティション", "テストデータ"}}
	// 行を、テストケースの順、記号の順に並べる
	type ref struct{ g, i int }
	var refs []ref
	for gi, bo := range s.blocks {
		for i := range bo.rows {
			refs = append(refs, ref{gi, i})
		}
	}
	sort.SliceStable(refs, func(a, b int) bool {
		x, y := s.blocks[refs[a].g].rows[refs[a].i], s.blocks[refs[b].g].rows[refs[b].i]
		if x.tcase != y.tcase {
			return x.tcase < y.tcase
		}
		return x.sub < y.sub
	})
	// 比べる式の点の境界値。鍵が同じで、有効の側（成功で終わるテストケース）か無効の側か
	atomVal := func(p *vPartition) (vBoundVal, bool) {
		key := p.key
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.aim != aimBound || r.model == nil || s.cases[r.tcase].succ != p.valid || s.cases[r.tcase].expect != p.expect {
				continue
			}
			for _, c := range r.cites {
				if c.kind != citeAtom || c.atom.text != "" {
					continue
				}
				if m.litKey(c.atom.l) != key {
					continue
				}
				return vBoundVal{text: rw.atomSentence(c.atom, c.atom.l.c-c.shift), id: ids[[2]int{rf.g, rf.i}]}, true
			}
		}
		return vBoundVal{}, false
	}
	// 範囲の端の境界値
	endVal := func(item int32, end string) (vBoundVal, bool) {
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.model == nil {
				continue
			}
			for _, c := range r.cites {
				if c.kind == citeEnd && c.item == item && c.end == end {
					text := rw.atomSentence(c.atom, c.atom.l.c)
					if end == "under" || end == "over" {
						text = rw.outsideSentence(r, c)
					}
					return vBoundVal{text: text, id: ids[[2]int{rf.g, rf.i}]}, true
				}
			}
		}
		return vBoundVal{}, false
	}
	idOf := func(v vBoundVal, ok bool) string {
		if !ok || v.id == "" {
			return "-"
		}
		return v.id
	}
	textOf := func(v vBoundVal, ok bool) string {
		if !ok {
			return "-"
		}
		return v.text
	}
	// 同じ鍵の、隣り合う2つの同値パーティションのあいだが、1つの境界
	for i := 0; i+1 < len(parts); i++ {
		p, inv := &parts[i], &parts[i+1]
		if p.key != inv.key {
			continue
		}
		if p.rng >= 0 {
			it := &vl.items[p.rng]
			for _, side := range []struct{ end, out, title string }{{"min", "under", "の下限"}, {"max", "over", "の上限"}} {
				v, ok := endVal(p.rng, side.end)
				if !ok {
					continue
				}
				o, ook := endVal(p.rng, side.out)
				if !ook && inv.skip != nil {
					o, ook = vBoundVal{text: outsideText(vl, it, side.out)}, true
				}
				t.Rows = append(t.Rows, []string{p.name + side.title, textOf(v, ok), p.label(), textOf(o, ook), inv.label(), idOf(v, ok) + "、" + idOf(o, ook)})
			}
			continue
		}
		v, ok := atomVal(p)
		o, ook := atomVal(inv)
		if !ok && !ook {
			continue
		}
		t.Rows = append(t.Rows, []string{p.name, textOf(v, ok), p.label(), textOf(o, ook), inv.label(), idOf(v, ok) + "、" + idOf(o, ook)})
	}
	return t
}

// 葉の項目の集まりの鍵。補助の項目は、たどれる元の項目。
func (m *Model) litKey(l lit) string {
	var refs []vref
	addRef := func(r vref) {
		if r.item < 0 {
			return
		}
		if m.vals.items[r.item].aux > 0 {
			for _, o := range l.ops {
				refs = appendRef(refs, vref{item: o})
			}
			return
		}
		refs = appendRef(refs, r)
	}
	addRef(l.x)
	addRef(l.y)
	return refKey(refs)
}

func appendRef(refs []vref, r vref) []vref {
	for _, e := range refs {
		if e == r {
			return refs
		}
	}
	return append(refs, r)
}

// 範囲の1つ外の値の文（テストしないので、テストデータに行が無いとき）。
func outsideText(vl *valueLayer, it *vItem, out string) string {
	end := it.low
	if out == "over" {
		end = it.high
	}
	if end == nil {
		return "-"
	}
	if end.item >= 0 && len(end.terms) == 0 {
		if out == "over" {
			return it.name + "が、" + vl.items[end.item].name + "より1大きい"
		}
		return it.name + "が、" + vl.items[end.item].name + "より1小さい"
	}
	if v, msg := parseConst(end.lit, it.kind, it.unit); msg == "" {
		if out == "over" {
			return it.name + "が" + formatValue(it, v+1)
		}
		return it.name + "が" + formatValue(it, v-1)
	}
	return "-"
}

// テストケースの手順1の期待結果の文（番号を除く）。
func firstExpect(cells []string) string {
	if len(cells) < 2 {
		return ""
	}
	e := strings.Split(cells[1], rowSep)[0]
	e = strings.Split(e, "\n")[0]
	if i := strings.Index(e, ". "); i > 0 && strings.Trim(e[:i], "0123456789") == "" {
		e = e[i+2:]
	}
	return e
}
