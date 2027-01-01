package model

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// シナリオテスト仕様書。usecaseごとに、表を1つ作る。scenarioに流れ込む経路1本が、テストケース1つになる。
//
// 読む人は、テストを書く人だけではない。設計をレビューする人も読む。人は、furumospecを読まない。
// 設計に書いた場合が、前提と結果の組として全部並ぶ文書は、これだけ。
//
// シーケンス図は、scenarioごとに経路を1本だけ描く。シナリオテスト仕様書は、経路を全部、テストケースにする。
// 同じscenarioでも、経路が違えば、準備するものと検証するものが違う。
// stateも書く。テストでは、前提のデータと、終わったあとのデータにあたるので、外から検証するものになる。
func (m *Model) testsDoc() view.Doc {
	d, _, _ := m.testsDocOf(nil)
	return d
}

// groupのusecaseだけのテスト仕様書を作る。gがnilなら、全部のusecase。
// 載せたscenarioと、テストケースの数も返す。
//
// 目次のいちばん下の階層は、シナリオの名前にする（2026-12-24）。前は「テストケース」「事前条件」で、
// どの操作でも同じ見出しなので、目次から何も読めなかった。シナリオの名前は、そのシナリオのテストケースがある表の、
// すぐ上の見出し（「テストケース」）へのリンク。同じ表のシナリオは、同じ見出しを指す。
// 前は、テストケースの行へのリンクにして、番号のセルの先頭に <a id> を置いていた。Markdownのまま読むと、
// 番号のセルにHTMLが文字として見えた（2026-12-24）。生成する仕様書には、HTMLを入れない。
// 番号は、テストケースの番号。枝番に分かれるもの（3-1、3-2）は「3. 名前」の1行にする。
// untestedは、番号の付いたシナリオのあとに「テストしない: 理由」と並べる。テストケースは無いので、リンクにしない。
func (m *Model) testsDocOf(g *Group) (view.Doc, map[*syntax.Scenario]bool, int) {
	links := map[*syntax.Scenario]bool{}
	cases := 0
	kind, intro := m.testsKind()
	d := view.Doc{
		ID:      "scenario-tests",
		Title:   "シナリオテスト仕様書（" + kind + "）",
		Intro:   intro,
		Readers: "テスター、実装者、設計のレビュアー",
		Purpose: "テストを書く前に、どのテストケースを書くか、テストケースごとの事前条件と期待結果と事後条件を読み取る。設計のレビューでは、設計に書いた場合を、事前条件と期待結果の組として見渡して、考えていなかった場合や、結果が想定と違う場合を見つける",
	}
	if m.scope == nil && !m.anyE2E() {
		// E2Eテストで実行するシナリオは、書く側がe2eの指定で選ぶ。指定が無ければ、全部を載せることはしない（2026-12-24）。
		d.Intro = append(d.Intro, noE2EText)
		return d, links, cases
	}
	if t := m.exitKeepText(); t != "" {
		d.Intro = append(d.Intro, t)
	}
	if m.scope == nil {
		var listed []sequence
		for _, sq := range m.seqs {
			if m.listed(sq.scen) && (g == nil || m.groupOf[sq.usecase] == g) {
				listed = append(listed, sq)
			}
		}
		m.deriveE2ESteps(listed)
	}
	// ユースケースのトリガーごとに、scenarioをまとめる。
	var froms []*syntax.From
	byFrom := map[*syntax.From][]sequence{}
	for _, sq := range m.seqs {
		if g != nil && m.groupOf[sq.usecase] != g {
			continue
		}
		if m.calledInside(sq.from) || !m.listed(sq.scen) {
			continue
		}
		if byFrom[sq.from] == nil {
			froms = append(froms, sq.from)
		}
		byFrom[sq.from] = append(byFrom[sq.from], sq)
	}
	group := map[*syntax.Usecase]int{}
	sysOn := false // systemが起こす on の手順の行がある
	made := map[string]*Model{}
	for _, from := range froms {
		seqs := byFrom[from]
		// given の名前を付けた項目は、節のトリガーの given の説明で呼ぶ（テストデータの節と同じ名前）
		aliases, triggers := m.sectionValues(seqs)
		pre, tbl, starts := m.withSection(aliases, triggers, made).testTable(seqs)
		if len(tbl.Rows) == 0 {
			continue
		}
		sysOn = sysOn || hasSystemOnRow(tbl)
		tables := []view.Block{{Title: "テストケース", Table: tbl}}
		if len(pre.Rows) > 0 {
			tables = []view.Block{{Title: "事前条件", Table: pre}, tables[0]}
		}
		cases += len(starts)
		var toc []view.TocEntry
		for _, st := range starts {
			if !links[st.scen] {
				links[st.scen] = true
				label := st.scen.Name
				// 手で実施するシナリオは、実施する人が目次で分かるように、理由を添える（untested と同じく、目次に出す）
				if st.scen.Manual {
					label += "（手で実施する: " + st.scen.Reason + "）"
				}
				toc = append(toc, view.TocEntry{Label: label, Self: true})
			}
		}
		// untestedは、分岐の網羅についての宣言。E2Eテストは網羅しないので、E2Eテストの仕様書には並べない。
		if m.scope != nil {
			for _, reason := range untestedOf(from, seqs[0].usecase) {
				toc = append(toc, view.TocEntry{Label: "テスト対象外: " + reason})
			}
		}
		// シナリオの名前は、テストケースの見出しの下に、番号なしで並べる。見出しの番号と、テストケースの番号が、
		// 同じ形で並ばないようにする（2026-12-24）。
		tables[len(tables)-1].Toc = toc
		u := seqs[0].usecase
		i, ok := group[u]
		if !ok {
			i = len(d.Blocks)
			group[u] = i
			d.Blocks = append(d.Blocks, view.Block{Title: u.Name})
		}
		// トリガーを複数持つユースケースは、トリガーごとに表を分ける。
		if from.HasBlock {
			d.Blocks[i].Sub = append(d.Blocks[i].Sub, view.Block{Title: "操作: " + seqs[0].trigger, Sub: tables})
			continue
		}
		d.Blocks[i].Sub = tables
	}
	if sysOn {
		d.Intro = append(d.Intro, systemOnIntro)
	}
	return d, links, cases
}

// systemが起こす on の手順の行（頭に systemOnMark が付く）がある表か。
func hasSystemOnRow(tbl *view.Table) bool {
	for _, row := range tbl.Rows {
		for _, cell := range row {
			if strings.Contains(cell, systemOnMark) {
				return true
			}
		}
	}
	return false
}

// ユースケースのトリガー1つの、untestedの理由。書いた順。トリガーがブロックでなければ、usecaseの文の全部が、そのトリガーのもの。
func untestedOf(from *syntax.From, u *syntax.Usecase) []string {
	items := u.Items
	if from.HasBlock {
		items = from.Items
	}
	var out []string
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Case:
				walk(it.Items)
			case *syntax.Scenario:
				if it.Untested {
					out = append(out, it.Reason)
				}
			}
		}
	}
	walk(items)
	return out
}

// stateの値が、externalを書いた値かどうか。furumospecの外の処理で、いつでもなりうる値（時間で切れる、など）。
func externalValue(v *syntax.Value) bool {
	for _, it := range v.Items {
		if _, ok := it.(*syntax.External); ok {
			return true
		}
	}
	return false
}

// 事前条件のデータの集合が、externalの値だけか。
func externalOnly(v *fvar, set map[int]bool) bool {
	if v == nil || v.many || len(set) == 0 {
		return false
	}
	for i := range set {
		if i < 0 || i >= len(v.st.Values) || !externalValue(v.st.Values[i]) {
			return false
		}
	}
	return true
}

// テスト仕様書の種類の名前と、冒頭の文。見る範囲（SetScope）で決まる。
//
// テスト仕様書は、見る範囲によって3種類ある（2026-12-24）。
//   - 範囲を渡さない: E2Eテスト。利用者の操作と、テスト対象外から呼ばれるentryをユースケースのトリガーにする。外部システム
//     （決済、配送など、自分たちが作らないもの）が返す結果だけを、事前条件に書く。テストケースはまとめない
//   - 範囲を渡す: そのsystemだけのテスト。テスト対象外のsystemが返す結果を、事前条件に書く。テスト対象の分岐ごとに分ける
//
// 冒頭の文は、何を動かし、何を準備するかを書く。準備する相手は、経路の上で、テスト対象からテスト対象外へ出る呼び出しの相手。
func (m *Model) testsKind() (kind string, intro []string) {
	var inside []string
	for _, name := range sortedKeys(m.Systems) {
		if m.inScope(name) && m.hasContent(m.Systems[name]) {
			inside = append(inside, m.partyText(name))
		}
	}
	seen := map[string]bool{}
	var outside []string
	for _, sq := range m.seqs {
		if m.calledInside(sq.from) || m.anyE2E() && !m.listed(sq.scen) {
			continue
		}
		for _, p := range sq.all {
			start := m.startCall(sq, p.trace) // ユースケースのトリガーであるentryを呼ぶこと。準備するものではない
			for i, ev := range p.trace {
				if i != start && ev.kind == "call" && m.external(ev) && !seen[ev.to] {
					seen[ev.to] = true
					outside = append(outside, ev.to)
				}
			}
		}
	}
	sort.Strings(outside)
	for i, name := range outside {
		outside[i] = m.partyText(name)
	}
	if m.scope == nil {
		// E2Eテストであることは、題が言う。
		return "E2E", introText(inside, outside)
	}
	names := sortedKeys(m.scope)
	for i, name := range names {
		names[i] = m.partyText(name)
	}
	return strings.Join(names, "、"), introText(names, outside)
}

// 冒頭の段落。テスト対象（JSTQBのtest object）と、結果を準備する相手。名前は、1つならそのまま、2つなら「と」でつなぎ、
// 3つ以上なら箇条書きにする（2026-12-28）。名前に「の」が入るのがふつうなので、読点や中黒で並べると、切れ目を読み違える
// （「データベース・決済のサービス」が「（データベースと決済）のサービス」に読める）。両方が1文なら、1つの段落にする。
func introText(targets, outside []string) []string {
	var out []string
	inline := func(names []string) (string, bool) {
		switch len(names) {
		case 1:
			return names[0], true
		case 2:
			return names[0] + "と" + names[1], true
		}
		return "", false
	}
	list := func(names []string) string { return "- " + strings.Join(names, "\n- ") }
	t, tok := inline(targets)
	p, pok := inline(outside)
	switch {
	case len(targets) == 0:
	case tok && (len(outside) == 0 || pok):
		line := "テスト対象は" + t + "。"
		if len(outside) > 0 {
			line += p + "が返す結果は事前条件として準備する。"
		}
		return []string{line}
	case tok:
		out = append(out, "テスト対象は"+t+"。")
	default:
		out = append(out, "テスト対象:", list(targets))
	}
	switch {
	case len(outside) == 0:
	case pok:
		out = append(out, p+"が返す結果は事前条件として準備する。")
	default:
		out = append(out, "次の相手が返す結果は事前条件として準備する。", list(outside))
	}
	return out
}

// アプリを閉じても残る値（exit keep の entity の state）の初期値を、テスト仕様書の初めに1回だけ書く文。テスト対象に、
// 画面を持つsystemの exit keep の entity が無ければ""。
// 起動からの手順は、起動する前のアプリの値を、全部初期値として読む。exit keep の値は、前に使ったときの値が残るので、
// 実施する人が初期値に戻してから始める。起動の行の事前条件に書くと、起動から始まる全部のテストケースの1行目に、
// 同じ文が並ぶので、仕様書に1回だけ書く（2026-12-27）。
func (m *Model) exitKeepText() string {
	var vals []string
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		if !m.inScope(name) || len(sys.Screens) == 0 {
			continue
		}
		for _, en := range sortedKeys(sys.Entities) {
			e := sys.Entities[en]
			if e.Exit != syntax.ExitKeep {
				continue
			}
			for _, it := range e.Items {
				// レコードの有無の state は、内部のものなので並べない
				if st, ok := it.(*syntax.State); ok && len(st.Values) > 0 && st.Name != syntax.ExistState {
					v := st.Values[0]
					vals = append(vals, orName(describeOf(v), v.Name))
				}
			}
		}
	}
	if len(vals) == 0 {
		return ""
	}
	return "どのテストケースも次の状態から始める。アプリを閉じても残る値: " + strings.Join(vals, "、")
}

// `e2e` の指定のあるシナリオが1つも無いときの、E2Eテストの仕様書の文。
const noE2EText = "E2Eテストで実行するシナリオは、まだ選ばれていない。"

// テストからだけ立てる。立っていれば、全部のシナリオに、e2eの指定があるものとして扱う。
// E2Eテストの仕様書の中身を見るテストの題材に、1つずつ指定を書かずに済ませるため。
var e2eAll bool

// E2Eテストの仕様書に載せるシナリオか。E2Eテストでは、e2eの指定を付けたものだけ。範囲を渡したときは、全部。
func (m *Model) listed(s *syntax.Scenario) bool {
	return m.scope != nil || s.E2E || e2eAll
}

// e2eの指定を付けたシナリオが、1つでもあるか。
func (m *Model) anyE2E() bool {
	if e2eAll {
		return true
	}
	for _, sq := range m.seqs {
		if sq.scen.E2E {
			return true
		}
	}
	return false
}

// 外部システムでないsystemか。画面か、トリガーか、entryを持つ。外部システムは、operationだけを書いた、
// 自分たちが作らないsystem（決済、配送）か、呼び出す側を名前だけで書いたもの。
func (m *Model) hasContent(sys *System) bool {
	return sys != nil && (len(sys.Screens) > 0 || len(sys.Triggers) > 0 || len(sys.Entries) > 0)
}

// 全体で見る（E2Eの）テスト仕様書に載せないユースケースのトリガーか。外部システムでないsystem（画面かトリガーかentryを持つ）から呼ばれる
// entryをユースケースのトリガーにしたusecaseは、サーバーのテスト仕様書が持つ。E2Eでは、呼び出す側のusecaseが、そのentryを通る。
// 外部システム（配送、決済、定期処理）から呼ばれるentryは、自分たちが作らないsystemからの出来事なので、載せる。
func (m *Model) calledInside(from *syntax.From) bool {
	if m.scope != nil || len(from.Path) != 2 {
		return false
	}
	sys := m.Systems[from.Path[0]]
	if sys == nil || sys.Entries[from.Path[1]] == nil {
		return false
	}
	return m.hasContent(m.Systems[sys.Entries[from.Path[1]].By])
}

// テストケース1つの、最初の行。
type caseStart struct {
	scen *syntax.Scenario
	num  string
	row  int
}

// ユースケースのトリガー1つについて、テストケースの表を作る。
//
// ほかのsystemが返す結果は、その呼び出しが起きる操作の行の、事前条件に書く。送信と、相手のstateを変える呼び出しは、事後条件に書く。
// 前は、「ほかのシステムの呼び出し」の表に、テストケースごとに1行で書いていた。手順を操作ごとの行にしたので、
// 同じ呼び出しが行ごとに違う結果を返すとき、表と事前条件が食い違って見えた。
func (m *Model) testTable(seqs []sequence) (pre, tbl *view.Table, starts []caseStart) {
	tbl = &view.Table{Columns: []string{"番号", "シナリオ", "事前条件", "手順", "期待結果", "事後条件"}}
	type tcase struct {
		sc        *syntax.Scenario
		num, scen string
		conds     []preCond
		cells     []string
		dos       [][]string
	}
	var all []tcase
	var numbered []numConds
	shown := 0
	for n, sq := range seqs {
		var rows []tcase
		cases, merged := m.casesWithPaths(sq)
		for k, c := range cases {
			conds := c.conds
			// 前の手順のあとの値では起きないテストケース。その手順の次の行に、実行不可能と書く（2026-12-27）。
			// テストデータと coverage は、前から実行不可能と言っていたが、テスト仕様書には何も書かれていなかった
			// step は値の層の手順の番号で、入力欄に値を入れる行を差し込む前の番号。テスト仕様書の番号に読み替える
			if step, text := m.stepUnreachable(&sq, merged[k], c.trig+1, c.pick); step > 0 {
				conds = insertPreCond(conds, preCond{about: "値の条件", text: fmt.Sprintf("実行不可能（手順%dのあとの値では、%s）", renumRow(step-1, c.renum)+1, text), row: renumRow(step, c.renum)})
			}
			rows = append(rows, tcase{sc: sq.scen, scen: sq.scen.Name, conds: conds, cells: c.cells, dos: c.dos})
		}
		// E2Eテストの仕様書には、E2Eテストとして実行不可能なテストケースを載せないので、テストケースの無いシナリオが出る。番号は、載るシナリオに
		// 1から続けて振る。範囲を渡したときは、シナリオの順のまま（シーケンス図の番号と同じ）。
		if m.scope == nil {
			if len(rows) == 0 {
				continue
			}
			shown++
			n = shown - 1
		}
		for k, r := range rows {
			r.num = fmt.Sprint(n + 1)
			if len(rows) > 1 {
				r.num = fmt.Sprintf("%d-%d", n+1, k+1)
			}
			all = append(all, r)
			numbered = append(numbered, numConds{r.num, r.conds, strings.Count(r.cells[0], rowSep) + 1})
		}
	}
	orders := make([]caseDos, len(all))
	for i := range all {
		orders[i] = caseDos{&numbered[i].conds, all[i].dos}
	}
	addDoOrders(orders)
	// 事前条件は、少なければ、行のセルに文で書く。多ければ、別の表に書いて、記号で参照する。
	pre, symbols := preSymbols(numbered)
	for i, r := range all {
		starts = append(starts, caseStart{r.sc, r.num, len(tbl.Rows)})
		// cellsは、手順、期待結果、事後条件。
		tbl.Rows = append(tbl.Rows, caseRows(r.num, r.scen, preCell(symbols, numbered[i]), r.cells[0], r.cells[1], r.cells[2])...)
	}
	omitSameScenario(tbl.Rows)
	return pre, tbl, starts
}

// テスト仕様書に載るテストケース1つ。経路と、その中身。
type caseOf struct {
	p     keptPath
	conds []preCond
	cells []string
	trig  int // ユースケースのトリガーの行の番号（0から）
	// E2Eテストで、待つのをやめた呼び出しの結果の組み合わせ（cancelVariants）。無ければnil
	pick []string
	// 行ごとの、経路の記録（rowTrace）の始まりの位置。ユースケースのトリガーの行から後ろだけ。ほかの行は -1（testCaseRows）。
	// rowTrace は、テストケースを作った経路の記録。E2Eテストで続き（戻った画面の読み込み直し）を選び直すと、p.trace と違う
	rowAt    []int
	rowTrace []traceEvent
	dos      [][]string  // 行ごとの、画面が自分で始めて、その行のうちに終えた処理（rowsAt の dos）
	renum    []int       // 入力欄に値を入れる行を差し込む前の手順の番号から、あとの番号への対応（rowsAt の renum）
	inputs   []inputStep // 差し込んだ入れる行（rowsAt の inputs）
}

