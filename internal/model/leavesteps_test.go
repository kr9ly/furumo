package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 別の画面から戻る経路の題材。タブ（入れ子の画面）と、値の中のstateと、どの画面からでも離れるsystemの直下の操作がある。
const leaveTabSpec = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  operation 読む query { result 読めた }
  operation 続きを読む query { result 読めた }
  operation 保存する query { result 保存した }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace ホーム }
  on 通知を開く by 人 { describe "通知を開く"; go push お知らせ }

  screen ホーム {
    describe "ホームの画面"
    state タブ: 一覧のタブ { show "一覧のタブが選ばれている"; screen 一覧 } | 設定のタブ { show "設定のタブが選ばれている"; screen 設定 }
    on 一覧のタブを押す by 人 { describe "一覧のタブを押す"; go 一覧 }
    on 設定のタブを押す by 人 { describe "設定のタブを押す"; go 設定 }
  }

  screen 一覧 {
    describe "一覧のタブ"
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と表示される"; leave to まだ }
              | 済み {
                  show "一覧が表示される"
                  state 続き: 有る { show "続きがある" } | 続きを読み込み中 { show "続きを読み込み中と表示される"; leave to 有る } | 最後まで { show "最後まで表示した" }
                }
              | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 下までスクロールする by 人 {
      describe "下までスクロールする"
      when 表示 is まだ | 読み込み中 | 失敗 { never "一覧が無ければ、スクロールしない" }
      when 表示 is 済み {
        when 続き is 有る {
          move 続き: 有る to 続きを読み込み中
          call サーバー.続きを読む() {
            when result 読めた { move 続き: 続きを読み込み中 to 最後まで }
            when fail 通信できない { move 続き: 続きを読み込み中 to 有る }
          }
        }
        when 続き is 続きを読み込み中 | 最後まで { ignore }
      }
    }
    on 項目を選ぶ by 人 {
      describe "一覧の項目を選ぶ"
      when 表示 is 済み { go push 詳細 }
      when 表示 is まだ | 読み込み中 | 失敗 { never "一覧が無ければ、選べない" }
    }
  }

  screen 設定 {
    describe "設定のタブ"
    state 保存: 入力中 { show "入力欄が表示される" } | 保存中 { show "保存中と表示される"; leave to 入力中 }
    on 保存するを押す by 人 {
      describe "保存するボタンを押す"
      when 保存 is 保存中 { ignore }
      when 保存 is 入力中 {
        move 保存: 入力中 to 保存中
        call サーバー.保存する() {
          when result 保存した { move 保存: 保存中 to 入力中 }
          when fail 通信できない { move 保存: 保存中 to 入力中 }
        }
      }
    }
  }

  screen 詳細 {
    describe "詳細の画面"
    show "詳細が表示される"
    on 戻る by 人 { describe "戻る"; go back }
  }

  screen お知らせ {
    describe "お知らせの画面"
    show "お知らせが表示される"
    on 戻る by 人 { describe "戻る"; go back }
  }
}

