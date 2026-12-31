package model

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/view"
)

// E2Eのテストデータの、前の手順の値をつないだ行の表。
//
// 列は、時点の順に並べる。準備する最初の値（「最初: 残高」）、手順ごとの入れる値（「手順1: 注文の金額」）、furumoが導いた
// 手順のあとの値（「手順1のあと: 支払った額」。準備しない）、ユースケースのトリガーの入れる値、期待値。
// environment の項目と bound は、テストケースの中で変わらないので、時点を付けない。
// 列の組が同じ行を1つの表にし、表の前に、どの手順を行うテストケースかを1文で書く。

// 表1つと、その前の文と、表の下の文。
type vShapedTable struct {
	nums  string // 表のテストケースの番号（「1、3」）
	steps string // setup で行うシナリオの文（「手順1で「ポイントで払う」を行う」）。無ければ空
	table *view.Table
	notes []string
}

// 列の種類。
const (
	colPlain  uint8 = iota // 時点を付けない（environment、bound）
	colInit                // 最初の値
	colStep                // 手順の入れる値（ユースケースのトリガーの手順を含む）
	colAfter               // 手順のあとの値（トリガーの時点の値）
	colExpect              // 期待値
)

type vCol struct {
	kind uint8
	item int32
	num  int // colStep、colAfter: 手順の番号
	nth  int // colStep: 同じ手順の中で、同じ項目を何回目に入れたか（1から。1回だけなら0）
}