// シナリオ1つの、テスト仕様書に載るテストケースを、載る順に返す。中身が同じ経路は1つにし、残すほうの経路を持つ。
// coverage のE2Eテストの節も、これで数える。仕様書に載らない経路でカバーした呼び出しを、カバーしたと数えない（2026-12-24）。
func (m *Model) casesOf(sq sequence) []caseOf {
	rows, _ := m.casesWithPaths(sq)
	return rows
}

// casesOf と同じ。テストケースごとに、まとめた経路の全部も返す（値の表が読む）。
//
// シナリオと範囲ごとに1回だけ求めて持っておく。返す並びは共有するので、呼ぶ側は書き換えない。
// coverage は、check の検査が求めたものを、E2Eテストの報告でもう1度求めていた（samples/shop で、1503回のうち725回）。
// 検証モード（VerifyStepLog）では、持っておいたものを使うたびに求め直して比べる。
func (m *Model) casesWithPaths(sq sequence) ([]caseOf, [][]keptPath) {
	key := casesKey{sq.scen, sq.from, scopeKey(m.scope), sq.bare, sq.bareBlock}
	casesMu.Lock()
	got, ok := m.casesCache[key]
	casesMu.Unlock()
	if ok {
		if verifyStepLog {
			rows, merged := m.computeCases(sq)
			if !reflect.DeepEqual(rows, got.rows) || !reflect.DeepEqual(merged, got.merged) {
				panic(fmt.Sprintf("the kept test cases of scenario %q differ from fresh ones", sq.scen.Name))
			}
		}
		return got.rows, got.merged
	}
	rows, merged := m.computeCases(sq)
	casesMu.Lock()
	if m.casesCache == nil {
		m.casesCache = map[casesKey]keptCases{}
	}
	m.casesCache[key] = keptCases{rows, merged}
	casesMu.Unlock()
	return rows, merged
}

var casesMu sync.Mutex

// テストケースを持っておく鍵。範囲は、見ているsystemの名前を並べたもの（範囲を渡さなければ""）。
type casesKey struct {
	scen      *syntax.Scenario
	from      *syntax.From
	scope     string
	bare      bool
	bareBlock int
}

type keptCases struct {
	rows   []caseOf
	merged [][]keptPath
}

func scopeKey(scope map[string]bool) string {
	if scope == nil {
		return ""
	}
	return "scope:" + strings.Join(sortedKeys(scope), "\x00")
}

func (m *Model) computeCases(sq sequence) ([]caseOf, [][]keptPath) {
	var rows []caseOf
	var merged [][]keptPath
	dup := map[string]int{}
	for _, cp := range m.casePaths(sq) {
		for _, cv := range m.countVariants(sq, cp) {
			p := cv.path
			// E2Eテストで、待つのをやめた呼び出しがあれば、呼び出し先が処理を終えた結果の組み合わせごとに、テストケースを分ける（2026-12-27）
			for _, pick := range m.cancelVariants(sq, p) {
				conds, cells, trig, rowAt := m.testCaseRows(sq, p, pick)
				if cells == nil {
					continue
				}
				key := strings.Join(cells, "\x00") + "\x00" + refCell(conds, strings.Count(cells[0], rowSep)+1)
				if p.tailAt > 0 {
					// scenarioに到達したあとの続き（戻った画面の読み込み直し）は、1本にする（案A）。walkerは、到達するまでの経路で
					// 続きをまとめるが、その経路には、呼んだentryの中の分岐（処理をしたあとで応答が無い、の何通りか）が入る。
					// テスト対象から区別できない分岐ごとに、続きが1本ずつ残って、読み込み直しの結果だけが違うテストケースになっていた。
					// 到達するまでの部分を、テストケースにしたときの中身で比べる。
					head := p.truncated(p.tailAt)
					if hc, hcells := m.testCase(sq, head); hcells != nil {
						key = "head\x00" + strings.Join(hcells, "\x00") + "\x00" + refCell(hc, strings.Count(hcells[0], rowSep)+1)
					}
				}
				if cv.count != "" {
					key += "\x00count\x00" + cv.count
				}
				if i, ok := dup[key]; ok {
					// 中身が同じテストケースは1つ。到達したあとの続きを1本にするときは、失敗の少ない経路を残す。
					// E2Eテストでも、利用者に見える違いごとにまとめることはしない（2026-12-24。docs/views.md）。
					if betterTrace(p.trace, rows[i].p.trace) {
						rows[i] = caseOf{p: p, conds: conds, cells: cells, trig: trig, pick: pick, rowAt: rowAt.at, rowTrace: rowAt.trace, dos: rowAt.dos, renum: rowAt.renum, inputs: rowAt.inputs}
					}
					merged[i] = append(merged[i], p)
					continue
				}
				dup[key] = len(rows)
				rows = append(rows, caseOf{p: p, conds: conds, cells: cells, trig: trig, pick: pick, rowAt: rowAt.at, rowTrace: rowAt.trace, dos: rowAt.dos, renum: rowAt.renum, inputs: rowAt.inputs})
				merged = append(merged, []keptPath{p})
			}
		}
	}
	m.sayIdentity(sq, rows)
	return rows, merged
}

// 1本の経路を、集合の件数の事前条件が違う続きの候補ごとに分けたもの。count は、分けたときの件数の組で、分けないときは ""
type countVariant struct {
	path  keptPath
	count string
}

// scenarioに到達したあとの続き（戻った画面の読み込み直し）の成功の結果で、経路が消したレコードを含めた集合の件数が違えば、
// 件数ごとにテストケースを分ける。シナリオがどちらの結果かを言っていないので、1つを選ばない。E2Eテストだけ。
// systemごとの仕様書は、呼び出しの結果が事前条件にあるので、分けない
func (m *Model) countVariants(sq sequence, p keptPath) []countVariant {
	whole := []countVariant{{path: p}}
	if m.scope != nil || p.tailAt == 0 || len(p.alts) < 2 {
		return whole
	}
	count := func(q keptPath) string {
		var parts []string
		for i, ev := range q.trace {
			if t := m.countedText(q, ev, q.trace[:i]); t != "" {
				parts = append(parts, t)
			}
		}
		return strings.Join(parts, "\x00")
	}
	var out []countVariant
	at := map[string]int{}
	add := func(q keptPath) {
		if slices.ContainsFunc(q.trace[q.tailAt:], func(ev traceEvent) bool { return ev.fail }) {
			return
		}
		c := count(q)
		if c == "" {
			return
		}
		if i, ok := at[c]; ok {
			if betterTrace(q.trace, out[i].path.trace) {
				out[i].path = q
			}
			return
		}
		at[c] = len(out)
		out = append(out, countVariant{q, c})
	}
	// いま選んでいる経路の件数を、先にする
	add(p)
	for _, alt := range p.alts {
		alt.alts, alt.setup = p.alts, p.setup
		if c := count(alt); c != "" && (len(out) == 0 || c != out[0].count) {
			add(alt)
		}
	}
	if len(out) < 2 {
		return whole
	}
	return out
}

// 同じ種類の given が2つ以上あるトリガーで、事前条件と操作が同じになり、期待結果か事後条件が違うテストケースに、
// どの given が同じレコードかを事前条件に書く。when で分けていないと、条件の文がどちらの場合かを言わないため。
// 期待結果も事後条件も同じ場合は、中身が同じテストケースとして、先に1つになる
func (m *Model) sayIdentity(sq sequence, rows []caseOf) {
	body, _, _, ok := m.trigger(sq.from.Path)
	if !ok {
		return
	}
	var names []string // givenの名前。書いた順
	walkLowerItems(body, func(it syntax.Item) {
		if g, ok := it.(*syntax.Given); ok && g.Mult != "*" {
			names = append(names, g.Name)
		}
	})
	if len(names) < 2 {
		return
	}
	var keys []string
	groups := map[string][]int{}
	for i, r := range rows {
		// 値の条件が両立しないと書いた条件は、組の鍵に入れない。片方の行にだけ足されても、同じ組にする
		// 「存在する」の行も入れない。同じレコードか別かの文が呼び名で言うので、その文を足す行では消える
		conds := slices.DeleteFunc(slices.Clone(r.conds), func(c preCond) bool { return c.infeasible || c.exists != "" })
		key := r.cells[0] + "\x00" + refCell(conds, strings.Count(r.cells[0], rowSep)+1)
		if groups[key] == nil {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], i)
	}
	rep := func(p keptPath, name string) string {
		if r, ok := p.same[name]; ok {
			return r
		}
		return name
	}
	for _, key := range keys {
		group := groups[key]
		if len(group) < 2 {
			continue
		}
		for x, a := range names {
			for _, b := range names[x+1:] {
				first := rows[group[0]].p
				e := first.givenEnts[a]
				if e == nil || first.givenEnts[b] != e {
					continue
				}
				differs := false
				for _, i := range group[1:] {
					p := rows[i].p
					differs = differs || (rep(p, a) == rep(p, b)) != (rep(first, a) == rep(first, b))
				}
				if !differs {
					continue
				}
				for _, i := range group {
					r := &rows[i]
					rel := "とは別のレコード"
					if rep(r.p, a) == rep(r.p, b) {
						rel = "と同じレコード"
					}
					text := r.p.subjectOf(a) + "が" + r.p.subjectOf(b) + rel
					if !slices.ContainsFunc(r.conds, func(c preCond) bool { return c.text == text }) {
						// 値の条件が両立しないと書いた条件があれば、その前に入れる
						at := slices.IndexFunc(r.conds, func(c preCond) bool { return c.infeasible })
						if at < 0 {
							at = len(r.conds)
						}
						r.conds = slices.Insert(slices.Clone(r.conds), at, preCond{about: "same\x00" + a + "\x00" + b, text: text, row: r.trig})
						// この文が2つのレコードを呼び名で言うので、「存在する」の行は書かない
						r.conds = slices.DeleteFunc(r.conds, func(c preCond) bool {
							return c.row >= r.trig && (c.exists == a || c.exists == b)
						})
					}
				}
			}
		}
	}
}

// 経路が消したレコードを足した、集合の件数の事前条件の文。件数が変わらなければ ""。before は ev より前の経路。
// 「1件も無い」は、消したものの全部が、含まれるかどうか分かるときだけ、消した件数だけある、と言える
func (m *Model) countedText(p keptPath, ev traceEvent, before []traceEvent) string {
	r := ev.rel()
	if r.countSubject == "" {
		return ""
	}
	n, all := m.removedMembers(p, m.setAtoms[r.set], before)
	switch {
	case n == 0:
		return ""
	case r.set.Quant == "any":
		return atLeastText(r.countSubject, n+1)
	case all:
		return exactCountText(r.countSubject, n)
	}
	return ""
}

// trace で消したレコードのうち、setup が作り、集合の条件に合う値を書いたと分かるものの数。消す前の時点では集合に含まれるので、
// その数を足した件数を準備する。条件が、関連端が given を指す比べ方の and でなければ、数えない。
// 2つ目の戻り値は、集合の entity のレコードを消した所の全部で、含まれるかどうかが分かったか
func (m *Model) removedMembers(p keptPath, set setOfRecords, trace []traceEvent) (int, bool) {
	var conds [][2]string // 関連端の名前と、指す given
	var add func(x syntax.Expr) bool
	add = func(x syntax.Expr) bool {
		switch x := x.(type) {
		case *syntax.Binary:
			return x.Kind == "and" && add(x.Left) && add(x.Right)
		case *syntax.Compare:
			if x.Op != "is" || x.Left == nil || len(x.Left.Path) != 1 || m.refs[set.entity][x.Left.Path[0]] == nil {
				return false
			}
			name := ""
			switch {
			case x.Right != nil:
				name = strings.Join(x.Right.Path, ".")
			case len(x.Values) == 1:
				name = x.Values[0]
			}
			conds = append(conds, [2]string{x.Left.Path[0], name})
			return name != ""
		}
		return false
	}
	if set.given == nil || !add(set.given.Set) {
		return 0, false
	}
	n, all := 0, true
	seen := map[string]bool{}
	for _, ev := range trace {
		name, ok := strings.CutSuffix(ev.key, "."+syntax.ExistState)
		if !ok || ev.kind != "move" || ev.moved != syntax.ExistNo || seen[name] {
			continue
		}
		seen[name] = true
		same := p.givenEnts[name] == set.entity
		decided := false
		for _, s := range p.setup {
			rid, ok := s.rec[name]
			if !ok {
				continue
			}
			matches, written := true, true
			for _, c := range conds {
				// rec のレコードの番号は、recWrites のキーと指す先では、\x07 が前に付く
				w, ok := s.recWrites["\x07"+strings.TrimPrefix(rid, "\x07")+"."+c[0]]
				target, known := s.rec[c[1]]
				written = written && ok && known
				matches = matches && ok && known && w.to == "\x07"+strings.TrimPrefix(target, "\x07")
			}
			decided = written
			if matches {
				n++
			}
			break
		}
		all = all && (!same || decided)
	}
	return n, all
}

// テストケース1つの、番号と事前条件。rowsは、テストケースの行の数。
type numConds struct {
	num   string
	conds []preCond
	rows  int
}

// 1つのセルに入る事前条件が、この数以上になる節は、事前条件を別の表に書いて、記号で参照する。
const symbolsAt = 4

// 事前条件の表を作って、事前条件の文から記号への対応を返す。
//
// 画面の操作から始まるテストケースは、1つの操作の時点の条件が少ない。行のセルに文で書くほうが、読みやすい。
// サーバーの処理のテストケースは、操作が1つで、全部の条件がその行に集まる。文で並べると、セルが長くなり、
// テストケースどうしの違いが見えない。記号にすると、どの条件が違うかが、1文字で見える。
// どのテストケースも条件が少なければ、表は作らない。対応がnilになる。
//
// 記号は、同じものについての条件に、同じ文字を振る。同じstateについての条件と、同じ呼び出しの結果。
func preSymbols(cases []numConds) (*view.Table, map[string]string) {
	tbl := &view.Table{Columns: []string{"記号", "事前条件"}}
	many := false
	for _, c := range cases {
		per := map[int]int{}
		for _, cond := range c.conds {
			if per[cond.row]++; per[cond.row] >= symbolsAt {
				many = true
			}
		}
	}
	if !many {
		return tbl, nil
	}
	letters := map[string]int{} // 何についての条件か → 文字の番号
	counts := map[int]int{}     // 文字ごとの、振った番号
	symbols := map[string]string{}
	order := map[string][2]int{}
	for _, c := range cases {
		for _, cond := range c.conds {
			if _, ok := symbols[cond.text]; ok {
				continue
			}
			l, ok := letters[cond.about]
			if !ok {
				l = len(letters)
				letters[cond.about] = l
			}
			counts[l]++
			name := ""
			for x := l; ; x = x/26 - 1 {
				name = string(rune('A'+x%26)) + name
				if x < 26 {
					break
				}
			}
			s := fmt.Sprintf("%s%d", name, counts[l])
			symbols[cond.text], order[s] = s, [2]int{l, counts[l]}
			tbl.Rows = append(tbl.Rows, []string{s, cond.text})
		}
	}
	sort.SliceStable(tbl.Rows, func(a, b int) bool {
		x, y := order[tbl.Rows[a][0]], order[tbl.Rows[b][0]]
		return x[0] < y[0] || x[0] == y[0] && x[1] < y[1]
	})
	return tbl, symbols
}

// テストケースの表の、事前条件のセル。記号の対応があれば、記号を並べる。無ければ、文で書く。
func preCell(symbols map[string]string, c numConds) string {
	if symbols == nil {
		return refCell(c.conds, c.rows)
	}
	per := make([][]string, c.rows)
	for _, cond := range c.conds {
		if cond.row >= 0 && cond.row < c.rows {
			per[cond.row] = append(per[cond.row], symbols[cond.text])
		}
	}
	cells := make([]string, c.rows)
	for i, refs := range per {
		cells[i] = strings.Join(refs, "・")
	}
	return strings.Join(cells, rowSep)
}

// 呼び出しの結果の事前条件の、about。同じ呼び出しについての条件に、同じ記号の文字を振るのに使う。
func callAbout(party, op string) string { return "call\x00" + party + "\x00" + op }

// scenarioに到達したあとの続きの候補から、手順の前の行と合うものを選ぶ。
// 手順の前の行（起動からの手順）は、手順の探索が作り、続き（戻った画面の読み込み直し）は、walkerが作る。
// 2つは別々に呼び出しの結果を選ぶので、そのままでは、手順でカートが「買える」だったのに、戻って読み込み直すと
// 「空」になる、という食い違いが起きる。続きの中の呼び出しの結果が、手順の前の行に出た同じ呼び出しの結果
// （2回以上出たら最後のもの）と合う候補を選ぶ。合うものが無ければ、いままでどおり、失敗の少ない候補。
// ユースケースのトリガーがほかのsystemを呼び出していれば、選ばない。
func (m *Model) pickTail(sq sequence, p keptPath) keptPath {
	return m.pickTailWith(sq, p, m.stepResultOf(sq))
}

// pickTailと同じ。手順は、rで渡したものを使う。
func (m *Model) pickTailWith(sq sequence, p keptPath, r stepResult) keptPath {
	if len(p.alts) < 2 || p.tailAt == 0 {
		return p
	}
	// ユースケースのトリガーから続きまでのあいだに、ほかのsystemの呼び出しがあれば、合わせない。
	// その呼び出しが相手のstateを変えていれば（届け先を足す、など）、手順の前の結果は、もう当てにならない。
	for _, ev := range p.trace[:p.tailAt] {
		if ev.kind == "call" && m.Actors[ev.from] == nil && ev.to != ev.from {
			return p
		}
	}
	prior, _, ok := m.priorStepsOf(sq, r)
	if !ok {
		return p
	}
	want := map[string]string{}
	for _, l := range prior {
		if l.Note && l.Result != "" {
			want[l.About] = l.Result
		}
	}
	if len(want) == 0 {
		return p
	}
	var best *keptPath
	bestHits := 0
	for i := range p.alts {
		alt := &p.alts[i]
		hits, ok := 0, true
		for _, r := range m.tailResults(alt.trace[alt.tailAt:]) {
			if w, has := want[r[0]]; has {
				if w != r[1] {
					ok = false
					break
				}
				hits++
			}
		}
		if !ok {
			continue
		}
		if best == nil || hits > bestHits || (hits == bestHits && betterTrace(alt.trace, best.trace)) {
			best, bestHits = alt, hits
		}
	}
	if best == nil || bestHits == 0 {
		return p
	}
	out := *best
	out.alts, out.setup = p.alts, p.setup
	return out
}

