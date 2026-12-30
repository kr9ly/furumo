package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// entity の unique に書ける名前。
func TestEntityUniqueNames(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 { state 状態: 有効 { describe "有効な会員" } }
  entity お気に入り {
    state 表示: 表示中 { describe "表示中のお気に入り" }
    references 会員: 会員 [1] "登録した会員"
    references 関連: お気に入り [*] "関連するお気に入り"
    UNIQUE
  }
  entry 見る query by 利用者 {
    describe "見る"
    result 表示
  }
}

item 順番: int 1.. of サーバー.お気に入り { example 1 }
`
	for _, c := range []struct{ unique, want string }{
		{"unique 会員, 順番", ""},
		{"unique 会員\n    unique 順番", ""},
		{"unique 会員, 会員", `"会員" is written twice in unique`},
		{"unique 表示", `"表示" is neither a reference of entity`},
		{"unique 関連", "with multiplicity *"},
		{"unique 会員, 順番\n    unique 順番, 会員", "the same unique is written twice"},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(strings.Replace(src, "UNIQUE", c.unique, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		run([]string{"check", dir}, &out, &out)
		got := out.String()
		if c.want == "" && strings.Contains(got, "unique") || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%q:\n%s", c.unique, got)
		}
		if c.want == "" && !strings.Contains(got, "0 error") && !strings.Contains(got, "no errors") {
			t.Errorf("%q:\n%s", c.unique, got)
		}
	}
}
