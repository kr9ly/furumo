package model

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// 値の表の行を導く（views のときだけ）。
//
// テスト仕様書の節（ユースケースのトリガー）1つと、値のブロック1つについて、テストケースごとに、値の組の行を導く。
// 1行が、テストを1回行うときの値の組。行は、どの値を、なぜ選んだか（ねらいと、元になった条件）を持つ。
// 表の形（列の分け方、記号の書き方）は、ここでは決めない。
//
// 行の選び方:
//   - 境界: 経路の条件の、比べる式（x - y <= c）ごとに、等号の点。1つ外の点は、隣の分岐先のテストケースの等号の点になる
//   - 範囲の端: 経路が読む項目の範囲の下端と上端。untested で外した観点は出さない
//   - 境界と範囲の端は、節の中で、その条件を含む最初のテストケースにだけ出す。すでにある行が満たす点は、行を足さず、その行の元に足す
//   - 組み合わせ: 境界の行が3つ以上あるテストケースで、境界どうしの組を、決まった手順の貪欲法で覆う（最小の組は求めない）
//   - 優先順位: fail で終わるテストケースで、後ろで調べる誤りの条件も満たす値。最初に満たせたもの1つ
//   - 外の要因: external の行を持つ分岐先を通るテストケースに1行
//   - 代表値: 行が1つも無いテストケースに1行（例の値に近い値）
//   - 起きない: 経路の条件が、どの経路でも成り立たないテストケースに1行
//
// 値の組は、rank の順（動かしにくい値から）に、例の値に近い値に決める。

// 行のねらい。並びは、テストケースの中の行の順。
type vAim uint8

const (
	aimRep vAim = iota
	aimBound
	aimEnd
	aimAspect
	aimCombo
	aimPrio
	aimInvalid
	aimExternal
	aimNever
	aimEach // create [*] の件数の行。テストケースの中で、いちばん後ろ
)

var aimWords = [...]string{"代表", "境界", "範囲の端", "観点", "組み合わせ", "優先順位", "無効な値", "外の要因", "起きない", "件数"}

func (a vAim) String() string { return aimWords[a] }

// 行の元になったもの。
type vCiteKind uint8

const (
	citeAtom     vCiteKind = iota // 比べる式の等号の点
	citeEnd                       // 項目の範囲の端
	citePrio                      // 後ろで調べる誤りの条件
	citeExt                       // external の行
	citeCombo                     // 組み合わせ。atoms と levels
	citeText                      // 文字列の項目 item の、作った文字列。end が変え方
	citeAspect                    // 比べる式 atom の、日付の観点 end。item が動かした項目
	citeAfterEnd                  // 事後条件の項目 item の値が、範囲の端 end（min、max）に着く
)

// 比べる式 x - y <= c。quant が0以上なら、その一覧のどれかの要素についての式。
type vAtom struct {
	l     lit
	quant int32
	// 文が決まっている点（割り算の端数の切り替わり。「合計金額が3で割り切れる」）。空なら、比べる式の文
	text string
	// 端数の切り替わりの点: 割り算の補助の項目の番号+1。ほかは0
	div int32
}

type vCite struct {
	kind  vCiteKind
	atom  vAtom
	end   string // citeEnd: 観点の名前（min、max、none）
	item  int32  // citeEnd: 項目
	point int32  // citePrio、citeExt
	dest  int32
	// citePrio: このテストケースが誤りの分岐先を通った分岐。無ければ own.point が -1
	own    pathHit
	atoms  []vAtom // citeCombo
	levels []bool  // citeCombo: 等号の点か（偽なら、条件の内側の点）
	// citeCombo: 行の値の組で、比べる式 x - y <= c が成り立つか（等号の点でない水準の、どちらの側か）。
	// 計算のつながりの補助の項目は値の組に無いので、導くときに、つながりで求めて決める
	holds []bool
	// citeAtom: 等号の点に整数の組が無いとき、点からの差（x - y = c - shift の組。内側でいちばん近いもの）
	shift int64
}

// テストデータの行。
type vValRow struct {
	// create [*] の件数の行の、テスト条件の文。ほかは ""
	note string
	// つなげない after があって、つながずに導いた行の、表の下の文（「手順1で日数が変わる値を、…つなげていない」）
	unchained []string
	tcase     int // 節の中のテストケースの番号（入力の順）
	path      int // 代表値だけの行で、まとめた経路の番号。ほかは -1
	aim       vAim
	model     *vModel // 起きない行は nil
	reads     []int32 // 経路が読む項目（番号の順）。ほかの項目は、値を決めなくてよい
	cites     []vCite
	// 行の中身の鍵。元（cites）ごとに1つ、ねらいの語と元から作る。テストコードから、シナリオの名前と鍵の組で参照する。
	// 境界の行の重ねで、1つの行が2つの元を持つと、鍵も2つ。重ね方が変わっても、鍵は変わらない（持つ行が変わるだけ）
	keys []string
	sub  int // テストケースの中の順。0から（記号の英小文字）。節の全部のブロックを通して振る
	// 優先順位の行の、候補の番号。ブロックをまたいで、いちばん前の候補の行だけを残すのに使う
	prioAt int
	// 同じ priority の中の組の行。テストケースごとに全部残す（finish）
	samePrio bool
	// 起きない行（aimNever）で、つながなければ起きる（前の手順のあとでは、どの値でも分岐に入れない）なら、
	// 値を書いた、いちばん後ろの前の手順の番号（値を書いた手順が無ければ、分岐を通った、いちばん後ろの前の手順）。ほかは0
	never int
	// 前の手順の値をつないで解いた行の、つないだ材料と、全部の時点の値の組。つながなければ nil
	chain *vChain
	full  *vModel
	// 経路の分岐の式（境界などの条件を足す前）と、解くブロック。条件に合わないレコードの列が使う（valnonmatch.go）
	pathF *fNode
	block *vBlock
	// 例の無い境界からの差で書く項目と、行が成り立つための境界の条件（valrowbound.go）
	rels     []vRel
	premises []vPremise
	// 行を導いた経路の番号（vRowCase.paths の番号）。事後条件の値は、この経路が到達した after から求める
	at     int
	afters []vAfterVal
	// 事後条件の値を決める条件だけが読む項目（after の is … when の条件）。値は model に足してある
	afterReads []int32
	// assume で、行の値の組から値が1つに決まる項目（reads に無いもの）。値の表は、節のどれかの行が読む項目だけを出す
	assumed []int32
	// 値の分岐も after も無く、state の値と assume で値が決まるだけの行（pinOnlyRows）。決まる値の列が無い表には出さない
	pinOnly bool
}

// 事後条件の値。項目 item が、値 v になる（列挙は値の番号）。
type vAfterVal struct {
	// 作るレコードの項目なら、create の説明
	record string
	item   int32
	v      int64
	text   *string // 文字列の項目の値。ほかは nil
}

// 期待値の欄。
func (a vAfterVal) cell(it *vItem) string {
	if a.text != nil {
		return strconv.Quote(*a.text)
	}
	return formatValue(it, a.v)
}

// テストケース1つの入力。
type vRowCase struct {
	// そのテストで見えない事後条件の項目（-system で、テスト対象外の項目）。事後条件の値の端の行を出さない。節で共有する
	hiddenAfter map[int32]bool
	paths       [][]pathHit // まとめた経路ごとの、このブロックの分岐の並び
	success     bool        // fail を返さずに終わったか
	// 優先順位の行の候補。後ろで調べる分岐点と、その誤りの分岐先（1つずつ）。調べる順。
	// ほかのブロックの分岐点も含む（番号を、ブロックをまたいで比べる）
	prio []pathHit
	// prio の先頭の、同じ priority の後ろの分岐先の数。これらは、満たせるものを全部、行にする
	prioSame int
	// まとめた経路ごとの、このまとまりのブロックの after のうち、経路が到達したもの
	afters [][]afterRef
	// 誤りで終わるテストケースの、誤りの分岐先を通った分岐（このまとまりの、最後のもの）。無ければ point が -1
	own pathHit
	// テストケースが誤りで終わった分岐（全部のまとまりで、最後のもの）の分岐先に、テスト条件があるか
	ownCond bool
	// まとめた経路ごとの、読んだ state の値（assume に書いた state だけ。valstate.go）
	pins [][]vPin
	// まとめた経路ごとの、前の手順の値をつなぐ材料（valchain.go）。前の手順がこのまとまりの値を書かなければ nil
	chains []*vChain
	// create [*] で値を写すテストケースの、このまとまりで件数の行を足す集合
	each []eachSpec
}

