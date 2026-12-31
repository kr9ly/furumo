package model

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値のブロックの検査（分岐点ごと）。
//
// 分岐点ごとに、分岐先の条件が重ならないか（重なるなら priority があるか）、
// どの分岐先の条件にも入らない値が無いかを、条件の式を解いて調べる。値の組は並べない。
// ほかに、例の値が要る項目に例があるか、操作で入れる値の範囲外の値を処理する分岐先があるか、
// untested の観点の名前が型に合うかを調べる。
//
// 式を葉の木に直す処理は、ブロックに書き込む（文字列の番号）ので、並行でない処理で済ませる（compileValues）。
// 検査はブロックごとに並行に動き、文を配列で返す。報告に書くのは、終わったあとに1か所で行う。

// 分岐先ごとの、条件の木。行の無い分岐先は nil。external の行だけの分岐先は extOnly。
type vDestCond struct {
	f       *fNode
	ext     bool
	extOnly bool
	hasRow  bool
}

// 条件の式を葉の木に直す。並行でない処理から呼ぶ。
func (m *Model) compileValues() {
	for _, d := range m.vals.top.prepareSolve() {
		m.errf(d.at, "%s", d.msg)
	}
	m.vals.top.assumeF = nil
	var divRows []divRow
	assumeSeen := map[*vExpr]bool{}
	for _, b := range m.vals.blocks {
		c := &compiler{b: b}
		flush := func(at syntax.Item) {
			// 式を葉の木に直せなかった（型の誤りなど）。残りで漏れや重なりを調べると、偽の報告になる
			m.vals.broken = m.vals.broken || len(c.errs) > 0
			// 同じ式から同じ文が何度も出る（範囲の端ごとに比べる式を作る）。1つの行に1回だけ出す
			var seen []string
			for _, msg := range c.errs {
				if containsString(seen, msg) {
					continue
				}
				seen = append(seen, msg)
				m.errf(at, "%s", msg)
			}
			c.errs = nil
		}
		for _, pi := range b.points {
			pt := m.vals.points[pi]
			for i := range pt.rows {
				r := &pt.rows[i]
				if r.expr != nil && !r.bad {
					c.at = r.decl
					b.rowExprs = append(b.rowExprs, r.expr)
					c.divisors = nil
					r.f = c.node(r.expr)
					b.rowF = append(b.rowF, r.f)
					if len(c.divisors) > 0 {
						divRows = append(divRows, divRow{at: r.decl, expr: r.expr, divisors: c.divisors})
					}
					flush(r.decl)
				}
			}
		}
		c.compileAfters(flush)
		flush(b.decl)
		b.assumeF = nil
		c.at = b.decl
		for _, a := range b.assumes {
			f := c.node(a)
			b.assumeF = append(b.assumeF, f)
			if pair, ok := m.vals.uniqueExpr[a]; ok {
				if m.vals.uniqueNode == nil {
					m.vals.uniqueNode = map[*fNode][2]int32{}
				}
				m.vals.uniqueNode[f] = pair
			}
		}
		flush(b.decl)
		for _, d := range c.compileRanges() {
			m.errf(d.at, "%s", d.msg)
		}
		flush(b.decl)
		for _, d := range m.vals.checkDivisors(b, divRows) {
			m.errf(d.at, "%s", d.msg)
		}
		for _, d := range m.vals.checkAssumeDivisors(b, assumeSeen) {
			m.errf(d.at, "%s", d.msg)
		}
		divRows = nil
	}
	// 正規表現と rule の例は、値の層の全体で1回だけ調べる
	for _, d := range append(m.vals.top.buildTextGroups(m.vals.textLinks()), m.vals.top.checkRuleExamples()...) {
		if d.note {
			m.notef(d.at, "%s", d.msg)
		} else {
			m.errf(d.at, "%s", d.msg)
		}
	}
	m.sumAfterItems()
	// 計算の補助の項目は、ここまでで全部作った。あとの処理（並行の処理を含む）は、引くだけにする
	m.vals.auxFrozen = true
}

// 文字列の項目のつながり。全部のブロックの条件の行、assume、after の式と、項目の例の文字列から集める。
func (vl *valueLayer) textLinks() []textLink {
	var out []textLink
	for _, b := range vl.blocks {
		for _, f := range b.rowF {
			out = textLinks(f, out)
		}
		for _, f := range b.assumeF {
			out = textLinks(f, out)
		}
		for _, a := range b.afters {
			for _, t := range a.tos {
				for _, f := range []*fNode{t.hiEq, t.hiGt, t.loEq, t.loLt} {
					out = textLinks(f, out)
				}
			}
			for _, x := range a.iss {
				out = textLinks(x.f, out)
			}
			// 文字列の項目に書く値は、書いた項目と同じまとまりにする（前の手順の値をつなぐ式が比べる）
			for _, t := range a.tos {
				switch v := t.val; {
				case vl.items[t.item].kind != vText || v.count || v.arith != nil || len(v.terms) > 0:
				case v.item >= 0:
					out = append(out, textLink{a: t.item, b: v.item})
				case v.str != nil:
					out = append(out, textLink{a: t.item, b: vl.top.internConst(*v.str), str: true})
				}
			}
		}
	}
	if p := vl.prep; p != nil {
		for i, id := range p.texID {
			if id >= 0 {
				out = append(out, textLink{a: int32(i), b: id, str: true})
			}
		}
	}
	return out
}

