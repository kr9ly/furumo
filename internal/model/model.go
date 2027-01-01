// 読み込んだfurumospecを1つに統合し、名前を解決する。
package model

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 起点のディレクトリの下のfurumospecを統合したもの。
type Model struct {
	// 二重の宣言を見つけたか。stopped は、そのために名前の解決の途中で打ち切ったか
	duplicated, stopped bool
	// 指す先の entity が宣言されていない関連端があるか。そのエラーは出したので、フロー解析より後の検査はしない
	unresolvedRef bool
	// fresh の文ごとの、付け替えたレコードのキーの印（freshSuffix）から、その given の名前へ。drift の項目の文とハッシュで、
	// キーに入っているファイルと行を外すのに使う（freshNames）。名前の解決で作る
	freshSuffixes map[string]string
	// 画面を持たない system の entity の state（値の中の state を含む）。同じ種類の2件を、given の名前で区別して読む
	// （setup の組み合わせと、事前条件の文）。アプリの entity は、いままでどおり種類ごとに1件として読む
	recordStates map[*syntax.State]bool
	// 画面を持たない system の entity（setup の given の結び方が、state を読まない given も対象にする）
	recordEntities map[*syntax.Entity]bool
	// 判断の結果の when の本体の never に入った経路（walker.neverEnds）。usecase ごとの経路の探索で集める
	neverEnds []neverEnd
	// 値の条件で、どの経路も届かないと解けた never（checkNeverValues）。coverage が、テストデータの無い同値パーティションの理由に使う
	neverRuledOut map[*syntax.Never]bool
	// untested に流れ込む経路（keepSequences）。m.seqs と同じ形。検査と仕様書は読まない。coverage が、テストデータの無い同値パーティションに
	// untested を書いたかを、経路が分岐先を通るかで引くのに使う（2026-12-30）
	untestedSeqs []sequence
	Actors       map[string]*syntax.Actor
	Shapes       map[string]*syntax.Shape
	Systems      map[string]*System
	Usecases     []*syntax.Usecase
	// usecaseのまとまり。最初に現れた順。groupを書いていなければ空
	Groups []*Group

	groupOf    map[*syntax.Usecase]*Group
	entryWrite map[*syntax.Entry]bool        // entryがstateを変えうるか（entryWrites）
	entryUnit  map[*syntax.Entry]*unit       // entryのフロー解析のunit（entryMoves）
	soles      map[*syntax.Call]*syntax.When // when を書かない呼び出しの、受け取る結果（soleWhen）
	// usecaseのfromに書いたトリガー（「system.名前」など）。E2Eのテスト仕様書で、呼び出し先のentryの中の経路をまとめるかを決める
	fromEntries map[string]bool
	// cancelの文が止めるトリガーの鍵（triggerKey）。名前の解決で決める。決められなければ""
	cancelTo map[*syntax.Cancel]string

	owner map[*syntax.Entity]string             // entityを定義しているsystem
	refs  map[*syntax.Entity]map[string]*refEnd // entityごとの関連端（references.go）
	// 関係で決めた given（given 端末: キー.端末）。名前の解決で決める
	relGivens map[*syntax.Given]*relGiven
	// 集合についての条件（any 一覧）から、その集合の given へ
	setAtoms map[*syntax.Atom]setOfRecords
	// furumospec の、集合を受け取る given の全部
	starSets []setOfRecords
	// スライスごとの、グラフから後の処理が読むもの（results）
	sliceResults []*sliceResult
	// 置き場を使うときの、スライスごとの状態と、参照の表
	cached    []cacheEntry
	cacheRefs *refTable
	// 「subsets」を書いた関連端と、破られたことを報告する位置
	subsetRefs []*refEnd
	subsetInvs map[*syntax.Invariant]*refEnd
	// 集合のレコードごとの create
	createEach map[*syntax.Create]*eachCreate
	// 「delete all」の文から、消す関係の関連端へ
	deleteAlls map[*syntax.Delete]*refEnd
	// 状態のグラフが、上限で探索しなかったもの。system ごと（cut.go）
	cuts map[string]*cut
	// 集合を受け取る given を指す「delete all 一覧」と「move all 一覧.状態」
	setDeletes map[*syntax.Delete]setOfRecords
	setMoves   map[*syntax.Move]setOfRecords
	// create する entity と、消すか変える entity（neverchanged.go）
	createdRecords, changedRecords map[*syntax.Entity]bool
	// move する1件を指す関連端の名前（movedRefs）
	movedRefsMemo map[string][]string
	// move で付け替えることのある関連端（movedEnds）
	movedEndsMemo map[*refEnd]bool
	// state を持たない many の、件があるかだけを持つ state（references.go の manyExist）
	manyExist map[*syntax.Many]*syntax.State
	nest      map[*syntax.State]slot // 入れ子のstateが、どのstateのどの値の中にあるか
	// 入れ子のscreenへのgoが、親のstateを移すmove。外側の親から順。名前の解決のときに作る。
	// フロー解析は、goのところで、これをmoveとして読む。furumospecに書いたmoveではないので、遷移元の警告には数えない。
	goMoves map[*syntax.Go][]*syntax.Move
	// レコードが存在するかを表す、entity ごとの隠れた state（exist.go）。existTracked は、その entity を create か delete するトリガーがあるか
	existStates  map[*syntax.Entity]*syntax.State
	existTracked map[*syntax.State]bool
	// 名前の given のレコードを作る create の、名前。呼び出しのあとで、ほかのトリガーが作りうるものとして読む
	createdByName map[string]bool
	// dropOverflow が使う。グラフごとに entity の全部を回ると、entity の数の2乗になるので、モデルで1回だけ作る（overflowIndex）
	existByName map[string]*syntax.Entity      // 存在の state を持つ entity。キーは「system.entity」
	refsToExist bool                           // 存在の state を持つ entity を指す関連端があるか
	goMove      map[*syntax.Move]*syntax.State // そのmoveが移す、親のstate
	flow        flowFacts
	states      []*syntax.State // furumospecの全部のstate。書いた順
	units       []*unit         // トリガーごとの、読むstateと変えるstate
	infos       map[*syntax.State]stateInfo
	trans       transDecls // 遷移の扱いに使う、宣言だけで決まる表（transdecl.go）
	sliceCache  []*slice
	undescribed map[*syntax.Value]bool          // describeが無いことを、すでに警告した値
	files       []*syntax.File                  // 読み込んだファイル。アノテーションを集めるのに使う
	seqs        []sequence                      // scenarioごとの経路。usecaseの検査が集める
	steps       map[*syntax.Scenario]stepResult // scenarioごとの、起動からの手順。求めたものを持っておく
	stepIgnore  map[*System]map[string]bool     // 手順の探索のキーに入れない画面のstate（stepkey.go）。手順を求める前に作る
	scope       map[string]bool                 // シナリオテスト仕様書で、見ているsystem。nilなら、全部
	cover       []Coverage                      // ユースケースのトリガーごとの、scenarioのカバレッジ。usecaseの検査が集める
	entryTraces map[string][]traceEvent
	retCases    map[*syntax.Case]*Screen // 別の画面から戻る経路のcaseと、その画面（returnCases）
	// E2Eテストのために読んだ、entryを通る経路の全部（entryPaths）と、テストケースごとに導き直した手順（caseSteps）
	entryPathCache map[string][]entryPath
	e2eSteps       map[string]stepResult
	e2eSigs        map[string]string // テストケースの事前条件のデータごとの、手順の探索の結果を決めるもの（signature）
	// シナリオと範囲ごとの、テスト仕様書に載るテストケース（casesWithPaths）
	// 値の層を作り直した Model で、名前を付けない項目に置き換える項目の番号（withSection）。ほかは nil
	sectionAlias map[int32]bool
	// delete する given の、集合の項目が読む関連端の先（addHopRecords）
	hopRecs map[*syntax.Entry][]hopRec
	// 値の層が読む本体（呼ぶ process の本体をつないだもの。valbodies.go）
	entryBodies   map[*syntax.Entry][]syntax.Item
	triggerBodies map[string][]syntax.Item
	// 節の値の層で、given の説明を取るトリガー（triggerName）。ほかは nil（全部のトリガー）
	sectionTriggers map[string]bool
	casesCache      map[casesKey]keptCases
	// E2Eテストのテストケースの手順の探索を、上限で打ち切ったために、E2Eテストの仕様書に載せないテストケース。シナリオごとの、
	// 探索の数（サーバーのデータが違うテストケースごとに1つ）と、その上限
	e2eCapped   map[*syntax.Scenario]int
	e2eDropped  map[*syntax.Scenario][]e2eDrop // E2Eテストで、手順の終わりの値と経路が合わずに、載せなかったテストケース
	e2eCapLimit int
	setupCache  map[setupKey][]setupCase          // setupで指されたシナリオの、E2Eテストのテストケース
	twins       map[string]map[*syntax.State]bool // トリガーの名前ごとの twinStates。テストケースごとに求め直さない
	expandCache map[expandKey]setupCase           // 2つ目からのsetupを、前のsetupの組が終わった状態から行ったもの（expandSetup）
	unexpanded  map[*syntax.Prior]string          // 展開を導けなかった setup と、その前の setup のシナリオ（checkUnexpandedSetups）
	// 1回だけ作る覚え書きを、どこまで作ったか（prepare.go）。作ったあとに、同じ覚え書きを作ろうとしたらpanicする
	prepared prepareLevel
	// 名前を解決できなかったトリガーと、中の文の位置（「ファイル\x00行」）。フロー解析と状態のグラフの報告から外す
	unresolved map[string]bool
	// 件の入れ替えをまとめない。テストで、まとめた場合と結果を比べるのに使う。
	noPerms bool
	graphs  map[*slice]*graph
	// 値の中のstateの値のうち、状態遷移グラフで、親の値が出たときにその値だったもの（nestedLeft）。nestDone は、
	// そのstateを持つグラフを全部、打ち切らずに作ったか
	nestLeft  map[*syntax.State]map[string]bool
	nestDone  map[*syntax.State]bool
	goTo      map[*Screen]bool
	navTo     map[*Screen][]navTarget
	called    map[*syntax.Entry]bool // furumospecの中のトリガーが呼び出すentry
	waited    map[*syntax.Entry]bool // どれかのスライスで、呼び出し元と一緒に、待ちながら読まれるentry
	backs     map[*System]bool       // go backを持つsystem
	trigInfos map[*System][]*trigInfo
	backTo    map[*Screen]bool
	screenIdx map[*System]*screenIndex
	// 別の画面から戻る経路と、cancelの文の経路のうち、どれかのscenarioかuntestedに到達したもの
	cancelNeeds  map[*syntax.Call][]cancelCause // 状態遷移グラフで検査した、cancelの文で止められうる呼び出し
	leaveCovered map[*syntax.Value]bool
	// byの誤りをエラーにした、別の画面から戻る経路とcancelの文の経路のcase（checkStopBy）。手順を導けない警告を重ねない
	badBy map[*syntax.Case]bool
	// 別の画面から戻る経路のうち、systemの直下のトリガーで離れたものが、scenarioかuntestedに到達した、そのトリガーの名前。
	leaveByCovered map[string]bool
	cancelCovered  map[*syntax.Call]bool
	sysPush        map[syntax.Item]*syntax.Go
	scrSys         map[*Screen]*System
	stScr          map[*syntax.State]*Screen      // go back で戻ってくることのあるトップレベルの画面
	cancels        map[*syntax.Call][]cancelCause // 呼び出しごとの、cancel の文でキャンセルされうる理由
	byEntry        map[*syntax.Entry]*unit
	labels         map[*syntax.State]string
	labelTops      map[*syntax.State]string
	screenKeys     map[*syntax.State]string // usecaseの探索で使う、画面のstateのキー。名前が重なるものだけ（screenStateKeys）
	tops           map[*System]map[*Screen][]*syntax.State
	diags          []*syntax.Error
	vals           *valueLayer                  // 値の層。values のブロックが無ければnil
	inputs         map[*syntax.Input]int32      // 画面の入力欄の、データ項目の番号（checkInputs）
	screenInputs   map[string][]*syntax.Input   // 画面の名前ごとの、データ項目を解決できた入力欄（書いた順。checkInputs）
	givensOf       map[[3]string]triggerGivens  // トリガーの given を entity ごとに集めた表（indexAfters）
	hasUnique      bool                         // 一意の組を持つ entity があるか
	returns        map[*syntax.Return][2]string // entry の中の result の文から、entry の system と名前
	itemFields     map[int32][]string           // データ項目ごとの、入力欄の文（「チャージの画面のチャージする金額の欄」。checkInputs）
	callReads      map[[2]string]map[int32]bool // 呼び出し先（system と名前）ごとの、分岐点の条件の行と after が読むデータ項目（入力欄があるときだけ。checkInputs）
	callReadsIn    map[[2]string]map[int32]bool // entry ごとの、その中で呼ぶ呼び出しの全部が読むデータ項目（入力欄があるときだけ。buildCallReadsIn）
	// unreachableText の結果。経路の分岐の並びと、読んだ state の値の鍵から、文へ。手順の導出が同じ経路を何度も読む
	unreachMemo *sync.Map
}

