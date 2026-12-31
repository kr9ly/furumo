package main

import (
	"fmt"
	"os"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// テストは全部、グラフの覚え書きを確かめながら流す（model.VerifyGraphMemo）。見本の照合（TestSamples）も、このモードで通る。
func TestMain(m *testing.M) {
	// テストは、利用者の置き場を読み書きしない。runは置き場を使わず（cacheDirはmainが決める）、テストが起動するプロセスにも使わせない
	os.Setenv("FURUMO_CACHE", "off")
	model.VerifyGraphMemo(true)
	model.VerifyCache(true)
	model.VerifyStepLog(true)
	model.VerifyStepKey(true)
	model.VerifyE2ECannot(true)
	model.VerifyE2EGuide(true)
	code := m.Run()
	compared, skipped := model.StepKeyChecks()
	fmt.Printf("step search key check: %d search(es) compared, %d skipped because a search stopped at its limit\n", compared, skipped)
	os.Exit(code)
}
