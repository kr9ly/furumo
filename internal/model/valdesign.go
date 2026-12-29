package model

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// テスト設計仕様書（種類 test-design）。操作ごとに、同値分割と境界値分析の表を出す。
//
// 同値パーティションは、テスト条件の行から作る。成功で終わるテストケースが通る分岐先の条件は、and で分けて、
// 1つずつ有効同値パーティションにする。誤りで終わるテストケースだけが通る分岐先の条件は、分けずに1つの
// 無効同値パーティションにする（and の片方だけでは、その誤りにならない）。名前は、条件に出る項目の名前。
// 有効と無効の組は、同じ名前で並ぶ。並びは、操作が確かめる順（テストケースの経路の分岐の順）。
//
// 境界値分析は、2値。同値パーティションの組ごとに、テストデータの境界の行から、有効の側と無効の側の
// 境界値を1つずつ取る。入れる値の範囲の端は、範囲の外を無効同値パーティションにした組の境界。
//
// -system を付けたときだけ出す（同値分割は、操作を受ける system の側で決まる）。

const designIntro = "操作ごとに、テスト条件を、同値分割、境界値分析、デシジョンテーブルで示す。テストケースはシナリオテスト仕様書に、具体的な値はテストデータにある。期待結果の列には、その条件で分かれる結果を書く。ほかの条件で決まる結果は書かない。境界値分析の「テストデータID」の列は、境界値を持つテストデータのID。境界値分析の「同値パーティション」の列は、同じ節の同値分割の表のID"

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
		// テストデータに行の無い節（見ている範囲で準備する値が無い）は、出さない。値の探索が上限で止まった節は、消さずに言う
		ids := map[[2]int]string{}
		unsolved := s.unsolvedNums()
		_, tbl := m.valueTable(s, rw, calls, near, ids)
		var parts []vPartition
		var order, skipped []int32
		if tbl != nil && len(tbl.Rows) > 0 {
			parts, order, skipped = m.equivPartitions(s, calls, near)
		}
		// データソースの一部がテスト対象でないので、準備できない項目（テストデータと同じ文）
		var notes []string
		for _, u := range m.unprepared(s, near) {
			notes = append(notes, u.text)
		}
		var blocks []view.Block
		if len(parts) == 0 {
			if len(unsolved) == 0 && len(notes) == 0 {
				continue
			}
			if len(unsolved) > 0 {
				blocks = append(blocks, view.Block{Text: []string{unsolvedText(unsolved, false)}})
			}
		}
		total += len(parts)
		if len(parts) > 0 {
			if pre := m.designPreconds(s, parts); len(pre) > 0 {
				blocks = append(blocks, view.Block{Text: []string{"事前条件: " + strings.Join(pre, "。")}})
			}
			blocks = m.designBlocks(blocks, s, parts, order, rw, ids)
			if t := unsolvedText(unsolved, true); t != "" {
				blocks = append(blocks, view.Block{Text: []string{t}})
			}
		}
		if len(notes) > 0 {
			blocks = append(blocks, view.Block{Text: notes})
		}
		if len(skipped) > 0 && len(blocks) > 0 {
			blocks = append(blocks, sameResultBlock(m.vals, skipped))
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
	// 範囲の上の外をテストしない理由が、下の外の理由（skip）と違うとき、その理由。同じか、下の外が無ければ nil
	skipOver *string
	// 条件の行の分岐点と分岐先、期待結果を取ったテストケース。範囲の組は point が -1
	point, dest int32
	tcase       int
	// 節の中の同値パーティションのID（「EP1」）。節ごとに1から。境界値分析の表と coverage の報告は、IDで指す
	id string
	// テストしない理由の文（範囲の外の無効同値パーティション）。下と上で理由が違えば、側ごとに書く
	skipText string
	// 事後条件。期待結果が同じで事後条件だけが違う分岐点の、有効同値パーティションだけが持つ（表の期待結果に添える）
	post string
	// 条件の式。範囲の組は nil
	expr *vExpr
}

// 表の期待結果の列の文。テストしない同値パーティションは「-」（理由は、テスト対象外の理由の列）。
func (p *vPartition) expectText() string {
	if p.skip != nil {
		return "-"
	}
	return p.expect
}

// 表の事後条件の列の文（テスト仕様書の事後条件の文）。持たなければ「-」。
func (p *vPartition) postText() string {
	if p.post == "" {
		return "-"
	}
	return strings.Join(strings.Split(p.post, "\n"), "。")
}

// coverage の報告で同値パーティションを指す文（「EP8 "変更後の数量が0以下か、カートの上限数より大きい"」）。
func (p *vPartition) coverName() string {
	return fmt.Sprintf("%s %q", p.id, p.text)
}

// 表の区分の列の文。
func (p *vPartition) kindText() string {
	if p.valid {
		return "有効"
	}
	return "無効"
}

