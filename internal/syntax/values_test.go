package syntax

import (
	"encoding/json"
	"strings"
	"testing"
)

// 値のブロックを読み、構文木の一部を JSON にして比べる。
func parseValues(t *testing.T, body string) []Item {
	t.Helper()
	f, errs := Parse("v.furumospec", "values v {\n"+body+"\n}\n")
	if len(errs) > 0 {
		t.Fatalf("%s\n%v", body, errs[0])
	}
	return f.Items[0].(*Values).Items
}

func js(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestValuesItems(t *testing.T) {
	cases := []struct{ src, want string }{
		{`item 在庫数: int 0.. of サーバー.商品`,
			`{"kind":"item","line":2,"name":"在庫数","type":{"kind":"int","low":{"lit":"0"},"ranged":true},"of":[["サーバー","商品"]]}`},
		{`item カートの数: int 0..99 of サーバー.カート, サーバー.商品`,
			`{"kind":"item","line":2,"name":"カートの数","type":{"kind":"int","low":{"lit":"0"},"high":{"lit":"99"},"ranged":true},"of":[["サーバー","カート"],["サーバー","商品"]]}`},
		{`item 新しい数: int 1..カートの上限 by 購入者 { untested under "理由" }`,
			`{"kind":"item","line":2,"name":"新しい数","type":{"kind":"int","low":{"lit":"1"},"high":{"path":["カートの上限"]},"ranged":true},"by":"購入者","items":[{"kind":"untested","line":2,"aspect":"under","reason":"理由"}]}`},
		{`item 明細: many 0.. of サーバー.カート { item 数: int 1..99; item 在庫数: int 0..; untested max "理由" }`,
			`{"kind":"item","line":2,"name":"明細","type":{"kind":"many","low":{"lit":"0"},"ranged":true},"of":[["サーバー","カート"]],"items":[{"kind":"item","line":2,"name":"数","type":{"kind":"int","low":{"lit":"1"},"high":{"lit":"99"},"ranged":true}},{"kind":"item","line":2,"name":"在庫数","type":{"kind":"int","low":{"lit":"0"},"ranged":true}},{"kind":"untested","line":2,"aspect":"max","reason":"理由"}]}`},
		{"item 文字: 数字だけ { describe \"0から9\" }\n | 数字以外を含む by 購入者",
			`{"kind":"item","line":2,"name":"文字","type":{"kind":"enum","enum":[{"name":"数字だけ","line":2,"items":[{"kind":"describe","line":2,"text":"0から9"}]},{"name":"数字以外を含む","line":3}]},"by":"購入者"}`},
		{`item ランク: 一般 < シルバー < ゴールド of サーバー.会員`,
			`{"kind":"item","line":2,"name":"ランク","type":{"kind":"enum","enum":[{"name":"一般","line":2},{"name":"シルバー","line":2},{"name":"ゴールド","line":2}],"ordered":true},"of":[["サーバー","会員"]]}`},
		{`item 時刻: time minute of environment`,
			`{"kind":"item","line":2,"name":"時刻","type":{"kind":"time","unit":"minute"},"of":[["environment"]]}`},
		{`bound 上限: int of 決済.支払い番号を発行する { describe "上限"; example 300000 }`,
			`{"kind":"bound","line":2,"name":"上限","type":{"kind":"int"},"of":[["決済","支払い番号を発行する"]],"items":[{"kind":"describe","line":2,"text":"上限"},{"kind":"example","line":2,"values":[{"lit":"300000"}]}]}`},
		{`range 営業時間: 開店 ..< 閉店`,
			`{"kind":"range","line":2,"name":"営業時間","low":{"path":["開店"]},"high":{"path":["閉店"]},"exclusive":true}`},
		{`range 営業時間: 開店 ..<閉店`,
			`{"kind":"range","line":2,"name":"営業時間","low":{"path":["開店"]},"high":{"path":["閉店"]},"exclusive":true}`},
		{`range 全日: 00:00 .. 23:59`,
			`{"kind":"range","line":2,"name":"全日","low":{"lit":"00:00"},"high":{"lit":"23:59"}}`},
		{`item 締め切り: datetime second of environment { example 2027-01-31T23:59:30 }`,
			`{"kind":"item","line":2,"name":"締め切り","type":{"kind":"datetime","unit":"second"},"of":[["environment"]],"items":[{"kind":"example","line":2,"values":[{"lit":"2027-01-31T23:59:30"}]}]}`},
		{`item 明細: many 0.. of s.カート { item 数: int 1..9 { example 3 }; example count 2 }`,
			`{"kind":"item","line":2,"name":"明細","type":{"kind":"many","low":{"lit":"0"},"ranged":true},"of":[["s","カート"]],"items":[{"kind":"item","line":2,"name":"数","type":{"kind":"int","low":{"lit":"1"},"high":{"lit":"9"},"ranged":true},"items":[{"kind":"example","line":2,"values":[{"lit":"3"}]}]},{"kind":"example","line":2,"count":true,"values":[{"lit":"2"}]}]}`},
		{`item 郵便番号: text by 人 { example "100-0001" }`,
			`{"kind":"item","line":2,"name":"郵便番号","type":{"kind":"text"},"by":"人","items":[{"kind":"example","line":2,"values":[{"str":"100-0001"}]}]}`},
		{`item 変える: 有る | 無い of s.カート { example 有る }`,
			`{"kind":"item","line":2,"name":"変える","type":{"kind":"enum","enum":[{"name":"有る","line":2},{"name":"無い","line":2}]},"of":[["s","カート"]],"items":[{"kind":"example","line":2,"values":[{"path":["有る"]}]}]}`},
		{`priority 決済.代金を押さえる: external "相手が決める"`,
			`{"kind":"priority","line":2,"call":["決済","代金を押さえる"],"external":"相手が決める"}`},
		{`priority データベース.確かめる: カートに無い, 在庫が足りない`,
			`{"kind":"priority","line":2,"call":["データベース","確かめる"],"dests":["カートに無い","在庫が足りない"]}`},
		{`owner サーバー.注文: データベース.持ち主を確かめる`,
			`{"kind":"owner","line":2,"entity":["サーバー","注文"],"call":["データベース","持ち主を確かめる"]}`},
	}
	for _, c := range cases {
		items := parseValues(t, c.src)
		if got := js(items[0]); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.src, got, c.want)
		}
	}
}