// 同じ名前のgroupのブロックを統合したもの。
type Group struct {
	Name     string
	Describe string        // describeに書いた説明。無ければ""
	Decl     *syntax.Group // 最初に見つかったブロック
	Usecases []*syntax.Usecase
}

// 同じ名前のsystemのブロックを統合したもの。
type System struct {
	Name  string
	Shape string
	Decl  *syntax.System
	// describeに書いた説明。無ければ""
	Describe   string // 最初に見つかったsystemのブロック
	Fails      map[string]*syntax.SystemFail
	Entities   map[string]*syntax.Entity
	Entries    map[string]*syntax.Entry
	Operations map[string]*syntax.Operation
	Processes  map[string]*syntax.Process
	Decisions  map[string]*syntax.Decision // 自分のsystemの中の判断。結果は、値の層が決める
	Policies   map[string]*syntax.PolicyDef
	Screens    map[string]*Screen
	Triggers   map[string]syntax.Item // systemの直下のonとdo
	// 離脱によるキャンセルを、振る舞いとして書くかどうかの宣言。無ければnil
	Leave *syntax.LeaveCancel
}

// 1つのscreen。入れ子のscreenも、systemの直下のscreenも、同じ構造で持つ。
type Screen struct {
	Def        *syntax.Screen
	Parent     string // 入れ子の親のscreen。無ければ""
	In         slot   // 入れ子のscreenを含む、親のstateの値
	States     map[string]*syntax.State
	Givens     []*syntax.Given
	Processes  map[string]*syntax.Process
	Policies   map[string]*syntax.PolicyDef
	Triggers   map[string]syntax.Item
	Invariants []*syntax.Invariant
	// chain の結果。画面の親が決まったあと（placeScreens）に1回だけ作る。chainOf は、作ったsystem
	chainOf    *System
	chainCache []*Screen
}

