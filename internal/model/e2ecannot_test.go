package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテストのテストケースを、探す前に実行不可能と判定する（e2ecannot.go）。ネットショップの見本の「返品を申し込んで注文の画面に
// 戻ると集荷を待っていると出る」の形を、探し尽くせる大きさにしたもの。注文の画面を「返品できる」のまま離れることを求め、
// 「返品できる」にするのは、詳細を読むが「返品できた」を返す分岐だけ。届いていない注文の記録では、その結果にならない。
const e2eCannotSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未着 { describe "届いていない注文" } | 届いた { describe "届いた注文" } }
  entry 詳細を読む query() by アプリ {
    given 品: 注文 "見る注文"
    when 品.状況 is 届いた { result 返品できた }
    when 品.状況 is 未着 { result まだだった }
  }
  entry 返品する query() by アプリ {
    given 対象: 注文 "返品する注文"
    when 対象.状況 is 届いた { result 受け付けた }
    when 対象.状況 is 未着 { result 断った }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される" } | 返品できる { show "返品するボタンが表示される" } | 未着 { show "まだ届いていないと表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      describe "注文を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.詳細を読む() {
        when result 返品できた { move 表示: 読み込み中 to 返品できる }
        when result まだだった { move 表示: 読み込み中 to 未着 }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 返品へ進む by 人 { describe "返品へ進む"; when 表示 is 返品できる { go push 返品 } when 表示 is まだ | 読み込み中 | 未着 | 失敗 { ignore } }
  }
  screen 返品 {
    describe "返品の画面"
    on 申し込む by 人 {
      describe "申し込む"
      call サーバー.返品する() {
        when result 受け付けた { go back }
        when result 断った { show "返品できないと表示される" }
        when fail 通信できない { show "申し込めなかったと表示される" }
      }
    }
  }
}
usecase 返品する by 人 {
  from アプリ.返品.申し込む {
    case 注文.表示 is 返品できる { scenario 返品を申し込む { e2e } }
  }
}
`

// この題材では、断られると返品の画面に残り、注文の画面へ戻らない。別の画面から戻る経路の case は、戻った経路だけを分けるので、
// 届いていない注文の経路は、もともと無い。そこで、テストケースの記録（e2eCtx）を直接作って、判定と、探し尽くした探索を比べる。
// 経路からE2Eテストの仕様書までを通して検証するのは、TestE2ECannotFromPaths。
func TestE2ECannotBeforeSearch(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", e2eCannotSrc)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d)
		}
	}
	var sq *sequence
	for i := range m.seqs {
		if m.seqs[i].scen.Name == "返品を申し込む" {
			sq = &m.seqs[i]
		}
	}
	if sq == nil {
		t.Fatal("シナリオが無い")
	}
	var st *syntax.State
	for _, e := range m.Systems["サーバー"].Decl.Items {
		if ent, ok := e.(*syntax.Entity); ok {
			for _, it := range ent.Items {
				if s, ok := it.(*syntax.State); ok && s.Name == "状況" {
					st = s
				}
			}
		}
	}
	if st == nil {
		t.Fatal("注文の状況が無い")
	}
	for i, v := range st.Values {
		e := &e2eCtx{m: m, origin: map[*syntax.State]map[int]bool{st: {i: true}}, limit: 1 << 20}
		cannot := m.e2eCannot(*sq, e)
		r := m.computeStepsWith(*sq, e)
		if r.capped != 0 {
			t.Fatalf("%s: 探し尽くせなかった", v.Name)
		}
		if cannot == r.ok || cannot != (v.Name == "未着") {
			t.Errorf("%s: 判定は作れない=%v、探索は見つけた=%v。作れないのは、届いていない注文だけのはず", v.Name, cannot, r.ok)
		}
	}
}

// 断られたときも注文の画面へ戻る形（ネットショップの見本と同じ）。経路の検査は、離れたときの値を、読んだサーバーのデータと
// 関係づけないので、届いていない注文の経路も残る。その経路は、探す前の判定が外し、E2Eテストの仕様書には、届いた注文の1件だけが載る。
// アプリのテストの仕様書には、断られた経路も載る（表示しているあいだに記録が変わる場合を、アプリのテストでは検証する）。
func TestE2ECannotFromPaths(t *testing.T) {
	src := strings.Replace(e2eCannotSrc, `when result 断った { show "返品できないと表示される" }`, `when result 断った { show "返品できないと表示される"; go back }`, 1)
	m := buildE2E(t, src)
	for i := range m.seqs {
		if sq := m.seqs[i]; sq.scen.Name == "返品を申し込む" {
			if n := len(m.casePaths(sq)); n != 2 {
				t.Errorf("経路の数が %d。届いた注文と届いていない注文の2本のはず", n)
			}
		}
	}
	doc := testsText(t, m)
	if !strings.Contains(doc, "| 1 | 返品を申し込む | 届いた注文 |") || strings.Contains(doc, "| 2 |") || strings.Contains(doc, "届いていない注文") {
		t.Errorf("E2Eテストの仕様書が、届いた注文の1件でない:\n%s", doc)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if doc := testsText(t, m); !strings.Contains(doc, "「断った」を返す") {
		t.Errorf("アプリの側の仕様書に、断られた経路が無い:\n%s", doc)
	}
}

// ユースケースのトリガーの画面に、画面のstateの値を求めないシナリオ（返品の画面の申し込むを押す、とだけ書く）。
// 返品の画面へ行くgoは、注文の画面が「返品できる」のときだけ起きる。その値が作れない記録（届いていない注文）では、
// 返品の画面に行けないので、探す前に実行不可能と判定する。前は、求める値が無いので判定せず、探し尽くしていた。
func TestE2ECannotScreen(t *testing.T) {
	src := strings.Replace(e2eCannotSrc, "case 注文.表示 is 返品できる { scenario 返品を申し込む { e2e } }", "scenario 返品を申し込む { e2e }", 1)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d)
		}
	}
	var sq *sequence
	for i := range m.seqs {
		if m.seqs[i].scen.Name == "返品を申し込む" {
			sq = &m.seqs[i]
		}
	}
	if sq == nil {
		t.Fatal("シナリオが無い")
	}
	var st *syntax.State
	for _, e := range m.Systems["サーバー"].Decl.Items {
		if ent, ok := e.(*syntax.Entity); ok {
			for _, it := range ent.Items {
				if s, ok := it.(*syntax.State); ok && s.Name == "状況" {
					st = s
				}
			}
		}
	}
	for i, v := range st.Values {
		e := &e2eCtx{m: m, origin: map[*syntax.State]map[int]bool{st: {i: true}}, limit: 1 << 20}
		cannot := m.e2eCannot(*sq, e)
		r := m.computeStepsWith(*sq, e)
		if r.capped != 0 {
			t.Fatalf("%s: 探し尽くせなかった", v.Name)
		}
		if cannot == r.ok || cannot != (v.Name == "未着") {
			t.Errorf("%s: 判定は作れない=%v、探索は見つけた=%v。作れないのは、届いていない注文だけのはず", v.Name, cannot, r.ok)
		}
	}
}

// 画面のstateを、値の中のstateで分けた形（ネットショップの見本の注文の画面の、取消状態 と 注文の状況 と同じ）。
// 申込 を 確認中 にするmoveは、状況 が 返品できる のときだけ起きる。返品できる は、詳細を読むが「返品できた」を返す分岐の中の
// moveで、親の値に入るときにだけ決まる。届いていない注文の記録では、どちらも作れないので、探す前に実行不可能と判定する。
// 前は、moveを囲むwhenを見ず、申込 の遷移元 なし（初期値）から 確認中 を作れるものとして、探し尽くしていた。
func TestE2ECannotNestedGuard(t *testing.T) {
	src := `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未着 { describe "届いていない注文" } | 届いた { describe "届いた注文" } }
  entry 詳細を読む query() by アプリ {
    given 品: 注文 "見る注文"
    when 品.状況 is 届いた { result 返品できた }
    when 品.状況 is 未着 { result まだだった }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    state 読み込み状態: まだ { show "読み込み中と表示される" }
      | 読み込み中 { show "読み込み中と表示される" }
      | 済み {
          describe "注文を読み込んだ"
          state 状況: 返品できる { show "返品を始めるボタンが表示される" } | 未着 { show "まだ届いていないと表示される" }
          state 申込: なし { describe "返品を始めていない" } | 確認中 { show "返品へ進むボタンが表示される" }
        }
      | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 読み込み状態 is まだ {
      describe "注文を読み込む"
      move 読み込み状態: まだ to 読み込み中
      call サーバー.詳細を読む() {
        when result 返品できた { move 読み込み状態: 読み込み中 to 済み { 状況 = 返品できる } }
        when result まだだった { move 読み込み状態: 読み込み中 to 済み { 状況 = 未着 } }
        when fail 通信できない { move 読み込み状態: 読み込み中 to 失敗 }
      }
    }
    on 返品を始める by 人 {
      describe "返品を始める"
      when 読み込み状態 is 済み {
        when 申込 is 確認中 { ignore }
        when 申込 is なし {
          when 状況 is 返品できる { move 申込: なし to 確認中 }
          when 状況 is 未着 { ignore }
        }
      }
      when 読み込み状態 is まだ | 読み込み中 | 失敗 { ignore }
    }
    on 返品へ進む by 人 {
      describe "返品へ進む"
      when 読み込み状態 is 済み {
        when 申込 is 確認中 { go push 返品 }
        when 申込 is なし { ignore }
      }
      when 読み込み状態 is まだ | 読み込み中 | 失敗 { ignore }
    }
  }
  screen 返品 { describe "返品の画面" }
}
usecase 返品する by 人 {
  from アプリ.注文.返品へ進む {
    case 申込 is 確認中 { scenario 返品へ進む { e2e } }
    case 申込 is なし { untested "何も起きない" }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d)
		}
	}
	var sq *sequence
	for i := range m.seqs {
		if m.seqs[i].scen.Name == "返品へ進む" {
			sq = &m.seqs[i]
		}
	}
	if sq == nil {
		t.Fatal("シナリオが無い")
	}
	var st *syntax.State
	for _, e := range m.Systems["サーバー"].Decl.Items {
		if ent, ok := e.(*syntax.Entity); ok {
			for _, it := range ent.Items {
				if s, ok := it.(*syntax.State); ok && s.Name == "状況" {
					st = s
				}
			}
		}
	}
	if st == nil {
		t.Fatal("注文の状況が無い")
	}
	for i, v := range st.Values {
		e := &e2eCtx{m: m, origin: map[*syntax.State]map[int]bool{st: {i: true}}, limit: 1 << 20}
		cannot := m.e2eCannot(*sq, e)
		r := m.computeStepsWith(*sq, e)
		if r.capped != 0 {
			t.Fatalf("%s: 探し尽くせなかった", v.Name)
		}
		if cannot == r.ok || cannot != (v.Name == "未着") {
			t.Errorf("%s: 判定は作れない=%v、探索は見つけた=%v。作れないのは、届いていない注文だけのはず", v.Name, cannot, r.ok)
		}
	}
}
