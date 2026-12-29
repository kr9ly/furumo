package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 1回の操作で、同じ given を2回 fresh して、チャージを2件送る。
var driftFreshSrc = strings.Replace(freshSrc,
	"when チャージ状態 is 入力中 { fresh チャージ; move チャージ状態: 入力中 to 送信中; call 頼む() }",
	`when チャージ状態 is 入力中 {
        fresh チャージ
        call サーバー.チャージする(チャージ) {
          when result チャージ完了 { fresh チャージ; move チャージ状態: 入力中 to 送信中; call 頼む() }
          when result チャージ済み { move チャージ状態: 入力中 to 完了 }
          when fail 通信エラー { move チャージ状態: 入力中 to 結果不明 }
        }
      }`, 1)

func driftFreshItem(t *testing.T, path, src, name string) DriftItem {
	t.Helper()
	f, errs := syntax.Parse(path, src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
		if it.Name == name {
			return it
		}
	}
	t.Fatalf("項目 %q が無い", name)
	return DriftItem{}
}

// fresh で付け替えたレコードの、drift の項目の文とハッシュには、fresh の文のファイルと行を入れない。
// 経路の中で同じ given を2回付け替えたら、2つ目と分かる名前で書く。
func TestDriftFreshNames(t *testing.T) {
	it := driftFreshItem(t, "a.furumospec", driftFreshSrc, "チャージする.チャージする")
	all := strings.Join(it.Lines, "\n")
	t.Log(all)
	if strings.Contains(all, "a.furumospec") || strings.IndexByte(all, freshMark[0]) >= 0 {
		t.Errorf("文に、ファイルか制御文字が入っている:\n%s", all)
	}
	for _, want := range []string{"状態「チャージ（新しいレコード）.状況」", "状態「チャージ（2つ目の新しいレコード）.状況」"} {
		if !strings.Contains(all, want) {
			t.Errorf("%q が無い:\n%s", want, all)
		}
	}
	// 置き場所と、上に足した行で、ハッシュは変わらない
	moved := driftFreshItem(t, "/other/place/b.furumospec", "\n\n"+driftFreshSrc, "チャージする.チャージする")
	if moved.Hash != it.Hash {
		t.Errorf("置き場所と行を変えただけで、ハッシュが %s から %s に変わった", it.Hash, moved.Hash)
	}
}