// 節の同値パーティション。並びは、操作が確かめる順で、組（同じ名前）ごとに有効、無効。
// 3つ目の戻り値は、全部の分岐先で期待結果と事後条件が同じなので出さなかった判断の分岐点（見ている範囲で準備できる項目の
// 条件を持つものだけ。テスト設計仕様書の表の下と coverage で知らせる）。
func (m *Model) equivPartitions(s vSectionRows, calls map[[2]string]bool, near map[int32]bool) ([]vPartition, []int32, []int32) {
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
	// 分岐先を通るテストケース。成功で終わるものがあれば有効、誤りで終わるものだけなら無効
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
	var skipped []int32
	seen := map[string]bool{}
	// 見ている範囲で準備できる項目だけの条件（テストデータの列と同じ線引き）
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
	// 同じ操作の中で after が変えた値を読む判断の条件は、テスト条件の文と同じに、どの呼び出しのあとかを添える
	afterText := func(pi int32, ci int, x *vExpr, text string) string {
		for _, h := range s.cases[ci].hits {
			if h.point == pi && h.sub != 0 {
				texts, _ := vl.labelAfterTexts([]condText{{text: text, reads: vl.readsOf(x)}}, vl.subs.at(h.sub))
				return texts[0].text
			}
		}
		return text
	}
	// 分岐先 d を通る成功のテストケースの、期待結果の集合と、期待結果と事後条件の組の集合。どちらも並べ替えてつないだ鍵で返す
	// （集合として比べる。テストケースの順に依らない。2026-12-29）
	succSets := func(pi, d int32) (exps, pairs string) {
		es, ps := map[string]bool{}, map[string]bool{}
		for _, c := range s.cases {
			if !c.succ {
				continue
			}
			for _, h := range c.hits {
				if h.point == pi && h.dests&(1<<uint(d)) != 0 {
					e := c.expectOf(pi)
					es[e] = true
					ps[e+"\x01"+c.postOf(pi)] = true
					break
				}
			}
		}
		return setKey(es), setKey(ps)
	}
	for _, pi := range order {
		pt := vl.points[pi]
		// 全部の分岐先が有効で、期待結果も同じ分岐点は、値で振る舞いが分かれない（どの値でも同じ結果）。表に出さない
		// 期待結果が同じで事後条件だけが違う分岐点は、出す。同値パーティションの期待結果に、事後条件を添えて、違いを読めるようにする
		// 分岐先ごとに、通るテストケースの期待結果と事後条件の集合で比べる（2026-12-29。前は、分岐先を通る最初の1件だけを比べた）
		same, byPost := true, false
		var firstExp, firstPair string
		seenFirst := false
		withCases := map[int32]bool{} // テストケースが通る有効の分岐先（条件の行でなく、分岐先で数える）
		for _, r := range pt.rows {
			if r.expr == nil || r.bad {
				continue
			}
			succ, fail := through(pi, r.dest)
			if succ < 0 {
				if fail >= 0 {
					same = false
				}
				continue
			}
			if withCases[r.dest] {
				continue
			}
			withCases[r.dest] = true
			es, ps := succSets(pi, r.dest)
			switch {
			case !seenFirst:
				firstExp, firstPair, seenFirst = es, ps, true
			case es != firstExp:
				same = false
			case ps != firstPair:
				// 期待結果の集合が同じで、期待結果と事後条件の組が違う
				same, byPost = false, true
			}
		}
		if same {
			// 知らせるのは、テストケースが通る分岐先が2つ以上あるときだけ（1つだけなら、違いを比べていない）
			if pt.state == nil && len(withCases) >= 2 && m.condsInScope(pt, calls, near) {
				skipped = append(skipped, pi)
			}
			continue
		}
		validExp := m.destExpects(s, pi, pt)
		for _, r := range pt.rows {
			if r.expr == nil || r.bad {
				continue
			}
			succ, fail := through(pi, r.dest)
			switch {
			case succ >= 0:
				// and で分ける。同じデータ項目の条件どうし（06:00以後で、22:00より前）は、1つの同値パーティションに戻す
				var groups [][]*vExpr
				var keys []string
				for _, x := range conjuncts(r.expr) {
					k := m.partitionOf(w, x).key
					found := false
					for gi := range groups {
						if keys[gi] == k {
							groups[gi] = append(groups[gi], x)
							found = true
						}
					}
					if !found {
						groups, keys = append(groups, []*vExpr{x}), append(keys, k)
					}
				}
				for _, g := range groups {
					x := g[0]
					for _, y := range g[1:] {
						x = &vExpr{kind: exAnd, a: x, b: y}
					}
					p := m.partitionOf(w, x)
					p.text = afterText(pi, succ, x, p.text)
					p.valid, p.expect = true, validExp[r.dest]
					if byPost {
						p.post = s.cases[succ].postOf(pi)
					}
					p.point, p.dest, p.tcase = pi, r.dest, succ
					add(p)
				}
			case fail >= 0:
				// or の1つずつが、それだけでその誤りになる。1つずつ無効同値パーティションにする
				for _, x := range disjuncts(r.expr) {
					p := m.partitionOf(w, x)
					p.text = afterText(pi, fail, x, p.text)
					p.expect = s.cases[fail].expectOf(pi)
					p.point, p.dest, p.tcase = pi, r.dest, fail
					add(p)
				}
			}
		}
	}
	// 入れる値の範囲の外を、テストしないと書いた項目
	// 成功のテストケースの期待結果が2つ以上なら、範囲の中の値の期待結果は、範囲だけでは決まらない
	succExpect := ""
	for _, c := range s.cases {
		if !c.succ {
			continue
		}
		if succExpect == "" {
			succExpect = c.expect
		} else if c.expect != succExpect {
			succExpect = undecidedByRange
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
		// 文字列の範囲は、文字数
		name, subj, unit := it.name, it.name+"が", ""
		if it.kind == vText {
			name, subj, unit = it.name+"の文字数", it.name+"の文字数が", ""
		}
		key := refKey([]vref{{item: i}})
		// 端の無い側は書かない（上の端が無ければ「1以上」）。両端があれば「1以上20以下」（2026-12-29。「から…まで」は端を含むかが
		// 文から決まらない）
		text := subj + endWord(vl, it.low) + unit + "以上" + endWord(vl, it.high) + unit + "以下"
		if it.high == nil {
			text = subj + endWord(vl, it.low) + unit + "以上"
		} else if it.low == nil {
			text = subj + endWord(vl, it.high) + unit + "以下"
		}
		// 誤りで終わるテストケースに、この項目を読み、範囲の中の値を持つ行があれば（範囲の1つ外の値の行でない）、範囲の中の値の期待結果は、
		// 範囲だけでは決まらない。範囲の1つ外の値だけで誤りになる項目（1..20 で「21以上」）は、範囲の中ならいつも成功
		expect := succExpect
		if inRangeFails(s, i) {
			expect = undecidedByRange
		}
		valid := vPartition{valid: true, key: key + "\x00範囲", name: name, items: []vref{{item: i}}, rng: i, point: -1,
			text: text, expect: expect}
		list = append(list, valid)
		var outs []string
		var reason, overReason *string
		if under != nil && it.low != nil {
			outs = append(outs, outsideWord(vl, it, it.low, false))
			reason = under
		}
		if over != nil && it.high != nil {
			outs = append(outs, outsideWord(vl, it, it.high, true))
			if reason == nil {
				reason = over
			} else {
				overReason = over
			}
		}
		if len(outs) == 0 {
			continue
		}
		expect = "テスト対象外: " + *reason
		skipText := *reason
		if overReason != nil && *overReason != *reason {
			// 下と上で理由が違えば、範囲の外の側ごとに書く
			expect = "テスト対象外。" + outs[0] + ": " + *reason + "。" + outs[1] + ": " + *overReason
			skipText = outs[0] + ": " + *reason + "。" + outs[1] + ": " + *overReason
		} else {
			overReason = nil
		}
		outs[0] = subj + outs[0]
		inv := vPartition{key: valid.key, name: name, items: valid.items, rng: i, point: -1, text: strings.Join(outs, "か、"),
			expect: expect, skip: reason, skipOver: overReason, skipText: skipText}
		list = append(list, inv)
	}
	list = groupPartitions(list)
	// IDは、節の中の並びの順。名前（データ項目）が同じ同値パーティションは、IDで見分ける
	for i := range list {
		list[i].id = fmt.Sprintf("EP%d", i+1)
	}
	return list, order, skipped
}

// 文字列の集合の鍵（並べ替えてつなぐ）。
func setKey(set map[string]bool) string {
	ks := make([]string, 0, len(set))
	for k := range set {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return strings.Join(ks, "\x00")
}

// 分岐点の条件の行が、見ている範囲で準備できる項目を読むか。
func (m *Model) condsInScope(pt *vPoint, calls map[[2]string]bool, near map[int32]bool) bool {
	vl := m.vals
	for _, r := range pt.rows {
		if r.expr == nil || r.bad {
			continue
		}
		for _, it := range vl.readsOf(r.expr) {
			if pa := vl.items[it].parent; pa >= 0 {
				it = pa
			}
			if near[it] && m.providable(&vl.items[it], calls) {
				return true
			}
		}
	}
	return false
}

// 期待結果と事後条件が同じなので同値分割に出さなかった判断の、表の下の文と箇条書き（2026-12-29）。
func sameResultBlock(vl *valueLayer, pts []int32) view.Block {
	b := view.Block{Text: []string{"次の判断は、どの分岐先でも期待結果と事後条件が同じなので、同値分割に出していない。"}}
	for _, pi := range pts {
		b.Tree = append(b.Tree, view.Branch{Label: vl.points[pi].label})
	}
	return b
}

// 分岐点 pi の、有効の分岐先ごとの期待結果の列の文（2026-12-29）。その判断の分岐先のあいだで違うものだけを書く。
// 分岐先ごとに、通るテストケースの期待結果の集合を作る（成功で終わるものが無い分岐先は、誤りで終わるものの集合。比べる相手に入れる）。
// 全部の分岐先の集合に共通する期待結果を外し、そのあと、残った期待結果の項目のうち、全部の分岐先に出る項目を外す。
// 外すと何も残らない分岐先は、その分岐先の期待結果をそのまま書く。残った期待結果が2つ以上なら、どれも1項目なら「か」で
// つなぎ、2項目以上のものがあれば欄の中の箇条書きにする。
func (m *Model) destExpects(s vSectionRows, pi int32, pt *vPoint) map[int32]string {
	sets := map[int32][][]string{}
	var dests []int32
	add := func(d int32, succ bool) {
		for _, c := range s.cases {
			if c.succ != succ {
				continue
			}
			for _, h := range c.hits {
				if h.point != pi || h.dests&(1<<uint(d)) == 0 {
					continue
				}
				it := c.expectItemsOf(pi)
				key := strings.Join(it, "\x00")
				dup := false
				for _, x := range sets[d] {
					dup = dup || strings.Join(x, "\x00") == key
				}
				if !dup {
					sets[d] = append(sets[d], it)
				}
				break
			}
		}
	}
	for _, r := range pt.rows {
		if r.expr == nil || r.bad || containsInt32(dests, r.dest) {
			continue
		}
		add(r.dest, true)
		if len(sets[r.dest]) == 0 {
			add(r.dest, false)
		}
		if len(sets[r.dest]) > 0 {
			dests = append(dests, r.dest)
		}
	}
	key := func(it []string) string { return strings.Join(it, "\x00") }
	inAll := func(it []string) bool {
		if len(dests) < 2 {
			return false
		}
		for _, d := range dests {
			found := false
			for _, x := range sets[d] {
				found = found || key(x) == key(it)
			}
			if !found {
				return false
			}
		}
		return true
	}
	rest := map[int32][][]string{}
	for _, d := range dests {
		for _, it := range sets[d] {
			if !inAll(it) {
				rest[d] = append(rest[d], it)
			}
		}
		if len(rest[d]) == 0 {
			rest[d] = sets[d]
		}
	}
	// 項目の単位: 全部の分岐先に出る項目を外す
	count := map[string]int{}
	for _, d := range dests {
		seen := map[string]bool{}
		for _, it := range rest[d] {
			for _, x := range it {
				if !seen[x] {
					seen[x] = true
					count[x]++
				}
			}
		}
	}
	out := map[int32]string{}
	for _, d := range dests {
		var alts [][]string
		for _, it := range rest[d] {
			var keep []string
			for _, x := range it {
				if len(dests) < 2 || count[x] < len(dests) {
					keep = append(keep, x)
				}
			}
			if len(keep) == 0 {
				keep = it
			}
			alts = append(alts, keep)
		}
		multi := false
		for _, a := range alts {
			multi = multi || len(a) > 1
		}
		switch {
		case len(alts) == 1:
			out[d] = strings.Join(alts[0], "。")
		case !multi:
			var ss []string
			for _, a := range alts {
				ss = append(ss, a[0])
			}
			out[d] = strings.Join(ss, "か、")
		default:
			lines := []string{"次のどれか"}
			for _, a := range alts {
				lines = append(lines, "- "+strings.Join(a, "。"))
			}
			out[d] = strings.Join(lines, "\n")
		}
	}
	return out
}

// 期待結果の文の、結果の名前（「エラー「車が見つからない」を返す」の「車が見つからない」）。
// 誤りで終わるテストケースに、項目 i を読み、範囲の中の値を持つ行（範囲の1つ外の値の行でない）があるか。
func inRangeFails(s vSectionRows, i int32) bool {
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			if r.model == nil || r.aim == aimInvalid || s.cases[r.tcase].succ {
				continue
			}
			if slices.Contains(r.reads, i) {
				return true
			}
		}
	}
	return false
}

