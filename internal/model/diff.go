package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 変更の前と後のfurumospecから、変更点だけを載せた文書を作る。
//
// 文書は、全部を載せる形と、変更点だけを載せる形の、2通りで出せる。こちらは、変更点だけの形。
// 文書の種類は、全部を載せる形と同じ。1つの文書にまとめない。読む人が、文書ごとに違う。
// シーケンス図の変更点は、設計の変更をレビューする人が読む。テストケースの変更点は、テストする人が読む。
//
// 比べるのは、文書の中身。出力したMarkdownの文字ではない。scenarioが1つ増えると、番号と記号がずれて、
// 文字の上では、ほぼ全部の行が変わって見える。
//
// 変わっていないものは、出さない。変更の無い文書は、文書ごと出さない。
func DiffViews(before, after *Model) []view.Doc {
	return DiffViewsOf(before, after, "")
}

// DiffViewsOf は、only の種類の変更点の文書を返す。only が "" なら全部。
// テストデータの差分は、テストデータを2回導くので、頼まれたときだけ作る。
func DiffViewsOf(before, after *Model, only string) []view.Doc {
	blocks := func(d *view.Doc) func(string) *view.Block {
		at := map[string]int{}
		return func(title string) *view.Block {
			i, ok := at[title]
			if !ok {
				i = len(d.Blocks)
				at[title] = i
				d.Blocks = append(d.Blocks, view.Block{Title: title})
			}
			return &d.Blocks[i]
		}
	}
	// シーケンス図。変わったscenarioの、流れの全体を出して、変わったところに、「追加」「削除」のラベルを付ける。
	// 変わったところだけを抜き出すと、前後が分からず、何が変わったのかを読めない。
	seqs := view.Doc{
		ID:      "sequences.diff",
		Title:   "シーケンス図（変更点）",
		Readers: "設計の変更をレビューする人",
		Purpose: "変更が意図したとおりで、意図していない変更が混ざっていないことを確かめる",
	}
	diffSequences(before, after, blocks(&seqs))
	// シナリオテスト仕様書。この変更でテストするもの。
	tests := view.Doc{
		ID:      "scenario-tests.diff",
		Title:   "シナリオテスト仕様書（変更点）",
		Readers: "テスター、実装者",
		Purpose: "この変更で実施するテストを読み取る",
	}
	// シナリオテストの差分。テストケースの、追加、変更、削除。
	// シナリオテスト仕様書の変更点とは、目的が違うので、別の文書にする。
	// あちらは、この変更で実施するテストを知るためのもの。こちらは、テストケースの何が変わったかを知るためのもの。
	changes := view.Doc{
		ID:      "scenario-test-changes.diff",
		Title:   "シナリオテストの差分",
		Readers: "テスター、実装者",
		Purpose: "この変更で、テストケースの何が増えて、何が変わって、何が無くなったかを知る",
	}
	diffTests(before, after, blocks(&tests), blocks(&changes))
	// テストデータの差分。テスト条件を変えたあとに、値と期待値が変わった行を知り、直すテストを決める。
	data := view.Doc{
		ID:      "test-data.diff",
		Title:   "テストデータの差分",
		Readers: "テストを書く人とAI、テスター",
		Purpose: "この変更で、テストデータのどの行の、テスト条件と値が変わったかを知り、直すテストを決める",
	}
	if only == "" || only == "test-data" {
		diffValueTests(before, after, blocks(&data))
	}
	// 未決事項の一覧には、変更点だけの形を作らない。設計そのものではなく、設計の、いまの残りの状態。
	// レビューするのは、設計の変更のほうで、残りの一覧の増減ではない。
	var out []view.Doc
	// 並びは、全部を載せる文書と同じ。画面の構成、画面遷移図、シーケンス図、シナリオテスト仕様書。
	for _, d := range []view.Doc{diffScreens(before, after), diffNavigation(before, after), seqs, tests, changes, data} {
		if len(d.Blocks) > 0 {
			out = append(out, d)
		}
	}
	return out
}

// scenarioを、変更の前後で突き合わせるための名前。usecase、トリガー、scenarioの名前で決める。
// 名前を変えたscenarioは、無くなって、増えたものとして出る。
func seqKey(sq sequence) string {
	return sq.usecase.Name + "\x00" + strings.Join(sq.from.Path, ".") + "\x00" + sq.scen.Name
}