// 前の手順の値をつないだ行の表。rows は、同じ節の、つないだ行（chain が nil でない行と、起きない行）。
func (m *Model) chainTables(s vSectionRows, rows []vValRow, rw *rowWriter, calls map[[2]string]bool, near map[int32]bool, notes map[int][]string, plain *view.Table) ([]vShapedTable, []int32, map[int32][]string) {
	vl := m.vals
	kids := m.sectionKids(s, nil)
	// create [*] が値を写す項目は、元の集合の列に出し、作るレコードの値を期待値の列にする（つながない表と同じ）
	var each []eachColumn
	if s.from != nil {
		each = m.eachColumns(s.from.Path)
	}
	for _, e := range each {
		if !slices.Contains(kids[e.coll], e.kid) {
			kids[e.coll] = append(kids[e.coll], e.kid)
		}
	}
	for _, r := range rows {
		if r.chain == nil {
			continue
		}
		for coll, ids := range r.chain.madeKids {
			for _, k := range ids {
				if !slices.Contains(kids[coll], k) {
					kids[coll] = append(kids[coll], k)
				}
			}
		}
	}
	root := func(i int32) int32 {
		if p := vl.items[i].parent; p >= 0 {
			return p
		}
		return i
	}
	type shaped struct {
		cols  []vCol // 表の行の全部の列を合わせたもの
		ops   map[int]map[string]bool
		trig  int
		text  string
		nums  stepNums          // 列の見出しの手順の番号の読み替え
		rows  [][]string        // 番号、ID、テスト条件
		cells []map[vCol]string // 行ごとの、列の値。無い列は「-」
		exps  []map[int32]string
		// 期待値の列の項目
		expects []int32
		cases   []int
		eachVal [][]string // 行ごとの、create [*] が作るレコードの値
		others  []vValRow  // 表の行の元の行。条件に合わないレコードの列を解く
		notes   []string
		records expectRecords
		members []map[int32][]includedGiven // 行ごとの、集合に含まれる given
		// 項目の値をつないでいないことを言う文と、その項目
		itemNotes map[string]int32
	}
	var tables []*shaped
	byKey := map[string]*shaped{}
	var shownItems []int32
	// 記号は、つながない表の行のあとから振る（同じ節で、IDが重ならないように）
	nth := map[string]int{}
	if plain != nil {
		for _, row := range plain.Rows {
			nth[row[0]]++
		}
	}
	seen := map[string]bool{}
	for _, r := range rows {
		ch := r.chain
		if ch == nil {
			continue
		}
		tm := ch.times
		b := vl.all
		// 前の手順の条件と after の式が読む項目（一覧の中の項目と、一覧の件数は、一覧の項目として数える）
		chReads := map[[2]int32]bool{}
		chRead := map[int32]bool{}
		for ref := range ch.reads {
			chReads[[2]int32{ch.same.of(root(ref.item)), int32(ref.at)}] = true
			chRead[root(ref.item)] = true
		}
		// 行が読む項目（トリガーの時点）
		reads := map[int32]bool{}
		for _, i := range r.reads {
			reads[root(i)] = true
		}
		for _, i := range r.afterReads {
			reads[root(i)] = true
		}
		for _, i := range r.assumed {
			reads[root(i)] = true
		}
		var cols []vCol
		has := map[vCol]bool{}
		addCol := func(c vCol) {
			if !has[c] {
				has[c] = true
				cols = append(cols, c)
			}
		}
		ok := func(i int32) bool {
			return near[i] && m.providable(&vl.items[i], calls) && vl.items[i].aux == 0 && !ch.freeGivens[i]
		}
		// 最初の値と、手順の入れる値は、全部の時点の値の組から
		lastWrite := func(item int32) int {
			es := tm.ends[item]
			n := 0
			for _, e := range es {
				for _, st := range ch.steps {
					if st.at == e && e < 0 && st.num > n {
						n = st.num
					}
				}
			}
			return n
		}
		count := map[[2]int]int{}
		entry := map[[3]int]bool{} // 手順、項目、時点。一覧は、件数と要素の値が、同じ時点の同じ列
		var steps []vCol
		if r.full != nil {
			for _, a := range append(append([]vAssign(nil), r.full.ints...), r.full.enums...) {
				i := root(a.ref.item)
				// 同じレコードの項目は、near にある列にする項目にまとめる
				if t := ch.same.of(i); t != i && near[t] {
					i = t
				}
				if a.ref.count && vl.items[a.ref.item].kind != vMany || !ok(i) {
					continue
				}
				switch tm.kind(b, i) {
				case timeConst:
					// environment の項目と bound は、行か前の手順が読むものだけ（例の値に固めた bound は、どの値の組にもある）
					if reads[i] || chRead[i] {
						addCol(vCol{kind: colPlain, item: i})
					}
				case timeState:
					// 最初の値は、前の手順の条件か after の式が読むものだけ（範囲の式だけで出てきた値は、読まない）。
					// トリガーの時点で読む値は、下で足す
					if !tm.derived(b, vref{item: i, at: a.ref.at}) && a.ref.at == tm.ref(b, vref{item: i}, tm.first).at && chReads[[2]int32{i, int32(a.ref.at)}] {
						addCol(vCol{kind: colInit, item: i})
					}
				case timeStep:
					if a.ref.at == 0 {
						addCol(vCol{kind: colStep, item: i, num: ch.trig})
						continue
					}
					for _, st := range ch.steps {
						// 手順の after が書くだけの値は、テストする人が入れる値でも、準備する値でもない
						if e := [3]int{st.num, int(i), int(st.at)}; st.at == a.ref.at && !entry[e] && !vl.writtenOnly(st, i) {
							entry[e] = true
							k := [2]int{st.num, int(i)}
							count[k]++
							steps = append(steps, vCol{kind: colStep, item: i, num: st.num, nth: count[k]})
						}
					}
				}
			}
		}
		for _, c := range steps {
			if count[[2]int{c.num, int(c.item)}] == 1 {
				c.nth = 0
			}
			addCol(c)
		}
		// 文字列は時点の無い値の組なので、前の手順が書く値の列は、ここで足す
		for i, c := range ch.copied {
			to := i
			if t := ch.same.of(i); t != i && near[t] {
				to = t
			}
			if !reads[to] || !ok(to) {
				continue
			}
			if from := c.from.item; from >= 0 && tm.input(b, from) && ok(from) {
				addCol(vCol{kind: colStep, item: from, num: c.num})
			}
		}
		// トリガーの時点で読む、前の手順が書いた値
		for i := range reads {
			if !ok(i) || tm.kind(b, i) != timeState {
				continue
			}
			if c, copied := ch.copiedText(i); copied {
				addCol(vCol{kind: colAfter, item: i, num: c.num})
			} else if tm.derived(b, vref{item: i}) {
				addCol(vCol{kind: colAfter, item: i, num: lastWrite(i)})
			} else {
				addCol(vCol{kind: colInit, item: i})
			}
		}
		// 行の経路が読まなくても、値を写す集合は、列に出す
		for _, e := range each {
			reads[e.coll] = true
			if !slices.ContainsFunc(cols, func(c vCol) bool { return c.item == e.coll }) {
				switch tm.kind(b, e.coll) {
				case timeStep:
					addCol(vCol{kind: colStep, item: e.coll, num: ch.trig})
				case timeState:
					addCol(vCol{kind: colInit, item: e.coll})
				default:
					addCol(vCol{kind: colPlain, item: e.coll})
				}
			}
		}
		text := chainStepsText(ch)
		// 手順の番号の読み替えが違うテストケースは、列の見出しの番号が違うので、表を分ける
		key := text + "\x00" + fmt.Sprint(ch.nums.renum, ch.nums.inputs)
		t := byKey[key]
		if t == nil {
			t = &shaped{text: text, nums: ch.nums, ops: ch.ops, trig: ch.trig}
			byKey[key] = t
			tables = append(tables, t)
		}
		num := s.cases[r.tcase].num
		row := []string{num, "", existSubjects(rw.rowCondition(&r), &s.cases[r.tcase].path)}
		cells := map[vCol]string{}
		var cellKey []string
		entered := m.enteredItems(s.cases[r.tcase].nums.inputs)
		tc := &s.cases[r.tcase]
		// create [*] が値を写す集合は、作る経路の行で読む。経路のどの条件も読まなければ、例の値の1件
		copiedOf := map[int32]*vModel{}
		for _, e := range each {
			if r.model != nil && createsEach(&tc.path, e.stmt) && modelValue(vl, r.model, e.coll, kids[e.coll]) == "" {
				copiedOf[e.coll] = m.copiedModel(&r, e.coll, kids[e.coll])
			}
		}
		members := m.setMembers(tc.sq, &tc.path)
		t.members = append(t.members, members)
		for n, i := range ch.itemNotes {
			if t.itemNotes == nil {
				t.itemNotes = map[string]int32{}
			}
			t.itemNotes[n] = i
		}
		var included []string
		for _, c := range cols {
			var inc []string
			cells[c], inc = m.chainCell(vl, b, &r, c, reads, entered, kids, members[c.item])
			for _, x := range inc {
				included = appendUniqueString(included, x)
			}
			if md := copiedOf[c.item]; md != nil && (cells[c] == "" || cells[c] == "-") {
				cells[c] = modelValue(vl, md, c.item, kids[c.item], members[c.item]...)
			}
			if cells[c] == "" && vl.items[c.item].kind == vMany {
				cells[c] = "-"
			}
			cellKey = append(cellKey, fmt.Sprint(c), cells[c])
		}
		// 期待値の列は、表の行の全部を合わせた列にする（期待値の無い行は「-」）
		exp := map[int32]string{}
		for _, a := range r.afters {
			if m.afterShown(a.item, calls, near) {
				exp[a.item] = a.cell(&vl.items[a.item])
				if t.records == nil {
					t.records = expectRecords{}
				}
				t.records.add(a.item, a.record)
				if !containsInt32(t.expects, a.item) {
					t.expects = append(t.expects, a.item)
				}
			}
		}
		// 前の手順が書き、トリガーが書かない値も、期待値（最初の値に、全部の手順の after を順に適用した値）。
		// トリガーに after が無い成功のテストケース（保留の結果を知らせるだけ）でも、前の手順で変わった値を確かめる
		// 誤りで終わるテストケースと、トリガーが値を書くテストケースは、いままでどおり（トリガーの after の値だけ）
		if r.full != nil && r.model != nil && len(r.afters) == 0 && s.cases[r.tcase].succ {
			for it, es := range tm.ends {
				if len(es) < 2 {
					continue
				}
				// 同じレコードの項目は、列にする項目の1つの列
				if t := ch.same.of(it); t != it && near[t] {
					continue
				}
				// 手順が作ったレコードの値は、受け取る given の項目の列で言う
				if ch.receivedAs(vl, it) {
					continue
				}
				if _, done := exp[it]; done || !m.afterShown(it, calls, near) {
					continue
				}
				if v, ok := modelInt(r.full, vref{item: it}); ok {
					exp[it] = formatValue(&vl.items[it], v)
					if t.records == nil {
						t.records = expectRecords{}
					}
					t.records.add(it, ch.writtenRecord(vl, it))
					if !containsInt32(t.expects, it) {
						t.expects = append(t.expects, it)
					}
				}
			}
		}
		if len(included) > 0 {
			if row[2] != "" {
				included = append(included, row[2])
			}
			row[2] = strings.Join(included, "。")
		}
		ckey := fmt.Sprint(r.tcase) + "\x00" + row[2] + "\x00" + strings.Join(cellKey, "\x00") + "\x00" + fmt.Sprint(r.afters)
		if seen[ckey] {
			continue
		}
		seen[ckey] = true
		row[1] = num + "-" + rowLetters(nth[num])
		nth[num]++
		t.rows = append(t.rows, row)
		t.cells = append(t.cells, cells)
		t.exps = append(t.exps, exp)
		var ev []string
		for _, e := range each {
			v := "-"
			if r.model != nil && createsEach(&tc.path, e.stmt) {
				md := r.model
				if c := copiedOf[e.coll]; c != nil {
					md = c
				}
				if x := modelValue(vl, md, e.coll, []int32{e.kid}); x != "" {
					v = x
				}
			}
			ev = append(ev, v)
		}
		t.eachVal = append(t.eachVal, ev)
		t.others = append(t.others, r)
		for _, c := range cols {
			if indexCol(t.cols, c) < 0 {
				t.cols = append(t.cols, c)
			}
		}
		if !containsInt(t.cases, r.tcase) {
			t.cases = append(t.cases, r.tcase)
		}
		for _, n := range ch.tableNotes(ch.notes) {
			t.notes = appendUniqueString(t.notes, n)
		}
		for _, n := range notes[r.tcase] {
			t.notes = appendUniqueString(t.notes, "番号"+num+": "+n)
		}
		if r.aim == aimNever && r.never > 0 {
			t.notes = appendUniqueString(t.notes, fmt.Sprintf("番号%sは、手順%dのあとの値では、このテストケースの分岐に到達しない", num, ch.nums.at(r.never)))
		}
	}
	var out []vShapedTable
	// 前の手順の entry は、節のトリガーに無いことがある。その given の名前を付けた項目も、説明で呼ぶ
	allNames := m.allItemNames()
	// 前の手順の列の項目は、その手順の操作の呼び名で言う（シナリオテスト仕様書の、その手順の行と同じ）
	stepNames := map[int32][]string{} // データ項目の表に足す、呼び名ごとの行
	made := map[string]*Model{}
	nameAt := func(ops map[int]map[string]bool, c vCol) string {
		if c.kind != colStep && c.kind != colAfter || len(ops[c.num]) == 0 {
			return ""
		}
		om := m.withSection(sortedIDs(m.sectionAlias), ops[c.num], made)
		if om == m {
			return ""
		}
		it := &om.vals.items[c.item]
		// その手順の操作が呼び名を持たない項目（furumospec の名前になる）は、表の呼び名のまま
		if it.name == it.written {
			return ""
		}
		return it.name
	}
	for _, t := range tables {
		var nums []string
		for _, c := range t.cases {
			nums = append(nums, s.cases[c].num)
		}
		for _, c := range namedInSet(vl, t.cols, t.cells, t.members, kids, t.trig) {
			t.cols = slices.DeleteFunc(t.cols, func(x vCol) bool { return x == c })
			t.notes = slices.DeleteFunc(t.notes, func(n string) bool {
				i, ok := t.itemNotes[n]
				return ok && i == c.item
			})
		}
		sort.Slice(t.expects, func(i, j int) bool { return t.expects[i] < t.expects[j] })
		sort.SliceStable(t.cols, func(x, y int) bool {
			a, c := t.cols[x], t.cols[y]
			ka, kc := colOrder(a, 0), colOrder(c, 0)
			if ka != kc {
				return ka < kc
			}
			if a.kind == colPlain {
				if ra, rc := m.roleOf(&vl.items[a.item]), m.roleOf(&vl.items[c.item]); ra != rc {
					return ra < rc
				}
			}
			if a.item != c.item {
				return a.item < c.item
			}
			return a.nth < c.nth
		})
		heads := []string{"番号", "ID", "テスト条件"}
		for _, c := range t.cols {
			label, col := allNames[c.item], c
			if n := nameAt(t.ops, c); n != "" && c.num != t.trig && n != colName(vl, c, label) {
				head := colHead(vl, col, t.nums, label, kids)
				heads = append(heads, strings.Replace(head, ": "+colName(vl, c, label), ": "+n, 1))
				stepNames[c.item] = appendUniqueString(stepNames[c.item], n)
			} else {
				heads = append(heads, colHead(vl, col, t.nums, label, kids))
				stepNames[c.item] = appendUniqueString(stepNames[c.item], "")
			}
			if !containsInt32(shownItems, c.item) {
				shownItems = append(shownItems, c.item)
			}
		}
		for i := range t.rows {
			for _, c := range t.cols {
				v, ok := t.cells[i][c]
				if !ok {
					v = "-"
				}
				t.rows[i] = append(t.rows[i], v)
			}
		}
		// 集合の条件に合わないレコードの列は、トリガーの時点の集合の列の値に足すレコード
		var nonHeads []string
		var nonCells [][]string
		for _, col := range triggerColumns(t.cols) {
			if vl.items[col.item].kind != vMany {
				continue
			}
			head := colHead(vl, col, t.nums, allNames[col.item], kids)
			prefix := ""
			if col.kind != colPlain {
				prefix = head[:strings.Index(head, ": ")+2]
			}
			for _, x := range m.nonMatchColumns(col.item) {
				var cells []string
				shown := false
				for i := range t.others {
					r := &t.others[i]
					cell := "-"
					if slices.Contains(r.reads, col.item) {
						cell = m.bulkOtherCell(&s.cases[r.tcase], r, x, kids[col.item], m.nonMatchCell(r, x, kids[col.item]))
					}
					cells = append(cells, cell)
					shown = shown || cell != "-"
				}
				if shown {
					nonHeads = append(nonHeads, prefix+x.header+kidsText(vl, col.item, kids))
					nonCells = append(nonCells, cells)
				}
			}
		}
		heads = append(heads, nonHeads...)
		for i := range t.rows {
			for _, cells := range nonCells {
				t.rows[i] = append(t.rows[i], cells[i])
			}
		}
		for _, e := range t.expects {
			name := vl.items[e].name
			if n := allNames[e]; n != "" && name == vl.items[e].written {
				name = n
			}
			heads = append(heads, "期待値: "+t.records.head(&vl.items[e], e, name))
		}
		for i := range t.rows {
			for _, e := range t.expects {
				v, ok := t.exps[i][e]
				if !ok {
					v = "-"
				}
				t.rows[i] = append(t.rows[i], v)
			}
		}
		for _, e := range each {
			heads = append(heads, "期待値: "+e.target)
		}
		for i := range t.rows {
			t.rows[i] = append(t.rows[i], t.eachVal[i]...)
		}
		out = append(out, vShapedTable{nums: strings.Join(nums, "・"), steps: t.text, table: &view.Table{Columns: heads, Rows: t.rows}, notes: t.notes})
	}
	return out, shownItems, stepNames
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func appendUniqueString(xs []string, x string) []string {
	if contains(xs, x) {
		return xs
	}
	return append(xs, x)
}

// 列の並びの順。時点を付けない列、最初の値、手順ごとに入れる値と手順のあとの値、ユースケースのトリガーの入れる値。
func colOrder(c vCol, trig int) int {
	switch c.kind {
	case colPlain:
		return 0
	case colInit:
		return 1
	case colStep:
		return 2 + 2*c.num
	case colExpect:
		return 1 << 20
	}
	return 3 + 2*c.num
}

func indexCol(cols []vCol, c vCol) int {
	for i, x := range cols {
		if x == c {
			return i
		}
	}
	return -1
}

// 列の項目の呼び名。label は、節の操作に無い given の名前を付けた項目の呼び名。
func colName(vl *valueLayer, c vCol, label string) string {
	it := &vl.items[c.item]
	if label != "" && it.name == it.written {
		return label
	}
	return it.name
}

// 手順の番号は、差し込んだあとの番号。手順の値の列は、その手順の前に、その項目を入力欄に入れる行があれば、入れる行の番号。
func colHead(vl *valueLayer, c vCol, sn stepNums, label string, kids map[int32][]int32) string {
	name := colName(vl, c, label) + kidsText(vl, c.item, kids)
	switch c.kind {
	case colInit:
		return "最初: " + name
	case colStep:
		at := sn.enteredAt(c.num, vl.items[c.item].name)
		if c.nth > 0 {
			return fmt.Sprintf("手順%d: %s（%d回目）", at, name, c.nth)
		}
		return fmt.Sprintf("手順%d: %s", at, name)
	case colAfter:
		return fmt.Sprintf("手順%dのあと: %s", sn.at(c.num), name)
	case colExpect:
		return "期待値: " + name
	}
	return name
}

// 一覧の列の見出しに添える、中の項目の名前。「（数量, 金額）」。中の項目が無ければ ""。
func kidsText(vl *valueLayer, item int32, kids map[int32][]int32) string {
	ks := kids[item]
	if len(ks) == 0 {
		return ""
	}
	var ns []string
	for _, k := range ks {
		ns = append(ns, strings.TrimPrefix(vl.items[k].name, vl.items[item].name+"."))
	}
	return "（" + strings.Join(ns, ", ") + "）"
}

// 項目ごとに1つの、トリガーの時点にいちばん近い列。表の列の順。
func triggerColumns(cols []vCol) []vCol {
	var out []vCol
	for _, c := range cols {
		i := slices.IndexFunc(out, func(o vCol) bool { return o.item == c.item })
		if i < 0 {
			out = append(out, c)
		} else if colOrder(c, 0) > colOrder(out[i], 0) {
			out[i] = c
		}
	}
	return out
}

// 表の前の文の、行う手順の部分。「手順1で「ポイントで払う」を行う」。
func chainStepsText(ch *vChain) string {
	var parts []string
	last := 0
	for _, st := range ch.steps {
		if st.num == last || st.label == "" {
			continue
		}
		last = st.num
		parts = append(parts, fmt.Sprintf("手順%dで「%s」を行う", ch.nums.at(st.num), st.label))
	}
	return strings.Join(parts, "、")
}

// つないだ行の、列 c の値。entered は、テストケースが値を入れる入力欄のデータ項目（enteredItems）。トリガーの手順の列で
// 行が読まなくても、例の値にする。集合の組の名前と含まれる文（members）は、トリガーの時点の値だけに付ける
// （含むかは、トリガーの始めで決まる）。
func (m *Model) chainCell(vl *valueLayer, b *vBlock, r *vValRow, c vCol, reads, entered map[int32]bool, kids map[int32][]int32, members []includedGiven) (string, []string) {
	if r.model == nil || c.kind == colExpect {
		return "-", nil
	}
	// 文字列は時点を持たないので、行の値をそのまま書く。書く値は、書いたあとの値と同じ
	if vl.items[c.item].kind == vText {
		switch {
		case c.kind == colStep && c.num != r.chain.trig && r.chain.copiedFrom(c.item, c.num):
			return modelValue(vl, r.model, c.item, nil), nil
		case c.kind == colInit || c.kind == colAfter:
			return modelValue(vl, r.model, c.item, nil), nil
		}
	}
	tm := r.chain.times
	at := int8(0)
	switch c.kind {
	case colInit:
		at = tm.ref(b, vref{item: c.item}, tm.first).at
	case colStep:
		if c.num != r.chain.trig {
			n := 0
			found := false
			for _, st := range r.chain.steps {
				if st.num == c.num && hasAt(r.full, c.item, st.at) {
					n++
					if c.nth == 0 || n == c.nth {
						at, found = st.at, true
						break
					}
				}
			}
			if !found {
				return "-", nil
			}
		} else if !reads[c.item] {
			if entered[c.item] {
				return exampleText(vl, c.item), nil
			}
			return "-", nil
		}
	case colAfter, colPlain:
		if !reads[c.item] && !hasAt(r.full, c.item, 0) {
			return "-", nil
		}
	}
	md := r.full
	if md == nil {
		md = r.model
	}
	if !hasAt(md, c.item, at) {
		return "-", nil
	}
	if at == 0 {
		if k := r.chain.created[c.item]; c.kind == colInit && k > 0 {
			// 手順が作ったレコードを受け取る given は、準備する組に出ないので、含まれることを文で言う。
			// 準備する given は、組に名前が付く
			var prepared []includedGiven
			var made []string
			for _, x := range members {
				if r.chain.madeGivens[x.name] {
					made = append(made, vl.items[c.item].name+"に"+x.subject+"が含まれる")
				} else {
					prepared = append(prepared, x)
				}
			}
			md := withoutCreated(vl, r.model, c.item, k)
			var v string
			var included []string
			if names := r.chain.removed[c.item]; len(names) > 0 {
				v, included = removedValue(vl, withRemoved(md, c.item, names), c.item, kids[c.item], prepared, names)
			} else {
				v, included = setValue(vl, md, c.item, kids[c.item], prepared)
			}
			return v, append(included, made...)
		}
		if names := r.chain.removed[c.item]; c.kind == colInit && len(names) > 0 {
			return removedValue(vl, withRemoved(r.model, c.item, names), c.item, kids[c.item], members, names)
		}
		return setValue(vl, r.model, c.item, kids[c.item], members)
	}
	if names := r.chain.removed[c.item]; c.kind == colInit && len(names) > 0 {
		return removedValue(vl, withRemoved(modelAt(md, at), c.item, names), c.item, kids[c.item], nil, names)
	}
	return modelValue(vl, modelAt(md, at), c.item, kids[c.item]), nil
}

// 一覧の中の項目（補助の項目を除く）。一覧でなければ空。
func listKids(vl *valueLayer, item int32) []int32 {
	if vl.items[item].kind != vMany {
		return nil
	}
	var out []int32
	for i := range vl.items {
		if vl.items[i].parent == item && vl.items[i].aux == 0 {
			out = append(out, int32(i))
		}
	}
	return out
}

func hasAt(md *vModel, item int32, at int8) bool {
	if md == nil {
		return false
	}
	for _, a := range md.ints {
		if a.ref.item == item && a.ref.at == at {
			return true
		}
	}
	for _, a := range md.enums {
		if a.ref.item == item && a.ref.at == at {
			return true
		}
	}
	return false
}

// 値の組のうち、時点 at の値だけを、時点0の値として並べ直したもの（文に出す処理は、時点0の値を読む）。
func modelAt(md *vModel, at int8) *vModel {
	out := &vModel{texts: md.texts, opaque: md.opaque}
	for _, a := range md.ints {
		if a.ref.at == at {
			a.ref.at = 0
			out.ints = append(out.ints, a)
		}
	}
	for _, a := range md.enums {
		if a.ref.at == at {
			a.ref.at = 0
			out.enums = append(out.enums, a)
		}
	}
	return out
}

// 節の行を、前の手順の値をつながない行と、つないだ行（起きない行で、つながなければ起きるものを含む）に分ける。
func splitChained(s vSectionRows) (vSectionRows, []vValRow) {
	var chained []vValRow
	plain := s
	plain.blocks = make([]vRowsOut, len(s.blocks))
	for bi, bo := range s.blocks {
		plain.blocks[bi] = bo
		plain.blocks[bi].rows = nil
		for _, r := range bo.rows {
			if r.chain != nil {
				chained = append(chained, r)
				continue
			}
			plain.blocks[bi].rows = append(plain.blocks[bi].rows, r)
		}
	}
	sort.SliceStable(chained, func(i, j int) bool {
		if chained[i].tcase != chained[j].tcase {
			return chained[i].tcase < chained[j].tcase
		}
		return chained[i].sub < chained[j].sub
	})
	return plain, chained
}

// 表の前の文。節の中に表が2つ以上あれば、どの表にも付ける。1つだけなら、setup で行うシナリオがあるときだけ付ける。
//   - setup で行うシナリオがある表: 「番号1、3: 手順1で「ポイントで払う」を行う」
//   - 導いた手順だけの表: 「番号1: 前の手順でも値を使う」（導いた手順の行の文は、表を分ける見出しにならない）
//   - つながない表: 「番号1、2: 前の手順は値を使わない」
func (x vShapedTable) caption(many bool) string {
	switch {
	case x.steps != "":
		return "番号" + x.nums + ": " + x.steps
	case many:
		return "番号" + x.nums + ": 前の手順でも値を使う"
	}
	return ""
}

// つながない表の前の文。
func plainTableText(sec valueTestSection) string {
	var nums []string
	for _, r := range sec.data.Rows {
		if len(nums) == 0 || nums[len(nums)-1] != r[0] {
			nums = append(nums, r[0])
		}
	}
	return "番号" + strings.Join(nums, "・") + ": 前の手順は値を使わない"
}

// 節のトリガーに無い操作の、given の名前を付けた項目と、条件で選ぶ集合の呼び名。
func (m *Model) allItemNames() map[int32]string {
	names := map[int32]string{}
	if len(m.vals.qualOf) > 0 {
		names = m.qualNames(nil)
	}
	for id, label := range m.collLabels(nil) {
		names[id] = label
	}
	return names
}

// データ項目の表に、つないだ行の表の列に出る項目を足す。前の手順の操作の呼び名で言う列がある項目は、呼び名ごとの行にする
// （names の "" は、表の呼び名）。
func (m *Model) addItemRows(items *view.Table, shown []int32, kids map[int32][]int32, names map[int32][]string) *view.Table {
	vl := m.vals
	if items == nil {
		items = &view.Table{Columns: []string{"データ項目", "説明", "データソース", "範囲", "例"}}
	}
	allNames := m.allItemNames()
	for _, c := range shown {
		it := &vl.items[c]
		// 節のトリガーに無い entry の given の名前を付けた項目も、説明で呼ぶ
		own := colName(vl, vCol{item: c}, allNames[c])
		ns := names[c]
		if ns == nil {
			ns = []string{""}
		}
		for _, name := range ns {
			if name == "" {
				name = own
			}
			if !slices.ContainsFunc(items.Rows, func(r []string) bool { return r[0] == name }) {
				items.Rows = append(items.Rows, []string{name, itemDescribe(it), m.sourceText(it), rangeText(vl, it), exampleText(vl, c)})
			}
			items.Rows = appendElementRows(m, items.Rows, c, name, kids[c])
		}
	}
	return items
}

// 節のテストデータの表の全部（つながない行の表と、つないだ行の表）。
func (sec valueTestSection) tables() []*view.Table {
	var out []*view.Table
	if sec.data != nil {
		out = append(out, sec.data)
	}
	for _, x := range sec.extra {
		out = append(out, x.table)
	}
	return out
}

// E2Eのテストデータの、前の手順のあとでは作れなかったもの。テストケースの全部の行か、境界値か範囲の端の点1つ。
type E2EValueGap struct {
	// テストの system。E2Eのテストデータなら空
	System   string
	File     string
	Line     int
	Scenario string
	Case     string // テストケースの番号（シナリオテスト仕様書の番号。System があれば、その system のもの）
	Step     int    // 値を書いた、いちばん後ろの前の手順の番号（無ければ、分岐を通った、いちばん後ろの前の手順）
	// 作れなかった点の文。空なら、テストケースのどの値も、分岐に到達しない
	Value string
	// 上限で解けず、作れるかどうか分からない
	Unsolved bool
	// つないでいないので出していないときの、集合の呼び名。ほかは空
	Unlinked string
}

// E2EValueGaps は、E2Eのテストデータで、前の手順の after が書いた値のあとでは作れなかったものを返す。
// つながなければ作れるもので、テストケースの順。見る範囲（SetScope）は、終わったら元に戻す。
func (m *Model) E2EValueGaps() []E2EValueGap {
	if m.vals == nil || len(m.vals.blocks) == 0 || !m.anyE2E() {
		return nil
	}
	saved := m.scope
	defer func() { m.scope = saved }()
	m.scope = nil
	return m.stepValueGaps("", m.valueRows(nil))
}

// SystemValueGaps は、E2EValueGaps と同じものを、system ごとのテスト（-system）のテストデータについて返す。
// system の名前の順、system の中はテストケースの順。見る範囲（SetScope）は、終わったら元に戻す。
func (m *Model) SystemValueGaps() []E2EValueGap {
	_, gaps := m.ValueCoverageAndGaps()
	return gaps
}

// いまの見る範囲のテストデータで、前の手順のあとでは作れなかったもの。
func (m *Model) stepValueGaps(system string, secs []vSectionRows) []E2EValueGap {
	var out []E2EValueGap
	for _, s := range secs {
		rw := newRowWriter(s.m.vals)
		gap := func(ci, step int, value string, unsolved bool, unlinked string) {
			tc := s.cases[ci]
			g := E2EValueGap{System: system, Case: tc.num, Step: tc.nums.at(step), Value: value, Unsolved: unsolved, Unlinked: unlinked}
			if tc.scen != nil {
				g.File, g.Line = tc.scen.Pos()
				g.Scenario = tc.scen.Name
			}
			for _, x := range out {
				if x == g {
					return
				}
			}
			out = append(out, g)
		}
		for _, bo := range s.blocks {
			for _, r := range bo.rows {
				if r.aim == aimNever && r.never > 0 {
					gap(r.tcase, r.never, "", false, "")
				}
			}
			for _, b := range bo.blocked {
				value := ""
				if !b.whole {
					value = rw.rowCondition(&vValRow{cites: []vCite{b.cite}})
				}
				gap(b.tcase, b.step, value, b.unsolved, b.unlinked)
			}
		}
	}
	return out
}

// 項目 item（か、同じレコードの項目）に、前の手順が書いた文字列。
func (ch *vChain) copiedText(item int32) (textCopy, bool) {
	for i, c := range ch.copied {
		if i == item || ch.same.of(i) == item {
			return c, true
		}
	}
	return textCopy{}, false
}

// 手順 num が、項目 from の値を、文字列の項目に書くか。
func (ch *vChain) copiedFrom(from int32, num int) bool {
	for _, c := range ch.copied {
		if c.from.item == from && c.num == num {
			return true
		}
	}
	return false
}

// 手順 st で、項目 item を after が書くだけで、条件も式も読まないか。
func (vl *valueLayer) writtenOnly(st chainStep, item int32) bool {
	written := false
	var reads []int32
	for _, h := range st.hits {
		for _, row := range vl.points[h.point].rows {
			reads = exprItems(row.expr, reads)
		}
	}
	for _, ar := range st.afters {
		a := vl.blocks[ar.block].afters[ar.idx]
		// afterReads は書く先も含むので、式が読む項目だけを集める
		for _, t := range a.tos {
			written = written || vl.unqualified(t.item) == item
			reads = operandItems(t.val, reads)
		}
	}
	return written && !slices.ContainsFunc(reads, func(r int32) bool { return r >= 0 && vl.unqualified(r) == item })
}

// 前の手順が消すレコードを足した、最初の集合の値。消すレコードは、値の組があれば組に名前が付く。件数だけの欄は、
// 欄の中で「（「取り消す予約」を含む）」と言う。テスト条件の欄には出さない（テスト条件はトリガーの時点を言うが、
// 消すレコードは、その時点の集合に含まれない）。
func removedValue(vl *valueLayer, md *vModel, c int32, kids []int32, members, removed []includedGiven) (string, []string) {
	v, included := setValue(vl, md, c, kids, append(slices.Clip(members), removed...))
	var unnamed []string
	for _, x := range removed {
		text := vl.items[c].name + "に" + x.subject + "が含まれる"
		if i := slices.Index(included, text); i >= 0 {
			included = slices.Delete(included, i, i+1)
			unnamed = append(unnamed, x.subject)
		}
	}
	if len(unnamed) > 0 {
		v += "（" + strings.Join(unnamed, "と") + "を含む）"
	}
	return v, included
}

// 準備する1件の given の値の列のうち、値が、同じ行の集合の欄の、その given の名前が付いた組に出ているもの。
// 同じ値を2回言わないので、列を出さない。値を持つ行が全部そうである列だけ。
func namedInSet(vl *valueLayer, cols []vCol, cells []map[vCol]string, members []map[int32][]includedGiven, kids map[int32][]int32, trig int) []vCol {
	var out []vCol
	for _, c := range cols {
		it := &vl.items[c.item]
		if it.qual == "" || c.kind == colStep && c.num != trig || c.kind == colAfter || c.kind == colExpect {
			continue
		}
		base := vl.unqualified(c.item)
		named := func(i int) bool {
			return slices.ContainsFunc(cols, func(s vCol) bool {
				if s == c || !slices.ContainsFunc(kids[s.item], func(k int32) bool { return vl.unqualified(vl.items[k].base) == base }) {
					return false
				}
				return slices.ContainsFunc(members[i][s.item], func(x includedGiven) bool {
					return x.name == it.qual && strings.Contains(cells[i][s], "("+x.subject)
				})
			})
		}
		found, all := false, true
		for i := range cells {
			if v := cells[i][c]; v != "" && v != "-" {
				found = true
				all = all && named(i)
			}
		}
		if found && all {
			out = append(out, c)
		}
	}
	return out
}

// 前の手順の after が項目 it に書くレコードが、作る1件だけなら、その呼び名。
func (ch *vChain) writtenRecord(vl *valueLayer, it int32) string {
	records := expectRecords{}
	for _, st := range ch.steps {
		for _, ar := range st.afters {
			for _, t := range vl.blocks[ar.block].afters[ar.idx].tos {
				if t.item == it {
					records.add(it, t.record)
				}
			}
		}
	}
	return records[it]
}
