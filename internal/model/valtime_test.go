package model

import (
	"fmt"
	"github.com/kr9ly/furumo/internal/view"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 手順をまたぐE2Eのテストデータの題材。ポイントで払う店のサーバーで、支払うが残高を減らして支払った額を決め、
// 返金するが返金した額と残高を増やす。返金のシナリオは、setup で支払いを先に行う。
const refundSpec = `shape ネットワーク越し { }
shape 端末の中 { }

system アプリ as 端末の中 {
  describe "購入者のアプリ"
  @exclude "アプリの中身は書かない。サーバーを呼ぶ側としてだけ置く"
}

system サーバー as ネットワーク越し {
  describe "ポイントで払う店のサーバー"

  entity 会員 {
    @note "ポイントの残高を持つ（値の層の項目）"
  }

  entity 注文 { external "この題材の操作では作らない"
    state 状況: 支払い前 { describe "注文の代金を払っていない" }
              | 支払い済み { describe "注文の代金を払ってある" }
    state 返金: 無い { describe "まだ返金していない" }
              | 有る { describe "1回以上返金してある" }
  }

  decision 残高を確かめる() {
    describe "ポイントの残高で、注文の金額を払えるかを確かめる"
    result 払える
    fail 残高が足りない
  }

  decision 返金を確かめる() {
    describe "返金する額がまだ返金していない額に収まるかを確かめる"
    result 返金できる
    fail 支払った額を超えている
  }

  entry 支払う command by アプリ {
    describe "注文の代金をポイントで払う"
    given 注文: 注文 "払う注文"

    when 注文.状況 is 支払い済み { fail もう払ってある }
    when 注文.状況 is 支払い前 {
      call 残高を確かめる() {
        when result 払える {
          move 注文.状況: 支払い前 to 支払い済み
          result 払った
        }
        when fail 残高が足りない { fail 残高が足りない }
      }
    }
  }

  entry 返金する command by アプリ {
    describe "払った代金の一部か全部を、ポイントで返す"
    given 注文: 注文 "返金する注文"

    when 注文.状況 is 支払い前 { fail 払っていない }
    when 注文.状況 is 支払い済み {
      call 返金を確かめる() {
        when result 返金できる {
          when 注文.返金 is 無い { move 注文.返金: 無い to 有る; result 返金した }
          when 注文.返金 is 有る { result 返金した }
        }
        when fail 支払った額を超えている { fail 支払った額を超えている }
      }
    }
  }
}

usecase 支払う {
  from サーバー.支払う {
    case 注文.状況 is 支払い済み { scenario 払ってある注文は払えない }
    case 注文.状況 is 支払い前 {
      case サーバー.残高を確かめる is 払える { scenario ポイントで払う { e2e } }
      case サーバー.残高を確かめる is 残高が足りない { scenario 残高が足りないと払えない }
    }
  }
}

usecase 返金する {
  from サーバー.返金する {
    case 注文.状況 is 支払い前 { scenario 払っていない注文は返金できない }
    case 注文.状況 is 支払い済み {
      case サーバー.返金を確かめる is 返金できる {
        case 注文.返金 is 無い { scenario 払った代金を返金する { e2e { setup ポイントで払う } } }
        case 注文.返金 is 有る { scenario 続けてもう一度返金する { e2e { setup 払った代金を返金する } } }
      }
      case サーバー.返金を確かめる is 支払った額を超えている {
        scenario 支払った額を超えて返金できない { e2e { setup ポイントで払う } }
      }
    }
  }
}

item 残高: int 0.. of サーバー.会員 { describe "会員のポイントの残高"; example 8000 }
item 支払った額: int 0.. of サーバー.注文 { describe "その注文に払った額"; example 5000 }
item 返金した額: int 0..支払った額 of サーバー.注文 { describe "その注文に、これまでに返金した額の合計"; example 0 }
assume 注文.返金 is 無い implies 返金した額 is 0
assume 注文.返金 is 有る implies 返金した額 >= 1

values 支払い {
  describe "注文の代金を払うときの、金額と残高"

  item 注文の金額: int 1.. by アプリ {
    describe "注文の代金（円）"
    example 5000
    untested under "アプリは、1円以上の注文だけを送る"
  }

  サーバー.残高を確かめる is 払える when 注文の金額 <= 残高
  サーバー.残高を確かめる is 残高が足りない when 注文の金額 > 残高

  after サーバー.支払う is 払った {
    残高 to 残高 - 注文の金額
    支払った額 to 注文の金額
  }
}

values 返金 {
  describe "返金するときの、金額"

  item 返金する額: int 1.. by アプリ {
    describe "今回返金する額（円）"
    example 2000
    untested under "アプリは、1円以上の返金だけを送る"
  }

  サーバー.返金を確かめる is 返金できる when 返金した額 + 返金する額 <= 支払った額
  サーバー.返金を確かめる is 支払った額を超えている when 返金した額 + 返金する額 > 支払った額

  after サーバー.返金する is 返金した {
    返金した額 to 返金した額 + 返金する額
    残高 to 残高 + 返金する額
  }
}
`

func loadRefund(t *testing.T) *Model {
	t.Helper()
	return loadRefundWith(t, refundSpec)
}

func loadRefundWith(t *testing.T, src string) *Model {
	t.Helper()
	// e2e を付けたシナリオだけを載せる（テストの既定では、全部のシナリオに e2e があるものとして扱う）
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	f, errs := syntax.Parse("refund.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("検査のエラー: %v", d)
		}
	}
	return m
}

