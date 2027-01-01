package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 見本のfurumospecを読み込む。editがあれば、読み込む前に書き換える。
func loadSample(t *testing.T, dir string, edit func(string) string) *Model {
	t.Helper()
	m, _ := Build(loadSampleFiles(t, dir, edit))
	return m
}

// 置き換える前のネットショップの見本。大きい題材として使うテストが読む。見本（samples/shop）の書き直しに左右されないように固定した。
const largeShop = "../../cmd/furumo/testdata/large-shop"

func loadSampleFiles(t *testing.T, dir string, edit func(string) string) []*syntax.File {
	t.Helper()
	root := "../../samples"
	// testdata/ か ../ で始まる名前は、テストの題材（見本が変わっても、題材は変えない）
	if strings.HasPrefix(dir, "testdata/") || dir == largeShop {
		root = "."
	}
	paths, err := filepath.Glob(filepath.Join(root, dir, "*.furumospec"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("見本が読めない: %v", err)
	}
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		if edit != nil {
			src = edit(src)
		}
		f, errs := syntax.Parse(filepath.Base(p), src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	return files
}

func stepsText(lines []stepLine) string {
	var out []string
	for _, l := range lines {
		if l.Note {
			out = append(out, "（"+l.Text+"）")
		} else {
			out = append(out, l.Text)
		}
	}
	return strings.Join(out, " / ")
}

// シナリオのユースケースのトリガーに至る手順が、アプリの起動から導かれることを検証する。
func TestStepsOfSample(t *testing.T) {
	m := loadSample(t, "meeting-room/spec", nil)
	want := map[string]string{
		"社員が会議室を予約する":        "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す",
		"先に予約されていて予約できない":    "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す",
		"通信できずに予約できない":       "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す",
		"送信中に予約ボタンを押す":       "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す / 応答が届く前に、社員が予約ボタンを押す",
		"起動して空きの一覧を見る":       "社員がアプリを起動する",
		"起動したが空きを読み込めない":     "社員がアプリを起動する",
		"読み込み直して空きの一覧を見る":    "社員がアプリを起動する / 社員が一覧を読み込み直す",
		"失敗のあとにもう一度試して予約する":  "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す / （予約のサーバーの「枠を予約する」の呼び出しがエラー「通信エラー」を返す） / 社員が予約ボタンを押す",
		"予約せずに一覧へ戻る":         "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が一覧へ戻る",
		"予約の完了の画面から空きの一覧を開く": "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す / 社員が一覧を開く",
	}
	seen := 0
	for _, sq := range m.seqs {
		lines, ok := m.stepsOf(sq)
		if !ok {
			t.Errorf("scenario「%s」の手順が導けない", sq.scen.Name)
			continue
		}
		seen++
		if got := stepsText(lines); got != want[sq.scen.Name] {
			t.Errorf("scenario「%s」の手順=\n%s\nwant\n%s", sq.scen.Name, got, want[sq.scen.Name])
		}
	}
	if seen != len(want) {
		t.Errorf("手順を導いたscenario= %d個, want %d個", seen, len(want))
	}
}

// 始まりの状態が、失敗のあとにしか無いときは、失敗を起こす行が手順に入ることを検証する。
func TestStepsThroughFailure(t *testing.T) {
	m := loadSample(t, "meeting-room/spec", nil)
	for _, sq := range m.seqs {
		if sq.scen.Name != "失敗のあとにもう一度試して予約する" {
			continue
		}
		lines, ok := m.stepsOf(sq)
		want := "社員がアプリを起動する / 社員が空いている枠を選ぶ / 社員が予約ボタンを押す / （予約のサーバーの「枠を予約する」の呼び出しがエラー「通信エラー」を返す） / 社員が予約ボタンを押す"
		if got := stepsText(lines); !ok || got != want {
			t.Errorf("手順=\n%s\nwant\n%s", got, want)
		}
		return
	}
	t.Errorf("scenarioが無い")
}

// usecaseのfromに、画面を表示させるアクターの操作を書くと、表示した画面が自分で始める処理まで、経路が続くことを検証する。
func TestFromActorContinuesIntoDo(t *testing.T) {
	m := loadSample(t, "meeting-room/spec", func(s string) string {
		i := strings.Index(s, "usecase 会議室の空きを見る")
		if i < 0 {
			return s
		}
		return s[:i] + `usecase 会議室の空きを見る by 社員 {
  from アプリ.起動する {
    case 予約サーバー.空きを調べる is 取得完了 { scenario 起動して空きの一覧を見る }
    case 予約サーバー.空きを調べる is 通信エラー | 結果不明 { scenario 起動したが空きを読み込めない }
  }
  from アプリ.空きの一覧.読み込み直す {
    case 読み込み状態 is 読み込み済み | 読み込み失敗 {
      case 予約サーバー.空きを調べる is 取得完了 { scenario 読み込み直して空きの一覧を見る }
      case 予約サーバー.空きを調べる is 通信エラー | 結果不明 { untested "起動したときと同じ処理を通る" }
    }
    case 読み込み状態 is 読み込み前 | 読み込み中 { untested "読み込みの途中では、何も起きない" }
  }
}
`
	})
	want := map[string]string{
		"起動して空きの一覧を見る":    "社員がアプリを起動する",
		"起動したが空きを読み込めない":  "社員がアプリを起動する",
		"読み込み直して空きの一覧を見る": "社員がアプリを起動する / 社員が一覧を読み込み直す",
	}
	seen := 0
	for _, sq := range m.seqs {
		if want[sq.scen.Name] == "" {
			continue
		}
		seen++
		// 経路に、サーバーの呼び出しが入っている。操作のあとの、画面が自分で始める処理まで、続いている。
		called := false
		for _, ev := range sq.path.trace {
			called = called || ev.kind == "call" && ev.to == "予約サーバー"
		}
		if !called {
			t.Errorf("scenario「%s」の経路に、サーバーの呼び出しが無い", sq.scen.Name)
		}
		lines, ok := m.stepsOf(sq)
		if got := stepsText(lines); !ok || got != want[sq.scen.Name] {
			t.Errorf("scenario「%s」の手順=\n%s\nwant\n%s", sq.scen.Name, got, want[sq.scen.Name])
		}
	}
	if seen != len(want) {
		t.Errorf("scenario= %d個, want %d個", seen, len(want))
	}
}

// 画面へ至る操作が無いと、手順を導けない。checkが、そのシナリオを警告する。
func TestCheckReportsUnderivableSteps(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system A as 端末の中 {
  screen S {
    state 表示: 初め | 済み { show "済んだと表示される" }
    on 押す by 利用者 {
      when 表示 is 済み { ignore }
      when 表示 is 初め { move 表示: 初め to 済み }
    }
  }
}
usecase U by 利用者 {
  from A.S.押す
  case 表示 is 初め { scenario 押して済ませる }
  case 表示 is 済み { untested "何も起きない" }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || d.Note && strings.Contains(d.Msg, `the steps from launching the app to scenario "押して済ませる" could not be derived`)
	}
	if !found {
		t.Errorf("手順を導けないシナリオの指摘が無い: %v", diags)
	}
}

// whenの値の一部だけを書いたcaseで、経路が値ごとに分かれることを検証する。
// 始まりの状態が違えば、手順が違う。別のscenarioにできる。
func TestCaseSplitsWhenValues(t *testing.T) {
	// 会議室の見本は、「確認中 | 失敗」のwhenを、「確認中」のcaseと「失敗」のcaseに分けて書いている。
	m := loadSample(t, "meeting-room/spec", nil)
	want := map[string]int{"失敗のあとにもう一度試して予約する": 4, "社員が会議室を予約する": 3}
	for _, sq := range m.seqs {
		n, ok := want[sq.scen.Name]
		if !ok {
			continue
		}
		delete(want, sq.scen.Name)
		lines, _ := m.stepsOf(sq)
		acts := 0
		for _, l := range lines {
			if !l.Note {
				acts++
			}
		}
		if acts != n {
			t.Errorf("scenario「%s」の操作= %d個, want %d個: %s", sq.scen.Name, acts, n, stepsText(lines))
		}
	}
	if len(want) > 0 {
		t.Errorf("経路の無いscenarioがある: %v", want)
	}
}

// setupとmeanwhileで指したscenarioが、手順の行になり、それが作る条件が、事前条件から消えることを検証する。
func TestPriorScenarios(t *testing.T) {
	m := loadSample(t, "testdata/meeting-room-change", nil)
	var doc string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			doc = string(data)
		}
	}
	for _, want := range []string{
		// meanwhileは、ユースケースのトリガーの直前。「枠が予約されている」は、事前条件に出ない。
		"|  |  |  | 3. ほかの社員が「社員が会議室を予約する」を行う |  |  |\n|  |  |  | 4. 予約ボタンを押す |",
		// setupは、手順の最初。指したscenarioが始める前に要るもの（枠が空いている）は、このテストケースでも準備する。
		// E2Eテストでは、指したscenarioが終わった画面（自分の予約の一覧）から、手順を続ける。起動からやり直さない。
		"| 1 | 社員が予約を取り消す | 枠が空いている | 1. 「社員が会議室を予約する」を行う |  |  |\n|  |  |  | 2. 取り消すボタンを押す |",
		// meanwhileで指したscenarioが要るものも、手順の1行目に書く。
		"| 2 | 先に予約されていて予約できない | 枠が空いている | 1. アプリを起動する |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, doc)
		}
	}
	// 検査。指したscenarioが無い、meanwhileにbyが無い、事前条件を作らない。
	for _, c := range []struct{ name, from, to, want string }{
		{"scenarioが無い", "meanwhile 社員が会議室を予約する by other 社員", "meanwhile 無いシナリオ by other 社員", "no such scenario"},
		{"meanwhileにbyが無い", "meanwhile 社員が会議室を予約する by other 社員", "meanwhile 社員が会議室を予約する", "has no by"},
		// 指しているscenarioを、usecaseの名前を付けて書く。
		{"事前条件を作らない", "meanwhile 社員が会議室を予約する by other 社員", "meanwhile 送信中に予約ボタンを押す by other 社員",
			`meanwhile "会議室を予約する.送信中に予約ボタンを押す" does not produce any state that scenario "会議室を予約する.先に予約されていて予約できない" requires`},
		// 名前だけで書いて、同じ名前のscenarioが別のusecaseにもあると、どれを指すのかが決まらない。
		{"名前が2つある", "scenario 起動して空きの一覧を見る", "scenario 社員が会議室を予約する",
			`more than one scenario has this name: 会議室を予約する.社員が会議室を予約する, 会議室の空きを見る.社員が会議室を予約する. write it as "usecase.scenario"`},
		{"usecaseの名前を付けて、別のusecaseを指す", "meanwhile 社員が会議室を予約する by other 社員", "meanwhile 会議室の空きを見る.起動して空きの一覧を見る by other 社員",
			`meanwhile "会議室の空きを見る.起動して空きの一覧を見る" does not produce any state`},
		{"usecaseの名前を付けて、無いscenarioを指す", "meanwhile 社員が会議室を予約する by other 社員", "meanwhile 会議室の空きを見る.社員が会議室を予約する by other 社員",
			`meanwhile "会議室の空きを見る.社員が会議室を予約する": no such scenario`},
	} {
		files := loadSampleFiles(t, "testdata/meeting-room-change", func(s string) string { return strings.Replace(s, c.from, c.to, 1) })
		_, diags := Build(files)
		found := false
		for _, d := range diags {
			found = found || !d.Note && strings.Contains(d.Msg, c.want)
		}
		if !found {
			t.Errorf("%s: %q を含むエラーが無い: %v", c.name, c.want, diags)
		}
	}
}

