package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

func TestResolveStepRefs(t *testing.T) {
	text := "手順" + stepRefText(2) + "で始めた送信。手順3を見る。（手順" + stepRefText(4) + "のあと）"
	if got := resolveStepRefs(text, nil); got != "手順2で始めた送信。手順3を見る。（手順4のあと）" {
		t.Errorf("差し込みが無いとき: %q", got)
	}
	// 2つ目の手順の前に1行、4つ目の手順の前に1行を差し込んだ。目印の無い「手順3」は、書いた文字のまま
	if got := resolveStepRefs(text, []int{1, 3, 4, 6}); got != "手順3で始めた送信。手順3を見る。（手順6のあと）" {
		t.Errorf("差し込んだとき: %q", got)
	}
	if got := resolveStepRefs("手順"+stepRefText(9), []int{1, 3}); got != "手順9" {
		t.Errorf("対応の外の番号: %q", got)
	}
	for row, want := range map[int]int{-1: -1, 0: 0, 1: 2, 3: 5, 4: 6} {
		if got := renumRow(row, []int{1, 3, 4, 6}); got != want {
			t.Errorf("行 %d: %d（%d のはず）", row, got, want)
		}
	}
}

// 手順の番号の目印は、testCaseRows が番号に差し替える。どの文書にも、driftの文にも残らない。
// 題材は、番号の文を書く所を通るもの（同じ呼び出しが重なる、setup の行の時点、実行不可能、入力欄の差し込み）と、見本の全部。
func TestStepRefsNotLeft(t *testing.T) {
	type subject struct {
		name          string
		before, after []*syntax.File
	}
	parse := func(name, src string) []*syntax.File {
		f, errs := syntax.Parse(name, src)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", name, errs[0])
		}
		return []*syntax.File{f}
	}
	readDir := func(dir string) []*syntax.File {
		paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
		var files []*syntax.File
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, parse(p, string(data))...)
		}
		return files
	}
	subjects := []subject{
		{name: "入力欄", before: parse("a.furumospec", inputRowsSpec)},
		{name: "重なる呼び出し", before: parse("a.furumospec", hiddenCallSrc)},
		{name: "setup の時点", before: parse("a.furumospec", setupValueTimeSrc)},
		{name: "実行不可能", before: parse("a.furumospec", stepUnreachSrc)},
	}
	dirs, _ := filepath.Glob("../../samples/*/spec")
	for _, dir := range dirs {
		s := subject{name: dir, before: readDir(dir)}
		if change := filepath.Join(filepath.Dir(dir), "change", "spec"); fileExists(change) {
			s.after = readDir(change)
		}
		subjects = append(subjects, s)
	}
	leaked := func(text string) bool {
		return strings.ContainsRune(text, stepRefOpen) || strings.ContainsRune(text, stepRefClose)
	}
	render := func(name string, docs []view.Doc) {
		for _, d := range docs {
			for _, opts := range []view.Options{{Table: "md", Graph: "mermaid", Seq: "mermaid"}, {Table: "md", Graph: "text", Seq: "steps"}} {
				_, data, err := view.Render(d, opts)
				if err != nil {
					t.Fatalf("%s: %s: %v", name, d.ID, err)
				}
				if leaked(string(data)) {
					t.Errorf("%s: %s（%s）に、手順の番号の目印が残っている", name, d.ID, opts.Seq)
				}
			}
		}
	}
	for _, s := range subjects {
		if raceEnabled && isShopSample(s.name) {
			continue
		}
		restore := suspendForShop(s.name)
		m, _ := Build(s.before)
		scopes := [][]string{nil}
		for _, name := range sortedKeys(m.Systems) {
			scopes = append(scopes, []string{name})
		}
		for _, sc := range scopes {
			if err := m.SetScope(sc); err != nil {
				continue // 自分のテストを持たない system（呼ばれる側の準備だけ）
			}
			render(s.name, m.Views())
			for _, it := range m.DriftItems() {
				for _, l := range it.Lines {
					if leaked(l) {
						t.Errorf("%s: driftの項目 %s の文に、手順の番号の目印が残っている: %q", s.name, it.Name, l)
					}
				}
			}
		}
		m.SetScope(nil)
		if s.after != nil {
			after, _ := Build(s.after)
			render(s.name+"（変更点）", DiffViews(m, after))
		}
		restore()
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
