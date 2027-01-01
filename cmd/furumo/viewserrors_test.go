package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// check のエラーがあるfurumospecでは、views は仕様書を出さず、check と同じ文を標準エラーに出して、終了コード1で終わる。
func TestViewsStopsOnErrors(t *testing.T) {
	for name, src := range map[string]string{
		"振る舞いの層": "actor 利用者\nshape 中 { }\nsystem サーバー as 中 { entry 読む query by 利用者 { when 無い is 有る { result 読めた } } }\n",
		"構文":     "system {\n",
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		var checkOut, checkErr, out, errOut bytes.Buffer
		if code := run([]string{"check", "-no-cache", dir}, &checkOut, &checkErr); code != 1 {
			t.Fatalf("%s: check の終了コード %d", name, code)
		}
		if code := run([]string{"views", "screens", "-no-cache", dir}, &out, &errOut); code != 1 {
			t.Errorf("%s: views の終了コード %d", name, code)
		}
		if out.Len() != 0 {
			t.Errorf("%s: 仕様書を出している:\n%s", name, out.String())
		}
		if errOut.String() != checkErr.String() {
			t.Errorf("%s: 標準エラーが check と違う:\n%s\n--- check ---\n%s", name, errOut.String(), checkErr.String())
		}
	}
}
