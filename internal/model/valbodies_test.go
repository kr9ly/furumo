package model

import "testing"

// 同じ処理を entry の本体に書いた題材と、process の本体に書いた題材で、テストデータが同じになる。
func TestProcessBodyValues(t *testing.T) {
	for _, form := range []string{"create", "createval", "delete", "deleteall", "moveall", "deleteallarg", "setarg", "createeach", "e2ecreate", "e2edelete"} {
		t.Run(form, func(t *testing.T) {
			var got [2]string
			for i, side := range []string{"entry", "process"} {
				dir := "testdata/processbody/" + form + "-" + side
				got[i] = renderChainSetDir(t, dir)
			}
			if got[0] != got[1] {
				t.Errorf("テストデータが違う:\n%s\n--- process ---\n%s", got[0], got[1])
			}
		})
	}
}