func stepKey(st view.Step) string {
	return fmt.Sprintf("%s|%s|%s|%s|%v", st.Kind, st.From, st.To, st.Label, st.Fail)
}

// シーケンス図の変更点。usecaseごとに、追加したscenario、流れを変更したscenario、削除したscenarioを出す。
// 見出しの先頭に、「追加: 」「変更: 」「削除: 」と書く。
func diffSequences(before, after *Model, block func(string) *view.Block) {
	old := map[string]sequence{}
	for _, sq := range before.seqs {
		old[seqKey(sq)] = sq
	}
	seen := map[string]bool{}
	for _, sq := range after.seqs {
		key := seqKey(sq)
		seen[key] = true
		seq := after.seqView(sq)
		prev, ok := old[key]
		if !ok {
			blk := block(after.usecaseTitle(sq.usecase))
			blk.Sub = append(blk.Sub, view.Block{Title: "追加: " + sq.scen.Name, Seq: seq})
			continue
		}
		if merged, changed := mergeSteps(before.seqView(prev), seq); changed {
			blk := block(after.usecaseTitle(sq.usecase))
			blk.Sub = append(blk.Sub, view.Block{Title: "変更: " + sq.scen.Name, Seq: merged})
		}
	}
	for _, sq := range before.seqs {
		if !seen[seqKey(sq)] {
			blk := block(before.usecaseTitle(sq.usecase))
			blk.Sub = append(blk.Sub, view.Block{Title: "削除: " + sq.scen.Name, Seq: before.seqView(sq)})
		}
	}
}

// 変更の前と後の流れを、1つの流れにまとめる。後にだけある段階は「追加」、前にだけある段階は「削除」とする。
// 削除した段階も、元あった位置に入れる。どこから無くなったのかが、図で分かる。
// 2つの流れに共通の、最も長い並びを求めて、そこに入らない段階を、変わったものとする。
// 2つ目の戻り値は、変わった段階があるかどうか。
func mergeSteps(before, after *view.Sequence) (*view.Sequence, bool) {
	a, b := before.Steps, after.Steps
	// lcs[i][j]は、a[i:]とb[j:]に共通の並びの、最も長いものの長さ。
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			switch {
			case stepKey(a[i]) == stepKey(b[j]):
				lcs[i][j] = lcs[i+1][j+1] + 1
			case lcs[i+1][j] >= lcs[i][j+1]:
				lcs[i][j] = lcs[i+1][j]
			default:
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}
	out := &view.Sequence{Participants: after.Participants}
	// 削除した段階にだけ出る参加者を、足す。
	known := map[string]bool{}
	for _, p := range out.Participants {
		known[p.Name] = true
	}
	for _, p := range before.Participants {
		if !known[p.Name] {
			out.Participants = append(out.Participants, p)
		}
	}
	changed := false
	add := func(st view.Step, change string) {
		st.Change = change
		changed = changed || change != ""
		out.Steps = append(out.Steps, st)
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && stepKey(a[i]) == stepKey(b[j]):
			add(b[j], "")
			i, j = i+1, j+1
		case j == len(b) || i < len(a) && lcs[i+1][j] >= lcs[i][j+1]:
			add(a[i], "削除")
			i++
		default:
			add(b[j], "追加")
			j++
		}
	}
	return out, changed
}

// この変更でテストするもの。トリガーごとに、追加したテストケースと、変更したテストケースを、変更の後の中身で出す。
// 変わっていないテストケースと、削除したテストケースは、出さない。
//
// 読む人は、この一覧のテストを実施する。テストを実施する観点の文書で、どのテストを新しく書き、
// どのテストを直すかは、示さない。どこが変わったかを、セルごとに示す形は、やめた。
//
// 比べるのは、テストケースの中身。番号と、前提の記号は、比べない。scenarioを1つ足すと、どちらもずれる。
// 同じscenarioのテストケースどうしを、中身の近いものから組にする。組にならなかったものが、追加と削除。
// シナリオテスト仕様書に載せるシナリオを、usecase とトリガーごとにまとめる。鍵は、usecase の名前とトリガー。
func (m *Model) testSeqGroups() (keys []string, by map[string][]sequence) {
	by = map[string][]sequence{}
	for _, sq := range m.seqs {
		// 載せるシナリオは、シナリオテスト仕様書と同じ。E2Eテストでは、e2eの指定のあるもので、中身のあるsystemから呼ばれるentryのトリガーを除く。
		if m.calledInside(sq.from) || !m.listed(sq.scen) {
			continue
		}
		key := sq.usecase.Name + "\x00" + strings.Join(sq.from.Path, ".")
		if by[key] == nil {
			keys = append(keys, key)
		}
		by[key] = append(by[key], sq)
	}
	return keys, by
}

