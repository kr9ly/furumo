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

// 結果のあとの値は、テスト仕様書の事後条件に、state の文のあとに出る。範囲で用意できない項目（アプリから見たサーバーのカートの数）は出ない。
func TestAfterTextsInTestSpec(t *testing.T) {
	m := loadShopSample(t, nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	posts := postTexts(m)
	for _, want := range [][2]string{
		{"カートに商品が入っている", "カートの数が1増える"},
		{"カートの数が、新しい数になる", "サーバーが持つ記録の「カートの商品の数を、新しい数に書き換える」を呼び出してある"},
	} {
		if !hasPostPair(posts, want[0], want[1]) {
			t.Errorf("%q のあとに %q が続く事後条件が無い:\n%s", want[0], want[1], strings.Join(posts, "\n"))
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if all := strings.Join(postTexts(m), "\n"); strings.Contains(all, "カートの数が") {
		t.Errorf("アプリの仕様書に、サーバーのカートの数の文が出た")
	}
}

// 同じ項目の「is 値 when 条件」は、1つの文にする。列挙で分ける行は、2つ目から主語を省く。範囲の中の system が返す値も出す。
func TestAfterTextsIs(t *testing.T) {
	m := loadGuideLibrary(t)
	if posts := postTexts(m); !hasPostPair(posts, "借りている冊数が、借りる冊数だけ増える", "返却までの日数が、会員の種類が学生なら21、一般なら14") {
		t.Errorf("結果のあとの値の文が無い:\n%s", strings.Join(posts, "\n"))
	}
}

// テストデータの「結果のあと:」の列にも、範囲の中の system が返す値を出す。その値を決める条件が読む項目（会員の種類）も、列に出す。
func TestValueTestsAfterReturned(t *testing.T) {
	m := loadGuideLibrary(t)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"| 延滞している冊数 | 会員の種類 | 借りる冊数 | 結果のあと: 借りている冊数 | 結果のあと: 返却までの日数 |",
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

// 呼び出し元の一覧から作る、範囲の中から外への呼び出しは、全部の経路を読んで集めたものと同じ。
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
