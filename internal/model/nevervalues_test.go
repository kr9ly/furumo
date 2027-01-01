package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 判断の結果の when に never と書いた組み合わせを、値のブロックの条件が通すかを調べる（2026-12-29）。
// 会員の種類を確かめてから送料を確かめる。優待会員のときの「送料あり」を never と書く。
const neverValuesSpec = `actor 会員
shape 遠い { fail 通信できない not applied }
system 店 as 遠い {
  entity 注文 { external "この題材の操作では作らない"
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

// priority で先に決まる分岐先があるので起きない組み合わせは、報告しない（経路の式に priority の否定を足す）
func TestNeverNotReachedByPriority(t *testing.T) {
	got := neverValuesDiags(t, `values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 合計 < 5000
  店.送料を確かめる is 送料なし when 合計 >= 5000 or 購入の回数 >= 10
  priority 店.送料を確かめる: 送料なし, 送料あり
}
`)
	if strings.Contains(got, "written as never") {
		t.Errorf("priority で起きない組み合わせを報告した:\n%s", got)
	}
}

// priority で通れない scenario は、エラーにする（前は、経路の式が priority を読まず、報告しなかった）
func TestScenarioNotReachedByPriority(t *testing.T) {
	spec := strings.Replace(neverValuesSpec, `when result 送料あり { never "優待会員は送料が要らない" }`, `when result 送料あり { move 注文.状況: 未払い to 支払い済み; result 優待で送料込み }`, 1)
	uc := strings.Replace(neverValuesUsecase, `case 店.会員の種類を確かめる is 優待会員 { scenario 優待会員が払う }`, `case 店.会員の種類を確かめる is 優待会員 {
        case 店.送料を確かめる is 送料あり { scenario 優待会員が送料込みで払う }
        case 店.送料を確かめる is 送料なし { scenario 優待会員が払う }
      }`, 1)
	got := diagLines(t, spec+`values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 合計 < 5000
  店.送料を確かめる is 送料なし when 合計 >= 5000 or 購入の回数 >= 10
  priority 店.送料を確かめる: 送料なし, 送料あり
}
`+uc)
	want := `scenario "優待会員が送料込みで払う" has no values that reach it: "店.会員の種類を確かめる" returns 優待会員 and "店.送料を確かめる" returns 送料あり cannot happen together under values "会員"`
	if !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// assume で起きない組み合わせは、報告しない
func TestNeverNotReachedByAssume(t *testing.T) {
	got := neverValuesDiags(t, `values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
  assume 合計 < 5000 implies 購入の回数 < 10
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 合計 < 5000
  店.送料を確かめる is 送料なし when 合計 >= 5000
}
`)
	if strings.Contains(got, "written as never") {
		t.Errorf("assume で起きない組み合わせを報告した:\n%s", got)
	}
}

// 同じ操作の中の after が変えた値で、あとの判断の条件を読む。足すと1以上なら「一般会員」は起きない。足しても2未満がありうれば起きる
const neverAfterSpec = `actor 会員
shape 近い { }
system 店 as 近い {
  entity 注文 {
    state 状況: 未払い { describe "まだ払っていない注文" } | 支払い済み { describe "払った注文" }
  }
  decision 回数を足す() {
    describe "購入の回数を足す"
    result 足した
    fail 上限
  }
  decision 会員の種類を確かめる() {
    describe "会員の種類を確かめる"
    result 一般会員
    result 優待会員
  }
  entry 支払う command by 会員 {
    describe "注文の代金を払う"
    given 注文: 注文 "払う注文"
    when 注文.状況 is 支払い済み { fail 支払い済み }
    when 注文.状況 is 未払い {
      call 回数を足す() {
        when result 足した {
          call 会員の種類を確かめる() {
            when result 一般会員 { never "足したあとは優待会員" }
            when result 優待会員 { move 注文.状況: 未払い to 支払い済み; result 支払った }
          }
        }
        when fail 上限 { fail 回数の上限 }
      }
    }
  }
}
values 会員 {
  describe "会員の種類"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  店.回数を足す is 足した when 購入の回数 < 1000
  店.回数を足す is 上限 when 購入の回数 >= 1000
  after 店.回数を足す is 足した { 購入の回数 to 購入の回数 + 1 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 1
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 1
}
usecase 代金を支払う by 会員 {
  from 店.支払う {
    case 注文.状況 is 支払い済み { scenario 支払い済みなら払えない }
    case 注文.状況 is 未払い {
      case 店.回数を足す is 足した { scenario 払う }
      case 店.回数を足す is 上限 { scenario 上限で断る }
    }
  }
}
`

func TestNeverReadsAfter(t *testing.T) {
	if got := diagLines(t, neverAfterSpec); strings.Contains(got, "written as never") {
		t.Errorf("after で起きない組み合わせを報告した:\n%s", got)
	}
	src := strings.NewReplacer("一般会員 when 購入の回数 < 1", "一般会員 when 購入の回数 < 2", "優待会員 when 購入の回数 >= 1", "優待会員 when 購入の回数 >= 2").Replace(neverAfterSpec)
	want := `a.furumospec:25: a combination written as never has values that reach it: "店.回数を足す" returns 足した and "店.会員の種類を確かめる" returns 一般会員`
	if got := diagLines(t, src); !strings.Contains(got, want) {
		t.Errorf("%q が無い:\n%s", want, got)
	}
}

// 1つの never に経路が2本入る（注文が未払いか保留か）。保留は assume で起きず、未払いは起きる。エラーは1件。
// 未払いの経路が解けず、保留の経路が起きないときは、警告が1件
const neverTwoPathsSpec = `actor 会員
shape 遠い { fail 通信できない not applied }
system 店 as 遠い {
  entity 注文 {
    state 状況: 未払い { describe "まだ払っていない注文" } | 保留 { describe "払うのを止めている注文" } | 支払い済み { describe "払った注文" }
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
    when 注文.状況 is 未払い | 保留 {
      call 会員の種類を確かめる() {
        when result 一般会員 {
          call 送料を確かめる() {
            when result 送料あり { move 注文.状況: 未払い | 保留 to 支払い済み; result 送料込みで支払った }
            when result 送料なし { move 注文.状況: 未払い | 保留 to 支払い済み; result 支払った }
          }
        }
        when result 優待会員 {
          call 送料を確かめる() {
            when result 送料あり { never "優待会員は送料が要らない" }
            when result 送料なし { move 注文.状況: 未払い | 保留 to 支払い済み; result 支払った }
          }
        }
      }
    }
  }
}
item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
assume 店.注文.状況 is 保留 implies 合計 >= 5000
values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 合計 < 5000
  店.送料を確かめる is 送料なし when 合計 >= 5000
}
usecase 代金を支払う by 会員 {
  from 店.支払う {
    case 注文.状況 is 支払い済み { scenario 支払い済みなら払えない }
    case 注文.状況 is 未払い | 保留 {
      case 店.会員の種類を確かめる is 一般会員 {
        case 店.送料を確かめる is 送料あり { scenario 送料込みで払う }
        case 店.送料を確かめる is 送料なし { untested "一般会員は送料が要る" }
      }
      case 店.会員の種類を確かめる is 優待会員 { scenario 優待会員が払う }
    }
  }
}
`

func TestNeverTwoPaths(t *testing.T) {
	got := diagLines(t, neverTwoPathsSpec)
	if n := strings.Count(got, "written as never"); n != 1 || !strings.Contains(got, "a.furumospec:31: a combination written as never has values that reach it") {
		t.Errorf("エラーが1件でない（%d件）:\n%s", n, got)
	}
	src := strings.NewReplacer(
		"item 合計: int 0..100000 of 店.注文 { describe \"注文の合計\"; example 3000 }\nassume 店.注文.状況 is 保留 implies 合計 >= 5000",
		"item 購入の回数: int 0..1000 of 店.注文 { describe \"これまでに買った回数\"; example 3 }\nassume 店.注文.状況 is 保留 implies 購入の回数 < 10",
		"  item 購入の回数: int 0..1000 of 店.注文 { describe \"これまでに買った回数\"; example 3 }\n",
		"  item 合計: int 1.. of 店.注文 { describe \"注文の合計\"; example 3 }\n  item 点数: int 1.. of 店.注文 { describe \"ためた点数\"; example 3 }\n",
		"送料あり when 合計 < 5000", "送料あり when 合計 * 合計 is 2 * (点数 * 点数)",
		"送料なし when 合計 >= 5000", "送料なし when 合計 * 合計 is not 2 * (点数 * 点数)",
	).Replace(neverTwoPathsSpec)
	got = diagLines(t, src)
	if n := strings.Count(got, "written as never"); n != 1 || !strings.Contains(got, "a.furumospec:31: warning: could not decide whether values reach the combination written as never") {
		t.Errorf("警告が1件でない（%d件）:\n%s", n, got)
	}
}

// when fail に書いた never も、失敗の結果に値の条件があれば解く
const neverFailSpec = `actor 会員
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
    fail 送料が決まらない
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
            when fail 送料が決まらない { fail 送料が決まらない }
          }
        }
        when result 優待会員 {
          call 送料を確かめる() {
            when result 送料あり { never "優待会員は送料が要らない" }
            when fail 送料が決まらない { never "優待会員の送料は必ず決まる" }
            when result 送料なし { move 注文.状況: 未払い to 支払い済み; result 支払った }
          }
        }
      }
    }
  }
}
values 会員 {
  describe "会員の種類と送料"
  item 購入の回数: int 0..1000 of 店.注文 { describe "これまでに買った回数"; example 3 }
  item 合計: int 0..100000 of 店.注文 { describe "注文の合計"; example 3000 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 購入の回数 < 10 and 合計 <= 90000
  店.送料を確かめる is 送料なし when 購入の回数 >= 10 and 合計 <= 90000
  店.送料を確かめる is 送料が決まらない when 合計 > 90000
}
usecase 代金を支払う by 会員 {
  from 店.支払う {
    case 注文.状況 is 支払い済み { scenario 支払い済みなら払えない }
    case 注文.状況 is 未払い {
      case 店.会員の種類を確かめる is 一般会員 {
        case 店.送料を確かめる is 送料あり { scenario 送料込みで払う }
        case 店.送料を確かめる is 送料なし { untested "一般会員は送料が要る" }
        case 店.送料を確かめる is 送料が決まらない { scenario 送料が決まらない }
      }
      case 店.会員の種類を確かめる is 優待会員 { scenario 優待会員が払う }
    }
  }
}
`

func TestNeverOnFailResult(t *testing.T) {
	got := diagLines(t, neverFailSpec)
	want := `a.furumospec:34: a combination written as never has values that reach it: "店.会員の種類を確かめる" returns 優待会員 and "店.送料を確かめる" returns 送料が決まらない`
	if !strings.Contains(got, want) || strings.Count(got, "written as never") != 1 {
		t.Errorf("%q だけが出るはず:\n%s", want, got)
	}
}

// ほかの system の entry の結果に書いた never は、entry の中の呼び出しが判断だけなら、値の条件で解く
const neverEntryResultSpec = `actor 会員
shape 端末 { }
shape 遠い { }
system 店 as 遠い {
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
  entry 会員の種類を返す query by アプリ {
    describe "会員の種類を返す"
    call 会員の種類を確かめる() { when result 一般会員 { result 一般 } when result 優待会員 { result 優待 } }
  }
  entry 送料を返す query by アプリ {
    describe "送料が要るかを返す"
    call 送料を確かめる() { when result 送料あり { result 要る } when result 送料なし { result 要らない } }
  }
}
system アプリ as 端末 {
  on 起動する by 会員 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    state 表示: 未確認 { describe "まだ確かめていない"; show "確かめるボタンが表示される" } | 確認中 { describe "確かめている"; show "確かめていると表示される" } | 確認済み { describe "確かめた"; show "確かめた結果が表示される" }
    on 閉じるボタンを押す by 会員 { describe "閉じるボタンを押す"; go exit }
    on 確かめるボタンを押す by 会員 {
      describe "確かめるボタンを押す"
      when 表示 is 未確認 {
        move 表示: 未確認 to 確認中
        call 店.会員の種類を返す() {
          when result 一般 { move 表示: 確認中 to 確認済み }
          when result 優待 {
            call 店.送料を返す() {
              when result 要る { never "優待会員は送料が要らない" }
              when result 要らない { move 表示: 確認中 to 確認済み }
            }
          }
        }
      }
      when 表示 is 確認中 | 確認済み { ignore }
    }
  }
}
values 会員 {
  item 購入の回数: int 0..1000 of environment { describe "これまでの購入の回数"; example 3 }
  item 注文の合計: int 0..100000 of environment { describe "注文の合計"; example 3000 }
  店.会員の種類を確かめる is 一般会員 when 購入の回数 < 10
  店.会員の種類を確かめる is 優待会員 when 購入の回数 >= 10
  店.送料を確かめる is 送料あり when 注文の合計 < 5000
  店.送料を確かめる is 送料なし when 注文の合計 >= 5000
}
usecase 確かめる by 会員 {
  from アプリ.注文.確かめるボタンを押す {
    case 表示 is 未確認 {
      case 店.会員の種類を返す is 一般 { scenario 一般会員 }
      case 店.会員の種類を返す is 優待 { scenario 優待会員 }
    }
    case 表示 is 確認中 | 確認済み { scenario もう確かめた }
  }
}
`

func TestNeverOnEntryResult(t *testing.T) {
	want := `a combination written as never has values that reach it: "店.会員の種類を確かめる" returns 優待会員 and "店.送料を確かめる" returns 送料あり, under values "会員"`
	if got := diagLines(t, neverEntryResultSpec); !strings.Contains(got, want) || strings.Count(got, "written as never") != 1 {
		t.Errorf("%q だけが出るはず:\n%s", want, got)
	}
	// 値の条件で起きない組み合わせは、報告しない
	unreachable := strings.NewReplacer("注文の合計 < 5000", "購入の回数 < 10", "注文の合計 >= 5000", "購入の回数 >= 10").Replace(neverEntryResultSpec)
	if got := diagLines(t, unreachable); strings.Contains(got, "never") {
		t.Errorf("起きない組み合わせを報告した:\n%s", got)
	}
}

// entry の中に判断でない呼び出しがあると、結果は値の条件だけでは決まらないので、調べていないと警告する
func TestNeverOnEntryResultWithOperation(t *testing.T) {
	spec := strings.Replace(neverEntryResultSpec, "system 店 as 遠い {", `shape 中 { }
