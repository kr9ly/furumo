package model

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// テストデータ（種類 test-data）。テスト仕様書と同じ節（ユースケースのトリガー）、同じ番号で、テストケースごとのテストデータの行を表にする。
//
// 1行が、テストを1回行うときの値の組。列は、番号、行、テスト条件（この行の値が満たす条件）、項目ごとの値、事後条件の値。
// 列の見出しは項目の名前だけ。値をどこで決めるかは、節の冒頭の項目の表の「データソース」にある。事後条件の値だけは、
// 実行の前に準備する値と分けるため、見出しに「期待値:」を付ける。
// 経路が読まない項目は「-」。列に出すのは、その節の行が読む項目だけ。
// 行の記号（4-b）は、人が表で探すためのもの。テストコードは、シナリオの名前と行の鍵で参照する。

// 値のデータソースの区分。列の並びの順にだけ使う。
type valueRole uint8

const (
	roleEnv valueRole = iota
	roleBound
	roleSetup
	roleHint
	roleInput
)

func (m *Model) valueTestsDoc() view.Doc {
	d, _, _ := m.valueTestsDocOf(nil)
	return d
}

// group の usecase だけの値の表。g が nil なら、全部の usecase。載せた scenario と、行の数も返す。
func (m *Model) valueTestsDocOf(g *Group) (view.Doc, map[*syntax.Scenario]bool, int) {
	kind, _ := m.testsKind()
	d := view.Doc{
		ID:      "test-data",
		Title:   "テストデータ（" + kind + "）",
		Intro:   []string{"シナリオテスト仕様書のテストケースごとに、テストで使う値の組を並べる。番号は、シナリオテスト仕様書の番号と同じ。1行が、テストを1回行うときの値の組で、テスト条件の列は、その値が満たす条件。「-」は、そのテストケースが読まない値で、決めなくてもテストの結果は変わらない。テスト条件の列の「-」は、その行の値に求める条件が無いことを表す。空の欄は、テストする環境で決まる境界の値。値をどこで決めるかは、データ項目の表のデータソースの列にある"},
		Readers: "テストを書く人とAI、テスター",
		Purpose: "テストを書くときに、テストケースごとに、境界と範囲の端と組み合わせの値を、そのまま写す",
	}
	links := map[*syntax.Scenario]bool{}
	rows := 0
	group := map[*syntax.Usecase]int{}
	for _, sec := range m.valueTestSections(g) {
		var blocks []view.Block
		if sec.items != nil && len(sec.items.Rows) > 0 {
			blocks = append(blocks, view.Block{Title: "データ項目", Table: sec.items})
		}
		// 値の探索が上限で止まったテストケースは、節を消さずに言う。行があれば表の下に、無ければ表の代わりに
		t := unsolvedText(sec.unsolved, sec.data != nil || len(sec.extra) > 0)
		var limits []string
		for _, x := range append([]string{t, undecidedText(sec.undecided)}, sec.unlinked...) {
			if x != "" {
				limits = append(limits, x)
			}
		}
		// drift のハッシュと差分は、この節の表を埋める前の形で読むので、仕様書を作るここで埋める
		dashEmptyConditions(sec.data, sec.inputs)
		for _, x := range sec.extra {
			dashEmptyConditions(x.table)
		}
		if sec.data != nil || len(sec.extra) > 0 {
			data := view.Block{Title: "テストデータ"}
			if sec.data != nil {
				rows += len(sec.data.Rows)
				data.Table = sec.data
				if len(sec.extra) > 0 {
					// 前の手順が値を書かないテストケースの表にも、どのテストケースかを書く（表が2つ以上になる）
					data.Text = []string{plainTableText(sec)}
				}
			}
			blocks = append(blocks, data)
			if sec.data != nil && len(sec.plainNotes) > 0 {
				blocks = append(blocks, view.Block{Text: sec.plainNotes})
			}
			for _, x := range sec.extra {
				rows += len(x.table.Rows)
				b := view.Block{Table: x.table}
				if c := x.caption(len(sec.extra)+boolInt(sec.data != nil) >= 2); c != "" {
					b.Text = []string{c}
				}
				blocks = append(blocks, b)
				if len(x.notes) > 0 {
					blocks = append(blocks, view.Block{Text: x.notes})
				}
			}
			if len(limits) > 0 {
				blocks = append(blocks, view.Block{Text: limits})
			}
		} else if sec.inputs == nil {
			blocks = append(blocks, view.Block{Title: "テストデータ", Text: limits})
		}
		if sec.inputs != nil {
			rows += sec.inputCases
			b := view.Block{Text: []string{inputDataText}, Table: sec.inputs}
			if sec.data == nil && len(sec.extra) == 0 {
				b.Title = "テストデータ"
			}
			blocks = append(blocks, b)
		}
		for _, sc := range sec.scens {
			links[sc] = true
		}
		i, ok := group[sec.usecase]
		if !ok {
			i = len(d.Blocks)
			group[sec.usecase] = i
			d.Blocks = append(d.Blocks, view.Block{Title: sec.usecase.Name})
		}
		if sec.hasBlock {
			d.Blocks[i].Sub = append(d.Blocks[i].Sub, view.Block{Title: "操作: " + sec.trigger, Sub: blocks})
			continue
		}
		d.Blocks[i].Sub = blocks
	}
	// 前の手順の値をつないだ表があるときだけ、準備する値の列と、テスト条件の時点を書く
	if hasTable(d.Blocks, func(t *view.Table) bool {
		return slices.ContainsFunc(t.Columns, func(c string) bool { return strings.HasPrefix(c, "最初: ") })
	}) {
		d.Intro[0] += "。「最初:」の列は、手順を行う前に準備する値。その列がある表のテスト条件は、ユースケースの操作を行う時点で成り立つ条件"
	}
	// 欄の中でレコードの名前を言うときだけ、その読み方を書く
	hasText := func(part string) bool {
		return hasTable(d.Blocks, func(t *view.Table) bool {
			return slices.ContainsFunc(t.Rows, func(row []string) bool {
				return slices.ContainsFunc(row, func(c string) bool { return strings.Contains(c, part) })
			})
		})
	}
	if hasText("(「") {
		d.Intro[0] += "。値の組の中の「」の付いた名前は、その値を持たせるレコード"
	}
	if hasText("件（「") {
		d.Intro[0] += "。件数のあとの「（「…」を含む）」は、そのレコードを件数に入れて準備する"
	}
	// 条件に合わないレコードの値を調べきれなかった欄があるときだけ、その欄の意味を書く
	if hasCell(d.Blocks, unsolvedCell) {
		d.Intro[0] += "。「解けなかった」は、足すと結果が変わるレコードの値を書いていない欄。値を調べきれなかったか、前の手順が作るレコードの値が決まらないので調べていない"
	}
	return d, links, rows
}