// 導いた結果。
type vRowsOut struct {
	rows     []vValRow
	unsolved []int // 上限で解けなかった計算があったテストケース。行が欠けているかもしれない
	// 前の手順が作るレコードの値が決まらず、行が1つも無いテストケース
	undecided []int
	// create [*] の元の集合の、違う値の2件を作れなかったテストケース
	eachUnmet []int
	// 前の手順のあとでは作れなかった点（つながなければ作れる）。テストケースの順
	blocked []vBlocked
	// つないでいない集合を読むので、行を出さなかったテストケース
	unlinked []vUnlinkedCase
}

// 前の手順のあとでは作れなかった点。
type vBlocked struct {
	tcase int
	cite  vCite
	step  int // 値を書いた、いちばん後ろの前の手順の番号
	// 上限で解けず、作れるかどうか分からない。whole は、点でなく、テストケースの全部の値
	unsolved, whole bool
	// つないでいないので出していない点の、集合の呼び名
	unlinked string
}

// 組み合わせの行の、テストケースあたりの上限。
const maxComboRows = 50

// テストデータの行を導く。ブロックを読むだけ。並行に呼んでよい（tc はブロックごとに1つ）。
// hintOnly は、テスト対象に値の項目が無い仕様書（代表値だけの行。経路ごとに1行）。
func deriveValueRows(vl *valueLayer, b *vBlock, cases []vRowCase, rank []int32, hintOnly bool) vRowsOut {
	return deriveValueRowsWith(vl, b, cases, rank, hintOnly, blockConds(vl, b))
}

// 分岐点ごとの分岐先の条件。ブロックごとに1回作り、節ごとの導出で使い回す（読むだけ）。
func blockConds(vl *valueLayer, b *vBlock) [][]vDestCond {
	k := &vChecker{vl: vl, b: b}
	conds := make([][]vDestCond, len(vl.points))
	for _, pi := range b.points {
		conds[pi] = k.conds(vl.points[pi])
	}
	return conds
}

func deriveValueRowsWith(vl *valueLayer, b *vBlock, cases []vRowCase, rank []int32, hintOnly bool, conds [][]vDestCond) vRowsOut {
	d := &rowDeriver{k: &vChecker{vl: vl, b: b}, rank: rank, seen: map[vAtomKey]bool{}, seenText: map[vTextKey]bool{}, seenAspect: map[vAspectKey]bool{}, formulas: map[*vModel]*fNode{}, chainF: map[*vChain]*fNode{}, chainEx: map[*vChain]bool{}, fullOf: map[*vModel]chainModel{}}
	// 例のある境界は、その値に固めて解く（境界は、テストする環境で決まっていて、動かせない）
	var fixed []*fNode
	for _, i := range b.use {
		it := &b.items[i]
		if it.bound && b.prep.exHas[i] {
			r := vref{item: i}
			v := b.prep.ex[i]
			fixed = append(fixed, leaf(lit{kind: lDiff, x: r, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: r, c: -v}))
		}
	}
	if len(fixed) > 0 {
		d.fixed = fAndOf(fixed...)
	}
	d.conds = conds
	var out vRowsOut
	// 成功のテストケースを先に調べる。境界の点と範囲の端は、節の中で最初に含んだテストケースに出るので、
	// 成功のテストケースが含む点は、成功のテストケースに出る
	order := make([]int, 0, len(cases))
	for ci, c := range cases {
		if c.success {
			order = append(order, ci)
		}
	}
	for ci, c := range cases {
		if !c.success {
			order = append(order, ci)
		}
	}
	for _, ci := range order {
		c := cases[ci]
		d.unknown, d.undecided = false, false
		var rows []vValRow
		if hintOnly {
			rows = d.hintRows(ci, c)
		} else {
			rows = d.caseRows(ci, c)
		}
		if len(c.each) > 0 {
			var unmet []int32
			rows, unmet = d.eachRows(ci, c, rows)
			for range unmet {
				out.eachUnmet = append(out.eachUnmet, ci)
			}
		}
		d.cur = nil
		rows = d.dropUnlinked(ci, c, rows, &out)
		d.boundRels(rows)
		for i := range rows {
			rows[i].keys = d.rowKeys(&rows[i])
			d.assumedReads(&rows[i])
			if cm, ok := d.fullOf[rows[i].model]; ok {
				rows[i].chain, rows[i].full = cm.ch, cm.full
			} else if ch := c.chainAt(rows[i].at); ch != nil && ch.broken {
				rows[i].unchained = ch.tableNotes(ch.notes)
			}
			if rows[i].at < len(c.afters) {
				rows[i].afters = d.afterVals(&rows[i], c.afters[rows[i].at])
			}
		}
		out.rows = append(out.rows, rows...)
		if d.unknown {
			out.unsolved = append(out.unsolved, ci)
		}
		if d.undecided && !slices.ContainsFunc(rows, func(r vValRow) bool { return r.model != nil }) {
			out.undecided = append(out.undecided, ci)
			// テストケースの全部の値が決められないことを、coverage に出す
			if ch := c.chainAt(0); ch != nil {
				d.blocked = []vBlocked{{tcase: ci, step: ch.lastStep(), unsolved: true, whole: true}}
			}
		}
		out.blocked = append(out.blocked, d.blocked...)
		d.blocked = nil
	}
	// 行と解けなかったテストケースは、テストケースの順に戻す（テストケースの中の順は、導いた順のまま）
	sort.SliceStable(out.rows, func(i, j int) bool { return out.rows[i].tcase < out.rows[j].tcase })
	sort.SliceStable(out.blocked, func(i, j int) bool { return out.blocked[i].tcase < out.blocked[j].tcase })
	sort.Ints(out.unsolved)
	return out
}

type vAtomKey struct {
	x, y  vref
	c     int64
	quant int32
	end   bool
	subAt int32 // 同じ操作の中の after を代入した点（lit.subAt）。代入しない点と分ける
	// 要素を変更の前にも読む経路の、変更のあとの要素の点。変えない経路の点とは、行を分ける
	changed bool
}

type rowDeriver struct {
	k          *vChecker
	conds      [][]vDestCond
	rank       []int32
	seen       map[vAtomKey]bool   // 節の中で、行を出した点
	seenText   map[vTextKey]bool   // 節の中で、行を出した文字列の変え方
	seenAspect map[vAspectKey]bool // 節の中で、行を出した日付の観点
	fixed      *fNode              // 例のある境界を、その値に固める条件
	givenConds *fNode              // いま導いているテストケースの、条件で選んだレコードの項目の条件（どの行も満たす）
	formulas   map[*vModel]*fNode  // 値の組と、それを解いた式（例の無い境界との関係を調べる）
	unknown    bool
	// 値を書かない項目のために、行を作れるか決められなかった。undecided はテストケースの中で1つでもあれば真
	lastUndecided, undecided bool
	// いま導いている経路の、前の手順の値をつなぐ材料と、つなぐ式（材料ごとに1回作る）。無ければ nil
	cur     *vChain
	chainF  map[*vChain]*fNode
	chainEx map[*vChain]bool // 外した条件を、例の値が満たさない材料
	// つないで解いた値の組（全部の時点）と、つないだ材料。キーは、トリガーの時点の値だけにした組（行の model）
	fullOf  map[*vModel]chainModel
	blocked []vBlocked
	shifted map[[2]int32]bool // 足し引きして比べる項目の組（shiftedPair）
}

// 式 eq が集合 quant の中の比べ方で、集合の件数を1件にしても f と一緒に解けるなら、件数1件を足した式。ほかは eq。
func (d *rowDeriver) oneRecord(f, eq *fNode, quant int32) *fNode {
	// 値を書かないレコードがある行は、件数を1件にすると、そのレコードだけになりうる。絞らない
	if ch := d.chain(); quant < 0 || ch != nil && len(ch.free) > 0 {
		return eq
	}
	one := eqNode(vAtom{l: lit{kind: lDiff, x: vref{item: quant, count: true}, y: zeroRef, c: 1}, quant: -1})
	if g := fAndOf(eq, one); d.solveQuiet(fAndOf(f, g)).status == solveSat {
		return g
	}
	return eq
}

func (d *rowDeriver) solve(f *fNode) solveResult {
	return d.solveAs(f, nil)
}