func diffTests(before, after *Model, block, changeBlock func(string) *view.Block) {
	oldKeys, oldBy := before.testSeqGroups()
	newKeys, newBy := after.testSeqGroups()
	keys := newKeys
	for _, k := range oldKeys {
		if newBy[k] == nil {
			keys = append(keys, k)
		}
	}
	for _, key := range keys {
		var oldRows, newRows []testRow
		seqs, owner := newBy[key], after
		if len(oldBy[key]) > 0 {
			oldRows = before.testRows(oldBy[key])
		}
		if len(seqs) > 0 {
			newRows = after.testRows(seqs)
		} else {
			seqs, owner = oldBy[key], before
		}
		title := owner.usecaseTitle(seqs[0].usecase)
		changes, tables := diffTestRows(oldRows, newRows)
		var oldCh, newCh caseChains
		if len(oldBy[key]) > 0 {
			oldCh = before.caseChainsOf(oldBy[key][0].from, oldBy[key][0].usecase)
		}
		if len(newBy[key]) > 0 {
			newCh = after.caseChainsOf(newBy[key][0].from, newBy[key][0].usecase)
		}
		changes = untestedChanges(changes, oldCh, newCh)
		// どちらの文書も、シナリオテスト仕様書と同じ構成。トリガーを複数持つusecaseは、トリガーごとに分ける。
		if changes != nil {
			blk := changeBlock(title)
			if seqs[0].from.HasBlock {
				blk.Sub = append(blk.Sub, view.Block{Title: "操作: " + seqs[0].trigger, Table: changes})
			} else {
				blk.Table = changes
			}
		}
		if len(tables) == 0 {
			continue
		}
		blk := block(title)
		if seqs[0].from.HasBlock {
			blk.Sub = append(blk.Sub, view.Block{Title: "操作: " + seqs[0].trigger, Sub: tables})
		} else {
			blk.Sub = append(blk.Sub, tables...)
		}
	}
}

