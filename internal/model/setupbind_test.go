package model

import (
	"os"
	"strings"
	"testing"
)

// setup の結ぶ行と new の、エラー。名前が違い、同じ entity の given が前の setup にあれば、結ぶ行か new が要る。
func TestSetupBindErrors(t *testing.T) {
	raw, err := os.ReadFile("../../cmd/furumo/testdata/references-setup-twice/merge.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	base := string(raw)
	chain := `scenario 統合先も統合した { setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 }; given 会員 is 一回目.統合元 }`
	for _, c := range []struct {
		name, scenario, want string
	}{
		{"結ぶ行が無い", `scenario 統合先も統合した { setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 } }`,
			`given "会員" of scenario "統合先の統合先を調べる.統合先も統合した" has the same entity as given "一回目.統合元", "一回目.統合先", "二回目.統合元", "二回目.統合先" of the setups before it`},
		{"関係で決まる given の new", `scenario 統合先も統合した { setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 }; given 会員 is 一回目.統合元; new 先 }`,
			`given "先" of scenario "統合先の統合先を調べる.統合先も統合した" follows "会員.統合先", so it cannot be new`},
		{"意味の無い new", strings.Replace(chain, "as 一回目;", "as 一回目 { new 統合元 };", 1),
			`new 統合元 has no effect`},
		{"無い setup の名前", strings.Replace(chain, "一回目.統合先", "三回目.統合先", 1),
			`no setup named "三回目" is written before it`},
		{"結ぶ行と new の両方", strings.Replace(chain, "new 統合先", "new 統合元", 1),
			`given "統合元" has both a binding and new`},
		{"関係で決まる given を結ぶ", strings.Replace(chain, "given 会員 is 一回目.統合元", "given 会員 is 一回目.統合元; given 先 is 一回目.統合先", 1),
			`given "先" of scenario "統合先の統合先を調べる.統合先も統合した" follows`},
		{"名前の規則で同じレコードになり、2回目が始まらない", strings.Replace(chain, "setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 }", "setup 会員を統合する as 二回目", 1),
			`by name, "統合元" of setup "二回目" is "統合元" of setup "一回目", "統合先" of setup "二回目" is "統合先" of setup "一回目". to use another record`},
		{"入れ子の setup の名前を外側から指す", `scenario 統合先も統合した { setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { given 統合元 is 一回目.統合先; new 統合先 }; given 会員 is 一回目.統合元 } }
    } } }
usecase 入れ子 by 店の端末 { from 会員サーバー.会員を取得する {
    case 会員.統合先 is null { untested "題材の外" }
    case 会員.統合先 is not null {
      case 先.状態 is 確定 { scenario 2回目の統合元 { setup 統合先の統合先を調べる.統合先も統合した; given 会員 is 二回目.統合元 } }
      case 先.状態 is 統合済み | 退会済み { untested "題材の外"`,
			`setup "二回目" is written in scenario "統合先の統合先を調べる.統合先も統合した", which a setup of this scenario runs, and this scenario cannot name it. bind to a given of that scenario: given 会員 is <given>`},
		{"setup が2つで名前の無い結ぶ行", strings.Replace(chain, "given 会員 is 一回目.統合元", "given 会員 is 統合元", 1),
			`there are 2 setups before it. write the setup's name`},
	} {
		src := strings.Replace(base, chain, c.scenario, 1)
		if src == base && c.scenario != chain {
			t.Fatalf("%s: 題材を置き換えられない", c.name)
		}
		var got []string
		for _, d := range build(t, src) {
			got = append(got, d.Msg)
		}
		if !strings.Contains(strings.Join(got, "\n"), c.want) {
			t.Errorf("%s: %q が無い:\n%s", c.name, c.want, strings.Join(got, "\n"))
		}
	}
}

// 2つの setup に、名前が同じで別のレコードの given があると、名前の規則で決まらない。
func TestSetupBindAmbiguous(t *testing.T) {
	raw, err := os.ReadFile("../../cmd/furumo/testdata/references-setup-twice/merge.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(raw), `entry 会員を取得する query by 店の端末 {
    describe "会員を返す。統合済みの会員なら、統合先の会員を返す"
    given 会員: 会員 "会員証の会員"`, `entry 会員を取得する query by 店の端末 {
    describe "会員を返す。統合済みの会員なら、統合先の会員を返す"
    given 統合先: 会員 "会員証の会員"`, 1)
	src = strings.Replace(src, "case 会員.統合先 is null { scenario 統合していない会員を取得する }\n    case 会員.統合先 is not null {", "case 統合先.統合先 is null { scenario 統合していない会員を取得する }\n    case 統合先.統合先 is not null {", 1)
	src = strings.Replace(src, "given 先: 会員.統合先\n    when 会員.統合先 is null { result 会員を返す }\n    when 会員.統合先 is not null {", "given 先: 統合先.統合先\n    when 統合先.統合先 is null { result 会員を返す }\n    when 統合先.統合先 is not null {", 1)
	src = strings.Replace(src, "{ setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { new 統合元 }; given 会員 is 一回目.統合元 } }\n      case 先.状態 is 統合済み", "{ setup 会員を統合する as 一回目; setup 会員を統合する as 二回目 { new 統合元; new 統合先 } } }\n      case 先.状態 is 統合済み", 1)
	var got []string
	for _, d := range build(t, src) {
		got = append(got, d.Msg)
	}
	want := `given "統合先" of scenario "会員を取得する.2回統合したあとで統合先を返す" matches 2 records by name, of setups "一回目" and "二回目". write "given 統合先 is 一回目.統合先" or "given 統合先 is 二回目.統合先"`
	if !strings.Contains(strings.Join(got, "\n"), want) {
		t.Errorf("%q が無い:\n%s", want, strings.Join(got, "\n"))
	}
}

// state を持たない entity の given（経路が state を読まない given）も、名前の規則と結ぶ行の対象になる。
func TestSetupBindStatelessGiven(t *testing.T) {
	src := func(final string) string {
		return `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 { state 状態: 未登録 { describe "未登録の会員" } | 登録済み { describe "登録済みの会員" } }
  entity メモ { }
  entry 登録する command by 管理者 {
    describe "会員を登録する"
    given 会員: 会員 "登録する会員"
    given メモ: メモ "添えるメモ"
    when 会員.状態 is 登録済み { fail 登録済み }
    when 会員.状態 is 未登録 { move 会員.状態: 未登録 to 登録済み; result 登録完了 }
  }
  entry 読む query by 管理者 {
    describe "会員とメモを読む"
    given 会員: 会員 "読む会員"
    given 紙: メモ "読むメモ"
    when 会員.状態 is 未登録 { fail 未登録 }
    when 会員.状態 is 登録済み { result 読めた }
  }
}
usecase 登録する by 管理者 { from S.登録する {
  case 会員.状態 is 登録済み { scenario 登録済みは登録できない }
  case 会員.状態 is 未登録 { scenario 会員を登録する }
} }
usecase 読む by 管理者 { from S.読む {
  case 会員.状態 is 未登録 { scenario 未登録は読めない }
  case 会員.状態 is 登録済み { scenario 登録した会員を読む { setup 会員を登録する` + final + ` } }
} }
`
	}
	msgs := func(s string) string {
		var got []string
		for _, d := range build(t, s) {
			got = append(got, d.Msg)
		}
		return strings.Join(got, "\n")
	}
	want := `given "紙" of scenario "読む.登録した会員を読む" has the same entity as given "メモ" of the setups before it`
	if got := msgs(src("")); !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
	for _, final := range []string{"; new 紙", "; given 紙 is メモ"} {
		if got := msgs(src(final)); strings.Contains(got, "same entity") || strings.Contains(got, "no setup") {
			t.Errorf("%s: エラーが出た:\n%s", final, got)
		}
	}
}