// 分岐点 label の分岐先 dest の条件。
func destCond(t *testing.T, vl *valueLayer, label, dest string) *fNode {
	t.Helper()
	for _, pt := range vl.points {
		if pt.label != label {
			continue
		}
		var ks []*fNode
		for _, r := range pt.rows {
			if pt.dests[r.dest] == dest && r.f != nil {
				ks = append(ks, r.f)
			}
		}
		return fOrOf(ks...)
	}
	t.Fatalf("分岐点 %q が無い", label)
	return nil
}

func afterOf(t *testing.T, vl *valueLayer, callee, result string) *vAfter {
	t.Helper()
	for _, b := range vl.blocks {
		for _, a := range b.afters {
			if a.call[1] == callee && a.result == result {
				return a
			}
		}
	}
	t.Fatalf("after %s is %s が無い", callee, result)
	return nil
}

func itemRef(t *testing.T, vl *valueLayer, name string, at int8) vref {
	t.Helper()
	for i, it := range vl.items {
		if it.name == name {
			return vref{item: int32(i), at: at}
		}
	}
	t.Fatalf("項目 %q が無い", name)
	return zeroRef
}

// 時点をまたぐ変数で解く: 手順1（時点 -1）が支払い、手順2（時点0）が返金。
func TestSolveAcrossSteps(t *testing.T) {
	m := loadRefund(t)
	vl := m.vals
	b := vl.groups[vl.groupOf[0]]
	pay := afterOf(t, vl, "支払う", "払った")
	tm := &vTimes{first: -1, ends: map[int32][]int8{}}
	for _, to := range pay.tos {
		tm.ends[to.item] = []int8{-1, 0}
	}
	k := &vChecker{vl: vl, b: b}
	base := []*fNode{tm.shiftNode(b, destCond(t, vl, "サーバー.残高を確かめる", "払える"), -1)}
	for i := range pay.tos {
		f := tm.afterEqNode(b, &pay.tos[i], -1)
		if f == nil {
			t.Fatalf("%q の等式が作れない", vl.items[pay.tos[i].item].name)
		}
		base = append(base, f)
	}
	for _, a := range b.assumeF {
		base = append(base, tm.shiftNode(b, a, -1))
	}
	solve := func(extra ...*fNode) solveResult {
		f := k.withAssumes(fAndOf(append([]*fNode{destCond(t, vl, "サーバー.返金を確かめる", "返金できる")}, extra...)...))
		return solveFormulaTimes(b, fAndOf(f, fAndOf(base...)), maxSolveSteps, nil, -1, 0, nil, tm)
	}
	eq := func(name string, at int8, v int64) *fNode {
		r := itemRef(t, vl, name, at)
		return fAndOf(leaf(lit{kind: lDiff, x: r, y: zeroRef, c: v}), leaf(lit{kind: lDiff, x: zeroRef, y: r, c: -v}))
	}
	t.Run("例の値に近い値", func(t *testing.T) {
		r := solve()
		if r.status != solveSat {
			t.Fatalf("解けない: %v", r.status)
		}
		got := modelText(b, r.model)
		// 最初の残高と注文の金額は例の値。支払った額と残高は、手順1の after の式で決まる
		for _, want := range []string{"残高@-1=8000", "注文の金額@-1=5000", "支払った額=5000", "残高=3000", "返金した額=0", "返金する額=2000"} {
			if !strings.Contains(" "+got+" ", " "+want+" ") {
				t.Errorf("%s が無い: %s", want, got)
			}
		}
	})
	t.Run("手順1のあとでは作れない値", func(t *testing.T) {
		// 支払った額は、注文の金額（1以上）になるので、0にならない
		if r := solve(eq("支払った額", 0, 0)); r.status != solveUnsat {
			t.Errorf("成り立ってしまう: %s", modelText(b, r.model))
		}
	})
	t.Run("範囲は区間の時点ごとに成り立つ", func(t *testing.T) {
		// 返金した額は書かれないので、手順1の前と後で1つの変数。範囲「返金した額 <= 支払った額」は、手順1の前の支払った額とも比べる
		if r := solve(eq("支払った額", -1, 0), eq("返金した額", 0, 1)); r.status != solveUnsat {
			t.Errorf("成り立ってしまう: %s", modelText(b, r.model))
		}
		if r := solve(eq("支払った額", -1, 1), eq("返金した額", 0, 1)); r.status != solveSat {
			t.Errorf("解けない: %v", r.status)
		}
	})
	t.Run("一般の1次式の等式", func(t *testing.T) {
		// 残高 to 残高 - 注文の金額。手順1のあとの残高を決めると、最初の残高が決まる
		r := solve(eq("残高", 0, 100), eq("注文の金額", -1, 50))
		if r.status != solveSat {
			t.Fatalf("解けない: %v", r.status)
		}
		if got := modelText(b, r.model); !strings.Contains(" "+got+" ", " 残高@-1=150 ") {
			t.Errorf("最初の残高が150でない: %s", got)
		}
	})
}

