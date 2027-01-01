package model

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
)

// ネットショップの題材（cmd/furumo/testdata/large-shop）を読む。置き換えがあれば、ファイルの中身を変えてから読む。
// 見本（samples/shop）の書き直しに左右されないように、題材を固定した。
func loadShopSample(t *testing.T, edit func(name, src string) string) *Model {
	t.Helper()
	paths, _ := filepath.Glob("../../cmd/furumo/testdata/large-shop/*.furumospec")
	sort.Strings(paths)
	var files []*syntax.File
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := string(src)
		if edit != nil {
			s = edit(filepath.Base(p), s)
		}
		f, errs := syntax.Parse(filepath.Base(p), s)
		if len(errs) > 0 {
			t.Fatalf("%s: %v", p, errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("検査のエラー: %v", d)
		}
	}
	return m
}

// テストデータの行を、テストで比べる文にする。1行に1つ。
func rowsText(m *Model, secs []vSectionRows) []string {
	var out []string
	for _, s := range secs {
		for bi, bo := range s.blocks {
			b := m.vals.groups[bi]
			k := &vChecker{vl: m.vals, b: b}
			for _, r := range bo.rows {
				c := s.cases[r.tcase]
				vals := "-"
				if r.model != nil {
					vals = k.modelText(r.model)
				}
				out = append(out, fmt.Sprintf("%s|%s|%s-%c|%s|%s", strings.Join(s.from.Path, "."), b.decl.Name, c.num, 'a'+r.sub, strings.Join(r.keys, ";"), vals))
			}
		}
	}
	return out
}

func TestValueRowsDump(t *testing.T) {
	if os.Getenv("VALROWS_DUMP") == "" {
		t.Skip()
	}
	m := loadShopSample(t, nil)
	if err := m.SetScope([]string{os.Getenv("VALROWS_DUMP")}); err != nil {
		t.Fatal(err)
	}
	for _, l := range rowsText(m, m.valueRows(nil)) {
		fmt.Println(l)
	}
}

