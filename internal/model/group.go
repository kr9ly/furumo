package model

import (
	"fmt"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// usecaseのまとまり（group）。テスト仕様書とシーケンス図を、groupごとのファイルに分けるために書く。
//
// groupを1つでも書いたら、全部のusecaseを、どれかのgroupに入れる。入れていないusecaseがあると、
// そのusecaseの仕様書を、どのファイルにも出せないため。
// 同じ名前のgroupは、systemと同じく、1つにまとめる。describeは、どれか1つのブロックに書く。

// groupのブロック1つを、同じ名前のgroupに足す。
func (m *Model) addGroup(decl *syntax.Group) {
	if m.groupOf == nil {
		m.groupOf = map[*syntax.Usecase]*Group{}
	}
	var g *Group
	for _, x := range m.Groups {
		if x.Name == decl.Name {
			g = x
		}
	}
	if g == nil {
		g = &Group{Name: decl.Name, Decl: decl}
		m.Groups = append(m.Groups, g)
	}
	for _, it := range decl.Items {
		switch it := it.(type) {
		case *syntax.Describe:
			switch {
			case g.Describe == "":
				g.Describe = it.Text
			case g.Describe != it.Text:
				m.errf(it, "group %q already has a different describe. write describe in only one group block", decl.Name)
			}
		case *syntax.Usecase:
			m.Usecases = append(m.Usecases, it)
			m.groupOf[it] = g
			g.Usecases = append(g.Usecases, it)
		}
	}
}

// groupを書いたのに、どのgroupにも入っていないusecaseを、エラーにする。
// 仕様書のファイルの名前が重なるgroupも、エラーにする。全体の目次のREADME.mdと、ファイルの名前に使えない文字を「_」にした結果。
func (m *Model) checkGroups() {
	if len(m.Groups) == 0 {
		return
	}
	files := map[string]*Group{"README.md": nil}
	for _, g := range m.Groups {
		file := groupFile(g.Name)
		if other, ok := files[file]; ok {
			if other == nil {
				m.errf(g.Decl, "group %q: its spec file would be %s, which is the index file. rename the group", g.Name, file)
			} else {
				m.errf(g.Decl, "group %q: its spec file would be %s, the same as group %q. rename one of them", g.Name, file, other.Name)
			}
			continue
		}
		files[file] = g
	}
	for _, u := range m.Usecases {
		if m.groupOf[u] == nil {
			m.errf(u, "usecase %q is not in any group. once a group is written, every usecase goes in a group. write it inside \"group 名前 { }\"", u.Name)
		}
	}
}

// usecaseが入っているgroup。groupを書いていなければnil。
func (m *Model) GroupOf(u *syntax.Usecase) *Group {
	return m.groupOf[u]
}

// groupごとに分けた文書の1つ。Fileは、出力するディレクトリの中のファイルの名前。
type SplitDoc struct {
	File string
	Doc  view.Doc
}

// groupを書いたときに、groupごとのファイルに分ける文書の種類。
var splitKinds = map[string]bool{"scenario-tests": true, "test-data": true, "test-design": true, "sequences": true}

// SplitKind は、その種類の文書を、groupごとのファイルに分けるかどうかを返す。groupを書いていなければfalse。
func (m *Model) SplitKind(kind string) bool {
	return len(m.Groups) > 0 && splitKinds[kind]
}

// SplitViews は、groupごとのファイルと、全体の目次（README.md）を返す。最初が全体の目次。
// 見る範囲（SetScope）で、テストケースもシナリオも無くなったgroupのファイルは、作らない。
func (m *Model) SplitViews(kind string) []SplitDoc {
	if !m.SplitKind(kind) {
		return nil
	}
	index := view.Doc{ID: kind, Readers: "テスター、実装者、設計のレビュアー", Purpose: "groupごとのファイルを開く前に、どのgroupに何があるかを見渡す"}
	tbl := &view.Table{Columns: []string{"group", "説明", "ユースケース", "シナリオ", "テストケース"}, Links: map[[2]int]string{}}
	var out []SplitDoc
	for _, g := range m.Groups {
		var d view.Doc
		var counts groupCounts
		switch kind {
		case "scenario-tests":
			d, counts = m.groupTestsDoc(g)
			kind, intro := m.testsKind()
			index.Title, index.Intro = "シナリオテスト仕様書（"+kind+"）", []string{intro}
		case "test-data":
			var links map[*syntax.Scenario]bool
			d, links, counts.cases = m.valueTestsDocOf(g)
			d.ID, d.Title = groupFile(g.Name), g.Name
			counts.usecases, counts.scenarios = len(d.Blocks), len(links)
			kind, _ := m.testsKind()
			index.Title = "テストデータ（" + kind + "）"
		case "test-design":
			d, counts.cases = m.testDesignDocOf(g)
			d.ID, d.Title = groupFile(g.Name), g.Name
			counts.usecases = len(d.Blocks)
			kind, _ := m.testsKind()
			index.Title = "テスト設計仕様書（" + kind + "）"
		case "sequences":
			d, counts = m.groupSequencesDoc(g)
			index.Title = "シーケンス図"
		}
		if len(d.Blocks) == 0 {
			continue
		}
		file := groupFile(g.Name)
		tbl.Links[[2]int{len(tbl.Rows), 0}] = file
		tbl.Rows = append(tbl.Rows, []string{g.Name, g.Describe, fmt.Sprint(counts.usecases), fmt.Sprint(counts.scenarios), fmt.Sprint(counts.cases)})
		out = append(out, SplitDoc{file, d})
	}
	if kind == "test-design" {
		// シナリオの列は無い。テストケースの列には、同値パーティションの数が入っている
		tbl.Columns = []string{"group", "説明", "ユースケース", "同値パーティション"}
		for i := range tbl.Rows {
			tbl.Rows[i] = append(tbl.Rows[i][:3], tbl.Rows[i][4])
		}
	}
	if kind == "sequences" {
		tbl.Columns = tbl.Columns[:4]
		for i := range tbl.Rows {
			tbl.Rows[i] = tbl.Rows[i][:4]
		}
	}
	// テストデータは、載せるものが1つも無ければ、目次も作らない
	if (kind == "test-data" || kind == "test-design") && len(out) == 0 {
		return nil
	}
	if kind == "scenario-tests" && m.scope == nil && !m.anyE2E() {
		index.Intro = append(index.Intro, noE2EText)
		return []SplitDoc{{"README.md", index}}
	}
	index.Blocks = []view.Block{{Table: tbl}}
	return append([]SplitDoc{{"README.md", index}}, out...)
}

type groupCounts struct {
	usecases, scenarios, cases int
}

// groupのファイルの名前。ファイルの名前に使えない文字は「_」にする。
func groupFile(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, name) + ".md"
}

