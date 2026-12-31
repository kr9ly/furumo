package reference

import (
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 「書ける場所」の表の名前と、パーサーのブロックの種類の名前の対応。
var places = map[string]string{
	"トップレベル":      "the top level",
	"shape":       "shape",
	"system":      "system",
	"systemのfail": "fail directly under system",
	"entity":      "entity",
	"値":           "state value",
	"関連端":         "references",
	"screen":      "screen",
	"operation":   "operation",
	"decision":    "decision",
	"結果":          "operation result",
	"policy":      "policy",
	"本体":          "body",
	"group":       "group",
	"usecase":     "usecase",
	"scenario":    "scenario",
	"e2e":         "e2e",
	"setup":       "setup",
	"values":      "values",
	"item":        "item",
	"rule":        "rule",
	"bound":       "bound",
	"range":       "range",
	"列挙の値":        "enumeration value",
}

var code = regexp.MustCompile("`([^`]*)`")

// 表の行を、列に分ける。「\|」は、列の区切りではない。
func cells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(strings.TrimSuffix(line, "|"), "|")
	var out []string
	var cur strings.Builder
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) && line[i+1] == '|' {
			cur.WriteByte('|')
			i++
			continue
		}
		if line[i] == '|' {
			out = append(out, strings.TrimSpace(cur.String()))
			cur.Reset()
			continue
		}
		cur.WriteByte(line[i])
	}
	return append(out, strings.TrimSpace(cur.String()))
}

// 見出し（「## 」で始まる行）の節の、表の行を返す。見出しの行と区切りの行は除く。
func rows(t *testing.T, heading string) [][]string {
	t.Helper()
	var out [][]string
	in := false
	for _, line := range strings.Split(Page(), "\n") {
		if strings.HasPrefix(line, "## ") {
			in = line == "## "+heading
			continue
		}
		if !in || !strings.HasPrefix(line, "|") || strings.HasPrefix(line, "|---") {
			continue
		}
		c := cells(line)
		if c[0] == "構文" || c[0] == "場所" {
			continue
		}
		out = append(out, c)
	}
	if len(out) == 0 {
		t.Fatalf("節 %q に表が無い", heading)
	}
	return out
}

// 「、」で区切った、名前の並びを返す。バッククォートを除く。
func names(cell string) []string {
	var out []string
	for _, s := range strings.Split(cell, "、") {
		out = append(out, strings.ReplaceAll(strings.TrimSpace(s), "`", ""))
	}
	return out
}

func sorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// 「書ける場所」の表の名前が、パーサーのブロックの種類と、1つずつ対応すること。
func TestPlaces(t *testing.T) {
	parser := syntax.Places()
	listed := map[string]bool{}
	for _, r := range rows(t, "書ける場所") {
		label := strings.ReplaceAll(r[0], "`", "")
		if places[label] == "" {
			t.Errorf("場所 %q は、テストの対応表に無い", label)
		}
		listed[label] = true
	}
	for label, ctx := range places {
		if !listed[label] {
			t.Errorf("場所 %q が、ページの表に無い", label)
		}
		if parser[ctx] == nil {
			t.Errorf("場所 %q のブロック %q は、パーサーに無い", label, ctx)
		}
	}
	if len(parser) != len(places) {
		t.Errorf("パーサーのブロックの種類は %d、対応表は %d", len(parser), len(places))
	}
}

// 構文の表の、構文ごとの書ける場所が、パーサーの表と一致すること。
// 同じ構文が複数の行にあるときは、行の場所を合わせたものと比べる。
func TestSyntaxTable(t *testing.T) {
	want := map[string]map[string]bool{}
	for ctx, ks := range syntax.Places() {
		for _, k := range ks {
			if want[k] == nil {
				want[k] = map[string]bool{}
			}
			want[k][ctx] = true
		}
	}
	got := map[string]map[string]bool{}
	for _, r := range rows(t, "構文") {
		if len(r) != 4 {
			t.Errorf("列が4つでない行: %v", r)
			continue
		}
		kws := names(r[0])
		for _, k := range kws {
			if got[k] == nil {
				got[k] = map[string]bool{}
			}
			for _, label := range names(r[1]) {
				ctx := places[label]
				if ctx == "" {
					t.Errorf("構文 %q の書ける場所 %q は、「書ける場所」の表に無い", k, label)
					continue
				}
				got[k][ctx] = true
			}
		}
		// 形は、どれも、その行の構文のキーワードで始まる。
		for _, m := range code.FindAllStringSubmatch(r[2], -1) {
			first := strings.Fields(m[1])[0]
			ok := false
			for _, k := range kws {
				ok = ok || first == k
			}
			if !ok {
				t.Errorf("構文 %v の形 %q が、その構文で始まらない", kws, m[1])
			}
		}
	}
	for k, ctxs := range want {
		if got[k] == nil {
			t.Errorf("構文 %q が、リファレンスに無い。書ける場所: %v", k, sorted(ctxs))
			continue
		}
		if a, b := strings.Join(sorted(got[k]), ", "), strings.Join(sorted(ctxs), ", "); a != b {
			t.Errorf("構文 %q の書ける場所が合わない。リファレンス: %s。パーサー: %s", k, a, b)
		}
	}
	for k := range got {
		if want[k] == nil {
			t.Errorf("構文 %q は、パーサーが文として受け付けない", k)
		}
	}
}

// 名前に使えない語の一覧が、パーサーのキーワードと一致すること。
func TestKeywords(t *testing.T) {
	var line string
	for _, l := range strings.Split(Page(), "\n") {
		if strings.Contains(l, "名前に使えない: ") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("名前に使えない語の一覧が無い")
	}
	list, _, _ := strings.Cut(line[strings.Index(line, "名前に使えない: "):], "。")
	var got []string
	for _, m := range code.FindAllStringSubmatch(list, -1) {
		got = append(got, m[1])
	}
	sort.Strings(got)
	if a, b := strings.Join(got, " "), strings.Join(syntax.Keywords(), " "); a != b {
		t.Errorf("名前に使えない語が、パーサーのキーワードと合わない。\nリファレンス: %s\nパーサー:     %s", a, b)
	}
}

// 値のブロックの中でだけ名前に使えない語の一覧が、パーサーと一致すること。
func TestValueKeywords(t *testing.T) {
	var line string
	for _, l := range strings.Split(Page(), "\n") {
		if strings.Contains(l, "次の語も名前に使えない") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("値のブロックの中でだけ名前に使えない語の一覧が無い")
	}
	_, list, _ := strings.Cut(line, "）: ")
	var got []string
	for _, m := range code.FindAllStringSubmatch(list, -1) {
		got = append(got, m[1])
	}
	sort.Strings(got)
	if a, b := strings.Join(got, " "), strings.Join(syntax.ValueKeywords(), " "); a != b {
		t.Errorf("リファレンス: %s\nパーサー:     %s", a, b)
	}
}

// 構文の節は、ガイドの話題のページと同じ名前で分ける。go と paths の節と、values のブロック（values の節とテスト条件）を足したので、190行ほどになった。
func TestPageSize(t *testing.T) {
	if n := strings.Count(Page(), "\n"); n > 200 {
		t.Errorf("リファレンスが %d 行ある。200行まで", n)
	}
}