// 経路の中の、ほかのsystemの呼び出しと、その結果の名前。呼び出しは callAbout で表す。
func (m *Model) tailResults(trace []traceEvent) [][2]string {
	var out [][2]string
	var stack []traceEvent
	for _, ev := range trace {
		switch ev.kind {
		case "call":
			stack = append(stack, ev)
		case "return":
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].to == ev.from && stack[i].from == ev.to {
					if !ev.cancelled {
						out = append(out, [2]string{callAbout(m.partyText(stack[i].to), stack[i].label), ev.label})
					}
					stack = stack[:i]
					break
				}
			}
		}
	}
	return out
}

// decision（systemの中の判断）が結果resultになる、テスト条件の文。置き換えないならokが偽。
func (m *Model) decisionTexts(system, name, result string) ([]condText, bool) {
	return m.decisionCondTexts(system, name, result)
}

// 呼び出しの結果の事前条件の文。「注文サーバーの「支払う」の呼び出しがエラー「通信できない」を返す」。
// nthが1以上なら、1つの操作の中で同じ呼び出しを繰り返したときの、何回目か。
// appliedは、呼び出し先が処理をしたあとで、maybe appliedのfailが返ること。
// 「…の呼び出しが、処理をしたあとで、エラー「成否が分からない」を返す」。処理をしていない場合と、文を分ける。
func callText(party, op string, nth int, result string, fail, applied bool) string {
	if applied {
		// 読点を外すと「呼び出しが処理をした」と読めるので、処理をした相手を主語にする。読点は、主語と述語の組2つのあいだ
		times := ""
		if nth > 0 {
			times = fmt.Sprintf("%d回目の", nth)
		}
		return party + "が" + times + "「" + op + "」を処理したあとで、呼び出しがエラー「" + result + "」を返す"
	}
	text := party + "の「" + op + "」の"
	if nth > 0 {
		text += fmt.Sprintf("%d回目の", nth)
	}
	text += "呼び出しが"
	if fail {
		return text + "エラー「" + result + "」を返す"
	}
	return text + "「" + result + "」を返す"
}

// 送信の事後条件の文。「通知のサービスに「予約を知らせる」を送ってある」。
// 相手のstateを変える呼び出し（commandText）と、文の形を揃える。
// 前は期待結果に「…に「…」を送る」と書いた。テスト対象外へ送ったことは、操作をした人には、その場で見えない（2026-12-24）。
func sendText(party, op string) string { return party + "に「" + op + "」を送ってある" }

// E2Eテストで、送った先もテスト対象のときに、送信の事後条件の文に足す文。
const sendUncheckedText = "（応答を待たない送信。処理の結果はここでは確かめない）"

// 相手のstateを変える呼び出しの事後条件の文。「決済のサービスの「払われた代金を返金する」を呼び出してある」。
// 事前条件の文（…の「…」の呼び出しが「…」を返す）と、語を揃える。事後条件のほかの文と並べて読めるように、
// 操作のあとで成り立っていることを言う形にする。前は期待結果に「…を呼び出す」と書いた。
// その前は「…に「…」を頼む」で、describeが依頼の文のときに「頼む」が重なった（配送のサービスに「注文の商品の出荷を頼む」を頼む）。
func commandText(party, op string) string {
	return party + "の「" + op + "」を呼び出してある"
}

// 呼び出しが、テスト対象外の、相手のstateを変えるものかどうか。テスト仕様書の事後条件に載せるのに使う。
// operationは、commandと書いたもの。テスト対象外の、外部システムでないsystemのentry（アプリの側から見たサーバー）は、
// moveがあるもの（entryWrites）。アプリだけを書いたfurumospecと、サーバーも書いてアプリのテストの仕様書で、
// 頼んだことが載ったり載らなかったりしないようにする（2026-12-24）。
func (m *Model) commandCall(ev traceEvent) bool {
	if sys := m.Systems[ev.to]; sys != nil && ev.entry && !m.inScope(ev.to) {
		return m.entryWrites(sys.Entries[ev.callee])
	}
	return m.commandOperation(ev)
}

// 呼び出しが、commandと書いたoperationかどうか。範囲に依らない。
func (m *Model) commandOperation(ev traceEvent) bool {
	sys := m.Systems[ev.to]
	if sys == nil || ev.entry {
		return false
	}
	op := sys.Operations[ev.callee]
	return op != nil && op.Effect == syntax.OpCommand
}

// 呼び出し先が返しうるresultの数。
func (m *Model) resultCount(c *syntax.Call, sc scope) int {
	n := 0
	for _, o := range m.expected(c, sc) {
		if o.kind == "result" {
			n++
		}
	}
	return n
}

// 事後条件の列の、状態が変わらないときの文。
const unchangedText = "変わらない"

// テストケース1つの中身。記号や番号にする前の形。変更の前後を比べるのに使う。
type testRow struct {
	scen   string
	num    string    // シナリオテスト仕様書での番号
	pre    []preCond // 前提。ほかのsystemが返す結果も、ここに入る
	action string    // 操作
	expect string    // 期待結果
	state  string    // 事後条件
}

// ユースケースのトリガー1つについて、テストケースを、中身のまま並べる。
func (m *Model) testRows(seqs []sequence) []testRow {
	var out []testRow
	var dos [][][]string // out と同じ並びの、行ごとの do の順
	shown := 0
	for n, sq := range seqs {
		var rows []testRow
		dup := map[string]bool{}
		var paths []keptPath
		// computeCases と同じに、集合の件数の事前条件が違う続きの候補は、分ける
		for _, cp := range m.casePaths(sq) {
			for _, cv := range m.countVariants(sq, cp) {
				paths = append(paths, cv.path)
			}
		}
		for _, p := range paths {
			for _, pick := range m.cancelVariants(sq, p) {
				conds, cells, _, at := m.testCaseRows(sq, p, pick)
				if cells == nil {
					continue
				}
				key := strings.Join(cells, "\x00")
				for _, c := range conds {
					key += "\x00" + c.text
				}
				if dup[key] {
					continue
				}
				dup[key] = true
				rows = append(rows, testRow{scen: sq.scen.Name, pre: conds, action: cells[0], expect: cells[1], state: cells[2]})
				dos = append(dos, at.dos)
			}
		}
		// 番号の振り方は、testTableと同じ。
		if m.scope == nil {
			if len(rows) == 0 {
				continue
			}
			shown++
			n = shown - 1
		}
		for k := range rows {
			rows[k].num = fmt.Sprint(n + 1)
			if len(rows) > 1 {
				rows[k].num = fmt.Sprintf("%d-%d", n+1, k+1)
			}
		}
		out = append(out, rows...)
	}
	orders := make([]caseDos, len(out))
	for i := range out {
		orders[i] = caseDos{&out[i].pre, dos[i]}
	}
	addDoOrders(orders)
	return out
}

// 前提1つ。aboutは、何についての前提か。stateのキーか、インラインの処理の名前。
type preCond struct {
	about, text string
	row         int // テストケースの中の、何行目の操作の時点の前提か。-1は、最後の行
	// ユースケースのトリガーより前の手順が呼んだ、呼び出しの結果（その手順の行の前提）
	prior bool
	// 値の層の文（テスト条件）。setup の行では、値の層が作る時点ごとの文に置き換える（stepValueConds）
	value bool
	// 値の層の文が読む項目（condText の reads。一覧の中の項目は、一覧の番号）。setup の行で、時点ごとの文に置き換える項目の条件かを見る
	reads []int32
	// about が、経路の変数に無いとき（手順が導いた行は、ほかの経路の変数を読む）の、条件の変数。無ければ nil
	of *fvar
	// 値の条件が両立しないと書いた条件。同じレコードか別かを書く行の組では、比べない
	infeasible bool
	// この文が呼び名で言うレコード（given の名前）。「存在する」の行を出すかを決める（dropSaidExists）
	names []string
	// この行が、1件のレコードが存在するという行なら、そのレコードの given の名前。ほかは ""
	exists string
}

// 「存在する」の行は、ほかの行がそのレコードを言わないときだけ書く。テストする人が準備するレコードは全部どこかの行が言い、
// 同じレコードを2つの行で言わない。言う行は、同じ手順の行か、前の手順の行の事前条件で、次のどれか。
//   - 同じレコードの state の説明の行（有効な会員。2026-12-31）
//   - 呼び名でそのレコードを言う行（「クーポンを外す注文」の利用がある。2027-01-01）
func dropSaidExists(p keptPath, pre []preCond) []preCond {
	described := func(exist preCond, prefix string) bool {
		for _, c := range pre {
			v := p.condVar(c)
			if v != nil && c.row <= exist.row && v.prefix == prefix && v.ref == nil && !v.many && v.st.Name != syntax.ExistState {
				return true
			}
		}
		return false
	}
	said := func(at int, name string) bool {
		for i, c := range pre {
			if i != at && c.row <= pre[at].row && slices.Contains(c.names, name) {
				return true
			}
		}
		return false
	}
	var out []preCond
	for i, c := range pre {
		v := p.condVar(c)
		if v != nil && v.st.Name == syntax.ExistState && strings.HasSuffix(c.text, "が存在する") && described(c, v.prefix) {
			continue
		}
		if c.exists != "" && said(i, c.exists) {
			continue
		}
		out = append(out, c)
	}
	return out
}

// 事前条件の行に、呼び名で言うレコードを付ける。条件の変数がある行は、変数から読む。指したシナリオの行は、
// 指したシナリオのテストケースで付けたものを持っているので、そのままにする。
func (m *Model) fillNames(p keptPath, pre []preCond) []preCond {
	for i := range pre {
		c := &pre[i]
		v := p.condVar(*c)
		if c.value || c.names != nil || c.exists != "" || v == nil || v.prefix == "" || v.prefix == "*." {
			continue
		}
		owner, _, _ := strings.Cut(v.prefix, ".")
		// 呼び名が自分の名前でない given は、存在の行を落とさない（条件で選ぶレコードの有無は、条件そのもの）
		if v.st.Name == syntax.ExistState && strings.HasSuffix(c.text, "が存在する") && p.relSubj[owner] == "" && v.prefix == owner+"." {
			c.exists = owner
			continue
		}
		c.names = p.namesOf(owner)
		set := p.origin[c.about]
		switch {
		case v.member != "":
			c.names = append(c.names, p.namesOf(v.member)...)
		case v.ref != nil && set != nil:
			if t, ok := onlyTarget(v, set); ok {
				c.names = append(c.names, p.namesOf(v.st.Values[t].Name)...)
			}
		}
	}
	return pre
}

// 呼び名が言うレコード。
func (p keptPath) namesOf(name string) []string {
	if names, ok := p.relNames[name]; ok {
		return slices.Clone(names)
	}
	return []string{name}
}

// 関連端の値の条件の文が、指す先を1つだけ言うなら、その値の番号。「無いか、Aである」「AかBである」の文は、
// どの指す先も、必ず言うことにはならない。
func onlyTarget(v *fvar, set map[int]bool) (int, bool) {
	if set[0] && v.ref.decl.Mult != "1" {
		return 0, false
	}
	found := 0
	for i := 1; i < len(v.st.Values); i++ {
		if !set[i] {
			continue
		}
		if found != 0 {
			return 0, false
		}
		found = i
	}
	return found, found != 0
}

// 値の条件の文が、呼び名で必ず言うレコード。「AかB」の式は、両方が言うレコードだけ。
func (m *Model) exprNames(p *keptPath, x *vExpr, reads []int32) []string {
	vl := m.vals
	if vl == nil {
		return nil
	}
	if x != nil && (x.kind == exOr || x.kind == exImplies) {
		a, b := m.exprNames(p, x.a, nil), m.exprNames(p, x.b, nil)
		var out []string
		for _, n := range a {
			if slices.Contains(b, n) {
				out = append(out, n)
			}
		}
		return out
	}
	if x != nil && x.kind == exAnd {
		return append(m.exprNames(p, x.a, nil), m.exprNames(p, x.b, nil)...)
	}
	if x != nil {
		reads = vl.readsOf(x)
	}
	var out []string
	for _, i := range reads {
		it := &vl.items[i]
		// 関連端の条件の項目は、名前が「持ち主.関連端」か「持ち主.関連端=指す先」（relSubject）
		if key, ok := strings.CutPrefix(it.name, "\x01"); ok {
			key, target, _ := strings.Cut(strings.TrimSuffix(key, "\x01"), "=")
			owner, _, _ := strings.Cut(key, ".")
			out = append(out, p.namesOf(owner)...)
			if target != "" {
				out = append(out, p.namesOf(target)...)
			}
			continue
		}
		if it.qual != "" {
			owner, _, _ := strings.Cut(it.qual, ".")
			out = append(out, p.namesOf(owner)...)
		}
		switch {
		case it.setGiven():
			out = append(out, p.setKeys[it.coll]...)
		case it.coll != "":
			owner, _, _ := strings.Cut(it.coll, ".")
			out = append(out, p.namesOf(owner)...)
		}
	}
	return out
}

// 事前条件の1つの、条件の変数。
func (p keptPath) condVar(c preCond) *fvar {
	if v := p.vars[c.about]; v != nil {
		return v
	}
	return c.of
}

// 経路1本を、テストケース1つにする。返すのは、前提と、手順、期待結果、事後条件の3つの列。
func (m *Model) testCase(sq sequence, p keptPath) ([]preCond, []string) {
	conds, cells, _ := m.testCaseTrig(sq, p)
	return conds, cells
}

// testCase と同じ。3つ目は、ユースケースのトリガーの行の番号（0から）。
func (m *Model) testCaseTrig(sq sequence, p keptPath) ([]preCond, []string, int) {
	return m.testCaseTrigPick(sq, p, nil)
}

// testCaseTrig と同じ。pick は、E2Eテストで、待つのをやめた呼び出しの結果の組み合わせ（cancelVariants の1つ）。nil なら、成功の結果から選ぶ。
func (m *Model) testCaseTrigPick(sq sequence, p keptPath, pick []string) ([]preCond, []string, int) {
	conds, cells, trig, _ := m.testCaseRows(sq, p, pick)
	return conds, cells, trig
}

// テストケースの行ごとの、経路の記録の始まりの位置と、その記録（caseOf の rowAt と rowTrace）。
type rowsAt struct {
	at    []int
	trace []traceEvent
	dos   [][]string // 行ごとの、画面が自分で始めて、その行のうちに終えた処理（do）。始めた順。順を事前条件に書くのに使う（addDoOrders）
	// 行ごとの、操作を受けた画面の1回と、操作のあとに表示に戻った画面（stepscreen.go）。添字は手順の番号から1を引いたもの
	screens []stepScreen
	returns []stepReturn
	// 行ごとの、操作のあとに表示している画面の1回（スタックのいちばん上）と、導いた手順の行で呼んだ呼び出し先（system と名前）。
	// 導いた手順と setup を展開した行は経路の記録の位置（at）を持たないので、呼び出し先はこちらで読む。どちらも入力欄があるときだけ
	afters []stepScreen
	calls  [][][2]string
	// 行ごとの、操作のあとに表示している画面の全部（先頭はいちばん上の画面で afters と同じ。そのあとに、その中に表示している
	// 入れ子の画面を名前の順）と、操作の前とあとの、いちばん上の画面の state の値（キーは valKey。入れ子の画面の state と、
	// 値の中の state も入る。screenVals で画面ごとに引く）。入力欄があるときだけ。画面が分からない行は nil。値のマップは書き換えない
	shown                 [][]stepScreen
	valsBefore, valsAfter []map[string]string
	// 入力欄に値を入れる行を差し込む前の手順の番号から、あとの番号への対応（inputrows.go）。添字は前の番号から1を引いたもの。
	// 差し込みが無ければnil。testCaseRows の外で手順の番号を書く文（テストデータの文書、実行不可能の事前条件）が、これで読み替える
	renum []int
	// 差し込んだ入れる行（stepInputs の返したもの）。before は差し込む前の手順の番号。差し込みが無ければnil。
	// テストデータの表が、列の見出しの番号を、入れる行の番号にするのに使う（renum と合わせて読む）
	inputs []inputStep
}

