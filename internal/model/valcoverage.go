package model

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テスト条件のカバレッジ。1つの system のテストの、ユースケースのトリガー1つ分。
// カバレッジアイテムは、テスト設計仕様書の同値パーティション、境界値（2値境界値分析）、デシジョンテーブルのルール。
// それぞれを、テストデータの行がカバーするかで数える。テストデータは、全部をカバーするように導くので、
// カバーしないのは、テスト対象外（untested）のものだけ。上限で解けなかったテストケースは、行が欠けているかもしれないので、別に報告する。
// E2Eテストのテストデータは数えない。境界値は、各 system のテストで確かめる。
type ValueCoverage struct {
	System  string
	Usecase string
	From    string // Coverage と同じ書き方
	// カバレッジアイテムの数と、テストデータがカバーする数
	Partitions, PartitionsCovered int
	Boundaries, BoundariesCovered int
	Rules, RulesCovered           int
	// テストデータに行はあるが、カバレッジアイテムが無い節（Gaps だけを報告する）
	NoItems bool
	Gaps    []ValueGap
	// 全部の分岐先で期待結果と事後条件が同じなので、テストでは結果を区別できない判断（2026-12-29。テスト条件は数える）
	SameResult []string
	// create [*] の元の集合の、値の違う2件を作れなかったテストケースの番号。テストデータに、2件以上の行が無い
	EachUnmet []string
}

// カバーしていないカバレッジアイテム、または、カバーしたかを確かめられなかったもの。furumospecの箇所ごとに1つ。
type ValueGap struct {
	File string
	Line int
	Kind string // untested、infeasible、unsolved、no-exact、unprepared（データソースの一部がテスト対象でないので、準備できない項目）
	// untested の観点（under、over、max）。書いた行が untested でなければ空
	Aspect string
	// untested の理由、または、unsolved の scenario の名前
	Reason string
	// カバーしていないもの（同値パーティションのIDと条件の文、境界値の文、組み合わせの文）
	Partitions []string
	Values     []string
}

// ValueCoverage は、テスト条件のある system ごとに、テスト条件のカバレッジを返す。見る範囲（SetScope）は、終わったら元に戻す。
func (m *Model) ValueCoverage() []ValueCoverage {
	out, _ := m.ValueCoverageAndGaps()
	return out
}

// ValueCoverageAndGaps は、ValueCoverage と、SystemValueGaps を返す。テストデータの行を、system ごとに1回だけ導く。
func (m *Model) ValueCoverageAndGaps() ([]ValueCoverage, []E2EValueGap) {
	if m.vals == nil || len(m.vals.blocks) == 0 {
		return nil, nil
	}
	saved := m.scope
	defer func() { m.scope = saved }()
	var out []ValueCoverage
	var gaps []E2EValueGap
	for _, name := range sortedKeys(m.Systems) {
		if !m.hasContent(m.Systems[name]) {
			continue
		}
		m.scope = map[string]bool{name: true}
		secs := m.valueRows(nil)
		out = append(out, m.valueCoverageIn(name, secs)...)
		gaps = append(gaps, m.stepValueGaps(name, secs)...)
	}
	return out, gaps
}

