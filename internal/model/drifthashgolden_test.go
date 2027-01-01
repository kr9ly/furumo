package model

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 見本とガイドの完結した例の、drift の全部の項目のハッシュを、控え（testdata/drift-hashes.txt）と比べる。
// furumospecを変えていないのにハッシュが変わると、利用者のコードのマーカーが報告される。見本のコードのマーカーに当たらない
// 項目は、見本のテストでは見つからない（2026-12-28に2回あった。構文に足した空の欄と、経路の記録に足した印）。
// 意図してハッシュの中身を変えたときは、FURUMO_REGEN_DRIFT_HASHES=1 で控えを出し直す。そのコミットのメッセージに、
// 利用者のマーカーが1回報告されることを書く。
func TestDriftHashGolden(t *testing.T) {
	var b strings.Builder
	for _, dir := range []string{"coupon/spec", "meeting-room/spec", "meeting-room/change/spec", "order-payment/spec", "order-payment-app/spec", "shop/spec"} {
		if raceEnabled && isShopSample(dir) {
			continue
		}
		restore := suspendForShop(dir)
		h := driftHashesIn(t, dir, nil)
		restore()
		for _, k := range sortedKeys(h) {
			fmt.Fprintf(&b, "%s\t%s\t%s\n", dir, k, h[k])
		}
	}
	pages, err := filepath.Glob("../../docs/guide/*.md")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(pages)
	for _, page := range pages {
		data, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for i, src := range completeExamples(string(data)) {
			f, errs := syntax.Parse("a.furumospec", src)
			if len(errs) > 0 {
				continue // ガイドのテストが報告する
			}
			h := map[string]string{}
			for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
				h[it.Name] = it.Hash
			}
			for _, k := range sortedKeys(h) {
				fmt.Fprintf(&b, "guide/%s#%d\t%s\t%s\n", filepath.Base(page), i+1, k, h[k])
			}
		}
	}
	const path = "testdata/drift-hashes.txt"
	got := b.String()
	if os.Getenv("FURUMO_REGEN_DRIFT_HASHES") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("控えが読めない（FURUMO_REGEN_DRIFT_HASHES=1 で作る）: %v", err)
	}
	if raceEnabled {
		var kept []string
		for _, l := range strings.SplitAfter(string(want), "\n") {
			if !strings.HasPrefix(l, "shop/spec\t") {
				kept = append(kept, l)
			}
		}
		want = []byte(strings.Join(kept, ""))
	}
	if got == string(want) {
		return
	}
	wl := strings.Split(string(want), "\n")
	gl := strings.Split(got, "\n")
	added, removed := DiffLines(wl, gl)
	t.Errorf("drift のハッシュが、控えと違う（furumospecを変えていなければ、ハッシュの中身が意図せず変わった。意図して変えたなら、"+
		"FURUMO_REGEN_DRIFT_HASHES=1 で控えを出し直し、利用者のマーカーが1回報告されることをコミットのメッセージに書く）。\n消えた行: %d\n%s\n足された行: %d\n%s",
		len(removed), strings.Join(first(removed, 20), "\n"), len(added), strings.Join(first(added, 20), "\n"))
}

func first(lines []string, n int) []string {
	if len(lines) > n {
		return lines[:n]
	}
	return lines
}

// ガイドのページの、完結した例（```furumospec のブロック）。
func completeExamples(page string) []string {
	var out []string
	var cur []string
	in := false
	for _, line := range strings.Split(page, "\n") {
		switch {
		case !in && strings.TrimSpace(line) == "```furumospec":
			in, cur = true, nil
		case in && strings.TrimSpace(line) == "```":
			in = false
			out = append(out, strings.Join(cur, "\n"))
		case in:
			cur = append(cur, line)
		}
	}
	return out
}
