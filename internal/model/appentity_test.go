package model

import (
	"strings"
	"testing"
)

// アプリのentityを持つ見本。端末のログインは、ログインの操作でしか変わらない。
// closeは、閉じる操作の書き方（空なら、閉じる操作を書かない）。exitは、端末のentityに書く語。
func appEntitySrc(closeOp, exit string) string {
	if exit != "" {
		exit = " exit " + exit
	}
	return `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  leave { untested "テストの題材" }
  entity 端末` + exit + ` { external "この題材の操作では作らない"
    state ログイン: していない { describe "ログインしていない" } | している { describe "ログインしている" }
  }
  on 起動する by 利用者 {
    describe "アプリを起動する"
    given 端: 端末 "この端末"
    when 端.ログイン is していない { go replace ログイン }
    when 端.ログイン is している { go replace ホーム }
  }
  on 通知を開く by 利用者 {
    describe "アプリを使っているときに、通知を開く"
    go push ホーム
  }
  screen ログイン {
    describe "ログインの画面"
    given 端: 端末 "この端末"
    show "ログインするボタンが表示される"
    on ログインする by 利用者 {
      describe "ログインするボタンを押す"
      move 端.ログイン: していない | している to している
      go replace ホーム
    }
  }
  screen ホーム {
    describe "ホームの画面"
    show "おすすめが表示される"
    on 見る by 利用者 { describe "おすすめを選ぶ"; show "おすすめの説明が表示される" }
` + closeOp + `
  }
}
usecase 見る by 利用者 {
  from アプリ.ホーム.見る
  scenario おすすめを見る
}
usecase 起動する by 利用者 {
  from アプリ.起動する {
    case 端.ログイン is していない { scenario ログインしていないときに起動する }
    case 端.ログイン is している { scenario ログインしているときに起動する }
  }
}
`
}

const appClose = `    on 閉じる by 利用者 { describe "アプリを閉じる"; go exit }`

// 手順の探索は、アプリのentityの値を持つ。始める前は初期値なので、ログインしている状態は、ログインの手順で作る。
// アプリのentityの値は、手順が作るので、事前条件に書かない。
func TestStepsTrackAppEntity(t *testing.T) {
	m := buildSrc(t, appEntitySrc(appClose, "keep"))
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 1 | おすすめを見る |  | 1. アプリを起動する | 1. ログインの画面へ遷移する<br>2. ログインするボタンが表示される |",
		"|  |  |  | 2. ログインするボタンを押す | 1. ホームの画面へ遷移する<br>2. おすすめが表示される |",
		"|  |  |  | 3. おすすめを選ぶ | おすすめの説明が表示される |",
		// 起動の操作がトリガーで、ログインしている値が要る。ログインしてから閉じて、また起動する。
		"| 2 | ログインしているときに起動する |  | 1. アプリを起動する |",
		"|  |  |  | 3. アプリを閉じる | アプリを終了する |",
		"|  |  |  | 4. アプリを起動する | 1. ホームの画面へ遷移する<br>2. おすすめが表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "| ログインしている |") || strings.Contains(doc, "通知を開く") {
		t.Errorf("アプリのentityの値を事前条件に書いたか、使っているときの操作を起動に選んだ:\n%s", doc)
	}
}

// 閉じる操作が無ければ、書いた操作では、また起動できない。起動する前に作る値が要るシナリオは、アプリの強制終了を手順に使う。
// 強制終了は環境が起こす出来事なので、行に主語を書かず、期待結果は空。
func TestStepsTerminateApp(t *testing.T) {
	for _, d := range buildAll(t, appEntitySrc("", "keep")) {
		if strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("導けないと警告した: %s", d.Msg)
		}
	}
	doc := renderDoc(buildSrc(t, appEntitySrc("", "keep")), "scenario-tests")
	for _, want := range []string{
		"| 2 | ログインしているときに起動する |  | 1. アプリを起動する |",
		"|  |  |  | 2. ログインするボタンを押す |",
		"|  |  |  | 3. アプリを強制終了する |  |  |",
		"|  |  |  | 4. アプリを起動する | 1. ホームの画面へ遷移する<br>2. おすすめが表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	// 閉じる操作を書いたなら、書いた操作を選ぶ（TestStepsTrackAppEntity）。強制終了は使わない
	if doc := renderDoc(buildSrc(t, appEntitySrc(appClose, "keep")), "scenario-tests"); strings.Contains(doc, "強制終了") {
		t.Errorf("閉じる操作があるのに、強制終了を選んだ:\n%s", doc)
	}
}