// E2Eのテストデータ: 前の手順（setup）の after が書いた値を、あとの手順の値として使う。
func TestValueRowsAcrossSteps(t *testing.T) {
	m := loadRefund(t)
	secs := m.valueRows(nil)
	var sec *vSectionRows
	for i := range secs {
		if strings.Join(secs[i].from.Path, ".") == "サーバー.返金する" {
			sec = &secs[i]
		}
	}
	if sec == nil {
		t.Fatal("返金するの節が無い")
	}
	vl := m.vals
	val := func(md *vModel, name string, at int8) string {
		v, ok := modelInt(md, itemRef(t, vl, name, at))
		if !ok {
			return "-"
		}
		return fmt.Sprint(v)
	}
	var got []string
	var blocked []string
	for _, bo := range sec.blocks {
		for _, r := range bo.rows {
			if r.model == nil {
				continue
			}
			got = append(got, fmt.Sprintf("%s 支払った額=%s 返金した額=%s 返金する額=%s 期待値=%v", sec.cases[r.tcase].scen.Name, val(r.model, "支払った額", 0), val(r.model, "返金した額", 0), val(r.model, "返金する額", 0), r.afters))
		}
		for _, b := range bo.blocked {
			blocked = append(blocked, fmt.Sprintf("%s 手順%d %s", sec.cases[b.tcase].scen.Name, b.step, b.cite.end))
		}
	}
	text := strings.Join(got, "\n")
	for _, want := range []string{
		// 1-a: 手順1で5000を払ったあと、5000を返金する。残高は 8000 - 5000 + 5000
		"払った代金を返金する 支払った額=5000 返金した額=0 返金する額=5000",
		// 2-a: 手順1（支払いと1回目の返金2000）のあと
		"続けてもう一度返金する 支払った額=5000 返金した額=2000 返金する額=2000",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("%s が無い:\n%s", want, text)
		}
	}
	// 3-b の「支払った額が0」は、手順1（1円以上を払う）のあとでは作れない
	if strings.Join(blocked, "\n") != "支払った額を超えて返金できない 手順1 min" {
		t.Errorf("作れない点: %v", blocked)
	}
	// 期待値の残高: 1-a は8000（いままでの13000ではない）
	for _, bo := range sec.blocks {
		for _, r := range bo.rows {
			if sec.cases[r.tcase].scen.Name == "払った代金を返金する" && r.sub == 0 {
				for _, a := range r.afters {
					if vl.items[a.item].name == "残高" && a.v != 8000 {
						t.Errorf("1-a の期待値の残高が %d", a.v)
					}
				}
			}
		}
	}
}

