package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"

	"github.com/kr9ly/furumo/internal/view"
)

// given の名前を前に付けた項目（「統合先.会員番号」）は、レコードごとの値として読む。テストデータは、レコードごとの列と期待値の列になる。
// after の右側は、呼び出しの前の値（2つの会員の番号を入れ替える）。
func TestQualifiedItemColumns(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, mergeSpec), []string{"会員サーバー"})
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 「統合先の会員」の会員番号 | 「統合元の会員」の会員番号 | 期待値: 「統合先の会員」の会員番号 | 期待値: 「統合元の会員」の会員番号 |",
		"| 4 | 4-b | 期待値の「統合先の会員」の会員番号が1。「統合元の会員」が「統合先の会員」とは別のレコード | 1001 | 1 | 1 | 1001 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// given の名前を前に付けられるのは、データソースが entity の項目だけ。
func TestQualifiedItemNotEntity(t *testing.T) {
	src := strings.Replace(mergeSpec, "    統合元.会員番号 to 統合先.会員番号\n", "    統合元.会員番号 to 統合先.今日\n", 1)
	src = strings.Replace(src, "  item 会員番号:", "  item 今日: date of environment { describe \"統合した日\"; example 2027-01-15 }\n  item 会員番号:", 1)
	var got []string
	for _, d := range build(t, src) {
		got = append(got, d.Msg)
	}
	want := `"統合先" is written before item "今日". a given name is written only before an item of an entity (of system.entity)`
	if len(got) != 1 || got[0] != want {
		t.Errorf("got %q", got)
	}
}

// 同じ entity の given が2つある経路で、after に given の名前を付けない項目を書いたら、エラー。
// 経路の given に無い名前を付けた項目も、エラー。
func TestQualifiedItemOnPath(t *testing.T) {
	diags := func(src string) []string {
		var out []string
		for _, d := range build(t, src) {
			out = append(out, d.Msg)
		}
		return out
	}
	noName := strings.Replace(mergeSpec, "    統合元.会員番号 to 統合先.会員番号\n", "    会員番号 to 統合先.会員番号\n", 1)
	want := `after "会員サーバー.統合する" is "統合完了" is reached on a path where "会員" has two givens ("統合元", "統合先"), so the values cannot tell which one "会員番号" belongs to. write the given name before the item, as "統合元.会員番号"`
	if got := diags(noName); len(got) != 1 || got[0] != want {
		t.Errorf("名前の無い項目: %q", got)
	}
	other := strings.Replace(mergeSpec, "    統合元.会員番号 to 統合先.会員番号\n", "    統合元.会員番号 to 移行先.会員番号\n", 1)
	want = `after "会員サーバー.統合する" is "統合完了" is reached on a path where "移行先" is not a given of "会員". "移行先.会員番号" reads it. the givens of "会員" are "統合元", "統合先"`
	if got := diags(other); len(got) != 1 || got[0] != want {
		t.Errorf("経路に無い名前: %q", got)
	}
}

const mergeSpec = `
actor 管理者
actor 店の端末
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"

  entity 会員 { external "この題材の操作では作らない"
    state 状態: 確定 { describe "確定した会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合元は、統合したあとは使わない" }
              | 退会済み { describe "退会済みの会員"; @note "退会したあとは使わない" }
  }

  entry 統合する command by 管理者 {
    describe "同じ人の2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み | 退会済み { fail 統合元が確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み | 退会済み { fail 統合先が確定でない }
        when 統合先.状態 is 確定 {
          move 統合元.状態: 確定 to 統合済み
          result 統合完了
        }
      }
    }
  }

  entry 会員の一覧を取得する query by 店の端末 {
    describe "確定の会員の一覧を返す"
    result 一覧取得完了
  }
}

values 会員番号 {
  describe "会員証に書いてある番号"
  item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員の番号"; example 1001 }
  after 会員サーバー.統合する is 統合完了 {
    統合先.会員番号 to 統合元.会員番号
    統合元.会員番号 to 統合先.会員番号
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み | 退会済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み | 退会済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 { scenario 会員を統合する }
      }
    }
  }
}

usecase 会員の一覧を取得する by 店の端末 {
  from 会員サーバー.会員の一覧を取得する
  scenario 一覧を取得する { setup 会員を統合する }
}
`

// assume は、given の名前を付けた項目にも当たる（会員番号が1000以上なら、どちらの会員の番号も1にならない）。
func TestQualifiedItemAssume(t *testing.T) {
	src := strings.Replace(mergeSpec, "  after 会員サーバー.統合する", "  assume 会員番号 >= 1000\n  after 会員サーバー.統合する", 1)
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	if !strings.Contains(doc, "| 4 | 4-b | 期待値の「統合先の会員」の会員番号が99999999。「統合元の会員」が「統合先の会員」とは別のレコード | 1001 | 99999999 | 99999999 | 1001 |") {
		t.Errorf("assume が当たっていない:\n%s", doc)
	}
	if strings.Contains(doc, "会員番号が1。") {
		t.Errorf("1 の行がある:\n%s", doc)
	}
}

