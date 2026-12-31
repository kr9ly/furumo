package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 関連端から決まる given が、ほかの関連端から決まる given から決まるとき（given クーポン: 外す利用.クーポン）、
// レコードの結び方が、実行のたびに同じになる。
func TestSetupDerivedFromDerivedGiven(t *testing.T) {
	want := ""
	for i := range 20 {
		m, diags := Build(chainFiles(t))
		var out []string
		for _, d := range diags {
			out = append(out, d.Error())
		}
		got := strings.Join(out, "\n") + "\n" + renderDoc(m, "scenario-tests")
		if i == 0 {
			want = got
		} else if got != want {
			t.Fatalf("%d 回目の出力が違う:\n%s\n---\n%s", i+1, got, want)
		}
	}
	if !strings.Contains(want, "1. 「クーポンを適用する」を行う") {
		t.Errorf("setupから始めるテストケースが無い:\n%s", want)
	}
}

func chainFiles(t *testing.T) []*syntax.File {
	t.Helper()
	paths, _ := filepath.Glob("testdata/relgivenchain/*.furumospec")
	var files []*syntax.File
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, errs := syntax.Parse(filepath.Base(p), string(b))
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files = append(files, f)
	}
	return files
}

// 持ち主も関係で決まる given の連鎖は、持ち主の側から解く。map を回す順がたまたま合うことがないように、長い連鎖で確かめる。
func TestRecordsOfFollowsOwners(t *testing.T) {
	const n = 9
	givens := map[string]*syntax.Entity{"g0": {Name: "e"}}
	derived := map[string]string{}
	written := map[string]recWrite{}
	prev, rec := "g0", "\x07e#0"
	for i := 1; i <= n; i++ {
		g, next := fmt.Sprintf("g%d", i), fmt.Sprintf("\x07e#%d", i)
		givens[g] = &syntax.Entity{Name: "e"}
		derived[g] = prev + ".r"
		written[rec+".r"] = recWrite{to: next, from: givens[prev]}
		prev, rec = g, next
	}
	l := setupLinks{
		givens:  []map[string]*syntax.Entity{givens},
		ids:     []map[string]string{{"g0": "\x07e#0"}},
		derived: []map[string]string{derived},
		fresh:   []map[string]string{{}},
	}
	asg, ok := l.recordsOf(0, written)
	if !ok {
		t.Fatal("結べない")
	}
	for i := range n + 1 {
		if g, want := fmt.Sprintf("g%d", i), fmt.Sprintf("\x07e#%d", i); asg[g] != want {
			t.Errorf("%s が %q。%q を指すはず", g, asg[g], want)
		}
	}
}