// stateの値1つを参照する。
type slot struct {
	State *syntax.State
	Value string
}

type screenRef struct {
	sys    *System
	parent string
	in     slot
	ref    *syntax.Screen
}

// ファイルの全部を1つに統合し、名前を解決する。
// 見つかったエラーは、ファイルと行の順に並べて返す。
func Build(files []*syntax.File) (*Model, []*syntax.Error) {
	m := newModel()
	return m, m.build(files)
}

func newModel() *Model {
	return &Model{
		unreachMemo: &sync.Map{},
		Actors:      map[string]*syntax.Actor{},
		Shapes:      map[string]*syntax.Shape{},
		Systems:     map[string]*System{},
		owner:       map[*syntax.Entity]string{},
		relGivens:   map[*syntax.Given]*relGiven{},
		nest:        map[*syntax.State]slot{},
		flow:        newFlowFacts(),
		undescribed: map[*syntax.Value]bool{},
	}
}

func (m *Model) build(files []*syntax.File) []*syntax.Error {
	m.files = files
	m.lowerExistence(files)
	var refs []screenRef
	for _, f := range files {
		for _, it := range f.Items {
			switch it := it.(type) {
			case *syntax.Actor:
				if m.Actors[it.Name] != nil {
					m.dup(it, "actor", it.Name, m.Actors[it.Name])
				} else {
					m.Actors[it.Name] = it
				}
			case *syntax.Shape:
				if m.Shapes[it.Name] != nil {
					m.dup(it, "shape", it.Name, m.Shapes[it.Name])
				} else {
					m.Shapes[it.Name] = it
				}
			case *syntax.System:
				refs = append(refs, m.addSystem(it)...)
			case *syntax.Usecase:
				m.Usecases = append(m.Usecases, it)
			case *syntax.Group:
				m.addGroup(it)
			case *syntax.Values:
				m.addValues(it)
			case *syntax.ValueItem, *syntax.Rule, *syntax.ValueRange, *syntax.Assume:
				m.addTopValue(it)
			}
		}
	}
	// 二重の宣言があると、2つのものが混ざったモデルになり、そのあとの検査の結果に意味が無い。手順の探索が終わらないこともある
	if m.duplicated {
		m.stopped = true
		return m.diags
	}
	m.checkGroups()
	m.placeScreens(refs)
	m.resolveRefs()
	m.collectRecordEntities()
	for _, name := range sortedKeys(m.Systems) {
		sys := m.Systems[name]
		m.checkShadowing(sys)
		m.checkScreenNames(sys)
		if m.Actors[name] != nil {
			m.errf(sys.Decl, "\"%s\" is both an actor and a system. it cannot be distinguished as a by source", name)
		}
		if m.Shapes[sys.Shape] == nil {
			m.errf(sys.Decl, "shape \"%s\" is not declared. add \"shape %s { }\" at the top level", sys.Shape, sys.Shape)
		}
		m.resolveSystem(sys)
	}
	m.checkGivenTexts()
	m.resolveValues()
	m.checkUniques()
	m.noteEntryReturns()
	m.indexAfters()
	m.checkInputs()
	m.labelAfters()
	// 指す先の無い関連端があると、そのあとの検査は、指す先を読めない。二重の宣言と同じく打ち切る
	if m.unresolvedRef {
		m.stopped = true
		sort.SliceStable(m.diags, func(i, j int) bool {
			a, b := m.diags[i], m.diags[j]
			if a.Path != b.Path {
				return a.Path < b.Path
			}
			return a.Line < b.Line
		})
		return m.diags
	}
	m.prepareDecls()
	m.collectCancels()
	m.checkBacks()
	m.checkLeaveTos()
	m.checkTransients()
	m.runFlows()
	m.prepareFlows()
	m.checkExits()
	m.checkEntryEffects()
	reported := len(m.diags)
	m.reportFlow()
	m.reportGraphs()
	m.reportTransients()
	m.reportStartBads()
	m.dropUnresolvedReports(reported)
	m.checkCancels()
	m.checkLeaves()
	m.checkApplied()
	m.checkFailStates()
	m.checkUnseen()
	m.collectRecordStates()
	for _, u := range m.Usecases {
		if m.existStates != nil {
			m.lowerCaseNulls(u)
		}
		m.resolveUsecase(u)
		m.checkUsecase(u)
	}
	m.collectCallers()
	m.withWrittenNames(m.checkValuePaths)
	m.checkSteps()
	m.checkPriors()
	m.checkE2EConds()
	m.checkE2EMarks()
	m.checkSameCases()
	m.checkCappedE2E()
	m.checkDroppedE2E()
	m.checkUnexpandedSetups()
	m.checkDoOrders()
	m.checkScreenRecords()
	m.saveCache()
	sort.SliceStable(m.diags, func(i, j int) bool {
		a, b := m.diags[i], m.diags[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Msg < b.Msg
	})
	m.diags = dropSameDiags(m.diags)
	return m.diags
}

// 同じ行の同じ文（エラーか警告か、経路の例も同じもの）は、1つにする。検査が同じものを2回見つけることがある
// （usecaseの case 1つを、経路ごとに照合する。同じ setup を何度も書く、など）。
func dropSameDiags(diags []*syntax.Error) []*syntax.Error {
	seen := map[string]bool{}
	out := diags[:0]
	for _, d := range diags {
		key := fmt.Sprintf("%s\x00%d\x00%d\x00%v\x00%s\x00%s", d.Path, d.Line, d.Col, d.Note, d.Msg, strings.Join(d.Trail, "\x00"))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, d)
	}
	return out
}