func TestValuesRows(t *testing.T) {
	cases := []struct{ src, want string }{
		{`商品.在庫 is 無い when 在庫数 is 0`,
			`{"kind":"row","line":2,"branch":["商品","在庫"],"dest":"無い","expr":{"kind":"compare","op":"is","left":{"path":["在庫数"]},"right":{"lit":"0"}}}`},
		{`d.比べる is 足りる when カートの数 + 1 <= 在庫数`,
			`{"kind":"row","line":2,"branch":["d","比べる"],"dest":"足りる","expr":{"kind":"compare","op":"\u003c=","left":{"path":["カートの数"],"terms":[{"sign":1,"n":1}]},"right":{"path":["在庫数"]}}}`},
		{`d.押さえる is 足りない when any 明細.数 > 明細.在庫数`,
			`{"kind":"row","line":2,"branch":["d","押さえる"],"dest":"足りない","expr":{"kind":"compare","quant":"any","op":"\u003e","left":{"path":["明細","数"]},"right":{"path":["明細","在庫数"]}}}`},
		{`決済.押さえる is 使えない external "不正の疑い"`,
			`{"kind":"row","line":2,"branch":["決済","押さえる"],"dest":"使えない","external":"不正の疑い"}`},
		{`検査.確かめる is 誤り when not 実在する(郵便番号) or not 郵便番号 matches "[0-9]+"`,
			`{"kind":"row","line":2,"branch":["検査","確かめる"],"dest":"誤り","expr":{"kind":"or","left":{"kind":"not","x":{"kind":"rule call","name":"実在する","args":[{"path":["郵便番号"]}],"line":2}},"right":{"kind":"not","x":{"kind":"matches","item":{"path":["郵便番号"]},"pattern":"[0-9]+"}}}}`},
		{`s.受ける is 時間外 when 時刻 not in 営業時間`,
			`{"kind":"row","line":2,"branch":["s","受ける"],"dest":"時間外","expr":{"kind":"in","item":{"path":["時刻"]},"range":"営業時間","not":true}}`},
		{`s.決める is 無料 when ランク >= シルバー and 商品 is 有る | 無い`,
			`{"kind":"row","line":2,"branch":["s","決める"],"dest":"無料","expr":{"kind":"and","left":{"kind":"compare","op":"\u003e=","left":{"path":["ランク"]},"right":{"path":["シルバー"]}},"right":{"kind":"compare","op":"is","left":{"path":["商品"]},"values":["有る","無い"]}}}`},
		{`r.受ける is 受けた when 申し込んだ日 <= 届いた日 + 30 day and 締め切り > 2027-01-31T23:59 - 1 hour`,
			`{"kind":"row","line":2,"branch":["r","受ける"],"dest":"受けた","expr":{"kind":"and","left":{"kind":"compare","op":"\u003c=","left":{"path":["申し込んだ日"]},"right":{"path":["届いた日"],"terms":[{"sign":1,"n":30,"unit":"day"}]}},"right":{"kind":"compare","op":"\u003e","left":{"path":["締め切り"]},"right":{"lit":"2027-01-31T23:59","terms":[{"sign":-1,"n":1,"unit":"hour"}]}}}}`},
		{`assume count 明細 is 0 implies 商品 is 無い`,
			`{"kind":"assume","line":2,"expr":{"kind":"implies","left":{"kind":"compare","op":"is","left":{"path":["明細"],"count":true},"right":{"lit":"0"}},"right":{"kind":"compare","op":"is","left":{"path":["商品"]},"right":{"path":["無い"]}}}}`},
		{`after s.入れる is 入れた { カートの数 to カートの数 + 1 }`,
			`{"kind":"after","line":2,"call":["s","入れる"],"result":"入れた","items":[{"kind":"after to","line":2,"item":["カートの数"],"value":{"path":["カートの数"],"terms":[{"sign":1,"n":1}]}}]}`},
		{`after s.確定する is 確定した { 送料 is 0 when 合計金額 >= 5000; 送料 is 500 when 合計金額 < 5000 }`,
			`{"kind":"after","line":2,"call":["s","確定する"],"result":"確定した","items":[{"kind":"after is","line":2,"item":["送料"],"value":{"lit":"0"},"expr":{"kind":"compare","op":"\u003e=","left":{"path":["合計金額"]},"right":{"lit":"5000"}}},{"kind":"after is","line":2,"item":["送料"],"value":{"lit":"500"},"expr":{"kind":"compare","op":"\u003c","left":{"path":["合計金額"]},"right":{"lit":"5000"}}}]}`},
	}
	for _, c := range cases {
		items := parseValues(t, c.src)
		if got := js(items[0]); got != c.want {
			t.Errorf("%s\n got  %s\n want %s", c.src, got, c.want)
		}
	}
}

