package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 最後の cacheRun の、スライスの数。
var cacheSlices int

// 見本を読み、報告を1つの文にする。
func cacheRun(t *testing.T, sources map[string]string) (string, int64, int64) {
	t.Helper()
	var files []*syntax.File
	for _, name := range sortedKeys(sources) {
		f, errs := syntax.Parse(name, sources[name])
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	hits, misses := cacheHits.Load(), cacheMisses.Load()
	m, diags := Build(files)
	cacheSlices = len(m.slices())
	var out []string
	for _, d := range diags {
		out = append(out, d.Error())
		out = append(out, d.Trail...)
	}
	out = append(out, m.Cuts()...)
	return strings.Join(out, "\n"), cacheHits.Load() - hits, cacheMisses.Load() - misses
}

func sampleSources(t *testing.T, dir string) map[string]string {
	t.Helper()
	paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
	out := map[string]string{}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.Base(p)] = string(b)
	}
	if len(out) == 0 {
		t.Fatalf("%s に furumospec が無い", dir)
	}
	return out
}

// 同じ入力の2回目は、全部のスライスが置き場の結果になり、報告は置き場を使わないときと同じ。
func TestCacheSameInput(t *testing.T) {
	defer VerifyCache(true)
	reused := int64(0)
	for _, dir := range cacheDirs(t) {
		// 大きい見本は、ほかのテストが検証のモードで読む
		if dir == "../../samples/shop/spec" {
			continue
		}
		sources := sampleSources(t, dir)
		if parseSources(sources) == nil {
			continue
		}
		cacheStore, verifyCache = nil, false
		want, _, _ := cacheRun(t, sources)
		cacheStore = &memoryStore{}
		first, hits, misses := cacheRun(t, sources)
		if first != want || hits != 0 {
			t.Errorf("%s 1回目: hits=%d misses=%d same=%v", dir, hits, misses, first == want)
		}
		second, hits, misses := cacheRun(t, sources)
		reused += hits
		// 鍵を作れないスライスは、当たりにも外れにも数えないので、当たりの数がスライスの数と同じことを確かめる
		if second != want || misses != 0 || hits != int64(cacheSlices) {
			t.Errorf("%s 2回目: hits=%d misses=%d same=%v", dir, hits, misses, second == want)
		}
	}
	if reused == 0 {
		t.Errorf("使い回したスライスが1つも無い")
	}
}

// 全部の見本と、回帰テストの題材のディレクトリ。
func cacheDirs(t *testing.T) []string {
	t.Helper()
	var out []string
	seen := map[string]bool{}
	for _, g := range []string{"../../samples/*/spec", "../../cmd/furumo/testdata/corpus/*/spec", "../../cmd/furumo/testdata/corpus/records/*", "../../cmd/furumo/testdata/corpus/*"} {
		dirs, _ := filepath.Glob(g)
		for _, dir := range dirs {
			if paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec")); len(paths) > 0 && !seen[dir] {
				seen[dir] = true
				out = append(out, dir)
			}
		}
	}
	return out
}

func parseSources(sources map[string]string) []*syntax.File {
	var files []*syntax.File
	for _, name := range sortedKeys(sources) {
		f, errs := syntax.Parse(name, sources[name])
		if len(errs) > 0 {
			return nil
		}
		files = append(files, f)
	}
	return files
}

// 1つの文を変えたときの報告は、置き場を使わないときと同じ。読まないスライスの結果は、使い回す。
func TestCacheAfterEdit(t *testing.T) {
	defer VerifyCache(true)
	// ここで比べるのは、置き場の有無。グラフの覚え書きの検証は、ほかのテストがする
	VerifyGraphMemo(false)
	defer VerifyGraphMemo(true)
	reused := 0
	for _, dir := range []string{"../../samples/meeting-room/spec", "../../samples/order-payment/spec", "../../samples/order-payment-app/spec"} {
		sources := sampleSources(t, dir)
		for _, name := range sortedKeys(sources) {
			lines := strings.Split(sources[name], "\n")
			// move、result、state の行を1つずつ消す。読めなくなる形と、エラーが多い形は飛ばす
			done := 0
			for i, line := range lines {
				s := strings.TrimSpace(line)
				if !strings.HasPrefix(s, "move ") || done == 8 {
					continue
				}
				edited := map[string]string{}
				for k, v := range sources {
					edited[k] = v
				}
				edited[name] = strings.Join(append(append(append([]string{}, lines[:i]...), ""), lines[i+1:]...), "\n")
				if _, errs := syntax.Parse(name, edited[name]); len(errs) > 0 {
					continue
				}
				done++
				cacheStore, verifyCache = nil, false
				want, _, _ := cacheRun(t, edited)
				cacheStore = &memoryStore{}
				cacheRun(t, sources)
				got, hits, _ := cacheRun(t, edited)
				reused += int(hits)
				if got != want {
					t.Errorf("%s/%s の %d 行目を消した報告が、置き場を使わないときと違う:\n%s\n---\n%s", dir, name, i+1, got, want)
				}
			}
		}
	}
	if reused == 0 {
		t.Errorf("編集のあとに使い回したスライスが1つも無い")
	}
}

// 行がずれただけなら、全部のスライスが置き場の結果になる。位置は、いまの構文木から取る。
func TestCacheSurvivesLineShift(t *testing.T) {
	defer VerifyCache(true)
	for _, dir := range []string{"../../samples/meeting-room/spec", "../../samples/order-payment/spec", "../../cmd/furumo/testdata/corpus/records/move-all-ref", "../../cmd/furumo/testdata/corpus/expense/spec"} {
		sources := sampleSources(t, dir)
		shifted := map[string]string{}
		for name, src := range sources {
			shifted[name] = "// コメント\n\n" + src
		}
		cacheStore, verifyCache = nil, false
		want, _, _ := cacheRun(t, shifted)
		cacheStore = &memoryStore{}
		cacheRun(t, sources)
		got, hits, misses := cacheRun(t, shifted)
		if got != want || misses != 0 || hits != int64(cacheSlices) {
			t.Errorf("%s: hits=%d misses=%d slices=%d same=%v\n%s\n---\n%s", dir, hits, misses, cacheSlices, got == want, got, want)
		}
	}
}
