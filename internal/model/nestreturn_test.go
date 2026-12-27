package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 主の画面の 読み込み済み の中の 商品の有無 の あり の中に、注文可否 がある（入れ子が2レベル）。読み込みの結果で、親を
// 読み込み済み へ移したあとに、注文可否 を move する。usecase は、注文可否 が 注文不可 のときに通知を開いて戻る経路を聞く。
const nestedTwoLevelReturnSrc = `actor 利用者
shape 中 { }
system 外部 as 中 { operation 読む query { result 買える; result 買えないものあり } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  on 通知を開く by 利用者 { go push 詳細 }
  screen 詳細 { show "詳細が表示される"; on 戻る by 利用者 { go back } }
  screen 主 {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される" }
      | 読み込み中 { leave to 読み込み前; describe "読み込んでいる"; show "読み込み中と表示される" }
      | 読み込み済み { leave to 読み込み前; describe "読み込んだ"
          state 商品の有無: なし { describe "商品が無い"; show "空と表示される" }
            | あり { describe "商品がある"
                state 注文可否: 注文可 { describe "注文できる"; show "注文できると表示される" } | 注文不可 { describe "注文できない"; show "注文できないと表示される" } } }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call 外部.読む() {
        when result 買える { move 読み込み状態: 読み込み中 to 読み込み済み { 商品の有無 = あり } }
        when result 買えないものあり {
          move 読み込み状態: 読み込み中 to 読み込み済み { 商品の有無 = あり }
          move 注文可否: 注文可 to 注文不可
        }
      }
    }
  }
}
usecase 戻る by 利用者 { from アプリ.詳細.戻る {
  case 主.注文可否 is 注文不可 by アプリ.通知を開く { scenario 注文できないときに通知を開いて戻る } } }
`

// 別の画面から戻る経路で、値の中の値の中のstate（入れ子が2レベル）を case に書き、戻ったあとの読み込み直しで、
// そのstateを move しても、panic しない。前は、戻った画面のstateの変数に親の情報を持たせず、無いことの報告が親の変数を引けずに panic した。
func TestNestedTwoLevelReturnNoPanic(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", nestedTwoLevelReturnSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic した: %v", r)
		}
	}()
	Build([]*syntax.File{f})
}
