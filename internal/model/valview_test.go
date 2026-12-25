package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

func renderValueTests(t *testing.T, m *Model) string {
	t.Helper()
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 値の一覧は、テスト仕様書と同じ番号で、1行に値の組と、その値が満たす条件を並べる。列の見出しは項目の名前。
// 結果のあとの値だけ、見出しに「結果のあと:」を付ける。経路が読まない項目は「-」。
func TestValueTestsDoc(t *testing.T) {
	doc := renderValueTests(t, loadRowsShop(t, nil))
	for _, want := range []string{
		"| 番号 | 行 | 値の条件 | カートの上限 | 在庫数 | カートの数 |",
		"| 項目 | 説明 | 出どころ | 範囲 | 例 |",
		"| カートの数 |  | カートと商品 | 0からカートの上限 | 1 |",
		"| 2-a | 明細が1件 | 10 | 1件 | カートに有る | 3 |",
		// 境界の点は、書いた式の形で差を書く
		"| 4-a | カートの数が、カートの上限より1小さい。カートの数に1を足した数が、在庫数と同じ | 99 | 99 | 98 |",
		// 範囲の端は、値そのもの
		"| 4-b | カートの数が0 | 99 | 10 | 0 |",
		// 2つの誤りが重なる行は、両方の条件
		"| 3-b | カートの数が、カートの上限と同じ。カートの数に1を足した数が、在庫数より大きい | 99 | 10 | 99 |",
		"0件",
		"| - |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"ねらい", "用意する:", "前提:", "入れる:", "年が違う"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q が出力にある:\n%s", bad, doc)
		}
	}
}

// 結果のあとの値は、経路が着いた after の値。着かない行は「-」。年またぎの観点は、足し引きの無い比較（有効期限と注文した月）に付けない。
func TestValueTestsDocAfter(t *testing.T) {
	doc := renderValueTests(t, loadShopSample(t, nil))
	for _, want := range []string{
		"| 番号 | 行 | 値の条件 | カートの上限 | 在庫数 | カートの数 | 結果のあと: カートの数 |",
		"| 4-b | カートの数が0 | 99 | 10 | 0 | 1 |",
		"| 5-a | カートの数に1を足した数が、在庫数より1大きい | 99 | 10 | 10 | - |",
		"| 1-c | 新しい数が1 | - | 10 | (3, 10) (3, 10) | カートに有る | - | 1 | 1 |",
		"| 3-1-a | 有効期限が、注文した月の1か月前 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "年が違う") {
		t.Errorf("足し引きの無い比較に、年またぎの行が付いた:\n%s", doc)
	}
}

// 例の無い境界の列は空にし、境界との差が決まっている項目は、境界の名前からの差で書く。行が成り立つ境界の条件は、値の条件に足す。
func TestValueTestsDocBoundWithoutExample(t *testing.T) {
	doc := renderValueTests(t, loadShop(t, func(name, src string) string {
		if name != "values-cart.furumospec" {
			return src
		}
		return strings.Replace(src, " { example 99 }", "", 1)
	}))
	for _, want := range []string{
		"| カートの上限 - 1 |",
		"カートの上限が11以上",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
