package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// チャージの金額は、入れる値の範囲（1000から50000）の外を、範囲外の分岐で受ける。チャージしたあとの残高には上限がある。
const chargeLimitSpec = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision チャージ可否を判定する() {
    describe "チャージしたあとの残高が上限を超えないかを確かめる"
    result チャージ可
    fail 金額が範囲外
    fail 残高の上限超過
  }
  entry チャージする command by 呼ぶ側 {
    given 会員: 会員 "チャージする会員"
    call チャージ可否を判定する() {
      when result チャージ可 { result チャージ完了 }
      when fail 金額が範囲外 { fail 金額が範囲外 }
      when fail 残高の上限超過 { fail 残高の上限超過 }
    }
  }
}
usecase チャージする {
  from サーバー.チャージする {
    case サーバー.チャージ可否を判定する is チャージ可 { scenario チャージする }
    case サーバー.チャージ可否を判定する is 金額が範囲外 { scenario 範囲外の金額はチャージできない }
    case サーバー.チャージ可否を判定する is 残高の上限超過 { scenario 上限を超えるとチャージできない }
  }
}
values チャージ {
  item 残高: int 0.. of サーバー.会員 { example 30000 }
  item チャージ金額: int 1000..50000 by 呼ぶ側 { example 10000 }
  サーバー.チャージ可否を判定する is 金額が範囲外 when チャージ金額 < 1000 or チャージ金額 > 50000
  サーバー.チャージ可否を判定する is 残高の上限超過 when 残高 + チャージ金額 > 100000
  サーバー.チャージ可否を判定する is チャージ可 when チャージ金額 >= 1000 and チャージ金額 <= 50000 and 残高 + チャージ金額 <= 100000
  priority サーバー.チャージ可否を判定する: 金額が範囲外, 残高の上限超過
  after サーバー.チャージする is チャージ完了 { 残高 to 残高 + チャージ金額 }
}
`

// priority の2つの条件を両方満たす行は、範囲の中では経路の条件が成り立たないテストケース（範囲外の分岐）でも、
// 範囲の1つ外の値で、経路の条件と後ろの条件を両方満たす。計算のつながりの中の値も、範囲の1つ外の値で計算する。
func TestPrioRowOutsideRange(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, chargeLimitSpec), []string{"サーバー"})
	want := "| 2 | 2-a | チャージ金額が999以下か、50001以上。残高にチャージ金額を足した数が100000より大きい | 99002 | 999 | - |"
	if !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// 組み合わせの行の水準（等号の点か、内側か）と、内側の文の向きは、計算のつながりの補助の項目（「残高 + チャージ金額」）の値を
// つながりで求めて決める。前は、値の組に無い補助の項目を読めず、和100000の行に「足した数が100001以上」と書いた。
func TestComboLevelWithSum(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, chargeLimitSpec), []string{"サーバー"})
	if want := "| 1 | 1-e | チャージ金額が1000。残高にチャージ金額を足した数が100000 | 99000 | 1000 | 100000 |"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
	if strings.Contains(data, "100001以上") {
		t.Errorf("成功の行に、和の誤りの側の文がある:\n%s", data)
	}
	src := strings.Replace(chargeLimitSpec, "when 残高 + チャージ金額 > 100000", "when 残高 + チャージ金額 > 100000 or 残高 < 10", 1)
	src = strings.Replace(src, "and 残高 + チャージ金額 <= 100000\n", "and 残高 + チャージ金額 <= 100000 and 残高 >= 10\n", 1)
	data = renderTestDataScope(t, buildSrc(t, src), []string{"サーバー"})
	if want := "| 1 | 1-f | チャージ金額が1000。残高にチャージ金額を足した数が99999以下。残高が10 | 10 | 1000 | 1010 |"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// 範囲外の分岐が、計算のつながり（「残高 + 金額」）を読む。範囲の1つ外の値の行も、check の到達の検査も、項目の範囲を外して
// 解くので、つながりの中の金額も範囲の1つ外の値になる。前は、つながりの中の金額が範囲の中の値のまま解かれ、行の値と文が
// 合わず（「金額が50000」の行）、check が到達すると言う分岐を、テストデータが実行不可能と書いた。
const outsideSumSpec = `
shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 判定する() {
    describe "チャージできるかを確かめる"
    result 可
    fail 上限超過
    fail 範囲外
  }
  entry チャージする command by 呼ぶ側 {
    given 会員: 会員 "会員"
    call 判定する() {
      when result 可 { result チャージ完了 }
      when fail 上限超過 { fail 上限超過 }
      when fail 範囲外 { fail 範囲外 }
    }
  }
}
usecase チャージする {
  from サーバー.チャージする {
    case サーバー.判定する is 可 { scenario チャージする }
    case サーバー.判定する is 上限超過 { scenario 上限を超える }
    case サーバー.判定する is 範囲外 { scenario 範囲外 }
  }
}
values チャージ {
  item 残高: int 0.. of サーバー.会員 { example 30000 }
  item 金額: int 1..50000 by 呼ぶ側 { example 10000; untested under "x" }
  サーバー.判定する is 範囲外 when 金額 + 残高 > 50000 and 金額 > 50000 and 残高 + 金額 < 上限
  サーバー.判定する is 上限超過 when 残高 + 金額 > 100000
  サーバー.判定する is 可 when 残高 + 金額 <= 100000 and 金額 <= 50000
  priority サーバー.判定する: 範囲外, 上限超過
}
`

func TestOutsideWithSum(t *testing.T) {
	src := strings.Replace(outsideSumSpec, "残高 + 金額 < 上限", "残高 + 金額 < 50003", 1)
	f, perrs := syntax.Parse("a.furumospec", src)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラーがある: %v", d)
		}
	}
	data := renderTestDataScope(t, m, []string{"サーバー"})
	for _, want := range []string{
		"| 2 | 2-b | 金額が50001 | 50000 | 50001 |",
		"| 3 | 3-a | 金額が50001 | 1 | 50001 |",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が出力に無い:\n%s", want, data)
		}
	}
	// 和が50001より小さい組は、金額が50001では無い（残高は0以上）。check は到達しないと言う
	src = strings.Replace(outsideSumSpec, "残高 + 金額 < 上限", "残高 + 金額 < 50001", 1)
	f, _ = syntax.Parse("a.furumospec", src)
	_, diags = Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || strings.Contains(d.Msg, `scenario "範囲外" has no values that reach it`)
	}
	if !found {
		t.Errorf("到達しない分岐を言っていない: %v", diags)
	}
}

// 支払いの上限は2つ（本人確認が未確認なら50000、確認済みなら500000）。境界値分析は、同じ名前の同値パーティションの組ごとに1行。
// 前は、「有効: 支払い金額（支払い完了）」（500000以下）と「無効: 本人確認と支払い金額」の組にも、50000の行が出た
// （50000は、500000以下の側の条件の点ではない）。
const payLimitSpec = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 支払い可否を判定する() {
    describe "支払えるかを確かめる"
    result 支払い可
    fail 支払いの上限超過
    fail 残高不足
  }
  entry 支払う command by 呼ぶ側 {
    given 会員: 会員 "支払う会員"
    call 支払い可否を判定する() {
      when result 支払い可 { result 支払い完了 }
      when fail 支払いの上限超過 { fail 支払いの上限超過 }
      when fail 残高不足 { fail 残高不足 }
    }
  }
}
usecase 支払う {
  from サーバー.支払う {
    case サーバー.支払い可否を判定する is 支払い可 { scenario 支払う }
    case サーバー.支払い可否を判定する is 支払いの上限超過 { scenario 上限を超える }
    case サーバー.支払い可否を判定する is 残高不足 { scenario 残高が足りない }
  }
}
values 支払い {
  item 残高: int 0.. of サーバー.会員 { example 30000 }
  item 本人確認: 確認済み | 未確認 of サーバー.会員 { describe "本人確認が済んでいるか" }
  item 支払い金額: int 1..500000 by 呼ぶ側 { example 1000; untested under "x" }
  サーバー.支払い可否を判定する is 支払いの上限超過 when 支払い金額 > 500000 or 本人確認 is 未確認 and 支払い金額 > 50000
  サーバー.支払い可否を判定する is 残高不足 when 支払い金額 > 残高
  サーバー.支払い可否を判定する is 支払い可 when 支払い金額 <= 残高 and 支払い金額 <= 500000 and (本人確認 is 確認済み or 支払い金額 <= 50000)
  priority サーバー.支払い可否を判定する: 支払いの上限超過, 残高不足
}
`

