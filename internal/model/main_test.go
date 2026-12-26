package model

import (
	"fmt"
	"os"
	"testing"
)

// テストは全部、グラフの覚え書きを検証しながら流す。覚え書きを使ったときも経路を読み直し、結果と記録が同じかを比べる。
// 違えば、グラフを作り終えたところでpanicする。覚え書きの結果を出力に使うのは同じなので、ふだんの道も通る。
func TestMain(m *testing.M) {
	VerifyGraphMemo(true)
	VerifyStepLog(true)
	VerifyStepKey(true)
	VerifyE2ECannot(true)
	VerifyTransition(true)
	code := m.Run()
	// 手順の探索のキーから外すstateの検証（VerifyStepKey）で、比べた数と比べなかった数。比べていることは、TestStepKeyVerifyCompares が見る
	compared, skipped := StepKeyChecks()
	fmt.Printf("step search key check: %d search(es) compared, %d skipped because a search stopped at its limit\n", compared, skipped)
	fmt.Printf("transition check: %d transition(s) compared with the previous implementation\n", TransitionChecks())
	os.Exit(code)
}