// 同じ名前のscenarioが別のusecaseにあっても、usecaseの名前を付けて書けば、一意に指せる。手順の行は、scenarioの名前だけ。
func TestPriorQualified(t *testing.T) {
	files := loadSampleFiles(t, "meeting-room/change/spec", func(s string) string {
		s = strings.Replace(s, "scenario 起動して空きの一覧を見る", "scenario 社員が会議室を予約する", 1)
		s = strings.Replace(s, "meanwhile 社員が会議室を予約する by", "meanwhile 会議室を予約する.社員が会議室を予約する by", 1)
		return strings.Replace(s, "setup 社員が会議室を予約する", "setup 会議室を予約する.社員が会議室を予約する", 1)
	})
	m, diags := Build(files)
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
	for _, want := range []string{"3. ほかの社員が「社員が会議室を予約する」を行う", "1. 「社員が会議室を予約する」を行う"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, doc)
		}
	}
}

// ユースケースのトリガーが、1つの値でだけ受け付け、ほかの値をneverで外しているときは、usecaseに画面のstateのcaseが無くても、
// 手順に、その値を作る操作と、失敗を起こす行が入ることを検証する。caseを兄弟に並べた形でも、同じ手順になる。
func TestStepsFollowTriggerValues(t *testing.T) {
	spec := `actor 利用者
shape ネットワーク越し {
  fail 通信できない
}
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 送る query {
    result 送れた
  }
}
system アプリ as 端末の中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 送信 }
  screen 送信 {
    state 表示: 入力中 { show "送るボタンが表示される" }
              | 送信中 { show "送信中と表示される" }
              | 失敗   { show "送れなかったことと、もう1度試すボタンが表示される" }
    on 送る by 利用者 {
      when 表示 is 入力中 { call 送信する() }
      when 表示 is 送信中 | 失敗 { ignore }
    }
    on もう1度試す by 利用者 {
      when 表示 is 失敗 { call 送信する() }
      when 表示 is 入力中 | 送信中 { never "もう1度試すボタンは、送れなかったときだけ表示される" }
    }
    process 送信する() {
      move 表示: 入力中 | 失敗 to 送信中
      call サーバー.送る() {
        when result 送れた { move 表示: 送信中 to 入力中 }
        when fail 通信できない { move 表示: 送信中 to 失敗 }
      }
    }
  }
}
`
	want := "利用者が起動する / 利用者が送る / （サーバーの「送る」の呼び出しがエラー「通信できない」を返す） / 利用者がもう1度試す"
	for _, c := range []struct{ name, usecase string }{
		{"caseを書かない", `usecase U by 利用者 {
  from アプリ.送信.もう1度試す
  case サーバー.送る is 送れた { scenario もう1度試して送る }
  case サーバー.送る is 通信できない { untested "送るときと同じ" }
}`},
		{"caseを兄弟に並べる", `usecase U by 利用者 {
  from アプリ.送信.もう1度試す
  case 表示 is 失敗 { }
  case サーバー.送る is 送れた { scenario もう1度試して送る }
  case サーバー.送る is 通信できない { untested "送るときと同じ" }
}`},
		{"caseを入れ子にする", `usecase U by 利用者 {
  from アプリ.送信.もう1度試す
  case 表示 is 失敗 {
    case サーバー.送る is 送れた { scenario もう1度試して送る }
    case サーバー.送る is 通信できない { untested "送るときと同じ" }
  }
}`},
	} {
		f, errs := syntax.Parse("a.furumospec", spec+c.usecase)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", c.name, errs[0])
		}
		m, _ := Build([]*syntax.File{f})
		found := false
		for _, sq := range m.seqs {
			if sq.scen.Name != "もう1度試して送る" {
				continue
			}
			found = true
			lines, ok := m.stepsOf(sq)
			if got := stepsText(lines); !ok || got != want {
				t.Errorf("%s: 手順=\n%s\nwant\n%s", c.name, got, want)
			}
		}
		if !found {
			t.Errorf("%s: scenarioが無い", c.name)
		}
	}
}

