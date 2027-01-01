package model

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// after の「項目 is 値 when 条件」の値に、列挙の値（順序の無いもの、順序のあるもの）と文字列を書ける。
// 列挙の値の名前は、条件の比べる式の右辺と同じに、項目の列挙の値として読む。前は、項目の名前として引いてエラーになった。
const afterIsBase = `actor 利用者
shape 遠い { }
system 端末 as 遠い { describe "図書館の検索用の端末" }
system サーバー as 遠い {
  describe "図書館のサーバー"
  entity 本 { external "この題材の操作では作らない"; @note "値のデータソース" }
  decision 載せるかを判定する() { describe "一覧に載せるかを決める"; result 載せる; result 載せない }
  entry 一覧を取得する query by 端末 {
    describe "貸出できる本の一覧を求める"
    given 本: 本 "図書館の本の1冊"
    call 載せるかを判定する() {
      when result 載せる { result 取得完了 }
      when result 載せない { result 取得完了 }
    }
  }
}
values 一覧 {
  describe "本が一覧に載るか"
  item 状態: 貸出可 | 貸出中 of サーバー.本 { describe "本の状態" }
  サーバー.載せるかを判定する is 載せる when 状態 is 貸出可
  サーバー.載せるかを判定する is 載せない when 状態 is 貸出中
AFTER
}
usecase 一覧を取得する {
  from サーバー.一覧を取得する {
    case サーバー.載せるかを判定する is 載せる { scenario 本を載せる }
    case サーバー.載せるかを判定する is 載せない { scenario 本を載せない }
  }
}
`

func afterIsSpec(after string) string { return strings.Replace(afterIsBase, "AFTER\n", after, 1) }

func TestAfterIsEnumValue(t *testing.T) {
	for _, c := range []struct{ name, after, post1, post2, ex1, ex2 string }{
		{"順序の無い列挙", `  item 載り方: 載っている | 載っていない of サーバー.一覧を取得する { describe "一覧に本が載っているか" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載っている when 状態 is 貸出可
    載り方 is 載っていない when 状態 is 貸出中
  }
`, "「取得完了」を返す。載り方は「載っている」", "「取得完了」を返す。載り方は「載っていない」", "載っている", "載っていない"},
		{"順序のある列挙", `  item 載り方: 載らない < 載る of サーバー.一覧を取得する { describe "一覧への載り方" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載る when 状態 is 貸出可
    載り方 is 載らない when 状態 is 貸出中
  }
`, "「取得完了」を返す。載り方は「載る」", "「取得完了」を返す。載り方は「載らない」", "載る", "載らない"},
	} {
		src := afterIsSpec(c.after)
		if got := diagLines(t, src); strings.Contains(got, "a.furumospec:") && !strings.Contains(got, ": warning: ") {
			t.Errorf("%s: エラーがある:\n%s", c.name, got)
		}
		st := renderScoped(t, src, "サーバー", (*Model).testsDoc)
		// 結果に付く値は、期待結果の列に、テストケースの条件で決まった値だけを書く
		if !strings.Contains(st, c.post1) || !strings.Contains(st, c.post2) {
			t.Errorf("%s: 期待結果に %q と %q が無い:\n%s", c.name, c.post1, c.post2, st)
		}
		td := renderScoped(t, src, "サーバー", (*Model).valueTestsDoc)
		if !strings.Contains(td, "| 期待値: 載り方 |") || !strings.Contains(td, " | "+c.ex1+" |") || !strings.Contains(td, " | "+c.ex2+" |") {
			t.Errorf("%s: テストデータの期待値の列が無い:\n%s", c.name, td)
		}
	}
}

