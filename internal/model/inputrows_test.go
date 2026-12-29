package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 入力欄に値を入れる操作の行を、その値を読む呼び出しの手順の前に差し込み、番号を振り直す（2026-12-29）。
const inputRowsSpec = `actor 会員
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 会員 { describe "アプリを起動する"; go replace チャージ }
  screen チャージ {
    describe "チャージの画面"
    input チャージ金額 "チャージする金額の欄"
    state 状態: 入力中 { describe "会員が金額を入れている" } | 送信中 { describe "アプリがチャージを送っている" } | 完了 { describe "チャージした" }
    on チャージボタンを押す by 会員 {
      when 状態 is 入力中 {
        move 状態: 入力中 to 送信中
        call サーバー.チャージする() {
          when result チャージした { move 状態: 送信中 to 完了 }
          when fail 上限超過 { move 状態: 送信中 to 入力中 }
        }
      }
      when 状態 is 送信中 | 完了 { never "ボタンが無い" }
    }
  }
}
system サーバー as 端末の中 {
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 超える }
  entry チャージする command by アプリ {
    describe "チャージする"
    call 確かめる() { when result よい { result チャージした } when fail 超える { fail 上限超過 } }
  }
}
usecase チャージ by 会員 {
  from アプリ.チャージ.チャージボタンを押す
  case サーバー.確かめる is よい { scenario チャージする { e2e } }
  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }
}
values チャージ {
  item チャージ金額: int 1..100 by アプリ { describe "チャージする金額"; example 10; untested under "欄が1から入れさせる"; untested over "欄が100までしか入れさせない" }
  item 上限: int 0..100 of environment { describe "上限"; example 50 }
  サーバー.確かめる is よい when チャージ金額 <= 上限
  サーバー.確かめる is 超える when チャージ金額 > 上限
}
`

func TestInputRowsInE2E(t *testing.T) {
	m := buildSrc(t, inputRowsSpec)
	var doc string
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			_, cells, trig, _ := m.testCaseRows(sq, p, nil)
			if cells == nil {
				continue
			}
			doc += sq.scen.Name + "\n" + cells[0] + "\n" + cells[1] + "\n"
			if trig != 2 {
				t.Errorf("%s: トリガーの行が %d（3行目のはず）", sq.scen.Name, trig)
			}
		}
	}
	want := "1. アプリを起動する" + rowSep + "2. チャージする金額の欄にチャージ金額を入れる" + rowSep + "3. チャージボタンを押す"
	if !strings.Contains(doc, want) {
		t.Errorf("入れる行が、チャージボタンの前に無い:\n%s", doc)
	}
	if !strings.Contains(doc, "チャージする金額の欄に入れた値が表示される") {
		t.Errorf("入れた直後の期待結果が無い:\n%s", doc)
	}
}

// 値の条件が entry の中の decision にだけあっても、entry が処理を始めない通信の失敗のテストケースに、入れる行を足す。
// 経路の記録は decision を持たないが、操作は入れた値を送っている。アプリの範囲のテストデータにも、そのテストケースの行が出る。
func TestInputRowsWhenRequestNotDelivered(t *testing.T) {
	src := strings.NewReplacer(
		"shape 端末の中 { }", "shape 端末の中 { }\nshape 通信 { fail 未到達 not applied }",
		"system サーバー as 端末の中 {", "system サーバー as 通信 {",
		"          when fail 上限超過 { move 状態: 送信中 to 入力中 }", "          when fail 上限超過 { move 状態: 送信中 to 入力中 }\n          when fail 未到達 { move 状態: 送信中 to 入力中 }",
		"  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }", "  case サーバー.確かめる is 超える { scenario 上限で断る { e2e } }\n  case サーバー.チャージする is 未到達 { scenario 届かない }",
	).Replace(inputRowsSpec)
	m := buildSrc(t, src)
	found := false
	for _, sq := range m.seqs {
		if sq.scen.Name != "届かない" {
			continue
		}
		for _, p := range m.casePaths(sq) {
			_, cells, _, _ := m.testCaseRows(sq, p, nil)
			if cells == nil {
				continue
			}
			found = true
			if !strings.Contains(cells[0], "2. チャージする金額の欄にチャージ金額を入れる") {
				t.Errorf("通信の失敗のテストケースに、入れる行が無い:\n%s", cells[0])
			}
		}
	}
	if !found {
		t.Fatal("テストケース「届かない」が無い")
	}
	if doc := renderScoped(t, src, "アプリ", (*Model).valueTestsDoc); !strings.Contains(doc, "| 3 | エラー「未到達」を返す | 10 |") {
		t.Errorf("通信の失敗のテストケースの行が無い:\n%s", doc)
	}
}