// 同じ entity の given が1つのトリガーでは、given の名前を付けた項目と付けない項目は、同じレコードの値（列は1つ）。
func TestQualifiedItemSingleGiven(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, renumberSpec), []string{"会員サーバー"})
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | 会員番号 | 期待値: 会員番号 |",
		"| 2 | 2-a | 会員番号が9999 | 9999 | 19999 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const renumberSpec = `
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"; @note "値のデータソース" }
  decision 番号を確かめる() {
    describe "番号が新しい形かを確かめる"
    result 新しい
    result 古い
  }
  entry 番号を振り直す command by 管理者 {
    describe "会員の番号を振り直す"
    given 会員: 会員 "振り直す会員"
    call 番号を確かめる() {
      when result 新しい { result 振り直さない }
      when result 古い { result 振り直した }
    }
  }
}

values 会員番号 {
  item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員の番号"; example 1001 }
  会員サーバー.番号を確かめる is 新しい when 会員.会員番号 >= 10000
  会員サーバー.番号を確かめる is 古い when 会員.会員番号 < 10000
  after 会員サーバー.番号を振り直す is 振り直した {
    会員番号 to 会員番号 + 10000
  }
}

usecase 番号を振り直す by 管理者 {
  from 会員サーバー.番号を振り直す {
    case 会員サーバー.番号を確かめる is 新しい { scenario 新しい番号は振り直さない }
    case 会員サーバー.番号を確かめる is 古い { scenario 古い番号を振り直す }
  }
}
`

// ある名前が、同じ entity の given が2つのトリガー（統合する）にも、1つのトリガー（ポイントを使う）にも出るとき、1つの
// トリガーの節では、名前を付けた項目と付けない項目を1つの列にまとめる（ポイントが100なら、使ったあとのポイントは0）。
func TestQualifiedItemEqualOnSingleGiven(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, pointSpec), []string{"会員サーバー"})
	for _, want := range []string{
		"| 番号 | ID | テスト条件 | ポイント | 期待値: ポイント |",
		"| 1 | 1-a | ポイントが100 | 100 | 0 |",
		"| 2 | 2-a | 期待値の「統合元の会員」のポイントが0。「統合元の会員」が「統合先の会員」とは別のレコード | 500 | 500 | 1000 | 0 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const pointSpec = `
actor 管理者
actor 会員
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"; @note "値のデータソース" }
  decision ポイントが足りるかを確かめる() {
    describe "使うポイントが残りより多くないかを確かめる"
    result 足りる
    result 足りない
  }
  entry 統合する command by 管理者 {
    describe "同じ人の2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 { result 統合完了 }
  }
  entry ポイントを使う command by 会員 {
    describe "統合先の会員のポイントを使う"
    given 統合先: 会員 "ポイントを使う会員"
    call ポイントが足りるかを確かめる() {
      when result 足りる { result 使用完了 }
      when result 足りない { fail ポイント不足 }
    }
  }
}

values ポイント {
  item ポイント: int 0.. of 会員サーバー.会員 { describe "会員のポイントの残り"; example 500 }
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
  }
  会員サーバー.ポイントが足りるかを確かめる is 足りる when ポイント >= 100
  会員サーバー.ポイントが足りるかを確かめる is 足りない when ポイント < 100
  after 会員サーバー.ポイントを使う is 使用完了 {
    統合先.ポイント to 統合先.ポイント - 100
  }
}

usecase 統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 { scenario 会員を統合する }
  }
}

usecase ポイントを使う by 会員 {
  from 会員サーバー.ポイントを使う {
    case 会員サーバー.ポイントが足りるかを確かめる is 足りる { scenario ポイントを使う }
    case 会員サーバー.ポイントが足りるかを確かめる is 足りない { scenario ポイントが足りない }
  }
}
`

// 一覧に given の名前を付けると、レコードごとの一覧になる（count、sum、any、all で読める）。given が1つのトリガーでは、
// 名前を付けた一覧と付けない一覧を1つの列にまとめ、条件の文も項目の名前で書く。
func TestQualifiedMany(t *testing.T) {
	src := strings.Replace(orderSpec, "    item 数量: int 1..99 { describe \"明細の数量\"; example 2 }\n", "    item 数量: int 1..99 { describe \"明細の数量\"; example 2 }\n    item 品名: text 1..20 { describe \"商品の名前\"; example \"りんご\" }\n", 1)
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"注文サーバー"})
	for _, want := range []string{
		`| 2 | 2-a | 「統合先の注文」の明細の件数に「統合元の注文」の明細の件数を足した数が3。「統合先の注文」の明細が1件。「統合元の注文」が「統合先の注文」とは別のレコード | (2, "りんご") | (2, "りんご") (2, "りんご") |`,
		"| 番号 | ID | テスト条件 | 明細（数量, 品名） |",
		`| 2 | 2-a | 明細が2件。明細に、数量が51の明細が1件以上ある | (51, "りんご") (2, "りんご") |`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

const orderSpec = `
actor 店員
shape ネットワーク越し { fail 届かない not applied }

