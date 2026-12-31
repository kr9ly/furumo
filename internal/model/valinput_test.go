package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

const inputSpec = `actor 会員
shape 端末の中 { }
system アプリ as 端末の中 {
  screen チャージ {
    describe "チャージの画面"
    %INPUT%
    state 状態: 入力中 { describe "金額を入れている" } | 完了 { describe "チャージした" }
    on チャージボタンを押す by 会員 {
      when 状態 is 入力中 {
        call サーバー.チャージする() {
          when result チャージした { move 状態: 入力中 to 完了 }
          when fail 上限超過 { }
        }
      }
    }
  }
}
system サーバー as 端末の中 {
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 超える }
  entry チャージする command by アプリ {
    describe "チャージする"
    call 確かめる() { when result よい { result チャージした } when fail 超える { fail 上限超過 } }
  }
}
usecase チャージ {
  from アプリ.チャージ.チャージボタンを押す
  case サーバー.確かめる is よい { scenario チャージする }
  case サーバー.確かめる is 超える { scenario 上限で断る }
}
values チャージ {
  item チャージ金額: int 1..100 by アプリ { describe "チャージする金額"; example 10 }
  item 備考: 有り | 無し by アプリ { describe "備考" }
  item 上限: int 0..100 of environment { describe "上限"; example 50 }
  item 明細: many 0..3 by アプリ {
    describe "明細"
    example count 1
    item 数: int 0..9 { describe "数"; example 1 }
  }
  item 手数料: int 0..9 by サーバー { describe "手数料"; example 1 }
  サーバー.確かめる is よい when チャージ金額 <= 上限
  サーバー.確かめる is 超える when チャージ金額 > 上限
}
values 別 {
  item 上限: int 0..9 of environment { describe "別の上限"; example 1 }
}
`

func inputDiags(t *testing.T, input string) []string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", strings.Replace(inputSpec, "%INPUT%", input, 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	var out []string
	for _, d := range diags {
		if d.Line == 6 || d.Line == 7 && strings.Contains(d.Msg, "field") {
			kind := "error"
			if d.Note {
				kind = "warning"
			}
			out = append(out, kind+": "+d.Msg)
		}
	}
	return out
}

// 入力欄のデータ項目は、values の項目で、画面の system か画面の操作の by が入れるもの。
// 画面から呼び出す entry が読まなければ、警告する。
func TestInputCheck(t *testing.T) {
	for _, c := range []struct{ input, want string }{
		{`input チャージ金額 "チャージする金額の欄"`, ""},
		{`input チャージ.チャージ金額 "チャージする金額の欄"`, ""},
		{`input 金額 "金額の欄"`, `error: data item "金額" is not in any values block`},
		{`input 別.チャージ金額 "金額の欄"`, `error: data item "チャージ金額" is not in values block "別"`},
		{`input 上限 "上限の欄"`, `error: data item "上限" is in more than one values block (チャージ, 別). write the block's name before it, as チャージ.上限`},
		{`input チャージ.上限 "上限の欄"`, `error: data item "上限" is not entered by anyone`},
		{`input 明細.数 "数の欄"`, `error: data item "明細.数" is inside a list`},
		{`input 手数料 "手数料の欄"`, `error: data item "手数料" is entered by "サーバー", but screen "チャージ" belongs to system "アプリ" and its operations are by "会員"`},
		{`input 備考 "備考の欄"`, `warning: no entry that screen "チャージ" calls reads data item "備考"`},
		{"input チャージ金額 \"金額の欄\"\n    input 備考 \"金額の欄\"", `error: screen "チャージ" has two fields named "金額の欄"`},
	} {
		got := inputDiags(t, c.input)
		if c.want == "" {
			if len(got) > 0 {
				t.Errorf("%s: 報告が出た: %v", c.input, got)
			}
			continue
		}
		if len(got) == 0 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%s: got %v, want %q", c.input, got, c.want)
		}
	}
}

