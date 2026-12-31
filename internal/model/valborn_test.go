package model

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const bornSpec = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 {
    state 状態: 有効 { describe "登録した会員" }
  }
  decision 特典を判定する() { result 対象; result 対象外 }
  entry 会員を登録する command by 利用者 {
    describe "会員を登録する"
    given 会員: 会員 [0..1] "登録する会員"
    when 会員 is not null { fail 登録済み }
    when 会員 is null {
      create 会員 { 状態 = 有効; ポイント = 0 }
      call 特典を判定する() {
        when result 対象 { result 特典つきで登録完了 }
        when result 対象外 { result 登録完了 }
      }
    }
  }
}
values 会員の値 {
  item ポイント: int 0..1000 of サーバー.会員 { describe "会員のポイント"; example 10 }
  サーバー.特典を判定する is 対象 when 会員.ポイント >= 100
  サーバー.特典を判定する is 対象外 when 会員.ポイント < 100
}
usecase 会員を登録する by 利用者 {
  from サーバー.会員を登録する {
    case 会員 is null { scenario 会員を登録する }
    case 会員 is not null { scenario 登録済みでは登録できない }
  }
}
`

func buildBorn(t *testing.T, from, to string) (*Model, []string) {
	f, errs := syntax.Parse("g.furumospec", strings.Replace(bornSpec, from, to, 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		msgs = append(msgs, d.Msg)
	}
	return m, msgs
}

// create の値の項目は、そのあとの判断が読む値になる。0では対象にならない。
func TestCreateSetsValueItem(t *testing.T) {
	_, msgs := buildBorn(t, "", "")
	all := strings.Join(msgs, "\n")
	if !strings.Contains(all, `returns 対象 cannot happen`) {
		t.Errorf("作成した値が、判断に読まれていない:\n%s", all)
	}
	if strings.Contains(all, "does not exist") {
		t.Errorf("作成の値を、存在しないレコードの読みにしている:\n%s", all)
	}
}

// create の値の項目の書き誤り。
func TestCreateValueItemErrors(t *testing.T) {
	for _, c := range []struct{ to, want string }{
		{`ポイント = "a"`, `"ポイント" is not a text`},
		{"名前 = 1", "nor a value item of it"},
		{"ポイント = 有効", "is neither"},
		{"ポイント = 2000", `the create of "会員", "ポイント" can become more than 1000`},
		{"ポイント = 0 { 状態 = 有効 }", "it takes one value, without { }"},
	} {
		_, msgs := buildBorn(t, "ポイント = 0 }", c.to+" }")
		if !strings.Contains(strings.Join(msgs, "\n"), c.want) {
			t.Errorf("%s: %q が無い: %v", c.to, c.want, msgs)
		}
	}
}

// 定数の代入だけで決まる条件は、事前条件に書かない。
func TestPreconditionAfterConstant(t *testing.T) {
	m, _ := buildBorn(t, "", "")
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	pre, tbl, _ := m.testTable(m.seqs)
	spec := fmt.Sprint(pre.Rows, tbl.Rows)
	if !strings.Contains(spec, "会員を登録する") || strings.Contains(spec, "ポイントが99以下") || strings.Contains(spec, "（「」") {
		t.Errorf("代入した値の条件が、事前条件に残っている:\n%s", spec)
	}
}

// create の { } に、文字列と時刻の定数を書ける。
func TestCreateSetsTextAndTime(t *testing.T) {
	src := strings.Replace(bornSpec, "ポイント = 0 }", `ポイント = 0; 名 = "新規"; 受付 = 23:59 }`, 1)
	src = strings.Replace(src, "values 会員の値 {", "values 会員の値 {\n  item 名: text 1..8 of サーバー.会員 { example \"a\" }\n  item 受付: time minute of サーバー.会員 { example 10:00 }", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "constant") || strings.Contains(d.Msg, "text") || strings.Contains(d.Msg, "string") {
			t.Errorf("エラーがある: %s", d.Msg)
		}
	}
}

// 作ったレコードの項目を after で足し引きすると、作る前の値が無いので、足し引きした値を書く。
func TestPostconditionAfterCreate(t *testing.T) {
	src := strings.Replace(bornSpec, "values 会員の値 {", "values 会員の値 {\n  after サーバー.特典を判定する is 対象外 { 会員.ポイント to 会員.ポイント + 100 }", 1)
	got := renderScoped(t, src, "サーバー", (*Model).testsDoc)
	if !strings.Contains(got, "ポイントが100になる") || strings.Contains(got, "ポイントが100増える") {
		t.Errorf("作成のあとの値になっていない:\n%s", got)
	}
}

// create の { } に値の項目を書くと、作ったレコードの値はその項目の値。期待値と事後条件は、作った値から求め、
// 範囲の検査も作った値を読む。
func TestCreateFromValueItem(t *testing.T) {
	src := strings.Replace(bornSpec, "ポイント = 0 }", "ポイント = 開始 }", 1)
	src = strings.Replace(src, "values 会員の値 {", "values 会員の値 {\n  item 開始: int 1..10 of environment { example 3 }\n  after サーバー.特典を判定する is 対象外 { 会員.ポイント to 会員.ポイント + 100 }", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "can become") || strings.Contains(d.Msg, "constant") {
			t.Errorf("エラーがある: %s", d.Msg)
		}
	}
	if got := renderScoped(t, src, "サーバー", (*Model).testsDoc); !strings.Contains(got, "ポイントが開始に100を足した数になる") {
		t.Errorf("事後条件:\n%s", got)
	}
	data := renderTestDataScope(t, m, []string{"サーバー"})
	for _, want := range []string{"| 1 | 101 |", "| 10 | 110 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("期待値 %q が無い:\n%s", want, data)
		}
	}
}

// create の { } に式を書ける。期待値と範囲の検査は、式の値を読む。
func TestCreateFromExpression(t *testing.T) {
	src := strings.Replace(bornSpec, "ポイント = 0 }", "ポイント = 開始 + 1 }", 1)
	src = strings.Replace(src, "values 会員の値 {", "values 会員の値 {\n  item 開始: int 1..10 of environment { example 3 }\n  after サーバー.特典を判定する is 対象外 { 会員.ポイント to 会員.ポイント + 100 }", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	data := renderTestDataScope(t, m, []string{"サーバー"})
	for _, want := range []string{"| 1 | 102 |", "| 10 | 111 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("期待値 %q が無い:\n%s", want, data)
		}
	}
	_, diags := Build([]*syntax.File{mustParse(t, strings.Replace(src, "開始 + 1 }", "開始 + 995 }", 1))})
	if !slices.ContainsFunc(diags, func(d *syntax.Error) bool { return strings.Contains(d.Msg, "can become 1001") }) {
		t.Errorf("範囲の外の式がエラーでない: %v", diags)
	}
}

// create が値を代入した項目を読む条件は、事前条件では、作成の値に置き換える。条件で値が変わる代入を通ったあとだけ、
// 「（作成のあと）」を添える。
func TestPreconditionReplacesBornValue(t *testing.T) {
	src := strings.Replace(bornSpec, `given 会員: 会員 [0..1] "登録する会員"`, `given 会員: 会員 [0..1] "登録する会員"
    given 紹介者: 会員 "紹介した会員"`, 1)
	src = strings.Replace(src, "会員.ポイント >= 100", "紹介者.ポイント > 会員.ポイント", 1)
	src = strings.Replace(src, "会員.ポイント < 100", "紹介者.ポイント <= 会員.ポイント", 1)
	got := renderScoped(t, src, "サーバー", (*Model).testsDoc)
	if !strings.Contains(got, "「紹介した会員」のポイントが1以上") || strings.Contains(got, "「登録する会員」のポイントより大きい") {
		t.Errorf("作成の値に置き換わっていない:\n%s", got)
	}
}

// create の { } には、順序の無い列挙の値も書ける。
func TestCreateSetsEnumItem(t *testing.T) {
	src := strings.Replace(bornSpec, "ポイント = 0 }", "ポイント = 0; 種別 = 一般 }", 1)
	src = strings.Replace(src, "values 会員の値 {", "values 会員の値 {\n  item 種別: 一般 | 優良 of サーバー.会員 { describe \"会員の種別\" }", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "enumeration") {
			t.Errorf("列挙の値を作成で書けない: %s", d.Msg)
		}
	}
}

// 順序の無い列挙は、項目どうしを is と is not で比べられる。
func TestCompareUnorderedEnumItems(t *testing.T) {
	src := strings.Replace(bornSpec, `given 会員: 会員 [0..1] "登録する会員"`, `given 会員: 会員 [0..1] "登録する会員"
    given 紹介者: 会員 "紹介した会員"
    given 招待者: 会員 "招待した会員"`, 1)
	src = strings.Replace(src, "values 会員の値 {", "values 会員の値 {\n  item 種別: 一般 | 優良 of サーバー.会員 { describe \"会員の種別\" }", 1)
	src = strings.Replace(src, "会員.ポイント >= 100", "紹介者.種別 is 招待者.種別", 1)
	src = strings.Replace(src, "会員.ポイント < 100", "紹介者.種別 is not 招待者.種別", 1)
	got := renderScoped(t, src, "サーバー", (*Model).testsDoc)
	if !strings.Contains(got, "「紹介した会員」の種別が「招待した会員」の種別と同じ") {
		t.Errorf("列挙の項目どうしを比べられない:\n%s", got)
	}
}