func TestValuesRule(t *testing.T) {
	items := parseValues(t, `rule 実在する(値: text) {
    describe "一覧にある"
    requires 郵便番号の形(値)
    example "100-0001"
    example not "999-9999"
  }
  rule 同じ(a: text, b: text) { example ("abc", "abc"); example not ("abc", "abd") }
  rule 形(値: text) { 値 matches "[0-9]{3}-?[0-9]{4}" }
  rule 払える(金額: int) { not (金額 > 上限) }`)
	want := []string{
		`{"kind":"rule","line":2,"name":"実在する","params":[{"name":"値","type":{"kind":"text"}}],"items":[{"kind":"describe","line":3,"text":"一覧にある"},{"kind":"requires","line":4,"call":{"kind":"rule call","name":"郵便番号の形","args":[{"path":["値"]}],"line":4}},{"kind":"example","line":5,"values":[{"str":"100-0001"}]},{"kind":"example","line":6,"not":true,"values":[{"str":"999-9999"}]}]}`,
		`{"kind":"rule","line":8,"name":"同じ","params":[{"name":"a","type":{"kind":"text"}},{"name":"b","type":{"kind":"text"}}],"items":[{"kind":"example","line":8,"values":[{"str":"abc"},{"str":"abc"}]},{"kind":"example","line":8,"not":true,"values":[{"str":"abc"},{"str":"abd"}]}]}`,
		`{"kind":"rule","line":9,"name":"形","params":[{"name":"値","type":{"kind":"text"}}],"items":[{"kind":"rule body","line":9,"expr":{"kind":"matches","item":{"path":["値"]},"pattern":"[0-9]{3}-?[0-9]{4}"}}]}`,
		`{"kind":"rule","line":10,"name":"払える","params":[{"name":"金額","type":{"kind":"int"}}],"items":[{"kind":"rule body","line":10,"expr":{"kind":"not","x":{"kind":"compare","op":"\u003e","left":{"path":["金額"]},"right":{"path":["上限"]}}}}]}`,
	}
	for i, w := range want {
		if got := js(items[i]); got != w {
			t.Errorf("rule %d\n got  %s\n want %s", i, got, w)
		}
	}
}