// 入れる行は、画面の1回で入力欄のデータ項目を読む呼び出しのある手順の前に、1回だけ足す。開き直した画面には、もう1度足す。
// 表示に戻った画面の1回に、入れた値の残っている入力欄があれば、その手順の期待結果に足す（keep を書いた入力欄だけ）。
// 経路の記録の無い手順には足さない。
func TestStepInputs(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄" keep
    input 備考 "備考の欄"`, 1))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	charge := []traceEvent{{kind: "call", from: "アプリ", to: "サーバー", callee: "チャージする"}, {kind: "decision", from: "サーバー", callee: "確かめる", label: "よい"}}
	var trace []traceEvent
	at := func() int { return len(trace) }
	// 手順: 1 起動（記録なし） 2 チャージ（画面の1回は手順1） 3 もう1度チャージ（同じ1回） 4 完了の画面の操作で戻る 5 開き直した画面でチャージ
	// 6 記録も呼び出し先も無い行 7 記録が無く、手順の導出が呼び出し先を記録した行（導いた手順の行）
	ra := rowsAt{}
	ra.at = append(ra.at, -1)
	ra.screens = append(ra.screens, stepScreen{"", 0})
	ra.at = append(ra.at, at())
	trace = append(trace, charge...)
	ra.screens = append(ra.screens, stepScreen{"チャージ", 1})
	ra.at = append(ra.at, at())
	trace = append(trace, charge...)
	ra.screens = append(ra.screens, stepScreen{"チャージ", 1})
	ra.at = append(ra.at, at())
	trace = append(trace, traceEvent{kind: "show"})
	ra.screens = append(ra.screens, stepScreen{"完了", 3})
	ra.at = append(ra.at, at())
	trace = append(trace, charge...)
	ra.screens = append(ra.screens, stepScreen{"チャージ", 5})
	ra.at = append(ra.at, -1)
	ra.screens = append(ra.screens, stepScreen{"チャージ", 6})
	ra.at = append(ra.at, -1)
	ra.screens = append(ra.screens, stepScreen{"チャージ", 7})
	ra.trace = trace
	ra.calls = make([][][2]string, len(ra.screens))
	// 手順の導出は、呼んだ entry だけを記録する。値の条件は、その中の decision（確かめる）にある
	ra.calls[6] = [][2]string{{"サーバー", "チャージする"}}
	ra.returns = make([]stepReturn, len(ra.screens))
	ra.returns[3] = stepReturn{screens: []stepScreen{{"チャージ", 1}}}
	steps, kept := m.stepInputs(ra)
	want := []inputStep{
		{before: 2, field: "チャージする金額の欄", item: "チャージ金額", text: "チャージする金額の欄にチャージ金額を入れる", shown: "チャージする金額の欄に入れた値が表示される"},
		{before: 5, field: "チャージする金額の欄", item: "チャージ金額", text: "チャージする金額の欄にチャージ金額を入れる", shown: "チャージする金額の欄に入れた値が表示される"},
		{before: 7, field: "チャージする金額の欄", item: "チャージ金額", text: "チャージする金額の欄にチャージ金額を入れる", shown: "チャージする金額の欄に入れた値が表示される"},
	}
	if !reflect.DeepEqual(steps, want) {
		t.Errorf("入れる行:\n got %+v\nwant %+v", steps, want)
	}
	if wantK := []inputKept{{at: 4, field: "チャージする金額の欄", item: "チャージ金額", from: 2}}; !reflect.DeepEqual(kept, wantK) {
		t.Errorf("戻ったときの文:\n got %+v\nwant %+v", kept, wantK)
	}
	// keep の無い入力欄は、入れる行は同じに足し、戻ったときの文は返さない
	m3, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄"`, 1))})
	if s, k := m3.stepInputs(ra); !reflect.DeepEqual(s, want) || k != nil {
		t.Errorf("keep の無い入力欄:\n got %+v %+v\nwant %+v []", s, k, want)
	}
	// 入力欄の無い画面と、入力欄の無いfurumospecでは、何も足さない
	m2, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", "", 1))})
	if s, k := m2.stepInputs(ra); s != nil || k != nil {
		t.Errorf("入力欄が無いのに足した: %v %v", s, k)
	}
}