// トリガー1つについて、この変更でテストするものを、表にする。事前条件と、テストケース。
// シナリオテスト仕様書と同じ形。変わったテストケースが無ければ、nilを返す。
// 1つ目の戻り値は、テストケースの差分の表。2つ目は、実施するテストの表。
func diffTestRows(oldRows, newRows []testRow) (*view.Table, []view.Block) {
	texts := testRowTexts
	pair, used := pairTestRows(oldRows, newRows)
	// 載せるのは、追加したテストケースと、変更したテストケース。変更の後の中身を、そのまま書く。
	// 削除したテストケースは、載せない。テストするものではない。
	// 追加か変更かは、書かない。どちらでも、テストする人がすることは、そのテストをすること。
	var list []testRow
	// テストケースの差分。追加、変更、削除を、1行ずつ書く。変更は、変わったところを、項目ごとに書く。
	// 実施するテストの一覧とは、別の文書にする。一覧は、変更の後の中身を、そのまま読むためのもの。
	// 差分は、何が増えて、何が変わって、何が無くなったかを知るためのもの。
	changes := &view.Table{Columns: []string{"番号", "変更", "シナリオ", "変わったところ"}}
	// 複数行の項目を、行ごとに比べる。後にだけある行に「追加」、前にだけある行に「削除」と付ける。
	field := func(name, before, after string) []string {
		split := func(v string) []string {
			if v == "" {
				return nil
			}
			return strings.Split(v, "\n")
		}
		old, cur := split(before), split(after)
		var out []string
		for _, l := range cur {
			if !contains(old, l) {
				out = append(out, name+": "+added(l))
			}
		}
		for _, l := range old {
			if !contains(cur, l) {
				out = append(out, name+": "+struck(l))
			}
		}
		return out
	}
	for i, r := range newRows {
		j, ok := pair[i]
		if !ok {
			list = append(list, r)
			changes.Rows = append(changes.Rows, []string{r.num, "追加", r.scen, ""})
			continue
		}
		o := oldRows[j]
		diff := field("事前条件", strings.Join(texts(o), "\n"), strings.Join(texts(r), "\n"))
		diff = append(diff, field("手順", cellItems(o.action), cellItems(r.action))...)
		diff = append(diff, field("期待結果", cellItems(o.expect), cellItems(r.expect))...)
		diff = append(diff, field("事後条件", cellItems(o.state), cellItems(r.state))...)
		if len(diff) > 0 {
			list = append(list, r)
			changes.Rows = append(changes.Rows, []string{r.num, "変更", r.scen, strings.Join(diff, "\n")})
		}
	}
	gone := 0
	for j, o := range oldRows {
		if used[j] {
			continue
		}
		// 削除したテストケースには、変更の後の番号が無い。どのテストケースかが分かるように、前提と期待を書く。
		gone++
		what := append(texts(o), strings.Split(cellItems(o.expect), "\n")...)
		changes.Rows = append(changes.Rows, []string{fmt.Sprintf("削除-%d", gone), "削除", o.scen, struck(strings.Join(what, "。"))})
	}
	if len(changes.Rows) == 0 {
		return nil, nil
	}
	if len(list) == 0 {
		return changes, nil
	}
	var numbered []numConds
	for _, r := range list {
		numbered = append(numbered, numConds{r.num, r.pre, strings.Count(r.action, rowSep) + 1})
	}
	pre, symbols := preSymbols(numbered)
	cases := &view.Table{Columns: []string{"番号", "シナリオ", "事前条件", "手順", "期待結果", "事後条件"}}
	defer func() { omitSameScenario(cases.Rows) }()
	for i, r := range list {
		refs := preCell(symbols, numbered[i])
		cases.Rows = append(cases.Rows, caseRows(r.num, r.scen, refs, r.action, r.expect, r.state)...)
	}
	out := []view.Block{{Title: "テストケース", Table: cases}}
	if len(pre.Rows) > 0 {
		out = []view.Block{{Title: "事前条件", Table: pre}, out[0]}
	}
	return changes, out
}

// 変更点の文書での、追加したものと、削除したものの書き方。表の中の削除したものには、打消し線も引く。
// ラベルだけでは、表の中で見つけにくい。図の中では、打消し線を引けないので、ラベルだけにする。
func added(text string) string   { return "【追加】" + text }
func deleted(text string) string { return "【削除】" + text }
func struck(text string) string {
	if text == "" {
		return ""
	}
	return "【削除】~~" + text + "~~"
}

// 画面遷移図の変更点。systemごとに、全体の図と、遷移の一覧を出す。
// 図は、全体を描いて、追加した画面と矢印、削除した画面と矢印に、ラベルを付ける。削除した矢印は、点線にする。
// 遷移の一覧は、追加した行、削除した行、遷移先が変わった行だけを載せる。
func diffNavigation(before, after *Model) view.Doc {
	d := view.Doc{
		ID:      "navigation.diff",
		Title:   "画面遷移図（変更点）",
		Readers: "デザイナー、PdM",
		Purpose: "画面遷移の変更が、意図したとおりであることを確かめる",
	}
	old := map[string]view.Block{}
	for _, blk := range before.navigationDoc().Blocks {
		old[blk.Title] = blk
	}
	seen := map[string]bool{}
	one := func(title string, prev, cur *view.Block) {
		var og, ng *view.Graph
		var ot, nt *view.Table
		if prev != nil {
			og, ot = prev.Sub[0].Graph, prev.Sub[1].Table
		}
		if cur != nil {
			ng, nt = cur.Sub[0].Graph, cur.Sub[1].Table
		}
		blk := view.Block{Title: title}
		if g, changed := mergeGraphs(og, ng); changed {
			blk.Sub = append(blk.Sub, view.Block{Title: "全体", Graph: g})
		}
		if t := diffRows(ot, nt, 2); len(t.Rows) > 0 {
			blk.Sub = append(blk.Sub, view.Block{Title: "遷移の一覧", Table: t})
		}
		if len(blk.Sub) > 0 {
			d.Blocks = append(d.Blocks, blk)
		}
	}
	for _, blk := range after.navigationDoc().Blocks {
		blk := blk
		seen[blk.Title] = true
		if prev, ok := old[blk.Title]; ok {
			one(blk.Title, &prev, &blk)
		} else {
			one(blk.Title, nil, &blk)
		}
	}
	for _, blk := range before.navigationDoc().Blocks {
		blk := blk
		if !seen[blk.Title] {
			one(blk.Title, &blk, nil)
		}
	}
	return d
}