// テスト条件の欄が空の行に「-」を入れる。空の欄は、環境で決まる境界の値の欄だけにする（2026-12-31）。
func dashEmptyConditions(tables ...*view.Table) {
	for _, t := range tables {
		if t == nil {
			continue
		}
		at := slices.Index(t.Columns, "テスト条件")
		if at < 0 {
			continue
		}
		for _, r := range t.Rows {
			if r[at] == "" {
				r[at] = "-"
			}
		}
	}
}

// テストデータの節。ユースケースのトリガー1つ分。
type valueTestSection struct {
	usecase     *syntax.Usecase
	key         string // 変更の前と後で、節を突き合わせる名前（ユースケースとトリガー）
	trigger     string
	hasBlock    bool
	items, data *view.Table
	// 前の手順の値をつないだ行の表（E2Eのテストデータ）。手順の形ごとに1つ
	extra      []vShapedTable
	plainNotes []string // つながない行の表の下の文
	scens      []*syntax.Scenario
	unsolved   []string    // 値の探索が上限で止まったテストケースの番号。data が nil なら、行が1つも無い
	undecided  []string    // 前の手順が作るレコードの値が決まらず、行の無いテストケースの番号
	unlinked   []string    // つないでいない集合を読むので、行を出していないことを言う文
	cases      []vTestCase // 節のテストケース。表の番号の列は、cases の num
	inputs     *view.Table // 見る範囲が入力欄を持つ system のときの、入力欄に入れる値の表（valinputdata.go）
	inputCases int         // inputs に載せたテストケースの数（同じ行をまとめる前の数）
}

// group の usecase だけの、テストデータの節。g が nil なら、全部の usecase。行の無い節は入れない。
func (m *Model) valueTestSections(g *Group) []valueTestSection {
	if m.vals == nil {
		return nil
	}
	var out []valueTestSection
	secs := m.valueRows(g)
	for _, s := range secs {
		m := s.m
		rw := newRowWriter(m.vals)
		calls := m.outgoingCalls()
		near := m.nearItems(calls)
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
		// 前の手順の値をつないだ行（E2Eのテストデータ）は、別の表にする
		plain, chained := splitChained(s)
		items, tbl := m.valueTable(plain, rw, calls, near, nil)
		var extra []vShapedTable
		if len(chained) > 0 {
			notes := map[int][]string{}
			for ci, c := range s.cases {
				notes[ci] = c.notes
			}
			var shown []int32
			var names map[int32][]string
			extra, shown, names = m.chainTables(s, chained, rw, calls, near, notes, tbl)
			items = m.addItemRows(items, shown, m.sectionKids(s, nil), names)
		}
		// つながない行のテストケースの、値に入れていない前の手順の文
		var plainNotes []string
		for _, bo := range plain.blocks {
			for _, r := range bo.rows {
				for _, n := range s.cases[r.tcase].notes {
					plainNotes = appendUniqueString(plainNotes, "番号"+s.cases[r.tcase].num+": "+n)
				}
				for _, n := range r.unchained {
					plainNotes = appendUniqueString(plainNotes, "番号"+s.cases[r.tcase].num+": "+n)
				}
			}
		}
		// データソースの一部がテスト対象でないので、準備できない項目（黙って落とさない）
		for _, u := range m.unprepared(s, near) {
			plainNotes = appendUniqueString(plainNotes, u.text)
		}
		unsolved := s.unsolvedNums()
		// 範囲なしのテストデータで、値を入れる手順があるのに行が無いテストケースに、例の値の行を足す（valinputdata.go）
		if m.scope == nil {
			present := map[string]bool{}
			for _, n := range unsolved {
				present[n] = true
			}
			for _, n := range s.caseNums(func(b vRowsOut) (idx []int) {
				for _, u := range b.unlinked {
					idx = append(idx, u.tcase)
				}
				return idx
			}) {
				present[n] = true
			}
			if tbl != nil {
				for _, r := range tbl.Rows {
					present[r[0]] = true
				}
			}
			for _, x := range extra {
				for _, r := range x.table.Rows {
					present[r[0]] = true
				}
			}
			if more, ids := m.enteredOnlyTables(s, present, tbl); len(more) > 0 {
				extra = append(extra, more...)
				items = m.addItemRows(items, ids, nil, nil)
			}
		}
		// 見る範囲が入力欄を持つ system のとき、入力欄に入れる値の表（valinputdata.go）
		var inputs *view.Table
		var inputCases int
		if inItems, inData, n := m.inputDataTables(s); inData != nil && len(inData.Rows) > 0 {
			inputs, inputCases = inData, n
			if items == nil || len(items.Rows) == 0 {
				items = inItems
			} else {
				var ids []int32
				for _, r := range inItems.Rows {
					for i := range m.vals.items {
						if m.vals.items[i].name == r[0] {
							ids = append(ids, int32(i))
						}
					}
				}
				items = m.addItemRows(items, ids, nil, nil)
			}
		}
		if (tbl == nil || len(tbl.Rows) == 0) && len(extra) == 0 && len(unsolved) == 0 && len(s.undecidedNums()) == 0 && len(s.unlinkedTexts()) == 0 && inputs == nil {
			continue
		}
		if tbl != nil && len(tbl.Rows) == 0 {
			tbl = nil
		}
		sec := valueTestSection{usecase: sq.usecase, key: sq.usecase.Name + "\x00" + strings.Join(s.from.Path, "."), trigger: sq.trigger, hasBlock: s.from.HasBlock, items: items, data: tbl, extra: extra, plainNotes: plainNotes, unsolved: unsolved, undecided: s.undecidedNums(), unlinked: s.unlinkedTexts(), inputs: inputs, inputCases: inputCases}
		for _, c := range s.cases {
			sec.scens = append(sec.scens, c.scen)
		}
		sec.cases = s.cases
		out = append(out, sec)
	}
	return out
}

// 項目の、値のデータソースの区分。
func (m *Model) roleOf(it *vItem) valueRole {
	switch {
	case it.src == srcEnv:
		return roleEnv
	case it.bound:
		return roleBound
	case it.src == srcBy:
		return roleInput
	case it.src == srcEntity && len(it.srcRefs) > 0 && m.inScope(it.srcRefs[0][0]):
		return roleSetup
	}
	return roleHint
}