// 範囲の中の値の期待結果が、範囲だけでは決まらないときの文。
const undecidedByRange = "値の範囲だけでは決まらない。ほかのテスト条件による"

func resultName(expect string) string {
	i := strings.Index(expect, "「")
	j := strings.Index(expect, "」")
	if i < 0 || j < i {
		return ""
	}
	return expect[i+len("「") : j]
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
	return vPartition{key: refKey(refs), name: m.refsName(refs), items: refs, text: w.sentence(x, false), rng: -1, expr: x}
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

// 同値分割の表。事後条件の列と、テスト対象外の理由の列は、該当する同値パーティションがある節にだけ出す。
func partitionTable(parts []vPartition) *view.Table {
	post, skip := false, false
	for i := range parts {
		post = post || parts[i].post != ""
		skip = skip || parts[i].skip != nil
	}
	t := &view.Table{Columns: []string{"ID", "区分", "データ項目", "条件", "期待結果"}}
	if post {
		t.Columns = append(t.Columns, "事後条件")
	}
	if skip {
		t.Columns = append(t.Columns, "テスト対象外の理由")
	}
	for i := range parts {
		p := &parts[i]
		row := []string{p.id, p.kindText(), p.name, p.text, p.expectText()}
		if post {
			row = append(row, p.postText())
		}
		if skip {
			reason := "-"
			if p.skip != nil {
				reason = p.skipText
			}
			row = append(row, reason)
		}
		t.Rows = append(t.Rows, row)
	}
	return t
}

// 境界値の1つ（テストデータの行の、1つの元）。
type vBoundVal struct {
	text string
	id   string
	key  vAtomKey // 比べる式の点（隣り合う点を組にする）
	// 組のほかの条件（boundOthers）と、境界値の行の値。2つの境界値を組にするとき、互いの組の条件を満たすかを調べる
	others *vExpr
	model  *vModel
	// 組のほかの条件を、行の値で決められなかった（どの disjunct の点かが分からない）
	groupUnknown bool
}

// 2つの境界値が、同じ組の境界か。どちらかの組のほかの条件を、もう片方の行の値が満たさなければ、別の組の点
// （「種類が学生で件数が4」と「種類が一般で件数が3」は、件数の点が隣り合っても、組が違う）。
// 行の値で、成り立つか成り立たないかを決められなければ、known が偽（組にしない。表の下に出す）。
func (m *Model) sameGroup(v, o vBoundVal, ev *rowEval) (same, known bool) {
	if v.groupUnknown || o.groupUnknown {
		return false, false
	}
	for _, c := range [][2]*vBoundVal{{&v, &o}, {&o, &v}} {
		if c[0].others == nil || c[1].model == nil {
			continue
		}
		h, ok := ev.holds(c[0].others, c[1].model)
		if !ok {
			return false, false
		}
		if !h {
			return false, true
		}
	}
	return true, true
}

// 式が、行の値の組で成り立つか。項目と定数の単純な比べ方と列挙は、値を読んで決める。ほかの式（文字列、matches、rule、
// 一覧の中の項目、計算の式）は、行の値の組を全部固めて、式と、式の否定を解く。式だけが解ければ成り立ち、式が解けなければ
// 成り立たない。どちらも解けるか、解く計算が上限で止まれば、ok が偽。
type rowEval struct {
	m  *Model
	tc textCache
}

// rowEval が1回に解く手数の上限。テストで小さくして、決められない場合を確かめる（検証のモード）。
var rowEvalSteps = maxSolveSteps

func (ev *rowEval) holds(x *vExpr, md *vModel) (holds, ok bool) {
	if md == nil {
		return false, false
	}
	if h, ok := ev.m.simpleHolds(x, md); ok {
		return h, true
	}
	vl := ev.m.vals
	c := &compiler{b: vl.all}
	fix := modelFixAll(md)
	pos := solveFormulaWith(vl.all, fAndOf(c.node(x), fix), rowEvalSteps, &ev.tc)
	if pos.status == solveUnsat {
		return false, true
	}
	if pos.status != solveSat {
		return false, false
	}
	neg := solveFormulaWith(vl.all, fAndOf(c.node(vl.negExpr(x)), fix), rowEvalSteps, &ev.tc)
	if neg.status == solveUnsat {
		return true, true
	}
	return false, false
}

// 値の組の全部の値を固める式。整数（一覧の要素の値と件数を含む）、列挙、中身の分からない条件（rule、正規表現、文字列の等しさ）の真偽。
func modelFixAll(md *vModel) *fNode {
	var parts []*fNode
	for _, a := range md.ints {
		parts = append(parts, leaf(lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}), leaf(lit{kind: lDiff, x: zeroRef, y: a.ref, c: -a.v}))
	}
	for _, a := range md.enums {
		parts = append(parts, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
	}
	for _, o := range md.opaque {
		parts = append(parts, leaf(lit{kind: lOpaque, key: o.key, pos: o.pos}))
	}
	if len(parts) == 0 {
		return nTrue
	}
	return fAndOf(parts...)
}

// 境界値分析の表。組ごとに1行（範囲の組は、下の端と上の端で2行）。
// 2つ目の返り値は、どの組の境界かを決められなかったので表に出さなかった境界値（表の行に出たものを除く）。
func (m *Model) boundaryTable(s vSectionRows, parts []vPartition, rw *rowWriter, ids map[[2]int]string) (*view.Table, []vBoundVal) {
	vl := m.vals
	ev := &rowEval{m: m}
	var undecided []vBoundVal
	t := &view.Table{Columns: []string{"境界", "境界値", "テストデータID", "同値パーティション", "境界値", "テストデータID", "同値パーティション"}}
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
	// 同値パーティションの側の、比べる式の点の境界値の並び（点ごとに1つ）
	// strict は、名前（項目の集まり）の違う2つの同値パーティションの組を調べるとき。そのときは、同値パーティションの条件に書いた比べる式の
	// 点だけを使う（「支払い金額が500000以下」の側に、同じ項目の別の条件の点「支払い金額が50000」を入れない）
	atomVals := func(p *vPartition, strict bool) []vBoundVal {
		var out []vBoundVal
		seen := map[vAtomKey]bool{}
		// 項目の集まりが同値パーティションより小さい点は、同値パーティションの条件に書いた比べる式の点だけ（「種類が学生で、件数が5」の件数）
		own := map[vAtomKey]bool{}
		if p.expr != nil {
			for _, a := range collectAtoms((&compiler{b: vl.all}).node(p.expr), -1, nil) {
				own[atomKey(a, false)] = true
			}
		}
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.aim != aimBound || r.model == nil || s.cases[r.tcase].succ != p.valid {
				continue
			}
			// 有効同値パーティションの行は、テストケースが、その判断で同じ分岐先を通るかで決める。期待結果が違っても、この判断の振る舞いは
			// 同じ（期待結果の違いは、あとの判断で分かれたもの）。期待結果が同じでも、別の分岐先（事後条件だけが違う）なら、その行ではない。
			// 無効同値パーティションと範囲の組は、期待結果で決める
			if p.valid && p.point >= 0 {
				if !s.cases[r.tcase].passes(p.point, p.dest) {
					continue
				}
			} else if s.cases[r.tcase].expectOf(p.point) != p.expect {
				continue
			}
			// 行の値が、この同値パーティションの条件を満たさなければ、この同値パーティションの境界値ではない
			// （同じ期待結果の無効同値パーティションが、下と上に2つあるとき）。
			// 同じ操作の中の after を代入した点は、行の値（始める前の値）では調べない（判断が読むのは、after のあとの値）
			holds := true
			if p.expr != nil {
				if h, ok := m.simpleHolds(p.expr, r.model); ok && !h {
					holds = false
				}
			}
			for _, c := range r.cites {
				if c.kind != citeAtom || c.atom.text != "" {
					continue
				}
				// 代入した点は、代入の前の点（判断が読む値の点）で、同値パーティションと突き合わせる
				ca, cc, _, subst := vl.origAtom(c.atom, c.atom.l.c)
				if !holds && !subst || subst && vl.substPoint(c.atom.l) != p.point {
					continue
				}
				// この同値パーティションの判断が、この行のテストケースで代入した条件なら、代入していない点（別の判断の点）を使わない
				if !subst && p.point >= 0 && s.cases[r.tcase].substAt(p.point) {
					continue
				}
				if lk := m.litKey(ca.l); lk != p.key && (!keySubset(lk, p.key) || !own[atomKey(ca, false)]) {
					continue
				}
				if strict && p.expr != nil && !own[atomKey(ca, false)] {
					continue
				}
				a := ca
				a.l.c = cc - c.shift
				k := atomKey(a, false)
				// 代入した点（after のあとの値の点）と、始める前の値の点は、境界の組にしない
				k.subAt = c.atom.l.subAt
				if seen[k] {
					continue
				}
				seen[k] = true
				text := rw.atomSentence(c.atom, c.atom.l.c-c.shift)
				// 組のほかの条件（「会員の種類が一般で予約の件数が3以上」の「会員の種類が一般」）を、境界値の文の前に置く
				others, gk := m.boundOthers(p, r.model, ca, ev)
				if others != nil {
					text = rw.w.phrase(others, false).link() + text
				}
				if c.shift != 0 {
					text += "（ちょうど同じになる組は無い）"
				}
				out = append(out, vBoundVal{text: text, id: ids[[2]int{rf.g, rf.i}], key: k, others: others, model: r.model, groupUnknown: !gk})
			}
		}
		return out
	}
	// 範囲の端の境界値
	endVal := func(item int32, end string) (vBoundVal, bool) {
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.model == nil {
				continue
			}
			for _, c := range r.cites {
				if c.kind == citeText && c.item == item && strings.HasPrefix(c.end, textEnds[end]) {
					n := -1
					for _, ta := range r.model.texts {
						if ta.item == item {
							n = utf8.RuneCountInString(ta.s)
						}
					}
					if n >= 0 {
						return vBoundVal{text: fmt.Sprintf("%sの文字数が%d", vl.items[item].name, n), id: ids[[2]int{rf.g, rf.i}]}, true
					}
				}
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
	// 無効同値パーティション q を満たす、範囲の1つ外の値の行
	outsideVal := func(q *vPartition) (vBoundVal, bool) {
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.model == nil || s.cases[r.tcase].succ || s.cases[r.tcase].expectOf(q.point) != q.expect {
				continue
			}
			for _, c := range r.cites {
				if c.kind != citeEnd || c.end != "under" && c.end != "over" {
					continue
				}
				if h, ok := m.simpleHolds(q.expr, r.model); ok && h {
					return vBoundVal{text: rw.outsideSentence(r, c), id: ids[[2]int{rf.g, rf.i}]}, true
				}
			}
		}
		return vBoundVal{}, false
	}
	// 項目 item の範囲の1つ外（out）の値の行と、その値を受ける無効同値パーティション（範囲のものを除く）
	outsideOf := func(item int32, out string, ps []vPartition) (vBoundVal, *vPartition, bool) {
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.model == nil || s.cases[r.tcase].succ {
				continue
			}
			for _, c := range r.cites {
				if c.kind != citeEnd || c.item != item || c.end != out {
					continue
				}
				for qi := range ps {
					q := &ps[qi]
					if q.valid || q.rng >= 0 || q.expr == nil || q.expect != s.cases[r.tcase].expectOf(q.point) {
						continue
					}
					if h, ok := m.simpleHolds(q.expr, r.model); ok && h {
						return vBoundVal{text: rw.outsideSentence(r, c), id: ids[[2]int{rf.g, rf.i}]}, q, true
					}
				}
			}
		}
		return vBoundVal{}, nil, false
	}
	// 無効同値パーティション q の条件の点（等号）にある、範囲の1つ外の値の行と、それに隣り合う vs の点
	outsideNext := func(vs []vBoundVal, q *vPartition) (vBoundVal, vBoundVal, bool) {
		qa := collectAtoms((&compiler{b: vl.all}).node(q.expr), -1, nil)
		for _, rf := range refs {
			r := &s.blocks[rf.g].rows[rf.i]
			if r.model == nil || s.cases[r.tcase].succ || s.cases[r.tcase].expectOf(q.point) != q.expect {
				continue
			}
			for _, c := range r.cites {
				if c.kind != citeEnd || c.end != "under" && c.end != "over" {
					continue
				}
				if h, ok := m.simpleHolds(q.expr, r.model); !ok || !h {
					continue
				}
				for _, a := range qa {
					if a.quant >= 0 || !atomHolds(r.model, a.l) || !atomHolds(r.model, eqLit(a.l)) {
						continue
					}
					k := atomKey(a, false)
					for _, v := range vs {
						if v.key.x == k.x && v.key.y == k.y && v.key.quant == k.quant && v.key.subAt == k.subAt && absI(v.key.c-k.c) == 1 {
							return v, vBoundVal{text: rw.outsideSentence(r, c), id: ids[[2]int{rf.g, rf.i}]}, true
						}
					}
				}
			}
		}
		return vBoundVal{}, vBoundVal{}, false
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
	// 同じ鍵の2つの同値パーティションのあいだが、境界。無効どうしの組は、隣り合わない（あいだに有効がある）
	type pairIdx struct{ a, b int }
	var cand []pairIdx
	for i := range parts {
		for j := i + 1; j < len(parts); j++ {
			if !parts[i].valid && !parts[j].valid {
				continue
			}
			// 鍵が違っても、片方の項目がもう片方に全部あれば（「経過が、残り日数以下」と「クーポンが有りで、経過が、残り日数より大きい」）、
			// 比べる式の点が隣り合う組だけを境界にする
			if parts[i].key != parts[j].key && !keySubset(parts[i].key, parts[j].key) && !keySubset(parts[j].key, parts[i].key) {
				continue
			}
			cand = append(cand, pairIdx{i, j})
		}
	}
	for _, pi := range cand {
		p, inv := &parts[pi.a], &parts[pi.b]
		single := 0
		for _, q := range parts {
			if q.key == p.key {
				single++
			}
		}
		if p.rng >= 0 {
			it := &vl.items[p.rng]
			// テストしないと書いた側だけ。書いていない側の1つ外は、その値を受ける分岐の条件の同値パーティションにある
			untestedSide := map[string]bool{}
			for _, u := range it.untested {
				untestedSide[u.Aspect] = true
			}
			for _, side := range []struct{ end, out, title string }{{"min", "under", "の下限"}, {"max", "over", "の上限"}} {
				v, ok := endVal(p.rng, side.end)
				if !ok {
					continue
				}
				if inv.skip != nil && !untestedSide[side.out] {
					// テストしないと書いていない側。1つ外の値は、それを受ける分岐の無効同値パーティションと組にする。
					// 条件の境界と同じ値の組（範囲の端が、分岐の条件の境目）なら、条件の行で足りる
					o, q, ook := outsideOf(p.rng, side.out, parts)
					if !ook || hasPair(t.Rows, textOf(v, ok), o.text) {
						continue
					}
					t.Rows = append(t.Rows, []string{p.name + side.title, textOf(v, ok), idOf(v, ok), p.id, o.text, idOf(o, ook), q.id})
					continue
				}
				o, ook := endVal(p.rng, side.out)
				if !ook && inv.skip != nil {
					o, ook = vBoundVal{text: outsideText(vl, it, side.out)}, true
				}
				t.Rows = append(t.Rows, []string{p.name + side.title, textOf(v, ok), idOf(v, ok), p.id, textOf(o, ook), idOf(o, ook), inv.id})
			}
			continue
		}
		// 2つの側の点のうち、隣り合う（差が1の）組を、1つずつ境界にする（範囲の条件は、下の端と上の端の2つ）
		strict := p.key != inv.key
		vs, os := atomVals(p, strict), atomVals(inv, strict)
		if len(vs) == 0 && len(os) == 0 {
			continue
		}
		var pairs [][2]int
		usedO := map[int]bool{}
		unknown := false
		for a, v := range vs {
			for b, o := range os {
				if usedO[b] || v.key.x != o.key.x || v.key.y != o.key.y || v.key.quant != o.key.quant || v.key.subAt != o.key.subAt || absI(v.key.c-o.key.c) != 1 {
					continue
				}
				same, known := m.sameGroup(v, o, ev)
				if !known {
					// どの組の境界かを決められない。組にせず、表の下に出す
					unknown = true
					undecided = append(undecided, v, o)
					continue
				}
				if same {
					pairs = append(pairs, [2]int{a, b})
					usedO[b] = true
					break
				}
			}
		}
		if len(os) == 0 && !inv.valid && inv.expr != nil {
			// 無効の側の値が、範囲の1つ外の値の行にだけある（入れる値の範囲の端が、条件の境目と同じ）。
			// 有効の側の点と、無効の同値パーティションの条件の点が隣り合えば、その2つが境界
			if v, o, ok := outsideNext(vs, inv); ok {
				t.Rows = append(t.Rows, []string{p.name, v.text, idOf(v, true), p.id, o.text, idOf(o, true), inv.id})
				continue
			}
		}
		if len(pairs) == 0 && p.key != inv.key {
			continue
		}
		if len(pairs) == 0 {
			// 隣り合う点が無い。組の同値パーティションが2つだけなら、最初の点どうし。3つ以上なら、この組は隣り合わない。
			// 隣り合う点はあるが、組を決められなかったときも、最初の点どうしにはしない
			if single > 2 || unknown {
				continue
			}
			pairs = [][2]int{{0, 0}}
		}
		for _, pr := range pairs {
			v, ok := vBoundVal{}, pr[0] < len(vs)
			if ok {
				v = vs[pr[0]]
			}
			o, ook := vBoundVal{}, pr[1] < len(os)
			if ook {
				o = os[pr[1]]
			} else if !inv.valid && inv.expr != nil {
				// 無効の側が範囲の1つ外だけのとき、その値は境界値の行でなく、範囲の外の値の行にある
				o, ook = outsideVal(inv)
			}
			t.Rows = append(t.Rows, []string{p.name, textOf(v, ok), idOf(v, ok), p.id, textOf(o, ook), idOf(o, ook), inv.id})
		}
	}
	// 表の行に出た境界値は、ほかの組で決められなくても、表の下には出さない
	inTable := map[[2]string]bool{}
	for _, r := range t.Rows {
		if len(r) >= 7 {
			inTable[[2]string{r[1], r[2]}] = true
			inTable[[2]string{r[4], r[5]}] = true
		}
	}
	var out []vBoundVal
	seen := map[[2]string]bool{}
	for _, u := range undecided {
		k := [2]string{u.text, u.id}
		if inTable[k] || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, u)
	}
	// テストデータIDの順に並べる（読む人が、テストデータの表と並べて読める）
	sort.SliceStable(out, func(i, j int) bool { return out[i].id < out[j].id })
	return t, out
}

