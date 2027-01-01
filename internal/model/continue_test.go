package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// scenarioに着いたあとの続き（遷移した先の画面が自分で始める読み込み）を読む見本。
// ログインの画面と、ホームの画面に、同じ名前のstate（表示）がある。
const continueSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 会員 { external "この題材の操作では作らない"; state 状態: 未登録 | 登録済み }
  entity 商品 { external "この題材の操作では作らない" }
  entry ログインする query() by アプリ {
    given 自分: 会員 "ログインする会員"
    when 自分.状態 is 登録済み { result ログインした }
    when 自分.状態 is 未登録 { fail 合わない }
  }
  entry 一覧を返す query() by アプリ {
    given 品: 商品 "並べる商品"
    result 返した
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace ログイン }
  screen ログイン {
    describe "ログインの画面"
    state 表示: 入力中 { show "ログインするボタンが表示される" }
              | 送信中 { show "ログインしている途中と表示される" }
    on ログインを押す by 人 {
      describe "ログインするボタンを押す"
      when 表示 is 送信中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 送信中
        call サーバー.ログインする() {
          when result ログインした { go replace ホーム }
          when fail 合わない { move 表示: 送信中 to 入力中 }
          when fail 通信できない { move 表示: 送信中 to 入力中 }
        }
      }
    }
  }
  screen ホーム {
    describe "ホームの画面"
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と表示される"; leave to まだ }
              | 一覧 { show "商品の一覧が表示される" }
              | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      describe "一覧を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.一覧を返す() {
        when result 返した { move 表示: 読み込み中 to 一覧 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
}
usecase ログインする by 人 {
  from アプリ.ログイン.ログインを押す
  case 表示 is 入力中 {
    case サーバー.ログインする is ログインした { scenario ログインする }
    case サーバー.ログインする is 合わない | 通信できない { scenario ログインできない }
  }
  case 表示 is 送信中 { untested "押せない" }
}
`

func buildSrc(t *testing.T, src string) *Model {
	t.Helper()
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

// scenarioに着いたあとに遷移した先の読み込みの結果が、期待結果に載る。続きの中の分岐では、テストケースを分けない。
// 遷移した先の画面のstateは、遷移する前の画面の、同じ名前のstateと、別のものとして読む。
func TestContinueAfterScenario(t *testing.T) {
	m := buildSrc(t, continueSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "2. ホームの画面へ遷移する<br>3. 読み込み中と表示される<br>4. 商品の一覧が表示される |") {
		t.Errorf("遷移した先の読み込みの結果が、期待結果に無い:\n%s", doc)
	}
	if n := strings.Count(doc, "| ログインする |"); n != 1 {
		t.Errorf("続きの中の分岐で、テストケースが%d件に分かれた:\n%s", n, doc)
	}
	// サーバーのテストでは、続きの中の呼び出しを、ログインの操作のテストケースに載せない。
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc = renderDoc(m, "scenario-tests")
	if strings.Contains(doc, "返した") {
		t.Errorf("サーバーの側のテスト仕様書に、続きの中の呼び出しが載った:\n%s", doc)
	}
	m.SetScope(nil)
	seqs := renderDoc(m, "sequences")
	if !strings.Contains(seqs, "一覧を返す") {
		t.Errorf("シーケンス図に、続きが無い:\n%s", seqs)
	}
}

// 続きの中で、遷移した先の画面のdoが、さらに別の画面へ遷移して、そこでまたdoが始まる。止まるまで読む。
// 上限（maxDo）を超えた先は読まない。
func TestContinueChain(t *testing.T) {
	src := strings.Replace(continueSrc, `        when result 返した { move 表示: 読み込み中 to 一覧 }`, `        when result 返した { go replace 次 }`, 1)
	src = strings.Replace(src, `usecase ログインする`, `usecase ログインする`, 1)
	src = strings.Replace(src, `  screen ホーム {`, `  screen 次 {
    describe "次の画面"
    state 表示: まだ { show "次を読み込み中と表示される" }
              | 読み込み中 { show "次を読み込み中と表示される"; leave to まだ }
              | 済み { show "次が表示される" }
    do 読み込む while 表示 is まだ {
      describe "次を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.一覧を返す() {
        when result 返した { move 表示: 読み込み中 to 済み }
        when fail 通信できない { go replace ホーム }
      }
    }
  }
  screen ホーム {`, 1)
	m := buildSrc(t, src)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "4. 次の画面へ遷移する<br>5. 次を読み込み中と表示される<br>6. 次が表示される |") {
		t.Errorf("続きの先の画面の読み込みが、期待結果に無い:\n%s", doc)
	}
}

// 続きの中の呼び出しが、失敗しか返さない場合は、失敗の経路を載せる。
func TestContinueOnlyFail(t *testing.T) {
	src := strings.Replace(continueSrc, `        when result 返した { move 表示: 読み込み中 to 一覧 }
`, ``, 1)
	src = strings.Replace(src, `    given 品: 商品 "並べる商品"
    result 返した`, `    given 品: 商品 "並べる商品"
    fail 無い`, 1)
	src = strings.Replace(src, `        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
}`, `        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
        when fail 無い { move 表示: 読み込み中 to 失敗 }
      }
    }
  }
}`, 1)
	m := buildSrc(t, src)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "3. 読み込み中と表示される<br>4. 読み込めなかったと表示される |") {
		t.Errorf("失敗しか返さない続きが、期待結果に無い:\n%s", doc)
	}
	if n := strings.Count(doc, "| ログインする |"); n != 1 {
		t.Errorf("テストケースが%d件:\n%s", n, doc)
	}
}
