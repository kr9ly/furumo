package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 別の画面から戻る経路で、画面を離れるのが、応答を受け取った続きの中（go push を、受け取るブロックに書いた）のもの。
// 離れた操作は、呼び出しをしたトリガー（開く）。手順は、開いて、応答が届いて詳細の画面へ遷移し、戻る。
const leaveInContSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" }
    state 印: 無し { show "印は無し" } | 有り { show "印が有る" }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 { ignore }
      when 表示 is まだ | 済み {
        move 表示: まだ | 済み to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 表示: 読み込み中 | まだ to 済み; go push 詳細 }
          when fail 通信できない { move 表示: 読み込み中 | まだ to まだ }
        }
      }
    }
    on 飾る by 人 { describe "飾る"; when 印 is 無し { move 印: 無し to 有り } when 印 is 有り { ignore } }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.表示 is 済み by アプリ.一覧.開く { scenario 開いて戻る }
  }
}
`

// 画面が自分で始める処理（do）の、応答の続きの中で離れるもの。離れた操作は、その do。
const leaveInDoSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" } | 失敗 { show "失敗" }
    do 読み込む while 表示 is まだ {
      describe "読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み; go push 詳細 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.表示 is 済み by アプリ.一覧.読み込む { scenario 読んで戻る }
  }
}
`

func leaveContDoc(t *testing.T, src string) string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note || strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("指摘: %v", d)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	return renderDoc(m, "scenario-tests")
}

func TestReturnStepsLeaveInContinuation(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"by あり", leaveInContSrc},
		{"by 無し", strings.Replace(leaveInContSrc, " by アプリ.一覧.開く {", " {", 1)},
	} {
		doc := leaveContDoc(t, tc.src)
		for _, want := range []string{
			"| 2. 開く | 1. 読み込み中<br>2. 済み<br>3. 詳細の画面へ遷移する |  |",
			"| 3. 戻る | 1. 一覧の画面へ戻る<br>2. 済み | 変わらない |",
		} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s: %q がテスト仕様書に無い:\n%s", tc.name, want, doc)
			}
		}
		if strings.Contains(doc, "応答が届く前に") {
			t.Errorf("%s: 応答を待たずに離れる手順になった:\n%s", tc.name, doc)
		}
	}
}

func TestReturnStepsLeaveInDo(t *testing.T) {
	doc := leaveContDoc(t, leaveInDoSrc)
	if want := "| 1. アプリを起動する | 1. 一覧の画面へ遷移する<br>2. まだ<br>3. 読み込み中<br>4. 済み<br>5. 詳細の画面へ遷移する |  |\n|  |  |  | 2. 戻る | 1. 一覧の画面へ戻る<br>2. 済み | 変わらない |"; !strings.Contains(doc, want) {
		t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
	}
}