func renderTestData(t *testing.T, m *Model) string {
	t.Helper()
	if err := m.SetScope(nil); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// E2Eのテストデータの表: 列は時点の順（最初の値、手順の入れる値、手順のあとの値、トリガーの入れる値、期待値）。
// 手順の形が違うテストケースは、別の表にし、表の前に、どの手順を行うかを書く。
func TestValueTablesAcrossSteps(t *testing.T) {
	doc := renderTestData(t, loadRefund(t))
	for _, want := range []string{
		"番号1・3: 手順1で「ポイントで払う」を行う",
		"| 番号 | ID | テスト条件 | 最初: 残高 | 最初: 返金した額 | 手順1: 注文の金額 | 手順1のあと: 支払った額 | 手順2: 返金する額 | 期待値: 残高 | 期待値: 返金した額 |",
		"| 1 | 1-a | 返金した額に返金する額を足した数が支払った額と同じ。返金した額が0 | 8000 | 0 | 5000 | 5000 | 5000 | 8000 | 5000 |",
		"| 3 | 3-a | 返金した額に返金する額を足した数が支払った額より1大きい | 8000 | 0 | 5000 | 5000 | 5001 | - | - |",
		// 入れ子の setup（返金の手順が、支払いの setup を持つ）は、外側の手順に展開する
		"番号2: 手順1で「ポイントで払う」を行う、手順2で「払った代金を返金する」を行う",
		"| 番号 | ID | テスト条件 | 最初: 残高 | 最初: 返金した額 | 手順1: 注文の金額 | 手順1のあと: 支払った額 | 手順2: 返金する額 | 手順2のあと: 返金した額 | 手順3: 返金する額 | 期待値: 残高 | 期待値: 返金した額 |",
		"| 2 | 2-a | - | 8000 | 0 | 5000 | 5000 | 2000 | 2000 | 2000 | 7000 | 4000 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "支払った額が0") {
		t.Errorf("手順1のあとでは作れない行が出ている:\n%s", doc)
	}
}

// このシナリオの導いた手順で呼んだ entry が値を変えるときは、その値を、あとの手順の値につなぐ。
func TestValueTablesDerivedSteps(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", derivedStepsSpec)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	old := e2eAll
	e2eAll = false
	t.Cleanup(func() { e2eAll = old })
	m, _ := Build([]*syntax.File{f})
	doc := renderTestData(t, m)
	// 導いた手順の2（確定する）が日計を増やし、取り消すが、その値から引く
	want := "#### 2.1.2. テストデータ\n\n| 番号 | ID | テスト条件 | 最初: 金額 | 最初: 日計 | 手順2のあと: 日計 | 期待値: 日計 |\n|---|---|---|---|---|---|---|\n| 1 | 1-a | - | 100 | 5000 | 5100 | 5000 |"
	if !strings.Contains(doc, want) {
		t.Errorf("導いた手順の値をつないだ表が無い:\n%s", doc)
	}
	if strings.Contains(doc, "この表の値に入れていない") {
		t.Errorf("つないだテストケースに、取れなかった手順の文がある:\n%s", doc)
	}
}

// system ごとのテストでも、前の手順のあとでは作れない点を報告する。setup を e2e の外に書くと、サーバーのテストでも行う。
func TestSystemValueGaps(t *testing.T) {
	src := strings.ReplaceAll(refundSpec, "{ e2e { setup ポイントで払う } }", "{ e2e; setup ポイントで払う }")
	var got []string
	for _, g := range loadRefundWith(t, src).SystemValueGaps() {
		got = append(got, fmt.Sprintf("%s %s %s 手順%d %q", g.System, g.Scenario, g.Case, g.Step, g.Value))
	}
	if want := `サーバー 支払った額を超えて返金できない 4 手順1 "支払った額が0"`; strings.Join(got, "\n") != want {
		t.Errorf("作れない点: %v", got)
	}
}

// coverage の報告: 前の手順のあとでは作れない点と、どの値でも分岐に到達しないテストケース。
func TestE2EValueGaps(t *testing.T) {
	text := func(gs []E2EValueGap) string {
		var out []string
		for _, g := range gs {
			out = append(out, fmt.Sprintf("%s %s 手順%d %q", g.Scenario, g.Case, g.Step, g.Value))
		}
		return strings.Join(out, "\n")
	}
	if got := text(loadRefund(t).E2EValueGaps()); got != `支払った額を超えて返金できない 3 手順1 "支払った額が0"` {
		t.Errorf("作れない点: %s", got)
	}
	// 支払った額は5000以上、返金する額は3000以下、返金した額は0。手順1で払ったあとは、支払った額を超えて返金できない
	src := strings.NewReplacer(
		"item 注文の金額: int 1.. by", "item 注文の金額: int 5000.. by",
		"item 返金する額: int 1.. by", "item 返金する額: int 1..3000 by",
		"assume 注文.返金 is 無い implies 返金した額 is 0", "assume 返金した額 is 0",
		"assume 注文.返金 is 有る implies 返金した額 >= 1", "",
		`untested under "アプリは、1円以上の返金だけを送る"`, `untested under "アプリは、1円以上の返金だけを送る"; untested over "アプリは、3000円以下の返金だけを送る"`,
	).Replace(refundSpec)
	m := loadRefundWith(t, src)
	got := text(m.E2EValueGaps())
	if !strings.Contains(got, `支払った額を超えて返金できない 3 手順1 ""`) {
		t.Errorf("分岐に到達しないテストケース: %s", got)
	}
	if doc := renderTestData(t, m); !strings.Contains(doc, "番号3は、手順1のあとの値では、このテストケースの分岐に到達しない") {
		t.Errorf("表の下の文が無い:\n%s", doc)
	}
}

// 導いた手順の中の判断の条件を、その手順で入れる値の条件にする。自分の system の decision（確定するの預かり）と、
// 呼んだ entry の中の判断（保存するの版を比べる）。ユースケースのトリガーは値の分岐を通らないので、代表値の1行。
func TestValueTablesDerivedDecisions(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"decision", posDecisionSpec, "| 番号 | ID | テスト条件 | 最初: 合計 | 手順1: 預かり |\n|---|---|---|---|---|\n| 1 | 1-a | - | 500 | 600 |"},
		{"entry", memoDecisionSpec, "| 番号 | ID | テスト条件 | 最初: サーバーの版 | 手順2: 読んだ版 |\n|---|---|---|---|---|\n| 1 | 1-a | - | 4 | 3 |"},
	} {
		doc := renderTestData(t, loadRefundWith(t, c.src))
		if !strings.Contains(doc, c.want) {
			t.Errorf("%s: 前の手順の判断の条件を満たす行が無い:\n%s", c.name, doc)
		}
	}
}