func TestValuesErrors(t *testing.T) {
	cases := map[string]string{
		`item 時刻: time of environment`:  `write the unit after time`,
		`item 数: int 0..99`:             `write where the value comes from`,
		`item 値: 一般 | シルバー < ゴールド by 人`: `join the values of an enumeration all by`,
		`range 範囲: 0 99`:                `a range is written as`,
		`商品.在庫 is 無い`:                   `a row is written as`,
		`d.x is a when 在庫数 = 0`:         `a condition compares with`,
		`rule 形() { }`:                  `a rule takes one or more parameters`,
		`after s.x is y { カートの数 = 1 }`:  `inside after, write`,
		`after s.x is y { カートの数 to カートの数 + 1 when カートの数 < 5 }`: `to give a condition, write "item is value when condition"`,
		`priority d.x カートに無い`:                                   `expected ":"`,
		`item 在庫数: int 0..上限 + 合計`:                              `only a constant can be added or subtracted here`,
		`d.x is a when 在庫数 * > 0`:                               `an item, a bound, or a constant`,
		"d.x is a when 在庫数 > 0\n  bad\n d.x is b when 在庫数 is 0": `a row is written as`,
		`example 在庫数 is 10`:                                     `an example is written inside the { } of its item. write example 10 in the { } of item "在庫数"`,
		`example count 明細 is 2`:                                 `write example count 2 in the { } of many "明細"`,
		`example 郵便番号 is "1-2"`:                                 `write example "1-2" in the { } of item "郵便番号"`,
	}
	for src, want := range cases {
		_, errs := Parse("v.furumospec", "values v {\n"+src+"\n}\n")
		if len(errs) == 0 {
			t.Errorf("%s: no error", src)
			continue
		}
		if !strings.Contains(errs[0].Msg, want) {
			t.Errorf("%s: got %q, want it to contain %q", src, errs[0].Msg, want)
		}
	}
}

// キーワードを、バッククォートで囲めば、名前として読める。構文木の名前には、囲みが付かない。
func TestQuotedKeywordNames(t *testing.T) {
	src := "actor `K`\nshape `K` { }\nsystem `K` as `K` {\n" +
		"  entity `K` { state `K`: `K` | 二 }\n" +
		"  entry `K` query by `K` {\n" +
		"    given `K`: `K` \"説明\"\n" +
		"    when `K`.`K` is `K` { result `K` }\n" +
		"    when `K`.`K` is 二 { result 二 }\n" +
		"  }\n}\n" +
		"usecase `K` {\n  from `K`.`K`\n  case `K`.`K` is `K` { scenario `K` }\n}\n" +
		"values `K` {\n  item `K`: int 0.. of `K`.`K`\n  item 列挙: `K` | 二 by `K`\n" +
		"  rule `K`(`K`: int) { `K` > 0 }\n  `K`.`K` is `K` when `K`(`K`) and 列挙 is `K`\n}\n"
	for _, k := range append(Keywords(), ValueKeywords()...) {
		f, errs := Parse("k.furumospec", strings.ReplaceAll(src, "K", k))
		if len(errs) > 0 {
			t.Errorf("%s: %v", k, errs[0])
			continue
		}
		if b, _ := json.Marshal(f); strings.Contains(string(b), "`") {
			t.Errorf("%s: 構文木に、バッククォートが残る", k)
		}
	}
}

// キーワードを、名前の位置に囲まずに書くと、囲めばよいことを伝える。
func TestKeywordNameError(t *testing.T) {
	cases := map[string]string{
		`system A as S { entity state { } }`:                 "\"state\" is a keyword. to use it as a name, write it in backticks: `state`",
		`system A as S { entity E { state 状態: 無い | when } }`: "\"when\" is a keyword. to use it as a name, write it in backticks: `when`",
		"values v {\n  item in: int 0.. by 人\n}":             "\"in\" is a keyword inside values. to use it as a name there, write it in backticks: `in`",
		"system A as S { entity `E { }":                      "a name in backticks is written as `name`",
	}
	for src, want := range cases {
		_, errs := Parse("e.furumospec", src)
		if len(errs) == 0 || !strings.Contains(errs[0].Msg, want) {
			t.Errorf("%s\n got  %v\n want %s", src, errs, want)
		}
	}
}

