package model

import (
	"strings"
	"testing"
)

// tx の中で写真を保存済みにしてから、保管庫への書き込みが失敗すると fail する。
const txRollbackSrc = `actor 利用者
shape 中 { }
system 保管庫 as 中 { operation 書く command { result 書けた; fail 書けない } }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み { result 受付済みだった }
    when 写真.状況 is 無い {

      tx { move 写真.状況: 無い to 済み; call 保管庫.書く() { when result 書けた { }; when fail 書けない { fail 保存できない } } }
      result 保存した
    }
  }
}
usecase 送る by 利用者 { from S.送る { case 写真.状況 is 無い { case 保管庫.書く is 書けた { scenario 送る }; case 保管庫.書く is 書けない { scenario 書けない } }; case 写真.状況 is 済み { scenario 受付済み } } }
`

// tx の中で fail が起きると、中の遷移は起きなかったものとして読む。事後条件に、取り消した遷移を書かない。
func TestTxRollbackPostcondition(t *testing.T) {
	m := buildSrc(t, txRollbackSrc)
	if err := m.SetScope([]string{"S"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "| 1. 送る | エラー「保存できない」を返す | 保管庫の「書く」を呼び出してある |"
	if !strings.Contains(doc, want) {
		t.Errorf("失敗したテストケースの事後条件に、取り消した遷移がある:\n%s", doc)
	}
	if !strings.Contains(doc, "| 1. 送る | 「保存した」を返す | - 写真を保存した<br>- 保管庫の「書く」を呼び出してある |") {
		t.Errorf("成功したテストケースの事後条件が違う:\n%s", doc)
	}
}
