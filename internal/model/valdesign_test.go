package model

import (
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

func renderTestDesign(t *testing.T, m *Model, scope []string) string {
	t.Helper()
	if err := m.SetScope(scope); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testDesignDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// 同値パーティションは、成功の分岐先の条件を and で分けたものと、誤りの分岐先の条件。組は同じ名前で並ぶ。
// 境界値分析は、組ごとに、テストデータの境界の行から2つの境界値と、行の記号。
func TestTestDesignDoc(t *testing.T) {
	doc := renderTestDesign(t, loadRowsShop(t, nil), []string{"サーバー"})
	for _, want := range []string{
		"| 有効: カートの数とカートの上限 | カートの数が、カートの上限より小さい | 「入れた」を返す |",
		"| 無効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | エラー「上限に達している」を返す |",
		"| カートの数とカートの上限 | カートの数が、カートの上限より1小さい | 有効: カートの数とカートの上限 | カートの数が、カートの上限と同じ | 無効: カートの数とカートの上限 |",
		// 入れる値の範囲外の値は、テストしないと書いたので、行は出して理由を書く
		"| 無効: 新しい数（テスト対象外） | 新しい数が0以下か、100以上 | テスト対象外: 欄 |",
		"| 新しい数の下限 | 新しい数が1 | 有効: 新しい数 | 新しい数が0 | 無効: 新しい数（テスト対象外） |",
		// デシジョンテーブル: 確かめる順と priority の順。前の条件はN、後ろは -
		"| 条件: 変える商品がカートに無い | N | - | Y | N |",
		"実行不可能な組み合わせ: 明細が0件で、変える商品がカートに有る",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"値の層", "分岐点", "ブロック", "境目", "通し"} {
		if strings.Contains(doc, bad) {
			t.Errorf("%q が出力にある", bad)
		}
	}
	// -system を付けないときは出さない
	if d := renderTestDesign(t, loadRowsShop(t, nil), nil); strings.Contains(d, "| 同値パーティション") {
		t.Errorf("-system を付けないのに出た:\n%s", d)
	}
}

// 計算を含む式: 割り算の端数の切り替わりは、同値パーティションの中で確かめる値。積でちょうどの組が無ければ、そう書く。
func TestTestDesignArith(t *testing.T) {
	build := func(expr string) string {
		t.Helper()
		src := strings.ReplaceAll(splitSpec, "式", expr)
		f, perrs := syntax.Parse("a.furumospec", src)
		if len(perrs) > 0 {
			t.Fatalf("構文のエラー: %v", perrs[0])
		}
		m, _ := Build([]*syntax.File{f})
		return renderTestDesign(t, m, []string{"サーバー"})
	}
	doc := build("ceil(合計金額 / 人数)")
	for _, want := range []string{
		"同値パーティションの中で確かめる値: 合計金額が人数で割り切れる（テストデータID 1-a）",
		"同値パーティションの中で確かめる値: 合計金額から1を引いた数が人数で割り切れる（テストデータID 1-b）",
		"| 無効: 人数（テスト対象外） | 人数が0以下か、11以上 | テスト対象外: 画面 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	doc = build("単価 * 数 + 993")
	if !strings.Contains(doc, "（ちょうど同じになる組は無い）") {
		t.Errorf("ちょうどの組が無いことが書かれていない:\n%s", doc)
	}
}

// 文字列: 形式の規則は同値パーティション、文字数は範囲。誤りの条件の or は、1つずつ無効同値パーティション。
func TestTestDesignText(t *testing.T) {
	data, err := os.ReadFile("../../docs/guide/value-types.md")
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)
	src = src[strings.Index(src, "## 例の全体"):]
	src = src[strings.Index(src, "```furumospec")+len("```furumospec"):]
	src = src[strings.Index(src, "\n")+1:]
	src = src[:strings.Index(src, "```")]
	f, perrs := syntax.Parse("parking.furumospec", src)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDesign(t, m, []string{"駐車場"})
	for _, want := range []string{
		"| 無効: 割引券の件数 | 割引券が4件以上 | エラー「割引券が利用不可」を返す |",
		"| 無効: 割引券の割引時間と割引の上限 | 割引時間が割引の上限より大きい割引券がある |",
		"| ナンバーの文字数の下限 | ナンバーの文字数が1 | 有効: ナンバーの文字数 | ナンバーの文字数が0 |",
		"| 通過時刻 | 通過時刻が06:00 | 有効: 通過時刻 | 通過時刻が05:59 | 無効: 通過時刻 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "[0-9]") {
		t.Errorf("正規表現が出力にある:\n%s", doc)
	}
	// 日をまたぐ時間帯（範囲2つを or でつなぐ）は、境界が2つ。同じ期待結果の無効同値パーティションには番号
	night := strings.NewReplacer(
		"  range 夜間: 00:00 ..< 06:00", "  range 夜の前半: 22:00 .. 23:59\n  range 夜の後半: 00:00 ..< 06:00",
		"通過時刻 in 夜間", "通過時刻 in 夜の前半 or 通過時刻 in 夜の後半",
		"通過時刻 not in 夜間", "通過時刻 not in 夜の前半 and 通過時刻 not in 夜の後半").Replace(src)
	f, perrs = syntax.Parse("parking.furumospec", night)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ = Build([]*syntax.File{f})
	doc = renderTestDesign(t, m, []string{"駐車場"})
	for _, want := range []string{
		"| 通過時刻 | 通過時刻が21:59 | 有効: 通過時刻 | 通過時刻が22:00 | 無効: 通過時刻（ゲートが閉鎖中、1） |",
		"| 通過時刻 | 通過時刻が06:00 | 有効: 通過時刻 | 通過時刻が05:59 | 無効: 通過時刻（ゲートが閉鎖中、2） |",
		// 同じ主語の「範囲に入らない」を and でつないだ条件は、主語を1つにする
		"通過時刻が、夜の前半にも夜の後半にも入らない",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// ユースケースのトリガーの前に起動の手順があっても、期待結果は、トリガーの手順の期待結果。
// 前の手順の期待結果（画面へ遷移する）を取ると、どの分岐先も期待結果が同じに見えて、預かりと合計の同値パーティションと境界値が消えていた。
func TestTestDesignAfterSteps(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", `actor 店員
shape 中 { }
system レジ as 中 {
  entity 会計 exit keep { state 状況: 未確定 { describe "会計が確定していない" } | 済み { describe "会計が確定している" } | 取消済み { describe "会計を取り消してある" } }
  decision 確かめる() { result 足りる; fail 足りない }
  on 起動する by 店員 { go replace 主画面 }
  screen 主画面 {
  show "主画面が表示される"
  on 確定する by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 未確定 {
      call 確かめる() {
        when result 足りる { move 会計.状況: 未確定 to 済み; show "確定したと表示される" }
        when fail 足りない { show "足りないと表示される" }
      }
    }
    when 会計.状況 is 済み | 取消済み { ignore }
  }
  on 取り消す by 店員 {
    given 会計: 会計 "扱う会計"
    when 会計.状況 is 済み { move 会計.状況: 済み to 取消済み; show "取り消したと表示される" }
    when 会計.状況 is 未確定 | 取消済み { ignore }
  }
}
}
usecase 確定 by 店員 {
  from レジ.主画面.確定する {
    case 会計.状況 is 未確定 {
      case レジ.確かめる is 足りる { scenario 確定する { e2e } }
      case レジ.確かめる is 足りない { scenario 足りない }
    }
    case 会計.状況 is 済み | 取消済み { scenario もう1度確定しても変わらない }
  }
}
usecase 取り消し by 店員 {
  from レジ.主画面.取り消す {
    case 会計.状況 is 済み { scenario 取り消す { e2e } }
    case 会計.状況 is 未確定 | 取消済み { scenario 取り消せない }
  }
}
values 金額 {
  item 合計: int 1..1000 of レジ.会計 { example 500 }
  item 預かり: int 0..2000 by 店員 { example 600; untested under "下の理由"; untested over "上の理由" }
  レジ.確かめる is 足りる when 預かり >= 合計
  レジ.確かめる is 足りない when 預かり < 合計
}
`)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDesign(t, m, []string{"レジ"})
	for _, want := range []string{
		"| 有効: 預かりと合計（1） | 預かりが、合計以上 | 確定したと表示される |",
		"| 有効: 預かりと合計（2） | 預かりが、合計より小さい | 足りないと表示される |",
		"| 預かりと合計 | 預かりが、合計と同じ | 有効: 預かりと合計（1） | 預かりが、合計より1小さい | 有効: 預かりと合計（2） | 1-a、2-a |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%s が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "遷移する") {
		t.Errorf("前の手順の期待結果が出ている:\n%s", doc)
	}
}

func renderScoped(t *testing.T, src string, scope string, docs ...func(*Model) view.Doc) string {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if err := m.SetScope([]string{scope}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, d := range docs {
		_, data, err := view.Render(d(m), view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
	}
	return out.String()
}

// -system を付けた文書に、テスト対象でない system の decision の条件を書かない（そのテストで準備する値ではない）。
func TestScopedDecisionOutOfScope(t *testing.T) {
	// レジの判断（預かりと合計）は、サーバーのテストの手順、テストデータ、テスト設計仕様書に出ない
	doc := renderScoped(t, `actor 店員
shape 中 { }
system サーバー as 中 {
  entity 営業日 { }
  entry 記録する command by レジ { result 記録した }
}
system レジ as 中 {
  entity 会計 { }
  decision 確かめる() { result 足りる; fail 足りない }
  on 確定する by 店員 {
    call 確かめる() {
      when result 足りる { }
      when fail 足りない { show "足りないと表示される" }
    }
    call サーバー.記録する() { when result 記録した { show "確定したと表示される" } }
  }
}
usecase 確定 by 店員 {
  from レジ.確定する {
    case レジ.確かめる is 足りる { scenario 確定する { e2e } }
    case レジ.確かめる is 足りない { scenario 足りない }
  }
}
usecase サーバーで記録 { from サーバー.記録する { scenario 記録する } }
values 金額 {
  item 合計: int 1..1000 of レジ.会計 { example 500 }
  item 預かり: int 0..2000 by 店員 { example 600; untested under "下の理由"; untested over "上の理由" }
  item 日計: int 0.. of サーバー.営業日 { example 5000 }
  レジ.確かめる is 足りる when 預かり >= 合計
  レジ.確かめる is 足りない when 預かり < 合計
  after サーバー.記録する is 記録した { 日計 to 日計 + 合計 }
}
`, "サーバー", (*Model).testsDoc, (*Model).valueTestsDoc, (*Model).testDesignDoc)
	if strings.Contains(doc, "預かり") {
		t.Errorf("レジの判断の条件が出ている:\n%s", doc)
	}
	if !strings.Contains(doc, "1. レジが記録する |") {
		t.Errorf("サーバーのテストケースが無い:\n%s", doc)
	}
	// サーバーの判断（読んだ版）は、アプリのテストの手順に出ない。文だけで分かれていたテストケースは1つになる
	doc = renderScoped(t, `actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  decision 版を比べる() { describe "版を比べる"; result 同じ版; fail 版が違う }
  entry 保存する command(メモ: メモ) by アプリ {
    call 版を比べる() {
      when result 同じ版 { }
      when fail 版が違う { fail 競合した }
    }
    move メモ.内容: 元 | 直した to 直した
    result 保存した
  }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" } | 保存中 { describe "保存中"; show "保存中と表示される"; transient }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中; show "保存したと表示される" }
          when fail 競合した { go replace 競合 }
          when fail 切れた { move 表示: 保存中 to 入力中; show "失敗と表示される" }
          when fail 返事が無い { move 表示: 保存中 to 入力中; show "失敗と表示される" }
        }
      }
    }
    on 閉じる by 利用者 { go exit }
  }
  screen 競合 {
    show "どちらを残すかを聞かれる"
    on やめる by 利用者 { go exit }
  }
}
values 版 {
  item サーバーの版: int 1..9 of サーバー.メモ { example 3 }
  item 読んだ版: int 1..サーバーの版 by アプリ { example 3; untested under "x"; untested over "x" }
  サーバー.版を比べる is 同じ版 when 読んだ版 is サーバーの版
  サーバー.版を比べる is 版が違う when 読んだ版 < サーバーの版
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is 競合した { scenario 競合する { e2e } }
      case サーバー.保存する is 切れた { scenario 切れた }
      case サーバー.保存する is 返事が無い { scenario 返事が無い }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.競合.やめる { scenario 競合をやめる { e2e } }
  from アプリ.編集.閉じる { scenario 閉じる }
}
usecase サーバーで保存する {
  from サーバー.保存する {
    case サーバー.版を比べる is 同じ版 { scenario サーバーが保存する }
    case サーバー.版を比べる is 版が違う { scenario サーバーが断る }
  }
}
`, "アプリ", (*Model).testsDoc)
	if strings.Contains(doc, "読んだ版") {
		t.Errorf("サーバーの判断の条件が出ている:\n%s", doc)
	}
	if strings.Contains(doc, "| 4-2 |") {
		t.Errorf("テストケースが分かれている:\n%s", doc)
	}
}

// デシジョンテーブルの、どの条件もNのルールに、同じアクションで条件の分岐点を全部通る成功のテストケースを、全部並べる。
// クーポンが無いテストケースと、有って期限内のテストケースは、どちらも「払えた」を返し、期限切れの条件はN。
func TestDecisionTableRuleCases(t *testing.T) {
	src := `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    call 確かめる() {
      when result 無い { }
      when result 使える { }
      when fail 期限切れ { fail 期限切れ }
    }
    result 払えた
  }
}
usecase 払う {
  from サーバー.払う
  case サーバー.確かめる is 無い { scenario 無しで払う }
  case サーバー.確かめる is 使える { scenario 使って払う }
  case サーバー.確かめる is 期限切れ { scenario 期限切れ }
}
values v {
  item クーポン: 無し | 有り of サーバー.注文 { example 有り }
  item 残り日数: int 0..30 of サーバー.注文 { example 9 }
  item 経過: int 0..60 of environment { example 3 }
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り and 経過 <= 残り日数
  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数
}
`
	design := renderScoped(t, src, "サーバー", (*Model).testDesignDoc)
	if !strings.Contains(design, "| テストケース | 1、2 | 3 |") {
		t.Errorf("成功のルールに、同じルールに入るテストケースが全部無い:\n%s", design)
	}
}

// 判断のどちらに進んでも期待結果が同じでも、事後条件が違えば、同値分割と境界値分析を出す。
// 期待結果の列に事後条件を添えて、2つの行の違いを読めるようにする。名前は番号で分ける。境界の組は、1つの向きで1行。
func TestMergedBranchByPost(t *testing.T) {
	src := `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 会員 { state 有無: 有る { describe "予約がある" } | 無い { describe "予約が無い" } }
  decision 最後か() { describe "最後の1件か"; result まだ残る; result 最後 }
  entry 取り消す command by 窓口 { describe "取り消す"; given 会員: 会員 "会員"
    call 最後か() { when result まだ残る { } when result 最後 { move 会員.有無: 有る | 無い to 無い } }
    result 取り消した }
}
values 件数 {
  item 件数: int 1..5 of サーバー.会員 { describe "件数"; example 1 }
  サーバー.最後か is まだ残る when 件数 >= 2
  サーバー.最後か is 最後 when 件数 is 1
}
usecase 取り消す { from サーバー.取り消す { case サーバー.最後か is まだ残る { scenario 残る } case サーバー.最後か is 最後 { scenario 最後 } } }
`
	design := renderScoped(t, src, "サーバー", (*Model).testDesignDoc)
	for _, want := range []string{
		"| 有効: 件数（取り消した、1） | 件数が2以上 | 「取り消した」を返す。事後条件: 変わらない |",
		"| 有効: 件数（取り消した、2） | 件数が1 | 「取り消した」を返す。事後条件: 予約が無い |",
		"| 件数 | 件数が2 | 有効: 件数（取り消した、1） | 件数が1 | 有効: 件数（取り消した、2） | 1-a、2-a |",
	} {
		if !strings.Contains(design, want) {
			t.Errorf("事後条件だけが違う分岐の行が無い: %s\n%s", want, design)
		}
	}
	if strings.Count(design, "| 件数 | 件数が") != 1 {
		t.Errorf("境界の組が2行ある:\n%s", design)
	}
}

// priority で足した、前の分岐先の否定（クーポンが無いか、期限内）が、行の値で、読む項目の少ない側（クーポンが無い）で成り立つなら、
// ほかの側だけが読む項目（経過、残り日数）は、その行の判定に使わない。テストデータの値を「-」にする。
func TestUnusedItemsInPriorityNegation(t *testing.T) {
	src := `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { }
  decision 確かめる() { result 無い; result 使える; fail 期限切れ }
  entry 払う command by 窓口 {
    given 注文: 注文 "払う注文"
    call 確かめる() {
      when result 無い { }
      when result 使える { }
      when fail 期限切れ { fail 期限切れ }
    }
    result 払えた
  }
}
usecase 払う {
  from サーバー.払う
  case サーバー.確かめる is 無い { scenario 無しで払う }
  case サーバー.確かめる is 使える { scenario 使って払う }
  case サーバー.確かめる is 期限切れ { scenario 期限切れ }
}
values v {
  item 金額: int 1..100 of サーバー.注文 { example 50 }
  item クーポン: 無し | 有り of サーバー.注文 { example 有り }
  item 残り日数: int 0..30 of サーバー.注文 { example 9 }
  item 経過: int 0..60 of environment { example 3 }
  item 請求額: int 0..100 of サーバー.注文
  サーバー.確かめる is 無い when クーポン is 無し
  サーバー.確かめる is 使える when クーポン is 有り and 経過 <= 残り日数
  サーバー.確かめる is 期限切れ when クーポン is 有り and 経過 > 残り日数
  priority サーバー.確かめる: 期限切れ, 無い
  after サーバー.払う is 払えた { 請求額 to 金額 }
}
`
	data := renderScoped(t, src, "サーバー", (*Model).valueTestsDoc)
	if !strings.Contains(data, "| 1 | 1-a |  | - | 50 | 無し | - | 50 |") {
		t.Errorf("クーポンの無い行に、判定に使わない項目の値がある:\n%s", data)
	}
}

// 値の分岐を通らないテストケースでも、state の値と assume で事前条件に値の条件が出る（「注文にクーポンを使っている」なら
// 「利用回数が1以上」）なら、テストデータに、その値の行を出す。
func TestPinOnlyRow(t *testing.T) {
	data := renderTestDataScope(t, loadSample(t, "coupon/spec", nil), []string{"サーバー"})
	if !strings.Contains(data, "| 1 | 1-a |  | - | - | 1 | - | - | - | - |") {
		t.Errorf("事前条件に値の条件があるテストケースの行が無い:\n%s", data)
	}
}

const rangeEndSpec = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 会員 { }
  decision 金額を判定する() {
    describe "金額が範囲に入っているかを確かめる"
    result 範囲内
    fail 金額が範囲外
  }
  entry 金額を送る command by 呼ぶ側 {
    given 会員: 会員 "送る会員"
    call 金額を判定する() {
      when result 範囲内 { result 受付完了 }
      when fail 金額が範囲外 { fail 金額が範囲外 }
    }
  }
}
usecase 金額を送る {
  from サーバー.金額を送る {
    case サーバー.金額を判定する is 範囲内 { scenario 範囲内の金額を送る }
    case サーバー.金額を判定する is 金額が範囲外 { scenario 範囲外の金額を送る }
  }
}
values 金額 {
  item 金額: int 1000..50000 by 呼ぶ側 { example 10000 }
  サーバー.金額を判定する is 金額が範囲外 when 金額 < 1000 or 金額 > 50000
  サーバー.金額を判定する is 範囲内 when 金額 >= 1000 and 金額 <= 50000
}
`

