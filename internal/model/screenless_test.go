package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面を持たないsystem（サーバーだけのfurumospecの呼び出し側）でも、手順を導く。entityの初期値から、
// systemの直下のアクターの操作を並べて、ユースケースのトリガーが求める値を作る。
// 前は、閉じる操作（go exit）が無いので、起動からの手順を作れないと警告した。
const screenlessSrc = `
actor 利用者
shape ネットワーク越し { fail 届かない not applied }
shape 中 { }
system アプリ as 中 {
  describe "アプリ"
  entity 端末 {
    state ログイン: 未 { describe "ログインしていない" } | 済 { describe "ログインした" }
  }
  on ログインする by 利用者 {
    describe "ログインする"
    given 端末: 端末 "この端末"
    when 端末.ログイン is 未 {
      call サーバー.ログインする() {
        when result ログインできた { move 端末.ログイン: 未 to 済 }
        when fail 届かない { show "ログインできなかった" }
      }
    }
    when 端末.ログイン is 済 { ignore }
  }
  on 注文する by 利用者 {
    describe "注文する"
    given 端末: 端末 "この端末"
    when 端末.ログイン is 済 {
      call サーバー.注文する() {
        when result 注文できた { show "注文できた" }
        when fail 届かない { show "注文できなかった" }
        when fail ログインしていない { show "ログインしてください" }
      }
    }
    when 端末.ログイン is 未 { never "ログインしないと注文ボタンは出ない" }
  }
}
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity セッション {
    state 状態: 無い { describe "セッションが無い" } | ある { describe "セッションがある" }
  }
  entity 注文 {
    state 状況: 無い { describe "注文が無い" } | 受付済み { describe "注文を受け付けた" }
  }
  entry ログインする command by アプリ {
    given セッション: セッション "利用者のセッション"
    when セッション.状態 is 無い { move セッション.状態: 無い to ある; result ログインできた }
    when セッション.状態 is ある { result ログインできた }
  }
  entry 注文する command by アプリ {
    given セッション: セッション "利用者のセッション"
    given 注文: 注文 "新しい注文"
    when セッション.状態 is 無い { fail ログインしていない }
    when セッション.状態 is ある {
      when 注文.状況 is 無い { move 注文.状況: 無い to 受付済み; result 注文できた }
      when 注文.状況 is 受付済み { never "新しい注文" }
    }
  }
}
usecase 注文する by 利用者 {
  from サーバー.注文する
  case セッション.状態 is ある { scenario ログインしてから注文する }
  case セッション.状態 is 無い { scenario ログインせずに注文する }
}
usecase アプリで注文する by 利用者 {
  from アプリ.注文する
  case サーバー.注文する is 注文できた { scenario アプリで注文する }
  case サーバー.注文する is 届かない { scenario 届かない }
  case サーバー.注文する is ログインしていない { scenario ログインしていない }
}
`

func TestStepsInScreenlessSystem(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", screenlessSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	want := map[string]string{
		"アプリで注文する":  "利用者がログインする / 利用者が注文する",
		"届かない":      "利用者がログインする / 利用者が注文する",
		"ログインしていない": "利用者がログインする / 利用者が注文する",
	}
	for _, sq := range m.seqs {
		w, has := want[sq.scen.Name]
		if !has {
			continue
		}
		delete(want, sq.scen.Name)
		lines, ok := m.stepsOf(sq)
		if got := stepsText(lines); !ok || got != w {
			t.Errorf("%s: 手順=%q（導けた=%v）、want %q", sq.scen.Name, got, ok, w)
		}
	}
	if len(want) > 0 {
		t.Fatalf("scenarioが無い: %v", want)
	}
}