// 変更の前と後のグラフを、1つにまとめる。後にだけあるノードとエッジに「追加」、前にだけあるものに「削除」と付ける。
// 削除したエッジは、点線にする。2つ目の戻り値は、変わったものがあるかどうか。
func mergeGraphs(before, after *view.Graph) (*view.Graph, bool) {
	if before == nil {
		before = &view.Graph{}
	}
	if after == nil {
		after = &view.Graph{}
	}
	whole := len(before.Nodes) == 0 || len(after.Nodes) == 0 // systemごと、追加したか、削除した
	had, has := map[string]bool{}, map[string]bool{}
	for _, n := range before.Nodes {
		had[n.ID] = true
	}
	for _, n := range after.Nodes {
		has[n.ID] = true
	}
	edge := func(e view.Edge) [2]string { return [2]string{e.From, e.To} }
	hadEdge, hasEdge := map[[2]string]bool{}, map[[2]string]bool{}
	for _, e := range before.Edges {
		hadEdge[edge(e)] = true
	}
	for _, e := range after.Edges {
		hasEdge[edge(e)] = true
	}
	out := &view.Graph{}
	changed := whole
	for _, n := range after.Nodes {
		if !had[n.ID] && !whole {
			n.Label = added(n.Label)
			changed = true
		}
		out.Nodes = append(out.Nodes, n)
	}
	for _, n := range before.Nodes {
		if !has[n.ID] {
			if !whole {
				n.Label = deleted(n.Label)
			}
			changed = true
			out.Nodes = append(out.Nodes, n)
		}
	}
	for _, e := range after.Edges {
		if !hadEdge[edge(e)] && !whole {
			e.Label = added(e.Label)
			changed = true
		}
		out.Edges = append(out.Edges, e)
	}
	for _, e := range before.Edges {
		if !hasEdge[edge(e)] {
			if !whole {
				e.Label, e.Kind = deleted(e.Label), "dashed"
			}
			changed = true
			out.Edges = append(out.Edges, e)
		}
	}
	return out, changed
}

// 変更の前と後の表を、行ごとに比べる。先頭のkeys個の列が同じ行を、同じ行とする。
// 追加した行、削除した行、ほかの列が変わった行だけを、載せる。
func diffRows(before, after *view.Table, keys int) *view.Table {
	out := &view.Table{}
	index := func(t *view.Table) (order []string, rows map[string][]string) {
		rows = map[string][]string{}
		if t == nil {
			return nil, rows
		}
		out.Columns = t.Columns
		count := map[string]int{}
		for _, r := range t.Rows {
			k := strings.Join(r[:keys], "\x00")
			count[k]++
			k = fmt.Sprintf("%s\x00%d", k, count[k])
			order = append(order, k)
			rows[k] = r
		}
		return order, rows
	}
	oldOrder, old := index(before)
	newOrder, cur := index(after)
	for _, k := range newOrder {
		r, o := cur[k], old[k]
		switch {
		case o == nil:
			row := append([]string(nil), r...)
			row[keys-1] = added(row[keys-1])
			out.Rows = append(out.Rows, row)
		case strings.Join(r, "\x00") != strings.Join(o, "\x00"):
			row := append([]string(nil), r...)
			for i := keys; i < len(r); i++ {
				if r[i] != o[i] {
					var parts []string
					if o[i] != "" {
						parts = append(parts, struck(o[i]))
					}
					if r[i] != "" {
						parts = append(parts, added(r[i]))
					}
					row[i] = strings.Join(parts, "\n")
				}
			}
			out.Rows = append(out.Rows, row)
		}
	}
	for _, k := range oldOrder {
		if cur[k] == nil {
			row := append([]string(nil), old[k]...)
			for i := keys - 1; i < len(row); i++ {
				row[i] = struck(row[i])
			}
			out.Rows = append(out.Rows, row)
		}
	}
	return out
}