// 入れる値の範囲の端が、範囲の外を受ける分岐の条件の境目と同じとき、無効の側の値は範囲の1つ外の値の行にある。
// その行と、有効の側の境界の行を、境界値分析の1行にする。
func TestTestDesignBoundaryAtRangeEnd(t *testing.T) {
	src := rangeEndSpec
	f, perrs := syntax.Parse("a.furumospec", src)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDesign(t, m, []string{"サーバー"})
	for _, want := range []string{
		"| 金額 | 金額が1000 | 有効: 金額 | 金額が999 | 無効: 金額（金額が範囲外、1） | 1-a、2-a |",
		"| 金額 | 金額が50000 | 有効: 金額 | 金額が50001 | 無効: 金額（金額が範囲外、2） | 1-b、2-b |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}

// 入れる値の範囲を広く書き（1から100000）、範囲の外にテストしないと書いた項目。範囲の中にも、誤りで終わる値（1から999）が
// あるので、範囲の組の有効同値パーティションの期待結果は、範囲だけでは決まらない。
func TestTestDesignRangeWithInvalidInside(t *testing.T) {
	src := strings.Replace(rangeEndSpec, "item 金額: int 1000..50000 by 呼ぶ側 { example 10000 }", `item 金額: int 1..100000 by 呼ぶ側 { example 10000; untested under "x"; untested over "x" }`, 1)
	f, perrs := syntax.Parse("a.furumospec", src)
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, _ := Build([]*syntax.File{f})
	doc := renderTestDesign(t, m, []string{"サーバー"})
	for _, want := range []string{
		"| 有効: 金額 | 金額が1から100000まで | 値の範囲だけでは決まらない。ほかのテスト条件による |",
		"| 金額の下限 | 金額が1 | 有効: 金額 | 金額が0 | 無効: 金額（テスト対象外） | 2-c、- |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
