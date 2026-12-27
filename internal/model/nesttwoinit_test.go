package model

import "testing"

// 読み込みの結果で、親を 読み込み済み へ移し、中の 商品の有無 を あり に決める。あり の中の 注文可否（入れ子が2レベル）は、
// 初期値の 注文可 になるので、続けて 注文可 から 注文不可 へ移せる。
const nestedTwoLevelInitSrc = `actor 利用者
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
`

// 値に入ると、中のstateは、中の中まで初期値になる。前は、フロー解析が1レベルだけ書き、組み合わせに残った前の値を読んで、
// "注文可否" may be "注文不可" at this point と誤って報告していた（buildSrc が、エラーで失敗にする）。
func TestNestedTwoLevelInit(t *testing.T) {
	buildSrc(t, nestedTwoLevelInitSrc)
}