// 番号の振り直しと、戻ったときの文。
func TestInsertInputRows(t *testing.T) {
	in := inputRows{
		actions: []string{"1. 起動する", "2. 押す", "3. 手順3の画面へ進む", "4. 戻る"},
		expects: []string{"", "手順" + stepRefText(2) + "で始めた送信", "", ""},
		pre:     []preCond{{text: "手順" + stepRefText(2) + "で始めた呼び出しの結果", row: 3}},
		state:   strings.Join([]string{"", "a", "", "b"}, rowSep),
		trig:    3,
		ra:      rowsAt{at: []int{-1, -1, -1, 0}},
	}
	steps := []inputStep{{before: 2, field: "金額の欄", item: "金額", text: "金額の欄に金額を入れる", shown: "金額の欄に入れた値が表示される"}}
	kept := []inputKept{{at: 4, field: "金額の欄", item: "金額", from: 2}}
	r := insertInputRows(in, steps, kept)
	// 目印の無い「手順3」（describe に書いた文字）は、読み替えない
	wantActions := []string{"1. 起動する", "2. 金額の欄に金額を入れる", "3. 押す", "4. 手順3の画面へ進む", "5. 戻る"}
	if !reflect.DeepEqual(r.actions, wantActions) {
		t.Errorf("手順:\n got %v\nwant %v", r.actions, wantActions)
	}
	if !reflect.DeepEqual(r.ra.renum, []int{1, 3, 4, 5}) {
		t.Errorf("番号の対応: %v", r.ra.renum)
	}
	if resolveStepRefs(r.expects[2], r.ra.renum) != "手順3で始めた送信" || r.expects[4] != "金額の欄に手順2で入れた金額が表示されている" {
		t.Errorf("期待結果: %q", r.expects)
	}
	if r.pre[0].row != 4 || resolveStepRefs(r.pre[0].text, r.ra.renum) != "手順3で始めた呼び出しの結果" {
		t.Errorf("事前条件: %+v", r.pre[0])
	}
	if r.trig != 4 || !reflect.DeepEqual(r.ra.at, []int{-1, -1, -1, -1, 0}) {
		t.Errorf("トリガーの行 %d、位置 %v", r.trig, r.ra.at)
	}
	if r.state != strings.Join([]string{"", "", "a", "", "b"}, rowSep) {
		t.Errorf("事後条件: %q", r.state)
	}
}

// 画面の仕様書は、画面の行の下に、入力欄を子の項目として、入れ子の画面より先に、書いた順に並べる（2026-12-29）。
func TestScreensDocInputs(t *testing.T) {
	m := buildSrc(t, inputRowsSpec)
	_, data, err := view.Render(m.screensDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "- チャージの画面\n  - 入力欄: チャージする金額の欄（チャージ金額）\n") {
		t.Errorf("画面の仕様書に入力欄が無い:\n%s", data)
	}
}

// テスト仕様書のテストケース（caseOf）は、差し込んだ入れる行を、差し込む前の番号のまま持つ。テストデータの表が読む。
func TestCaseInputs(t *testing.T) {
	m := buildSrc(t, inputRowsSpec)
	n := 0
	for _, sq := range m.seqs {
		for _, c := range m.casesOf(sq) {
			n++
			want := []inputStep{{before: 2, field: "チャージする金額の欄", item: "チャージ金額", text: "チャージする金額の欄にチャージ金額を入れる", shown: "チャージする金額の欄に入れた値が表示される"}}
			if !reflect.DeepEqual(c.inputs, want) {
				t.Errorf("%s: 入れる行 %+v", sq.scen.Name, c.inputs)
			}
			if !reflect.DeepEqual(c.renum, []int{1, 3}) {
				t.Errorf("%s: 番号の対応 %v", sq.scen.Name, c.renum)
			}
		}
	}
	if n == 0 {
		t.Error("テストケースが無い")
	}
}
