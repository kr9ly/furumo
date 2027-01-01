package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// 回帰テストの題材（testdata/corpus）の出力が、置いた期待値と同じであること。
// 見本（samples/）は書き方を学ぶために読むもの。こちらは出力が変わったことを見つけるために置くもので、書き方の手本にしない。
// 見本に無い書き方（fresh、rule、文字列の項目、range、時刻の項目、入力欄、いくつもの decision）を含む。
// furumoを変えて出力が変わったら、FURUMO_REGEN_CORPUS=1 で期待値を出し直し、差分を読んでからコミットする。
func TestCorpus(t *testing.T) {
	type target struct {
		dir     string   // testdata/corpus からのパス
		full    bool     // false なら check と coverage だけ
		systems []string // -system を付けて出す仕様書の system
		code    []string // drift の -code（dir からのパス）。無ければ drift の報告を固定しない
	}
	targets := []target{
		{"expense/spec", true, []string{"アプリ", "経費サーバー"}, []string{"src", "test", "testlib"}},
		{"bike-rental/spec", true, []string{"アプリ", "サーバー"}, nil},
		{"bike-rental/spec-initial", false, nil, nil},
		{"bike-rental/repro-exit-data", true, []string{"アプリ", "サーバー"}, nil},
		{"qr-payment/spec", true, []string{"アプリ", "サーバー"}, nil},
		{"input-field/spec", true, []string{"アプリ", "サーバー"}, nil},
		{"photo-upload/spec", true, []string{"アプリ", "サーバー"}, nil},
		{"member-merge/spec", true, []string{"会員サーバー"}, nil},
		{"same-result/after-enum", true, []string{"サーバー"}, nil},
		{"same-result/after-int", true, []string{"サーバー"}, nil},
		{"same-result/app-call", true, []string{"アプリ", "サーバー"}, nil},
		{"same-result/no-difference", true, []string{"サーバー"}, nil},
		{"same-result/case-order", true, []string{"サーバー"}, nil},
		{"same-result/repeated-dest", true, []string{"サーバー"}, nil},
		{"same-result/expect-post-pairs", true, []string{"サーバー"}, nil},
		{"same-result/after-state", true, []string{"サーバー"}, nil},
		{"same-result/after-state-cond", true, []string{"サーバー"}, nil},
		{"relations/merge", true, []string{"会員サーバー"}, nil},
		{"relations/merge-twice", true, []string{"会員サーバー"}, nil},
		{"relations/nested-setup", true, []string{"会員サーバー"}, nil},
		{"relations/key", true, []string{"サーバー"}, nil},
		{"relations/key-setup", true, []string{"サーバー"}, nil},
		{"relations/slice-reference", false, nil, nil},
		{"relations/group", true, []string{"グループサーバー"}, nil},
		{"relations/membership", true, []string{"所属サーバー"}, nil},
		{"relation-values/key", true, []string{"サーバー"}, nil},
		{"relation-values/group", true, []string{"グループサーバー"}, nil},
		{"relation-values/count", true, []string{"グループサーバー"}, nil},
		{"relation-values/nested", true, []string{"ポイントサーバー"}, nil},
		{"relation-values/remove", true, []string{"グループサーバー"}, nil},
		{"relation-values/count-calc", true, []string{"グループサーバー"}, nil},
		{"relation-values/sum", true, []string{"グループサーバー"}, nil},
		{"relation-values/sum-remove", true, []string{"グループサーバー"}, nil},
		{"relation-values/add", true, []string{"グループサーバー"}, nil},
		{"records/lifecycle", true, []string{"サーバー"}, nil},
		{"records/delete-all", true, []string{"サーバー"}, nil},
		{"records/others", true, []string{"サーバー"}, nil},
		{"records/member-cart", true, []string{"サーバー"}, nil},
		{"records/favorite", true, []string{"サーバー"}, nil},
		{"records/unique", true, []string{"サーバー"}, nil},
		{"records/set-bulk", true, []string{"サーバー"}, nil},
		{"records/move-all-ref", true, []string{"サーバー"}, nil},
		{"wait-order/third-while-two", false, nil, nil},
		{"wait-order/two-waiting", false, nil, nil},
		{"wait-order/free-read", false, nil, nil},
		{"wait-order/unrelated-waits", false, nil, nil},
		{"wait-order/chained-waits", false, nil, nil},
		{"wait-order/app-reads-state", false, nil, nil},
		{"wait-order/app-invariant", false, nil, nil},
	}
	muts, _ := filepath.Glob("testdata/corpus/bike-rental/mutations/*")
	for _, m := range muts {
		targets = append(targets, target{dir: strings.TrimPrefix(m, "testdata/corpus/")})
	}
	nevers, _ := filepath.Glob("testdata/corpus/never-values/*")
	for _, m := range nevers {
		targets = append(targets, target{dir: strings.TrimPrefix(m, "testdata/corpus/")})
	}
	regen := os.Getenv("FURUMO_REGEN_CORPUS") != ""
	for _, tg := range targets {
		root := filepath.Join("testdata/corpus", tg.dir)
		got := map[string][]byte{}
		cli := func(name string, args ...string) {
			var out, errOut bytes.Buffer
			code := run(args, &out, &errOut)
			got[name] = []byte(fmt.Sprintf("exit %d\n== stdout\n%s== stderr\n%s", code, out.String(), errOut.String()))
		}
		cli("check.txt", "check", root)
		cli("coverage.txt", "coverage", root)
		if tg.full {
			tmp := t.TempDir()
			var status []string
			view := func(kind, system string) {
				name := kind
				args := []string{"views", kind, root}
				if system != "" {
					name += "." + system
					args = append(args, "-system", system)
				}
				dest := filepath.Join(tmp, name)
				var out, errOut bytes.Buffer
				code := run(append(args, "-out", dest), &out, &errOut)
				status = append(status, fmt.Sprintf("%s: exit %d %s", name, code, strings.TrimSpace(errOut.String())))
				info, err := os.Stat(dest)
				switch {
				case err != nil:
				case info.IsDir():
					filepath.WalkDir(dest, func(p string, d fs.DirEntry, err error) error {
						if err == nil && !d.IsDir() {
							rel, _ := filepath.Rel(dest, p)
							got[filepath.Join("views", name, rel)], _ = os.ReadFile(p)
						}
						return nil
					})
				default:
					got[filepath.Join("views", name+".md")], _ = os.ReadFile(dest)
				}
			}
			for _, kind := range []string{"screens", "navigation", "sequences", "scenario-tests", "test-data", "open-issues"} {
				view(kind, "")
			}
			for _, sys := range tg.systems {
				for _, kind := range []string{"scenario-tests", "test-data", "test-design"} {
					view(kind, sys)
				}
			}
			got["views-status.txt"] = []byte(strings.Join(status, "\n") + "\n")
			files, _, code := load(root)
			if code != 0 {
				t.Fatalf("%s: 読み込めない", root)
			}
			var hashes []string
			for _, it := range model.BuildForDrift(files).DriftItems() {
				hashes = append(hashes, it.Name+"\t"+it.Hash)
			}
			sort.Strings(hashes)
			got["drift-hashes.txt"] = []byte(strings.Join(hashes, "\n") + "\n")
		}
		if len(tg.code) > 0 {
			args := []string{"drift"}
			for _, c := range tg.code {
				args = append(args, "-code", filepath.Join(root, "..", c))
			}
			cli("drift.txt", append(args, root)...)
		}
		want := filepath.Join("testdata/corpus/expected", strings.ReplaceAll(tg.dir, "/", "-"))
		if regen {
			os.RemoveAll(want)
			for name, data := range got {
				p := filepath.Join(want, name)
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, data, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			continue
		}
		seen := map[string]bool{}
		filepath.WalkDir(want, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(want, p)
			seen[rel] = true
			data, _ := os.ReadFile(p)
			if g, ok := got[rel]; !ok {
				t.Errorf("%s: 期待値の %s を、いまの出力が出さない", tg.dir, rel)
			} else if !bytes.Equal(g, data) {
				t.Errorf("%s: %s が期待値と違う（意図した変更なら FURUMO_REGEN_CORPUS=1 で出し直す）。\n%s", tg.dir, rel, firstDiff(data, g))
			}
			return nil
		})
		for name := range got {
			if !seen[name] {
				t.Errorf("%s: いまの出力の %s が、期待値に無い（FURUMO_REGEN_CORPUS=1 で出し直す）", tg.dir, name)
			}
		}
	}
}

// 期待値といまの出力の、最初に違う行と前後を返す。
func firstDiff(want, got []byte) string {
	w, g := strings.Split(string(want), "\n"), strings.Split(string(got), "\n")
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			return fmt.Sprintf("%d行目\n  期待値: %s\n  いま:   %s", i+1, a, b)
		}
	}
	return ""
}
