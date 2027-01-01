package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// after に「項目 is 値 when 条件」だけを書いた操作も、条件ごとに1行を出す（会員の種類ごとに、期限の日が違う）。
// 前は、条件の項目が列挙だけだと、行を作らず、節ごと出なかった。
func TestAfterIsOnlyRows(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, afterIsDateSpec))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 今日 | 種類 | 期待値: 期限の日 |",
		"| 1 | 1-a | - | 2027-01-15 | 一般 | 2027-01-22 |",
		"| 1 | 1-b | - | 2027-01-15 | 学生 | 2027-01-29 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// setup のあるテストケースでも、「項目 is 値 when 条件」の条件ごとに1行を出し、条件の項目を列に出す。
// 前は、種類の列が無く、期待値がいつも最初の条件の値（7日）だった。
func TestAfterIsAfterSetup(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, afterIsSetupSpec))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 最初: 種類 | 最初: 件数 | 期待値: 日数 |",
		"| 1 | 1-a | - | 一般 | 1 | 7 |",
		"| 1 | 1-b | - | 学生 | 1 | 14 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const afterIsDateSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  entity 予約 { external "この題材の操作では作らない"; state 状況: 待ち { describe "用意を待っている" } | 用意済み { describe "用意できている" } | 取り消し済み { describe "取り消した" } }
  decision 期限を確かめる() { describe "期限を過ぎたかを確かめる"; result 期限内; result 期限切れ }
  entry 用意する command by 窓口 {
    describe "本を用意する"
    given 会員: 会員 "予約した会員"
    given 予約: 予約 "用意する予約"
    when 予約.状況 is 待ち { move 予約.状況: 待ち to 用意済み; result 用意した }
    when 予約.状況 is 用意済み | 取り消し済み { fail 用意できない }
  }
  entry 期限を調べる command by 窓口 {
    describe "期限を過ぎた予約を取り消す"
    given 予約: 予約 "調べる予約"
    when 予約.状況 is 用意済み {
      call 期限を確かめる() {
        when result 期限内 { result 残した }
        when result 期限切れ { move 予約.状況: 用意済み to 取り消し済み; result 取り消した }
      }
    }
    when 予約.状況 is 待ち | 取り消し済み { result 対象が無い }
  }
}
values 期限 {
  item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }
  item 今日: date of environment { describe "処理をする日"; example 2027-01-15 }
  item 期限の日: date of サーバー.予約 { describe "受け取れる最後の日"; example 2027-01-20 }
  サーバー.期限を確かめる is 期限内 when 今日 <= 期限の日
  サーバー.期限を確かめる is 期限切れ when 今日 > 期限の日
  after サーバー.用意する is 用意した {
    期限の日 is 今日 + 7 day when 種類 is 一般
    期限の日 is 今日 + 14 day when 種類 is 学生
  }
}
usecase 用意する { from サーバー.用意する { case 予約.状況 is 待ち { scenario 用意する { e2e } } case 予約.状況 is 用意済み | 取り消し済み { scenario 用意できない } } }
usecase 期限を調べる { from サーバー.期限を調べる {
  case 予約.状況 is 用意済み {
    case サーバー.期限を確かめる is 期限内 { scenario 残す { e2e { setup 用意する.用意する } } }
    case サーバー.期限を確かめる is 期限切れ { scenario 取り消す { e2e { setup 用意する.用意する } } }
  }
  case 予約.状況 is 待ち | 取り消し済み { scenario 対象が無い }
} }
`

const afterIsSetupSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  entity 予約 { external "この題材の操作では作らない"; state 状況: 無い { describe "予約していない" } | 待ち { describe "待っている" } | 用意済み { describe "用意できている" } }
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 上限 }
  entry 予約する command by 窓口 { describe "予約する"; given 会員: 会員 "会員"; given 予約: 予約 "予約"
    when 予約.状況 is 無い { call 確かめる() { when result よい { move 予約.状況: 無い to 待ち; result 予約した } when fail 上限 { fail 上限 } } }
    when 予約.状況 is 待ち | 用意済み { fail 予約済み } }
  entry 用意する command by 窓口 { describe "用意する"; given 会員: 会員 "会員"; given 予約: 予約 "予約"
    when 予約.状況 is 待ち { move 予約.状況: 待ち to 用意済み; result 用意した }
    when 予約.状況 is 無い | 用意済み { fail 用意できない } }
}
values 件数 {
  item 種類: 学生 | 一般 of サーバー.会員 { describe "会員の種類" }
  item 件数: int 0..5 of サーバー.会員 { describe "件数"; example 1 }
  item 日数: int 1..30 of サーバー.予約 { describe "受け取りまでの日数"; example 5 }
  サーバー.確かめる is よい when (種類 is 学生 and 件数 < 5) or (種類 is 一般 and 件数 < 3)
  サーバー.確かめる is 上限 when (種類 is 学生 and 件数 >= 5) or (種類 is 一般 and 件数 >= 3)
  after サーバー.予約する is 予約した { 件数 to 件数 + 1 }
  after サーバー.用意する is 用意した { 日数 is 7 when 種類 is 一般; 日数 is 14 when 種類 is 学生 }
}
usecase 予約 { from サーバー.予約する { case 予約.状況 is 無い { case サーバー.確かめる is よい { scenario 予約する { e2e } } case サーバー.確かめる is 上限 { scenario 断る } } case 予約.状況 is 待ち | 用意済み { scenario 予約済み } } }
usecase 用意 { from サーバー.用意する { case 予約.状況 is 待ち { scenario 用意する { e2e { setup 予約する } } } case 予約.状況 is 無い | 用意済み { scenario 用意できない } } }
`

