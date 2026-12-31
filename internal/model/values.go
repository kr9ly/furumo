package model

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層（values のブロック）。
//
// 名前の解決のときに、値の層の全体で、項目、rule、range、分岐点に番号（int32）を振り、
// 条件の式を、番号で項目を指す木（vExpr）に直す。あとの検査は、名前ではなく番号で読む。
// 名前から番号を引く map は、解決のあいだだけ使う。
//
// item、bound、rule、range、assume は、トップレベルにも書ける。トップレベルの宣言は、どのブロックからも名前で使える。
// ブロックの中の宣言は、そのブロックだけで使える。項目の番号は、トップレベルとブロックの中を通して1つ。
// ブロックは、自分で宣言した項目（own）と、条件で使う項目（use。トップレベルの項目を含む）の番号の並びを持つ。
//
// 解決は、並行でない処理（build）の中で、1回だけ行う。並行の処理は、解決した結果を読むだけにする。

// 値の層の全体。Model が1つ持つ。
type valueLayer struct {
	// add と remove で変化した集合を読む経路の文のための複製なら、要素を読む文の先頭に置く語と、名前を変える前の層（renamed）
	leads     map[int32]string
	unrenamed *valueLayer
	// 同じ操作の中で、分岐より前に着いた after の並び（pathHit.sub が指す。valsubst.go）。0番は使わない
	subs *subTable
	*vShared
	// 名前の解決か、式を葉の木に直す処理で、エラーがあった。漏れ、重なり、経路から見た検査を飛ばす
	// （書き誤った式を読み飛ばした残りで調べると、偽の警告が続く）
	broken bool
	blocks []*vBlock
	points []*vPoint // 分岐点。全部のブロックを通した番号
	// トップレベルの宣言。条件の行と分岐点は持たない。検査では、宣言した項目と rule を1回だけ調べる
	top *vBlock
	// 全部のブロックを合わせたもの。経路の条件（ブロックをまたぐ）を解くときに、assume をここから読む
	all *vBlock
	// ブロックのまとまり。使う項目（トップレベルの項目）でつながったブロックを合わせたもの。テストデータの行は、まとまりごとに導く。
	// ほかとつながらないブロックは、そのブロック自身。groupOf は、ブロックの番号ごとのまとまりの番号
	groups   []*vBlock
	groupOf  []int32
	shifted  map[[2]int32]bool       // 足し引きして比べる項目の組（shiftedPairs）。値の表を導く前に作る
	callers  map[[2]string]*vCallers // 呼び出し先ごとの、呼び出す system（collectCallers）。範囲によらない
	topDecls []syntax.Item
}

// 値の層の全体で1つ持つもの。どのブロックも、同じものを指す。
type vShared struct {
	items []vItem
	// 項目を読み替えて複製した分岐点（valmove.go）
	variants      map[variantKey]int32
	afterVariants map[afterVariantKey]int32
	// 集合を変える前と後の両方で読む合計の、解く集合に無いレコードを足した合計の項目（sumAfterItems）
	sumAfter map[sumKey]int32
	rules    []*vRule
	ranges   []*vRange
	// 正規表現と文字列の定数に振った番号（intern）。中身の分からない条件の鍵に使う
	strs []string
	prep *vPrep // 解くための覚え書き（prepareSolve）
	// 文字列の番号ごとの、種類（正規表現か定数か）と、正規表現を最初に書いた位置と rule
	strKind []uint8
	strAt   []syntax.Item
	strRule []*vRule
	regs    []*vRegex // 文字列の番号ごとの、読んだ正規表現。読めなかったものと、正規表現でないものは nil
	// 文字列の項目のまとまり（buildTextGroups）。textOf は項目の番号ごとのまとまりの番号。無ければ -1
	textOf  []int32
	tgroups []*vTextGroup
	// assume に書いた state ごとの、列挙の項目の番号（valstate.go）
	stateOf map[*syntax.State]int32
	// 行の条件の「名前 is null」の、given の名前ごとの項目の番号（valnull.go）
	existOf map[string]int32
	// assume の関連端の条件ごとの項目の番号と、条件の中身（valrelcond.go）
	relAssumeOf map[string]int32
	relConds    map[string]relCond
	relAt       map[string]syntax.Item // 条件を最初に書いた位置
	// assume を、ある名前の given がある経路だけに当てるための、given の名前ごとの項目の番号（valgivenscope.go）
	givenScope map[string]int32
	// 補助の項目のつながり（valarith.go）。auxFrozen は、補助の項目を足し終えたフラグ。
	// 足し終えたあと（並行の処理）は、同じつながりを引くだけで、足さない
	links     []vLink
	auxFrozen bool
	// assume の式を書いた位置（検査の文に使う）
	assumeAt map[*vExpr]syntax.Item
	// given の名前を前に付けた項目の番号。鍵は、名前を付けない項目の番号と、前に付けた名前（vResolver.qualItem）
	qualOf map[qualKey]int32
	// 多重度 * の関連端の集合の一覧の項目と、その中の項目（valrel.go）
	collOf map[string]int32
	// delete する given から関連端をたどった先の名前が、ほかの given と同じレコードのときの、その given の名前
	hopQualOf   map[hopRecKey]string
	collChildOf map[qualKey]int32
	// 集合の一覧の項目ごとの、その中身を持つ関連端
	collEnd map[int32]*refEnd
	// 集合の中のレコードに当てられない assume と、その集合の名前
	unapplied map[*vExpr]string
	// 名前を付けない項目に置き換えた、given の名前を付けた項目（aliasQuals）
	aliased map[int32]bool
	// 置き換えなかった、given の名前を付けた項目が、名前を付けない項目と等しいことの葉（eqNodes）。経路のピン（vPin.eq）が読む
	eqNode map[int32]*fNode
	// given の名前を付けた2件の項目が、同じレコードの値であることの葉（samePins）。鍵は項目の番号の小さい順
	samePair map[[2]int32]*fNode
	// 条件で選ぶ given の、項目の条件の葉（valcond_given.go）
	givenConds map[*syntax.Given][]*fNode
	givenPairs []givenPair
	// 関連端の集合の件数が 0 か、1以上であることの葉（sizePins）
	sizeNode map[sizeKey]*fNode
	// 関連端の集合の中に、ある名前の given のレコードがあることの葉（sizePins）
	memberNode map[memberKey]*fNode
	// 集合の given の要素 cp 番が、ある名前の given のレコードであることの葉（2件以上が入る集合のピン）
	memberAt map[memberAtKey]*fNode
	// 値の条件がある集合に、2件の given のレコードが両方とも入りうるときの条件
	memberIfPair map[memberIfPairKey]*fNode
	// 値の項目の条件がある集合の、1件についての条件の葉の木
	setElems map[*syntax.Given]*fNode
	// 値の項目の条件がある集合で、ある名前の given のレコードが条件を満たすなら集合にある、という式。解けない条件なら無い
	memberIf map[memberIfKey]*fNode
	// unique の行の式と、葉の木に直したもの。値は、2件の項目
	uniqueExpr map[*vExpr][2]int32
	uniqueNode map[*fNode][2]int32
	setConds   map[*syntax.Given]*vExpr // 集合を受け取る given の、値の項目の条件（resolveSetConds）
}

type qualKey struct {
	base int32
	qual string
}

// 項目の型の種類。
type vKind uint8

const (
	vInt vKind = iota
	vText
	vMonth
	vDate
	vTime
	vDatetime
	vEnum
	vMany
)

var vKindOf = map[string]vKind{"int": vInt, "text": vText, "month": vMonth, "date": vDate, "time": vTime, "datetime": vDatetime, "enum": vEnum, "many": vMany}

// データソースの種類。
type vSrcKind uint8

const (
	srcEntity vSrcKind = iota // of system.entity, …
	srcCall                   // of system.呼び出し
	srcSystem                 // of system（bound の設定）
	srcEnv                    // of environment
	srcBy                     // by 入れる人
	srcParent                 // many の中の項目。many のデータソースを継ぐ
	srcState                  // assume に書いた state の値（valstate.go）。列にも文にも出さない
	srcAux                    // 計算の項に割り当てた補助の項目（valarith.go）。列にも文にも出さない
	srcExist                  // 行の条件の「名前 is null」（valnull.go）。列には出さない
)

type vItem struct {
	name    string
	decl    *syntax.ValueItem
	bound   bool
	kind    vKind
	unit    string
	enum    []string
	ordered bool
	ranged  bool
	low     *vOperand // 範囲の端。書いていなければnil
	high    *vOperand
	parent  int32 // many の中の項目なら、その many の番号。ほかは -1
	src     vSrcKind
	// srcEntity なら、組になる entity（system と entity の名前）。srcCall なら1つの呼び出し
	srcRefs  [][2]string
	srcBy    string
	untested []*syntax.UntestedAspect
	// 補助の項目なら、つながり（vShared.links）の番号に1を足した数。ほかは0
	aux int32
	// given の名前を前に付けた項目（「統合先.会員番号」）なら、名前を付けない項目の番号と、前に付けた名前
	// （given の名前か、関係をたどった名前「キー.端末」）。ほかは qual が空。範囲、example、列挙の値は、名前を付けない項目と同じ
	base int32
	qual string
	// 呼び出しの前の値を言う名前。given の名前を付けた項目だけ（labelQuals）
	prior string
	// 多重度 * の関連端の集合の一覧と、その中の項目なら、関係の名前の並び（「グループ.会員」）
	coll string
	// 「unique」を書いた位置。書いていなければ nil。given の名前を付けた項目にも、同じものが付く
	unique syntax.Item
	// given の名前を付けた項目の、furumospec に書いた名前（「統合先.会員番号」）。name は、文書に出す名前（「「統合先の会員」の会員番号」。
	// given の説明が決まらなければ、書いた名前のまま）。検査の文は written を使う
	written string
	// 集合の一覧の中の項目で、集合のレコードから多重度 1 の関連端をたどった先の項目なら、たどる関連端の名前（"." でつなぐ）
	hop string
}

// 集合を受け取る given（[*]）の一覧か。名前は、関係の名前の並びでない。
// 一覧や集合の1件を言う名詞。レコードの集合は entity の名前、一覧（many）は一覧の名前。
func (it *vItem) elementNoun() string {
	if it.coll != "" {
		return it.srcRefs[0][1]
	}
	return it.name
}

func (it *vItem) setGiven() bool { return it.coll != "" && !strings.Contains(it.coll, ".") }

