package model

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 計算を含む比べる式を、小さい範囲で全部の値を並べた答えと比べる。
func TestSolveArithAgainstEnumeration(t *testing.T) {
	b := enumBlock()
	rng := rand.New(rand.NewSource(7))
	g := &formulaGen{b: b, rng: rng}
	c := &compiler{b: b}
	num := func(n int) vOperand { return vOperand{item: -1, lit: itoa(n)} }
	item := func(i int32) vOperand { return vOperand{item: i} }
	ar := func(op byte, l, r vOperand) vOperand { return vOperand{item: -1, arith: &vArith{op: op, l: l, r: r}} }
	cnt := vOperand{item: eL, count: true}
	ops := []string{"<", "<=", ">", ">=", "is", "is not"}
	// 計算の項。a、b（0..3）、L の件数（0..2）、定数
	var side func(depth int) vOperand
	side = func(depth int) vOperand {
		if depth == 0 || rng.Intn(3) == 0 {
			switch rng.Intn(5) {
			case 0:
				return num(rng.Intn(5) - 1)
			case 1:
				return cnt
			case 2:
				return item(eB)
			}
			return item(eA)
		}
		// 割る項は、0にならないもの（2、3、b + 1）
		divisor := func() vOperand {
			if rng.Intn(2) == 0 {
				return num(rng.Intn(2) + 2)
			}
			return ar('+', item(eB), num(1))
		}
		switch rng.Intn(6) {
		case 4:
			return vOperand{item: -1, arith: &vArith{op: "fcr"[rng.Intn(3)], l: ar('/', side(depth-1), divisor()), r: vOperand{item: -1}}}
		case 5:
			return ar('%', side(depth-1), divisor())
		case 0:
			return ar('+', side(depth-1), side(depth-1))
		case 1:
			return ar('-', side(depth-1), side(depth-1))
		case 2:
			return ar('*', num(rng.Intn(3)+2), side(depth-1))
		}
		return ar('*', side(depth-1), side(depth-1))
	}
	arithLeaf := func() *fNode {
		for {
			l, r := side(2), side(1)
			if l.arith == nil && r.arith == nil {
				continue
			}
			f := c.compare(ops[rng.Intn(len(ops))], l, r, "")
			if len(c.errs) > 0 {
				c.errs = nil
				continue
			}
			return f
		}
	}
	// 一覧の要素の計算（any L.x * a > 1 など）
	quantLeaf := func() *fNode {
		x := item(eX)
		l := ar('*', x, side(1))
		if rng.Intn(2) == 0 {
			l = ar('+', x, side(1))
		}
		q := []string{"any", "all"}[rng.Intn(2)]
		c.inQuant++
		f := c.compare(ops[rng.Intn(len(ops))], l, num(rng.Intn(5)), q)
		c.inQuant--
		if len(c.errs) > 0 {
			// 定数だけになった式（L.x * 0）
			c.errs = nil
			f = c.compare("<=", item(eX), num(1), q)
		}
		return leaf(lit{kind: lQuant, all: q == "all", q: f, many: eL})
	}
	// 一覧の合計（sum L.x、sum L.x * a、sum L.x + 1）
	sumLeaf := func() *fNode {
		in := item(eX)
		switch rng.Intn(3) {
		case 1:
			in = ar('*', item(eX), item(eA))
		case 2:
			in = ar('+', item(eX), num(1))
		}
		l := vOperand{item: -1, arith: &vArith{op: 's', l: in, r: vOperand{item: -1}}}
		if rng.Intn(2) == 0 {
			l = ar('+', l, side(1))
		}
		f := c.compare(ops[rng.Intn(len(ops))], l, num(rng.Intn(8)), "")
		if len(c.errs) > 0 {
			t.Fatalf("式のエラー: %v", c.errs)
		}
		return f
	}
	var node func(depth int) *fNode
	node = func(depth int) *fNode {
		if depth == 0 || rng.Intn(3) == 0 {
			switch rng.Intn(6) {
			case 0, 1:
				return arithLeaf()
			case 2:
				return quantLeaf()
			case 3:
				return sumLeaf()
			}
			return g.leaf()
		}
		var ks []*fNode
		for i := 0; i < 2+rng.Intn(2); i++ {
			ks = append(ks, node(depth-1))
		}
		switch rng.Intn(3) {
		case 0:
			return fAndOf(ks...)
		case 1:
			return fOrOf(ks...)
		}
		return negNode(fAndOf(ks...), b)
	}
	sat, unsat := 0, 0
	for i := 0; i < 600; i++ {
		f := fAndOf(node(3), node(2), arithLeaf())
		want := enumerateSat(b, f)
		res := solveFormula(b, f)
		if res.status == solveUnknown {
			t.Fatalf("%d: unknown (why %d)\n%s", i, res.why, dumpNode(b, f))
		}
		if (res.status == solveSat) != want {
			t.Fatalf("%d: solve = %d, enumeration = %v\n%s", i, res.status, want, dumpNode(b, f))
		}
		if want {
			sat++
			asg, ok := modelAssignment(b, res.model)
			if !ok || !evalNode(b, f, asg, nil) {
				t.Fatalf("%d: the model does not satisfy the formula: %+v\n%s", i, res.model, dumpNode(b, f))
			}
		} else {
			unsat++
		}
	}
	if sat < 50 || unsat < 50 {
		t.Fatalf("偏った題材: sat %d, unsat %d", sat, unsat)
	}
	t.Logf("sat %d, unsat %d, 補助の項目 %d", sat, unsat, len(b.links))
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + itoa(n%10)
}

