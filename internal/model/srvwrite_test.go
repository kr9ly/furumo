package model

import (
	"strings"
	"testing"
)

// E2Eテストの手順の中で、entryが書いた値（ログインした）を、あとの読み込みが読む。ログインしたあとで、ログインが切れていた、は、
// externalの値（時間で切れる）でしか起きないので、その行の事前条件に書く。
func TestE2EStepWritesReadLater(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 外 { fail 通信できない not applied }
system サーバー as 外 {
  entity セッション {
    state 状態: 無い { describe "ログインしていない" } | 有効 { describe "ログインしている" } | 切れた { describe "ログインが切れた"; external "時間が経つと切れる" }
  }
  entry ログインする command by アプリ {
    given セ: セッション "端末のログイン"
    move セ.状態: 無い | 有効 | 切れた to 有効
    result ログインした
  }
  entry 読む query by アプリ {
    given セ: セッション "端末のログイン"
    when セ.状態 is 有効 { result 読めた }
    when セ.状態 is 無い | 切れた { fail 切れた }
  }
}
system アプリ as 中 {
  leave { untested "テストの題材" }
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ログイン }
  screen ログイン {
    describe "ログインの画面"
    show "ログインするボタンが表示される"
    on ログインするを押す by 利用者 {
      describe "ログインするボタンを押す"
      call サーバー.ログインする() {
        when result ログインした { go replace 一覧 }
        when fail 通信できない { show "通信できないと表示される" }
      }
    }
  }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される" } | 一覧 { show "一覧が表示される" } | 切れ { show "ログインが切れたと表示される" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 一覧 }
        when fail 切れた { move 表示: 読み込み中 to 切れ }
        when fail 通信できない { move 表示: 読み込み中 to 切れ }
      }
    }
    on 閉じるを押す by 利用者 {
      describe "閉じるボタンを押す"
      when 表示 is 切れ { go replace ログイン }
      when 表示 is まだ | 読み込み中 | 一覧 { ignore }
    }
  }
}
usecase 閉じる by 利用者 {
  from アプリ.一覧.閉じるを押す
  case 表示 is 切れ { scenario ログインが切れたあとで閉じる { e2e } }
  case 表示 is まだ | 読み込み中 | 一覧 { untested "何も起きない" }
}
`
	doc := testsText(t, buildE2E(t, src))
	want := "| ログインが切れた | 2. ログインするボタンを押す |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// 同じ種類のentityの2件について、事前条件のデータの条件があれば、どのgivenのことかを、givenの説明で書く。
func TestSameEntityGivensNamed(t *testing.T) {
	src := `actor 利用者
shape 外 { fail 通信できない not applied }
system アプリ as 外 { }
system サーバー as 外 {
  entity 届け先 { external "この題材の操作では作らない"; state 登録: 無い { describe "届け先が登録されていない" } | 有る { describe "届け先が登録されている" } }
  entry いつものにする command by アプリ {
    given 新: 届け先 "いつものにする届け先"
    given 前: 届け先 "それまでいつものだった届け先"
    when 新.登録 is 無い { fail 無い }
    when 新.登録 is 有る {
      when 前.登録 is 有る { result 変えた }
      when 前.登録 is 無い { result 変えた }
    }
  }
}
usecase いつものにする {
  from サーバー.いつものにする
  case 新.登録 is 有る { scenario いつもの届け先を変える }
  case 新.登録 is 無い { untested "題材の外" }
}
`
	m := buildE2E(t, src)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{"「いつものにする届け先」: 届け先が登録されている", "「それまでいつものだった届け先」: 届け先が登録されている"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}