// 値のブロックを検査する。ブロックごとに並行に動かす。
// トップレベルの宣言は、項目ごとの検査（例、観点）を、1つのジョブで1回だけ行う。
// トップレベルの rule は、使うブロックごとに調べるので、同じ報告が重なる。同じ位置と文の報告は1つにする。
func (m *Model) checkValueBlocks() {
	blocks := append(append([]*vBlock(nil), m.vals.blocks...), m.vals.top)
	results := make([][]vDiag, len(blocks))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				results[j] = checkValueBlock(m.vals, blocks[j])
			}
		}()
	}
	for j := range blocks {
		jobs <- j
	}
	close(jobs)
	wg.Wait()
	type diagKey struct {
		at  syntax.Item
		msg string
	}
	done := map[diagKey]bool{}
	for _, ds := range results {
		for _, d := range ds {
			if done[diagKey{d.at, d.msg}] {
				continue
			}
			done[diagKey{d.at, d.msg}] = true
			if d.note {
				m.notef(d.at, "%s", d.msg)
			} else {
				m.errf(d.at, "%s", d.msg)
			}
		}
	}
}

// 1つのブロックの検査。ブロックと分岐点を読むだけ。
func checkValueBlock(vl *valueLayer, b *vBlock) []vDiag {
	k := &vChecker{vl: vl, b: b}
	if b == vl.top {
		k.examples()
		k.aspects()
		// 範囲外の値を処理する分岐先は、全部のブロックの分岐から探す
		ka := &vChecker{vl: vl, b: vl.all}
		ka.outsideOf(b.own)
		return append(k.out, ka.out...)
	}
	for _, pi := range b.points {
		k.point(vl.points[pi])
	}
	k.examples()
	k.aspects()
	k.outside()
	k.requiresNotes()
	k.ruleExamples()
	for _, a := range k.b.afters {
		// 読み替えた複製は、条件がもとと同じなので調べない
		if !a.variant {
			k.afterIs(a)
		}
	}
	return k.out
}

type vChecker struct {
	vl  *valueLayer
	b   *vBlock
	asm *vBlock // assume を読むブロック。nil なら b。経路の条件を解くときは、全部のブロック（vl.all）
	out []vDiag
	tc  textCache // 文字列の言語の結果。このブロックの検査の中だけで使う
	// 項目ごとの、その項目が出る条件の行（分岐点の順、行の順）。rowsOf が最初に使うときに作る。
	// 値の層の全体の項目の数に比例しないよう、map で持つ
	itemRows map[int32][]*vRow
}

// 項目 x が出る条件の行。項目ごとに全部の行を回らないよう、ブロックで1回だけ表を作る。
func (k *vChecker) rowsOf(x int32) []*vRow {
	if k.itemRows == nil {
		k.itemRows = map[int32][]*vRow{}
		var tmp []int32
		for _, pi := range k.b.points {
			pt := k.vl.points[pi]
			for ri := range pt.rows {
				r := &pt.rows[ri]
				if r.f == nil {
					continue
				}
				tmp = nodeItems(r.f, tmp[:0])
				for i, it := range tmp {
					// rule の引数の番号は負の数なので、表に入れない
					if it >= 0 && !containsInt32(tmp[:i], it) {
						k.itemRows[it] = append(k.itemRows[it], r)
					}
				}
			}
		}
	}
	return k.itemRows[x]
}

func (k *vChecker) solve(f *fNode) solveResult {
	return solveFormulaWith(k.b, f, maxSolveSteps, &k.tc)
}

func (k *vChecker) errf(at syntax.Item, format string, a ...any) {
	k.out = append(k.out, vDiag{at: at, msg: fmt.Sprintf(format, a...)})
}

func (k *vChecker) notef(at syntax.Item, format string, a ...any) {
	k.out = append(k.out, vDiag{at: at, msg: fmt.Sprintf(format, a...), note: true})
}

// 分岐先ごとの条件。
func (k *vChecker) conds(pt *vPoint) []vDestCond {
	cs := make([]vDestCond, len(pt.dests))
	var fs [][]*fNode = make([][]*fNode, len(pt.dests))
	for _, r := range pt.rows {
		c := &cs[r.dest]
		c.hasRow = true
		if r.expr == nil {
			c.ext = true
			continue
		}
		if r.f != nil {
			fs[r.dest] = append(fs[r.dest], r.f)
		}
	}
	for i := range cs {
		if len(fs[i]) > 0 {
			cs[i].f = fOrOf(fs[i]...)
		}
		cs[i].extOnly = cs[i].ext && cs[i].f == nil
	}
	return cs
}

