package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 見本のREADMEに載せた表の行を、その見本の仕様書の表と照らす。定義は書かない。
//
// READMEの表の列の名前が、仕様書の表の列の名前に全部あれば（並びと、省いた列は問わない）、データの行は、その仕様書の
// どれかの行と、同じ名前の列の値が全部同じでなければならない。仕様書の表は、見本の docs/ と、change/spec から作るテスト
// 仕様書の表。照らす表が無いか、行を書き換えて載せた表は、testdata/readme-quotes/unchecked-tables に理由を書く。

const readmeQuoteDir = "testdata/readme-quotes"

var readmeQuoteSamples = []string{"coupon", "meeting-room", "order-payment", "order-payment-app"}

type mdTable struct {
	line   int
	header string
	cols   []string
	rows   [][]string
	raw    []string
}

func mdCells(line string) []string {
	line = strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "|"), "|")
	cells := strings.Split(line, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

// text の表。コードブロックの中は除く。
func mdTables(text string) (out []mdTable) {
	lines := strings.Split(text, "\n")
	code := false
	for i := 0; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "```") {
			code = !code
			continue
		}
		if code || !strings.HasPrefix(lines[i], "|") || i+1 >= len(lines) || !strings.HasPrefix(lines[i+1], "|---") {
			continue
		}
		t := mdTable{line: i + 1, header: strings.TrimSpace(lines[i]), cols: mdCells(lines[i])}
		for i += 2; i < len(lines) && strings.HasPrefix(lines[i], "|"); i++ {
			t.rows = append(t.rows, mdCells(lines[i]))
			t.raw = append(t.raw, lines[i])
		}
		i--
		out = append(out, t)
	}
	return out
}

// 理由がこの文字列で始まる表は、続きに書いた列（READMEで足した列）を除いて、残りの列を照らす。
const readmeAddedColumn = "READMEで足した列を除いて照らす: "

// 理由がこの文字列の表は、定義を書いて、コマンドの出力と照らす。
const readmeByDefinition = "定義で照らす"

func (q mdTable) without(t *testing.T, column string) mdTable {
	for i, c := range q.cols {
		if c != column {
			continue
		}
		q.cols = append(append([]string(nil), q.cols[:i]...), q.cols[i+1:]...)
		rows := make([][]string, len(q.rows))
		for r, row := range q.rows {
			rows[r] = append(append([]string(nil), row[:i]...), row[i+1:]...)
		}
		q.rows = rows
		return q
	}
	t.Fatalf("unchecked-tables: 列 %q が無い: %s", column, q.header)
	return q
}

// 見本の仕様書の表。
func sampleTables(t *testing.T, dir string) (out []mdTable) {
	files, err := filepath.Glob(filepath.Join(dir, "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	changed, err := filepath.Glob(filepath.Join(dir, "change", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range append(files, changed...) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, mdTables(string(data))...)
	}
	change := filepath.Join(dir, "change", "spec")
	if _, err := os.Stat(change); err != nil {
		return out
	}
	// 変更後の見本は docs/ に全体の仕様書を置かないので、systemごとのテスト仕様書を作る
	for _, sys := range []string{"アプリ", "予約サーバー"} {
		var so, se bytes.Buffer
		if code := run([]string{"views", "scenario-tests", "-no-cache", "-system", sys, change}, &so, &se); code != 0 {
			t.Fatalf("%s: %s", change, se.String())
		}
		out = append(out, mdTables(so.String())...)
	}
	return out
}

// quoted の行が、spec の表の行にあるか。spec に quoted の列の名前が全部なければ、ok が偽。
func rowIn(spec mdTable, cols, row []string) (found, ok bool) {
	at := make([]int, len(cols))
	// 見出しが同じ表は、列の位置で照らす（境界値分析の表は、同じ名前の列が2つある）
	equal := strings.Join(spec.cols, "|") == strings.Join(cols, "|")
	for i, c := range cols {
		if equal {
			at[i] = i
			continue
		}
		at[i] = -1
		for j, have := range spec.cols {
			if have == c {
				at[i] = j
				break
			}
		}
		if at[i] < 0 {
			return false, false
		}
	}
	for _, r := range spec.rows {
		same := len(row) == len(cols)
		for i := range cols {
			same = same && at[i] < len(r) && r[at[i]] == row[i]
		}
		if same {
			return true, true
		}
	}
	return false, true
}

func TestReadmeTables(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(readmeQuoteDir, "unchecked-tables"))
	if err != nil {
		t.Fatal(err)
	}
	// 「READMEのパス 表の見出しの行 || 理由」
	type entry struct {
		reason string
		used   bool
	}
	unchecked := map[string]*entry{}
	for _, l := range strings.Split(string(data), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		key, reason, ok := strings.Cut(l, " || ")
		if !ok || reason == "" {
			t.Fatalf("unchecked-tables: 理由が無い: %q", l)
		}
		unchecked[key] = &entry{reason: reason}
	}
	for _, name := range readmeQuoteSamples {
		dir := filepath.Join("../../samples", name)
		path := "samples/" + name + "/README.md"
		page, err := os.ReadFile(filepath.Join(dir, "README.md"))
		if err != nil {
			t.Fatal(err)
		}
		specs := sampleTables(t, dir)
		for _, q := range mdTables(string(page)) {
			if reason, ok := unchecked[path+" "+q.header]; ok {
				unchecked[path+" "+q.header].used = true
				column, partly := strings.CutPrefix(reason.reason, readmeAddedColumn)
				if !partly {
					continue
				}
				q = q.without(t, column)
			}
			for i, row := range q.rows {
				found, comparable := false, false
				for _, s := range specs {
					f, ok := rowIn(s, q.cols, row)
					found, comparable = found || f, comparable || ok
				}
				if !comparable {
					t.Errorf("%s:%d: 照らす仕様書の表が無く、照らさない理由も無い: %s", path, q.line, q.header)
					break
				}
				if !found {
					t.Errorf("%s:%d: 表の行が仕様書に無い:\n%s", path, q.line+2+i, q.raw[i])
				}
			}
		}
	}
	for key, e := range unchecked {
		if !e.used {
			t.Errorf("unchecked-tables: 表が無い: %q", key)
		}
	}
}

