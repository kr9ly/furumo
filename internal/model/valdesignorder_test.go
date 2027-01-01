package model

import (
	"strings"
	"testing"
)

// 上の端の無い整数の項目の、範囲の同値パーティションの文は「1以上」。「1からまで」としない。
func TestRangeWithoutUpperEnd(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, savedFirstSpec), []string{"S"})
	if !strings.Contains(doc, "| 有効 | 大きさ | 大きさが1以上 |") {
		t.Errorf("上の端の無い範囲の文が違う:\n%s", doc)
	}
}

// 保存済みの写真は大きさを見ずに返し、保存していない写真だけ大きさを判断する。
// 保存済みのシナリオを先に書く。
const savedFirstSpec = `
shape 中 { }
system 呼ぶ側 as 中 { }
system S as 中 {
  entity 写真 { external "この題材の操作では作らない"; state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
  decision 判断() { result 入る; fail 大きすぎる }
  entry 送る command by 呼ぶ側 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み { result 保存済みだった }
    when 写真.状況 is 無い {
      call 判断() { when result 入る { move 写真.状況: 無い to 済み; result 保存した }; when fail 大きすぎる { fail 大きすぎる } }
    }
  }
}
usecase 送る {
  from S.送る {
    case 写真.状況 is 済み { scenario 保存済み }
    case 写真.状況 is 無い {
      case S.判断 is 入る { scenario 保存する }
      case S.判断 is 大きすぎる { scenario 大きすぎる }
    }
  }
}
values v {
  item 大きさ: int 1.. by 呼ぶ側 { example 5; untested under "無い" }
  S.判断 is 入る when 大きさ <= 20
  S.判断 is 大きすぎる when 大きさ > 20
}
`

// 節の事前条件と、どの条件もNのルールのアクションとテストケースは、判断を通る成功のテストケースから取る。
// 前は、先に書いた保存済みのシナリオ（大きさを見ずに返す）から取り、事前条件が「写真を保存した」、アクションが「保存済みだった」になった。
func TestDesignFromCaseThroughDecision(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, savedFirstSpec), []string{"S"})
	for _, want := range []string{
		"事前条件: 写真が無い",
		"| アクション | 「保存した」を返す | エラー「大きすぎる」を返す |",
		"| テストケース | 2 | 3 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 判断を呼ばないテストケース（予約が無い場合の最初の予約）を、デシジョンテーブルのルールに載せない。
func TestDecisionRuleSkipsCaseWithoutDecision(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, firstReserveSpec), []string{"サーバー"})
	if !strings.Contains(doc, "| テストケース | 2 | 3 | 3 |") {
		t.Errorf("ルール1のテストケースが、判断を通るテストケースでない:\n%s", doc)
	}
}

const firstReserveSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない"; state 有無: 無い { describe "予約が無い" } | 有る { describe "予約がある" } }
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 上限 }
  entry 予約する command by 窓口 { describe "予約する"; given 会員: 会員 "会員"
    when 会員.有無 is 無い { move 会員.有無: 無い to 有る; result 予約した }
    when 会員.有無 is 有る { call 確かめる() { when result よい { result 予約した } when fail 上限 { fail 上限 } } } }
}
values 件数 {
  item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }
  item 件数: int 0..5 of サーバー.会員 { describe "件数"; example 1 }
  サーバー.確かめる is よい when 種類 is 一般 and 件数 < 3
  サーバー.確かめる is 上限 when 種類 is 学生 or 件数 >= 3
}
usecase 予約 { from サーバー.予約する { case 会員.有無 is 無い { scenario 最初の予約 } case 会員.有無 is 有る {
  case サーバー.確かめる is よい { scenario 追加の予約 } case サーバー.確かめる is 上限 { scenario 断る } } } }
`