// 項目の値を、見ているテスト対象のテストで準備できるか。テスト対象の entity の値、テスト対象の system の値（bound を含む）、
// テスト環境の値、操作で入れる値（by）、テスト対象からテスト対象外へ呼ぶ呼び出しが返す値（calls）。
// テスト対象外の entity と system の値と、テスト対象外どうしの呼び出しが返す値は、テスト仕様書がその分岐を
// 「…の呼び出しが…を返す」のまま書くので、準備しない。
func (m *Model) providable(it *vItem, calls map[[2]string]bool) bool {
	switch it.src {
	case srcEnv:
		return true
	case srcCall:
		return len(it.srcRefs) > 0 && calls[[2]string{it.srcRefs[0][0], it.srcRefs[0][1]}]
	case srcBy:
		// 入れる値は、テスト対象の中で判断する分岐点が読むときだけ列になる（nearItems）。アプリのテストでは、サーバーの分岐点が読む値は出ない
		return true
	case srcEntity:
		for _, r := range it.srcRefs {
			if !m.inScope(r[0]) {
				return false
			}
		}
		return len(it.srcRefs) > 0
	case srcSystem:
		return it.decl != nil && len(it.decl.Of) > 0 && m.inScope(it.decl.Of[0][0])
	}
	return false
}

// 見ているテスト対象から、テスト対象外へ呼ぶ呼び出し（system と呼び出し先の名前）。経路の記録から集める。
// 呼び出し元の一覧（collectCallers）があれば、それから作る。
func (m *Model) outgoingCalls() map[[2]string]bool {
	out := map[[2]string]bool{}
	if vl := m.vals; vl != nil && vl.callers != nil {
		for key, c := range vl.callers {
			if c.entry && m.inScope(key[0]) {
				continue
			}
			for _, from := range c.from {
				if m.inScope(from) {
					out[key] = true
					break
				}
			}
		}
		return out
	}
	return m.outgoingCallsScan()
}

// テスト対象の中からテスト対象外へ呼ぶ呼び出しを、全部の経路の記録を読んで集める。呼び出し元の一覧を使う形と、同じ結果になる（テストで比べる）。
func (m *Model) outgoingCallsScan() map[[2]string]bool {
	out := map[[2]string]bool{}
	for _, sq := range m.seqs {
		for _, p := range sq.all {
			for _, ev := range p.trace {
				if ev.kind == "call" && ev.callee != "" && m.external(ev) {
					out[[2]string{ev.to, ev.callee}] = true
				}
			}
		}
	}
	return out
}

// 見ているテスト対象のテストが値を決める分岐点の、条件に出る項目（一覧の中の項目は一覧）。分岐点は、テスト対象の entity の state と、
// テスト対象の system の呼び出しと、テスト対象の中からテスト対象外へ呼ぶ呼び出し。テスト対象外どうしの呼び出しの結果は、テストが値で決めない。
func (m *Model) nearItems(calls map[[2]string]bool) map[int32]bool {
	vl := m.vals
	out := map[int32]bool{}
	for _, pt := range vl.points {
		near := pt.state != nil && m.inScope(pt.sys) || pt.state == nil && (m.inScope(pt.call[0]) || calls[pt.call])
		if !near {
			continue
		}
		for _, r := range pt.rows {
			walkOperands(vl, r.expr, func(o vOperand) {
				if o.item < 0 || int(o.item) >= len(vl.items) {
					return
				}
				i := o.item
				if p := vl.items[i].parent; p >= 0 {
					i = p
				}
				out[i] = true
			})
		}
	}
	// 値の条件がある集合に入るかを決める、1件の given の項目
	nodes := m.givenCondNodes()
	for _, f := range vl.memberIf {
		nodes = append(nodes, f)
	}
	// 条件で選んだレコードの項目と、比べる相手
	for _, f := range nodes {
		for _, i := range nodeItems(f, nil) {
			if p := vl.items[i].parent; p >= 0 {
				i = p
			}
			out[i] = true
		}
	}
	// テスト対象の system の呼び出しの after が読み書きする項目も、テスト対象のテストが値を決める（準備して、事後条件の値を検証する）
	for _, bl := range vl.blocks {
		for _, a := range bl.afters {
			// テスト対象外へ呼ぶ呼び出しの after は、呼び出し先の分岐が決める値なので、入れない（アプリのテストに、サーバーの値を出さない）
			if !m.inScope(a.call[0]) {
				continue
			}
			add := func(i int32) {
				if i < 0 || int(i) >= len(vl.items) {
					return
				}
				if p := vl.items[i].parent; p >= 0 {
					i = p
				}
				out[i] = true
			}
			for _, t := range a.tos {
				add(t.item)
				walkOperands(vl, &vExpr{kind: exCompare, l: t.val, r: vOperand{item: -1}}, func(o vOperand) { add(o.item) })
			}
			for _, is := range a.iss {
				add(is.item)
				walkOperands(vl, is.expr, func(o vOperand) { add(o.item) })
			}
		}
	}
	// 範囲の端に書いた項目と境界（新しい数の上の端のカートの上限）も、その項目と一緒に決める
	for i := range vl.items {
		it := &vl.items[i]
		if !out[int32(i)] {
			continue
		}
		for _, e := range []*vOperand{it.low, it.high} {
			if e != nil && e.item >= 0 {
				out[e.item] = true
			}
		}
	}
	return out
}

