package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// groupを書いた題材では、テスト仕様書とシーケンス図を、-outのディレクトリに、groupごとのファイルで書き出す。
func TestViewsSplitByGroup(t *testing.T) {
	dir := t.TempDir()
	const src = `actor 人
shape 端末 { }
system A as 端末 {
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 { describe "画面"; show "見える"; on 閉じる by 人 { describe "閉じる"; go exit } }
}
group 始める {
  describe "アプリを始める"
  usecase 起動 by 人 { from A.起動する; scenario 起動する { e2e } }
}
group 終える {
  usecase 終了 by 人 { from A.画面.閉じる; scenario 閉じる { e2e } }
}
`
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"scenario-tests", "sequences"} {
		// -outが無いか、ファイルを指していれば、書き出さずにエラー。
		for _, args := range [][]string{{"views", kind, dir}, {"views", kind, "-out", filepath.Join(dir, "x.md"), dir}} {
			var o, e bytes.Buffer
			if code := run(args, &o, &e); code != 2 || !strings.Contains(e.String(), kind+" is split into one file per group. pass a directory with -out") || o.Len() > 0 {
				t.Errorf("%v: 終了コード %d、標準エラー %q", args, code, e.String())
			}
		}
		out := filepath.Join(dir, "out-"+kind)
		var o, e bytes.Buffer
		if code := run([]string{"views", kind, "-out", out, dir}, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s", kind, code, e.String())
		}
		entries, _ := os.ReadDir(out)
		var names []string
		for _, en := range entries {
			names = append(names, en.Name())
		}
		sort.Strings(names)
		if strings.Join(names, ",") != "README.md,始める.md,終える.md" {
			t.Errorf("%s: ファイル %v", kind, names)
		}
		index, _ := os.ReadFile(filepath.Join(out, "README.md"))
		if !strings.Contains(string(index), "| [始める](始める.md) | アプリを始める | 1 | 1 |") {
			t.Errorf("%s: 全体の目次:\n%s", kind, index)
		}
	}
	// 今回作らなかったファイルは、消さずに、名前を報告する。終了コードは0。
	out := filepath.Join(dir, "out-scenario-tests")
	for _, name := range []string{"古い.md", "表.csv", "メモ.txt"} {
		os.WriteFile(filepath.Join(out, name), nil, 0o644)
	}
	var so, se bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-out", out, dir}, &so, &se); code != 0 || se.String() != out+" has file(s) that this run did not generate: 古い.md, 表.csv\n" {
		t.Errorf("古いファイル: 終了コード %d、標準エラー %q", code, se.String())
	}
	if _, err := os.Stat(filepath.Join(out, "古い.md")); err != nil {
		t.Errorf("古いファイルが消えた")
	}
	// 分けない文書は、いままでどおり標準出力に出せる。
	var o, e bytes.Buffer
	if code := run([]string{"views", "screens", dir}, &o, &e); code != 0 || o.Len() == 0 {
		t.Errorf("screens: 終了コード %d: %s", code, e.String())
	}
}