// 境界値の文の前に置く、同値パーティションの組のほかの条件（「会員の種類が一般」）。
// 同値パーティションの条件のうち、行の値で成り立つ and のまとまりから、境界の点の条件（点と同じ項目を比べる条件）を除いたもの。
// 無ければ nil。境界値の文だけでは、どの組の境界かが読めない（「予約の件数が2」は、一般の会員の境界か、学生の会員の境界か）。
// known が偽なら、行の値で、どのまとまりが成り立つかを決められなかった。
func (m *Model) boundOthers(p *vPartition, md *vModel, at vAtom, ev *rowEval) (*vExpr, bool) {
	if p.expr == nil || md == nil {
		return nil, true
	}
	known := true
	vl := m.vals
	k := atomKey(at, false)
	for _, d := range disjuncts(p.expr) {
		h, ok := ev.holds(d, md)
		if !ok {
			known = false
		}
		if !ok || !h {
			continue
		}
		var others []*vExpr
		found := false
		for _, c := range conjuncts(d) {
			hit := false
			for _, a := range collectAtoms((&compiler{b: vl.all}).node(c), -1, nil) {
				ak := atomKey(a, false)
				hit = hit || ak.x == k.x && ak.y == k.y && ak.quant == k.quant
			}
			if hit {
				found = true
			} else {
				others = append(others, c)
			}
		}
		if !found || len(others) == 0 {
			continue
		}
		x := others[0]
		for _, o := range others[1:] {
			x = &vExpr{kind: exAnd, a: x, b: o}
		}
		return x, true
	}
	return nil, known
}

