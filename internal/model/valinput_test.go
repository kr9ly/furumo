package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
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
// 表示に戻った画面の1回に、入れた値の残っている入力欄があれば、その手順の期待結果に足す。経路の記録の無い手順には足さない。
func TestStepInputs(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄"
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
	// 入力欄の無い画面と、入力欄の無いfurumospecでは、何も足さない
	m2, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", "", 1))})
	if s, k := m2.stepInputs(ra); s != nil || k != nil {
		t.Errorf("入力欄が無いのに足した: %v %v", s, k)
	}
}

// 操作のあとも同じ画面にとどまったときは、画面の state が入れたときの値に戻ったときだけ、入れた値が残っている文を返す。
func TestStepInputsSameScreen(t *testing.T) {
	m, _ := Build([]*syntax.File{mustParse(t, strings.Replace(inputSpec, "%INPUT%", `input チャージ金額 "チャージする金額の欄"`, 1))})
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