// groupのテスト仕様書。いまのテスト仕様書と同じ形で、groupのusecaseだけを載せる。
func (m *Model) groupTestsDoc(g *Group) (view.Doc, groupCounts) {
	d, links, cases := m.testsDocOf(g)
	d.ID, d.Title = groupFile(g.Name), g.Name
	// 冒頭は、groupの説明と、どの種類のテスト仕様書か（testsDocOfが作る文）。
	if g.Describe != "" {
		d.Intro = append([]string{g.Describe}, d.Intro...)
	}
	return d, groupCounts{usecases: len(d.Blocks), scenarios: len(links), cases: cases}
}

// groupのシーケンス図。いまのシーケンス図と同じ形で、groupのusecaseだけを載せる。
func (m *Model) groupSequencesDoc(g *Group) (view.Doc, groupCounts) {
	d := m.scenariosDocOf(g)
	d.ID, d.Title = groupFile(g.Name), g.Name
	if g.Describe != "" {
		d.Intro = []string{g.Describe}
	}
	counts := groupCounts{usecases: len(d.Blocks)}
	for _, sq := range m.seqs {
		if m.groupOf[sq.usecase] == g {
			counts.scenarios++
		}
	}
	return d, counts
}

// 変更点の文書の、usecaseの章の見出し。変更点の文書はgroupごとに分けないので、groupがあれば、名前を添える。
func (m *Model) usecaseTitle(u *syntax.Usecase) string {
	if g := m.groupOf[u]; g != nil {
		return g.Name + " / " + u.Name
	}
	return u.Name
}

// entryが、stateを変えうるか。呼び出すentryの中も含める。フロー解析が集めた、トリガーごとの変えるstateで決める。
// usecaseの検査（直列）だけが呼ぶ。
func (m *Model) entryWrites(e *syntax.Entry) bool {
	// 書いた語で決める（2026-12-24）。前は、moveがあるかどうか（entryMoves）で、furumoが決めていた。
	// furumospecには、場合分けに効く値だけをstateとして書くので、変えるデータの全部がstateになっているとは限らない
	// （カートの数を変える、届け先を直す）。moveで決めると、そういうentryが、読むだけのものとして扱われた。
	if e == nil {
		return true
	}
	return e.Effect != syntax.OpQuery
}

// entryの中（呼ぶprocessと、呼ぶentryを含む）に、moveがあるか。queryと書いたentryの検査に使う。
func (m *Model) entryMoves(e *syntax.Entry) bool {
	if e == nil {
		return true
	}
	if v, ok := m.entryWrite[e]; ok {
		return v
	}
	m.mustNotPrepare(preparedFlows, "entryMoves")
	// entryからunitを引く表は、1回だけ作る。entryごとに全部のunitを見ると、entryの数の2乗になる
	if m.entryUnit == nil {
		m.entryUnit = map[*syntax.Entry]*unit{}
		for _, u := range m.units {
			if x, ok := u.at.(*syntax.Entry); ok {
				m.entryUnit[x] = u
			}
		}
	}
	byEntry := m.entryUnit
	seen := map[*syntax.Entry]bool{}
	var writes func(e *syntax.Entry) bool
	writes = func(e *syntax.Entry) bool {
		u := byEntry[e]
		if u == nil || u.partial {
			return true
		}
		if seen[e] {
			return false
		}
		seen[e] = true
		if len(u.writes) > 0 {
			return true
		}
		for c := range u.calls {
			if writes(c) {
				return true
			}
		}
		return false
	}
	v := writes(e)
	if m.entryWrite == nil {
		m.entryWrite = map[*syntax.Entry]bool{}
	}
	m.entryWrite[e] = v
	return v
}