// 式の項。item が -1 なら定数か計算（arith）。count は、一覧の件数。
type vOperand struct {
	item  int32
	count bool
	lit   string
	str   *string
	terms []syntax.Term
	arith *vArith
}

// 項どうしの計算。op は '+'、'-'、'*'、'/'、'%'。端数の扱いを書いた割り算は 'f'（floor）、'c'（ceil）、'r'（round）で、
// l に割り算（op が '/'）を持ち、r は使わない。
type vArith struct {
	op   byte
	l, r vOperand
}

// 条件の式の木。
type vExprKind uint8

const (
	exAnd vExprKind = iota
	exOr
	exImplies
	exNot
	exCompare // l op r。quant は any、all
	exEnum    // 項目の値が、集合 set に入る
	exMatches
	exIn
	exRule
)

type vExpr struct {
	kind    vExprKind
	a, b    *vExpr
	op      string
	quant   string
	l, r    vOperand
	set     uint64 // exEnum: 列挙の値の番号のビット
	pattern string
	rng     int32
	not     bool // exIn の not in
	rule    int32
	args    []vOperand
}

type vRule struct {
	decl   *syntax.Rule
	params []vItem // 引数。番号は、-2 から負の向きに振る（ruleごとに別の範囲）
	body   *vExpr
	req    []*vExpr // requires
}

type vRange struct {
	decl      *syntax.ValueRange
	low, high vOperand
}

// 分岐点。entity の state か、呼び出しの結果。
type vPoint struct {
	block int32
	at    syntax.Item // 最初に書いた条件の行
	key   string      // 2つのブロックに同じ分岐点があるかを見るためのもの
	label string      // 文に出す名前（書いたとおり）
	state *syntax.State
	sys   string // state の分岐点の、entity がある system
	call  [2]string
	dests []string // 分岐先。furumospecに書いた順
	rows  []vRow
	prio  []int32 // priority の分岐先の番号の並び
	prioX string  // priority … external の理由
	prioD *syntax.Priority
	// 自分の system の中の判断（decision）。結果は値で決まると宣言したもの
	decision bool
	// 同じ分岐点の行を、項目を読み替えて複製したもの（valmove.go）。経路からは、元の分岐点を通して選ぶ
	variant bool
}

type vRow struct {
	dest     int32
	expr     *vExpr // external の行は nil
	external string
	decl     *syntax.ValueRow
	f        *fNode // 条件を葉の木に直したもの（compileValues）
	// 名前の解決でエラーがあった。葉の木に直さない
	bad bool
	// 式に書いた、given の名前を付けた項目（複製）。名前を付けない項目に置き換えたあとも、経路の given と照らす（valpath.go）
	quals []int32
}

type vBlock struct {
	*vShared
	decl *syntax.Values
	gid  int32   // まとまりの番号（vl.groups）
	own  []int32 // このブロックで宣言した項目（一覧の中の項目を含む）
	// このブロックで宣言した rule と range
	ownRules  []int32
	ownRanges []int32
	// 条件で使う項目（own と、使うトップレベルの項目）、rule、range。番号の順
	use       []int32
	useRules  []int32
	useRanges []int32
	points    []int32
	// assume。トップレベルの assume のうち、使う項目に関わるものを含む
	assumes []*vExpr
	assumeF []*fNode // assume を葉の木に直したもの
	// このブロックの中に書いた assume の「かつ」（トップレベルの assume を除く）。無ければnil。
	// 経路の条件を解くときは、経路が値を読むブロックのものだけを足す（joinBlocks）
	ownAsm *fNode
	rowF   []*fNode // 条件の行を葉の木に直したもの（全部の分岐点）
	afters []*vAfter
	byCall map[[3]string][]int32 // 呼び出し先と結果から afters の番号。nil なら afters を順に読む（indexAfters）
	// 条件の行の式（名前の解決のあと）。range を使う項目を探すのに使う
	rowExprs []*vExpr
}

// after の宣言。結果に到達した直後の値と、結果に付く値。
type vAfter struct {
	decl   *syntax.After
	call   [2]string
	result string
	label  string // 呼び出しの名前（describe があれば、その文）。同じ操作の中で代入した条件の文に添える（valsubst.go）
	tos    []vAfterTo
	iss    []vAfterIs
	quals  []int32 // 書いた、given の名前を付けた項目（vRow.quals と同じ）
	// 同じ after を、項目を読み替えて複製したもの（valmove.go）
	variant bool
	// create の { } の値の項目（valborn.go）。呼び出しの結果でなく、この値を持つ作成の記録で起きる
	born *syntax.Init
	// born のうち、どのブロックも読まない項目。期待値だけに出し、ブロックが使う項目に数えない（まとまりを変えない）
	unread bool
}

// 「項目 to 式」。範囲外に出る式（上は、ちょうど1つ上と、上より大きい。下も同じ）は compileValues で作る。
type vAfterTo struct {
	// 書き先が、create が作るレコードの項目なら、その create の説明。ほかは空
	record         string
	decl           *syntax.AfterTo
	item           int32
	val            vOperand
	hiEq, hiGt     *fNode
	loEq, loLt     *fNode
	hiText, loText string
	// 式が、項目の範囲の端と同じになる（事後条件の値が端に着く）。テストデータの、値の分岐の無い経路の行に使う
	atHi, atLo *fNode
	// create の { } で決めた値。作ったあと、ほかの after が変えるまで、項目はこの値
	bornEq *fNode
	// 項目で割る割り算の、割る項が0になる式と、その割る項
	divZero []*fNode
	divs    []vOperand
	// 結果のあとの値 = eqRef + eqC（手順をまたぐ値の時点で、等式にする。valtime.go）。一般の1次式は、補助の項目にしてある。
	// 等式にできない式（列挙、文字列、一覧）は eqOK が偽
	eqRef vref
	eqC   int64
	eqOK  bool
}

// 「項目 is 定数 when 条件」。
type vAfterIs struct {
	decl *syntax.AfterIs
	item int32
	val  vOperand
	expr *vExpr
	f    *fNode
	// 条件が成り立つときの、結果のあとの値 = eqRef + eqC（vAfterTo と同じ）。等式にできない値（列挙、文字列）は eqOK が偽
	eqRef vref
	eqC   int64
	eqOK  bool
}

// 値のブロックを集める。名前の解決は、system を全部読んだあとに行う（resolveValues）。
func (m *Model) addValues(v *syntax.Values) {
	if m.vals == nil {
		m.vals = &valueLayer{subs: &subTable{}}
	}
	for _, b := range m.vals.blocks {
		if b.decl.Name == v.Name {
			m.dup(v, "values", v.Name, b.decl)
			return
		}
	}
	m.vals.blocks = append(m.vals.blocks, &vBlock{decl: v})
}

// トップレベルの item、bound、rule、range、assume を集める。
func (m *Model) addTopValue(it syntax.Item) {
	if m.vals == nil {
		m.vals = &valueLayer{subs: &subTable{}}
	}
	m.vals.topDecls = append(m.vals.topDecls, it)
}

// 名前の解決と番号づけ。トップレベルを先に解決し、ブロックはトップレベルの名前も引く。
func (m *Model) resolveValues() {
	m.buildValueBodies()
	// 値の定義が無くても、delete all と move all の操作があれば、件数の行のために値の層を作る
	if m.vals == nil && m.hasBulkStatement() {
		m.vals = &valueLayer{subs: &subTable{}, blocks: []*vBlock{{decl: &syntax.Values{}}}}
	}
	if m.vals == nil {
		m.checkDecisions()
		m.resolveCreated(nil)
		m.checkCreateEachItems()
		return
	}
	vl := m.vals
	vl.vShared = &vShared{}
	vl.top = &vBlock{vShared: vl.vShared, decl: &syntax.Values{Items: vl.topDecls}}
	seen := map[string]int32{}
	newResolver := func(b *vBlock, bi int32) *vResolver {
		return &vResolver{m: m, b: b, bi: bi, names: map[string]int32{}, rules: map[string]int32{}, ranges: map[string]int32{}, seen: seen}
	}
	n0 := m.errCount()
	top := newResolver(vl.top, -1)
	top.resolve()
	resolvers := make([]*vResolver, len(vl.blocks))
	for bi, b := range vl.blocks {
		b.vShared = vl.vShared
		r := newResolver(b, int32(bi))
		r.top = top
		r.resolve()
		resolvers[bi] = r
	}
	if m.errCount() == n0 {
		m.resolveCreated(resolvers)
		m.nameCreatedWrites()
		m.checkCreateEachItems()
		m.registerCreateEachItems(resolvers)
		m.registerBulkSets(resolvers)
		m.resolveGivenCondItems(resolvers)
		m.resolveSetConds(resolvers)
		m.checkGivenItemConds()
	}
	n1 := m.errCount()
	if n1 == n0 && m.sectionAlias == nil {
		// 名前の解決でエラーがあれば、行の無い decision を言わない（書き誤った分岐点や分岐先の行を、読み飛ばしたため）
		m.checkDecisions()
	}
	vl.broken = n1 > n0
	m.addHopRecords()
	vl.qualAssumes()
	m.checkCollAssumes()
	m.movedVariants()
	m.aliasQuals()
	m.uniqueAssumes()
	m.relExclusiveAssumes()
	m.collectValueUses()
	m.compileValues()
	vl.joinBlocks()
	vl.eqNodes()
	m.compileGivenConds()
	m.compileSetConds()
	m.memberNodes()
	m.checkSharedSetGivens()
	if m.sectionAlias != nil {
		return
	}
	if !vl.broken {
		m.withWrittenNames(m.checkValueBlocks)
	}
	// まだ検査しない構文を使うブロックに、その構文の名前を並べて知らせる。黙って通すと、検査されたと読み違えるため。
	for _, b := range m.vals.blocks {
		if names := b.uncheckedSyntax(); len(names) > 0 {
			verb := "is"
			if len(names) > 1 {
				verb = "are"
			}
			m.notef(b.decl, "values %q uses %s, which %s read but not checked yet", b.decl.Name, joinAnd(names), verb)
		}
	}
}