// -system を付けたテストデータも、導いた手順の判断の条件をつなぐ。
// 見る範囲の外の system から始まるシナリオ（サーバーのテストの、レジの操作から始まるシナリオ）には、導いた手順が無い。
func TestValueTablesDerivedStepsInScope(t *testing.T) {
	render := func(m *Model, sys string) string {
		t.Helper()
		if err := m.SetScope([]string{sys}); err != nil {
			t.Fatal(err)
		}
		_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	doc := render(loadRefundWith(t, posDecisionSpec), "レジ")
	for _, want := range []string{
		"番号3: 前の手順でも値を使う\n\n| 番号 | ID | テスト条件 | 最初: 合計 | 手順1: 預かり |\n|---|---|---|---|---|\n| 3 | 3-a | - | 500 | 600 |",
		"#### 2.1.2. テストデータ\n\n| 番号 | ID | テスト条件 | 最初: 合計 | 手順1: 預かり |\n|---|---|---|---|---|\n| 1 | 1-a | - | 500 | 600 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("前の手順の判断の条件を満たす行が無い:\n%s", doc)
		}
	}
	if doc := render(loadRefundWith(t, derivedStepsSpec), "サーバー"); strings.Contains(doc, "手順2") {
		t.Errorf("サーバーのテストに、レジの導いた手順がある:\n%s", doc)
	}
}

// 導いた手順の1行の中で、判断を2つ続けて行う。2つの判断は、同じ操作で入れた預かりを読むので、1つの値にする。
func TestValueTablesDerivedSameOperation(t *testing.T) {
	two := strings.NewReplacer(
		"when result 足りる { move", "when result 足りる { call 数える() { when result 多い { } when fail 少ない { show \"少ないと表示される\" } }\n move",
		"decision 確かめる() { result 足りる; fail 足りない }", "decision 確かめる() { result 足りる; fail 足りない }\n  decision 数える() { result 多い; fail 少ない }",
		"レジ.確かめる is 足りない when 預かり < 合計", "レジ.確かめる is 足りない when 預かり < 合計\n  レジ.数える is 多い when 預かり <= 1500\n  レジ.数える is 少ない when 預かり > 1500",
		"case レジ.確かめる is 足りる { scenario 確定する { e2e } }", "case レジ.確かめる is 足りる { case レジ.数える is 多い { scenario 確定する { e2e } } case レジ.数える is 少ない { scenario 少ない } }",
	).Replace(posDecisionSpec)
	if doc := renderTestData(t, loadRefundWith(t, two)); strings.Contains(doc, "回目") || !strings.Contains(doc, "| 最初: 合計 | 手順1: 預かり |") {
		t.Errorf("同じ操作の入れる値が別の列になる:\n%s", doc)
	}
}

