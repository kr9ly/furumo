package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 条件の式から文を作る。表は、設計で決めた文の作り方の表と同じ並び。
func TestCondSentences(t *testing.T) {
	cases := []struct{ expr, want string }{
		{`在庫数 is 0`, `在庫数が0`},
		{`カートの数 is 上限`, `カートの数が上限と同じ`},
		{`カートの数 is not 50`, `カートの数が50ではない`},
		// 範囲の端と同じでない、は不等式で書く（端が定数でも項目でも）
		{`在庫数 is not 0`, `在庫数が1以上`},
		{`カートの数 is not 99`, `カートの数が98以下`},
		{`使った回数 is not 上限`, `使った回数が上限より小さい`},
		{`カートの数 < 上限`, `カートの数が上限より小さい`},
		{`カートの数 <= 上限`, `カートの数が上限以下`},
		{`在庫数 > 1`, `在庫数が2以上`},
		{`在庫数 >= 1`, `在庫数が1以上`},
		// 範囲の端と合わせて1つの値に決まる比べ方は、その値で書く
		{`在庫数 < 1`, `在庫数が0`},
		{`カートの数 > 98`, `カートの数が99`},
		{`カートの数 + 1 <= 在庫数`, `カートの数に1を足した数が在庫数以下`},
		{`有効期限 < 注文した月`, `有効期限が注文した月より前`},
		{`有効期限 >= 注文した月`, `有効期限が注文した月と同じか後`},
		{`申し込んだ日 <= 届いた日 + 30 day`, `申し込んだ日が届いた日の30日後と同じか前`},
		{`変える商品 is カートに無い`, `変える商品がカートに無い`},
		{`種類 is 甲 | 乙`, `種類が甲か乙`},
		{`種類 is 丙`, `丙の種類の商品`},
		{`count 明細 is 0`, `明細が1件も無い`},
		{`count 明細 >= 1`, `明細が1件以上ある`},
		{`any 明細.数 > 明細.在庫数`, `明細に、数が在庫数より大きい明細が1件以上ある`},
		{`all 明細.数 <= 明細.在庫数`, `明細に、数が在庫数より大きい明細が1件も無い`},
		{`時刻 in 営業時間`, `時刻が営業時間（09:00以降18:00より前）に入る`},
		{`not 時刻 in 営業時間`, `時刻が営業時間（09:00以降18:00より前）に入らない`},
		{`カートの数 in 少し`, `カートの数が少し（1以上5以下）に入る`},
		{`実在する(郵便番号)`, `郵便番号が「日本郵便の郵便番号の一覧にある」を満たす`},
		{`郵便番号 matches "[0-9]{3}-?[0-9]{4}"`, "郵便番号が正規表現 `[0-9]{3}-?[0-9]{4}` に当てはまる"},
		{`count 明細 is 0 or 変える商品 is カートに無い`, `明細が1件も無いか、変える商品がカートに無い`},
		{`not 実在する(郵便番号)`, `郵便番号が「日本郵便の郵便番号の一覧にある」を満たさない`},
		// 同じ整数の項目の下の端と上の端の比べ方どうしは、主語と「で」をまとめる
		{`在庫数 >= 2 and 在庫数 <= 5`, `在庫数が2以上5以下`},
		{`在庫数 < 6 and 在庫数 > 1`, `在庫数が2以上5以下`},
		{`使った回数 >= 1 and 使った回数 <= 上限`, `使った回数が1以上上限以下`},
		{`在庫数 >= 2 and カートの数 <= 5`, `在庫数が2以上でカートの数が5以下`},
		{`在庫数 >= 2 and 在庫数 >= 3`, `在庫数が2以上で在庫数が3以上`},
		{`在庫数 >= 3 and 在庫数 <= 3`, `在庫数が3`},
		{`count 明細 >= 3 and count 明細 <= 3`, `明細が3件`},
		{`count 明細 > 2 and count 明細 <= 5`, `明細が3件以上5件以下`},
		{`count 明細 >= 2 and count 明細 >= 3`, `明細が2件以上で明細が3件以上`},
		{`all 明細.数 >= 2 and all 明細.数 <= 5`, `明細に、数が2より小さい明細が1件も無く、明細に、数が5より大きい明細が1件も無い`},
		{`any 明細.数 >= 2 and any 明細.数 <= 5`, `明細に、数が2以上の明細が1件以上あり、明細に、数が5以下の明細が1件以上ある`},
		// or の片側の and は、読点でつないだら「」で囲む。「で」だけでつないだら囲まない。3つ以上で、読点が1つでもあれば囲む
		{`カートの数 > 上限 and 在庫数 is 0 or 使った回数 is 0`, `「カートの数が上限より大きく、在庫数が0」か、使った回数が0`},
		{`在庫数 is 0 and カートの数 > 上限 or 使った回数 is 0`, `在庫数が0でカートの数が上限より大きいか、使った回数が0`},
		{`在庫数 is 0 and カートの数 > 上限 and 使った回数 is 0 or 種類 is 甲`, `「在庫数が0でカートの数が上限より大きく、使った回数が0」か、種類が甲`},
		{`使った回数 is 0 or カートの数 > 上限 and 在庫数 is 0 and 使った回数 > 1`, `使った回数が0か、「カートの数が上限より大きく、在庫数が0で使った回数が2以上」`},
	}
	var rows []string
	for _, c := range cases {
		rows = append(rows, "  データベース.確かめる is 変えられる when "+c.expr)
	}
	m := buildModel(t, valuesShop, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..99 of サーバー.カート
  bound 上限: int of サーバー { example 99 }
  item 使った回数: int 0..上限 of サーバー.カート
  item 有効期限: month by 購入者 { example 2028-01 }
  item 注文した月: month of environment { example 2027-01 }
  item 申し込んだ日: date by 購入者 { example 2027-01-20 }
  item 届いた日: date of サーバー.商品 { example 2027-01-15 }
  item 変える商品: カートに有る | カートに無い of サーバー.カート
  item 種類: 甲 | 乙 | 丙 { describe "丙の種類の商品" } of サーバー.商品
  item 明細: many 0..9 of サーバー.カート { item 数: int 1..9; item 在庫数: int 0..9 }
  item 時刻: time minute of environment { example 12:00 }
  range 営業時間: 09:00 ..< 18:00
  range 少し: 1 .. 5
  item 郵便番号: text 0..8 by 購入者
  rule 実在する(v: text) { describe "日本郵便の郵便番号の一覧にある" }
`+strings.Join(rows, "\n")+"\n}")
	var pt *vPoint
	for _, p := range m.vals.points {
		if p.label == "データベース.確かめる" {
			pt = p
		}
	}
	if pt == nil || len(pt.rows) != len(cases) {
		t.Fatalf("行が読めない")
	}
	w := &condWriter{vl: m.vals}
	for i, c := range cases {
		if got := w.sentence(pt.rows[i].expr, false); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.expr, got, c.want)
		}
	}
}

// 呼び出しの結果を、テスト条件の文で置き換える。and は分け、入れる値を含む文は手順に、priority で前の分岐先は否定を足す。
// テスト対象外のsystemの値とenvironmentを含む分岐先、externalの行のある分岐先は、置き換えない。
func TestCallCondTexts(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item 新しい数: int 1..99 by 購入者 { untested under "x"; untested over "x"; example 3 }
  item 変える商品: カートに有る | カートに無い of サーバー.カート
  item 月: month of environment { example 2027-01 }
  データベース.確かめる is 変えられる when 変える商品 is カートに有る and 新しい数 <= 在庫数
  データベース.確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.確かめる: カートに無い, 在庫が足りない
  データベース.在庫と数を比べる is 足りる when 月 >= 2027-01
  データベース.在庫と数を比べる is 在庫が足りない when 月 < 2027-01
}`)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	text := func(cs []condText) string {
		var out []string
		for _, c := range cs {
			s := c.text
			if c.step {
				s = "手順: " + s
			}
			out = append(out, s)
		}
		return strings.Join(out, " / ")
	}
	for _, c := range []struct{ dest, want string }{
		{"変えられる", "変える商品がカートに有る / 手順: 新しい数は在庫数以下"},
		{"在庫が足りない", "手順: 新しい数は在庫数より大きい / 変える商品がカートに有る"},
		{"カートに無い", "変える商品がカートに無い"},
	} {
		got, ok := m.callCondTexts("データベース", "確かめる", c.dest)
		if !ok || text(got) != c.want {
			t.Errorf("%s: got %q (%v), want %q", c.dest, text(got), ok, c.want)
		}
	}
	if _, ok := m.callCondTexts("データベース", "在庫と数を比べる", "足りる"); ok {
		t.Errorf("environment の値を含む行き先を置き換えた")
	}
	// 見ている範囲にサーバーが無ければ、サーバーの entity の値は準備できないので、置き換えない
	m.scope = map[string]bool{"データベース": true}
	if _, ok := m.callCondTexts("データベース", "確かめる", "カートに無い"); ok {
		t.Errorf("範囲の外の entity の値を含む行き先を置き換えた")
	}
}