// testCaseTrigPick と同じ。4つ目は、テストケースの行ごとの、経路の記録（p.trace。続きを選んだあとのもの）の始まりの位置。
// ユースケースのトリガーの行から後ろだけ。導いた手順と setup の行は -1。値の層が、判断を含む行の期待結果を引くのに使う
// （外からの呼び出しごとに行を分けたとき、1つのテストケースに、行ごとに違う期待結果がある）。
func (m *Model) testCaseRows(sq sequence, p keptPath, pick []string) ([]preCond, []string, int, rowsAt) {
	whole := m
	m = m.withChangedNames(&sq, &p)
	twins := m.twinStates(sq)
	// scenarioに到達したあとの続きは、ユースケースのトリガーを受けたsystemが、自分で始める処理（遷移した先の読み込み）。
	// その中のほかのsystemの呼び出しは、呼ばれた側から見れば、別の操作から始まる別の呼び出しなので、
	// 呼ばれた側の範囲のテスト仕様書には載せない。載せると、ユースケースのトリガーでは呼び出さないsystemの仕様書に、
	// そのシナリオのテストケースが現れる（ログインの画面の操作のテストケースに、ホームの読み込みの結果が並ぶ）。
	if m.scope != nil && !m.scope[sq.system] && p.contAt > 0 {
		p = p.truncated(p.contAt)
	}
	// E2Eテストでは、手順を、このテストケースのサーバーのデータに合わせて導き直す。導けなければ、E2Eテストとして実行不可能。
	p, sr, ok := m.casePath(sq, p)
	if !ok {
		return nil, nil, -1, rowsAt{}
	}
	sr.cancelPick = pick
	p = m.pickTailWith(sq, p, sr)
	trace := p.trace
	early := whole.earlyModels(&sq, &p)
	var pre []preCond
	var state, action []string
	// E2Eテストで、起動からの手順があるテストケースでは、事前条件のデータ（stateの条件）を、手順の1行目に書く。
	// データは、始める前に準備するもの。手順の途中の読み込みが、そのデータを読む。
	originRow := -1
	valueText := false     // 値の層の文を足しているあいだ真
	var valueReads []int32 // そのときの文が読む項目
	var condNames []string // そのときの文が呼び名で言うレコード（条件の変数からは分からないもの）
	addPre := func(about, text string) {
		// manyのstateの前提は、複数の文になる。文ごとに、別の前提にする。
		for _, line := range strings.Split(text, "\n") {
			dup := line == ""
			// 重複は、同じ行の中だけで除く（前の手順の条件と同じ文でも、あとの手順の条件として残す）
			for _, c := range pre {
				dup = dup || c.text == line && c.row == originRow
			}
			if !dup {
				if about == "" {
					about = line
				}
				pre = append(pre, preCond{about, line, originRow, false, valueText, valueReads, nil, false, condNames, ""})
			}
		}
	}
	var expect []string
	// 結果に付く値の文は、その結果を返した期待結果の文に続けて書く（「「取得完了」を返す。載った冊数は1」。2026-12-29）
	resultVals := m.resultValueTexts(&sq, keptPath{trace: trace, origin: p.origin, vars: p.vars})
	back := m.backLabelOf(sq, sr)
	// ユースケースのトリガーのあとに挟まる操作。beforeは、その操作の前の行の期待結果。
	type opRow struct {
		before []string
		action string
		at     int // 行が始まる、経路の記録の位置
	}
	var ops []opRow
	// 操作。経路の最初の、利用者の操作。画面を表示した時点でシステムが自分で始める処理は、画面を表示させる操作を書く。
	// 利用者の操作が無ければ、システムが自分で始める処理を、そのまま書く。
	var self []string
	opens := false // 利用者が画面を表示させて、そこでシステムが処理を始める
	firstIn := -1  // 見ているsystemがトリガーのsystemでないとき、外から最初に呼び出される出来事の位置
	// usecaseのトリガーがentryなら、経路の最初の呼び出しが、そのトリガーであるentryの呼び出し。
	// 呼び出す側は、テスト対象に入っていても、このテストケースでは、操作をする側として扱う。
	// 手順は、呼び出す側と、entryの文。期待結果は、entryが返す結果。entryが返す結果は、事前条件に書かない。
	start := m.startCall(sq, trace)
	for i, ev := range trace {
		if ev.kind == "self" {
			self = append(self, ev.label)
			opens = len(action) > 0
			continue
		}
		if ev.kind != "call" || m.inScope(ev.from) && i != start {
			break
		}
		// アクターの名前は書かない。テストでは、テストをする人が操作する。
		if ev.from == "" || m.Actors[ev.from] != nil {
			action = append(action, ev.label)
		} else {
			action = append(action, m.partyText(ev.from)+"が"+ev.label)
		}
	}
	if len(action) == 0 {
		action = self
	}
	// アプリの起動から、ユースケースのトリガーまでの手順。導けたときは、画面のstateについての条件を、事前条件に書かない。
	// 手順が、その状態を作る。
	derived := false
	if m.inScope(sq.system) {
		derived = sr.ok
	}
	if !m.inScope(sq.system) {
		// 見ているsystemが、ユースケースのトリガーがあるsystemではない。見ているsystemが、外から最初に呼び出されるところを、操作にする。
		// 呼び出されない経路は、このsystemのテストケースにならない。
		action, opens = nil, false
		for i, ev := range trace {
			if ev.kind == "call" && !ev.inner && !m.inScope(ev.from) && m.inScope(ev.to) {
				action = []string{m.partyText(ev.from) + "が" + ev.label}
				firstIn = i
				break
			}
		}
		if len(action) == 0 {
			return nil, nil, -1, rowsAt{}
		}
	}
	e2eFirst := m.scope == nil && derived
	// stateについての条件は、事前条件のデータの条件に直して書く。経路が条件を見た順に、stateごとに1回書く。
	written := map[string]bool{}
	// setupとmeanwhileで指したscenarioが作る条件は、事前条件に書かない。手順の行が、その状態を作る。
	// ユースケースのトリガーがあるsystemを見ていないときは、手順に行が入らないので、事前条件のままにする。
	made := m.madeKeys(sq, p)
	var corr map[string][]setupRef // あとの given の、setup の given の候補
	if p.setup != nil {
		// E2Eテストでsetupを手順の一部として読むときは、選んだテストケースが書いた値を、作ったものとする。
		made = map[string]bool{}
		for _, pr := range sq.scen.Priors {
			if pr.Kind == "meanwhile" && m.performs(sq, pr) {
				for key := range m.madeBy(pr, p) {
					made[key] = true
				}
			}
			// 関連端は、レコードのキーで書いた値（recWrites）に無い。指しているか（含むか）で照合した結果を使う（refCanon）
			if pr.Kind == "setup" && m.performs(sq, pr) {
				for key := range m.madeBy(pr, p) {
					if v := p.vars[key]; v != nil && v.ref != nil && !recordRef(v) {
						made[key] = true
					}
				}
			}
		}
		// あとのシナリオの given が、setup のどのレコードかが決まれば、そのレコードの値で照合する（setupCorrespondence）
		// 割り当て（setupCombos）が求めた候補を使う。関連端だけで決まる対応（逆方向の名前の無いレコード）は、関係の条件で足す
		corr = map[string][]setupRef{}
		if len(p.setup) > 0 {
			for g, refs := range p.setup[0].corr {
				corr[g] = append(corr[g], refs...)
			}
		}
		for g, refs := range setupCorrespondence(p) {
			if _, ok := corr[g]; !ok {
				corr[g] = refs
			}
		}
		// 割り当て（setupCombos）が、最後のシナリオの事前条件のうち setup が準備したと求めたもの
		if len(p.setup) > 0 {
			for key := range p.setup[0].made {
				made[key] = true
			}
		}
		// 関連端（件のキーで持つもの）: setup が最後に書いた指す先が、要る指す先に合えば、準備したもの。指す先のレコードは、
		// 最後のシナリオのどの given か（候補が1つのもの）で読み替える。どの given でもなければ、ほかのレコード
		lastRec := map[string]recWrite{}
		for _, s := range p.setup {
			for k, w := range s.recWrites {
				lastRec[k] = w
			}
		}
		recGiven := map[string]string{}
		for g, refs := range corr {
			if len(refs) == 1 {
				if rid, ok := p.setup[refs[0].Setup].rec[refs[0].Given]; ok {
					recGiven[rid] = g
				}
			}
		}
		for key, set := range p.origin {
			v := p.vars[key]
			if !recordRef(v) {
				continue
			}
			for _, r := range corr[strings.TrimSuffix(v.prefix, ".")] {
				rid, ok := p.setup[r.Setup].rec[r.Given]
				if !ok {
					continue
				}
				w, ok := lastRec[rid+"."+v.st.Name]
				if !ok || w.from == nil {
					continue
				}
				name := w.to
				if w.to != syntax.Null {
					name = otherRecord
					if g, ok := recGiven[w.to]; ok {
						name = g
					}
				}
				if i := valueIndex(v.st, name); i != absent && set[i] {
					made[key] = true
				}
			}
		}
		for key, set := range p.origin {
			v := p.vars[key]
			if v == nil || v.many || v.ref != nil || v.prefix == "" {
				continue
			}
			for _, r := range corr[strings.TrimSuffix(v.prefix, ".")] {
				rk := r.Given + "." + v.st.Name
				if rid, ok := p.setup[r.Setup].rec[r.Given]; ok {
					rk = rid + "." + v.st.Name
				}
				if w, ok := p.setup[r.Setup].recWrites[rk]; ok {
					if set[w.i] {
						made[key] = true
					}
					continue
				}
				// setup が変えずに残した値（setup のテストケースが、始める前に要った値）も、準備したもの
				if need, ok := p.setup[r.Setup].recNeed[rk]; ok && len(need) > 0 {
					all := true
					for i := range need {
						all = all && set[i]
					}
					if all {
						made[key] = true
					}
				}
			}
		}
		written := map[*syntax.State]int{}
		recWritten, tracked := map[string]int{}, map[*syntax.State]bool{}
		for _, s := range p.setup {
			for st, i := range s.writes {
				written[st] = i
			}
			for key, w := range s.recWrites {
				recWritten[key], tracked[w.st] = w.i, true
			}
		}
		for key, set := range p.origin {
			if v := p.vars[key]; v != nil && !v.many && v.prefix != "" {
				// サーバーの entity の state は、割り当てたレコードのキーで書いたものを読む
				if m.recordStates[v.st] {
					continue
				}
				if i, ok := recWritten[key]; ok {
					if set[i] {
						made[key] = true
					}
					continue
				}
				if m.recordStates[v.st] && tracked[v.st] {
					continue
				}
				if i, ok := written[v.st]; ok && set[i] {
					made[key] = true
				}
			}
		}
	}
	// E2Eテストで、ユースケースのトリガーのあとの続き（戻った画面の読み込み直し）が読む値のうち、トリガーの経路が書いた値。同じ種類のentityは
	// 同じレコードとみなすので、続きが読むのは、書いたあとの値。始める前に準備するものではない。
	if m.scope == nil && p.tailAt > 0 {
		ws := m.contWrites(sq, p)
		for key, set := range p.origin {
			v := p.vars[key]
			if v == nil || v.many {
				continue
			}
			if w, ok := ws[v.st]; ok && key != w.key && len(set) == 1 && set[w.idx] && tailRead(p, key) {
				made[key] = true
			}
		}
	}
	// E2Eテストで、手順の中で呼び出したentryが、トリガーの経路が読む値に変えたサーバーのデータ。手順が作るので、事前条件に書かない。
	var writes map[*syntax.State]int
	var r replayed // E2Eテストの、導いた手順の当てはめ直し。行ごとの事前条件と事後条件にも使う
	if m.scope == nil && derived {
		_, e := m.e2eKey(sq, p, sr)
		if e != nil {
			r = m.replay(e, p, m.replayChoices(p, sr), sr.cancelPick)
		}
		writes = r.written
		// 手順が書いた値と、トリガーの経路の事前条件のデータが合わなければ、E2Eテストとして実行不可能（2026-12-24）。
		// 手順でお気に入りに入れたあとで、入っていない商品を外す経路、など。
		for _, key := range sortedKeys(p.origin) {
			set := p.origin[key]
			if v := p.vars[key]; v != nil && !v.many && v.prefix != "" && !made[key] {
				if i, ok := writes[v.st]; ok && !set[i] {
					m.noteDroppedE2E(sq, p, v.st, set, i, nil, sr.agreeSearch)
					return nil, nil, -1, rowsAt{}
				}
			}
		}
		// 手順の中の呼び出しが、書く前に読んだ値（始める前の値）が、トリガーの経路が読む値と重ならない（2026-12-27）
		if e != nil && !r.agree && r.bad == nil {
			// 待つのをやめた呼び出しが、どの結果でもデータに合わない
			return nil, nil, -1, rowsAt{}
		}
		if e != nil && !r.agree && r.badLeft < 0 {
			m.noteDroppedE2E(sq, p, r.bad, e.origin[r.bad], -1, r.ini[r.bad], sr.agreeSearch)
			return nil, nil, -1, rowsAt{}
		}
	}
	var tailNeed map[*syntax.State]map[int]bool // E2Eテストで、戻った画面の読み込みで選んだ結果の経路が、始める前の値に求めるもの
	origin := func(key string) (string, bool) {
		v := p.vars[key]
		if v == nil || p.origin[key] == nil {
			return "", false
		}
		if made[key] {
			return "", true
		}
		if i, ok := writes[v.st]; ok && !v.many && p.origin[key][i] {
			return "", true
		}
		if (opens || derived) && v.prefix == "" {
			// 画面を表示させる操作から始まるテストケース。画面のstateは、表示した時点の値に決まるので、準備するものではない。
			return "", true
		}
		if derived && v.prefix != "" && m.ownEntityState(sq.system, v.st) {
			// 画面を持つsystemのentityのstate（アプリの中のデータ）は、手順が作る。準備するものではない。
			return "", true
		}
		set := p.origin[key]
		// E2Eテストで、導いた手順の中の呼び出しが、書く前に読む値（当てはめ直しの ini）があれば、その重なりに絞る（2026-12-27）。
		// 手順が、その値でしか選んだ結果を返さないので、重ならない値で準備すると、手順の期待結果と合わない
		// （確定が「記録済みだった」を返すのは、売上がある か取り消されているときだけ）。setup の narrowStartConds と同じ考え方
		// トリガーの経路が条件を書かない（どの値でもよい）データは、絞らない。手順の行の条件（stepRowFacts）が、読む行に書く
		text, ok := originText(key, v, set)
		if ini, has := r.ini[v.st]; has && !v.many && text != "" {
			if both := intersect(set, ini); len(both) > 0 && len(both) < len(set) {
				set = both
				text, ok = originText(key, v, both)
			}
		}
		// 戻った画面の読み込みで選んだ結果（tailNeed）が、始める前の値を絞るなら、その重なりに絞る（2026-12-27）。
		// 選んだ結果の表示を期待結果に書くので、重ならない値で準備すると、期待結果と合わない
		if need, has := tailNeed[v.st]; has && !v.many && text != "" {
			if both := intersect(set, need); len(both) > 0 && len(both) < len(set) {
				text, ok = originText(key, v, both)
			}
		}
		// 同じstateについての条件が、2つのgivenにあれば、どのgivenのことかを書く（2026-12-24）。前は、いつもの届け先を変える
		// テストケースに「届け先が登録されている」「届け先が登録されていない」が、どちらの届け先かを書かずに並んだ。
		name := strings.TrimSuffix(v.prefix, ".")
		if p.saidBySubject(v, set) {
			text = ""
		}
		if text != "" && v.st.Name == syntax.ExistState {
			text = existText(p.subjectOf(name), strings.HasSuffix(text, "が存在する"))
			// 関係で決めた given のレコードは、関連端が指していれば存在する（消したレコードは指せない）。関連端の条件とは別には
			// 書かない。指していないことがある関連端では、指していなくてもトリガーは実行されるので、事前条件でもない
			if p.relKeys[name] != "" && strings.HasSuffix(text, "が存在する") {
				text = ""
			}
		} else if text != "" && v.subj == "" && v.ref == nil && (sameStateGivens(p)[v.st] || twins[v.st] || p.relSubj[name] != "") {
			text = p.subjectOf(name) + ": " + text
		}
		return text, ok
	}
	uniq := func(list []string, s string) []string {
		if s == "" || contains(list, s) {
			return list
		}
		return append(list, s)
	}
	outcome := func(ev traceEvent) string {
		if ev.fail {
			return "エラー「" + ev.label + "」"
		}
		return "「" + ev.label + "」"
	}
	returnText := func(ev traceEvent, i int) string {
		s := outcome(ev) + "を返す"
		if vs := resultVals[i]; len(vs) > 0 {
			s += "。" + strings.Join(vs, "。")
		}
		return s
	}
	// テスト対象外の呼び出しが返した結果。経路の順。ユースケースのトリガーの行の、事前条件になる。
	// rowは、見ているsystemがトリガーのsystemでなく、外からの呼び出しごとに行を分けたとき、その結果を受けた行（0から）
	type returned struct {
		call, ret traceEvent
		row       int
		at        int // 結果が返った、経路の記録の位置
	}
	// E2Eテストで、テスト対象の中の呼び出しが返した結果に付く値の文。行の番号（len(ops)）ごと。行の期待結果に括弧で添える
	responseAt := map[int][]string{}
	var outs []returned
	var decided []traceEvent // decisionの結果。経路の順。テスト条件の文を、事前条件と手順の文の後ろに書く
	var decidedAt []int      // decisionの結果を出した時点の、挟まる操作の行の数
	moved := map[string]bool{}
	last := map[string]int{} // stateごとに、最後の変更を書いた位置
	// 結果を待っている呼び出し。外側から順。colは、呼び出しの表の列になる呼び出し。
	type openCall struct {
		ev    traceEvent
		col   bool
		start bool // usecaseのトリガーであるentryの呼び出し
	}
	var stack []openCall
	// テスト対象の中の処理を、呼び出している途中か
	inside := func() bool {
		for _, c := range stack {
			if m.inScope(c.ev.to) {
				return true
			}
		}
		return false
	}
	// テスト対象外の相手を呼び出したこと、送ったこと。事後条件に、記録の変化のあとに、経路の順で並べる。
	var outward []string
	// 外からの呼び出しごとに行を分けたときの、事後条件の文ごとの行（トリガーの行から数えて何番目か。len(ops)）
	var stateAt, outwardAt []int
	var created createdLines
	var unlinked map[string]string          // 関連端を外した move のキーと、その事後条件の行
	lastShown := map[*syntax.State]string{} // stateごとに、期待結果でいちばん最後に見えた文（addShown）
	var decidedIn []int                     // 判断の記録の位置
	sameMoved := sameStateGivensMoved(p, trace)
	cancelReturned := false // 待つのをやめた呼び出しの結果（cancelled のreturn）を読んだ。キャンセルする操作の行で戻す
	for i, ev := range trace {
		if ev.inner {
			continue
		}
		switch ev.kind {
		case "decision":
			decided = append(decided, ev)
			decidedAt = append(decidedAt, len(ops))
			decidedIn = append(decidedIn, i)
		case "given":
			// stateの全部の値を並べた条件（when 注文.出荷依頼 is まだ | 頼んだ）は、どの値でも成り立つ。事前条件ではない。
			// 前は、経路の途中で作ったstate（支払い済みに入って決まる出荷依頼）を見る条件が、事前条件のデータに直せず、
			// 「まだ出荷を頼めていない注文。または出荷を頼んだ注文」と、注文がまだ無いテストケースの事前条件に載った（2026-12-24）。
			if !m.inScope(ev.from) || ev.always {
				continue
			}
			// E2Eテストでは、fresh で付け替えたレコードの state を、事前条件に書かない。テストする人が手順の前に用意するデータではない。
			// 範囲を渡した仕様書（サーバーのテスト）では、テストが用意するので、書く（2026-12-28）
			if m.scope == nil && isFreshKey(ev.key) {
				continue
			}
			text := ev.label
			// 経路が消したレコードが、消す前に集合に含まれていたなら、その件数を足す
			if t := m.countedText(p, ev, trace[:i]); t != "" {
				text = t
			}
			fromOrigin := false
			afterChange := false // 経路の途中でstateを変えたあとに見た条件
			if ev.key != "" {
				if written[ev.key] {
					continue
				}
				if ev.key == "*" && (m.scope != nil || ev.rel().set != nil) {
					// 集合の条件は、state ごとの事前条件のデータに直さない。E2Eテストでも、条件の文のまま書く
					// 2つ以上のstateを and でつないだ条件。範囲を渡した仕様書では、条件の文のまま書く。
					// 前は、E2Eテストと同じく空の文にしていた。E2Eテストは、あとで事前条件のデータをstateごとに書くが、範囲を渡した仕様書は
					// 書かないので、条件が事前条件から消え、事前条件も手順も同じで、結果だけが違うテストケースが並んだ
					// （ネットショップのサーバーのテストの「在庫があった」と「在庫が無かった」。2026-12-24）。
				} else if o, ok := origin(ev.key); ok || ev.key == "*" {
					written[ev.key] = true
					text, fromOrigin = o, ok
				} else if moved[ev.key] {
					// 事前条件のデータの条件に直せなかった。経路の途中でstateを変えたあとに見た条件は、そう書く。
					text = "ここまでの変更のあとで「" + text + "」"
					afterChange = true
				}
			}
			about := ev.key
			if about == "" || about == "*" {
				about = ev.to
			}
			// サーバーのデータは、手順の1行目に書く。externalの値（時間で変わる）だけの条件は、要る行（この行）に書く。
			if fromOrigin && e2eFirst && !externalOnly(p.vars[ev.key], p.origin[ev.key]) {
				originRow = 0
			}
			// 外からの呼び出しごとに行を分けたときは、始める前のデータの条件は、経路のどこで見たかによらず1行目に、
			// 途中で変えたあとに見た条件だけを、その行に書く。事前条件のデータに直せなかった条件（2つのstateを and でつないだもの、
			// 範囲を渡した仕様書で条件の文のまま書くもの）も、始める前のデータについての条件なので、1行目
			if firstIn >= 0 {
				originRow = 0
				if afterChange {
					originRow = len(ops)
				}
			}
			if ev.rel().names != nil {
				condNames = ev.rel().names
			}
			addPre(about, text)
			condNames = nil
			originRow = -1
		case "call":
			// 見ているsystemがトリガーのsystemでないとき、外から2つ目からの呼び出し（アプリの1つの操作が、読んでから書く）は、
			// 行を分ける。1つの行に、2つの呼び出しの結果が並ばないようにする。テスト対象の中から外を呼んで、そこから呼び返されるものは分けない
			if firstIn >= 0 && i > firstIn && !ev.inner && !m.inScope(ev.from) && m.inScope(ev.to) && !inside() {
				ops = append(ops, opRow{before: expect, action: m.partyText(ev.from) + "が" + ev.label, at: i})
				expect = nil
			}
			stack = append(stack, openCall{ev, m.external(ev) && i != start, i == start})
			// 相手のstateを変える呼び出しは、操作のあとで成り立っていること。事後条件に、経路で起きた順に書く。
			// 操作をした人には、その場で見えない。あとから記録や相手の側の履歴で確認するので、期待結果には書かない
			// （2026-12-24）。結果を準備する事前条件は、いままでどおり書く。
			if i != start && m.external(ev) && m.commandCall(ev) {
				if t := commandText(m.partyText(ev.to), ev.label); !contains(outward, t) {
					outward, outwardAt = append(outward, t), append(outwardAt, len(ops))
				}
			}
		case "send":
			// 送信も、事後条件に書く。送った先で誰に何が見えるかは、furumospecからは分からない。
			if m.external(ev) {
				text := sendText(m.partyText(ev.to), ev.label)
				// E2Eテストで、送った先もテスト対象なら、送った先の処理の結果は、このテストケースでは確かめない。
				// 送った先の処理は、その entry をユースケースのトリガーにしたシナリオでテストする
				if m.scope == nil && m.hasContent(m.Systems[ev.to]) {
					text += sendUncheckedText
				}
				if !contains(outward, text) {
					outward, outwardAt = append(outward, text), append(outwardAt, len(ops))
				}
			}
		case "return":
			// この結果を待っていた呼び出しを探す。
			at := -1
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].ev.to == ev.from && stack[i].ev.from == ev.to {
					at = i
					break
				}
			}
			if at < 0 {
				continue
			}
			c := stack[at]
			stack = stack[:at]
			if ev.cancelled {
				cancelReturned = true
			}
			switch {
			case c.start && m.inScope(c.ev.to):
				// ユースケースのトリガーであるentryが返す結果。検証するもの。
				if ev.direct {
					return nil, nil, -1, rowsAt{}
				}
				expect = uniq(expect, returnText(ev, i))
			case c.col:
				// 待つのをやめたあとにentryが返した結果は、呼び出し元が受け取らない。準備するものではない
				if ev.label != "" && !ev.cancelled {
					outs = append(outs, returned{c.ev, ev, len(ops), i})
				}
			case m.inScope(c.ev.to) && !m.inScope(c.ev.from):
				// テスト対象が、外から呼び出されて、結果を返す。
				// 呼び出しが届かなかった経路は、テスト対象のテストケースにならない。
				// 結果を返したあとで応答が届かなかった経路（maybe appliedのfail）も、ならない。
				// テスト対象から見ると、その結果を返した経路と同じで、そのfailを返してはいない。
				if ev.direct || ev.applied {
					return nil, nil, -1, rowsAt{}
				}
				expect = uniq(expect, returnText(ev, i))
			case len(resultVals[i]) > 0 && m.inScope(c.ev.from) && m.inScope(c.ev.to):
				// テスト対象の中の呼び出し（E2Eテストで、画面がサーバーを呼ぶ）の結果に付く値。画面がその値を表示するとは
				// 書いていないので、画面の表示の文と区別して、括弧で添える（「一覧が表示される（図書館のサーバーの応答: 載った冊数は1）」）
				responseAt[len(ops)] = append(responseAt[len(ops)], m.partyText(c.ev.to)+"の応答: "+strings.Join(resultVals[i], "。"))
			case ev.direct || ev.applied:
				// テスト対象の中の呼び出しが、届かなかったか、呼び出し先が処理をしたあとに失敗を返した。
				// データでは起こせないので、前提に書く。
				if firstIn >= 0 {
					originRow = len(ops)
				}
				addPre(callAbout(m.partyText(c.ev.to), c.ev.label), callText(m.partyText(c.ev.to), c.ev.label, 0, ev.label, true, ev.applied))
				originRow = -1
			}
		case "move":
			// テスト対象の中の処理と、そこから呼び出した、テスト対象外の処理が変えたものを、書く。
			// テスト対象外のentryの中で起きた変更は、書かない。
			own := m.inScope(ev.from) || len(stack) > 0 && stack[len(stack)-1].col && !stack[len(stack)-1].ev.entry
			if ev.label != "" && own {
				// 1件のstateを続けて変えたときは、終わったときの値だけを書く。
				if i, ok := last[ev.key]; ok && ev.key != "" && !ev.many && stateAt[i] == len(ops) {
					state = append(state[:i], state[i+1:]...)
					stateAt = append(stateAt[:i], stateAt[i+1:]...)
					for k, j := range last {
						if j > i {
							last[k] = j - 1
						}
					}
				}
				label := ev.label
				// 同じstateを持つgivenが2つ以上あれば、どのgivenの値かを書く。事前条件の文と同じ規則（2026-12-29）。
				// 前は、既定の届け先を替えるテストケースの事後条件に「既定の届け先ではない届け先」「既定の届け先」と、どちらの届け先かを
				// 書かずに並び、前の既定の届け先が既定でなくなったことが読めなかった
				if v := p.vars[ev.key]; v != nil && v.st.Name == syntax.ExistState {
					// 存在するかの文は、主語を含む。関係で決めた given の関連端を変えたあとは、主語を「…だった…」にする
					name := strings.TrimSuffix(v.prefix, ".")
					if ev.moved == syntax.ExistYes {
						created.add(ev.key, label)
					} else if line, ok := unlinked[p.relKeys[name]]; ok {
						// 関連端を外してから、指していたレコードを消すのは、削除の1行で言う
						if j := slices.Index(state, line); j >= 0 {
							state, stateAt = slices.Delete(state, j, j+1), slices.Delete(stateAt, j, j+1)
							for k, n := range last {
								if n > j {
									last[k] = n - 1
								}
							}
						}
					} else if was := p.relWas[name]; was != "" && movedKey(trace, p.relKeys[name]) {
						label = was + strings.TrimPrefix(label, p.subjectOf(name))
					}
				} else if v != nil && !v.many && v.prefix != "" && v.ref == nil {
					name := strings.TrimSuffix(v.prefix, ".")
					if v.subj != "" {
						label = v.subj + ": " + label
					} else if was := p.relWas[name]; was != "" && movedKey(trace, p.relKeys[name]) {
						label = was + ": " + label
					} else if sameMoved[v.st] || twins[v.st] || p.relSubj[name] != "" {
						label = p.subjectOf(name) + ": " + label
					}
				}
				if v := p.vars[ev.key]; v != nil && !v.many && v.st.Name != syntax.ExistState {
					if v.ref == nil {
						created.value(v.prefix, createdValue{label: label, short: unprefixed(label, p.subjectOf(strings.TrimSuffix(v.prefix, ".")), ev.label)})
					} else if ev.moved != syntax.Null && v.member == "" {
						created.value(v.prefix, createdValue{label: label, ref: createdRef(v, ev.moved)})
					} else if ev.moved == syntax.Null {
						if unlinked == nil {
							unlinked = map[string]string{}
						}
						unlinked[ev.key] = label
					}
				}
				if o := ev.rel().others; o != "" {
					label += "。" + o
				}
				if !contains(state, label) {
					last[ev.key] = len(state)
					state = append(state, label)
					stateAt = append(stateAt, len(ops))
				}
				moved[ev.key] = true
			}
		case "show", "note":
			if m.inScope(ev.from) {
				expect, _ = addShown(expect, lastShown, back(ev.kind, ev.label), ev.state)
			}
		case "siblings":
			if m.inScope(ev.from) {
				mark := siblingsMark
				if ev.label == "end" {
					mark = siblingsEnd
				}
				expect = append(expect, mark)
			}
		case "op":
			// ユースケースのトリガーのあとに挟まる、同じアクターの操作（応答が届く前に、cancelの文でキャンセルする操作）。行を分ける。
			// キャンセルした呼び出しの応答は届かない。待っている呼び出しから外す（キャンセルする操作の中の呼び出しを、その外で読む）。
			// 呼び出し先のentryが処理を終えて結果を返していれば（cancelled のreturn）、もう外してある
			for k := len(stack) - 1; k >= 0 && !cancelReturned; k-- {
				if stack[k].ev.from == ev.to {
					stack = append(stack[:k:k], stack[k+1:]...)
					break
				}
			}
			cancelReturned = false
			// テスト対象外のsystemの操作は、手順に書かない。テスト対象からは、呼び出し元が待つのをやめたことは見えない
			// （呼び出された処理は、最後まで実行する）。
			if !m.inScope(ev.to) {
				continue
			}
			ops = append(ops, opRow{before: expect, action: ev.label, at: i})
			expect = nil
		}
	}
	state, stateAt = created.merge(state, stateAt)
	// 期待結果を、手順の探索で実行し直した結果に置き換えたら、トリガーの行の do の順は、経路の記録の順と合わないことがある
	replaced := false
	var tailPicks []tailPick
	var reshown []stepFrame // 期待結果を実行し直した結果に置き換えたときの、終わりの画面のスタック
	if len(ops) == 0 {
		before := dropSiblings(expect)
		expect = m.siblingExpect(sq, p, sr, expect)
		expect, tailPicks, reshown = m.reshowExpect(sq, p, sr, expect)
		expect = m.cancelExpect(sq, p, sr, expect)
		replaced = strings.Join(before, "\x00") != strings.Join(expect, "\x00")
	}
	if len(ops) > 0 {
		for i := range ops {
			ops[i].before = dropSiblings(ops[i].before)
		}
		expect = dropSiblings(expect)
		// 最後の操作の行の期待結果は、いまのexpect。それより前の行は、opsに持っている。
		ops = append(ops, opRow{before: expect})
		expect = ops[0].before
	}
	// E2Eテストの、呼び出しの結果に付く値。その結果を受け取った行の、最後の期待結果に括弧で添える。期待結果が無い行は、括弧を付けずに1行にする
	for k, rs := range responseAt {
		attach := func(list []string) []string {
			t := strings.Join(rs, "。")
			if len(list) == 0 {
				return []string{t}
			}
			out := append([]string(nil), list...)
			out[len(out)-1] += "（" + t + "）"
			return out
		}
		switch {
		case len(ops) == 0:
			expect = attach(expect)
		case k < len(ops):
			ops[k].before = attach(ops[k].before)
			if k == 0 {
				expect = ops[0].before
			}
		}
	}
	// テスト対象外の呼び出しが返す結果は、準備するもの。ユースケースのトリガーの行の、事前条件に書く。
	// 書くのは、失敗を返す場合と、成功の結果が2つ以上ある呼び出しの場合。手順を導く処理と、同じ規則。
	// 同じ呼び出しを繰り返したときは、何回目かを書く。
	total := map[string]int{}
	for _, o := range outs {
		total[callAbout(m.partyText(o.call.to), o.call.label)]++
	}
	nth := map[string]int{}
	// E2Eテストで、前の行のsetupが到達したafterが書く項目と、最後に書いた行。テスト条件の文に、どの手順のあとの値かを添える
	wroteAt := map[int32]int{}
	// setup ごとの、テスト仕様書の最初の行と最後の行（0から）。展開した setup は、2行以上（setupRows）
	setupFirst, setupLast := make([]int, len(p.setup)), make([]int, len(p.setup))
	for k, n := range setupRows(p.setup) {
		if k > 0 {
			setupFirst[k] = setupLast[k-1] + 1
		}
		setupLast[k] = setupFirst[k] + n - 1
	}
	var wrote func(k int, s setupCase)
	wrote = func(k int, s setupCase) {
		// setup の中の setup が先に行われ、そのあとに setup のシナリオの経路と、手順の中で呼んだ entry の経路
		for _, in := range s.c.p.setup {
			wrote(k, in)
		}
		for _, it := range m.afterItems(s.ps, s.c.p.trace) {
			wroteAt[it] = k
		}
		for _, tr := range s.traces {
			for _, it := range m.afterItems(s.ps, tr) {
				wroteAt[it] = k
			}
		}
	}
	for k, s := range p.setup {
		wrote(setupLast[k], s)
	}
	afterStep := func(t condText) string {
		last := -1
		for _, it := range t.reads {
			if k, ok := wroteAt[it]; ok && k > last {
				last = k
			}
		}
		if last < 0 {
			return t.text
		}
		return fmt.Sprintf("（手順%sのあと）%s", stepRefText(last+1), t.text)
	}
	var valueSteps []string // テスト条件のうち、入れる値を含む文。ユースケースのトリガーの文の後ろに足す
	// 値を読む条件が無ければ集めないので、使うときに1回だけ集める
	var assignedList []assignedAfter
	gathered := false
	assigned := func() []assignedAfter {
		if !gathered {
			assignedList, gathered = m.assignedAfters(&sq, &p), true
		}
		return assignedList
	}
	for _, o := range outs {
		about := callAbout(m.partyText(o.call.to), o.call.label)
		nth[about]++
		if firstIn >= 0 {
			originRow = o.row // 外からの呼び出しごとに行を分けたときは、その結果を受けた行に書く
		} else if len(ops) > 0 {
			// ユースケースのトリガーのあとに操作の行があるときは、その結果を受けた時点の行（トリガーの行か、挟まる操作の行）に書く。
			// 前は最後の行に書いていて、キャンセルする操作の行に、トリガーを受けたサーバーの呼び出しの結果が載った
			originRow = trigRow(o.row)
		}
		// values のブロックに条件があれば、結果の代わりに、その結果に入るテスト条件を書く（成功の結果も）
		by := m
		if em := early[o.at]; em != nil {
			by = em
		}
		if texts, ok := by.callCondTexts(o.call.to, o.call.callee, o.ret.label); ok {
			texts = m.existTexts(texts, &p)
			for _, t := range texts {
				t, ok := m.assignedCond(assigned, o.at, t)
				if !ok {
					continue
				}
				if t.step {
					valueSteps = uniq(valueSteps, afterStep(t))
				} else {
					valueText, valueReads = true, t.reads
					condNames = m.exprNames(&p, t.expr, t.reads)
					addPre(about, afterStep(t))
					condNames = nil
					valueText, valueReads = false, nil
				}
			}
			continue
		}
		// 結果に付く値があれば、成功の結果が1つでも、準備する応答の中身として書く（「…の呼び出しが「取得完了」を返す。載った冊数は1」）
		vals := resultVals[o.at]
		if !o.ret.fail && o.call.results < 2 && len(vals) == 0 {
			continue
		}
		k := 0
		if total[about] > 1 {
			k = nth[about]
		}
		// 呼び出し先はテスト対象外で、テストでは差し替える。処理をしたかどうかは、差し替えた相手の応答からは区別しない。
		text := callText(m.partyText(o.call.to), o.call.label, k, o.ret.label, o.ret.fail, false)
		if len(vals) > 0 {
			text += "。" + strings.Join(vals, "。")
		}
		addPre(about, text)
	}
	// 戻った画面の読み込みの中で選んだ結果（tailpick.go）。トリガーの経路の呼び出しの結果と同じく、トリガーの行に書く
	originRow = -1
	for _, tp := range tailPicks {
		for _, c := range m.tailPreconds(tp) {
			valueText, valueReads = c.value, c.reads
			if c.value {
				condNames = m.exprNames(&p, nil, c.reads)
			}
			addPre(c.about, c.text)
			valueText, valueReads, condNames = false, nil, nil
		}
	}
	originRow = -1
	// decisionの結果は、手順にも矢印にも出さない。その結果になるテスト条件を、呼び出しの結果と同じく書く。
	for di, ev := range decided {
		// テスト対象でない system の判断の条件は、そのテストで準備する値ではない
		if !m.inScope(ev.from) {
			continue
		}
		// 呼び出しの結果と同じく、その判断をした時点の行に書く。
		// 外からの呼び出しごとに行を分けたとき（firstIn）は、判断の条件は始める前のデータの条件なので、データの条件と同じく1行目に書く。
		// 前は最後の行に書いていて、1つ目の呼び出しの中の判断の条件が、2つ目の呼び出しの時点の条件に読めた
		switch {
		case firstIn >= 0:
			originRow = 0
		case len(ops) > 0:
			originRow = trigRow(decidedAt[di])
		}
		by := m
		if em := early[decidedIn[di]]; em != nil {
			by = em
		}
		texts, ok := by.decisionTexts(ev.from, ev.callee, ev.label)
		if !ok {
			continue
		}
		texts = m.existTexts(texts, &p)
		for _, t := range texts {
			t, ok := m.assignedCond(assigned, decidedIn[di], t)
			if !ok {
				continue
			}
			if t.step {
				valueSteps = uniq(valueSteps, afterStep(t))
			} else {
				valueText, valueReads = true, t.reads
				condNames = m.exprNames(&p, t.expr, t.reads)
				addPre("decision\x00"+ev.from+"."+ev.callee, afterStep(t))
				condNames = nil
				valueText, valueReads = false, nil
			}
		}
		originRow = -1
	}
	// assume から来る条件（読んだ state の値のもとで成り立つ、項目の関係）。値の層が文を返す。
	// E2Eテストで、前の行の setup が書いた state の値から来るものは、書かない（前の行の手順が作る値で、準備するものではない）
	var setupStates map[*syntax.State]bool
	for _, s := range p.setup {
		for st := range s.writes {
			if setupStates == nil {
				setupStates = map[*syntax.State]bool{}
			}
			setupStates[st] = true
		}
	}
	for _, t := range m.assumeCondTexts(&p, setupStates) {
		if t.step {
			valueSteps = uniq(valueSteps, afterStep(t))
		} else {
			valueText, valueReads = true, t.reads
			condNames = m.exprNames(&p, t.expr, t.reads)
			addPre(t.text, afterStep(t))
			condNames = nil
			valueText, valueReads = false, nil
		}
	}
	// setupとmeanwhileで指したscenarioが、始める前に要るデータ（枠が空いている）。このテストケースでも、始める前に準備する。
	// 指したscenarioが作る値を事前条件から外すだけでは、指したscenarioが要る値が、どこにも書かれない。
	// E2Eテストでは、手順の1行目に書く。アプリの中のデータは、手順が作るので書かない。
	// E2Eテストでsetupを手順の一部として読むときは、選んだテストケースの事前条件を、そのsetupの行に書く。
	// 前のsetupが書いたstateについての条件は、書かない。
	setupWritten := map[*syntax.State]bool{}
	setupRecWritten := map[string]bool{} // サーバーの entity の state は、件のキーで
	startConds := map[int]startCond{}    // 始める前のデータの条件（pre の添字ごと）。重なりで1つにする（narrowStartConds）
	for k, s := range p.setup {
		for _, c := range s.c.conds {
			v := s.c.p.vars[c.about]
			// サーバーの entity の state は、割り当てたレコードのキーで、前の setup が書いたかを見る
			about := c.about
			if v != nil && v.prefix != "" {
				g := strings.TrimSuffix(v.prefix, ".")
				if rid, ok := s.rec[g]; ok && strings.HasPrefix(about, g) {
					about = rid + about[len(g):]
				}
			}
			if v != nil && (m.recordStates[v.st] && v.prefix != "" && setupRecWritten[about] || !(m.recordStates[v.st] && v.prefix != "") && setupWritten[v.st]) {
				continue
			}
			originRow = setupFirst[k]
			if s.expanded {
				// 展開した setup は、指したシナリオのトリガーの行の条件だけを、その行に書く。ほかの行の条件は、起動から導いた手順の
				// 行のもの（検索の結果など）で、展開した手順には無い
				if c.row >= 0 && c.row != s.c.trig {
					continue
				}
				originRow = setupLast[k]
			}
			n := len(pre)
			valueText, valueReads, condNames = c.value, c.reads, c.names
			addPre(c.about, c.text)
			if len(pre) == n+1 {
				pre[n].exists = c.exists
			}
			valueText, valueReads, condNames = false, nil, nil
			if v != nil && len(pre) == n+1 && !v.many && v.prefix != "" && s.c.p.origin[c.about] != nil {
				startConds[n] = startCond{v, s.c.p.origin[c.about], about}
			}
			originRow = -1
		}
		// この setup の given が、前の setup のどのレコードか（名前の違う given に結んだもの）と、new で別にしたもの
		for _, t := range setupStepRefs(p, k) {
			originRow = setupFirst[k]
			addPre("setup\x00"+strconv.Itoa(k)+"\x00"+t, t)
			originRow = -1
		}
		for st := range s.writes {
			setupWritten[st] = true
		}
		for key := range s.recWrites {
			setupRecWritten[key] = true
		}
	}
	for _, pr := range sq.scen.Priors {
		ps := m.priorSeq(pr)
		// 入れ子の setup を展開した手順（sq.bare）の setup は、外側の手順として前に並ぶので、ここでは書かない
		if ps == nil || !m.performs(sq, pr) || pr.InE2E || (p.setup != nil || sq.bare) && pr.Kind == "setup" {
			continue
		}
		// 指したscenarioに流れ込む経路のどれでも行えればよい。全部の経路が読むstateだけを、値を合わせて書く。
		need := map[string]map[int]bool{}
		for i, pp := range ps.all {
			for key, set := range pp.origin {
				if i > 0 && need[key] == nil {
					continue
				}
				if need[key] == nil {
					need[key] = map[int]bool{}
				}
				for x := range set {
					need[key][x] = true
				}
			}
			for key := range need {
				if pp.origin[key] == nil {
					delete(need, key)
				}
			}
		}
		for _, key := range sortedKeys(need) {
			v := ps.all[0].vars[key]
			if v == nil || v.prefix == "" || m.ownEntityState(sq.system, v.st) {
				continue
			}
			if text, ok := originText(key, v, need[key]); ok && text != "" && !ps.all[0].saidBySubject(v, need[key]) {
				// 同じstateについての条件が、2つのgivenにあれば、どのgivenのことかを書く。経路の事前条件のデータ（origin）と同じ。
				// 前は、指したシナリオが要るデータにだけ、付けていなかった（「返品していない注文」とだけ出た）
				name := strings.TrimSuffix(v.prefix, ".")
				if v.st.Name == syntax.ExistState {
					text = existText(ps.all[0].subjectOf(name), strings.HasSuffix(text, "が存在する"))
					if ps.all[0].relKeys[name] != "" && strings.HasSuffix(text, "が存在する") {
						continue
					}
				} else if v.subj == "" && v.ref == nil && (sameStateGivens(p)[v.st] || sameStateGivens(ps.all[0])[v.st] || twins[v.st] || ps.all[0].relSubj[name] != "") {
					text = ps.all[0].subjectOf(name) + ": " + text
				}
				if derived {
					originRow = 0
				}
				addPre(key, text)
				originRow = -1
			}
		}
	}
	// あとのシナリオの given が、setup のどのレコードか（「会員証の会員」: 1の「統合元の会員」）。new で別にした given は、別のレコードと書く
	for _, g := range sortedKeys(corr) {
		if t := setupRefText(p, g, corr[g]); t != "" {
			addPre("setup\x00"+g, t)
		}
	}
	if len(p.setup) > 0 {
		for _, g := range finalNews(sq, p) {
			if t := newRecordText(p, len(p.setup), p.subjectOf(g), g); t != "" {
				addPre("setup\x00new\x00"+g, t)
			}
		}
	}
	// 条件としては見ていないが、事前条件のデータが決まっているstate。呼び出し先が、遷移元を決めて変えたものなど。
	// 範囲を渡した仕様書でも、準備するレコードの存在は書く（全体の仕様書と揃える。テストする人が準備する）。
	// 存在のほかの、条件として見ていないデータは、書かない
	for _, key := range sortedKeys(p.origin) {
		v := p.vars[key]
		if !written[key] && (m.scope == nil || v != nil && v.st.Name == syntax.ExistState && m.ownsInScope(v.st)) {
			if o, ok := origin(key); ok {
				if e2eFirst {
					originRow = 0
				}
				addPre(key, o)
				originRow = -1
			}
		}
	}
	// E2Eテストで、戻った画面の読み込みで選んだ結果が、事前条件のデータを絞るなら、書いた文を絞った文に置き換える
	if m.scope == nil {
		if need := tailNeeds(tailPicks); len(need) > 0 {
			for i, c := range pre {
				if _, ok := p.origin[c.about]; !ok {
					continue
				}
				before, _ := origin(c.about)
				if before != c.text {
					continue
				}
				tailNeed = need
				pre[i].text, _ = origin(c.about)
				tailNeed = nil
			}
		}
	}
	if len(p.setup) > 0 {
		pre = narrowStartConds(pre, p, startConds, m.recordStates, corr)
	}
	// 外からの呼び出しごとに行を分けたときは、事後条件も、その呼び出しの中で起きた変化を、その行に書く（splitState。2026-12-29）。
	// 前は、テストケース全体の事後条件を最後の行に置いていて、1行目の呼び出しが変えたものが、2行目に出ていた。
	// 値の層の事後条件も、同じ行に書く
	var splitState []string
	if firstIn >= 0 && len(ops) > 0 {
		rows := make([][]string, len(ops))
		for i, t := range state {
			rows[stateAt[i]] = append(rows[stateAt[i]], t)
		}
		// 値の層の事後条件は、その after を通った経路の記録の位置から、行を決める（2026-12-29）
		for _, a := range m.afterTextsAt(&sq, keptPath{trace: trace, origin: p.origin, vars: p.vars}) {
			if a.result {
				continue
			}
			k := 0
			for k+1 < len(ops) && ops[k].at <= a.at {
				k++
			}
			if a.born != "" && created.attach(rows[k], a.record, a.born) {
				continue
			}
			rows[k] = append(rows[k], a.text)
		}
		for i, t := range outward {
			rows[outwardAt[i]] = append(rows[outwardAt[i]], t)
		}
		// どの行にも変化が無ければ、行に分けずに「変わらない」の1つの文にする（いままでと同じ。テスト設計仕様書が読む）
		changed := false
		for _, r := range rows {
			changed = changed || len(r) > 0
		}
		for _, r := range rows {
			if changed {
				splitState = append(splitState, bullets(r))
			}
		}
	}
	for _, a := range m.afterTextsAt(&sq, keptPath{trace: trace, origin: p.origin, vars: p.vars}) {
		if !a.result && (a.born == "" || !created.attach(state, a.record, a.born)) {
			state = append(state, a.text)
		}
	}
	state = append(state, outward...)
	if len(state) == 0 {
		state = []string{unchangedText}
	}
	// アクターの操作ごとに、1行にする。行には、その操作と、次の操作までに見えるものを書く。
	// ユースケースのトリガーより前の行は、手順を導く処理が記録したもの。最後の行は、経路そのもの。
	var actions, expects []string
	final := strings.Join(action, "。")
	var setupState []string   // 展開した setup の行ごとの事後条件（行の番号ごと）
	dos := map[int][]string{} // 行の番号ごとの、画面が自分で始めた処理（do）。rowsAt の dos になる
	var frames []rowFrames    // 行ごとの画面（stepscreen.go）。actions と同じ数だけ足す
	screensOn := m.wantsScreens()
	unknownRows := func() {
		for screensOn && len(frames) < len(actions) {
			frames = append(frames, rowFrames{})
		}
	}
	// setupで指したscenarioは、手順の最初に行う。meanwhileで指したscenarioは、ユースケースのトリガーの直前に行う。
	perform := func(kind string) {
		// E2Eテストでsetupを手順の一部として読むときは、このテストケースで行ったsetup（e2e のブロックごとに違う）を並べる。
		if kind == "setup" && p.setup != nil {
			for _, s := range p.setup {
				if s.expanded {
					setupState = m.expandedSetupRows(s, &actions, &expects, &pre, setupState, dos)
					var end []stepFrame
					if s.end != nil {
						end = s.end.stack
					}
					if f := linesFrames(s.steps.lines, end); screensOn && len(frames)+len(f) == len(actions) {
						frames = append(frames, f...)
					}
					unknownRows()
					continue
				}
				actions, expects = append(actions, m.priorText(s.pr)), append(expects, numbered(s.shows))
				unknownRows()
			}
			return
		}
		for _, pr := range sq.scen.Priors {
			if pr.Kind == kind && !pr.InE2E && m.performs(sq, pr) {
				actions, expects = append(actions, m.priorText(pr)), append(expects, "")
			}
		}
		unknownRows()
	}
	var rowState []string // E2Eテストの、導いた手順の行ごとの事後条件。行の区切りでつないで、事後条件のセルにする
	perform("setup")
	if derived {
		prior, first, _ := m.priorStepsOf(sq, sr)
		if first != "" {
			final = first
		}
		base := len(actions)
		// 呼び出しの結果の条件のうち、同じ呼び出し（相手と操作）が2つ以上同時に進んでいるものは、始めた手順の番号を文に書く（2026-12-27）。
		// 同じ呼び出しの結果が、どの行にも同じ文で並び、どちらの呼び出しに返すのかが読めなかった（一覧の画面とトークの画面の送り直し）
		type timed struct {
			at           int // pre の添字
			about        string
			issued, recv int
		}
		var notes []timed
		for _, l := range prior {
			if l.Silent {
				continue
			}
			if l.Note {
				// 呼び出しが失敗することは、その呼び出しを起こした操作の行の、事前条件。
				if n := len(actions); n > 0 {
					if l.Issued > 0 && strings.HasPrefix(l.About, "call\x00") {
						notes = append(notes, timed{len(pre), l.About, l.Issued, l.Recv})
					}
					pre = append(pre, preCond{orName(l.About, l.Text), l.Text, n - 1, true, false, nil, nil, false, nil, ""})
				}
				continue
			}
			if strings.HasPrefix(l.Label, earlyText) {
				delete(dos, len(actions)-1) // 前の行で始めた処理が、終わる前に操作した
			}
			if len(l.Dos) > 1 {
				dos[len(actions)] = l.Dos
			}
			actions, expects = append(actions, l.Label), append(expects, numbered(l.Shows))
		}
		if screensOn {
			if f := linesFrames(prior, sr.end.stack); len(frames)+len(f) == len(actions) {
				frames = append(frames, f...)
			}
		}
		unknownRows()
		// 待つのをやめた呼び出しも、呼び出し先では進んでいる。結果は書かないが、重なりには数える
		others := notes
		for _, ch := range m.replayChoices(p, sr) {
			if ch.when == nil && len(ch.call.Target) == 2 {
				recv := ch.row
				if recv == 0 {
					recv = 1 << 30 // 手順の終わりで待っている呼び出し
				}
				others = append(others, timed{-1, callAbout(m.partyText(ch.call.Target[0]), m.remoteText(ch.call.Target)), ch.issued, recv})
			}
		}
		for i, a := range notes {
			for j, b := range others {
				// 同じ呼び出しで、始めた行が違い、進んでいるあいだが重なる
				if i != j && a.about == b.about && a.issued != b.issued && a.issued <= b.recv && b.issued <= a.recv {
					if c := &pre[a.at]; !strings.HasPrefix(c.text, "手順") {
						c.text = fmt.Sprintf("手順%sで始めた%s", stepRefText(base+a.issued), c.text)
					}
					break
				}
			}
		}
		// 導いた手順の行で、テスト対象の判断の結果を選んだなら、その結果になる、入れる値のテスト条件を、その行の文の後ろに書く。
		// ユースケースのトリガーの行と同じ文。行の番号は、導いた手順の中の番号で、setup の行を数えない。
		// テスト対象のsystemに判断が無ければ、経路を作らない（作る手間を省く）
		hasDecision := false
		for name, sys := range m.Systems {
			hasDecision = hasDecision || len(sys.Decisions) > 0 && m.inScope(name)
		}
		var paths []stepPath
		if hasDecision {
			paths = m.derivedStepPaths(sq, p, sr)
		}
		for _, sp := range paths {
			i := base + sp.num - 1
			if i < base || i >= len(actions) {
				continue
			}
			for _, ev := range sp.trace {
				if ev.kind != "decision" || ev.inner || !m.inScope(ev.from) {
					continue
				}
				texts, _ := m.decisionTexts(ev.from, ev.callee, ev.label)
				texts = m.existTexts(texts, &keptPath{trace: sp.trace})
				for _, t := range texts {
					if t.step && !strings.Contains(actions[i], t.text) {
						actions[i] += "。" + t.text
					}
				}
			}
		}
		if m.scope == nil {
			rowState = m.stepRowFacts(sq, p, sr, r, base, len(actions), &pre)
		}
	} else if m.underived(sq) {
		// 起動からの手順を導けなかった。黙ってユースケースのトリガーだけを載せると、実施できない行に見えない。
		actions, expects = append(actions, underivedText), append(expects, "")
		unknownRows()
	}
	perform("meanwhile")
	if len(valueSteps) > 0 {
		final += "。" + strings.Join(valueSteps, "。")
	}
	trig := len(actions)
	if strings.HasPrefix(final, earlyText) {
		delete(dos, trig-1)
	}
	// ユースケースのトリガーの行と、そのあとに挟まる操作の行の、画面が自分で始めた処理。経路の記録の順。
	// 挟まる操作（応答が届く前のキャンセル）の前の行は、始めた処理が終わる前に操作するので、書かない
	if len(ops) == 0 && !replaced {
		if d := m.selfDos(trace, 0, len(trace)); len(d) > 1 {
			dos[trig] = d
		}
	} else if len(ops) > 1 {
		if d := m.selfDos(trace, ops[len(ops)-2].at, len(trace)); len(d) > 1 {
			dos[trig+len(ops)-1] = d
		}
	}
	// setup の行の、値の層の項目の事前条件は、指したシナリオの条件でなく、その時点の値で書く（2026-12-27）。1行目は始める前の値、
	// 2行目からは前の手順が書いた値（「（手順Nのあと）…」）。前は、指したシナリオの条件（件数が2以下）を、どの setup の行にも書いていた。
	// テストデータの行が2つ以上で1つの値に決まらなければ、1行目は、いままでの条件の文（指したシナリオの値の条件。始める前の値の
	// 条件として正しい）のまま残し、2行目からの setup の行には、値の層の項目の条件を書かない。
	// 外すのは、値の層が時点の値の文にした項目（written）だけを読む条件。文にしない項目（中の項目のある一覧）の条件は、残す
	if len(p.setup) > 0 && m.scope == nil {
		if vrows, many, written := m.stepValueConds(&sq, &p, trig+1, pick); many || vrows != nil {
			nsetup := 0
			for _, n := range setupRows(p.setup) {
				nsetup += n
			}
			first := 0 // 置き換える setup の行の始まり。1つの値に決まらなければ、1行目を残す
			if many {
				first = 1
			}
			kept := pre[:0:0]
			for _, c := range pre {
				// 外すのは、値の層が時点の値の文にした項目だけを読む条件。文にしなかった項目の条件（全部の明細で、数が在庫数以下）は残す
				if c.value && c.row >= first && c.row < nsetup && readsWithin(c.reads, written) {
					continue
				}
				kept = append(kept, c)
			}
			pre = kept
			if !many {
				rows := make([]int, 0, len(vrows))
				for row := range vrows {
					rows = append(rows, row)
				}
				sort.Ints(rows)
				for _, row := range rows {
					for _, t := range vrows[row] {
						pre = append(pre, preCond{t.text, t.text, row, false, true, nil, nil, false, m.exprNames(&p, nil, []int32{t.item}), ""})
					}
				}
			}
		}
	}
	actions, expects = append(actions, final), append(expects, numbered(expect))
	for j := 0; j+1 < len(ops); j++ {
		actions, expects = append(actions, ops[j].action), append(expects, numbered(ops[j+1].before))
	}
	// ユースケースのトリガーの行と、そのあとに挟まる操作の行の画面は、経路の記録の画面の遷移から求める。
	// 起動からの手順を導けなかったテストケースは、トリガーの時点の画面のスタックが分からない
	if derived && screensOn {
		stack := sr.end.stack
		scr := ""
		if path := sq.from.Path; len(path) >= 3 {
			scr = path[len(path)-2]
		}
		for j := 0; j < len(ops) || j == 0; j++ {
			from, to := 0, len(trace)
			if j > 0 {
				from = ops[j-1].at
				scr = m.onScreen(sq.system, trace[from].on)
			}
			if j < len(ops)-1 {
				to = ops[j].at
			}
			after, nested := m.traceFrames(sq.system, trace, from, to, stack)
			// 期待結果を、手順の探索でトリガーを実行し直した結果に置き換えた行は、操作のあとの画面も、その終わりの画面にする。
			// 期待結果と同じ時点（戻った画面が自分で始める読み込み直しが止まったあと）の値になる。経路の記録は、そこまでを持たない
			if reshown != nil && len(ops) == 0 {
				after = reshown
			}
			frames = append(frames, rowFrames{known: true, scr: scr, before: stack, after: after, nested: nested})
			stack = after
			if j >= len(ops)-1 {
				break
			}
		}
	}
	unknownRows()
	var screens, afters []stepScreen
	var returns []stepReturn
	var shown [][]stepScreen
	var valsBefore, valsAfter []map[string]string
	var calls [][][2]string
	if screensOn {
		screens, returns, afters = stepScreensOf(frames[:len(actions)])
		shown, valsBefore, valsAfter = stepShownOf(frames[:len(actions)])
		calls = make([][][2]string, len(actions))
		for i, f := range frames[:len(actions)] {
			calls[i] = f.calls
		}
	}
	for i := range actions {
		actions[i] = fmt.Sprintf("%d. %s", i+1, actions[i])
	}
	if t := m.unreachableText(sq, p); t != "" {
		// 両立しない条件は、始める前のデータの条件。外からの呼び出しごとに行を分けたときは、その条件と同じ1行目に書く
		row := len(actions) - 1
		if firstIn >= 0 {
			row = 0
		}
		pre = append(pre, preCond{about: "値の条件", text: t, row: row, infeasible: true})
	}
	for i := range pre {
		if k, ok := opRowIndex(pre[i].row); ok {
			pre[i].row = trig + k
		} else if pre[i].row < 0 {
			pre[i].row = len(actions) - 1
		}
	}
	// 事前条件は、手順の順に並べる。行が決まったあとで、同じ行の同じ文を1つにする
	sort.SliceStable(pre, func(i, j int) bool { return pre[i].row < pre[j].row })
	kept := pre[:0]
	for _, c := range pre {
		dup := false
		for _, k := range kept {
			dup = dup || k.row == c.row && k.text == c.text
		}
		if !dup {
			kept = append(kept, c)
		}
	}
	pre = dropSaidExists(p, m.fillNames(p, kept))
	stateCell := bullets(state)
	// 展開した setup の行の事後条件を、行ごとの事後条件に入れる
	if setupState != nil {
		if rowState == nil {
			rowState = make([]string, len(actions))
		}
		for len(rowState) < len(actions) {
			rowState = append(rowState, "")
		}
		for i, c := range setupState {
			if i < len(rowState) && rowState[i] == "" {
				rowState[i] = c
			}
		}
	}
	if splitState != nil {
		if rowState == nil {
			rowState = make([]string, len(actions))
		}
		for len(rowState) < len(actions) {
			rowState = append(rowState, "")
		}
		for k, c := range splitState {
			if trig+k < len(rowState) {
				rowState[trig+k] = c
			}
		}
		stateCell = strings.Join(rowState, rowSep)
	} else if rowState != nil {
		for len(rowState) < len(actions) {
			rowState = append(rowState, "")
		}
		rowState[len(actions)-1] = stateCell
		stateCell = strings.Join(rowState, rowSep)
	}
	rowAt := make([]int, len(actions))
	for k := range rowAt {
		rowAt[k] = -1
	}
	if trig < len(rowAt) {
		switch {
		case firstIn >= 0:
			rowAt[trig] = firstIn
		case start >= 0:
			rowAt[trig] = start
		default:
			rowAt[trig] = 0
		}
	}
	for k := 0; k+1 < len(ops); k++ {
		if trig+1+k < len(rowAt) {
			rowAt[trig+1+k] = ops[k].at
		}
	}
	var rowDos [][]string
	if len(dos) > 0 {
		rowDos = make([][]string, len(actions))
		for i, d := range dos {
			if i >= 0 && i < len(rowDos) {
				rowDos[i] = d
			}
		}
	}
	ra := rowsAt{at: rowAt, trace: trace, dos: rowDos, screens: screens, returns: returns, afters: afters, calls: calls,
		shown: shown, valsBefore: valsBefore, valsAfter: valsAfter}
	// 入力欄に値を入れる操作の行を差し込む（2026-12-29。inputrows.go）。入力欄が無ければ、何もしない
	if screensOn {
		if steps, kept := m.stepInputs(ra); len(steps) > 0 || len(kept) > 0 {
			r := insertInputRows(inputRows{actions: actions, expects: expects, pre: pre, state: stateCell, trig: trig, ra: ra}, steps, kept)
			actions, expects, pre, stateCell, trig, ra = r.actions, r.expects, r.pre, r.state, r.trig, r.ra
			ra.inputs = steps
		}
	}
	// 文の中の手順の番号の目印を、番号に差し替える（stepref.go）。差し込みが無くても、目印を番号に戻す
	for i := range pre {
		pre[i].text = resolveStepRefs(pre[i].text, ra.renum)
	}
	for i := range actions {
		actions[i] = resolveStepRefs(actions[i], ra.renum)
	}
	for i := range expects {
		expects[i] = resolveStepRefs(expects[i], ra.renum)
	}
	stateCell = resolveStepRefs(stateCell, ra.renum)
	return pre, []string{strings.Join(actions, rowSep), strings.Join(expects, rowSep), stateCell}, trig, ra
}