// item、bound、range、rule、assume を、トップレベルにも書ける。
func TestTopLevelValues(t *testing.T) {
	src := "item 在庫数: int 0.. of サーバー.商品 { describe \"在庫\"; example 10 }\n" +
		"bound 上限: int of サーバー { example 99 }\n" +
		"range 営業時間: 09:00 ..< 18:00\n" +
		"rule 形(値: text) { 値 matches \"[0-9]+\" }\n" +
		"assume count 明細 is 0 implies 在庫数 is 0\n" +
		"values v {\n  d.x is a when 在庫数 >= 上限\n}\n"
	f, errs := Parse("t.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	var kinds []string
	for _, it := range f.Items {
		b, _ := json.Marshal(it)
		var k struct{ Kind string }
		json.Unmarshal(b, &k)
		kinds = append(kinds, k.Kind)
	}
	if got := strings.Join(kinds, " "); got != "item bound range rule assume values" {
		t.Errorf("got %s", got)
	}
	// 値の層の語は、トップレベルの宣言の中でも、囲まなければ名前にできない
	if _, errs := Parse("t.furumospec", "item in: int 0.. by 人\n"); len(errs) == 0 || !strings.Contains(errs[0].Msg, "is a keyword inside values") {
		t.Errorf("got %v", errs)
	}
	// ブロックの外の example は、書く場所を言う
	if _, errs := Parse("t.furumospec", "example 在庫数 is 10\n"); len(errs) == 0 || !strings.Contains(errs[0].Msg, "inside the { } of its item") {
		t.Errorf("got %v", errs)
	}
	// トップレベルの誤りのあと、次の行の宣言から読み直す
	f, errs = Parse("t.furumospec", "actor 1 2\nitem 在庫数: int 0.. of サーバー.商品\n")
	if len(errs) != 1 || len(f.Items) != 1 {
		t.Errorf("got %d error(s), %d item(s): %v", len(errs), len(f.Items), errs)
	}
}

// 宣言として読む語（item、bound、range、rule、assume、example）は、値のブロックの外では、これまでどおり名前に使える。
// トップレベルの文は、これまでもキーワードで始まり、名前で始まる文はエラーだった。
// そのため、宣言として読むのはトップレベルの文の先頭だけにすれば、これまで読めたfurumospecの読み方は変わらない。
func TestTopLevelValueWordsAsNames(t *testing.T) {
	src := "actor K\nshape K { fail K }\nsystem K as K {\n" +
		"  entity K { state K: K | 二 }\n" +
		"  operation K { result K }\n" +
		"  entry K query by K {\n" +
		"    given K: K \"説明\"\n" +
		"    when K.K is K { result K }\n" +
		"    when K.K is 二 { result 二 }\n" +
		"  }\n}\n" +
		"usecase K {\n  from K.K\n  case K.K is K { scenario K }\n}\n" +
		""
	parse := func(name string) string {
		f, errs := Parse("n.furumospec", strings.ReplaceAll(src, "K", name))
		if len(errs) > 0 {
			t.Fatalf("%s: %v", name, errs[0])
		}
		b, _ := json.Marshal(f)
		return strings.ReplaceAll(string(b), "\""+name+"\"", "\"N\"")
	}
	want := parse("ほか")
	for _, w := range []string{"item", "bound", "range", "rule", "assume", "example"} {
		if got := parse(w); got != want {
			t.Errorf("%s: 構文木が変わる\n got  %s\n want %s", w, got, want)
		}
	}
}

// count のあとの一覧の名前は、given の名前を前に付けて書ける（「count 統合先.明細」）。
func TestCountQualified(t *testing.T) {
	items := parseValues(t, `サーバー.確かめる is 少ない when count 統合先.明細 + count 統合元.明細 <= 3`)
	got := js(items[0])
	for _, want := range []string{`{"path":["統合先","明細"],"count":true}`, `{"path":["統合元","明細"],"count":true}`} {
		if !strings.Contains(got, want) {
			t.Errorf("%s が無い: %s", want, got)
		}
	}
}
