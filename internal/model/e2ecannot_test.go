package model

import (
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 通しのテストケースを、探す前に作れないと判定する（e2ecannot.go）。ネットショップの見本の「返品を申し込んで注文の画面に
// 戻ると集荷を待っていると出る」の形を、探し尽くせる大きさにしたもの。注文の画面を「返品できる」のまま離れることを求め、
// 「返品できる」にするのは、詳細を読むが「返品できた」を返す分岐だけ。届いていない注文の記録では、その結果にならない。
const e2eCannotSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 注文 { state 状況: 未着 { describe "届いていない注文" } | 届いた { describe "届いた注文" } }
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

// 経路の検査は、この題材では、届いていない注文のテストケースを、もともと通しに載せない（読んだ結果と離れたときの値を
// つないで外す）。そこで、テストケースの記録（e2eCtx）を直接作って、判定と、探し尽くした探索を比べる。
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