func TestBoundaryPairsSameName(t *testing.T) {
	doc := renderTestDesign(t, buildSrc(t, payLimitSpec), []string{"サーバー"})
	if bad := "| 支払い金額 | 支払い金額が50000 |"; strings.Contains(doc, bad) {
		t.Errorf("名前の違う組の境界値の行がある:\n%s", doc)
	}
	for _, want := range []string{
		"| 支払い金額 | 支払い金額が500000 | 1-b | EP1 | 支払い金額が500001 | 2-c | EP2 |",
		"| 本人確認と支払い金額 | 支払い金額が50000 | 1-c | EP3 | 「本人確認が未確認」で支払い金額が50001 | 2-a | EP4 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// or で分けた条件の中の点（「本人確認が確認済みか、支払い金額が50000以下」の50000）の境界値の行は、点を含む側のほかの側が
// 成り立たない値（本人確認が未確認）にする。ほかの側が成り立つと、50000でも50001でも支払えて、境界を確かめない。
func TestBoundaryInsideOrOtherSideFalse(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, payLimitSpec), []string{"サーバー"})
	if want := "| 1 | 1-c | 支払い金額が50000 | 50000 | 未確認 | 50000 |"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// 行の条件の式に出るが、値の組が値を決めない（どの値でも結果は変わらない）、例の無い列挙の欄は「-」。空の欄は、例の無い境界だけ。
func TestUndecidedEnumCellIsDash(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, payLimitSpec), []string{"サーバー"})
	if want := "| 1 | 1-d | 支払い金額が1 | 30000 | - | 1 |"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
	if !strings.Contains(data, "空の欄は、テストする環境で決まる境界の値。") {
		t.Errorf("冒頭の文に、空の欄の説明が無い:\n%s", data)
	}
}

// 組み合わせの行の等号の水準も、or の中の点は、ほかの側が成り立たない組を先に試す（支払い金額50000で、本人確認が未確認）。
func TestComboInsideOrOtherSideFalse(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, payLimitSpec), []string{"サーバー"})
	if want := "| 1 | 1-f | 支払い金額が残高より小さい。支払い金額が50000 | 50001 | 未確認 | 50000 |"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// 値の条件の or は「か、」でつなぐ。or の中の and は読点なしの「で」、or の中は手順の文の形にしない。
func TestOrSentenceWithKa(t *testing.T) {
	data := renderTestDataScope(t, buildSrc(t, payLimitSpec), []string{"サーバー"})
	if want := "支払い金額が500001以上か、「本人確認が未確認」で支払い金額が50001以上。支払い金額が残高より大きい"; !strings.Contains(data, want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
	if strings.Contains(data, "。または、") {
		t.Errorf("値の条件の or が「。または、」でつながっている:\n%s", data)
	}
}