const posDecisionSpec = `actor 店員
shape 中 { }
system レジ as 中 {
  entity 会計 { external "この題材の操作では作らない"; state 状況: 未確定 { describe "会計が確定していない" } | 済み { describe "会計が確定している" } | 取消済み { describe "会計を取り消してある" } }
  decision 確かめる() { result 足りる; fail 足りない }
  on 確定する by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 未確定 {
      call 確かめる() {
        when result 足りる { move 会計.状況: 未確定 to 済み; show "確定したと表示される" }
        when fail 足りない { show "足りないと表示される" }
      }
    }
    when 会計.状況 is 済み | 取消済み { ignore }
  }
  on 取り消す by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 済み { move 会計.状況: 済み to 取消済み; show "取り消したと表示される" }
    when 会計.状況 is 未確定 | 取消済み { ignore }
  }
}
usecase 確定 by 店員 {
  from レジ.確定する {
    case 会計.状況 is 未確定 {
      case レジ.確かめる is 足りる { scenario 確定する { e2e } }
      case レジ.確かめる is 足りない { scenario 足りない }
    }
    case 会計.状況 is 済み | 取消済み { scenario もう1度確定しても変わらない }
  }
}
usecase 取り消し by 店員 {
  from レジ.取り消す {
    case 会計.状況 is 済み { scenario 取り消す { e2e } }
    case 会計.状況 is 未確定 | 取消済み { scenario 取り消せない }
  }
}
values 金額 {
  item 合計: int 1..1000 of レジ.会計 { example 500 }
  item 預かり: int 0..2000 by 店員 { example 600; untested under "下の理由"; untested over "上の理由" }
  レジ.確かめる is 足りる when 預かり >= 合計
  レジ.確かめる is 足りない when 預かり < 合計
}`

const memoDecisionSpec = `actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  decision 版を比べる() { describe "版を比べる"; result 同じ版; fail 版が違う }
  entry 保存する command(メモ: メモ) by アプリ {
    call 版を比べる() {
      when result 同じ版 { }
      when fail 版が違う { fail 競合した }
    }
    move メモ.内容: 元 | 直した to 直した
    result 保存した
  }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" } | 保存中 { describe "保存中"; show "保存中と表示される"; transient }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中; show "保存したと表示される" }
          when fail 競合した { go replace 競合 }
          when fail 切れた { move 表示: 保存中 to 入力中; show "失敗と表示される" }
          when fail 返事が無い { move 表示: 保存中 to 入力中; show "失敗と表示される" }
        }
      }
    }
    on 閉じる by 利用者 { go exit }
  }
  screen 競合 {
    show "どちらを残すかを聞かれる"
    on やめる by 利用者 { go exit }
  }
}
values 版 {
  item サーバーの版: int 1..9 of サーバー.メモ { example 3 }
  item 読んだ版: int 1..サーバーの版 by アプリ { example 3; untested under "x"; untested over "x" }
  サーバー.版を比べる is 同じ版 when 読んだ版 is サーバーの版
  サーバー.版を比べる is 版が違う when 読んだ版 < サーバーの版
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is 競合した { scenario 競合する { e2e } }
      case サーバー.保存する is 切れた { scenario 切れた }
      case サーバー.保存する is 返事が無い { scenario 返事が無い }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.競合.やめる { scenario 競合をやめる { e2e } }
  from アプリ.編集.閉じる { scenario 閉じる }
}
usecase サーバーで保存する {
  from サーバー.保存する {
    case サーバー.版を比べる is 同じ版 { scenario サーバーが保存する }
    case サーバー.版を比べる is 版が違う { scenario サーバーが断る }
  }
}`

