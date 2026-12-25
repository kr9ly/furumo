package model

import (
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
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

// 同値パーティションは、成功の分岐先の条件を and で分けたものと、誤りの分岐先の条件。組は同じ名前で並ぶ。
// 境界値分析は、組ごとに、テストデータの境界の行から2つの境界値と、行の記号。
func TestTestDesignDoc(t *testing.T) {
	doc := renderTestDesign(t, loadRowsShop(t, nil), []string{"サーバー"})
	for _, want := range []string{
		"| 有効: カートの数とカートの上限 | カートの数が、カートの上限より小さい | 「入れた」を返す |",
		"| 無効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | エラー「上限に達している」を返す |",
		"| カートの数とカートの上限 | カートの数が、カートの上限より1小さい | 有効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | 無効: カートの数とカートの上限 |",
		// 入れる値の範囲外の値は、テストしないと書いたので、行は出して理由を書く
		"| 無効: 新しい数（テスト対象外） | 新しい数が0以下か、100以上 | テスト対象外: 欄 |",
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

// 計算を含む式: 割り算の端数の切り替わりは、同値パーティションの中で確かめる値。積でちょうどの組が無ければ、そう書く。
func TestTestDesignArith(t *testing.T) {
	build := func(expr string) string {
		t.Helper()
		src := strings.ReplaceAll(splitSpec, "式", expr)
		f, perrs := syntax.Parse("a.furumospec", src)
		if len(perrs) > 0 {
			t.Fatalf("構文のエラー: %v", perrs[0])
		}
		m, _ := Build([]*syntax.File{f})
		return renderTestDesign(t, m, []string{"サーバー"})
	}
	doc := build("ceil(合計金額 / 人数)")
	for _, want := range []string{
		"同値パーティションの中で確かめる値: 合計金額が人数で割り切れる（テストデータID 1-a）",
		"同値パーティションの中で確かめる値: 合計金額から1を引いた数が人数で割り切れる（テストデータID 1-b）",
		"| 無効: 人数（テスト対象外） | 人数が0以下か、11以上 | テスト対象外: 画面 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	doc = build("単価 * 数 + 993")
	if !strings.Contains(doc, "（ちょうど同じになる組は無い）") {
		t.Errorf("ちょうどの組が無いことが書かれていない:\n%s", doc)
	}
}

// 文字列: 形の決まりは同値パーティション、文字数は範囲。誤りの条件の or は、1つずつ無効同値パーティション。
func TestTestDesignText(t *testing.T) {
	data, err := os.ReadFile("../../docs/guide/value-types.md")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	src = src[strings.Index(src, "## 例の全体"):]
	src = src[strings.Index(src, "```furumospec")+len("```furumospec"):]
	src = src[strings.Index(src, "\n")+1:]
	src = src[:strings.Index(src, "```")]
	f, perrs := syntax.Parse("parking.furumospec", src)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDesign(t, m, []string{"駐車場"})
	for _, want := range []string{
		"| 無効: 割引券の件数 | 割引券が4件以上 | エラー「割引券が使えない」を返す |",
		"| 無効: 割引券の割引の分と割引の上限 | 割引の分が割引の上限より大きい割引券がある |",
		"| ナンバーの文字数の下限 | ナンバーの文字数が1 | 有効: ナンバーの文字数 | ナンバーの文字数が0 |",
		"| 通る時刻 | 通る時刻が06:00 | 有効: 通る時刻 | 通る時刻が05:59 | 無効: 通る時刻 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "[0-9]") {
		t.Errorf("正規表現が出力にある:\n%s", doc)
	}
	// 日をまたぐ時間帯（範囲2つを or でつなぐ）は、境界が2つ。同じ期待結果の無効同値パーティションには番号
	night := strings.NewReplacer(
		"  range 夜間: 00:00 ..< 06:00", "  range 夜の前半: 22:00 .. 23:59\n  range 夜の後半: 00:00 ..< 06:00",
		"通る時刻 in 夜間", "通る時刻 in 夜の前半 or 通る時刻 in 夜の後半",
		"通る時刻 not in 夜間", "通る時刻 not in 夜の前半 and 通る時刻 not in 夜の後半").Replace(src)
	f, perrs = syntax.Parse("parking.furumospec", night)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ = Build([]*syntax.File{f})
	doc = renderTestDesign(t, m, []string{"駐車場"})
	for _, want := range []string{
		"| 通る時刻 | 通る時刻が21:59 | 有効: 通る時刻 | 通る時刻が22:00 | 無効: 通る時刻（夜間は出られない、1） |",
		"| 通る時刻 | 通る時刻が06:00 | 有効: 通る時刻 | 通る時刻が05:59 | 無効: 通る時刻（夜間は出られない、2） |",
		// 同じ主語の「範囲に入らない」を and でつないだ条件は、主語を1つにする
		"通る時刻が、夜の前半にも夜の後半にも入らない",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
