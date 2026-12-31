package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// どのレコードが集合に入るかは、トリガーの始めで決まる。始めに無いレコード（create で作るものと、
// 無いほうの [0..1] の given）について、集合に入るかを書けとは言わない。
func TestSetReadWithCreatedRecord(t *testing.T) {
	const head = `actor 利用者
shape 内部 { fail 失敗 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity クーポン { external "運営者が作る" }
  entity 利用 {
    references クーポン: クーポン [1] "使ったクーポン"
  }
  decision 回数を判定する() { result 使える; fail 超過 }
  entry 使う command by 利用者 {
    describe "クーポンを使う"
    given クーポン: クーポン "使うクーポン"
`
	const tail = `  }
}
values 回数 {
  item 上限: int 1..5 of サーバー.クーポン { describe "回数の上限"; example 3 }
  サーバー.回数を判定する is 使える when count 利用履歴 < 上限
  サーバー.回数を判定する is 超過 when count 利用履歴 >= 上限
}
usecase クーポンを使う by 利用者 {
  from サーバー.使う {
    case サーバー.回数を判定する is 使える { scenario 使う }
    case サーバー.回数を判定する is 超過 { scenario 超過する }
  }
}
`
	for _, body := range []string{
		`    given 利用履歴: 利用 [*] { クーポン is クーポン }
    call 回数を判定する() {
      when result 使える {
        create 新しい利用: 利用 "今回の利用" { クーポン = クーポン }
        result 使えた
      }
      when fail 超過 { fail 超過 }
    }
`,
		`    given 前の利用: 利用 [0..1] "前の利用"
    given 利用履歴: 利用 [*] { クーポン is クーポン }
    when 前の利用 is not null { fail 超過 }
    when 前の利用 is null {
      call 回数を判定する() {
        when result 使える {
          create 前の利用 { クーポン = クーポン }
          result 使えた
        }
        when fail 超過 { fail 超過 }
      }
    }
`,
	} {
		f, errs := syntax.Parse("a.furumospec", head+body+tail)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if msg := fmt.Sprint(d); strings.Contains(msg, "reads the set") {
				t.Errorf("%s: %s", body, msg)
			}
		}
	}
}