// 節1つの、項目の表と、テストデータの行の表。列にする項目が無ければ、tbl は nil。
// ids が nil でなければ、行（まとまりの番号と、行の番号）ごとに、表の行の記号を入れる（テスト設計仕様書が引く）。
// 中身が同じで省いた行は、残した行の記号。
func (m *Model) valueTable(s vSectionRows, rw *rowWriter, calls map[[2]string]bool, near map[int32]bool, ids map[[2]int]string) (items, tbl *view.Table) {
	vl := m.vals
	root := func(i int32) int32 {
		if p := vl.items[i].parent; p >= 0 {
			return p
		}
		return i
	}
	// create [*] が値を写す項目は、元の集合の列に出し、作るレコードの値を期待値の列にする
	var each []eachColumn
	if s.from != nil {
		each = m.eachColumns(s.from.Path)
	}
	// 列: 行の経路が読む項目のうち、見ている範囲で準備できるもの。一覧の中の項目は、一覧の列にまとめる。
	// assume で決まる項目は、節のどれかの行の経路が読むときだけ
	read := map[int32]bool{}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, i := range r.reads {
				read[root(i)] = true
			}
		}
	}
	used := map[int32]bool{}
	for i := range read {
		if near[i] && m.providable(&vl.items[i], calls) {
			used[i] = true
		}
	}
	// 呼び出しより前に足す、外すレコードの値は、集合の値の一部なので、列に出す
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			if r.model == nil {
				continue
			}
			for _, i := range vl.changedReads(nil, r.model, r.reads) {
				if m.providable(&vl.items[i], calls) {
					used[i] = true
				}
			}
		}
	}
	// 事後条件の値を決める条件が読む項目も、列に出す（その値を準備すると、事後条件の値が決まる）
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			shown := false
			for _, a := range r.afters {
				shown = shown || m.afterShown(a.item, calls, near)
			}
			for _, i := range r.afterReads {
				if shown && m.providable(&vl.items[root(i)], calls) {
					used[root(i)] = true
				}
			}
		}
	}
	// 件数の行がある集合は、条件が読まなくても列にする
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			if r.aim != aimEach {
				continue
			}
			for _, i := range r.reads {
				if vl.items[i].kind == vMany && vl.items[i].coll != "" {
					used[i] = true
				}
			}
		}
	}
	// create [*] が値を写す集合は、読む行があれば列にする
	for _, e := range each {
		if read[e.coll] {
			used[e.coll] = true
		}
	}
	if len(used) == 0 {
		return nil, nil
	}
	cols := sortedIDs(used)
	sort.SliceStable(cols, func(a, b int) bool {
		return m.roleOf(&vl.items[cols[a]]) < m.roleOf(&vl.items[cols[b]])
	})
	kids := m.sectionKids(s, used)
	copied := map[int32]bool{} // 行の経路が読まなくても値を出す集合
	for _, e := range each {
		if !slices.Contains(cols, e.coll) {
			cols = append(cols, e.coll)
		}
		if !slices.Contains(kids[e.coll], e.kid) {
			kids[e.coll] = append(kids[e.coll], e.kid)
		}
		copied[e.coll] = true
	}
	items = &view.Table{Columns: []string{"データ項目", "説明", "データソース", "範囲", "例"}}
	tbl = &view.Table{Columns: []string{"番号", "ID", "テスト条件"}}
	for _, c := range cols {
		it := &vl.items[c]
		name := it.name + kidsText(vl, c, kids)
		tbl.Columns = append(tbl.Columns, name)
		items.Rows = append(items.Rows, []string{it.name, itemDescribe(it), m.sourceText(it), rangeText(vl, it), exampleText(vl, c)})
		items.Rows = appendElementRows(m, items.Rows, c, it.name, kids[c])
	}
	// 集合の条件に合わないレコードの列。どの行も「-」になる列は出さない。足すレコードは列の値で読めるので、テスト条件に
	// は書かない
	type shownNonMatch struct {
		nonMatch
		cells map[[2]int]string
	}
	var others []shownNonMatch
	for _, c := range cols {
		if vl.items[c].kind != vMany {
			continue
		}
		for _, x := range m.nonMatchColumns(c) {
			sn := shownNonMatch{nonMatch: x, cells: map[[2]int]string{}}
			shown := false
			for gi, bo := range s.blocks {
				for i := range bo.rows {
					r := &bo.rows[i]
					if !slices.Contains(r.reads, c) {
						sn.cells[[2]int{gi, i}] = "-"
						continue
					}
					cell := m.bulkOtherCell(&s.cases[r.tcase], r, x, kids[c], m.nonMatchCell(r, x, kids[c]))
					sn.cells[[2]int{gi, i}] = cell
					shown = shown || cell != "-"
				}
			}
			if shown {
				tbl.Columns = append(tbl.Columns, x.header+kidsText(vl, c, kids))
				others = append(others, sn)
			}
		}
	}
	// 事後条件の値の列。節のどれかの行に値があれば出す
	hasAfter := map[int32]bool{}
	records := expectRecords{}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, a := range r.afters {
				// 後で消すレコードには、期待値が無い
				if tc := &s.cases[r.tcase]; m.afterShown(a.item, calls, near) && !m.itemAbsent(tc.sq, &tc.path, a.item, len(tc.path.trace)) {
					hasAfter[a.item] = true
					records.add(a.item, a.record)
				}
			}
		}
	}
	afterCols := sortedIDs(hasAfter)
	for _, c := range afterCols {
		tbl.Columns = append(tbl.Columns, "期待値: "+records.head(&vl.items[c], c, vl.items[c].name))
	}

	for _, e := range each {
		tbl.Columns = append(tbl.Columns, "期待値: "+vl.items[e.kid].name[strings.LastIndex(vl.items[e.kid].name, ".")+1:])
		tbl.Columns[len(tbl.Columns)-1] = "期待値: " + e.target
	}
	// 行は、テストケースの順、記号の順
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
	// テスト条件の文も、値の組も同じ行は、テストケースの中で1つにする（記号は、残った行に振り直す）
	seen := map[string]string{}
	nth := map[int]int{}
	for _, rf := range refs {
		r := s.blocks[rf.g].rows[rf.i]
		if r.pinOnly && !anyUsed(r.assumed, used) {
			// state の値と assume で決まる値が、この表の列に無い（見ている範囲で準備しない値）
			continue
		}
		num := s.cases[r.tcase].num
		tc := &s.cases[r.tcase]
		row := []string{num, "", existSubjects(rw.rowCondition(&r), &tc.path)}
		members := m.setMembers(tc.sq, &tc.path)
		// 集合の列に値がある行に書く、given がその集合に含まれる文
		var included []string
		reads := map[int32]bool{}
		for _, i := range r.reads {
			reads[root(i)] = true
		}
		for _, i := range r.afterReads {
			reads[root(i)] = true
		}
		// assume で決まるか範囲が狭まる項目は、列があれば値を出す（列は、節のどれかの行の経路か、事後条件の値の条件が読むときだけ）
		for _, i := range r.assumed {
			if used[i] {
				reads[i] = true
			}
		}
		entered := m.enteredItems(s.cases[r.tcase].nums.inputs)
		for _, c := range cols {
			switch {
			case m.itemAbsent(s.cases[r.tcase].sq, &s.cases[r.tcase].path, c, 0):
				row = append(row, absentCell)
			case r.model != nil && !reads[c] && entered[c]:
				// テストケースが値を入れる入力欄は、行が読まなくても例の値（テストする人は、手順で何かの値を入れる）
				row = append(row, exampleText(vl, c))
			case r.model != nil && !reads[c] && copied[c]:
				// 値の組が値を決めない（元の集合を読まない）行は「-」
				x := modelValue(vl, r.model, c, kids[c], members[c]...)
				if x == "" && slices.ContainsFunc(each, func(e eachColumn) bool { return e.coll == c && createsEach(&tc.path, e.stmt) }) {
					// create [*] が値を写す集合は、作る経路の行で読む
					x = modelValue(vl, m.copiedModel(&r, c, kids[c]), c, kids[c], members[c]...)
				}
				if x != "" {
					row = append(row, x)
				} else {
					row = append(row, "-")
				}
			case r.model == nil || !reads[c]:
				row = append(row, "-")
			case relText(vl, r.rels, c) != "":
				row = append(row, relText(vl, r.rels, c))
			case vl.items[c].bound && !vl.prep.exHas[c]:
				// 例の無い境界は、テストする環境で決まる。値を書かず、ほかの項目を境界からの差で書く
				row = append(row, "")
			default:
				v, inc := setValue(vl, r.model, c, kids[c], members[c])
				included = append(included, inc...)
				if v == "" && slices.ContainsFunc(each, func(e eachColumn) bool { return e.coll == c && createsEach(&tc.path, e.stmt) }) {
					v = modelValue(vl, m.copiedModel(&r, c, kids[c]), c, kids[c], members[c]...)
				}
				if it := &vl.items[c]; v == "" && entered[c] {
					v = exampleText(vl, c)
				} else if v == "" && (it.kind == vEnum || it.kind == vInt || it.kind == vMany) {
					// 値の組が値を決めない（どの値でもテストの結果は変わらない）、例の無い列挙と整数と集合。空の欄は、例の無い境界だけにする
					v = "-"
				}
				row = append(row, v)
			}
		}
		for _, x := range others {
			at := [2]int{rf.g, rf.i}
			row = append(row, x.cells[at])
		}
		for _, c := range afterCols {
			v := "-"
			for _, a := range r.afters {
				if a.item == c {
					if tc := &s.cases[r.tcase]; !m.itemAbsent(tc.sq, &tc.path, c, len(tc.path.trace)) {
						v = a.cell(&vl.items[c])
					}
				}
			}
			row = append(row, v)
		}
		if len(included) > 0 {
			if row[2] != "" {
				included = append(included, row[2])
			}
			row[2] = strings.Join(included, "。")
		}
		// 同じ種類の given が同じレコードか別かは、値の列からは読めないので、テスト仕様書の事前条件と同じ文で言う
		row[2] = withIdentity(row[2], tc)
		for _, e := range each {
			v := "-"
			// 作らない経路の行は、期待値が無い。値の組が値を決めない（元の集合を読まない）行も「-」
			if r.model != nil && createsEach(&tc.path, e.stmt) {
				x := modelValue(vl, r.model, e.coll, []int32{e.kid})
				if x == "" {
					x = modelValue(vl, m.copiedModel(&r, e.coll, kids[e.coll]), e.coll, []int32{e.kid})
				}
				if x != "" {
					v = x
				}
			}
			row = append(row, v)
		}
		key := fmt.Sprint(r.tcase) + "\x00" + strings.Join(row[2:], "\x00")
		if id, ok := seen[key]; ok {
			if ids != nil {
				ids[[2]int{rf.g, rf.i}] = id
			}
			continue
		}
		row[1] = num + "-" + rowLetters(nth[r.tcase])
		seen[key] = row[1]
		if ids != nil {
			ids[[2]int{rf.g, rf.i}] = row[1]
		}
		nth[r.tcase]++
		tbl.Rows = append(tbl.Rows, row)
	}
	return items, tbl
}

