package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// クーポンの見本のテスト条件を書き換えて、テストデータの差分を、サーバーのテストで出す。
func couponDataDiff(t *testing.T, edit func(string) string) string {
	t.Helper()
	before := loadSample(t, "coupon/spec", nil)
	after := loadSample(t, "coupon/spec", edit)
	for _, m := range []*Model{before, after} {
		if err := m.SetScope([]string{"サーバー"}); err != nil {
			t.Fatal(err)
		}
	}
	got := ""
	for _, d := range DiffViews(before, after) {
		if d.ID != "test-data.diff" {
			continue
		}
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		got += string(data)
	}
	return got
}

// 境界の比べ方を変えると、同じIDの行のテスト条件と値が変わる。変わった列だけを「前 → 後」で書く。
func TestDiffTestDataBoundary(t *testing.T) {
	got := couponDataDiff(t, strings.NewReplacer(
		"今日 <= 有効期限 and", "今日 < 有効期限 and",
		"期限が切れている when 今日 > 有効期限", "期限が切れている when 今日 >= 有効期限").Replace)
	for _, want := range []string{
		"| 3-a | 変更 | テスト条件: 【追加】今日が、有効期限と同じ<br>テスト条件: 【削除】~~今日が、有効期限の1日後~~<br>有効期限: 2027-01-14 → 2027-01-15 |",
		"| 6-a | 変更 | テスト条件: 【追加】今日が、有効期限の1日前<br>テスト条件: 【削除】~~今日が、有効期限と同じ~~<br>有効期限: 2027-01-15 → 2027-01-16 |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "| 変更 | テスト条件"); n != 5 {
		t.Errorf("変わった行が %d。5のはず:\n%s", n, got)
	}
}

// テスト条件の文が変わらない値の変更（例の値）も出る。期待値の列も比べる。
func TestDiffTestDataExample(t *testing.T) {
	got := couponDataDiff(t, strings.NewReplacer("example 2027-01-31", "example 2027-02-28").Replace)
	if !strings.Contains(got, "有効期限: 2027-01-31 → 2027-02-28") {
		t.Errorf("例の値の変更が出ない:\n%s", got)
	}
	if strings.Contains(got, "テスト条件:") {
		t.Errorf("テスト条件は変わっていない:\n%s", got)
	}
	got = couponDataDiff(t, strings.NewReplacer("使った回数 to 使った回数 + 1", "使った回数 to 使った回数 + 2").Replace)
	if !strings.Contains(got, "期待値: 使った回数: 2 → 3") {
		t.Errorf("期待値の変更が出ない:\n%s", got)
	}
}

// 行が増えてIDがずれたときは、同じテストケースの、テスト条件の文が同じ行と組にして、IDの変更を書く。
// テストケースをまたいでは組にしない。
func TestDiffTestDataShift(t *testing.T) {
	got := couponDataDiff(t, strings.NewReplacer("item 最低の購入金額: int 0.. of", "item 最低の購入金額: int 0..10000 of").Replace)
	for _, want := range []string{
		"| 6-g | 追加 | テスト条件: 最低の購入金額が10000 |",
		"| 6-h | 変更 | ID: 6-g → 6-h |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	if docs := DiffViews(loadSample(t, "coupon/spec", nil), loadSample(t, "coupon/spec", nil)); len(docs) != 0 {
		t.Errorf("同じfurumospecどうしで、変更点の文書が%d個ある", len(docs))
	}
}
