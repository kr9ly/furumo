package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"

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
//	         出力のパスは、見本のディレクトリからにする）。ほかは定義の隣からのパス。
//	         「git:パス」は見本の全体。複製を main にコミットしてから replace を当てる（コマンドの {code} は複製の場所）。
//	         「sample:」の題材に replace を書くと、複製を書き換える（コマンドの {orig} は書き換える前の場所）
//	replace  題材の中の文字列。with に置き換える。何組でも書ける。改行は \n
//	append   題材の終わりに足す行。何行でも書ける
//	file     題材を置くファイル名（出力の中の名前）。省くと g.furumospec
//	run      コマンドの引数。何行でも書ける。出力を全部つなげて照らす
//	has      引用の中にある文字列。1行目の先頭が同じ引用を区別する
//	base-replace, base-with  from が git: の題材で、コミットの前に当てる置き換え
//	match    part なら、引用の行が出力の行の中にあればよい。省くと、行の全体が一致すること
//
// 出力の引用でないコードブロックは、testdata/guide-quotes/unchecked に理由を書く。どちらにも無いブロックがあれば失敗にする
// （新しく足した引用が、照らされないまま残らないようにする）。

const guideQuoteDir = "testdata/guide-quotes"

type quoteDef struct {
	name, page, quote, from, file, match string
	replace, with, appends, runs         []string
	has                                  string // 1行目が同じ引用を区別する、引用の中の文字列
	// from が git: の題材で、コミットの前に当てる書き換え
	baseReplace, baseWith []string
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

func readQuoteDefs(t *testing.T, defDir string) []quoteDef {
	paths, err := filepath.Glob(filepath.Join(defDir, "*.quote"))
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
			case "has":
				d.has = v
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
			case "base-replace":
				d.baseReplace = append(d.baseReplace, unquoted)
			case "base-with":
				d.baseWith = append(d.baseWith, unquoted)
			case "append":
				d.appends = append(d.appends, v)
			case "run":
				d.runs = append(d.runs, v)
			default:
				t.Fatalf("%s: 分からないキー %q", d.name, k)
			}
		}
		if d.page == "" || d.quote == "" || d.from == "" || len(d.runs) == 0 || len(d.replace) != len(d.with) || len(d.baseReplace) != len(d.baseWith) {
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
	if dir, ok := strings.CutPrefix(d.from, "git:"); ok {
		return runGitQuote(t, d, filepath.Join("../..", dir))
	}
	if dir, ok := strings.CutPrefix(d.from, "sample:"); ok {
		orig := filepath.Join("../..", dir)
		// ネットショップの見本は大きいので、検証モードを切る。検証は TestShopSampleVerified がする
		if strings.HasPrefix(dir, "samples/shop/") {
			defer model.SuspendVerify()()
		}
		if len(d.replace) == 0 && len(d.appends) == 0 {
			return runQuote(d, orig, filepath.Dir(orig))
		}
		return runQuote(d, editedSample(t, d, orig), "")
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
		args := strings.Fields(cmd)
		// {orig} は、書き換える前の見本のディレクトリ（-before に渡す）
		if orig, ok := strings.CutPrefix(d.from, "sample:"); ok {
			for i := range args {
				args[i] = strings.ReplaceAll(args[i], "{orig}", filepath.Join("../..", orig))
			}
		}
		run(append(args, "-no-cache", dir), &out, &out)
	}
	if trim == "" {
		trim = filepath.Dir(dir)
	}
	return strings.Split(strings.ReplaceAll(out.String(), trim+string(filepath.Separator), ""), "\n")
}

func TestGuideQuotes(t *testing.T) {
	defs := readQuoteDefs(t, guideQuoteDir)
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
				if raceEnabled && strings.HasPrefix(d.from, "sample:samples/shop/") {
					continue
				}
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

// 見本の複製を作って、題材の書き換えを当てる。複製の場所は、一時ディレクトリの下の、見本と同じ名前のディレクトリ（spec）。
func editedSample(t *testing.T, d quoteDef, orig string) string {
	dir := filepath.Join(t.TempDir(), filepath.Base(orig))
	if err := os.CopyFS(dir, os.DirFS(orig)); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.furumospec"))
	if err != nil {
		t.Fatal(err)
	}
	editFiles(t, d.name, files, d.replace, d.with)
	if len(d.appends) > 0 {
		if err := os.WriteFile(filepath.Join(dir, d.file), []byte(strings.Join(d.appends, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// files のうち、old があるはじめのファイルで、old の1か所を置き換える。old が無ければ失敗。
func editFiles(t *testing.T, name string, files, replace, with []string) {
	for i, old := range replace {
		done := false
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), old) {
				continue
			}
			if err := os.WriteFile(f, []byte(strings.Replace(string(data), old, with[i], 1)), 0o644); err != nil {
				t.Fatal(err)
			}
			done = true
			break
		}
		if !done {
			t.Fatalf("%s: 題材に %q が無い", name, old)
		}
	}
}

// 見本の全体を一時ディレクトリに複製して、base-replace を当てた状態を main にコミットしてから、replace を当てて、コマンドを
// 実行する。コマンドの {code} は複製のディレクトリで、furumospecのディレクトリ（spec）は最後に足す。
//
// gitは、利用者とシステムの設定を読まず、一時ディレクトリの外のリポジトリを探さない。
func runGitQuote(t *testing.T, d quoteDef, orig string) []string {
	tmp := t.TempDir()
	// gitのフックの中でテストを実行すると、これらが呼び出し元のリポジトリを指す
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	// 利用者のキャッシュのディレクトリに書かない
	t.Setenv("FURUMO_CACHE", "off")
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(tmp))
	dir := filepath.Join(tmp, filepath.Base(orig))
	if err := os.CopyFS(dir, os.DirFS(orig)); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, pattern := range []string{"spec/*.furumospec", "*.go", "*.ts", "src/*.ts", "test/*.ts"} {
		found, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, found...)
	}
	git := func(args ...string) {
		args = append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%s: git %v: %v\n%s", d.name, args, err, out)
		}
	}
	editFiles(t, d.name, files, d.baseReplace, d.baseWith)
	git("init", "-q", "-b", "main")
	git("add", "-A")
	git("commit", "-q", "-m", "base")
	editFiles(t, d.name, files, d.replace, d.with)
	var out bytes.Buffer
	for _, cmd := range d.runs {
		args := strings.Fields(strings.ReplaceAll(cmd, "{code}", dir))
		run(append(args, filepath.Join(dir, "spec")), &out, &out)
	}
	return strings.Split(strings.ReplaceAll(out.String(), dir+string(filepath.Separator), ""), "\n")
}
