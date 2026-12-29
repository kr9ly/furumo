package model

import (
	"slices"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 同値分割の表を、分岐点（判断、呼び出し、状態）ごとに分けて出す（2026-12-29）。
// 1行は値のブロックの条件の1つで、行の持ち主は分岐点である。結果の列には、その条件が成り立つときの分岐点の結果を書く。
// 操作の期待結果は、ほかの判断、state、呼び出しの結果も合わせて決まるので、1行に1つに決まらない。デシジョンテーブルと
// シナリオテスト仕様書に書く。

// 分岐点 pt の分岐先 d が、書いた人が断る結果と宣言した fail か（判断の fail、operation と entry のエラー）。state の値は断らない。
func (m *Model) outcomeFails(pt *vPoint, d int32) bool {
	if pt.state != nil {
		return false
	}
	sys := m.Systems[pt.call[0]]
	if sys == nil {
		return false
	}
	name := pt.dests[d]
	var items []syntax.Item
	if dd := sys.Decisions[pt.call[1]]; dd != nil {
		items = dd.Items
	} else if op := sys.Operations[pt.call[1]]; op != nil {
		items = op.Items
	}
	for _, it := range items {
		if o, ok := it.(*syntax.Outcome); ok && o.Name == name {
			return o.Fail
		}
	}
	fail := false
	if e := sys.Entries[pt.call[1]]; e != nil {
		m.collectReturns(e.Body, scope{sys: sys}, func(ret *syntax.Return) {
			if ret.Name == name && ret.Fail {
				fail = true
			}
		})
	}
	return fail
}

// 表の結果の列の文。判断は結果の名前、呼び出しは期待結果と同じ「…を返す」、state は事前条件と同じ値の describe（無ければ名前）。
func (m *Model) outcomeText(pt *vPoint, d int32) string {
	name := pt.dests[d]
	if pt.state != nil {
		for _, v := range pt.state.Values {
			if v.Name == name {
				return orName(describeIn(v.Items), name)
			}
		}
		return name
	}
	fail := m.outcomeFails(pt, d)
	if pt.decision {
		if fail {
			return "エラー「" + name + "」"
		}
		return "「" + name + "」"
	}
	if fail {
		return "エラー「" + name + "」を返す"
	}
	return "「" + name + "」を返す"
}

// 分岐点の表の前に置く文。判断は describe（無ければ名前）、呼び出しは事前条件と同じ言い方、state は「entityのstate」。
func (m *Model) pointCaption(pt *vPoint) string {
	switch {
	case pt.state != nil:
		return "状態: " + strings.ReplaceAll(pt.label, ".", "の")
	case pt.decision:
		name := pt.call[1]
		if sys := m.Systems[pt.call[0]]; sys != nil {
			if d := sys.Decisions[name]; d != nil {
				name = orName(describeIn(d.Items), name)
			}
		}
		return "判断: " + name
	}
	return "呼び出し: " + m.partyText(pt.call[0]) + "の「" + m.remoteText(pt.call[:]) + "」"
}

// テストケース c が、この同値パーティションの分岐先を通るか。範囲の組は、期待結果の文で決める（範囲の組は分岐点に属さない）。
func (p *vPartition) reaches(c vTestCase, point int32) bool {
	if p.point >= 0 {
		return c.passes(p.point, p.dest)
	}
	return c.expectOf(point) == p.expect
}

// 行を、分岐点ごとに、操作が確かめる順（order）に並べる。範囲の組は最後。分岐点の中は、いまの並びのまま。
func byPoint(list []vPartition, order []int32) {
	rank := map[int32]int{}
	for i, p := range order {
		rank[p] = i
	}
	at := func(p *vPartition) int {
		if p.point < 0 {
			return len(order)
		}
		return rank[p.point]
	}
	sort.SliceStable(list, func(a, b int) bool { return at(&list[a]) < at(&list[b]) })
}

// 同値パーティションの条件を確かめるテストデータの行の、IDの例。無ければ「-」。
// 行は、テストケースがその分岐先を通り、行の値が条件を満たすもの。テストケースがその分岐点で分岐先を1つに決めていなければ、
// 行の値で条件が成り立つと言えるものだけ（見本のネットショップのカートの中身のように、どの行も値を決めていなければ「-」）。代表値の行を境界値の行より先にし、そのあとはテストデータの並び（テストケースの順、記号の順）。
func (m *Model) exampleID(s vSectionRows, p *vPartition, ids map[[2]int]string) string {
	id, _ := m.exampleOf(s, p, ids)
	return id
}

// テストデータIDの例が無い理由。
type noExample uint8

const (
	exampleFound noExample = iota
	// テストケースが分岐先を通らないか、通るテストケースの行の値が条件を満たさない
	noDataMeets
	// 分岐先を通るテストケースはあるが、どのテストケースも、その分岐で分岐先を1つに決めていない（テストデータが値を決めていない）
	noDataSets
)

// exampleID と、例が無いときの理由。
func (m *Model) exampleOf(s vSectionRows, p *vPartition, ids map[[2]int]string) (string, noExample) {
	if p.point < 0 || p.nocase {
		return "-", noDataMeets
	}
	passN, onlyN := 0, 0
	best, bestG, bestI := "", -1, -1
	better := func(g, i int) bool {
		if bestG < 0 {
			return true
		}
		x, y := &s.blocks[g].rows[i], &s.blocks[bestG].rows[bestI]
		if (x.aim == aimRep) != (y.aim == aimRep) {
			return x.aim == aimRep
		}
		if x.tcase != y.tcase {
			return x.tcase < y.tcase
		}
		return x.sub < y.sub
	}
	for g := range s.blocks {
		for i := range s.blocks[g].rows {
			r := &s.blocks[g].rows[i]
			id := ids[[2]int{g, i}]
			if id == "" || r.model == nil || !s.cases[r.tcase].passes(p.point, p.dest) {
				continue
			}
			passN++
			only := false
			for _, h := range s.cases[r.tcase].hits {
				if h.point == p.point && h.dests == 1<<uint(p.dest) {
					only = true
				}
			}
			// 行の値（始める前の値）で条件を確かめる。after のあとの値を読む条件（代入した判断）は、行の値では確かめられないので、
			// テストケースが分岐先を1つに決めていれば満たすとする
			if only {
				onlyN++
			}
			if s.cases[r.tcase].substAt(p.point) {
				if !only {
					continue
				}
			} else if p.expr != nil {
				h, ok := m.simpleHolds(p.expr, r.model)
				if ok && !h || !ok && !only {
					continue
				}
			} else if !only {
				continue
			}
			if better(g, i) {
				best, bestG, bestI = id, g, i
			}
		}
	}
	if best == "" {
		if passN > 0 && onlyN == 0 {
			return "-", noDataSets
		}
		return "-", noDataMeets
	}
	return best, exampleFound
}

// テストで区別できない分岐点の、表のすぐ下の文。
const sameResultText = "この分岐のどの結果でも、期待結果と事後条件が同じになる。テストでは、どの結果になったかを区別できない"

// 同値分割の表。分岐点ごとに1つの表と、その前に分岐点の文。範囲の組は、最後の「入れる値の範囲」の表。
func (m *Model) partitionBlocks(s vSectionRows, parts []vPartition, ids map[[2]int]string, same []int32) []view.Block {
	var bs []view.Block
	for i := 0; i < len(parts); {
		j := i
		for j < len(parts) && parts[j].point == parts[i].point {
			j++
		}
		var b view.Block
		if pi := parts[i].point; pi >= 0 {
			t := &view.Table{Columns: []string{"ID", "区分", "データ項目", "条件", "結果", "テストデータIDの例"}}
			for k := i; k < j; k++ {
				p := &parts[k]
				t.Rows = append(t.Rows, []string{p.id, p.kindText(), p.name, p.text, p.result, m.exampleID(s, p, ids)})
			}
			b = view.Block{Text: []string{m.pointCaption(m.vals.points[pi])}, Table: t}
		} else {
			skip := false
			for k := i; k < j; k++ {
				skip = skip || parts[k].skip != nil
			}
			t := &view.Table{Columns: []string{"ID", "区分", "データ項目", "条件"}}
			if skip {
				t.Columns = append(t.Columns, "テスト対象外の理由")
			}
			for k := i; k < j; k++ {
				p := &parts[k]
				row := []string{p.id, p.kindText(), p.name, p.text}
				if skip {
					reason := "-"
					if p.skip != nil {
						reason = p.skipText
					}
					row = append(row, reason)
				}
				t.Rows = append(t.Rows, row)
			}
			b = view.Block{Text: []string{"入れる値の範囲"}, Table: t}
		}
		if len(bs) == 0 {
			b.Title = "同値分割"
		}
		bs = append(bs, b)
		if pi := parts[i].point; pi >= 0 && containsInt32(same, pi) {
			bs = append(bs, view.Block{Text: []string{sameResultText}})
		}
		i = j
	}
	return bs
}

// 同じ usecase と from の untested に流れ込む経路のうち、分岐点 pi の分岐先 d を通るものの untested の文。書いた順に、重ねずに返す。
// untested は、操作の結果（entry の結果）で書くことが多く、その中の判断や state の分岐とは名前が違うので、経路で引く（2026-12-30）。
// hits は untested の文ごとに1回だけ求めて、cache に持つ
func (m *Model) untestedOf(pm *pathMaps, u *syntax.Usecase, from *syntax.From, pi, d int32, cache map[*syntax.Scenario][][]pathHit) []*syntax.Scenario {
	var out []*syntax.Scenario
	for i := range m.untestedSeqs {
		sq := &m.untestedSeqs[i]
		if sq.usecase != u || sq.from != from || slices.Contains(out, sq.scen) {
			continue
		}
		hs, ok := cache[sq.scen]
		if !ok {
			for k := range sq.all {
				h, _, _ := m.pathHitsOf(pm, sq, &sq.all[k])
				hs = append(hs, h)
			}
			cache[sq.scen] = hs
		}
		found := false
		for _, h := range hs {
			for _, x := range h {
				found = found || x.point == pi && x.dests&(1<<uint(d)) != 0
			}
		}
		if found {
			out = append(out, sq.scen)
		}
	}
	return out
}

// 操作 from の、分岐 label の分岐先 dest の when に書いた never のうち、値の条件でどの経路も届かないと解けたもの。
// 同じ分岐先に never を書いた経路が2つ以上あれば、全部が解けたときだけ返す。無ければ nil。
func (m *Model) ruledOutNever(from *syntax.From, label, dest string) *syntax.Never {
	var out *syntax.Never
	for i := range m.neverEnds {
		ne := &m.neverEnds[i]
		if ne.from != from || ne.target != label || ne.result != dest {
			continue
		}
		if !m.neverRuledOut[ne.nv] {
			return nil
		}
		if out == nil {
			out = ne.nv
		}
	}
	return out
}

// 境界値分析とデシジョンテーブルが使う同値パーティション。テストケースが通らない分岐先の行は、テストデータが無いので使わない。
func partsWithCases(parts []vPartition) []vPartition {
	var out []vPartition
	for _, p := range parts {
		if !p.nocase {
			out = append(out, p)
		}
	}
	return out
}
