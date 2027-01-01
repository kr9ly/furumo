package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// E2Eテストの題材。注文の画面は、開くとサーバーから注文を読み込み、支払いを待っている注文にだけ、取り消すボタンを出す。
const e2eSrc = `actor 利用者
shape 中 { }
shape 外 { fail 通信できない not applied }
system サーバー as 外 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 支払い待ち { describe "支払いを待っている注文" } | 取り消し済み { describe "取り消された注文" } }
  entry 読む query by アプリ {
    given 注文: 注文 "開いた注文"
    when 注文.状況 is 支払い待ち { result 待ちだった }
    when 注文.状況 is 取り消し済み { result 取り消されていた }
  }
  entry 取り消す command by アプリ {
    given 注文: 注文 "取り消す注文"
    when 注文.状況 is 支払い待ち {
      move 注文.状況: 支払い待ち to 取り消し済み
      result 取り消した
    }
    when 注文.状況 is 取り消し済み { result 取り消してあった }
  }
}
system アプリ as 中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 注文 }
  screen 注文 {
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される" } | 待ち { show "取り消すボタンが表示される" } | 済み { show "取り消されたと表示される" } | 取り消し中 { show "取り消している途中と表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 待ちだった { move 表示: 読み込み中 to 待ち }
        when result 取り消されていた { move 表示: 読み込み中 to 済み }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 取り消すを押す by 利用者 {
      describe "取り消すボタンを押す"
      when 表示 is まだ | 読み込み中 | 済み | 取り消し中 | 失敗 { ignore }
      when 表示 is 待ち {
        move 表示: 待ち to 取り消し中
        call サーバー.取り消す() {
          when result 取り消した { move 表示: 取り消し中 to 済み }
          when result 取り消してあった { move 表示: 取り消し中 to 済み }
          when fail 通信できない { move 表示: 取り消し中 to 失敗 }
        }
      }
    }
  }
}
usecase 見る by 利用者 {
  from アプリ.起動する
  case サーバー.読む is 待ちだった { scenario 待っている注文を見る }
  case サーバー.読む is 取り消されていた { scenario 取り消された注文を見る }
  case サーバー.読む is 通信できない { scenario 読み込めない }
}
usecase 取り消す by 利用者 {
  from アプリ.注文.取り消すを押す
  case 表示 is 待ち {
    case サーバー.取り消す is 取り消した | 取り消してあった { scenario 注文を取り消す MARK }
    case サーバー.取り消す is 通信できない { scenario 通信できずに取り消せない }
  }
  case 表示 is まだ | 読み込み中 | 済み | 取り消し中 | 失敗 { untested "押しても何も起きない" }
}`

func buildE2E(t *testing.T, src string) *Model {
	t.Helper()
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("検査のエラー: %v", d)
		}
	}
	return m
}

func testsText(t *testing.T, m *Model) string {
	t.Helper()
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			return string(data)
		}
	}
	return ""
}

