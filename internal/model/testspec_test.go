package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// シナリオテスト仕様書は、経路1本を1件にする。前提、ほかのsystemの呼び出しごとの結果、期待する結果と状態の変更を、
// 経路から導く。
func TestTestSpec(t *testing.T) {
	src := `actor 利用者
shape 外 { }
shape 中 { }
system 倉庫 as 外 {
  entity 在庫 {
    state 状態: ある | 引き当て済み
  }
  operation 引き当てる command(在庫: 在庫) {
    result 引き当てた { move 在庫.状態: ある to 引き当て済み }
    fail 在庫が無い
  }
  operation 調べる query {
    result 調べた
  }
}
system 通知 as 外 {
  operation 知らせる query { }
}
system 店 as 中 {
  entity 注文 {
    state 状況: 受付 | 確定
    many 明細 {
      state 状態: 仮 | 済み
    }
  }
  entry 注文を確定する command by 利用者 {
    given 注文: 注文 "指定された注文"
    given 在庫: 倉庫.在庫 "注文の商品の在庫"
    when 注文.状況 is 確定 { fail 確定できない }
    when 注文.状況 is 受付 { }
    when none 注文.明細.状態 is 仮 { fail 明細が無い }
    when any 注文.明細.状態 is 仮 { }
    call 倉庫.調べる()
    call 急ぎかを見る {
      when result 急ぎ { send 通知.知らせる() }
      when result ふつう { }
    }
    call 倉庫.引き当てる(在庫) {
      when result 引き当てた { }
      when fail 在庫が無い { fail 在庫切れ }
    }
    move all 注文.明細.状態: 仮 to 済み
    move 注文.状況: 受付 to 確定
    result 確定した
  }
}
usecase 注文の確定 {
  from 店.注文を確定する
  case 注文.状況 is 確定 { scenario 確定済みの注文を確定しようとする }
  case 注文.状況 is 受付 {
    case none 注文.明細.状態 is 仮 { scenario 明細の無い注文を確定しようとする }
    case any 注文.明細.状態 is 仮 {
      case 倉庫.引き当てる is 在庫が無い { scenario 在庫切れで断念する }
      case 倉庫.引き当てる is 引き当てた { scenario 在庫を引き当てて確定する }
    }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var got string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			if err != nil {
				t.Fatal(err)
			}
			got = string(data)
		}
	}
	for _, want := range []string{
		// manyについての条件は、件数の言い方で書く。
		// テストケースの表。1つのシナリオに経路が複数あれば、枝番を付ける。
		"| 番号 | シナリオ | 事前条件 | 手順 | 期待結果 | 事後条件 |",
		// 1つのセルに4個以上の事前条件がある節は、記号の表にする。同じものについての条件に、同じ文字を振る。
		// ほかのsystemが返す結果も、事前条件。同じ呼び出しの結果に、同じ文字が振られる。
		"| A1 | 状態「注文.状況」が「確定」 |\n| A2 | 状態「注文.状況」が「受付」 |\n| B1 | 状態「注文.明細.状態」が「仮」のものが1件も無い |\n| B2 | 状態「注文.明細.状態」が「仮」のものが1件以上ある |\n| C1 | 「急ぎかを見る」の結果が「急ぎ」 |\n| C2 | 「急ぎかを見る」の結果が「ふつう」 |\n| D1 | 倉庫の「引き当てる」の呼び出しがエラー「在庫が無い」を返す |",
		"| 1 | 確定済みの注文を確定しようとする | A1 | 1. 注文を確定する | エラー「確定できない」を返す | 変わらない |",
		"| 2 | 明細の無い注文を確定しようとする | A2・B1 | 1. 注文を確定する | エラー「明細が無い」を返す | 変わらない |",
		// 送信と、相手のstateを変える呼び出しは、操作のあとで成り立っていること。事後条件に、経路の順に書く。
		"| 3-1 | 在庫切れで断念する | A2・B2・C1・D1 | 1. 注文を確定する | エラー「在庫切れ」を返す | - 通知に「知らせる」を送ってある<br>- 倉庫の「引き当てる」を呼び出してある |",
		// 呼び出し先が変えるstateは、呼び出した側の名前で書く。成功の結果が1つの呼び出し（調べる、引き当てる）は、書かない。
		// 記録の変化を先に、呼び出したことを後に書く。
		"| 4-2 |  | A2・B2・C2 | 1. 注文を確定する | 「確定した」を返す | - 状態「在庫.状態」が「引き当て済み」になる<br>- 状態「注文.明細.状態」が「仮」のものが全部「済み」になる<br>- 状態「注文.状況」が「確定」になる<br>- 倉庫の「引き当てる」を呼び出してある |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
}

// manyのstateの、事前条件のデータの集合を、条件の文にする。値ごとに「0件か、1件以上か」をビットで持つ。
func TestOriginText(t *testing.T) {
	st := &syntax.State{Name: "状態"}
	for _, name := range []string{"未出庫", "出庫済み", "返品"} {
		st.Values = append(st.Values, &syntax.Value{Name: name})
	}
	v := &fvar{st: st, many: true}
	set := func(ok func(mask int) bool) map[int]bool {
		out := map[int]bool{}
		for mask := 0; mask < 8; mask++ {
			if ok(mask) {
				out[mask] = true
			}
		}
		return out
	}
	for _, c := range []struct {
		name string
		set  map[int]bool
		want string
		ok   bool
	}{
		{"どの値でもよい", set(func(int) bool { return true }), "", true},
		{"出庫済みがあり、未出庫が無い", set(func(m int) bool { return m&2 != 0 && m&1 == 0 }),
			"状態「明細.状態」が「出庫済み」のものが1件以上ある\n状態「明細.状態」が「未出庫」のものが1件も無い", true},
		{"出庫済みがあり、未出庫か返品がある", set(func(m int) bool { return m&2 != 0 && m&5 != 0 }),
			"状態「明細.状態」が「出庫済み」のものが1件以上ある\n状態「明細.状態」が「未出庫」か「返品」のものが1件以上ある", true},
		{"ちょうど1つの値だけがある", set(func(m int) bool { return m == 1 || m == 2 }), "", false},
	} {
		got, ok := originText("明細.状態", v, c.set)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q, %v になった。%q, %v のはず", c.name, got, ok, c.want, c.ok)
		}
	}
}

// シナリオテスト仕様書は、見ているsystemで、切り口が変わる。
// 見ているテスト対象のsystemは、中身をたどる。テスト対象外のsystemは、結果を返す相手として扱う。
func TestTestSpecScope(t *testing.T) {
	src := `actor 利用者
shape 外 { fail 届かない not applied }
shape 中 { }
system 通知 as 外 {
  operation 知らせる query { }
}
system サーバー as 外 {
  entity 枠 {
    state 状況: 空き { describe "枠が空いている" } | 予約済み { describe "枠が予約されている" }
  }
  entry 予約する command by アプリ {
    given 枠: 枠 "選んだ枠"
    when 枠.状況 is 予約済み { fail 予約済みだった }
    when 枠.状況 is 空き {
      move 枠.状況: 空き to 予約済み
      send 通知.知らせる()
      result 予約できた
    }
  }
}
system アプリ as 中 {
  screen 確認 {
    on 押す by 利用者 {
      call サーバー.予約する() {
        when result 予約できた { show "予約できた、と表示する" }
        when fail 予約済みだった { show "先に予約された、と表示する" }
        when fail 届かない { show "通信できない、と表示する" }
      }
    }
  }
}
usecase 予約 {
  from アプリ.確認.押す
  case サーバー.予約する is 予約できた { scenario 予約する }
  case サーバー.予約する is 予約済みだった { scenario 先に予約されている }
  case サーバー.予約する is 届かない { scenario 通信できない }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	render := func(scope ...string) string {
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		for _, d := range m.Views() {
			if d.ID == "scenario-tests" {
				_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
		}
		return ""
	}
	for _, c := range []struct {
		name  string
		scope []string
		want  []string
		not   []string
	}{
		{"全体で見る", nil, []string{
			// サーバーの中をたどる。サーバーが返す結果ではなく、データの前提になる。変更も出る。
			// テスト対象外への送信は、操作をした人には見えない。事後条件に書く。
			"| 1 | 予約する |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  | 枠が空いている | 2. 押す | 予約できた、と表示する | - 枠が予約されている<br>- 通知に「知らせる」を送ってある |",
			"| 2 | 先に予約されている |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  | 枠が予約されている | 2. 押す | 先に予約された、と表示する | 変わらない |",
			// 呼び出しが届かないことは、データでは起こせない。前提に書く。
			"| 3 | 通信できない |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  | サーバーの「予約する」の呼び出しがエラー「届かない」を返す |",
		}, []string{"ほかのシステムの呼び出し"}},
		{"アプリから見る", []string{"アプリ"}, []string{
			// サーバーは、結果を返す相手。サーバーの中の変更は、出ない。
			// サーバーが返す結果は、事前条件に書く。成功の結果が1つしか無い呼び出しが、それを返すことは書かない。
			"| 1 | 予約する |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  |  | 2. 押す | 予約できた、と表示する | サーバーの「予約する」を呼び出してある |",
			"| 2 | 先に予約されている |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  | サーバーの「予約する」の呼び出しがエラー「予約済みだった」を返す | 2. 押す |",
			"| 3 | 通信できない |  | 1. 起動からの手順を導けなかった。事前条件の状態を作ってから次の操作をする |",
			"|  |  | サーバーの「予約する」の呼び出しがエラー「届かない」を返す | 2. 押す |",
		}, []string{"枠が空いている", "通知に「知らせる」", "ほかのシステムの呼び出し"}},
		{"サーバーから見る", []string{"サーバー"}, []string{
			// アプリは、呼び出してくる相手。操作は、アプリからの呼び出し。期待は、返す結果。
			"| 1 | 予約する | 枠が空いている | 1. アプリが予約する | 「予約できた」を返す | - 枠が予約されている<br>- 通知に「知らせる」を送ってある |",
			"| 2 | 先に予約されている | 枠が予約されている | 1. アプリが予約する | エラー「予約済みだった」を返す | 変わらない |",
		}, []string{"通信できない", "と表示する"}}, // 呼び出しが届かない経路は、サーバーのテストケースにならない
	} {
		got := render(c.scope...)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %q が出力に無い。出力:\n%s", c.name, want, got)
			}
		}
		for _, not := range c.not {
			if strings.Contains(got, not) {
				t.Errorf("%s: %q が出力にある。出力:\n%s", c.name, not, got)
			}
		}
	}
	if err := m.SetScope([]string{"無い"}); err == nil {
		t.Errorf("furumospecに無いsystemを渡して、エラーにならない")
	}
}