// テストケースの中の n 番目（0から）の行の記号。a から z の次は aa、ab（表計算の列の記号と同じ振り方）。
func rowLetters(n int) string {
	var s []byte
	for ; n >= 0; n = n/26 - 1 {
		s = append(s, byte('a'+n%26))
	}
	slices.Reverse(s)
	return string(s)
}

// create [*] が値を写す集合 coll を、経路のどの条件も読まない行の、値の組。レコードは1件で、値は例の値。例の値が行の
// 条件（集合の値の項目の条件など）に合わなければ、条件に合う値を解く。解けなければ、行の値の組のまま。
func (m *Model) copiedModel(r *vValRow, coll int32, kids []int32) *vModel {
	vl := m.vals
	one := eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: coll, count: true}, y: zeroRef, c: 1}, quant: -1})
	base := []*fNode{one}
	if r.pathF != nil {
		base = append(base, rowPins(vl, r.model, coll)...)
		base = append(base, expandQuant(vl, r.pathF, map[int32]int64{coll: 1}))
	}
	var pins []*fNode
	for _, k := range kids {
		it := &vl.items[k]
		x := vref{item: k, copy: 1}
		switch {
		case !vl.prep.exHas[k] || it.kind == vText:
		case it.kind == vEnum && !it.ordered:
			pins = append(pins, leaf(lit{kind: lEnum, x: x, set: 1 << uint(vl.prep.ex[k])}))
		default:
			pins = append(pins, eqNode(vAtom{l: lit{kind: lDiff, x: x, y: zeroRef, c: vl.prep.ex[k]}, quant: -1}))
		}
	}
	b := r.block
	if b == nil {
		b = vl.all
	}
	k := &vChecker{vl: vl, b: b}
	for _, parts := range [][]*fNode{append(slices.Clone(base), pins...), base} {
		if res := k.solve(k.withAssumes(fAndOf(parts...))); res.status == solveSat {
			return res.model
		}
	}
	return r.model
}

func itemDescribe(it *vItem) string {
	if it.decl == nil {
		return ""
	}
	for _, d := range it.decl.Items {
		if ds, ok := d.(*syntax.Describe); ok {
			return ds.Text
		}
	}
	return ""
}

// データソースの文。entity の名前、system の設定、呼び出し、environment、入れる人。
func (m *Model) sourceText(it *vItem) string {
	switch it.src {
	case srcEnv:
		return "テスト環境"
	case srcBy:
		return m.partyText(it.srcBy) + m.fieldsText(it)
	case srcSystem:
		return it.decl.Of[0][0] + "の設定"
	case srcCall:
		if len(it.srcRefs) > 0 {
			return it.srcRefs[0][0] + "の「" + it.srcRefs[0][1] + "」の結果"
		}
	}
	var ns []string
	for _, r := range it.srcRefs {
		ns = append(ns, r[1])
	}
	return strings.Join(ns, "と")
}

