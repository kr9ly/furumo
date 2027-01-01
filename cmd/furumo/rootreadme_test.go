package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ルートのREADMEの「例: 会議室の予約」に載せた引用を、会議室の予約の見本と照らす。
//
// furumospecの例は、字下げの無い行で始まる宣言ごとに、見本のfurumospecの続いた行と同じでなければならない。空の行と
// @noteの行は比べない。シーケンス図は見本の仕様書の図と、表の行は見本の仕様書の表の行と照らす。checkのエラーは、
// 見本の複製からREADMEの書いたとおりにwhenを消してcheckを実行し、エラーの行の全部と照らす。
func TestRootReadmeQuotes(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "\n## 例: 会議室の予約\n")
	if !ok {
		t.Fatal("README.md: 「例: 会議室の予約」の節が無い")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	dir := "../../samples/meeting-room"

	var specs, diagrams [][]string
	for _, src := range sampleSources(t, dir) {
		specs = append(specs, withoutNotes(src))
	}
	docs, err := filepath.Glob(filepath.Join(dir, "docs", "sequences.md"))
	if err != nil || len(docs) == 0 {
		t.Fatalf("シーケンス図が無い: %v", err)
	}
	doc, err := os.ReadFile(docs[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range mermaidBlocks(string(doc)) {
		diagrams = append(diagrams, trimmedLines(b))
	}

	furumospec, sequence, errors := 0, 0, 0
	for _, m := range mermaidBlocks(section) {
		sequence++
		want := strings.Join(trimmedLines(m), "\n")
		found := false
		for _, d := range diagrams {
			found = found || strings.Join(d, "\n") == want
		}
		if !found {
			t.Errorf("README.md: 同じシーケンス図が見本の仕様書に無い")
		}
	}
	blocks, _ := guideBlocks(section)
	for _, b := range blocks {
		switch first := b.lines[0]; {
		case strings.HasPrefix(first, "entity "):
			furumospec++
			for _, decl := range declarations(b.lines) {
				if lines := withoutNotes(trimmedLines(decl)); !copiedFrom(specs, lines) {
					t.Errorf("README.md: 見本のfurumospecに同じ行が無い:\n%s", strings.Join(decl, "\n"))
				}
			}
		case strings.HasPrefix(first, "spec/"):
			errors++
			got := errorsWithoutFirstWhen(t, dir)
			if want := strings.Join(b.lines, "\n"); strings.Join(got, "\n") != want {
				t.Errorf("README.md: checkのエラーが違う:\n%s\n--- 出力 ---\n%s", want, strings.Join(got, "\n"))
			}
		default:
			t.Errorf("README.md: 照らし方の無い引用がある: %s", first)
		}
	}
	if furumospec != 1 || sequence != 1 || errors != 1 {
		t.Errorf("README.md: furumospecの例が%d個、シーケンス図が%d個、エラーの引用が%d個", furumospec, sequence, errors)
	}

	tables := sampleTables(t, dir)
	quoted := mdTables(section)
	if len(quoted) != 2 {
		t.Errorf("README.md: 表が%d個", len(quoted))
	}
	for _, q := range quoted {
		for i, row := range q.rows {
			found := false
			for _, s := range tables {
				f, _ := rowIn(s, q.cols, row)
				found = found || f
			}
			if !found {
				t.Errorf("README.md: 表の行が見本の仕様書に無い:\n%s", q.raw[i])
			}
		}
	}
}

// 見本の複製から「when 予約 is not null」の3行と次の空の行を消して、checkのエラーの行を返す。
func errorsWithoutFirstWhen(t *testing.T, dir string) (out []string) {
	const when = "    when 予約 is not null {\n      fail 予約重複\n    }\n\n"
	files, err := filepath.Glob(filepath.Join(dir, "spec", "*.furumospec"))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := os.Mkdir(filepath.Join(tmp, "spec"), 0o755); err != nil {
		t.Fatal(err)
	}
	removed := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		removed += strings.Count(string(data), when)
		text := strings.Replace(string(data), when, "", 1)
		if err := os.WriteFile(filepath.Join(tmp, "spec", filepath.Base(f)), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if removed != 1 {
		t.Fatalf("消すwhenが%d個ある", removed)
	}
	var so, se bytes.Buffer
	run([]string{"check", "-no-cache", filepath.Join(tmp, "spec")}, &so, &se)
	for _, l := range strings.Split(so.String()+se.String(), "\n") {
		l, ok := strings.CutPrefix(l, tmp+string(filepath.Separator))
		if ok && !strings.Contains(l, ": warning: ") {
			out = append(out, l)
		}
	}
	return out
}

func mermaidBlocks(page string) (out [][]string) {
	parts := strings.Split(page, "\n```mermaid\n")
	for _, p := range parts[1:] {
		body, _, _ := strings.Cut(p, "\n```")
		out = append(out, strings.Split(body, "\n"))
	}
	return out
}

// 字下げの無い行で始まる宣言に分ける。
func declarations(lines []string) (out [][]string) {
	for _, l := range lines {
		if l != "" && l[0] != ' ' && l[0] != '}' || len(out) == 0 {
			out = append(out, nil)
		}
		out[len(out)-1] = append(out[len(out)-1], l)
	}
	return out
}

func withoutNotes(lines []string) (out []string) {
	for _, l := range lines {
		if !strings.HasPrefix(l, "@note") {
			out = append(out, l)
		}
	}
	return out
}
