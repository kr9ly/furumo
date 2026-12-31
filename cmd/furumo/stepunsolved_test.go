package main

import (
	"bytes"
	"strings"
	"testing"
)

// 前の手順のあとで、件数の上限のために解けなかった点は、作れない点と分けて報告する。どの値でも分岐に到達しないと、
// テストデータにも coverage にも書かない（点数が10以下の注文で合計100は、10件で作れる）。
func TestStepGapUnsolved(t *testing.T) {
	var out bytes.Buffer
	run([]string{"coverage", "testdata/step-unsolved"}, &out, &out)
	got := out.String()
	for _, want := range []string{
		"e2e test data that cannot be made after the steps before the trigger of the usecase: 2\n",
		`test case 2: after step 1, no values make "目標が1000"`,
		"e2e test data that could not be decided after the steps before the trigger of the usecase: 2\n",
		"test case 1: after step 1, could not decide whether values reach the test case",
		`test case 2: after step 1, could not decide whether values make "「会員の注文」の点数の合計が目標より1小さい"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が無い:\n%s", want, got)
		}
	}
	out.Reset()
	run([]string{"views", "test-data", "testdata/step-unsolved"}, &out, &out)
	if got := out.String(); strings.Contains(got, "実行不可能") || strings.Contains(got, "到達しない") {
		t.Errorf("解けなかったテストケースを、起きないと言っている:\n%s", got)
	}
}
