package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 入力欄は、画面の項目のハッシュに入る（2026-12-29）。欄を足す、欄の名前を変える、keep を足す、のどれでも、入力欄のある画面の
// 項目のハッシュが変わる。入力欄の無い画面の項目は変わらない。直下に show の無い画面（チャージの画面）も、入力欄があれば項目になる。
func TestDriftInputs(t *testing.T) {
	const line = `input チャージ金額 "チャージする金額の欄"`
	// 入力欄の題材に、入力欄の無い画面（直下に show がある）を足したもの
	src := strings.Replace(inputRowsSpec, `go replace チャージ }`, `go replace チャージ }
  screen 案内 { show "案内が表示される"; on 閉じる by 会員 { describe "閉じる"; go back } }`, 1)
	hashes := func(edit func(string) string) map[string]string {
		f, errs := syntax.Parse("a.furumospec", edit(src))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		out := map[string]string{}
		for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
			out[it.Name] = it.Hash
		}
		return out
	}
	same := func(s string) string { return s }
	base := hashes(same)
	if base["アプリ.チャージ"] == "" || base["アプリ.案内"] == "" {
		t.Fatalf("画面の項目が無い: %v", base)
	}
	// 入力欄を足す前（入力欄の行を消したもの）には、チャージの画面の項目が無い。直下に show が無いため
	without := hashes(func(s string) string { return strings.Replace(s, line, "", 1) })
	if _, ok := without["アプリ.チャージ"]; ok {
		t.Error("直下に show も入力欄も無い画面が、項目になる")
	}
	cases := map[string]map[string]string{
		"入力欄を足す":   without,
		"欄の名前を変える": hashes(func(s string) string { return strings.Replace(s, line, `input チャージ金額 "金額の欄"`, 1) }),
		"keep を足す": hashes(func(s string) string { return strings.Replace(s, line, line+" keep", 1) }),
	}
	for name, got := range cases {
		if got["アプリ.チャージ"] == base["アプリ.チャージ"] {
			t.Errorf("%s: 入力欄のある画面の項目のハッシュが変わらない", name)
		}
		if got["アプリ.案内"] != base["アプリ.案内"] {
			t.Errorf("%s: 入力欄の無い画面の項目のハッシュが変わった", name)
		}
	}
}
