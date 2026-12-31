package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// クーポンの見本のテスト条件を書き換えて、テストデータの差分を、サーバーのテストで出す。
func couponDataDiff(t *testing.T, edit func(string) string) string {
	t.Helper()
	before := loadSample(t, "testdata/coupon/spec", nil)
	after := loadSample(t, "testdata/coupon/spec", edit)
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
		"利用日 <= 有効期限 and", "利用日 < 有効期限 and",
		"有効期限切れ when 利用日 > 有効期限", "有効期限切れ when 利用日 >= 有効期限").Replace)
	for _, want := range []string{
		"| 3-a | 変更 | テスト条件: 【追加】利用日が有効期限と同じ<br>テスト条件: 【削除】~~利用日が有効期限の1日後~~<br>有効期限: 2027-01-14 → 2027-01-15 |",
		"| 6-a | 変更 | テスト条件: 【追加】利用日が有効期限の1日前<br>テスト条件: 【削除】~~利用日が有効期限と同じ~~<br>有効期限: 2027-01-15 → 2027-01-16 |",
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
	got = couponDataDiff(t, strings.NewReplacer("利用回数 to 利用回数 + 1", "利用回数 to 利用回数 + 2").Replace)
	if !strings.Contains(got, "期待値: 利用回数: 2 → 3") {
		t.Errorf("期待値の変更が出ない:\n%s", got)
	}
}

// 行が増えてIDがずれたときは、同じテストケースの、テスト条件の文が同じ行と組にして、IDの変更を書く。
// テストケースをまたいでは組にしない。
func TestDiffTestDataShift(t *testing.T) {
	got := couponDataDiff(t, strings.NewReplacer("item 最低購入金額: int 0.. of", "item 最低購入金額: int 0..10000 of").Replace)
	for _, want := range []string{
		"| 6-g | 追加 | テスト条件: 最低購入金額が10000<br>",
		"| 6-h | 変更 | ID: 6-g → 6-h |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	if docs := DiffViews(loadSample(t, "testdata/coupon/spec", nil), loadSample(t, "testdata/coupon/spec", nil)); len(docs) != 0 {
		t.Errorf("同じfurumospecどうしで、変更点の文書が%d個ある", len(docs))
	}
}

// scenario を足して、テストケースの番号がずれたとき。シナリオテストの差分と同じ組でテストケースを突き合わせ、
// 前の行のIDを後の番号に読み替える。ずれた行は、IDの変更と、変わった列だけになる。
func TestDiffTestDataRenumber(t *testing.T) {
	got := couponDataDiff(t, strings.NewReplacer(
		"    result 利用可\n    fail 有効期限切れ\n", "    result 利用可\n    fail 止められている\n    fail 有効期限切れ\n",
		"          when fail 有効期限切れ { fail 有効期限切れ }\n", "          when fail 止められている { fail 止められている }\n          when fail 有効期限切れ { fail 有効期限切れ }\n",
		"        case サーバー.利用可否を判定する is 有効期限切れ {", "        case サーバー.利用可否を判定する is 止められている { scenario 止められたクーポンは使えない }\n        case サーバー.利用可否を判定する is 有効期限切れ {",
		"  item 有効期限: date", "  item 止めた: 止めている | 止めていない of サーバー.クーポン\n  item 有効期限: date",
		"is 利用可 when 利用日 <= 有効期限 and", "is 利用可 when 止めた is 止めていない and 利用日 <= 有効期限 and",
		"  サーバー.利用可否を判定する is 有効期限切れ when", "  サーバー.利用可否を判定する is 止められている when 止めた is 止めている\n  サーバー.利用可否を判定する is 有効期限切れ when",
		"priority サーバー.利用可否を判定する: 有効期限切れ,", "priority サーバー.利用可否を判定する: 止められている, 有効期限切れ,").Replace)
	for _, want := range []string{
		"| 3-a | 追加 | テスト条件: 止めたが止めている。利用日が有効期限より後<br>利用日: 2027-01-15<br>止めた: 止めている<br>有効期限: 2027-01-14 |",
		"| 4-a | 変更 | ID: 3-a → 4-a<br>止めた: - → 止めていない |",
		"| 7-g | 変更 | ID: 6-g → 7-g<br>止めた: - → 止めていない |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	if strings.Contains(got, "| 削除 |") {
		t.Errorf("番号がずれただけの行が削除になっている:\n%s", got)
	}
}

// 追加した行は、テスト条件だけでなく、準備する値も書く。テスト条件の無い行でも、何を足したかが読める。
func TestDiffTestDataAddedValues(t *testing.T) {
	before := []*view.Table{{Columns: []string{"テストケース", "ID", "テスト条件", "金額"}, Rows: [][]string{{"1", "1-a", "", "50"}}}}
	after := []*view.Table{{Columns: []string{"テストケース", "ID", "テスト条件", "金額"}, Rows: [][]string{{"1", "1-a", "", "50"}, {"1", "1-b", "", "70"}}}}
	tbl := diffValueRows(before, after, nil)
	if tbl == nil || len(tbl.Rows) != 1 || tbl.Rows[0][2] != "金額: 70" {
		t.Errorf("追加した行: %v", tbl)
	}
	got := strings.Join(DiffDataLines([]string{"test data サーバー 1-a 1-a\t\t金額=50"}, []string{"test data サーバー 1-a 1-a\t\t金額=50", "test data サーバー 1-b 1-b\t\t金額=70"}), "\n")
	if got != `test data for "サーバー" 1-b: added: 金額: 70` {
		t.Errorf("drift の説明: %s", got)
	}
}

// scenario を untested に替えたときと、untested の理由だけを変えたときは、シナリオテストの差分に、テスト対象外にしたことと理由を出す。
func TestDiffUntested(t *testing.T) {
	changes := func(before, after func(string) string) string {
		t.Helper()
		b := loadSample(t, "testdata/coupon/spec", before)
		a := loadSample(t, "testdata/coupon/spec", after)
		for _, m := range []*Model{b, a} {
			if err := m.SetScope([]string{"サーバー"}); err != nil {
				t.Fatal(err)
			}
		}
		got := ""
		for _, d := range DiffViews(b, a) {
			if d.ID != "scenario-test-changes.diff" {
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
	untested := func(reason string) func(string) string {
		return func(s string) string {
			return strings.Replace(s, "scenario 合計金額が足りないと適用できない", `untested "`+reason+`"`, 1)
		}
	}
	got := changes(nil, untested("省く"))
	if !strings.Contains(got, "| テスト対象外にした | 合計金額が足りないと適用できない | テスト対象外の理由: 省く<br>【削除】~~") {
		t.Errorf("テスト対象外にした行が無い:\n%s", got)
	}
	got = changes(untested("省く"), untested("あとで決める"))
	want := "| - | 変更 | （テスト対象外: "
	if !strings.Contains(got, want) || !strings.Contains(got, "の結果が「最低購入金額未満」） | テスト対象外の理由: 【追加】あとで決める<br>テスト対象外の理由: 【削除】~~省く~~ |") {
		t.Errorf("理由だけの変更の行が無い:\n%s", got)
	}
}