// text が nil でなければ、その項目の文字列を決めて解く。
func (d *rowDeriver) solveAs(f *fNode, text *tAssign) solveResult {
	g := d.k.withAssumes(f)
	if d.fixed != nil {
		g = fAndOf(g, d.fixed)
	}
	if d.givenConds != nil {
		g = fAndOf(g, d.givenConds)
	}
	var r solveResult
	d.lastUndecided = false
	if ch := d.chain(); ch != nil {
		g = fAndOf(g, d.chainF[ch])
		solve := func(g *fNode) solveResult {
			if text != nil {
				return d.atTrigger(solveFormulaText(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank, ch.times, *text))
			}
			return d.atTrigger(solveFormulaTimes(d.k.b, g, maxSolveSteps, &d.k.tc, -1, 0, d.rank, ch.times))
		}
		r = solve(g)
		// 値を書かない項目があれば、その値が何であっても行の式が成り立つ値の組を探す
		if len(ch.free) > 0 && r.status == solveSat && !d.holdsForAny(f, r.model, ch.free) {
			found := false
			// 端だけで確かめられなければ、作るレコードのほかに1件以上ある最初の集合も試す（作るレコードだけの集合が
			// 条件を満たす組は、作る値に依る）
			for i := 0; i < 4 && !found; i++ {
				x := solve(fAndOf(g, d.k.vl.freePins(ch.free, i%2 == 1, i/2)))
				if x.status == solveSat && d.holdsForAny(f, x.model, ch.free) {
					r, found = x, true
				}
			}
			if !found {
				r = solveResult{status: solveUnsat}
				d.lastUndecided, d.undecided = true, true
			}
		}
	} else if text != nil {
		r = solveFormulaText(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank, nil, *text)
	} else {
		r = solveFormulaRank(d.k.b, g, maxSolveSteps, &d.k.tc, d.rank)
	}
	if r.status == solveUnknown {
		d.unknown = true
	}
	if r.model != nil {
		d.formulas[r.model] = f
	}
	return r
}

// 分岐1つの条件。priority で先に調べる分岐先の条件の否定を足す。値で決まらない分岐は nil。
// ext は、通った分岐先に external の行があるか。
func (d *rowDeriver) hitCond(h pathHit) (f *fNode, ext bool) {
	cs := d.conds[h.point]
	pt := d.k.vl.points[h.point]
	var ors []*fNode
	n := 0
	for i := range cs {
		if h.dests&(1<<uint(i)) == 0 {
			continue
		}
		n++
		if cs[i].ext {
			ext = true
		}
		if !cs[i].hasRow {
			return nil, ext
		}
		if cs[i].f == nil {
			continue
		}
		g := cs[i].f
		// priority で前にある分岐先の条件を満たさないこと（相手が順を決める priority … external は足さない）
		if n == 1 && pt.prioX == "" {
			var negs []*fNode
			for _, p := range pt.prio {
				if p == int32(i) {
					break
				}
				if cs[p].f != nil {
					negs = append(negs, negNode(cs[p].f, d.k.b))
				}
			}
			if len(negs) > 0 {
				g = fAndOf(append([]*fNode{g}, negs...)...)
			}
		}
		ors = append(ors, g)
	}
	// 全部の分岐先を通る分岐（state のどの値でもよい）は、条件にしない。
	// 2つ以上の分岐先を通る分岐には、priority の否定を足さない（上の n == 1）
	if len(ors) == 0 || n == len(cs) {
		return nil, ext
	}
	return d.k.substHit(h, fOrOf(ors...), true), ext
}

// 経路の条件。分岐を番号の順に並べ（furumospecに書いた順）、条件の and にする。
func (d *rowDeriver) pathCond(hits []pathHit) (f *fNode, parts []*fNode, exts []pathHit) {
	hs := append([]pathHit(nil), hits...)
	sort.SliceStable(hs, func(i, j int) bool { return hs[i].point < hs[j].point })
	for _, h := range hs {
		g, ext := d.hitCond(h)
		if ext {
			exts = append(exts, h)
		}
		if g != nil {
			parts = append(parts, g)
		}
	}
	if len(parts) == 0 {
		return nil, nil, exts
	}
	return fAndOf(parts...), parts, exts
}

// 値の分岐を通らない経路の行。経路が到達した after の式が読む項目があれば（クーポンを外すと、使った回数が1減る）、
// その項目を、assume とピンのもとで解いた代表値の行と、事後条件の値が範囲の端に着く行（使った回数が1）を出す。
// 行が無いと、テストで準備する値が、テストデータのどこにも出ない。
func (d *rowDeriver) afterOnlyRows(ci int, c vRowCase) []vValRow {
	b := d.k.b
	vl := d.k.vl
	var rows []vValRow
	for pi, ars := range c.afters {
		if len(ars) == 0 {
			continue
		}
		d.cur = c.chainAt(pi)
		var items []int32
		var tos []vAfterTo
		var iss []*fNode // 「項目 is 値 when 条件」の条件
		for _, ar := range ars {
			a := vl.blocks[ar.block].afters[ar.idx]
			for _, t := range a.tos {
				walkOperands(vl, &vExpr{kind: exCompare, l: t.val, r: vOperand{item: -1}}, func(o vOperand) {
					if o.item >= 0 && !containsInt32(items, o.item) {
						items = append(items, o.item)
					}
				})
				tos = append(tos, t)
			}
			for _, is := range a.iss {
				walkOperands(vl, &vExpr{kind: exCompare, l: is.val, r: vOperand{item: -1}}, func(o vOperand) {
					if o.item >= 0 && !containsInt32(items, o.item) {
						items = append(items, o.item)
					}
				})
				if is.f != nil {
					iss = append(iss, is.f)
					for _, it := range nodeItems(is.f, nil) {
						if !containsInt32(items, it) {
							items = append(items, it)
						}
					}
				}
			}
		}
		if len(items) == 0 {
			continue
		}
		// 項目を式に出す（いつも成り立つ葉）。assume は、式に出る項目から足される
		var parts []*fNode
		for _, it := range items {
			if b.items[it].kind == vInt || b.items[it].kind == vMonth || b.items[it].kind == vDate || b.items[it].kind == vTime || b.items[it].kind == vDatetime {
				parts = append(parts, leaf(lit{kind: lDiff, x: vref{item: it}, y: zeroRef, c: dMax}))
			}
		}
		// 「項目 is 値 when 条件」は、条件ごとに1行（会員の種類ごとに、返却までの日数が違う）。
		// 条件の項目が列挙だけでも、行を出す。行が無いと、事後条件の値を決める値が、テストデータのどこにも出ない
		conds := []*fNode{nil}
		if len(iss) > 0 {
			conds = iss
		}
		if len(parts) == 0 && len(iss) == 0 {
			continue
		}
		first := -1
		var reads []int32
		var g *fNode
		for _, cond := range conds {
			fs := append([]*fNode(nil), parts...)
			if cond != nil {
				fs = append(fs, cond)
			}
			f := fAndOf(fs...)
			gc := d.withPins(f, c, pi)
			rs := d.readsOf(f)
			res := d.solve(gc)
			if res.status != solveSat {
				continue
			}
			if first < 0 {
				first, reads, g = len(rows), rs, gc
			}
			rows = append(rows, vValRow{tcase: ci, path: -1, at: pi, aim: aimRep, model: res.model, reads: rs, afterReads: rs})
		}
		if first < 0 {
			continue
		}
		for _, t := range tos {
			for _, side := range []struct {
				end string
				f   *fNode
			}{{"min", t.atLo}, {"max", t.atHi}} {
				if side.f == nil {
					continue
				}
				if c.hiddenAfter[t.item] {
					continue
				}
				key := vTextKey{t.item, "after " + side.end}
				if d.seenText[key] {
					continue
				}
				r := d.solve(fAndOf(g, side.f))
				cite := vCite{kind: citeAfterEnd, item: t.item, end: side.end}
				if r.status != solveSat {
					d.noteBlocked(ci, fAndOf(g, side.f), cite, r.status)
					continue
				}
				d.seenText[key] = true
				// 代表値の行と同じ値なら、代表値の行に重ねる
				if sameOn(rows[first].model, r.model, reads) {
					rows[first].aim = aimEnd
					rows[first].cites = append(rows[first].cites, cite)
					continue
				}
				rows = append(rows, vValRow{tcase: ci, path: -1, at: pi, aim: aimEnd, model: r.model, reads: reads, afterReads: reads, cites: []vCite{cite}})
			}
		}
	}
	return rows
}

// 2つの値の組が、項目 items の整数の値で同じか。
func sameOn(a, b *vModel, items []int32) bool {
	for _, it := range items {
		x, okx := modelInt(a, vref{item: it})
		y, oky := modelInt(b, vref{item: it})
		if okx != oky || x != y {
			return false
		}
	}
	return true
}

