package model

import (
	"strings"
	"testing"
)

// system の直下の do の while に、本体の given を書いた形。
const whileBodyGivenSysSrc = `actor 利用者
shape 中 { }
system サーバー as 中 { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { state 一覧: 空 | 有る }
  on 起動する by 利用者 { go replace 主 }
  do 送り直す while 未送信.一覧 is 有る { given 未送信: 未送信 "一覧"; call サーバー.届ける() { when result 届いた { move 未送信.一覧: 有る to 空 } } }
  screen 主 { show "主"
    
    on 送る by 利用者 { given 未送信: 未送信 "一覧"
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } } 
    on 閉じる by 利用者 { go exit } }
}
`

// 画面の do の while に、本体の given を書いた形。
const whileBodyGivenScreenSrc = `actor 利用者
shape 中 { }
system サーバー as 中 { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { state 一覧: 空 | 有る }
  on 起動する by 利用者 { go replace 主 }
  
  screen 主 { show "主"
    do 送り直す while 未送信.一覧 is 有る { given 未送信: 未送信 "一覧"; call サーバー.届ける() { when result 届いた { move 未送信.一覧: 有る to 空 } } }
    on 送る by 利用者 { given 未送信: 未送信 "一覧"
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } } 
    on 閉じる by 利用者 { go exit } }
}
`

// system の直下の do の while に、state の名前だけを書いた形。
const whileNoScreenSrc = `actor 利用者
shape 中 { }
system サーバー as 中 { operation 届ける command { result 届いた } }
system アプリ as 中 {
  entity 未送信 exit keep { state 一覧: 空 | 有る }
  on 起動する by 利用者 { go replace 主 }
  do 送り直す while 一覧 is 有る { call サーバー.届ける() { when result 届いた { move 未送信.一覧: 有る to 空 } } }
  screen 主 { show "主"
    
    on 送る by 利用者 { given 未送信: 未送信 "一覧"
      when 未送信.一覧 is 有る { ignore }
      when 未送信.一覧 is 空 { move 未送信.一覧: 空 to 有る } } 
    on 閉じる by 利用者 { go exit } }
}
`

// 画面の do の while が entity の state を読み、その do の中の呼び出しを、起動の usecase の case に書いた形。
const whileEntityLaunchSrc = `actor 利用者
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

// do の while の名前のエラーに、理由と書き方を足す。
func TestWhileNameErrors(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"systemの直下、本体のgiven", whileBodyGivenSysSrc, []string{
			`"未送信" in the while of do "送り直す" is a given written in its body. a while is read before the body. a do directly in a system has no screen, so its while cannot name a state`,
		}},
		{"画面、本体のgiven", whileBodyGivenScreenSrc, []string{
			`"未送信" in the while of do "送り直す" is a given written in its body. a while is read before the body, so it can name only the states of the screen and the givens and parameters of the screen`,
		}},
		{"systemの直下、stateの名前", whileNoScreenSrc, []string{
			`state "一覧" cannot be referred to in the while of do "送り直す". a do directly in a system has no screen`,
		}},
		{"entityを読むwhile", whileEntityLaunchSrc, []string{
			`"サーバー.届ける" is not on this trigger's path. a case can only name a state from a when on the path, or the name a call receives as its result. do "送り直す" has the call, but its while reads entity state "未送信.一覧"`,
		}},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range buildAll(t, c.src) {
			msgs = append(msgs, d.Msg)
		}
		all := strings.Join(msgs, "\n")
		for _, w := range c.want {
			if !strings.Contains(all, w) {
				t.Errorf("%s: %q が無い:\n%s", c.name, w, all)
			}
		}
	}
}

// 名前を解決できなかったトリガーについて、フロー解析と状態のグラフの報告を重ねない。前は、解決できなかった while を
// 条件として読まず、本体の move の遷移元に無い値を報告していた（「may be "空" at this point」）。
func TestNoFlowReportsForUnresolvedTrigger(t *testing.T) {
	for _, src := range []string{whileBodyGivenSysSrc, whileBodyGivenScreenSrc} {
		for _, d := range buildAll(t, src) {
			if strings.Contains(d.Msg, "may be") {
				t.Errorf("名前を解決できなかったトリガーの、フロー解析の報告: %s", d.Msg)
			}
		}
	}
}