// どの組の境界かを決められなかった境界値の、表の下の文と箇条書き。
func undecidedBlock(us []vBoundVal) view.Block {
	b := view.Block{Text: []string{"次の境界値はどの組の境界かを決められなかったので、表に出していない。"}}
	for _, u := range us {
		label := u.text
		if u.id != "" {
			label += "（テストデータ" + u.id + "）"
		}
		b.Tree = append(b.Tree, view.Branch{Label: label})
	}
	return b
}

// 境界値分析の表に、2つの境界値の組が同じ行があるか。
func hasPair(rows [][]string, a, b string) bool {
	for _, r := range rows {
		if len(r) > 4 && r[1] == a && r[4] == b {
			return true
		}
	}
	return false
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
			return it.name + "が" + vl.items[end.item].name + "より1大きい"
		}
		return it.name + "が" + vl.items[end.item].name + "より1小さい"
	}
	if it.kind == vText {
		if v, err := strconv.ParseInt(end.lit, 10, 64); err == nil {
			if out == "over" {
				v++
			} else {
				v--
			}
			return fmt.Sprintf("%sの文字数が%d", it.name, v)
		}
		return "-"
	}
	if v, msg := parseConst(end.lit, it.kind, it.unit); msg == "" {
		if out == "over" {
			return it.name + "が" + formatValue(it, v+1)
		}
		return it.name + "が" + formatValue(it, v-1)
	}
	return "-"
}

