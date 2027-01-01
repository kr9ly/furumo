package model

import (
	"regexp"
	"strings"
	"testing"
)

// 関係をたどった項目と、関係をたどった先と given が同じレコードだという条件。
const relSpec = `
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 端末 { external "この題材の操作では作らない"; @note "値のデータソース" }
  entity 認証キー { external "この題材の操作では作らない"; references 端末: 端末 [1] "キーの端末" }
  decision 確かめる() {
    describe "番号を確かめる"
    result 通る
    result 通らない
  }
  entry 比べる command by 管理者 {
    describe "キーの端末と指定した端末を比べる"
    given キー: 認証キー "添えたキー"
    given 指定: 端末 "指定した端末"
    given 持ち主: キー.端末
    when キー.端末 is 指定 {
      call 確かめる() {
        when result 通る { result 同一で通った }
        when result 通らない { fail 同一で通らない }
      }
    }
    when キー.端末 is not 指定 { fail 別の端末 }
  }
}

values 番号 {
  item 番号: int 1..9 of 会員サーバー.端末 { describe "端末の番号"; example 5; unique }
  会員サーバー.確かめる is 通る when 持ち主.番号 >= 指定.番号
  会員サーバー.確かめる is 通らない when not (持ち主.番号 >= 指定.番号)
}

usecase 比べる by 管理者 {
  from 会員サーバー.比べる
  scenario 比べる
}
`

// 「キー.端末.番号」は、同じ関係で決めた given があってもなくても「（キーの説明）の端末の番号」と呼ぶ。
// 「キー.端末 is 指定」の経路では、指定した端末と同じ値になる。
func TestRelationItem(t *testing.T) {
	named := relSpec
	byPath := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	noGiven := strings.Replace(byPath, "    given 持ち主: キー.端末\n", "", 1)
	for _, c := range []struct{ src, column string }{
		{named, "「添えたキー」の端末の番号"},
		{byPath, "「添えたキー」の端末の番号"},
		{noGiven, "「添えたキー」の端末の番号"},
	} {
		doc := renderTestDataScope(t, loadRefundWith(t, c.src), []string{"会員サーバー"})
		// 同じレコードの経路の行は、2つの列が同じ値
		row := regexp.MustCompile(`\| 1-\d \| 1-\d-a \|[^|]*同じ[^|]*\| 5 \| 5 \|`)
		if !strings.Contains(doc, "| "+c.column+" |") || !row.MatchString(doc) {
			t.Errorf("%q の列か、同じ値の行が無い:\n%s", c.column, doc)
		}
	}
}

// 多重度 0..1 の関連端は、指していると決める条件の無い経路では、given が無いとたどれない。
func TestRelationItemOptional(t *testing.T) {
	src := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	src = strings.Replace(src, "    given 持ち主: キー.端末\n", "", 1)
	src = strings.Replace(src, `端末 [1] "キーの端末"`, `端末 [0..1] "キーの端末"`, 1)
	// 指していると決める条件の無い経路
	i := strings.Index(src, "    when キー.端末 is 指定 {")
	j := strings.Index(src, "values 番号 {")
	src = src[:i] + `    call 確かめる() {
      when result 通る { result 通った }
      when result 通らない { fail 通らなかった }
    }
  }
}

` + src[j:]
	var got []string
	for _, d := range build(t, src) {
		if !d.Note {
			got = append(got, d.Msg)
		}
	}
	want := `"キー.端末" cannot be followed there. "キー.端末.番号" reads it. from a given of the path, only a reference of multiplicity 1, or one of multiplicity 0..1 after a condition says that it points at a record ("is not null"), can be followed. write a given for the record, as "given 名前: キー.端末"`
	found := false
	for _, g := range got {
		found = found || strings.HasSuffix(g, want)
	}
	if !found {
		t.Errorf("got %q", got)
	}
}

// 多重度 0..1 の関連端は、指していると条件が決めた経路では、given が無くてもたどれる。
func TestRelationItemLinked(t *testing.T) {
	src := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	src = strings.Replace(src, "    given 持ち主: キー.端末\n", "", 1)
	src = strings.Replace(src, `端末 [1] "キーの端末"`, `端末 [0..1] "キーの端末"`, 1)
	i := strings.Index(src, "    when キー.端末 is 指定 {")
	j := strings.Index(src, "values 番号 {")
	src = src[:i] + `    when キー.端末 is null { fail 端末の無いキー }
    when キー.端末 is not null {
      call 確かめる() {
        when result 通る { result 通った }
        when result 通らない { fail 通らなかった }
      }
    }
  }
}

` + src[j:]
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	if !strings.Contains(doc, "| 「添えたキー」の端末の番号 | 「指定した端末」の番号 |") {
		t.Errorf("たどった値の列が無い:\n%s", doc)
	}
}

// setup の手順の値をつないだ表の列見出しも、given の名前を付けた項目を、説明で呼ぶ。
const mergeChainSpec = `actor 管理者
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
  after 会員サーバー.統合する is 統合完了 {
    統合先.ポイント to 統合先.ポイント + 統合元.ポイント
    統合元.ポイント to 0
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
          case 会員サーバー.合算 is 上限内 { scenario 会員を統合する }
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

func TestRelationItemChainHead(t *testing.T) {
	doc := renderTestDataScope(t, loadRefundWith(t, mergeChainSpec), []string{"会員サーバー"})
	want := "最初: 「統合元の会員」のポイント | 最初: 「統合先の会員」のポイント | 期待値: 「統合元の会員」のポイント | 期待値: 「統合先の会員」のポイント |"
	if !strings.Contains(doc, want) {
		t.Errorf("列見出しが無い: %s\n%s", want, doc)
	}
	if strings.Contains(doc, "統合元.ポイント") {
		t.Errorf("識別子が出ている:\n%s", doc)
	}
}
