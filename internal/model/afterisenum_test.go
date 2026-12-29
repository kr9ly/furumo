package model

import (
	"strings"
	"testing"
)

// after の「項目 is 値 when 条件」の値に、列挙の値（順序の無いもの、順序のあるもの）と文字列を書ける。
// 列挙の値の名前は、条件の比べる式の右辺と同じに、項目の列挙の値として読む。前は、項目の名前として引いてエラーになった。
const afterIsBase = `actor 利用者
shape 遠い { }
system 端末 as 遠い { describe "図書館の検索用の端末" }
system サーバー as 遠い {
  describe "図書館のサーバー"
  entity 本 { @note "値のデータソース" }
  decision 載せるかを判定する() { describe "一覧に載せるかを決める"; result 載せる; result 載せない }
  entry 一覧を取得する query by 端末 {
    describe "貸出できる本の一覧を求める"
    given 本: 本 "図書館の本の1冊"
    call 載せるかを判定する() {
      when result 載せる { result 取得完了 }
      when result 載せない { result 取得完了 }
    }
  }
}
values 一覧 {
  describe "本が一覧に載るか"
  item 状態: 貸出可 | 貸出中 of サーバー.本 { describe "本の状態" }
  サーバー.載せるかを判定する is 載せる when 状態 is 貸出可
  サーバー.載せるかを判定する is 載せない when 状態 is 貸出中
AFTER
}
usecase 一覧を取得する {
  from サーバー.一覧を取得する {
    case サーバー.載せるかを判定する is 載せる { scenario 本を載せる }
    case サーバー.載せるかを判定する is 載せない { scenario 本を載せない }
  }
}
`

func afterIsSpec(after string) string { return strings.Replace(afterIsBase, "AFTER\n", after, 1) }

func TestAfterIsEnumValue(t *testing.T) {
	for _, c := range []struct{ name, after, post, ex1, ex2 string }{
		{"順序の無い列挙", `  item 載り方: 載っている | 載っていない of サーバー.一覧を取得する { describe "一覧に本が載っているか" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載っている when 状態 is 貸出可
    載り方 is 載っていない when 状態 is 貸出中
  }
`, "載り方が、状態が貸出可なら載っている、貸出中なら載っていない", "載っている", "載っていない"},
		{"順序のある列挙", `  item 載り方: 載らない < 載る of サーバー.一覧を取得する { describe "一覧への載り方" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載る when 状態 is 貸出可
    載り方 is 載らない when 状態 is 貸出中
  }
`, "載り方が、状態が貸出可なら載る、貸出中なら載らない", "載る", "載らない"},
	} {
		src := afterIsSpec(c.after)
		if got := diagLines(t, src); strings.Contains(got, "a.furumospec:") && !strings.Contains(got, ": warning: ") {
			t.Errorf("%s: エラーがある:\n%s", c.name, got)
		}
		st := renderScoped(t, src, "サーバー", (*Model).testsDoc)
		if !strings.Contains(st, c.post) {
			t.Errorf("%s: 事後条件に %q が無い:\n%s", c.name, c.post, st)
		}
		td := renderScoped(t, src, "サーバー", (*Model).valueTestsDoc)
		if !strings.Contains(td, "| 期待値: 載り方 |") || !strings.Contains(td, " | "+c.ex1+" |") || !strings.Contains(td, " | "+c.ex2+" |") {
			t.Errorf("%s: テストデータの期待値の列が無い:\n%s", c.name, td)
		}
	}
}

// 文字列の値も書ける（前から書けた。事後条件の文に「」で出る）
func TestAfterIsTextValue(t *testing.T) {
	src := afterIsSpec(`  item 案内の文: text 0..20 of サーバー.一覧を取得する { describe "一覧に添える案内の文" }
  after サーバー.一覧を取得する is 取得完了 {
    案内の文 is "載っています" when 状態 is 貸出可
    案内の文 is "載っていません" when 状態 is 貸出中
  }
`)
	if got := diagLines(t, src); strings.Contains(got, "a.furumospec:") && !strings.Contains(got, ": warning: ") {
		t.Errorf("エラーがある:\n%s", got)
	}
	want := "案内の文が、状態が貸出可なら「載っています」、貸出中なら「載っていません」"
	if st := renderScoped(t, src, "サーバー", (*Model).testsDoc); !strings.Contains(st, want) {
		t.Errorf("事後条件に %q が無い:\n%s", want, st)
	}
}

// 列挙に無い値の名前は、列挙の値の候補を添えてエラーにする
func TestAfterIsUnknownEnumValue(t *testing.T) {
	got := diagLines(t, afterIsSpec(`  item 載り方: 載っている | 載っていない of サーバー.一覧を取得する { describe "一覧に本が載っているか" }
  after サーバー.一覧を取得する is 取得完了 {
    載り方 is 載ってる when 状態 is 貸出可
    載り方 is 載っていない when 状態 is 貸出中
  }
`))
	want := `"載ってる" is not a value of "載り方". did you mean: 載っている`
	if !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}
