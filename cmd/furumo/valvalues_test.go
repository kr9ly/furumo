package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 経路が読まない、集合のレコードの先の値は、同じ行の同じ項目の値にそろえる。要素が、値を出した given と同じレコードを指すことがある。
func TestSetUnreadHopValue(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/set-unread-hop"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "| 1 | 1 | (「カートが「会員のカート」で商品が「商品」の明細」1, 1) |"; !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
}

// 集合のレコードの先の項目として使う、トップレベルの項目は、使っていないと言わない。
func TestTopItemUsedThroughSet(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"check", "testdata/top-item-through-set"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String() + errOut.String(); strings.Contains(all, "no values block uses it") {
		t.Errorf("使っている項目に警告が出る:\n%s", all)
	}
}

// 操作によって given の説明が違う関連端の集合は、名前を「の」でつなぐ。
func TestRelationSetNameWithoutText(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/top-item-through-set"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); !strings.Contains(all, "| カートの明細 |") || strings.Contains(all, "カート.明細") {
		t.Errorf("集合の名前が「カートの明細」でない:\n%s", all)
	}
}

// 無いかもしれない given は、経路が有ると言わなければ、集合に数えない。集合が0件の分岐は通れる。
func TestAbsentRecordNotInSet(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/absent-set-member"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); strings.Contains(all, "実行不可能") {
		t.Errorf("通れる分岐が実行不可能になる:\n%s", all)
	}
}

// delete だけがある経路でも、削除より前の読み（state の事前条件）は、削除前の件数で解く。1件を消して0件になる分岐は通れる。
func TestCountBeforeDelete(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/count-before-delete"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); strings.Contains(all, "実行不可能") {
		t.Errorf("通れる分岐が実行不可能になる:\n%s", all)
	}
}

// 値の行の条件の「given is null」。経路が有無を言えば、その側の条件だけが残り、行を書いた順に左右されない。
func TestRowNullCondition(t *testing.T) {
	views := func(name string) string {
		var out, errOut bytes.Buffer
		if code := run([]string{"views", name, "-system", "サーバー", "testdata/row-null"}, &out, &errOut); code != 0 {
			t.Fatalf("code %d: %s", code, errOut.String())
		}
		return out.String()
	}
	data := views("test-data")
	for _, want := range []string{"| 1 | 1-a | - | - | 存在しない |", "| 2 | 2-a | 数量が上限より1小さい | 99 | 98 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
	scenario := views("scenario-tests")
	if strings.Contains(scenario, "存在しないか") || !strings.Contains(scenario, "明細が存在する<br>- 数量が上限より小さい |") {
		t.Errorf("経路が言う有無の条件が残る:\n%s", scenario)
	}
}

// 経路が有無を言わないのに、同じ結果の行が「is null」と「is not null」の両方を書くとエラー。
func TestRowNullUnsaid(t *testing.T) {
	src, err := os.ReadFile("testdata/row-null/a.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(src), "        when 追加済み is null { create 追加済み { カート = カート; 商品 = 商品 } }\n        when 追加済み is not null { }\n", "", 1)
	s = s[:strings.Index(s, "usecase ")] + `usecase 追加する by 購入者 {
  from サーバー.追加する {
    case サーバー.数を確かめる is 上限以内 { scenario 追加 }
    case サーバー.数を確かめる is 上限に到達 { scenario 上限 }
  }
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	run([]string{"check", dir}, &out, &errOut)
	want := `"サーバー.数を確かめる" is "上限以内" has rows with both "追加済み is null" and "追加済み is not null"`
	if got := out.String() + errOut.String(); !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 条件で選ぶ集合の given に、1件の given が含まれる行は、そのレコードの組に名前を付ける。
func TestSetGivenIncludesGiven(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/set-given-member"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	// 組の名前で読めるので、含まれることを文では書かない
	if strings.Contains(out.String(), "が含まれる") {
		t.Errorf("組の名前があるのに、含まれる文がある:\n%s", out.String())
	}
	for _, want := range []string{
		`| 999 | (1001) (「取り下げる注文」999) |`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q が無い:\n%s", want, out.String())
		}
	}
}

// create [*] の { } の値の項目は、作成の行に書く。元の entity に無い項目はエラー。
func TestCreateEachItems(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/create-each-items"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "数量は明細の明細数量"; !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
	src, err := os.ReadFile("testdata/create-each-items/g.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "g.furumospec"), []byte(strings.Replace(string(src), "中身.明細数量", "中身.数量", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errOut.Reset()
	run([]string{"check", dir}, &out, &errOut)
	if got, want := out.String()+errOut.String(), `"数量" is not a value item of entity "明細"`; !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 1件の create の値の項目も、作成の行に書く。
func TestCreateOneItemLine(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/create-one-item"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "「注文の明細」が作成される: 注文は「確定した注文」、数量は明細数量"; !strings.Contains(out.String(), want) || strings.Contains(out.String(), "数量が明細数量になる") {
		t.Errorf("%q の1行になっていない:\n%s", want, out.String())
	}
}

// 条件で選ぶ given の説明は、テストデータの列の見出しとテスト条件の文に使う。
func TestConditionGivenDescription(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/desc-given"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "| 上限 | 「追加済みの明細」の数量 | 「移す元の明細」の数量 |"; !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
}

// 一覧の「any 数 < 2 or any 数 > 5」の境界は、下の端と上の端の2行で、同値パーティションは自分の側。
func TestListRangeBoundaryPartitions(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-design", "-system", "サーバー", "testdata/list-range"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	s := out.String()
	for _, want := range []string{"数量が1の明細が1件以上ある | 2-a | EP2 |", "数量が6の明細が1件以上ある | 2-b | EP3 |"} {
		if !strings.Contains(s, want) {
			t.Errorf("%q が無い:\n%s", want, s)
		}
	}
	for _, not := range []string{"数量が6の明細が1件以上ある | 2-b | EP2 |", "数量が1の明細が1件以上ある | 2-a | EP3 |"} {
		if strings.Contains(s, not) {
			t.Errorf("%q がある:\n%s", not, s)
		}
	}
}

// 誤りで終わる行は、無効の同値パーティションに入るレコードを1件だけにする（違反する値を混ぜない）。
func TestInvalidRowHasOneRecord(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/list-range"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	for _, want := range []string{"| 2 | 2-b | 明細に、数量が6の明細が1件以上ある | (6) |", "| 2 | 2-c | 明細に、数量が99の明細が1件以上ある | (99) |"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("%q が無い:\n%s", want, out.String())
		}
	}
}