// テストケースの手順 row（0から）の事後条件の文。事後条件が複数なら、改行でつないだまま。
// 事後条件を行ごとに置いたテストケースで、その行が空なら（その行の呼び出しの中で変化が無く、ほかの行に変化がある）、「変わらない」。
// 空のままだと、事後条件だけが違う分岐を見分けるとき、空と「変わらない」が別のものになる。
func postAt(cells []string, row int) string {
	if len(cells) < 3 {
		return ""
	}
	rows := strings.Split(cells[2], rowSep)
	// 行ごとに分けていない事後条件（区切りが無い）は、テストケースの事後条件で、どの行から読んでも同じ（2026-12-29。前は1行目の
	// ものとして読み、ユースケースのトリガーの前に手順の行があるテストケースで、事後条件が空になった）
	if len(rows) == 1 {
		return rows[0]
	}
	if row < 0 || row >= len(rows) {
		return ""
	}
	if rows[row] == "" && len(rows) > 1 && strings.Trim(cells[2], rowSep) != "" {
		return unchangedText
	}
	return rows[row]
}

// テストケースの、分岐点 pi を含む行の期待結果の文。行が分からなければ、ユースケースのトリガーの行のもの。
func (c *vTestCase) expectOf(pi int32) string {
	if r, ok := c.rowOf[pi]; ok && r != c.trig {
		return expectAt(c.cells, r)
	}
	return c.expect
}

// テストケースの、分岐点 pi を含む行の事後条件の文。
func (c *vTestCase) postOf(pi int32) string {
	if r, ok := c.rowOf[pi]; ok && r != c.trig {
		return postAt(c.cells, r)
	}
	return c.post
}

// テストケースの手順 row（0から）の期待結果の文。期待結果が複数なら、全部を「。」でつなぐ（番号を除く。2026-12-29。
// 前は最初のものだけで、応答を待つ表示で始まる画面の判断が、どの分岐先でも同じ期待結果と読まれた）。
func expectAt(cells []string, row int) string {
	return strings.Join(expectItemsAt(cells, row), "。")
}

// テストケースの手順 row の期待結果の項目（番号を除く）。
func expectItemsAt(cells []string, row int) []string {
	if len(cells) < 2 {
		return nil
	}
	rows := strings.Split(cells[1], rowSep)
	if row < 0 || row >= len(rows) || rows[row] == "" {
		return nil
	}
	var out []string
	for _, e := range strings.Split(rows[row], "\n") {
		if i := strings.Index(e, ". "); i > 0 && strings.Trim(e[:i], "0123456789") == "" {
			e = e[i+2:]
		}
		out = append(out, e)
	}
	return out
}

// テストケースの、分岐点 pi を含む行の期待結果の項目。
func (c *vTestCase) expectItemsOf(pi int32) []string {
	r := c.trig
	if x, ok := c.rowOf[pi]; ok && x != c.trig {
		r = x
	}
	return expectItemsAt(c.cells, r)
}