// errfとnotefは、diagsに書き足す。並行に動く処理（フロー解析、グラフ、手順の探索）からは呼ばない。
// それらの処理が使う解決の関数は、…Quietの形で、エラーを返す。
func (m *Model) errf(at syntax.Item, format string, args ...any) {
	path, line := at.Pos()
	m.diags = append(m.diags, &syntax.Error{Path: path, Line: line, Msg: userText(fmt.Sprintf(format, args...))})
}

// 名前の解決のエラー。報告するかどうかは、呼び出し元が決める。
type resolveErr struct {
	at  syntax.Item
	msg string
}

func (e *resolveErr) Error() string { return e.msg }

func resolveErrf(at syntax.Item, format string, args ...any) error {
	return &resolveErr{at: at, msg: fmt.Sprintf(format, args...)}
}

// 名前の解決のエラーを、diagsに書き足す。
func (m *Model) report(errs ...error) {
	for _, err := range errs {
		re := err.(*resolveErr)
		m.errf(re.at, "%s", re.msg)
	}
}

func (m *Model) dup(at syntax.Item, kind, name string, first syntax.Item) {
	path, line := first.Pos()
	m.errf(at, "duplicate %s \"%s\". the other one is at %s:%d", kind, name, path, line)
	m.duplicated = true
}