// 未決事項が0件でも、0件であることを書いた文書を出す。-outのファイルが、古い一覧のまま残らないように。
func TestOpenIssuesEmpty(t *testing.T) {
	out := filepath.Join(t.TempDir(), "open-issues.md")
	os.WriteFile(out, []byte("古い一覧"), 0o644)
	var o, e bytes.Buffer
	if code := run([]string{"views", "open-issues", "-out", out, "../../samples/order-payment-app/spec"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	data, _ := os.ReadFile(out)
	if string(data) != "# 未決事項の一覧\n\n未決事項は無い。\n" {
		t.Errorf("中身: %q", data)
	}
}

// e2eの指定の無い furumospec で、-system を付けずにテストデータを出すと、出すものが無い理由と、-system を付ける案内を言う。
func TestValueTestsWithoutE2E(t *testing.T) {
	dir := t.TempDir()
	src := `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 { external "この題材の操作では作らない"; state 乙: 内 | 外 }
  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.乙 is 外 { fail 外だった }
    when 物.乙 is 内 { result できた }
  }
}
usecase 試す {
  from サーバー.試す {
    case 物.乙 is 外 { scenario 外なら失敗 }
    case 物.乙 is 内 { scenario できる }
  }
}
values 乙 {
  item 数: int 0..9 of サーバー.物 { example 1 }
  物.乙 is 内 when 数 <= 5
  物.乙 is 外 when 数 > 5
}
`
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644)
	var o, e bytes.Buffer
	if code := run([]string{"views", "test-data", dir}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	if !strings.Contains(e.String(), "no scenario is marked e2e. pass -system <name>") {
		t.Errorf("理由と案内が無い: %q", e.String())
	}
	o.Reset()
	e.Reset()
	run(nil, &o, &e)
	if !strings.Contains(e.String(), "test-data        values to use in the scenario tests") {
		t.Errorf("使い方の種類の一覧に test-data が無い")
	}
}

// -systemを付けずにテスト仕様書を出して、e2eの指定が無いとき、仕様書には1文だけを書き、標準エラーに案内を出す。
// 指定があれば、案内を出さない。
func TestScenarioTestsWithoutE2E(t *testing.T) {
	src := `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 { external "この題材の操作では作らない"; state 乙: 内 | 外 }
  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.乙 is 外 { fail 外だった }
    when 物.乙 is 内 { result できた }
  }
}
usecase 試す {
  from サーバー.試す {
    case 物.乙 is 外 { scenario 外なら失敗 }
    case 物.乙 is 内 { scenario できる MARK }
  }
}
`
	for _, c := range []struct {
		mark   string
		notice bool
	}{{"", true}, {"{ e2e }", false}} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(strings.Replace(src, "MARK", c.mark, 1)), 0o644)
		var o, e bytes.Buffer
		if code := run([]string{"views", "scenario-tests", dir}, &o, &e); code != 0 {
			t.Fatalf("終了コード %d: %s", code, e.String())
		}
		got := strings.Contains(e.String(), "no scenario is marked e2e. pass -system <name> to get that system's tests")
		if got != c.notice {
			t.Errorf("印 %q: 案内の有無が %v。標準エラー: %q", c.mark, got, e.String())
		}
		if c.notice && (!strings.Contains(o.String(), "E2Eテストで実行するシナリオは、まだ選ばれていない。") || strings.Contains(o.String(), "e2e")) {
			t.Errorf("仕様書の1文が違う:\n%s", o.String())
		}
	}
}

// サーバーだけを書いたfurumospecでは、coverageのE2Eテストの節が、テストが呼ぶ側の代わりにentryを呼ぶ形を言う。
func TestCoverageE2EWithoutCaller(t *testing.T) {
	dir := t.TempDir()
	src := `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 { external "この題材の操作では作らない"; state 乙: 内 | 外 }
  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.乙 is 外 { fail 外だった }
    when 物.乙 is 内 { result できた }
  }
}
usecase 試す {
  from サーバー.試す {
    case 物.乙 is 外 { scenario 外なら失敗 }
    case 物.乙 is 内 { scenario できる }
  }
}
`
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644)
	var o, e bytes.Buffer
	run([]string{"coverage", dir}, &o, &e)
	if !strings.Contains(o.String(), "the furumospec has no caller other than external systems, so an e2e test calls the entries in place of the caller") {
		t.Errorf("呼ぶ側の無いときの文が無い:\n%s", o.String())
	}
}