// exit reset なら、起動は終了のあとに起き、終了するとログインしていない値に戻るので、このシナリオは起きない。そう警告する（2026-12-26）。
// 事前条件は残す。
func TestStepsNeedRelaunch(t *testing.T) {
	for _, tc := range []struct {
		name, closeOp, exit string
		never               bool
	}{
		{"閉じると初期値に戻る", appClose, "reset", true},
		{"閉じる操作が無く、初期値に戻る", "", "reset", true},
	} {
		var note string
		for _, d := range buildAll(t, appEntitySrc(tc.closeOp, tc.exit)) {
			if strings.Contains(d.Msg, `scenario "ログインしているときに起動する" could not be derived`) || strings.Contains(d.Msg, `scenario "ログインしているときに起動する" never happens`) {
				note = d.Msg
			} else if strings.Contains(d.Msg, "could not be derived") {
				t.Errorf("%s: ほかのシナリオが導けない: %s", tc.name, d.Msg)
			}
		}
		if note == "" {
			t.Errorf("%s: 導けないことを報告していない", tc.name)
			continue
		}
		if never := strings.Contains(note, "never happens"); never != tc.never {
			t.Errorf("%s: 起きないと警告したか=%v: %s", tc.name, never, note)
		}
		m := buildSrc(t, appEntitySrc(tc.closeOp, tc.exit))
		doc := renderDoc(m, "scenario-tests")
		if !strings.Contains(doc, "| 2 | ログインしているときに起動する | ログインしている |") {
			t.Errorf("%s: 導けないときに、事前条件を残していない:\n%s", tc.name, doc)
		}
	}
}

// go exit か起動の操作がある system の、stateを持つentityには、exit keep か exit reset を書く。画面を持たない system には書けない。
func TestEntityExit(t *testing.T) {
	msgs := func(src string) []string {
		var out []string
		for _, d := range build(t, src) {
			if strings.Contains(d.Msg, "exit") {
				out = append(out, d.Msg)
			}
		}
		return out
	}
	got := msgs(appEntitySrc(appClose, ""))
	want := `entity "端末" needs exit keep or exit reset after its name, because system "アプリ" has go exit. write exit keep if its states stay as they were when the app ends, or exit reset if they go back to their first values`
	if len(got) != 1 || got[0] != want {
		t.Errorf("書いていない: %q", got)
	}
	// go exit が無くても、起動の操作があれば、書く（2026-12-26。アプリは、書いた操作によらずに終了しうるので）。
	got = msgs(appEntitySrc("", ""))
	want = `entity "端末" needs exit keep or exit reset after its name, because system "アプリ" has operation "起動する" that launches the app, and the app can end at any time, without an operation in the furumospec. write exit keep if its states stay as they were when the app ends, or exit reset if they go back to their first values`
	if len(got) != 1 || got[0] != want {
		t.Errorf("起動の操作だけで、書いていない: %q", got)
	}
	// go exit が無い system に書いても、エラーにしない。
	if got := msgs(appEntitySrc("", "keep")); len(got) != 0 {
		t.Errorf("go exit が無いのに書いた: %q", got)
	}
	server := "shape 遠い { fail 通信できない }\nsystem サーバー as 遠い {\n  entity 会員 exit keep { external \"この題材の操作では作らない\"; state 状態: 無い | 有る }\n}\n"
	want = `entity "会員" has exit keep, but system "サーバー" has no screen, so it is never closed. remove exit keep`
	if got := msgs(server); len(got) != 1 || got[0] != want {
		t.Errorf("画面の無いsystemに書いた: %q", got)
	}
}

