package model

import "testing"

// レコードの数の上限で探索しなかったエッジがあっても、始まりの値のままの食い違いは、状態遷移グラフで検査する。
// create で多重度 1 の関連端を結ぶ題材は、上限に当たるので、前は、書き直せない食い違いを報告した。
func TestCreatedReferenceAtStart(t *testing.T) {
	var msgs []string
	for _, d := range build(t, sampleSources(t, "testdata/keycreate")["key.furumospec"]) {
		if !d.Note {
			msgs = append(msgs, d.Msg)
		}
	}
	for _, msg := range msgs {
		t.Errorf("エラーが出る: %s", msg)
	}
}
