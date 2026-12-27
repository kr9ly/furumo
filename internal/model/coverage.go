package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// usecaseのトリガー1つについての、scenarioのカバレッジ。
//
// furumospecを編集する側が読む。人が読む文書には、出さない。欠落は、usecaseを書き足すための情報で、
// 人が判断する情報ではない。判断が要るものは、これを読んだ側が、人に確認する。
//
// 数えるのは、usecaseが聞いている分岐の、分岐先。経路の本数では数えない。
// 経路は、あとの分岐の数だけ掛け算で増えるので、1つの欠落が、何本にも見える。
type Coverage struct {
	Usecase   string
	From      string
	Points    []CoveragePoint
	Scenarios []CoverageScenario
	Rests     []CoverageRest
	// scenarioにもuntestedにも着かずに終わる経路の数（check の「ends without reaching a scenario」と同じもの）。
	// 着かない経路が、usecaseが聞いている分岐を1つも通らないと、Missingに数えるものが無い（2026-12-27）
	Loose int
}

// case leave rest 1つが取った経路。戻る先の画面の値ごとに「画面.state is 値」と、その値のまま離れる操作の数。
type CoverageRest struct {
	File   string
	Line   int
	Reason string
	Values []string
	Counts []int
}

// scenario1つに流れ込む経路の数。同じ中身の経路は、1本に数える。
// 複数あれば、1つのscenarioが、準備するものや確かめるものの違う場合を、まとめて参照している。
// scenarioを分けるかどうかを、判断する材料になる。
type CoverageScenario struct {
	File  string
	Line  int
	Name  string
	Paths int
}

// usecaseが聞いている分岐1つ。Coveredは、scenarioに到達する経路がある分岐先。
// Untestedは、scenarioには到達しないが、untestedに到達する分岐先。シナリオテストにしないと決めたもの。
// Missingは、どちらにも到達しない分岐先。
// FileとLineは、その分岐を書いた場所。callの結果での分岐なら、呼び出しの文。stateでの分岐なら、先頭のwhen。
type CoveragePoint struct {
	File     string
	Line     int
	Subject  string
	Call     bool
	Covered  []string
	Untested []string
	Missing  []string
}

func (m *Model) Coverage() []Coverage { return m.cover }

func (m *Model) keepCoverage(u *syntax.Usecase, from *syntax.From, items []syntax.Item, w *walker) {
	c := Coverage{Usecase: u.Name, From: strings.Join(from.Path, ".")}
	var scenarios func(items []syntax.Item)
	scenarios = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Case:
				if it.LeaveRest {
					file, line := it.Pos()
					r := CoverageRest{File: file, Line: line}
					for _, x := range it.Items {
						if sc, ok := x.(*syntax.Scenario); ok && sc.Untested {
							r.Reason = sc.Reason
						}
					}
					seen := map[string]bool{}
					for _, h := range w.restHits[it] {
						v := h.scr.Def.Name + "." + h.sd.Name + " is " + h.sd.Values[h.idx].Name
						if !seen[v] {
							seen[v] = true
							r.Values, r.Counts = append(r.Values, v), append(r.Counts, h.n)
						}
					}
					c.Rests = append(c.Rests, r)
				}
				scenarios(it.Items)
			case *syntax.Scenario:
				if !it.Untested {
					file, line := it.Pos()
					c.Scenarios = append(c.Scenarios, CoverageScenario{File: file, Line: line, Name: it.Name, Paths: len(w.scenPaths[it])})
				}
			}
		}
	}
	scenarios(items)
	for _, key := range w.pointAt {
		p := w.points[key]
		pt := CoveragePoint{File: p.file, Line: p.line, Subject: p.subject, Call: p.call}
		// callの結果は、受け取るブロックを書いた順に並べる。経路を読んだ順は、読み方で変わる。
		values := p.values
		if order := w.callOrder[key]; order != nil {
			rank := map[string]int{}
			for i, name := range order {
				rank[name] = i
			}
			values = append([]string(nil), values...)
			sort.SliceStable(values, func(a, b int) bool { return rank[values[a]] < rank[values[b]] })
		}
		for _, v := range values {
			if p.hit[v] > 0 {
				pt.Covered = append(pt.Covered, v)
			} else if p.skip[v] > 0 {
				pt.Untested = append(pt.Untested, v)
			} else {
				pt.Missing = append(pt.Missing, v)
			}
		}
		c.Points = append(c.Points, pt)
	}
	// furumospecに書いた順に並べる。
	sort.SliceStable(c.Points, func(a, b int) bool {
		if c.Points[a].File != c.Points[b].File {
			return c.Points[a].File < c.Points[b].File
		}
		return c.Points[a].Line < c.Points[b].Line
	})
	if !w.aborted {
		c.Loose = len(w.loose)
	}
	m.cover = append(m.cover, c)
}