func TestSolveArith(t *testing.T) {
	const items = `item a: int 0..10 by 購入者
item b: int 0..10 by 購入者
item c: int 0..10 by 購入者
item u: int 0.. by 購入者
item v: int 0.. by 購入者
item 上限: int 0..20 of サーバー.商品
item 明細: many 0..3 of サーバー.カート {
  item 数: int 1..9 { example 3 }
  item 単価: int 0.. { example 100 }
}
rule 足りる(x: int, y: int) { x + y <= 上限 }
`
	cases := []struct {
		name, assumes string
		want          solveStatus
		model         string
	}{
		{"和", "assume a + b > 15\nassume a <= 6", solveSat, "a=6 b=10"},
		{"和の矛盾", "assume a + b > 20", solveUnsat, ""},
		{"和と差の制約", "assume a + b <= 3\nassume a >= 2\nassume b >= 2", solveUnsat, ""},
		{"同じ和の両側", "assume a + b <= 上限\nassume a + b > 上限", solveUnsat, ""},
		{"3つの和", "assume a + b + c is 30", solveSat, "a=10 b=10 c=10"},
		{"差", "assume a - b >= 9\nassume b >= 1", solveSat, "a=10 b=1"},
		{"定数倍", "assume 3 * a + b <= 4\nassume a >= 2", solveUnsat, ""},
		{"定数倍の割り切れ", "assume 2 * a is 2 * b + 1", solveUnsat, ""},
		{"積", "assume a * b is 7", solveSat, ""},
		{"積の素数", "assume a * b is 11", solveUnsat, ""},
		{"括弧", "assume (a + 1) * b is 12\nassume b >= 5", solveSat, "a=1 b=6"},
		{"2乗", "assume a * a is 50", solveUnsat, ""},
		{"rule の中の和", "assume 足りる(a, b)\nassume 上限 < 5\nassume a >= 3\nassume b >= 3", solveUnsat, ""},
		{"端の無い積", "assume u * v > 100", solveSat, ""},
		{"端の無い積を上から押さえる", "assume u * v <= 6\nassume u >= 2\nassume v >= 4", solveUnsat, ""},
		{"一覧の要素の積", "assume any 明細.数 * 明細.単価 > 500\nassume all 明細.単価 <= 60", solveSat, ""},
		{"一覧の要素の積の矛盾", "assume any 明細.数 * 明細.単価 > 500\nassume all 明細.単価 <= 50", solveUnsat, ""},
		{"件数の和", "assume count 明細 + a > 13", solveUnsat, ""},
		{"切り捨て", "assume floor(a / 3) is 3", solveSat, ""},
		{"切り捨ての範囲の外", "assume floor(a / 3) is 4", solveUnsat, ""},
		{"切り上げ", "assume ceil(a / 4) is 3\nassume a <= 9", solveSat, "a=9"},
		{"切り上げの範囲の外", "assume ceil(a / 4) is 4", solveUnsat, ""},
		{"四捨五入", "assume round(a / 4) is 3", solveSat, "a=10"},
		{"四捨五入の0.5", "assume round(a / 4) is 1\nassume a <= 1", solveUnsat, ""},
		{"余り", "assume a % 3 is 2\nassume a >= 9", solveUnsat, ""},
		{"余りの値", "assume a % 4 is 3\nassume a >= 5", solveSat, "a=7"},
		{"項目で割る", "assume floor(a / b) is 5\nassume b >= 2", solveSat, "a=10 b=2"},
		{"項目で割るの範囲の外", "assume floor(a / b) is 6\nassume b >= 2", solveUnsat, ""},
		{"和を割る", "assume floor((a + b) / 2) is 10", solveSat, "a=10 b=10"},
		{"合計", "assume sum 明細.数 > 20", solveSat, "count 明細=3"},
		{"合計の範囲の外", "assume sum 明細.数 > 27", solveUnsat, ""},
		{"0件の合計", "assume sum 明細.数 is 0", solveSat, "count 明細=0"},
		{"件数と合計", "assume count 明細 is 2\nassume sum 明細.数 is 1", solveUnsat, ""},
		{"積の合計", "assume sum 明細.単価 * 明細.数 > 2600\nassume all 明細.単価 <= 100", solveSat, ""},
		{"積の合計の範囲の外", "assume sum 明細.単価 * 明細.数 > 2700\nassume all 明細.単価 <= 100", solveUnsat, ""},
		{"any と合計", "assume any 明細.数 is 9\nassume sum 明細.数 <= 9", solveSat, "count 明細=1"},
		{"any と合計の矛盾", "assume any 明細.数 is 9\nassume sum 明細.数 <= 8", solveUnsat, ""},
		{"合計と外の項目", "assume sum 明細.数 + a is 30", solveSat, "a=3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, b := solveAssumes(t, items+c.assumes)
			if res.status != c.want {
				t.Fatalf("status = %d, want %d (why %d)", res.status, c.want, res.why)
			}
			if c.model != "" && res.model != nil {
				got := modelText(b, res.model)
				for _, w := range strings.Fields(c.model) {
					if !strings.Contains(" "+got+" ", " "+w+" ") {
						t.Fatalf("model = %q, want %q", got, c.model)
					}
				}
			}
		})
	}
	// 件数の上の端が写しの上限を超える一覧の合計は、上限を超える件数を調べず、解けなかったと返す
	t.Run("写しの上限を超える合計", func(t *testing.T) {
		res, b := solveAssumes(t, items+"item 行: many 0.. of サーバー.カート { item 数: int 1..9 { example 1 } }\nassume sum 行.数 > 100")
		if res.status != solveUnknown || res.why != whySum {
			t.Fatalf("res = %+v", res)
		}
		k := &vChecker{b: b}
		if got := k.whyOf(res); !strings.Contains(got, `the condition sums many "行", and only counts up to 8 were looked at`) {
			t.Fatalf("why = %q", got)
		}
	})
	// 1件の値だけで合計の上の端を超える any は、何件でも無い。超えない any は、解ける
	t.Run("1件で合計の端を超える", func(t *testing.T) {
		const many = "item 行: many 0.. of サーバー.カート { item 数: int 0..100 { example 1 } }\n"
		res, _ := solveAssumes(t, items+many+"assume sum 行.数 <= 99\nassume any 行.数 is 100")
		if res.status != solveUnsat {
			t.Fatalf("res = %+v", res)
		}
		if res, _ := solveAssumes(t, items+many+"assume sum 行.数 <= 99\nassume any 行.数 is 99"); res.status != solveSat {
			t.Fatalf("res = %+v", res)
		}
	})
	// 上の端の無い項目で「無い」を言い切れないときは、解けなかったと、端を書くべき項目を返す
	t.Run("端の無い項目で解けない", func(t *testing.T) {
		res, b := solveAssumes(t, items+"assume u >= 1\nassume u * u is 2 * (v * v)")
		if res.status != solveUnknown || res.why != whyUnbounded {
			t.Fatalf("res = %+v", res)
		}
		k := &vChecker{b: b}
		if got := k.whyOf(res); !strings.Contains(got, `"v" has no upper end`) {
			t.Fatalf("why = %q", got)
		}
	})
}

