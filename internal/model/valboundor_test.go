package model

import (
	"github.com/kr9ly/furumo/internal/view"
	"strings"
	"testing"
)

// or で分けた条件（一般は3件、学生は5件が上限）の境界値の行は、その点を含む側の値（学生で5件）にする。
// 前は、学生の上限の点が一般の値で成り立つ行（一般で5件）になり、学生が断られる行が無かった。
// 境界値分析も、「列挙 and 比べる式」の同値パーティションのあいだに出す。境界値の文の前には、組のほかの条件（種類が一般）を置く。
func TestBoundaryInsideOr(t *testing.T) {
	m := loadRefundWith(t, orLimitSpec)
	data := renderTestDataScope(t, m, []string{"サーバー"})
	if !strings.Contains(data, "| 2 | 2-b | 件数が5 | 学生 | 5 |") {
		t.Errorf("学生で5件の行が無い:\n%s", data)
	}
	doc := renderTestDesign(t, m, []string{"サーバー"})
	for _, want := range []string{
		"| 種類と件数 | 「種類が一般」で件数が2 | 1-a | EP1 | 「種類が一般」で件数が3 | 2-a | EP2 |",
		"| 種類と件数 | 「種類が学生」で件数が4 | 1-b | EP1 | 「種類が学生」で件数が5 | 2-b | EP3 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 誤りの条件が「列挙 and 比べる式」（クーポンが有りで、経過が残り日数より大きい）でも、成功の側の比べる式との境界を出す。
func TestBoundaryAgainstAndCondition(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, couponAndSpec), []string{"サーバー"})
	if !strings.Contains(doc, "| 経過と残り日数 | 経過が残り日数と同じ | 3-a | EP3 | 「クーポンが有り」で経過が残り日数より1大きい | 4-a | EP4 |") {
		t.Errorf("境界値分析の行が無い:\n%s", doc)
	}
}

// or の片側の書き順を入れ替えても、境界値分析は、同じ組の点どうしを組にする。前は、学生の側を先に書くと、
// 学生の件数4（有効）と一般の件数3（無効）が、件数の点が隣り合うので1行になり、一般の件数2と3の行が無かった。
func TestBoundaryPairsWithinGroup(t *testing.T) {
	swapped := strings.NewReplacer(
		"(種類 is 一般 and 件数 < 3) or (種類 is 学生 and 件数 < 5)", "(種類 is 学生 and 件数 < 5) or (種類 is 一般 and 件数 < 3)",
		"(種類 is 一般 and 件数 >= 3) or (種類 is 学生 and 件数 >= 5)", "(種類 is 学生 and 件数 >= 5) or (種類 is 一般 and 件数 >= 3)").Replace(orLimitSpec)
	if swapped == orLimitSpec {
		t.Fatal("書き順を入れ替えられなかった")
	}
	for _, src := range []string{orLimitSpec, swapped} {
		doc := renderTestDesign(t, loadRefundWith(t, src), []string{"サーバー"})
		for _, want := range []string{
			"| 種類と件数 | 「種類が一般」で件数が2 | ",
			" | 「種類が一般」で件数が3 | ",
			"| 種類と件数 | 「種類が学生」で件数が4 | ",
			" | 「種類が学生」で件数が5 | ",
		} {
			if !strings.Contains(doc, want) {
				t.Errorf("%q が無い:\n%s", want, doc)
			}
		}
		for _, line := range strings.Split(doc, "\n") {
			if strings.HasPrefix(line, "| 種類と件数 |") && strings.Contains(line, "一般") && strings.Contains(line, "学生") {
				t.Errorf("組の違う境界値が1行にある: %s", line)
			}
		}
	}
}

const orLimitSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 確かめる() { describe "上限を確かめる"; result よい; fail 上限 }
  entry 予約する command by 窓口 { describe "予約する"; given 会員: 会員 "会員"
    call 確かめる() { when result よい { result 予約した } when fail 上限 { fail 上限 } } }
}
values 件数 {
  item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }
  item 件数: int 0..5 of サーバー.会員 { describe "件数"; example 1 }
  サーバー.確かめる is よい when (種類 is 一般 and 件数 < 3) or (種類 is 学生 and 件数 < 5)
  サーバー.確かめる is 上限 when (種類 is 一般 and 件数 >= 3) or (種類 is 学生 and 件数 >= 5)
}
usecase 予約 { from サーバー.予約する { case サーバー.確かめる is よい { scenario 予約する } case サーバー.確かめる is 上限 { scenario 断る } } }
`

const couponAndSpec = `
shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未払い { describe "まだ払っていない" } | 済み { describe "払った" } }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 済み { fail 払い済み }
    when 注文.状況 is 未払い {
      call 確かめる() {
        when result 無い { }
        when result 使える { }
        when fail 期限切れ { fail 期限切れ }
        
      }
      move 注文.状況: 未払い to 済み
      result 払えた
    }
  }
}
usecase 払う {
  from サーバー.払う
  case 注文.状況 is 済み { scenario 払い済み }
  case 注文.状況 is 未払い {
    case サーバー.確かめる is 無い { scenario 無しで払う }
    case サーバー.確かめる is 使える { scenario 使って払う }
    case サーバー.確かめる is 期限切れ { scenario 期限切れ }
    
  }
}
values v {
  item 金額: int 1..100 of サーバー.注文 { example 50 }
  item クーポン: 無し | 有り of サーバー.注文 { example 有り }
  item 割引: int 0..10 of サーバー.注文 { example 5 }
  item 残り日数: int 0..30 of サーバー.注文 { example 9 }
  item 経過: int 0..60 of environment { example 3 }
  item 請求額: int 0..100 of サーバー.注文
  assume 割引 <= 金額
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り and 経過 <= 残り日数
  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数
  after サーバー.払う is 払えた { 請求額 to 金額 - 割引 }
}
`

func renderTestDataScope(t *testing.T, m *Model, scope []string) string {
	t.Helper()
	if err := m.SetScope(scope); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 組のほかの条件が、項目と定数の単純な比べ方でないとき（文字列、matches、一覧の中の項目、計算の式）も、
// 行の値の組を固めて解いて、同じ組の点どうしを組にする。組の条件の文も付ける。
// 前は、組を調べられないので同じ組とし、「B」の組の件数4と「B」でない組の件数3が1行になった。
func TestBoundaryGroupsWithOpaqueConditions(t *testing.T) {
	for _, c := range []struct{ name, items, cond, want1, want2 string }{
		{"文字列", `item ナンバー: text 1..8 of サーバー.会員 { describe "ナンバー"; example "12" }`, `ナンバー is "B"`,
			" | ナンバーが「B」で件数が4 |", " | ナンバーが「B」ではなく、件数が2 |"},
		{"matches", `item ナンバー: text 1..8 of サーバー.会員 { describe "ナンバー"; example "12" }`, `ナンバー matches "[0-9]+"`,
			" | ナンバーが正規表現 `[0-9]+` に当てはまり、件数が4 |", " | ナンバーが正規表現 `[0-9]+` に当てはまらず、件数が2 |"},
		{"計算の式", `item 上限: int 0..9 of サーバー.会員 { describe "上限"; example 6 }`, `上限 + 上限 > 10`,
			" | 上限に上限を足した数が10より大きく、件数が4 |", " | 上限に上限を足した数が10以下で件数が2 |"},
	} {
		src := strings.NewReplacer(
			`item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }`, c.items,
			"(種類 is 一般 and 件数 < 3) or (種類 is 学生 and 件数 < 5)", "("+c.cond+" and 件数 < 5) or (not "+c.cond+" and 件数 < 3)",
			"(種類 is 一般 and 件数 >= 3) or (種類 is 学生 and 件数 >= 5)", "("+c.cond+" and 件数 >= 5) or (not "+c.cond+" and 件数 >= 3)").Replace(orLimitSpec)
		if src == orLimitSpec {
			t.Fatalf("%s: 題材を作れなかった", c.name)
		}
		doc := renderTestDesign(t, loadRefundWith(t, src), []string{"サーバー"})
		for _, want := range []string{c.want1, c.want2} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s: %q が無い:\n%s", c.name, want, doc)
			}
		}
		if strings.Contains(doc, "決められなかった") {
			t.Errorf("%s: 組を決められなかった境界値がある:\n%s", c.name, doc)
		}
	}
}

// 解く計算が上限で止まって、どの組の境界かを決められないときは、組にせず、表の下に箇条書きで出す。coverage も、カバーしていないものとして数える。
func TestBoundaryGroupUndecided(t *testing.T) {
	old := rowEvalSteps
	rowEvalSteps = 0
	t.Cleanup(func() { rowEvalSteps = old })
	src := strings.NewReplacer(
		`item 種類: 一般 | 学生 of サーバー.会員 { describe "会員の種類" }`, `item ナンバー: text 1..8 of サーバー.会員 { describe "ナンバー"; example "12" }`,
		"(種類 is 一般 and 件数 < 3) or (種類 is 学生 and 件数 < 5)", `(ナンバー is "B" and 件数 < 5) or (ナンバー is not "B" and 件数 < 3)`,
		"(種類 is 一般 and 件数 >= 3) or (種類 is 学生 and 件数 >= 5)", `(ナンバー is "B" and 件数 >= 5) or (ナンバー is not "B" and 件数 >= 3)`).Replace(orLimitSpec)
	m := loadRefundWith(t, src)
	doc := renderTestDesign(t, m, []string{"サーバー"})
	if !strings.Contains(doc, "次の境界値はどの組の境界かを決められなかったので、表に出していない。\n\n- 件数が") {
		t.Errorf("決められなかった境界値の文と箇条書きが無い:\n%s", doc)
	}
	for _, line := range strings.Split(doc, "\n") {
		if strings.HasPrefix(line, "| ナンバーと件数 |") && strings.Contains(line, "| 件数が3 |") && strings.Contains(line, "| 件数が4 |") {
			t.Errorf("組を決められない境界値どうしが1行にある: %s", line)
		}
	}
	if err := m.SetScope(nil); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range m.ValueCoverage() {
		for _, g := range c.Gaps {
			if g.Kind == "undecided" && len(g.Values) > 0 {
				found = true
				if c.BoundariesCovered >= c.Boundaries {
					t.Errorf("決められなかった境界値を、カバーしたものとして数えた: %d/%d", c.BoundariesCovered, c.Boundaries)
				}
			}
		}
	}
	if !found {
		t.Error("coverage に、決められなかった境界値の報告が無い")
	}
}