// 呼び出しを待つあいだに、別の操作（飾る）をしてから、応答の続きの中で離れる。離れた操作は、呼び出しをしたトリガー（開く）で、
// あいだにした操作ではない。手順は、開いて、応答が届く前に飾り、応答が届いて詳細の画面へ遷移し、戻る。
const leaveAfterRaceSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中" } | 済み { show "済み" }
    state 印: 無し { show "印は無し" } | 有り { show "印が有る" }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 { ignore }
      when 表示 is まだ | 済み {
        move 表示: まだ | 済み to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 表示: 読み込み中 to 済み; go push 詳細 }
          when fail 通信できない { move 表示: 読み込み中 to まだ }
        }
      }
    }
    on 飾る by 人 {
      describe "飾る"
      when 表示 is 読み込み中 { when 印 is 無し { move 印: 無し to 有り } when 印 is 有り { ignore } }
      when 表示 is まだ | 済み { ignore }
    }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 一覧.印 is 有り by アプリ.一覧.開く { scenario 飾ってから戻る }
    scenario そのまま戻る
  }
}
`

func TestReturnStepsLeaveAfterRaceInWait(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"by あり", leaveAfterRaceSrc},
		{"by 無し", strings.Replace(leaveAfterRaceSrc, " by アプリ.一覧.開く {", " {", 1)},
	} {
		doc := leaveContDoc(t, tc.src)
		want := "|  |  |  | 2. 開く | 読み込み中 |  |\n" +
			"|  |  |  | 3. 応答が届く前に、飾る | 1. 印が有る<br>2. 済み<br>3. 詳細の画面へ遷移する |  |\n" +
			"|  |  |  | 4. 戻る | 1. 一覧の画面へ戻る<br>2. 印が有る | 変わらない |"
		if !strings.Contains(doc, want) {
			t.Errorf("%s: %q がテスト仕様書に無い:\n%s", tc.name, want, doc)
		}
	}
	// あいだにした操作は、離れる操作ではない
	f, errs := syntax.Parse("a.furumospec", strings.Replace(leaveAfterRaceSrc, " by アプリ.一覧.開く {", " by アプリ.一覧.飾る {", 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || strings.Contains(d.Msg, "\"アプリ.一覧.飾る\" is not one of \"アプリ.一覧.開く\"")
		// 導けないのは by の誤りの結果なので、重ねて警告しない
		if strings.Contains(d.Msg, "could not be derived") {
			t.Errorf("by の誤りのエラーに、手順を導けない警告が重なった: %v", d)
		}
	}
	if !found {
		t.Errorf("あいだにした操作を、離れる操作として受けた: %v", diags)
	}
}

// アプリを閉じているときの操作（通知から起動する。go replace で画面を作る）を、画面があるときに起こすと、
// アプリが先に終了したものとして読む。重なりが無くなるので、下の入力の画面へは戻れない。
// 前は、重なりを残したまま、いちばん上の画面だけを替え、起動したあとに入力の画面へ戻る手順を導いていた。
const relaunchSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 保存する command() by アプリ {
    given r: 記録 "保存する記録"
    result 保存した
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 入力 }
  on 通知から起動する by 人 { describe "アプリを閉じているときに、通知を開いて起動する"; go replace 詳細 }
  on 通知を開く by 人 { describe "アプリを使っているときに、通知を開く"; go push 通知 }
  screen 入力 {
    describe "入力の画面"
    state 表示: 入力中 { show "入力欄" } | 送信中 { show "送信中"; leave to 入力中 }
    on 保存する by 人 {
      describe "保存する"
      when 表示 is 送信中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 送信中
        call サーバー.保存する() {
          when result 保存した { move 表示: 送信中 to 入力中 }
          when fail 通信できない { move 表示: 送信中 to 入力中 }
        }
      }
    }
  }
  screen 通知 { describe "通知の画面"; on 次へ by 人 { describe "次へ"; go push 中 } }
  screen 中 { describe "中の画面"; on 詳細へ by 人 { describe "詳細へ"; go push 詳細 } }
  screen 詳細 { describe "詳細の画面"; on 戻る by 人 { describe "戻る"; go back 入力 } }
}
usecase 戻る by 人 {
  from アプリ.詳細.戻る {
    case 入力.表示 is 送信中 by アプリ.通知を開く { scenario 送信中に通知を開いて戻る }
  }
}
`

func TestReturnStepsRelaunchDropsStack(t *testing.T) {
	doc := leaveContDoc(t, relaunchSrc)
	for _, want := range []string{
		"| 3. 応答が届く前に、アプリを使っているときに、通知を開く | 通知の画面へ遷移する |  |",
		"| 4. 次へ | 中の画面へ遷移する |  |",
		"| 5. 詳細へ | 詳細の画面へ遷移する |  |",
		"| 6. 戻る | 1. 入力の画面へ戻る<br>2. 入力欄 | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "通知を開いて起動する") {
		t.Errorf("終了して起動したあとに、前の重なりの画面へ戻った:\n%s", doc)
	}
}

