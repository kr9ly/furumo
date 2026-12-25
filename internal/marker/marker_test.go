package marker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 空白の有無で、読み方が変わらないこと。マーカーのつもりで書いた行が読めないときは、理由が付くこと。
func TestParse(t *testing.T) {
	tests := []struct {
		line, name, hash, problem string
		ok                        bool
	}{
		{"// furumo: A.予約する #a3f19c", "A.予約する", "a3f19c", "", true},
		{"//furumo:A.予約する#a3f19c", "A.予約する", "a3f19c", "", true},
		{"  #   furumo :  A.予約する  # a3f19c  ", "A.予約する", "a3f19c", "", true},
		{"/* furumo: A.予約する #a3f19c */", "A.予約する", "a3f19c", "", true},
		{"<!-- furumo: A.予約する > B.記録する -->", "A.予約する>B.記録する", "", "", true},
		{"// furumo: A.予約する>B.記録する #", "A.予約する>B.記録する", "", "", true},
		{"// furumo: A.予約する　#a3f19c", "A.予約する", "a3f19c", "", true},
		{"// Furumo: A.予約する", "", "", "lowercase", true},
		{"// furumo： A.予約する", "", "", "full-width", true},
		{"// furumo A.予約する #a3f19c", "", "", `missing ":"`, true},
		{"// furumo:", "", "", "missing a name", true},
		{"// furumo: A.予約する #A3F19C", "A.予約する", "A3F19C", "wrong form", true},
		{"// furumo: A.予約する #a3f1", "A.予約する", "a3f1", "wrong form", true},
		{"// 文の途中の「furumo: 名前 #ハッシュ」は、マーカーではない", "", "", "", false},
		{"// furumoの見本の実装", "", "", "", false},
		{"x := furumo.New()", "", "", "", false},
	}
	for _, tt := range tests {
		_, name, hash, _, problem, ok := parse(tt.line)
		if ok != tt.ok || name != tt.name || hash != tt.hash || (problem == "") != (tt.problem == "") || !strings.Contains(problem, tt.problem) {
			t.Errorf("parse(%q)= 名前%q ハッシュ%q 理由%q ok=%v, want 名前%q ハッシュ%q 理由に%q ok=%v", tt.line, name, hash, problem, ok, tt.name, tt.hash, tt.problem, tt.ok)
		}
	}
}

func TestScanAndWrite(t *testing.T) {
	dir := t.TempDir()
	src := "// furumo: A.予約する #a3f19c\nfunc reserve() {\n  /*furumo:A.予約する.予約済みだった*/\n  <!-- furumo: A.予約する>B.記録する # -->\r\n}\n"
	path := filepath.Join(dir, "a.ts")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, ".git"), 0o755)
	os.WriteFile(filepath.Join(dir, ".git", "x"), []byte("// furumo: 読まない #111111\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte("// furumo: 読まない\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("// furumo: 読まない #111111\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "bin"), []byte("// furumo: 読まない\x00"), 0o644)

	got, err := Scan([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	want := []Marker{
		{path, 1, "A.予約する", "a3f19c", ""},
		{path, 3, "A.予約する.予約済みだった", "", ""},
		{path, 4, "A.予約する>B.記録する", "", ""},
	}
	if len(got) != len(want) {
		t.Fatalf("マーカー= %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("マーカー%d= %v, want %v", i, got[i], want[i])
		}
	}
	names := []string{"A.予約する", "A.予約する.予約済みだった", "A.予約する > B.記録する"}
	for i, m := range got {
		if err := Write(m, names[i], "ffffff"); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := os.ReadFile(path)
	after := "// furumo: A.予約する #ffffff\nfunc reserve() {\n  /*furumo: A.予約する.予約済みだった #ffffff */\n  <!-- furumo: A.予約する > B.記録する #ffffff -->\r\n}\n"
	if string(data) != after {
		t.Errorf("書き込んだあと=\n%s\nwant\n%s", data, after)
	}
}

// バッククォートで囲んだ名前（キーワードと同じ名前）は、囲みを除いて比べる。
func TestNormalizeBackticks(t *testing.T) {
	if a, b := Normalize("サーバー.`item`"), Normalize("サーバー.item"); a != b {
		t.Errorf("%q != %q", a, b)
	}
}