// デシジョンテーブル。条件は、無効同値パーティション（テスト対象外を除く）を、操作が確かめる順に並べたもの。
// 同じ分岐点の中は、priority の順。ルールは、成功の1列と、条件ごとに1列（前の条件はN、その条件はY、後ろの条件は -）。
// priority … external の分岐点の条件どうしは、どちらが先かを決めていないので、互いに -。
// 表の下に、priority … external の注と、実行不可能な組み合わせを書く。
func (m *Model) decisionTable(s vSectionRows, parts []vPartition, order []int32) (*view.Table, []string) {
	vl := m.vals
	rank := map[int32]int{}
	for i, p := range order {
		rank[p] = i
	}
	prioAt := func(p *vPartition) int {
		pt := vl.points[p.point]
		for i, d := range pt.prio {
			if d == p.dest {
				return i
			}
		}
		return len(pt.prio) + int(p.dest)
	}
	var conds []*vPartition
	for i := range parts {
		p := &parts[i]
		if !p.valid && p.skip == nil && p.point >= 0 {
			conds = append(conds, p)
		}
	}
	if len(conds) == 0 {
		return nil, nil
	}
	sort.SliceStable(conds, func(a, b int) bool {
		if ra, rb := rank[conds[a].point], rank[conds[b].point]; ra != rb {
			return ra < rb
		}
		return prioAt(conds[a]) < prioAt(conds[b])
	})
	// どの条件もNのルールは、条件の分岐点を全部通る成功のテストケース（判断を通らないテストケースは、そのルールを確かめない）
	var pts []int32
	for _, c := range conds {
		pts = append(pts, c.point)
	}
	succ := succThrough(s, pts)
	t := &view.Table{Columns: []string{""}}
	rows := make([][]string, len(conds))
	for i, c := range conds {
		rows[i] = []string{"条件: " + c.text}
	}
	action := []string{"アクション"}
	cases := []string{"テストケース"}
	rule := 0
	addRule := func(cells []string, act, tc string) {
		rule++
		t.Columns = append(t.Columns, fmt.Sprintf("ルール%d", rule))
		for i := range rows {
			rows[i] = append(rows[i], cells[i])
		}
		action = append(action, act)
		cases = append(cases, tc)
	}
	if succ >= 0 {
		cells := make([]string, len(conds))
		for i := range cells {
			cells[i] = "N"
		}
		// 同じアクション（期待結果が同じ）で、条件の分岐点を全部通る成功のテストケースは、どれもこのルールに入る。全部並べる
		nums := []string{s.cases[succ].num}
		for ci, c := range s.cases {
			if ci == succ || !c.succ || c.expect != s.cases[succ].expect || containsString(nums, c.num) {
				continue
			}
			all := true
			for _, p := range pts {
				hit := false
				for _, h := range c.hits {
					hit = hit || h.point == p
				}
				all = all && hit
			}
			if all {
				nums = append(nums, c.num)
			}
		}
		addRule(cells, s.cases[succ].expect, strings.Join(nums, "・"))
	}
	var notes []string
	for k, c := range conds {
		cells := make([]string, len(conds))
		for j, o := range conds {
			switch {
			case j == k:
				cells[j] = "Y"
			case o.point == c.point && vl.points[c.point].prioX != "":
				cells[j] = "-"
			case j < k:
				cells[j] = "N"
			default:
				cells[j] = "-"
			}
		}
		addRule(cells, c.expect, s.cases[c.tcase].num)
	}
	t.Rows = append(rows, action, cases)
	// priority … external: 同じ分岐点の条件のルールの組
	done := map[int32]bool{}
	for _, c := range conds {
		pt := vl.points[c.point]
		if pt.prioX == "" || done[c.point] {
			continue
		}
		done[c.point] = true
		var names []string
		for k, o := range conds {
			if o.point == c.point {
				names = append(names, fmt.Sprintf("ルール%d", k+1+boolInt(succ >= 0)))
			}
		}
		if len(names) > 1 {
			notes = append(notes, strings.Join(names, "と")+"の条件に両方当てはまるとき: "+pt.prioX)
		}
	}
	notes = append(notes, m.infeasible(s, parts)...)
	return t, notes
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// 分岐点の呼び出しの名前（「決済のサービスの「カードの代金を押さえる」」）。
func (m *Model) callName(pt *vPoint) string {
	if pt.state != nil {
		return pt.label
	}
	label := pt.call[1]
	if sys := m.Systems[pt.call[0]]; sys != nil {
		if op := sys.Operations[pt.call[1]]; op != nil {
			if d := describeIn(op.Items); d != "" {
				label = d
			}
		}
	}
	return m.partyText(pt.call[0]) + "の「" + label + "」"
}

// 値によらない結果（external の行）の注。節の経路が通る分岐点のもの。
func (m *Model) externalNotes(s vSectionRows, order []int32, parts []vPartition) []string {
	vl := m.vals
	var out []string
	for _, pi := range order {
		pt := vl.points[pi]
		for _, r := range pt.rows {
			if r.external == "" {
				continue
			}
			// 分岐先を通るテストケースの期待結果
			exp := ""
			for _, c := range s.cases {
				for _, h := range c.hits {
					if h.point == pi && h.dests&(1<<uint(r.dest)) != 0 && exp == "" {
						exp = c.expectOf(pi)
					}
				}
			}
			text := "値によらない結果: " + m.callName(pt) + "は、値によらず「" + pt.dests[r.dest] + "」を返すことがある（" + r.external + "）"
			if exp != "" {
				text += "。期待結果は" + exp
			}
			out = append(out, text)
		}
	}
	return out
}

// 実行不可能な組み合わせ。assume のうち、同値パーティションの項目を読むもの。assume の否定の文。
func (m *Model) infeasible(s vSectionRows, parts []vPartition) []string {
	var out []string
	for _, c := range m.infeasibleCombos(s, parts) {
		out = append(out, "実行不可能な組み合わせ: "+c.text)
	}
	return out
}

// 実行不可能な組み合わせ1つ。文と、もとの assume。
type infeasibleCombo struct {
	text string
	at   syntax.Item
}

func (m *Model) infeasibleCombos(s vSectionRows, parts []vPartition) []infeasibleCombo {
	vl := m.vals
	w := &condWriter{vl: vl}
	used := map[int32]bool{}
	for _, p := range parts {
		for _, r := range p.items {
			used[r.item] = true
		}
	}
	var all []*vExpr
	at := map[*vExpr]syntax.Item{}
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		all = append(all, b.assumes...)
		for _, a := range b.assumes {
			at[a] = b.assumeAt[a]
		}
	}
	var out []infeasibleCombo
	seen := map[string]bool{}
	for _, a := range all {
		// state でない項目が、全部、同値パーティションの項目であるもの
		hit, all := false, true
		walkOperands(vl, a, func(o vOperand) {
			if o.item < 0 || vl.items[o.item].src == srcState {
				return
			}
			if used[o.item] {
				hit = true
			} else {
				all = false
			}
		})
		if !hit || !all {
			continue
		}
		var text string
		if a.kind == exImplies {
			left, ok := m.stateText(a.a)
			if ok && !m.sectionHasPrecond(s, left) {
				// state の値のもとでだけ効く関係。この操作の事前条件の state の値と違えば、効かない
				continue
			}
			if ok {
				// 読点でつなぐと「…無い、かつ、…以上」になり、外すと文にならない。条件ごとに「」で囲み、「と」でつなぐ
				text = "「" + left + "」と「" + w.sentence(vl.negExpr(a.b), false) + "」"
			} else {
				text = w.sentence(&vExpr{kind: exAnd, a: a.a, b: vl.negExpr(a.b)}, false)
			}
		} else {
			text = w.sentence(vl.negExpr(a), false)
		}
		if text == "" || seen[text] {
			continue
		}
		seen[text] = true
		out = append(out, infeasibleCombo{text, at[a]})
	}
	return out
}