// 「サーバーでカートに入れる」の節の行（見本と同じ形の題材）。境界の点、範囲の端、優先順位、境界の行の重ね、例のある境界を固めること。
// 境界の点は、成功のテストケース（4）を先に調べる（在庫数が1の点は、上限で止まる3ではなく、4に出る）。
// 在庫が無いテストケース（1）は state の値だけで決まる誤りなので、優先順位の行を出さない。
func TestValueRowsShopCart(t *testing.T) {
	m := loadShop(t, nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range rowsText(m, m.valueRows(nil)) {
		if strings.HasPrefix(l, "サーバー.入れる|") {
			got = append(got, strings.TrimPrefix(l, "サーバー.入れる|"))
		}
	}
	want := []string{
		`カートの数|2-a|境界|在庫数 = 0;範囲の端|在庫数 min|"在庫数" is 0 and "カートの上限" is 99`,
		`カートの数|2-b|優先順位|データベース.カートの上限を確かめる is 上限に達している|"在庫数" is 0 and "カートの上限" is 99 and "カートの数" is 99`,
		`カートの数|3-a|境界|カートの上限 - カートの数 = 0;範囲の端|カートの数 max|"在庫数" is 10 and "カートの上限" is 99 and "カートの数" is 99`,
		`カートの数|3-b|優先順位|データベース.在庫と数を比べる is 在庫が足りない|"カートの上限" is 99 and "在庫数" is 10 and "カートの数" is 99`,
		`カートの数|4-a|境界|在庫数 = 1;境界|カートの数 - 在庫数 = -1;範囲の端|カートの数 min|"カートの上限" is 99 and "在庫数" is 1 and "カートの数" is 0`,
		`カートの数|4-b|境界|カートの上限 - カートの数 = 1|"カートの上限" is 99 and "在庫数" is 99 and "カートの数" is 98`,
		`カートの数|4-c|組み合わせ|在庫数 = 1 inside, カートの数 - 在庫数 = -1 inside, カートの上限 - カートの数 = 1 inside|"カートの上限" is 99 and "在庫数" is 10 and "カートの数" is 1`,
		`カートの数|4-d|組み合わせ|在庫数 = 1 inside, カートの数 - 在庫数 = -1 inside, カートの上限 - カートの数 = 1|"カートの上限" is 99 and "在庫数" is 100 and "カートの数" is 98`,
		`カートの数|5-a|境界|カートの数 - 在庫数 = 0|"カートの上限" is 99 and "在庫数" is 10 and "カートの数" is 10`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("行が違う:\n%s", strings.Join(got, "\n"))
	}
}

// 同じ入力からは、同じ行が出る（並行に導いても、実行のたびに同じ）。
func TestValueRowsDeterministic(t *testing.T) {
	m := loadShop(t, nil)
	for _, scope := range [][]string{nil, {"サーバー"}} {
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		a := strings.Join(rowsText(m, m.valueRows(nil)), "\n")
		for i := 0; i < 3; i++ {
			if b := strings.Join(rowsText(m, m.valueRows(nil)), "\n"); a != b {
				t.Fatalf("範囲 %v: 2回目の行が違う", scope)
			}
		}
		if a == "" {
			t.Errorf("範囲 %v: 行が無い", scope)
		}
	}
}

// 行の鍵は、関係の無い変更では変わらない。変えた条件に関わる鍵だけが変わる。
// テストコードは、シナリオの名前と鍵の組で参照するので、その組で比べる。
func TestValueRowKeysStable(t *testing.T) {
	// 節ごとの、ブロックとシナリオと鍵の組
	keys := func(edit func(name, src string) string) map[string]map[string]bool {
		m := loadShop(t, edit)
		if err := m.SetScope([]string{"サーバー"}); err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]bool{}
		for _, s := range m.valueRows(nil) {
			sec := strings.Join(s.from.Path, ".")
			if out[sec] == nil {
				out[sec] = map[string]bool{}
			}
			for bi, bo := range s.blocks {
				for _, r := range bo.rows {
					for _, k := range r.keys {
						out[sec][m.vals.groups[bi].decl.Name+"|"+s.cases[r.tcase].scen.Name+"|"+k] = true
					}
				}
			}
		}
		return out
	}
	diff := func(a, b map[string]bool) []string {
		var out []string
		for k := range a {
			if !b[k] {
				out = append(out, "-"+k)
			}
		}
		for k := range b {
			if !a[k] {
				out = append(out, "+"+k)
			}
		}
		sort.Strings(out)
		return out
	}
	replace := func(file, old, new string) func(name, src string) string {
		return func(name, src string) string {
			if name != file {
				return src
			}
			if !strings.Contains(src, old) {
				t.Fatalf("%s に %q が無い", file, old)
			}
			return strings.Replace(src, old, new, 1)
		}
	}
	base := keys(nil)
	// 使われない項目を足す: どの鍵も変わらない
	added := keys(replace("values-cart.furumospec", "  item 変える商品:", "  item 備考の数: int 0..5 of サーバー.カート\n  item 変える商品:"))
	for sec := range base {
		if d := diff(base[sec], added[sec]); len(d) > 0 {
			t.Errorf("項目を足すと、%s の鍵が変わった: %v", sec, d)
		}
	}
	// ほかのブロックの例を変える: カートの数のブロックの鍵は変わらない
	other := keys(replace("values-cart.furumospec", "example 3 }", "example 5 }"))
	for sec := range base {
		for _, k := range diff(base[sec], other[sec]) {
			if strings.Contains(k, "カートの数|") {
				t.Errorf("ほかのブロックを変えると、%s の鍵が変わった: %s", sec, k)
			}
		}
	}
	// 境界の定数を変える: 変えた比べる式を通らない節の鍵は、変わらない。通る節でも、変わるのは、
	// 変えた式を元に持つ鍵と、その式で置き場所の変わった鍵（同じ節の、ほかのシナリオへ移る）だけ
	changed := keys(func(name, src string) string {
		if name != "values-cart.furumospec" {
			return src
		}
		src = strings.Replace(src, "when カートの数 + 1 <= 在庫数", "when カートの数 + 2 <= 在庫数", 1)
		return strings.Replace(src, "when カートの数 + 1 > 在庫数", "when カートの数 + 2 > 在庫数", 1)
	})
	touches := func(k string) bool {
		return strings.Contains(k, "カートの数 - 在庫数") || strings.Contains(k, "在庫と数を比べる")
	}
	n := 0
	for sec := range base {
		d := diff(base[sec], changed[sec])
		affected := false
		for k := range base[sec] {
			affected = affected || touches(k)
		}
		if !affected {
			if len(d) > 0 {
				t.Errorf("変えた式を通らない節 %s の鍵が変わった: %v", sec, d)
			}
			continue
		}
		// シナリオを外した鍵の集合で、変えた式に関わらない鍵が、消えたり増えたりしない
		strip := func(m map[string]bool) map[string]bool {
			out := map[string]bool{}
			for k := range m {
				parts := strings.SplitN(k, "|", 3)
				out[parts[0]+"|"+parts[2]] = true
			}
			return out
		}
		for _, k := range diff(strip(base[sec]), strip(changed[sec])) {
			n++
			if !touches(k) {
				t.Errorf("%s で、変えた式に関わらない鍵が消えたか増えた: %s", sec, k)
			}
		}
	}
	if n == 0 {
		t.Fatal("定数を変えても、鍵が変わらない")
	}
}