// 経路の条件に、経路が読んだ state の値の葉を足す（assume に書いた state だけ）。条件が無ければ足さない
// （state の値だけでは、テストデータの行の元にならない）。
func (d *rowDeriver) withPins(f *fNode, c vRowCase, pi int) *fNode {
	if f == nil || pi >= len(c.pins) {
		return f
	}
	if pn := d.k.pinNode(c.pins[pi]); pn != nil {
		return fAndOf(f, pn)
	}
	return f
}

// 経路の条件に出る項目。assume で決まる項目は、行の値の組が決まってから足す（assumedReads）。
func (d *rowDeriver) readsOf(f *fNode) []int32 {
	if f == nil {
		return nil
	}
	its := nodeItems(f, nil)
	sort.Slice(its, func(i, j int) bool { return its[i] < its[j] })
	out := its[:0]
	for i, it := range its {
		if i == 0 || it != its[i-1] {
			out = append(out, it)
		}
	}
	return out
}

// 行が値を書く項目。式 f が読む項目のうち、行の値の組で成り立つ or の側（priority で足した、前の分岐先の否定。
// クーポンが無ければ「クーポンが無いか、期限内」は「クーポンが無い」の側で成り立つ）のほかの側だけが読む項目は、
// その行の判定に使わないので、外す（「-」になる）。成り立つ側が2つ以上なら、読む項目の少ない側を使う。
func (d *rowDeriver) usedReads(f *fNode, md *vModel) []int32 {
	if f == nil || md == nil {
		return d.readsOf(f)
	}
	parts := fAndOf(f).kidsOrSelf()
	hasOr := false
	for _, p := range parts {
		hasOr = hasOr || p.op == fOr
	}
	if !hasOr {
		return d.readsOf(f)
	}
	out := make([]*fNode, 0, len(parts))
	for _, p := range parts {
		if p.op != fOr {
			out = append(out, p)
			continue
		}
		var best *fNode
		bestN := 0
		for _, k := range p.kids {
			n := len(d.readsOf(k))
			if best != nil && n >= bestN {
				continue
			}
			if d.rowHolds(md, k) {
				best, bestN = k, n
			}
		}
		if best == nil {
			best = p
		}
		out = append(out, best)
	}
	return d.readsOf(fAndOf(out...))
}

// 代表値だけの行。まとめた経路ごとに1行。境界値と組み合わせは出さない。
func (d *rowDeriver) hintRows(ci int, c vRowCase) []vValRow {
	var rows []vValRow
	for pi, hits := range c.paths {
		if len(hits) == 0 {
			continue
		}
		d.cur = c.chainAt(pi)
		f, _, exts := d.pathCond(hits)
		f = d.withPins(f, c, pi)
		if f == nil {
			if len(exts) > 0 {
				rows = append(rows, vValRow{tcase: ci, path: pi, at: pi, aim: aimExternal, model: &vModel{}, cites: []vCite{{kind: citeExt, point: exts[0].point, dest: firstBit(exts[0].dests)}}})
			}
			continue
		}
		r := d.solve(f)
		if r.status != solveSat {
			continue
		}
		rows = append(rows, vValRow{tcase: ci, path: pi, at: pi, aim: aimRep, model: r.model, reads: d.usedReads(f, r.model)})
	}
	return rows
}

func firstBit(x uint64) int32 {
	for i := int32(0); i < 64; i++ {
		if x&(1<<uint(i)) != 0 {
			return i
		}
	}
	return -1
}

// テストケース1つの行。
func (d *rowDeriver) caseRows(ci int, c vRowCase) []vValRow {
	// 条件で選んだレコードの項目と、比べる相手は、値の分岐が読まなくても準備する値
	var eqs, shown []*fNode
	for _, pins := range c.pins {
		for _, p := range pins {
			if p.node != nil && !slices.Contains(eqs, p.node) {
				eqs = append(eqs, p.node)
				// readOnly は、条件の文は出さないが、読む項目の列は出す
				if !p.hidden || p.readOnly {
					shown = append(shown, p.node)
				}
			}
		}
	}
	if len(eqs) == 0 {
		return d.caseRowsOf(ci, c)
	}
	d.givenConds = fAndOf(eqs...)
	defer func() { d.givenConds = nil }()
	rows := d.caseRowsOf(ci, c)
	var items []int32
	if len(shown) > 0 {
		items = d.readsOf(fAndOf(shown...))
	}
	if len(rows) == 0 {
		d.cur = nil
		if r := d.solve(d.givenConds); r.status == solveSat {
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimRep, model: r.model})
		}
	}
	for i := range rows {
		reads := append([]int32(nil), rows[i].reads...)
		for _, it := range items {
			reads = insertSorted(reads, it)
		}
		rows[i].reads = reads
	}
	return rows
}

func (d *rowDeriver) caseRowsOf(ci int, c vRowCase) []vValRow {
	var rows []vValRow
	anySat, anyCond := false, false
	var firstF *fNode
	firstPi := -1
	for pi, hits := range c.paths {
		start := len(rows)
		d.cur = c.chainAt(pi)
		had := firstF != nil
		rows = d.pathRows(ci, c, pi, hits, rows, &anySat, &anyCond, &firstF)
		if !had && firstF != nil {
			firstPi = pi
		}
		for i := start; i < len(rows); i++ {
			rows[i].at = pi
		}
	}
	d.cur = nil
	if anyCond && !anySat {
		n, ch := d.neverAfter(c)
		// 解けなかったものがあれば、起きないと言わない
		if d.unknown || d.undecided {
			if n > 0 && !d.undecided {
				d.blocked = append(d.blocked, vBlocked{tcase: ci, step: n, unsolved: true, whole: true})
			}
			return nil
		}
		return []vValRow{{tcase: ci, path: -1, aim: aimNever, never: n, chain: ch}}
	}
	if firstPi >= 0 {
		d.cur = c.chainAt(firstPi)
	}
	// 優先順位: fail で終わるテストケース。範囲の中では経路の条件が成り立たないテストケース（範囲外の値だけを受ける分岐）は、
	// 経路の条件を、範囲の1つ外の値で解く
	if !c.success {
		f, outside := firstF, false
		if f == nil && anySat {
			f, outside = d.outsidePathCond(c)
		}
		rows = append(rows, d.prioRows(ci, c, f, outside)...)
	}
	if len(rows) == 0 && firstF == nil && !anyCond {
		d.cur = nil
		rows = d.afterOnlyRows(ci, c)
		if len(rows) == 0 {
			rows = d.chainOnlyRows(ci, c)
		}
		if len(rows) == 0 {
			rows = d.pinOnlyRows(ci, c)
		}
	}
	if len(rows) == 0 && firstF != nil {
		if r := d.solve(firstF); r.status == solveSat {
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimRep, model: r.model, reads: d.usedReads(firstF, r.model)})
		}
	}
	return rows
}

// 値の分岐も after も無いが、経路が読んだ state の値と assume で、値が決まるか範囲が狭まる項目があるテストケースの行
// （予約が無いなら、予約の件数は0）。テスト仕様書の事前条件に値の条件が出るので、準備する値を、テストデータにも1行出す。
// 決まる項目が無ければ、行を作らない。
func (d *rowDeriver) pinOnlyRows(ci int, c vRowCase) []vValRow {
	for pi := range c.paths {
		if pi >= len(c.pins) {
			break
		}
		pn := d.k.pinNode(c.pins[pi])
		if pn == nil {
			continue
		}
		d.cur = c.chainAt(pi)
		r := d.solve(pn)
		if r.status != solveSat {
			continue
		}
		row := vValRow{tcase: ci, path: -1, at: pi, aim: aimRep, model: r.model}
		d.assumedReads(&row)
		// state の値で左が成り立つ assume の、右の項目が狭まるときだけ（事前条件に値の条件が出る。assumeCondTexts と同じ線引き）。
		// state の値によらない assume で狭まる項目（「使える回数は1以上」）だけなら、行を作らない
		rights := d.k.vl.pinnedAssumeItems(c.pins[pi])
		more := false
		for _, it := range row.assumed {
			more = more || containsInt32(rights, it)
		}
		if !more {
			continue
		}
		if len(row.assumed) == 0 {
			continue
		}
		// 事前条件の値の条件（「日の売上合計が、合計金額以上」）が読む項目を、assume で決まる項目として、行の値に書く。
		// 経路の条件が読む項目（reads）にはしない。列と節は、いままでどおり、経路か事後条件が読む項目で決まる
		row.assumed, row.pinOnly = nil, true
		for _, it := range rights {
			row.assumed = insertSorted(row.assumed, it)
		}
		return []vValRow{row}
	}
	return nil
}

