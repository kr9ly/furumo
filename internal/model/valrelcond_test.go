package model

import (
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// assume の関連端の条件は、state を条件にする assume と同じに、経路が読んだ値で効く。
func TestAssumeRelationEnd(t *testing.T) {
	doc := renderTests(t, loadDirFiles(t, "testdata/relcond"))
	if !strings.Contains(doc, "残り枚数が49以下") {
		t.Errorf("関連端の assume が効いていない:\n%s", doc)
	}
}

// 値の行の関連端の条件は、経路が言う有無で、条件の文から消える。言わない形はエラーにする。
func TestRelationEndConditions(t *testing.T) {
	base := func(assume, row string) string {
		data, err := os.ReadFile("testdata/relcond/a.furumospec")
		if err != nil {
			t.Fatal(err)
		}
		s := strings.Replace(string(data), "assume 注文.利用 is 外す利用 implies 残り枚数 < 50", assume, 1)
		return strings.Replace(s, "クーポン.残り枚数 >= 1\n", row+"\n", 1)
	}
	for _, c := range []struct{ assume, row, want string }{
		{"", "クーポン.残り枚数 >= 1 and 注文.利用 is not null", `"注文.利用" is "null"`},
		{"", "クーポン.残り枚数 >= 1 and 注文.利用 is 外す利用", `"注文.利用" is not "外す利用"`},
		{"assume 注文.利用.クーポン is null implies 残り枚数 < 50", "クーポン.残り枚数 >= 1", "follows more than one reference"},
		{"assume 注文.状態 is null implies 残り枚数 < 50", "クーポン.残り枚数 >= 1", "is not a reference of a given"},
		{"assume 外す利用.クーポン is null implies 残り枚数 < 50", "クーポン.残り枚数 >= 1", "has multiplicity 1"},
	} {
		f, errs := syntax.Parse("a.furumospec", base(c.assume, c.row))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		var msgs []string
		for _, d := range diags {
			if !d.Note {
				msgs = append(msgs, d.Error())
			}
		}
		got := strings.Join(msgs, "\n")
		if c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%s / %s: %q が出るはず:\n%s", c.assume, c.row, c.want, got)
		}
	}
}

func renderTests(t *testing.T, m *Model) string {
	t.Helper()
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	return renderDoc(m, "scenario-tests")
}

// 指す先が given のレコードである関連端は、指していないことが無い。経路が有無を言わない値の行に「is 名前」と
// 「is null」の両方を書いても、両方が成り立つ値の組は解かない。
func TestRelationEndTargetExcludesNull(t *testing.T) {
	data, err := os.ReadFile("testdata/relexcl/a.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	f, errs := syntax.Parse("a.furumospec", string(data))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("検査のエラー: %v", d)
		}
	}
}