system 注文サーバー as ネットワーク越し {
  describe "注文を管理するサーバー"
  entity 注文 { external "この題材の操作では作らない"; @note "値のデータソース" }
  decision 統合できるかを確かめる() {
    describe "2つの注文を統合できるかを確かめる"
    result 統合できる
    result 明細が多すぎる
    result 数量が多すぎる
  }
  decision 明細を足せるかを確かめる() {
    describe "明細を1つ足せるかを確かめる"
    result 足せる
    result 足せない
  }
  decision 大口かを確かめる() {
    describe "数量の多い明細があるかを確かめる"
    result 大口
    result 小口
  }
  entry 明細を足す command by 店員 {
    describe "統合先の注文に明細を足す"
    given 統合先: 注文 "明細を足す注文"
    call 明細を足せるかを確かめる() {
      when result 足せない { fail 明細の上限超え }
      when result 足せる {
        call 大口かを確かめる() {
          when result 大口 { result 大口の追加完了 }
          when result 小口 { result 追加完了 }
        }
      }
    }
  }
  entry 注文を統合する command by 店員 {
    describe "同じ客の2つの注文を統合する"
    given 統合元: 注文 "統合元の注文"
    given 統合先: 注文 "統合先の注文"
    when 統合元 is 統合先 { fail 同じ注文 }
    when 統合元 is not 統合先 {
      call 統合できるかを確かめる() {
        when result 統合できる { result 統合完了 }
        when result 明細が多すぎる { fail 明細の上限超え }
        when result 数量が多すぎる { fail 数量の上限超え }
      }
    }
  }
}

values 明細 {
  item 明細: many 1..3 of 注文サーバー.注文 {
    describe "注文の明細"
    item 数量: int 1..99 { describe "明細の数量"; example 2 }
    example count 1
  }
  注文サーバー.統合できるかを確かめる is 統合できる when count 統合先.明細 + count 統合元.明細 <= 3 and sum 統合先.明細.数量 + sum 統合元.明細.数量 <= 99
  注文サーバー.統合できるかを確かめる is 明細が多すぎる when count 統合先.明細 + count 統合元.明細 > 3
  注文サーバー.統合できるかを確かめる is 数量が多すぎる when count 統合先.明細 + count 統合元.明細 <= 3 and sum 統合先.明細.数量 + sum 統合元.明細.数量 > 99
  注文サーバー.明細を足せるかを確かめる is 足せる when count 明細 < 3
  注文サーバー.明細を足せるかを確かめる is 足せない when count 明細 >= 3
  注文サーバー.大口かを確かめる is 大口 when any 統合先.明細.数量 > 50
  注文サーバー.大口かを確かめる is 小口 when all 統合先.明細.数量 <= 50
}

usecase 明細を足す by 店員 {
  from 注文サーバー.明細を足す {
    case 注文サーバー.明細を足せるかを確かめる is 足せない { scenario 明細が多いと足せない }
    case 注文サーバー.明細を足せるかを確かめる is 足せる {
      case 注文サーバー.大口かを確かめる is 大口 { scenario 大口の明細を足す }
      case 注文サーバー.大口かを確かめる is 小口 { scenario 小口の明細を足す }
    }
  }
}

usecase 注文を統合する by 店員 {
  from 注文サーバー.注文を統合する {
    case 統合元 is 統合先 { scenario 同じ注文は統合できない }
    case 統合元 is not 統合先 {
      case 注文サーバー.統合できるかを確かめる is 統合できる { scenario 注文を統合する }
      case 注文サーバー.統合できるかを確かめる is 明細が多すぎる { scenario 明細が多すぎると統合できない }
      case 注文サーバー.統合できるかを確かめる is 数量が多すぎる { scenario 数量が多すぎると統合できない }
    }
  }
}
`

// 別の操作どうしの given の説明が同じで、1つの節が両方の操作を呼ぶと、「「説明」の項目の名前」が重なる。
// どの given の値か読めなくなるので、列の見出しは書いた名前のままにする。
func TestQualifiedItemSameGivenText(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, twoOpsSpec), []string{"会員サーバー"})
	want := "| 番号 | ID | テスト条件 | 統合先.ポイント | 統合元.ポイント | 移動先.ポイント | 移動元.ポイント |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

const twoOpsSpec = `
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 会員アプリ as ネットワーク越し {
  screen ホーム {
    on 整理を押す by 管理者 {
      call 会員サーバー.統合する() {
        when result 統合完了 {
          call 会員サーバー.ポイントを移す() {
            when result 移し終えた { }
            when fail 同じ会員 { }
            when fail 届かない { }
          }
        }
        when fail 同じ会員 { }
        when fail 届かない { }
      }
    }
  }
}

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"; @note "値のデータソース" }
  entry 統合する command by 会員アプリ {
    describe "2つの会員を統合する"
    given 統合元: 会員 "元の会員"
    given 統合先: 会員 "先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 { result 統合完了 }
  }
  entry ポイントを移す command by 会員アプリ {
    describe "ポイントを別の会員に移す"
    given 移動元: 会員 "元の会員"
    given 移動先: 会員 "先の会員"
    when 移動元 is 移動先 { fail 同じ会員 }
    when 移動元 is not 移動先 { result 移し終えた }
  }
}

values ポイント {
  item ポイント: int 0.. of 会員サーバー.会員 { describe "会員のポイントの残り"; example 500 }
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
  }
  after 会員サーバー.ポイントを移す is 移し終えた {
    移動先.ポイント to 移動先.ポイント + 移動元.ポイント
    移動元.ポイント to 0
  }
}

usecase 会員を整理する by 管理者 {
  from 会員アプリ.ホーム.整理を押す {
    case 会員サーバー.統合する is 統合完了 {
      case 会員サーバー.ポイントを移す is 移し終えた { scenario 会員を整理する }
    }
  }
}
`

// 同じ節に並ばない操作どうしの given の説明が同じでも、節の中では重ならないので、説明の名前のままにする
func TestQualifiedItemSameGivenTextInSeparateSections(t *testing.T) {
	a := strings.Index(twoOpsSpec, "system 会員アプリ")
	b := strings.Index(twoOpsSpec, "system 会員サーバー")
	c := strings.Index(twoOpsSpec, "usecase ")
	src := twoOpsSpec[:a] + strings.ReplaceAll(twoOpsSpec[b:c], "by 会員アプリ", "by 管理者") + `
usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 { scenario 会員を統合する }
  }
}
usecase ポイントを移す by 管理者 {
  from 会員サーバー.ポイントを移す {
    case 移動元 is 移動先 { scenario 同じ会員には移せない }
    case 移動元 is not 移動先 { scenario ポイントを移す }
  }
}
`
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	want := "| 番号 | ID | テスト条件 | 「先の会員」のポイント | 「元の会員」のポイント |"
	if got := strings.Count(doc, want); got != 2 {
		t.Errorf("%q が2つの節に無い（%d）:\n%s", want, got, doc)
	}
}

// given が1つの節では、テスト設計仕様書も、名前を付けた項目と付けない項目を同じデータ項目にする
func TestQualifiedItemDesignOnSingleGiven(t *testing.T) {
	doc := renderTestDesign(t, loadRefundWith(t, orderSpec), []string{"注文サーバー"})
	want := "| 明細の数量 | 明細に、数量が51の明細が1件以上ある |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// 例の値の検査は、given の名前を付けた項目には当てない（2つの given の値が違うと assume に書ける）
func TestQualifiedItemExampleNotChecked(t *testing.T) {
	src := strings.Replace(mergeSpec, "  after 会員サーバー.統合する", "  assume 統合先.会員番号 is not 統合元.会員番号\n  after 会員サーバー.統合する", 1)
	loadRefundWith(t, src)
}

// 別のレコードの値を書く事後条件は、「前の」を付けて、呼び出しの前の値だと分かるようにする。
func TestAfterTextPriorValue(t *testing.T) {
	m := loadRefundWith(t, mergeSpec)
	if err := m.SetScope([]string{"会員サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"「統合先の会員」の会員番号が、「統合元の会員」の前の会員番号になる",
		"「統合元の会員」の会員番号が、「統合先の会員」の前の会員番号になる",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

// setup で new にして別のレコードにした会員には、前の手順の値をつながない。同じレコードなら、つなぐ。
const newRecordSpec = `actor 管理者
shape ネットワーク越し { fail 届かない not applied }
system S as ネットワーク越し {
  describe "サーバー"
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 確定 { describe "確定の会員" } | 退会済み { describe "退会した会員"; @note "使わない" }
  }
  decision 上限() {
    describe "ポイントが上限を超えるか"
    result 内
    result 超え
  }
  entry 付与する command by 管理者 {
    describe "会員にポイントを付ける"
    given 会員: 会員 "特典を付ける会員"
    when 会員.状態 is 退会済み { fail 確定でない }
    when 会員.状態 is 確定 { result 付与完了 }
  }
  entry 使う command by 管理者 {
    describe "ポイントを使う"
    given 会員: 会員 "ポイントを使う会員"
    when 会員.状態 is 退会済み { fail 確定でない }
    when 会員.状態 is 確定 {
      call 上限() {
        when result 内 { result 使えた }
        when result 超え { fail 超えた }
      }
    }
  }
}
values ポイント {
  item ポイント: int 0..1000 of S.会員 { describe "会員のポイント"; example 500 }
  after S.付与する is 付与完了 { 会員.ポイント to 100 }
  S.上限 is 内 when ポイント <= 300
  S.上限 is 超え when not (ポイント <= 300)
}
usecase 付与する by 管理者 {
  from S.付与する {
    case 会員.状態 is 退会済み { scenario 退会した会員には付けない }
    case 会員.状態 is 確定 { scenario 付与する }
  }
}
usecase 使う by 管理者 {
  from S.使う {
    case 会員.状態 is 退会済み { scenario 退会した会員は使えない }
    case 会員.状態 is 確定 {
      case S.上限 is 内 { scenario 使う { setup 付与する; new 会員 } }
      case S.上限 is 超え { scenario 超える { setup 付与する; new 会員 } }
    }
  }
}
`

func TestSetupNewRecordValuesNotChained(t *testing.T) {
	note := "ポイントは、手順で使う会員が1件ではないので、前の手順の値とつないでいない"
	doc := renderTestDataScope(t, loadRefundWith(t, newRecordSpec), []string{"S"})
	if !strings.Contains(doc, note) || strings.Contains(doc, "実行不可能") {
		t.Errorf("別のレコードの値をつないでいる:\n%s", doc)
	}
	doc = renderTestDataScope(t, loadRefundWith(t, strings.ReplaceAll(newRecordSpec, "; new 会員 }", " }")), []string{"S"})
	if strings.Contains(doc, note) || !strings.Contains(doc, "実行不可能") {
		t.Errorf("同じレコードの値をつないでいない:\n%s", doc)
	}
}

// setup で結んだレコードの値は、別の名前（会員と統合元）で読んでもつながる。
const boundRecordSpec = `actor 管理者
actor 店の端末
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"

  entity 会員 { external "この題材の操作では作らない"
    state 状態: 確定 { describe "使える会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合元は、統合したあとは使わない" }
              | 退会済み { describe "退会した会員"; @note "退会したあとは使わない" }
    references 統合先: 会員 [0..1] "統合先の会員"
    references 統合元: 会員 [*] inverse 統合先 "統合元の会員"
  }

  decision 合算() {
    describe "合算したポイントが上限を超えるか"
    result 上限内
    result 上限超え
  }

  entry 入会特典を付ける command by 管理者 {
    describe "会員に入会特典のポイントを付ける"
    given 会員: 会員 "特典を付ける会員"
    when 会員.状態 is 統合済み | 退会済み { fail 確定でない }
    when 会員.状態 is 確定 { result 付与完了 }
  }

  entry 統合する command by 管理者 {
    describe "同じ人の2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み | 退会済み { fail 統合元が確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み | 退会済み { fail 統合先が確定でない }
        when 統合先.状態 is 確定 {
          call 合算() {
            when result 上限内 {
              move 統合元.状態: 確定 to 統合済み
              move 統合元.統合先: null to 統合先
              result 統合完了
            }
            when result 上限超え { fail ポイントが上限を超える }
          }
        }
      }
    }
  }

  entry 会員の一覧を取得する query by 店の端末 {
    describe "確定の会員の一覧を返す"
    result 一覧取得完了
  }
}