// 名前の解決の途中で打ち切ったときの、その理由。打ち切っていなければ ""。打ち切ったモデルは、途中までしかできていないので、仕様書などは作らない
func (m *Model) Stopped() string {
	if !m.stopped {
		return ""
	}
	if !m.duplicated {
		return "the other checks were not run because a reference points at an entity that is not declared"
	}
	return "the other checks were not run because of duplicate declarations"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// systemのブロックを、同じ名前のブロックに統合する。
func (m *Model) addSystem(decl *syntax.System) []screenRef {
	sys := m.Systems[decl.Name]
	if sys == nil {
		sys = &System{
			Name: decl.Name, Shape: decl.Shape, Decl: decl,
			Fails:      map[string]*syntax.SystemFail{},
			Entities:   map[string]*syntax.Entity{},
			Entries:    map[string]*syntax.Entry{},
			Operations: map[string]*syntax.Operation{},
			Processes:  map[string]*syntax.Process{},
			Decisions:  map[string]*syntax.Decision{},
			Policies:   map[string]*syntax.PolicyDef{},
			Screens:    map[string]*Screen{},
			Triggers:   map[string]syntax.Item{},
		}
		m.Systems[decl.Name] = sys
	} else if sys.Shape != decl.Shape {
		path, line := sys.Decl.Pos()
		m.errf(decl, "system \"%s\" has inconsistent shapes. here it is %s, but %s:%d has %s", decl.Name, decl.Shape, path, line, sys.Shape)
	}
	var refs []screenRef
	for _, it := range decl.Items {
		switch it := it.(type) {
		case *syntax.SystemFail:
			if isNever(it) && !m.shapeHas(decl.Shape, it.Name) {
				m.errf(it, "shape \"%s\" has no fail \"%s\". never can only exclude a fail declared in the shape", decl.Shape, it.Name)
			}
			if sys.Fails[it.Name] != nil {
				m.dup(it, "fail", it.Name, sys.Fails[it.Name])
			} else {
				sys.Fails[it.Name] = it
			}
		case *syntax.LeaveCancel:
			if sys.Leave != nil {
				path, line := sys.Leave.Pos()
				m.errf(it, "leave is written twice in system \"%s\". write it once. the other one is at %s:%d", decl.Name, path, line)
			} else {
				sys.Leave = it
			}
		case *syntax.Describe:
			sys.Describe = it.Text
		case *syntax.Entity:
			if sys.Entities[it.Name] != nil {
				m.dup(it, "entity", it.Name, sys.Entities[it.Name])
			} else {
				sys.Entities[it.Name] = it
				m.owner[it] = sys.Name
				m.checkEntity(it.Items, map[string]*syntax.State{})
				m.addRefs(it)
			}
		case *syntax.Entry:
			if first := sys.callable(it.Name); first != nil {
				m.dup(it, "entry or operation", it.Name, first)
			} else {
				sys.Entries[it.Name] = it
			}
		case *syntax.Operation:
			if first := sys.callable(it.Name); first != nil {
				m.dup(it, "entry or operation", it.Name, first)
			} else {
				sys.Operations[it.Name] = it
			}
		case *syntax.Process:
			if sys.Processes[it.Name] != nil {
				m.dup(it, "process", it.Name, sys.Processes[it.Name])
			} else if d := sys.Decisions[it.Name]; d != nil {
				m.dup(it, "process or decision", it.Name, d)
			} else {
				sys.Processes[it.Name] = it
			}
		case *syntax.Decision:
			if first := sys.Decisions[it.Name]; first != nil {
				m.dup(it, "decision", it.Name, first)
			} else if p := sys.Processes[it.Name]; p != nil {
				m.dup(it, "process or decision", it.Name, p)
			} else {
				sys.Decisions[it.Name] = it
				m.checkDecision(it)
			}
		case *syntax.PolicyDef:
			if sys.Policies[it.Name] != nil {
				m.dup(it, "policy", it.Name, sys.Policies[it.Name])
			} else {
				sys.Policies[it.Name] = it
			}
		case *syntax.On:
			m.addTrigger(sys.Triggers, it, it.Name)
		case *syntax.Do:
			m.addTrigger(sys.Triggers, it, it.Name)
		case *syntax.Screen:
			refs = append(refs, m.addScreen(sys, it, "", slot{})...)
		}
	}
	return refs
}

func (m *Model) shapeHas(shape, fail string) bool {
	s := m.Shapes[shape]
	if s == nil {
		return true // shapeが無いことは、別の箇所で報告する
	}
	for _, it := range s.Items {
		if f, ok := it.(*syntax.ShapeFail); ok && f.Name == fail {
			return true
		}
	}
	return false
}

// その名前のentryかoperationを返す。2つは、呼び出し元から同じ構文で呼び出すので、名前空間を共有する。
// decisionの中身を検査する。結果が1つも無ければ、分岐にならない。同じ名前の結果を2つ書かない。
func (m *Model) checkDecision(d *syntax.Decision) {
	seen := map[string]bool{}
	results := 0
	for _, it := range d.Items {
		o, ok := it.(*syntax.Outcome)
		if !ok {
			continue
		}
		if seen[o.Name] {
			m.errf(o, "decision %q lists %q twice", d.Name, o.Name)
		}
		seen[o.Name] = true
		if !o.Fail {
			results++
		}
	}
	if len(seen) < 2 {
		m.errf(d, "decision %q lists %d outcome(s). a decision lists two or more results and fails that it chooses between", d.Name, len(seen))
	}
}

// 名前1つのcallが指すdecision。同じ名前のprocess（画面の中を含む）があれば、processを指すので、nil。
func (s *System) decisionFor(name string, scr *Screen) *syntax.Decision {
	if len(s.Decisions) == 0 || s.Processes[name] != nil {
		return nil
	}
	for _, c := range s.chain(scr) {
		if c.Processes[name] != nil {
			return nil
		}
	}
	return s.Decisions[name]
}

func (s *System) callable(name string) syntax.Item {
	if e := s.Entries[name]; e != nil {
		return e
	}
	if o := s.Operations[name]; o != nil {
		return o
	}
	return nil
}

func (m *Model) addTrigger(triggers map[string]syntax.Item, it syntax.Item, name string) {
	if triggers[name] != nil {
		m.dup(it, "trigger", name, triggers[name])
		return
	}
	triggers[name] = it
}

// entityの入れ子のstateと値の名前の重複を検査する。
// 入れ子のstateも、名前だけで参照するので、entityの中で一意にする。
func (m *Model) checkEntity(items []syntax.Item, states map[string]*syntax.State) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.State:
			if states[it.Name] != nil {
				m.dup(it, "state", it.Name, states[it.Name])
			}
			states[it.Name] = it
			m.checkValues(it)
			for _, v := range it.Values {
				for _, inner := range v.Items {
					if s, ok := inner.(*syntax.State); ok {
						m.nest[s] = slot{it, v.Name}
					}
				}
				m.checkEntity(v.Items, states)
			}
		case *syntax.Many:
			m.checkEntity(it.Items, map[string]*syntax.State{})
		}
	}
}

