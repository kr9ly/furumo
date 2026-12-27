package model

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 事後条件の文の並び（テストケースごとに1つ）。
func postTexts(m *Model) []string {
	var out []string
	for _, r := range m.testRows(m.seqs) {
		out = append(out, r.state)
	}
	return out
}

// 文 a のすぐあとに文 b が続く事後条件があるか。
func hasPostPair(posts []string, a, b string) bool {
	for _, p := range posts {
		if i := strings.Index(p, a); i >= 0 && strings.Index(p[i+len(a):], b) >= 0 && strings.Index(p[i+len(a):], b) <= 8 {
			return true
		}
	}
	return false
}

// 事後条件の値は、テスト仕様書の事後条件に、state の文のあとに出る。テスト対象で準備できない項目（アプリから見たサーバーのカート内の数量）は出ない。
func TestAfterTextsInTestSpec(t *testing.T) {
	m := loadShopSample(t, nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	posts := postTexts(m)
	for _, want := range [][2]string{
		{"カートに商品が入っている", "カート内の数量が1増える"},
		{"カート内の数量が、変更後の数量になる", "データベースの「カートの商品の数を、新しい数に書き換える」を呼び出してある"},
	} {
		if !hasPostPair(posts, want[0], want[1]) {
			t.Errorf("%q のあとに %q が続く事後条件が無い:\n%s", want[0], want[1], strings.Join(posts, "\n"))
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(postTexts(m), "\n"); strings.Contains(all, "カート内の数量が") {
		t.Errorf("アプリの仕様書に、サーバーのカート内の数量の文が出た")
	}
}

// 同じ項目の「is 値 when 条件」は、1つの文にする。列挙で分ける行は、2つ目から主語を省く。テスト対象のsystemが返す値も出す。
func TestAfterTextsIs(t *testing.T) {
	m := loadGuideLibrary(t)
	if posts := postTexts(m); !hasPostPair(posts, "借りている冊数が、借りる冊数だけ増える", "返却までの日数が、会員の種類が学生なら21、一般なら14") {
		t.Errorf("結果のあとの値の文が無い:\n%s", strings.Join(posts, "\n"))
	}
}

// テストデータの「期待値:」の列にも、テスト対象のsystemが返す値を出す。その値を決める条件が読む項目（会員の種類）も、列に出す。
func TestValueTestsAfterReturned(t *testing.T) {
	m := loadGuideLibrary(t)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"| 延滞している冊数 | 会員の種類 | 借りる冊数 | 期待値: 借りている冊数 | 期待値: 返却までの日数 |",
		"| 1 | 1-a | 借りている冊数に借りる冊数を足した数が、貸し出しの上限と同じ。延滞している冊数が0。借りる冊数が5 | 10 | 5 | 0 | 学生 | 5 | 10 | 21 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// ガイドの values のページの、例の全体（図書館）。範囲は図書館。
func loadGuideLibrary(t *testing.T) *Model {
	t.Helper()
	src, err := os.ReadFile("../../docs/guide/values.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	i := strings.Index(text, "## 例の全体")
	i += strings.Index(text[i:], "```furumospec\n") + len("```furumospec\n")
	j := i + strings.Index(text[i:], "\n```")
	f, errs := syntax.Parse("a.furumospec", text[i:j])
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"図書館"}); err != nil {
		t.Fatal(err)
	}
	return m
}

// 呼び出し元の一覧から作る、テスト対象からテスト対象外への呼び出しは、全部の経路を読んで集めたものと同じ。
func TestOutgoingCallsMatchesScan(t *testing.T) {
	m := loadShopSample(t, nil)
	for _, scope := range [][]string{nil, {"アプリ"}, {"サーバー"}} {
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		got, want := m.outgoingCalls(), m.outgoingCallsScan()
		if len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("%v: 呼び出し元の一覧から %d 件、経路から %d 件", scope, len(got), len(want))
		}
	}
}

// after の「項目 to 式」が、分岐の条件が読まない項目を読むとき（返金で残高が増える）、その項目も列に出す。
// 出さないと、期待値の残高がどの値から来たかを、表から読めない。
func TestValueTestsAfterToReadsItemOutsideConditions(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", `
shape 中 { }
system アプリ as 中 { @exclude "呼ぶ側としてだけ置く" }
system 店 as 中 {
  entity 会員 { }
  entity 注文 { }
  decision 返金を確かめる() { result 返金できる; fail 超えている }
  entry 返金する command by アプリ {
    call 返金を確かめる() {
      when result 返金できる { result 返金した }
      when fail 超えている { fail 超えている }
    }
  }
}
usecase 返金する {
  from 店.返金する {
    case 店.返金を確かめる is 返金できる { scenario 返金する }
    case 店.返金を確かめる is 超えている { scenario 超えて返金できない }
  }
}
values 返金 {
  item 残高: int 0.. of 店.会員 { example 8000 }
  item 支払った額: int 0.. of 店.注文 { example 5000 }
  item 返金する額: int 1.. by アプリ { example 2000; untested under "アプリは1以上だけを送る" }
  店.返金を確かめる is 返金できる when 返金する額 <= 支払った額
  店.返金を確かめる is 超えている when 返金する額 > 支払った額
  after 店.返金する is 返金した { 残高 to 残高 + 返金する額 }
}
`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{"店"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 残高 | 支払った額 | 返金する額 | 期待値: 残高 |",
		"| 1 | 1-a | 返金する額が、支払った額と同じ | 8000 | 5000 | 5000 | 13000 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
