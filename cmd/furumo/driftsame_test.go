package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// マーカーのハッシュが、いまのfurumospecとも、-before のfurumospecとも違い、2つのfurumospecが同じなら、
// 文の順が変わったとは書かず、furumospecは変わっていないと書く（古いfurumospecか、ハッシュの作り方が違う版のfurumoで書いたマーカー）。
func TestDriftUnchangedSinceBefore(t *testing.T) {
	dir := t.TempDir()
	code := "package x\n\n// furumo: 注文の代金を支払う.代金を支払う #000000\nfunc f() {}\n"
	if err := os.WriteFile(filepath.Join(dir, "x.go"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	spec := "../../samples/order-payment/spec"
	var o, e bytes.Buffer
	run([]string{"drift", "-code", dir, "-before", spec, spec}, &o, &e)
	out := o.String()
	if !strings.Contains(out, "changed in furumospec: 注文の代金を支払う.代金を支払う\n  not changed since the previous furumospec.") {
		t.Errorf("前のfurumospecから変わっていないと書かない:\n%s%s", out, e.String())
	}
	if strings.Contains(out, "only the order of statements changed") {
		t.Errorf("文の順が変わったと書く:\n%s", out)
	}
}
