package model

import (
	"strings"
	"testing"
)

// 否定の文と、and で条件をつなぐ形は、文の最後の文字でなく、式の種類から決める。
// 否定: matches は「当てはまらない」、値が2つの列挙は残りの値、3つ以上は「ではない」、not (A and B) は中に入れる。
// and: 名詞のあとは「で」、形容詞は「大きく、」、「ない」は「ではなく、」「入らず、」、動詞は「入り、」、書く側の語は「」で囲み「で」。
// or の片側の and は、読点でつないだら、その片側を「」で囲む。「で」だけなら囲まない。
func TestConditionEndForms(t *testing.T) {
	for _, c := range []struct{ rows, want string }{
		{"よい when 支払い is not 未払い\n  サーバー.確かめる is だめ when 支払い is 未払い", "| 有効 | 支払い | 支払いが支払い済み |"},
		{"よい when not (状態 is 完了)\n  サーバー.確かめる is だめ when 状態 is 完了", "| 有効 | 状態 | 状態が完了ではない |"},
		{"よい when ナンバー matches \"[0-9]+\"\n  サーバー.確かめる is だめ when not ナンバー matches \"[0-9]+\"", "| 無効 | ナンバー | ナンバーが正規表現 `[0-9]+` に当てはまらない |"},
		{"よい when not (金額 > 上限 and 種類 is 学生)\n  サーバー.確かめる is だめ when 金額 > 上限 and 種類 is 学生", "| 有効 | 金額と上限と種類 | 金額が上限以下か、種類が一般 |"},
		{"よい when (金額 > 上限 and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((金額 > 上限 and 種類 is 学生) or 上限 is 0)", "「金額が上限より大きく、種類が学生」か、上限が0 |"},
		{"よい when (金額 <= 上限 and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((金額 <= 上限 and 種類 is 学生) or 上限 is 0)", "金額が上限以下で種類が学生か、上限が0 |"},
		{"よい when (金額 is not 3 and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((金額 is not 3 and 種類 is 学生) or 上限 is 0)", "「金額が3ではなく、種類が学生」か、上限が0 |"},
		{"よい when (金額 not in 中くらい and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((金額 not in 中くらい and 種類 is 学生) or 上限 is 0)", "「金額が中くらい（10以上50以下）に入らず、種類が学生」か、上限が0 |"},
		{"よい when (金額 in 中くらい and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((金額 in 中くらい and 種類 is 学生) or 上限 is 0)", "「金額が中くらい（10以上50以下）に入り、種類が学生」か、上限が0 |"},
		{"よい when (予約 is 無い and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((予約 is 無い and 種類 is 学生) or 上限 is 0)", "「予約が無い」で種類が学生か、上限が0 |"},
		{"よい when (段階 is 待ち and 種類 is 学生) or 上限 is 0\n  サーバー.確かめる is だめ when not ((段階 is 待ち and 種類 is 学生) or 上限 is 0)", "「まだ払っていない」で種類が学生か、上限が0 |"},
		{"よい when any 明細.区分 is 仮 and 金額 > 上限\n  サーバー.確かめる is だめ when not (any 明細.区分 is 仮 and 金額 > 上限)", "| 明細に、「区分が仮」の明細が1件以上ある |"},
		{"よい when any 明細.数 > 3\n  サーバー.確かめる is だめ when all 明細.数 <= 3", "| 明細に、数が4以上の明細が1件以上ある |"},
		{"よい when any 明細.数 <= 3\n  サーバー.確かめる is だめ when all 明細.数 > 3", "| 明細に、数が3以下の明細が1件以上ある |"},
	} {
		doc := renderScoped(t, strings.Replace(endFormsSpec, "%ROWS%", "  サーバー.確かめる is "+c.rows, 1), "サーバー", (*Model).testDesignDoc)
		if !strings.Contains(doc, c.want) {
			t.Errorf("%q が無い:\n%s", c.want, doc)
		}
		if strings.Contains(doc, "ということはない") {
			t.Errorf("「ということはない」がある:\n%s", doc)
		}
	}
}

const endFormsSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない" }
  decision 確かめる() { describe "確かめる"; result よい; fail だめ }
  entry 払う command by 窓口 {
    describe "払う"
    given 注文: 注文 "払う注文"
    call 確かめる() {
      when result よい { }
      when fail だめ { fail だめ }
    }
    result 払えた
  }
}
usecase 払う {
  from サーバー.払う
  case サーバー.確かめる is よい { scenario 払う }
  case サーバー.確かめる is だめ { scenario 断る }
}
rule ナンバーの形(v: text) { describe "1桁から4桁の数字"; v matches "[0-9]{1,4}"; example "12"; example not "12a" }
values v {
  item 金額: int 0..100 of サーバー.注文 { describe "金額"; example 50 }
  item 上限: int 0..100 of サーバー.注文 { describe "上限"; example 80 }
  item 種類: 一般 | 学生 of サーバー.注文 { describe "会員の種類"; example 一般 }
  item 支払い: 未払い | 支払い済み of サーバー.注文 { describe "支払いの状態"; example 未払い }
  item 予約: 有る | 無い of サーバー.注文 { describe "同じ本の予約"; example 無い }
  item 状態: 受付 | 処理中 | 完了 of サーバー.注文 { describe "状態"; example 受付 }
  item 段階: 待ち { describe "まだ払っていない" } | 終わり { describe "払い終えた" } of サーバー.注文 { describe "段階"; example 待ち }
  item 期限: date of サーバー.注文 { describe "期限"; example 2027-01-10 }
  item 今日: date of environment { describe "今日"; example 2027-01-05 }
  range 中くらい: 10 .. 50
  item ナンバー: text 1..8 of サーバー.注文 { describe "ナンバー"; example "12" }
  item 明細: many 0..5 of サーバー.注文 {
    describe "明細"
    example count 2
    item 数: int 0..9 { describe "数"; example 1 }
    item 区分: 仮 | 本
  }
%ROWS%
}
`