// 行の値の組を、等号の条件の and にする。
func modelNode(m *vModel) *fNode {
	var parts []*fNode
	for _, a := range m.ints {
		parts = append(parts, leaf(lit{kind: lDiff, x: a.ref, y: zeroRef, c: a.v}), leaf(lit{kind: lDiff, x: zeroRef, y: a.ref, c: -a.v}))
	}
	for _, a := range m.enums {
		parts = append(parts, leaf(lit{kind: lEnum, x: a.ref, set: 1 << uint(a.v)}))
	}
	return fAndOf(parts...)
}

// 行の値は、そのテストケースの経路の条件を満たす。境界の行の1つ外の点は、ほかのテストケースの行に出る。
// 題材の分岐点で作ったテストケースの組（分岐点ごとに、分岐先を分け尽くす）。組ごとに、1つのブロックの分岐点。
func TestValueRowsSatisfyAndNeighbor(t *testing.T) {
	m := loadShop(t, nil)
	vl := m.vals
	hit := func(label, dest string) pathHit {
		for i, pt := range vl.points {
			if pt.label == label {
				d := indexOf(pt.dests, dest)
				if d < 0 {
					t.Fatalf("%s に %s が無い", label, dest)
				}
				return pathHit{point: int32(i), dests: 1 << uint(d)}
			}
		}
		t.Fatalf("分岐点 %s が無い", label)
		return pathHit{}
	}
	sets := [][]vRowCase{
		{
			{paths: [][]pathHit{{hit("商品.在庫", "無い")}}},
			{paths: [][]pathHit{{hit("商品.在庫", "有る"), hit("データベース.カートの上限を確かめる", "上限に達している")}}},
			{paths: [][]pathHit{{hit("商品.在庫", "有る"), hit("データベース.カートの上限を確かめる", "まだ入る"), hit("データベース.在庫と数を比べる", "足りる")}}, success: true},
			{paths: [][]pathHit{{hit("商品.在庫", "有る"), hit("データベース.カートの上限を確かめる", "まだ入る"), hit("データベース.在庫と数を比べる", "在庫が足りない")}}},
		},
		{
			{paths: [][]pathHit{{hit("カート.中身", "空")}}},
			{paths: [][]pathHit{{hit("カート.中身", "有る"), hit("データベース.カートの数を確かめる", "変えられる")}}, success: true},
			{paths: [][]pathHit{{hit("カート.中身", "有る"), hit("データベース.カートの数を確かめる", "在庫が足りない")}}},
			{paths: [][]pathHit{{hit("カート.中身", "有る"), hit("データベース.カートの数を確かめる", "カートに無い")}}},
		},
	}
	rank, _ := m.valueRanks()
	for si, cases := range sets {
		bi := int(vl.points[cases[0].paths[0][0].point].block)
		b := vl.blocks[bi]
		out := deriveValueRows(vl, b, cases, rank[bi], false)
		if len(out.unsolved) > 0 {
			t.Fatalf("組 %d: 解けなかった", si)
		}
		d := &rowDeriver{k: &vChecker{vl: vl, b: b}}
		d.conds = make([][]vDestCond, len(vl.points))
		for _, p := range b.points {
			d.conds[p] = d.k.conds(vl.points[p])
		}
		for _, r := range out.rows {
			if r.model == nil {
				continue
			}
			f, _, _ := d.pathCond(cases[r.tcase].paths[0])
			if f != nil && d.k.solve(d.k.withAssumes(fAndOf(f, modelNode(r.model)))).status != solveSat {
				t.Errorf("組 %d: テストケース %d の行 %s の値が、経路の条件を満たさない", si, r.tcase, strings.Join(r.keys, ";"))
			}
		}
		// 境界の行の1つ外
		for _, r := range out.rows {
			if r.aim != aimBound {
				continue
			}
			for _, c := range r.cites {
				if c.kind != citeAtom || c.atom.quant >= 0 {
					continue
				}
				l := c.atom.l
				out1 := lit{kind: lDiff, x: l.y, y: l.x, c: -l.c - 1} // x - y = c + 1
				// 項目の範囲外の点（カートの数が上限より1大きい）は、どのテストケースにも入らない
				if d.k.solve(d.k.withAssumes(fAndOf(leaf(out1), leaf(eqLit(out1))))).status != solveSat {
					continue
				}
				found := false
				for _, o := range out.rows {
					if o.tcase != r.tcase && o.model != nil && atomHolds(o.model, out1) && atomHolds(o.model, eqLit(out1)) {
						found = true
					}
				}
				if !found {
					t.Errorf("組 %d: %s の1つ外の点の行が、ほかのテストケースに無い", si, atomText(b, c.atom))
				}
			}
		}
	}
}

