package model

import (
	"strings"
	"testing"
)

// 窓口の「頼む」が、テスト対象のサーバーの「受ける」に送る。
const sendTestedSrc = `actor 利用者
shape 中 { }
system 窓口 as 中 { entry 頼む command by 利用者 { send サーバー.受ける(); result 頼んだ } }
system 通知 as 中 { operation 知らせる command { result 知らせた } }
system サーバー as 中 {
  entity 写真 { external "この題材の操作では作らない"; state 状況: 無い { describe "写真が無い" } | 待ち { describe "写真が確認待ち" } }
  entry 受ける command by 窓口 { given 写真: 写真 "写真"; send 通知.知らせる(); when 写真.状況 is 無い { move 写真.状況: 無い to 待ち; result 受けた }; when 写真.状況 is 待ち { result 受付済みだった } }
}
usecase 頼む by 利用者 { from 窓口.頼む; scenario 頼む { e2e } }
usecase 受ける { from サーバー.受ける { case 写真.状況 is 無い { scenario 受ける }; case 写真.状況 is 待ち { scenario 受付済み } } }
`

// E2Eテストで、送った先もテスト対象なら、処理の結果をここでは確かめないことを、事後条件の文で示す。
// 送った先がテスト対象外（operation）のときと、範囲を渡した仕様書では、付けない。
func TestSendToTestedSystem(t *testing.T) {
	m := buildSrc(t, sendTestedSrc)
	e2e := renderDoc(m, "scenario-tests")
	if !strings.Contains(e2e, "サーバーに「受ける」を送ってある（応答を待たない送信。処理の結果はここでは確かめない） |") {
		t.Errorf("E2Eテストの事後条件に文が無い:\n%s", e2e)
	}
	if err := m.SetScope([]string{"窓口"}); err != nil {
		t.Fatal(err)
	}
	scoped := renderDoc(m, "scenario-tests")
	if !strings.Contains(scoped, "サーバーに「受ける」を送ってある |") {
		t.Errorf("窓口のテストの事後条件が違う:\n%s", scoped)
	}
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	if srv := renderDoc(m, "scenario-tests"); strings.Contains(srv, "応答を待たない送信") {
		t.Errorf("テスト対象外への送信に文が付いた:\n%s", srv)
	}
}