// 経路1本の行。
func (d *rowDeriver) pathRows(ci int, c vRowCase, pi int, hits []pathHit, rows []vValRow, anySat, anyCond *bool, firstF **fNode) []vValRow {
	{
		f, parts, exts := d.pathCond(hits)
		if pi < len(c.pins) {
			// 経路が有無を言う given の「is null」は、定数にする。成り立たない側の条件の点は、この経路の境界でない
			f, parts = d.reduceExistNodes(f, parts, c.pins[pi])
		}
		f = d.withPins(f, c, pi)
		if f == nil {
			if len(exts) > 0 {
				rows = d.extRows(ci, rows, exts, hits)
			}
			return rows
		}
		*anyCond = true
		base := d.solve(f)
		if base.status != solveSat {
			// 範囲外の値だけを受ける分岐（1..20 で「20より大きい」）は、範囲の1つ外の値の行だけを出す
			if !c.success {
				n := len(rows)
				rows = d.outsideRows(ci, f, rows, true)
				if len(rows) > n {
					*anySat = true
				}
			}
			return rows
		}
		*anySat = true
		if *firstF == nil {
			*firstF = f
		}
		n0 := len(rows)
		defer func() {
			for i := n0; i < len(rows); i++ {
				rows[i].pathF, rows[i].block = f, d.k.b
			}
		}()
		// 境界: 比べる式ごとの等号の点。経路のほかの条件のもとで、いつも成り立つ or（priority で足した、前の分岐先の否定。
		// クーポンが無しなら「クーポンが無し、または経過が残り日数以下」）の点は、この経路の境界ではない
		var atoms []vAtom
		rel := d.relevantParts(parts)
		for _, p := range rel {
			atoms = collectAtoms(p, -1, atoms)
		}
		// 割り算の端数の切り替わりの点（計算のつながりが持つ）
		atoms = d.linkEnds(atoms)
		// or で分けた条件の中の点は、その点を含む側の条件（学生で、件数が5以上）と一緒に成り立つ組にする。
		// 条件全体とだけ組むと、ほかの側（一般）の値で点が成り立ち、その側の境界を確かめない行になる
		// 点を含む側のほかの側が成り立たない組（ほかの側の否定を足したもの）を先に試す。ほかの側が成り立つと、点の両側で結果が
		// 変わらず、境界を確かめない行になる（本人確認が確認済みなら、支払い金額が50000でも50001でも支払える）
		ctxs, only := map[vAtomKey]*fNode{}, map[vAtomKey]*fNode{}
		for _, p := range parts {
			d.atomContexts(p, nil, nil, ctxs, only)
		}
		var boundRows []int
		changed := slices.ContainsFunc(atoms, func(a vAtom) bool { return a.l.subAt <= -200 })
		// 合計を読む経路は、要素を変える前の葉でなく、ずらした葉（subAt が -100 の前後）を持つ
		shifted := slices.ContainsFunc(atoms, func(a vAtom) bool { return a.l.subAt <= -100+maxChanges })
		for _, a := range atoms {
			key := atomKey(a, false)
			key.changed = a.l.subAt == 0 && (changed && a.quant >= 0 || shifted && (d.k.vl.listSum(a.l.x) || d.k.vl.listSum(a.l.y)))
			if d.seen[key] {
				continue
			}
			eq := eqNode(a)
			if ctx := ctxs[key]; ctx != nil {
				if oc := only[key]; oc != nil && d.solveQuiet(fAndOf(f, oc, eq)).status == solveSat {
					eq = fAndOf(oc, eq)
				} else if g := fAndOf(f, ctx, eq); d.solveQuiet(g).status == solveSat {
					eq = fAndOf(ctx, eq)
				}
			}
			// 誤りで終わるテストケースは、無効の同値パーティションに入るレコードを1件だけにする（同値分割の、無効の同値
			// パーティションは1つずつテストする規則）。集合の件数を1件にして解ければ、そうする
			if !c.success {
				eq = d.oneRecord(f, eq, a.quant)
			}
			// 端数の切り替わりは、その割り算の値が境界にある組で出す（「切り上げた数が上限額と同じ」で、合計金額が割り切れる組と、余りが1の組）。
			// 境界の点と一緒に成り立つ組が無ければ、ほかの点と同じに扱う
			var p vAtom
			hasP := false
			if a.div > 0 {
				p, hasP = d.divPoint(atoms, a.div-1)
			}
			i := -1
			if hasP {
				for j := n0; j < len(rows) && i < 0; j++ {
					if d.satisfiedBy(rows[j:j+1], a) >= 0 && d.satisfiedBy(rows[j:j+1], p) >= 0 {
						i = j - n0
					}
				}
			}
			var r solveResult
			paired := false
			cites := []vCite{{kind: citeAtom, atom: a}}
			if hasP && i < 0 {
				if r = d.solve(fAndOf(f, fAndOf(eq, eqNode(p)))); r.status == solveSat {
					cites = []vCite{{kind: citeAtom, atom: p}, cites[0]}
					paired = true
				}
			}
			if i < 0 && !paired {
				i = d.satisfiedBy(rows[n0:], a)
				if i >= 0 && eq.op == fAnd && !d.rowHolds(rows[n0+i].model, eq) {
					i = -1
				}
			}
			if i >= 0 {
				rows[n0+i].cites = append(rows[n0+i].cites, vCite{kind: citeAtom, atom: a})
				d.alsoHolds(rows[n0+i].model, eq)
				d.seen[key] = true
				continue
			}
			if !paired {
				r = d.solve(fAndOf(f, eq))
			}
			cite := &cites[len(cites)-1]
			if r.status == solveUnsat && a.text == "" && d.hasAux(a.l) && !d.lastUndecided {
				// 積や割り算では、等号の点に整数の組が無いことがある。内側で、点にいちばん近い組
				var ok bool
				if r, cite.shift, ok = d.nearestInside(f, a); !ok {
					continue
				}
			}
			if r.status != solveSat {
				d.noteBlocked(ci, fAndOf(f, eq), *cite, r.status)
				continue
			}
			d.seen[key] = true
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimBound, model: r.model, reads: d.usedReads(f, r.model), cites: cites})
			if a.text == "" {
				// 端数の切り替わりの点は、組み合わせの因子にしない（書いた比べる式の点ではない）
				boundRows = append(boundRows, len(rows)-1)
			}
		}
		// 範囲の端
		for _, e := range d.ends(d.readsOf(fAndOf(rel...))) {
			key := atomKey(e.atom, true)
			if d.seen[key] {
				continue
			}
			if i := d.satisfiedBy(rows[n0:], e.atom); i >= 0 {
				rows[n0+i].cites = append(rows[n0+i].cites, e)
				d.alsoHolds(rows[n0+i].model, eqNode(e.atom))
				d.seen[key] = true
				continue
			}
			eq := eqNode(e.atom)
			if !c.success {
				eq = d.oneRecord(f, eq, e.atom.quant)
			}
			r := d.solve(fAndOf(f, eq))
			if r.status != solveSat {
				d.noteBlocked(ci, fAndOf(f, eq), e, r.status)
				continue
			}
			d.seen[key] = true
			rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimEnd, model: r.model, reads: d.usedReads(fAndOf(f, eq), r.model), cites: []vCite{e}})
		}
		// 日付の観点
		for _, a := range atoms {
			rows = d.dateRows(ci, f, a, rows)
		}
		// 文字列の項目
		rows = d.textRows(ci, f, rows, c.success)
		// 入れる整数の、範囲の1つ外。範囲外の値は、成功の分岐先の比べる式にも数の上では入るので、失敗で終わるテストケースにだけ出す
		if !c.success {
			rows = d.outsideRows(ci, f, rows, false)
		}
		// 組み合わせ（成功の経路だけ）
		if c.success {
			rows = d.combos(ci, rows, f, boundRows, only)
		}
		if len(exts) > 0 {
			rows = d.extRows(ci, rows, exts, hits)
		}
	}
	return rows
}

// external の行を持つ分岐先ごとに1行。値は、その分岐先に値で入る条件を満たさない値（値は正しいが、相手が断る）。
// 満たさない値が無ければ、ほかの分岐の条件だけ。
func (d *rowDeriver) extRows(ci int, rows []vValRow, exts []pathHit, hits []pathHit) []vValRow {
	for _, h := range exts {
		var others []pathHit
		for _, x := range hits {
			if x.point != h.point {
				others = append(others, x)
			}
		}
		f, _, _ := d.pathCond(others)
		var m *vModel
		var g *fNode
		if own, _ := d.hitCond(h); own != nil {
			g = fAndOf(nonNil(f), negNode(own, d.k.b))
			if r := d.solve(g); r.status == solveSat {
				m = r.model
			}
		}
		if m == nil {
			g = nonNil(f)
			if r := d.solve(g); r.status == solveSat {
				m = r.model
			}
		}
		if m == nil {
			continue
		}
		rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimExternal, model: m, reads: d.readsOf(g), cites: []vCite{{kind: citeExt, point: h.point, dest: firstBit(h.dests)}}})
	}
	return rows
}

