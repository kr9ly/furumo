package model

import (
	"strings"
	"testing"
)

const setupSrc = `actor 利用者
shape 中 { }
shape 外 { fail 通信できない not applied }
system 配送 as 外 {
  describe "配送のサービス"
  operation 頼む command { describe "出荷を頼む"; result 頼んだ }
}
system 決済 as 外 {
  describe "決済のサービス"
  operation 解放する command { describe "代金を解放する"; result 解放した }
}
system サーバー as 外 {
  entity 注文 { external "この題材の操作では作らない"
    state 状況: 無い { describe "注文が無い" }
      | 待ち { describe "払われるのを待っている注文" }
      | 済み {
          describe "払われた注文"
          state 方法: カード { describe "カードで払った注文" } | 現金 { describe "現金で払った注文" }
          state 出荷: まだ { describe "出荷を頼めていない注文" } | 頼んだ { describe "出荷を頼んだ注文" }
        }
  }
  entry 確定する command by アプリ {
    given 注: 注文 "確定する注文"
    when 注.状況 is 無い {
      move 注.状況: 無い to 済み { 方法 = カード }
      call 配送.頼む() {
        when result 頼んだ {
          when 注.状況 is 済み { move 注.出荷: まだ | 頼んだ to 頼んだ }
          when 注.状況 is 無い | 待ち { }
          result 確定した
        }
        when fail 通信できない { result 確定した }
      }
    }
    when 注.状況 is 待ち | 済み { fail 確定できない }
  }
  entry 取り消す command by アプリ {
    given 注: 注文 "取り消す注文"
    when 注.状況 is 無い { fail 取り消せない }
    when 注.状況 is 待ち {
      move 注.状況: 待ち to 無い
      result 取り消した
    }
    when 注.状況 is 済み {
      when 注.方法 is カード {
        move 注.状況: 済み to 無い
        call 決済.解放する() {
          when result 解放した { result 取り消した }
          when fail 通信できない { fail 取り消せない }
        }
      }
      when 注.方法 is 現金 {
        move 注.状況: 済み to 無い
        result 取り消した
      }
    }
  }
}
system アプリ as 中 {
  leave { untested "テストの題材" }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    show "確定するボタンと、取り消すボタンが表示される"
    on 確定するを押す by 利用者 {
      describe "確定するボタンを押す"
      call サーバー.確定する() {
        when result 確定した { show "確定したと表示される" }
        when fail 確定できない { show "確定できないと表示される" }
        when fail 通信できない { show "通信できないと表示される" }
      }
    }
    on 取り消すを押す by 利用者 {
      describe "取り消すボタンを押す"
      call サーバー.取り消す() {
        when result 取り消した { show "取り消したと表示される" }
        when fail 取り消せない { show "取り消せないと表示される" }
        when fail 通信できない { show "通信できないと表示される" }
      }
    }
  }
}
usecase 確定する by 利用者 {
  from アプリ.注文.確定するを押す
  case サーバー.確定する is 確定した { scenario 注文を確定する }
  case サーバー.確定する is 確定できない | 通信できない { untested "題材の外" }
}
usecase 取り消す by 利用者 {
  from アプリ.注文.取り消すを押す
  CASES
}
`

const setupCases = `case サーバー.取り消す is 取り消した { scenario 注文を取り消す { e2e SETUP } }
  case サーバー.取り消す is 取り消せない | 通信できない { untested "題材の外" }`

// E2Eテストで、setupを手順の一部として読む。setupのシナリオが書いた記録と合わない経路（払われるのを待っている注文、
// 現金で払った注文）は載らない。setupのシナリオの中の分岐（配送のサービスの結果）は、テストケースを分ける。
// 入れ子のstateを、moveに書いた値（方法 = カード）で作ったものも、作ったと数える。手順は、setupのシナリオが終わった画面から続ける。
func TestSetupInE2E(t *testing.T) {
	section := func(doc string) string {
		i := strings.Index(doc, "## 1. 取り消す")
		if i < 0 {
			t.Fatalf("取り消すの節が無い:\n%s", doc)
		}
		return doc[i:]
	}
	src := strings.Replace(setupSrc, "CASES", setupCases, 1)
	plain := section(testsText(t, buildE2E(t, strings.Replace(src, " SETUP", "", 1))))
	for _, want := range []string{"払われるのを待っている注文", "現金で払った注文", "| 1-3 |"} {
		if !strings.Contains(plain, want) {
			t.Errorf("setupが無いときに、%q が無い:\n%s", want, plain)
		}
	}
	doc := section(testsText(t, buildE2E(t, strings.Replace(src, " SETUP", "; setup 注文を確定する", 1))))
	for _, want := range []string{
		"| 1-1 | 注文を取り消す |",
		"| 1-2 |",
		"| 1. 「注文を確定する」を行う |  |  |\n|  |  |  | 2. 取り消すボタンを押す |",
		"配送のサービスの「出荷を頼む」の呼び出しがエラー「通信できない」を返す",
		"注文が無い",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"| 1-3 |", "払われるのを待っている注文", "現金で払った注文", "カードで払った注文", "アプリを起動する"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q がある:\n%s", bad, doc)
		}
	}
}