// 前の手順の after の「項目 is 値 when 条件」が変えた値を、あとの手順の値につなぐ。
// 用意した日数は、一般なら7、学生なら14。前は、つながずに、9、1、10、30を準備する値として出した。
func TestAfterIsChained(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, afterIsChainSpec))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 最初: 種類 | 手順1のあと: 日数 |",
		"| 1 | 1-a | - | 一般 | 7 |",
		"| 2 | 2-a | - | 学生 | 14 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "日数が30") {
		t.Errorf("前の手順のあとでは作れない値の行がある:\n%s", doc)
	}
}

// 期限の日を、今日の7日後か14日後にしたあとでは、今日が期限を過ぎることは無い（今日は、テストケースの中で1つ）。
func TestAfterIsChainedDate(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, afterIsDateSpec))
	for _, want := range []string{
		"| 1 | 1-a | - | 2027-01-15 | 一般 | 2027-01-22 |",
		"| 2 | 2-a | 実行不可能 | - | - | - |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const afterIsChainSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  entity 予約 { external "この題材の操作では作らない"; state 状況: 待ち { describe "用意を待っている" } | 用意済み { describe "用意できている" } | 渡した { describe "渡した" } }
  decision 確かめる() { describe "日数を確かめる"; result 短い; result 長い }
  entry 用意する command by 窓口 {
    describe "本を用意する"
    given 会員: 会員 "予約した会員"
    given 予約: 予約 "用意する予約"
    when 予約.状況 is 待ち { move 予約.状況: 待ち to 用意済み; result 用意した }
    when 予約.状況 is 用意済み | 渡した { fail 用意できない }
  }
  entry 渡す command by 窓口 {
    describe "本を渡す"
    given 予約: 予約 "渡す予約"
    when 予約.状況 is 用意済み { call 確かめる() { when result 短い { move 予約.状況: 用意済み to 渡した; result 短い期限で渡した } when result 長い { move 予約.状況: 用意済み to 渡した; result 長い期限で渡した } } }
    when 予約.状況 is 待ち | 渡した { fail 渡せない }
  }
}
usecase 用意する { from サーバー.用意する { case 予約.状況 is 待ち { scenario 用意する { e2e } } case 予約.状況 is 用意済み | 渡した { scenario 用意できない } } }
usecase 渡す { from サーバー.渡す { case 予約.状況 is 用意済み {
  case サーバー.確かめる is 短い { scenario 短い期限で渡す { e2e { setup 用意する.用意する } } }
  case サーバー.確かめる is 長い { scenario 長い期限で渡す { e2e { setup 用意する.用意する } } } }
  case 予約.状況 is 待ち | 渡した { scenario 渡せない } } }