// 画面を持たないsystemで、呼び出しの応答を待つあいだの操作から始まるシナリオ。入場券を読み取って台帳の応答を待つあいだに、
// もう1度読み取る。応答を待つあいだにも操作できるのは、画面のあるsystemと同じ。前は、待っていない状態だけを探して導けず、
// 「確認中」を事前条件に置いた。
const ticketSrc = `
actor 係員

shape ネットワーク越し { fail 成否が分からない maybe applied }
shape 端末の中 { }

system 受付端末 as 端末の中 {
  describe "入場口の受付端末"

  entity 端末 { external "この題材の操作では作らない"
    state 状況: 待機 { describe "読み取りを待っている" }
              | 確認中 { describe "台帳に照会している" }
              | 保留 { describe "結果が分からず、読み直しを待っている" }
  }

  on 券を読む by 係員 {
    describe "入場券を読み取る"
    given 端末: 端末 "この端末"

    when 端末.状況 is 確認中 { ignore }
    when 端末.状況 is 待機 {
      move 端末.状況: 待機 to 確認中
      call 台帳.消し込む() {
        when result 消し込んだ { move 端末.状況: 確認中 to 待機; show "入場できると表示される" }
        when fail 使用済み { move 端末.状況: 確認中 to 待機; show "入場できないと表示される" }
        when fail 成否が分からない { move 端末.状況: 確認中 to 保留; show "もう一度読み取るように表示される" }
      }
    }
    when 端末.状況 is 保留 {
      move 端末.状況: 保留 to 確認中
      call 台帳.消し込む() {
        when result 消し込んだ { move 端末.状況: 確認中 to 待機; show "入場できると表示される" }
        when fail 使用済み { move 端末.状況: 確認中 to 待機; show "入場できないと表示される" }
        when fail 成否が分からない { move 端末.状況: 確認中 to 保留; show "もう一度読み取るように表示される" }
      }
    }
  }
}

system 台帳 as ネットワーク越し {
  describe "入場券の台帳のサーバー"

  entity 入場券 { external "この題材の操作では作らない"
    state 使用: 未使用 { describe "未使用の入場券" }
              | 使用済み { describe "使用済みの入場券" }
  }

  entry 消し込む command by 受付端末 {
    describe "入場券を使用済みにする"
    given 入場券: 入場券 "読み取った入場券"
    when 入場券.使用 is 未使用 { move 入場券.使用: 未使用 to 使用済み; result 消し込んだ }
    when 入場券.使用 is 使用済み { fail 使用済み }
  }
}

usecase 入場券を読み取る by 係員 {
  from 受付端末.券を読む {
    case 端末.状況 is 確認中 { scenario 処理中の連打 }
    case 端末.状況 is 待機 {
      case 台帳.消し込む is 消し込んだ { scenario 入場する { e2e } }
      case 台帳.消し込む is 使用済み { scenario 使用済みで拒否 }
      case 台帳.消し込む is 成否が分からない { scenario 読み直しを促す { e2e } }
    }
    case 端末.状況 is 保留 {
      case 台帳.消し込む is 消し込んだ { scenario 再読で入場 }
      case 台帳.消し込む is 使用済み { scenario 再読で拒否 { e2e { setup 読み直しを促す } } }
      case 台帳.消し込む is 成否が分からない { scenario 再読でも不明 }
    }
  }
}
`

func TestStepsWhileWaitingInScreenlessSystem(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", ticketSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	want := map[string]string{
		"処理中の連打": "係員が入場券を読み取る / 応答が届く前に、係員が入場券を読み取る",
		"再読で拒否":  "係員が入場券を読み取る / （入場券の台帳のサーバーの「入場券を使用済みにする」の呼び出しがエラー「成否が分からない」を返す） / 係員が入場券を読み取る",
	}
	for _, sq := range m.seqs {
		w, has := want[sq.scen.Name]
		if !has {
			continue
		}
		delete(want, sq.scen.Name)
		lines, ok := m.stepsOf(sq)
		if got := stepsText(lines); !ok || got != w {
			t.Errorf("%s: 手順=%q（導けた=%v）、want %q", sq.scen.Name, got, ok, w)
		}
	}
	if len(want) > 0 {
		t.Fatalf("scenarioが無い: %v", want)
	}
	for _, d := range diags {
		if strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("導けないと警告した: %s", d.Msg)
		}
	}
}