`

func leaveTabModel(t *testing.T, usecase string) (*Model, []*syntax.Error) {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", leaveTabSpec+usecase)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	return Build([]*syntax.File{f})
}

// 別の画面から戻る経路の、起動からの手順。応答を待っているあいだに離れる手順、タブを切り替える手順、
// systemの直下の操作で離れる手順、値の中のstateの値で離れる手順を、導ける。
func TestReturnStepsDerived(t *testing.T) {
	m, diags := leaveTabModel(t, `usecase 戻る by 人 {
  from アプリ.お知らせ.戻る {
    case 設定.保存 is 保存中 by アプリ.通知を開く { scenario 保存中に通知を開いて戻る }
  }
  from アプリ.お知らせ.戻る {
    case 一覧.表示 is 読み込み中 by アプリ.通知を開く { scenario 読み込み中に通知を開いて戻る }
  }
  from アプリ.詳細.戻る {
    case 一覧.続き is 続きを読み込み中 { scenario 続きを読み込み中に項目を選んで戻る }
  }
}
`)
	for _, d := range diags {
		if !d.Note || strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("指摘: %v", d)
		}
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 2. 設定のタブを押す |",
		"| 3. 保存するボタンを押す |",
		"| 4. 応答が届く前に、通知を開く | 1. お知らせの画面へ遷移する",
		"| 2. 応答が届く前に、通知を開く | 1. お知らせの画面へ遷移する",
		"| 2. 下までスクロールする |",
		"| 3. 応答が届く前に、一覧の項目を選ぶ | 1. 詳細の画面へ遷移する",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
	// 値の中のstate（続き）で戻ると、外側のstate（表示）は、その値を中に持つ値（済み）のまま。読み込み直さない。
	if !strings.Contains(doc, "| 4. 戻る | 1. ホームの画面へ戻る<br>2. 続きがある | 変わらない |") {
		t.Errorf("続きで戻ったあとに、読み込み直した:\n%s", doc)
	}
	// タブを押しても、画面を積まない。戻る先は、ホーム。
	if strings.Contains(doc, "設定のタブへ戻る") || strings.Contains(doc, "一覧のタブへ戻る") {
		t.Errorf("タブを画面として積んだ:\n%s", doc)
	}
}

// 画面のトリガーで離れられる値は、値ごとに報告する。systemの直下のトリガーでしか離れられない値は、
// そのトリガーごとに1つだけ報告し、どれか1つの値で検証してあれば、ほかの値は報告しない。
func TestLeaveRemindersBySystemTrigger(t *testing.T) {
	texts := func(m *Model) string {
		var out []string
		for _, r := range m.Reminders() {
			out = append(out, r.Text)
		}
		return strings.Join(out, "\n")
	}
	m, _ := leaveTabModel(t, "")
	all := texts(m)
	for _, want := range []string{
		`"続きを読み込み中" of "続き" in screen "一覧" has leave to`,
		`such as "from アプリ.詳細.戻る"`,
		`"アプリ.通知を開く" leaves any screen with go push, but no scenario leaves a screen with it and comes back. one such scenario is enough.`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("%q が催促されない:\n%s", want, all)
		}
	}
	// 「項目を選ぶ」は、読み込み中には離れない。読み込み中と保存中は、通知でしか離れられないので、値ごとには報告しない。
	for _, not := range []string{`"読み込み中" of "表示"`, `"保存中" of "保存"`} {
		if strings.Contains(all, not) {
			t.Errorf("%q を値ごとに催促した:\n%s", not, all)
		}
	}
	if n := strings.Count(all, "leaves any screen"); n != 1 {
		t.Errorf("通知の催促が %d 件:\n%s", n, all)
	}

	m, _ = leaveTabModel(t, `usecase 戻る by 人 {
  from アプリ.お知らせ.戻る {
    case 設定.保存 is 保存中 { scenario 保存中に通知を開いて戻る }
  }
}
`)
	if all := texts(m); strings.Contains(all, "leaves any screen") {
		t.Errorf("通知で離れて戻る経路を書いたのに、催促する:\n%s", all)
	}
}

// cancelの文の経路で、キャンセルする操作の中の分岐（呼び出しの結果）では、テストケースを分けない。失敗の少ない1本にする。
func TestCancelCaseOneBranch(t *testing.T) {
	extra := `on 並べ替えるを押す by 購入者 {
      describe "並べ替えるボタンを押す"
      cancel 下までスクロールする
      call サーバー.商品を読む() {
        when result 読めた { show "並べ替えた" }
        when fail 通信できない { show "並べ替えられない" }
      }
    }`
	uc := strings.Replace(stopUsecase, "case サーバー.続きを読む is cancel {", "case サーバー.続きを読む is cancel by アプリ.商品一覧.並べ替えるを押す {", 1)
	m, errs := stopModel(t, extra, uc)
	for _, e := range errs {
		t.Errorf("エラー: %v", e)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "応答が届く前に、並べ替えるボタンを押す | 1. 並べ替えた<br>2. 続きは無い |") {
		t.Errorf("止める操作の、失敗しない経路が無い:\n%s", doc)
	}
	if strings.Contains(doc, "並べ替えられない") {
		t.Errorf("止める操作の失敗で、テストケースが分かれた:\n%s", doc)
	}
}

// when cancel の中の show は、キャンセルする操作の期待結果に載る。
func TestCancelShow(t *testing.T) {
	src := strings.Replace(stopSpec, "when cancel { move 続き: 続きを読み込み中 to 無し }", `when cancel { move 続き: 続きを読み込み中 to 無し; show "続きの読み込み中の表示が消える" }`, 1)
	f, errs := syntax.Parse("a.furumospec", strings.Replace(src, "%EXTRA", "", 1)+stopUsecase)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラー: %v", d)
		}
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "応答が届く前に、検索するボタンを押す | 1. 検索中と表示される<br>2. 続きは無い<br>3. 続きの読み込み中の表示が消える |") {
		t.Errorf("when cancel の show が、期待結果に無い:\n%s", doc)
	}
}

// 1つの from に、別々の画面の、別の画面から戻る case を並べると、どれか1つの意味で読む。
// 書いていない画面と値の経路は作らず、戻る操作が何もしない経路も、欠落として警告しない。
func TestReturnCasesAreAlternatives(t *testing.T) {
	m, diags := leaveTabModel(t, `usecase 戻る by 人 {
  from アプリ.お知らせ.戻る {
    case 設定.保存 is 保存中 by アプリ.通知を開く { scenario 保存中に通知を開いて戻る }
    case 一覧.表示 is 読み込み中 by アプリ.通知を開く { scenario 読み込み中に通知を開いて戻る }
  }
}
`)
	for _, d := range diags {
		if !d.Note || strings.Contains(d.Msg, "usecase") || strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("指摘: %v", d)
		}
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{"| 保存中に通知を開いて戻る |", "| 読み込み中に通知を開いて戻る |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
}

// 戻ったあとの読み込み直しの結果は、手順の前の行に出た、同じ呼び出しの結果に合わせる。
func TestReturnReloadMatchesPriorSteps(t *testing.T) {
	src := `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  operation 読む query { result 無い; result 有る }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "読み込み中と表示される" }
              | 空 { show "空と表示される"; leave to まだ }
              | 有る { show "一覧が表示される"; leave to まだ }
              | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      call サーバー.読む() {
        when result 無い { move 表示: まだ to 空 }
        when result 有る { move 表示: まだ to 有る }
        when fail 通信できない { move 表示: まだ to 失敗 }
      }
    }
    on 詳細へ by 人 {
      describe "詳細へ進む"
      when 表示 is 有る { go push 詳細 }
      when 表示 is まだ | 空 | 失敗 { ignore }
    }
  }
  screen 詳細 {
    describe "詳細の画面"
    show "詳細が表示される"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.表示 is 有る { scenario 一覧から詳細を開いて戻る }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 3. 戻る | 1. 一覧の画面へ戻る<br>2. 読み込み中と表示される<br>3. 一覧が表示される |") {
		t.Errorf("戻ったあとの読み込み直しが、手順の前の結果（有る）に合わない:\n%s", doc)
	}
}
