package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/view"
)

// テストデータの差分（種類 test-data に -before か -since）。節（ユースケースのトリガー）ごとに、変わった行を、IDで突き合わせて並べる。
//
// テストコードは、テストデータの行をIDで書くので、IDで突き合わせる。同じIDの行のテスト条件が変わったら、それも書く。
// ただし、同じテストケースに、テスト条件の文が同じ行が前にあれば、先にそれと組にして、IDの変わったことを書く。
// テストケースは、シナリオテストの差分と同じ組（pairTestRows）で突き合わせる。scenario を足してテストケースの番号がずれても、
// 前の行のIDを後の番号に読み替えてから、上のとおりに突き合わせる。
// 値の列は、変わった列だけを「前 → 後」で書く。テスト条件の文が変わらない値の変更（例の値を変えたとき）も、ここに出る。
func diffValueTests(before, after *Model, block func(string) *view.Block) {
	oldSecs := before.valueTestSections(nil)
	newSecs := after.valueTestSections(nil)
	oldBy := map[string]valueTestSection{}
	for _, s := range oldSecs {
		oldBy[s.key] = s
	}
	_, oldG := before.testSeqGroups()
	_, newG := after.testSeqGroups()
	// 節の、前のテストケースの番号 → 後のテストケースの番号。組にならなかった前のテストケースは入らない
	renum := func(key string) map[string]string {
		o, n := oldG[key], newG[key]
		if len(o) == 0 || len(n) == 0 {
			return map[string]string{}
		}
		or, nr := before.testRows(o), after.testRows(n)
		pair, _ := pairTestRows(or, nr)
		out := map[string]string{}
		for i, j := range pair {
			out[or[j].num] = nr[i].num
		}
		return out
	}
	seen := map[string]bool{}
	emit := func(sec valueTestSection, tbl *view.Table) {
		blk := block(sec.usecase.Name)
		if sec.hasBlock {
			blk.Sub = append(blk.Sub, view.Block{Title: "操作: " + sec.trigger, Table: tbl})
			return
		}
		blk.Table = tbl
	}
	for _, s := range newSecs {
		seen[s.key] = true
		var old []*view.Table
		if o, ok := oldBy[s.key]; ok {
			old = o.tables()
		}
		if tbl := diffValueRows(old, s.tables(), renum(s.key)); tbl != nil {
			emit(s, tbl)
		}
	}
	for _, s := range oldSecs {
		if !seen[s.key] {
			if tbl := diffValueRows(s.tables(), nil, nil); tbl != nil {
				emit(s, tbl)
			}
		}
	}
}

