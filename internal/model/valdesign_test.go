package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

func renderTestDesign(t *testing.T, m *Model, scope []string) string {
	t.Helper()
	if err := m.SetScope(scope); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testDesignDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 同値パーティションは、成功の行き先の条件を and で分けたものと、誤りの行き先の条件。組は同じ名前で並ぶ。
// 境界値分析は、組ごとに、テストデータの境界の行から2つの境界値と、行の記号。
func TestTestDesignDoc(t *testing.T) {
	doc := renderTestDesign(t, loadRowsShop(t, nil), []string{"サーバー"})
	for _, want := range []string{
		"| 有効: カートの数とカートの上限 | カートの数が、カートの上限より小さい | 「入れた」を返す |",
		"| 無効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | エラー「上限に達している」を返す |",
		"| カートの数とカートの上限 | カートの数が、カートの上限より1小さい | 有効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | 無効: カートの数とカートの上限 |",
		// 入れる値の範囲の外は、テストしないと書いたので、行は出して理由を書く
		"| 無効: 新しい数（テスト対象外） | 新しい数が1より小さいか、99より大きい | テスト対象外: 欄 |",
		"| 新しい数の下限 | 新しい数が1 | 有効: 新しい数 | 新しい数が0 | 無効: 新しい数（テスト対象外） |",
		// デシジョンテーブル: 確かめる順と priority の順。前の条件はN、後ろは -
		"| 条件: 変える商品がカートに無い | N | - | Y | N |",
		"実行不可能な組み合わせ: 明細が0件で、変える商品がカートに有る",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"値の層", "分岐点", "ブロック", "境目", "通し"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q が出力にある", bad)
		}
	}
	// -system を付けないときは出さない
	if d := renderTestDesign(t, loadRowsShop(t, nil), nil); strings.Contains(d, "| 同値パーティション") {
		t.Errorf("-system を付けないのに出た:\n%s", d)
	}
}
