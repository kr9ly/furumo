package model

import (
	"strings"
	"testing"
)

// 値が変わらない move … to 値 { 中 = 値 } で、中のstateの値を変えると、中のstateの前の値の中のstateは無くなる。
// 前は、フロー解析が、中の中のstate（奥）を残した。グラフの覚え書きは消すので、覚え書きを確かめるモードで食い違った。
const nestInitSrc = `
actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    show "画面"
    state 段: 甲 { describe "甲" }
            | 乙 {
                describe "乙"
                state 中: 一 {
                            describe "一"
                            state 奥: 初め { describe "初め" } | 終わり { describe "終わり" }
                          }
                        | 二 { describe "二" }
              }
    on 入る by 利用者 {
      describe "乙に入る"
      when 段 is 甲 { move 段: 甲 to 乙 }
      when 段 is 乙 { ignore }
    }
    on 進める by 利用者 {
      describe "奥を進める"
      when 段 is 乙 {
        when 中 is 一 {
          when 奥 is 初め { move 奥: 初め to 終わり }
          when 奥 is 終わり { ignore }
        }
        when 中 is 二 { ignore }
      }
      when 段 is 甲 { ignore }
    }
    on 二にする by 利用者 {
      describe "乙のまま中を二にする"
      when 段 is 乙 { move 段: 乙 to 乙 { 中 = 二 } }
      when 段 is 甲 { ignore }
    }
    on 一に戻す by 利用者 {
      describe "中を一に戻す"
      when 段 is 乙 {
        when 中 is 二 { move 中: 二 to 一 }
        when 中 is 一 { ignore }
      }
      when 段 is 甲 { ignore }
    }
    on 戻る by 利用者 { describe "戻る"; go exit }
  }
}
`

func TestMoveInitDropsInnerOfInner(t *testing.T) {
	got := diagLines(t, nestInitSrc)
	if strings.Contains(got, "error") {
		t.Fatalf("報告:\n%s", got)
	}
}