// 操作のあとも同じ画面にとどまったときは、画面の state が入れたときの値に戻ったときだけ、入れた値が残っている文を返す
// （keep を書いた入力欄だけ）。
func TestStepInputsSameScreen(t *testing.T) {
	m, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄" keep`, 1))})
	charge := []traceEvent{{kind: "call", from: "アプリ", to: "サーバー", callee: "チャージする"}, {kind: "decision", from: "サーバー", callee: "確かめる", label: "超える"}}
	in := map[string]string{"チャージ\x00状態": "入力中"}
	done := map[string]string{"チャージ\x00状態": "完了"}
	scr := stepScreen{"チャージ", 1}
	// 手順: 1 起動 2 チャージして断られ、入力中に戻る 3 もう1度チャージして完了 4 完了の画面のまま
	ra := rowsAt{
		at:         []int{-1, 0, 2, -1},
		trace:      append(append([]traceEvent{}, charge...), charge...),
		screens:    []stepScreen{{"", 0}, scr, scr, scr},
		returns:    make([]stepReturn, 4),
		shown:      [][]stepScreen{{scr}, {scr}, {scr}, {scr}},
		valsBefore: []map[string]string{nil, in, in, done},
		valsAfter:  []map[string]string{in, in, done, done},
	}
	_, kept := m.stepInputs(ra)
	if want := []inputKept{{at: 2, field: "チャージする金額の欄", item: "チャージ金額", from: 2}}; !reflect.DeepEqual(kept, want) {
		t.Errorf("戻ったときの文:\n got %+v\nwant %+v", kept, want)
	}
	plain, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄"`, 1))})
	if _, k := plain.stepInputs(ra); k != nil {
		t.Errorf("keep の無い入力欄に、戻ったときの文: %+v", k)
	}
}

func mustParse(t *testing.T, src string) *syntax.File {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	return f
}

