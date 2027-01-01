package model

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 戻った画面の読み込みの結果で、経路が消したレコードを含めた集合の件数が違えば、件数ごとにテストケースを分ける。
// 全部消えて「無い」になる側は、消した件数だけあることを事前条件にする
func TestCountBranchAfterRemoval(t *testing.T) {
	paths, err := filepath.Glob("../../samples/meeting-room/change/spec/*.furumospec")
	if err != nil || len(paths) == 0 {
		t.Fatalf("題材が無い: %v", err)
	}
	sort.Strings(paths)
	var files []*syntax.File
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, errs := syntax.Parse(filepath.Base(p), string(src))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d.Msg)
		}
	}
	var rows []string
	for _, line := range strings.Split(testsText(t, m), "\n") {
		if strings.Contains(line, "| 2. 取り消すボタンを押す |") {
			rows = append(rows, line)
		}
	}
	want := [][]string{
		{"| 「社員の予約」が2件以上ある |", "自分の予約の一覧と、取り消すボタンが表示される |"},
		{"| 「社員の予約」が1件だけある |", "予約が無いことと、読み込み直すボタンが表示される |"},
	}
	if len(rows) != len(want) {
		t.Fatalf("取り消すの行が%d本でない: %q", len(want), rows)
	}
	for i, w := range want {
		for _, s := range w {
			if !strings.Contains(rows[i], s) {
				t.Errorf("%d本目の行に %q が無い: %q", i+1, s, rows[i])
			}
		}
	}
}