// 1つのセルに入る事前条件が多い節では、事前条件を別の表に書いて、記号で参照する。少なければ、表を作らない。
func TestPreSymbols(t *testing.T) {
	few := []numConds{{"1", []preCond{{about: "枠.状況", text: "枠が空いている", row: 0}}, 1}}
	if _, symbols := preSymbols(few); symbols != nil {
		t.Errorf("事前条件が少ないのに、記号を振った")
	}
	conds := func(coupon string) []preCond {
		return []preCond{
			{"トークン.状態", "トークンが有効", 0, false, false, nil, nil, false, nil, ""},
			{"権限.有無", "権限がある", 0, false, false, nil, nil, false, nil, ""},
			{"注文.出庫依頼.状況", "出庫済みのものが1件以上ある", 0, false, false, nil, nil, false, nil, ""},
			{"クーポン", "クーポンを" + coupon, 0, false, false, nil, nil, false, nil, ""},
		}
	}
	cases := []numConds{{"1-1", conds("使った"), 1}, {"1-2", conds("使っていない"), 1}}
	tbl, symbols := preSymbols(cases)
	if symbols == nil {
		t.Fatalf("事前条件が多いのに、記号を振らない")
	}
	// 同じものについての条件に、同じ文字を振る。
	want := [][]string{{"A1", "トークンが有効"}, {"B1", "権限がある"}, {"C1", "出庫済みのものが1件以上ある"}, {"D1", "クーポンを使った"}, {"D2", "クーポンを使っていない"}}
	if fmt.Sprint(tbl.Rows) != fmt.Sprint(want) {
		t.Errorf("表=\n%v\nwant\n%v", tbl.Rows, want)
	}
	if cell := preCell(symbols, cases[1]); cell != "A1・B1・C1・D2" {
		t.Errorf("セル= %q, want A1・B1・C1・D2", cell)
	}
}