// after の to に計算を書ける。事後条件の値が範囲を出る値の組があれば、報告する。
func TestAfterArith(t *testing.T) {
	spec := strings.Replace(stateAssumeSpec, "after サーバー.外す is 外した { 使った回数 to 使った回数 - 1 }",
		"item 戻す数: int 1..2 by 利用者 { example 1; untested under \"画面\"; untested over \"画面\" }\n  after サーバー.外す is 外した { 使った回数 to 使った回数 - 戻す数 }", 1)
	f, perrs := syntax.Parse("a.furumospec", spec+"assume 使った回数 >= 1\n")
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		if !d.Note {
			found = found || strings.Contains(d.Msg, `"使った回数" can become -1, outside 0..3, when`)
		}
	}
	if !found {
		t.Fatalf("範囲の外の指摘が無い: %v", diags)
	}
	// 戻す数を使った回数以下に押さえれば、報告は消える
	f, _ = syntax.Parse("a.furumospec", strings.Replace(spec, "  after サーバー.外す", "  assume 戻す数 <= 使った回数\n  after サーバー.外す", 1))
	_, diags = Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note && strings.Contains(d.Msg, "can become") {
			t.Fatalf("押さえたのに指摘が出た: %s", d.Msg)
		}
	}
}

// 割り算の書き方の誤りと、割る項目が0になりうる行は、エラー。
func TestDivisionErrors(t *testing.T) {
	head := `actor 購入者
shape 中 { }
system 検査 as 中 {
  operation 確かめる query { result 通る; fail 通らない }
}
values V {
  item a: int 0..9 by 購入者 { example 1; untested under "欄"; untested over "欄" }
  item b: int 0..9 by 購入者 { example 1; untested under "欄"; untested over "欄" }
  item 明細: many 0..3 of 検査 { example count 1; item 金額: int 0..9; item 数: int 0..9 }
`
	for _, c := range []struct{ rows, want string }{
		{"  検査.確かめる is 通る when a / 2 > 1\n  検査.確かめる is 通らない when a <= 3\n", "write how to round the result of the division: floor(…), ceil(…), or round(…)"},
		{"  検査.確かめる is 通る when floor(a + 2) > 1\n  検査.確かめる is 通らない when a <= 3\n", "floor(…) takes a division. write it as floor(x / y)"},
		{"  検査.確かめる is 通る when floor(a / 0) > 1\n  検査.確かめる is 通らない when a <= 3\n", "a division is by a positive number or an item. found 0"},
		{"  検査.確かめる is 通る when floor(a / b) > 1\n  検査.確かめる is 通らない when floor(a / b) <= 1\n", `"b" can be 0 here, and the condition divides by it`},
		{"  検査.確かめる is 通る when a % b is 0\n  検査.確かめる is 通らない when a % b > 0\n", `"b" can be 0 here, and the condition divides by it`},
		{"  検査.確かめる is 通る when floor(a / count 明細) > 1\n  検査.確かめる is 通らない when floor(a / count 明細) <= 1\n", `"明細" can have 0 elements here, and the condition divides by its count`},
		{"  検査.確かめる is 通る when any floor(明細.金額 / 明細.数) > 1\n  検査.確かめる is 通らない when all floor(明細.金額 / 明細.数) <= 1\n", `"明細.数" can be 0 in an element of "明細", and the condition divides by it`},
		{"  assume floor(a / b) <= 5\n  検査.確かめる is 通る when a > 1\n  検査.確かめる is 通らない when a <= 1\n", `"b" can be 0 here, and the condition divides by it`},
	} {
		f, perrs := syntax.Parse("a.furumospec", head+c.rows+"}\n")
		if len(perrs) > 0 {
			t.Fatalf("構文のエラー: %v", perrs[0])
		}
		_, diags := Build([]*syntax.File{f})
		found := false
		for _, d := range diags {
			found = found || !d.Note && strings.Contains(d.Msg, c.want)
		}
		if !found {
			t.Errorf("%q が無い: %v", c.want, diags)
		}
	}
	// and の左で0を除けば、エラーにならない
	f, _ := syntax.Parse("a.furumospec", head+"  検査.確かめる is 通る when b >= 1 and floor(a / b) > 1\n  検査.確かめる is 通らない when b is 0 or floor(a / b) <= 1\n}\n")
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if strings.Contains(d.Msg, "can be 0 here") && strings.Contains(d.Msg, "b >= 1") {
			t.Errorf("0を除いた行でエラー: %s", d.Msg)
		}
	}
	n := 0
	for _, d := range diags {
		if strings.Contains(d.Msg, "can be 0 here") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("0になりうる指摘は、or で書いた行の1つだけのはず: %d %v", n, diags)
	}
}

