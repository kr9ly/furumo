package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// アノテーションを書ける全部のブロックに、@todo を1つずつ書く。未決事項の一覧に、全部が載ること（2026-12-29）。
// 前は、decision、scenario、値の層の宣言（values、item、bound、range、rule、after、列挙の値）の中の @todo が、黙って載らなかった。
// actor は { } を持たない。知らない種類のブロックも、中を読む（blockItems）。
const todosAllSrc = `@todo "T01 トップレベル"
actor 会員
shape 端末 { @todo "T03 shape" }
shape 通信 {
  @todo "T04 shape の fail を持つ shape"
  fail 未到達 not applied
}
system 決済 as 通信 {
  @todo "T05 system"
  fail 応答不明 { never "決済は必ず応答を返す"; @todo "T06 system の fail" }
  operation 請求する command {
    @todo "T07 operation"
    result 請求完了 { @todo "T08 operation の result" }
    fail 請求の拒否 { @todo "T09 operation の fail" }
  }
}
system サーバー as 通信 {
  entity 注文 { external "この題材の操作では作らない"
    @todo "T10 entity"
    state 状況: 未払い { describe "まだ払っていない注文"; @todo "T11 state の値" } | 支払い済み { describe "払った注文" }
    many 明細 {
      @todo "T12 many"
      state 状態: 有り | 無し
    }
  }
  decision 判定する() {
    @todo "T13 decision"
    result 有効
    fail 金額不正
  }
  process 記録する() {
    @todo "T14 process"
  }
  policy 決済の失敗 {
    @todo "T15 policy"
    when fail 未到達 { fail 未到達 }
  }
  entry 支払う command by アプリ {
    @todo "T16 entry"
    given 注文: 注文 "払う注文"
    when 注文.状況 is 支払い済み { @todo "T17 state の条件の when"; fail 支払い済み }
    when 注文.状況 is 未払い {
      call 判定する() {
        @todo "T18 call"
        when result 有効 { @todo "T19 when result" }
        when fail 金額不正 { @todo "T20 when fail"; fail 金額不正 }
      }
      tx {
        @todo "T21 tx"
        move 注文.状況: 未払い to 支払い済み
      }
      result 支払った
    }
  }
}
system アプリ as 端末 {
  leave { untested "離れたときの値は、このfurumospecでは扱わない"; @todo "T43 leave" }
  on 起動する by 会員 { @todo "T22 system の on"; go replace 画面 }
  screen 画面 {
    @todo "T23 screen"
    given 注文: サーバー.注文 "注文"
    state 表示: 初め | 済み
    do 読み込む while 表示 is 初め { @todo "T24 do"; move 表示: 初め to 済み }
    on 押す by 会員 {
      @todo "T25 screen の on"
      call サーバー.支払う(注文) {
        when result 支払った { }
        when fail 支払い済み { }
        when fail 金額不正 { }
        when fail 未到達 { }
        when cancel { @todo "T26 when cancel" }
      }
    }
  }
}
group 支払い {
  @todo "T27 group"
  usecase 代金を払う by 会員 {
    @todo "T28 usecase"
    from サーバー.支払う {
      @todo "T29 from"
      case 注文.状況 is 支払い済み {
        @todo "T30 case"
        scenario 払い済み { @todo "T31 scenario"; e2e { case 注文.状況 is 支払い済み; @todo "T44 1つ目の e2e のブロック" }; e2e { case 注文.状況 is 未払い; @todo "T45 2つ目の e2e のブロック" } }
      }
      case 注文.状況 is 未払い {
        scenario 払う { @todo "T32 scenario の中の e2e の外"; e2e { @todo "T33 e2e" } }
      }
    }
  }
}
item 合計: int 0..1000 by 会員 { example 10; @todo "T34 トップレベルの item" }
bound 上限: int of サーバー.注文 { example 3; @todo "T35 bound" }
values 判定 {
  @todo "T36 values"
  item 金額: int 0..100 by 会員 { example 1; @todo "T37 item" }
  item 種類: 一般 { @todo "T38 列挙の値" } | 優待 of environment { @todo "T39 列挙の item" }
  range 平日: 1..5 { @todo "T40 range" }
  rule 正しい(v: int) { v >= 1; example 1; example not 0; @todo "T41 rule" }
  サーバー.判定する is 有効 when 金額 >= 1
  サーバー.判定する is 金額不正 when 金額 < 1
  after サーバー.支払う is 支払った { @todo "T42 after" }
}
`

