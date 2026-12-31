package model

import (
	"strings"
	"testing"
)

// move を書かないトリガーも、呼び出しの結果を受け取ったあとの never は、状態遷移グラフで調べる。
func TestNeverInReadOnlyTrigger(t *testing.T) {
	const head = `actor 利用者
shape 遠い { fail 不通 not applied }
system 外 as 遠い { operation 問い合わせる query { result 答えた } }
system サーバー as 遠い {
  entity 注文 { state 状況: 新規 | 取消 }
  entity 会員 { state 区分: 通常 | 停止 }
  entry 取り消す command(注文: 注文) by 利用者 {
    when 注文.状況 is 新規 { move 注文.状況: 新規 to 取消; result 取り消した }
    when 注文.状況 is 取消 { result 対象外 }
  }
  entry 止める command(会員: 会員) by 利用者 {
    when 会員.区分 is 通常 { move 会員.区分: 通常 to 停止; result 止めた }
    when 会員.区分 is 停止 { result 対象外 }
  }
`
	call := func(body string) string {
		return "call 外.問い合わせる() { when fail 不通 { fail 不通 }\n when result 答えた {\n" + body + "\n} }"
	}
	cases := map[string]struct {
		src  string
		want bool
	}{
		"呼び出しのあとのnever": {`entry 調べる query(注文: 注文) by 利用者 {` + call(`when 注文.状況 is 取消 { never "無い" }
      when 注文.状況 is 新規 { result 調べた }`) + `}`, true},
		"読むstateが2つのスライスに分かれる": {`entry 調べる query(注文: 注文, 会員: 会員) by 利用者 {` + call(`when 注文.状況 is 取消 and 会員.区分 is 停止 { never "無い" }
      when 注文.状況 is 新規 or 会員.区分 is 通常 { result 調べた }`) + `}`, true},
		"processの中のnever": {`entry 調べる query(注文: 注文) by 利用者 {` + call(`call 確かめる(注文) { when result よし { result 調べた } }`) + `}
  process 確かめる(注文: 注文) { when 注文.状況 is 取消 { never "無い" }
    when 注文.状況 is 新規 { result よし } }`, true},
		"moveするentryを呼んだあと": {`entry 中継する command(注文: 注文) by 利用者 {
    call サーバー.取り消す(注文) {
      when result 取り消した { when 注文.状況 is 取消 { never "無い" }
        when 注文.状況 is 新規 { result 調べた } }
      when result 対象外 { result 対象外 } } }`, true},
		"呼んだentryの先頭のnever": {`entry 調べる query(注文: 注文) by 利用者 {
    when 注文.状況 is 取消 { never "無い" }
    when 注文.状況 is 新規 { result 調べた } }
  entry 中継する command(注文: 注文) by 利用者 {
    call サーバー.取り消す(注文) {
      when result 取り消した { call サーバー.調べる(注文) { when result 調べた { result 中継した } } }
      when result 対象外 { result 対象外 } } }`, true},
		"呼び出しの前のneverは、仮定": {`entry 調べる query(注文: 注文) by 利用者 {
    when 注文.状況 is 取消 { never "無い" }
    when 注文.状況 is 新規 { result 調べた } }`, false},
	}
	for name, c := range cases {
		var msgs []string
		for _, d := range build(t, head+c.src+"\n}\n") {
			msgs = append(msgs, d.Msg)
		}
		got := strings.Join(msgs, "\n")
		if strings.Contains(got, "written as never") != c.want {
			t.Errorf("%s: never のエラー=%v。報告:\n%s", name, !c.want, got)
		}
	}
}

// move を書かないトリガーの invariant も、呼んだ先が成り立たなくすれば報告する。画面の invariant も同じ。
func TestInvariantInTriggerWithoutMove(t *testing.T) {
	const head = `actor 利用者
shape 遠い { }
shape 端末の中 { }
system サーバー as 遠い {
  entity 注文 { state 状況: 新規 | 取消 }
  entry 取り消す command(注文: 注文) by 利用者 {
    when 注文.状況 is 新規 { move 注文.状況: 新規 to 取消; result 取り消した }
    when 注文.状況 is 取消 { result 対象外 }
  }
`
	const call = `call サーバー.取り消す(注文) { when result 取り消した { result 済んだ }
      when result 対象外 { result 済んだ } } }
}
`
	for name, src := range map[string]string{
		"本体のinvariant": `entry 中継する command(注文: 注文) by 利用者 {
    invariant 注文.状況 is 新規
    ` + call,
		"画面のinvariant": `}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace S }
  screen S {
    given 注文: サーバー.注文 "注文"
    invariant 注文.状況 is 新規
    on 取り消すボタンを押す by 利用者 {
      call サーバー.取り消す(注文) { when result 取り消した { } when result 対象外 { } }
    }
  }
}
`,
	} {
		var msgs []string
		for _, d := range build(t, head+src) {
			msgs = append(msgs, d.Msg)
		}
		if got := strings.Join(msgs, "\n"); !strings.Contains(got, "this invariant does not hold") {
			t.Errorf("%s: invariant のエラーが無い:\n%s", name, got)
		}
	}
}

// idempotent の entry が、呼んだ entry で重ねて進む分も数える。自分で move を書く形も、書かない形も同じ。
func TestIdempotentThroughEntry(t *testing.T) {
	const head = `actor 利用者
shape 遠い { }
system 在庫 as 遠い {
  entity 注文 { state 回数: 無し | 一回 | 二回 }
  entry 進める command(注文: 注文) by 利用者 {
    when 注文.回数 is 無し { move 注文.回数: 無し to 一回; result 進めた }
    when 注文.回数 is 一回 { move 注文.回数: 一回 to 二回; result 進めた }
    when 注文.回数 is 二回 { result 進めた }
  }
}
system サーバー as 遠い {
  entity 記録 { state 受付: 前 | 後 }
  entry 中継する command(注文: 在庫.注文, 記録: 記録) by 利用者 idempotent {
`
	const call = `call 在庫.進める(注文) { when result 進めた { result 中継した } } } }`
	for name, src := range map[string]string{
		"moveを書かない": call,
		"moveを書く":   "move 記録.受付: 前 | 後 to 後\n    " + call,
	} {
		var msgs []string
		for _, d := range build(t, head+src) {
			msgs = append(msgs, d.Msg)
		}
		if got := strings.Join(msgs, "\n"); !strings.Contains(got, "declared idempotent") {
			t.Errorf("%s: idempotent のエラーが無い:\n%s", name, got)
		}
	}
}