// 画面の構成の変更点。systemごとに、画面の入れ子の全体を出して、追加した行と、削除した行に、ラベルを付ける。
func diffScreens(before, after *Model) view.Doc {
	d := view.Doc{
		ID:      "screens.diff",
		Title:   "画面の構成（変更点）",
		Readers: "デザイナー、PdM",
		Purpose: "画面の入れ子の変更が、意図したとおりであることを確かめる",
	}
	old := map[string][]view.Branch{}
	for _, blk := range before.screensDoc().Blocks {
		old[blk.Title] = blk.Tree
	}
	seen := map[string]bool{}
	for _, blk := range after.screensDoc().Blocks {
		seen[blk.Title] = true
		if tree, changed := mergeTrees(old[blk.Title], blk.Tree); changed {
			d.Blocks = append(d.Blocks, view.Block{Title: blk.Title, Tree: tree})
		}
	}
	for _, blk := range before.screensDoc().Blocks {
		if !seen[blk.Title] {
			tree, _ := mergeTrees(blk.Tree, nil)
			d.Blocks = append(d.Blocks, view.Block{Title: blk.Title, Tree: tree})
		}
	}
	return d
}

// 変更の前と後の木を、1つにまとめる。同じ文の行を、同じ行とする。
// 後にだけある行に「追加」、前にだけある行に「削除」と付ける。中の行にも、同じラベルを付ける。
func mergeTrees(before, after []view.Branch) ([]view.Branch, bool) {
	var mark func(list []view.Branch, label func(string) string) []view.Branch
	mark = func(list []view.Branch, label func(string) string) []view.Branch {
		var out []view.Branch
		for _, b := range list {
			out = append(out, view.Branch{Label: label(b.Label), Children: mark(b.Children, label)})
		}
		return out
	}
	old := map[string]view.Branch{}
	for _, b := range before {
		old[b.Label] = b
	}
	has := map[string]bool{}
	var out []view.Branch
	changed := false
	for _, b := range after {
		has[b.Label] = true
		o, ok := old[b.Label]
		if !ok {
			out = append(out, mark([]view.Branch{b}, added)...)
			changed = true
			continue
		}
		kids, c := mergeTrees(o.Children, b.Children)
		changed = changed || c
		out = append(out, view.Branch{Label: b.Label, Children: kids})
	}
	for _, b := range before {
		if !has[b.Label] {
			out = append(out, mark([]view.Branch{b}, struck)...)
			changed = true
		}
	}
	return out, changed
}

// テストケースの事前条件の文。
func testRowTexts(r testRow) []string {
	var out []string
	for _, c := range r.pre {
		out = append(out, c.text)
	}
	return out
}

// 同じscenarioのテストケースどうしを、中身の近いものから組にする。後のテストケースの位置 → 前のテストケースの位置と、組になった前のテストケースの位置。
func pairTestRows(oldRows, newRows []testRow) (map[int]int, map[int]bool) {
	texts := testRowTexts
	near := func(a, b testRow) int {
		n := 0
		for _, t := range texts(a) {
			if contains(texts(b), t) {
				n += 2
			}
		}
		for _, eq := range []bool{a.action == b.action, a.expect == b.expect, a.expect == b.expect, a.state == b.state} {
			if eq {
				n++
			}
		}
		return n
	}
	pair := map[int]int{} // 後のテストケース → 前のテストケース
	used := map[int]bool{}
	for {
		best, bi, bj := -1, -1, -1
		for i, a := range newRows {
			if _, ok := pair[i]; ok {
				continue
			}
			for j, b := range oldRows {
				if used[j] || a.scen != b.scen {
					continue
				}
				if n := near(a, b); n > best {
					best, bi, bj = n, i, j
				}
			}
		}
		if bi < 0 {
			break
		}
		pair[bi], used[bj] = bj, true
	}
	return pair, used
}

// usecase のトリガー1つの、case の並び（入れ子の case の条件を、外から順に「 > 」でつないだもの）ごとの、scenario の名前と untested の理由。
type caseChains struct {
	scen     map[string]string // scenario の名前から、case の並び
	untested map[string]string // case の並びから、untested の理由
	texts    map[string]string // case の並びから、その条件の文（差分の文書に書く）
	order    []string          // untested の case の並びの、書いた順
}