const derivedStepsSpec = `actor 店員
shape 中 { }
system サーバー as 中 {
  entity 営業日 { }
  entity 売上 { state 記録: 無い { describe "売上がサーバーに無い" } | 有る { describe "売上がサーバーにある" } | 取消済み { describe "売上がサーバーで取り消されている" } }
  entry 記録する command(売上: 売上) by レジ {
    when 売上.記録 is 無い { move 売上.記録: 無い to 有る; result 記録した }
    when 売上.記録 is 有る | 取消済み { result 記録済みだった }
  }
  entry 取り消す command(売上: 売上) by レジ {
    result 取り消した
  }
}
system レジ as 中 {
  entity 会計 exit keep { external "この題材の操作では作らない"; state 状況: 未確定 { describe "会計が確定していない" } | 記録中 { describe "記録の応答を待っている" } | 済み { describe "会計が確定している" } | 取消中 { describe "取り消しの応答を待っている" } | 取消済み { describe "会計を取り消してある" } }
  on 起動する by 店員 { go replace 主画面 }
  screen 主画面 {
  show "主画面が表示される"
  on 確定する by 店員 {
    given 会計: 会計 "扱う会計"
    given 売上: サーバー.売上 "その会計の売上"
    when 会計.状況 is 未確定 {
      move 会計.状況: 未確定 to 記録中
      call サーバー.記録する(売上) {
        when result 記録した { move 会計.状況: 記録中 to 済み; show "確定したと表示される" }
        when result 記録済みだった { move 会計.状況: 記録中 to 済み; show "記録済みだったと表示される" }
      }
    }
    when 会計.状況 is 記録中 | 済み | 取消中 | 取消済み { ignore }
  }
  on 取り消す by 店員 {
    given 会計: 会計 "扱う会計"
    given 売上: サーバー.売上 "その会計の売上"
    when 会計.状況 is 済み {
      move 会計.状況: 済み to 取消中
      call サーバー.取り消す(売上) {
        when result 取り消した { move 会計.状況: 取消中 to 取消済み; show "取り消したと表示される" }
      }
    }
    when 会計.状況 is 未確定 | 記録中 | 取消中 | 取消済み { ignore }
  }
}
}
usecase 確定 by 店員 {
  from レジ.主画面.確定する {
    case 会計.状況 is 未確定 {
      case サーバー.記録する is 記録した { scenario 確定する { e2e } }
      case サーバー.記録する is 記録済みだった { scenario 記録済みだった }
    }
    case 会計.状況 is 記録中 | 済み | 取消中 | 取消済み { untested "例では省く" }
  }
}
usecase 取り消し by 店員 {
  from レジ.主画面.取り消す {
    case 会計.状況 is 済み {
      case サーバー.取り消す is 取り消した { scenario 取り消す { e2e } }
    }
    case 会計.状況 is 未確定 | 記録中 | 取消中 | 取消済み { untested "例では省く" }
  }
}
values 日計 {
  item 金額: int 1..1000 of サーバー.売上 { example 100 }
  item 日計: int 0.. of サーバー.営業日 { example 5000 }
  assume 日計 >= 金額
  after サーバー.記録する is 記録した { 日計 to 日計 + 金額 }
  after サーバー.取り消す is 取り消した { 日計 to 日計 - 金額 }
}
`

// 入れる値の範囲の中の有効同値パーティションは、入れる値の範囲の表に、結果の列なしで出す（2026-12-29。前は、成功のテストケースの
// 期待結果が2つ以上なら「値の範囲だけでは決まらない。ほかのテスト条件による」と書いた）。
func TestRangePartitionExpect(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, posDecisionSpec), []string{"レジ"})
	if !strings.Contains(doc, "入れる値の範囲") || !strings.Contains(doc, "| 有効 | 預かり | 預かりが0以上2000以下 | - |") || strings.Contains(doc, undecidedByRange) {
		t.Errorf("範囲の行が、入れる値の範囲の表に結果の列なしで出ていない:\n%s", doc)
	}
}

