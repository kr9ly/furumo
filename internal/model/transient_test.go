package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// お気に入りの一覧で、外すボタンを押すと、外し中へ移して呼び出しを待つ。FAILは、失敗の分岐に入れる文。
const transientSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity お気に入り {
    state 登録: 無し { describe "登録していない" } | 有り { describe "登録している"; external "ほかの画面で登録する。このfurumospecには書かない" }
  }
  entry 外す command() by アプリ {
    given f: お気に入り "外すお気に入り"
    when f.登録 is 有り { move f.登録: 有り to 無し; result 外した }
    when f.登録 is 無し { result 外した }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "お気に入りの一覧の画面"
    state 表示: 通常 { describe "外せる"; show "外すボタン" } | 外し中 { describe "外している途中"; show "外している"; TRANSIENT leave to 通常 }
    on 外すを押す by 人 {
      describe "外すボタンを押す"
      when 表示 is 外し中 { ignore }
      when 表示 is 通常 {
        move 表示: 通常 to 外し中
        call サーバー.外す() {
          when result 外した { move 表示: 外し中 to 通常; show "外した" }
          when fail 通信できない { FAIL show "通信できない" }
        }
      }
    }
    on 詳しくを押す by 人 { describe "詳しくを押す"; go push 詳細 }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
`

func transientSource(transient, fail string) string {
	return strings.NewReplacer("TRANSIENT ", transient, "FAIL ", fail).Replace(transientSrc)
}

// diagsを、1件1行の文にする。
func diagLines(t *testing.T, src string) string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		return strings.Join(msgs, "\n")
	}
	_, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		msgs = append(msgs, d.Error())
	}
	return strings.Join(msgs, "\n")
}

func TestTransientSyntax(t *testing.T) {
	if got := diagLines(t, transientSource("transient; transient; ", "")); !strings.Contains(got, "transient is written twice in \"外し中\"") {
		t.Errorf("2回書いたのに、エラーにならない:\n%s", got)
	}
	if got := diagLines(t, transientSource("transient \"送っている\"; ", "")); !strings.Contains(got, "transient takes no reason") {
		t.Errorf("理由を書いたのに、エラーにならない:\n%s", got)
	}
	// 出る遷移が無い値への宣言は、宣言と両立しない。leave to は数えない
	noOut := strings.Replace(transientSource("transient; ", ""), `when result 外した { move 表示: 外し中 to 通常; show "外した" }`, `when result 外した { show "外した" }`, 1)
	if got := diagLines(t, noOut); !strings.Contains(got, `"外し中" is declared transient, but "表示" has no outgoing transition from "外し中"`) {
		t.Errorf("出る遷移の無い値への宣言が、エラーにならない:\n%s", got)
	}
	src := strings.Replace(transientSource("", ""), "screen 詳細 {", "screen 詳細 {\n    transient", 1)
	if got := diagLines(t, src); !strings.Contains(got, "transient") {
		t.Errorf("値の外に書いたのに、エラーにならない:\n%s", got)
	}
}

// 失敗の分岐で、外し中を戻し忘れる。警告は、宣言した値の箇所に付き、経路の最後の行が、どの分岐で残ったかを言う。
func TestTransientStuckAfterFail(t *testing.T) {
	got := diagLines(t, transientSource("transient; ", ""))
	want := `a.furumospec:18: warning: "アプリ.一覧.表示" can stay "外し中", which is declared transient: no call is waiting and nothing in progress moves it out. example: in screen "一覧", "アプリ.一覧.表示" is "外し中"
  one path from the initial state (other paths may lead there too):
    1. screen "一覧" becomes active
    2. "アプリ.一覧.外すを押す" runs, then waits for "サーバー.外す"
    3. "サーバー.外す" returns fail "通信できない" to "アプリ.一覧.外すを押す"`
	if !strings.Contains(got, want) {
		t.Errorf("警告が違う。欲しいもの:\n%s\n出たもの:\n%s", want, got)
	}
	// 値を戻せば、警告しない
	if got := diagLines(t, transientSource("transient; ", "move 表示: 外し中 to 通常; ")); strings.Contains(got, "declared transient") {
		t.Errorf("値を戻したのに、警告した:\n%s", got)
	}
	// 宣言しなければ、何も言わない
	if got := diagLines(t, transientSource("", "")); strings.Contains(got, "declared transient") {
		t.Errorf("宣言していないのに、警告した:\n%s", got)
	}
	// 意図どおりなら、値のブロックの @note が、警告に添わる
	got = diagLines(t, transientSource(`transient; @note "通信できなければ、画面を開き直すまで外せない"; `, ""))
	if !strings.Contains(got, "declared transient") || !strings.Contains(got, "  @note: 通信できなければ、画面を開き直すまで外せない") {
		t.Errorf("@note が警告に添わらない:\n%s", got)
	}
}

// 画面が自分で始める処理（do … while）が出す値は、止まらない。初期値への宣言も書ける。
func TestTransientLeftByDo(t *testing.T) {
	src := strings.Replace(transientSource("transient; ", "move 表示: 外し中 to 通常; "),
		`state 表示: 通常 { describe "外せる"; show "外すボタン" }`,
		`state 表示: 読み込み前 { describe "読み込む前"; show "何も無い"; transient } | 通常 { describe "外せる"; show "外すボタン" }`, 1)
	src = strings.Replace(src, `    on 詳しくを押す by 人`, `    do 読み込む while 表示 is 読み込み前 { describe "一覧を読み込む"; move 表示: 読み込み前 to 通常 }
    on 詳しくを押す by 人`, 1)
	src = strings.Replace(src, "when 表示 is 外し中 { ignore }", "when 表示 is 外し中 | 読み込み前 { ignore }", 1)
	got := diagLines(t, src)
	for _, l := range strings.Split(got, "\n") {
		if strings.HasPrefix(l, "a.furumospec:") && !strings.Contains(l, ": warning: ") {
			t.Fatalf("題材がエラーになった:\n%s", got)
		}
	}
	if strings.Contains(got, "declared transient") {
		t.Errorf("do が出す値で警告した:\n%s", got)
	}
	// do が無ければ、読み込み前のまま止まる
	noDo := strings.Replace(src, `do 読み込む while 表示 is 読み込み前 { describe "一覧を読み込む"; move 表示: 読み込み前 to 通常 }`, `on 読み込むを押す by 人 { describe "読み込むを押す"; when 表示 is 読み込み前 { move 表示: 読み込み前 to 通常 } when 表示 is 通常 | 外し中 { ignore } }`, 1)
	if got := diagLines(t, noDo); !strings.Contains(got, `can stay "読み込み前", which is declared transient`) {
		t.Errorf("利用者の操作でしか出られない値で、警告しない:\n%s", got)
	}
}

// entity の値。呼び出し元がfurumospecの中に無い entry（決済からの知らせ）は、値から出すものに数えない。
const transientEntitySrc = `shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system アプリ as 端末の中 { describe "購入者のアプリ" }
system 決済 as 遠い {
  describe "決済のサービス"
  operation 請求する command { describe "代金を請求する"; result 請求できた }
}
system サーバー as 遠い {
  describe "注文のサーバー"
  entity 注文 {
    state 状況: 受付 { describe "受け付けた" } | 請求中 { describe "代金を請求している"; transient } | 済み { describe "支払いが済んでいる" }
  }
  entry 支払う command by アプリ {
    describe "代金を支払う"
    given o: 注文 "支払う注文"
    when o.状況 is 請求中 | 済み { fail 払えない }
    when o.状況 is 受付 {
      move o.状況: 受付 to 請求中
      call 決済.請求する() {
        when result 請求できた { move o.状況: 請求中 | 済み to 済み; result 払えた }
        when fail 通信できない { FAIL fail 払えない }
      }
    }
  }
  entry 知らせる command by 決済 {
    describe "決済が、請求の結果を知らせる"
    given o: 注文 "知らせる注文"
    when o.状況 is 請求中 { move o.状況: 請求中 to 済み; result 受けた }
    when o.状況 is 受付 | 済み { result 受けた }
  }
}
`

func TestTransientEntity(t *testing.T) {
	got := diagLines(t, strings.Replace(transientEntitySrc, "FAIL ", "", 1))
	if !strings.Contains(got, `a.furumospec:11: warning: "サーバー.注文.状況" can stay "請求中", which is declared transient`) ||
		!strings.Contains(got, `"決済.請求する" returns fail "通信できない" to "サーバー.支払う"`) {
		t.Errorf("entity の値で、警告が出ない:\n%s", got)
	}
	if got := diagLines(t, strings.Replace(transientEntitySrc, "FAIL ", "move o.状況: 請求中 to 受付; ", 1)); strings.Contains(got, "declared transient") {
		t.Errorf("値を戻したのに、警告した:\n%s", got)
	}
}

// 警告に添える経路は、起動の前に画面へ戻る行から始めない。
// スライスの外の画面から戻るエッジは、画面の無い初期のノードからも出る。戻った先の値で画面を表示していたノードがあれば、
// そこまでの経路に、画面を離れたことを足す。操作で着くノードは、戻るエッジより、操作の経路を例にする。
func TestTransientTrailNotFromBack(t *testing.T) {
	const head = `actor 利用者
shape 網 { fail 届かない }
shape 端末の中 { }
system サーバー as 網 { operation 読む query { result 読めた } }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 画面 }
  screen 画面 {
`
	const tail = `    on 案内を開く by 利用者 { go push 案内 }
  }
  screen 案内 { show "案内"; on 戻る by 利用者 { go back } }
}
`
	// 読込中のまま、案内を開いて戻る（leave to が無いので、エラーも出る）
	got := diagLines(t, head+`    state 表示: 初め { show "読むボタン" } | 読込中 { show "読込中の表示"; transient } | 完了 { show "読めた" }
    on 読む by 利用者 {
      when 表示 is 初め | 完了 { move 表示: 初め | 完了 to 読込中; call サーバー.読む() { when result 読めた { move 表示: 読込中 to 完了 }; when fail 届かない { move 表示: 読込中 to 初め } } }
      when 表示 is 読込中 { ignore }
    }
