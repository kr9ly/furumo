package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 同じ失敗を返す経路に、stateを変えるものと変えないものがあり、setupで指したscenarioを、e2e のブロックの条件で、
// stateを変える経路に絞ったとき。変えない経路は、終わったときの値が2つある（確認待ち、取消確認待ち）。E2Eテストの仕様書は、絞った経路が終わった値から続けるので、check もエラーにしない。
func TestPriorReadsE2EBlockOfSetup(t *testing.T) {
	src := `actor 会員
shape 端末の中 { }
shape 通信 {
  fail 未到達 not applied
  fail 応答不明 maybe applied
}
system 決済 as 通信 {
  operation 請求する command { result 請求完了 }
  operation 照会する query { result 請求済み; result 未請求 }
}
system サーバー as 通信 {
  entity 注文 {
    state 支払い: 未払い | 請求中 { transient } | 確認待ち | 照会中 { transient } | 支払い済み | 取消確認待ち
  }
  entry 支払う command(o: 注文) by アプリ {
    when o.支払い is 請求中 | 照会中 { fail 処理中 }
    when o.支払い is 確認待ち | 取消確認待ち { fail 結果確認が必要 }
    when o.支払い is 支払い済み { result 支払い済み }
    when o.支払い is 未払い {
      move o.支払い: 未払い to 請求中
      call 決済.請求する() {
        when result 請求完了 { move o.支払い: 請求中 to 支払い済み; result 支払い完了 }
        when fail 未到達 { move o.支払い: 請求中 to 未払い; fail 通信失敗 }
        when fail 応答不明 { move o.支払い: 請求中 to 確認待ち; fail 結果確認が必要 }
      }
    }
  }
  entry 確認する command(o: 注文) by アプリ {
    when o.支払い is 請求中 | 照会中 { fail 処理中 }
    when o.支払い is 未払い | 取消確認待ち { result 未払い }
    when o.支払い is 支払い済み { result 支払い済み }
    when o.支払い is 確認待ち {
      move o.支払い: 確認待ち to 照会中
      call 決済.照会する() {
        when result 請求済み { move o.支払い: 照会中 to 支払い済み; result 支払い済み }
        when result 未請求 { move o.支払い: 照会中 to 未払い; result 未払い }
        when fail 未到達 { move o.支払い: 照会中 to 確認待ち; fail 通信失敗 }
        when fail 応答不明 { move o.支払い: 照会中 to 確認待ち; fail 通信失敗 }
      }
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 会員 { go replace 支払い画面 }
  screen 支払い画面 {
    given o: サーバー.注文 "注文"
    on 支払うボタンを押す by 会員 {
      call サーバー.支払う(o) {
        when result 支払い完了 { show "支払ったと表示される" }
        when result 支払い済み { show "支払い済みと表示される" }
        when fail 処理中 { show "支払えなかったと表示される" }
        when fail 結果確認が必要 { show "支払えなかったと表示される" }
        when fail 通信失敗 { show "支払えなかったと表示される" }
        when fail 未到達 { show "支払えなかったと表示される" }
        when fail 応答不明 { show "支払えなかったと表示される" }
      }
    }
    on 確認ボタンを押す by 会員 {
      call サーバー.確認する(o) {
        when result 支払い済み { show "支払い済みと表示される" }
        when result 未払い { show "未払いと表示される" }
        when fail 処理中 { show "確認できなかったと表示される" }
        when fail 通信失敗 { show "確認できなかったと表示される" }
        when fail 未到達 { show "確認できなかったと表示される" }
        when fail 応答不明 { show "確認できなかったと表示される" }
      }
    }
  }
}
usecase 注文の代金を支払う by 会員 {
  from アプリ.支払い画面.支払うボタンを押す {
    case サーバー.支払う is 支払い完了 { scenario 代金を支払う { e2e } }
    case サーバー.支払う is 支払い済み { scenario 支払い済みと分かる }
    case サーバー.支払う is 結果確認が必要 {
      scenario 支払いの結果が分からない { e2e { case 決済.請求する is 応答不明 } }
    }
    case サーバー.支払う is 処理中 | 通信失敗 | 未到達 | 応答不明 { scenario 支払えない }
  }
}
usecase 支払いの状態を確認する by 会員 {
  from アプリ.支払い画面.確認ボタンを押す {
    case サーバー.確認する is 支払い済み {
      scenario 支払い済みと確認する { e2e { setup 支払いの結果が分からない; case 決済.照会する is 請求済み } }
    }
    case サーバー.確認する is 未払い { scenario 未払いと確認する }
    case サーバー.確認する is 処理中 | 通信失敗 | 未到達 | 応答不明 { scenario 確認できない }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラー: %v", d)
		}
	}
	var doc string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			doc = string(data)
		}
	}
	if want := "「支払いの結果が分からない」を行う"; !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い。出力:\n%s", want, doc)
	}
}

// setup が指すシナリオが furumospec に書いてあるのに、case に合う経路が無くて着かないとき、「no such scenario」とは言わない。
// 理由は、case のエラーが言う。前は、case のエラーに続けて、関係の無い「no such scenario」が出た。
func TestPriorToScenarioWithoutPath(t *testing.T) {
	src := `actor 会員
shape 通信 { fail 未到達 not applied }
system サーバー as 通信 {
  entity 注文 { state 状況: 未払い { describe "まだ払っていない注文" } | 支払い済み { describe "払った注文" } }
  entry 支払う command by 会員 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 支払い済み { fail 支払い済み }
    when 注文.状況 is 未払い { move 注文.状況: 未払い to 支払い済み; result 支払った }
  }
  entry 見る query by 会員 {
    given 注文: 注文 "見る注文"
    when 注文.状況 is 未払い { result 未払い }
    when 注文.状況 is 支払い済み { result 支払い済み }
  }
}
usecase 代金を払う by 会員 {
  from サーバー.支払う {
    case 注文.状況 is 支払い済み { scenario 払い済み }
    case 注文.状況 is 未払い {
      case サーバー.支払う is 支払い済み { scenario 払う }
    }
  }
}
usecase 注文を見る by 会員 {
  from サーバー.見る {
    case 注文.状況 is 支払い済み { scenario 払ったあとに見る { setup 払う } }
    case 注文.状況 is 未払い { scenario 払う前に見る }
  }
}
`
	got := diagLines(t, src)
	if !strings.Contains(got, "is not on this trigger's path") {
		t.Fatalf("case のエラーが無い:\n%s", got)
	}
	if strings.Contains(got, "no such scenario") {
		t.Errorf("書いてあるシナリオを、無いと言った:\n%s", got)
	}
}
