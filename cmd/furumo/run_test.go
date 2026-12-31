package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// 引数の並びごとに、終了コードと、標準エラーの最初の行と、そのあとの行を検証する。
// 使い方の誤りは、何が誤りかを1行で言い、そのコマンドの使い方を1行付ける。使い方の全文は、引数なしと、知らないコマンドのときだけ。
func TestRunArguments(t *testing.T) {
	spec := "../../samples/meeting-room/spec"
	out := filepath.Join(t.TempDir(), "x.md")
	cases := []struct {
		args  []string
		code  int
		first string // 標準エラーの最初の行。""なら、標準エラーが空であること
		usage string // 2行目に出る、そのコマンドの使い方の1行。""なら検証しない
	}{
		// オプションと引数は、どの順番でもよい。
		{[]string{"views", "scenario-tests", spec, "-out", out}, 0, "", ""},
		{[]string{"views", "-out", out, "scenario-tests", spec}, 0, "", ""},
		{[]string{"views", "scenario-tests", "-table", "csv", spec, "-system", "アプリ", "-out", out}, 0, "", ""},
		{[]string{"debug", "parse", spec, "-json"}, 0, "", ""},
		// そのコマンドに無いオプション。
		{[]string{"check", "-fill", spec}, 2, `check has no option "-fill"`, "usage: furumo check [-no-cache] <root>"},
		{[]string{"coverage", spec, "-out", out}, 2, `coverage has no option "-out"`, "usage: furumo coverage [-no-cache] <root>"},
		{[]string{"views", "scenario-tests", spec, "-code", "."}, 2, `views has no option "-code"`, "usage: furumo views "},
		{[]string{"guide", "-out", out}, 2, `guide has no option "-out"`, "usage: furumo guide [<topic>]"},
		// オプションの値が無い。
		{[]string{"views", "scenario-tests", spec, "-out"}, 2, `option "-out" needs a value`, "usage: furumo views "},
		// 引数の数。
		{[]string{"check"}, 2, "check needs the directory holding the furumospec", "usage: furumo check [-no-cache] <root>"},
		{[]string{"check", spec, spec}, 2, `check takes one directory holding the furumospec. found "` + spec + `"`, "usage: furumo check [-no-cache] <root>"},
		{[]string{"views"}, 2, "views needs a kind", "usage: furumo views "},
		{[]string{"views", "scenario-tests"}, 2, "views needs the directory holding the furumospec", "usage: furumo views "},
		{[]string{"guide", "a", "b"}, 2, `guide takes at most one topic. found "a", "b"`, "usage: furumo guide [<topic>]"},
		{[]string{"reference", "x"}, 2, `reference takes no arguments. found "x"`, "usage: furumo reference"},
		// driftの-code。
		{[]string{"drift", spec}, 2, "drift needs -code, the source code directory to search for markers", "usage: furumo drift "},
		// 変更の前のfurumospecは、どちらか1つから読む。
		{[]string{"views", "scenario-test-changes", spec, "-since", "HEAD", "-before", spec}, 2, "write either -since or -before, not both", "usage: furumo views "},
		{[]string{"drift", spec, "-code", ".", "-since", "HEAD", "-before", spec}, 2, "write either -since or -before, not both", "usage: furumo drift "},
		// 知らない名前。近い名前を勧める。
		{[]string{"views", "scenario-test", spec}, 2, `unknown kind "scenario-test". did you mean: scenario-tests. kinds: `, "usage: furumo views "},
		{[]string{"guide", "scren"}, 2, `no topic "scren". topics: `, "usage: furumo guide [<topic>]"},
		{[]string{"debug"}, 2, "debug needs one of parse, slices, graph", "usage: furumo debug parse|slices|graph <root>"},
		{[]string{"debug", "grap", spec}, 2, `unknown debug command "grap". did you mean: graph`, "usage: furumo debug parse|slices|graph <root>"},
		// 使い方の全文を出すのは、引数なしと、知らないコマンドのとき。
		{nil, 2, "usage:", ""},
		{[]string{"chek", spec}, 2, `unknown command "chek". did you mean: check`, "usage:"},
	}
	for _, c := range cases {
		var o, e bytes.Buffer
		code := run(c.args, &o, &e)
		lines := strings.Split(strings.TrimRight(e.String(), "\n"), "\n")
		name := strings.Join(c.args, " ")
		if code != c.code {
			t.Errorf("%s: 終了コード %d, want %d. 標準エラー:\n%s", name, code, c.code, e.String())
		}
		if c.first == "" {
			if e.Len() > 0 {
				t.Errorf("%s: 標準エラーに出力がある:\n%s", name, e.String())
			}
			continue
		}
		if !strings.HasPrefix(lines[0], c.first) {
			t.Errorf("%s: 最初の行 %q, want %q で始まる", name, lines[0], c.first)
		}
		if c.usage != "" && (len(lines) < 2 || !strings.HasPrefix(lines[1], c.usage)) {
			t.Errorf("%s: 2行目が %q で始まらない:\n%s", name, c.usage, e.String())
		}
		// 使い方の全文は、引数なしと、知らないコマンドのときだけ。
		full := strings.Contains(e.String(), "learn how to write furumospec")
		if want := c.args == nil || name == "chek "+spec; full != want {
			t.Errorf("%s: 使い方の全文を出したか = %v, want %v", name, full, want)
		}
	}
}