system 決済 as 中 {
  operation 請求する query { result 請求完了 }
}
system 店 as 遠い {`, 1)
	spec = strings.Replace(spec, "when result 送料あり { result 要る }", "when result 送料あり { call 決済.請求する() { when result 請求完了 { result 要る } } }", 1)
	got := diagLines(t, spec)
	want := `warning: the never on the result "要る" of "店.送料を返す" is not checked against values. the result is decided inside the entry, which calls something other than a decision`
	if !strings.Contains(got, want) || strings.Contains(got, "written as never") {
		t.Errorf("%q だけが出るはず:\n%s", want, got)
	}
}

// never の経路を一緒に解いても、scenario の経路の解と報告は変わらない（鍵の番号、解いた結果）
func TestNeverPathsKeepScenarioResults(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", neverTwoPathsSpec)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	paths := m.valuePaths()
	_, nps := m.neverValuePaths()
	if len(paths) == 0 || len(nps) == 0 {
		t.Fatalf("経路が無い: scenario %d本、never %d本", len(paths), len(nps))
	}
	a := m.vals.solvePaths(paths)
	b := m.vals.solvePaths(append(paths[:len(paths):len(paths)], nps...))
	for i := range paths {
		if a.pathRes[i] != b.pathRes[i] || a.keyRes[a.pathRes[i]].status != b.keyRes[b.pathRes[i]].status {
			t.Errorf("経路%dの解が変わった", i)
		}
	}
	msgs := func(ps *pathSolved) string {
		var out []string
		for _, d := range ps.scenarios(&vChecker{vl: m.vals, b: m.vals.all}, paths, m.seqs) {
			out = append(out, d.msg)
		}
		return strings.Join(out, "\n")
	}
	if x, y := msgs(a), msgs(b); x != y {
		t.Errorf("scenario の報告が変わった:\n%s\n---\n%s", x, y)
	}
}
