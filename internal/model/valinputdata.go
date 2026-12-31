package model

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 見る範囲のテストデータの、入力欄に入れる値の表（2026-12-29）。
//
// 見る範囲が入力欄を持つ system（アプリ）のとき、サーバーが返す結果は事前条件で準備する。値の条件がサーバーの decision に
// だけあると、範囲の中の行は1つも導かれず、テスト仕様書の「…の欄に…を入れる」の値が、どの文書にも無かった。
// この表は、値を入れる手順のあるテストケースごとに、入力欄のデータ項目の値を1つ出す。値は、そのテストケースでサーバーが返す
// 結果（事前条件）に合う値。結果が値を決めないテストケースは、例の値。境界値の行は出さない（境界値はサーバーの範囲のテスト）。

const inputDataText = "入力欄に入れる値。サーバーが返す結果は事前条件で準備するので、結果に合う値を入れる。テスト条件の列は、そのテストケースでサーバーが返す結果。結果が値を決めないテストケースは例の値を入れる。テスト条件と値が同じテストケースは1行にまとめ、番号を全部並べる。"

// 節 s の、入力欄のデータ項目の表と、入れる値の表と、表に載せたテストケースの数（行をまとめる前の数）。値を入れる手順のある
// テストケースが無ければ nil。
func (m *Model) inputDataTables(s vSectionRows) (items, data *view.Table, cases int) {
	if s.inputBlocks == nil {
		return nil, nil, 0
	}
	vl := m.vals
	byName := map[string]int32{}
	for _, i := range m.inputs {
		byName[vl.items[i].name] = i
	}
	var cols []int32
	for _, c := range s.cases {
		for _, in := range c.nums.inputs {
			if i, ok := byName[in.item]; ok && !containsInt32(cols, i) {
				cols = append(cols, i)
			}
		}
	}
	if len(cols) == 0 {
		return nil, nil, 0
	}
	items = m.addItemRows(nil, cols, nil, nil)
	// テスト条件と値が全部同じテストケースは1行にまとめ、番号を中黒でつなぐ（番号が続いていなくてもまとめる。範囲の記号は
	// 使わない。番号で検索すると必ず見つかる形にする）。行の順は最初の番号の順。境界値の行を出さないので、IDの列は持たない
	data = &view.Table{Columns: []string{"番号", "テスト条件"}}
	merged := map[string]int{}
	for _, c := range cols {
		data.Columns = append(data.Columns, vl.items[c].name)
	}
	for ci, tc := range s.cases {
		var mine []int32
		for _, in := range tc.nums.inputs {
			if i, ok := byName[in.item]; ok {
				mine = append(mine, i)
			}
		}
		if len(mine) == 0 {
			continue
		}
		var rows []*vValRow
		for bi := range s.inputBlocks {
			for ri := range s.inputBlocks[bi].rows {
				if r := &s.inputBlocks[bi].rows[ri]; r.tcase == ci && r.model != nil {
					rows = append(rows, r)
				}
			}
		}
		row := []string{tc.num, tc.inputResult}
		for _, c := range cols {
			if !containsInt32(mine, c) {
				row = append(row, "-")
				continue
			}
			row = append(row, m.inputValue(rows, c, tc.inputHits))
		}
		cases++
		key := strings.Join(row[1:], "\x00")
		if at, ok := merged[key]; ok {
			data.Rows[at][0] += "・" + tc.num
			continue
		}
		merged[key] = len(data.Rows)
		data.Rows = append(data.Rows, row)
	}
	return items, data, cases
}

// テストケースが値を入れる手順を持つ、入力欄のデータ項目。テストデータの行がその項目を読まなくても、テストする人は手順で
// 何かの値を入れるので、行の値は「-」でなく例の値にする（2026-12-29）。
func (m *Model) enteredItems(inputs []inputStep) map[int32]bool {
	if len(inputs) == 0 {
		return nil
	}
	out := map[int32]bool{}
	for _, i := range m.inputs {
		for _, in := range inputs {
			if m.vals.items[i].name == in.item {
				out[i] = true
			}
		}
	}
	return out
}

