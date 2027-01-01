package model

import (
	"strings"
	"testing"
)

// meanwhile で指したシナリオが始める前に要るデータも、同じ state の given が2つあれば、どの given のことかを書く。
// 見る注文と返品する注文は、どちらも注文の返品の状態を持つ。前は、指したシナリオが要るデータ（返品する注文が、
// 返品していない）を、「返品していない注文」とだけ書いていた。
const priorGivenSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"
    state 返品: 無し { describe "返品していない注文" } | 受付済み { describe "返品を受け付けた注文" }
  }
  entry 詳細を読む query() by アプリ {
    given 品: 注文 "見る注文"
    when 品.返品 is 無し { result 返品できた }
    when 品.返品 is 受付済み { result 受付済みだった }
  }
  entry 返品する command() by アプリ {
    given 対象: 注文 "返品する注文"
    when 対象.返品 is 無し { move 対象.返品: 無し to 受付済み; result 受け付けた }
    when 対象.返品 is 受付済み { result 済みだった }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される"; leave to まだ } | 返品できる { show "返品するボタンが表示される"; leave to まだ } | 受付済み { show "返品を受け付けたと表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      describe "注文を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.詳細を読む() {
        when result 返品できた { move 表示: 読み込み中 to 返品できる }
        when result 受付済みだった { move 表示: 読み込み中 to 受付済み }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 返品へ進む by 人 { describe "返品へ進む"; when 表示 is 返品できる { go push 返品 } when 表示 is まだ | 読み込み中 | 受付済み | 失敗 { ignore } }
  }
  screen 返品 {
    describe "返品の画面"
    on 申し込む by 人 {
      describe "申し込む"
      call サーバー.返品する() {
        when result 受け付けた { show "受け付けたと表示される"; go back }
        when result 済みだった { show "もう受け付けてあると表示される"; go back }
        when fail 通信できない { show "申し込めなかったと表示される" }
      }
    }
  }
}
usecase 返品する by 人 {
  from アプリ.返品.申し込む {
    case サーバー.返品する is 受け付けた { case 注文.表示 is 返品できる { scenario 返品を申し込む { e2e } } }
    case サーバー.返品する is 済みだった { case 注文.表示 is 返品できる { scenario 別の端末で申し込んだあとに申し込む { e2e; meanwhile 返品を申し込む by other 人 } } }
    case サーバー.返品する is 通信できない { untested "通信" }
  }
}
`

func TestPriorNeedNamesGiven(t *testing.T) {
	doc := testsText(t, buildE2E(t, priorGivenSrc))
	want := "| 2 | 別の端末で申し込んだあとに申し込む | - 「見る注文」: 返品していない注文<br>- 「返品する注文」: 返品していない注文 |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q がE2Eテストの仕様書に無い:\n%s", want, doc)
	}
}

// setupで指したscenarioの経路が2本あり、片方がstateを変えずに終わるとき（「済み」ならそのまま終わる）。
// どちらの経路も「済み」で終わるので、事前条件の「済み」を作る。経路が変えないstateは、事前条件のデータの値のまま終わる。
func TestSetupPathKeepsState(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system S as 中 {
  entity 写真 { external "この題材の操作では作らない"; state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み { result 送れた }
    when 写真.状況 is 無い { move 写真.状況: 無い to 済み; result 送れた }
  }
  entry 見る query by 利用者 {
    given 写真: 写真 "見る写真"
    when 写真.状況 is 済み { result 見えた }
    when 写真.状況 is 無い { fail まだ無い }
  }
}
usecase 送る by 利用者 { from S.送る; scenario 送る { e2e } }
usecase 見る by 利用者 { from S.見る { case 写真.状況 is 済み { scenario 見る { e2e { setup 送る } } }; case 写真.状況 is 無い { scenario まだ見えない } } }
`
	for _, d := range build(t, src) {
		if !d.Note {
			t.Errorf("エラーが出た: %v", d)
		}
	}
}

// 別々のwhenで受けたstateの値を、caseの | で1つのテストにまとめる。呼び出しの結果の名前と同じく、どちらの経路もそのcaseに入る。
func TestCaseJoinsSeparateWhens(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system S as 中 {
  entity 写真 { state 状況: 無い { describe "写真が無い" } | 仮 { describe "写真が仮"; external "ほかの処理" } | 済み { describe "写真を保存した" } }
  entry 送る command by 利用者 {
    given 写真: 写真 "送る写真"
    when 写真.状況 is 済み { fail 済みだった }
    when 写真.状況 is 仮 { move 写真.状況: 仮 to 済み; result 直した }
    when 写真.状況 is 無い { move 写真.状況: 無い to 済み; result 送れた }
  }
}
usecase 送る by 利用者 { from S.送る { case 写真.状況 is 無い | 仮 { scenario 送る }; case 写真.状況 is 済み { scenario 送れない } } }
`
	for _, d := range build(t, src) {
		if !d.Note {
			t.Errorf("エラーが出た: %v", d)
		}
	}
	m := buildSrc(t, src)
	for _, sq := range m.seqs {
		if sq.scen.Name == "送る" && len(sq.all) != 2 {
			t.Errorf("「送る」の経路が %d 本。2本（無いと仮）のはず", len(sq.all))
		}
	}
}

// 手で実施するシナリオは、テスト仕様書の目次に、理由を添えて出す。実施する人が、どれを手で実施するかを仕様書で分かる。
func TestManualScenarioInToc(t *testing.T) {
	m := buildSrc(t, `actor 利用者
shape 中 { }
system S as 中 {
  entity 写真 { external "この題材の操作では作らない"; state 状況: 無い { describe "写真が無い" } | 済み { describe "写真を保存した" } }
  entry 見る query by 利用者 {
    given 写真: 写真 "見る写真"
    when 写真.状況 is 済み { result 見えた }
    when 写真.状況 is 無い { fail まだ無い }
  }
}
usecase 見る by 利用者 { from S.見る { case 写真.状況 is 済み { scenario 見る }; case 写真.状況 is 無い { scenario まだ見えない { manual "人が端末で確かめる" } } } }
`)
	if err := m.SetScope([]string{"S"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "まだ見えない（手で実施する: 人が端末で確かめる）") {
		t.Errorf("手で実施する理由が、目次に無い:\n%s", doc)
	}
}
