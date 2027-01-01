package model

import (
	"strings"
	"testing"
)

// 呼び出し先の中のstateの条件だけで着いた結果に書いたneverは、状態遷移グラフで調べる。decisionかoperationの結果を
// 通った経路は、グラフでは報告しない。
func TestNeverOnResultDecidedByState(t *testing.T) {
	const head = `actor 利用者
shape 遠い { fail 不通 not applied }
system 外 as 遠い { operation 問い合わせる query { result 答えた; result 断った } }
system 店 as 遠い {
  entity 会員 {
    external "別で登録する"
    state 区分: 一般 | 優待
    state 回数: 無 | 有
  }
  decision 審査する() { result 通す; result 止める }

  entry 優待にする command(会員: 会員) by 利用者 {
    when 会員.区分 is 一般 { move 会員.区分: 一般 to 優待; result した }
    when 会員.区分 is 優待 { result した }
  }
`
	caller := func(body string) string {
		return `system 窓口 as 遠い {
  entry 確かめる query by 利用者 {
    call 店.送料を返す() {
      when result 要る { never "無い" }
      when result 要らない { result 不要 }
      when fail 不通 { fail 不通 }
    }
  }
}
` + body
	}
	cases := map[string]struct {
		src  string
		want bool
	}{
		"stateで決まる": {`entry 送料を返す query by 窓口 {
    given 会員: 会員 "会員"
    when 会員.区分 is 一般 { result 要らない }
    when 会員.区分 is 優待 { result 要る } } }` + "\n" + caller(""), true},
		"stateの組み合わせが起きない": {`entry 送料を返す query by 窓口 {
    given 会員: 会員 "会員"
    when 会員.回数 is 無 { result 要らない }
    when 会員.回数 is 有 { result 要る } } }` + "\n" + caller(""), false},
		"decisionを通る": {`entry 送料を返す query by 窓口 {
    given 会員: 会員 "会員"
    call 審査する() {
      when result 通す { when 会員.区分 is 一般 { result 要らない }
        when 会員.区分 is 優待 { result 要る } }
      when result 止める { result 要らない } } } }` + "\n" + caller(""), false},
		"operationを通る": {`entry 送料を返す query by 窓口 {
    given 会員: 会員 "会員"
    call 外.問い合わせる() {
      when result 答えた { when 会員.区分 is 一般 { result 要らない }
        when 会員.区分 is 優待 { result 要る } }
      when result 断った { result 要らない }
      when fail 不通 { fail 不通 } } } }` + "\n" + caller(""), false},
		"stateを変えたあとのprocessの結果": {`process 送料(会員: 会員) {
    when 会員.区分 is 一般 { result 要らない }
    when 会員.区分 is 優待 { result 要る } }
  entry 確かめる command(会員: 会員) by 利用者 {
    when 会員.回数 is 無 { move 会員.回数: 無 to 有 }
    when 会員.回数 is 有 {}
    call 送料(会員) {
      when result 要る { never "無い" }
      when result 要らない { result 不要 } } } }`, true},
	}
	// decisionの結果は値の行で決まる
	const values = "values 値 {\n  item 点: int 0..10 of 店.会員 { describe \"点\"; example 3 }\n  店.審査する is 通す when 点 >= 1\n  店.審査する is 止める when 点 < 1\n}\n"
	for name, c := range cases {
		var msgs []string
		for _, d := range build(t, head+c.src+"\n"+values) {
			msgs = append(msgs, d.Msg)
		}
		got := strings.Join(msgs, "\n")
		if strings.Contains(got, "written as never") != c.want {
			t.Errorf("%s: never のエラー=%v。報告:\n%s", name, !c.want, got)
		}
	}
}
