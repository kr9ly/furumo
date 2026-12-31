package model

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

func loadDirFiles(t *testing.T, dir string) *Model {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "*.furumospec"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("題材が読めない: %v", err)
	}
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, errs := syntax.Parse(p, string(data))
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files = append(files, f)
	}
	m, _ := Build(files)
	return m
}

// 同値分割の表は、分岐点（判断、呼び出し、状態）ごとに分ける。結果の列は、その分岐点の結果。区分は、分岐点の結果が fail か、
// 操作が誤りで終わるかの、どちらかに当たれば無効。テストデータIDの例は、条件を確かめるテストデータの行が無ければ「-」。
func TestPartitionByPoint(t *testing.T) {
	shop := renderTestDesign(t, loadSample(t, "shop/spec", nil), []string{"サーバー"})
	for _, want := range []string{
		// 状態: 値の describe。商品をカートに追加する操作は、カートの中身で分岐しない（どの値からも同じ move）ので、表に出さない
		"### 1.1. 同値分割\n\n状態: 商品の在庫\n\n| ID | 区分 | データ項目 | 条件 | 結果 | テストデータIDの例 |\n|---|---|---|---|---|---|\n| EP1 | 有効 | 在庫数 | 在庫数が1以上 | 在庫がある商品 | 1-a |",
		// 状態の値は断らないが、操作が誤りで終わるので無効
		"| EP2 | 無効 | 在庫数 | 在庫数が0 | 在庫が無い商品 | 2-1-a |",
		// 呼び出し: 結果が fail ではなく、操作も成功で終わるので有効
		"呼び出し: データベースの「カートに追加しているその商品の数が、上限に達していないかを確かめる」\n\n| ID | 区分 | データ項目 | 条件 | 結果 | テストデータIDの例 |\n|---|---|---|---|---|---|\n| EP3 | 有効 | カート内の数量とカートの上限数 | カート内の数量がカートの上限数より小さい | 「上限内」を返す | 1-a |",
		// 呼び出しの結果が fail で、操作も誤りで終わる
		"| EP4 | 無効 | カート内の数量とカートの上限数 | カート内の数量がカートの上限数と同じ | エラー「上限に到達」を返す | 3-a |",
		// テストデータの行が値を使わない条件は「-」（画面の再表示。テストケースは「カートに商品が入っている」の側だけを通る）
		"状態: カートの中身\n\n| ID | 区分 | データ項目 | 条件 | 結果 | テストデータIDの例 |\n|---|---|---|---|---|---|\n| EP1 | 有効 | 明細の件数 | 明細が1件も無い | カートが空 | - |",
	} {
		if !strings.Contains(shop, want) {
			t.Errorf("%q が無い:\n%s", want, shop)
		}
	}
	// 判断の結果が fail で、操作は誤りで終わらない（アプリの画面がエラーを表示してとどまる）。区分は無効
	m := loadDirFiles(t, "../../cmd/furumo/testdata/corpus/expense/spec")
	app := renderTestDesign(t, m, []string{"アプリ"})
	want := "判断: 金額の欄の文字が、整数の文字かを確かめる"
	row := "| EP2 | 無効 | 金額の欄 | 金額の欄が「半角の数字だけ（先頭に - を1つ置いてよい）」を満たさない | エラー「金額が整数でない」 | 2-a |"
	if !strings.Contains(app, want) || !strings.Contains(app, row) {
		t.Errorf("判断の fail の行が無効でない:\n%s", app)
	}
	// テストケースが通らない分岐先も出す。区分は、書いた結果だけで決める
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/repeated-dest/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	design := renderScoped(t, string(src), "サーバー", (*Model).testDesignDoc)
	for _, want := range []string{
		"| EP1 | 有効 | 端末の版 | 端末の版がなし | 「変更あり」 | 1-a |",
		"| EP2 | 有効 | 端末の版 | 端末の版が前の版 | 「変更あり」 | - |",
		"| EP3 | 有効 | 端末の版 | 端末の版が今の版 | 「変更なし」 | - |",
	} {
		if !strings.Contains(design, want) {
			t.Errorf("%q が無い:\n%s", want, design)
		}
	}
	for _, bad := range []string{"期待結果の列には", "次のどれか", "値の範囲だけでは決まらない"} {
		if strings.Contains(shop+app+design, bad) {
			t.Errorf("%q が出力にある", bad)
		}
	}
}

