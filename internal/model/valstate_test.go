package model

import (
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// クーポンを外すと使った回数が1減る題材。外す経路は、注文のクーポンを使っていることを読むが、回数の分岐は読まない。
const stateAssumeSpec = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"
    state クーポン: 使っていない { describe "注文にクーポンを使っていない" }
                  | 使っている { describe "注文にクーポンを使っている"; external "使う操作は、ここには書かない" }
  }
  entry 外す command by 利用者 {
    describe "クーポンを外す"
    given 注文: 注文 "注文"
    when 注文.クーポン is 使っていない { fail 使っていない }
    when 注文.クーポン is 使っている {
      move 注文.クーポン: 使っている to 使っていない
      result 外した
    }
  }
}
usecase 外す {
  from サーバー.外す {
    case 注文.クーポン is 使っている { scenario クーポンを外す }
    case 注文.クーポン is 使っていない { scenario 使っていなければ外せない }
  }
}
item 使った回数: int 0..3 of サーバー.注文 { example 1 }
values 外す {
  after サーバー.外す is 外した { 使った回数 to 使った回数 - 1 }
}
`

func stateAssumeErrors(t *testing.T, extra string) []string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", stateAssumeSpec+extra)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	var out []string
	for _, d := range diags {
		if !d.Note {
			out = append(out, d.Msg)
		}
	}
	return out
}

// assume に state の値を書くと、経路が読んだ state の値のもとで、項目の関係が効く。
func TestAssumeState(t *testing.T) {
	if errs := stateAssumeErrors(t, ""); len(errs) != 1 || !strings.Contains(errs[0], `"使った回数" can become -1`) {
		t.Fatalf("assume が無ければ、回数が -1 になるエラーが1つ出る: %v", errs)
	}
	if errs := stateAssumeErrors(t, "assume 注文.クーポン is 使っている implies 使った回数 >= 1\n"); len(errs) != 0 {
		t.Errorf("assume で、外す経路の回数が1以上になる: %v", errs)
	}
	// system を付けた名前と、is not
	if errs := stateAssumeErrors(t, "assume サーバー.注文.クーポン is not 使っていない implies 使った回数 >= 1\n"); len(errs) != 0 {
		t.Errorf("system.entity.state と is not: %v", errs)
	}
	// 経路が読んだ値と合わない関係は、効かない（使っていないときだけ1以上でも、外す経路は使っている）
	if errs := stateAssumeErrors(t, "assume 注文.クーポン is 使っていない implies 使った回数 >= 1\n"); len(errs) != 1 {
		t.Errorf("読んだ値と違う値の assume で、エラーが消えた: %v", errs)
	}
}

// state の値の名前が無い、state を assume の外に書いた、state を書いた assume をブロックの中に書いた、はエラー。
func TestAssumeStateErrors(t *testing.T) {
	for _, c := range []struct{ extra, want string }{
		{"assume 注文.クーポン is 使ってる implies 使った回数 >= 1\n", `entity "注文" has no value "使ってる" in state "クーポン". it has: 使っていない, 使っている`},
		{"values 確かめ {\n  サーバー.外す is 外した when 注文.クーポン is 使っている\n}\n", `"注文.クーポン" is a state. a state can be written only in assume`},
		{"values 確かめ {\n  assume 注文.クーポン is 使っている implies 使った回数 >= 1\n}\n", `an assume with state "注文.クーポン" must be written at the top level, not inside values "確かめ"`},
	} {
		errs := stateAssumeErrors(t, c.extra)
		found := false
		for _, e := range errs {
			found = found || strings.Contains(e, c.want)
		}
		if !found {
			t.Errorf("%q が無い: %v", c.want, errs)
		}
	}
}

// 経路が読んでいない state のテスト条件は、満たさないとして読む。値が1つだけの state（貸出中）でも、
// 読んでいない経路（本を貸し出す）では、implies の左が成り立たず、関係は効かない。
func TestAssumeStateUnread(t *testing.T) {
	src, err := os.ReadFile("../../docs/guide/values.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	i := strings.Index(text, "## 例の全体")
	i += strings.Index(text[i:], "```furumospec\n") + len("```furumospec\n")
	j := i + strings.Index(text[i:], "\n```")
	f, errs := syntax.Parse("a.furumospec", text[i:j]+"\nassume 本.貸出 is 貸出中 implies 貸出中の冊数 >= 1\n")
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"図書館"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "| 1 | 1-b | 貸出中の冊数が0。今回の貸出冊数が1 |"; !strings.Contains(string(data), want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// 値の分岐を通らない経路でも、after の式が読む項目があれば、テストデータに行を出す。assume とピンで解き、
// 事後条件の値が範囲の端に着く行（使った回数が1）にする。
func TestValueRowsAfterOnly(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", stateAssumeSpec+"assume 注文.クーポン is 使っている implies 使った回数 >= 1\n")
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "| 1 | 1-a | 期待値の使った回数が0 | 1 | 0 |"; !strings.Contains(string(data), want) {
		t.Errorf("%q が出力に無い:\n%s", want, data)
	}
}

// assume の「state is 値 implies 条件」は、経路が読んだ state の値が左を満たすテストケースの事前条件に、右の条件を出す。
func TestAssumeStatePrecondition(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", stateAssumeSpec+"assume 注文.クーポン is 使っている implies 使った回数 >= 1\n")
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, r := range m.testRows(m.seqs) {
		var ps []string
		for _, c := range r.pre {
			ps = append(ps, c.text)
		}
		got[r.scen] = strings.Join(ps, "、")
	}
	if want := "注文にクーポンを使っている、使った回数が1以上"; got["クーポンを外す"] != want {
		t.Errorf("外すの事前条件: %q（ほしいのは %q）", got["クーポンを外す"], want)
	}
	if strings.Contains(got["使っていなければ外せない"], "使った回数") {
		t.Errorf("使っていない経路に、assume の条件が出た: %q", got["使っていなければ外せない"])
	}
}

// ブロックの中に書いた assume は、そのブロックだけのもの。経路の条件には、経路が値を読むブロックのものだけを足す。
func TestBlockAssumeScope(t *testing.T) {
	m := buildModel(t, valuesShop, `item q: int 0..9 of サーバー.商品 { example 5 }
values A {
  データベース.確かめる is 変えられる when q >= 5
  データベース.確かめる is 在庫が足りない when q < 5 and q > 0
  データベース.確かめる is カートに無い when q is 0
  assume q <= 7
}
values B {
  assume q <= 3
}
`)
	vl := m.vals
	var a, b *vBlock
	for _, x := range vl.blocks {
		switch x.decl.Name {
		case "A":
			a = x
		case "B":
			b = x
		}
	}
	if a == nil || b == nil || a.ownAsm == nil || b.ownAsm == nil {
		t.Fatalf("ブロックの assume が無い: %v %v", a, b)
	}
	if len(vl.all.assumeF) != 0 {
		t.Fatalf("ブロックの中の assume が、全部のブロックの assume に入った: %d", len(vl.all.assumeF))
	}
	pi := a.points[0]
	k := &vChecker{vl: vl, b: vl.all}
	conds := make([][]vDestCond, len(vl.points))
	conds[pi] = k.conds(vl.points[pi])
	f := k.pathFormula([]pathHit{{point: pi, dests: 1}}, conds)
	has := func(x *fNode) bool {
		for _, c := range f.kids {
			if c == x {
				return true
			}
		}
		return false
	}
	if f == nil || f.op != fAnd || !has(a.ownAsm) || has(b.ownAsm) {
		t.Fatalf("経路の条件に、A の assume だけが入っていない: %s", dumpNode(vl.all, f))
	}
}
