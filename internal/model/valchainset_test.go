package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 前の手順の値をつないだ表の、集合の列。
func renderChainSet(t *testing.T) string {
	t.Helper()
	m := loadDirFiles(t, "testdata/chainset")
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 手順で入れる集合は、件数と要素の値をまとめて1列にする。
func TestChainSetOneColumn(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "手順2: 会員が「ログインしている会員」で出荷が「未出荷」の注文（合計） |") {
		t.Errorf("集合の列が無い:\n%s", doc)
	}
	if strings.Contains(doc, "回目") {
		t.Errorf("1回しか入れない集合の列が、分かれた:\n%s", doc)
	}
}

// トリガーの時点の集合の組には、つながない表と同じに、含まれるレコードの名前を付ける。前の手順の集合には付けない。
func TestChainSetMemberName(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "| (500) (2500) | (「取り下げる注文」4999) (500) | 4999 |") {
		t.Errorf("組に名前が無い:\n%s", doc)
	}
}

// create [*] が写す値の期待値の列は、つないだ表にも出す。
func TestChainSetCreateEach(t *testing.T) {
	doc := renderChainSet(t)
	if !strings.Contains(doc, "最初: カートが「注文するカート」の明細（数量） | 期待値: 注文数量 |") || !strings.Contains(doc, "| (99) | (99) |") {
		t.Errorf("期待値の列が無い:\n%s", doc)
	}
}

// 条件に合わないレコードの列は、つないだ表にも、トリガーの時点の集合の列の名前で出す。
func TestChainSetNonMatch(t *testing.T) {
	doc := renderChainSet(t)
	for _, want := range []string{
		"手順2: 会員がほかの会員で出荷が「未出荷」の注文（合計） | 手順2: 会員が「ログインしている会員」で出荷が「出荷済み」の注文（合計） |",
		"| (「取り下げる注文」4999) (500) | 4999 | (5000) | (5000) |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 表の下の文は、どのレコードの項目かを言う。集合は一覧と呼ばない。
func TestChainSetNotes(t *testing.T) {
	doc := renderChainSet(t)
	for _, want := range []string{
		"\n会員が「ログインしている会員」で出荷が「未出荷」の注文の合計は、手順のあいだで同じ注文の値か決まらないので、前の手順の値とつないでいない\n",
		"\n会員が「ログインしている会員」で出荷が「未出荷」の注文は、手順で使う注文が1件ではないので、前の手順の値とつないでいない\n",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 境界値の組のほかの条件は、書いた順につなぐ。集合の条件が先なら、そのあとに1件の条件を続ける。
func TestBoundaryConditionOrder(t *testing.T) {
	m := loadDirFiles(t, "testdata/chainset")
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testDesignDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	want := "合計が4999の注文が1件以上あり、「取り下げる注文」の合計が1000以上 |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
}