// 範囲の中では成り立たず、範囲の1つ外の値で成り立つ、最初の経路の条件。無ければ nil。
func (d *rowDeriver) outsidePathCond(c vRowCase) (*fNode, bool) {
	// 見つけた経路の手順のつながり（d.cur）のまま返す。無ければ、もとに戻す
	cur := d.cur
	for pi, hits := range c.paths {
		d.cur = c.chainAt(pi)
		f, _, _ := d.pathCond(hits)
		f = d.withPins(f, c, pi)
		if f == nil {
			continue
		}
		if d.solveQuiet(f).status == solveSat {
			break
		}
		if d.solveOutsideModel(f) != nil {
			return f, true
		}
	}
	d.cur = cur
	return nil, false
}

// 優先順位の行。候補を順に、経路の条件と誤りの分岐先の条件を合わせて解く。同じ priority の後ろの分岐先（先頭の
// prioSame 個）は、満たせるものを全部、行にする（priority に並べたどの2つが重なっても、順を確かめる）。
// それが無ければ、ほかの候補のうち、最初に満たせたもの。
// テストケースが誤りで終わった分岐にテスト条件があるときだけ出す。state の値だけで決まる誤りと、値の誤りの
// どちらを先に返すかは、振る舞いの層の when の順が決めていて、値の組を選んで確かめるものではない
func (d *rowDeriver) prioRows(ci int, c vRowCase, f *fNode, outside bool) []vValRow {
	if !c.ownCond {
		return nil
	}
	var out []vValRow
	for at, h := range c.prio {
		if at >= c.prioSame && len(out) > 0 {
			break
		}
		if d.k.vl.groupOf[d.k.vl.points[h.point].block] != d.k.b.gid {
			continue
		}
		cs := d.conds[h.point]
		di := firstBit(h.dests)
		if di < 0 || int(di) >= len(cs) || cs[di].f == nil {
			continue
		}
		g := cs[di].f
		if f != nil {
			g = fAndOf(f, g)
		}
		var model *vModel
		if outside {
			model = d.solveOutsideModel(g)
		} else if r := d.solve(g); r.status == solveSat {
			model = r.model
		}
		if model == nil {
			continue
		}
		out = append(out, vValRow{tcase: ci, path: -1, aim: aimPrio, model: model, reads: d.readsOf(g), cites: []vCite{{kind: citePrio, point: h.point, dest: di, own: c.own}}, prioAt: at, samePrio: at < c.prioSame})
		if at >= c.prioSame {
			break
		}
	}
	return out
}

// 組み合わせ。境界の点を因子にし（一覧の中の式は除く）、2つの因子の水準の組（等号の点か、内側か）を、決まった手順で覆う。
func (d *rowDeriver) combos(ci int, rows []vValRow, f *fNode, boundRows []int, only map[vAtomKey]*fNode) []vValRow {
	var fs []vAtom
	for _, i := range boundRows {
		for _, c := range rows[i].cites {
			// 端数の切り替わりの点は、因子にしない（書いた比べる式の点ではない）
			if c.kind == citeAtom && c.atom.quant < 0 && c.atom.text == "" {
				fs = append(fs, c.atom)
			}
		}
	}
	n := len(fs)
	if n < 3 {
		return rows
	}
	// covered[i][li][j][lj]
	idx := func(i, li, j, lj int) int { return ((i*2+li)*n+j)*2 + lj }
	covered := make([]bool, n*2*n*2)
	mark := func(lv []int8) {
		for i := 0; i < n; i++ {
			for j := i + 1; j < n; j++ {
				if lv[i] >= 0 && lv[j] >= 0 {
					covered[idx(i, int(lv[i]), j, int(lv[j]))] = true
				}
			}
		}
	}
	levelsOf := func(m *vModel) []int8 {
		lv := make([]int8, n)
		for i, a := range fs {
			lv[i] = 0
			// 等号の点にいるのは、x - y = c のとき。計算のつながりの補助の項目（「残高 + チャージ金額」）は、値の組に無ければ
			// つながりで求める（値の組だけを読むと、和の点がいつも内側になる）
			if v, ok := d.atomDiff(m, a.l); ok && v == a.l.c {
				lv[i] = 1
			}
		}
		return lv
	}
	for _, r := range rows {
		if r.tcase == ci && r.model != nil && (r.aim == aimBound || r.aim == aimEnd) {
			mark(levelsOf(r.model))
		}
	}
	// or の中の点の等号の水準は、境界の行と同じに、ほかの側が成り立たない組を先に試す
	eqs := make([]*fNode, n)
	for i, a := range fs {
		eqs[i] = eqNode(a)
		if oc := only[atomKey(a, false)]; oc != nil && d.solveQuiet(fAndOf(f, oc, eqs[i])).status == solveSat {
			eqs[i] = fAndOf(oc, eqs[i])
		}
	}
	levelNode := func(i int, l int) *fNode {
		if l == 1 {
			return eqs[i]
		}
		a := fs[i].l
		return leaf(lit{kind: lDiff, x: a.x, y: a.y, c: a.c - 1})
	}
	made := 0
	for made < maxComboRows {
		// 覆っていない最初の組
		pi, pj, pli, plj := -1, -1, 0, 0
		for i := 0; i < n && pi < 0; i++ {
			for li := 0; li < 2 && pi < 0; li++ {
				for j := i + 1; j < n && pi < 0; j++ {
					for lj := 0; lj < 2; lj++ {
						if !covered[idx(i, li, j, lj)] {
							pi, pli, pj, plj = i, li, j, lj
							break
						}
					}
				}
			}
		}
		if pi < 0 {
			break
		}
		lv := make([]int8, n)
		for i := range lv {
			lv[i] = -1
		}
		lv[pi], lv[pj] = int8(pli), int8(plj)
		cur := []*fNode{f, levelNode(pi, pli), levelNode(pj, plj)}
		if d.solve(fAndOf(cur...)).status != solveSat {
			covered[idx(pi, pli, pj, plj)] = true
			continue
		}
		// ほかの因子は、覆っていない組をいちばん多く覆う水準。同じ数なら等号の点
		for k := 0; k < n; k++ {
			if lv[k] >= 0 {
				continue
			}
			best, bestN := -1, -1
			for _, l := range []int{1, 0} {
				cnt := 0
				for j := 0; j < n; j++ {
					if lv[j] < 0 {
						continue
					}
					a, la, b, lb := k, l, j, int(lv[j])
					if a > b {
						a, la, b, lb = b, lb, a, la
					}
					if !covered[idx(a, la, b, lb)] {
						cnt++
					}
				}
				if cnt <= bestN {
					continue
				}
				if d.solve(fAndOf(append(append([]*fNode(nil), cur...), levelNode(k, l))...)).status == solveSat {
					best, bestN = l, cnt
				}
			}
			if best >= 0 {
				lv[k] = int8(best)
				cur = append(cur, levelNode(k, best))
			}
		}
		r := d.solve(fAndOf(cur...))
		if r.status != solveSat {
			covered[idx(pi, pli, pj, plj)] = true
			continue
		}
		got := levelsOf(r.model)
		mark(got)
		covered[idx(pi, pli, pj, plj)] = true
		cite := vCite{kind: citeCombo}
		for i := range got {
			v, ok := d.atomDiff(r.model, fs[i].l)
			// 値が求まらない式は、成り立つとも成り立たないとも書かない
			if !ok {
				continue
			}
			cite.atoms = append(cite.atoms, fs[i])
			cite.levels = append(cite.levels, got[i] == 1)
			cite.holds = append(cite.holds, v <= fs[i].l.c)
		}
		rows = append(rows, vValRow{tcase: ci, path: -1, aim: aimCombo, model: r.model, reads: d.usedReads(f, r.model), cites: []vCite{cite}})
		made++
	}
	return rows
}