// usecaseのトリガーがentryか、systemが起こす on（時計、外部からの通知）のとき、経路の中で、そのトリガーを起こす出来事の
// 番号を返す。無ければ-1。起こすsystemは、テスト対象に入っていても、準備する相手ではなく、操作をする側（2026-12-28）
func (m *Model) startCall(sq sequence, trace []traceEvent) int {
	path := sq.from.Path
	if len(trace) > 0 && m.Systems[path[0]] != nil {
		if ev := trace[0]; ev.kind == "call" && !ev.inner && ev.to == path[0] && m.Systems[ev.from] != nil && !m.isEntryPath(path) {
			return 0
		}
	}
	if !m.isEntryPath(path) {
		return -1
	}
	for i, ev := range trace {
		if ev.kind == "call" && !ev.inner && ev.to == path[0] {
			return i
		}
	}
	return -1
}

// fromの道筋が、systemのentryを指すか。
func (m *Model) isEntryPath(path []string) bool {
	return len(path) == 2 && m.Systems[path[0]] != nil && m.Systems[path[0]].Entries[path[1]] != nil
}

// 列挙を、セルの中の箇条書きにする。1つなら、そのまま書く。
func bullets(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return "- " + strings.Join(items, "\n- ")
}

// シナリオの名前は、上の行と同じなら書かない。同じ名前が続くと、どこでシナリオが変わるかが見えない。
func omitSameScenario(rows [][]string) {
	last := ""
	for _, r := range rows {
		if r[1] == last {
			r[1] = ""
		} else {
			last = r[1]
		}
	}
}

