package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const minlastSpec = `shape 中 { }
system 係 as 中 { }
system 倉庫 as 中 {
  entity 棚 { external "この題材の操作では作らない" }
  decision 残りを確かめる() { describe "残りがあるかを確かめる"; result 残りがある; result 空になった }
  decision 出せるかを確かめる() { describe "出せるかを確かめる"; result 出せる; fail 物が無い }
  entry 一つ減らす command by 倉庫窓口 { describe "一つ減らす"; given 棚: 棚 "減らす棚"
    call 出せるかを確かめる() { when result 出せる { result 減らした } when fail 物が無い { fail 物が無い } }
  }
  entry 残りを見る query by 倉庫窓口 { describe "残りを見る"; given 棚: 棚 "見る棚"
    call 残りを確かめる() { when result 残りがある { result 残りがある } when result 空になった { result 空 } }
  }
}
system 倉庫窓口 as 中 {
  entry 出す command by 係 { describe "一つ出す"
    call 倉庫.一つ減らす() { when result 減らした { } when fail 物が無い { fail 出せない } }
    call 倉庫.残りを見る() { when result 残りがある { result まだある } when result 空 { result 最後だった } }
  }
}
values 数 {
  item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  倉庫.出せるかを確かめる is 出せる when 数 >= 1
  倉庫.出せるかを確かめる is 物が無い when 数 is 0
  倉庫.残りを確かめる is 残りがある when 数 >= 1
  倉庫.残りを確かめる is 空になった when 数 is 0
  after 倉庫.一つ減らす is 減らした { 数 to 数 - 1 }
}
usecase 出す {
  from 倉庫窓口.出す {
    case 倉庫.一つ減らす is 減らした {
      case 倉庫.残りを見る is 残りがある { scenario 出してもまだある { e2e } }
      case 倉庫.残りを見る is 空 { scenario 最後の一つを出す { e2e } }
    }
    case 倉庫.一つ減らす is 物が無い { scenario 物が無いので出せない }
  }
}
`

// シナリオ name の経路を、前に着いた after を代入して解いた結果と、代入しないで解いた結果。
func solveOrdered(t *testing.T, m *Model, name string) (with, without solveStatus, bad bool) {
	t.Helper()
	vl := m.vals
	k := &vChecker{vl: vl, b: vl.all}
	conds := make([][]vDestCond, len(vl.points))
	for pi := range vl.points {
		conds[pi] = k.conds(vl.points[pi])
	}
	pm := m.newPathMaps()
	for si := range m.seqs {
		sq := &m.seqs[si]
		if sq.scen.Name != name {
			continue
		}
		paths := sq.all
		if len(paths) == 0 {
			paths = []keptPath{sq.path}
		}
		hits, _, _ := m.pathHitsOf(pm, sq, &paths[0])
		f := k.pathFormula(hits, conds)
		plain := make([]pathHit, len(hits))
		for i, h := range hits {
			plain[i] = pathHit{point: h.point, dests: h.dests}
		}
		g := k.pathFormula(plain, conds)
		return k.solve(k.withAssumes(nonNil(f))).status, k.solve(k.withAssumes(nonNil(g))).status, k.hitsBad(hits) != nil
	}
	t.Fatalf("シナリオ %q が無い", name)
	return
}

// 同じ操作の中で、一つ減らす（数 to 数 - 1）のあとに残りを見る（数 is 0 なら空）。代入すると、数が1で、最後の一つを出せる。
func TestSubstAfterInOperation(t *testing.T) {
	m := buildModel(t, minlastSpec)
	with, without, bad := solveOrdered(t, m, "最後の一つを出す")
	if bad || with != solveSat {
		t.Errorf("代入した経路が解けない: %v（代入できない after: %v）", with, bad)
	}
	if without != solveUnsat {
		t.Errorf("代入しない経路が、前と違う: %v", without)
	}
	// 減らしたあとに1以上残るには、始める前に2以上
	with, _, _ = solveOrdered(t, m, "出してもまだある")
	if with != solveSat {
		t.Errorf("出してもまだあるが解けない: %v", with)
	}
}

// 等式にできない after（文字列）が書いた項目を、あとの分岐が読むときは、代入しない。
func TestSubstAfterNotEquation(t *testing.T) {
	src := replaceOnce(t, minlastSpec, `{ 数 to 数 - 1 }`, `{ 数 to 数 - 1; 札 is "済" when 数 >= 0 }`)
	src = replaceOnce(t, src, `item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }`, `item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  item 札: text 1..3 of 倉庫.棚 { example "未" }`)
	src = replaceOnce(t, src, `倉庫.残りを確かめる is 残りがある when 数 >= 1
  倉庫.残りを確かめる is 空になった when 数 is 0`, `倉庫.残りを確かめる is 残りがある when 札 is "未"
  倉庫.残りを確かめる is 空になった when 札 is "済"`)
	m := buildModel(t, src)
	_, _, bad := solveOrdered(t, m, "最後の一つを出す")
	if !bad {
		t.Errorf("等式にできない after を、代入できないと言わない")
	}
}

