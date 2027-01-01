package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// 状態のグラフに、ノードの数の上限は無い。ネットショップの題材（testdata/large-shop）のサーバーの部分だけを書くと、
// 呼び出し元の画面が無いので、19個のentryが待ちながら読まれ、1つのスライスが12万ノードを超える。
// 検査を省かずに、最後まで作れること。時間がかかるので、-short では飛ばす。
// 覚え書きの検証モード（覚え書きを使うたびに実行し直す）では、7倍ほどかかるので、このテストでは切る。
// 検証する力は、ほかのテストに任せる。
// 見本（samples/shop）の書き直しに左右されないように、題材を固定した。
func TestGraphWithoutNodeLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("大きいスライスを作るので、時間がかかる")
	}
	dir := t.TempDir()
	src, _ := filepath.Glob("testdata/large-shop/*.furumospec")
	for _, p := range src {
		base := filepath.Base(p)
		if !strings.HasPrefix(base, "server-") && base != "external.furumospec" && base != "shapes.furumospec" {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, base), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	app := "system アプリ as 端末の中 {\n  describe \"購入者の端末のアプリ\"\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "app.furumospec"), []byte(app), 0o644); err != nil {
		t.Fatal(err)
	}
	defer model.SaveVerify()()
	model.VerifyGraphMemo(false)
	model.VerifyCache(false)
	files, _, code := load(dir)
	if code != 0 {
		t.Fatalf("読み込めない")
	}
	m, diags := model.Build(files)
	for _, d := range diags {
		if model.Skipped(d) {
			t.Errorf("検査を省いた: %s", d.Msg)
		}
	}
	largest := 0
	for _, g := range m.Graphs() {
		if g.Partial {
			t.Errorf("途中でやめたグラフがある: %v", g.States)
		}
		largest = max(largest, g.Nodes)
	}
	if largest <= 20000 {
		t.Errorf("いちばん大きいスライスが %d ノード。2万を超える題材のはず", largest)
	}
}
