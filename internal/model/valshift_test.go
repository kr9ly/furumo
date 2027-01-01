package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 2回の追加のあいだと、2回の追加のあとで、件数を読む。
const betweenSpec = `
actor 管理者
shape ネットワーク越し { }
system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  decision 途中() {
    describe "1件目を追加したあとの件数を見る"
    result 少ない
    result 多い
  }
  decision 上限() {
    describe "所属の上限を超えたかを判定する"
    result 上限内
    result 超過
  }
  entry 二つのグループに追加する command by 管理者 {
    describe "会員を2つのグループに追加する"
    given 会員: 会員 "追加する会員"
    given 甲: グループ "1件目の追加先"
    given 乙: グループ "2件目の追加先"
    when 甲 is 乙 { fail 同じグループ }
    when 甲 is not 乙 and any 会員.グループ is 甲 { fail 追加済み }
    when 甲 is not 乙 and none 会員.グループ is 甲 and any 会員.グループ is 乙 { fail 追加済み }
    when 甲 is not 乙 and none 会員.グループ is 甲 and none 会員.グループ is 乙 {
      add 甲 to 会員.グループ
      call 途中() {
        when result 少ない {
          add 乙 to 会員.グループ
          call 上限() {
            when result 上限内 { result 追加した }
            when result 超過 { fail 上限超え }
          }
        }
        when result 多い { fail 追加できない }
      }
    }
  }
}
values 特典 {
  グループサーバー.途中 is 少ない when count 会員.グループ <= 3
  グループサーバー.途中 is 多い when count 会員.グループ > 3
  グループサーバー.上限 is 上限内 when count 会員.グループ <= 3
  グループサーバー.上限 is 超過 when count 会員.グループ > 3
}
usecase 二つのグループに追加する by 管理者 {
  from グループサーバー.二つのグループに追加する {
    case 甲 is 乙 { scenario 同じグループ }
    case 甲 is not 乙 {
      case any 会員.グループ is 甲 { scenario 甲が追加済み }
      case none 会員.グループ is 甲 {
        case any 会員.グループ is 乙 { scenario 乙が追加済み }
        case none 会員.グループ is 乙 {
          case グループサーバー.途中 is 少ない {
            case グループサーバー.上限 is 上限内 { scenario 追加する }
            case グループサーバー.上限 is 超過 { scenario 上限を超える }
          }
          case グループサーバー.途中 is 多い { scenario 追加できない }
        }
      }
    }
  }
}
`

func TestRelationCountBetweenChanges(t *testing.T) {
	doc := collDoc(t, betweenSpec)
	for _, want := range []string{
		"「1件目の追加先」の追加後の「追加する会員」のグループが3件。「1件目の追加先」の追加と「2件目の追加先」の追加のあとの「追加する会員」のグループが4件。「1件目の追加先」が「2件目の追加先」とは別のレコード | 2件 |",
		"「1件目の追加先」の追加後の「追加する会員」のグループが4件以上ある。「1件目の追加先」が「2件目の追加先」とは別のレコード | 3件 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("行が無い: %s\n%s", want, doc)
		}
	}
}

// 件数の比較が、件数の範囲の端と同じになるなら、端の件数で言う。下の端は、書いていなければ0。
func TestCountAtEnd(t *testing.T) {
	lit := func(s string) *vOperand { return &vOperand{item: -1, lit: s} }
	vl := &valueLayer{vShared: &vShared{items: []vItem{{}, {low: lit("1"), high: lit("3")}}}}
	for _, c := range []struct {
		item int32
		op   string
		n    int64
		want int64
		ok   bool
	}{
		{0, "<=", 0, 0, true},
		{0, "<", 1, 0, true},
		{0, "<=", 1, 0, false},
		{0, ">=", 3, 0, false},
		{1, "<=", 1, 1, true},
		{1, ">=", 3, 3, true},
		{1, ">", 2, 3, true},
		{1, "<=", 0, 0, false},
	} {
		got, ok := vl.countAtEnd(c.item, c.op, c.n)
		if got != c.want || ok != c.ok {
			t.Errorf("件数 %s %d（項目 %d）: %d, %v", c.op, c.n, c.item, got, ok)
		}
	}
}

// 付け替え（remove と add）の前に、any で読む。足す前の集合は言えないので、エラー。
const moveElementsSpec = `
actor 管理者
shape ネットワーク越し { }
system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 { external "この題材の操作では作らない"
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ { external "この題材の操作では作らない"
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  decision 削除前() {
    describe "削除の前に、上級の会員がいるかを判定する"
    result いる
    result いない
  }
  decision 削除後() {
    describe "削除の後に、上級の会員がいるかを判定する"
    result 残る
    result 残らない
  }
  entry グループから削除する command by 管理者 {
    describe "会員をグループから削除する"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    given 先: グループ "追加するグループ"
    when 元 is 先 { fail 同じグループ }
    when 元 is not 先 and any 会員.グループ is 先 { fail 追加済み }
    when 元 is not 先 and none 会員.グループ is 先 and none 会員.グループ is 元 { fail 追加されていない }
    when 元 is not 先 and none 会員.グループ is 先 and any 会員.グループ is 元 {
      call 削除前() {
        when result いない { fail 上級の会員がいない }
        when result いる {
          remove 元 from 会員.グループ
          add 先 to 会員.グループ
          call 削除後() {
            when result 残る { result 削除した }
            when result 残らない { result 上級の会員がいなくなった }
          }
        }
      }
    }
  }
}
values 等級 {
  item 点数: int 0..100 of グループサーバー.グループ { describe "グループの点数"; example 10 }
  グループサーバー.削除前 is いる when any 会員.グループ.点数 >= 50
  グループサーバー.削除前 is いない when not (any 会員.グループ.点数 >= 50)
  グループサーバー.削除後 is 残る when any 会員.グループ.点数 >= 50
  グループサーバー.削除後 is 残らない when not (any 会員.グループ.点数 >= 50)
}
usecase 付け替える by 管理者 {
  from グループサーバー.グループから削除する {
    case 元 is 先 { scenario 同じグループは指定できない }
    case 元 is not 先 {
      case any 会員.グループ is 先 { scenario 追加済みのグループは指定できない }
      case none 会員.グループ is 先 {
        case none 会員.グループ is 元 { scenario 追加していないグループからは削除できない }
        case any 会員.グループ is 元 {
          case グループサーバー.削除前 is いない { scenario 点数の高いグループが無い }
          case グループサーバー.削除前 is いる {
            case グループサーバー.削除後 is 残る { scenario 残る }
            case グループサーバー.削除後 is 残らない { scenario 残らない }
          }
        }
      }
    }
  }
}
`

func TestRelationElementsBeforeAdd(t *testing.T) {
	f, errs := syntax.Parse("refund.furumospec", moveElementsSpec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "with any or all before an add") {
			return
		}
	}
	t.Errorf("エラーが無い: %v", diags)
}
