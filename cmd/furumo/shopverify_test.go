package main

import (
	"os"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// ネットショップの見本を、検証モード（TestMain が全部を有効にする）で1回作る。使い回した結果が、作り直した結果と
// 違えば panic する。見本を読むほかのテストは、時間がかかるので、この見本の分だけ検証モードを切る。
// 約9分かかるので、環境変数 FURUMO_VERIFY_SHOP=1 を付けたときだけ実行する。internal/model のグラフと使い回しに関わる
// ファイルを変えるコミットを取り込むときと、リリースの前に実行する。
func TestShopSampleVerified(t *testing.T) {
	if os.Getenv("FURUMO_VERIFY_SHOP") == "" || raceEnabled {
		t.Skip("検証モードで大きい見本を作るので、時間がかかる。FURUMO_VERIFY_SHOP=1 を付けて、-race なしで実行する")
	}
	files, failed, code := load("../../samples/shop/spec")
	if code != 0 || failed > 0 {
		t.Fatalf("読み込めない")
	}
	model.Build(files)
}