func buildModel(t *testing.T, srcs ...string) *Model {
	t.Helper()
	var files []*syntax.File
	for i, src := range srcs {
		f, errs := syntax.Parse(string(rune('a'+i))+".furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m, _ := Build(files)
	return m
}

// 境界の点が3つ以上ある成功の経路では、境界どうしの組を、組み合わせの行で覆う。
func TestValueRowsCombos(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item a: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 1 }
  item b: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 1 }
  item c: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 1 }
  item x: int 0..9 of サーバー.商品 { example 5 }
  item y: int 0..9 of サーバー.商品 { example 5 }
  item z: int 0..9 of サーバー.商品 { example 5 }
  データベース.在庫と数を比べる is 足りる when a <= x and b <= y and c <= z
  データベース.在庫と数を比べる is 在庫が足りない when a > x or b > y or c > z
}`)
	vl := m.vals
	b := vl.blocks[0]
	var ok pathHit
	for i, pt := range vl.points {
		if pt.label == "データベース.在庫と数を比べる" {
			ok = pathHit{point: int32(i), dests: 1}
		}
	}
	out := deriveValueRows(vl, b, []vRowCase{{paths: [][]pathHit{{ok}}, success: true}}, nil, false)
	var bounds, combos int
	type lv struct{ a, b, c bool }
	var seen []lv
	for _, r := range out.rows {
		v := func(name string) int64 {
			for _, a := range r.model.ints {
				if b.items[a.ref.item].name == name {
					return a.v
				}
			}
			return -1
		}
		seen = append(seen, lv{v("a") == v("x"), v("b") == v("y"), v("c") == v("z")})
		// 組み合わせの行が等号の水準とした因子は、値の組で等号が成り立つ（不等式の片側だけで決めない）
		for _, c := range r.cites {
			for i, at := range c.atoms {
				if c.levels[i] && !(atomHolds(r.model, at.l) && atomHolds(r.model, eqLit(at.l))) {
					t.Errorf("組み合わせの行の等号の水準 %s が、値の組で成り立たない", atomText(b, at))
				}
			}
		}
		switch r.aim {
		case aimBound:
			bounds++
		case aimCombo:
			combos++
		}
	}
	if bounds != 3 || combos == 0 {
		t.Fatalf("境界 %d、組み合わせ %d", bounds, combos)
	}
	// 2つの因子の、等号の点どうしの組が、どれかの行にある
	pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}}
	for _, p := range pairs {
		found := false
		for _, s := range seen {
			l := []bool{s.a, s.b, s.c}
			if l[p[0]] && l[p[1]] {
				found = true
			}
		}
		if !found {
			t.Errorf("因子 %v の等号の点どうしの組が無い", p)
		}
	}
	// 同じ入力から、同じ行
	again := deriveValueRows(vl, b, []vRowCase{{paths: [][]pathHit{{ok}}, success: true}}, nil, false)
	text := func(rs []vValRow) string {
		var ss []string
		k := &vChecker{vl: vl, b: b}
		for _, r := range rs {
			ss = append(ss, strings.Join(r.keys, ";")+" "+k.modelText(r.model))
		}
		return strings.Join(ss, "\n")
	}
	if text(again.rows) != text(out.rows) {
		t.Error("2回目の行が違う")
	}
}

// テストデータの行を導く時間を測る（VALROWS_TIME にfurumospecのディレクトリ）。検査を除き、導く処理だけ。
func TestValueRowsTime(t *testing.T) {
	dir := os.Getenv("VALROWS_TIME")
	if dir == "" {
		t.Skip()
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
	sort.Strings(paths)
	var files []*syntax.File
	for _, p := range paths {
		src, _ := os.ReadFile(p)
		f, errs := syntax.Parse(filepath.Base(p), string(src))
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		files = append(files, f)
	}
	m, _ := Build(files)
	var scopes [][]string
	scopes = append(scopes, nil)
	for _, name := range sortedKeys(m.Systems) {
		if m.hasContent(m.Systems[name]) {
			scopes = append(scopes, []string{name})
		}
	}
	for _, sc := range scopes {
		if err := m.SetScope(sc); err != nil {
			t.Fatal(err)
		}
		// テスト仕様書を作るときにも行う処理（テストケースにまとめる）の時間を、別に測る
		start := time.Now()
		for _, sq := range m.seqs {
			if !m.calledInside(sq.from) && m.listed(sq.scen) {
				m.casesWithPaths(sq)
			}
		}
		base := time.Since(start)
		start = time.Now()
		secs := m.valueRows(nil)
		el := time.Since(start)
		rows := 0
		for _, s := range secs {
			for _, b := range s.blocks {
				rows += len(b.rows)
			}
		}
		fmt.Printf("scope %v: %d sections, %d rows, total %v, of which grouping test cases %v\n", sc, len(secs), rows, el, base)
	}
}

const rowsDeliverySpec = `actor 購入者
shape 中 { }
system 入力の検査 as 中 {
  operation 届け先を確かめる query { result 正しい; fail 郵便番号が正しくない; fail 氏名が正しくない }
}
values 届け先 {
  item 郵便番号: text 0..20 by 購入者 { example "100-0001" }
  item 氏名: text 0..200 by 購入者 { example "山田花子" }
  rule 郵便番号の形(値: text) {
    describe "3桁の数字、ハイフン（省いてよい）、4桁の数字"
    値 matches "[0-9]{3}-?[0-9]{4}"
  }
  rule 実在する(値: text) {
    describe "日本郵便の郵便番号の一覧にある"
    requires 郵便番号の形(値)
    example "100-0001"
    example "1000001"
    example not "999-9999"
  }
  rule 氏名の形(値: text) {
    describe "1文字から50文字。改行を含まない"
    値 matches ".{1,50}"
  }
  入力の検査.届け先を確かめる is 正しい when 実在する(郵便番号) and 氏名の形(氏名)
  入力の検査.届け先を確かめる is 郵便番号が正しくない when not 実在する(郵便番号)
  入力の検査.届け先を確かめる is 氏名が正しくない when not 氏名の形(氏名)
  priority 入力の検査.届け先を確かめる: 郵便番号が正しくない, 氏名が正しくない
}
`

// 文字列の項目の行。例を元に、正規表現の自動機械で確かめながら変えた文字列を、入る分岐先のテストケースに出す。
func TestValueRowsText(t *testing.T) {
	m := buildModel(t, rowsDeliverySpec)
	vl := m.vals
	b := vl.blocks[0]
	var pt int32 = -1
	for i, p := range vl.points {
		if p.label == "入力の検査.届け先を確かめる" {
			pt = int32(i)
		}
	}
	if pt < 0 {
		t.Fatal("分岐点が無い")
	}
	var cases []vRowCase
	for d := range vl.points[pt].dests {
		cases = append(cases, vRowCase{paths: [][]pathHit{{{point: pt, dests: 1 << uint(d)}}}, success: d == 0})
	}
	out := deriveValueRows(vl, b, cases, nil, false)
	var got []string
	for _, r := range out.rows {
		var vs []string
		for _, x := range r.model.texts {
			vs = append(vs, fmt.Sprintf("%s=%q", b.items[x.item].name, x.s))
		}
		got = append(got, fmt.Sprintf("%s %s %s", vl.points[pt].dests[r.tcase], strings.Join(r.keys, ";"), strings.Join(vs, " ")))
	}
	text := strings.Join(got, "\n")
	t.Log("\n" + text)
	for _, w := range []string{
		`正しい 範囲の端|氏名 len min /.{1,50}/ 郵便番号="100-0001" 氏名="山"`,
		`郵便番号が正しくない 無効な値|郵便番号 empty 郵便番号=""`,
		`郵便番号が正しくない 無効な値|郵便番号 example not 実在する 郵便番号="999-9999"`,
		`氏名が正しくない 無効な値|氏名 one less /.{1,50}/ 郵便番号="100-0001" 氏名=""`,
		`正しい 範囲の端|郵便番号 len min /[0-9]{3}-?[0-9]{4}/ 氏名="山田花子" 郵便番号="1000001"`,
	} {
		if !strings.Contains(text, w) {
			t.Errorf("行 %q が無い", w)
		}
	}
	// 当てはまる文字列と当てはまらない文字列が、Goの regexp でも同じ
	for _, r := range out.rows {
		for _, x := range r.model.texts {
			if b.items[x.item].name != "氏名" {
				continue
			}
			ok := regexp.MustCompile(`^(?:.{1,50})$`).MatchString(x.s)
			if ok != (vl.points[pt].dests[r.tcase] != "氏名が正しくない") {
				t.Errorf("氏名 %q の行き先 %s が、Goの regexp と合わない", x.s, vl.points[pt].dests[r.tcase])
			}
		}
	}
}

// 日付の足し引きを含む比べる式には、月末、うるう日、年またぎ、0時またぎの行が付く。足し引きの無い比較には付かない。
func TestValueRowsDateAspects(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 届いた日: date of サーバー.商品 { example 2027-01-15 }
  item 申し込んだ日: date by 購入者 { example 2027-01-20 }
  item 開始: datetime minute of サーバー.商品 { example 2027-01-20T10:00 }
  item 申し込んだ日時: datetime minute by 購入者 { example 2027-01-18T09:00 }
  item 有効期限: month by 購入者 { example 2028-01 }
  item 注文した月: month of environment { example 2027-01 }
  データベース.在庫と数を比べる is 足りる when 申し込んだ日 <= 届いた日 + 30 day and 申し込んだ日時 <= 開始 - 24 hour and 有効期限 >= 注文した月
  データベース.在庫と数を比べる is 在庫が足りない when 申し込んだ日 > 届いた日 + 30 day or 申し込んだ日時 > 開始 - 24 hour or 有効期限 < 注文した月
}`)
	vl := m.vals
	b := vl.blocks[0]
	var pt int32 = -1
	for i, p := range vl.points {
		if p.label == "データベース.在庫と数を比べる" {
			pt = int32(i)
		}
	}
	out := deriveValueRows(vl, b, []vRowCase{{paths: [][]pathHit{{{point: pt, dests: 1}}}, success: true}}, nil, false)
	k := &vChecker{vl: vl, b: b}
	var got []string
	for _, r := range out.rows {
		if r.aim == aimAspect {
			got = append(got, strings.Join(r.keys, ";")+" "+k.modelText(r.model))
		}
	}
	text := strings.Join(got, "\n")
	for _, w := range []string{
		`monthend "届いた日" is 2027-01-31 and "申し込んだ日" is 2027-03-02`,
		`leapday "届いた日" is 2028-02-28 and "申し込んだ日" is 2028-03-29`,
		`newyear "届いた日" is 2027-12-31 and "申し込んだ日" is 2028-01-30`,
		`midnight "届いた日" is 2027-01-15 and "申し込んだ日" is 2027-01-20 and "開始" is 2027-01-19T23:59 and "申し込んだ日時" is 2027-01-18T23:59`,
	} {
		if !strings.Contains(text, w) {
			t.Errorf("観点の行 %q が無い:\n%s", w, text)
		}
	}
	if strings.Contains(text, "観点|有効期限") || strings.Contains(text, "注文した月 - 有効期限") {
		t.Errorf("足し引きの無い比較に、観点の行が付いた:\n%s", text)
	}
}