values 日数 {
  item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }
  item 日数: int 1..30 of サーバー.予約 { describe "期限までの日数"; example 5 }
  サーバー.確かめる is 短い when 日数 < 10
  サーバー.確かめる is 長い when 日数 >= 10
  after サーバー.用意する is 用意した { 日数 is 7 when 種類 is 一般; 日数 is 14 when 種類 is 学生 }
}
`

// トリガーに after が無くても、前の手順が変えた値（予約の件数）を期待値に出す。期待値は、最初の値に、全部の手順の after を順に適用した値。
func TestExpectFromPriorStep(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, strings.Replace(afterIsSetupSpec, "  after サーバー.用意する is 用意した { 日数 is 7 when 種類 is 一般; 日数 is 14 when 種類 is 学生 }\n", "", 1)))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 最初: 件数 | 期待値: 件数 |",
		"| 1 | 1-a | - | 1 | 2 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 「項目 is 値 when 条件」の行どうしの重なりは、足す数も比べる。「今日 + 7 day」と「今日 + 14 day」は違う値なので、
// 条件が重なればエラーにする。同じ値（どちらも「今日 + 7 day」）の行は、重なってもよい。
func TestAfterIsOverlapWithTerms(t *testing.T) {
	msgs := func(src string) []string {
		f, errs := syntax.Parse("refund.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		var out []string
		for _, d := range diags {
			if !d.Note {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	overlap := strings.Replace(afterIsDateSpec, "期限の日 is 今日 + 14 day when 種類 is 学生", "期限の日 is 今日 + 14 day when 種類 is 一般 | 学生", 1)
	want := `the conditions of "期限の日" after "サーバー.用意する" is "用意した" "今日" + 7 day and "今日" + 14 day overlap, for example when "種類" is 一般. narrow the conditions`
	if got := msgs(overlap); len(got) != 1 || got[0] != want {
		t.Errorf("値の違う行の重なり: %q", got)
	}
	same := strings.Replace(overlap, "今日 + 14 day", "今日 + 7 day", 1)
	if got := msgs(same); len(got) != 0 {
		t.Errorf("同じ値の行の重なり: %q", got)
	}
}

// after の「項目 to 定数」は、範囲の端も定数なら、比べた結果も定数で読む。前は「both sides are constants」のエラーになった。
func TestAfterToConstant(t *testing.T) {
	var got []string
	for _, d := range build(t, afterConstSpec) {
		got = append(got, d.Msg)
	}
	if len(got) != 0 {
		t.Errorf("定数: %q", got)
	}
	got = nil
	for _, d := range build(t, strings.Replace(afterConstSpec, "{ ポイント to 0 }", "{ ポイント to 2000000 }", 1)) {
		got = append(got, d.Msg)
	}
	want := `after "会員サーバー.ポイントを消す" is "消去完了", "ポイント" can become more than 1000000, outside 0..1000000, when any value. add a branch that handles it, or narrow the condition that leads to "消去完了"`
	if len(got) != 1 || got[0] != want {
		t.Errorf("範囲の外の定数: %q", got)
	}
}

const afterConstSpec = `
actor 会員
shape ネットワーク越し { fail 届かない not applied }
system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"; @note "値のデータソース" }
  entry ポイントを消す command by 会員 {
    describe "会員のポイントを0にする"
    given 会員: 会員 "ポイントを消す会員"
    result 消去完了
  }
}
values ポイント {
  item ポイント: int 0..1000000 of 会員サーバー.会員 { describe "会員のポイントの残り"; example 500 }
  after 会員サーバー.ポイントを消す is 消去完了 { ポイント to 0 }
}
usecase ポイントを消す by 会員 { from 会員サーバー.ポイントを消す { scenario ポイントを消す } }
`

// 経路が state を読まないときは、行が残る。条件の state は、state の値の describe で書く。
func TestAfterIsStateDescribe(t *testing.T) {
	i := strings.Index(closeSpec, "    when 図書館.休館 is 開館中 {")
	j := strings.Index(closeSpec, "values 一覧 {")
	k := strings.Index(closeSpec, "usecase 臨時休館にする")
	src := closeSpec[:i] + `    call 検索.一覧を作る() {
      when result 作成完了 { result 休館完了 }
      when fail 届かない { fail 検索に届かない }
    }
  }
}