// 範囲の文。「0以上」「1以上99以下」「0以上カートの上限以下」「1文字以上500文字以下」。列挙は値を並べる。
func rangeText(vl *valueLayer, it *vItem) string {
	if it.kind == vEnum {
		sep := " | "
		if it.ordered {
			sep = " < "
		}
		return strings.Join(it.enum, sep)
	}
	end := func(o *vOperand) string {
		if o.item >= 0 {
			return vl.items[o.item].name
		}
		return o.lit
	}
	lo, hi := "", ""
	if it.low != nil {
		lo = end(it.low)
		if it.low.item < 0 && len(it.low.terms) == 0 {
			lo = it.low.lit
		}
	}
	if it.high != nil {
		hi = end(it.high)
	}
	unit := ""
	if it.kind == vMany {
		unit = "件"
	}
	if it.kind == vText {
		unit = "文字"
	}
	switch {
	case lo != "" && hi != "":
		// 端を含むことが決まる語で書く（2026-12-29。「から」は端を含むかが決まらない）
		return lo + unit + "以上" + hi + unit + "以下"
	case lo != "":
		return lo + unit + "以上"
	case hi != "":
		return hi + unit + "以下"
	}
	// 集合の一覧は宣言が無いので、件数の範囲は0件以上。例は、書いた項目にだけ出す
	if it.coll != "" && it.kind == vMany {
		return "0件以上"
	}
	return ""
}

// 項目の例の値の文。
func exampleText(vl *valueLayer, i int32) string {
	p := vl.prep
	it := &vl.items[i]
	switch {
	case it.kind == vMany && p.cntHas[i]:
		return fmt.Sprintf("%d件", p.cnt[i])
	case it.kind == vText && p.texHas[i]:
		return strconv.Quote(p.tex[i])
	case it.kind == vEnum && p.exHas[i]:
		return it.enum[p.ex[i]]
	case p.exHas[i]:
		return formatValue(it, p.ex[i])
	}
	return ""
}

// 値の組の中の、項目 c の値と、値の組から読めない「集合に含まれる」の文。集合の組には、含まれる given の名前を付ける。
func setValue(vl *valueLayer, m *vModel, c int32, kids []int32, members []includedGiven) (v string, included []string) {
	v = modelValue(vl, m, c, kids, members...)
	// 値の項目の条件がある集合は、レコードが条件を満たすときだけ含む。組に名前が付けば、満たしている
	for _, mk := range members {
		// 組に名前が付いていれば、含まれることは列から読める。件数だけの列は、文で書く
		named := strings.Contains(v, "("+mk.subject)
		if v == "0件" || v == "" || named || vl.setConds[vl.setGivenOf(c)] != nil {
			continue
		}
		included = append(included, vl.items[c].name+"に"+mk.subject+"が含まれる")
	}
	return v, included
}

// 値の組の中の、項目 c の値。一覧は、件数と、要素の値の組「(3, 10) (3, 10)」。
// marks は、集合の要素のうち、given のレコードの組に付ける名前。
func modelValue(vl *valueLayer, m *vModel, c int32, kids []int32, marks ...includedGiven) string {
	it := &vl.items[c]
	if it.kind == vMany {
		n := int64(-1)
		for _, a := range m.ints {
			if a.ref.item == c && a.ref.count {
				n = a.v
			}
		}
		if n == 0 && !slices.ContainsFunc(m.changes, func(ch modelChange) bool { return ch.item == c }) {
			return "0件"
		}
		// 中の項目の無い一覧は、件数だけ
		if len(kids) == 0 {
			for _, ch := range m.changes {
				if ch.item == c && n >= 0 && !ch.solvedBefore {
					if ch.add {
						n--
					} else {
						n++
					}
				}
			}
			// 足す前の件数は0になりうる
			if n > 0 || n == 0 && len(m.changes) > 0 {
				return fmt.Sprintf("%d件", n)
			}
			return exampleText(vl, c)
		}
		// 写しごとの、中の項目の値。写しの無い要素は、中の項目の例の値
		copies := map[int16]map[int32]string{}
		var order []int16
		for _, a := range m.ints {
			if a.ref.copy > 0 && vl.items[a.ref.item].parent == c {
				if copies[a.ref.copy] == nil {
					copies[a.ref.copy] = map[int32]string{}
					order = append(order, a.ref.copy)
				}
				copies[a.ref.copy][a.ref.item] = formatValue(&vl.items[a.ref.item], a.v)
			}
		}
		for _, a := range m.enums {
			if a.ref.copy > 0 && vl.items[a.ref.item].parent == c {
				if copies[a.ref.copy] == nil {
					copies[a.ref.copy] = map[int32]string{}
					order = append(order, a.ref.copy)
				}
				copies[a.ref.copy][a.ref.item] = vl.items[a.ref.item].enum[a.v]
			}
		}
		sort.Slice(order, func(a, b int) bool { return order[a] < order[b] })
		// 一覧の中の文字列は、要素ごとに分けずに解く。解いた文字列は、どの要素にも同じ値を書く
		texts := map[int32]string{}
		for _, t := range m.texts {
			if vl.items[t.item].parent == c {
				texts[t.item] = strconv.Quote(t.s)
			}
		}
		elem := func(vals map[int32]string) string {
			var vs []string
			for _, k := range kids {
				v, ok := vals[k]
				if !ok {
					v, ok = texts[k]
				}
				// 経路が読まない、関連端の先の値は、何でもよい。同じ行に同じ項目の値があれば、それにそろえる
				// （要素が、値を出した given と同じレコードを指していても、違う値にならない）
				if !ok && vl.items[k].hop != "" {
					for _, a := range m.ints {
						if a.ref.item == vl.items[k].base && a.ref.copy == 0 && !a.ref.count {
							v, ok = formatValue(&vl.items[a.ref.item], a.v), true
							break
						}
					}
				}
				if !ok {
					v = exampleText(vl, k)
				}
				vs = append(vs, v)
			}
			return "(" + strings.Join(vs, ", ") + ")"
		}
		var els []string
		for _, cp := range order {
			els = append(els, elem(copies[cp]))
		}
		// 値の項目の条件がある集合は、例の値が条件に合うとは限らない。解いた要素があれば、同じ値の要素にする
		var filler map[int32]string
		if len(order) > 0 && vl.hasElemCond(c) {
			filler = copies[order[0]]
		}
		for int64(len(els)) < n {
			els = append(els, elem(filler))
		}
		for _, ch := range m.changes {
			if ch.item != c || ch.solvedBefore {
				continue
			}
			// 足す、外すレコードの値の組
			rec := map[int32]string{}
			for _, k := range kids {
				rec[k] = modelValue(vl, m, vl.changedRecord(k, ch.member), nil)
			}
			if !ch.add {
				for int64(len(els)) < n {
					els = append(els, elem(nil))
				}
				els = append(els, elem(rec))
				if n >= 0 {
					n++
				}
				continue
			}
			for int64(len(els)) < n {
				els = append(els, elem(nil))
			}
			if i := slices.Index(els, elem(rec)); i >= 0 {
				els = slices.Delete(els, i, i+1)
			} else if len(els) > 0 {
				els = els[:len(els)-1]
			}
			if n > 0 {
				n--
			}
			if len(els) == 0 && n <= 0 {
				return "0件"
			}
		}
		if len(els) == 0 && len(texts) > 0 {
			els = append(els, elem(nil))
		}
		// given のレコードの組に、名前を付ける。同じ値の組が2つ以上あれば、前の組から順に
		marked := map[int]bool{}
		for _, mk := range marks {
			rec := map[int32]string{}
			for _, k := range kids {
				rec[k] = modelValue(vl, m, vl.changedRecord(k, mk.name), nil)
			}
			want := elem(rec)
			for i := range els {
				if !marked[i] && els[i] == want {
					marked[i] = true
					els[i] = "(" + mk.subject + els[i][1:]
					break
				}
			}
		}
		return strings.Join(els, " ")
	}
	for _, a := range m.ints {
		if a.ref.item == c && a.ref.copy == 0 && !a.ref.count {
			if it.kind == vEnum && int(a.v) < len(it.enum) {
				return it.enum[a.v]
			}
			return formatValue(it, a.v)
		}
	}
	for _, a := range m.enums {
		if a.ref.item == c && a.ref.copy == 0 {
			return it.enum[a.v]
		}
	}
	for _, t := range m.texts {
		if t.item == c {
			return strconv.Quote(t.s)
		}
	}
	return exampleText(vl, c)
}

