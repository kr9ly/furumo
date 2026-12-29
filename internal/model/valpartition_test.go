package model

import (
	"os"
	"path/filepath"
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
		"状態: カートの中身\n\n| ID | 区分 | データ項目 | 条件 | 結果 | テストデータIDの例 |\n|---|---|---|---|---|---|\n| EP1 | 有効 | 明細の件数 | 明細が0件 | カートが空 | - |",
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

// coverage は、表に出しても、テストで区別できない分岐点の行と、テストケースが通らない分岐先の行を数えない
func TestPartitionCoverageCounts(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want int // 数える同値パーティション。-1 は、coverage の行が無い
	}{
		{"no-difference", 2},  // 表には5行。区別できない判断の3行を数えない
		{"repeated-dest", -1}, // 表には3行。区別できない判断の2行と、テストケースが通らない分岐先の1行を数えない
	} {
		src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/" + tc.dir + "/spec.furumospec")
		if err != nil {
			t.Fatal(err)
		}
		got := -1
		for _, c := range buildSrcNotes(t, string(src)).ValueCoverage() {
			if c.System == "サーバー" && c.Partitions > 0 {
				got = c.Partitions
			}
		}
		if got != tc.want {
			t.Errorf("%s: 数えた同値パーティションが %d（期待は %d）", tc.dir, got, tc.want)
		}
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
