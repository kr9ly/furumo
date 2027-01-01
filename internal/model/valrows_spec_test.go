package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テストデータの行のテストの題材。見本のカートの数の分岐点と同じ形を、値のブロックを通す usecase だけで書いたもの。
// 見本の全部を読むと、モデルを作るのに数秒かかる（手順の探索とE2Eテストの手順の導出）。
const rowsShop = `actor 購入者
shape 中 { }
system データベース as 中 {
  operation カートの上限を確かめる query { result まだ入る; fail 上限に達している }
  operation 在庫と数を比べる query { result 足りる; fail 在庫が足りない }
  operation カートの数を確かめる query { result 変えられる; fail 在庫が足りない; fail カートに無い }
}
system サーバー as 中 {
  entity 商品 { external "この題材の操作では作らない"
    state 販売: 販売中 { state 在庫: 有る { external "増える" } | 無い { external "減る" } } | 終了 { external "終える" }
  }
  entity カート { external "この題材の操作では作らない"; state 中身: 空 { external "外される" } | 有る { external "入る" } }
  entry 入れる command by 購入者 {
    given 商品: 商品 "入れる商品"
    given カート: カート "会員のカート"
    when 商品.販売 is 終了 { fail 販売を終えた }
    when 商品.販売 is 販売中 {
      when 商品.在庫 is 無い { fail 在庫が足りない }
      when 商品.在庫 is 有る {
        call データベース.カートの上限を確かめる() {
          when result まだ入る { }
          when fail 上限に達している { fail 上限に達している }
        }
        call データベース.在庫と数を比べる() {
          when result 足りる { }
          when fail 在庫が足りない { fail 在庫が足りない }
        }
        move カート.中身: 空 | 有る to 有る
        result 入れた
      }
    }
  }
  entry 変える command by 購入者 {
    given カート: カート "会員のカート"
    when カート.中身 is 空 { fail カートに無い }
    when カート.中身 is 有る {
      call データベース.カートの数を確かめる() {
        when result 変えられる { }
        when fail 在庫が足りない { fail 在庫が足りない }
        when fail カートに無い { fail カートに無い }
      }
      result 変えた
    }
  }
}
usecase 入れる {
  from サーバー.入れる
  case 商品.販売 is 終了 { scenario 販売を終えた }
  case 商品.販売 is 販売中 {
    case 商品.在庫 is 無い { scenario 在庫が無い }
    case 商品.在庫 is 有る {
      case データベース.カートの上限を確かめる is 上限に達している { scenario 上限 }
      case データベース.カートの上限を確かめる is まだ入る {
        case データベース.在庫と数を比べる is 足りる { scenario 入れる { e2e } }
        case データベース.在庫と数を比べる is 在庫が足りない { scenario 足りない }
      }
    }
  }
}
usecase 変える {
  from サーバー.変える
  case カート.中身 is 空 { scenario 空 }
  case カート.中身 is 有る {
    case データベース.カートの数を確かめる is 変えられる { scenario 変える { e2e } }
    case データベース.カートの数を確かめる is 在庫が足りない { scenario 変えられない }
    case データベース.カートの数を確かめる is カートに無い { scenario 外されていた }
  }
}
`

// 題材の値のブロック。見本の values-cart.furumospec の、カートの数のブロックを2つに分けたもの。
const rowsValues = `values カートの数 {
  bound カートの上限: int of サーバー { example 99 }
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item カートの数: int 0..カートの上限 of サーバー.カート, サーバー.商品 { example 1 }
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
  データベース.カートの上限を確かめる is まだ入る when カートの数 < カートの上限
  データベース.カートの上限を確かめる is 上限に達している when カートの数 is カートの上限
  データベース.在庫と数を比べる is 足りる when カートの数 + 1 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when カートの数 + 1 > 在庫数
}
values 数を変える {
  item 新しい数: int 1..99 by 購入者 { untested under "欄"; untested over "欄"; example 3 }
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item 明細: many 0.. of サーバー.カート { untested max "上限は要件に無い"; example count 2 }
  item 変える商品: カートに有る | カートに無い of サーバー.カート, サーバー.商品
  assume count 明細 is 0 implies 変える商品 is カートに無い
  カート.中身 is 空 when count 明細 is 0
  カート.中身 is 有る when count 明細 >= 1
  データベース.カートの数を確かめる is 変えられる when 変える商品 is カートに有る and 新しい数 <= 在庫数
  データベース.カートの数を確かめる is 在庫が足りない when 新しい数 > 在庫数
  データベース.カートの数を確かめる is カートに無い when 変える商品 is カートに無い
  priority データベース.カートの数を確かめる: カートに無い, 在庫が足りない
}
`

// 題材を読む。edit で、値のブロックの文字列を変えてから読む。
func loadRowsShop(t *testing.T, edit func(string) string) *Model {
	t.Helper()
	v := rowsValues
	if edit != nil {
		v = edit(v)
	}
	var files []*syntax.File
	for i, src := range []string{rowsShop, v} {
		f, errs := syntax.Parse(string(rune('a'+i))+".furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	var errs []string
	for _, d := range diags {
		if !d.Note {
			errs = append(errs, d.Msg)
		}
	}
	if len(errs) > 0 {
		t.Fatalf("検査のエラー: %s", strings.Join(errs, "\n"))
	}
	return m
}
