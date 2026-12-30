package model

import (
	"strings"
	"testing"
)

// 一覧の中の文字列の値は、要素の値の組に書く。
func TestManyTextCell(t *testing.T) {
	src := `actor 管理者
shape ネットワーク越し { fail 届かない not applied }
system S as ネットワーク越し {
  describe "サーバー"
  decision 判定する() {
    describe "判定"
    result よい
    result だめ
  }
  entry 調べる command by 管理者 {
    describe "調べる"
    call 判定する() {
      when result よい { result よし }
      when result だめ { fail だめ }
    }
  }
}
values V {
  item 明細: many of environment { describe "明細"; example count 2; untested max "上限が無い"; item 名前: text { describe "名前"; example "管理者" } }
  S.判定する is よい when any 明細.名前 matches "管理.*"
  S.判定する is だめ when not (any 明細.名前 matches "管理.*")
}
usecase U by 管理者 { from S.調べる { scenario 調べる } }
`
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"S"})
	if !strings.Contains(doc, `("管理`) {
		t.Errorf("要素の文字列が無い:\n%s", doc)
	}
}