// 0を除く条件を書けば、assume と一覧の要素の割り算も、エラーにならない。after の to の割り算は、到達する経路の条件のもとで調べる。
func TestDivisionGuarded(t *testing.T) {
	head := `actor 購入者
shape 中 { }
system 検査 as 中 {
  operation 確かめる query { result 通る; fail 通らない }
}
values V {
  item a: int 0..9 by 購入者 { example 1; untested under "欄"; untested over "欄" }
  item b: int 0..9 by 購入者 { example 1; untested under "欄"; untested over "欄" }
  item 明細: many 0..3 of 検査 { example count 1; item 金額: int 0..9; item 数: int 0..9 }
`
	for _, rows := range []string{
		"  assume b >= 1 and floor(a / b) <= 5\n  検査.確かめる is 通る when a > 1\n  検査.確かめる is 通らない when a <= 1\n",
		"  assume b >= 1\n  assume floor(a / b) <= 5\n  検査.確かめる is 通る when a > 1\n  検査.確かめる is 通らない when a <= 1\n",
		"  検査.確かめる is 通る when all 明細.数 >= 1 and any floor(明細.金額 / 明細.数) > 1\n  検査.確かめる is 通らない when any 明細.数 is 0 or all floor(明細.金額 / 明細.数) <= 1\n",
	} {
		f, perrs := syntax.Parse("a.furumospec", head+rows+"}\n")
		if len(perrs) > 0 {
			t.Fatalf("構文のエラー: %v", perrs[0])
		}
		_, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if !d.Note && strings.Contains(d.Msg, "can be 0") && !strings.Contains(rows, "or all floor") {
				t.Errorf("%s: %s", rows, d.Msg)
			}
		}
	}
	// after の to: 人数が0の経路があればエラー、assume で除けば通る
	spec := strings.Replace(stateAssumeSpec, "after サーバー.外す is 外した { 使った回数 to 使った回数 - 1 }",
		"item 人数: int 0..3 by 利用者 { example 1; untested under \"画面\"; untested over \"画面\" }\n  after サーバー.外す is 外した { 使った回数 to floor(使った回数 / 人数) }", 1)
	f, _ := syntax.Parse("a.furumospec", spec)
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || !d.Note && strings.Contains(d.Msg, `"人数" can be 0, and the expression of "使った回数" divides by it`)
	}
	if !found {
		t.Errorf("after の割り算の指摘が無い: %v", diags)
	}
	f, _ = syntax.Parse("a.furumospec", strings.Replace(spec, "  after サーバー.外す", "  assume 人数 >= 1\n  after サーバー.外す", 1))
	_, diags = Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note && strings.Contains(d.Msg, "can be 0") {
			t.Errorf("除いたのに指摘が出た: %s", d.Msg)
		}
	}
}