// coverage は、表に出した行を全部数える（2026-12-30）。区別できない分岐の行と、テストケースが通らない分岐先の行も数える
func TestPartitionCoverageCounts(t *testing.T) {
	for _, tc := range []struct {
		dir           string
		want, covered int
	}{
		{"no-difference", 5, 5},
		{"repeated-dest", 3, 1}, // 「前の版」と「今の版」は、確かめるテストデータが無い
	} {
		src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/" + tc.dir + "/spec.furumospec")
		if err != nil {
			t.Fatal(err)
		}
		got, covered := -1, -1
		for _, c := range buildSrcNotes(t, string(src)).ValueCoverage() {
			if c.System == "サーバー" && c.Partitions > 0 {
				got, covered = c.Partitions, c.PartitionsCovered
			}
		}
		if got != tc.want || covered != tc.covered {
			t.Errorf("%s: 同値パーティションが %d、カバーが %d（期待は %d と %d）", tc.dir, got, covered, tc.want, tc.covered)
		}
	}
}

// テストデータIDの例が「-」の行を、理由ごとに分けて報告する。untested を書いた分岐先は、untested の経路が分岐先を通るかで引く。
// never を書き、値の条件で起きないと解けた分岐先は never の行。ほかは「no test data meets」
func TestCoverageNoExampleReasons(t *testing.T) {
	gapsOf := func(m *Model) map[string][]string {
		out := map[string][]string{}
		for _, c := range m.ValueCoverage() {
			for _, g := range c.Gaps {
				k := g.Kind + " " + g.Reason
				out[k] = append(out[k], g.Partitions...)
			}
		}
		return out
	}
	has := func(gs map[string][]string, key, part string) bool {
		return slices.Contains(gs[key], part)
	}
	qr := gapsOf(loadDirFiles(t, "../../cmd/furumo/testdata/corpus/qr-payment/spec"))
	for _, c := range []struct{ key, part string }{
		{"untested もう1度試すときの、断られた場合と通信できない場合の画面の動きは、金額を入れてチャージするときと同じ", `EP1 "チャージ金額が999以下か、50001以上"`},
		{"untested もう1度試すときの、断られた場合と通信できない場合の画面の動きは、金額を入れてチャージするときと同じ", `EP3 "残高にチャージ金額を足した数が100000より大きい"`},
		{"untested 履歴の読み込みの結果ごとの動きは、ホームから履歴を開くときと同じ", `EP1 "履歴の件数が0"`},
	} {
		if !has(qr, c.key, c.part) {
			t.Errorf("qr-payment: %s の %s が無い: %v", c.key, c.part, qr)
		}
	}
	if len(qr["nodata "]) > 0 {
		t.Errorf("qr-payment に no test data meets が残る: %v", qr["nodata "])
	}
	shop := gapsOf(loadSample(t, "shop/spec", nil))
	// 画面の再表示の2つの節とも、同じ理由の untested に並ぶ
	key := "untested 読み込み直しは、どの結果でもカートのタブを開いたときと同じ動きをする。カートのタブで確かめる"
	if n := len(slices.DeleteFunc(slices.Clone(shop[key]), func(p string) bool { return p != `EP1 "明細が1件も無い"` })); n != 2 {
		t.Errorf("見本: %s の EP1 \"明細が1件も無い\" が %d 個（期待は2つの節の2個）: %v", key, n, shop)
	}
	if len(shop["nodata "]) > 0 || len(shop["unset "]) > 0 {
		t.Errorf("見本にテストデータの無い行が残る: %v %v", shop["nodata "], shop["unset "])
	}
	nv := gapsOf(loadDirFiles(t, "../../cmd/furumo/testdata/corpus/never-values/after-unreachable"))
	if !has(nv, "never 足したあとは優待会員", `EP3 "購入の回数が0"`) {
		t.Errorf("never で解けた行が無い: %v", nv)
	}
	nr := gapsOf(loadDirFiles(t, "../../cmd/furumo/testdata/corpus/never-values/after-reachable"))
	if !has(nr, "nodata ", `EP3 "購入の回数が1以下"`) {
		t.Errorf("解けていない never の行が no test data meets でない: %v", nr)
	}
}

