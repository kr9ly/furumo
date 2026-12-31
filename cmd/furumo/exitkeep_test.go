package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// レコードの有無を持つ entity が exit keep のとき、「アプリを閉じても残る値」の文に、内部の値を並べない
func TestExitKeepTextWithoutExistValue(t *testing.T) {
	dir := t.TempDir()
	src := `actor 利用者
shape 端末の中 {}
system アプリ as 端末の中 {
  entity 端末 exit keep {
    external "この仕様では作らない"
    state ログイン: 未ログイン { describe "ログインしていない" } | ログイン中 { describe "ログインしている" }
  }
  screen 起動 {
    given 端末: 端末 "この端末"
    on ログインする by 利用者 {
      describe "ログインする"
      when 端末.ログイン is 未ログイン { move 端末.ログイン: 未ログイン to ログイン中 }
      when 端末.ログイン is ログイン中 { ignore }
    }
    on 閉じる by 利用者 { describe "閉じる"; go exit }
  }
  on 起動する by 利用者 { describe "起動する"; go push 起動 }
}
usecase ログインする by 利用者 {
  from アプリ.起動.ログインする {
    case 端末.ログイン is 未ログイン { scenario ログインする }
    case 端末.ログイン is ログイン中 { scenario 何もしない }
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "アプリ", dir}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := out.String()
	if !strings.Contains(got, "アプリを閉じても残る値: ログインしていない") {
		t.Fatalf("残る値の文が無い:\n%s", got)
	}
	if strings.ContainsRune(got, '\a') {
		t.Errorf("内部の値が出ている:\n%q", got)
	}
}
