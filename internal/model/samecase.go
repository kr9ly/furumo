package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 同じ表の中に、全部の列（事前条件、手順、期待結果、事後条件）が同じテストケースが、別のシナリオにあれば、警告する。
// アプリの操作の表と、entryの表のあいだでも比べ、ユースケースの組ごとに1つの警告にまとめる（2026-12-28）。範囲を渡した
// 仕様書には、その範囲が受け持つ部分のあるユースケースが全部載るので、サーバーの仕様書では、アプリの操作のユースケースの行が、
// それを受けるentryのユースケースの行と同じになる。ガイドは両方を書くように言うので、シナリオの組ごとに警告すると、
// 書いたとおりの見本に数十件出た。表をまたぐときは、番号に、どのユースケースの表かを添える。
// 表をまたぐ警告には、同じ範囲のテスト設計仕様書とテストデータにも、行があれば両方の節が並ぶことを、決まった文で添える
// （2026-12-29）。行があるかを確かめるには、テストデータの行を求めることになり、check の命令数が1%近く増えた。
//
// 同じ状態で、同じ操作をすれば、同じ結果になる。別のシナリオなのに、その範囲の仕様書で同じ行になるのは、2つを分ける
// 事前条件が、その範囲には無いから（アプリのテストだけの違いで分けたシナリオが、サーバーのテストでは同じになる、など）。
// 行は、そのまま2つ載せる。まとめると、事前条件が載っていないことが見えなくなる（2026-12-24）。
// 違いがその範囲でも見えるはずなら、furumospecに書き足す。同じテストだと分かったうえで残すなら、@noteに理由を書く。
// 調べる範囲は、E2Eテストと、外部システムでない system ごと。テスト仕様書を出すときと同じ3種類。
func (m *Model) checkSameCases() {
	type pairKey struct{ later, earlier *syntax.Scenario }
	type found struct {
		scope string
		nums  []string
	}
	put := func(byPair map[pairKey][]found, order *[]pairKey, k pairKey, scope, num string) {
		fs, ok := byPair[k]
		if !ok {
			*order = append(*order, k)
		}
		if len(fs) == 0 || fs[len(fs)-1].scope != scope {
			fs = append(fs, found{scope: scope})
		}
		fs[len(fs)-1].nums = append(fs[len(fs)-1].nums, num)
		byPair[k] = fs
	}
	var order []pairKey
	byPair := map[pairKey][]found{}
	add := func(k pairKey, scope, num string) { put(byPair, &order, k, scope, num) }
	// 表をまたぐものは、ユースケースの組ごと。組の最初のシナリオの組をキーにして、並びと番号を集める
	type ucKey struct{ later, earlier *syntax.Usecase }
	var ucOrder []pairKey
	ucPair := map[pairKey][]found{}
	ucOf := map[pairKey]ucKey{}
	ucFirst := map[ucKey]pairKey{}
	scopes := [][]string{nil}
	for _, n := range sortedKeys(m.Systems) {
		if m.hasContent(m.Systems[n]) {
			scopes = append(scopes, []string{n})
		}
	}
	// トリガーのあとの読み込み直しで、トリガーを受けた画面へもう1度移るシナリオ（reenter.go）。シナリオごとに1つ
	reentered := map[*syntax.Scenario]bool{}
	saved := m.scope
	defer func() { m.scope = saved }()
	for _, sc := range scopes {
		if err := m.SetScope(sc); err != nil {
			continue
		}
		label := "the end-to-end spec"
		if sc != nil {
			label = fmt.Sprintf("the spec for system %q", sc[0])
		} else if !m.anyE2E() {
			continue
		}
		var froms []*syntax.From
		byFrom := map[*syntax.From][]sequence{}
		for _, sq := range m.seqs {
			if m.calledInside(sq.from) || !m.listed(sq.scen) {
				continue
			}
			if byFrom[sq.from] == nil {
				froms = append(froms, sq.from)
			}
			byFrom[sq.from] = append(byFrom[sq.from], sq)
		}
		if sc == nil {
			var listed []sequence
			for _, from := range froms {
				listed = append(listed, byFrom[from]...)
			}
			m.deriveE2ESteps(listed)
		}
		type first struct {
			scen *syntax.Scenario
			num  string
			from *syntax.From
			in   string // 表の名前。番号に添える
			uc   *syntax.Usecase
		}
		seen := map[string]first{}
		for _, from := range froms {
			shown := 0
			for n, sq := range byFrom[from] {
				cases := m.casesOf(sq)
				// 番号は、testTableと同じ振り方。E2Eテストでは、テストケースの載らないシナリオを飛ばす。
				if m.scope == nil {
					if len(cases) == 0 {
						continue
					}
					shown++
					n = shown - 1
				}
				for k, c := range cases {
					if call, result, scr, ok := reenteredScreen(sq, c); ok && !reentered[sq.scen] {
						reentered[sq.scen] = true
						m.notef(sq.scen, "in scenario %q, the reload after the trigger picks %q for \"%s.%s\" and moves to screen %q again, where the trigger was. the steps do not end there. write the result to test with case", sq.scen.Name, result, call[0], call[1], scr)
					}
					num := fmt.Sprint(n + 1)
					if len(cases) > 1 {
						num = fmt.Sprintf("%d-%d", n+1, k+1)
					}
					key := sameCaseKey(c)
					f, ok := seen[key]
					if !ok {
						seen[key] = first{sq.scen, num, from, tableName(sq), sq.usecase}
						continue
					}
					if f.scen == sq.scen {
						continue
					}
					if f.from == from {
						add(pairKey{sq.scen, f.scen}, label, num+" matches "+f.num)
					} else if m.isEntryPath(f.from.Path) != m.isEntryPath(from.Path) && f.uc != sq.usecase {
						// アプリの操作の表と、entryの表のあいだだけ。アプリの別々の操作がサーバーに同じ呼び出しとして届くもの
						// （起動と読み込み直し）は、比べない
						uk := ucKey{sq.usecase, f.uc}
						k, ok := ucFirst[uk]
						if !ok {
							k = pairKey{sq.scen, f.scen}
							ucFirst[uk] = k
							ucOf[k] = uk
						}
						put(ucPair, &ucOrder, k, label, num+" of "+tableName(sq)+" matches "+f.num+" of "+f.in)
					}
				}
			}
		}
	}
	for _, k := range order {
		var parts []string
		for _, f := range byPair[k] {
			parts = append(parts, fmt.Sprintf("in %s, case %s", f.scope, strings.Join(f.nums, ", ")))
		}
		m.notef(k.later, "scenario %q has a test case that is the same in every column (preconditions, steps, expected result, postconditions) as one of scenario %q: %s. nothing in that spec sets the two scenarios apart. if the difference should be visible there, write it in the furumospec. if they are the same test there, write the reason with @note in the scenario", k.later.Name, k.earlier.Name, strings.Join(parts, "; "))
	}
	for _, k := range ucOrder {
		uk := ucOf[k]
		var parts []string
		for _, f := range ucPair[k] {
			parts = append(parts, fmt.Sprintf("in %s, case %s", f.scope, strings.Join(f.nums, ", ")))
		}
		m.notef(uk.later, "usecase %q has test cases that are the same in every column (preconditions, steps, expected result, postconditions) as test cases of usecase %q: %s. one is the operation of the caller, and the other is the entry that receives it. the test design spec and the test data for the same system also show both when they have rows for these triggers. if both should stay, write the reason with @note in the usecase", uk.later.Name, uk.earlier.Name, strings.Join(parts, "; "))
	}
}

// テストケースの表の名前。ユースケースの名前と、トリガーを複数持つユースケースなら、トリガー。
func tableName(sq sequence) string {
	if sq.from.HasBlock {
		return fmt.Sprintf("usecase %q, trigger %q", sq.usecase.Name, sq.trigger)
	}
	return fmt.Sprintf("usecase %q", sq.usecase.Name)
}

// テストケースの、全部の列を1つの文字列にする。事前条件は、何行目の操作の時点のものかと、文の組を、順を問わずに比べる。
func sameCaseKey(c caseOf) string {
	var pre []string
	for _, x := range c.conds {
		pre = append(pre, fmt.Sprintf("%d\x01%s", x.row, x.text))
	}
	sort.Strings(pre)
	return strings.Join(pre, "\x00") + "\x02" + strings.Join(c.cells, "\x00")
}