// `e2e`の指定が1つも無ければ、E2Eテストの仕様書は、冒頭の文のあとに、選ばれていないことだけを書く。範囲を渡せば、全部が載る。
func TestE2ENoMark(t *testing.T) {
	m := buildE2E(t, strings.Replace(e2eSrc, " MARK", "", 1))
	doc := testsText(t, m)
	if !strings.Contains(doc, "。\n\n"+noE2EText+"\n") || strings.Contains(doc, "目次") || strings.Contains(doc, "| 番号 |") {
		t.Errorf("印が無いときのE2Eテストの仕様書が違う:\n%s", doc)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if doc := testsText(t, m); !strings.Contains(doc, "注文を取り消す") || !strings.Contains(doc, "待っている注文を見る") {
		t.Errorf("アプリの側のテスト仕様書に、印の無いシナリオが無い:\n%s", doc)
	}
	r := (&Model{}).E2E()
	if r != nil {
		t.Errorf("シナリオが無いのに報告がある")
	}
	m.SetScope(nil)
	r = m.E2E()
	if r == nil || len(r.Marked) != 0 || r.Total != 2 {
		t.Fatalf("印が無いときの報告が違う: %+v", r)
	}
}

// E2Eテストでは、手順の中の読み込みの結果を、テストケースのサーバーのデータから決める。
// 取り消された注文では、取り消すボタンが出ないので、「取り消してあった」の経路は、E2Eテストのテストケースにならない。
// アプリのテストでは、サーバーの結果を準備するので、両方の経路が載る。
func TestE2EStepsFollowRecords(t *testing.T) {
	m := buildE2E(t, strings.Replace(e2eSrc, " MARK", " { e2e }", 1))
	doc := testsText(t, m)
	for _, want := range []string{
		// サーバーのデータは、手順の1行目の事前条件。読み込みの結果は、準備するものとして書かない。
		// 起動の行は、読み込むだけの処理を呼ぶので、事後条件は空
		"| 1 | 注文を取り消す | 支払いを待っている注文 | 1. 起動する | 1. 画面「注文」へ遷移する<br>2. 読み込み中と表示される<br>3. 取り消すボタンが表示される |  |\n|  |  |  | 2. 取り消すボタンを押す | 1. 取り消している途中と表示される<br>2. 取り消されたと表示される | 取り消された注文 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がE2Eテストの仕様書に無い:\n%s", want, doc)
		}
	}
	for _, not := range []string{"「待ちだった」を返す", "1-2", "待っている注文を見る", "通信できずに取り消せない"} {
		if strings.Contains(doc, not) {
			t.Errorf("%q がE2Eテストの仕様書にある:\n%s", not, doc)
		}
	}
	m.SetScope([]string{"アプリ"})
	doc = testsText(t, m)
	for _, want := range []string{"「待ちだった」を返す", "「取り消してあった」を返す"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がアプリの側のテスト仕様書に無い:\n%s", want, doc)
		}
	}
}

// coverageの節。`e2e`の指定をしたシナリオがカバーされていない呼び出しと、それをユースケースのトリガーでカバーするシナリオ（失敗を含まないものが先）。
func TestE2EReport(t *testing.T) {
	src := strings.Replace(e2eSrc, " MARK", "", 1)
	src = strings.Replace(src, "scenario 待っている注文を見る", "scenario 待っている注文を見る { e2e }", 1)
	m := buildE2E(t, src)
	r := m.E2E()
	if r == nil {
		t.Fatal("報告が無い")
	}
	if r.Total != 2 || len(r.Marked) != 1 || len(r.Never) != 0 || len(r.Empty) != 0 || len(r.Unpassed) != 1 {
		t.Fatalf("数が違う: %+v", r)
	}
	c := r.Unpassed[0]
	var names []string
	for _, s := range c.Passers {
		names = append(names, s.Name)
	}
	if c.Kind != "call" || c.Text != "サーバー.取り消す" || c.InSteps || strings.Join(names, ", ") != "取り消す.注文を取り消す, 取り消す.通信できずに取り消せない" {
		t.Errorf("通っていない呼び出し = %+v %v", c, names)
	}
}

// `e2e`の指定をしたが、どの経路もE2Eテストとして実行不可能なシナリオは、報告の Empty に入る。
func TestE2EEmpty(t *testing.T) {
	src := strings.Replace(e2eSrc, " MARK", "", 1)
	src = strings.Replace(src, "scenario 通信できずに取り消せない", "scenario 通信できずに取り消せない { e2e }", 1)
	m := buildE2E(t, src)
	r := m.E2E()
	if len(r.Empty) != 0 {
		// 通信できない、はshapeのfail。データでは起こせないが、事前条件に書いて通す。
		t.Errorf("shapeのfailの経路が、E2Eテストとして作れないとされた: %+v", r.Empty)
	}
	src = strings.Replace(e2eSrc, " MARK", "", 1)
	src = strings.Replace(src, "case サーバー.取り消す is 取り消した | 取り消してあった { scenario 注文を取り消す }",
		"case サーバー.取り消す is 取り消した { scenario 注文を取り消す }\n    case サーバー.取り消す is 取り消してあった { scenario 取り消してあった { e2e } }", 1)
	m = buildE2E(t, src)
	r = m.E2E()
	if len(r.Empty) != 1 || r.Empty[0].Name != "取り消す.取り消してあった" {
		t.Errorf("E2Eテストとして作れないシナリオ = %+v", r.Empty)
	}
	if doc := testsText(t, m); strings.Contains(doc, "| 番号 |") {
		t.Errorf("E2Eテストとして作れないシナリオに、テストケースがある:\n%s", doc)
	}
}