// 割り勘の題材。割る式と、定数の割る数は、置き換えて使う。
const splitSpec = `actor 利用者
shape 中 { }
system サーバー as 中 {
  decision 割れるか() {
    describe "割り勘の額が上限を超えないかを確かめる"
    result 割れる
    fail 上限を超える
  }
  entry 割る query by 利用者 {
    describe "割り勘の額を確かめる"
    call 割れるか() {
      when result 割れる { result 割れる }
      when fail 上限を超える { fail 上限を超える }
    }
  }
}
usecase 割り勘 {
  from サーバー.割る {
    case サーバー.割れるか is 割れる { scenario 割り勘できる }
    case サーバー.割れるか is 上限を超える { scenario 上限を超えると割り勘できない }
  }
}
values 割り勘 {
  item 合計金額: int 1..100000 by 利用者 { example 3000; untested under "画面"; untested over "画面" }
  item 人数: int 1..10 by 利用者 { example 3; untested under "画面"; untested over "画面" }
  item 単価: int 2..100 by 利用者 { example 3; untested under "画面"; untested over "画面" }
  item 数: int 2..10 by 利用者 { example 2; untested under "画面"; untested over "画面" }
  bound 上限額: int of サーバー { example 1000 }
  サーバー.割れるか is 割れる when 式 <= 上限額
  サーバー.割れるか is 上限を超える when 式 > 上限額
}
`

