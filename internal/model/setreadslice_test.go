package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合の条件（when any、when none）が読む state は、そのトリガーのスライスに入る。入らないと、レコードの値が変わる経路を
// 探索せず、その先の invariant の違反を見逃し、着くはずの値に着かないという警告が出る。
func TestSetConditionReadsJoinSlice(t *testing.T) {
	const src = `actor 利用者
shape 端末の中 { }
shape 内部 { }
system アプリ as 端末の中 {
  screen 一覧 {
    state 表示: 未表示 { show "何も表示されない" } | あり { show "注文がある" } | なし { show "注文が無い" }
    invariant 表示 is 未表示 | あり
    on 調べる by 利用者 {
      call サーバー.調べる() {
        when result あり { move 表示: 未表示 | あり | なし to あり }
        when result なし { move 表示: 未表示 | あり | なし to なし }
      }
    }
  }
}
system サーバー as 内部 {
  entity 注文 {
    external "別の端末で作られる"
    state 状況: 受付 { } | 済み { }
  }
  entry 済ませる command by 利用者 {
    given 注文: 注文 "済ませる注文"
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 済み }
    when 注文.状況 is 済み { }
    result 済ませた
  }
  entry 調べる query by アプリ {
READ
  }
}
`
	for _, c := range []struct{ name, read string }{
		{"集合の条件の state", `    given 一覧: 注文 [*] "注文の一覧"
    when any 一覧.状況 is 受付 { result あり }
    when none 一覧.状況 is 受付 { result なし }`},
		{"given の条件の state", `    given 一覧: 注文 [*] "受け付けた注文" { 状況 is 受付 }
    when any 一覧 { result あり }
    when none 一覧 { result なし }`},
	} {
		f, errs := syntax.Parse("s.furumospec", strings.Replace(src, "READ", c.read, 1))
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", c.name, errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		broken := false
		for _, d := range diags {
			broken = broken || strings.Contains(d.Msg, "this invariant does not hold")
			if strings.Contains(d.Msg, "no node has") {
				t.Errorf("%s: 着くはずの値の警告がある: %s", c.name, d.Msg)
			}
		}
		if !broken {
			t.Errorf("%s: invariantの違反が出ない: %v", c.name, diags)
		}
	}
}