type vResolver struct {
	m      *Model
	b      *vBlock
	bi     int32            // ブロックの番号。トップレベルは -1
	top    *vResolver       // トップレベルの名前。トップレベルを解決しているときは nil
	names  map[string]int32 // 項目と bound の名前から番号。many の中の項目は「一覧.項目」
	rules  map[string]int32
	ranges map[string]int32
	seen   map[string]int32 // 分岐点の鍵から、分岐点の番号（全部のブロックを通して）
	// rule の中身を読んでいるあいだの、引数の名前から番号
	params map[string]int32
	// assume を読んでいるあいだ。state の値を書ける
	inAssume bool
	// after の「項目 is 値 when 条件」の条件を読んでいる。state を書ける（分岐を決めない行。2026-12-30）
	inAfterIs bool
}

func (r *vResolver) errf(at syntax.Item, format string, args ...any) {
	r.m.errf(at, format, args...)
}

// エラーの文に出す、名前を探した場所。
func (r *vResolver) where() string {
	if r.top == nil {
		return "at the top level"
	}
	return fmt.Sprintf("in values %q", r.b.decl.Name)
}

// ブロックの中の名前が、トップレベルの名前と重なれば、エラーにして真を返す。
func (r *vResolver) topHas(at syntax.Item, what string, name string, names func(*vResolver) map[string]int32) bool {
	if r.top == nil {
		return false
	}
	if _, ok := names(r.top)[name]; ok {
		r.errf(at, "%s %q is declared at the top level. a name at the top level cannot be declared again in values %q", what, name, r.b.decl.Name)
		return true
	}
	return false
}

// 名前を、ブロックの中、トップレベルの順に引く。
func (r *vResolver) lookup(name string, names func(*vResolver) map[string]int32) (int32, bool) {
	if id, ok := names(r)[name]; ok {
		return id, true
	}
	if r.top != nil {
		id, ok := names(r.top)[name]
		return id, ok
	}
	return 0, false
}

// 近い名前を探す候補。ブロックの中とトップレベルの名前。
func (r *vResolver) known(names func(*vResolver) map[string]int32) []string {
	out := sortedKeys(names(r))
	if r.top != nil {
		out = append(out, sortedKeys(names(r.top))...)
	}
	return out
}

func itemNames(r *vResolver) map[string]int32  { return r.names }
func ruleNames(r *vResolver) map[string]int32  { return r.rules }
func rangeNames(r *vResolver) map[string]int32 { return r.ranges }

func (r *vResolver) resolve() {
	b := r.b
	// 宣言を先に集める。条件の行は、あとに書いた項目も使える
	var rows []*syntax.ValueRow
	var prios []*syntax.Priority
	firstItem, firstRule, firstRange := len(b.items), len(b.rules), len(b.ranges)
	for _, it := range b.decl.Items {
		switch it := it.(type) {
		case *syntax.ValueItem:
			r.addItem(it, -1)
		case *syntax.Rule:
			if _, ok := r.rules[it.Name]; ok {
				r.errf(it, "rule %q is declared twice %s", it.Name, r.where())
				continue
			}
			if r.topHas(it, "rule", it.Name, ruleNames) {
				continue
			}
			r.rules[it.Name] = int32(len(b.rules))
			b.ownRules = append(b.ownRules, int32(len(b.rules)))
			b.rules = append(b.rules, &vRule{decl: it})
		case *syntax.ValueRange:
			if _, ok := r.ranges[it.Name]; ok {
				r.errf(it, "range %q is declared twice %s", it.Name, r.where())
				continue
			}
			if r.topHas(it, "range", it.Name, rangeNames) {
				continue
			}
			r.ranges[it.Name] = int32(len(b.ranges))
			b.ownRanges = append(b.ownRanges, int32(len(b.ranges)))
			b.ranges = append(b.ranges, &vRange{decl: it})
		case *syntax.ValueRow:
			rows = append(rows, it)
		case *syntax.Priority:
			prios = append(prios, it)
		}
	}
	for i := firstItem; i < len(b.items); i++ {
		b.own = append(b.own, int32(i))
		r.resolveItem(i)
	}
	for _, rg := range b.ranges[firstRange:] {
		rg.low = r.operand(rg.decl, rg.decl.Low)
		rg.high = r.operand(rg.decl, rg.decl.High)
	}
	for _, rl := range b.rules[firstRule:] {
		r.resolveRule(rl)
	}
	for _, row := range rows {
		r.addRow(row)
	}
	for _, pr := range prios {
		r.addPriority(pr)
	}
	for _, it := range b.decl.Items {
		switch it := it.(type) {
		case *syntax.Assume:
			r.inAssume = true
			n := r.m.errCount()
			x := r.expr(it, it.Expr)
			if r.m.errCount() > n {
				// 書き誤った assume は、葉の木に直さない
				r.inAssume = false
				continue
			}
			b.assumes = append(b.assumes, x)
			if r.b.assumeAt == nil {
				r.b.assumeAt = map[*vExpr]syntax.Item{}
			}
			r.b.assumeAt[x] = it
			r.inAssume = false
		case *syntax.After:
			r.resolveAfter(it)
		case *syntax.Owner:
			r.resolveOwner(it)
		}
	}
}

func (r *vResolver) addItem(it *syntax.ValueItem, parent int32) {
	name := it.Name
	if parent >= 0 {
		name = r.b.items[parent].name + "." + it.Name
	}
	if _, ok := r.names[name]; ok {
		r.errf(it, "item %q is declared twice %s", it.Name, r.where())
		return
	}
	if parent < 0 && r.topHas(it, "item", name, itemNames) {
		return
	}
	id := int32(len(r.b.items))
	r.names[name] = id
	r.b.items = append(r.b.items, vItem{name: name, decl: it, bound: it.Kind == "bound", parent: parent})
	for _, in := range it.Items {
		switch in := in.(type) {
		case *syntax.ValueItem:
			if r.b.items[id].decl.Type.Kind != "many" {
				r.errf(in, "an item can be declared inside a many item only. %q is not a many", it.Name)
				continue
			}
			if len(in.Of) > 0 || in.By != "" {
				r.errf(in, "an item inside many %q takes its source from the many. remove the source", it.Name)
			}
			r.addItem(in, id)
		case *syntax.UntestedAspect:
			r.b.items[id].untested = append(r.b.items[id].untested, in)
		case *syntax.ValueUnique:
			switch d := r.b.items[id].decl; {
			case r.b.items[id].unique != nil:
				r.errf(in, "unique is written twice in %q", name)
			case r.b.items[id].parent >= 0:
				r.errf(in, "unique cannot be written on an item inside a many yet. %q is inside a many", name)
			case d.Type.Kind == "many":
				r.errf(in, "unique is written on a single value. %q is a many", name)
			case len(d.Of) == 0 || len(d.Of[0]) != 2:
				r.errf(in, "unique is written on an item of an entity (of system.entity). %q is not one", name)
			default:
				r.b.items[id].unique = in
			}
		case *syntax.ValueExample:
			if in.Count && r.b.items[id].decl.Type.Kind != "many" {
				r.errf(in, "example count is written for a many. %q is not a many", name)
			}
		}
	}
}

// 型と範囲とデータソースを読む。
func (r *vResolver) resolveItem(i int) {
	it := &r.b.items[i]
	t := it.decl.Type
	it.kind = vKindOf[t.Kind]
	it.unit, it.ordered, it.ranged = t.Unit, t.Ordered, t.Ranged
	for _, v := range t.Enum {
		if contains(it.enum, v.Name) {
			r.errf(it.decl, "value %q is written twice in the enumeration of %q", v.Name, it.decl.Name)
		}
		it.enum = append(it.enum, v.Name)
	}
	if len(it.enum) > 64 {
		r.errf(it.decl, "the enumeration of %q has %d values. up to 64", it.decl.Name, len(it.enum))
	}
	if t.Low != nil {
		o := r.operand(it.decl, t.Low)
		it.low = &o
	}
	if t.High != nil {
		o := r.operand(it.decl, t.High)
		it.high = &o
	}
	if it.parent >= 0 {
		it.src = srcParent
		return
	}
	d := it.decl
	switch {
	case d.By != "":
		it.src, it.srcBy = srcBy, d.By
		if r.m.Actors[d.By] == nil && r.m.Systems[d.By] == nil {
			r.errf(d, "%q after by is neither an actor nor a system%s", d.By, nearName(d.By, r.parties()))
		}
	case len(d.Of) == 1 && len(d.Of[0]) == 1 && d.Of[0][0] == "environment":
		it.src = srcEnv
	case len(d.Of) == 1 && len(d.Of[0]) == 1:
		it.src = srcSystem
		if r.m.Systems[d.Of[0][0]] == nil {
			r.errf(d, "system %q is not declared%s", d.Of[0][0], nearName(d.Of[0][0], sortedKeys(r.m.Systems)))
		}
		if !it.bound {
			r.errf(d, "an item takes its value from an entity, a call, or environment. \"of %s\" alone is written for a bound (a setting of the system)", d.Of[0][0])
		}
	default:
		for _, ref := range d.Of {
			if len(ref) != 2 {
				r.errf(d, "write what holds the value as system.entity, system.call, system, or environment. found %q", strings.Join(ref, "."))
				continue
			}
			sys := r.m.Systems[ref[0]]
			if sys == nil {
				r.errf(d, "system %q is not declared%s", ref[0], nearName(ref[0], sortedKeys(r.m.Systems)))
				continue
			}
			switch {
			case sys.Entities[ref[1]] != nil:
				if it.src == srcCall && len(it.srcRefs) > 0 {
					r.errf(d, "an item takes its value either from entities or from one call, not both")
				}
				it.src = srcEntity
			case sys.Operations[ref[1]] != nil || sys.Entries[ref[1]] != nil || sys.Decisions[ref[1]] != nil:
				if len(d.Of) > 1 {
					r.errf(d, "an item takes its value either from entities or from one call, not both")
				}
				it.src = srcCall
			default:
				names := append(sortedKeys(sys.Entities), append(append(sortedKeys(sys.Operations), sortedKeys(sys.Entries)...), sortedKeys(sys.Decisions)...)...)
				r.errf(d, "%q is neither an entity nor a call of system %q%s", ref[1], ref[0], nearName(ref[1], names))
				continue
			}
			it.srcRefs = append(it.srcRefs, [2]string{ref[0], ref[1]})
		}
	}
}

func (r *vResolver) parties() []string {
	return append(sortedKeys(r.m.Actors), sortedKeys(r.m.Systems)...)
}

