package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

func renderValueTests(t *testing.T, m *Model) string {
	t.Helper()
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// テストデータは、テスト仕様書と同じ番号で、1行に値の組と、その値が満たす条件を並べる。列の見出しは項目の名前。
// 事後条件の値だけ、見出しに「期待値:」を付ける。経路が読まない項目は「-」。
func TestValueTestsDoc(t *testing.T) {
	doc := renderValueTests(t, loadRowsShop(t, nil))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | カートの上限 | 在庫数 | カートの数 |",
		"| データ項目 | 説明 | データソース | 範囲 | 例 |",
		"| カートの数 |  | カートと商品 | 0以上カートの上限以下 | 1 |",
		"| 2-a | 明細が1件 | 10 | 1件 | カートに有る | 3 |",
		// 境界の点は、書いた式の形で差を書く
		"| 4-b | カートの数がカートの上限より1小さい | 99 | 99 | 98 |",
		// 範囲の端は、値そのもの
		"| 4-a | 在庫数が1。カートの数に1を足した数が在庫数と同じ。カートの数が0 | 99 | 1 | 0 |",
		// 2つの誤りが重なる行は、両方の条件
		"| 3-b | カートの数がカートの上限と同じ。カートの数に1を足した数が在庫数より大きい | 99 | 10 | 99 |",
		"0件",
		"| - |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"ねらい", "用意する:", "前提:", "入れる:", "年が違う"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q が出力にある:\n%s", bad, doc)
		}
	}
}

// 事後条件の値は、経路が着いた after の値。着かない行は「-」。年またぎの観点は、足し引きの無い比較（カード有効期限と注文月）に付けない。
func TestValueTestsDocAfter(t *testing.T) {
	doc := renderValueTests(t, loadShopSample(t, nil))
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | カートの上限数 | 在庫数 | カート内の数量 | 期待値: カート内の数量 |",
		"| 4-a | 在庫数が1。カート内の数量に1を足した数が在庫数と同じ。カート内の数量が0 | 99 | 1 | 0 | 1 |",
		"| 5-a | カート内の数量に1を足した数が在庫数より1大きい | 99 | 10 | 10 | - |",
		"| 1-1 | 1-1-c | 変更後の数量が1 | - | 10 | 2件 | カート内 | 1 | 1 |",
		// assume で決まる値は、節の経路が読む項目だけ。注文の確定の節に、対象商品の列は無い
		"| 5 | 5-a | 明細が0件 | - | 0件 | 0 | - | - |",
		"| 3-1-a | カード有効期限が注文月の1か月前 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "年が違う") {
		t.Errorf("足し引きの無い比較に、年またぎの行が付いた:\n%s", doc)
	}
}