// 離れる操作の候補は、戻る先の画面で、離れたときに表示されている画面のトリガーだけ（隣のタブのトリガーは入れない）。
// by は、画面まで含めて比べる。探すのタブとカートのタブに、同じ名前の do（最初に読み込む）がある。
// 題材は、離れる操作だけを見るもので、ほかの検査のエラー（応答を待つあいだの遷移元）は、見ない。
const leaveTabsSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 切れた }
system サーバー as 遠い {
  entity 記録 { }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    state タブ: 探す { screen 探す } | カート { screen カート }
    on 探すのタブを押す by 人 { describe "探すのタブを押す"; go 探す }
    on カートのタブを押す by 人 { describe "カートのタブを押す"; go カート }
  }
  screen 探す {
    describe "探すのタブ"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "一覧" }
    do 最初に読み込む while 表示 is まだ {
      describe "一覧を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 切れた { go push 入り直す }
      }
    }
  }
  screen カート {
    describe "カートのタブ"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "中身" }
    do 最初に読み込む while 表示 is まだ {
      describe "中身を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 切れた { go push 入り直す }
      }
    }
  }
  screen 入り直す {
    describe "入り直す画面"
    on 入り直す by 人 { describe "入り直す"; go back }
  }
}
usecase 入り直す by 人 {
  from アプリ.入り直す.入り直す {
    case カート.表示 is 読み込み中 CARTBY { scenario カートを読み込み中に入り直す }
    case 探す.表示 is 読み込み中 { scenario 探すを読み込み中に入り直す }
  }
}
`

func TestReturnByComparesScreen(t *testing.T) {
	build := func(by string) (string, string) {
		f, errs := syntax.Parse("a.furumospec", strings.Replace(leaveTabsSrc, " CARTBY", by, 1))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		var msgs []string
		for _, d := range diags {
			msgs = append(msgs, d.Error())
		}
		if err := m.SetScope([]string{"アプリ"}); err != nil {
			t.Fatal(err)
		}
		return strings.Join(msgs, "\n"), renderDoc(m, "scenario-tests")
	}
	// by が無くても、どちらの case も、離れる操作は1つ（そのタブの do）
	msgs, doc := build("")
	if strings.Contains(msgs, "needs \"by <trigger>\"") {
		t.Errorf("隣のタブの操作を、離れる操作に数えた:\n%s", msgs)
	}
	if !strings.Contains(doc, "| 2. カートのタブを押す |") {
		t.Errorf("カートのタブで離れる手順が無い:\n%s", doc)
	}
	// 同じ名前でも、別のタブの do は、候補ではない
	msgs, _ = build(" by アプリ.探す.最初に読み込む")
	if want := "\"case カート.表示 is 読み込み中\": \"アプリ.探す.最初に読み込む\" is not one of \"アプリ.カート.最初に読み込む\""; !strings.Contains(msgs, want) {
		t.Errorf("%q が報告されない:\n%s", want, msgs)
	}
	if msgs, doc := build(" by アプリ.カート.最初に読み込む"); strings.Contains(msgs, "is not one of") || !strings.Contains(doc, "| 2. カートのタブを押す |") {
		t.Errorf("画面まで含めた by が通らない:\n%s\n%s", msgs, doc)
	}
}

// 呼び出しに付けた policy の go push（ログインし直す画面へ、など）でも、画面を離れる。経路の検査は、離れる操作に数え、
// 別の画面から戻る経路を分ける。離れたときの値に leave to が無い経路（入るへ、で済みかまだのまま離れる）は、分岐に入らず、
// 分岐のあとのシナリオへ進む。
const leavePolicySrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない; fail 切れた }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  policy 入り直す {
    when fail 切れた { go push 入る }
  }
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" }
    on 入るへ by 人 { describe "入るへ"; when 表示 is 済み | まだ { go push 入る } when 表示 is 読み込み中 { ignore } }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 { ignore }
      when 表示 is まだ | 済み {
        move 表示: まだ | 済み to 読み込み中
        call サーバー.読む() {
          policy 入り直す
          when result 読めた { move 表示: 読み込み中 to 済み }
          when fail 通信できない { move 表示: 読み込み中 to まだ }
        }
      }
    }
  }
  screen 入る {
    describe "入る画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.入る.戻る {
    case 一覧.表示 is 読み込み中 by アプリ.一覧.開く { scenario 読み込み中に入って戻る }
    scenario 入って戻る
  }
}
`

func TestReturnLeaveByPolicyAndRest(t *testing.T) {
	doc := leaveContDoc(t, leavePolicySrc)
	for _, want := range []string{
		"| 1 | 読み込み中に入って戻る |",
		"| 2. 開く | 1. 読み込み中<br>2. 入る画面へ遷移する |  |",
		"| 2 | 入って戻る |",
		"| 2. 入るへ | 入る画面へ遷移する |  |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がテスト仕様書に無い:\n%s", want, doc)
		}
	}
}

