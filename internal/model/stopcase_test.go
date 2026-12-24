package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 離れて戻る経路と、cancelの文の経路の題材。%EXTRAに、商品一覧のトリガーを足す。
const stopSpec = `actor 購入者
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  operation 商品を読む query { result 読めた }
  operation 続きを読む query { result 読めた }
}
system アプリ as 端末の中 {
  on 起動する by 購入者 { describe "アプリを起動する"; go replace 商品一覧 }
  on プッシュ通知を開く by 購入者 { describe "プッシュ通知を開く"; go push お知らせ }

  screen 商品一覧 {
    describe "商品の一覧の画面"
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と表示される"; leave to まだ }
              | 一覧 { show "商品の一覧が表示される" }
              | 失敗 { show "読み込めなかったと表示される" }
    state 続き: 無し { show "続きは無い" } | 続きを読み込み中 { show "続きを読み込み中と表示される"; leave to 無し }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.商品を読む() {
        when result 読めた { move 表示: 読み込み中 to 一覧 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 下までスクロールする by 購入者 {
      describe "下までスクロールする"
      when 続き is 続きを読み込み中 { ignore }
      when 続き is 無し {
        move 続き: 無し to 続きを読み込み中
        call サーバー.続きを読む() {
          when result 読めた { move 続き: 続きを読み込み中 to 無し }
          when fail 通信できない { move 続き: 続きを読み込み中 to 無し }
          when cancel { move 続き: 続きを読み込み中 to 無し }
        }
      }
    }
    on 検索するを押す by 購入者 {
      describe "検索するボタンを押す"
      cancel 下までスクロールする
      show "検索中と表示される"
    }
    on カートを開く by 購入者 { describe "カートを開く"; go push カート }
    %EXTRA
  }

  screen カート {
    describe "カートの画面"
    show "カートの中身が表示される"
    on 戻る by 購入者 { describe "戻る"; go back }
  }

  screen お知らせ {
    describe "お知らせの画面"
    show "お知らせが表示される"
    on 戻る by 購入者 { describe "戻る"; go back }
  }
}

`

const stopUsecase = `usecase 商品を探す by 購入者 {
  from アプリ.カート.戻る {
    case 商品一覧.表示 is 読み込み中 { scenario 読み込み中にカートを開いて戻ると読み込み直す }
    case 商品一覧.表示 is 一覧 { scenario カートから商品一覧へ戻る }
  }
  from アプリ.商品一覧.下までスクロールする {
    case 続き is 無し {
      case サーバー.続きを読む is 読めた { scenario 続きを読み込む }
      case サーバー.続きを読む is 通信できない { untested "x" }
      case サーバー.続きを読む is cancel { scenario 続きを読み込み中に検索すると続きを捨てる }
    }
    case 続き is 続きを読み込み中 { untested "x" }
  }
}
`

func stopModel(t *testing.T, extra, usecase string) (*Model, []*syntax.Error) {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", strings.Replace(stopSpec, "%EXTRA", extra, 1)+usecase)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var out []*syntax.Error
	for _, d := range diags {
		if !d.Note {
			out = append(out, d)
		}
	}
	return m, out
}

func renderDoc(m *Model, id string) string {
	for _, d := range m.Views() {
		if d.ID == id {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			return string(data)
		}
	}
	return ""
}