func (r *vResolver) resolveRule(rl *vRule) {
	r.params = map[string]int32{}
	for _, p := range rl.decl.Params {
		if _, ok := r.params[p.Name]; ok {
			r.errf(rl.decl, "parameter %q is written twice in rule %q", p.Name, rl.decl.Name)
			continue
		}
		// 引数の番号は、ブロックの項目の番号と重ならないように、負の数で持つ（-2 から）
		r.params[p.Name] = -2 - int32(len(rl.params))
		rl.params = append(rl.params, vItem{name: p.Name, kind: vKindOf[p.Type.Kind], unit: p.Type.Unit, parent: -1})
	}
	for _, it := range rl.decl.Items {
		switch it := it.(type) {
		case *syntax.RuleBody:
			if rl.body != nil {
				r.errf(it, "rule %q has more than one expression. join them with and or or", rl.decl.Name)
				continue
			}
			rl.body = r.expr(it, it.Expr)
		case *syntax.Requires:
			rl.req = append(rl.req, r.expr(it, it.Call))
		case *syntax.ValueExample:
			if len(it.Values) != len(rl.params) {
				r.errf(it, "rule %q takes %d parameter(s), but the example has %d value(s)", rl.decl.Name, len(rl.params), len(it.Values))
			}
		}
	}
	r.params = nil
}

// 項を読む。名前を番号に直す。
func (r *vResolver) operand(at syntax.Item, o *syntax.Operand) vOperand {
	out := vOperand{item: -1, count: o.Count, lit: o.Lit, str: o.Str, terms: o.Terms}
	if o.Arith != nil {
		// 端数の扱いを書いた割り算は、op を 'f'（floor）、'c'（ceil）、'r'（round）にし、l に割り算を持つ
		out.arith = &vArith{op: o.Arith.Op[0], l: r.operand(at, o.Arith.L)}
		if o.Arith.R != nil {
			out.arith.r = r.operand(at, o.Arith.R)
		} else {
			out.arith.r = vOperand{item: -1}
		}
		return out
	}
	if len(o.Path) == 0 {
		return out
	}
	name := strings.Join(o.Path, ".")
	if r.params != nil && len(o.Path) == 1 {
		if id, ok := r.params[name]; ok {
			out.item = id
			return out
		}
	}
	id, ok := r.lookup(name, itemNames)
	if !ok && !o.Count && len(o.Terms) == 0 {
		if st, isState := r.findStateRef(at, o.Path); isState {
			if !r.inAssume && !r.inAfterIs {
				r.errf(at, "%q is a state. a state can be written only in assume and in the conditions of after rows. a values row decides a branch from values; branch on the state in the behavior layer", name)
			} else if r.inAssume && r.top != nil {
				// state と項目の関係は、ブロックに属さない。どのブロックの経路でも、その state を読めば効く
				r.errf(at, "an assume with state %q must be written at the top level, not inside values %q. it holds on every path that reads the state", name, r.b.decl.Name)
			}
			// エラーのときも項目にする（比べる式の残りを、項目の比較として読み、続くエラーを出さない）
			out.item = r.stateItem(st, name)
			return out
		}
	}
	if !ok && o.Count {
		if ref, text, good := r.m.relCollectionOf(name); good {
			id, ok = r.collItem(name, ref, text), true
		}
	}
	if !ok {
		if _, set, one := r.m.setGivens(o.Path[0]); set && !one {
			r.errf(at, "%q is a set of records in one operation and something else in another. values cannot yet use one name for sets of two kinds of records, or for a set and a single record, so give the given of [*] a name used for one set only", o.Path[0])
		}
	}
	if !ok && len(o.Path) >= 2 {
		// given の名前を前に付けた項目（「統合先.会員番号」）。前に付けた名前は、短いものから試す（「キー.端末.端末番号」は、
		// 「キー」の項目「端末.端末番号」が無ければ、「キー.端末」の項目「端末番号」）。どの given かは、経路で決める
		for k := 1; k < len(o.Path) && !ok; k++ {
			if base, found := r.lookup(strings.Join(o.Path[k:], "."), itemNames); found {
				path := strings.Join(o.Path[:k], ".")
				if _, _, isColl := r.m.relCollectionOf(path); isColl && r.b.items[base].unique != nil {
					// 集合の中のレコードのあいだで違う値にすることは、まだ解けない
					r.errf(at, "%q reads a unique item of each record of %q. this is not supported yet", name, path)
					return out
				}
				if q, good := r.collChild(path, base); good {
					id, ok = q, true
					continue
				}
				// 集合のレコードごとに、先の関連端をたどる形（「対象.商品.在庫数」）。1件の値にすると、全部のレコードが同じ値になる
				if set, each := r.m.setPrefix(o.Path[:k]); each {
					q, why := r.hopChild(o.Path[:k], base)
					if why != "" {
						r.errf(at, "%q follows a reference from each record of the set %q. values cannot read this yet: %s. put the value on the records of the set, or read it from a given of one record", name, set, why)
						return out
					}
					id, ok = q, true
					continue
				}
				qual := strings.Join(o.Path[:k], ".")
				if _, moved := r.m.movedRefs()[qual]; moved && len(r.m.relGivenNames(qual)) > 0 {
					r.errf(at, "%q reads a reference that move changes, and a given is decided by the same reference (%s). write the given name before the item", name, strings.Join(r.m.relGivenNames(qual), ", "))
					return out
				}
				if k > 1 {
					switch names := r.m.relGivenNames(qual); len(names) {
					case 0:
					case 1:
						qual = names[0]
					default:
						r.errf(at, "%q is named differently by the givens of the triggers (%s). write the given name before the item", qual, strings.Join(names, ", "))
					}
				}
				if q, good := r.qualItem(at, base, qual); good {
					id, ok = q, true
				} else {
					return out
				}
			}
		}
	}
	if !ok {
		if strings.ContainsAny(name, "+-*/%") {
			// 記号の前後に空白が無いと、式の全体が1つの名前になる
			r.errf(at, "item %q is not declared %s. a calculation needs spaces around + - * / %%%s", name, r.whereLooked(), nearName(name, r.known(itemNames)))
			return out
		}
		r.errf(at, "item %q is not declared %s%s", name, r.whereLooked(), nearName(name, r.known(itemNames)))
		// 項目の無い件数は残さない。件数の比べ方の文は、項目を引く
		out.count = false
		return out
	}
	if o.Count && r.b.items[id].decl.Type.Kind != "many" {
		r.errf(at, "count is written before a many item. %q is not a many", name)
	}
	out.item = id
	return out
}

// given の名前を前に付けた項目の番号。無ければ足す。名前を付けない項目のデータソースは entity でなければならない。
// 一覧の中の項目なら、一覧にも同じ名前を付けた項目を足し、その中の項目にする。一覧なら、中の項目にも足す（count と any、all で読む）。
func (r *vResolver) qualItem(at syntax.Item, base int32, qual string) (int32, bool) {
	sh := r.b.vShared
	it := &sh.items[base]
	root := it
	for root.parent >= 0 {
		root = &sh.items[root.parent]
	}
	if root.src != srcEntity || it.aux > 0 || it.bound {
		r.errf(at, "%q is written before item %q. a given name is written only before an item of an entity (of system.entity)", qual, it.name)
		return 0, false
	}
	if it.qual != "" {
		r.errf(at, "item %q already has a given name %q", it.name, it.qual)
		return 0, false
	}
	return sh.addQual(base, qual), true
}

func (sh *vShared) addQual(base int32, qual string) int32 {
	key := qualKey{base, qual}
	if id, ok := sh.qualOf[key]; ok {
		return id
	}
	if sh.qualOf == nil {
		sh.qualOf = map[qualKey]int32{}
	}
	parent := sh.items[base].parent
	if parent >= 0 {
		parent = sh.addQual(parent, qual)
		// 一覧に足したときに、中の項目にも足してある
		if id, ok := sh.qualOf[key]; ok {
			return id
		}
	}
	it := sh.items[base]
	it.name = qual + "." + it.name
	it.parent = parent
	it.base = base
	it.qual = qual
	id := int32(len(sh.items))
	sh.items = append(sh.items, it)
	sh.qualOf[key] = id
	if it.decl != nil && it.decl.Type != nil && it.decl.Type.Kind == "many" {
		for i := range sh.items {
			if sh.items[i].parent == base {
				sh.addQual(int32(i), qual)
			}
		}
	}
	return id
}

// assume は given の名前を付けずに書くので、given の名前を付けた項目（複製）にも当てる。前に付けた名前ごとに、assume の
// entity の項目を、その名前を付けた項目に置き換えたものを足す。置き換える項目は、その名前を付けた項目と同じ entity から値を取るもの。
func (vl *valueLayer) qualAssumes() {
	sh := vl.vShared
	vl.collAssumes()
	if len(sh.qualOf) == 0 {
		return
	}
	refsOf := map[string]map[[2]string]bool{}
	for k, id := range sh.qualOf {
		if refsOf[k.qual] == nil {
			refsOf[k.qual] = map[[2]string]bool{}
		}
		for _, r := range sh.rootOf(id).srcRefs {
			refsOf[k.qual][r] = true
		}
	}
	quals := sortedKeys(refsOf)
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		n := len(b.assumes)
		for _, a := range b.assumes[:n] {
			for _, q := range quals {
				changed := false
				c := mapExpr(a, func(o vOperand) vOperand {
					if o.item < 0 || sh.items[o.item].qual != "" || sh.items[o.item].coll != "" {
						return o
					}
					root := sh.rootOf(o.item)
					if root.src != srcEntity || root.bound {
						return o
					}
					for _, r := range root.srcRefs {
						if refsOf[q][r] {
							o.item = sh.addQual(o.item, q)
							changed = true
							break
						}
					}
					return o
				})
				if changed {
					b.assumes = append(b.assumes, c)
					if at, ok := sh.assumeAt[a]; ok {
						sh.assumeAt[c] = at
					}
				}
			}
		}
	}
}