// 文字列の値も書ける（前から書けた。期待結果の文に「」で出る）
func TestAfterIsTextValue(t *testing.T) {
	src := afterIsSpec(`  item 案内の文: text 0..20 of サーバー.一覧を取得する { describe "一覧に添える案内の文" }
  after サーバー.一覧を取得する is 取得完了 {
    案内の文 is "載っています" when 状態 is 貸出可
    案内の文 is "載っていません" when 状態 is 貸出中
  }
`)
	if got := diagLines(t, src); strings.Contains(got, "a.furumospec:") && !strings.Contains(got, ": warning: ") {
		t.Errorf("エラーがある:\n%s", got)
	}
	st := renderScoped(t, src, "サーバー", (*Model).testsDoc)
	for _, want := range []string{"「取得完了」を返す。案内の文は「載っています」", "「取得完了」を返す。案内の文は「載っていません」"} {
		if !strings.Contains(st, want) {
			t.Errorf("期待結果に %q が無い:\n%s", want, st)
		}
	}
}

// 列挙に無い値の名前は、列挙の値の候補を添えてエラーにする
func TestAfterIsUnknownEnumValue(t *testing.T) {
	got := diagLines(t, afterIsSpec(`  item 載り方: 載っている | 載っていない of サーバー.一覧を取得する { describe "一覧に本が載っているか" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載ってる when 状態 is 貸出可
    載り方 is 載っていない when 状態 is 貸出中
  }
`))
	want := `"載ってる" is not a value of "載り方". did you mean: 載っている`
	if !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 結果に付く値（データソースが呼び出しそのもの）は、期待結果の列に書く。「項目 is 値 when 条件」の行は、テストケースの経路の
// 条件と両立する行だけにする。1つに決まれば値だけ、決まらなければ残った行で書く。事後条件は、状態の変化が無ければ「変わらない」
func TestResultValueInExpect(t *testing.T) {
	src := afterIsSpec(`  item 種類: 一般 | 学生 of environment { describe "会員の種類" }
  item 載った冊数: int 0..1 of サーバー.一覧を取得する { describe "一覧に載った冊数" }
  item 貸出期間: int 1..30 of サーバー.一覧を取得する { describe "貸出期間" }
  after サーバー.一覧を取得する is 取得完了 {
    載った冊数 is 1 when 状態 is 貸出可
    載った冊数 is 0 when 状態 is 貸出中
    貸出期間 is 21 when 種類 is 学生
    貸出期間 is 14 when 種類 is 一般
  }
`)
	st := renderScoped(t, src, "サーバー", (*Model).testsDoc)
	for _, want := range []string{
		"| 「取得完了」を返す。載った冊数は1。貸出期間は、種類が学生なら21、一般なら14 | 変わらない |",
		"| 「取得完了」を返す。載った冊数は0。貸出期間は、種類が学生なら21、一般なら14 | 変わらない |",
	} {
		if !strings.Contains(st, want) {
			t.Errorf("%q が無い:\n%s", want, st)
		}
	}
}

// 結果に付く値の置き場は範囲で変える。アプリの範囲は事前条件の呼び出しの結果の文に続け、E2Eテストは結果を受け取った行の
// 期待結果に括弧で添える。どちらも経路の条件で絞る
func TestResultValueByScope(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/app-call/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	app := renderScoped(t, string(src), "アプリ", (*Model).testsDoc)
	for _, want := range []string{
		"図書館のサーバーの「貸出できる本の一覧を求める」の呼び出しが「取得完了」を返す。載った冊数は1",
		"図書館のサーバーの「貸出できる本の一覧を求める」の呼び出しが「取得完了」を返す。載った冊数は0",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("アプリの範囲の事前条件に %q が無い:\n%s", want, app)
		}
	}
	m := buildSrcNotes(t, string(src))
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"一覧が表示される（図書館のサーバーの応答: 載った冊数は1）", "一覧が表示される（図書館のサーバーの応答: 載った冊数は0）"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("E2Eテストの期待結果に %q が無い:\n%s", want, data)
		}
	}
}

// 検査のエラーがあっても作る（題材は、閉じる操作と、待つあいだの割り込みを書いていない）
func buildSrcNotes(t *testing.T, src string) *Model {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	return m
}

