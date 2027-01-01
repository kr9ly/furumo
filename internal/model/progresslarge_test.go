package model

import (
	"bytes"
	"strings"
	"testing"
)

// グラフが大きくなったときの文は、スライスごとに1回だけ出る。当てはまる entry と entity が無ければ、その文は出ない。
func TestProgressLargeGraphNotice(t *testing.T) {
	old := progressLargeNodes
	progressLargeNodes = 1
	defer func() { progressLargeNodes = old }()

	const head = `actor 人
shape 中 { }
system 外 as 中 { operation 呼ぶ command { result 済み } }
`
	const waiting = head + `system 店 as 中 {
  entity 注文 {
    external "この題材の外で作る"
    state 状況: 受付 | 支払い済み | 発送済み
  }
  entry 比べる command by 人 {
    describe "比べる"
    given 前: 注文 "前の注文"
    given 後: 注文 "後の注文"
    when 前.状況 is 受付 {
      call 外.呼ぶ() { when result 済み { } }
      move 後.状況: 受付 | 支払い済み | 発送済み to 支払い済み
      result 済み
    }
    when 前.状況 is 支払い済み | 発送済み { move 前.状況: 支払い済み | 発送済み to 発送済み; result 済み }
  }
}
`
	const plain = head + `system 店 as 中 {
  entity 注文 {
    external "この題材の外で作る"
    state 状況: 受付 | 支払い済み | 発送済み
  }
  entry 進める command by 人 {
    describe "進める"
    given 注文: 注文 "注文"
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 支払い済み; result 済み }
    when 注文.状況 is 支払い済み { move 注文.状況: 支払い済み to 発送済み; result 済み }
    when 注文.状況 is 発送済み { result 済み }
  }
}
`
	run := func(src string) string {
		var out bytes.Buffer
		SetProgress(&out)
		defer SetProgress(nil)
		buildSrc(t, src)
		return out.String()
	}
	const notice = `the state transition graph from "店.注文.状況" has passed 1 node(s) and may not finish`
	got := run(waiting)
	want := notice + `. 1 entry in it calls another system and has no caller in the furumospec, so it is explored while it waits. it keeps 2 records of "注文". if it is stopped now, no diagnostic is printed. see "furumo guide check"`
	if strings.Count(got, want) != 1 || strings.Count(got, "may not finish") != 1 {
		t.Errorf("待つ entry と2件の entity がある題材:\n%s", got)
	}
	got = run(plain)
	if strings.Count(got, notice+`. if it is stopped now, no diagnostic is printed. see "furumo guide check"`) != 1 {
		t.Errorf("どちらも無い題材:\n%s", got)
	}
}
