package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面のスライスから、誰も見ていないstateだけを変える、呼び出し元の無いentryを外す。
// 作る画面（注文を作る）のスライスからは外し、見る画面（注文を見る）のスライスには残す。
func TestDropUnobservedLifecycle(t *testing.T) {
	src := `actor 人
shape 中 { }
shape 外 { fail 通信できない }
system 配送 as 外 { }
system サーバー as 外 {
  entity 注文 {
    state 状況: 無い { describe "無い" } | 受付 { describe "受付" } | 発送 { describe "発送" }
  }
  entry 作る command by アプリ {
    given 注文: 注文 "注文"
    when 注文.状況 is 無い { move 注文.状況: 無い to 受付; result 作った }
    when 注文.状況 is 受付 | 発送 { result 作った }
  }
  entry 見る query by アプリ {
    given 注文: 注文 "注文"
    when 注文.状況 is 無い { result 無い }
    when 注文.状況 is 受付 { result 受付 }
    when 注文.状況 is 発送 { result 発送 }
  }
  entry 発送した command by 配送 {
    given 注文: 注文 "注文"
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 発送; result 受け付けた }
    when 注文.状況 is 無い | 発送 { result 受け付けた }
  }
}
system アプリ as 中 {
  on 起動する by 人 { go replace 作る画面 }
  screen 作る画面 {
    state 表示: 入力中 { show "入力欄" } | 送信中 { show "送信中" } | 済み { show "済み" }
    on 作るを押す by 人 {
      when 表示 is 入力中 {
        move 表示: 入力中 to 送信中
        call サーバー.作る() {
          when result 作った { move 表示: 送信中 to 済み }
          when fail 通信できない { move 表示: 送信中 to 入力中 }
        }
      }
      when 表示 is 送信中 | 済み { ignore }
    }
    on 見に行く by 人 { go push 見る画面 }
  }
  screen 見る画面 {
    state 表示: まだ { show "まだ" } | 無い { show "無い" } | 受付 { show "受付" } | 発送 { show "発送" } | 失敗 { show "失敗" }
    on 読むを押す by 人 {
      call サーバー.見る() {
        when result 無い { move 表示: まだ | 無い | 受付 | 発送 | 失敗 to 無い }
        when result 受付 { move 表示: まだ | 無い | 受付 | 発送 | 失敗 to 受付 }
        when result 発送 { move 表示: まだ | 無い | 受付 | 発送 | 失敗 to 発送 }
        when fail 通信できない { move 表示: まだ | 無い | 受付 | 発送 | 失敗 to 失敗 }
      }
    }
    on 戻る by 人 { go back }
  }
}
`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var make_, look *Slice
	sls := m.Slices()
	for i := range sls {
		all := strings.Join(sls[i].States, ",")
		switch {
		case strings.Contains(all, "アプリ.作る画面.表示"):
			make_ = &sls[i]
		case strings.Contains(all, "アプリ.見る画面.表示"):
			look = &sls[i]
		}
	}
	if make_ == nil || look == nil {
		t.Fatalf("スライスが見つからない: %+v", sls)
	}
	if strings.Contains(strings.Join(make_.Triggers, ","), "サーバー.発送した") {
		t.Errorf("作る画面のスライスに、発送したが残った: %v", make_.Triggers)
	}
	if !strings.Contains(strings.Join(look.Triggers, ","), "サーバー.発送した") {
		t.Errorf("見る画面のスライスから、発送したが外れた: %v", look.Triggers)
	}
}