// 名前でstateを探す。入れ子のstateも探す。
func findState(items []syntax.Item, name string) *syntax.State {
	for _, it := range items {
		st, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		if st.Name == name {
			return st
		}
		for _, v := range st.Values {
			if found := findState(v.Items, name); found != nil {
				return found
			}
		}
	}
	return nil
}

func (m *Model) checkValues(st *syntax.State) {
	m.states = append(m.states, st)
	seen := map[string]*syntax.Value{}
	for _, v := range st.Values {
		if seen[v.Name] != nil {
			m.errf(v, "duplicate value \"%s\" in state \"%s\"", v.Name, st.Name)
		}
		seen[v.Name] = v
	}
}

// screenを登録する。値の中に書いたscreenも、同じsystemのブロックのscreenとして登録する。
// 名前だけで参照したscreenは、定義が全部そろってから関連づけるので、一覧にして返す。
func (m *Model) addScreen(sys *System, def *syntax.Screen, parent string, in slot) []screenRef {
	if def.Ref {
		return []screenRef{{sys, parent, in, def}}
	}
	if first := sys.Screens[def.Name]; first != nil {
		m.dup(def, "screen", def.Name, first.Def)
		return nil
	}
	scr := &Screen{
		Def: def, Parent: parent, In: in,
		States:    map[string]*syntax.State{},
		Processes: map[string]*syntax.Process{},
		Policies:  map[string]*syntax.PolicyDef{},
		Triggers:  map[string]syntax.Item{},
	}
	sys.Screens[def.Name] = scr
	var refs []screenRef
	for _, it := range def.Items {
		switch it := it.(type) {
		case *syntax.Given:
			scr.Givens = append(scr.Givens, it)
		case *syntax.State:
			refs = append(refs, m.addScreenState(sys, scr, it)...)
		case *syntax.Process:
			if scr.Processes[it.Name] != nil {
				m.dup(it, "process", it.Name, scr.Processes[it.Name])
			} else {
				scr.Processes[it.Name] = it
			}
		case *syntax.PolicyDef:
			if scr.Policies[it.Name] != nil {
				m.dup(it, "policy", it.Name, scr.Policies[it.Name])
			} else {
				scr.Policies[it.Name] = it
			}
		case *syntax.On:
			m.addTrigger(scr.Triggers, it, it.Name)
		case *syntax.Do:
			m.addTrigger(scr.Triggers, it, it.Name)
		case *syntax.Invariant:
			scr.Invariants = append(scr.Invariants, it)
		}
	}
	return refs
}

