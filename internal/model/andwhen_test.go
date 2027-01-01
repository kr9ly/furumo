package model

import (
	"strings"
	"testing"
)

// and でつないだ when。端末の entity の state と、画面の state を、1つの when で見る。
const andWhenSrc = `actor 利用者
shape 中 { }
system サーバー as 中 { operation ログインする command { result ログインした; fail 違う } }
system アプリ as 中 {
  entity 端末 exit keep { external "この題材の操作では作らない"; state ログイン: していない { describe "ログインしていない" } | 済み { describe "ログインしている" } }
  on 起動する by 利用者 { go replace ログイン }
  screen ログイン {
    given 端末: 端末 "使っている端末"
    state 表示: 入力中 { describe "入力する前"; show "入力欄が表示される" } | 失敗 { describe "ログインできなかった"; show "ログインできなかったと表示される" }
    on ログインする by 利用者 {
      when 端末.ログイン is 済み { never "ログインしていないときだけ開く" }
      when 端末.ログイン is していない and 表示 is 入力中 | 失敗 {
        call サーバー.ログインする() {
          when result ログインした { move 端末.ログイン: していない to 済み; go replace ホーム }
          when fail 違う { move 表示: 入力中 | 失敗 to 失敗 }
        }
      }
    }
  }
  screen ホーム { show "ホーム"; on 閉じる by 利用者 { go exit } }
}
usecase ログイン by 利用者 { from アプリ.ログイン.ログインする {
  case サーバー.ログインする is ログインした { scenario ログインする }
  case サーバー.ログインする is 違う { scenario ログインできない } } }
`

// and でつないだ when の条件は、条件ごとに、入れ子の when で書いたときと同じに、事前条件に書く。前は、2つの条件を1つの文
// （「ログインしていない。かつ、入力する前か、ログインできなかった」）にして、手順が作る画面の state の条件まで事前条件に残した。
func TestAndWhenPreconditions(t *testing.T) {
	nested := strings.NewReplacer(
		"when 端末.ログイン is していない and 表示 is 入力中 | 失敗 {", "when 端末.ログイン is していない { when 表示 is 入力中 | 失敗 {",
		"          when fail 違う { move 表示: 入力中 | 失敗 to 失敗 }\n        }\n      }", "          when fail 違う { move 表示: 入力中 | 失敗 to 失敗 }\n        }\n      } }",
	).Replace(andWhenSrc)
	if nested == andWhenSrc {
		t.Fatal("入れ子の形に書き換えられない")
	}
	a, b := buildSrc(t, andWhenSrc), buildSrc(t, nested)
	for _, x := range []*Model{a, b} {
		if err := x.SetScope([]string{"アプリ"}); err != nil {
			t.Fatal(err)
		}
	}
	da, db := renderDoc(a, "scenario-tests"), renderDoc(b, "scenario-tests")
	if strings.Contains(da, "かつ、") || da != db {
		t.Errorf("and でつないだ when と、入れ子の when で、テスト仕様書が違う:\n%s\n---\n%s", da, db)
	}
}