// 範囲のあるテストケースのテストデータは、テストケースを作った続き（戻った画面の読み込み直し）の経路の値で作る。
// 空のカートに商品を入れたあとの読み込み直しは、事前条件が「カートに商品が入っている」なので、明細が1件以上の行になる
func TestPickedTailTestData(t *testing.T) {
	m := loadSample(t, "shop/spec", nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{"| 4 | 4-a | 明細が1件 | (3, 10) |", "| 1 | 1-a | 明細が1件 | (3, 10) |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い", want)
		}
	}
	if strings.Contains(doc, "| 4 | 4-a | 明細が0件 |") {
		t.Errorf("読み込み直しの前の値で行を作った")
	}
}

// 結果に付く値の行は、経路が読んだ state の値でも絞る（2026-12-30。前は経路の記録だけで絞り、state の分岐の条件が入らなかった）。
// 休館中は、本の条件によらず「載っていない」。開館中は、本の条件で1つに決まる
func TestAfterRowsNarrowedByState(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/after-state/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	doc := renderScoped(t, string(src), "サーバー", (*Model).testsDoc)
	for _, want := range []string{
		"| 1 | 休館中は空の一覧を取得する | 休館している図書館 | 1. 図書館の検索用の端末が貸出できる本の一覧を求める。端末の版はなしか前の版 | 「取得完了」を返す。一覧の本は「載っていない」 |",
		"「取得完了」を返す。一覧の本は「載っている」",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "なら「載っている」") {
		t.Errorf("条件の文のままの期待結果がある:\n%s", doc)
	}
}

// after の「項目 is 値 when 条件」の条件には、state の値を書ける（2026-12-30）。経路が読んだ state の値で行を絞る。
// 行どうしの重なりと漏れは、経路が state を読む値で解く。判断の行に state を書くと、いままでどおりエラー
func TestAfterStateCond(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/after-state-cond/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	f, errs := syntax.Parse("a.furumospec", string(src))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	if _, diags := Build([]*syntax.File{f}); len(diags) > 0 {
		t.Errorf("重ならない行と、漏れの無い行に、報告がある: %v", diags)
	}
	doc := renderScoped(t, string(src), "サーバー", (*Model).testsDoc)
	for _, want := range []string{
		"| 1 | 休館中は空の一覧を取得する | 休館している図書館 | 1. 図書館の検索用の端末が貸出できる本の一覧を求める。端末の版はなしか前の版 | 「取得完了」を返す。一覧の本は「載っていない」 |",
		"「取得完了」を返す。一覧の本は「載っている」",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	// 開館中の条件を外すと、休館中に本が貸出可のときに重なる
	over := strings.Replace(string(src), "一覧の本 is 載っている when 図書館.休館 is 開館中 and ", "一覧の本 is 載っている when ", 1)
	f, _ = syntax.Parse("a.furumospec", over)
	_, diags := Build([]*syntax.File{f})
	if !strings.Contains(fmt.Sprint(diags), "overlap") {
		t.Errorf("重なる行を報告しない: %v", diags)
	}
	// 判断の行に state を書くと、エラー
	bad := strings.Replace(string(src), "サーバー.版を照合する is 変更なし when 端末の版 is 今の版", "サーバー.版を照合する is 変更なし when 図書館.休館 is 休館中", 1)
	f, _ = syntax.Parse("a.furumospec", bad)
	_, diags = Build([]*syntax.File{f})
	if !strings.Contains(fmt.Sprint(diags), "a state can be written only in assume and in the conditions of after rows") {
		t.Errorf("判断の行の state をエラーにしない: %v", diags)
	}
}
