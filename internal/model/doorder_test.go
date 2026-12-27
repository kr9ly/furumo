package model

import (
	"strings"
	"testing"
)

// 詳細の画面は、表示した時点で、本文の読み込みと、未送信のメッセージの確認を始める。どちらが先に終わるかで、テストケースが分かれる。
const doOrderSrc = `actor 利用者
shape 遠く { fail 届かない }
shape 中 { }
system サーバー as 遠く { operation 読む query { result 読めた } }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 { show "一覧"; on 開く by 利用者 { go push 詳細 } }
  screen 詳細 {
    state 送信: 確かめる前 { describe "確かめる前"; show "詳細" } | 済み { describe "確かめた"; show "マーク無し" }
    state 読み込み: まだ { describe "読む前"; show "読む前" } | 読み込み中 { describe "読み込んでいる"; show "読み込み中" } | 済み { describe "読んだ"; show "本文" } | 失敗 { describe "読めない"; show "読めない" }
    do 読む処理 while 読み込み is まだ { DESCRIBE_READ move 読み込み: まだ to 読み込み中; call サーバー.読む() { when result 読めた { move 読み込み: 読み込み中 to 済み } when fail 届かない { move 読み込み: 読み込み中 to 失敗 } } }
    do 送る処理 while 送信 is 確かめる前 WAIT { describe "未送信のメッセージを確かめる"; move 送信: 確かめる前 to 済み }
  }
}
usecase 開く by 利用者 { from アプリ.一覧.開く { case サーバー.読む is 読めた { scenario 開いて読む } case サーバー.読む is 届かない { scenario 開いて読めない } } }
`

func doOrderSpec(describe, wait string) string {
	return strings.NewReplacer("DESCRIBE_READ", describe, "WAIT", wait).Replace(doOrderSrc)
}

// 表示した時点で始まる2つの do の、どちらが先に終わるかを、その do を始めた行の事前条件に書く。文は do の describe。
// テストケースの数は変えない（順ごとに分けたまま）。前は、事前条件も手順も同じで、期待結果の並びだけが違うテストケースが並んだ。
func TestDoOrderPrecondition(t *testing.T) {
	m := buildSrc(t, doOrderSpec(`describe "本文を読み込む";`, ""))
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 1-1 | 開いて読む |  | 1. 起動する | 1. 画面「一覧」へ遷移する<br>2. 一覧 |  |\n|  |  | 「本文を読み込む」が、「未送信のメッセージを確かめる」より先に終わる | 2. 開く | 1. 画面「詳細」へ遷移する<br>2. 詳細<br>3. 読む前<br>4. 読み込み中<br>5. 本文<br>6. マーク無し | 変わらない |",
		"| 1-2 |  |  | 1. 起動する | 1. 画面「一覧」へ遷移する<br>2. 一覧 |  |\n|  |  | 「未送信のメッセージを確かめる」が、「本文を読み込む」より先に終わる | 2. 開く | 1. 画面「詳細」へ遷移する<br>2. 詳細<br>3. 読む前<br>4. マーク無し<br>5. 読み込み中<br>6. 本文 | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if n := strings.Count(doc, "| 1-"); n != 2 {
		t.Errorf("開いて読むのテストケースが %d。順ごとの2つのはず:\n%s", n, doc)
	}
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "starts together") {
			t.Errorf("describe を書いた do を警告した: %v", d)
		}
	}
}

// describe の無い do が、ほかの do と一緒に始まるときは、check が警告する。テスト仕様書には、do の名前で書く。
func TestDoOrderWarnsWithoutDescribe(t *testing.T) {
	m := buildSrc(t, doOrderSpec("", ""))
	warned := 0
	for _, d := range m.diags {
		if strings.Contains(d.Msg, `do "読む処理" starts together with do "送る処理" when screen "詳細" is shown`) {
			warned++
		}
		if strings.Contains(d.Msg, `do "送る処理" starts together`) {
			t.Errorf("describe を書いた do を警告した: %v", d)
		}
	}
	if warned != 1 {
		t.Errorf("describe の無い do の警告が %d。1つのはず: %v", warned, m.diags)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if want := "「読む処理」が、「未送信のメッセージを確かめる」より先に終わる"; !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// 片方の do が、もう片方の終わりを待って始まるなら、順は1つにしかならない。書かない。警告もしない。
func TestDoOrderSingleOrder(t *testing.T) {
	m := buildSrc(t, doOrderSpec(`describe "本文を読み込む";`, "and 読み込み is 済み | 失敗"))
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "starts together") {
			t.Errorf("1つの順にしかならない do を警告した: %v", d)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if strings.Contains(doc, "先に終わる") {
		t.Errorf("1つの順にしかならない do の順を書いた:\n%s", doc)
	}
	if !strings.Contains(doc, "4. 読み込み中<br>5. 本文<br>6. マーク無し") {
		t.Errorf("読み込みのあとに確かめる期待結果が無い:\n%s", doc)
	}
}

// do の本体の when fail のブロックが終わると、その do は終わり、同じ画面のほかの do へ続く。
// 前は経路を終えていたので、先に始まった読み込みが失敗すると、あとの do の表示が期待結果から抜け、
// scenario に着かない経路として警告していた。
func TestDoFailContinues(t *testing.T) {
	m := buildSrc(t, doOrderSpec(`describe "本文を読み込む";`, ""))
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "ends without reaching a scenario") {
			t.Errorf("scenario に着かない経路として警告した: %v", d)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	want := "| - サーバーの「読む」の呼び出しがエラー「届かない」を返す<br>- 「本文を読み込む」が、「未送信のメッセージを確かめる」より先に終わる | 2. 開く | 1. 画面「詳細」へ遷移する<br>2. 詳細<br>3. 読む前<br>4. 読み込み中<br>5. 読めない<br>6. マーク無し | 変わらない |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}