// given の名前を付けた項目が、名前を付けない項目と同じレコードの値になるものを、名前を付けない項目に置き換える。
// どのトリガーでも、その名前の given が、その entity のただ1つの given なら、同じレコードの値である（名前を付けない項目は、
// その entity の given が1つの経路で、その given のレコードの値）。同じ entity の given が2つ以上あるトリガーに出る名前は、
// 置き換えず、別の値として解く。置き換える前に、行と after に書いた複製を quals に残す（経路の given と照らすため）。
func (m *Model) aliasQuals() {
	vl := m.vals
	sh := vl.vShared
	m.labelColls()
	if len(sh.qualOf) == 0 {
		return
	}
	for _, b := range vl.blocks {
		for _, pi := range b.points {
			pt := vl.points[pi]
			for i := range pt.rows {
				pt.rows[i].quals = qualIDs(sh, exprItems(pt.rows[i].expr, nil))
			}
		}
		for _, a := range b.afters {
			var items []int32
			for _, t := range a.tos {
				items = operandItems(t.val, append(items, t.item))
			}
			for _, x := range a.iss {
				items = exprItems(x.expr, operandItems(x.val, append(items, x.item)))
			}
			a.quals = qualIDs(sh, items)
		}
	}
	multi := m.multiGivens()
	m.scopeQualAssumes()
	defer m.labelQuals()
	alias := map[int32]int32{}
	for k, id := range sh.qualOf {
		// 付け替える関連端をたどる名前は、位置で指す先が変わるので、名前が1つでも置き換えない
		keep := strings.Contains(k.qual, ".") && m.pathMayMove(k.qual)
		for _, r := range sh.rootOf(id).srcRefs {
			if m.sectionAlias[id] {
				break
			}
			if sys := m.Systems[r[0]]; sys != nil && sys.Entities[r[1]] != nil && multi[sys.Entities[r[1]]][k.qual] {
				keep = true
			}
		}
		if !keep {
			alias[id] = k.base
			if sh.aliased == nil {
				sh.aliased = map[int32]bool{}
			}
			sh.aliased[id] = true
		}
	}
	if len(alias) == 0 {
		return
	}
	f := func(o vOperand) vOperand {
		if to, ok := alias[o.item]; ok && o.item >= 0 {
			o.item = to
		}
		return o
	}
	ex := func(x *vExpr) *vExpr { return mapExpr(x, f) }
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		for i, a := range b.assumes {
			c := ex(a)
			if at, ok := sh.assumeAt[a]; ok {
				sh.assumeAt[c] = at
			}
			b.assumes[i] = c
		}
		for _, a := range b.afters {
			for i := range a.tos {
				a.tos[i].item = f(vOperand{item: a.tos[i].item}).item
				a.tos[i].val = mapOperand(a.tos[i].val, f)
			}
			for i := range a.iss {
				a.iss[i].item = f(vOperand{item: a.iss[i].item}).item
				a.iss[i].val = mapOperand(a.iss[i].val, f)
				a.iss[i].expr = ex(a.iss[i].expr)
			}
		}
	}
	for _, pt := range vl.points {
		for i := range pt.rows {
			pt.rows[i].expr = ex(pt.rows[i].expr)
		}
	}
}

// unique を書いた項目の、同じトリガーの2つの given の値は別である、という assume を足す。トリガーをまたぐ2つの given は、
// 同じレコードかもしれないので、足さない。名前を付けない項目に置き換えた名前（aliasQuals）は、2件にならないので、足さない。
func (m *Model) uniqueAssumes() {
	vl := m.vals
	sh := vl.vShared
	if len(sh.qualOf) == 0 {
		return
	}
	var bases []int32
	for i := range sh.items {
		if sh.items[i].unique != nil && sh.items[i].qual == "" {
			bases = append(bases, int32(i))
		}
	}
	done := map[[2]int32]bool{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			var gs []*syntax.Given
			for _, it := range m.entryBody(sys.Entries[ename]) {
				if g, ok := it.(*syntax.Given); ok {
					gs = append(gs, g)
				}
			}
			for _, base := range bases {
				for i, g1 := range gs {
					e1, _ := m.givenEntity(g1, scope{sys: sys})
					if e1 == nil || !slices.ContainsFunc(sh.items[base].srcRefs, func(r [2]string) bool { return r[0] == sname && sys.Entities[r[1]] == e1 }) {
						continue
					}
					for _, g2 := range gs[i+1:] {
						e2, _ := m.givenEntity(g2, scope{sys: sys})
						a, ok1 := sh.qualOf[qualKey{base, g1.Name}]
						b, ok2 := sh.qualOf[qualKey{base, g2.Name}]
						if e2 != e1 || !ok1 || !ok2 || sh.aliased[a] || sh.aliased[b] || done[[2]int32{a, b}] || done[[2]int32{b, a}] {
							continue
						}
						done[[2]int32{a, b}] = true
						c := &vExpr{kind: exCompare, op: "is not", l: vOperand{item: a}, r: vOperand{item: b}}
						if sh.uniqueExpr == nil {
							sh.uniqueExpr = map[*vExpr][2]int32{}
						}
						sh.uniqueExpr[c] = [2]int32{min(a, b), max(a, b)}
						vl.top.assumes = append(vl.top.assumes, c)
						if sh.assumeAt == nil {
							sh.assumeAt = map[*vExpr]syntax.Item{}
						}
						sh.assumeAt[c] = sh.items[base].unique
					}
				}
			}
		}
	}
}

// 同じ entity の given が2つ以上あるトリガーに出る、given の名前（entity ごと）
func (m *Model) multiGivens() map[*syntax.Entity]map[string]bool {
	multi := map[*syntax.Entity]map[string]bool{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			byEnt := map[*syntax.Entity][]string{}
			for _, v := range m.valueRelGivens(m.entryBody(sys.Entries[ename]), scope{sys: sys}) {
				byEnt[v.ent] = append(byEnt[v.ent], v.name)
			}
			for _, it := range m.entryBody(sys.Entries[ename]) {
				if g, ok := it.(*syntax.Given); ok {
					if ent, _ := m.givenEntity(g, scope{sys: sys}); ent != nil {
						byEnt[ent] = append(byEnt[ent], g.Name)
					}
				}
			}
			// 同じ entity の given があるところで、別の名前を付けて作るレコードは、その given とは別のレコードになりうる。
			// 名前を付けない項目にまとめると、given のレコードの値として扱う（given が存在しない経路で、書いた値が消える）
			sc := scope{sys: sys}
			walkLowerItems(m.entryBody(sys.Entries[ename]), func(it syntax.Item) {
				c, ok := it.(*syntax.Create)
				if !ok || len(c.Type) == 0 || c.Mult == "*" {
					return
				}
				if ent, _ := m.entityQuiet(c.Type, sc); ent != nil && len(byEnt[ent]) > 0 && !slices.Contains(byEnt[ent], c.Name) {
					if multi[ent] == nil {
						multi[ent] = map[string]bool{}
					}
					multi[ent][c.Name] = true
				}
			})
			// delete するレコードの先の値は、同じ entity の given の値と別に持つ
			for _, h := range m.hopRecs[sys.Entries[ename]] {
				if len(byEnt[h.ent]) > 0 && !slices.Contains(byEnt[h.ent], h.path) {
					byEnt[h.ent] = append(byEnt[h.ent], h.path)
				}
			}
			for ent, names := range byEnt {
				if len(names) < 2 {
					continue
				}
				if multi[ent] == nil {
					multi[ent] = map[string]bool{}
				}
				for _, n := range names {
					multi[ent][n] = true
				}
			}
		}
	}
	return multi
}

// 置き換えなかった、given の名前を付けた項目の名前を、文書に出す名前にする。節の値の層（withSection）は、節のトリガーだけで決める。
func (m *Model) labelQuals() {
	sh := m.vals.vShared
	names := m.qualNames(m.sectionTriggers)
	for _, id := range sh.qualOf {
		it := &sh.items[id]
		if it.written == "" {
			it.written = it.name
		}
		it.name = names[id]
	}
	// 名前を付けない項目のうち、集合の中の1件の given の呼び方があるもの
	quals := map[int32]bool{}
	for _, id := range sh.qualOf {
		quals[id] = true
	}
	for id, n := range names {
		it := &sh.items[id]
		if quals[id] || n == it.name {
			continue
		}
		if it.written == "" {
			it.written = it.name
		}
		it.prior = strings.TrimSuffix(n, it.name) + "前の" + it.name
		it.name = n
	}
	// 事後条件の文で、呼び出しの前の値を言う名前。「「統合元の会員」の前の会員番号」
	for k, id := range sh.qualOf {
		it := &sh.items[id]
		if it.name == it.written {
			it.prior = "前の" + it.name
			continue
		}
		i := len(it.name) - len(sh.items[k.base].name)
		it.prior = it.name[:i] + "前の" + it.name[i:]
	}
}

// 検査の文は furumospec を書く側が読むので、仕様書の名前（「「統合先の会員」のポイント」）でなく、書いた名前（統合先.ポイント）で言う。
// check の間だけ、項目の名前を書いた名前に戻す。
func (m *Model) withWrittenNames(check func()) {
	labels := map[int]string{}
	if m.vals != nil {
		for i := range m.vals.items {
			if it := &m.vals.items[i]; it.written != "" && it.written != it.name {
				labels[i] = it.name
				it.name = it.written
			}
		}
	}
	check()
	if len(labels) == 0 {
		return
	}
	for i, name := range labels {
		m.vals.items[i].name = name
	}
	// テストケースの文は項目の名前を含むので、検査が持っておいた結果は使わない
	m.casesCache = nil
}