func (m *Model) caseChainsOf(from *syntax.From, u *syntax.Usecase) caseChains {
	cc := caseChains{scen: map[string]string{}, untested: map[string]string{}, texts: map[string]string{}}
	items := u.Items
	if from.HasBlock {
		items = from.Items
	}
	var walk func(items []syntax.Item, keys, texts []string)
	walk = func(items []syntax.Item, keys, texts []string) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Case:
				k, t := "leave rest", "ほかの画面から戻る、ほかの経路"
				switch {
				case it.Cancel && it.Cond != nil:
					k = strings.Join(it.Cond.Path, ".") + " is cancel"
					t = "「" + strings.Join(it.Cond.Path, ".") + "」を止めた"
				case it.Cond != nil:
					k = strings.Join(it.Cond.Path, ".") + " is " + strings.Join(it.Cond.Values, " | ")
					t = m.caseCondText(it.Cond)
				}
				walk(it.Items, append(keys[:len(keys):len(keys)], k), append(texts[:len(texts):len(texts)], t))
			case *syntax.Scenario:
				k := strings.Join(keys, " > ")
				if it.Untested {
					if _, ok := cc.untested[k]; !ok {
						cc.order = append(cc.order, k)
					}
					cc.untested[k] = it.Reason
					cc.texts[k] = strings.Join(texts, "。")
				} else {
					cc.scen[it.Name] = k
				}
			}
		}
	}
	walk(items, nil, nil)
	return cc
}

// case の条件1つの文。呼び出しの結果なら「決済の「請求する」の結果が「失敗」」、state なら値の describe か、名前と値。
// 文の並びは「。」でつなぐので、1つの条件の中の「または」は、テスト仕様書の事前条件と同じ形にする
func (m *Model) caseCondText(a *syntax.Atom) string {
	c := pathCond{subject: strings.Join(a.Path, "."), value: strings.Join(a.Values, " | "), quant: a.Quant}
	if len(a.Path) == 2 && m.Systems[a.Path[0]] != nil {
		return a.Path[0] + "の「" + a.Path[1] + "」の結果が「" + strings.Join(a.Values, "」か「") + "」"
	}
	// state の値に describe があれば、その文（テスト仕様書の事前条件と同じ）
	if len(a.Path) == 2 && a.Quant == "" && !a.Not {
		if st := m.entityState(a.Path[0], a.Path[1]); st != nil {
			var texts []string
			for _, name := range a.Values {
				i := valueIndex(st, name)
				if i == absent || describeOf(st.Values[i]) == "" {
					texts = nil
					break
				}
				texts = append(texts, describeOf(st.Values[i]))
			}
			if len(texts) > 0 {
				return strings.Join(texts, "。または、")
			}
		}
	}
	return c.sentence()
}

// テストケースの差分の表に、untested の変更を足す。scenario を untested に替えたときは、そのテストケースの削除の行を
// 「テスト対象外にした」にし、理由を添える。同じ分岐の untested の理由だけを変えたときは、テストケースの無い「変更」の行にする。
// drift のハッシュは、untested の理由を含めない（変えない）。
func untestedChanges(changes *view.Table, oldCh, newCh caseChains) *view.Table {
	reason := func(r string) string { return "テスト対象外の理由: " + r }
	if changes != nil {
		for _, row := range changes.Rows {
			if row[1] != "削除" {
				continue
			}
			k, ok := oldCh.scen[row[2]]
			if _, still := newCh.scen[row[2]]; !ok || still {
				continue
			}
			if r, ok := newCh.untested[k]; ok {
				row[1] = "テスト対象外にした"
				row[3] = reason(r) + "\n" + row[3]
			}
		}
	}
	for _, k := range newCh.order {
		old, ok := oldCh.untested[k]
		if !ok || old == newCh.untested[k] {
			continue
		}
		if changes == nil {
			changes = &view.Table{Columns: []string{"番号", "変更", "シナリオ", "変わったところ"}}
		}
		changes.Rows = append(changes.Rows, []string{"-", "変更", "（テスト対象外: " + newCh.texts[k] + "）",
			reason(added(newCh.untested[k])) + "\n" + reason(struck(old))})
	}
	return changes
}