values ポイント {
  describe "会員の番号とポイント"
  item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員番号"; example 1001; unique }
  item ポイント: int 0..100000 of 会員サーバー.会員 { describe "会員のポイント"; example 500 }
  会員サーバー.合算 is 上限内 when 統合元.ポイント + 統合先.ポイント <= 100000
  会員サーバー.合算 is 上限超え when not (統合元.ポイント + 統合先.ポイント <= 100000)
  after 会員サーバー.入会特典を付ける is 付与完了 {
    会員.ポイント to 100
  }
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
  }
}

usecase 入会特典を付ける by 管理者 {
  from 会員サーバー.入会特典を付ける {
    case 会員.状態 is 統合済み | 退会済み { scenario 確定でない会員には付けない }
    case 会員.状態 is 確定 { scenario 特典を付ける }
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み | 退会済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み | 退会済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 {
          case 会員サーバー.合算 is 上限内 { scenario 会員を統合する {
            setup 特典を付ける as 付与
            given 統合元 is 付与.会員
            new 統合先
          } }
          case 会員サーバー.合算 is 上限超え { scenario ポイントが上限を超えると統合できない }
        }
      }
    }
  }
}

usecase 会員の一覧を取得する by 店の端末 {
  from 会員サーバー.会員の一覧を取得する
  scenario 一覧を取得する { setup 会員を統合する }
}
`

func TestSetupBoundRecordValuesChained(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, boundRecordSpec), []string{"会員サーバー"})
	for _, want := range []string{
		"手順1のあと: 「統合元の会員」のポイント",
		"| 99900 | 100 | 0 | 100000 |",
		"| 500 | 0 | 600 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "つないでいない") || strings.Contains(doc, "統合元.ポイント") {
		t.Errorf("つながっていないか、識別子が出ている:\n%s", doc)
	}
}

// boundRecordSpec の values のブロックを block に差し替えた furumospec のテストデータ。
func boundRecordData(t *testing.T, block string, edits ...string) string {
	t.Helper()
	i := strings.Index(boundRecordSpec, "values ポイント {")
	j := strings.Index(boundRecordSpec, "usecase 入会特典を付ける")
	src := boundRecordSpec[:i] + "values ポイント {\n" + block + "\n}\n\n" + boundRecordSpec[j:]
	// 状態を作らない setup の後続のユースケースは、after を書かないと検査のエラーになるので、外す
	src = strings.NewReplacer(edits...).Replace(src[:strings.Index(src, "usecase 会員の一覧を取得する")])
	return renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
}

// 前の手順が書いた列挙の値と、番号が一意の項目の値を、同じレコードを指すあとの手順の given につなぐ。
func TestSetupBoundRecordEnumAndUniqueChained(t *testing.T) {
	cases := []struct{ name, block, want string }{
		{"入れる値を写す", `  item 申し込んだ種類: 一般 | 学生 by 管理者 { describe "申し込んだ種類" }
  item 種類: 一般 | 学生 of 会員サーバー.会員 { describe "会員の種類" }
  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.種類 to 申し込んだ種類 }
  会員サーバー.合算 is 上限内 when 統合元.種類 is 一般
  会員サーバー.合算 is 上限超え when 統合元.種類 is 学生`, "| 4 | 4-a | - | 一般 | 一般 |"},
		{"条件で値を決める", `  item 申し込んだ種類: 一般 | 学生 by 管理者 { describe "申し込んだ種類" }
  item 種類: 一般 | 学生 of 会員サーバー.会員 { describe "会員の種類" }
  after 会員サーバー.入会特典を付ける is 付与完了 {
    会員.種類 is 学生 when 申し込んだ種類 is 学生
    会員.種類 is 一般 when 申し込んだ種類 is 一般
  }
  会員サーバー.合算 is 上限内 when 統合元.種類 is 一般
  会員サーバー.合算 is 上限超え when 統合元.種類 is 学生`, "| 4 | 4-a | - | 一般 | 一般 |"},
		{"番号が一意の項目", `  item 番号: int 1..99999999 of 会員サーバー.会員 { describe "会員番号"; example 1001; unique }
  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.番号 to 7 }
  会員サーバー.合算 is 上限内 when 統合元.番号 <= 統合先.番号
  会員サーバー.合算 is 上限超え when 統合元.番号 > 統合先.番号`, "| 99999999 | 7 | 7 |"},
	}
	for _, c := range cases {
		var edits []string
		if c.name == "番号が一意の項目" {
			// 一意の項目を after で変える操作は、書く値の会員が無いことを確かめる
			edits = []string{
				"given 会員: 会員 \"特典を付ける会員\"", "given 会員: 会員 \"特典を付ける会員\"\n    given 重複: 会員 [0..1] { 番号 is 7 }",
				"when 会員.状態 is 確定 { result 付与完了 }", "when 会員.状態 is 確定 {\n      when 重複 is not null { fail 番号の重複 }\n      when 重複 is null { result 付与完了 }\n    }",
				"case 会員.状態 is 確定 { scenario 特典を付ける }", "case 会員.状態 is 確定 {\n      case 重複 is not null { scenario 番号が重なると付けない }\n      case 重複 is null { scenario 特典を付ける }\n    }",
			}
		}
		doc := boundRecordData(t, c.block, edits...)
		if !strings.Contains(doc, "手順1のあと: 「統合元の会員」の") || !strings.Contains(doc, c.want) {
			t.Errorf("%s: つながっていない:\n%s", c.name, doc)
		}
		if strings.Contains(doc, "つないでいない") || strings.Contains(doc, "つなげていない") {
			t.Errorf("%s: つながない注がある:\n%s", c.name, doc)
		}
	}
}

// 前の手順の分岐が会員の項目を読むように、入会特典に判断「確認」を足す置き換え。
var confirmMember = []string{
	"  decision 合算() {", `  decision 確認() {
    describe "会員の項目が合うか"
    result 合う
    result 合わない
  }

  decision 合算() {`,
	"    when 会員.状態 is 確定 { result 付与完了 }", `    when 会員.状態 is 確定 {
      call 確認() {
        when result 合う { result 付与完了 }
        when result 合わない { fail 合わない }
      }
    }`,
	"    case 会員.状態 is 確定 { scenario 特典を付ける }", `    case 会員.状態 is 確定 {
      case 会員サーバー.確認 is 合う { scenario 特典を付ける }
      case 会員サーバー.確認 is 合わない { scenario 合わない会員には付けない }
    }`,
}

// 前の手順の分岐が読んだ文字列の値を、あとの手順の given につなぐ。
func TestSetupBoundRecordTextChained(t *testing.T) {
	doc := boundRecordData(t, `  item 名前: text 0..20 of 会員サーバー.会員 { describe "会員の名前"; example "山田" }
  会員サーバー.確認 is 合う when 会員.名前 is "佐藤"
  会員サーバー.確認 is 合わない when not (会員.名前 is "佐藤")
  会員サーバー.合算 is 上限内 when 統合元.名前 is "佐藤"
  会員サーバー.合算 is 上限超え when not (統合元.名前 is "佐藤")`, confirmMember...)
	for _, want := range []string{"最初: 「統合元の会員」の名前", `| 4 | 4-a | - | "佐藤" |`} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
}

// 一覧はつながないので、表の下の文が、一覧であることを理由に書く。
func TestSetupBoundRecordListNotChained(t *testing.T) {
	doc := boundRecordData(t, `  item 明細: many 0..3 of 会員サーバー.会員 { describe "会員の明細"; item 金額: int 0..1000 { describe "金額"; example 100 } }
  会員サーバー.確認 is 合う when any 会員.明細.金額 >= 500
  会員サーバー.確認 is 合わない when not (any 会員.明細.金額 >= 500)
  会員サーバー.合算 is 上限内 when all 統合元.明細.金額 < 500
  会員サーバー.合算 is 上限超え when not (all 統合元.明細.金額 < 500)`, confirmMember...)
	if want := "「統合元の会員」の明細は一覧なので、前の手順の値とつないでいない"; !strings.Contains(doc, want) {
		t.Errorf("文が無い: %s\n%s", want, doc)
	}
}

// 前の手順が文字列の欄に書いた値を、あとの手順で読む。書く前にも読むときは、つながずに理由を書く。
func TestSetupWrittenTextChained(t *testing.T) {
	block := `  item 入力した名前: text by 管理者 { describe "入力した名前"; example "佐藤" }
  item 名前: text of 会員サーバー.会員 { describe "会員の名前"; example "山田" }
  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.名前 to 入力した名前 }
  会員サーバー.合算 is 上限内 when 統合元.名前 is "佐藤"
  会員サーバー.合算 is 上限超え when not (統合元.名前 is "佐藤")`
	doc := boundRecordData(t, block)
	for _, want := range []string{"手順1: 入力した名前 | 手順1のあと: 「統合元の会員」の名前", `| "佐藤" | "佐藤" |`} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
	// 定数を書く
	doc = boundRecordData(t, strings.Replace(block, "会員.名前 to 入力した名前", `会員.名前 to "佐藤"`, 1))
	if want := `| "佐藤" |`; !strings.Contains(doc, "手順1のあと: 「統合元の会員」の名前") || !strings.Contains(doc, want) {
		t.Errorf("定数がつながっていない:\n%s", doc)
	}
	doc = boundRecordData(t, block+`
  会員サーバー.確認 is 合う when 会員.名前 is "山田"
  会員サーバー.確認 is 合わない when not (会員.名前 is "山田")`, confirmMember...)
	for _, want := range []string{"名前は、手順が書き換える文字列なので、前の手順の値とつないでいない"} {
		if !strings.Contains(doc, want) {
			t.Errorf("文が無い: %s\n%s", want, doc)
		}
	}
}

// 長さの範囲がある文字列を after で書く。範囲に収まる定数と項目は書け、出ることがあればエラー。
func TestAfterWritesRangedText(t *testing.T) {
	block := `  item 入力した名前: text 0..20 by 管理者 { describe "入力した名前"; example "佐藤"; untested over "画面の欄は20文字まで" }
  item 名前: text 0..20 of 会員サーバー.会員 { describe "会員の名前"; example "山田" }
  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.名前 to 入力した名前 }
  会員サーバー.合算 is 上限内 when 統合元.名前 is "佐藤"
  会員サーバー.合算 is 上限超え when not (統合元.名前 is "佐藤")`
	for _, to := range []string{"入力した名前", `"佐藤"`} {
		doc := boundRecordData(t, strings.Replace(block, "to 入力した名前", "to "+to, 1))
		if !strings.Contains(doc, "手順1のあと: 「統合元の会員」の名前") || !strings.Contains(doc, `| "佐藤" |`) {
			t.Errorf("%s がつながっていない:\n%s", to, doc)
		}
	}
	for _, c := range []struct{ old, new, want string }{
		{"text 0..20 by", "text 0..30 by", `"名前" is written from "入力した名前", which has length 0..30, but "名前" has length 0..20`},
		{"to 入力した名前", `to "あいうえおあいうえおあいうえおあいうえおあ"`, "whose length 21 is outside 0..20"},
	} {
		src := boundRecordSpec[:strings.Index(boundRecordSpec, "values ポイント {")] + "values ポイント {\n" + strings.Replace(block, c.old, c.new, 1) + "\n}\n"
		f, errs := syntax.Parse("refund.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		found := false
		for _, d := range diags {
			found = found || strings.Contains(d.Msg, c.want)
		}
		if !found {
			t.Errorf("エラーが無い: %s\n%v", c.want, diags)
		}
	}
}

const namedRelGivenSpec = `actor 管理者