// 値を入れる手順があるのに、テストデータに行が無いテストケース（present に番号が無い）の、例の値の行の表（2026-12-29）。
// 値の条件を読まない経路でも、テストする人は手順で何かの値を入れる（応答を待たずに終了するテストケースは、入れた値を送る
// 呼び出しの結果を受け取らないので、値の行が作られない）。テスト条件の列は空。列は値を入れる手順ごとで、見出しは値を入れる
// 手順の番号（「手順2: 金額」。つないだ表と同じ）。見出しの違うテストケースは、表を分ける。2つ目の戻り値は、列の項目。
// 値を入れる手順が全部ユースケースのトリガーの直前にあり（trig は入れる行を差し込んだあとの番号）、つながない表 plain に入れる項目の列が全部あれば、行は plain に
// テストケースの順で入れる（トリガーの時点の値なので、つながない表の値と同じ列。ほかの列は「-」）。
func (m *Model) enteredOnlyTables(s vSectionRows, present map[string]bool, plain *view.Table) ([]vShapedTable, []int32) {
	if len(m.inputs) == 0 {
		return nil, nil
	}
	vl := m.vals
	byName := map[string]int32{}
	for _, i := range m.inputs {
		byName[vl.items[i].name] = i
	}
	var out []vShapedTable
	var ids []int32
	at := map[string]int{}
	for _, tc := range s.cases {
		if present[tc.num] || len(tc.nums.inputs) == 0 {
			continue
		}
		heads := []string{"番号", "ID", "テスト条件"}
		row := []string{tc.num, tc.num + "-a", ""}
		for _, in := range tc.nums.inputs {
			i, ok := byName[in.item]
			if !ok {
				continue
			}
			heads = append(heads, fmt.Sprintf("手順%d: %s", tc.nums.enteredAt(in.before, in.item), in.item))
			row = append(row, exampleText(vl, i))
			if !containsInt32(ids, i) {
				ids = append(ids, i)
			}
		}
		if len(heads) == 3 {
			continue
		}
		if m.addToPlain(s, tc, plain) {
			continue
		}
		key := strings.Join(heads, "\x00")
		k, ok := at[key]
		if !ok {
			k = len(out)
			at[key] = k
			out = append(out, vShapedTable{table: &view.Table{Columns: heads}})
		}
		x := &out[k]
		if x.nums != "" {
			x.nums += "・"
		}
		x.nums += tc.num
		x.table.Rows = append(x.table.Rows, row)
	}
	return out, ids
}

// enteredOnlyTables の行を、つながない表 plain に入れる。入れられなければ偽。
func (m *Model) addToPlain(s vSectionRows, tc vTestCase, plain *view.Table) bool {
	if plain == nil || len(plain.Rows) == 0 {
		return false
	}
	vl := m.vals
	col := map[string]int{}
	for j, h := range plain.Columns {
		col[h] = j
	}
	vals := map[int]string{}
	for _, in := range tc.nums.inputs {
		j, ok := col[in.item]
		if tc.nums.at(in.before) != tc.trig+1 || !ok || j < 3 {
			return false
		}
		for _, i := range m.inputs {
			if vl.items[i].name == in.item {
				vals[j] = exampleText(vl, i)
			}
		}
	}
	row := []string{tc.num, tc.num + "-a", ""}
	for j := 3; j < len(plain.Columns); j++ {
		if v, ok := vals[j]; ok {
			row = append(row, v)
		} else {
			row = append(row, "-")
		}
	}
	// テストケースの順に入れる（番号の列から、テストケースの位置を引く）
	order := map[string]int{}
	for ci, c := range s.cases {
		order[c.num] = ci
	}
	at := len(plain.Rows)
	for k, r := range plain.Rows {
		if order[r[0]] > order[tc.num] {
			at = k
			break
		}
	}
	plain.Rows = slices.Insert(plain.Rows, at, row)
	return true
}

// テストケースの行の中から、入力欄のデータ項目 c に入れる値を1つ選ぶ。例の値を入れられる（経路の条件と、例の値に固めた項目が
// 両立する。ほかの項目は自由）なら例の値。入れられなければ、範囲の外の値が要る結果なら下の外の値（無ければ上の外）、
// ほかは代表値の行の値、それも無ければ導いた順で最初の行の値。行が無ければ例の値。
func (m *Model) inputValue(rows []*vValRow, c int32, hits []pathHit) string {
	vl := m.vals
	ex := exampleText(vl, c)
	if m.exampleFits(c, hits) {
		return ex
	}
	var rep, first string
	for _, r := range rows {
		if !containsInt32(r.reads, c) {
			continue
		}
		v := modelValue(vl, r.model, c, nil)
		if v == ex {
			return ex
		}
		if r.aim == aimRep && rep == "" {
			rep = v
		}
		if first == "" {
			first = v
		}
	}
	// 範囲の外の値でだけ起きる結果なら、下の外の値。下の外が無ければ上の外の値（範囲の端が定数の整数の項目）
	if it := &vl.items[c]; it.kind == vInt {
		lo, okLo := constEnd(it.low)
		hi, okHi := constEnd(it.high)
		var below, above string
		for _, r := range rows {
			if !containsInt32(r.reads, c) {
				continue
			}
			v := modelValue(vl, r.model, c, nil)
			n, err := strconv.ParseInt(v, 10, 64)
			switch {
			case err != nil:
			case okLo && n < lo && below == "":
				below = v
			case okHi && n > hi && above == "":
				above = v
			}
		}
		switch {
		case below != "":
			return below
		case above != "":
			return above
		}
	}
	switch {
	case rep != "":
		return rep
	case first != "":
		return first
	}
	return ex
}