// 構文: e2eは、scenarioのブロックに1つまで。
func TestE2ESyntax(t *testing.T) {
	for _, tt := range []struct {
		src string
		ok  bool
	}{
		{"usecase U by 人 { from A.b; scenario S { e2e } }", true},
		{"usecase U by 人 { from A.b; scenario S { e2e; manual \"手で\" } }", true},
		{"usecase U by 人 { from A.b; scenario S { e2e; e2e } }", false},
		{"usecase U by 人 { from A.b; case x is y { e2e } }", false},
	} {
		f, errs := syntax.Parse("a.furumospec", tt.src)
		if (len(errs) == 0) != tt.ok {
			t.Errorf("%s: エラー %v", tt.src, errs)
			continue
		}
		if tt.ok {
			sc := f.Items[0].(*syntax.Usecase).Items[1].(*syntax.Scenario)
			if !sc.E2E {
				t.Errorf("%s: E2Eが立っていない", tt.src)
			}
		}
	}
}

// 外部システムでないsystemから呼ばれるentryをユースケースのトリガーにしたusecaseのscenarioに、e2eを書いたら、エラー。E2Eテストには載らない。
// 外部システムを、範囲に渡したら、エラー。
func TestE2EMarkOnCalledEntry(t *testing.T) {
	src := strings.Replace(e2eSrc, " MARK", "", 1) + `
usecase サーバーで取り消す {
  from サーバー.取り消す
  case 注文.状況 is 支払い待ち { scenario 取り消せる { e2e } }
  case 注文.状況 is 取り消し済み { scenario 取り消してあった }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || !d.Note && strings.Contains(d.Msg, `scenario "取り消せる" is marked e2e, but its usecase starts from entry "サーバー.取り消す", which system "アプリ" calls`)
	}
	if !found {
		t.Errorf("エラーが無い: %v", diags)
	}
	src = "shape 外 { }\nsystem 決済 as 外 { operation 払う query { result 払えた } }\n"
	f, _ = syntax.Parse("b.furumospec", src)
	m, _ = Build([]*syntax.File{f})
	if err := m.SetScope([]string{"決済"}); err == nil || !strings.Contains(err.Error(), `system "決済" has no screen, trigger or entry`) {
		t.Errorf("中身の無いsystemを範囲に渡せた: %v", err)
	}
}

// E2Eテストの仕様書で、E2Eテストとして実行不可能なシナリオを外したあとの番号は、1から続けて振る。untestedは、E2Eテストの目次に並べない。
func TestE2ENumbering(t *testing.T) {
	src := strings.Replace(e2eSrc, "case サーバー.取り消す is 取り消した | 取り消してあった { scenario 注文を取り消す MARK }",
		"case サーバー.取り消す is 取り消した { scenario 注文を取り消す { e2e } }\n    case サーバー.取り消す is 取り消してあった { scenario 取り消してあった { e2e } }", 1)
	src = strings.Replace(src, "scenario 通信できずに取り消せない", "scenario 通信できずに取り消せない { e2e }", 1)
	m := buildE2E(t, src)
	doc := testsText(t, m)
	for _, want := range []string{"  - [1.1. テストケース](#11-テストケース)\n    - [注文を取り消す](#11-テストケース)\n    - [通信できずに取り消せない](#11-テストケース)\n", "| 2 | 通信できずに取り消せない |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "テストしない") || strings.Contains(doc, "取り消してあった") {
		t.Errorf("E2Eテストの仕様書に、untestedか、E2Eテストとして作れないシナリオがある:\n%s", doc)
	}
}

// E2Eテストでは、テストケースをまとめない（2026-12-24）。利用者に見える違いが無くても、事前条件
// （カードで払った注文か、コンビニで払った注文か）が違う経路は、別のテストケースとして載る。呼ぶentryにusecaseがあっても無くても同じ。
func TestE2ENoMerge(t *testing.T) {
	src := strings.Replace(e2eSrc, "entity 注文 { external \"この題材の操作では作らない\"; state 状況:", "entity 注文 { external \"この題材の操作では作らない\"; state 方法: カード { describe \"カードで払った注文\" } | コンビニ { describe \"コンビニで払った注文\" }\n    state 状況:", 1)
	src = strings.Replace(src, `    when 注文.状況 is 支払い待ち {
      move 注文.状況: 支払い待ち to 取り消し済み
      result 取り消した
    }`, `    when 注文.状況 is 支払い待ち {
      when 注文.方法 is カード { move 注文.状況: 支払い待ち to 取り消し済み }
      when 注文.方法 is コンビニ { move 注文.状況: 支払い待ち to 取り消し済み }
      result 取り消した
    }`, 1)
	// 取り消したあとに、注文を読み込み直す。読み込みの呼び出しが、ユースケースのトリガーの経路に入る。
	src = strings.Replace(src, "when result 取り消した { move 表示: 取り消し中 to 済み }", `when result 取り消した {
            move 表示: 取り消し中 to 読み込み中
            call サーバー.読む() {
              when result 待ちだった { move 表示: 読み込み中 to 待ち }
              when result 取り消されていた { move 表示: 読み込み中 to 済み }
              when fail 通信できない { move 表示: 読み込み中 to 失敗 }
            }
          }`, 1)
	src = strings.Replace(src, " MARK", " { e2e }", 1)
	server := `
usecase サーバーで取り消す {
  from サーバー.取り消す
  case 注文.状況 is 支払い待ち {
    case 注文.方法 is カード { scenario カードの注文を取り消す }
    case 注文.方法 is コンビニ { scenario コンビニの注文を取り消す }
  }
  case 注文.状況 is 取り消し済み { scenario 取り消してあった }
}`
	for _, extra := range []string{server, ""} {
		doc := testsText(t, buildE2E(t, src+extra))
		for _, want := range []string{"| 1-1 | 注文を取り消す |", "カードで払った注文", "コンビニで払った注文"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%q が無い。まとめたか:\n%s", want, doc)
			}
		}
	}
}

// goで遷移した画面のstateの初期値が、入れ子の画面（タブ）を表示するとき、その入れ子の画面の、表示した時点で始まるdoまで
// 経路を続ける。usecaseのcaseに、そのdoの中の呼び出しの結果を書ける。
func TestContinueDoIntoInitialNestedScreen(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 外 { fail 通信できない }
system サーバー as 外 {
  entry 読む query by アプリ { result 読めた }
}
system アプリ as 中 { leave { untested "題材" }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    state タブ: 探す { describe "探すのタブ"; show "タブが表示される"; screen 探す } | 他 { describe "他のタブ"; show "他のタブが表示される" }
    on 他へ by 利用者 { describe "他のタブを押す"; move タブ: 探す | 他 to 他 }
  }
  screen 探す {
    describe "探すのタブ"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される" } | 一覧 { show "一覧が表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 最初に読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 一覧 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
}
usecase 起動する by 利用者 {
  from アプリ.起動する
  case サーバー.読む is 読めた { scenario 起動して一覧を見る }
  case サーバー.読む is 通信できない { scenario 起動したが読み込めない }
}`
	m := buildE2E(t, src)
	m.SetScope([]string{"アプリ"})
	doc := testsText(t, m)
	for _, want := range []string{
		"| 1 | 起動して一覧を見る |  | 1. アプリを起動する | 1. ホームの画面へ遷移する<br>2. タブが表示される<br>3. 読み込み中と表示される<br>4. 一覧が表示される | 変わらない |",
		"| 2 | 起動したが読み込めない | サーバーの「読む」の呼び出しがエラー「通信できない」を返す | 1. アプリを起動する |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}