// usecaseのトリガーがentryで、呼び出す側が同じfurumospecのsystem（actorではない）のとき。
// 全体を見ると、呼び出す側もテスト対象に入る。それでも、呼び出す側は操作をする側として扱う。
// 手順は、呼び出す側とentryの文。期待結果は、entryが返す結果。entryが返す結果は、事前条件に書かない。
func TestTestSpecEntryCalledBySystem(t *testing.T) {
	src := `shape 中 { }
shape 外 { fail 届かない }
system アプリ as 中 { }
system 決済 as 外 {
  operation 請求する query { result 請求できた }
}
system サーバー as 外 {
  entity 注文 { state 状況: 受付 | 済み }
  entry 支払う command by アプリ {
    given 注文: 注文 "支払う注文"
    when 注文.状況 is 済み { fail 支払い済み }
    when 注文.状況 is 受付 {
      call 決済.請求する() {
        when result 請求できた { }
        when fail 届かない { fail 一時的に利用できない }
      }
      move 注文.状況: 受付 to 済み
      result 支払えた
    }
  }
}
usecase 支払う {
  from サーバー.支払う
  case 注文.状況 is 受付 {
    case 決済.請求する is 請求できた { scenario 支払う }
    case 決済.請求する is 届かない { scenario 決済に届かない }
  }
  case 注文.状況 is 済み { scenario 支払い済み }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	docs := map[string]string{}
	for _, d := range m.Views() {
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		docs[d.ID] = string(data)
	}
	for _, want := range []string{
		"| 1 | 支払う | 状態「注文.状況」が「受付」 | 1. アプリが支払う | 「支払えた」を返す | 状態「注文.状況」が「済み」になる |",
		"| 2 | 決済に届かない | - 状態「注文.状況」が「受付」<br>- 決済の「請求する」の呼び出しがエラー「届かない」を返す | 1. アプリが支払う | エラー「一時的に利用できない」を返す | 変わらない |",
		"| 3 | 支払い済み | 状態「注文.状況」が「済み」 | 1. アプリが支払う | エラー「支払い済み」を返す | 変わらない |",
	} {
		if !strings.Contains(docs["scenario-tests"], want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, docs["scenario-tests"])
		}
	}
	if strings.Contains(docs["scenario-tests"], "サーバーの「支払う」の呼び出し") {
		t.Errorf("起点のentryが返す結果が、事前条件に出ている:\n%s", docs["scenario-tests"])
	}
	// シーケンス図では、呼び出す側を、actorと同じく、いちばん左に置く。
	for _, d := range m.Views() {
		if d.ID != "sequences" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "mermaid"})
		if !strings.Contains(string(data), "sequenceDiagram\n  participant p0 as アプリ\n") {
			t.Errorf("呼び出す側が、いちばん左に無い:\n%s", data)
		}
	}
}

// maybe appliedのfailには、呼び出し先が処理をしていない経路と、処理をしたあとに失敗が返る経路がある。
// どちらの経路も、呼び出しが失敗を返すことを、事前条件に書く。書かないと、手順と事前条件が成功の経路と同じになる。
func TestTestSpecMaybeApplied(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 外 { fail 成否が分からない maybe applied }
system サーバー as 外 {
  entity 枠 { state 状況: 空き { describe "枠が空いている" } | 予約済み { describe "枠が予約されている" } }
  entry 取り消す command by アプリ {
    given 枠: 枠 "取り消す枠"
    when 枠.状況 is 空き { result 取り消し済みだった }
    when 枠.状況 is 予約済み {
      move 枠.状況: 予約済み to 空き
      result 取り消した
    }
  }
}
system アプリ as 中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 取り消し }
  screen 取り消し {
    state 表示: 確認 { show "取り消すボタンが表示される" } | 失敗 { show "取り消せなかったと表示される" }
    on 取り消すを押す by 利用者 {
      describe "取り消すボタンを押す"
      when 表示 is 失敗 { ignore }
      when 表示 is 確認 {
        call サーバー.取り消す() {
          when result 取り消した { }
          when result 取り消し済みだった { }
          when fail 成否が分からない { move 表示: 確認 to 失敗 }
        }
        go exit
      }
    }
  }
}
usecase 取り消す by 利用者 {
  from アプリ.取り消し.取り消すを押す
  case 表示 is 確認 {
    case サーバー.取り消す is 取り消した | 取り消し済みだった { scenario 取り消す }
    case サーバー.取り消す is 成否が分からない { scenario 成否が分からない }
  }
  case 表示 is 失敗 { untested "押しても何も起きない" }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var doc string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			doc = string(data)
		}
	}
	// 処理をしたあとの失敗は、処理をしていない失敗と、文を分ける。
	// E2Eテストでは、サーバーのデータ（枠）は、始める前に準備するので、手順の1行目の事前条件に書く。
	fail := "サーバーの「取り消す」の呼び出しがエラー「成否が分からない」を返す"
	applied := "サーバーが「取り消す」を処理したあとで、呼び出しがエラー「成否が分からない」を返す"
	for _, want := range []string{
		"|  |  | " + fail + " | 2. 取り消すボタンを押す |",
		"|  | 枠が空いている | 1. 起動する | 1. 画面「取り消し」へ遷移する<br>2. 取り消すボタンが表示される |  |\n|  |  | " + applied + " | 2. 取り消すボタンを押す |",
		"|  | 枠が予約されている | 1. 起動する | 1. 画面「取り消し」へ遷移する<br>2. 取り消すボタンが表示される |  |\n|  |  | " + applied + " | 2. 取り消すボタンを押す | 取り消せなかったと表示される | 枠が空いている |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, doc)
		}
	}
	render := func(scope ...string) string {
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		for _, d := range m.Views() {
			if d.ID == "scenario-tests" {
				_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
				return string(data)
			}
		}
		return ""
	}
	// アプリから見るときは、呼び出し先を差し替える。処理をしたかどうかを区別せず、同じ中身の経路として1件にまとまる。
	app := render("アプリ")
	if strings.Contains(app, "処理をしたあとで") || strings.Count(app, fail) != 1 {
		t.Errorf("アプリから見る仕様書で、成否が分からない経路が1件にまとまらない:\n%s", app)
	}
	// サーバーから見るときは、結果を返したあとで応答が届かなかった経路を、テストケースにしない。
	srv := render("サーバー")
	if strings.Contains(srv, "成否が分からない") {
		t.Errorf("サーバーから見る仕様書に、応答が届かなかった経路が載っている:\n%s", srv)
	}
	for _, want := range []string{"「取り消した」を返す", "「取り消し済みだった」を返す"} {
		if !strings.Contains(srv, want) {
			t.Errorf("サーバーから見る仕様書に %q が無い:\n%s", want, srv)
		}
	}
}

// manyの子のmoveの事後条件は、値のdescribeが全部あれば、describeで書く。furumospecの名前を出さない。
func TestManyMoveUsesDescribe(t *testing.T) {
	m := buildSrc(t, `shape 中 { }
system 窓口 as 中 { }
system 倉庫 as 中 {
  entity 注文 { many 明細 { state 状態: 仮 { describe "仮の明細"; external "加わる" } | 済み { describe "確定した明細" } } }
  entry 確定する command by 窓口 { describe "確定する"; given 注文: 注文 "注文"
    move all 注文.明細.状態: 仮 to 済み
    result 確定した }
}
usecase 確定 { from 倉庫.確定する { scenario 確定する } }
`)
	if err := m.SetScope([]string{"倉庫"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 仮の明細の全部が確定した明細になる |") {
		t.Errorf("事後条件が describe で書かれていない:\n%s", doc)
	}
}

// 外からの呼び出しごとに行を分けた仕様書で、判断の条件（始める前のデータの条件）は、1行目に書く。
// 前は最後の行に書いていて、1つ目の呼び出しの中の判断の条件が、2つ目の呼び出しの時点の条件に読めた。
func TestDecisionCondOnFirstRow(t *testing.T) {
	m := buildSrc(t, `shape 中 { }
system 係 as 中 { }
system 倉庫 as 中 {
  entity 棚 { external "この題材の操作では作らない" }
  decision 出せるかを確かめる() { describe "出せるかを確かめる"; result 出せる; fail 物が無い }
  entry 一つ減らす command by 倉庫窓口 { describe "一つ減らす"; given 棚: 棚 "減らす棚"
    call 出せるかを確かめる() { when result 出せる { result 減らした } when fail 物が無い { fail 物が無い } }
  }
  entry 残りを見る query by 倉庫窓口 { describe "残りを見る"; given 棚: 棚 "見る棚"; result 見た }
}
system 倉庫窓口 as 中 {
  entry 出す command by 係 { describe "一つ出す"
    call 倉庫.一つ減らす() { when result 減らした { } when fail 物が無い { fail 出せない } }
    call 倉庫.残りを見る() { when result 見た { result 出した } }
  }
}
values 数 {
  item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  倉庫.出せるかを確かめる is 出せる when 数 >= 1
  倉庫.出せるかを確かめる is 物が無い when 数 is 0
}
usecase 出す {
  from 倉庫窓口.出す {
    case 倉庫.一つ減らす is 減らした { scenario 出す }
    case 倉庫.一つ減らす is 物が無い { scenario 出せない }
  }
}
`)
	if err := m.SetScope([]string{"倉庫"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 1 | 出す | 数が1以上 | 1. 倉庫窓口が一つ減らす |") {
		t.Errorf("判断の条件が1行目に無い:\n%s", doc)
	}
}