// 例の無い境界は、境界との差が決まっている項目を差で書き、ほかの項目には、行が成り立つ境界の条件を添える。
func TestValueRowsBoundWithoutExample(t *testing.T) {
	m := loadShop(t, func(name, src string) string {
		if name != "values-cart.furumospec" {
			return src
		}
		return strings.Replace(src, " { example 99 }", "", 1)
	})
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range m.valueRows(nil) {
		if strings.Join(s.from.Path, ".") != "サーバー.入れる" {
			continue
		}
		b := s.blocks[0]
		blk := m.vals.blocks[0]
		for _, r := range b.rows {
			var parts []string
			for _, rl := range r.rels {
				parts = append(parts, fmt.Sprintf("%s=%s%+d", blk.items[rl.item].name, blk.items[rl.bound].name, rl.c))
			}
			for _, p := range r.premises {
				if p.x.item >= 0 {
					parts = append(parts, fmt.Sprintf("%s<=%d", blk.items[p.x.item].name, p.c))
				} else {
					parts = append(parts, fmt.Sprintf("%s>=%d", blk.items[p.y.item].name, -p.c))
				}
			}
			got = append(got, s.cases[r.tcase].num+" "+r.aim.String()+" "+strings.Join(parts, " "))
		}
	}
	text := strings.Join(got, "\n")
	for _, w := range []string{
		"3 境界 カートの数=カートの上限+0",
		"4 境界 カートの数=カートの上限-1 カートの上限>=1 カートの上限<=10",
		"5 境界 カートの上限>=11",
	} {
		if !strings.Contains(text, w) {
			t.Errorf("行 %q が無い:\n%s", w, text)
		}
	}
}