// 例の無い境界の列は空にし、境界との差が決まっている項目は、境界の名前からの差で書く。行が成り立つ境界の条件は、テスト条件に足す。
func TestValueTestsDocBoundWithoutExample(t *testing.T) {
	doc := renderValueTests(t, loadShop(t, func(name, src string) string {
		if name != "values-cart.furumospec" {
			return src
		}
		return strings.Replace(src, " { example 99 }", "", 1)
	}))
	for _, want := range []string{
		"| カートの上限 - 1 |",
		"カートの上限が11以上",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 値の列は、見ている範囲のテストが値を決める分岐点の項目のうち、その範囲で準備できるものだけ。
// アプリのテストでは、利用者が入れる値は列になり、サーバーのデータの値は列にならない（サーバーの応答はテストが決める）。
// E2Eテストでは、どちらも列になる。
func TestValueTestsDocScope(t *testing.T) {
	const spec = `actor 利用者
shape 越し { fail 届かない }
shape 中 { }
system サーバー as 越し {
  entity 棚 { state 有無: 有る | 無い }
  operation 受ける command { result 受けた; fail 多すぎる }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 入力 }
  screen 入力 {
    state 送信: まだ { show "冊数の欄と送るボタン" } | 済み { show "受けたと表示される" } | 失敗 { show "多すぎると表示される" }
    on 送る by 利用者 {
      describe "冊数を入れて送る"
      when 送信 is まだ {
        call サーバー.受ける() {
          when result 受けた { move 送信: まだ to 済み }
          when fail 多すぎる { move 送信: まだ to 失敗 }
          when fail 届かない { ignore }
        }
      }
      when 送信 is 済み | 失敗 { ignore }
    }
  }
}
usecase 送る {
  from アプリ.入力.送る {
    case サーバー.受ける is 受けた { scenario 受けた }
    case サーバー.受ける is 多すぎる { scenario 多すぎる }
    case サーバー.受ける is 届かない { untested "通信の失敗は別に見る" }
  }
}
values 冊数 {
  item 冊数: int 1..10 by 利用者 { untested under "欄が1から"; untested over "欄が10まで"; example 3 }
  item 残り: int 0.. of サーバー.棚 { example 5 }
  サーバー.受ける is 受けた when 冊数 <= 残り
  サーバー.受ける is 多すぎる when 冊数 > 残り
}
`
	render := func(scope []string) string {
		m := buildModel(t, spec)
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	app := render([]string{"アプリ"})
	if !strings.Contains(app, "| 番号 | ID | テスト条件 | 冊数 |") {
		t.Errorf("アプリの側に、冊数だけの列が無い:\n%s", app)
	}
	all := render(nil)
	if !strings.Contains(all, "| 番号 | ID | テスト条件 | 残り | 冊数 |") && !strings.Contains(all, "| 番号 | ID | テスト条件 | 冊数 | 残り |") {
		t.Errorf("E2Eテストに、冊数と残りの列が無い:\n%s", all)
	}
}

// テスト環境の値だけのブロックも、境界の行を出す。時刻は0時からその日の最後までで、0時より前の値を作らない。
func TestValueTestsDocTimeOfDay(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 時刻: time minute of environment { example 10:00 }
  range 夜間: 00:00 ..< 06:00
  商品.在庫 is 無い when 時刻 in 夜間
  商品.在庫 is 有る when 時刻 not in 夜間
}
usecase 入れる {
  from サーバー.入れる {
    case 商品.販売 is 終了 { scenario 販売を終えた }
    case 商品.販売 is 販売中 {
      case 商品.在庫 is 無い { scenario 夜間 }
      case 商品.在庫 is 有る {
        case データベース.在庫と数を比べる is 足りる { scenario 入れる }
        case データベース.在庫と数を比べる is 在庫が足りない { scenario 足りない }
      }
    }
  }
}`)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{"| 時刻が00:00 | 00:00 |", "| 時刻が05:59 | 05:59 |", "| 時刻が06:00 | 06:00 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, ":-") {
		t.Errorf("0時より前の時刻がある:\n%s", doc)
	}
}

// 組み合わせの行は、等号の点の文に加えて、等号でない水準を、行の値の側の不等式の文で書く。テスト条件の文が空の行は出ない。
func TestValueTestsComboInner(t *testing.T) {
	doc := renderValueTests(t, loadShopSample(t, nil))
	want := "| 4 | 4-c | 在庫数が2以上。カート内の数量に1を足した数が在庫数より小さい。カート内の数量がカートの上限数より2以上小さい | 99 | 10 | 1 | 2 |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が出力に無い:\n%s", want, doc)
	}
	if strings.Contains(doc, "| 4 | 4-c | - |") {
		t.Errorf("値の条件の文が空の組み合わせの行がある")
	}
}

// 等号の点でない水準の文。等号の点の文（「より1小さい」）の先は「より2以上小さい」、定数とは値をそのまま、日付は前と後。
func TestInnerSentences(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..99 of サーバー.カート
  bound 上限: int of サーバー { example 99 }
  item 開始: date of サーバー.商品 { example 2027-01-15 }
  item 終了: date of サーバー.商品 { example 2027-01-20 }
  データベース.確かめる is 変えられる when カートの数 < 上限 and 在庫数 >= 1 and 終了 <= 開始 + 3 day
}`)
	vl := m.vals
	id := func(name string) vref {
		for i := range vl.items {
			if vl.items[i].name == name {
				return vref{item: int32(i)}
			}
		}
		t.Fatalf("項目 %q が無い", name)
		return zeroRef
	}
	at := func(x, y vref, c int64) vAtom { return vAtom{l: lit{kind: lDiff, x: x, y: y, c: c}, quant: -1} }
	rw := newRowWriter(vl)
	for _, c := range []struct {
		a    vAtom
		want string
	}{
		{at(id("カートの数"), id("上限"), -1), "カートの数が上限より2以上小さい"},
		{at(id("上限"), id("カートの数"), 1), "カートの数が上限以上"},
		{at(id("在庫数"), zeroRef, 1), "在庫数が0"},
		{at(zeroRef, id("在庫数"), -1), "在庫数が2以上"},
		{at(id("終了"), id("開始"), 3), "終了が開始の2日後と同じか前"},
		{at(id("開始"), id("終了"), -3), "終了が開始の4日以上後"},
	} {
		if got := rw.innerSentence(c.a, nil); got != c.want {
			t.Errorf("%v\n got  %s\n want %s", c.a.l, got, c.want)
		}
	}
}

// 1つのテストケースの行が26を超えたら、記号は z の次が aa、ab。
func TestRowLetters(t *testing.T) {
	var is, ge, lt []string
	for i := range 30 {
		is = append(is, fmt.Sprintf("  item 数%d: int 0..100 of サーバー.注文 { example 20 }", i))
		ge = append(ge, fmt.Sprintf("数%d >= 10", i))
		lt = append(lt, fmt.Sprintf("数%d < 10", i))
	}
	src := `actor 利用者

shape 内部 { fail 対象外 not applied }

system サーバー as 内部 {
  entity 注文 { external "外で作る" }
  entry 申し込む command by 利用者 {
    given 注文: 注文 "対象の注文"
    call 確かめる() {
      when result 可 { result 受けた }
      when result 不可 { result 断った }
    }
  }
  decision 確かめる() { result 可; result 不可 }
}

values 確認 {
` + strings.Join(is, "\n") + `
  サーバー.確かめる is 可 when ` + strings.Join(ge, " and ") + `
  サーバー.確かめる is 不可 when ` + strings.Join(lt, " or ") + `
}

usecase 申し込む by 利用者 {
  from サーバー.申し込む {
    case サーバー.確かめる is 可 { scenario 受ける }
    case サーバー.確かめる is 不可 { scenario 断る }
  }
}
`
	doc := renderValueTests(t, buildSrc(t, src))
	for _, want := range []string{"| 1 | 1-z |", "| 1 | 1-aa |", "| 1 | 1-ab |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