// 範囲の端。項目の範囲の式を、観点ごとに。一覧の中の項目は、どれかの要素についての式。
func (d *rowDeriver) ends(items []int32) []vCite {
	b := d.k.b
	var out []vCite
	for _, it := range items {
		item := &b.items[it]
		// 時刻の型の範囲（0時からその日の最後まで）は、端の観点を持たない
		if item.bound || item.kind == vEnum || item.kind == vText || item.kind == vTime {
			continue
		}
		quant := int32(-1)
		if item.parent >= 0 {
			quant = item.parent
		}
		for _, l := range b.prep.ranges[it] {
			ref := vref{item: it, count: item.kind == vMany}
			var aspect string
			switch {
			case l.y == ref:
				aspect = "min"
				if item.kind == vMany {
					aspect = "none"
				}
			case l.x == ref:
				aspect = "max"
			default:
				continue
			}
			if hasAspect(item, aspect) {
				continue
			}
			out = append(out, vCite{kind: citeEnd, atom: vAtom{l: l, quant: quant}, end: aspect, item: it})
		}
	}
	return out
}

// 式の中の比べる式を集める。一覧の中は、その一覧の要素についての式にする。
func collectAtoms(f *fNode, quant int32, out []vAtom) []vAtom {
	switch f.op {
	case fAnd, fOr:
		for _, k := range f.kids {
			out = collectAtoms(k, quant, out)
		}
	case fLit:
		switch f.lit.kind {
		case lDiff:
			a := vAtom{l: f.lit, quant: quant}
			for _, x := range out {
				if atomKey(x, false) == atomKey(a, false) {
					return out
				}
			}
			out = append(out, a)
		case lQuant:
			out = collectAtoms(f.lit.q, f.lit.many, out)
		}
	}
	return out
}

func eqLit(l lit) lit { return lit{kind: lDiff, x: l.y, y: l.x, c: -l.c, ops: l.ops} }

// 等号の点（x - y = c）。一覧の中の式なら、どれかの要素で。
func eqNode(a vAtom) *fNode {
	n := fAndOf(leaf(a.l), leaf(eqLit(a.l)))
	if a.quant < 0 {
		return n
	}
	return leaf(lit{kind: lQuant, many: a.quant, q: n})
}

// x - y = c と y - x = -c を同じ鍵にする。
func atomKey(a vAtom, end bool) vAtomKey {
	l := a.l
	if refLess(l.y, l.x) {
		// 向きを揃える。x - y <= c の等号の点は、y - x = -c と同じ点
		return vAtomKey{x: l.y, y: l.x, c: -l.c, quant: a.quant, end: end, subAt: l.subAt}
	}
	return vAtomKey{x: l.x, y: l.y, c: l.c, quant: a.quant, end: end, subAt: l.subAt}
}

func refLess(a, b vref) bool {
	if a.item != b.item {
		return a.item < b.item
	}
	if a.count != b.count {
		return !a.count
	}
	if a.copy != b.copy {
		return a.copy < b.copy
	}
	return a.at < b.at
}

// すでにある行のうち、点（等号）を満たすもの。無ければ -1。
func (d *rowDeriver) satisfiedBy(rows []vValRow, a vAtom) int {
	// 例の無い境界を含む式の点は、重ねない。行の値の組で成り立っても、境界の値は道具が選んだもので、
	// テストする環境の境界では成り立たないことがある
	if d.freeBound(a.l.x) || d.freeBound(a.l.y) {
		return -1
	}
	for i, r := range rows {
		if r.model == nil || r.aim != aimBound && r.aim != aimEnd {
			continue
		}
		if a.quant < 0 {
			x, okx := d.auxInt(r.model, a.l.x, 0)
			y, oky := d.auxInt(r.model, a.l.y, 0)
			if okx && oky && x-y == a.l.c && d.holdsForMade(r.model, eqNode(a)) {
				return i
			}
			continue
		}
		// 一覧の中の式: どれかの写しで成り立つか
		for cp := int16(1); cp <= maxCopies; cp++ {
			l := instLit(a.l, a.quant, cp, d.k.b)
			if atomHolds(r.model, l) && atomHolds(r.model, eqLit(l)) && d.holdsForMade(r.model, eqNode(a)) {
				return i
			}
		}
	}
	return -1
}

// 行に重ねた点の式を、行を導いた式に足す。例の無い境界からの差（boundRels）と事後条件の値は、この式から求めるので、
// 足さないと、重ねた点が成り立たない境界の値まで、行の条件に含めてしまう（境界の上限 - 数 = 1 の点を重ねた行が、
// 「上限が1以上」とだけ書かれる）。
func (d *rowDeriver) alsoHolds(m *vModel, eq *fNode) {
	if g := d.formulas[m]; g != nil {
		d.formulas[m] = fAndOf(g, eq)
	}
}

// 例の無い境界の項目か。
func (d *rowDeriver) freeBound(r vref) bool {
	b := d.k.b
	return r.item >= 0 && int(r.item) < len(b.items) && b.items[r.item].bound && !b.prep.exHas[r.item]
}

// 値の組で、x - y <= c が成り立つか。値の無い変数があれば偽。
func atomHolds(m *vModel, l lit) bool {
	x, okx := modelInt(m, l.x)
	y, oky := modelInt(m, l.y)
	return okx && oky && x-y <= l.c
}

// 行の値の組での、比べる式の x - y の値。補助の項目は、つながりで求める。
func (d *rowDeriver) atomDiff(m *vModel, l lit) (int64, bool) {
	x, okx := d.auxInt(m, l.x, 0)
	y, oky := d.auxInt(m, l.y, 0)
	return x - y, okx && oky
}

// 行の値の組での、項目か補助の項目の値。値の組に無い補助の項目は、つながりで計算する（一覧の外のものだけ）。
func (d *rowDeriver) auxInt(m *vModel, r vref, depth int) (int64, bool) {
	if v, ok := modelInt(m, r); ok {
		return v, true
	}
	items := d.k.b.items
	// 一覧の中の補助の項目（要素ごとの「数量に価格を掛けた数」）は、どの要素かが決まっていれば計算できる
	parent := int32(-1)
	if !r.count {
		parent = items[r.item].parent
	}
	if r.count || items[r.item].aux == 0 || parent >= 0 && r.copy == 0 || depth > 16 {
		return 0, false
	}
	ln := &d.k.b.links[items[r.item].aux-1]
	val := func(t linTerm) (int64, bool) {
		ref := t.ref
		if parent >= 0 && ref.item >= 0 && !ref.count && items[ref.item].parent == parent {
			ref.copy = r.copy
		}
		return d.auxInt(m, ref, depth+1)
	}
	switch {
	case ln.kind == linkListSum:
		// 一覧の要素ごとの式の合計。件数と要素の値は、値の組にある
		count, ok := modelInt(m, vref{item: ln.many, count: true})
		if !ok || count > maxCopies {
			return 0, false
		}
		var s int64
		for cp := int16(1); cp <= int16(count); cp++ {
			e := ln.c
			for _, t := range ln.ts {
				ref := t.ref
				if ref.item >= 0 && items[ref.item].parent == ln.many {
					ref.copy = cp
				}
				v, ok := d.auxInt(m, ref, depth+1)
				if !ok {
					return 0, false
				}
				e = satAdd(e, satMul(t.k, v))
			}
			s = satAdd(s, e)
		}
		return s, true
	case ln.kind == linkSum:
		s := ln.c
		for _, t := range ln.ts {
			v, ok := val(t)
			if !ok {
				return 0, false
			}
			s = satAdd(s, satMul(t.k, v))
		}
		return s, true
	case ln.kind == linkMul:
		a, ok1 := val(ln.ts[0])
		b, ok2 := val(ln.ts[1])
		return satMul(a, b), ok1 && ok2
	case isDivLink(ln.kind):
		x, ok := val(ln.ts[0])
		y := ln.c
		if len(ln.ts) > 1 {
			var oky bool
			if y, oky = val(ln.ts[1]); !oky {
				return 0, false
			}
		}
		if !ok {
			return 0, false
		}
		return divValue(ln.kind, x, y)
	}
	return 0, false
}

func modelInt(m *vModel, r vref) (int64, bool) {
	if r.item < 0 {
		return 0, true
	}
	for _, a := range m.ints {
		if a.ref == r {
			return a.v, true
		}
	}
	return 0, false
}

// 行の中身の鍵。元ごとに、ねらいの語と元を、項目の名前で書く（番号に依らない）。
// 元のねらいは、元の種類で決まる（重ねた範囲の端は、境界の行に重なっても「範囲の端」）。
func (d *rowDeriver) rowKeys(r *vValRow) []string {
	if r.aim == aimEach {
		return []string{r.aim.String() + "|" + r.note}
	}
	if len(r.cites) == 0 {
		k := r.aim.String()
		if r.path >= 0 {
			k += fmt.Sprintf("|path %d", r.path)
		}
		return []string{k}
	}
	var out []string
	for _, c := range r.cites {
		aim := r.aim
		switch c.kind {
		case citeAtom:
			aim = aimBound
		case citeEnd:
			aim = aimEnd
			if c.end == "under" || c.end == "over" {
				aim = aimInvalid
			}
		}
		out = append(out, aim.String()+"|"+d.citeText(c))
	}
	return out
}

