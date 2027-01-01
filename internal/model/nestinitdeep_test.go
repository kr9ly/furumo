package model

import (
	"strings"
	"testing"
)

// 1つの move で、2レベル下の値を決める（{ 商品の有無 = あり { 注文可否 = 注文不可 } }）。2026-12-28。
const deepInitSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity カート { external "この題材の操作では作らない"; state 中身: 空 { describe "空" } | 買える { describe "買える" } | 買えない { describe "買えない商品がある" } }
  entry 読む query by アプリ { given カート: カート "カート"
    when カート.中身 is 空 { result 空 } when カート.中身 is 買える { result 購入可 } when カート.中身 is 買えない { result 購入できない商品あり } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace カート }
  screen カート {
    state 読み込み状態: 読み込み前 { describe "読み込む前"; show "読み込み中と表示される"; transient }
      | 読み込み中 { describe "読み込んでいる"; show "読み込み中と表示される"; transient }
      | 読み込み済み { describe "読み込んだ"
          state 商品の有無: なし { describe "カートが空"; show "カートが空と表示される" }
                        | あり { describe "商品がある"
                            state 注文可否: 注文可 { describe "注文できる"; show "注文の手続きに進むボタンが表示される" }
                                          | 注文不可 { describe "注文できない"; show "注文の手続きに進むボタンは押せない" } } }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.読む() {
        when result 空 { move 読み込み状態: 読み込み中 to 読み込み済み }
        when result 購入可 { move 読み込み状態: 読み込み中 to 読み込み済み { 商品の有無 = あり } }
        when result 購入できない商品あり { move 読み込み状態: 読み込み中 to 読み込み済み { 商品の有無 = あり { 注文可否 = 注文不可 } } }
      }
    }
    on 閉じる by 利用者 { go exit }
  }
}
usecase 開く by 利用者 { from アプリ.起動する
  case サーバー.読む is 購入できない商品あり { scenario 買えない商品があるカートを開く }
  case サーバー.読む is 空 | 購入可 { untested "題材" } }
`

func TestDeepInit(t *testing.T) {
	m := buildSrc(t, deepInitSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	// 途中の値（注文可）の show は出ない。決めた値（注文不可）の show だけ
	if want := "2. 読み込み中と表示される<br>3. 注文の手続きに進むボタンは押せない |"; !strings.Contains(doc, want) {
		t.Errorf("期待結果が違う。want %q:\n%s", want, doc)
	}
	if strings.Contains(doc, "注文の手続きに進むボタンが表示される") {
		t.Errorf("途中の値の show が出た:\n%s", doc)
	}
	for _, d := range m.diags {
		if strings.Contains(d.Msg, `"注文不可"`) && strings.Contains(d.Msg, "no incoming") {
			t.Errorf("決めた値に入る遷移が無いと報告した: %v", d)
		}
	}
}

func TestDeepInitChecks(t *testing.T) {
	cases := []struct{ name, old, new, want string }{
		{"中の中に無いstate", "{ 注文可否 = 注文不可 }", "{ 可否 = 注文不可 }", `state "可否" does not exist inside value "あり"`},
		{"中の中のstateに無い値", "{ 注文可否 = 注文不可 }", "{ 注文可否 = 不可 }", `value "不可" does not exist in state "注文可否"`},
		{"中の値の外の値に、中の中を書く", "{ 商品の有無 = あり { 注文可否 = 注文不可 } }", "{ 商品の有無 = なし { 注文可否 = 注文不可 } }", `state "注文可否" does not exist inside value "なし"`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, strings.Replace(deepInitSrc, c.old, c.new, 1)) {
			msgs = append(msgs, d.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}
