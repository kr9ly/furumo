package syntax

import (
	"strings"
	"testing"
)

// entity の中の references と、null と、説明の無い given（関係で決める given）を読む（2026-12-30）。
func TestReferences(t *testing.T) {
	src := `system サーバー as 通信 {
  entity 会員 {
    state 状態: 確定 | 統合済み
    references 統合先: 会員 [0..1] "まとめた先の会員"
    references 統合元: 会員 [*] inverse 統合先 "この会員にまとめた会員"
  }
  entity 認証キー {
    references 端末: 端末 [1] "この認証キーを使う端末"
  }
  entry 統合する command by 管理者 {
    given 統合元: 会員 "まとめて使わなくする会員"
    given 統合先: 会員 "まとめたあとも使う会員"
    given 端末: キー.端末
    when 統合元.統合先 is null { move 統合元.統合先: null to 統合先 }
  }
}`
	f, errs := Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	sys := f.Items[0].(*System)
	var refs []*Reference
	for _, it := range sys.Items {
		if e, ok := it.(*Entity); ok {
			for _, x := range e.Items {
				if r, ok := x.(*Reference); ok {
					refs = append(refs, r)
				}
			}
		}
	}
	var got []string
	for _, r := range refs {
		got = append(got, r.Name+":"+strings.Join(r.Type, ".")+":"+r.Mult+":"+r.Inverse+":"+r.Text)
	}
	want := "統合先:会員:0..1::まとめた先の会員 統合元:会員:*:統合先:この会員にまとめた会員 端末:端末:1::この認証キーを使う端末"
	if strings.Join(got, " ") != want {
		t.Errorf("references = %q\nwant %q", strings.Join(got, " "), want)
	}
	var entry *Entry
	for _, it := range sys.Items {
		if e, ok := it.(*Entry); ok {
			entry = e
		}
	}
	g := entry.Body[2].(*Given)
	if g.Text != "" || strings.Join(g.Type, ".") != "キー.端末" {
		t.Errorf("関係で決める given = %+v", g)
	}
	w := entry.Body[3].(*When)
	if a := w.Cond.(*Atom); strings.Join(a.Values, "|") != Null {
		t.Errorf("is null の値 = %v", a.Values)
	}
	if m := w.Body[0].(*Move); m.From[0] != Null || m.To != "統合先" {
		t.Errorf("move = %+v", m)
	}
	// 多重度が無いとエラー
	_, errs = Parse("a.furumospec", strings.Replace(src, "会員 [0..1] \"まとめた先の会員\"", "会員 \"まとめた先の会員\"", 1))
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "write the multiplicity of the reference") {
		t.Errorf("多重度の無い references がエラーにならない: %v", errs)
	}
}
