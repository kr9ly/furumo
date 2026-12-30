package model

import (
	"strings"
	"testing"
)

// 2回の追加のあいだと、2回の追加のあとで、件数を読む。
const betweenSpec = `
actor 管理者
shape ネットワーク越し { }
system グループサーバー as ネットワーク越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 {
    references グループ: グループ * "会員を追加したグループ"
  }
  entity グループ {
    references 会員: 会員 * inverse グループ "グループに追加した会員"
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
		"「1件目の追加先」の追加後の「追加する会員」のグループが3件。「1件目の追加先」の追加と「2件目の追加先」の追加のあとの「追加する会員」のグループが4件 | 2件 |",
		"「1件目の追加先」の追加後の「追加する会員」のグループが4件以上 | 3件 |",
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