// 入れる整数の範囲の1つ外は、処理する分岐があれば、その分岐先のテストケースに、無効な値の行として出る。
func TestValueRowsOutside(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item 在庫数: int 0.. of サーバー.商品 { example 10 }
  item 新しい数: int 1..99 by 購入者 { untested over "欄が99まで"; example 3 }
  データベース.在庫と数を比べる is 足りる when 新しい数 <= 在庫数
  データベース.在庫と数を比べる is 在庫が足りない when 新しい数 > 在庫数 or 新しい数 < 1
}`)
	vl := m.vals
	b := vl.blocks[0]
	var pt int32 = -1
	for i, p := range vl.points {
		if p.label == "データベース.在庫と数を比べる" {
			pt = int32(i)
		}
	}
	cases := []vRowCase{
		{paths: [][]pathHit{{{point: pt, dests: 1}}}, success: true},
		{paths: [][]pathHit{{{point: pt, dests: 2}}}},
	}
	out := deriveValueRows(vl, b, cases, nil, false)
	k := &vChecker{vl: vl, b: b}
	found := false
	for _, r := range out.rows {
		if r.aim == aimInvalid {
			if r.tcase != 1 || !strings.Contains(k.modelText(r.model), `"新しい数" is 0`) || strings.Join(r.keys, ";") != "無効な値|新しい数 under" {
				t.Errorf("無効な値の行: %d %v %s", r.tcase, r.keys, k.modelText(r.model))
			}
			found = true
		}
	}
	if !found {
		t.Error("無効な値の行が無い")
	}
}

// テストデータの行のテストの題材を読む。edit は、値のブロックを "values-cart.furumospec" という名前で受け取る。
func loadShop(t *testing.T, edit func(name, src string) string) *Model {
	t.Helper()
	if edit == nil {
		return loadRowsShop(t, nil)
	}
	return loadRowsShop(t, func(src string) string { return edit("values-cart.furumospec", src) })
}

// トップレベルの項目でつながった2つのブロックの分岐は、テストケースごとに1つの値の組で解く。
func TestValueRowsAcrossBlocks(t *testing.T) {
	m := buildModel(t, valuesShop+valuesUsecase, `item 在庫数: int 0.. of サーバー.商品 { example 10 }
