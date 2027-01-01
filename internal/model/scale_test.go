package model

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 互いに依存しない機能をn個並べたfurumospecを作る。entityとentryと、goで次へつないだscreen。
func scaleSource(n int) string {
	var b strings.Builder
	b.WriteString("actor 利用者\nshape 中 { }\nshape 端末の中 { }\nsystem S as 中 {\n")
	b.WriteString("  entity 鍵 { external \"この題材の操作では作らない\"; state 状態: 無効 | 有効 { external \"ログインで変わる\" } }\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  entity 物%d { external \"この題材の操作では作らない\"; state 状況: 受付 | 処理中 | 発送 | 取り消し\n    many 明細 { state 状態: 仮 | 確定 | 破棄 } }\n", i)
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
// 手間は、グラフのノードとエッジの数と、割り当ての回数で見る。割り当ての回数は、負荷では変わらない。
// 機能を4倍にして、割り当てが8倍を超えたら、どこかが2乗の手間になっている（2乗なら16倍）。いまは約5倍。
// 割り当てを伴わない、計算だけの2乗の手間を見張るため、-race でないときだけ、命令数も比べる（5倍以内。いまは約4.0倍）。
// 命令数は、このテストのバイナリを、大きさを渡して perf stat の下で動かして数える（TestScaleBuildOnly）。負荷で揺れない。
// 前はCPU時間で比べていた。CPU時間は、ほかのプロセスとキャッシュやコアを分け合うので負荷で伸び、もとの比も、大きい組が
// キャッシュに収まらない分、約5.9倍あった。上限の7倍を、負荷のあるときに7.15倍で越えて落ちた（2026-12-28）。
// perf が無いか、命令数を読めなければ、CPU時間で比べる（7倍以内）。小さい組と大きい組を交互に5回ずつ測って、それぞれの
// 最小で比べ、越えたら2回まで測り直す。どちらで比べたかと、CPU時間に戻った理由は、t.Log に出す。
// CPU時間を測るあいだは GOMAXPROCS を1にする。並列に動かすと、並列にできる部分だけが速くなり、2乗の部分の割合が隠れる
// （画面が go push の輪でつながっているときの checkBacks の2乗の手間は、並列では5倍から6倍に見え、1にすると8倍を超えた）。
// このパッケージのテストは、並行に走らない（t.Parallel を使わない）ので、変えても、ほかのテストに影響しない。
func TestScalesLinearly(t *testing.T) {
	// 検証のモードは、使い回した結果を全部の entity で作り直して比べるので、entity の数の2乗の割り当てになる。手間を測るテストでは切る
	VerifyGraphMemo(false)
	defer VerifyGraphMemo(true)
	if testing.Short() {
		t.Skip()
	}
	parse := func(n int) *syntax.File {
		f, errs := syntax.Parse("a.furumospec", scaleSource(n))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		return f
	}
	count := func(f *syntax.File) (allocs uint64, graphs, nodes, edges int) {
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
		return after.Mallocs - before.Mallocs, len(gs), nodes, edges
	}
	// 小さいほうを300個にする。150個（1回が約40ms）では、負荷で時間が揺れ、上限を越えたことがある（39.76msから305.655ms）
	fs, fl := parse(300), parse(1200)
	as, gs, ns, es := count(fs)
	al, gl, nl, el := count(fl)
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
	if raceEnabled {
		t.Log("-race なので、命令数も時間も比べない")
		return
	}
	small := scaleInstructions(300)
	large := small
	if small.err == nil {
		large = scaleInstructions(1200)
	}
	if large.err == nil {
		t.Logf("命令数で比べた: %dから%d（%.2f倍）", small.n, large.n, float64(large.n)/float64(small.n))
		if large.n > small.n*5 {
			t.Errorf("機能を4倍にしたら、命令数が%dから%dになった", small.n, large.n)
		}
		return
	}
	t.Logf("命令数を数えられないので、CPU時間で比べる: %v", large.err)
	prev := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(prev)
	one := func(f *syntax.File) time.Duration {
		runtime.GC()
		start := cpuTime(t)
		Build([]*syntax.File{f})
		return cpuTime(t) - start
	}
	var ts, tl time.Duration
	for try := 1; try <= 3; try++ {
		ts, tl = 0, 0
		for i := 0; i < 5; i++ {
			if d := one(fs); ts == 0 || d < ts {
				ts = d
			}
			if d := one(fl); tl == 0 || d < tl {
				tl = d
			}
		}
		t.Logf("CPU時間で比べた（%d回目）: %vから%v（%.2f倍）", try, ts, tl, float64(tl)/float64(ts))
		if tl <= ts*7 {
			return
		}
	}
	t.Errorf("機能を4倍にしたら、CPU時間が%vから%vになった（3回とも7倍を越えた）", ts, tl)
}

type scaleCount struct {
	n   uint64
	err error
}

// 機能をn個並べたfurumospecを Build する命令数。このテストのバイナリを、perf stat の下で TestScaleBuildOnly だけ動かして数える。
// 起動と構文の解析の命令も入るが、Build に比べて小さい。
func scaleInstructions(n int) scaleCount {
	perf, err := exec.LookPath("perf")
	if err != nil {
		return scaleCount{err: fmt.Errorf("perf が見つからない: %w", err)}
	}
	exe, err := os.Executable()
	if err != nil {
		return scaleCount{err: err}
	}
	cmd := exec.Command(perf, "stat", "-x,", "-e", "instructions:u", exe, "-test.run=^TestScaleBuildOnly$", "-test.count=1")
	cmd.Env = append(os.Environ(), "FURUMO_SCALE_N="+strconv.Itoa(n), "GOGC=off", "GOMAXPROCS=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return scaleCount{err: fmt.Errorf("perf stat が失敗した: %v: %s", err, strings.TrimSpace(string(out)))}
	}
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Split(line, ",")
		if len(f) >= 3 && strings.HasPrefix(f[2], "instructions") {
			v, err := strconv.ParseUint(f[0], 10, 64)
			if err != nil {
				return scaleCount{err: fmt.Errorf("命令数を読めない: %q", line)}
			}
			return scaleCount{n: v}
		}
	}
	return scaleCount{err: fmt.Errorf("perf stat の出力に命令数が無い: %s", strings.TrimSpace(string(out)))}
}

// TestScalesLinearly が perf stat の下で動かす。FURUMO_SCALE_N の数の機能を並べたfurumospecを1回 Build する。
// ふだんのテストでは何もしない。検証のモードは外す（配るバイナリと同じ手間を数える）。
func TestScaleBuildOnly(t *testing.T) {
	n, err := strconv.Atoi(os.Getenv("FURUMO_SCALE_N"))
	if err != nil {
		t.Skip()
	}
	VerifyGraphMemo(false)
	VerifyCache(false)
	VerifyStepLog(false)
	VerifyStepKey(false)
	VerifyE2ECannot(false)
	VerifyE2EGuide(false)
	f, errs := syntax.Parse("a.furumospec", scaleSource(n))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	Build([]*syntax.File{f})
}