shape ネットワーク越し { }

system グループサーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効なグループ" }
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
    references 責任者: 会員 [1] "グループの責任者"
  }
  decision 定員を判定する() {
    describe "追加後の人数が定員以内かを確かめる"
    result 定員内
    fail 定員超過
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    given 責任者: 先.責任者
    when any 会員.グループ is 先 { fail 追加済み }
    when none 会員.グループ is 先 {
      when any 先.会員 is 責任者 { fail 責任者は会員 }
      when none 先.会員 is 責任者 {
        add 先 to 会員.グループ
        call 定員を判定する() {
          when result 定員内 { result 追加した }
          when fail 定員超過 { fail 定員超過 }
        }
      }
    }
  }
}

values 定員 {
  describe "グループの定員"
  item 人数の上限: int 1..5 of グループサーバー.グループ { describe "グループの定員"; example 3 }

  item ポイント: int 0..100 of グループサーバー.会員 { describe "会員のポイント"; example 10 }
  グループサーバー.定員を判定する is 定員内 when sum 先.会員.ポイント <= 責任者.ポイント
  グループサーバー.定員を判定する is 定員超過 when sum 先.会員.ポイント > 責任者.ポイント
}

usecase グループに追加する by 管理者 {
  from グループサーバー.グループに追加する {
    case any 会員.グループ is 先 { scenario 追加済みのグループには追加できない }
    case none 会員.グループ is 先 {
      case any 先.会員 is 責任者 { scenario 責任者が会員のグループには追加できない }
      case none 先.会員 is 責任者 {
        case グループサーバー.定員を判定する is 定員内 { scenario 会員をグループに追加する }
        case グループサーバー.定員を判定する is 定員超過 { scenario 定員のグループには追加できない }
      }
    }
  }
}
`

// 関係で決めて名前を書いた given の項目は、もとの given の説明と関連端の名前で書く。
func TestNamedRelGivenItemLabel(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, namedRelGivenSpec), []string{"グループサーバー"})
	if !strings.Contains(doc, "| 「追加する会員」のポイント |") || !strings.Contains(doc, "「追加先のグループ」の責任者のポイント") || strings.Contains(doc, "責任者.ポイント") {
		t.Errorf("見出しか文が、書いた名前のまま:\n%s", doc)
	}
}

const twoDescribeSpec = `
actor 管理者