// andでつないだ条件は、条件ごとに、別の事前条件にする。値を2つ以上書いた片方は、その事前条件の中で「。または」でつなぐ。
// 前は、1つの文にして、片方の値ごとの説明を「か、」でつないでいた（「。または、」でつなぐと、どこまでがandの片方か読めない）。
func TestPreconditionAndWithValues(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(`shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"
    state 状況: 待ち { describe "払われるのを待っている注文" } | 済み { describe "支払いが済んだ注文" } | 発送済み { describe "発送した注文" }
    state 取り消し: 無し { describe "取り消しを受けていない注文" } | 取り消し中 { describe "取り消している途中の注文" }
  }
  entry 取り消す command by 呼ぶ側 {
    given 注文: 注文 "取り消す注文"
    when 注文.取り消し is 無し and 注文.状況 is 待ち | 済み { result 受け付けた }
    when 注文.取り消し is 無し and 注文.状況 is 発送済み { fail 発送済み }
    when 注文.取り消し is 取り消し中 { fail 取り消し中 }
  }
}
usecase 取り消す {
  from サーバー.取り消す {
    case 注文.取り消し is 無し {
      case 注文.状況 is 待ち | 済み { scenario 取り消す }
      case 注文.状況 is 発送済み { scenario 発送済み }
    }
    case 注文.取り消し is 取り消し中 { scenario 取り消し中 }
  }
}
`), 0o644)
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "サーバー", dir}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	if !strings.Contains(o.String(), "| - 取り消しを受けていない注文<br>- 払われるのを待っている注文。または支払いが済んだ注文 |") {
		t.Errorf("事前条件の文が違う:\n%s", o.String())
	}
}

// decisionの呼び出しは、シーケンス図とテスト仕様書の手順に出ない（自分のsystemの中の判断で、テストが準備するものではない）。
func TestDecisionNotInSequences(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(`shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 予約 { external "この題材の操作では作らない"; state 状況: 仮 { describe "仮の予約" } | 確定 { describe "確定した予約" } }
  decision 空きを確かめる() {
    result 空いている
    fail 満室
  }
  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }
    }
  }
}
usecase U { from サーバー.確定する
  case 予約.状況 is 仮 {
    case サーバー.空きを確かめる is 空いている { scenario 確定する { e2e } }
    case サーバー.空きを確かめる is 満室 { scenario 満室 }
  }
  case 予約.状況 is 確定 { scenario 確定済み } }
item 空き部屋の数: int 0.. of environment { describe "空いている部屋の数"; example 1 }
values 空き {
  サーバー.空きを確かめる is 空いている when 空き部屋の数 >= 1
  サーバー.空きを確かめる is 満室 when 空き部屋の数 is 0
}
`), 0o644)
	for _, args := range [][]string{{"views", "sequences", dir}, {"views", "scenario-tests", "-system", "サーバー", dir}, {"views", "scenario-tests", dir}} {
		kind := strings.Join(args[1:len(args)-1], " ")
		var o, e bytes.Buffer
		if code := run(args, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s", kind, code, e.String())
		}
		if strings.Contains(o.String(), "空きを確かめる") || strings.Contains(o.String(), "空いている") {
			t.Errorf("%s に decision の呼び出しが出る:\n%s", kind, o.String())
		}
	}
}

// テスト設計仕様書には、変更点だけの形が無い。-before を付けると、変更が無いとは言わずに、形が無いことを言う。
func TestTestDesignNoDiff(t *testing.T) {
	var o, e bytes.Buffer
	code := run([]string{"views", "test-design", "-system", "サーバー", "-before", "../../internal/model/testdata/coupon/spec", "../../internal/model/testdata/coupon/spec"}, &o, &e)
	if code != 2 || !strings.Contains(e.String(), "test-design has no diff-only form") {
		t.Errorf("終了コード %d: %s", code, e.String())
	}
}

// coverage は、テスト条件のある操作に、system ごとのテストの、カバレッジアイテムの数を出す。
func TestCoverageTestConditions(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"coverage", "../../internal/model/testdata/coupon/spec"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	for _, want := range []string{
		`  test conditions for the tests of "サーバー": 6 equivalence partition(s), 6 boundary value(s), 4 decision table rule(s). the test data covers all of them`,
		`values.furumospec:3: infeasible by assume, so no test data has it: "利用上限回数が0以下"`,
	} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("%q が出力に無い:\n%s", want, o.String())
		}
	}
}