// go backの期待結果に、戻る先の画面の名前が出ることを検証する。ユースケースのトリガーと、トリガーより前の手順の両方。
// シーケンス図の矢印も、同じ文になる。
func TestBackNamesScreen(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: 一覧 { show "一覧が表示される" }
    on 詳しく見る by 利用者 { go push 詳細 }
    on 並べ替える by 利用者 { show "並べ替えた一覧が表示される" }
  }
  screen 詳細 {
    describe "詳細の画面"
    state 表示: 詳細 { show "詳細が表示される" }
    on 戻る by 利用者 { go back }
    on 寄り道する by 利用者 {
      go push 一覧
      go back
    }
  }
}
usecase 見る by 利用者 {
  from アプリ.詳細.戻る { scenario 詳細から一覧へ戻る }
  from アプリ.詳細.寄り道する { scenario 一覧へ寄り道して戻る }
  from アプリ.一覧.並べ替える { scenario 一覧を並べ替える }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	docs := map[string]string{}
	for _, d := range m.Views() {
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		docs[d.ID] = string(data)
	}
	for _, want := range []string{
		"|  |  |  | 2. 詳しく見る | 1. 詳細の画面へ遷移する<br>2. 詳細が表示される |  |\n|  |  |  | 3. 戻る | 一覧の画面へ戻る |",
	} {
		if !strings.Contains(docs["scenario-tests"], want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, docs["scenario-tests"])
		}
	}
	if !strings.Contains(docs["sequences"], "3. 利用者が戻る\n4. 一覧の画面へ戻る") || !strings.Contains(docs["sequences"], "一覧が表示される\n6. 前の画面へ戻る") {
		t.Errorf("シーケンス図の戻る先が、画面の名前になっていない:\n%s", docs["sequences"])
	}
	// ユースケースのトリガーの中で、別の画面へ遷移したあとのgo backは、重なりが変わっているので、書き直さない。
	if !strings.Contains(docs["scenario-tests"], "| 1. 一覧の画面へ遷移する<br>2. 一覧が表示される<br>3. 前の画面へ戻る |") {
		t.Errorf("遷移のあとのgo backが、書き直されている:\n%s", docs["scenario-tests"])
	}
	// 遷移の一覧は、遷移先を追わないので、変えない。
	if !strings.Contains(docs["navigation"], "前の画面へ") {
		t.Errorf("遷移の一覧の「前の画面へ」が消えた:\n%s", docs["navigation"])
	}
}