// 見本のREADMEのコードブロックを照らす。定義の書き方は、ガイドの引用（guidequote_test.go）と同じ。page は、リポジトリの
// ルートからのREADMEのパス。
//
// 見本のファイルから、続いた行をそのまま写したブロックは、定義が要らない。出力の引用は、定義を書く。どちらでもないブロックは、
// testdata/readme-quotes/unchecked に理由を書く。引用の行のうち、「$ 」で始まる行と、「…」だけの行は照らさない。行の中の
// 「…」は、省いた部分。
func TestReadmeBlocks(t *testing.T) {
	defs := readQuoteDefs(t, readmeQuoteDir)
	data, err := os.ReadFile(filepath.Join(readmeQuoteDir, "unchecked"))
	if err != nil {
		t.Fatal(err)
	}
	tables, err := os.ReadFile(filepath.Join(readmeQuoteDir, "unchecked-tables"))
	if err != nil {
		t.Fatal(err)
	}
	// 「READMEのパス 1行目の先頭 || 理由」
	unchecked := map[string]bool{}
	for _, l := range strings.Split(string(data), "\n") {
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		key, reason, ok := strings.Cut(l, " || ")
		if !ok || reason == "" {
			t.Fatalf("unchecked: 理由が無い: %q", l)
		}
		unchecked[key] = false
	}
	used := map[string]bool{}
	for _, name := range readmeQuoteSamples {
		path := "samples/" + name + "/README.md"
		page, err := os.ReadFile(filepath.Join("../..", path))
		if err != nil {
			t.Fatal(err)
		}
		sources := sampleSources(t, filepath.Join("../../samples", name))
		blocks, _ := guideBlocks(string(page))
		// 表でも、unchecked-tables の理由が「定義で照らす」のものは、行をコードブロックと同じに照らす
		for _, q := range mdTables(string(page)) {
			if strings.Contains(string(tables), path+" "+q.header+" || "+readmeByDefinition) {
				blocks = append(blocks, guideBlock{q.line + 2, q.raw})
			}
		}
		for _, b := range blocks {
			if len(b.lines) == 0 {
				continue
			}
			first := strings.TrimSpace(b.lines[0])
			var mine []quoteDef
			for _, d := range defs {
				if d.page == path && strings.HasPrefix(first, d.quote) && strings.Contains(strings.Join(b.lines, "\n"), d.has) {
					mine = append(mine, d)
				}
			}
			listed := false
			for key := range unchecked {
				p, start, _ := strings.Cut(key, " ")
				if p == path && strings.HasPrefix(first, start) {
					unchecked[key], listed = true, true
				}
			}
			switch {
			case len(mine) > 1:
				t.Errorf("%s:%d: 定義が2つある", path, b.line)
			case len(mine) == 1:
				d := mine[0]
				used[d.name] = true
				out := quoteOutput(t, d)
				for i, want := range b.lines {
					want = strings.TrimSpace(want)
					if want == "" || want == "…" || strings.HasPrefix(want, "$ ") {
						continue
					}
					if !outputHas(out, want, d.match == "part") {
						t.Errorf("%s:%d: 引用の行が出力に無い（%s）:\n%s\n--- 出力 ---\n%s", path, b.line+1+i, d.name, want, strings.Join(out, "\n"))
						break
					}
				}
			case !listed && !copiedFrom(sources, b.lines):
				t.Errorf("%s:%d: 引用を照らす定義も、照らさない理由も無い: %s", path, b.line, b.lines[0])
			}
		}
	}
	for _, d := range defs {
		if !used[d.name] {
			t.Errorf("%s: 引用が無い（page か quote が合わない）", d.name)
		}
	}
	for key, ok := range unchecked {
		if !ok {
			t.Errorf("unchecked: 引用が無い: %q", key)
		}
	}
}

// 出力のどれかの行が want と合うか。want の「…」は、省いた部分。
func outputHas(out []string, want string, part bool) bool {
	parts := strings.Split(want, "…")
	for _, got := range out {
		got = strings.TrimSpace(got)
		if got == want {
			return true
		}
		if !part && len(parts) == 1 {
			continue
		}
		rest, all := got, true
		for _, p := range parts {
			var found bool
			_, rest, found = strings.Cut(rest, strings.TrimSpace(p))
			all = all && found
		}
		if all {
			return true
		}
	}
	return false
}

// 空の行を除いた、前後の空白の無い行。
func trimmedLines(lines []string) (out []string) {
	for _, l := range lines {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// 見本のfurumospecとソースコード。
func sampleSources(t *testing.T, dir string) (out [][]string) {
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.HasSuffix(path, ".md") {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, trimmedLines(strings.Split(string(data), "\n")))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// lines が、どれかのファイルの続いた行と同じか。
func copiedFrom(sources [][]string, lines []string) bool {
	want := strings.Join(trimmedLines(lines), "\n") + "\n"
	for _, src := range sources {
		if strings.Contains("\n"+strings.Join(src, "\n")+"\n", "\n"+want) {
			return true
		}
	}
	return false
}
