package model

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

func parseDir(t *testing.T, dir string) []*syntax.File {
	t.Helper()
	var files []*syntax.File
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".furumospec" {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		f, errs := syntax.Parse(path, string(src))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
		return nil
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("読めない: %s %v", dir, err)
	}
	return files
}

// 変えたあとの合計の項目は、集合を変える文と、その集合の合計を読む式の両方があるときだけ作る。
func TestSumAfterItemsOnlyWhenNeeded(t *testing.T) {
	// 集合を変えるが合計を読まない題材と、関係を使わない題材
	var dirs []string
	for _, name := range []string{"relation-values/add", "relation-values/remove", "expense"} {
		dirs = append(dirs, "../../cmd/furumo/testdata/corpus/"+name)
	}
	for _, dir := range dirs {
		m, _ := Build(parseDir(t, dir))
		if m.vals != nil && len(m.vals.sumAfter) != 0 {
			t.Errorf("%s: 要らない項目を %d 個作った", dir, len(m.vals.sumAfter))
		}
	}
	m, _ := Build(parseDir(t, "../../cmd/furumo/testdata/corpus/relation-values/sum"))
	if len(m.vals.sumAfter) == 0 {
		t.Error("合計を前後で読む題材で、項目を作っていない")
	}
}

// 変化の後で合計を読まない経路では、作った項目は、出力とエラーを変えない。
func TestSumAfterItemsUnused(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/relation-values/sum/sum.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(src), "sum 元.会員.ポイント >= 800", "count 元.会員 >= 3")
	render := func() string {
		f, errs := syntax.Parse("sum.furumospec", text)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		var b strings.Builder
		for _, d := range diags {
			b.WriteString(d.Msg + "\n")
		}
		for _, kind := range []string{"scenario-tests", "test-data", "test-design"} {
			for _, v := range m.ViewsOf(kind) {
				j, _ := json.Marshal(v.Blocks)
				b.Write(append(j, 10))
			}
		}
		return b.String()
	}
	with := render()
	noSumAfter = true
	defer func() { noSumAfter = false }()
	if without := render(); with != without {
		t.Errorf("出力が違う:\n%s\n---\n%s", with, without)
	}
}

// 変化の前と後で読める合計は、要素の項目1つの合計と定数の足し引き。計算に使う合計は、読めないと言う。
func TestSumInCalculationAroundChanges(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/relation-values/sum/sum.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	for expr, readable := range map[string]bool{"sum 元.会員.ポイント + 1": true, "sum 元.会員.ポイント * 2": false} {
		f, errs := syntax.Parse("sum.furumospec", strings.ReplaceAll(string(src), "sum 元.会員.ポイント >= 800", expr+" >= 800"))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		reported := false
		for _, d := range diags {
			reported = reported || strings.Contains(d.Msg, "reads a sum in a calculation")
		}
		if reported == readable {
			t.Errorf("%s: エラー %v", expr, diags)
		}
	}
}

// 変化の前と後で読める件数の計算は、足し引きと定数倍。
func TestCountInCalculationAroundChanges(t *testing.T) {
	src, err := os.ReadFile("../../cmd/furumo/testdata/corpus/relation-values/add/add.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	for expr, readable := range map[string]bool{"count 元.会員 * 2 + 1": true, "count 元.会員 * count 元.会員": false, "floor(count 元.会員 / 2)": false} {
		f, errs := syntax.Parse("add.furumospec", strings.ReplaceAll(string(src), "count 元.会員 >= 3", expr+" >= 3"))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		failed := false
		for _, d := range diags {
			failed = failed || strings.Contains(d.Msg, "this is not supported") || strings.Contains(d.Msg, "in a calculation")
		}
		if failed == readable {
			t.Errorf("%s: エラー %v", expr, diags)
		}
	}
}