// テストケース1つの中の、行の区切り。手順のセルと期待結果のセルを、同じ数に区切る。
const rowSep = "\x00"

// テストケース1つを、表の行にする。アクターの操作1つが、1行。
// 番号は、最初の行にだけ書く。事前条件は、行ごと。事後条件は、行の区切りで行ごとに分けてあれば行ごと（E2Eテストの導いた手順の行）、
// そうでなければ最後の行に書く。
func caseRows(num, scen, pre, action, expect, state string) [][]string {
	ps, as, es := strings.Split(pre, rowSep), strings.Split(action, rowSep), strings.Split(expect, rowSep)
	var out [][]string
	for i := range as {
		row := []string{"", scen, "", as[i], es[i], ""}
		if i == 0 {
			row[0] = num
		}
		if i < len(ps) {
			row[2] = ps[i]
		}
		if ss := strings.Split(state, rowSep); len(ss) == len(as) {
			row[5] = ss[i]
		} else if i == len(as)-1 {
			row[5] = state
		}
		out = append(out, row)
	}
	return out
}

// 事前条件を、行ごとのセルにする。rowsは、テストケースの行の数。
func refCell(conds []preCond, rows int) string {
	per := make([][]string, rows)
	for _, c := range conds {
		if c.row >= 0 && c.row < rows {
			per[c.row] = append(per[c.row], c.text)
		}
	}
	cells := make([]string, rows)
	for i, texts := range per {
		cells[i] = bullets(texts)
	}
	return strings.Join(cells, rowSep)
}

