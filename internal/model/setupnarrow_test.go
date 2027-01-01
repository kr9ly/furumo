package model

import (
	"strings"
	"testing"
)

// レジで会計を確定すると、サーバーが売上を記録する（もう有るか取り消されていれば、記録しない）。「取り消すものが無い」は、
// setup で「記録済みだった」を行ってから取り消す。取り消しの経路は、売上が無いか取り消されているときに通る。
// 「記録済みだった」は、売上が有るか取り消されているときに通る。両方に入るのは、取り消されている、だけ。
const setupNarrowSrc = `actor 店員
shape 中 { }
system サーバー as 中 {
  entity 営業日 { }
  entity 売上 { state 記録: 無い { describe "売上がサーバーに無い" } | 有る { describe "売上がサーバーにある" } | 取消済み { describe "売上がサーバーで取り消されている" } }
  entry 記録する command(売上: 売上) by レジ {
    when 売上.記録 is 無い { move 売上.記録: 無い to 有る; result 記録した }
    when 売上.記録 is 有る | 取消済み { result 記録済みだった }
  }
  entry 取り消す command(売上: 売上) by レジ {
    when 売上.記録 is 有る { move 売上.記録: 有る to 取消済み; result 取り消した }
    when 売上.記録 is 無い | 取消済み { result 取り消すものが無い }
  }
}
system レジ as 中 {
  entity 会計 { external "この題材の操作では作らない"; state 状況: 未確定 { describe "会計が確定していない" } | 記録中 { describe "記録の応答を待っている" } | 済み { describe "会計が確定している" } | 取消中 { describe "取り消しの応答を待っている" } | 取消済み { describe "会計を取り消してある" } }
  on 確定する by 店員 {
    given 会計: 会計 "扱う会計"
    given 売上: サーバー.売上 "その会計の売上"
    when 会計.状況 is 未確定 {
      move 会計.状況: 未確定 to 記録中
      call サーバー.記録する(売上) {
        when result 記録した { move 会計.状況: 記録中 to 済み; show "確定したと表示される" }
        when result 記録済みだった { move 会計.状況: 記録中 to 済み; show "記録済みだったと表示される" }
      }
    }
    when 会計.状況 is 記録中 | 済み | 取消中 | 取消済み { ignore }
  }
  on 取り消す by 店員 {
    given 会計: 会計 "扱う会計"
    given 売上: サーバー.売上 "その会計の売上"
    when 会計.状況 is 済み {
      move 会計.状況: 済み to 取消中
      call サーバー.取り消す(売上) {
        when result 取り消した { move 会計.状況: 取消中 to 取消済み; show "取り消したと表示される" }
        when result 取り消すものが無い { move 会計.状況: 取消中 to 取消済み; show "取り消すものが無いと表示される" }
      }
    }
    when 会計.状況 is 未確定 | 記録中 | 取消中 | 取消済み { ignore }
  }
}
usecase 確定 by 店員 {
  from レジ.確定する {
    case 会計.状況 is 未確定 {
      case サーバー.記録する is 記録した { scenario 確定する { e2e } }
      case サーバー.記録する is 記録済みだった { scenario 記録済みだった { e2e } }
    }
    case 会計.状況 is 記録中 | 済み | 取消中 | 取消済み { untested "例では省く" }
  }
}
usecase 取り消し by 店員 {
  from レジ.取り消す {
    case 会計.状況 is 済み {
      case サーバー.取り消す is 取り消した { scenario 取り消す { e2e { setup 確定する } } }
      case サーバー.取り消す is 取り消すものが無い { scenario 取り消すものが無い { e2e { setup 確定.記録済みだった } } }
    }
    case 会計.状況 is 未確定 | 記録中 | 取消中 | 取消済み { untested "例では省く" }
  }
}
values 日計 {
  item 金額: int 1..1000 of サーバー.売上 { example 100 }
  item 日計: int 0.. of サーバー.営業日 { example 5000 }
  assume 日計 >= 金額
  after サーバー.記録する is 記録した { 日計 to 日計 + 金額 }
  after サーバー.取り消す is 取り消した { 日計 to 日計 - 金額 }
}
`

// setup を書いたテストケースで、setup が読む条件と、トリガーの経路が読む条件が、同じ state についての条件なら、
// 両方に入る値の1つの条件にする。前は、2つの条件が並び、準備するデータ（取り消されている）が、どこにも書かれなかった。
func TestSetupNarrowStartConds(t *testing.T) {
	doc := renderDoc(buildSrc(t, setupNarrowSrc), "scenario-tests")
	want := "| 2 | 取り消すものが無い | 売上がサーバーで取り消されている | 1. 「記録済みだった」を行う |  |  |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}