// scenarioに着かない経路が、usecaseが聞いている分岐を1つも通らないとき、neither は0のまま。coverage は、その経路の数を別の行に出す。
// 起動の経路に入らない呼び出しの結果を case で聞いたもの（起動の経路は、送り直しの do を通らない）。
func TestCoverageLoosePaths(t *testing.T) {
	dir := t.TempDir()
	src := `actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { state 一覧: 空 | 有る }
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    given 未送信: 未送信 "未送信の一覧"
    state 送信: していない { show "主" } | 失敗 { show "送れなかった" }
    do 送り直す while 未送信.一覧 is 有る and 送信 is していない {
      call サーバー.届ける() { when result 届いた { move 未送信.一覧: 有る to 空 } when fail 届かない { move 送信: していない to 失敗 } }
    }
    on 書いて送る by 利用者 { when 未送信.一覧 is 有る { ignore } when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } }
  }
}
usecase 起動する by 利用者 { from アプリ.起動する { case サーバー.届ける is 届いた { scenario 起動すると届く } case サーバー.届ける is 届かない { scenario 起動しても届かない } } }
usecase 送る by 利用者 { from アプリ.主.書いて送る { case 未送信.一覧 is 有る { scenario 送れない } case 未送信.一覧 is 空 { scenario 送る } } }
`
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644)
	var o, e bytes.Buffer
	run([]string{"check", dir}, &o, &e)
	if !strings.Contains(e.String()+o.String(), `usecase "起動する" has a path that ends without reaching a scenario`) {
		t.Fatalf("題材が、着かない経路の警告を出さない:\n%s%s", o.String(), e.String())
	}
	o.Reset()
	e.Reset()
	run([]string{"coverage", dir}, &o, &e)
	want := "usecase 起動する / from アプリ.起動する\n  0 branch(es). 0 reach a scenario, 0 marked untested, 0 neither\n  1 path(s) end without reaching a scenario. see the warning of check\n"
	if !strings.Contains(o.String(), want) {
		t.Errorf("着かない経路の数が無い:\n%s", o.String())
	}
	if strings.Contains(o.String(), "usecase 送る / from アプリ.主.書いて送る\n  2 branch(es). 2 reach a scenario, 0 marked untested, 0 neither\n  ") {
		t.Errorf("着かない経路の無いusecaseに、数の行を出した:\n%s", o.String())
	}
}

