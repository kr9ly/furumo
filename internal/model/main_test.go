package model

import (
	"os"
	"testing"
)

// テストは全部、グラフの覚え書きを確かめながら流す。覚え書きを使ったときも経路を読み直し、結果と記録が同じかを比べる。
// 違えば、グラフを作り終えたところでpanicする。覚え書きの結果を出力に使うのは同じなので、ふだんの道も通る。
func TestMain(m *testing.M) {
	VerifyGraphMemo(true)
	VerifyStepLog(true)
	os.Exit(m.Run())
}