// テストデータのデータ項目の表のデータソースの列に、入れる人のあとに、入力欄を添える（「（チャージの画面のチャージする金額の欄）」）。
func TestInputDataSource(t *testing.T) {
	doc := renderScoped(t, strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄"`, 1), "サーバー", (*Model).valueTestsDoc)
	if !strings.Contains(doc, "（チャージの画面のチャージする金額の欄） |") {
		t.Errorf("データソースの列に入力欄が無い:\n%s", doc)
	}
	plain := renderScoped(t, strings.Replace(inputSpec, "%INPUT%", "", 1), "サーバー", (*Model).valueTestsDoc)
	if strings.Contains(plain, "の欄）") {
		t.Errorf("入力欄が無いのに、データソースの列に欄がある:\n%s", plain)
	}
}

// 前の手順の値をつなぐテストデータの表で、列の見出しの手順の番号は、テスト仕様書の番号（入れる行を差し込んだあと）にする。
// 手順の値の列は、その手順の前にその項目を入れる行があれば、入れる行の番号にする。
const inputChainSpec = `actor 会員
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 会員 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    on チャージの画面を開く by 会員 { describe "チャージの画面を開くボタンを押す"; go push チャージ }
  }
  screen チャージ {
    describe "チャージの画面"
    input チャージ金額 "チャージする金額の欄"
    state 状態: 入力中 { describe "会員が金額を入れている" } | 送信中 { describe "アプリがチャージを送っている"; transient; leave to 入力中 } | 完了 { describe "チャージした" }
    on チャージボタンを押す by 会員 {
      when 状態 is 入力中 {
        move 状態: 入力中 to 送信中
        call サーバー.チャージする() {
          when result チャージした { move 状態: 送信中 to 完了 }
          when fail 上限超過 { move 状態: 送信中 to 入力中 }
        }
      }
      when 状態 is 送信中 | 完了 { never "ボタンが無い" }
    }
    on 戻るボタンを押す by 会員 { describe "戻るボタンを押す"; go back }
  }
}
system サーバー as 端末の中 {
  entity 口座 { @note "残高を持つ" }
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 超える }
  entry チャージする command by アプリ {
    describe "チャージする"
    call 確かめる() { when result よい { result チャージした } when fail 超える { fail 上限超過 } }
  }
}
usecase チャージ by 会員 {
  from アプリ.チャージ.チャージボタンを押す
  case サーバー.確かめる is よい { scenario チャージする { e2e } }
  case サーバー.確かめる is 超える { scenario 上限で断る { e2e { setup チャージする } } }
}
values チャージ {
  item チャージ金額: int 1..100 by アプリ { describe "チャージする金額"; example 10; untested under "欄が1から入れさせる"; untested over "欄が100までしか入れさせない" }
  item 残高: int 0..100 of サーバー.口座 { describe "残高"; example 50 }
  item 上限: int 0..100 of environment { describe "残高の上限"; example 100 }
  サーバー.確かめる is よい when 残高 + チャージ金額 <= 上限
  サーバー.確かめる is 超える when 残高 + チャージ金額 > 上限
  after サーバー.チャージする is チャージした { 残高 to 残高 + チャージ金額 }
}
`

func TestInputStepNumsInTestData(t *testing.T) {
	m, _ := Build([]*syntax.File{mustParse(t, inputChainSpec)})
	_, data, _ := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	doc := string(data)
	// テスト仕様書の「上限で断る」は、1「チャージする」を行う、2 戻る、3 開く、4 入れる、5 チャージボタンを押す
	for _, want := range []string{"番号2: 手順1で「チャージする」を行う", "| 手順1: チャージ金額 | 手順1のあと: 残高 | 手順4: チャージ金額 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

func TestStepNums(t *testing.T) {
	// 差し込む前の手順3の前に2行（金額、備考）、手順5の前に1行（金額）
	sn := stepNums{renum: []int{1, 2, 5, 6, 8}, inputs: []inputStep{{before: 3, item: "金額"}, {before: 3, item: "備考"}, {before: 5, item: "金額"}}}
	for _, c := range []struct {
		n, at   int
		item    string
		entered int
	}{{1, 1, "金額", 1}, {3, 5, "金額", 3}, {3, 5, "備考", 4}, {3, 5, "数", 5}, {5, 8, "金額", 7}, {6, 9, "金額", 9}} {
		if got := sn.at(c.n); got != c.at {
			t.Errorf("at(%d) = %d, want %d", c.n, got, c.at)
		}
		if got := sn.enteredAt(c.n, c.item); got != c.entered {
			t.Errorf("enteredAt(%d, %s) = %d, want %d", c.n, c.item, got, c.entered)
		}
	}
	for _, c := range [][2]int{{1, 1}, {3, 3}, {4, 3}, {5, 3}, {8, 5}, {9, 6}} {
		if got := sn.before(c[0]); got != c[1] {
			t.Errorf("before(%d) = %d, want %d", c[0], got, c[1])
		}
	}
	if (stepNums{}).at(4) != 4 || (stepNums{}).before(4) != 4 || (stepNums{}).enteredAt(4, "金額") != 4 {
		t.Error("差し込みが無いのに番号が変わる")
	}
}

// 見る範囲が入力欄を持つ system なら、テストデータに、入力欄に入れる値を、テストケースごとに出す。値は、サーバーが返す結果に
// 合う値（例の値で合わなければ解いた値）。テスト条件の列は、入力欄の値を読む呼び出しの結果。
func TestInputDataInAppScope(t *testing.T) {
	// 上限が定数なら、上限で断るテストケースの値は、例の値（10）では合わないので、解いた値（51）
	src := strings.NewReplacer("チャージ金額 <= 上限", "チャージ金額 <= 50", "チャージ金額 > 上限", "チャージ金額 > 50").Replace(inputRowsSpec)
	doc := renderScoped(t, src, "アプリ", (*Model).valueTestsDoc)
	for _, want := range []string{
		inputDataText,
		"| 番号 | テスト条件 | チャージ金額 |",
		"| 1 | 「チャージした」を返す | 10 |",
		"| 2 | エラー「上限超過」を返す | 51 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	// 入力欄の無い furumospec では、アプリの範囲のテストデータに、この表を出さない
	// 上限が環境の値なら、アプリの範囲では準備しないので、上限で断るテストケースも例の値で合う
	if doc := renderScoped(t, inputRowsSpec, "アプリ", (*Model).valueTestsDoc); !strings.Contains(doc, "| 2 | エラー「上限超過」を返す | 10 |") {
		t.Errorf("上限が環境の値のとき、例の値にならない:\n%s", doc)
	}
	if plain := renderScoped(t, strings.Replace(inputRowsSpec, "    input チャージ金額 \"チャージする金額の欄\"\n", "", 1), "アプリ", (*Model).valueTestsDoc); strings.Contains(plain, inputDataText) {
		t.Errorf("入力欄が無いのに、入れる値の表がある:\n%s", plain)
	}
}

// テスト条件と値が同じテストケースは、番号が続いていなくても1行にまとめ、番号を中黒でつなぐ。行の順は最初の番号の順。
func TestInputDataMergesSameRows(t *testing.T) {
	src := strings.NewReplacer(
		"          when fail 上限超過 { move 状態: 送信中 to 入力中 }",
		"          when fail 上限超過 { move 状態: 送信中 to 入力中 }\n          when fail 記録失敗 { move 状態: 送信中 to 入力中 }",
		"call 確かめる() { when result よい { result チャージした } when fail 超える { fail 上限超過 } }",
		"call 確かめる() { when result よい { call 記録する() { when result 済み { result チャージした } when fail 失敗 { fail 記録失敗 } } } when fail 超える { call 記録する() { when result 済み { fail 上限超過 } when fail 失敗 { result チャージした } } } }",
		"  decision 確かめる()", "  decision 記録する() { describe \"記録する\"; result 済み; fail 失敗 }\n  decision 確かめる()",
		"  case サーバー.確かめる is よい { scenario チャージする { e2e } }\n  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }",
		"  case サーバー.確かめる is よい { case サーバー.記録する is 済み { scenario チャージする } case サーバー.記録する is 失敗 { scenario 記録に失敗する } }\n  case サーバー.確かめる is 超える { case サーバー.記録する is 済み { scenario 上限で断る } case サーバー.記録する is 失敗 { scenario 上限でも通す } }",
	).Replace(inputRowsSpec)
	doc := renderScoped(t, src, "アプリ", (*Model).valueTestsDoc)
	want := "| 番号 | テスト条件 | チャージ金額 |\n|---|---|---|\n| 1・4 | 「チャージした」を返す | 10 |\n| 2 | エラー「記録失敗」を返す | 10 |\n| 3 | エラー「上限超過」を返す | 10 |\n"
	if !strings.Contains(doc, want) {
		t.Errorf("同じ行がまとまらない:\n%s", doc)
	}
}

// 値を入れたのが導いた手順の行なら、テスト条件の列は、その行の呼び出しの結果に、手順の番号を付けたもの。
func TestInputDataDerivedResult(t *testing.T) {
	src := strings.Replace(inputChainSpec, `    on 戻るボタンを押す by 会員 { describe "戻るボタンを押す"; go back }`,
		`    on 戻るボタンを押す by 会員 { describe "戻るボタンを押す"; when 状態 is 完了 { go back } when 状態 is 入力中 | 送信中 { go back } }`, 1) + `
usecase 戻る by 会員 {
  from アプリ.チャージ.戻るボタンを押す
  case 状態 is 完了 { scenario チャージして戻る }
  case 状態 is 入力中 | 送信中 { untested "題材の外" }
}
`
	doc := renderScoped(t, src, "アプリ", (*Model).valueTestsDoc)
	// 手順: 1 起動 2 開く 3 入れる 4 チャージボタン 5 戻る
	if !strings.Contains(doc, "| 1 | 手順4で「チャージした」を返す | 10 |") {
		t.Errorf("導いた手順の行の結果が無い:\n%s", doc)
	}
}

// 値を入れる手順があるテストケースの行は、行が入力欄のデータ項目を読まなくても、その列を「-」にせず例の値にする。
// priority で期限切れが先に決まる行は金額を読まないが、テストする人は手順で金額を入れる。ほかの項目の「-」は変えない。
const enteredUnreadSpec = `actor 利用者
shape 端末 { }
shape 通信 { fail 未到達 not applied }

system サーバー as 通信 {
  decision 判定する() {
    result 有効
    fail 金額不正
    fail 期限切れ
  }

  entry 申し込む command by アプリ {
    call 判定する() {
      when result 有効 { result 受付完了 }
      when fail 金額不正 { fail 金額不正 }
      when fail 期限切れ { fail 期限切れ }
    }
  }
}

system アプリ as 端末 {
  on 起動する by 利用者 { go replace 入力画面 }

  screen 入力画面 {
    input 金額 "金額の欄" keep

    state 送信状態: 入力中 {
      describe "利用者が入力できる"
      show "金額の欄、送信ボタン、閉じるボタンが表示される"
    } | 送信中 {
      describe "アプリが送信している"
      show "送信中と表示される"
      transient
    }

    on 閉じるボタンを押す by 利用者 { go exit }

    on 送信ボタンを押す by 利用者 {
      when 送信状態 is 入力中 {
        move 送信状態: 入力中 to 送信中
        call サーバー.申し込む() {
          when result 受付完了 {
            move 送信状態: 送信中 to 入力中
            show "受付完了と表示される"
          }
          when fail 金額不正 {
            move 送信状態: 送信中 to 入力中
            show "金額が不正と表示される"
          }
          when fail 期限切れ {
            move 送信状態: 送信中 to 入力中
            show "期限切れと表示される"
          }
          when fail 未到達 {
            move 送信状態: 送信中 to 入力中
            show "通信できなかったと表示される"
          }
        }
      }
      when 送信状態 is 送信中 { ignore }
    }
  }
}

values 申込 {
  item 金額: int by 利用者 { example 1000 }
  item 利用日: date of environment { example 2027-01-05 }
  item 締切日: date of environment { example 2027-01-10 }

  サーバー.判定する is 有効 when 金額 > 0 and 利用日 <= 締切日
  サーバー.判定する is 金額不正 when 金額 <= 0
  サーバー.判定する is 期限切れ when 利用日 > 締切日
  priority サーバー.判定する: 期限切れ, 金額不正
}

usecase 申込をする by 利用者 {
  from アプリ.入力画面.送信ボタンを押す {
    case 送信状態 is 入力中 {
      case サーバー.申し込む is 受付完了 {
        scenario 成功する { e2e }
      }
      case サーバー.申し込む is 金額不正 {
        scenario 金額が不正
      }
      case サーバー.申し込む is 期限切れ {
        scenario 期限が切れた { e2e }
      }
      case サーバー.申し込む is 未到達 {
        scenario 通信できない
      }
    }
    case 送信状態 is 送信中 {
      scenario 二重押下する
    }
  }
}

usecase 終了する by 利用者 {
  from アプリ.入力画面.閉じるボタンを押す
  scenario 画面を閉じる
}
`

func TestEnteredInputNotDash(t *testing.T) {
	m := buildSrc(t, enteredUnreadSpec)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"| 3 | 3-a | 利用日が締切日の1日後 | 2027-01-05 | 2027-01-04 | 1000 |",
		"| 3 | 3-b | 利用日が締切日より後。金額が0以下 | 2027-01-05 | 2027-01-04 | 0 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 値を入れる手順があるのにテストデータの行が無いテストケース（入れた値を送る呼び出しの応答を待たずに終了する）に、範囲なしの
// テストデータで、例の値の行を足す。テスト条件の列は空。列の見出しは値を入れる手順の番号。アプリの範囲には足さない（入力欄に
// 入れる値の表が行を出す）。
const enteredNoRowSpec = `actor 利用者
shape 端末 { }
shape 通信 { fail 未到達 not applied }

system サーバー as 通信 {
  decision 判定する() {
    result 有効
    fail 金額不正
    fail 期限切れ
  }
  entry 申し込む command by アプリ {
    call 判定する() {
      when result 有効 { result 受付完了 }
      when fail 金額不正 { fail 金額不正 }
      when fail 期限切れ { fail 期限切れ }
    }
  }
}

system アプリ as 端末 {
  on 起動する by 利用者 { go replace 入力画面 }
  screen 入力画面 {
    input 金額 "金額の欄" keep
    state 送信状態: 入力中 { describe "利用者が入力できる"; show "金額の欄、送信ボタン、閉じるボタンが表示される" }
                  | 送信中 { describe "アプリが送信している"; show "送信中と表示される"; transient }
    on 閉じるボタンを押す by 利用者 {
      when 送信状態 is 入力中 { go exit }
      when 送信状態 is 送信中 { go exit }
    }
    on 送信ボタンを押す by 利用者 {
      when 送信状態 is 入力中 {
        move 送信状態: 入力中 to 送信中
        call サーバー.申し込む() {
          when result 受付完了 { move 送信状態: 送信中 to 入力中; show "受付完了と表示される" }
          when fail 金額不正 { move 送信状態: 送信中 to 入力中; show "金額が不正と表示される" }
          when fail 期限切れ { move 送信状態: 送信中 to 入力中; show "期限切れと表示される" }
          when fail 未到達 { move 送信状態: 送信中 to 入力中; show "通信できなかったと表示される" }
        }
      }
      when 送信状態 is 送信中 { ignore }
    }
  }
}
values 申込 {
  item 金額: int by 利用者 { example 1000 }
  item 利用日: date of environment { example 2027-01-05 }
  item 締切日: date of environment { example 2027-01-10 }
  サーバー.判定する is 有効 when 金額 > 0 and 利用日 <= 締切日
  サーバー.判定する is 金額不正 when 金額 <= 0
  サーバー.判定する is 期限切れ when 利用日 > 締切日
  priority サーバー.判定する: 期限切れ, 金額不正
}
usecase 申込をする by 利用者 {
  from アプリ.入力画面.送信ボタンを押す {
    case 送信状態 is 入力中 {
      case サーバー.申し込む is 受付完了 { scenario 成功する { e2e } }
      case サーバー.申し込む is 金額不正 { scenario 金額が不正 }
      case サーバー.申し込む is 期限切れ { scenario 期限が切れた { e2e } }
      case サーバー.申し込む is 未到達 { scenario 通信できない }
    }
    case 送信状態 is 送信中 { scenario 二重押下する }
  }
}

usecase 終了する by 利用者 {
  from アプリ.入力画面.閉じるボタンを押す {
    case 送信状態 is 入力中 { scenario 画面を閉じる }
    case 送信状態 is 送信中 { scenario 応答を待たず終了する { e2e } }
  }
}
`

func TestEnteredInputWithoutRow(t *testing.T) {
	m := buildSrc(t, enteredNoRowSpec)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	want := "## 2. 終了する"
	if doc := string(data); !strings.Contains(doc, want) || !strings.Contains(doc, "| 番号 | ID | テスト条件 | 手順2: 金額 |\n|---|---|---|---|\n| 2 | 2-a | - | 1000 |\n") {
		t.Errorf("行の無いテストケースに、例の値の行が無い:\n%s", doc)
	}
	if doc := renderScoped(t, enteredNoRowSpec, "アプリ", (*Model).valueTestsDoc); strings.Contains(doc, "手順2: 金額") {
		t.Errorf("アプリの範囲にも足した:\n%s", doc)
	}
}

// 値を入れる手順がユースケースのトリガーの直前にあり、つながない表にその項目の列があれば、行の無いテストケース（通信の失敗で
// entry が処理を始めない）の行は、つながない表にテストケースの順で入れる。テスト条件は空、入力欄の列は例の値、ほかの列は「-」。
func TestEnteredInputWithoutRowInPlainTable(t *testing.T) {
	src := strings.NewReplacer(
		"shape 端末の中 { }", "shape 端末の中 { }\nshape 通信 { fail 未到達 not applied }",
		"system サーバー as 端末の中 {", "system サーバー as 通信 {",
		"          when fail 上限超過 { move 状態: 送信中 to 入力中 }", "          when fail 上限超過 { move 状態: 送信中 to 入力中 }\n          when fail 未到達 { move 状態: 送信中 to 入力中 }",
		"  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }", "  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }\n  case サーバー.チャージする is 未到達 { scenario 届かない { e2e } }",
	).Replace(inputRowsSpec)
	m := buildSrc(t, src)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	if !strings.Contains(doc, "| 3 | 3-a | - | - | 10 |") || strings.Contains(doc, "手順2: チャージ金額") || strings.Contains(doc, "前の手順") {
		t.Errorf("行の無いテストケースの行が、つながない表に入らない:\n%s", doc)
	}
}
