package model

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 互いに依存しない機能をn個並べたfurumospecを作る。entityとentryと、goで次へつないだscreen。
func scaleSource(n int) string {
	var b strings.Builder
	b.WriteString("actor 利用者\nshape 中 { }\nshape 端末の中 { }\nsystem S as 中 {\n")
	b.WriteString("  entity 鍵 { state 状態: 無効 | 有効 { external \"ログインで変わる\" } }\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  entity 物%d { state 状況: 受付 | 処理中 | 発送 | 取り消し\n    many 明細 { state 状態: 仮 | 確定 | 破棄 } }\n", i)
	}
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `  entry 進める%d command by 利用者 {
    given 鍵: 鍵 "要求の鍵"
    given 物: 物%d "要求の物"
    when 鍵.状態 is 無効 { fail 認証できない }
    when 鍵.状態 is 有効 {
      when 物.状況 is 発送 | 取り消し { fail 進められない }
      when 物.状況 is 受付 { move 物.状況: 受付 to 処理中
        move all 物.明細.状態: 仮 to 確定
        result 進めた }
      when 物.状況 is 処理中 { move 物.状況: 処理中 to 発送
        result 進めた } } }
`, i, i)
	}
	b.WriteString("}\nsystem A as 端末の中 { leave { untested \"テストの題材\" }\n  on 起動 by 利用者 { go replace 画面0 }\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, `  screen 画面%d {
    state 表示: 初め | 入力中 { state 確認: 閉じている | 開いている } | 完了
    on 進む by 利用者 {
      when 表示 is 初め { move 表示: 初め to 入力中 }
      when 表示 is 入力中 and 確認 is 閉じている { move 確認: 閉じている to 開いている }
      when 表示 is 入力中 and 確認 is 開いている { move 表示: 入力中 to 完了 }
      when 表示 is 完了 { go push 画面%d } } }
`, i, (i+1)%n)
	}
	b.WriteString("}\n")
	return b.String()
}

// 互いに依存しない機能を増やしても、検査とグラフの手間が、機能の数に比例して増えることを検証する。
// 手間は、グラフのノードとエッジの数と、割り当ての回数で見る。時間は、機械の負荷と -race で揺れるので使わない
// （-race で負荷の高いときに、145msから1.63sになって落ちたことがある）。割り当ての回数は、負荷では変わらない。
// 機能を4倍にして、割り当てが8倍を超えたら、どこかが2乗の手間になっている（2乗なら16倍）。いまは約5倍。
// 割り当てを伴わない、計算だけの2乗の手間を見張るため、-race でないときだけ、時間も比べる（7倍以内。いまは約5倍）。
// 時間は、壁時計でなく、プロセスのCPU時間（ユーザー時間とシステム時間の和）で比べる。壁時計は、ほかのプロセスに
// CPUを取られると延びる（load averageが20前後のときに、40msから549msになって落ちたことがある）。
// 測るあいだは GOMAXPROCS を1にする。並列に動かすと、並列にできる部分だけが速くなり、2乗の部分の割合が隠れる
// （画面が go push の輪でつながっているときの checkBacks の2乗の手間は、並列では5倍から6倍に見え、1にすると8倍を超えた）。
// このパッケージのテストは、並行に走らない（t.Parallel を使わない）ので、変えても、ほかのテストに影響しない。
func TestScalesLinearly(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	measure := func(n int) (allocs uint64, graphs, nodes, edges int, best time.Duration) {
		f, errs := syntax.Parse("a.furumospec", scaleSource(n))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		m, diags := Build([]*syntax.File{f})
		runtime.ReadMemStats(&after)
		for _, d := range diags {
			if !d.Note {
				t.Fatalf("エラー: %v", d)
			}
		}
		gs := m.Graphs()
		for _, g := range gs {
			nodes += g.Nodes
			edges += g.Edges
		}
		// 時間は、5回の中でいちばん短いもの。割り当ての回数は、1回目で数えた
		if !raceEnabled {
			prev := runtime.GOMAXPROCS(1)
			defer runtime.GOMAXPROCS(prev)
			for i := 0; i < 5; i++ {
				runtime.GC()
				start := cpuTime(t)
				Build([]*syntax.File{f})
				if d := cpuTime(t) - start; best == 0 || d < best {
					best = d
				}
			}
		}
		return after.Mallocs - before.Mallocs, len(gs), nodes, edges, best
	}
	// 小さいほうを300個にする。150個（1回が約40ms）では、負荷で時間が揺れ、上限を越えたことがある（39.76msから305.655ms）
	as, gs, ns, es, ts := measure(300)
	al, gl, nl, el, tl := measure(1200)
	// スライスは、entityごとに1つと、screenごとに1つ。鍵は全部のentryが読むが、スライスをつながない。
	if gs != 600 || gl != 2400 {
		t.Errorf("グラフの数が、%d個と%d個。機能の数の2倍になるはず", gs, gl)
	}
	if nl != ns*4 || el != es*4 {
		t.Errorf("機能を4倍にしたら、ノードが%dから%d、エッジが%dから%dになった。4倍になるはず", ns, nl, es, el)
	}
	if al > as*8 {
		t.Errorf("機能を4倍にしたら、割り当ての回数が%dから%dになった", as, al)
	}
	if !raceEnabled && tl > ts*7 {
		t.Errorf("機能を4倍にしたら、CPU時間が%vから%vになった", ts, tl)
	}
}