// 順に見えるものを、セルの中で番号を振って並べる。1つなら、そのまま書く。
func numbered(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	out := make([]string, len(items))
	for i, t := range items {
		out[i] = fmt.Sprintf("%d. %s", i+1, t)
	}
	return strings.Join(out, "\n")
}

var itemMark = regexp.MustCompile("^(- |[0-9]+\\. )")

// セルの箇条書きと番号と行の区切りを外して、項目の並びに戻す。差分で、項目ごとに比べるのに使う。
func cellItems(cell string) string {
	var out []string
	for _, l := range strings.Split(strings.ReplaceAll(cell, rowSep, "\n"), "\n") {
		if l != "" {
			out = append(out, itemMark.ReplaceAllString(l, ""))
		}
	}
	return strings.Join(out, "\n")
}

// stateの、事前条件のデータの集合を、条件の文にする。どの値でもよければ""。文にできなければ、2つ目の戻り値がfalse。
func originText(key string, v *fvar, set map[int]bool) (string, bool) {
	if v.member != "" {
		return memberText(v, set), true
	}
	if v.ref != nil {
		// どのgivenでもないレコード（"*"）の関連端は、条件にしない。逆方向の関連端の条件の文が、同じことを言う
		if v.prefix == "*." {
			return "", true
		}
		return refValuesText(v, set), true
	}
	text, ok := originTextOf(key, v, set)
	// 関係をたどった先のレコードの state は、たどった関係を主語にする（「数える会員」の統合元に、…が1件以上ある）
	if text != "" && v.subj != "" {
		if v.many {
			text = v.subj + "に、" + text
		} else {
			text = v.subj + ": " + text
		}
	}
	return text, ok
}

func originTextOf(key string, v *fvar, set map[int]bool) (string, bool) {
	names := func(idx []int) (plain []string, texts []string) {
		for _, i := range idx {
			plain = append(plain, v.st.Values[i].Name)
			if d := describeOf(v.st.Values[i]); d != "" {
				texts = append(texts, d)
			}
		}
		return plain, texts
	}
	n := len(v.st.Values)
	if !v.many {
		var idx []int
		for i := 0; i < n; i++ {
			if set[i] {
				idx = append(idx, i)
			}
		}
		if len(idx) == 0 || len(idx) == n {
			return "", true
		}
		plain, texts := names(idx)
		if len(texts) == len(plain) {
			return strings.Join(texts, condOr), true
		}
		return pathCond{subject: key, value: strings.Join(plain, " | ")}.sentence(), true
	}
	// manyのstateは、値ごとに「0件か、1件以上か」を持つ。
	if len(set) == 1<<n {
		return "", true
	}
	sentence := func(idx []int, quant string) string {
		plain, texts := names(idx)
		if len(texts) == len(plain) {
			if quant == "none" {
				return strings.Join(texts, "か、") + "が1件も無い"
			}
			return strings.Join(texts, "か、") + "が1件以上ある"
		}
		return pathCond{subject: key, value: strings.Join(plain, " | "), quant: quant}.sentence()
	}
	bits := func(mask int) []int {
		var idx []int
		for i := 0; i < n; i++ {
			if mask&(1<<i) != 0 {
				idx = append(idx, i)
			}
		}
		return idx
	}
	// 1件も無い値。
	some := 0
	for mask := range set {
		some |= mask
	}
	none := (1<<n - 1) &^ some
	// それ以外の値について、「ある値が増えても、条件が成り立ったまま」でなければ、短い文にできない。
	var minimal []int
	for mask := range set {
		low := true
		for _, i := range bits(some) {
			if !set[mask|1<<i] {
				return "", false
			}
			if mask&(1<<i) != 0 && set[mask&^(1<<i)] {
				low = false
			}
		}
		if low {
			minimal = append(minimal, mask)
		}
	}
	sort.Ints(minimal)
	// 条件は、「minimalのどれかに入っている値が、全部ある」。全部に共通の値と、残りに分ける。
	common := 1<<n - 1
	for _, mask := range minimal {
		common &= mask
	}
	var lines []string
	for _, i := range bits(common) {
		lines = append(lines, sentence([]int{i}, "any"))
	}
	single, rest := true, 0
	for _, mask := range minimal {
		r := mask &^ common
		if r == 0 {
			rest = 0
			single = true
			minimal = nil
			break
		}
		single = single && len(bits(r)) == 1
		rest |= r
	}
	switch {
	case rest == 0:
	case single:
		lines = append(lines, sentence(bits(rest), "any"))
	default:
		return "", false
	}
	if none != 0 {
		lines = append(lines, sentence(bits(none), "none"))
	}
	return strings.Join(lines, "\n"), true
}

// シナリオテスト仕様書で、見ているsystemを決める。名前を渡さなければ、furumospecに中身を書いたsystemの全部。
//
// テスト対象のsystemは、中身をたどる。テスト対象外のsystemは、結果を返す相手として扱う。
// アプリだけをテストする人、サーバーだけをテストする人、E2Eテストをする人が、同じfurumospecから、別の切り口の文書を出せる。
func (m *Model) SetScope(names []string) error {
	if len(names) == 0 {
		m.scope = nil
		return nil
	}
	m.scope = map[string]bool{}
	for _, name := range names {
		if m.Systems[name] == nil {
			return fmt.Errorf("there is no system named %q in the furumospec. there is: %s", name, strings.Join(sortedKeys(m.Systems), ", "))
		}
		if !m.hasContent(m.Systems[name]) {
			var have []string
			for _, n := range sortedKeys(m.Systems) {
				if m.hasContent(m.Systems[n]) {
					have = append(have, n)
				}
			}
			return fmt.Errorf("system %q has no screen, trigger or entry, so it has no test of its own. its results are prepared in the tests of the systems that call it. systems other than external systems: %s", name, strings.Join(have, ", "))
		}
		m.scope[name] = true
	}
	return nil
}

// systemが、テスト対象かどうかを返す。actorは、テスト対象外。
func (m *Model) inScope(name string) bool {
	return m.Systems[name] != nil && (m.scope == nil || m.scope[name])
}

// 呼び出しか送信が、テスト対象から、外へ出るものかどうかを返す。呼び出しの表の列になる。
// テスト対象のsystemのentryは、中をたどるので、外ではない。operationは、どのsystemのものでも、外。
func (m *Model) external(ev traceEvent) bool {
	if ev.kind != "call" && ev.kind != "send" || !m.inScope(ev.from) || m.Systems[ev.to] == nil {
		return false
	}
	return ev.kind == "send" || !ev.entry || !m.inScope(ev.to)
}

// stateが、systemのentityのstateか。
func (m *Model) ownEntityState(system string, st *syntax.State) bool {
	sys := m.Systems[system]
	if sys == nil {
		return false
	}
	for _, e := range sys.Entities {
		for _, it := range e.Items {
			if it == syntax.Item(st) {
				return true
			}
		}
	}
	return false
}

// st が、テスト対象の system の entity の state かどうかを返す。
func (m *Model) ownsInScope(st *syntax.State) bool {
	for name := range m.scope {
		if m.ownEntityState(name, st) {
			return true
		}
	}
	return false
}

// 経路の事前条件のデータのうち、2つ以上のgivenについての条件があるstate。
func sameStateGivens(p keptPath) map[*syntax.State]bool {
	prefixes := map[*syntax.State]map[string]bool{}
	for key := range p.origin {
		v := p.vars[key]
		if v == nil || v.many || v.prefix == "" {
			continue
		}
		if prefixes[v.st] == nil {
			prefixes[v.st] = map[string]bool{}
		}
		prefixes[v.st][v.prefix] = true
	}
	out := map[*syntax.State]bool{}
	for st, set := range prefixes {
		if len(set) > 1 {
			out[st] = true
		}
	}
	return out
}

// 事後条件に書くstateの変化で、どのgivenの値かを書くstate。事前条件の条件と、経路の変化を合わせて、同じstateを持つgivenが
// 2つ以上あるstate（sameStateGivens と同じ数え方に、経路が変えたキーを足す）。
func sameStateGivensMoved(p keptPath, trace []traceEvent) map[*syntax.State]bool {
	prefixes := map[*syntax.State]map[string]bool{}
	add := func(key string) {
		v := p.vars[key]
		if v == nil || v.many || v.prefix == "" {
			return
		}
		if prefixes[v.st] == nil {
			prefixes[v.st] = map[string]bool{}
		}
		prefixes[v.st][v.prefix] = true
	}
	for key := range p.origin {
		add(key)
	}
	for _, ev := range trace {
		if ev.kind == "move" && ev.key != "" {
			add(ev.key)
		}
	}
	out := map[*syntax.State]bool{}
	for st, set := range prefixes {
		if len(set) > 1 {
			out[st] = true
		}
	}
	return out
}

// ユースケースのトリガーの行から数えてk番目の行（0がトリガーの行、1からが挟まる操作の行）を、行の番号が決まる前に表す。
// 行の番号は、導いた手順の行の数が決まってから、トリガーの行の番号に足す。
func trigRow(k int) int { return opRowBase - k }

func opRowIndex(row int) (int, bool) {
	if row > opRowBase {
		return 0, false
	}
	return opRowBase - row, true
}

const opRowBase = -1000

// 始める前のデータの条件1つ。v は state の変数、set は取りうる値。
type startCond struct {
	v   *fvar
	set map[int]bool
	rk  string // サーバーの entity の state なら、件のキー（setup の手順は、割り当てたレコードのキー）
}