shape ネットワーク越し { }

system 会員サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 確定 { describe "使える会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合した会員は、あとで使わない" }
  }
  decision 合算の可否を判定する() {
    describe "合算したポイントが上限を超えるかを確かめる"
    result 上限内
    fail 上限超え
  }
  entry 入会特典を付ける command by 管理者 {
    describe "会員に入会特典のポイントを付ける"
    given 会員: 会員 "特典を付ける会員"
    when 会員.状態 is 統合済み { fail 確定でない }
    when 会員.状態 is 確定 { result 付与完了 }
  }
  entry 移す command by 管理者 {
    describe "ポイントを別の会員に移す"
    given 統合元: 会員 "移す前の会員"
    given 統合先: 会員 "移す相手の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 { result 移した }
  }
  entry 統合する command by 管理者 {
    describe "同じ人の2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み { fail 確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み { fail 確定でない }
        when 統合先.状態 is 確定 {
          call 合算の可否を判定する() {
            when result 上限内 { move 統合元.状態: 確定 to 統合済み; result 統合完了 }
            when fail 上限超え { fail 上限超え }
          }
        }
      }
    }
  }
}

values ポイント {
  describe "会員の番号とポイント"
  item 会員番号: int 1..99999999 of 会員サーバー.会員 { describe "会員番号"; example 1001; unique }
  item ポイント: int 0..100000 of 会員サーバー.会員 { describe "会員のポイント"; example 500 }

  会員サーバー.合算の可否を判定する is 上限内 when 統合元.ポイント + 統合先.ポイント <= 100000
  会員サーバー.合算の可否を判定する is 上限超え when 統合元.ポイント + 統合先.ポイント > 100000

  after 会員サーバー.入会特典を付ける is 付与完了 { 会員.ポイント to 100 }
  after 会員サーバー.移す is 移した {
    統合先.ポイント to 統合元.ポイント
  }
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
  }
}