values a {
  商品.在庫 is 無い when 在庫数 is 0
  商品.在庫 is 有る when 在庫数 >= 1
}
values b {
  データベース.在庫と数を比べる is 足りる when 在庫数 <= 5
  データベース.在庫と数を比べる is 在庫が足りない when 在庫数 >= 6
}`)
	if len(m.vals.groups) != 1 || m.vals.groups[0].decl.Name != "a, b" {
		t.Fatalf("groups = %d", len(m.vals.groups))
	}
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	lines := rowsText(m, m.valueRows(nil))
	n := 0
	for _, l := range lines {
		// 入れる（有る、足りる）の行の在庫数は、1から5
		if strings.Contains(l, "|a, b|") && strings.Contains(l, "|3-") {
			n++
			ok := false
			for v := 1; v <= 5; v++ {
				ok = ok || strings.Contains(l, fmt.Sprintf("\"在庫数\" is %d", v))
			}
			if !ok {
				t.Errorf("在庫数が1から5でない: %s", l)
			}
		}
	}
	if n == 0 {
		t.Fatalf("行が無い: %q", lines)
	}
}

// 文字列の untested min と under は、文字の数の下の端の文字列と、1文字足りない文字列の行を外す。
func TestValueRowsTextUntested(t *testing.T) {
	spec := strings.Replace(rowsDeliverySpec, `item 氏名: text 0..200 by 購入者 { example "山田花子" }`, `item 氏名: text 0..200 by 購入者 { untested min "x"; untested under "y"; example "山田花子" }`, 1)
	m := buildModel(t, spec)
	vl := m.vals
	var pt int32 = -1
	for i, p := range vl.points {
		if p.label == "入力の検査.届け先を確かめる" {
			pt = int32(i)
		}
	}
	var cases []vRowCase
	for d := range vl.points[pt].dests {
		cases = append(cases, vRowCase{paths: [][]pathHit{{{point: pt, dests: 1 << uint(d)}}}, success: d == 0})
	}
	var keys []string
	for _, r := range deriveValueRows(vl, vl.blocks[0], cases, nil, false).rows {
		keys = append(keys, r.keys...)
	}
	text := strings.Join(keys, "\n")
	for _, bad := range []string{"氏名 len min", "氏名 one less"} {
		if strings.Contains(text, bad) {
			t.Errorf("外した行 %q がある:\n%s", bad, text)
		}
	}
	if !strings.Contains(text, "氏名 len max") {
		t.Errorf("上の端の行が無い:\n%s", text)
	}
}

// or の片方の枝の比べる式は、値の組がもう片方の枝に入ると、等号の点の外側になる。組み合わせの行は、
// それを等号の水準と数えない（x - y <= c の逆の向きだけでは決めない）。
func TestValueRowsComboLevelsWithOr(t *testing.T) {
	m := buildModel(t, valuesShop, `values V {
  item a: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 9 }
  item b: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 1 }
  item c: int 0..9 by 購入者 { untested under "欄"; untested over "欄"; example 1 }
  item y: int 0..9 of サーバー.商品 { example 5 }
  item z: int 0..9 of サーバー.商品 { example 5 }
  データベース.在庫と数を比べる is 足りる when (a <= 2 or a >= 7) and b <= y and c <= z
  データベース.在庫と数を比べる is 在庫が足りない when (a > 2 and a < 7) or b > y or c > z
}`)
	vl := m.vals
	b := vl.blocks[0]
	var ok pathHit
	for i, pt := range vl.points {
		if pt.label == "データベース.在庫と数を比べる" {
			ok = pathHit{point: int32(i), dests: 1}
		}
	}
	out := deriveValueRows(vl, b, []vRowCase{{paths: [][]pathHit{{ok}}, success: true}}, nil, false)
	combos := 0
	for _, r := range out.rows {
		for _, c := range r.cites {
			if c.kind == citeCombo {
				combos++
			}
			for i, at := range c.atoms {
				if c.levels[i] && !(atomHolds(r.model, at.l) && atomHolds(r.model, eqLit(at.l))) {
					t.Errorf("組み合わせの行の等号の水準 %s が、値の組で成り立たない", atomText(b, at))
				}
			}
		}
	}
	if combos == 0 {
		t.Fatal("組み合わせの行が無い")
	}
}

// 同じ priority の後ろの分岐先は、満たせるものを全部、優先の行にする。ほかの候補は、最初に満たせた1つ。
func TestPrioRowsSamePriority(t *testing.T) {
	m := buildModel(t, `actor 購入者
