package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/docs/guide"
)

// ガイドのページに載せた出力の引用を、ページの例（か、隣に置いた題材）から作った出力と照らす。
//
// 引用と題材とコマンドの対応は、testdata/guide-quotes/ の定義ファイルに書く。ページには何も書かない（行数の上限を使わず、
// furumo guide の出力も変わらない）。定義は「キー: 値」の行の並び。
//
//	page     ページのファイル名
//	quote    引用のコードブロックの1行目の先頭（ページの中で1つに決まること）
//	from     題材。「ページ#番号」はページの何番目の完結した例か（1から）。「sample:パス」は見本のディレクトリ（書き換えない。
//	         出力のパスは、見本のディレクトリからにする）。ほかは定義の隣からのパス
//	replace  題材の中の文字列。with に置き換える。何組でも書ける。改行は \n
//	append   題材の終わりに足す行。何行でも書ける
//	file     題材を置くファイル名（出力の中の名前）。省くと g.furumospec
//	run      コマンドの引数。何行でも書ける。出力を全部つなげて照らす
//	match    part なら、引用の行が出力の行の中にあればよい。省くと、行の全体が一致すること
//
// 出力の引用でないコードブロックは、testdata/guide-quotes/unchecked に理由を書く。どちらにも無いブロックがあれば失敗にする
// （新しく足した引用が、照らされないまま残らないようにする）。

const guideQuoteDir = "testdata/guide-quotes"

type quoteDef struct {
	name, page, quote, from, file, match string
	replace, with, appends, runs         []string
}

// ページの、furumospecの例でないコードブロック。
type guideBlock struct {
	line  int
	lines []string
}

func guideBlocks(page string) (quotes []guideBlock, examples []string) {
	lines := strings.Split(page, "\n")
	for i := 0; i < len(lines); i++ {
		info, ok := strings.CutPrefix(lines[i], "```")
		if !ok {
			continue
		}
		start := i
		var body []string
		for i++; i < len(lines) && !strings.HasPrefix(lines[i], "```"); i++ {
			body = append(body, lines[i])
		}
		switch {
		case info == "furumospec":
			examples = append(examples, strings.Join(body, "\n")+"\n")
		case strings.HasPrefix(info, "furumospec"), info == "mermaid":
		default:
			quotes = append(quotes, guideBlock{start + 2, body})
		}
	}
	return quotes, examples
}

func readQuoteDefs(t *testing.T) []quoteDef {
	paths, err := filepath.Glob(filepath.Join(guideQuoteDir, "*.quote"))
	if err != nil {
		t.Fatal(err)
	}
	var out []quoteDef
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		d := quoteDef{name: filepath.Base(p), file: "g.furumospec"}
		for _, l := range strings.Split(strings.TrimRight(string(data), "\n"), "\n") {
			k, v, ok := strings.Cut(l, ": ")
			if !ok {
				k = strings.TrimSuffix(l, ":")
			}
			unquoted := strings.ReplaceAll(v, `\n`, "\n")
			switch k {
			case "page":
				d.page = v
			case "quote":
				d.quote = v
			case "from":
				d.from = v
			case "file":
				d.file = v
			case "match":
				d.match = v
			case "replace":
				d.replace = append(d.replace, unquoted)
			case "with":
				d.with = append(d.with, unquoted)
			case "append":
				d.appends = append(d.appends, v)
			case "run":
				d.runs = append(d.runs, v)
			default:
				t.Fatalf("%s: 分からないキー %q", d.name, k)
			}
		}
		if d.page == "" || d.quote == "" || d.from == "" || len(d.runs) == 0 || len(d.replace) != len(d.with) {
			t.Fatalf("%s: page、quote、from、run が要る。replace と with は同じ数", d.name)
		}
		out = append(out, d)
	}
	return out
}

