package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// 呼び出し元の画面を書かない、サーバーだけの仕様の check と coverage の出力が、置いた期待値と同じであること。
// 題材は testdata/large-shop のサーバーの部分と、中身の無いアプリの system（testdata/server-only）。
// 出し直すときは FURUMO_REGEN_CORPUS=1。
// 覚え書きの検証モードでは時間がかかるので切る。時間がかかるので、-short では飛ばす。
func TestServerOnlyOutput(t *testing.T) {
	if testing.Short() {
		t.Skip("大きいスライスを作るので、時間がかかる")
	}
	dir := writeServerOnlyTestSpec(t)
	defer model.SaveVerify()()
	model.VerifyGraphMemo(false)
	model.VerifyCache(false)
	for _, name := range []string{"check", "coverage"} {
		var out, errOut bytes.Buffer
		code := run([]string{name, dir}, &out, &errOut)
		// 作成の途中経過は、かかった時間で出るかどうかが変わるので除く。
		var stderr strings.Builder
		for _, line := range strings.SplitAfter(errOut.String(), "\n") {
			if !strings.HasPrefix(line, "building the state transition graph from ") {
				stderr.WriteString(line)
			}
		}
		got := fmt.Sprintf("exit %d\n== stdout\n%s== stderr\n%s", code, out.String(), stderr.String())
		got = strings.ReplaceAll(got, dir, "server-only")
		want := filepath.Join("testdata/server-only/expected", name+".txt")
		if os.Getenv("FURUMO_REGEN_CORPUS") != "" {
			if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(want, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		data, err := os.ReadFile(want)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != got {
			t.Errorf("%s の出力が期待値と違う（意図した変更なら FURUMO_REGEN_CORPUS=1 で出し直す）。\n%s", name, firstDiff(data, []byte(got)))
		}
	}
}

// サーバーだけの仕様を、一時ディレクトリに組み立てる。
func writeServerOnlyTestSpec(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src, _ := filepath.Glob("testdata/large-shop/server-*.furumospec")
	src = append(src, "testdata/large-shop/external.furumospec", "testdata/large-shop/shapes.furumospec", "testdata/server-only/app.furumospec")
	for _, p := range src {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(p)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}