func (d *rowDeriver) citeText(c vCite) string {
	b := d.k.b
	switch c.kind {
	case citeAtom:
		return atomText(b, c.atom)
	case citeEnd:
		return b.items[c.item].name + " " + c.end
	case citePrio, citeExt:
		pt := d.k.vl.points[c.point]
		dest := ""
		if c.dest >= 0 && int(c.dest) < len(pt.dests) {
			dest = pt.dests[c.dest]
		}
		return pt.label + " is " + dest
	case citeText:
		return b.items[c.item].name + " " + c.end
	case citeAfterEnd:
		return "after " + b.items[c.item].name + " " + c.end
	case citeAspect:
		return atomText(b, c.atom) + " " + c.end
	case citeCombo:
		var ps []string
		for i, a := range c.atoms {
			t := atomText(b, a)
			if !c.levels[i] {
				t += " inside"
			}
			ps = append(ps, t)
		}
		return strings.Join(ps, ", ")
	}
	return ""
}

// 等号の点を、項目の名前で書く。向きは名前の順に揃える。
func atomText(b *vBlock, a vAtom) string {
	x, y, c := refText(b, a.l.x), refText(b, a.l.y), a.l.c
	if y != "0" && (x == "0" || y < x) {
		x, y, c = y, x, -c
	}
	s := x
	if y != "0" {
		s += " - " + y
	}
	s += fmt.Sprintf(" = %d", c)
	if a.quant >= 0 {
		s = "any " + b.items[a.quant].name + ": " + s
	}
	return s
}

func refText(b *vBlock, r vref) string {
	if r.item < 0 {
		return "0"
	}
	it := &b.items[r.item]
	if r.count {
		return "count " + it.name
	}
	return it.name // 一覧の中の項目の名前は、一覧の名前を含む（明細.数）
}

// 割り算の補助の項目 q を読む、書いた比べる式の点（端数の切り替わりの行を、その点と重ねる）。
func (d *rowDeriver) divPoint(atoms []vAtom, q int32) (vAtom, bool) {
	for _, a := range atoms {
		if a.text == "" && a.quant < 0 && (a.l.x.item == q || a.l.y.item == q) {
			return a, true
		}
	}
	return vAtom{}, false
}

// 葉が補助の項目を含むか。
func (d *rowDeriver) hasAux(l lit) bool {
	items := d.k.b.items
	return l.x.item >= 0 && items[l.x.item].aux > 0 || l.y.item >= 0 && items[l.y.item].aux > 0
}

// 等号の点 x - y = c に整数の組が無いとき、条件 f の中で x - y がいちばん c に近い組（x - y = c - shift）。
// shift を倍々に広げて、x - y >= c - shift が解ける最小の幅を探し、二分探索で詰める。解けなかったら ok が偽。
func (d *rowDeriver) nearestInside(f *fNode, a vAtom) (solveResult, int64, bool) {
	l := a.l
	at := func(shift int64) solveResult {
		// x - y >= c - shift、つまり y - x <= shift - c
		g := leaf(lit{kind: lDiff, x: l.y, y: l.x, c: shift - l.c, ops: l.ops})
		if a.quant >= 0 {
			g = leaf(lit{kind: lQuant, many: a.quant, q: fAndOf(leaf(l), g)})
		}
		return d.solve(fAndOf(f, g))
	}
	lo, hi := int64(0), int64(1)
	for {
		r := at(hi)
		if r.status == solveSat {
			break
		}
		if r.status == solveUnknown || hi > 1<<40 {
			return solveResult{}, 0, false
		}
		lo, hi = hi, hi*2
	}
	for hi-lo > 1 {
		mid := lo + (hi-lo)/2
		switch at(mid).status {
		case solveSat:
			hi = mid
		case solveUnsat:
			lo = mid
		default:
			return solveResult{}, 0, false
		}
	}
	shifted := a
	shifted.l.c = l.c - hi
	r := d.solve(fAndOf(f, eqNode(shifted)))
	if r.status != solveSat {
		return solveResult{}, 0, false
	}
	return r, hi, true
}

// 点の並びに、葉が読む補助の項目のつながり（たどれるもの全部）が持つ、端数の切り替わりの点を足す。
func (d *rowDeriver) linkEnds(atoms []vAtom) []vAtom {
	items := d.k.b.items
	links := d.k.b.links
	var seen []int32
	var visit func(item int32)
	visit = func(item int32) {
		if item < 0 || items[item].aux == 0 || containsInt32(seen, item) {
			return
		}
		seen = append(seen, item)
		ln := &links[items[item].aux-1]
		for _, t := range ln.ts {
			visit(t.ref.item)
		}
		for _, e := range ln.ends {
			e.div = ln.res + 1
			atoms = append(atoms, e)
		}
	}
	n := len(atoms)
	for i := 0; i < n; i++ {
		if atoms[i].quant < 0 {
			visit(atoms[i].l.x.item)
			visit(atoms[i].l.y.item)
		}
	}
	return atoms
}

// or の下の比べる式の点ごとに、その点を含む、いちばん内側の or の側の条件を ctxs に入れる。or の下でない点は入れない。
// only には、点を含む側に、同じ or のほかの側の否定を足したもの。
func (d *rowDeriver) atomContexts(f *fNode, ctx, oc *fNode, ctxs, only map[vAtomKey]*fNode) {
	switch f.op {
	case fOr:
		for i, k := range f.kids {
			parts := []*fNode{k}
			for j, o := range f.kids {
				if j != i {
					parts = append(parts, negNode(o, d.k.b))
				}
			}
			d.atomContexts(k, k, fAndOf(parts...), ctxs, only)
		}
	case fAnd:
		for _, k := range f.kids {
			d.atomContexts(k, ctx, oc, ctxs, only)
		}
	case fLit:
		if ctx == nil {
			return
		}
		add := func(l lit, quant int32) {
			k := atomKey(vAtom{l: l, quant: quant}, false)
			if _, ok := ctxs[k]; !ok {
				ctxs[k] = ctx
				only[k] = oc
			}
		}
		switch f.lit.kind {
		case lDiff:
			add(f.lit, -1)
		case lQuant:
			// 集合の any の中の比べる式も、ほかの側が成り立たない組を先に試す
			for _, k := range f.lit.q.kidsOrSelf() {
				if k.op == fLit && k.lit.kind == lDiff {
					add(k.lit, f.lit.many)
				}
			}
		}
	}
}

// 行の値の組で、式 g が成り立つか（g の項目の値を、行の値に固めて解く）。
func (d *rowDeriver) rowHolds(m *vModel, g *fNode) bool {
	return d.solveQuiet(fAndOf(g, modelFix(d.k.b, m, nodeItems(g, nil)))).status == solveSat
}

// 境界の点を集める条件。条件の and の1つずつのうち、ほかの条件のもとでいつも成り立つ or を外す。
// or の側の1つが、ほかの条件から導けるか（ほかの条件と、その側の否定が両立しないか）で調べる。
func (d *rowDeriver) relevantParts(parts []*fNode) []*fNode {
	var cs []*fNode
	hasOr := false
	for _, p := range parts {
		for _, k := range fAndOf(p).kidsOrSelf() {
			cs = append(cs, k)
			hasOr = hasOr || k.op == fOr
		}
	}
	if !hasOr {
		return parts
	}
	var out []*fNode
	for i, c := range cs {
		if c.op == fOr {
			rest := make([]*fNode, 0, len(cs)-1)
			rest = append(rest, cs[:i]...)
			rest = append(rest, cs[i+1:]...)
			implied := false
			for _, k := range c.kids {
				if d.solveQuiet(fAndOf(append(append([]*fNode(nil), rest...), negNode(k, d.k.b))...)).status == solveUnsat {
					implied = true
					break
				}
			}
			if implied {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// and なら子、ほかは自分だけ。
func (n *fNode) kidsOrSelf() []*fNode {
	if n.op == fAnd {
		return n.kids
	}
	return []*fNode{n}
}

// 前の手順が作るレコードの、値を書かない項目がある行の値の組 m が、式 f を、その値が何であっても満たすか。ほかの行は真。
// 値の組が持つその項目の値は、解いた値で、テストする人は指定できない。行に点を重ねる前に確かめる。
func (d *rowDeriver) holdsForMade(m *vModel, f *fNode) bool {
	cm, ok := d.fullOf[m]
	return !ok || cm.ch == nil || len(cm.ch.free) == 0 || d.holdsForAny(f, m, cm.ch.free)
}