func guidePage(t *testing.T, name string) string {
	page, err := guide.Page(strings.TrimSuffix(name, ".md"))
	if err != nil {
		data, err2 := os.ReadFile(filepath.Join("../../docs/guide", name))
		if err2 != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return string(data)
	}
	return page
}

// 題材を組み立てて、コマンドの出力の行を返す。
func quoteOutput(t *testing.T, d quoteDef) []string {
	if dir, ok := strings.CutPrefix(d.from, "sample:"); ok {
		return runQuote(d, filepath.Join("../..", dir), filepath.Join("../..", filepath.Dir(dir)))
	}
	var src string
	if page, num, ok := strings.Cut(d.from, "#"); ok {
		_, examples := guideBlocks(guidePage(t, page))
		n, err := strconv.Atoi(num)
		if err != nil || n < 1 || n > len(examples) {
			t.Fatalf("%s: 例 %q が無い", d.name, d.from)
		}
		src = examples[n-1]
	} else {
		data, err := os.ReadFile(filepath.Join(guideQuoteDir, d.from))
		if err != nil {
			t.Fatalf("%s: %v", d.name, err)
		}
		src = string(data)
	}
	for i, old := range d.replace {
		if !strings.Contains(src, old) {
			t.Fatalf("%s: 題材に %q が無い", d.name, old)
		}
		src = strings.Replace(src, old, d.with[i], 1)
	}
	for _, l := range d.appends {
		src += l + "\n"
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, d.file), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return runQuote(d, dir, dir)
}

// dir を読んでコマンドを実行し、出力のパスから trim を除いて、行に分ける。
func runQuote(d quoteDef, dir, trim string) []string {
	var out bytes.Buffer
	for _, cmd := range d.runs {
		run(append(strings.Fields(cmd), "-no-cache", dir), &out, &out)
	}
	return strings.Split(strings.ReplaceAll(out.String(), trim+string(filepath.Separator), ""), "\n")
}

func TestGuideQuotes(t *testing.T) {
	defs := readQuoteDefs(t)
	unchecked := map[string]bool{}
	data, err := os.ReadFile(filepath.Join(guideQuoteDir, "unchecked"))
	if err != nil {
		t.Fatal(err)
	}
	// 「ページ 1行目の先頭 | 理由」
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
	pages, err := filepath.Glob("../../docs/guide/*.md")
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, path := range pages {
		name := filepath.Base(path)
		if name == "agents-snippet.md" {
			continue
		}
		page, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		quotes, _ := guideBlocks(string(page))
		for _, b := range quotes {
			if len(b.lines) == 0 {
				continue
			}
			var mine []quoteDef
			for _, d := range defs {
				if d.page == name && strings.HasPrefix(strings.TrimSpace(b.lines[0]), d.quote) {
					mine = append(mine, d)
				}
			}
			listed := false
			for key := range unchecked {
				p, first, _ := strings.Cut(key, " ")
				if p == name && strings.HasPrefix(strings.TrimSpace(b.lines[0]), first) {
					unchecked[key], listed = true, true
				}
			}
			switch {
			case len(mine) > 1:
				t.Errorf("%s:%d: 定義が2つある", name, b.line)
			case len(mine) == 0 && !listed:
				t.Errorf("%s:%d: 引用を照らす定義も、照らさない理由も無い: %s", name, b.line, b.lines[0])
			case len(mine) == 1:
				d := mine[0]
				used[d.name] = true
				out := quoteOutput(t, d)
				for i, want := range b.lines {
					want = strings.TrimSpace(want)
					if want == "" {
						continue
					}
					found := false
					for _, got := range out {
						got = strings.TrimSpace(got)
						found = found || got == want || d.match == "part" && strings.Contains(got, want)
					}
					if !found {
						t.Errorf("%s:%d: 引用の行が出力に無い（%s）:\n%s\n--- 出力 ---\n%s", name, b.line+i, d.name, want, strings.Join(out, "\n"))
						break
					}
				}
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