// 例の無い境界からの差で書く値（「コンビニ払いの上限 + 1」）。差で書かない項目なら ""。
func relText(vl *valueLayer, rels []vRel, c int32) string {
	for _, r := range rels {
		if r.item != c {
			continue
		}
		name := vl.items[r.bound].name
		switch {
		case r.c > 0:
			return fmt.Sprintf("%s + %d", name, r.c)
		case r.c < 0:
			return fmt.Sprintf("%s - %d", name, -r.c)
		}
		return name
	}
	return ""
}

// 値の探索が上限で止まったテストケースの文。導けた行があれば、行が欠けているかもしれないことを言う。無ければ ""。
func unsolvedText(nums []string, rows bool) string {
	if len(nums) == 0 {
		return ""
	}
	if !rows {
		return "値の探索が上限で止まり、テストデータを導けなかった。テストケース: " + strings.Join(nums, "・")
	}
	return "値の探索が上限で止まったテストケースがあり、その行が欠けているかもしれない。テストケース: " + strings.Join(nums, "・")
}

// 節の、値の探索が上限で止まったテストケースの番号。テストケースの順。
func (s *vSectionRows) unsolvedNums() []string {
	return s.caseNums(func(b vRowsOut) []int { return b.unsolved })
}

// 節の、前の手順が作るレコードの値が決まらず、行の無いテストケースの番号。テストケースの順。
func (s *vSectionRows) undecidedNums() []string {
	return s.caseNums(func(b vRowsOut) []int { return b.undecided })
}

func (s *vSectionRows) caseNums(of func(vRowsOut) []int) []string {
	seen := map[int]bool{}
	var idx []int
	for _, b := range s.blocks {
		for _, ci := range of(b) {
			if !seen[ci] {
				seen[ci] = true
				idx = append(idx, ci)
			}
		}
	}
	sort.Ints(idx)
	var out []string
	for _, ci := range idx {
		out = append(out, s.cases[ci].num)
	}
	return out
}

func undecidedText(nums []string) string {
	if len(nums) == 0 {
		return ""
	}
	return "前の手順が作るレコードの値が決まらないので、行を出していない。テストケース: " + strings.Join(nums, "・")
}

// データソースの一部が見る範囲の外にあるので、そのテストで準備できない項目。
type vUnprepared struct {
	item int32
	text string   // 表の下の文
	refs []string // 範囲の外のデータソース（"サーバー.営業日"）
}

// 節の行が読む項目のうち、entity のデータソースが、見る範囲の中と外の両方にあるもの。
// 準備できるか（providable）の条件は、データソースの全部が範囲の中にあること。片方が外の項目は、どのテストでも列にならない。
func (m *Model) unprepared(s vSectionRows, near map[int32]bool) []vUnprepared {
	vl := m.vals
	if m.scope == nil {
		return nil
	}
	root := func(i int32) int32 {
		if p := vl.items[i].parent; p >= 0 {
			return p
		}
		return i
	}
	seen := map[int32]bool{}
	var out []vUnprepared
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, list := range [][]int32{r.reads, r.afterReads, r.assumed} {
				for _, i := range list {
					i = root(i)
					it := &vl.items[i]
					if seen[i] || it.src != srcEntity || !near[i] {
						continue
					}
					seen[i] = true
					in := false
					var outs, refs []string
					for _, ref := range it.srcRefs {
						if m.inScope(ref[0]) {
							in = true
						} else {
							outs = append(outs, ref[0]+"の"+ref[1])
							refs = append(refs, fmt.Sprintf("%q", ref[0]+"."+ref[1]))
						}
					}
					if !in || len(outs) == 0 {
						continue
					}
					var q []string
					for _, o := range outs {
						q = append(q, "「"+o+"」")
					}
					out = append(out, vUnprepared{item: i, refs: refs, text: it.name + "は、テスト対象でない" + strings.Join(q, "と") + "の値でもあるので、このテストデータに出していない"})
				}
			}
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].item < out[b].item })
	return out
}

// 項目のどれかが、表の列にあるか。
func anyUsed(items []int32, used map[int32]bool) bool {
	for _, i := range items {
		if used[i] {
			return true
		}
	}
	return false
}

