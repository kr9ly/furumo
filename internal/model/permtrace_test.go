package model

import (
	"slices"
	"strings"
	"testing"
)

// 件を入れ替えて続きを読むとき（runKey）、覚え書きの記録には、入れ替える前の名前で読んだキーが残る。
// 残らないと、そのキーの値が違う組み合わせに、覚え書きが同じ結果を返す。
func TestRunKeyRecordsReadsBeforePermutation(t *testing.T) {
	const src = `actor 人
shape 中 { }
system 店 as 中 {
  entity 注文 {
    external "この題材の外で作る"
    state 状況: 受付 | 支払い済み
    state 出荷: 未依頼 | 依頼した
  }
  entry 比べる command by 人 {
    describe "比べる"
    given 前: 注文 "前の注文"
    given 後: 注文 "後の注文"
    when 前.状況 is 受付 { move 後.状況: 受付 | 支払い済み to 支払い済み; move 前.出荷: 未依頼 | 依頼した to 依頼した; result 済み }
    when 前.状況 is 支払い済み { result 済み }
  }
}
`
	m := buildSrc(t, src)
	var g *graph
	for _, sl := range m.slices() {
		if x := m.graphOf(sl); len(x.perms) > 0 {
			g = x
			break
		}
	}
	if g == nil {
		t.Fatal("件を入れ替えるグラフが無い")
	}
	const first, second = "<店.注文#1>", "<店.注文#2>"
	p := g.perms[0]
	if p.rep.Replace(second) != first {
		t.Fatalf("2件を入れ替える形ではない: %s", p.rep.Replace(second))
	}
	e := g.f.newEnv()
	e.put(second+".状況", 1)
	// 登録してある続きは1件目のもの。2件目の続きは、件を入れ替えて読む
	table := map[int32]func(env){g.id("test[" + first + "]"): func(x env) {
		x.get(first + ".状況") // 入っている値を読む
		x.get(first + ".出荷") // 入っていない値を読む
	}}
	trace := &readTrace{}
	e.tab.trace = trace
	g.collect(func() { g.runKey(g.id("test["+second+"]"), e, table) })
	e.tab.trace = nil
	var read []string
	for _, i := range trace.order {
		read = append(read, e.tab.names[i])
	}
	read = append(read, trace.names...)
	for _, want := range []string{second + ".状況", second + ".出荷"} {
		if !slices.Contains(read, want) {
			t.Errorf("%s が記録に無い。記録: %s", want, strings.Join(read, ", "))
		}
	}
}
