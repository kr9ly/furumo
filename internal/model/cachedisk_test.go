package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ディスクの置き場の2回目は、全部のスライスが置き場の結果になり、報告は同じ。
func TestDiskCache(t *testing.T) {
	defer VerifyCache(true)
	verifyCache = false
	dir := t.TempDir()
	if _, err := UseDiskCache(dir); err != nil {
		t.Fatal(err)
	}
	sources := sampleSources(t, "../../samples/meeting-room/spec")
	first, _, misses := cacheRun(t, sources)
	if misses == 0 {
		t.Fatal("置き場を引いていない")
	}
	second, hits, misses := cacheRun(t, sources)
	if second != first || misses != 0 || hits == 0 {
		t.Errorf("2回目: hits=%d misses=%d same=%v", hits, misses, second == first)
	}
}

// 使っていないファイルと、clean は、置き場が作った形のファイルだけを消す。
func TestDiskCacheRemoval(t *testing.T) {
	dir := t.TempDir()
	s := diskStore{dir}
	old, fresh := "ab"+strings.Repeat("0", 62), "cd"+strings.Repeat("1", 62)
	s.put(old, []byte("x"))
	s.put(fresh, []byte("y"))
	other := filepath.Join(dir, "ab", "notes.txt")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	long := time.Now().Add(-cacheUnused - time.Hour)
	for _, p := range []string{s.path(old), other} {
		if err := os.Chtimes(p, long, long); err != nil {
			t.Fatal(err)
		}
	}
	trimCache(dir)
	if _, ok := s.get(old); ok {
		t.Errorf("使っていないファイルが残っている")
	}
	if _, ok := s.get(fresh); !ok {
		t.Errorf("使ったばかりのファイルを消した")
	}
	if err := CleanCache(dir); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.get(fresh); ok {
		t.Errorf("clean のあとに残っている")
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("置き場のものでないファイルを消した: %v", err)
	}
}

// 実行ファイルを区別する値は、Go の build ID になる（全部のハッシュに落ちていない）。
func TestExecutableBuildID(t *testing.T) {
	if id := executableHash(); strings.Count(id, "/") < 1 {
		t.Errorf("build ID が読めていない: %q", id)
	}
}

// 壊れたファイル（途中で切れた、中身が書き換わった、別の形式）は、使わずに作り直して、置き場を書き直す。
func TestDiskCacheBrokenFile(t *testing.T) {
	defer VerifyCache(true)
	verifyCache = false
	dir := t.TempDir()
	if _, err := UseDiskCache(dir); err != nil {
		t.Fatal(err)
	}
	sources := sampleSources(t, "../../samples/meeting-room/spec")
	want, _, _ := cacheRun(t, sources)
	paths, _ := filepath.Glob(filepath.Join(dir, "??", "*"))
	if len(paths) == 0 {
		t.Fatal("置き場にファイルが無い")
	}
	for name, broken := range map[string]func([]byte) []byte{
		"空":      func([]byte) []byte { return nil },
		"途中で切れた": func(b []byte) []byte { return b[:len(b)/2] },
		"1バイト違う": func(b []byte) []byte { b[len(b)-2] ^= 1; return b },
		"別の形式":   func([]byte) []byte { return []byte("{}") },
	} {
		for _, p := range paths {
			b, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, broken(b), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, hits, misses := cacheRun(t, sources)
		if got != want || hits != 0 || misses == 0 {
			t.Errorf("%s: hits=%d misses=%d same=%v", name, hits, misses, got == want)
		}
		if again, hits, misses := cacheRun(t, sources); again != want || misses != 0 || hits == 0 {
			t.Errorf("%s のあと: hits=%d misses=%d same=%v", name, hits, misses, again == want)
		}
	}
}
