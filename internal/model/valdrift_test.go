package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// ネットショップを小さくした題材の、drift の項目のハッシュ。
func rowsShopDriftHashes(t *testing.T, edit func(string) string) map[string]string {
	t.Helper()
	v := rowsValues
	if edit != nil {
		v = edit(v)
	}
	var files []*syntax.File
	for i, src := range []string{rowsShop, v} {
		f, errs := syntax.Parse(string(rune('a'+i))+".furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	out := map[string]string{}
	for _, it := range BuildForDrift(files).DriftItems() {
		out[it.Name] = it.Hash
	}
	return out
}

// ハッシュが変わった項目の名前。
func changedItems(before, after map[string]string) []string {
	var out []string
	for _, name := range sortedKeys(after) {
		if before[name] != after[name] {
			out = append(out, name)
		}
	}
	return out
}

// テスト条件を変えると、判断を実装するコード（decision）、結果を返すコード（after）、テストデータを使うテスト（scenario）のマーカーが報告される。
func TestDriftTestConditions(t *testing.T) {
	base := driftHashesIn(t, "coupon/spec", nil)
	for _, c := range []struct {
		name string
		edit *strings.Replacer
		want string
	}{
		{"境界の比べ方", strings.NewReplacer("今日 <= 有効期限 and", "今日 < 有効期限 and", "期限が切れている when 今日 > 有効期限", "期限が切れている when 今日 >= 有効期限"),
			"クーポンを使う.クーポンを使う クーポンを使う.期限が切れたクーポンは使えない サーバー.使えるかを確かめる"},
		{"after", strings.NewReplacer("使った回数 to 使った回数 + 1", "使った回数 to 使った回数 + 2"),
			"クーポンを使う.クーポンを使う サーバー.クーポンを使う.使った"},
		// テスト条件の文は変わらず、テストデータの値だけが変わる
		{"例の値", strings.NewReplacer("example 2027-01-31", "example 2027-02-28"),
			"クーポンを使う.クーポンを使う クーポンを使う.使える回数を超えると使えない クーポンを使う.合計金額が足りないと使えない"},
		{"priority", strings.NewReplacer("priority サーバー.使えるかを確かめる: 期限が切れている, 使える回数を超えた, 合計金額が足りない", "priority サーバー.使えるかを確かめる: 使える回数を超えた, 期限が切れている, 合計金額が足りない"),
			// 両方に当てはまる組のテストデータも変わる
			"クーポンを使う.使える回数を超えると使えない クーポンを使う.期限が切れたクーポンは使えない サーバー.使えるかを確かめる"},
	} {
		got := changedItems(base, driftHashesIn(t, "coupon/spec", c.edit.Replace))
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: ハッシュが変わった項目: %v", c.name, got)
		}
	}
}

// ほかの system の呼び出しの結果の条件を変えると、呼び出しの項目と、それを含む entry の項目のハッシュが変わる。
func TestDriftCallConditions(t *testing.T) {
	base := rowsShopDriftHashes(t, nil)
	got := changedItems(base, rowsShopDriftHashes(t, strings.NewReplacer(
		"is まだ入る when カートの数 < カートの上限", "is まだ入る when カートの数 + 1 < カートの上限",
		"is 上限に達している when カートの数 is カートの上限", "is 上限に達している when カートの数 + 1 >= カートの上限").Replace))
	for _, want := range []string{"サーバー.入れる", "サーバー.入れる > データベース.カートの上限を確かめる"} {
		if !contains(got, want) {
			t.Errorf("%q のハッシュが変わらない: %v", want, got)
		}
	}
	for _, name := range got {
		if strings.HasPrefix(name, "サーバー.変える") {
			t.Errorf("条件を変えていない entry のハッシュが変わった: %v", got)
		}
	}
}

// -before の説明。テストデータの行は、scenario の中の順で突き合わせ、変わった列だけを書く。番号がずれたら、前のIDも書く。
func TestDiffDataLines(t *testing.T) {
	before := []string{
		"test data サーバー 1-a 3-a\t今日が、有効期限の1日後\t今日=2027-01-15\t有効期限=2027-01-14",
		"test data サーバー 1-b 3-b\t使った回数が0\t今日=2027-01-15\t有効期限=2027-01-31",
		"test data サーバー 1-c 3-c\t合計金額が1\t合計金額=1",
	}
	after := []string{
		"test data サーバー 1-a 4-a\t今日が、有効期限と同じ\t今日=2027-01-15\t有効期限=2027-01-15",
		"test data サーバー 1-b 4-b\t使った回数が0\t今日=2027-01-15\t有効期限=2027-01-31",
	}
	got := strings.Join(DiffDataLines(before, after), "\n")
	want := `test data for "サーバー" 4-a (was 3-a): test condition added: 今日が、有効期限と同じ; test condition removed: 今日が、有効期限の1日後; 有効期限: 2027-01-14 → 2027-01-15
test data for "サーバー" 3-c: removed: 合計金額が1`
	if got != want {
		t.Errorf("説明:\n%s", got)
	}
}

// 行の順が入れ替わっただけなら、値の変更とせず、前のIDと一緒に、動いたとだけ書く。
func TestDiffDataLinesSwapped(t *testing.T) {
	before := []string{
		"test data サーバー 1-a 1-a\t金額が、最低金額と同じ\t金額=2000\t最低金額=2000",
		"test data サーバー 1-b 1-b\t支払う日が、期限と同じ\t支払う日=2027-01-15\t期限=2027-01-15",
	}
	after := []string{before[1], before[0]}
	after[0] = strings.Replace(after[0], "1-b 1-b", "1-a 1-a", 1)
	after[1] = strings.Replace(after[1], "1-a 1-a", "1-b 1-b", 1)
	got := strings.Join(DiffDataLines(before, after), "\n")
	want := `test data for "サーバー" 1-a (was 1-b): moved
test data for "サーバー" 1-b (was 1-a): moved`
	if got != want {
		t.Errorf("説明:\n%s", got)
	}
}
