package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

func findValueCoverage(t *testing.T, list []ValueCoverage, usecase, from string) ValueCoverage {
	t.Helper()
	for _, c := range list {
		if c.Usecase == usecase && c.From == from {
			return c
		}
	}
	t.Fatalf("%s / %s のカバレッジが無い: %+v", usecase, from, list)
	return ValueCoverage{}
}

// テスト条件のカバレッジ。数は、テスト設計仕様書の表と同じ。カバーしないのは、テスト対象外と、実行不可能な組み合わせ。
// under と over を同じ行に書いても、別のものとして出る。
func TestValueCoverageShop(t *testing.T) {
	m := loadRowsShop(t, nil)
	list := m.ValueCoverage()
	if m.scope != nil {
		t.Errorf("見る範囲が戻っていない: %v", m.scope)
	}
	c := findValueCoverage(t, list, "変える", "サーバー.変える")
	got := fmt.Sprintf("%s %d/%d %d/%d %d/%d", c.System, c.PartitionsCovered, c.Partitions, c.BoundariesCovered, c.Boundaries, c.RulesCovered, c.Rules)
	if got != "サーバー 7/8 6/8 4/4" {
		t.Errorf("数: %s", got)
	}
	var gaps []string
	for _, g := range c.Gaps {
		gaps = append(gaps, fmt.Sprintf("%d %s %s %v %v", g.Line, g.Kind, g.Aspect, g.Partitions, g.Values))
	}
	want := []string{
		`13 untested under [EP8 "新しい数が0以下か、100以上"] [新しい数が0]`,
		"13 untested over [] [新しい数が100]",
		"17 infeasible  [] [明細が1件も無く、変える商品がカートに有る]",
	}
	if strings.Join(gaps, "\n") != strings.Join(want, "\n") {
		t.Errorf("カバーしていないもの:\n%s", strings.Join(gaps, "\n"))
	}
	c = findValueCoverage(t, list, "入れる", "サーバー.入れる")
	if c.PartitionsCovered != 6 || c.BoundariesCovered != 6 || c.RulesCovered != 4 || len(c.Gaps) != 0 {
		t.Errorf("入れる: %+v", c)
	}
}

// 積でちょうど境界になる整数の組が無いときは、いちばん近い値を使ったことを、条件の行の箇所で言う。
func TestValueCoverageNoExact(t *testing.T) {
	src := strings.NewReplacer("式 <= 上限額", "単価 * 数 <= 上限額", "式 > 上限額", "単価 * 数 > 上限額", "example 1000 }", "example 7 }").Replace(splitSpec)
	f, perrs := syntax.Parse("a.furumospec", src)
	if len(perrs) > 0 {
		t.Fatal(perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	c := findValueCoverage(t, m.ValueCoverage(), "割り勘", "サーバー.割る")
	found := false
	for _, g := range c.Gaps {
		if g.Kind == "no-exact" {
			found = strings.Join(g.Values, "") == "単価に数を掛けた数が上限額より1小さい" && g.Line > 0
		}
	}
	if !found {
		t.Errorf("ちょうどの組が無い境界値が無い: %+v", c.Gaps)
	}
}

// 比べる項目が上限より多く、どのテストケースも値を導けない題材。
func unsolvedModel(t *testing.T) *Model {
	t.Helper()
	var items, assumes strings.Builder
	for i := 0; i <= maxDBMVars; i++ {
		fmt.Fprintf(&items, "  item x%d: int 0..100000 by 利用者 { example %d; untested under \"画面\"; untested over \"画面\" }\n", i, i)
	}
	for i := 0; i < maxDBMVars; i++ {
		fmt.Fprintf(&assumes, "  assume x%d < x%d\n", i, i+1)
	}
	src := strings.NewReplacer("  bound 上限額", items.String()+assumes.String()+"  bound 上限額",
		"式 <= 上限額", "x0 + 単価 <= 上限額", "式 > 上限額", "x0 + 単価 > 上限額").Replace(splitSpec)
	f, perrs := syntax.Parse("a.furumospec", src)
	if len(perrs) > 0 {
		t.Fatal(perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	return m
}

// 上限で解けなかったテストケースは、行が1つも無くても、節ごと落とさずに報告する。
func TestValueCoverageUnsolved(t *testing.T) {
	m := unsolvedModel(t)
	c := findValueCoverage(t, m.ValueCoverage(), "割り勘", "サーバー.割る")
	var got []string
	for _, g := range c.Gaps {
		if g.Kind == "unsolved" {
			got = append(got, g.Reason+" "+strings.Join(g.Values, ","))
		}
	}
	if strings.Join(got, "; ") != "割り勘できる 1; 上限を超えると割り勘できない 2" {
		t.Errorf("解けなかったテストケース: %v", got)
	}
}

// テストデータとテスト設計仕様書も、値を導けなかった節を消さずに、1文で言う。
func TestUnsolvedSectionsInDocs(t *testing.T) {
	m := unsolvedModel(t)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	want := "値の探索が上限で止まり、テストデータを導けなかった。テストケース: 1・2"
	for _, d := range []view.Doc{m.valueTestsDoc(), m.testDesignDoc()} {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), want) {
			t.Errorf("%s に %q が無い:\n%s", d.ID, want, data)
		}
	}
	if got := unsolvedText([]string{"3"}, true); got != "値の探索が上限で止まったテストケースがあり、その行が欠けているかもしれない。テストケース: 3" {
		t.Errorf("行のある節の文: %s", got)
	}
}

// 範囲の下の外と上の外に、別の理由で untested を書いたら、それぞれの行に、その理由を書く。
// テスト設計仕様書の無効同値パーティションの期待結果も、側ごとに理由を書く。
func TestValueCoverageUntestedReasons(t *testing.T) {
	m := loadRowsShop(t, func(src string) string {
		return strings.Replace(src, `untested over "欄"`, `untested over "上限より大きい数は、アプリが送らない"`, 1)
	})
	c := findValueCoverage(t, m.ValueCoverage(), "変える", "サーバー.変える")
	var gaps []string
	for _, g := range c.Gaps {
		if g.Kind == "untested" {
			gaps = append(gaps, fmt.Sprintf("%s %s %v %v", g.Aspect, g.Reason, g.Partitions, g.Values))
		}
	}
	want := []string{
		`under 欄 [EP8 "新しい数が0以下か、100以上"] [新しい数が0]`,
		`over 上限より大きい数は、アプリが送らない [EP8 "新しい数が0以下か、100以上"] [新しい数が100]`,
	}
	if strings.Join(gaps, "\n") != strings.Join(want, "\n") {
		t.Errorf("テスト対象外の行:\n%s", strings.Join(gaps, "\n"))
	}
	doc := renderTestDesign(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "| 新しい数が0以下か、100以上 | 0以下: 欄。100以上: 上限より大きい数は、アプリが送らない |") {
		t.Errorf("テスト対象外の理由に、側ごとの理由が無い:\n%s", doc)
	}
}