// 事前条件の1文。成功で終わるテストケースの事前条件のうち、値で決まらないもの（同値パーティションの条件、
// 値で決まる分岐の state の値、assume から来る条件、decision の結果を除く）。
func (m *Model) designPreconds(s vSectionRows, parts []vPartition) []string {
	vl := m.vals
	// 同値パーティションの分岐点を通る成功のテストケースの事前条件（保存済みなら大きさを見ないテストケースは、この操作のテスト条件を確かめない）
	var pts []int32
	for _, p := range parts {
		if p.point >= 0 && !containsInt32(pts, p.point) {
			pts = append(pts, p.point)
		}
	}
	ci := succThrough(s, pts)
	if ci < 0 {
		return nil
	}
	c := &s.cases[ci]
	skip := map[string]bool{}
	for _, p := range parts {
		skip[p.text] = true
	}
	// 値で決まる分岐の state の値の説明
	var stateTexts []string
	for _, pt := range vl.points {
		if pt.state == nil {
			continue
		}
		for _, v := range pt.state.Values {
			if d := describeOf(v); d != "" {
				stateTexts = append(stateTexts, d)
			}
		}
	}
	var out []string
	for _, pc := range c.conds {
		t := pc.text
		// ユースケースのトリガーの手順の事前条件と、準備するデータだけ。前の手順の事前条件（手順が呼んだ呼び出しの結果と、
		// 2行目からの手順の前提）は、その操作のテスト条件ではない。準備するデータは、前に手順があれば、手順1の行にある
		if pc.row != c.trig && (pc.prior || pc.row > 0) || skip[t] || pc.about == t || strings.HasPrefix(pc.about, "decision\x00") || strings.HasPrefix(pc.about, "値の条件") {
			continue
		}
		valued := false
		for _, st := range stateTexts {
			valued = valued || strings.HasSuffix(t, st)
		}
		if valued || contains(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// state のテスト条件の文（値の describe）。state のテスト条件でなければ ok が偽。
func (m *Model) stateText(x *vExpr) (string, bool) {
	vl := m.vals
	if x.kind != exEnum || x.l.item < 0 || vl.items[x.l.item].src != srcState {
		return "", false
	}
	for st, id := range vl.stateOf {
		if id != x.l.item {
			continue
		}
		var ds []string
		for i, v := range st.Values {
			if x.set&(1<<uint(i)) != 0 {
				d := describeOf(v)
				if d == "" {
					d = v.Name
				}
				ds = append(ds, d)
			}
		}
		if len(ds) == 0 {
			return "", false
		}
		return strings.Join(ds, "か、"), true
	}
	return "", false
}

// 節の成功で終わるテストケースの事前条件に、その文があるか。
func (m *Model) sectionHasPrecond(s vSectionRows, text string) bool {
	for _, c := range s.cases {
		if !c.succ {
			continue
		}
		for _, pc := range c.conds {
			if strings.HasSuffix(pc.text, text) {
				return true
			}
		}
	}
	return false
}

// いちばん上の or を分けた並び。
func disjuncts(x *vExpr) []*vExpr {
	if x.kind == exOr {
		return append(disjuncts(x.a), disjuncts(x.b)...)
	}
	return []*vExpr{x}
}

// 範囲の外の述語。定数の端は、1つ外の値を言う（「0以下」「5以上」）。項目の端は「…より小さい」「…より大きい」。
func outsideWord(vl *valueLayer, it *vItem, end *vOperand, over bool) string {
	if end.item < 0 && len(end.terms) == 0 && (it.kind == vInt || it.kind == vText) {
		if v, err := strconv.ParseInt(end.lit, 10, 64); err == nil {
			if over {
				return strconv.FormatInt(v+1, 10) + "以上"
			}
			// 文字数は負にならない。「0以下」は「0」
			if it.kind == vText && v-1 == 0 {
				return "0"
			}
			return strconv.FormatInt(v-1, 10) + "以下"
		}
	}
	if over {
		return endWord(vl, end) + "より大きい"
	}
	return endWord(vl, end) + "より小さい"
}

// 文字列の項目の行の作り方（テストデータの行の元）の、範囲の端と外に当たるもの。
var textEnds = map[string]string{"min": "len min", "max": "len max", "under": "one less", "over": "one more"}

// 同値パーティションの中で確かめる値（割り算の端数の切り替わり）。テストデータの行の、文が決まっている点。
func insideValues(s vSectionRows, ids map[[2]int]string) []string {
	var out []string
	seen := map[string]bool{}
	for gi, bo := range s.blocks {
		for i := range bo.rows {
			for _, c := range bo.rows[i].cites {
				if c.kind != citeAtom || c.atom.text == "" || seen[c.atom.text] {
					continue
				}
				seen[c.atom.text] = true
				out = append(out, "同値パーティションの中で確かめる値: "+c.atom.text+"（テストデータID "+ids[[2]int{gi, i}]+"）")
			}
		}
	}
	return out
}

// 式が、値の組で成り立つか。比べる式（データ項目と定数か、データ項目どうし。足し引きの無いもの）と、
// and、or、範囲だけを読む。ほかの形は ok が偽。
func (m *Model) simpleHolds(x *vExpr, md *vModel) (holds, ok bool) {
	vl := m.vals
	val := func(o vOperand, of *vItem) (int64, bool) {
		if o.arith != nil || len(o.terms) > 0 || o.str != nil {
			return 0, false
		}
		if o.item >= 0 {
			if vl.items[o.item].parent >= 0 {
				return 0, false
			}
			return modelInt(md, vref{item: o.item, count: o.count})
		}
		if of == nil {
			return 0, false
		}
		v, msg := parseConst(o.lit, of.kind, of.unit)
		return v, msg == ""
	}
	switch x.kind {
	case exAnd, exOr:
		a, ok1 := m.simpleHolds(x.a, md)
		b, ok2 := m.simpleHolds(x.b, md)
		if !ok1 || !ok2 {
			return false, false
		}
		if x.kind == exAnd {
			return a && b, true
		}
		return a || b, true
	case exCompare:
		if x.quant != "" || x.l.item < 0 {
			return false, false
		}
		of := &vl.items[x.l.item]
		l, ok1 := val(x.l, of)
		r, ok2 := val(x.r, of)
		if !ok1 || !ok2 {
			return false, false
		}
		switch x.op {
		case "<":
			return l < r, true
		case "<=":
			return l <= r, true
		case ">":
			return l > r, true
		case ">=":
			return l >= r, true
		case "is":
			return l == r, true
		case "is not":
			return l != r, true
		}
	case exEnum:
		if x.l.item < 0 || vl.items[x.l.item].parent >= 0 {
			return false, false
		}
		for _, a := range md.enums {
			if a.ref == (vref{item: x.l.item}) {
				return x.set&(1<<uint(a.v)) != 0, true
			}
		}
		return false, false
	case exIn:
		if x.quant != "" || x.l.item < 0 || x.rng < 0 || int(x.rng) >= len(vl.ranges) {
			return false, false
		}
		of := &vl.items[x.l.item]
		v, ok1 := val(x.l, of)
		rg := vl.ranges[x.rng]
		lo, ok2 := val(rg.low, of)
		hi, ok3 := val(rg.high, of)
		if !ok1 || !ok2 || !ok3 {
			return false, false
		}
		in := v >= lo && (v < hi || !rg.decl.Exclusive && v == hi)
		return in != x.not, true
	}
	return false, false
}

// 同値パーティションのある節の、表と文。
func (m *Model) designBlocks(blocks []view.Block, s vSectionRows, parts []vPartition, order []int32, rw *rowWriter, ids map[[2]int]string) []view.Block {
	blocks = append(blocks, view.Block{Title: "同値分割", Table: partitionTable(parts)})
	if ext := m.externalNotes(s, order, parts); len(ext) > 0 {
		blocks = append(blocks, view.Block{Text: ext})
	}
	bt, undecided := m.boundaryTable(s, parts, rw, ids)
	if len(bt.Rows) > 0 || len(undecided) > 0 {
		b := view.Block{Title: "境界値分析"}
		if len(bt.Rows) > 0 {
			b.Table = bt
		}
		blocks = append(blocks, b)
		if len(undecided) > 0 {
			blocks = append(blocks, undecidedBlock(undecided))
		}
		if in := insideValues(s, ids); len(in) > 0 {
			blocks = append(blocks, view.Block{Text: in})
		}
	}
	if dt, notes := m.decisionTable(s, parts, order); dt != nil {
		blocks = append(blocks, view.Block{Title: "デシジョンテーブル", Table: dt})
		if len(notes) > 0 {
			blocks = append(blocks, view.Block{Text: notes})
		}
	}
	return blocks
}

// 分岐点 pts を全部通る、最初の成功のテストケース。無ければ、分岐点を1つでも通る最初の成功のテストケース。それも無ければ、最初の成功のテストケース。
// 成功のテストケースが無ければ -1。
func succThrough(s vSectionRows, pts []int32) int {
	best, bestN := -1, -1
	for ci, c := range s.cases {
		if !c.succ {
			continue
		}
		n := 0
		for _, p := range pts {
			for _, h := range c.hits {
				if h.point == p {
					n++
					break
				}
			}
		}
		if n == len(pts) {
			return ci
		}
		if n > bestN {
			best, bestN = ci, n
		}
	}
	return best
}

// 項目の集まりの鍵 sub の項目が、全部 sup にあるか。条件が「列挙 and 比べる式」の同値パーティション（種類が学生で、件数が5）の、
// 比べる式の点を、その同値パーティションの境界値にする。
func keySubset(sub, sup string) bool {
	if sub == sup {
		return true
	}
	if sub == "" {
		return false
	}
	have := map[string]bool{}
	for _, k := range strings.Split(sup, ",") {
		have[k] = true
	}
	for _, k := range strings.Split(sub, ",") {
		if !have[k] {
			return false
		}
	}
	return true
}