// assume で範囲が狭まる項目は、値が1つに決まらなくても、値を出す。売上が記録済みなら、日計は金額以上（番号2）。
// assume が縛らない経路（番号3。売上を読まない）では、「-」のまま。日計の列は、事後条件の値の条件が読むので出る。
func TestNarrowedByAssume(t *testing.T) {
	doc := renderTestData(t, loadRefundWith(t, narrowedSpec))
	for _, want := range []string{
		"| 2 | 2-a | - | 5000 | 100 | 600 | - |",
		"| 3 | 3-a | 預かりが金額より1小さい | - | 100 | 99 | - |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const narrowedSpec = `
actor 店員
shape 中 { }
system サーバー as 中 {
  entity 営業日 { }
  entity 売上 { state 記録: 無い { describe "売上がサーバーに無い" } | 有る { describe "売上がサーバーにある" } }
  entry 記録する command(売上: 売上) by レジ {
    when 売上.記録 is 無い { move 売上.記録: 無い to 有る; result 記録した }
    when 売上.記録 is 有る { result 記録済みだった }
  }
}
system レジ as 中 {
  decision 確かめる() { result 足りる; fail 足りない }
  on 確定する by 店員 {
    given 売上: サーバー.売上 "その会計の売上"
    call 確かめる() {
      when result 足りる {
        call サーバー.記録する(売上) {
          when result 記録した { show "確定したと表示される" }
          when result 記録済みだった { show "記録済みだったと表示される" }
        }
      }
      when fail 足りない { show "足りないと表示される" }
    }
  }
}
usecase 確定 by 店員 {
  from レジ.確定する {
    case レジ.確かめる is 足りる {
      case サーバー.記録する is 記録した { scenario 確定する { e2e } }
      case サーバー.記録する is 記録済みだった { scenario 記録済みだった { e2e } }
    }
    case レジ.確かめる is 足りない { scenario 足りない { e2e } }
  }
}
item 日計: int 0.. of サーバー.営業日 { example 5000 }
item 金額: int 1..1000 by レジ { example 100; untested under "x"; untested over "x" }
assume サーバー.売上.記録 is 有る implies 日計 >= 金額
values 日計 {
  item 預かり: int 0..2000 by 店員 { example 600; untested under "x"; untested over "x" }
  レジ.確かめる is 足りる when 預かり >= 金額
  レジ.確かめる is 足りない when 預かり < 金額
  after サーバー.記録する is 記録した { 日計 to 日計 + 金額 }
}
`

// データソースの一部がテスト対象でない項目は、そのテストのテストデータに出さないことを、表の下と coverage で言う。
func TestUnpreparedItem(t *testing.T) {
	m := loadRefundWith(t, twoSourcesSpec)
	if err := m.SetScope([]string{"レジ"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "合計は、テスト対象でない「サーバーの営業日」の値でもあるので、このテストデータに出していない"; !strings.Contains(string(data), want) {
		t.Errorf("表の下の文が無い:\n%s", data)
	}
	found := false
	for _, v := range m.ValueCoverage() {
		for _, g := range v.Gaps {
			if v.System == "レジ" && g.Kind == "unprepared" && len(g.Values) == 1 && g.Values[0] == "合計" && g.Reason == `"サーバー.営業日"` {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("coverage のギャップが無い: %+v", m.ValueCoverage())
	}
	// サーバーのテストの節は、カバレッジアイテムが無いが、ギャップは出す
	found = false
	for _, v := range m.ValueCoverage() {
		for _, g := range v.Gaps {
			if v.System == "サーバー" && v.NoItems && g.Kind == "unprepared" && g.Reason == `"レジ.会計"` {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("サーバーのテストの coverage のギャップが無い: %+v", m.ValueCoverage())
	}
	// テスト設計仕様書にも、同じ文を出す
	if doc := renderTestDesign(t, m, []string{"レジ"}); !strings.Contains(doc, "合計は、テスト対象でない「サーバーの営業日」の値でもあるので、このテストデータに出していない") {
		t.Errorf("テスト設計仕様書に文が無い:\n%s", doc)
	}
}

const twoSourcesSpec = `
actor 店員
shape 中 { }
system サーバー as 中 {
  entity 営業日 { }
  entry 記録する command by レジ { result 記録した }
}
system レジ as 中 {
  entity 会計 { }
  decision 確かめる() { result 足りる; fail 足りない }
  on 確定する by 店員 {
    call 確かめる() {
      when result 足りる { }
      when fail 足りない { show "足りないと表示される" }
    }
    call サーバー.記録する() { when result 記録した { show "確定したと表示される" } }
  }
}
usecase 確定 by 店員 {
  from レジ.確定する {
    case レジ.確かめる is 足りる { scenario 確定する { e2e } }
    case レジ.確かめる is 足りない { scenario 足りない }
  }
}
usecase サーバーで記録 { from サーバー.記録する { scenario 記録する } }
values 金額 {
  item 合計: int 1..1000 of レジ.会計, サーバー.営業日 { example 500 }
  item 預かり: int 0..2000 by 店員 { example 600; untested under "下の理由"; untested over "上の理由" }
  item 日計: int 0.. of サーバー.営業日 { example 5000 }
  レジ.確かめる is 足りる when 預かり >= 合計
  レジ.確かめる is 足りない when 預かり < 合計
  after サーバー.記録する is 記録した { 日計 to 日計 + 合計 }
}
`