// 戻る操作をfromにし、戻る先の画面の離れたときの値でcaseを分ける。手順に、その値のときに離れる操作が入り、
// 戻ったあとの期待結果に、戻った先の値と、読み込み直した結果が載る。
func TestReturnCaseSteps(t *testing.T) {
	m, errs := stopModel(t, "", stopUsecase)
	for _, e := range errs {
		t.Errorf("エラー: %v", e)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 2. 応答が届く前に、カートを開く | 1. カートの画面へ遷移する<br>2. カートの中身が表示される |  |\n|  |  |  | 3. 戻る | 1. 商品の一覧の画面へ戻る<br>2. 読み込み中と表示される<br>3. 商品の一覧が表示される | 変わらない |",
		"| 2. カートを開く | 1. カートの画面へ遷移する<br>2. カートの中身が表示される |  |\n|  |  |  | 3. 戻る | 1. 商品の一覧の画面へ戻る<br>2. 商品の一覧が表示される | 変わらない |",
		"| 2. 下までスクロールする | 続きを読み込み中と表示される |  |\n|  |  |  | 3. 応答が届く前に、検索するボタンを押す | 1. 検索中と表示される<br>2. 続きは無い | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
	// 戻ったあとの読み込み直しの結果で、テストケースを分けない。
	if strings.Contains(doc, "| 1-2 |") {
		t.Errorf("戻ったあとの分岐で、テストケースが分かれた:\n%s", doc)
	}
	// 「続きを読み込み中」の離れて戻る経路だけは、usecaseに書いていない。
	if rs := m.Reminders(); len(rs) != 1 || !strings.Contains(rs[0].Text, `"続きを読み込み中" of "続き"`) {
		t.Errorf("催促が、続きを読み込み中の1つでない: %v", rs)
	}
	seq := renderDoc(m, "sequences")
	if !strings.Contains(seq, "サーバーの「続きを読む」の呼び出しが止まる") {
		t.Errorf("シーケンス図に、止まったことが無い:\n%s", seq)
	}
}

// scenarioもuntestedも無ければ、coverage が催促する。
func TestStopReminders(t *testing.T) {
	uc := strings.Replace(stopUsecase, "    case 商品一覧.表示 is 読み込み中 { scenario 読み込み中にカートを開いて戻ると読み込み直す }\n", "", 1)
	uc = strings.Replace(uc, "      case サーバー.続きを読む is cancel { scenario 続きを読み込み中に検索すると続きを捨てる }\n", "", 1)
	m, errs := stopModel(t, "", uc)
	for _, e := range errs {
		t.Errorf("エラー: %v", e)
	}
	var texts []string
	for _, r := range m.Reminders() {
		texts = append(texts, r.Text)
	}
	all := strings.Join(texts, "\n")
	for _, want := range []string{
		`"読み込み中" of "表示" in screen "商品一覧" has leave to, but no scenario leaves the screen in that value and comes back. write "case 商品一覧.表示 is 読み込み中" under the from of a go back to it, such as "from アプリ.カート.戻る", or untested with a reason`,
		`"続きを読み込み中" of "続き" in screen "商品一覧" has leave to`,
		`when cancel of call サーバー.続きを読む() is not covered by any scenario. write "case サーバー.続きを読む is cancel" under "from アプリ.商品一覧.下までスクロールする", or untested with a reason`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("%q が催促されない:\n%s", want, all)
		}
	}
}

func TestStopCaseErrors(t *testing.T) {
	cases := []struct{ name, extra, usecase, want string }{
		{"離れる操作が2つ", `on カートのアイコンを押す by 購入者 { go push カート }`, stopUsecase,
			`"case 商品一覧.表示 is 読み込み中" needs "by <trigger>". "カートのアイコンを押す" and "カートを開く" all leave screen "商品一覧" for screen "カート"`},
		{"byで決める", `on カートのアイコンを押す by 購入者 { go push カート }`,
			strings.NewReplacer("case 商品一覧.表示 is 読み込み中 {", "case 商品一覧.表示 is 読み込み中 by アプリ.商品一覧.カートを開く {", "case 商品一覧.表示 is 一覧 {", "case 商品一覧.表示 is 一覧 by アプリ.商品一覧.カートを開く {").Replace(stopUsecase), "needs \"by <trigger>\". \"カートのアイコンを押す\" and \"カートを開く\" all leave screen \"商品一覧\" for screen \"カート\""},
		{"止める操作が2つ", `on 並べ替えるを押す by 購入者 { cancel 下までスクロールする }`, stopUsecase,
			`"case サーバー.続きを読む is cancel" needs "by <trigger>". "並べ替えるを押す" and "検索するを押す" all cancel the call`},
		{"go back の無い from", "", `usecase 見る by 購入者 { from アプリ.商品一覧.カートを開く { case 商品一覧.表示 is 一覧 { scenario x } } }`,
			`"case 商品一覧.表示 is 一覧" is written under "アプリ.商品一覧.カートを開く", which has no go back`},
	}
	for _, c := range cases {
		_, errs := stopModel(t, c.extra, c.usecase)
		var msgs []string
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		all := strings.Join(msgs, "\n")
		if c.name == "byで決める" {
			if strings.Contains(all, c.want) {
				t.Errorf("%s: byを書いたのに、聞かれる:\n%s", c.name, all)
			}
			continue
		}
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない:\n%s", c.name, c.want, all)
		}
	}
}