// setupのシナリオのどのテストケースを先に行っても、このシナリオの経路の事前条件のデータにならなければ、エラーにする。
func TestSetupNoCase(t *testing.T) {
	cases := `case 注.状況 is 済み {
    case 注.方法 is 現金 {
      case サーバー.取り消す is 取り消した { scenario 現金の注文を取り消す { e2e; setup 注文を確定する } }
    }
  }`
	var got []string
	for _, d := range buildAll(t, strings.Replace(setupSrc, "CASES", cases, 1)) {
		if !d.Note {
			got = append(got, d.Msg)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], `no test case of setup "確定する.注文を確定する" ends in a state that scenario "取り消す.現金の注文を取り消す" starts from`) {
		t.Errorf("エラーが違う: %q", got)
	}
}

// stateの全部の値を並べた条件は、事前条件に書かない。経路の途中で作ったstate（払われた注文に入って決まる出荷）を見る
// 条件は、事前条件のデータに直せず、注文がまだ無いテストケースに「出荷を頼めていない注文。または、出荷を頼んだ注文」と載っていた。
func TestAlwaysConditionNotPrecondition(t *testing.T) {
	src := strings.Replace(setupSrc, "CASES", setupCases, 1)
	src = strings.Replace(src, " SETUP", "", 1)
	src = strings.Replace(src, "when 注.状況 is 済み { move 注.出荷: まだ | 頼んだ to 頼んだ }", "when 注.状況 is 済み { when 注.出荷 is まだ | 頼んだ { move 注.出荷: まだ | 頼んだ to 頼んだ } }", 1)
	m := buildE2E(t, src)
	for _, sc := range [][]string{{"サーバー"}, nil} {
		if err := m.SetScope(sc); err != nil {
			t.Fatal(err)
		}
		e2eAll = sc == nil
		doc := renderDoc(m, "scenario-tests")
		e2eAll = false
		if !strings.Contains(doc, "注文を確定する") {
			t.Fatalf("%v: 確定するのテストケースが無い:\n%s", sc, doc)
		}
		if strings.Contains(doc, "出荷を頼めていない注文。または") {
			t.Errorf("%v: 全部の値を並べた条件が、事前条件にある:\n%s", sc, doc)
		}
	}
}

// scenarioの直下のsetupは、範囲を渡した仕様書でも、指したシナリオが終わった状態から手順を続ける。起動したままのアプリを
// もう1度起動する手順にしない。起動の操作から始まるシナリオは、setupが終わった画面を閉じてから起動する。E2Eテストでも同じ。
const setupScopeSrc = `
actor 利用者
shape 中 { }
system アプリ as 中 {
  entity メモ exit keep { external "この題材の操作では作らない"; state 有無: 無い { describe "メモが無い" } | 有る { describe "メモがある" } }
  on 起動する by 利用者 { given メモ: メモ "端末のメモ"
    when メモ.有無 is 無い { go replace 主 } when メモ.有無 is 有る { show "前のメモが残っていると表示される"; go replace 主 } }
  screen 主 { given メモ: メモ "端末のメモ"; show "メモの画面"
    on 書く by 利用者 { when メモ.有無 is 無い { move メモ.有無: 無い to 有る; show "書けた" } when メモ.有無 is 有る { ignore } }
    on 閉じる by 利用者 { go exit } }
}
usecase 起動する by 利用者 { from アプリ.起動する { case メモ.有無 is 無い { scenario 初めて起動する E2E } case メモ.有無 is 有る { scenario 起動し直す { E2E SETUP } } } }
usecase 書く by 利用者 { from アプリ.主.書く { case メモ.有無 is 無い { scenario 書く E2E } case メモ.有無 is 有る { scenario 2回書く { E2E SETUP } } } }
usecase 閉じる by 利用者 { from アプリ.主.閉じる; scenario 閉じる }
`

func TestSetupContinuesInScope(t *testing.T) {
	want := []string{
		"| 2 | 起動し直す |  | 1. 「書く」を行う |  |  |\n|  |  |  | 2. 閉じる | アプリを終了する |  |\n|  |  |  | 3. 起動する | 1. 前のメモが残っていると表示される",
		"| 2 | 2回書く |  | 1. 「書く」を行う |  |  |\n|  |  |  | 2. 書く | 表示は変わらない | 変わらない |",
	}
	check := func(name, doc string) {
		for _, w := range want {
			if !strings.Contains(doc, w) {
				t.Errorf("%s: %q が無い:\n%s", name, w, doc)
			}
		}
	}
	src := strings.NewReplacer("E2E SETUP", "setup 書く.書く", " E2E }", " }").Replace(setupScopeSrc)
	m := buildE2E(t, src)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	check("アプリのテスト", testsText(t, m))
	src = strings.NewReplacer("E2E SETUP", "e2e { setup 書く.書く }", " E2E }", " { e2e } }").Replace(setupScopeSrc)
	check("E2Eテスト", testsText(t, buildE2E(t, src)))
}