// E2Eテストで、画面を持たないsystemのシナリオのsetupが終わった状態から、手順を導く。「読み直しを促す」が端末を「保留」にして
// 終わるので、「再読で拒否」の手順は、setupの行と、トリガーの操作の2行。前は、setupが終わった状態を使わずにentityの初期値から
// 探し、「保留」をもう1度作る行（入場券を読み取る → もう一度読み取るように表示される）が入った。
func TestE2EStepsFromSetupInScreenlessSystem(t *testing.T) {
	// e2eの指定を書いたシナリオだけを載せる（テストの既定は、全部のシナリオを載せる）
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	var doc string
	for _, d := range buildSrc(t, ticketSrc).ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		doc += string(data)
	}
	var rows []string
	in := false
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "| 3-") {
			in = true
		} else if strings.HasPrefix(l, "| ") && !strings.HasPrefix(l, "|  |") {
			in = false
		}
		if in && strings.HasPrefix(l, "|") {
			rows = append(rows, l)
		}
	}
	if len(rows) != 6 {
		t.Fatalf("「再読で拒否」のテストケースが3件（setupの行とトリガーの行）でない:\n%s", strings.Join(rows, "\n"))
	}
	for i, r := range rows {
		if i%2 == 0 && !strings.Contains(r, "| 1. 「読み直しを促す」を行う |") || i%2 == 1 && !strings.Contains(r, "| 2. 入場券を読み取る | 入場できないと表示される |") {
			t.Errorf("行%d: %s", i, r)
		}
	}
}

// E2Eテストで、setupのテストケースが始める前に要る値のうち、setupが変えない値は、ユースケースのトリガーの時点でも同じ。
// 「読み直しを促す」の、使用済みの入場券で終わるテストケースは、未使用の入場券を求めるトリガーの経路と組まない。
// 前は、setupが書いた値だけを突き合わせ、事前条件に「未使用の入場券」と「使用済みの入場券」が両方出た。
func TestE2ESetupNeedMeetsTriggerData(t *testing.T) {
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	src := strings.Replace(ticketSrc, "scenario 再読でも不明 }", "scenario 再読でも不明 { e2e { setup 読み直しを促す } } }", 1)
	var doc string
	for _, d := range buildSrc(t, src).ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		doc += string(data)
	}
	cases := 0
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "| 4-") {
			cases++
		}
		if strings.Contains(l, "未使用の入場券<br>- 使用済みの入場券") {
			t.Errorf("事前条件が矛盾する: %s", l)
		}
	}
	if cases != 7 {
		t.Errorf("「再読でも不明」のテストケースが%d件、want 7", cases)
	}
}

// 画面を持たないsystemで手順を導けないときの警告は、起動を言わない。手順は、entityの初期値から探す。
func TestUnderivedWarningInScreenlessSystem(t *testing.T) {
	src := `
actor 係員
shape 中 { }
system 端末 as 中 {
  entity 機 { state 状況: 待機 { describe "待機" } | 停止 { describe "停止" } }
  on 押す by 係員 {
    given 機: 機 "この機械"
    when 機.状況 is 待機 { show "押した" }
    when 機.状況 is 停止 { show "止まっている" }
  }
}
usecase 押す by 係員 {
  from 端末.押す {
    case 機.状況 is 待機 { scenario 押す }
    case 機.状況 is 停止 { scenario 止まっている }
  }
}
`
	want := `the steps to scenario "止まっている" could not be derived. no sequence of actor operations, starting from the first values of the entities, was found that reaches the state in which "端末.押す" starts`
	found := false
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, "could not be derived") {
			found = found || strings.Contains(d.Msg, want)
			if strings.Contains(d.Msg, "launching the app") {
				t.Errorf("起動を言った: %s", d.Msg)
			}
		}
	}
	if !found {
		t.Errorf("警告が無いか、文が違う。want %q", want)
	}
}