// どの分岐先でも期待結果と事後条件が同じ判断も、同値分割に出し、表のすぐ下に、テストで区別できないことを書く。coverage は、
// 数えずに知らせる。テストデータの境界値の行は残す（事前条件の値として要る）
func TestSameResultDecisionReported(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/no-difference/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	design := renderScoped(t, string(src), "サーバー", (*Model).testDesignDoc)
	if !strings.Contains(design, "判断: 本の1冊について、貸出できる本の一覧に載せるかを決める") || !strings.Contains(design, "| EP3 | 有効 | 状態と展示の終了日の有無と今日と展示の終了日 | 状態が貸出中か廃棄済みか、「展示の終了日の有無があり」で今日が展示の終了日より後 | 「載せない」 | 3-a |\n\n"+sameResultText) {
		t.Errorf("判断の表と、表のすぐ下の文が無い:\n%s", design)
	}
	m := buildSrcNotes(t, string(src))
	cov := m.ValueCoverage()
	found := false
	for _, c := range cov {
		if c.System == "サーバー" && len(c.SameResult) == 1 && c.SameResult[0] == "サーバー.一覧に載せるかを判定する" {
			found = true
		}
	}
	if !found {
		t.Errorf("coverage が判断を知らせない: %+v", cov)
	}
	data := renderScoped(t, string(src), "サーバー", (*Model).valueTestsDoc)
	if !strings.Contains(data, "今日が展示の終了日と同じ") {
		t.Errorf("テストデータの境界値の行が無い:\n%s", data)
	}
}

// 行ごとに分けていない事後条件は、テストケースの事後条件で、どの行から読んでも同じ（ユースケースのトリガーの前に手順の行が
// あるテストケースで、テスト設計仕様書の事後条件が空になっていた）
func TestPostAtUnsplit(t *testing.T) {
	cells := []string{"1. 起動する" + rowSep + "2. 押す", "表示される" + rowSep + "送ったと表示される", "- 送った注文\n- 決済のサービスの「払う」を呼び出してある"}
	for _, row := range []int{0, 1} {
		if got := postAt(cells, row); got != cells[2] {
			t.Errorf("手順%dの事後条件が %q", row+1, got)
		}
	}
}

// 分岐先の期待結果と事後条件は、集合として比べる。case の順を入れ替えても、テスト設計仕様書と coverage は同じ
func TestSameResultCaseOrder(t *testing.T) {
	var designs []string
	var covs []string
	for _, dir := range []string{"no-difference", "case-order"} {
		src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/" + dir + "/spec.furumospec")
		if err != nil {
			t.Fatal(err)
		}
		designs = append(designs, renderScoped(t, string(src), "サーバー", (*Model).testDesignDoc))
		covs = append(covs, fmt.Sprintf("%+v", buildSrcNotes(t, string(src)).ValueCoverage()))
	}
	if designs[0] != designs[1] {
		t.Errorf("テスト設計仕様書が違う:\n%s\n---\n%s", designs[0], designs[1])
	}
	if covs[0] != covs[1] {
		t.Errorf("coverage が違う:\n%s\n---\n%s", covs[0], covs[1])
	}
}

// テストケースが通る分岐先が1つなら、同じ分岐先の条件の行が2つあっても、知らせない（分岐先で数える）
func TestSameResultRepeatedDest(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/repeated-dest/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range buildSrcNotes(t, string(src)).ValueCoverage() {
		if len(c.SameResult) > 0 {
			t.Errorf("知らせた: %v", c.SameResult)
		}
	}
}

// 期待結果の集合が同じでも、期待結果と事後条件の組が違えば、同値分割に出す
func TestSameResultExpectPostPairs(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/same-result/expect-post-pairs/spec.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range buildSrcNotes(t, string(src)).ValueCoverage() {
		if len(c.SameResult) > 0 {
			t.Errorf("知らせた: %v", c.SameResult)
		}
	}
	design := renderScoped(t, string(src), "サーバー", (*Model).testDesignDoc)
	if !strings.Contains(design, "| 状態が貸出可 |") {
		t.Errorf("載せるかの判断が表に無い:\n%s", design)
	}
}