func (m *Model) valueCoverageIn(system string, secs []vSectionRows) []ValueCoverage {
	var out []ValueCoverage
	// 文を書く道具と呼び出しの一覧は、節の Model ごとに1回作る（名前を付けた項目の無い節は、全部が同じ Model）
	var made *Model
	var rw *rowWriter
	var calls map[[2]string]bool
	var near map[int32]bool
	for _, s := range secs {
		m := s.m
		vl := m.vals
		if m != made {
			made, rw, calls = m, newRowWriter(vl), m.outgoingCalls()
			near = m.nearItems(calls)
		}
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
		// 上限で解けなかったテストケース。行が1つも導けなかった節でも、報告する（黙って節を落とさない）
		var unsolved []int
		for _, b := range s.blocks {
			unsolved = append(unsolved, b.unsolved...)
		}
		sort.Ints(unsolved)
		ids := map[[2]int]string{}
		_, tbl := m.valueTable(s, rw, calls, near, ids)
		rows := tbl != nil && len(tbl.Rows) > 0
		if !rows && len(unsolved) == 0 {
			continue
		}
		var parts []vPartition
		var order, skipped []int32
		if rows {
			parts, order, skipped = m.equivPartitions(s, calls, near)
		}
		unprep := m.unprepared(s, near)
		var unmet []int
		for _, b := range s.blocks {
			unmet = append(unmet, b.eachUnmet...)
		}
		sort.Ints(unmet)
		unmet = slices.Compact(unmet)
		if len(parts) == 0 && len(unsolved) == 0 && len(unprep) == 0 && len(skipped) == 0 && len(unmet) == 0 {
			continue
		}
		c := ValueCoverage{System: system, Usecase: sq.usecase.Name, From: strings.Join(s.from.Path, "."), NoItems: rows && len(parts) == 0}
		for _, pi := range skipped {
			c.SameResult = append(c.SameResult, m.vals.points[pi].label)
		}
		for _, ci := range unmet {
			c.EachUnmet = append(c.EachUnmet, s.cases[ci].num)
		}
		gaps := map[[2]string]*ValueGap{}
		var keys [][2]string
		gap := func(at syntax.Item, kind, reason string) *ValueGap {
			file, line := "", 0
			if at != nil {
				file, line = at.Pos()
			}
			aspect := ""
			if u, ok := at.(*syntax.UntestedAspect); ok {
				aspect = u.Aspect
			}
			k := [2]string{file + ":" + strconv.Itoa(line) + ":" + kind + ":" + aspect, reason}
			g := gaps[k]
			if g == nil {
				g = &ValueGap{File: file, Line: line, Kind: kind, Aspect: aspect, Reason: reason}
				gaps[k] = g
				keys = append(keys, k)
			}
			return g
		}
		// データソースの一部がテスト対象でないので、準備できない項目
		for _, u := range unprep {
			it := &vl.items[u.item]
			var at syntax.Item
			if it.decl != nil {
				at = it.decl
			}
			g := gap(at, "unprepared", strings.Join(u.refs, ", "))
			g.Values = append(g.Values, it.name)
		}
		// テスト対象外の、入れる値の範囲の外。under と over のどちらの行か
		aspect := func(p *vPartition, over bool) syntax.Item {
			if p.rng < 0 {
				return nil
			}
			var first syntax.Item
			for _, u := range vl.items[p.rng].untested {
				if first == nil && (p.skip == nil || u.Reason == *p.skip) {
					first = u
				}
				if (u.Aspect == "over") == over && (u.Aspect == "over" || u.Aspect == "under") {
					return u
				}
			}
			return first
		}
		byID := map[string]*vPartition{}
		var upm *pathMaps
		ucache := map[*syntax.Scenario][][]pathHit{}
		for i := range parts {
			p := &parts[i]
			byID[p.id] = p
			c.Partitions++
			if p.skip == nil {
				// 分岐の行は、テストデータIDの例が無ければ、カバーしていない。理由ごとに文を分ける（2026-12-30）
				if p.point >= 0 {
					if id, why := m.exampleOf(s, p, ids); id == "-" {
						pt := vl.points[p.point]
						dest := pt.dests[p.dest]
						if upm == nil {
							upm = m.newPathMaps()
						}
						switch uns, nv := m.untestedOf(upm, sq.usecase, s.from, p.point, p.dest, ucache), m.ruledOutNever(s.from, pt.label, dest); {
						case len(uns) > 0:
							// untested が2つ以上当たれば、untested ごとの行に、この同値パーティションを書く
							for _, un := range uns {
								g := gap(un, "untested", un.Reason)
								g.Partitions = append(g.Partitions, p.coverName())
							}
						case nv != nil:
							g := gap(nv, "never", nv.Reason)
							g.Partitions = append(g.Partitions, p.coverName())
						case why == noDataSets:
							g := gap(pt.at, "unset", "")
							g.Partitions = append(g.Partitions, p.coverName())
						default:
							g := gap(pt.at, "nodata", "")
							g.Partitions = append(g.Partitions, p.coverName())
						}
						continue
					}
				}
				c.PartitionsCovered++
				continue
			}
			g := gap(aspect(p, false), "untested", *p.skip)
			g.Partitions = append(g.Partitions, p.coverName())
			if p.skipOver != nil {
				// 下と上で理由が違う範囲の外は、上の外の行にも同値パーティションを書く
				g := gap(aspect(p, true), "untested", *p.skipOver)
				g.Partitions = append(g.Partitions, p.coverName())
			}
		}
		var bt [][]string
		var undecided []vBoundVal
		if len(parts) > 0 {
			tbl, und := m.boundaryTable(s, partsWithCases(parts), rw, ids)
			bt, undecided = tbl.Rows, und
		}
		for _, r := range bt {
			if len(r) < 7 {
				continue
			}
			// 境界値、テストデータID、同値パーティションのIDの組が、2つ
			for _, at := range [][3]int{{1, 2, 3}, {4, 5, 6}} {
				c.Boundaries++
				val, id, label := r[at[0]], r[at[1]], r[at[2]]
				if id != "-" {
					c.BoundariesCovered++
					if strings.Contains(val, "ちょうど同じになる組は無い") {
						p := byID[label]
						var where syntax.Item
						if p != nil && p.point >= 0 {
							where = vl.points[p.point].at
						}
						g := gap(where, "no-exact", "")
						g.Values = append(g.Values, strings.TrimSuffix(val, "（ちょうど同じになる組は無い）"))
					}
					continue
				}
				p := byID[label]
				if p == nil || p.skip == nil {
					continue
				}
				over := strings.HasSuffix(r[0], "の上限")
				reason := *p.skip
				if over && p.skipOver != nil {
					reason = *p.skipOver
				}
				g := gap(aspect(p, over), "untested", reason)
				g.Values = append(g.Values, val)
			}
		}
		// どの組の境界かを決められなかった境界値は、表に出していないので、カバーしていないものとして数える
		if len(undecided) > 0 {
			var where syntax.Item
			for _, p := range parts {
				if p.point >= 0 {
					where = vl.points[p.point].at
					break
				}
			}
			g := gap(where, "undecided", "")
			for _, u := range undecided {
				c.Boundaries++
				g.Values = append(g.Values, u.text)
			}
		}
		if dt, _ := m.decisionTable(s, partsWithCases(parts), order); len(parts) > 0 && dt != nil && len(dt.Rows) > 0 {
			last := dt.Rows[len(dt.Rows)-1]
			for _, tc := range last[1:] {
				c.Rules++
				if tc != "" && tc != "-" {
					c.RulesCovered++
				}
			}
		}
		for _, ic := range m.infeasibleCombos(s, parts) {
			g := gap(ic.at, "infeasible", "")
			g.Values = append(g.Values, ic.text)
		}
		for i, ci := range unsolved {
			if i > 0 && unsolved[i-1] == ci {
				continue
			}
			tc := s.cases[ci]
			var at syntax.Item
			if tc.scen != nil {
				at = tc.scen
			}
			name := ""
			if tc.scen != nil {
				name = tc.scen.Name
			}
			g := gap(at, "unsolved", name)
			g.Values = append(g.Values, tc.num)
		}
		for _, k := range keys {
			c.Gaps = append(c.Gaps, *gaps[k])
		}
		// furumospecの箇所の順。同じ行は、見つけた順（under が over より先）
		sort.SliceStable(c.Gaps, func(i, j int) bool {
			if c.Gaps[i].File != c.Gaps[j].File {
				return c.Gaps[i].File < c.Gaps[j].File
			}
			return c.Gaps[i].Line < c.Gaps[j].Line
		})
		out = append(out, c)
	}
	return out
}