// 値から見て起きないテストケースは、消さずに、事前条件に両立しない条件の文を足す。
// 置き換えた呼び出しの成功の結果も、テスト条件の文で事前条件に出る。
func TestUnreachableCase(t *testing.T) {
	m := buildModel(t, valuesShop+valuesUsecase, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.在庫と数を比べる is 足りる when 在庫数 <= 0
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 1
}`)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	var doc string
	for _, d := range m.Views() {
		if d.ID == "scenario-tests" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			doc = string(data)
		}
	}
	for _, want := range []string{
		"在庫数が0",
		"実行不可能（「在庫数が1以上」と「在庫数が0」は両立しない）",
		"在庫数が1以上",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 分岐先の条件のうち、ほかの条件から導けるもの（priority で前にある分岐先の否定から出る、同じ意味の条件）は、文にしない。
func TestCondDropsImplied(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 0 }
  データベース.確かめる is 変えられる when 在庫数 is 0
  データベース.確かめる is 在庫が足りない when 在庫数 >= 1
  データベース.確かめる is カートに無い external "ほかの端末で外された"
  priority データベース.確かめる: 在庫が足りない, 変えられる
}`)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	got, ok := m.callCondTexts("データベース", "確かめる", "変えられる")
	if !ok || len(got) != 1 || got[0].text != "在庫数が0" {
		t.Fatalf("got %+v (%v), want 在庫数が0 だけ", got, ok)
	}
}

// after の範囲の検査の文は、範囲の端の足し引きを含める。
func TestAfterOutsideTextWithTerms(t *testing.T) {
	got := pathDiags(t, `values V {
  bound 上限: int of サーバー { example 99 }
  item カートの数: int 0..上限 - 1 of サーバー.カート { example 1 }
  データベース.在庫と数を比べる is 足りる when カートの数 >= 0
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 < 0
  after サーバー.入れる is 入れた { カートの数 to カートの数 + 1 }
}`)
	want := `"カートの数" can become "上限", outside 0..上限 - 1`
	for _, d := range got {
		if strings.Contains(d, want) {
			return
		}
	}
	t.Fatalf("%q を含む文が無い: %q", want, got)
}