// setup を書いたテストケースで、始める前のデータについての条件のうち、同じ state についての条件（setup で指したシナリオが読む条件と、
// ユースケースのトリガーの経路が読む条件）を、両方に入る値の1つの条件にする（2026-12-27）。前は、2つの条件が並び、実行できるデータ
// （両方に入る値）が、どこにも書かれなかった。テストケースの数は変えない（重ならない組は、setup の組を選ぶときに外してある）。
// 1つにした条件は、いちばん前の行に置く。setups は、setup の行の条件（pre の添字ごと）。トリガーの経路の条件は、p.origin から引く。
func narrowStartConds(pre []preCond, p keptPath, setups map[int]startCond, rec map[*syntax.State]bool, corr map[string][]setupRef) []preCond {
	conds := map[int]startCond{}
	for i, c := range setups {
		conds[i] = c
	}
	for i, c := range pre {
		if _, ok := conds[i]; ok || c.prior {
			continue
		}
		v := p.vars[c.about]
		if v == nil || v.many || v.prefix == "" || p.origin[c.about] == nil {
			continue
		}
		if t, ok := originText(c.about, v, p.origin[c.about]); !ok || t == "" || !strings.HasSuffix(c.text, t) {
			continue // 経路の事前条件のデータの文でない（値の層の文、手順のあとの値）
		}
		conds[i] = startCond{v, p.origin[c.about], c.about}
		// 最後のシナリオの given が setup のどのレコードか決まっていれば（候補が1つ）、そのレコードのキーでまとめる
		g := strings.TrimSuffix(v.prefix, ".")
		if refs := corr[g]; len(refs) == 1 && len(p.setup) > refs[0].Setup {
			if rid, ok := p.setup[refs[0].Setup].rec[refs[0].Given]; ok {
				conds[i] = startCond{v, p.origin[c.about], rid + c.about[len(g):]}
			}
		}
	}
	// 同じレコードの同じ state の条件をまとめる。サーバーの entity の state は、件のキー（割り当てたレコード）でまとめる。
	// 同じ種類の2件（統合元と統合先）を1つにすると、片方の条件が消える
	byState := map[string][]int{}
	for i, c := range conds {
		k := fmt.Sprintf("%p", c.v.st)
		// 関連端も、持ち主のレコードごとにまとめる（別のレコードの「統合先が無い」を1つにすると、あとの行から消える）
		if rec[c.v.st] || c.v.ref != nil {
			k += "\x00" + c.rk
		}
		byState[k] = append(byState[k], i)
	}
	drop := map[int]bool{}
	for _, idx := range byState {
		if len(idx) < 2 {
			continue
		}
		sort.Ints(idx)
		both := conds[idx[0]].set
		row := pre[idx[0]].row
		for _, i := range idx[1:] {
			both = intersect(both, conds[i].set)
			if r := pre[i].row; r >= 0 && (row < 0 || r < row) {
				row = r
			}
		}
		if len(both) == 0 {
			continue
		}
		// 文は、置く行の条件の given の書き方（「…」: を付けたもの）に合わせる。トリガーの経路の条件を前の手順の行に置くとき、
		// トリガーの given の名前で書くと、その行ではまだ使っていない given の名前になる（入れ子の setup を展開した手順）。
		// 置く行の条件が無ければ、トリガーの経路の条件の書き方にする
		keep := idx[0]
		for _, i := range idx {
			if _, isSetup := setups[i]; !isSetup {
				keep = i
				break
			}
		}
		for _, i := range idx {
			if pre[i].row == row {
				keep = i
				break
			}
		}
		c := conds[keep]
		text, ok := originText(pre[keep].about, c.v, both)
		if !ok || text == "" {
			continue
		}
		if full, _ := originText(pre[keep].about, c.v, c.set); full != "" && strings.HasSuffix(pre[keep].text, full) {
			text = strings.TrimSuffix(pre[keep].text, full) + text
		}
		pre[keep].text, pre[keep].row = text, row
		for _, i := range idx {
			if i != keep {
				drop[i] = true
			}
		}
	}
	if len(drop) == 0 {
		return pre
	}
	out := pre[:0:0]
	for i, c := range pre {
		if !drop[i] {
			out = append(out, c)
		}
	}
	return out
}

// 展開した setup の行を、テスト仕様書の手順に足す（2つ目からの setup を、前の setup が終わった状態から導き直したもの。expandSetup）。
// 導いた手順の行は、ユースケースのトリガーの前の導いた手順の行と同じに書く。最後の行（指したシナリオのトリガー）は、指したシナリオの
// テストケースのトリガーの行の文と期待結果。応答を待つあいだの操作で終わるなら、届いてからの表示（setupEnd）を足す。
// 返すのは、行ごとの事後条件（行の番号を添字にしたもの。state は受け取ったものに足す）。
// dos には、行ごとの、画面が自分で始めた処理を足す（rowsAt の dos）。
func (m *Model) expandedSetupRows(s setupCase, actions, expects *[]string, pre *[]preCond, state []string, dos map[int][]string) []string {
	first := len(*actions)
	lines := s.steps.lines
	lastAct := -1
	for i, l := range lines {
		if !l.Note {
			lastAct = i
		}
	}
	for i, l := range lines {
		if l.Silent {
			continue
		}
		if l.Note {
			if n := len(*actions); n > 0 {
				*pre = append(*pre, preCond{orName(l.About, l.Text), l.Text, n - 1, true, false, nil, nil, false, nil, ""})
			}
			continue
		}
		text, exp := orName(l.Label, l.Text), numbered(l.Shows)
		if strings.HasPrefix(l.Label, earlyText) {
			delete(dos, len(*actions)-1)
		}
		if len(l.Dos) > 1 {
			dos[len(*actions)] = l.Dos
		}
		if i == lastAct {
			acts, exps := strings.Split(s.c.cells[0], rowSep), strings.Split(s.c.cells[1], rowSep)
			delete(dos, len(*actions))
			if s.c.trig >= 0 && s.c.trig < len(acts) && s.c.trig < len(exps) {
				text, exp = itemMark.ReplaceAllString(acts[s.c.trig], ""), exps[s.c.trig]
				// 指したシナリオのテストケースのトリガーの行の、処理の順。期待結果と同じく、そのテストケースのもの
				if s.c.trig < len(s.c.dos) && len(s.c.dos[s.c.trig]) > 1 && len(s.shows) == 0 {
					dos[len(*actions)] = s.c.dos[s.c.trig]
				}
			}
			if len(s.shows) > 0 {
				exp = numbered(append(expectItems(exp), s.shows...))
			}
		}
		*actions, *expects = append(*actions, text), append(*expects, exp)
	}
	// 行ごとの事後条件（区切り3の規則）。導いた手順の行は、当てはめ直した処理の変化。トリガーの行は、指したシナリオのテストケースの事後条件
	_, e := m.e2eKey(*s.ps, s.path, s.steps)
	var r replayed
	if e != nil {
		r = m.replay(e, s.path, m.replayChoices(s.path, s.steps), s.steps.cancelPick)
	}
	n := len(*actions)
	rows := m.stepRowFacts(*s.ps, s.path, s.steps, r, first, n, pre)
	for len(state) < n {
		state = append(state, "")
	}
	for i := first; i < n && i < len(rows); i++ {
		state[i] = rows[i]
	}
	// 指したシナリオのテストケースの事後条件は、行ごとに分けていなければ、トリガーの行のもの
	if cells := strings.Split(s.c.cells[2], rowSep); n > first {
		switch {
		case len(cells) == 1:
			state[n-1] = cells[0]
		case s.c.trig >= 0 && s.c.trig < len(cells):
			state[n-1] = cells[s.c.trig]
		}
	}
	return state
}

// 期待結果のセル（numbered）を、項目の並びに戻す。
func expectItems(cell string) []string {
	if cell == "" {
		return nil
	}
	var out []string
	for _, t := range strings.Split(cell, "\n") {
		out = append(out, itemMark.ReplaceAllString(t, ""))
	}
	return out
}

// 手順の行のうち、応答を待っているあいだの操作の文の頭（act）。
const earlyText = "応答が届く前に、"

// 経路の記録の [from, to) で、見ているsystemの画面が自分で始めた処理（do）の名前。始めた順。
// 経路の最初の出来事が処理なら、それはユースケースのトリガー（画面が自分で始める処理をトリガーにしたもの）なので、数えない。
func (m *Model) selfDos(trace []traceEvent, from, to int) []string {
	var out []string
	for i := from; i < to && i < len(trace); i++ {
		// 出来事は大きいので、複製しない
		ev := &trace[i]
		if ev.kind != "self" || ev.inner || i == 0 || !m.inScope(ev.from) {
			continue
		}
		out = append(out, ev.label)
	}
	return out
}

// テストケース1つの、事前条件と、行ごとの do の順（rowsAt の dos）。
type caseDos struct {
	conds *[]preCond
	dos   [][]string
}

// 同じ行で始まった2つ以上の do が、どの順に終わるかを、その行の事前条件に書く（2026-12-27）。
//
// 表示した時点で始まる2つの do は、どちらが先に終わるかで、テストケースが分かれる（経路の検査が、順ごとに経路を作る）。
// 前は、事前条件も手順も同じで、期待結果の並びだけが違うテストケースが並び、テストをする人が、どちらの順を作るのかを読めなかった。
// 書くのは、同じ do の組が、表の中のテストケースで2通り以上の順に終わっているときだけ。1つの順にしかならない組
// （片方の do の条件が、もう片方の終わりを待つ）は、書かない。テストケースの数は変えない。
func addDoOrders(cases []caseDos) {
	key := func(d []string) string {
		s := append([]string(nil), d...)
		sort.Strings(s)
		for i := 1; i < len(s); i++ {
			if s[i] == s[i-1] {
				return "" // 同じ処理を2回始めた行は、順を書かない
			}
		}
		return strings.Join(s, "\x00")
	}
	seen := map[string]map[string]bool{}
	for _, c := range cases {
		for _, d := range c.dos {
			if k := key(d); len(d) > 1 && k != "" {
				if seen[k] == nil {
					seen[k] = map[string]bool{}
				}
				seen[k][strings.Join(d, "\x00")] = true
			}
		}
	}
	for _, c := range cases {
		for row, d := range c.dos {
			k := key(d)
			if len(d) < 2 || k == "" || len(seen[k]) < 2 {
				continue
			}
			*c.conds = insertPreCond(*c.conds, preCond{about: "do\x00" + k, text: doOrderText(d), row: row})
		}
	}
}

// do の終わる順の文。2つなら「「A」が「B」より先に終わる」。3つ以上なら「「A」「B」「C」の順に終わる」。
func doOrderText(d []string) string {
	if len(d) == 2 {
		return "「" + d[0] + "」が「" + d[1] + "」より先に終わる"
	}
	return "「" + strings.Join(d, "」「") + "」の順に終わる"
}

// 事前条件の並び（行の順）に、condを、同じ行の事前条件の後ろに入れた新しい並びを返す。もとの並びは変えない（持っておいたテストケースと共有している）。
func insertPreCond(conds []preCond, cond preCond) []preCond {
	at := len(conds)
	for i, x := range conds {
		if x.row > cond.row {
			at = i
			break
		}
	}
	list := append(conds[:at:at], cond)
	return append(list, conds[at:]...)
}

// readsが空でなく、どれもitemsに入るか。
func readsWithin(reads []int32, items map[int32]bool) bool {
	if len(reads) == 0 {
		return false
	}
	for _, i := range reads {
		if !items[i] {
			return false
		}
	}
	return true
}

// ユースケースのトリガーが、同じ種類の entity の given を2つ以上使うとき、その entity の state。事前条件と事後条件の行に、
// どの given の値かを書く。経路ごとに数える sameStateGivens は、片方の given の条件しか読まない経路（統合元が確定でない）で、
// 主語を付けなかった。同じ操作のほかの行には付くので、どちらの会員の条件かが読めなかった。
func (m *Model) twinStates(sq sequence) map[*syntax.State]bool {
	if sq.from == nil {
		return nil
	}
	label := strings.Join(sq.from.Path, ".")
	twinMu.Lock()
	defer twinMu.Unlock()
	if out, ok := m.twins[label]; ok {
		return out
	}
	if m.twins == nil {
		m.twins = map[string]map[*syntax.State]bool{}
	}
	out := m.twinStatesOf(label)
	m.twins[label] = out
	return out
}

var twinMu sync.Mutex

func (m *Model) twinStatesOf(label string) map[*syntax.State]bool {
	var out map[*syntax.State]bool
	infos := m.stateInfos()
	for _, u := range m.units {
		if u.label != label {
			continue
		}
		count := map[*syntax.Entity]int{}
		for _, e := range u.givens {
			count[e]++
		}
		for st, info := range infos {
			if info.entity != nil && count[info.entity] > 1 {
				if out == nil {
					out = map[*syntax.State]bool{}
				}
				out[st] = true
			}
		}
	}
	return out
}

// 経路の記録に、そのキーを変える move があるか。
func movedKey(trace []traceEvent, key string) bool {
	if key == "" {
		return false
	}
	for _, ev := range trace {
		if ev.kind == "move" && ev.key == key {
			return true
		}
	}
	return false
}

// あとのシナリオの given と、setup の given の対応の文。文を作るのは、ここだけ（design-relations.md の4節。場所は事前条件の欄）。
// 候補が2つ以上なら「1か2の「統合元の会員」」と並べる（furumo は選ばない）。名前が同じで1つなら、書かない（同じレコードと読む）。
func setupRefText(p keptPath, g string, refs []setupRef) string {
	// 名前が同じ given に結んだもの（名前の規則）は、書かない。関係で決まる given は、名前の規則に当たらない（関係から
	// レコードが決まる）ので、名前が同じでも書く
	if _, rel := p.relKeys[g]; len(refs) == 1 && refs[0].Given == g && !rel {
		return ""
	}
	refs = slices.Clone(refs)
	slices.SortStableFunc(refs, func(a, b setupRef) int { return a.Setup - b.Setup })
	bySubj := map[string][]string{}
	var order []string
	for _, r := range refs {
		subj := p.setup[r.Setup].c.p.subjectOf(r.Given)
		if bySubj[subj] == nil {
			order = append(order, subj)
		}
		bySubj[subj] = append(bySubj[subj], strconv.Itoa(r.Setup+1))
	}
	var parts []string
	for _, subj := range order {
		parts = append(parts, strings.Join(bySubj[subj], "か")+"の"+subj)
	}
	subj := ""
	if owner, inv, ok := strings.Cut(strings.TrimPrefix(g, "\x06"), "\x00"); ok && strings.HasPrefix(g, "\x06") {
		subj = p.subjectOf(owner) + "の" + inv
	} else {
		subj = p.subjectOf(g)
	}
	return subj + ": " + strings.Join(parts, "か")
}

// setup の手順 k の given のうち、前の setup の名前の違う given と同じレコードのもの（結ぶ行）と、new で別のレコードにしたものの文。
// 「「統合元の会員」: 1の「統合先の会員」」「「統合先の会員」: ここまでの手順で使っていない会員」。
func setupStepRefs(p keptPath, k int) []string {
	s := p.setup[k]
	var out []string
	news := map[string]bool{}
	if s.pr != nil {
		for _, x := range s.pr.News {
			news[x.Given] = true
		}
	}
	for _, g := range sortedKeys(s.rec) {
		r := s.rec[g]
		found := false
		for j := k - 1; j >= 0 && !found; j-- {
			for _, g2 := range sortedKeys(p.setup[j].rec) {
				if p.setup[j].rec[g2] != r {
					continue
				}
				found = true
				if g2 != g {
					out = append(out, s.c.p.subjectOf(g)+": "+strconv.Itoa(j+1)+"の"+p.setup[j].c.p.subjectOf(g2))
				}
				break
			}
		}
		if !found && news[g] {
			if t := newRecordText(p, k, s.c.p.subjectOf(g), g); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// new で別のレコードにした given（subj）の文。手順 k より前の setup で、同じ entity のレコードを使っていれば
// 「「統合先の会員」: ここまでの手順で使っていない会員」。手順の番号は並べない（手順の数に依らず同じ文にする）。
func newRecordText(p keptPath, k int, subj, g string) string {
	var entity string
	if k < len(p.setup) {
		entity = recordEntity(p.setup[k].rec[g])
	} else {
		entity = recordEntity(p.setup[0].final[g])
	}
	if entity == "" {
		return ""
	}
	for j := 0; j < k && j < len(p.setup); j++ {
		for _, r := range p.setup[j].rec {
			if recordEntity(r) == entity {
				return subj + ": ここまでの手順で使っていない" + entity
			}
		}
	}
	return ""
}

// レコードの番号（「\x07会員#2」）の entity の名前。
func recordEntity(r string) string {
	if !strings.HasPrefix(r, "\x07") {
		return ""
	}
	name, _, _ := strings.Cut(r[1:], "#")
	return name
}

// 最後のシナリオの given のうち、new を書いたもの（scenario の直下と、setup の組が属する e2e のブロック）。
func finalNews(sq sequence, p keptPath) []string {
	var out []string
	for _, x := range sq.scen.News {
		out = append(out, x.Given)
	}
	if len(p.setup) > 0 && p.setup[0].pr != nil && p.setup[0].pr.InE2E {
		if b := p.setup[0].pr.Block; b > 0 && b <= len(sq.scen.E2EBlocks) {
			for _, x := range sq.scen.E2EBlocks[b-1].News {
				out = append(out, x.Given)
			}
		}
	}
	return out
}

// 事後条件の、作成するレコードの行と、その値の行。
type createdLines []createdLine

type createdLine struct {
	prefix, line string
	values       []createdValue
}

// 値の行（label）と、作成で結ぶ関連端なら、作成の行の「:」のあとに書く形（ref）。
type createdValue struct {
	label, ref string
	// 作成の行に書くときの値。label が主語（作成するレコードの呼び名）を付けた形なら、付けない形。同じ呼び名を2回書かない
	short string
}

func (c *createdLines) add(key, line string) {
	*c = append(*c, createdLine{prefix: strings.TrimSuffix(key, syntax.ExistState), line: line})
}

func (c createdLines) value(prefix string, v createdValue) {
	for i := range c {
		if c[i].prefix == prefix && !slices.Contains(c[i].values, v) {
			c[i].values = append(c[i].values, v)
		}
	}
}

// 値の項目の値を、レコード record の作成の行に書き足す。行が無ければ false。
func (c createdLines) attach(lines []string, record, value string) bool {
	for _, x := range c {
		if x.prefix != record+"." {
			continue
		}
		for j, l := range lines {
			switch {
			case l == x.line:
				lines[j] += ": " + value
				return true
			case strings.HasPrefix(l, x.line+": "):
				lines[j] += "、" + value
				return true
			}
		}
	}
	return false
}

// label が、作成するレコードの呼び名 subject を主語にした raw なら raw、ほかは ""。
func unprefixed(label, subject, raw string) string {
	if label == subject+": "+raw {
		return raw
	}
	return ""
}

// 作成で結ぶ関連端を、作成の行に書く形（カートは「会員のカート」）にする。
func createdRef(v *fvar, moved string) string {
	i := valueIndex(v.st, moved)
	if i == absent {
		return ""
	}
	t := v.st.Values[i].Name
	if i < len(v.vtext) {
		t = v.vtext[i]
	}
	return v.ref.decl.Name + "は" + t
}

// 作成するレコードの値は、「…が作成される: 値」の行にまとめる。値が2つ以上なら読点で並べる（2026-12-31）。
func (c createdLines) merge(state []string, stateAt []int) ([]string, []int) {
	for _, x := range c {
		var values []string
		// stateの説明を先に、関連端をあとに並べる（書いた順だと「カートは「会員のカート」、有効な会員」になりうる）
		for _, refs := range []bool{false, true} {
			for _, v := range x.values {
				if j := slices.Index(state, v.label); (v.ref != "") == refs && j >= 0 && slices.Contains(state, x.line) {
					t := v.ref
					if t == "" {
						t = v.label
						if v.short != "" {
							t = v.short
						}
					}
					values = append(values, t)
					state, stateAt = slices.Delete(state, j, j+1), slices.Delete(stateAt, j, j+1)
				}
			}
		}
		if len(values) > 0 {
			state[slices.Index(state, x.line)] += ": " + strings.Join(values, "、")
		}
	}
	return state, stateAt
}