// screenの直下のshowは、そのscreenが表示されているあいだ見えるもの。goで遷移した時点と、入れ子のscreenが表示された時点で、期待結果に出る。
// 順番は、遷移の文、screenの直下のshow、stateの初期値のshow。
// driftでは、直下にshowがあるscreenが、必須の項目になる。
func TestScreenShow(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    show "見出しが表示される"
    state タブ: 新着 { show "新着が表示される" }
              | 設定 { screen 設定 }
    on 設定を開く by 利用者 {
      when タブ is 新着 { move タブ: 新着 to 設定 }
      when タブ is 設定 { ignore }
    }
    on 完了へ by 利用者 { go push 完了 }
    on ホームへ by 利用者 { go push ホーム }
  }
  screen ホーム {
    describe "ホームの画面"
    show "下部のナビゲーションが表示される"
    state ページ: おすすめ { screen おすすめ }
                | 検索 { show "検索欄が表示される" }
    on 検索を選ぶ by 利用者 {
      when ページ is おすすめ { move ページ: おすすめ to 検索 }
      when ページ is 検索 { ignore }
    }
  }
  screen おすすめ {
    show "おすすめのレシピが表示される"
  }
  screen 設定 {
    describe "設定"
    show "設定の項目が表示される"
    state 編集: 閉じている { show "編集のボタンが表示される" }
  }
  screen 完了 {
    describe "完了の画面"
    show "完了したと表示される"
    on 閉じる by 利用者 { go exit }
  }
}
usecase 見る by 利用者 {
  from アプリ.一覧.設定を開く {
    case タブ is 新着 { scenario 設定を開く }
    case タブ is 設定 { untested "何も起きない" }
  }
  from アプリ.完了.閉じる { scenario 完了の画面を閉じる }
  from アプリ.ホーム.検索を選ぶ {
    case ページ is おすすめ { scenario 検索を選ぶ }
    case ページ is 検索 { untested "何も起きない" }
  }
}`
	files := func(text string) []*syntax.File {
		f, errs := syntax.Parse("a.furumospec", text)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		return []*syntax.File{f}
	}
	m, diags := Build(files(src))
	for _, d := range diags {
		if !d.Note {
			t.Errorf("検査のエラー: %v", d)
		}
		if strings.Contains(d.Msg, `"完了"`) {
			t.Errorf("完了の画面について指摘がある: %v", d)
		}
	}
	docs := map[string]string{}
	for _, d := range m.Views() {
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		docs[d.ID] = string(data)
	}
	for _, want := range []string{
		// ユースケースのトリガーより前の手順。goで遷移した時点で、遷移の文、直下のshow、stateの初期値のshowの順に見える。
		"| 1 | 完了の画面を閉じる |  | 1. 起動する | 1. 一覧の画面へ遷移する<br>2. 見出しが表示される<br>3. 新着が表示される |  |\n|  |  |  | 2. 完了へ | 1. 完了の画面へ遷移する<br>2. 完了したと表示される |  |",
		// 初期値に入れ子のscreenを持つscreenへ遷移した。入れ子のscreenの直下のshowも、1回だけ続く。
		"|  |  |  | 2. ホームへ | 1. ホームの画面へ遷移する<br>2. 下部のナビゲーションが表示される<br>3. おすすめのレシピが表示される |  |",
		// 入れ子のscreenが表示された時点。表示の文、直下のshow、stateの初期値のshowの順。
		"| 2. 設定を開く | 1. 設定を表示する<br>2. 設定の項目が表示される<br>3. 編集のボタンが表示される |",
	} {
		if !strings.Contains(docs["scenario-tests"], want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, docs["scenario-tests"])
		}
	}
	if !strings.Contains(docs["sequences"], "設定を表示する\n") || !strings.Contains(docs["sequences"], "設定の項目が表示される\n") {
		t.Errorf("シーケンス図に、直下のshowが無い:\n%s", docs["sequences"])
	}
	hashes := func(text string) map[string]DriftItem {
		out := map[string]DriftItem{}
		for _, it := range BuildForDrift(files(text)).DriftItems() {
			out[it.Name] = it
		}
		return out
	}
	base := hashes(src)
	if it, ok := base["アプリ.完了"]; !ok || !it.Required {
		t.Fatalf("直下にshowがある画面が、必須の項目になっていない: %v", it)
	}
	if _, ok := base["アプリ.一覧"]; !ok {
		t.Errorf("stateを持つ画面の、直下のshowが項目になっていない")
	}
	got := hashes(strings.Replace(src, `show "完了したと表示される"`, `show "支払いが完了したと表示される"`, 1))
	if got["アプリ.完了"].Hash == base["アプリ.完了"].Hash {
		t.Errorf("直下のshowを変えて、画面の項目のハッシュが変わらない")
	}
	if got["見る.完了の画面を閉じる"].Hash == base["見る.完了の画面を閉じる"].Hash {
		t.Errorf("直下のshowを変えて、その表示を手順で見るscenarioのハッシュが変わらない")
	}
	if got["アプリ.完了.閉じる"].Hash != base["アプリ.完了.閉じる"].Hash {
		t.Errorf("直下のshowを変えて、トリガーのハッシュが変わった")
	}
}

// シーケンス図では、直前に見せた表示と同じ文の表示を、もう1度描かない。あいだに、画面が自分で始める処理の矢印や、呼び出しが挟まっていても同じ。
// トリガーの中のshow（その時点で1回だけ見せるもの）と、「表示は変わらない」は、同じ文でも毎回描く。
func TestSequenceSkipsRepeatedShow(t *testing.T) {
	src := `actor 利用者
