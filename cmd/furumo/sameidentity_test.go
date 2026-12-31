package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 同じ種類の given が2つあり、when で同じか別かを分けていないトリガーで、事前条件と操作が同じで事後条件が違う
// テストケースは、どの given が同じレコードかを事前条件に書く。期待結果も事後条件も同じなら、行は1つで、何も足さない
func TestPreconditionSaysIdentity(t *testing.T) {
	src, err := os.ReadFile("testdata/same-identity/a.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	doc := func(src string) string {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		if code := run([]string{"views", "scenario-tests", "-system", "サーバー", dir}, &out, &errOut); code != 0 {
			t.Fatalf("exit %d: %s", code, errOut.String())
		}
		return out.String()
	}
	got := doc(string(src))
	for _, want := range []string{
		"「新しい届け先の住所」が「いまの届け先の住所」とは別のレコード",
		"「新しい届け先の住所」が「いまの届け先の住所」と同じレコード",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が無い:\n%s", want, got)
		}
	}
	before := `    when 会員.届け先 is 元の住所 {
      move 会員.届け先: 元の住所 to 新しい住所
      result 変えた
    }`
	if !strings.Contains(string(src), before) {
		t.Fatal("置き換える文が無い")
	}
	merged := strings.Replace(string(src), before, "    when 会員.届け先 is 元の住所 { result 変えた }", 1)
	if got := doc(merged); strings.Contains(got, "のレコード") {
		t.Errorf("中身が同じ行に、レコードの文が足されている:\n%s", got)
	}
}

// 値の条件が両立しないと書く条件が、同じレコードの行にだけ足されても、同じレコードか別かの文は消えない
func TestPreconditionSaysIdentityWithInfeasibleRow(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/same-identity-values"}, &out, &errOut); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"「新しい届け先の住所」が「いまの届け先の住所」とは別のレコード",
		"「新しい届け先の住所」が「いまの届け先の住所」と同じレコード",
		"実行不可能",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が無い:\n%s", want, got)
		}
	}
}