// screenのstateを登録する。入れ子のstateも、同じscreenのstateとして登録する。
// screenのstateは名前だけで参照するので、値の中のものを含めて、screenの中で一意にする。
func (m *Model) addScreenState(sys *System, scr *Screen, st *syntax.State) []screenRef {
	if first := scr.States[st.Name]; first != nil {
		path, line := first.Pos()
		m.errf(st, "screen \"%s\" has duplicate state \"%s\". the other one is at %s:%d. a screen's state is referred to by name alone, so use a different name, including for nested states", scr.Def.Name, st.Name, path, line)
	} else {
		scr.States[st.Name] = st
	}
	m.checkValues(st)
	var refs []screenRef
	for _, v := range st.Values {
		for _, it := range v.Items {
			switch it := it.(type) {
			case *syntax.State:
				m.nest[it] = slot{st, v.Name}
				refs = append(refs, m.addScreenState(sys, scr, it)...)
			case *syntax.Screen:
				refs = append(refs, m.addScreen(sys, it, scr.Def.Name, slot{st, v.Name})...)
			}
		}
	}
	return refs
}

// そのscreenと、親のscreenを、近い順に返す。呼び出し元は、返した並びを書き換えない（画面ごとに覚えたものを返す）。
func (s *System) chain(scr *Screen) []*Screen {
	if scr != nil && scr.chainOf == s {
		if verifyGraphMemo && !sameScreens(scr.chainCache, s.chainSlow(scr)) {
			panic(fmt.Sprintf("the remembered parent chain of screen %q differs from the one found again", scr.Def.Name))
		}
		return scr.chainCache
	}
	return s.chainSlow(scr)
}