// アプリを閉じても残る値（exit keep）の初期値を、アプリのテストとE2Eテストの仕様書の初めに1回だけ書く。
// サーバーだけのテストと、exit keep の entity が無いアプリには書かない。
func TestExitKeepIntro(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system サーバー as 中 { entity 記録 { state 有無: 無い | 有る } entry 読む query by アプリ { result 読めた } }
system アプリ as 中 {
  entity 端末 exit keep { external "この題材の操作では作らない"; state ログイン: していない { describe "アプリでログインしていない" } | している { describe "アプリでログインしている" } }
  on 起動する by 利用者 { given 端末: 端末 "この端末"
 when 端末.ログイン is していない { go replace 主 } when 端末.ログイン is している { go replace 主 } }
  screen 主 {
    given 端末: 端末 "この端末"
    state 表示: 初め { show "主" }
    on 入る by 利用者 { when 端末.ログイン is していない { move 端末.ログイン: していない to している } when 端末.ログイン is している { ignore } }
  }
}
usecase 入る by 利用者 { from アプリ.主.入る { case 端末.ログイン is していない { scenario 入る { e2e } } case 端末.ログイン is している { untested "省く" } } }
`
	const want = "どのテストケースも次の状態から始める。アプリを閉じても残る値: アプリでログインしていない"
	for _, c := range []struct {
		src  string
		args []string
		has  bool
	}{
		{src, []string{"views", "scenario-tests", "-system", "アプリ"}, true},
		{src, []string{"views", "scenario-tests"}, true},
		{src, []string{"views", "scenario-tests", "-system", "サーバー"}, false},
		{strings.Replace(src, " exit keep", " exit reset", 1), []string{"views", "scenario-tests", "-system", "アプリ"}, false},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(c.src), 0o644)
		var o, e bytes.Buffer
		if code := run(append(c.args, dir), &o, &e); code != 0 {
			t.Fatalf("%v: %s", c.args, e.String())
		}
		if strings.Contains(o.String(), want) != c.has {
			t.Errorf("%v: 閉じても残る値の文が、あるべき=%v:\n%s", c.args, c.has, o.String())
		}
	}
}

// after で値だけを変えるscenarioを、setup に書ける。値を作るものとして数える。あとのscenarioが読む値と合わない組（4回予約して、
// 4回目が上限に達する）は、check のエラーにせず、coverage が報告する。state も値も作らないscenarioを指したら、いままでどおりエラー。
func TestSetupMakesValues(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system アプリ as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 確かめる() { describe "予約できるかを確かめる"; result 予約できる; fail 上限に達している }
  entry 予約する command by アプリ {
    describe "本を予約する"
    given 会員: 会員 "予約する会員"
    call 確かめる() {
      when result 予約できる { result 予約した }
      when fail 上限に達している { fail 上限に達している }
    }
  }
  entry 見る query by アプリ { describe "予約を見る"; given 会員: 会員 "見る会員"; result 見た }
  entry 取り消す command by アプリ { describe "予約を取り消す"; given 会員: 会員 "予約した会員"; result 取り消した }
}
values 件数 {
  item 件数: int 0..3 of サーバー.会員 { describe "いまの予約の件数"; example 1 }
  サーバー.確かめる is 予約できる when 件数 < 3
  サーバー.確かめる is 上限に達している when 件数 >= 3
  after サーバー.予約する is 予約した { 件数 to 件数 + 1 }
}
usecase 予約 {
  from サーバー.予約する {
    case サーバー.確かめる is 予約できる { scenario 予約する { e2e } }
    case サーバー.確かめる is 上限に達している { scenario 上限 { e2e { SETUPS } } }
  }
  from サーバー.見る { scenario 見る }
  from サーバー.取り消す { scenario 取り消す { e2e { setup PRIOR } } }
}
`
	for _, c := range []struct {
		setups, prior string
		checkErr      string // check のエラー。""ならエラーなし
		cover         string // coverage に出る行
	}{
		{"setup 予約する; setup 予約する; setup 予約する", "予約する", "", ""},
		{"setup 予約する; setup 予約する; setup 予約する; setup 予約する", "予約する", "", `scenario "上限", test case 2: after step 4, no values reach the test case`},
		{"setup 予約する", "見る", `setup "予約.見る" does not produce any state that scenario "予約.取り消す" requires, and changes no value with after`, ""},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(strings.NewReplacer("SETUPS", c.setups, "PRIOR", c.prior).Replace(src)), 0o644)
		var o, e bytes.Buffer
		code := run([]string{"check", dir}, &o, &e)
		got := o.String() + e.String()
		if c.checkErr == "" && code != 0 || c.checkErr != "" && !strings.Contains(got, c.checkErr) {
			t.Errorf("%s / %s: check:\n%s", c.setups, c.prior, got)
		}
		if c.cover == "" {
			continue
		}
		o.Reset()
		e.Reset()
		run([]string{"coverage", dir}, &o, &e)
		if !strings.Contains(o.String(), c.cover) {
			t.Errorf("%s: coverage に、作れない値の報告が無い:\n%s", c.setups, o.String())
		}
	}
}
