package syntax

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestParseExample(t *testing.T) {
	src, err := os.ReadFile("testdata/order.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	f, errs := Parse("order.furumospec", string(src))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	var systems []string
	for _, it := range f.Items {
		if s, ok := it.(*System); ok {
			systems = append(systems, s.Name+" as "+s.Shape)
		}
	}
	got := strings.Join(systems, ", ")
	want := "決済 as ネットワーク越し, 注文サーバー as ネットワーク越し, アプリ as 端末の中"
	if got != want {
		t.Errorf("systems = %s, want %s", got, want)
	}
}

func TestParseForms(t *testing.T) {
	cases := map[string]string{
		"条件のorと括弧": `system A as S { on x by u {
			when (a is p | q or b is r) and c is s { ignore }
			when a is t and b is r or c is u { ignore }
		} }`,
		"manyについての条件": `system A as S { entry e command by u {
			invariant x.状態 is 済み implies none 注文.出庫依頼.状況 is 出庫済み
			when all 注文.出庫依頼.状況 is 返品 { }
			move all 注文.出庫依頼.状況: 出庫済み to 返品
			result 済んだ
		} }`,
		"名前だけで参照したscreen": `system A as S { screen 親 {
			state タブ: 一 { screen 子 } | 二 { screen 孫 { } }
		}
		screen 子 { } }`,
		"1行に複数の文":     `system A as S { on x by u { move a: p to q; call f(); go exit } }`,
		"複数行のアノテーション": "@note \"1行目\n        2行目 \\\"引用\\\"\"",
		"コメント": `// 先頭のコメント
			system A as S { // 行の終わりのコメント
				// on外したby u { ignore }
				on x by u { ignore } // ここも
			}`,
		"引数のあるentry": `system A as S { entry 消す command(鍵: 端末.鍵, 注文: 注文) by u idempotent { result 済んだ } }`,
		"shapeのfail": `shape S { fail a not applied
			fail b maybe applied
			fail c }`,
		"failの打ち消し": `system A as S { fail a { never "発生しない" } }`,
		"画面の入力欄": `system A as S { screen チャージ {
			input チャージ金額 "チャージする金額の欄"
			input チャージ.上限 "上限の欄"
		} }`,
		"usecase": `usecase U { from A.画面.押す
			case any 注文.出庫依頼.状況 is 出庫済み { }
			case A.操作 is 失敗 { scenario 失敗する }
			scenario 成功する }`,
	}
	for name, src := range cases {
		if _, errs := Parse(name, src); len(errs) > 0 {
			t.Errorf("%s: %v", name, errs[0])
		}
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"shapeの無いsystem", `system A { }`, "a shape written with as"},
		{"遷移元の無いmove", `system A as S { on x by u { move a: to q } }`, "source cannot be omitted"},
		{"名前の無いstate", `system A as S { entity E { state p | q } }`, "state needs a name"},
		{"byの無いon", `system A as S { on x { } }`, "a source written with by"},
		{"ブロックの無いwhen", `system A as S { on x by u { when a is p ignore } }`, "when needs a block"},
		{"resultかfailの文のブロック", `system A as S { entry e query by u { fail 届かない { fail 別の失敗 } } }`, "a block cannot be written on a result or fail statement"},
		{"場所の違う文", `system A as S { move a: p to q }`, "cannot be written inside system"},
		{"キーワードの名前", `system A as S { screen state { } }`, "is a keyword. to use it as a name, write it in backticks: `state`"},
		{"区切りの無い文", `system A as S { on x by u { ignore ignore } }`, "separated by a newline"},
		{"systemの直下の名前だけのscreen", `system A as S { screen 子 }`, "only inside a state value"},
		{"条件どうしの縦棒", `system A as S { on x by u { when a is p | b is q { } } }`, "when needs a block"},
		{"知らないアノテーション", `@memo "x"`, "there is no annotation"},
		{"閉じていない文字列", `@note "x`, "unterminated string"},
		{"閉じていないブロック", `system A as S {`, "missing \"}\""},
		{"policyの入れ子のstateの条件", `system A as S { policy P { when a is p { } } }`, "only a \"when fail\" block"},
		{"括弧の無いprocess", `system A as S { process f { } }`, "write \"( )\""},
		{"ブロックの無いインラインのcall", `system A as S { on x by u { call f } }`, "is inline"},
		{"括弧の無いdecision", "system A as S { decision 決める { result はい } }", "write \"( )\" after the decision"},
		{"引数のあるdecision", "system A as S { decision 決める(x) { result はい } }", "a decision takes no parameters. write the values it decides from as items in values"},
		{"decisionの中の手順", "system A as S { decision 決める() {\n result はい\n when a is p { }\n} }", "when cannot be written inside decision. a decision lists only describe, result and fail. to write steps, use process"},
		{"decisionの結果のブロック", "system A as S { decision 決める() { result はい { move a: p to q } } }", "a result or fail of a decision has no block"},
		{"欄の名前の無いinput", `system A as S { screen 画面 { input 金額 } }`, "input needs the field's name, in quotes"},
		{"画面の外のinput", `system A as S { on x by u { input 金額 "金額の欄" } }`, "input cannot be written inside"},
		{"画面の中のdecision", "system A as S { screen 画面 { decision 決める() { result はい } } }", "decision cannot be written inside screen"},
	}
	for _, c := range cases {
		_, errs := Parse(c.name, c.src)
		if len(errs) == 0 {
			t.Errorf("%s: エラーが報告されない", c.name)
			continue
		}
		if !strings.Contains(errs[0].Error(), c.want) {
			t.Errorf("%s: %qに%qが含まれない", c.name, errs[0].Error(), c.want)
		}
	}
}

