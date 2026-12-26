package model

import (
	"strings"
	"testing"
)

// 上の端の無い整数の項目の、範囲の同値パーティションの文は「1以上」。「1からまで」としない。
func TestRangeWithoutUpperEnd(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, savedFirstSpec), []string{"S"})
	if !strings.Contains(doc, "| 有効: 大きさ | 大きさが1以上 |") {
		t.Errorf("上の端の無い範囲の文が違う:\n%s", doc)
	}
}

// 保存済みの写真は大きさを見ずに返し、保存していない写真だけ大きさを判断する。
// 保存済みのシナリオを先に書く。
const savedFirstSpec = `
shape 中 { }
system 呼ぶ側 as 中 { }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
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