usecase 入会特典を付ける by 管理者 {
  from 会員サーバー.入会特典を付ける {
    case 会員.状態 is 統合済み { scenario 統合済みの会員には付けない }
    case 会員.状態 is 確定 { scenario 特典を付ける }
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 {
          case 会員サーバー.合算の可否を判定する is 上限内 { scenario 会員を統合する {
            setup 特典を付ける as 付与
            given 統合元 is 付与.会員
            new 統合先
          } }
          case 会員サーバー.合算の可否を判定する is 上限超え { scenario ポイントが上限を超えると統合できない }
        }
      }
    }
  }
}

usecase ポイントを移す by 管理者 {
  from 会員サーバー.移す {
    case 統合元 is 統合先 { scenario 同じ会員には移せない }
    case 統合元 is not 統合先 { scenario ポイントを移す }
  }
}
`

// 同じ名前の given の説明が操作で違っても、仕様書は書いた名前でなく、その操作の説明で呼ぶ。
func TestQualifiedItemDescriptionPerOperation(t *testing.T) {
	m := loadRefundWith(t, twoDescribeSpec)
	if err := m.SetScope([]string{"会員サーバー"}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"sequences", "scenario-tests", "test-design"} {
		doc := renderDoc(m, id)
		if strings.Contains(doc, "統合元.") || strings.Contains(doc, "統合先.") {
			t.Errorf("%s に書いた名前が出ている:\n%s", id, doc)
		}
		want := "「移す前の会員」"
		if id != "scenario-tests" {
			// 「ポイントを移す」は数の条件が無いので、テスト設計仕様書に節が無い
			want = "「統合元の会員」のポイント"
		}
		if !strings.Contains(doc, want) {
			t.Errorf("%s に %s が無い:\n%s", id, want, doc)
		}
	}
}

// 検査の文は、仕様書の名前でなく、furumospec に書いた名前で言う。
func TestQualifiedItemCheckUsesWrittenName(t *testing.T) {
	src := strings.Replace(twoDescribeSpec, "統合先.ポイント to 統合先.ポイント + 統合元.ポイント", "統合先.ポイント to 統合先.ポイント + 統合元.ポイント + 1", 1)
	var got []string
	for _, d := range build(t, src) {
		if !d.Note {
			got = append(got, d.Msg)
		}
	}
	if len(got) != 1 || !strings.Contains(got[0], `"統合先.ポイント" can become 100001`) || strings.Contains(got[0], "「") {
		t.Errorf("got %q", got)
	}
}

const resultTextSpec = `
actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
  }
  entry 確かめる command by 利用者 {
    describe "会員の内容を確かめる"
    given 会員: 会員 "確かめる会員"
    call 判定する() {
      when result 通る { result 完了 }
      when fail 通らない { fail 通らない }
    }
  }
  decision 判定する() {
    describe "通るかを確かめる"
    result 通る
    fail 通らない
  }
}
values 判定 {
  item 名前: text of サーバー.会員 { describe "会員の名前"; example "佐藤" }
  item 案内の文: text of サーバー.確かめる { describe "案内の文"; example "完了しました" }
  サーバー.判定する is 通る when 名前 is "佐藤"
  サーバー.判定する is 通らない when not (名前 is "佐藤")
  after サーバー.確かめる is 完了 { 案内の文 is "ようこそ" when 名前 is "佐藤"; 案内の文 is "またどうぞ" when not (名前 is "佐藤") }
}
usecase 確かめる by 利用者 {
  from サーバー.確かめる {
    case サーバー.判定する is 通る { scenario 通る }
    case サーバー.判定する is 通らない { scenario 通らない }
  }
}
`

// 文字列の結果に付く値も、テストデータに期待値の列を出す。定数と、別の項目の値（行が読まなければ例の値を足す）。
func TestAfterTextExpectedColumn(t *testing.T) {
	other := strings.Replace(resultTextSpec, `案内の文 is "ようこそ" when 名前 is "佐藤"; 案内の文 is "またどうぞ" when not (名前 is "佐藤") }`, "案内の文 to 別名 }", 1)
	other = strings.Replace(other, "  item 案内の文:", "  item 別名: text of サーバー.会員 { describe \"会員の別名\"; example \"さとう\" }\n  item 案内の文:", 1)
	for src, want := range map[string]string{
		resultTextSpec: `| 1 | 1-a | - | "佐藤" | "ようこそ" |`,
		other:          `| 1 | 1-a | - | "佐藤" | "さとう" | "さとう" |`,
	} {
		if doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"サーバー"}); !strings.Contains(doc, want) {
			t.Errorf("%s が無い:\n%s", want, doc)
		}
	}
}