// テストデータの表の、前と後の差分の表。変わった行が無ければ nil。
// renum は、前のテストケースの番号 → 後のテストケースの番号。nil なら読み替えない。
func diffValueRows(before, after []*view.Table, renum map[string]string) *view.Table {
	type row struct {
		num   string // テストケースの番号（前の行は、後の番号に読み替えたもの）
		orig  string // 表に書いてあるID
		cells map[string]string
		cols  []string
	}
	index := func(ts []*view.Table, renum map[string]string) (ids []string, by map[string]row) {
		by = map[string]row{}
		for _, t := range ts {
			for _, r := range t.Rows {
				if len(r) < 3 {
					continue
				}
				cells := map[string]string{}
				var cols []string
				for i := 3; i < len(r) && i < len(t.Columns); i++ {
					// 前の手順の値をつないだ表の「最初: 残高」は、つながない表の「残高」と同じ、準備する値
					c := strings.TrimPrefix(t.Columns[i], "最初: ")
					cells[c] = r[i]
					cols = append(cols, c)
				}
				cells["テスト条件"] = r[2]
				num, id := r[0], r[1]
				if renum != nil {
					// 組にならなかったテストケースの行は、後のどのIDとも組にしない
					if nn, ok := renum[num]; ok && strings.HasPrefix(id, num+"-") {
						num, id = nn, nn+strings.TrimPrefix(id, num)
					} else {
						num, id = "\x00"+num, "\x00"+id
					}
				}
				ids = append(ids, id)
				by[id] = row{num, r[1], cells, cols}
			}
		}
		return ids, by
	}
	conds := func(s string) []string {
		var out []string
		for _, c := range strings.Split(s, "。") {
			if c = strings.TrimSpace(c); c != "" {
				out = append(out, c)
			}
		}
		return out
	}
	oldIDs, oldBy := index(before, renum)
	newIDs, newBy := index(after, nil)
	// 組にする順: 同じIDで同じテスト条件、同じテストケースのほかのIDで同じテスト条件（行が増えてIDがずれた）、同じID。
	// 同じテストケースの中でテスト条件の文が同じ行は、同じ境界値か組み合わせを確かめる行なので、IDがずれても同じ行として突き合わせる。
	// テストケースをまたいでは組にしない。期待結果が違う。
	pair := map[string]string{} // 後のID → 前のID
	used := map[string]bool{}
	for _, id := range newIDs {
		if o, ok := oldBy[id]; ok && o.cells["テスト条件"] == newBy[id].cells["テスト条件"] {
			pair[id], used[id] = id, true
		}
	}
	for _, id := range newIDs {
		if _, ok := pair[id]; ok {
			continue
		}
		for _, oid := range oldIDs {
			if !used[oid] && oldBy[oid].num == newBy[id].num && oldBy[oid].cells["テスト条件"] == newBy[id].cells["テスト条件"] {
				pair[id], used[oid] = oid, true
				break
			}
		}
	}
	for _, id := range newIDs {
		if _, ok := pair[id]; ok {
			continue
		}
		if _, ok := oldBy[id]; ok && !used[id] {
			pair[id], used[id] = id, true
		}
	}
	out := &view.Table{Columns: []string{"ID", "変更", "変わったところ"}}
	for _, id := range newIDs {
		n := newBy[id]
		oid, ok := pair[id]
		if !ok {
			// 追加した行は、何を準備する行かが読めるように、テスト条件と値を全部書く
			var cells []string
			if c := n.cells["テスト条件"]; c != "" {
				cells = append(cells, "テスト条件: "+c)
			}
			for _, c := range n.cols {
				if v := n.cells[c]; v != "-" {
					cells = append(cells, c+": "+v)
				}
			}
			out.Rows = append(out.Rows, []string{id, "追加", strings.Join(cells, "\n")})
			continue
		}
		o := oldBy[oid]
		var diff []string
		if o.orig != id {
			diff = append(diff, "ID: "+o.orig+" → "+id)
		}
		oc, nc := conds(o.cells["テスト条件"]), conds(n.cells["テスト条件"])
		for _, c := range nc {
			if !contains(oc, c) {
				diff = append(diff, "テスト条件: "+added(c))
			}
		}
		for _, c := range oc {
			if !contains(nc, c) {
				diff = append(diff, "テスト条件: "+struck(c))
			}
		}
		// 値の列は、後の表の列の順。前にだけある列は、そのあと
		cols := append([]string{}, n.cols...)
		for _, c := range o.cols {
			if !contains(cols, c) {
				cols = append(cols, c)
			}
		}
		for _, c := range cols {
			ov, ok1 := o.cells[c]
			nv, ok2 := n.cells[c]
			if !ok1 {
				ov = "-"
			}
			if !ok2 {
				nv = "-"
			}
			if ov != nv {
				diff = append(diff, c+": "+ov+" → "+nv)
			}
		}
		if len(diff) > 0 {
			out.Rows = append(out.Rows, []string{id, "変更", strings.Join(diff, "\n")})
		}
	}
	for _, id := range oldIDs {
		if !used[id] {
			out.Rows = append(out.Rows, []string{oldBy[id].orig, "削除", "テスト条件: " + struck(oldBy[id].cells["テスト条件"])})
		}
	}
	if len(out.Rows) == 0 {
		return nil
	}
	return out
}