shape 中 { }
system 検査 as 中 {
  operation 確かめる query { result 通る; fail 甲; fail 乙; fail 丙 }
}
values V {
  item x: int 0..9 by 購入者 { example 0 }
  item y: int 0..9 by 購入者 { example 0 }
  item z: int 0..9 by 購入者 { example 0 }
  検査.確かめる is 通る when x is 0 and y is 0 and z is 0
  検査.確かめる is 甲 when x > 0
  検査.確かめる is 乙 when y > 0
  検査.確かめる is 丙 when z > 0
  priority 検査.確かめる: 甲, 乙, 丙
}
`)
	vl := m.vals
	b := vl.blocks[0]
	pt := b.points[0]
	hit := func(d int) pathHit { return pathHit{point: pt, dests: 1 << uint(d)} }
	count := func(same int) int {
		c := vRowCase{paths: [][]pathHit{{hit(1)}}, ownCond: true, own: hit(1), prio: []pathHit{hit(2), hit(3)}, prioSame: same}
		n := 0
		for _, r := range deriveValueRows(vl, b, []vRowCase{c}, nil, false).rows {
			if r.aim == aimPrio {
				n++
			}
		}
		return n
	}
	if n := count(2); n != 2 {
		t.Errorf("同じ priority の組の行 = %d、want 2", n)
	}
	if n := count(0); n != 1 {
		t.Errorf("ほかの候補の行 = %d、want 1", n)
	}
}