func TestErrorPosition(t *testing.T) {
	_, errs := Parse("a.furumospec", "actor 利用者\n\nsystem A as S {\n  move a: p to q\n}\n")
	if len(errs) != 1 {
		t.Fatalf("errs = %v", errs)
	}
	if e := errs[0]; e.Line != 4 || e.Col != 3 {
		t.Errorf("位置= %d:%d, want 4:3", e.Line, e.Col)
	}
}

func TestRecovery(t *testing.T) {
	f, errs := Parse("a.furumospec", `system A as S {
  on x by u {
    move a: to q
    when a is p ignore
    go exit
  }
  screen state { }
  on y by u { ignore }
}
system B { }
actor 利用者
`)
	var lines []int
	for _, e := range errs {
		lines = append(lines, e.Line)
	}
	if got := fmt.Sprint(lines); got != "[3 4 7 10]" {
		t.Errorf("エラーの行= %s, want [3 4 7 10]。%v", got, errs)
	}
	if len(f.Items) != 2 {
		t.Fatalf("読めた宣言= %d個, want 2個", len(f.Items))
	}
	if sys := f.Items[0].(*System); len(sys.Items) != 2 {
		t.Errorf("Aの中の宣言= %d個, want 2個", len(sys.Items))
	}
}

func TestParseDescribe(t *testing.T) {
	f, errs := Parse("a.furumospec", `system A as 中 { entity 鍵 { state 登録: 無い { describe "端末に鍵が無い" } | 有る } }`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	st := f.Items[0].(*System).Items[0].(*Entity).Items[0].(*State)
	d, ok := st.Values[0].Items[0].(*Describe)
	if !ok || d.Text != "端末に鍵が無い" {
		t.Errorf("describeが読めていない: %#v", st.Values[0].Items)
	}
	// describeは、stateの値の中にだけ書ける。
	if _, errs := Parse("a.furumospec", `system A as 中 { entity 鍵 { describe "鍵" } }`); len(errs) == 0 {
		t.Errorf("entityの直下のdescribeが、エラーにならない")
	}
}

func TestParseUsecaseForms(t *testing.T) {
	f, errs := Parse("a.furumospec", `usecase U by 利用者 {
  from A.x { scenario 一つ目 }
  from A.y { case s is p { scenario 二つ目 } }
}`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	u := f.Items[0].(*Usecase)
	if u.By != "利用者" || len(u.Items) != 2 {
		t.Fatalf("usecaseが読めていない: %#v", u)
	}
	fr := u.Items[1].(*From)
	if !fr.HasBlock || strings.Join(fr.Path, ".") != "A.y" || len(fr.Items) != 1 {
		t.Errorf("fromのブロックが読めていない: %#v", fr)
	}
	// ブロックの無いfromも、今までどおり書ける。
	f, errs = Parse("a.furumospec", `usecase U { from A.x
  scenario 一つ目 }`)
	if len(errs) > 0 || f.Items[0].(*Usecase).Items[0].(*From).HasBlock {
		t.Errorf("ブロックの無いfromが読めていない: %v", errs)
	}
}

// input は、データ項目の名前（ブロックの名前を前に付けてもよい）と、欄の名前を持つ。最後に keep を書ける。
func TestParseInput(t *testing.T) {
	f, errs := Parse("a", `system A as S { screen チャージ {
		input チャージ.チャージ金額 "チャージする金額の欄"
		input 備考 "備考の欄" keep
		describe "チャージの画面"
	} }`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	sc := f.Items[0].(*System).Items[0].(*Screen)
	in, ok := sc.Items[0].(*Input)
	if !ok {
		t.Fatalf("input が読めない: %#v", sc.Items[0])
	}
	if strings.Join(in.Item, ".") != "チャージ.チャージ金額" || in.Label != "チャージする金額の欄" || in.Keep {
		t.Errorf("input の中身が違う: %#v", in)
	}
	if k, ok := sc.Items[1].(*Input); !ok || k.Label != "備考の欄" || !k.Keep {
		t.Errorf("keep を書いた input の中身が違う: %#v", sc.Items[1])
	}
	if len(sc.Items) != 3 {
		t.Errorf("keep のあとの describe が読めない: %d 個", len(sc.Items))
	}
}
