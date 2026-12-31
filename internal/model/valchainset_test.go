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