func TestOpenIssuesAllBlocks(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", todosAllSrc)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	_, data, err := view.Render(m.OpenIssues(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, line := range strings.Split(todosAllSrc, "\n") {
		i := strings.Index(line, "@todo \"")
		if i < 0 {
			continue
		}
		text := line[i+len("@todo \""):]
		text = text[:strings.Index(text, "\"")]
		if !strings.Contains(doc, "| "+text+" |") {
			t.Errorf("@todo %q が、未決事項の一覧に無い", text)
		}
	}
	// 新しく読むブロックの箇所の書き方
	for _, want := range []string{
		"| T13 decision | 判定する |",
		"| T31 scenario | 「注文.状況」が「支払い済み」の場合<br>シナリオ「払い済み」 |",
		"| T34 トップレベルの item | データ項目「合計」 |",
		"| T35 bound | テストする環境で決まる値「上限」 |",
		"## 8. テスト条件「判定」",
		"| T27 group | group「支払い」 |",
		"| T33 e2e | 「注文.状況」が「未払い」の場合<br>シナリオ「払う」<br>E2Eテスト |",
		"| T43 leave | 画面を離れたときの値 |",
		"| T44 1つ目の e2e のブロック | 「注文.状況」が「支払い済み」の場合<br>シナリオ「払い済み」<br>E2Eテスト（1つ目のブロック） |",
		"| T45 2つ目の e2e のブロック | 「注文.状況」が「支払い済み」の場合<br>シナリオ「払い済み」<br>E2Eテスト（2つ目のブロック） |",
		"| T37 item | データ項目「金額」 |",
		"| T38 列挙の値 | データ項目「種類」<br>値「一般」 |",
		"| T40 range | 範囲「平日」 |",
		"| T41 rule | 条件「正しい」 |",
		"| T42 after | 「サーバー.支払う」が「支払った」を返したあとの値 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// e2e の { } と leave の { } にアノテーションを書いても、drift のハッシュとシナリオテスト仕様書は変わらない。
// アノテーションだけの e2e { … } は、ブロック無しの e2e と同じに読む。
func TestAnnotationsInE2EChangeNothing(t *testing.T) {
	plain := `actor 会員
shape 通信 { fail 未到達 not applied }
system サーバー as 通信 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 未払い { describe "まだ払っていない注文" } | 支払い済み { describe "払った注文" } }
  entry 支払う command by 会員 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 支払い済み { fail 支払い済み }
    when 注文.状況 is 未払い { move 注文.状況: 未払い to 支払い済み; result 支払った }
  }
}
usecase 代金を払う by 会員 {
  from サーバー.支払う {
    case 注文.状況 is 未払い { scenario 払う { e2e } }
    case 注文.状況 is 支払い済み { scenario 払い済み { e2e { setup 払う } } }
  }
}
`
	noted := strings.Replace(plain, "scenario 払う { e2e }", `scenario 払う { e2e { @note "E2Eテストで実行すると決めた" } }`, 1)
	noted = strings.Replace(noted, "e2e { setup 払う }", `e2e { setup 払う; @todo "どの経路に絞るかを人に確認する" }`, 1)
	out := func(src string) (string, string) {
		f, errs := syntax.Parse("a.furumospec", src)
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if !d.Note {
				t.Fatalf("エラー: %v", d)
			}
		}
		var doc string
		for _, d := range m.Views() {
			if d.ID == "scenario-tests" {
				_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
				doc = string(data)
			}
		}
		var hashes []string
		f2, _ := syntax.Parse("a.furumospec", src)
		for _, it := range BuildForDrift([]*syntax.File{f2}).DriftItems() {
			hashes = append(hashes, it.Name+" "+it.Hash)
		}
		return doc, strings.Join(hashes, "\n")
	}
	d1, h1 := out(plain)
	d2, h2 := out(noted)
	if d1 != d2 {
		t.Errorf("シナリオテスト仕様書が変わった:\n%s\n----\n%s", d1, d2)
	}
	if h1 != h2 {
		t.Errorf("drift のハッシュが変わった:\n%s\n----\n%s", h1, h2)
	}
	// 中が空の e2e { } は、いままでどおりエラー
	if _, errs := syntax.Parse("a.furumospec", strings.Replace(plain, "scenario 払う { e2e }", "scenario 払う { e2e { } }", 1)); len(errs) == 0 || !strings.Contains(errs[0].Error(), "an e2e block holds setup, case, given … is …, new, and annotations") {
		t.Errorf("e2e { } がエラーにならない: %v", errs)
	}
}