// E2Eテストで、手順の中のentryが作るサーバーのデータ（ログインしたセッション）は、手順が作るので、事前条件に書かない。
// どの値からでもログインできるentryでは、時間で変わる値（ログインが切れた）を、手順の行の事前条件に書かない。
func TestE2EStepsMakeRecords(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 外 { fail 通信できない not applied }
system サーバー as 外 {
  entity セッション {
    state 状態: 無い { describe "ログインしていない" } | 有効 { describe "ログインしている" } | 切れた { describe "ログインが切れた"; external "時間が経つと切れる" }
  }
  entry ログインする command by アプリ {
    given セ: セッション "この端末のログイン"
    move セ.状態: 無い | 有効 | 切れた to 有効
    result ログインした
  }
  entry ログアウトする command by アプリ {
    given セ: セッション "この端末のログイン"
    move セ.状態: 無い | 有効 | 切れた to 無い
    result ログアウトした
  }
  entry 読む query by アプリ {
    given セ: セッション "この端末のログイン"
    when セ.状態 is 有効 { result 読めた }
    when セ.状態 is 無い | 切れた { fail 切れていた }
  }
}
system アプリ as 中 {
  leave { untested "テストの題材" }
  entity 端末 exit keep { external "この題材の操作では作らない"
    state ログイン: していない { describe "アプリでログインしていない" } | している { describe "アプリでログインしている" }
  }
  on 起動する by 利用者 {
    describe "アプリを起動する"
    given 端: 端末 "この端末"
    when 端.ログイン is していない { go replace ログイン }
    when 端.ログイン is している { go replace ホーム }
  }
  screen ログイン {
    describe "ログインの画面"
    given 端: 端末 "この端末"
    show "ログインするボタンが表示される"
    on ログインする by 利用者 {
      describe "ログインするボタンを押す"
      call サーバー.ログインする() {
        when result ログインした { move 端.ログイン: していない | している to している; go replace ホーム }
        when fail 通信できない { show "ログインできないと表示される" }
      }
    }
  }
  screen ホーム {
    describe "ホームの画面"
    show "読むボタンが表示される"
    on 読む by 利用者 {
      describe "読むボタンを押す"
      call サーバー.読む() {
        when result 読めた { show "読めたと表示される" }
        when fail 切れていた { show "ログインが切れたと表示される" }
        when fail 通信できない { show "読めないと表示される" }
      }
    }
    on ログアウトする by 利用者 {
      describe "ログアウトするボタンを押す"
      call サーバー.ログアウトする() {
        when result ログアウトした { show "ログアウトしたと表示される" }
        when fail 通信できない { show "ログアウトできないと表示される" }
      }
    }
  }
}
usecase 読む by 利用者 {
  from アプリ.ホーム.読む
  case サーバー.読む is 読めた { scenario 読める { e2e } }
  case サーバー.読む is 切れていた | 通信できない { untested "題材の外" }
}
usecase ログアウトする by 利用者 {
  from アプリ.ホーム.ログアウトする
  case サーバー.ログアウトする is ログアウトした { scenario ログアウトする { e2e } }
  case サーバー.ログアウトする is 通信できない { untested "題材の外" }
}
`
	m := buildE2E(t, src)
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 1 | 読める |  | 1. アプリを起動する |",
		"|  |  |  | 2. ログインするボタンを押す | 1. ホームの画面へ遷移する<br>2. 読むボタンが表示される | ログインしている |",
		"|  |  |  | 3. 読むボタンを押す | 読めたと表示される |",
		"| 1 | ログアウトする |  | 1. アプリを起動する |",
		"|  |  |  | 3. ログアウトするボタンを押す | ログアウトしたと表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	// 手順の行の事後条件（ログインする行の「ログインしている」）は書く。事前条件の列にだけ、無いことを見る
	if strings.Contains(doc, "|  |  | ログインしている |") || strings.Contains(doc, "ログインが切れた |") {
		t.Errorf("手順が作る記録か、どの値でもよいexternalの値を、事前条件に書いた:\n%s", doc)
	}
}

// systemの直下に書いた閉じる操作も、画面を開いているときに使える。閉じたあと（画面が無いとき）には、起動の操作には使わない。
func TestSystemLevelClose(t *testing.T) {
	src := strings.Replace(appEntitySrc("", "keep"), "  on 通知を開く by 利用者 {", "  on 閉じる by 利用者 { describe \"アプリを閉じる\"; go exit }\n  on 通知を開く by 利用者 {", 1)
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("導けない: %s", d.Msg)
		}
	}
	m := buildSrc(t, src)
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"|  |  |  | 3. アプリを閉じる | アプリを終了する |",
		"|  |  |  | 4. アプリを起動する | 1. ホームの画面へ遷移する<br>2. おすすめが表示される |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "1. アプリを閉じる") {
		t.Errorf("閉じる操作を、起動の操作に使った:\n%s", doc)
	}
}

// coverage のE2Eテストの節は、E2Eテストの仕様書に載るテストケースが通るものだけを数える。case で分けたシナリオは、
// 別のシナリオのテストケースとして載り、両方が通る。
func TestE2ECoverageCountsListedCases(t *testing.T) {
	src := splitBase
	one := `case サーバー.取り消す is 取り消した { scenario 取り消す { e2e } }
  case サーバー.取り消す is 取り消せない | 通信できない { untested "題材の外" }`
	split := splitCases
	unpassed := func(m *Model) []string {
		var out []string
		r := m.E2E()
		for _, c := range append(r.Unpassed, r.Never...) {
			out = append(out, c.Text)
		}
		return out
	}
	// 1つのシナリオでも、E2Eテストはまとめないので、カードの注文とコンビニの注文が、別のテストケース（1-1、1-2）として載り、両方が通る。
	m := buildE2E(t, strings.Replace(src, "CASES", one, 1))
	if got, doc := unpassed(m), renderDoc(m, "scenario-tests"); len(got) != 0 || !strings.Contains(doc, "| 1-2 |") {
		t.Errorf("載ったテストケースが通る呼び出しを、通っていないと報告したか、まとめた: %q\n%s", got, doc)
	}
	m = buildE2E(t, strings.Replace(src, "CASES", split, 1))
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{"| 1 | カードの注文を取り消す | カードで払った注文 |", "| 2 | コンビニの注文を取り消す | コンビニで払った注文 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if got := unpassed(m); len(got) != 0 {
		t.Errorf("分けたのに、通っていないと報告した: %q", got)
	}
}

const splitBase = `actor 利用者
shape 中 { }
shape 外 { fail 通信できない not applied }
system 決済 as 外 {
  describe "決済のサービス"
  operation 解放する command { describe "押さえた代金を解放する"; result 解放した }
  operation 返金する command { describe "払われた代金を返金する"; result 返金した }
}
system サーバー as 外 {
  entity 注文 { external "この題材の操作では作らない"
    state 支払い: カード { describe "カードで払った注文" } | コンビニ { describe "コンビニで払った注文" }
  }
  entry 取り消す command by アプリ {
    given 注: 注文 "取り消す注文"
    when 注.支払い is カード { call 決済.解放する() { when result 解放した { } when fail 通信できない { fail 取り消せない } } }
    when 注.支払い is コンビニ { call 決済.返金する() { when result 返金した { } when fail 通信できない { fail 取り消せない } } }
    result 取り消した
  }
}
system アプリ as 中 {
  leave { untested "テストの題材" }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    show "取り消すボタンが表示される"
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
usecase 取り消す by 利用者 {
  from アプリ.注文.取り消すを押す
  CASES
}
usecase サーバーで取り消す by 利用者 {
  from サーバー.取り消す
  case 注.支払い is カード { case 決済.解放する is 解放した { scenario 解放して取り消す } case 決済.解放する is 通信できない { scenario 解放できない } }
  case 注.支払い is コンビニ { case 決済.返金する is 返金した { scenario 返金して取り消す } case 決済.返金する is 通信できない { scenario 返金できない } }
}
`

const splitCases = `case 注.支払い is カード {
    case サーバー.取り消す is 取り消した { scenario カードの注文を取り消す { e2e } }
    case サーバー.取り消す is 取り消せない | 通信できない { untested "題材の外" }
  }
  case 注.支払い is コンビニ {
    case サーバー.取り消す is 取り消した { scenario コンビニの注文を取り消す { e2e } }
    case サーバー.取り消す is 取り消せない | 通信できない { untested "題材の外" }
  }`
