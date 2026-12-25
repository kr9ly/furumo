package main

import (
	"os"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// テストは全部、グラフの覚え書きを確かめながら流す（model.VerifyGraphMemo）。見本の照合（TestSamples）も、このモードで通る。
func TestMain(m *testing.M) {
	model.VerifyGraphMemo(true)
	model.VerifyStepLog(true)
	os.Exit(m.Run())
}
