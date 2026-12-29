package model

import (
	"strings"
	"testing"
)

// 判断の結果の when に never と書いた組み合わせを、値のブロックの条件が通すかを調べる（2026-12-29）。
// 会員の種類を確かめてから送料を確かめる。優待会員のときの「送料あり」を never と書く。
const neverValuesSpec = `actor 会員
shape 遠い { fail 通信できない not applied }
system 店 as 遠い {
  entity 注文 {
    state 状況: 未払い { describe "まだ払っていない注文" } | 支払い済み { describe "払った注文" }
  }
  decision 会員の種類を確かめる() {
    describe "会員の種類を確かめる"
    result 一般会員
    result 優待会員
  }
  decision 送料を確かめる() {
    describe "送料が要るかを確かめる"
    result 送料あり
    result 送料なし
  }
  entry 支払う command by 会員 {
    describe "注文の代金を払う"
    given 注文: 注文 "払う注文"
    when 注文.状況 is 支払い済み { fail 支払い済み }
    when 注文.状況 is 未払い {
      call 会員の種類を確かめる() {
        when result 一般会員 {
          call 送料を確かめる() {
            when result 送料あり { move 注文.状況: 未払い to 支払い済み; result 送料込みで支払った }
            when result 送料なし { move 注文.状況: 未払い to 支払い済み; result 支払った }
          }
        }
        when result 優待会員 {
          call 送料を確かめる() {
            when result 送料あり { never "優待会員は送料が要らない" }
            when result 送料なし { move 注文.状況: 未払い to 支払い済み; result 支払った }
          }
        }
      }
    }
  }
}
`

const neverValuesUsecase = `usecase 代金を支払う by 会員 {
  from 店.支払う {
    case 注文.状況 is 支払い済み { scenario 支払い済みなら払えない }
    case 注文.状況 is 未払い {
      case 店.会員の種類を確かめる is 一般会員 {
        case 店.送料を確かめる is 送料あり { scenario 送料込みで払う }
        case 店.送料を確かめる is 送料なし { untested "一般会員は送料が要る" }
      }
      case 店.会員の種類を確かめる is 優待会員 { scenario 優待会員が払う }
    }
  }
}
`

func neverValuesDiags(t *testing.T, values string) string {
	t.Helper()
	return diagLines(t, neverValuesSpec+values+neverValuesUsecase)
}

// 会員の種類と送料を、別の項目で決める。優待会員で送料あり、の組み合わせを、値が通す。エラーにする
func TestNeverReachedByValues(t *testing.T) {
	got := neverValuesDiags(t, `values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 合計 < 5000
  店.送料を確かめる is 送料なし when 合計 >= 5000
}
`)
	want := `a.furumospec:31: a combination written as never has values that reach it: "店.会員の種類を確かめる" returns 優待会員 and "店.送料を確かめる" returns 送料あり, under values "会員". write how the result is handled, or a condition in the values that rules this combination out`
	if !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 会員の種類と送料を、同じ項目で決める。優待会員で送料あり、の組み合わせは、値では起きない。何も出さない
func TestNeverNotReachedByValues(t *testing.T) {
	got := neverValuesDiags(t, `values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 購入の回数 < 10
  店.送料を確かめる is 送料なし when 購入の回数 >= 10
}
`)
	if strings.Contains(got, "written as never") || strings.Contains(got, "error") {
		t.Errorf("報告が出た:\n%s", got)
	}
}

// 値の条件を解き切れないときは、通ったことにせず、警告にする
func TestNeverValuesUndecided(t *testing.T) {
	got := neverValuesDiags(t, `values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0.. of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 点数: int 0.. of 店.注文 { describe "ためた点数"; example 3 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 1
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 1
  店.送料を確かめる is 送料あり when 購入の回数 * 購入の回数 is 2 * (点数 * 点数)
  店.送料を確かめる is 送料なし when 購入の回数 * 購入の回数 is not 2 * (点数 * 点数)
}
`)
	want := `a.furumospec:31: warning: could not decide whether values reach the combination written as never: "店.会員の種類を確かめる" returns 優待会員 and "店.送料を確かめる" returns 送料あり: "点数" has no upper end`
	if !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 値の条件を持たない結果（ほかの system の operation の結果）の never は、値の層では決まらないので、読まない
func TestNeverOnResultWithoutValues(t *testing.T) {
	spec := strings.Replace(neverValuesSpec, "system 店 as 遠い {", `shape 中 { }
system 決済 as 中 {
  operation 請求する command { result 請求完了; fail 請求の拒否 }
}
system 店 as 遠い {`, 1)
	spec = strings.Replace(spec, `when result 送料なし { move 注文.状況: 未払い to 支払い済み; result 支払った }
          }
        }
      }`, `when result 送料なし {
              move 注文.状況: 未払い to 支払い済み
              call 決済.請求する() {
                when result 請求完了 { result 支払った }
                when fail 請求の拒否 { never "優待会員の請求は拒否されない" }
              }
            }
          }
        }
      }`, 1)
	got := diagLines(t, spec+`values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 購入の回数 < 10
  店.送料を確かめる is 送料なし when 購入の回数 >= 10
}
`+neverValuesUsecase)
	if strings.Count(spec, "never") != 2 {
		t.Fatalf("題材の置き換えが効いていない:\n%s", spec)
	}
	for _, line := range strings.Split(got, "\n") {
		if strings.HasPrefix(line, "a.furumospec:") && !strings.Contains(line, ": warning: ") {
			t.Fatalf("題材にエラーがある:\n%s", got)
		}
	}
	if strings.Contains(got, "written as never") {
		t.Errorf("値の条件を持たない結果の never を報告した:\n%s", got)
	}
}