`+tail)
	want := `  one path from the initial state (other paths may lead there too):
    1. screen "画面" becomes active
    2. "アプリ.画面.読む" runs, then waits for "サーバー.読む"
    3. the screen is left
    4. goes back to screen "画面"`
	if !strings.Contains(got, want) {
		t.Errorf("経路が違う。欲しいもの:\n%s\n出たもの:\n%s", want, got)
	}
	// 選んでから読む。選んだ値には、戻るエッジでも、選ぶ操作でも着く。操作の経路を例にする
	got = diagLines(t, head+`    state 表示: 初め { show "選ぶボタン" } | 選んだ { show "読むボタン" } | 読込中 { show "読込中の表示"; transient; leave to 選んだ } | 完了 { show "読めた" }
    on 選ぶ by 利用者 { when 表示 is 初め { move 表示: 初め to 選んだ }; when 表示 is 選んだ | 読込中 | 完了 { ignore } }
    on 読む by 利用者 {
      when 表示 is 選んだ | 完了 { move 表示: 選んだ | 完了 to 読込中; call サーバー.読む() { when result 読めた { move 表示: 読込中 to 完了 }; when fail 届かない { move 表示: 読込中 to 選んだ } } }
      when 表示 is 初め | 読込中 { ignore }
    }
    on 止める by 利用者 { when 表示 is 読込中 { cancel 読む }; when 表示 is 初め | 選んだ | 完了 { ignore } }
`+tail)
	if !strings.Contains(got, "one path from the initial state") || strings.Contains(got, "1. goes back to screen") {
		t.Errorf("経路が、戻る行から始まる:\n%s", got)
	}
}