func sameScreens(a, b []*Screen) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// chain を、親の名前をたどって求める。
func (s *System) chainSlow(scr *Screen) []*Screen {
	var out []*Screen
	for scr != nil && len(out) <= len(s.Screens) {
		out = append(out, scr)
		scr = s.Screens[scr.Parent]
	}
	return out
}

// screenのstateの名前が、親のscreenのstateと重複していないかを検査する。
// 入れ子のscreenは親のstateを名前だけで参照するので、重複すると、どちらを参照するのかが特定できない。
func (m *Model) checkShadowing(sys *System) {
	for _, name := range sortedKeys(sys.Screens) {
		scr := sys.Screens[name]
		for _, anc := range sys.chain(scr)[1:] {
			for _, sname := range sortedKeys(scr.States) {
				if first := anc.States[sname]; first != nil {
					path, line := first.Pos()
					m.errf(scr.States[sname], "screen \"%s\"'s state \"%s\" is duplicate with a state of parent screen \"%s\". the other one is at %s:%d. a nested screen refers to its parent's state by name alone, so use a different name", name, sname, anc.Def.Name, path, line)
				}
			}
		}
	}
}

// screenの名前が、systemの直下のon、do、processの名前と同じでないかを検査する。
// 同じだと、1つの名前が2つの役割を持つ。driftの項目の名前（system.名前）も、ぶつかる。
func (m *Model) checkScreenNames(sys *System) {
	for _, name := range sortedKeys(sys.Screens) {
		scr := sys.Screens[name]
		if scr.Def == nil {
			continue
		}
		var other syntax.Item
		kind := ""
		if t := sys.Triggers[name]; t != nil {
			other, kind = t, "trigger"
		} else if p := sys.Processes[name]; p != nil {
			other, kind = p, "process"
		}
		if other == nil {
			continue
		}
		path, line := other.Pos()
		m.errf(scr.Def, "screen \"%s\" has the same name as the %s \"%s\" directly under system \"%s\". the other one is at %s:%d. use a different name, so that one name does not have two roles", name, kind, name, sys.Name, path, line)
	}
}

// 名前だけで参照したscreenを、定義に関連づける。
func (m *Model) placeScreens(refs []screenRef) {
	placed := map[*Screen]*syntax.Screen{}
	for _, r := range refs {
		scr := r.sys.Screens[r.ref.Name]
		switch {
		case scr == nil:
			m.errf(r.ref, "screen \"%s\" has no definition in system \"%s\"", r.ref.Name, r.sys.Name)
		case placed[scr] != nil:
			path, line := placed[scr].Pos()
			m.errf(r.ref, "screen \"%s\" is referred to from two places. the other one is at %s:%d. its parent screen cannot be determined", r.ref.Name, path, line)
		case scr.Parent != "":
			m.errf(r.ref, "screen \"%s\" is defined inside a value of screen \"%s\". only a screen defined directly under the system can be referred to by name", r.ref.Name, scr.Parent)
		default:
			scr.Parent, scr.In = r.parent, r.in
			placed[scr] = r.ref
		}
	}
	// 親が決まったので、画面ごとに親の並びを覚える（chain。経路の検査、グラフ、手順の探索が、画面ごとに何度も引く）
	for _, sys := range m.Systems {
		for _, scr := range sys.Screens {
			c := sys.chainSlow(scr)
			scr.chainCache, scr.chainOf = c[:len(c):len(c)], sys
		}
	}
}

// Skipped は、組み合わせが多すぎて検査を省いたことを知らせる警告かどうかを返す。
// グラフの検査、トリガーのフロー解析、usecaseの検査、同じレコードの検査の、4つ。
func Skipped(d *syntax.Error) bool {
	return d.Note && strings.HasPrefix(d.Msg, "there are too many ") && strings.Contains(d.Msg, " was skipped")
}
