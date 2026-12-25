package guide

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
	"github.com/kr9ly/furumo/internal/syntax"
)

type example struct {
	info, body string
	line       int
}

// ページの中の、furumospecの例を取り出す。
func examples(page string) []example {
	var out []example
	lines := strings.Split(page, "\n")
	for i := 0; i < len(lines); i++ {
		info, ok := strings.CutPrefix(lines[i], "```")
		if !ok || !strings.HasPrefix(info, "furumospec") {
			continue
		}
		start := i
		var body []string
		for i++; i < len(lines) && lines[i] != "```"; i++ {
			body = append(body, lines[i])
		}
		out = append(out, example{info, strings.Join(body, "\n"), start + 1})
	}
	return out
}

// 完結した例は、それだけで読み込んで、checkがエラーを報告しないこと。警告は、出てよい。
// 抜き出した例は、その行の全部が、同じページの完結した例のどれかの中に、その順で並んでいること。
func TestExamples(t *testing.T) {
	for _, name := range append([]string{Index}, Topics()...) {
		page, err := Page(name)
		if err != nil {
			t.Fatal(err)
		}
		var full []string
		for _, ex := range examples(page) {
			switch ex.info {
			case "furumospec":
				full = append(full, ex.body)
				f, errs := syntax.Parse(name+".furumospec", ex.body)
				if len(errs) > 0 {
					t.Errorf("%s:%d: 構文のエラー: %v", name, ex.line, errs[0])
					continue
				}
				_, diags := model.Build([]*syntax.File{f})
				for _, d := range diags {
					if !d.Note {
						t.Errorf("%s:%d: 例が検査を通らない: %v", name, ex.line, d)
						continue
					}
					t.Logf("%s:%d: %v", name, ex.line, d)
				}
			case "furumospec excerpt":
			default:
				t.Errorf("%s:%d: 例の種類 %q が分からない。furumospec か furumospec excerpt にする", name, ex.line, ex.info)
			}
		}
		for _, ex := range examples(page) {
			if ex.info != "furumospec excerpt" {
				continue
			}
			found := false
			for _, f := range full {
				found = found || containsLines(f, ex.body)
			}
			if !found {
				t.Errorf("%s:%d: 抜き出した例が、同じページの完結した例の中に無い", name, ex.line)
			}
		}
	}
}

// partの空でない行が、全部、wholeの中に、その順で現れるかどうか。行の前後の空白は比べない。
func containsLines(whole, part string) bool {
	var lines []string
	for _, l := range strings.Split(whole, "\n") {
		lines = append(lines, strings.TrimSpace(l))
	}
	at := 0
	for _, p := range strings.Split(part, "\n") {
		p = strings.TrimSpace(p)
		if p == "" || p == "…" {
			continue
		}
		for at < len(lines) && lines[at] != p {
			at++
		}
		if at == len(lines) {
			return false
		}
		at++
	}
	return true
}

// 最初のページの目次と、話題のページが、一致すること。
func TestIndexListsTopics(t *testing.T) {
	index, _ := Page("")
	listed := map[string]bool{}
	for _, m := range regexp.MustCompile("(?m)^- `([a-z0-9-]+)`: ").FindAllStringSubmatch(index, -1) {
		listed[m[1]] = true
	}
	for _, name := range Topics() {
		if !listed[name] {
			t.Errorf("話題 %q が、最初のページの目次に無い", name)
		}
		delete(listed, name)
	}
	for name := range listed {
		t.Errorf("目次の話題 %q の、ページが無い", name)
	}
	if _, err := Page("無い"); err == nil || !strings.Contains(err.Error(), "no topic") {
		t.Errorf("無い話題で、エラーにならない: %v", err)
	}
}

// ページの大きさ。最初のページは40行ほど、話題のページは350行まで。
// 話題のページは、規則ごとに見出しと例を付けるので長くなる。読む側は、見出しで要る規則を探す。
func TestPageSize(t *testing.T) {
	for _, name := range append([]string{Index}, Topics()...) {
		page, _ := Page(name)
		limit := 350
		if name == Index {
			limit = 45
		}
		if n := strings.Count(page, "\n"); n > limit {
			t.Errorf("%s: %d行。%d行までにする", name, n, limit)
		}
	}
}

// エージェント向けの指示に貼る文は、ルートのREADME.mdの「前提になること」のコードブロックと、同じ文であること。正はREADME.md。
func TestSnippetMatchesReadme(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	readme := string(data)
	at := strings.Index(readme, "自分のリポジトリのエージェント向けの指示に貼る")
	if at < 0 {
		t.Fatal("README.mdに、貼る文の段落が無い")
	}
	rest := readme[at:]
	open := strings.Index(rest, "```\n")
	if open < 0 {
		t.Fatal("README.mdの貼る文の段落のあとに、コードブロックが無い")
	}
	body := rest[open+4:]
	end := strings.Index(body, "```\n")
	if end < 0 {
		t.Fatal("README.mdの貼る文のコードブロックが閉じていない")
	}
	if got, want := SnippetText(), body[:end]; got != want {
		t.Errorf("docs/guide/agents-snippet.md が、README.mdの文と違う。\nREADME.md:\n%s\nagents-snippet.md:\n%s", want, got)
	}
	if _, err := Page(Snippet); err == nil {
		t.Errorf("貼る文が、話題として読める")
	}
}