shape ネットワーク越し { fail 通信できない }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 読む query { result 読めた }
}
system アプリ as 端末の中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 読み込み: まだ       { show "読み込み中と表示される" }
                  | 読み込み中 { show "読み込み中と表示される" }
                  | 済み       { show "一覧が表示される" }
                  | 失敗       { show "読み込めなかったと表示される" }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 通信できない { move 読み込み: 読み込み中 to 失敗 }
      }
    }
    on 知らせる by 利用者 {
      show "お知らせが表示される"
      show "お知らせが表示される"
    }
  }
}
usecase 見る by 利用者 {
  from アプリ.起動する {
    case サーバー.読む is 読めた { scenario 一覧を見る }
    case サーバー.読む is 通信できない { untested "読み込めない" }
  }
  from アプリ.一覧.知らせる { scenario お知らせを見る }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	seq := ""
	for _, d := range m.Views() {
		if d.ID == "sequences" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			seq = string(data)
		}
	}
	if n := strings.Count(seq, "読み込み中と表示される"); n != 1 {
		t.Errorf("「読み込み中と表示される」が%d回ある。want 1:\n%s", n, seq)
	}
	if n := strings.Count(seq, "お知らせが表示される"); n != 2 {
		t.Errorf("トリガーの中のshowが%d回ある。want 2:\n%s", n, seq)
	}
}