// 置き換えなかった、given の名前を付けた項目の、文書に出す名前。「「given の説明」の項目の名前」。説明は、triggers（nil なら全部の
// トリガー。鍵は triggerName）のうち、同じ entity の given が2つ以上あるトリガーの、その名前の given の説明。
// トリガーによって説明が違うか、ほかの項目と同じ名前になれば、書いた名前。
func (m *Model) qualNames(triggers map[string]bool) map[int32]string {
	sh := m.vals.vShared
	multi := m.multiGivens()
	desc := map[qualKey]map[string]bool{}
	// 集合の中の1件の given ごとの呼び方（鍵は、名前を付けない項目と given の名前）
	member := map[qualKey]map[string]bool{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			if triggers != nil && !triggers[triggerName([]string{sname, ename})] {
				continue
			}
			// このトリガーの、entity ごとの given の数
			count := map[*syntax.Entity]int{}
			for _, v := range m.valueRelGivens(m.entryBody(sys.Entries[ename]), scope{sys: sys}) {
				count[v.ent]++
			}
			for _, it := range m.entryBody(sys.Entries[ename]) {
				if g, ok := it.(*syntax.Given); ok {
					if ent, _ := m.givenEntity(g, scope{sys: sys}); ent != nil {
						count[ent]++
					}
				}
			}
			// 名前を付けていない関係は、「（もとの given の説明）の（references の名前）」
			for _, v := range m.valueRelGivens(m.entryBody(sys.Entries[ename]), scope{sys: sys}) {
				for k, id := range sh.qualOf {
					if k.qual == v.name && !sh.aliased[id] && v.base.Text != "" {
						if desc[k] == nil {
							desc[k] = map[string]bool{}
						}
						desc[k]["「"+v.base.Text+"」の"+strings.Join(v.ends, "の")] = true
					}
				}
			}
			// create で作るレコードは、書いた説明で呼ぶ
			walkLowerItems(m.entryBody(sys.Entries[ename]), func(it syntax.Item) {
				c, ok := it.(*syntax.Create)
				if !ok || c.Text == "" || c.Mult == "*" {
					return
				}
				for k, id := range sh.qualOf {
					if k.qual == c.Name && !sh.aliased[id] {
						if desc[k] == nil {
							desc[k] = map[string]bool{}
						}
						desc[k]["「"+c.Text+"」"] = true
					}
				}
			})
			// delete するレコードの先の値は、「（given の名前か説明）」の（references の名前）
			for _, h := range m.hopRecs[sys.Entries[ename]] {
				for k, id := range sh.qualOf {
					if k.qual == h.path && !sh.aliased[id] {
						text := h.given.Text
						if text == "" {
							text = h.given.Name
						}
						if desc[k] == nil {
							desc[k] = map[string]bool{}
						}
						desc[k]["「"+text+"」の"+strings.ReplaceAll(h.hop, ".", "の")] = true
					}
				}
			}
			members := collMembers(m.entryBody(sys.Entries[ename]))
			for _, it := range m.entryBody(sys.Entries[ename]) {
				g, ok := it.(*syntax.Given)
				if !ok {
					continue
				}
				phrase := m.givenPhrase(m.entryBody(sys.Entries[ename]), g, 0)
				if phrase == "" {
					continue
				}
				ent, _ := m.givenEntity(g, scope{sys: sys})
				if ent == nil || !multi[ent][g.Name] || count[ent] < 2 {
					continue
				}
				// 集合に足す（入っている）1件の値は、名前を付けた項目が無ければ、名前を付けない項目で持つ
				for ck := range sh.collChildOf {
					parent, ok := sh.collOf[ck.qual]
					if !ok || parent < 0 || !members[g.Name] {
						continue
					}
					if q, ok := sh.qualOf[qualKey{ck.base, g.Name}]; ok && !sh.aliased[q] {
						continue
					}
					for _, r := range sh.rootOf(ck.base).srcRefs {
						if r[0] == sname && sys.Entities[r[1]] == ent {
							k := qualKey{ck.base, g.Name}
							if member[k] == nil {
								member[k] = map[string]bool{}
							}
							member[k][phrase] = true
						}
					}
				}
				for k, id := range sh.qualOf {
					if k.qual != g.Name || sh.aliased[id] {
						continue
					}
					for _, r := range sh.rootOf(id).srcRefs {
						if r[0] == sname && sys.Entities[r[1]] == ent {
							if desc[k] == nil {
								desc[k] = map[string]bool{}
							}
							desc[k][phrase] = true
						}
					}
				}
			}
		}
	}
	// 2つ以上の項目が同じ名前になると、どの given の値か読めないので、書いた名前のままにする
	out := map[int32]string{}
	label := map[int32]string{}
	same := map[string]int{}
	for k, id := range sh.qualOf {
		it := &sh.items[id]
		out[id] = it.written
		if it.written == "" {
			out[id] = it.name
		}
		if ds := desc[k]; len(ds) == 1 {
			label[id] = sortedKeys(ds)[0] + "の" + sh.items[k.base].name
			same[label[id]]++
		}
	}
	// 名前を付けない項目は、呼び方が1つに決まるときだけ呼び直す
	phrases := map[int32]map[string]bool{}
	for k, ds := range member {
		if phrases[k.base] == nil {
			phrases[k.base] = map[string]bool{}
		}
		for d := range ds {
			phrases[k.base][d] = true
		}
	}
	for id, ds := range phrases {
		if len(ds) == 1 {
			label[id] = sortedKeys(ds)[0] + "の" + sh.items[id].name
			same[label[id]]++
		}
	}
	for id, l := range label {
		if same[l] == 1 {
			out[id] = l
		}
	}
	return out
}