` + closeSpec[j:k] + "usecase 臨時休館にする by 司書 { from サーバー.臨時休館にする { scenario 臨時休館にする } }\n"
	m := loadRefundWith(t, src)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "「開館している図書館」で状態が貸出可なら「載っている」"
	if !strings.Contains(doc, want) || strings.Contains(doc, "図書館.休館") {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// after の「項目 is 値 when 条件」の条件の state は、呼び出しの前の値で読む。同じ経路で、呼び出しより前の move が変えた
// 値を読む（休館中にしてから一覧を作るので、一覧の本は「載っていない」）。前は、経路の始まりの値（開館中）で読んだ。
func TestAfterIsStateBeforeCall(t *testing.T) {
	m := loadRefundWith(t, closeSpec)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "「作成完了」を返す。一覧の本は「載っていない」"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

const closeSpec = `
actor 司書
shape ネットワーク越し { fail 届かない not applied }

system 検索 as ネットワーク越し {
  describe "本の検索の仕組み"
  operation 一覧を作る query {
    describe "貸出できる本の一覧を作る"
    result 作成完了
  }
}

system サーバー as ネットワーク越し {
  describe "図書館のサーバー"
  entity 図書館 { external "この題材の操作では作らない"
    state 休館: 開館中 { describe "開館している図書館" } | 休館中 { describe "休館している図書館"; external "休館日になる" }
  }
  entity 本 { external "この題材の操作では作らない"; @note "値のデータソース" }
  entry 臨時休館にする command by 司書 {
    describe "図書館を臨時休館にして、貸出できる本の一覧を返す"
    given 図書館: 図書館 "休館にする図書館"
    given 本: 本 "図書館の本の1冊"
    when 図書館.休館 is 開館中 {
      move 図書館.休館: 開館中 to 休館中
      call 検索.一覧を作る() {
        when result 作成完了 { result 休館完了 }
        when fail 届かない { fail 検索に届かない }
      }
    }
    when 図書館.休館 is 休館中 { result 休館済み }
  }
}

values 一覧 {
  item 状態: 貸出可 | 貸出中 of サーバー.本 { describe "本の状態" }
  item 一覧の本: 載っている | 載っていない of 検索.一覧を作る { describe "作った一覧に本が載っているか" }
  after 検索.一覧を作る is 作成完了 {
    一覧の本 is 載っていない when 図書館.休館 is 休館中
    一覧の本 is 載っている when 図書館.休館 is 開館中 and 状態 is 貸出可
    一覧の本 is 載っていない when 図書館.休館 is 開館中 and 状態 is 貸出中
  }
}

usecase 臨時休館にする by 司書 {
  from サーバー.臨時休館にする {
    case 図書館.休館 is 開館中 { scenario 臨時休館にする }
    case 図書館.休館 is 休館中 { scenario もう休館している }
  }
}
`