// 式に、項目がつながる assume を足す。
func (k *vChecker) withAssumes(f *fNode) *fNode {
	ab := k.b
	if k.asm != nil {
		ab = k.asm
	}
	if len(ab.assumeF) == 0 {
		return f
	}
	// 式に出る項目は数個から十数個なので、小さい並びを線形に探す
	var tmp []int32
	have := nodeItems(f, nil)
	used := make([]bool, len(ab.assumeF))
	// 同じレコードと読む2件には、unique の行を当てない
	if len(k.vl.uniqueNode) > 0 {
		if same := samePairsIn(f, nil); len(same) > 0 {
			for i, a := range ab.assumeF {
				if pair, ok := k.vl.uniqueNode[a]; ok && slices.Contains(same, pair) {
					used[i] = true
				}
			}
		}
	}
	parts := []*fNode{f}
	for changed := true; changed; {
		changed = false
		for i, a := range ab.assumeF {
			if used[i] {
				continue
			}
			its := nodeItems(a, tmp[:0])
			hit := false
			for _, it := range its {
				if containsInt32(have, it) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
			used[i], changed = true, true
			for _, it := range its {
				if !containsInt32(have, it) {
					have = append(have, it)
				}
			}
			parts = append(parts, a)
		}
	}
	return fAndOf(parts...)
}

// 分岐点1つの検査。行の無い分岐先、重なり、漏れ。
func (k *vChecker) point(pt *vPoint) {
	cs := k.conds(pt)
	var missing []string
	for i, c := range cs {
		if !c.hasRow {
			missing = append(missing, fmt.Sprintf("%q", pt.dests[i]))
		}
	}
	if len(missing) > 0 {
		k.errf(pt.at, "%s of %q %s no condition. write a condition for every destination of %q, or write external with a reason", strings.Join(missing, ", "), pt.label, map[bool]string{true: "have", false: "has"}[len(missing) > 1], pt.label)
		return
	}
	// 重なり
	for i := range cs {
		if cs[i].f == nil {
			continue
		}
		for j := i + 1; j < len(cs); j++ {
			if cs[j].f == nil {
				continue
			}
			ordered := pt.prioX != "" || (containsInt32(pt.prio, int32(i)) && containsInt32(pt.prio, int32(j)))
			if ordered {
				continue
			}
			res := k.solve(k.withAssumes(fAndOf(cs[i].f, cs[j].f)))
			switch res.status {
			case solveSat:
				fix := "narrow the conditions"
				if pt.state == nil {
					fix = fmt.Sprintf("write priority for %q, or narrow the conditions", pt.label)
				}
				k.errf(pt.at, "the conditions of %q and %q of %q overlap, for example when %s. %s", pt.dests[i], pt.dests[j], pt.label, k.modelText(res.model), fix)
			case solveUnknown:
				k.notef(pt.at, "could not decide whether the conditions of %q and %q of %q overlap: %s", pt.dests[i], pt.dests[j], pt.label, k.whyOf(res))
			}
		}
	}
	// 漏れ
	var negs []*fNode
	for _, c := range cs {
		if c.f != nil {
			negs = append(negs, negNode(c.f, k.b))
		}
	}
	if len(negs) == 0 {
		return
	}
	res := k.solve(k.withAssumes(fAndOf(negs...)))
	switch res.status {
	case solveSat:
		k.errf(pt.at, "the conditions of %q do not cover every value, for example when %s. write a condition that handles it, or an assume that rules it out", pt.label, k.modelText(res.model))
	case solveUnknown:
		k.notef(pt.at, "could not decide whether the destinations of %q cover every value: %s", pt.label, k.whyOf(res))
	}
}

func (k *vChecker) whyText(w unknownWhy) string {
	switch w {
	case whySteps:
		return fmt.Sprintf("the search exceeded %d steps", maxSolveSteps)
	case whyVars:
		return fmt.Sprintf("more than %d items are compared together", maxDBMVars)
	case whyText:
		return fmt.Sprintf("comparing the regular expressions of a text item needs more than %d states", maxProductStates)
	case whyBranches:
		return fmt.Sprintf("a condition has more than %d branches joined by or, so not every branch was looked at", maxBranches)
	case whyUnbounded:
		return "the calculation multiplies or adds items without an upper end. give them an upper end in their range"
	case whySum:
		return fmt.Sprintf("a sum over a many was looked at only up to %d elements", maxCopies)
	case whyLarge:
		return fmt.Sprintf("a calculation reaches a value larger than %d", dMax)
	}
	return fmt.Sprintf("a many needs more than %d elements to be compared", maxCopies)
}

// 解けなかった理由の文。上の端の無い項目の計算は、端を書くべき項目を添える。
func (k *vChecker) whyOf(res solveResult) string {
	if res.why == whySum && len(res.unb) == 1 {
		name := k.b.items[res.unb[0]].name
		// 集合には、範囲を書く場所が無い
		if k.b.items[res.unb[0]].coll != "" {
			return fmt.Sprintf("the condition sums many %q. nothing was found with up to %d records, and more records were not looked at", name, maxCopies)
		}
		return fmt.Sprintf("the condition sums many %q, and only counts up to %d were looked at. give %q an upper end of %d or less in its range", name, maxCopies, name, maxCopies)
	}
	if res.why != whyUnbounded || len(res.unb) == 0 {
		return k.whyText(res.why)
	}
	var names []string
	for _, i := range res.unb {
		names = append(names, fmt.Sprintf("%q", k.b.items[i].name))
	}
	if len(names) == 1 {
		return fmt.Sprintf("%s has no upper end, and the condition calculates with it. give it an upper end in its range", names[0])
	}
	return fmt.Sprintf("%s have no upper end, and the condition calculates with them. give one of them an upper end in its range", strings.Join(names, " and "))
}

// 値の組を、文に出す形にする。
func (k *vChecker) modelText(m *vModel) string {
	var parts []string
	seenCopy := map[vref]bool{}
	for _, a := range m.ints {
		it := &k.b.items[a.ref.item]
		switch {
		case a.ref.count:
			parts = append(parts, fmt.Sprintf("count %q is %d", it.name, a.v))
		case a.ref.copy > 0:
			key := vref{item: a.ref.item}
			if seenCopy[key] {
				continue
			}
			seenCopy[key] = true
			parts = append(parts, fmt.Sprintf("%q of an element is %s", it.name, formatValue(it, a.v)))
		default:
			parts = append(parts, fmt.Sprintf("%q is %s", it.name, formatValue(it, a.v)))
		}
	}
	for _, a := range m.enums {
		it := &k.b.items[a.ref.item]
		if key := strings.Trim(it.name, existMark); it.src == srcExist && strings.Contains(key, ".") {
			// 関連端の条件（valrelcond.go）。成り立たない側は not を付ける
			name, target, _ := strings.Cut(key, "=")
			value := "null"
			if target != "" {
				value = target
			}
			not := ""
			if a.v == 0 {
				not = "not "
			}
			parts = append(parts, fmt.Sprintf("%q is %s%q", name, not, value))
			continue
		}
		if it.src == srcExist {
			state := "does not exist"
			if it.enum[a.v] == existYesText {
				state = "exists"
			}
			parts = append(parts, fmt.Sprintf("the record of %q %s", strings.Trim(it.name, existMark), state))
			continue
		}
		if it.src == srcState && (int(a.v) == len(it.enum)-1 || strings.HasPrefix(it.name, givenScopeMark)) {
			// 経路が読んでいない state（valstate.go の隠れた値）。文に出さない
			continue
		}
		if a.ref.copy > 0 {
			parts = append(parts, fmt.Sprintf("%q of an element is %s", it.name, it.enum[a.v]))
			continue
		}
		parts = append(parts, fmt.Sprintf("%q is %s", it.name, it.enum[a.v]))
	}
	texted := map[int32]bool{}
	for _, x := range m.texts {
		if texted[x.item] {
			continue
		}
		texted[x.item] = true
		parts = append(parts, fmt.Sprintf("%q is %q", k.b.items[x.item].name, x.s))
	}
	for _, o := range m.opaque {
		if o.key.kind != 0 && texted[o.key.a] {
			continue
		}
		parts = append(parts, k.opaqueText(o))
	}
	if len(parts) == 0 {
		return "any value"
	}
	return strings.Join(parts, " and ")
}

func (k *vChecker) opaqueText(o oAssign) string {
	verb := "holds"
	if !o.pos {
		verb = "does not hold"
	}
	key := o.key
	name := func(i int32) string { return k.b.items[i].name }
	switch key.kind {
	case 0:
		var args []string
		for _, a := range []int32{key.b, key.c, key.d} {
			if a >= 0 {
				args = append(args, name(a))
			}
		}
		return fmt.Sprintf("%s(%s) %s", k.b.rules[key.a].decl.Name, strings.Join(args, ", "), verb)
	case 1:
		return fmt.Sprintf("%q matches %q: %v", name(key.a), k.b.strs[key.b], o.pos)
	case 2:
		if o.pos {
			return fmt.Sprintf("%q is %q", name(key.a), name(key.b))
		}
		return fmt.Sprintf("%q is not %q", name(key.a), name(key.b))
	}
	if o.pos {
		return fmt.Sprintf("%q is %q", name(key.a), k.b.strs[key.b])
	}
	return fmt.Sprintf("%q is not %q", name(key.a), k.b.strs[key.b])
}

// 整数に直した値を、書いた形に戻す。
func formatValue(it *vItem, v int64) string {
	switch it.kind {
	case vEnum:
		if v >= 0 && int(v) < len(it.enum) {
			return it.enum[v]
		}
	case vMonth:
		y, mo := v/12, v%12
		if mo < 0 {
			y, mo = y-1, mo+12
		}
		return fmt.Sprintf("%04d-%02d", y, mo+1)
	case vDate:
		return time.Unix(v*86400, 0).UTC().Format("2006-01-02")
	case vTime:
		if it.unit == "second" {
			return fmt.Sprintf("%02d:%02d:%02d", v/3600, v/60%60, v%60)
		}
		return fmt.Sprintf("%02d:%02d", v/60, v%60)
	case vDatetime:
		if it.unit == "second" {
			return time.Unix(v, 0).UTC().Format("2006-01-02T15:04:05")
		}
		return time.Unix(v*60, 0).UTC().Format("2006-01-02T15:04")
	}
	return fmt.Sprint(v)
}

// 例の値が要る項目に、例があるか。例の値が範囲に入るか。
func (k *vChecker) examples() {
	p := k.b.prep
	for _, i := range k.b.own {
		it := &k.b.items[i]
		if it.bound || it.decl == nil {
			continue
		}
		var need string
		switch {
		case it.kind == vMany:
			if it.high == nil && !p.cntHas[i] {
				k.errf(it.decl, "many %q has no upper bound, so it needs an example of its count. write example count <number> in its { }", it.name)
			}
			continue
		case it.src == srcEnv && it.kind != vEnum:
			need = "comes from environment"
		case it.kind == vMonth:
			need = "is a month"
		case it.kind == vDate:
			need = "is a date"
		case it.kind == vTime:
			need = "is a time"
		case it.kind == vDatetime:
			need = "is a datetime"
		case it.kind == vInt && it.high == nil:
			need = "has no upper bound"
		}
		if it.kind == vText && p.texHas[i] {
			n := int64(len([]rune(p.tex[i])))
			if n < p.tlo[i] || (p.thiHas[i] && n > p.thi[i]) {
				k.errf(it.decl, "the example of %q is %q, which is %d characters long, outside %s", it.name, p.tex[i], n, k.rangeText(it))
			}
		}
		if need != "" && !p.exHas[i] && it.kind != vText {
			k.errf(it.decl, "item %q %s, so it needs an example. write example <value> in its { }", it.name, need)
		}
		if p.exHas[i] && it.kind != vEnum {
			lo, hi, ok := k.constRange(it)
			v := p.ex[i]
			if ok && (v < lo || v > hi) {
				k.errf(it.decl, "the example of %q is %s, outside its range", it.name, formatValue(it, v))
			}
		}
	}
	// 件数の例が、件数の範囲に入るか
	for _, i := range k.b.own {
		it := &k.b.items[i]
		if it.kind != vMany || !p.cntHas[i] || it.decl == nil {
			continue
		}
		lo, hi, _ := k.constRange(it)
		if v := p.cnt[i]; v < max(lo, 0) || v > hi {
			k.errf(it.decl, "the example of count %s is %d, outside its range", it.name, v)
		}
	}
}

// 範囲の両端が定数なら、その値。書いていない端は、とても小さい値と大きい値。
func (k *vChecker) constRange(it *vItem) (int64, int64, bool) {
	lo, hi := -dInf, dInf
	conv := func(o *vOperand) (int64, bool) {
		if o == nil {
			return 0, true
		}
		if o.item >= 0 || o.str != nil {
			return 0, false
		}
		kind, unit := it.kind, it.unit
		if kind == vMany {
			kind = vInt
		}
		v, msg := parseConst(o.lit, kind, unit)
		return v, msg == ""
	}
	if it.low != nil {
		v, ok := conv(it.low)
		if !ok {
			return 0, 0, false
		}
		lo = v
	}
	if it.high != nil {
		v, ok := conv(it.high)
		if !ok {
			return 0, 0, false
		}
		hi = v
	}
	return lo, hi, true
}

// 型ごとの観点の名前。untested に書けるのは、テストデータの行か検査を変えるものだけ（書いても効かない名前は、エラーにする）。
func aspectsOf(it *vItem) []string {
	switch it.kind {
	case vInt:
		return []string{"min", "max", "under", "over"}
	case vText:
		return []string{"min", "max", "under", "over", "empty"}
	case vMany:
		return []string{"none", "max"}
	case vMonth:
		return []string{"newyear"}
	case vDate:
		return []string{"monthend", "leapday", "newyear"}
	case vTime:
		return []string{"midnight"}
	case vDatetime:
		return []string{"monthend", "leapday", "newyear", "midnight"}
	case vEnum:
		return it.enum
	}
	return nil
}

// untested の観点の名前が、型に合うか。上限の無い一覧は、上限の観点を外す理由が要る。
func (k *vChecker) aspects() {
	for _, i := range k.b.own {
		it := &k.b.items[i]
		names := aspectsOf(it)
		for _, u := range it.untested {
			if !contains(names, u.Aspect) {
				k.errf(u, "%q is not an aspect of %s. write one of: %s", u.Aspect, it.name, strings.Join(names, ", "))
				continue
			}
			if (u.Aspect == "under" || u.Aspect == "over" || u.Aspect == "empty") && it.src != srcBy {
				k.errf(u, "%s is an aspect of an item entered by an actor. %q is not entered with by", u.Aspect, it.name)
			}
		}
		if it.kind == vMany && it.high == nil && it.decl != nil && !hasAspect(it, "max") {
			k.errf(it.decl, "many %q has no upper bound, so its aspect max has no value. write an upper bound, or write untested max with a reason", it.name)
		}
	}
}

func hasAspect(it *vItem, a string) bool {
	for _, u := range it.untested {
		if u.Aspect == a {
			return true
		}
	}
	return false
}

// 操作で入れる整数の項目について、範囲の1つ外の値を処理する分岐先があるか。
// 処理するとは、項目が範囲外の値のときにしか入らない、分岐先の条件の枝があること（receives）。
func (k *vChecker) outside() {
	k.outsideOf(k.b.own)
}

// 項目の並び its について、範囲外の値を処理する分岐先を、k.b の分岐から探す。
func (k *vChecker) outsideOf(its []int32) {
	for _, i := range its {
		it := &k.b.items[i]
		if it.src == srcBy && it.kind == vText && it.decl != nil {
			k.outsideText(int32(i))
			continue
		}
		if it.src != srcBy || it.kind != vInt || it.decl == nil {
			continue
		}
		var bad []string
		for _, side := range []struct {
			aspect string
			end    *vOperand
			delta  int64
		}{{"under", it.low, -1}, {"over", it.high, 1}} {
			if side.end == nil || hasAspect(it, side.aspect) {
				continue
			}
			ref, c, ok := k.endRef(it, side.end)
			if !ok {
				continue
			}
			got, unknown := k.receives(int32(i), ref, c, side.delta)
			if unknown != whyNone {
				k.notef(it.decl, "could not decide whether a branch receives %q at %s, outside %s: %s", it.name, endPlus(k.b, it, *side.end, side.delta), k.rangeText(it), k.whyText(unknown))
				continue
			}
			if !got {
				bad = append(bad, endPlus(k.b, it, *side.end, side.delta))
			}
		}
		if len(bad) > 0 {
			k.errf(it.decl, "item %q is entered by %q and can be %s, outside %s, but no branch handles it. add a branch that handles it, or write untested under / over with a reason", it.name, it.srcBy, strings.Join(bad, " or "), k.rangeText(it))
		}
	}
}

// 範囲の端を、変数と定数の組（端 = ref + c）にする。
func (k *vChecker) endRef(it *vItem, o *vOperand) (vref, int64, bool) {
	var add int64
	for _, t := range o.terms {
		n, msg := termValue(t, it.kind, it.unit)
		if msg != "" {
			return zeroRef, 0, false
		}
		add += n
	}
	if o.item >= 0 {
		return vref{item: o.item}, add, true
	}
	v, msg := parseConst(o.lit, it.kind, it.unit)
	if msg != "" {
		return zeroRef, 0, false
	}
	return zeroRef, v + add, true
}

func (k *vChecker) rangeText(it *vItem) string {
	s := func(o *vOperand) string {
		if o == nil {
			return ""
		}
		t := o.lit
		if o.item >= 0 {
			t = k.b.items[o.item].name
		}
		// 端の足し引きは、書いたとおりに付ける（0..貸し出しの上限 - 1）
		for _, tm := range o.terms {
			sign := "+"
			if tm.Sign < 0 {
				sign = "-"
			}
			t += fmt.Sprintf(" %s %d", sign, tm.N)
			if tm.Unit != "" {
				t += " " + tm.Unit
			}
		}
		return t
	}
	return s(it.low) + ".." + s(it.high)
}

// 項目 x を、範囲の端（ref + c）の外（delta）にした値を処理する枝があるか。
// 枝は、分岐先の条件を or で分けたもの（分岐先の行どうしと、式の中の or の子）。
// 処理する枝は、x が範囲の中では入れず、範囲外の値では入れる枝。範囲外だと分かって処理する分岐を探す。
func (k *vChecker) receives(x int32, ref vref, c, delta int64) (bool, unknownWhy) {
	var why unknownWhy
	var tmp []int32
	// 端の値が範囲に入ること（端が bound のとき、範囲が空でないこと）
	var rs []*fNode
	for _, l := range k.b.prep.ranges[x] {
		rs = append(rs, substItem(leaf(l), x, ref, c))
	}
	for _, r := range k.rowsOf(x) {
		{
			bs, all := branches(r.f)
			if !all {
				why = whyBranches
			}
			for _, br := range bs {
				if !containsInt32(nodeItems(br, tmp[:0]), x) {
					continue
				}
				in := k.solve(br)
				if in.status == solveUnknown {
					why = in.why
					continue
				}
				if in.status == solveSat {
					continue
				}
				out := k.solve(fAndOf(append(append([]*fNode(nil), rs...), substItem(br, x, ref, c+delta))...))
				switch out.status {
				case solveSat:
					return true, whyNone
				case solveUnknown:
					why = out.why
				}
			}
		}
	}
	return false, why
}

// 枝の数の上限。超えたら、一番上の or の子だけを枝にする。
const maxBranches = 64

// 式を or で分けた枝の並び（選言標準形）。枝が上限を超えたら、一番上の or の子を返し、all は偽。
func branches(n *fNode) ([]*fNode, bool) {
	if bs, ok := dnf(n); ok {
		return bs, true
	}
	if n.op == fOr {
		return n.kids, false
	}
	return []*fNode{n}, false
}

func dnf(n *fNode) ([]*fNode, bool) {
	switch n.op {
	case fOr:
		var out []*fNode
		for _, k := range n.kids {
			bs, ok := dnf(k)
			if !ok {
				return nil, false
			}
			out = append(out, bs...)
			if len(out) > maxBranches {
				return nil, false
			}
		}
		return out, true
	case fAnd:
		out := []*fNode{nTrue}
		for _, k := range n.kids {
			bs, ok := dnf(k)
			if !ok || len(out)*len(bs) > maxBranches {
				return nil, false
			}
			var next []*fNode
			for _, a := range out {
				for _, b := range bs {
					next = append(next, fAndOf(a, b))
				}
			}
			out = next
		}
		return out, true
	}
	return []*fNode{n}, true
}

// 式の中の項目 x を、ref + c に置き換える。
func substItem(n *fNode, x int32, ref vref, c int64) *fNode {
	switch n.op {
	case fAnd, fOr:
		ks := make([]*fNode, len(n.kids))
		for i, kd := range n.kids {
			ks[i] = substItem(kd, x, ref, c)
		}
		if n.op == fAnd {
			return fAndOf(ks...)
		}
		return fOrOf(ks...)
	case fLit:
		l := n.lit
		switch l.kind {
		case lDiff:
			if l.x.item == x && !l.x.count && l.x.copy == 0 {
				l.x = ref
				l.c -= c
			}
			if l.y.item == x && !l.y.count && l.y.copy == 0 {
				l.y = ref
				l.c += c
			}
			if l.x == l.y {
				if l.c >= 0 {
					return nTrue
				}
				return nFalse
			}
		case lQuant:
			l.q = substItem(l.q, x, ref, c)
		}
		return leaf(l)
	}
	return n
}

// まだ検査しない構文の名前。書いた順でなく、決まった順に並べる。
func (b *vBlock) uncheckedSyntax() []string {
	var owner bool
	for _, d := range b.decl.Items {
		if _, ok := d.(*syntax.Owner); ok {
			owner = true
		}
	}
	var out []string
	for _, x := range []struct {
		on   bool
		name string
	}{{owner, "owner"}} {
		if x.on {
			out = append(out, x.name)
		}
	}
	return out
}

func (b *vBlock) itemOfOperand(o vOperand) *vItem {
	if o.item >= 0 && int(o.item) < len(b.items) {
		return &b.items[o.item]
	}
	return nil
}

// 「a, b and c」の形につなぐ。
func joinAnd(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// 操作で入れる text の項目について、文字の数の範囲外の値（下の端の1つ下、上の端の1つ上、空）を処理する枝があるか。
// 読み方は int と同じ。範囲の中では入れず、その文字の数でなら入れる枝を探す。
func (k *vChecker) outsideText(x int32) {
	it := &k.b.items[x]
	p := k.b.prep
	lo := p.tlo[x]
	type side struct {
		aspect string
		n      int64
		text   string
	}
	var sides []side
	if lo >= 2 {
		sides = append(sides, side{"empty", 0, "empty"})
	}
	if lo >= 1 {
		sides = append(sides, side{"under", lo - 1, fmt.Sprintf("%d characters long", lo-1)})
	}
	if p.thiHas[x] {
		sides = append(sides, side{"over", p.thi[x] + 1, fmt.Sprintf("%d characters long", p.thi[x]+1)})
	}
	var bad, aspects []string
	for _, sd := range sides {
		if hasAspect(it, sd.aspect) {
			continue
		}
		got, why := k.receivesText(x, sd.n)
		if why != whyNone {
			k.notef(it.decl, "could not decide whether a branch receives %q %s, outside %s: %s", it.name, sd.text, k.rangeText(it), k.whyText(why))
			continue
		}
		if !got {
			bad, aspects = append(bad, sd.text), append(aspects, sd.aspect)
		}
	}
	if len(bad) > 0 {
		k.errf(it.decl, "item %q is entered by %q and can be %s, outside %s, but no branch handles it. add a branch that handles it, or write untested %s with a reason", it.name, it.srcBy, strings.Join(bad, " or "), k.rangeText(it), strings.Join(aspects, " / "))
	}
}

// 文字列の項目 x を、文字の数 n にしたときにだけ入れる枝があるか。
func (k *vChecker) receivesText(x int32, n int64) (bool, unknownWhy) {
	var why unknownWhy
	var tmp []int32
	for _, r := range k.rowsOf(x) {
		{
			bs, all := branches(r.f)
			if !all {
				why = whyBranches
			}
			for _, br := range bs {
				if !containsInt32(nodeItems(br, tmp[:0]), x) {
					continue
				}
				in := k.solve(br)
				if in.status == solveUnknown {
					why = in.why
					continue
				}
				if in.status == solveSat {
					continue
				}
				out := solveFormulaFix(k.b, br, maxSolveSteps, &k.tc, x, n)
				switch out.status {
				case solveSat:
					return true, whyNone
				case solveUnknown:
					why = out.why
				}
			}
		}
	}
	return false, why
}

// 式の無い rule（describe と requires だけの rule）を、値の条件が満たす側で読むなら example、満たさない側（not）で読むなら
// example not が要る。無ければエラー（2026-12-29）。furumoは、どの値が満たすかを知らないので、テストデータの値を、書く側の例から取る。
// 例が無いと、満たさない側のテストケースにも、項目の example（満たすかもしれない値）が入っていた。
func (k *vChecker) ruleExamples() {
	b := k.b
	need := map[int32]*[2]bool{} // rule ごとの、満たす側と満たさない側で読むか
	var visit func(n *fNode)
	visit = func(n *fNode) {
		if n == nil {
			return
		}
		switch n.op {
		case fAnd, fOr:
			for _, kd := range n.kids {
				visit(kd)
			}
		case fLit:
			l := n.lit
			switch l.kind {
			case lOpaque:
				if l.key.kind == 0 {
					s := need[l.key.a]
					if s == nil {
						s = &[2]bool{}
						need[l.key.a] = s
					}
					if l.pos {
						s[0] = true
					} else {
						s[1] = true
					}
				}
			case lQuant:
				visit(l.q)
			}
		}
	}
	for _, f := range b.rowF {
		visit(f)
	}
	for _, ri := range b.useRules {
		rl := b.rules[ri]
		s := need[ri]
		if s == nil || rl.body != nil {
			continue
		}
		var has [2]bool
		for _, it := range rl.decl.Items {
			if e, ok := it.(*syntaxValueExample); ok {
				if e.Not {
					has[1] = true
				} else {
					has[0] = true
				}
			}
		}
		if s[0] && !has[0] {
			k.errf(rl.decl, "rule %q has no expression, so furumo cannot tell which value satisfies it. write example <value> in its { }", rl.decl.Name)
		}
		if s[1] && !has[1] {
			k.errf(rl.decl, "rule %q has no expression, so furumo cannot tell which value does not satisfy it. write example not <value> in its { }", rl.decl.Name)
		}
	}
}

// 中身の分からない rule（中身の式も requires も無いもの）を、正規表現の条件もかかる項目に使っていれば、警告する。
// 前提を書かないと、正規表現に当てはまらないのに rule を満たす値の組を作れてしまう。
// 前提が無いことが正しい場合もある（「登録済み」と「形が正しい」が独立なとき）ので、エラーにしない。
func (k *vChecker) requiresNotes() {
	b := k.b
	ruleItems := make([][]int32, len(b.rules)) // rule ごとの、渡された項目
	pats := map[int32][]int32{}                // 項目ごとの、正規表現の文字列の番号
	var visit func(n *fNode)
	visit = func(n *fNode) {
		if n == nil {
			return
		}
		switch n.op {
		case fAnd, fOr:
			for _, kd := range n.kids {
				visit(kd)
			}
		case fLit:
			l := n.lit
			switch l.kind {
			case lOpaque:
				switch l.key.kind {
				case 0:
					for _, a := range []int32{l.key.b, l.key.c, l.key.d} {
						if a >= 0 && !containsInt32(ruleItems[l.key.a], a) {
							ruleItems[l.key.a] = append(ruleItems[l.key.a], a)
						}
					}
				case 1:
					if !containsInt32(pats[l.key.a], l.key.b) {
						pats[l.key.a] = append(pats[l.key.a], l.key.b)
					}
				}
				visit(l.req)
			case lQuant:
				visit(l.q)
			}
		}
	}
	for _, f := range b.rowF {
		visit(f)
	}
	for _, f := range b.assumeF {
		visit(f)
	}
	for _, ri := range b.useRules {
		rl := b.rules[ri]
		if rl.body != nil || len(rl.req) > 0 {
			continue
		}
		done := false
		for _, it := range ruleItems[ri] {
			for _, pi := range pats[it] {
				if g := b.textGroup(it); done || g == nil || g.rx[pi] == nil {
					continue
				}
				done = true
				if q := b.strRule[pi]; q != nil {
					k.notef(rl.decl, "rule %q says nothing about %q, so a value can satisfy %q without matching %q. if one implies the other, write requires", rl.decl.Name, q.decl.Name, rl.decl.Name, b.strs[pi])
				} else {
					k.notef(rl.decl, "rule %q says nothing about %q matching %q, so a value can satisfy %q without matching it. if one implies the other, write requires", rl.decl.Name, b.items[it].name, b.strs[pi], rl.decl.Name)
				}
			}
		}
	}
}

// 項目で割る割り算を含む行。
type divRow struct {
	at       syntax.Item
	expr     *vExpr
	divisors []vOperand
}

// 割る項が、行の条件のうち割り算を含まない部分と assume のもとで、0になりうれば、エラー。
// 0で割った値は無いので、その値の組で、分岐先の条件が真か偽かを言えない。並行でない準備（compileValues）から呼ぶ。
func (vl *valueLayer) checkDivisors(b *vBlock, rows []divRow) []vDiag {
	var out []vDiag
	k := &vChecker{vl: vl, b: b}
	for _, r := range rows {
		others := divFreeParts(b, r.expr)
		for _, d := range r.divisors {
			if msg, ok := divZeroMsg(b, d, func(zero *fNode) solveResult {
				return k.solve(k.withAssumes(fAndOf(append(append([]*fNode(nil), others...), zero)...)))
			}); ok {
				out = append(out, vDiag{at: r.at, msg: msg})
			}
		}
	}
	return out
}

// assume の中の割り算。assume の式を and で分けたうちの割り算を含まない部分と、ほかの assume のもとで、割る項が0になりうれば、エラー。
// 解く部分は、割る項が0の値の組を「成り立たない」とするので、黙って値の組が検査から外れる（漏れを見逃す向き）。
func (vl *valueLayer) checkAssumeDivisors(b *vBlock, seen map[*vExpr]bool) []vDiag {
	var out []vDiag
	k := &vChecker{vl: vl, b: b}
	for i, a := range b.assumes {
		if a == nil || seen[a] {
			continue
		}
		c := &compiler{b: b}
		c.node(a)
		if len(c.divisors) == 0 {
			continue
		}
		seen[a] = true
		base := divFreeParts(b, a)
		for j, f := range b.assumeF {
			if j != i && j < len(b.assumes) && !divides(b, b.assumes[j]) {
				base = append(base, f)
			}
		}
		at := vl.assumeAt[a]
		if at == nil {
			at = b.decl
		}
		for _, d := range c.divisors {
			if msg, ok := divZeroMsg(b, d, func(zero *fNode) solveResult {
				return k.solve(fAndOf(append(append([]*fNode(nil), base...), zero)...))
			}); ok {
				out = append(out, vDiag{at: at, msg: msg})
			}
		}
	}
	return out
}

// 式が、項目で割る割り算を含むか。
func divides(b *vBlock, x *vExpr) bool {
	c := &compiler{b: b}
	c.node(x)
	return len(c.divisors) > 0
}

// 式を and で分けたうち、項目で割る割り算を含まない部分を、葉の木に直したもの。
func divFreeParts(b *vBlock, x *vExpr) []*fNode {
	var out []*fNode
	for _, p := range conjuncts(x) {
		c := &compiler{b: b}
		f := c.node(p)
		if len(c.divisors) == 0 && len(c.errs) == 0 {
			out = append(out, f)
		}
	}
	return out
}

// 割る項 d が0になる式を作り、solve で解いて、0になりうれば文を返す。一覧の要素で割るなら、0の要素がある（any）。
func divZeroMsg(b *vBlock, d vOperand, solve func(*fNode) solveResult) (string, bool) {
	zero, many, ok := divZero(b, d)
	if !ok || solve(zero).status != solveSat {
		return "", false
	}
	c := &compiler{b: b}
	switch {
	case d.count && d.arith == nil && len(d.terms) == 0:
		return fmt.Sprintf("%q can have 0 elements here, and the condition divides by its count. write the case of 0 elements as a condition joined by and, or as another branch", b.items[d.item].name), true
	case many >= 0:
		return fmt.Sprintf("%q can be 0 in an element of %q, and the condition divides by it. write the case of 0 as a condition (for example all %s >= 1), or as another branch", c.name(d), b.items[many].name, c.name(d)), true
	}
	return fmt.Sprintf("%q can be 0 here, and the condition divides by it. write the case of 0 as a condition joined by and, or as another branch", c.name(d)), true
}

// 割る項 d が0になる式。一覧の中の項目を含めば、any の葉にする。
func divZero(b *vBlock, d vOperand) (*fNode, int32, bool) {
	c := &compiler{b: b}
	many := int32(-1)
	walkArith(d, func(o vOperand) {
		if it := c.itemOf(o); it != nil && it.parent >= 0 && !o.count {
			many = it.parent
		}
	})
	if many < 0 {
		f := c.compare("is", d, vOperand{item: -1, lit: "0"}, "")
		return f, -1, len(c.errs) == 0
	}
	c.inQuant++
	q := c.compare("is", d, vOperand{item: -1, lit: "0"}, "any")
	c.inQuant--
	return leaf(lit{kind: lQuant, all: false, q: q, many: many}), many, len(c.errs) == 0
}

// f の「かつ」の中の、同じレコードの目印の葉の、2件の項目。
func samePairsIn(f *fNode, out [][2]int32) [][2]int32 {
	switch {
	case f == nil:
	case f.op == fAnd:
		for _, k := range f.kids {
			out = samePairsIn(k, out)
		}
	case f.op == fLit && f.lit.kind == lOpaque && f.lit.key.kind == opaqueSame:
		out = append(out, [2]int32{f.lit.key.a, f.lit.key.b})
	}
	return out
}