// case leave rest は、同じ位置の別の画面から戻る経路の case が取らない、leave to のある値で戻る経路を全部取る。中は untested だけ。
// 一覧の画面を、読み込み中（leave to まだ）か更新中（leave to 済み）のまま、policy の go push で離れて戻る。
const leaveRestSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない; fail 切れた }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 読む query() by アプリ {
    given r: 記録 "読む記録"
    result 読めた
  }
}
system アプリ as 端末の中 {
  policy 入り直す {
    when fail 切れた { go push 入る }
  }
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; leave to まだ } | 済み { show "済み" } | 更新中 { show "更新中"; leave to 済み }
    on 入るへ by 人 { describe "入るへ"; when 表示 is 済み | まだ { go push 入る } when 表示 is 読み込み中 | 更新中 { ignore } }
    on 開く by 人 {
      describe "開く"
      when 表示 is 読み込み中 | 更新中 { ignore }
      when 表示 is まだ {
        move 表示: まだ to 読み込み中
        call サーバー.読む() {
          policy 入り直す
          when result 読めた { move 表示: 読み込み中 to 済み }
          when fail 通信できない { move 表示: 読み込み中 to まだ }
        }
      }
      when 表示 is 済み {
        move 表示: 済み to 更新中
        call サーバー.読む() {
          policy 入り直す
          when result 読めた { move 表示: 更新中 to 済み }
          when fail 通信できない { move 表示: 更新中 to 済み }
        }
      }
    }
  }
  screen 入る {
    describe "入る画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
usecase 戻る by 人 {
  from アプリ.入る.戻る {
    case 一覧.表示 is 読み込み中 by アプリ.一覧.開く { scenario 読み込み中に入って戻る }
    REST
    scenario 入って戻る
  }
}
`

func leaveRestModel(t *testing.T, rest string) (*Model, string) {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", strings.Replace(leaveRestSrc, "    REST", "    "+rest, 1))
	if len(errs) > 0 {
		return nil, errs[0].Error()
	}
	m, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		msgs = append(msgs, d.Error())
	}
	return m, strings.Join(msgs, "\n")
}

func TestLeaveRest(t *testing.T) {
	m, msgs := leaveRestModel(t, `case leave rest { untested "どれも同じ受け方"; @todo "確かめる" }`)
	for _, l := range strings.Split(msgs, "\n") {
		if l != "" && !strings.Contains(l, "note:") && strings.HasPrefix(l, "a.furumospec") {
			t.Fatalf("エラー: %s", msgs)
		}
	}
	var rest *CoverageRest
	for _, c := range m.Coverage() {
		for i := range c.Rests {
			rest = &c.Rests[i]
		}
	}
	if rest == nil || rest.Reason != "どれも同じ受け方" || strings.Join(rest.Values, ",") != "一覧.表示 is 更新中" || rest.Counts[0] != 1 {
		t.Errorf("case leave rest が取った経路が違う: %+v", rest)
	}
	if rs := m.Reminders(); len(rs) != 0 {
		t.Errorf("取った経路を、まだ催促する: %v", rs)
	}
	// 文書の全種類を出せる（case leave rest には条件が無い。未決事項の一覧が、場所を言うときに条件を読んでいた）
	for _, d := range m.Views() {
		renderDoc(m, d.ID)
	}
	if doc := renderDoc(m, "open-issues"); !strings.Contains(doc, "離れて戻るほかの経路の場合") {
		t.Errorf("未決事項の一覧に、case leave rest の場所が無い:\n%s", doc)
	}
	// 書かなければ、更新中の経路を報告する
	m, _ = leaveRestModel(t, "")
	if rs := m.Reminders(); len(rs) != 1 || !strings.Contains(rs[0].Text, "\"更新中\" of \"表示\"") {
		t.Errorf("催促が違う: %v", rs)
	}
	for _, c := range []struct{ rest, want string }{
		{"case leave rest { scenario 残り }", "\"case leave rest\" can hold only untested"},
		{"case leave rest { }", "\"case leave rest\" needs untested with a reason"},
		{"case leave foo { untested \"x\" }", "write \"case leave rest\""},
		{`case 一覧.表示 is 更新中 { untested "x" }
    case leave rest { untested "y" }`, "\"case leave rest\" takes no path"},
	} {
		if _, msgs := leaveRestModel(t, c.rest); !strings.Contains(msgs, c.want) {
			t.Errorf("%s: %q が報告されない:\n%s", c.rest, c.want, msgs)
		}
	}
	// system 全体で離れたときの値を書かないと決めていれば、意味が無い
	src := strings.Replace(leaveRestSrc, "  policy 入り直す {", "  leave { untested \"書かない\" }\n  policy 入り直す {", 1)
	f, _ := syntax.Parse("a.furumospec", strings.Replace(src, "    REST", "    case leave rest { untested \"y\" }", 1))
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || strings.Contains(d.Msg, "\"case leave rest\" changes nothing")
	}
	if !found {
		t.Errorf("leave { untested } と一緒に書いても、指摘しない: %v", diags)
	}
}
