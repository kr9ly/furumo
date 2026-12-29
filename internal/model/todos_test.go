package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 未決事項の一覧は、@todoを、書いた場所と一緒に並べる。場所は、外側のブロックから順に書く。
func TestOpenIssues(t *testing.T) {
	src := `actor 利用者
shape 外 { fail 届かない not applied }
shape 中 { }
system サーバー as 外 {
  operation 取る query {
    @todo "何件まで返すかが決まっていない"
    result 取れた
  }
}
system アプリ as 中 {
  screen 外枠 {
    state ページ: 一覧 { screen 一覧 {
      describe "商品の一覧"
      state 表示: 初め { @todo "読み込む前に何を見せるかが決まっていない" }
                | 表示中 { describe "商品を並べている"
                           show "商品を並べる"
                           @todo "並べる順が決まっていない" }
      on 開く by 利用者 {
        describe "一覧を開く"
        when 表示 is 初め {
          call サーバー.取る() {
            when result 取れた { move 表示: 初め to 表示中 }
            when fail 届かない { @todo "届かないときの表示が決まっていない" }
          }
        }
        when 表示 is 表示中 { ignore }
      }
    } }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var got string
	for _, d := range m.Views() {
		if d.ID == "open-issues" {
			_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			if err != nil {
				t.Fatal(err)
			}
			got = string(data)
		}
	}
	for _, want := range []string{
		"## 1. サーバー\n\n| 番号 | 未決事項 | 箇所 |\n|---|---|---|\n| 1 | 何件まで返すかが決まっていない | 取る |",
		// 画面の中の画面は、いちばん内側の画面から書く。状態の値は、説明があれば説明で、無ければ名前で書く。
		"| 2 | 読み込む前に何を見せるかが決まっていない | 商品の一覧<br>状態「表示」が「初め」の間 |",
		"| 3 | 並べる順が決まっていない | 商品の一覧<br>商品を並べている |",
		"| 4 | 届かないときの表示が決まっていない | 商品の一覧<br>一覧を開く<br>「表示」が「初め」のとき<br>「取る」の呼び出し<br>エラー「届かない」を受け取ったとき |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
}

// 場所の文の条件は、「かつ」「または」で、読点を付けずにつなぐ。値は「」で囲むので、切れ目は「」で読める（2026-12-29）。
func TestPlaceCondJoin(t *testing.T) {
	e := &syntax.Binary{Kind: "or",
		Left:  &syntax.Binary{Kind: "and", Left: &syntax.Atom{Path: []string{"注文", "状況"}, Values: []string{"受付済み"}}, Right: &syntax.Atom{Path: []string{"支払い"}, Values: []string{"未払い", "失敗"}}},
		Right: &syntax.Atom{Path: []string{"ログイン"}, Values: []string{"切れた"}, Not: true}}
	want := "「注文.状況」が「受付済み」かつ「支払い」が「未払い」か「失敗」または「ログイン」が「切れた」ではない"
	if got := placeCond(e); got != want {
		t.Errorf("場所の文が違う:\n got %s\nwant %s", got, want)
	}
}