// go replace は、いまの画面を無くしてから積む。go back は、無くした画面ではなく、その下の画面へ戻る。
func TestReplaceBack(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace トップ }
  screen トップ {
    describe "トップの画面"
    show "トップ"
    on 一覧へ by 利用者 { go push 一覧 }
  }
  screen 一覧 {
    describe "一覧の画面"
    show "一覧"
    on 詳しく見る by 利用者 { go replace 詳細 }
  }
  screen 詳細 {
    describe "詳細の画面"
    show "詳細"
    on 戻る by 利用者 { go back }
  }
}
usecase 見る by 利用者 {
  from アプリ.詳細.戻る { scenario 詳細から戻る }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	for _, d := range m.Views() {
		if d.ID != "scenario-tests" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if !strings.Contains(string(data), "| 4. 戻る | トップの画面へ戻る |") {
			t.Errorf("go replace で無くした画面の下へ戻っていない:\n%s", data)
		}
	}
}

// 起動から探す手順の探索を、上限で打ち切ったときは、探し尽くして見つからなかったときと違う文で警告する。
// 上限を小さくして、打ち切らせる。上限を戻せば、同じ題材で手順を導ける。
func TestCheckReportsCappedStepSearch(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace S }
  screen S {
    state 段: 一 { show "一" } | 二 { show "二" } | 三 { show "三" } | 四 { show "四" } | 五 { show "五" }
    on 進む by 利用者 {
      when 段 is 一 { move 段: 一 to 二 }
      when 段 is 二 { move 段: 二 to 三 }
      when 段 is 三 { move 段: 三 to 四 }
      when 段 is 四 { move 段: 四 to 五 }
      when 段 is 五 { ignore }
    }
    on 確かめる by 利用者 {
      when 段 is 一 | 二 | 三 | 四 { ignore }
      when 段 is 五 { show "終わり" }
    }
  }
}
usecase U by 利用者 {
  from A.S.確かめる
  case 段 is 五 { scenario 終わりを確かめる }
  case 段 is 一 | 二 | 三 | 四 { untested "何も起きない" }
}`
	build := func() []*syntax.Error {
		f, errs := syntax.Parse("a.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		return diags
	}
	underived := func(diags []*syntax.Error) string {
		for _, d := range diags {
			if d.Note && strings.Contains(d.Msg, `scenario "終わりを確かめる" could not be derived`) {
				return d.Msg
			}
		}
		return ""
	}
	if msg := underived(build()); msg != "" {
		t.Fatalf("上限が大きければ導けるはず: %s", msg)
	}
	saved := maxStepPopsLogged
	maxStepPopsLogged = 3
	defer func() { maxStepPopsLogged = saved }()
	msg := underived(build())
	if !strings.Contains(msg, "could not be derived within the search limit") || !strings.Contains(msg, "stopped after 3 states, so such steps may still exist") {
		t.Errorf("打ち切ったことが分かる文でない: %q", msg)
	}
}

// E2Eテストのテストケースの手順の探索を、上限で打ち切ったときは、シナリオごとに、載せていないテストケースの数を警告する。
// ネットショップの見本では、探す前に実行不可能と分かるもの（e2ecannot.go）のほかは、どれも上限の中で見つかるので、
// 上限を小さくして打ち切らせる。
func TestCheckReportsCappedE2ESearch(t *testing.T) {
	saved := maxStepPops
	maxStepPops = 3
	defer func() { maxStepPops = saved }()
	_, diags := Build(loadSampleFiles(t, largeShop, nil))
	found := false
	for _, d := range diags {
		found = found || d.Note && strings.Contains(d.Msg, "are left out of the e2e test spec because the search for their steps stopped after 3 states")
	}
	if !found {
		t.Errorf("打ち切ったテストケースの指摘が無い")
	}
}