// 範囲の端が定数なら、その値。
func constEnd(o *vOperand) (int64, bool) {
	if o == nil || o.item >= 0 || len(o.terms) > 0 || o.arith != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(o.lit, 10, 64)
	return n, err == nil
}

// テスト条件の列の文。経路の記録の、見る範囲の外の system への呼び出し（いちばん外側）のうち、入力欄のデータ項目を読む最初の
// 呼び出しの結果（「「チャージ完了」を返す」「エラー「金額が範囲外」を返す」）。結果の名前から組み立てる。値と結びつかない
// 呼び出し（入力欄のデータ項目を読まない呼び出し）の結果は書かない。ユースケースのトリガーの経路に値を読む呼び出しが無ければ、
// 導いた手順の行（手順の探索の結果 sr）の呼び出しの結果に、手順の番号を付ける（「手順5でエラー「応答なし」を返す」）。応答を待つ途中で結果が
// 無ければ「手順4の応答が届く前」。どの行にも無ければ「サーバーの結果は値を決めない」。
func (m *Model) inputResultText(trace []traceEvent, inputs []inputStep, sr stepResult, sn stepNums) string {
	vl := m.vals
	var items []int32
	for _, i := range m.inputs {
		for _, in := range inputs {
			if vl.items[i].name == in.item && !containsInt32(items, i) {
				items = append(items, i)
			}
		}
	}
	if t, ok := m.readingResult(trace, items); ok && t != "" {
		return t
	}
	reads := func(c *syntax.Call) bool {
		if c == nil || len(c.Target) != 2 || m.inScope(c.Target[0]) {
			return false
		}
		k := [2]string{c.Target[0], c.Target[1]}
		for _, i := range items {
			if m.callReads[k][i] || m.callReadsIn[k][i] {
				return true
			}
		}
		return false
	}
	// 導いた手順の行で受け取った結果（手順の探索が選んだもの）
	for _, ch := range sr.choices {
		if ch.when == nil || !reads(ch.call) {
			continue
		}
		row := ch.issued
		if row == 0 {
			row = ch.row
		}
		if ch.when.Outcome == "fail" {
			return fmt.Sprintf("手順%dでエラー「%s」を返す", sn.at(row), ch.when.Name)
		}
		return fmt.Sprintf("手順%dで「%s」を返す", sn.at(row), ch.when.Name)
	}
	// ユースケースのトリガーの時点で、まだ応答を待っている呼び出し
	if w := sr.end.wait; w != nil && reads(w.call) {
		return fmt.Sprintf("手順%dの応答が届く前", sn.at(w.row))
	}
	return "サーバーの結果は値を決めない"
}

// 経路の記録の、いちばん外側の、見る範囲の外の system への呼び出しのうち、入力欄のデータ項目 items を読む最初の呼び出しの結果の文。
// 読む呼び出しがあれば ok。結果が無ければ（応答を待つ途中）文は ""。
func (m *Model) readingResult(trace []traceEvent, items []int32) (string, bool) {
	for _, x := range firstLayer(trace) {
		if x.call.kind != "call" || m.inScope(x.call.to) {
			continue
		}
		c := [2]string{x.call.to, x.call.callee}
		reads := false
		for _, i := range items {
			reads = reads || m.callReads[c][i] || m.callReadsIn[c][i]
		}
		if !reads {
			continue
		}
		switch {
		case x.ret == nil:
			return "", true
		case x.ret.fail:
			return "エラー「" + x.ret.label + "」を返す", true
		}
		return "「" + x.ret.label + "」を返す", true
	}
	return "", false
}

// 経路の分岐 hits の条件が、入力欄のデータ項目 c を例の値に固めても成り立つか。整数と文字列の項目だけ調べる（ほかは偽）。
// 解けなかった（上限で止まった）ときも偽（通ったことにしない。行の値から選ぶ）。
func (m *Model) exampleFits(c int32, hits []pathHit) bool {
	vl := m.vals
	it := &vl.items[c]
	p := vl.prep
	var r vOperand
	switch {
	case it.kind == vInt && p.exHas[c]:
		r = vOperand{item: -1, lit: strconv.FormatInt(p.ex[c], 10)}
	case it.kind == vText && p.texHas[c]:
		v := p.tex[c]
		r = vOperand{item: -1, str: &v}
	default:
		return false
	}
	for bi, b := range vl.groups {
		gh := groupHits(vl, hits, bi)
		if len(gh) == 0 {
			continue
		}
		k := &vChecker{vl: vl, b: b}
		f := k.pathFormula(gh, blockConds(vl, b))
		if f == nil {
			continue
		}
		cp := &compiler{b: b}
		eq := cp.node(&vExpr{kind: exCompare, l: vOperand{item: c}, r: r, op: "is"})
		if len(cp.errs) > 0 || eq == nil {
			return false
		}
		if k.solve(k.withAssumes(fAndOf(f, eq))).status != solveSat {
			return false
		}
	}
	return true
}
