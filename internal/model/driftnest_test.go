package model

import (
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const driftNestSrc = `actor 利用者
shape 端末の中 { }
system A as 端末の中 {
  on 起動 by 利用者 { go replace S }
  screen S {
    state 表示: 未選択 { describe "選んでいない"; show "選ぶボタンが表示される" }
              | 選択済み {
                  describe "選んだ"
                  show "選んだものが表示される"
                  state 送信状態: 送信前 { describe "送っていない" }
                                | 送信失敗 { describe "送れなかった"; show "送れなかったと表示される" }
                }
    on 選ぶ by 利用者 { when 表示 is 未選択 { move 表示: 未選択 to 選択済み } when 表示 is 選択済み { ignore } }
  }
}
`

func driftNestHashes(t *testing.T, src string) map[string]string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	out := map[string]string{}
	for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
		out[it.Name] = it.Hash
	}
	return out
}

// 値の中のstateの値の中身を変えると、中の値の項目のハッシュだけが変わる。外側の値の項目は変わらない（2026-12-28）。
// 中のstateの値を足すと、外側の値の項目も変わる（外側の値の中身の、stateの宣言が変わる）。
func TestDriftNestedValue(t *testing.T) {
	base := driftNestHashes(t, driftNestSrc)
	for _, name := range []string{"A.S.表示.選択済み", "A.S.送信状態.送信失敗"} {
		if base[name] == "" {
			t.Fatalf("項目「%s」が無い: %v", name, base)
		}
	}
	tests := []struct {
		name, old, new string
		want           []string
	}{
		{"中の値のshowを書き換える", `show "送れなかったと表示される"`, `show "送れなかったことと、問い合わせ先が表示される"`, []string{"A.S.送信状態.送信失敗"}},
		{"外側の値のshowを書き換える", `show "選んだものが表示される"`, `show "選んだものと、送るボタンが表示される"`, []string{"A.S.表示.選択済み"}},
		{"中のstateに値を足す", `| 送信失敗 {`, `| 送信中 { describe "送っている"; show "送信中と表示される" }
                                | 送信失敗 {`, []string{"A.S.表示.選択済み", "A.S.送信状態.送信中（足された）"}},
	}
	for _, tt := range tests {
		got := driftNestHashes(t, strings.Replace(driftNestSrc, tt.old, tt.new, 1))
		var changed []string
		for name, h := range base {
			if got[name] != h {
				changed = append(changed, name)
			}
		}
		for name := range got {
			if _, ok := base[name]; !ok {
				changed = append(changed, name+"（足された）")
			}
		}
		sort.Strings(changed)
		want := append([]string(nil), tt.want...)
		sort.Strings(want)
		if strings.Join(changed, "、") != strings.Join(want, "、") {
			t.Errorf("%s: ハッシュが変わった項目= %v, want %v", tt.name, changed, want)
		}
	}
}
