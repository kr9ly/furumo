package model

import (
	"strings"
	"testing"
)

// usecaseの case が経路に無い呼び出しを聞いていると、経路ごとに同じエラーが出ていた。
const sameDiagCaseSrc = `actor 利用者
shape 遠く { fail 届かない not applied }
shape 中 { }
system サーバー as 遠く { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep {
    state 一覧: 空 { describe "未送信の一覧が空" } | 有る { describe "未送信の一覧にメッセージがある" }
  }
  on 起動する by 利用者 { go replace 主 }
  screen 主 { given 未送信: 未送信 "未送信の一覧"
    state 送信: していない { describe "送っていない"; show "主" } | 送信中 { describe "送っている"; show "送信中"; transient } | 失敗 { describe "送れなかった"; show "送れなかった" }
    do 送り直す while 未送信.一覧 is 有る and 送信 is していない {
      move 送信: していない to 送信中
      call サーバー.届ける() { when result 届いた { } when fail 届かない { move 送信: 送信中 to 失敗 } }
      move 未送信.一覧: 有る to 空
      move 送信: 送信中 to していない
    }
    on 書いて送る by 利用者 {
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } }
    on 閉じる by 利用者 { go exit }
  }
}
usecase 起動する by 利用者 { from アプリ.起動する { case サーバー.届ける is 届いた { scenario 起動すると届く } case サーバー.届ける is 届かない { scenario 起動しても届かない } } }
usecase 送る by 利用者 { from アプリ.主.書いて送る {
  case 未送信.一覧 is 有る { scenario 送れない }
  case 未送信.一覧 is 空 { case サーバー.届ける is 届いた { scenario 送る }
   case サーバー.届ける is 届かない { scenario 未送信に残る } } } }
`

// 同じ setup を3回書くと、同じエラーが3回出ていた。指した「取り消す」は、state も値も作らない（エラーになる）。
const sameDiagSetupSrc = `actor 利用者
shape 中 { }
system アプリ as 中 { }
system サーバー as 中 {
  entity 会員 { }
  decision 確かめる() { describe "予約できるかを確かめる"; result 予約できる; fail 上限に達している }
  entry 予約する command by アプリ {
    describe "本を予約する"
    given 会員: 会員 "予約する会員"
    call 確かめる() {
      when result 予約できる { result 予約した }
      when fail 上限に達している { fail 上限に達している }
    }
  }
  entry 取り消す command by アプリ {
    describe "予約を取り消す"
    given 会員: 会員 "予約した会員"
    result 取り消した
  }
}
values 件数 {
  item 件数: int 0..3 of サーバー.会員 { describe "いまの予約の件数"; example 1 }
  サーバー.確かめる is 予約できる when 件数 < 3
  サーバー.確かめる is 上限に達している when 件数 >= 3
  after サーバー.予約する is 予約した { 件数 to 件数 + 1 }
}
usecase 予約 {
  from サーバー.予約する {
    case サーバー.確かめる is 予約できる { scenario 予約する { e2e } }
    case サーバー.確かめる is 上限に達している { scenario 上限 { e2e { setup 取り消す; setup 取り消す; setup 取り消す } } }
  }
  from サーバー.取り消す { scenario 取り消す { e2e { setup 予約する } } }
}
`

// 同じ行の同じ文は、1回だけ報告する。
func TestSameDiagOnce(t *testing.T) {
	for name, src := range map[string]string{"case": sameDiagCaseSrc, "setup": sameDiagSetupSrc} {
		got := diagLines(t, src)
		seen := map[string]bool{}
		dup := false
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, " ") || l == "" {
				continue
			}
			dup = dup || seen[l]
			seen[l] = true
		}
		if dup || got == "" {
			t.Errorf("%s: 同じ行の同じ文が2回ある:\n%s", name, got)
		}
	}
}