// 一覧 c が、値の項目の条件がある集合のものか。
func (vl *valueLayer) hasElemCond(c int32) bool {
	for g := range vl.setElems {
		if vl.collOf[g.Name] == c {
			return true
		}
	}
	return false
}

// 経路の 1件の given で、条件で選ぶ集合の given に含まれるもの。
type includedGiven struct {
	name    string
	subject string // 仕様書の主語
}

func (vl *valueLayer) setGivenOf(c int32) *syntax.Given {
	for g := range vl.setConds {
		if vl.collOf[g.Name] == c {
			return g
		}
	}
	return nil
}

// 集合（条件で選ぶ given と関連端）の項目の番号ごとの、経路が含むと言う 1件の given。delete したレコードは、消した
// あとの集合には無い。同じ操作で add、remove するレコードは、追加と削除の条件が言うので、書かない。
func (m *Model) setMembers(sq *sequence, p *keptPath) map[int32][]includedGiven {
	vl := m.vals
	if len(vl.collOf) == 0 {
		return nil
	}
	var reads collPath
	if sq != nil {
		reads = m.collReads(sq, p)
	}
	out := map[int32][]includedGiven{}
	add := func(id int32, record string) {
		if recordAbsent(p, record, len(p.trace)) || slices.ContainsFunc(reads.changes, func(c collChange) bool {
			return c.item == id && c.member == record && (c.add || !reads.solveBefore[id])
		}) {
			return
		}
		if !slices.ContainsFunc(out[id], func(o includedGiven) bool { same, _ := sameGiven(p.trace, o.name, record); return same }) {
			// 値の層の名前と同じに、「」で囲む（組の値と続けて読めるように）
			subject := p.subjectOf(record)
			if !strings.HasPrefix(subject, "「") {
				subject = "「" + subject + "」"
			}
			out[id] = append(out[id], includedGiven{name: record, subject: subject})
		}
	}
	for _, ev := range p.trace {
		for _, x := range ev.rel().members {
			if id, ok := vl.collOf[x.set.Name]; ok && x.in && vl.items[id].setGiven() {
				add(id, x.record)
			}
		}
	}
	for _, path := range sortedKeys(vl.collOf) {
		id := vl.collOf[path]
		if vl.items[id].setGiven() {
			continue
		}
		rm := m.relationMembers(sq, p, path)
		if len(rm) == 0 || !m.pathReadsSet(sq, p, path) {
			continue
		}
		for _, x := range rm {
			if x.in {
				add(id, x.record)
			}
		}
	}
	return out
}

// 節の表に出す、集合と一覧の中の項目。used は、表の列にする項目（nil なら全部）。
//
// 表のどの行も読まない、集合のレコードから関連端をたどった先の項目は、出さない。条件が項目を読まない集合は、件数だけを
// 書く（「10件」。集合はほかの操作と同じ名前の項目を持つので、ほかの操作が読む項目が混ざる）。
func (m *Model) sectionKids(s vSectionRows, used map[int32]bool) map[int32][]int32 {
	vl := m.vals
	in := func(p int32) bool { return used == nil || used[p] }
	readKid := map[int32]bool{}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, ids := range [][]int32{r.reads, r.afterReads, r.assumed} {
				for _, i := range ids {
					readKid[i] = true
				}
			}
		}
	}
	// 節の経路の判断の行と、集合の条件と、after の値が読む項目。集合に含まれることを解くための、レコードどうしを比べる
	// 項目は、読むに数えない
	condKid := map[int32]bool{}
	for _, c := range s.cases {
		for _, h := range c.hits {
			for _, row := range vl.points[h.point].rows {
				for _, i := range exprItems(row.expr, row.quals) {
					condKid[i] = true
				}
			}
		}
	}
	for g, q := range vl.setElems {
		if p, ok := vl.collOf[g.Name]; ok && in(p) {
			for _, i := range nodeItems(q, nil) {
				condKid[i] = true
			}
		}
	}
	for _, bo := range s.blocks {
		for _, r := range bo.rows {
			for _, i := range r.afterReads {
				condKid[i] = true
			}
		}
	}
	// どの項目も条件が読まない集合は、件数だけ。1つでも読めば、ほかの項目も組に並べる
	condColl := map[int32]bool{}
	for i := range condKid {
		if p := vl.items[i].parent; p >= 0 {
			condColl[p] = true
		}
	}
	kids := map[int32][]int32{}
	for i := range vl.items {
		// 補助の項目（要素ごとの計算）は、列にしない
		if p := vl.items[i].parent; p >= 0 && in(p) && condColl[p] && (vl.items[i].hop == "" || readKid[int32(i)]) && vl.items[i].aux == 0 {
			kids[p] = append(kids[p], int32(i))
		}
	}
	return kids
}

// 集合と一覧の中の項目の行を足す。テストする人が値を準備するのに、範囲が要る。形は1件のレコードの項目の行と同じで、
// データソースは集合のもの。すでに同じ名前の行があれば足さない。
func appendElementRows(m *Model, rows [][]string, c int32, name string, kids []int32) [][]string {
	vl := m.vals
	it := &vl.items[c]
	for _, k := range kids {
		kid := &vl.items[k]
		full := name + "の" + strings.TrimPrefix(kid.name, it.name+".")
		if !slices.ContainsFunc(rows, func(r []string) bool { return r[0] == full }) {
			rows = append(rows, []string{full, itemDescribe(kid), m.sourceText(it), rangeText(vl, kid), exampleText(vl, k)})
		}
	}
	return rows
}

// まとまりのどれかの表が match に当たるか。
func hasTable(blocks []view.Block, match func(*view.Table) bool) bool {
	return slices.ContainsFunc(blocks, func(b view.Block) bool {
		return b.Table != nil && match(b.Table) || hasTable(b.Sub, match)
	})
}

// まとまりのどれかの表に、欄の値が text の欄があるか。
func hasCell(blocks []view.Block, text string) bool {
	for _, b := range blocks {
		if b.Table != nil {
			for _, row := range b.Table.Rows {
				if slices.Contains(row, text) {
					return true
				}
			}
		}
		if hasCell(b.Sub, text) {
			return true
		}
	}
	return false
}

// 行のテスト条件の文に、テストケースの事前条件の、given が同じレコードか別かの文を足す。
func withIdentity(text string, tc *vTestCase) string {
	for _, pc := range tc.conds {
		if !strings.HasPrefix(pc.about, "same\x00") || pc.row != tc.trig {
			continue
		}
		if text != "" {
			text += "。"
		}
		text += pc.text
	}
	return text
}