func qualIDs(sh *vShared, items []int32) []int32 {
	var out []int32
	for _, id := range items {
		if sh.items[id].qual != "" && !containsInt32(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// 置き換えなかった given の名前を付けた項目の、名前を付けない項目と等しいことの葉。一覧と、一覧の中の項目は作らない
// （一覧の中の項目は any と all でしか比べられない）。並行でない処理から、compileValues の最後に呼ぶ。
func (vl *valueLayer) eqNodes() {
	sh := vl.vShared
	for _, id := range sh.collOf {
		if sh.sizeNode == nil {
			sh.sizeNode = map[sizeKey]*fNode{}
		}
		c := &compiler{b: vl.top}
		for size, op := range map[int8]string{-1: "<=", 1: ">"} {
			// delta は、呼び出しより前の add と remove の分
			for delta := int8(-maxChanges); delta <= maxChanges+1; delta++ {
				if delta < 0 && (size < 0 || delta < -1) {
					continue
				}
				e := &vExpr{kind: exCompare, op: op, l: vOperand{item: id, count: true}, r: vOperand{item: -1, lit: strconv.Itoa(int(delta))}}
				sh.sizeNode[sizeKey{id, size, delta}] = c.node(e)
			}
		}
	}
	// 同じレコードと読む経路で使う、given の名前を付けた2件の項目が等しいことの葉。目印の葉を足し、withAssumes が、
	// その2件の unique の行を当てないようにする
	for k, a := range sh.qualOf {
		for l, b := range sh.qualOf {
			if k.base != l.base || a >= b || sh.aliased[a] || sh.aliased[b] || sh.items[a].parent >= 0 || sh.items[a].kind == vMany {
				continue
			}
			f := vl.itemEq(a, b, 0)
			if f == nil {
				continue
			}
			if sh.samePair == nil {
				sh.samePair = map[[2]int32]*fNode{}
			}
			sh.samePair[[2]int32{a, b}] = fAndOf(leaf(lit{kind: lOpaque, key: opaqueKey{kind: opaqueSame, a: a, b: b}, pos: true}), f)
		}
	}
	for k, id := range sh.qualOf {
		it := &sh.items[id]
		if sh.aliased[id] || it.parent >= 0 {
			continue
		}
		var f *fNode
		if it.kind == vMany {
			// 件数が等しく、件数までの要素ごとに、中の項目が等しい
			cx, cy := vref{item: id, count: true}, vref{item: k.base, count: true}
			parts := []*fNode{leaf(lit{kind: lDiff, x: cx, y: cy}), leaf(lit{kind: lDiff, x: cy, y: cx})}
			top := int16(maxCopies)
			if it.high != nil && it.high.item < 0 && len(it.high.terms) == 0 {
				var n int
				if _, err := fmt.Sscan(it.high.lit, &n); err == nil && n < int(top) {
					top = int16(n)
				}
			}
			for ci := range sh.items {
				ch := &sh.items[ci]
				if ch.parent != id {
					continue
				}
				if ch.kind == vText {
					// 文字列の理論は、要素を分けずに項目の単位で解く（一覧の中の文字列は、any と all で比べられない）。
					// 等しいことも、項目の単位で1つ足す
					parts = append(parts, vl.itemEq(int32(ci), ch.base, 0))
					continue
				}
				for cp := int16(1); cp <= top; cp++ {
					e := vl.itemEq(int32(ci), ch.base, cp)
					if e == nil {
						continue
					}
					// 件数が cp より少なければ（件数 - 0 <= cp - 1）、その要素は無い
					parts = append(parts, fOrOf(leaf(lit{kind: lDiff, x: cx, y: zeroRef, c: int64(cp) - 1}), e))
				}
			}
			f = fAndOf(parts...)
		} else {
			f = vl.itemEq(id, k.base, 0)
		}
		if f == nil {
			continue
		}
		if sh.eqNode == nil {
			sh.eqNode = map[int32]*fNode{}
		}
		sh.eqNode[id] = f
	}
}

// 項目 a と b（同じ型。一覧の中の項目なら、要素の番号 cp）が等しいことの葉。文字列は cp を読まない。一覧は nil。
func (vl *valueLayer) itemEq(a, b int32, cp int16) *fNode {
	return vl.itemEqAt(a, b, cp, cp)
}

// itemEq で、a と b の要素の番号が違うもの。
func (vl *valueLayer) itemEqAt(a, b int32, ca, cb int16) *fNode {
	it := &vl.items[a]
	x, y := vref{item: a, copy: ca}, vref{item: b, copy: cb}
	switch it.kind {
	case vEnum:
		var parts []*fNode
		for v := range it.enum {
			ex := leaf(lit{kind: lEnum, x: x, set: 1 << uint(v)})
			ey := leaf(lit{kind: lEnum, x: y, set: 1 << uint(v)})
			parts = append(parts, fOrOf(negNode(ex, vl.all), ey), fOrOf(negNode(ey, vl.all), ex))
		}
		return fAndOf(parts...)
	case vText:
		c := &compiler{b: vl.top}
		return c.textCompare("is", vOperand{item: a}, vOperand{item: b})
	case vMany:
		return nil
	}
	return fAndOf(leaf(lit{kind: lDiff, x: x, y: y}), leaf(lit{kind: lDiff, x: y, y: x}))
}

// 一覧の中の項目なら、その一覧。ほかは項目そのもの。
func (sh *vShared) rootOf(id int32) *vItem {
	it := &sh.items[id]
	for it.parent >= 0 {
		it = &sh.items[it.parent]
	}
	return it
}

// 式の複製。項は f で置き換える。
func mapExpr(x *vExpr, f func(vOperand) vOperand) *vExpr {
	if x == nil {
		return nil
	}
	c := *x
	c.a, c.b = mapExpr(x.a, f), mapExpr(x.b, f)
	// 項は、式の種類ごとに使う欄だけを置き換える（使わない欄の番号は0のまま。useWalk.expr と同じ）
	switch x.kind {
	case exCompare:
		c.l, c.r = mapOperand(x.l, f), mapOperand(x.r, f)
	case exEnum, exMatches, exIn:
		c.l = mapOperand(x.l, f)
	case exRule:
		c.args = make([]vOperand, len(x.args))
		for i, a := range x.args {
			c.args[i] = mapOperand(a, f)
		}
	}
	return &c
}

func mapOperand(o vOperand, f func(vOperand) vOperand) vOperand {
	if o.arith != nil {
		a := *o.arith
		a.l, a.r = mapOperand(a.l, f), mapOperand(a.r, f)
		o.arith = &a
		return o
	}
	return f(o)
}

// 条件の式を、番号で項目を指す木に直す。
func (r *vResolver) expr(at syntax.Item, e syntax.Expr) *vExpr {
	switch e := e.(type) {
	case *syntax.Binary:
		k := map[string]vExprKind{"and": exAnd, "or": exOr, "implies": exImplies}[e.Kind]
		return &vExpr{kind: k, a: r.expr(at, e.Left), b: r.expr(at, e.Right)}
	case *syntax.NotExpr:
		return &vExpr{kind: exNot, a: r.expr(at, e.X)}
	case *syntax.IsNull:
		return r.existCond(at, e)
	case *syntax.Compare:
		if (e.Op == "is" || e.Op == "is not") && e.Quant == "" && e.Values == nil && e.Left != nil && e.Right != nil &&
			len(e.Right.Path) == 1 && r.m.givenReference(e.Left.Path) != nil && len(r.m.namedEntities(e.Right.Path[0])) > 0 {
			return r.relCondExpr(at, e.Left.Path, e.Right.Path[0], e.Op == "is not")
		}
		l := r.operand(at, e.Left)
		if e.Values != nil {
			return r.quantEnum(r.enumIs(at, l, e.Values, e.Op == "is not"), e.Quant)
		}
		// 右辺が、左辺の列挙の値の名前なら、列挙の比較
		if li := r.itemOf(l); li != nil && li.kind == vEnum && len(e.Right.Path) == 1 && !e.Right.Count {
			if e.Op == "is" || e.Op == "is not" {
				return r.quantEnum(r.enumIs(at, l, e.Right.Path, e.Op == "is not"), e.Quant)
			}
			if !li.ordered {
				r.errf(at, "%q is an enumeration without order. compare it with is or is not. to compare with < or >, join its values with <", li.name)
				return &vExpr{kind: exCompare}
			}
			v := indexOf(li.enum, e.Right.Path[0])
			if v < 0 {
				r.errf(at, "%q is not a value of %q%s", e.Right.Path[0], li.name, nearName(e.Right.Path[0], li.enum))
			}
			return &vExpr{kind: exCompare, op: e.Op, quant: e.Quant, l: l, r: vOperand{item: -1, lit: fmt.Sprint(v)}}
		}
		return &vExpr{kind: exCompare, op: e.Op, quant: e.Quant, l: l, r: r.operand(at, e.Right)}
	case *syntax.Matches:
		return &vExpr{kind: exMatches, l: r.operand(at, e.Item), pattern: e.Pattern}
	case *syntax.InRange:
		id, ok := r.lookup(e.Range, rangeNames)
		if !ok {
			r.errf(at, "range %q is not declared %s%s", e.Range, r.whereLooked(), nearName(e.Range, r.known(rangeNames)))
			id = -1
		}
		return &vExpr{kind: exIn, l: r.operand(at, e.Item), rng: id, not: e.Not}
	case *syntax.RuleCall:
		id, ok := r.lookup(e.Name, ruleNames)
		if !ok {
			r.errf(at, "rule %q is not declared %s%s", e.Name, r.whereLooked(), nearName(e.Name, r.known(ruleNames)))
			id = -1
		}
		x := &vExpr{kind: exRule, rule: id}
		for _, a := range e.Args {
			x.args = append(x.args, r.operand(at, a))
		}
		if id >= 0 && len(r.b.rules[id].decl.Params) != len(x.args) {
			r.errf(at, "rule %q takes %d parameter(s), but %d are passed", e.Name, len(r.b.rules[id].decl.Params), len(x.args))
			return x
		}
		if id >= 0 {
			// 引数の型。違う型の項目を渡すと、rule の中身の誤りのように読めるエラーになるので、ここで言う
			for i, p := range r.b.rules[id].decl.Params {
				pk, pu := vKindOf[p.Type.Kind], p.Type.Unit
				a := x.args[i]
				if it := r.itemOf(a); it != nil && !a.count && (it.kind != pk || it.unit != pu) {
					r.errf(at, "rule %q takes %s as %q, but %q is %s", e.Name, kindName(pk, pu), p.Name, it.name, kindName(it.kind, it.unit))
				} else if a.str != nil && pk != vText {
					r.errf(at, "rule %q takes %s as %q, but %q is a string", e.Name, kindName(pk, pu), p.Name, *a.str)
				}
			}
		}
		return x
	}
	return &vExpr{kind: exAnd}
}

// いままでに書いたエラーの数（警告を除く）。値の層で、書き誤った式の残りを読まないために数える。
func (m *Model) errCount() int {
	n := 0
	for _, d := range m.diags {
		if !d.Note {
			n++
		}
	}
	return n
}

// 名前が見つからないときの、探した場所。
func (r *vResolver) whereLooked() string {
	if r.top == nil {
		return "at the top level"
	}
	return fmt.Sprintf("in values %q or at the top level", r.b.decl.Name)
}

func (r *vResolver) itemOf(o vOperand) *vItem {
	if o.item >= 0 && int(o.item) < len(r.b.items) {
		return &r.b.items[o.item]
	}
	return nil
}

// any と all を前に付けた列挙の比較。is not は補集合にして、1つの exEnum にする。
func (r *vResolver) quantEnum(x *vExpr, quant string) *vExpr {
	if quant == "" {
		return x
	}
	if x.kind == exNot {
		y := *x.a
		if li := r.itemOf(y.l); li != nil {
			y.set = (uint64(1)<<uint(len(li.enum)) - 1) &^ y.set
		}
		x = &y
	}
	x.quant = quant
	return x
}

func (r *vResolver) enumIs(at syntax.Item, l vOperand, values []string, not bool) *vExpr {
	li := r.itemOf(l)
	if li == nil {
		return &vExpr{kind: exEnum}
	}
	if li.kind != vEnum {
		r.errf(at, "%q is not an enumeration, so its values cannot be joined by \"|\"", li.name)
		return &vExpr{kind: exEnum}
	}
	var set uint64
	for _, v := range values {
		i := indexOf(li.enum, v)
		if i < 0 {
			if li.src == srcState {
				r.errf(at, "%s", stateValueErr(li, v))
				continue
			}
			r.errf(at, "%q is not a value of %q%s", v, li.name, nearName(v, li.enum))
			continue
		}
		set |= 1 << uint(i)
	}
	if li.src == srcState && not {
		// state の is not は、ほかの state の値の集合にする（隠れた値を含めない。valstate.go）
		all := uint64(1)<<uint(len(li.enum)-1) - 1
		return &vExpr{kind: exEnum, l: l, set: all &^ set}
	}
	x := &vExpr{kind: exEnum, l: l, set: set}
	if not {
		return &vExpr{kind: exNot, a: x}
	}
	return x
}

// 条件の行を、分岐点に足す。
func (r *vResolver) addRow(row *syntax.ValueRow) {
	pi := r.point(row, row.Branch)
	if pi < 0 {
		return
	}
	pt := r.m.vals.points[pi]
	d := int32(indexOf(pt.dests, row.Dest))
	if d < 0 {
		r.errf(row, "%q is not a destination of %q%s", row.Dest, pt.label, nearName(row.Dest, pt.dests))
		return
	}
	if pt.decision && row.External != "" {
		r.errf(row, "decision %q is decided by values, so it cannot have an external row. write the factor as an item, or make the decision an operation of the system that knows it", pt.call[1])
		return
	}
	vr := vRow{dest: d, external: row.External, decl: row}
	if row.Expr != nil {
		n := r.m.errCount()
		vr.expr = r.expr(row, row.Expr)
		vr.bad = r.m.errCount() > n
	}
	pt.rows = append(pt.rows, vr)
}

func (r *vResolver) addPriority(pr *syntax.Priority) {
	pi := r.point(pr, pr.Call)
	if pi < 0 {
		return
	}
	pt := r.m.vals.points[pi]
	if pt.state != nil {
		r.errf(pr, "priority is written for a call. %q is a state", pt.label)
		return
	}
	if pt.prioD != nil {
		r.errf(pr, "priority for %q is written twice", pt.label)
		return
	}
	if pt.decision && pr.External != "" {
		r.errf(pr, "decision %q is decided by values, so the order of its results is written as priority %s: <result>, <result>, not external", pt.call[1], pt.label)
		return
	}
	pt.prioD, pt.prioX = pr, pr.External
	for _, d := range pr.Dests {
		i := indexOf(pt.dests, d)
		if i < 0 {
			r.errf(pr, "%q is not a destination of %q%s", d, pt.label, nearName(d, pt.dests))
			continue
		}
		pt.prio = append(pt.prio, int32(i))
	}
}

// 分岐点を引く。無ければ作る。ほかのブロックにすでにあれば、エラー。
func (r *vResolver) point(at syntax.Item, path []string) int32 {
	label := strings.Join(path, ".")
	pt, ok := r.lookupPoint(at, path)
	if !ok {
		return -1
	}
	if pi, ok := r.seen[pt.key]; ok {
		have := r.m.vals.points[pi]
		if have.block != r.bi {
			r.errf(at, "%q is also written in values %q. a branch is written in one values block only", label, r.m.vals.blocks[have.block].decl.Name)
			return -1
		}
		return pi
	}
	pt.block, pt.at, pt.label = r.bi, at, label
	pi := int32(len(r.m.vals.points))
	r.m.vals.points = append(r.m.vals.points, pt)
	r.seen[pt.key] = pi
	r.b.points = append(r.b.points, pi)
	return pi
}

// 分岐の名前（entity.state、system.entity.state、system.呼び出し）を引く。
func (r *vResolver) lookupPoint(at syntax.Item, path []string) (*vPoint, bool) {
	label := strings.Join(path, ".")
	if len(path) == 2 {
		if sys := r.m.Systems[path[0]]; sys != nil {
			if op := sys.Operations[path[1]]; op != nil {
				pt := &vPoint{key: "call\x00" + label, call: [2]string{path[0], path[1]}}
				for _, it := range op.Items {
					if o, ok := it.(*syntax.Outcome); ok {
						pt.dests = append(pt.dests, o.Name)
					}
				}
				return pt, true
			}
			if d := sys.Decisions[path[1]]; d != nil {
				pt := &vPoint{key: "call\x00" + label, call: [2]string{path[0], path[1]}, decision: true}
				for _, it := range d.Items {
					if o, ok := it.(*syntax.Outcome); ok {
						pt.dests = append(pt.dests, o.Name)
					}
				}
				return pt, true
			}
			if e := sys.Entries[path[1]]; e != nil {
				pt := &vPoint{key: "call\x00" + label, call: [2]string{path[0], path[1]}}
				r.m.collectReturns(e.Body, scope{sys: sys}, func(ret *syntax.Return) {
					if !contains(pt.dests, ret.Name) {
						pt.dests = append(pt.dests, ret.Name)
					}
				})
				return pt, true
			}
			names := append(append(sortedKeys(sys.Operations), sortedKeys(sys.Entries)...), sortedKeys(sys.Decisions)...)
			r.errf(at, "%q is not a call of system %q%s", path[1], path[0], nearName(path[1], names))
			return nil, false
		}
	}
	// entity.state か system.entity.state
	var cands []*vPoint
	var sysNames []string
	if len(path) == 3 {
		sysNames = []string{path[0]}
		path = path[1:]
	} else {
		sysNames = sortedKeys(r.m.Systems)
	}
	if len(path) != 2 {
		r.errf(at, "write the branch as entity.state, system.entity.state, or system.call. found %q", label)
		return nil, false
	}
	var entNames []string
	for _, sn := range sysNames {
		sys := r.m.Systems[sn]
		if sys == nil {
			continue
		}
		for en := range sys.Entities {
			entNames = append(entNames, en)
		}
		ent := sys.Entities[path[0]]
		if ent == nil {
			continue
		}
		st := findState(ent.Items, path[1])
		if st == nil {
			r.errf(at, "entity %q of system %q has no state %q", path[0], sn, path[1])
			return nil, false
		}
		pt := &vPoint{key: fmt.Sprintf("state\x00%p", st), state: st, sys: sn}
		for _, v := range st.Values {
			pt.dests = append(pt.dests, v.Name)
		}
		cands = append(cands, pt)
	}
	switch len(cands) {
	case 0:
		sort.Strings(entNames)
		r.errf(at, "%q is neither an entity.state nor a system.call%s", label, nearName(path[0], entNames))
		return nil, false
	case 1:
		return cands[0], true
	}
	r.errf(at, "entity %q is in more than one system. write system.%s", path[0], label)
	return nil, false
}

func (r *vResolver) resolveAfter(a *syntax.After) {
	pt, ok := r.lookupPoint(a, a.Call)
	if !ok {
		return
	}
	if pt.state != nil {
		r.errf(a, "after is written for a call. %q is a state", strings.Join(a.Call, "."))
		return
	}
	if indexOf(pt.dests, a.Result) < 0 {
		r.errf(a, "%q is not a result of %q%s", a.Result, strings.Join(a.Call, "."), nearName(a.Result, pt.dests))
	}
	va := &vAfter{decl: a, call: pt.call, result: a.Result}
	for _, it := range a.Items {
		switch it := it.(type) {
		case *syntax.AfterTo:
			n := r.m.errCount()
			x := r.operand(it, &syntax.Operand{Path: it.Item})
			v := r.operand(it, it.Value)
			if x.item >= 0 && r.m.errCount() == n {
				va.tos = append(va.tos, vAfterTo{decl: it, item: x.item, val: v})
			}
		case *syntax.AfterIs:
			n := r.m.errCount()
			x := r.operand(it, &syntax.Operand{Path: it.Item})
			v := vOperand{item: -1}
			// 項目が列挙なら、値の名前は、その列挙の値（条件の比べる式の右辺と同じ読み方）。lit に値の名前を持つ（valrowafter.go が読む）
			if xi := r.itemOf(x); xi != nil && xi.kind == vEnum && it.Value != nil && len(it.Value.Path) == 1 && !it.Value.Count {
				if indexOf(xi.enum, it.Value.Path[0]) >= 0 {
					v = vOperand{item: -1, lit: it.Value.Path[0]}
				} else {
					r.errf(it, "%q is not a value of %q%s", it.Value.Path[0], xi.name, nearName(it.Value.Path[0], xi.enum))
				}
			} else if it.Value != nil {
				v = r.operand(it, it.Value)
			}
			// 条件には state の値も書ける。経路が読んだ state の値のもとで効く（assume と同じ読み方）。結果に付く値は、分岐を決めない
			r.inAfterIs = true
			e := r.expr(it, it.Expr)
			r.inAfterIs = false
			if x.item >= 0 && r.m.errCount() == n {
				va.iss = append(va.iss, vAfterIs{decl: it, item: x.item, val: v, expr: e})
			}
		}
	}
	r.b.afters = append(r.b.afters, va)
}

func (r *vResolver) resolveOwner(o *syntax.Owner) {
	if len(o.Entity) != 2 || r.m.Systems[o.Entity[0]] == nil || r.m.Systems[o.Entity[0]].Entities[o.Entity[1]] == nil {
		r.errf(o, "%q is not an entity. write owner system.entity: call", strings.Join(o.Entity, "."))
	}
	if pt, ok := r.lookupPoint(o, o.Call); ok && pt.state != nil {
		r.errf(o, "the owner is checked by a call. %q is a state", strings.Join(o.Call, "."))
	}
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// 近い名前を添える。前の区切りを書き落とした名前か、編集距離が2以下の名前だけ。
func nearName(name string, names []string) string {
	best, bestD := "", 3
	for _, n := range names {
		if strings.HasSuffix(n, "."+name) {
			return ". did you mean: " + n
		}
		if d := editDistance(name, n); d < bestD {
			best, bestD = n, d
		}
	}
	if best == "" {
		return ""
	}
	return ". did you mean: " + best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			c := prev[j-1]
			if ra[i-1] != rb[j-1] {
				c++
			}
			cur[j] = min(c, prev[j]+1, cur[j-1]+1)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// given g の呼び方。説明があれば「説明」、関係で決めた given は「（もとの given の説明）」の（関連端の名前）。どちらも無ければ空。
func (m *Model) givenPhrase(body []syntax.Item, g *syntax.Given, depth int) string {
	if g.Text != "" {
		return "「" + g.Text + "」"
	}
	if len(g.Where) > 0 && depth <= 8 {
		if s := m.condGivenSubject(body, g, depth); s != "" {
			return s
		}
		return ""
	}
	rel := m.relGivens[g]
	if rel == nil || depth > 8 {
		return ""
	}
	// もとは、given の名前か、そこから関連端をたどった名前の並び
	segs := strings.Split(rel.base, ".")
	for _, it := range body {
		if b, ok := it.(*syntax.Given); ok && b.Name == segs[0] && b != g {
			out := m.givenPhrase(body, b, depth+1)
			if out == "" {
				return ""
			}
			for _, s := range segs[1:] {
				out += "の" + s
			}
			for _, e := range rel.ends {
				out += "の" + e.decl.Name
			}
			return out
		}
	}
	return ""
}

// 説明の無い、条件で選ぶ given の呼び名（「カートが「購入者のカート」で商品が「追加する商品」の明細」）。振る舞いの層の
// 主語（walker.subject）と同じ形。作れなければ空。
func (m *Model) condGivenSubject(body []syntax.Item, g *syntax.Given, depth int) string {
	sys, ok := m.systemOfBody(body)
	if !ok {
		return ""
	}
	ent, _ := m.givenEntity(g, scope{sys: sys})
	if ent == nil {
		return ""
	}
	// given の名前の主語
	subject := func(name string) string {
		for _, it := range body {
			if b, ok := it.(*syntax.Given); ok && b.Name == name && b != g {
				if p := m.givenPhrase(body, b, depth+1); p != "" {
					return p
				}
			}
		}
		return "「" + name + "」"
	}
	var parts []string
	for _, c := range g.Where {
		value := ""
		if m.refs[ent][c.Field] == nil {
			if given, item, dotted := strings.Cut(c.Name, "."); dotted {
				value = subject(given) + "の" + item
			} else if constant, ok := m.conditionConstText(sys.Name, ent, c.Field, c.Name); ok {
				value = constant
			} else {
				value = "「" + m.itemLabel(c.Name) + "」"
			}
		}
		if value == "" {
			value = subject(c.Name)
		}
		parts = append(parts, c.Field+"が"+value)
	}
	return strings.Join(parts, "で") + "の" + g.Type[len(g.Type)-1]
}

// 本体 body を持つ system。
func (m *Model) systemOfBody(body []syntax.Item) (*System, bool) {
	if len(body) == 0 {
		return nil, false
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, tr := range m.allTriggers() {
			if tr[0] != sname {
				continue
			}
			if b, _, _, ok := m.valueTrigger(tr); ok && len(b) > 0 && &b[0] == &body[0] {
				return sys, true
			}
		}
	}
	return nil, false
}

// 集合に足すか外すか、集合に入っているかを言う文に出る名前（given の名前を含む）。
func collMembers(body []syntax.Item) map[string]bool {
	out := map[string]bool{}
	var walk func(e syntax.Expr)
	walk = func(e syntax.Expr) {
		switch e := e.(type) {
		case *syntax.Binary:
			walk(e.Left)
			walk(e.Right)
		case *syntax.Atom:
			if e.Quant != "" && len(e.Values) > 0 && len(e.Path) > 0 {
				out[e.Path[0]] = true
				for _, v := range e.Values {
					out[v] = true
				}
			}
		}
	}
	walkItems(body, func(it syntax.Item) {
		switch it := it.(type) {
		case *syntax.SetChange:
			out[it.Item] = true
			if len(it.Target) > 0 {
				out[it.Target[0]] = true
			}
		case *syntax.When:
			walk(it.Cond)
		}
	})
	return out
}

// path の先頭が、複数のレコードの集合（[*] の given の名前か、多重度 * の関連端）で、その先にまだ名前が続くなら、集合の名前。
func (m *Model) setPrefix(path []string) (string, bool) {
	if len(path) < 2 {
		return "", false
	}
	if _, set, one := m.setGivens(path[0]); set && one {
		return path[0], true
	}
	for i := 2; i < len(path); i++ {
		coll := strings.Join(path[:i], ".")
		if _, _, ok := m.relCollectionOf(coll); ok {
			return coll, true
		}
	}
	return "", false
}