func splitRows(t *testing.T, expr string) string {
	t.Helper()
	src := splitSpec
	if lhs, rhs, ok := strings.Cut(expr, " <= "); ok {
		// 比べる相手も置き換える
		src = strings.NewReplacer("式 <= 上限額", expr, "式 > 上限額", lhs+" > "+rhs).Replace(src)
	}
	f, perrs := syntax.Parse("a.furumospec", strings.ReplaceAll(src, "式", expr))
	if len(perrs) > 0 {
		t.Fatalf("構文のエラー: %v", perrs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("%s: 検査のエラー: %v", expr, d)
		}
	}
	return renderValueTests(t, m)
}

// 割り算の値が境界にある組を、端数の切り替わりごとに1行にする（割り切れる組と、結果が変わる手前の組）。
// 積の式で、境界にちょうどなる組が無ければ、すぐ内側の組。余りの式は、余りの文。
func TestValueRowsDivisionEnds(t *testing.T) {
	for _, c := range []struct {
		expr string
		want []string
	}{
		{"ceil(合計金額 / 人数)", []string{
			"| 1-a | 合計金額を人数で割って切り上げた数が上限額と同じ。合計金額が人数で割り切れる | 1000 | 3000 | 3 |",
			"| 1-b | 合計金額を人数で割って切り上げた数が上限額と同じ。合計金額から1を引いた数が人数で割り切れる | 1000 | 2998 | 3 |",
		}},
		{"floor(合計金額 / 人数)", []string{
			"合計金額を人数で割って切り捨てた数が上限額と同じ。合計金額が人数で割り切れる | 1000 | 3000 | 3 |",
			"合計金額を人数で割って切り捨てた数が上限額と同じ。合計金額を人数で割った余りが人数より1小さい | 1000 | 3002 | 3 |",
		}},
		{"floor(合計金額 / 3)", []string{
			"合計金額を3で割って切り捨てた数が上限額と同じ。合計金額が3で割り切れる | 1000 | 3000 |",
			"合計金額を3で割って切り捨てた数が上限額と同じ。合計金額を3で割った余りが2 | 1000 | 3002 |",
		}},
		{"ceil(合計金額 / 3)", []string{
			"合計金額を3で割って切り上げた数が上限額と同じ。合計金額を3で割った余りが1 | 1000 | 2998 |",
		}},
		{"round(合計金額 / 4)", []string{
			"合計金額を4で割って四捨五入した数が上限額と同じ。合計金額を4で割った余りが2 | 1000 | 3998 |",
			"合計金額を4で割って四捨五入した数が上限額と同じ。合計金額を4で割った余りが1 | 1000 | 4001 |",
		}},
		{"合計金額 % 3 <= 1", []string{
			"| 合計金額を3で割った余りが1 | 3001 |",
			"| 合計金額が3で割り切れる | 3000 |",
			"| 合計金額を3で割った余りが2 | 2999 |",
		}},
	} {
		doc := splitRows(t, c.expr)
		for _, w := range c.want {
			if !strings.Contains(doc, w) {
				t.Errorf("%s: %q が出力に無い:\n%s", c.expr, w, doc)
			}
		}
	}
	// 使える額が7で、単価と数が2以上: 単価に数を掛けた数が7になる組は無い。すぐ内側（6）とすぐ外側（8）
	doc := splitRows(t, "単価 * 数 + 993")
	for _, w := range []string{
		"| 1-a | 単価に数を掛けた数が上限額より994小さい。数が2 | 1000 | 3 | 2 |",
		"| 2-a | 単価に数を掛けた数が上限額より992小さい | 1000 | 2 | 4 |",
	} {
		if !strings.Contains(doc, w) {
			t.Errorf("%q が出力に無い:\n%s", w, doc)
		}
	}
}