func replaceOnce(t *testing.T, s, old, new string) string {
	t.Helper()
	i := indexOfString(s, old)
	if i < 0 {
		t.Fatalf("%q が無い", old)
	}
	return s[:i] + new + s[i+len(old):]
}

func indexOfString(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// 見本と題材で、代入で条件が変わる経路を数える（FURUMO_COUNT_SUBST に、furumospec のディレクトリを : でつないで渡したときだけ）。
func TestCountSubstPaths(t *testing.T) {
	dirs := os.Getenv("FURUMO_COUNT_SUBST")
	if dirs == "" {
		t.Skip()
	}
	for _, dir := range filepath.SplitList(dirs) {
		files, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
		var fs []*syntax.File
		for _, f := range files {
			b, _ := os.ReadFile(f)
			pf, _ := syntax.Parse(f, string(b))
			fs = append(fs, pf)
		}
		m, _ := Build(fs)
		if m.vals == nil || m.vals.all == nil {
			t.Logf("%s: 値のブロックなし", dir)
			continue
		}
		vl := m.vals
		k := &vChecker{vl: vl, b: vl.all}
		conds := make([][]vDestCond, len(vl.points))
		for pi := range vl.points {
			conds[pi] = k.conds(vl.points[pi])
		}
		pm := m.newPathMaps()
		total, changed, bad := 0, 0, 0
		for si := range m.seqs {
			sq := &m.seqs[si]
			paths := sq.all
			if len(paths) == 0 {
				paths = []keptPath{sq.path}
			}
			for pi := range paths {
				hits, _, _ := m.pathHitsOf(pm, sq, &paths[pi])
				total++
				diff := false
				for _, h := range hits {
					diff = diff || h.sub != 0
				}
				if diff {
					changed++
				}
				if k.hitsBad(hits) != nil {
					bad++
				}
			}
		}
		t.Logf("%s: 経路 %d、代入で条件が変わる %d、代入できない %d", dir, total, changed, bad)
	}
}

// check の到達の検査: 代入すると、最後の一つを出すシナリオに値が届く。代入できない after のときは、エラーに理由を添える。
func TestCheckAfterInOperation(t *testing.T) {
	for _, d := range build(t, minlastSpec) {
		if strings.Contains(d.Msg, "no values that reach") {
			t.Errorf("代入すれば届くシナリオが、エラーになる: %s", d.Msg)
		}
	}
	src := replaceOnce(t, minlastSpec, `{ 数 to 数 - 1 }`, `{ 数 to 数 - 1; 札 is "済" when 数 >= 0 }`)
	src = replaceOnce(t, src, `item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }`, `item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  item 札: text 1..3 of 倉庫.棚 { example "未" }`)
	src = replaceOnce(t, src, `倉庫.残りを確かめる is 空になった when 数 is 0`, `倉庫.残りを確かめる is 空になった when 数 is 0 and 札 is "済"`)
	src = replaceOnce(t, src, `倉庫.残りを確かめる is 残りがある when 数 >= 1`, `倉庫.残りを確かめる is 残りがある when 数 >= 1 or 札 is "未"`)
	src = replaceOnce(t, src, `倉庫.出せるかを確かめる is 出せる when 数 >= 1
  倉庫.出せるかを確かめる is 物が無い when 数 is 0`, `倉庫.出せるかを確かめる is 出せる when 数 >= 1 and 札 is "未"
  倉庫.出せるかを確かめる is 物が無い when 数 is 0 or 札 is "済"`)
	found := false
	for _, d := range build(t, src) {
		if strings.Contains(d.Msg, "no values that reach") {
			found = true
			if !strings.Contains(d.Msg, `after "倉庫.一つ減らす" is "減らした" changes a value that a later condition in the same operation reads`) {
				t.Errorf("代入できない after の理由が無い: %s", d.Msg)
			}
		}
	}
	if !found {
		t.Errorf("代入できない after のシナリオが、エラーにならない")
	}
}

// テスト条件の文: 同じ操作の中で after が変えた値を読む条件は、判断から見た値で書き、どの呼び出しのあとかを添える。
// テスト設計仕様書の境界値分析は、判断から見た値の点で、同値パーティションと組にする。
func TestSubstConditionText(t *testing.T) {
	data := renderScoped(t, minlastSpec, "倉庫", (*Model).valueTestsDoc)
	for _, want := range []string{
		"| 1 | 1-a | （「一つ減らす」のあと）数が1 | 2 | 1 |",
		"| 2 | 2-a | 数が1。（「一つ減らす」のあと）数が0 | 1 | 0 |",
	} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
	design := renderScoped(t, minlastSpec, "倉庫", (*Model).testDesignDoc)
	if !strings.Contains(design, "| 数 | 数が1 | 2-a | EP1 | 数が0 | 3-a | EP2 |") {
		t.Errorf("出せるかの境界の行が、始める前の値の行を指していない:\n%s", design)
	}
	// 外からの呼び出しごとに行を分けたテストケースで、あとの呼び出しの中の判断（残り）の同値パーティションは、
	// その判断の結果で分ける
	for _, want := range []string{
		"| EP3 | 有効 | 数 | （「一つ減らす」のあと）数が1以上 | 「残りがある」 | 1-a |",
		"| EP4 | 有効 | 数 | （「一つ減らす」のあと）数が0 | 「空になった」 | 2-a |",
		"| 数 | （「一つ減らす」のあと）数が1 | 1-a | EP3 | （「一つ減らす」のあと）数が0 | 2-a | EP4 |",
	} {
		if !strings.Contains(design, want) {
			t.Errorf("%q が無い:\n%s", want, design)
		}
	}
	design = renderScoped(t, twoDecisionsSpec, "倉庫", (*Model).testDesignDoc)
	if !strings.Contains(design, "| 数 | （「出せるかを確かめる」のあと）数が2 | 2-a | EP3 | （「出せるかを確かめる」のあと）数が1 | 3-b | EP4 |") {
		t.Errorf("代入した条件の境界の行が無い:\n%s", design)
	}
	// 出せるかの境界（数が1と0）。有効の側の点（数が1）は、あとの判断で期待結果が分かれたテストケース（最後だった）にある。
	// 同じ分岐先を通るので、有効同値パーティションの境界値として出す
	if !strings.Contains(design, "| 数 | 数が1 | 3-a | EP1 | 数が0 | 1-a | EP2 |") {
		t.Errorf("出せるかの境界の行が無い:\n%s", design)
	}
	// 同値パーティションの条件にも、どの呼び出しのあとかを添える
	if !strings.Contains(design, "| EP4 | 有効 | 数 | （「出せるかを確かめる」のあと）数が1以下 | 「空になった」 | 3-a |") {
		t.Errorf("代入した判断の同値パーティションの条件に、呼び出しの名前が無い:\n%s", design)
	}
}

// 1つの entry の中で、判断（出せるか）の after が数を減らし、次の判断（残り）が減らしたあとの数を読む。
const twoDecisionsSpec = `shape 中 { }
system 係 as 中 { }
system 倉庫 as 中 {
  entity 棚 { external "この題材の操作では作らない" }
  decision 出せるかを確かめる() { describe "出せるかを確かめる"; result 出せる; fail 物が無い }
  decision 残りを確かめる() { describe "残りがあるかを確かめる"; result 残りがある; result 空になった }
  entry 出す command by 係 { describe "一つ出す"; given 棚: 棚 "出す棚"
    call 出せるかを確かめる() { when result 出せる { } when fail 物が無い { fail 物が無い } }
    call 残りを確かめる() { when result 残りがある { result まだある } when result 空になった { result 最後だった } }
  }
}
values 数 {
  item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  倉庫.出せるかを確かめる is 出せる when 数 >= 1
  倉庫.出せるかを確かめる is 物が無い when 数 is 0
  倉庫.残りを確かめる is 残りがある when 数 >= 2
  倉庫.残りを確かめる is 空になった when 数 <= 1
  after 倉庫.出せるかを確かめる is 出せる { 数 to 数 - 1 }
}
usecase 出す {
  from 倉庫.出す {
    case 倉庫.出せるかを確かめる is 物が無い { scenario 物が無いので出せない }
    case 倉庫.出せるかを確かめる is 出せる {
      case 倉庫.残りを確かめる is 残りがある { scenario 出してもまだある }
      case 倉庫.残りを確かめる is 空になった { scenario 最後の一つを出す }
    }
  }
}
`

// 経路ごとの判断の条件の文。同じ操作の中で after が変えた値を読む判断は、どの呼び出しのあとかを添える。
func TestPathDecisions(t *testing.T) {
	m := buildModel(t, minlastSpec)
	var got []string
	for _, sq := range m.seqs {
		if sq.scen.Name != "最後の一つを出す" {
			continue
		}
		for _, d := range m.pathDecisions(sq, sq.path) {
			got = append(got, d.name+" is "+d.result+": "+d.line()+" / "+d.after)
		}
	}
	want := []string{
		"出せるかを確かめる is 出せる: 数が1以上 / ",
		"残りを確かめる is 空になった: （「一つ減らす」のあと）数が0 / 一つ減らす",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("経路の判断の文:\n%s", strings.Join(got, "\n"))
	}
}

// 経路ごとの判断の、値のブロックが結果を決めていない呼び出しと、呼び出しの結果の判断。
// 添える呼び出しの名前は、after が書いた項目を読む文にだけ付ける。
const pathDecisionsSpec = `shape 中 { }
system 係 as 中 { }
system 決済 as 中 { operation 払う command { result 払えた; fail 断られた } }
system 倉庫 as 中 {
  entity 棚 { external "この題材の操作では作らない" }
  decision 出せるかを確かめる() { describe "出せるかを確かめる"; result 出せる; fail 物が無い }
  decision 残りを確かめる() { describe "残りがあるかを確かめる"; result 残りがある; result 空になった }
  entry 出す command by 係 { describe "一つ出す"; given 棚: 棚 "出す棚"
    call 出せるかを確かめる() { when result 出せる { } when fail 物が無い { fail 物が無い } }
    call 決済.払う() { when result 払えた { } when fail 断られた { fail 払えない } }
    call 残りを確かめる() { when result 残りがある { result まだある } when result 空になった { result 最後だった } }
  }
}
values 数 {
  item 数: int 0..5 of 倉庫.棚 { describe "棚の物の数"; example 2 }
  item 種類: 普通 | 予約 of 倉庫.棚
  item 残高: int 0..9 of 決済.払う { example 5 }
  倉庫.出せるかを確かめる is 出せる when 数 >= 1
  倉庫.出せるかを確かめる is 物が無い when 数 is 0
  決済.払う is 払えた when 残高 >= 1
  決済.払う is 断られた when 残高 is 0
  倉庫.残りを確かめる is 残りがある when 数 >= 2 or 種類 is 予約
  倉庫.残りを確かめる is 空になった when 数 <= 1 and 種類 is 普通
  after 倉庫.出せるかを確かめる is 出せる { 数 to 数 - 1 }
}
usecase 出す {
  from 倉庫.出す {
    case 倉庫.出せるかを確かめる is 物が無い { scenario 物が無いので出せない }
    case 倉庫.出せるかを確かめる is 出せる {
      case 決済.払う is 断られた { scenario 払えない }
      case 決済.払う is 払えた {
        case 倉庫.残りを確かめる is 残りがある { scenario 出してもまだある }
        case 倉庫.残りを確かめる is 空になった { scenario 最後の一つを出す }
      }
    }
  }
}
`

func TestPathDecisionsCalls(t *testing.T) {
	lines := func(spec, scen string) string {
		t.Helper()
		m := buildModel(t, spec)
		var got []string
		for _, sq := range m.seqs {
			if sq.scen.Name != scen {
				continue
			}
			for _, d := range m.pathDecisions(sq, sq.path) {
				got = append(got, fmt.Sprintf("%s.%s is %s decision=%v ok=%v: %s / %s", d.system, d.name, d.result, d.decision, d.ok, d.line(), d.after))
			}
		}
		return strings.Join(got, "\n")
	}
	// 残高は、テスト対象の system が返す値で、準備できない。値のブロックが結果を決めていない呼び出しとして、文を持たない
	want := strings.Join([]string{
		"倉庫.出せるかを確かめる is 出せる decision=true ok=true: 数が1以上 / ",
		"決済.払う is 払えた decision=false ok=false:  / ",
		"倉庫.残りを確かめる is 空になった decision=true ok=true: （「出せるかを確かめる」のあと）数が1以下。種類が普通 / 出せるかを確かめる",
	}, "\n")
	if got := lines(pathDecisionsSpec, "最後の一つを出す"); got != want {
		t.Errorf("呼び出しの結果を準備できない:\n%s", got)
	}
	// 残高が棚の値なら、呼び出しの結果の条件を準備できる。after は数を書くので、残高の文には名前を添えない
	spec := strings.Replace(pathDecisionsSpec, "of 決済.払う { example 5 }", "of 倉庫.棚 { example 5 }", 1)
	want = strings.Join([]string{
		"倉庫.出せるかを確かめる is 出せる decision=true ok=true: 数が1以上 / ",
		"決済.払う is 断られた decision=false ok=true: 残高が0 / ",
	}, "\n")
	if got := lines(spec, "払えない"); got != want {
		t.Errorf("呼び出しの結果を準備できる:\n%s", got)
	}
}
