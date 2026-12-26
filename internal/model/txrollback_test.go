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

// tx が始まる前に「保存中」にして、tx の中で「済み」にする。保管庫への書き込みが失敗すると、「保存中」に戻る。
const txRollbackGraphSrc = `actor 利用者
shape 中 { }
system 保管庫 as 中 { operation 書く command { result 書けた; fail 書けない } }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 保存中 { describe "保存している"; transient } | 済み { describe "写真を保存した" } }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み | 保存中 { result 受付済みだった }
    when 写真.状況 is 無い {
      move 写真.状況: 無い to 保存中
      tx { move 写真.状況: 保存中 to 済み; call 保管庫.書く() { when result 書けた { }; when fail 書けない { fail 保存できない } } }
      result 保存した
    }
  }
}
usecase 送る by 利用者 { from S.送る { case 写真.状況 is 無い { case 保管庫.書く is 書けた { scenario 送る }; case 保管庫.書く is 書けない { scenario 書けない } }; case 写真.状況 is 済み | 保存中 { scenario 受付済み } } }
`

// 状態のグラフとフロー解析も、tx の中の失敗で遷移を取り消す。失敗すると「保存中」のまま止まるので、transient の警告が出る。
// tx の始まりの値を持つキーは、報告の文に出さない。
func TestTxRollbackGraph(t *testing.T) {
	got := diagLines(t, txRollbackGraphSrc)
	if !strings.Contains(got, `can stay "保存中", which is declared transient`) {
		t.Errorf("transient の警告が無い:\n%s", got)
	}
	if strings.Contains(got, `no node has "状況" become "保存中"`) {
		t.Errorf("取り消したあとの「保存中」のノードが無い:\n%s", got)
	}
	if strings.Contains(got, "tx\x00") || strings.Contains(got, "\x00") {
		t.Errorf("隠したキーが報告に出た:\n%q", got)
	}
}

// tx が始まる時点の値が初期値のときも、fail で戻す。書き込みは失敗しかしないので、「済み」のノードはできない。
const txRollbackInitialSrc = `actor 利用者
shape 中 { }
system 保管庫 as 中 { operation 書く command { fail 書けない } }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み { result 受付済みだった }
    when 写真.状況 is 無い {
      tx { move 写真.状況: 無い to 済み; call 保管庫.書く() { when fail 書けない { fail 保存できない } } }
      result 保存した
    }
  }
}
usecase 送る by 利用者 { from S.送る { case 写真.状況 is 無い { scenario 書けない }; case 写真.状況 is 済み { scenario 受付済み } } }
`

func TestTxRollbackGraphToInitial(t *testing.T) {
	got := diagLines(t, txRollbackInitialSrc)
	if strings.Contains(got, "no outgoing edge") {
		t.Errorf("取り消したはずの「済み」のノードがある:\n%s", got)
	}
}

// フロー解析も、tx の中の fail で遷移を取り消す。呼び出し元の fail の分岐では、写真は「保存中」のまま。
const txRollbackFlowSrc = `actor 利用者
shape 中 { }
system 保管庫 as 中 { operation 書く command { result 書けた; fail 書けない } }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 保存中 { describe "保存している" } | 済み { describe "写真を保存した" } }
  process 保存(p: 写真) {
    tx { move p.状況: 保存中 to 済み; call 保管庫.書く() { when result 書けた { }; when fail 書けない { fail 保存できない } } }
    result 保存した
  }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み | 保存中 { result 受付済みだった }
    when 写真.状況 is 無い {
      move 写真.状況: 無い to 保存中
      call 保存(写真) {
        when result 保存した { result 保存した }
        when fail 保存できない {
          when 写真.状況 is 保存中 { move 写真.状況: 保存中 to 無い; fail 戻した }
          when 写真.状況 is 済み { fail 残った }
        }
      }
    }
  }
}
usecase 送る by 利用者 { from S.送る { case 写真.状況 is 無い { case 保管庫.書く is 書けた { scenario 送る }; case 保管庫.書く is 書けない { scenario 書けない } }; case 写真.状況 is 済み | 保存中 { scenario 受付済み } } }
`

func TestTxRollbackFlow(t *testing.T) {
	got := diagLines(t, txRollbackFlowSrc)
	if strings.Contains(got, `the source value "保存中" cannot occur`) || strings.Contains(got, "a.furumospec:18: warning: this when is unreachable") {
		t.Errorf("fail の分岐で、取り消したあとの「保存中」が読まれていない:\n%s", got)
	}
	if !strings.Contains(got, "a.furumospec:19: warning: this when is unreachable") {
		t.Errorf("fail の分岐で、取り消した「済み」が残っている:\n%s", got)
	}
}
