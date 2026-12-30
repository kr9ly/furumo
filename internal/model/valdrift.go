package model

import (
	"sort"
	"strconv"
	"strings"
)

// drift のハッシュに入れる、テスト条件の文とテストデータ。
//
// decision と、ほかの system の呼び出しは、分岐先ごとのテスト条件の文と priority を入れる。境界の比べ方を変えると、
// 判断を実装するコードのマーカーが報告される。entry の結果は、after の文を入れる。
// scenario は、その scenario のテストケースのテストデータの行（テスト条件の文と、テスト対象で準備する値と、期待値）を入れる。
// 例の値を変えただけでも、テストデータの値を写したテストのマーカーが報告される。
// テストデータは、中身のある system ごとのテスト（views の -system）で導く。E2Eテストのテストデータは入れない。
// ハッシュは見る範囲に依らない（drift の -system で変わらない）。

// 分岐点の、テスト条件の文。
func (m *Model) pointValueLines(pt *vPoint) []string {
	w := &condWriter{vl: m.vals}
	var out []string
	for _, r := range pt.rows {
		if r.bad {
			continue
		}
		dest := pt.dests[r.dest]
		if r.expr == nil {
			out = append(out, "test condition: "+dest+" external "+strconv.Quote(r.external))
			continue
		}
		// and でつないだ条件は、テストデータのテスト条件の列と同じく、文を「。」で区切る
		var parts []string
		for _, x := range conjuncts(r.expr) {
			parts = append(parts, w.sentence(x, false))
		}
		out = append(out, "test condition: "+dest+" when "+strings.Join(parts, "。"))
	}
	if len(pt.prio) > 0 {
		var names []string
		for _, d := range pt.prio {
			names = append(names, pt.dests[d])
		}
		line := "test condition: priority " + strings.Join(names, ", ")
		if pt.prioX != "" {
			line += " external " + strconv.Quote(pt.prioX)
		}
		out = append(out, line)
	}
	return out
}

// 呼び出し先（system と名前）の分岐点の、テスト条件の文。decision なら、decision の分岐点だけ。
func (m *Model) callValueLines(target [2]string, decision bool) []string {
	vl := m.vals
	if vl == nil || vl.broken {
		return nil
	}
	var out []string
	for _, pt := range vl.points {
		if pt.call == target && pt.decision == decision && pt.state == nil {
			out = append(out, m.pointValueLines(pt)...)
		}
	}
	return out
}

// entry の結果の、after の文。
func (m *Model) afterValueLines(target [2]string, result string) []string {
	vl := m.vals
	if vl == nil || vl.broken {
		return nil
	}
	w := &condWriter{vl: vl}
	var out []string
	for _, b := range vl.blocks {
		for _, a := range b.afters {
			if a.variant || a.call != target || a.result != result {
				continue
			}
			for _, t := range a.tos {
				out = append(out, "after: "+w.afterTo(t, a))
			}
			// 同じ項目の行は、1つの文にする（テスト仕様書の事後条件と同じ）
			var order []int32
			by := map[int32][]vAfterIs{}
			for _, r := range a.iss {
				if by[r.item] == nil {
					order = append(order, r.item)
				}
				by[r.item] = append(by[r.item], r)
			}
			for _, it := range order {
				out = append(out, "after: "+w.afterIs(by[it]))
			}
		}
	}
	return out
}

// scenario ごとのテストデータ。content はハッシュに入れる行（テストケースの番号は、scenario の中の順に置き換える）。
// lines は、-before の説明に使う行（DiffDataLines が読む）。
type scenarioData struct {
	content, lines []string
}

// 中身のある system ごとに見る範囲を変えて、テストデータを導く。見る範囲は、終わったら元に戻す。
func (m *Model) scenarioTestData() map[string]*scenarioData {
	out := map[string]*scenarioData{}
	if m.vals == nil || len(m.vals.blocks) == 0 {
		return out
	}
	saved := m.scope
	defer func() { m.scope = saved }()
	for _, sys := range sortedKeys(m.Systems) {
		if !m.hasContent(m.Systems[sys]) {
			continue
		}
		m.scope = map[string]bool{sys: true}
		for _, sec := range m.valueTestSections(nil) {
			// テストケースの番号 → scenario と、scenario の中の順
			scen := map[string]string{}
			local := map[string]string{}
			count := map[string]int{}
			for _, c := range sec.cases {
				key := sec.usecase.Name + "." + c.scen.Name
				count[key]++
				scen[c.num] = key
				local[c.num] = strconv.Itoa(count[key])
			}
			get := func(key string) *scenarioData {
				if out[key] == nil {
					out[key] = &scenarioData{}
				}
				return out[key]
			}
			for _, num := range sec.unsolved {
				get(scen[num]).content = append(get(scen[num]).content, "test data "+sys+" "+local[num]+" unsolved")
			}
			if sec.data == nil {
				continue
			}
			for _, r := range sec.data.Rows {
				if len(r) < 3 {
					continue
				}
				key, ok := scen[r[0]]
				if !ok {
					continue
				}
				sub := strings.TrimPrefix(r[1], r[0])
				var vals []string
				for i := 3; i < len(r) && i < len(sec.data.Columns); i++ {
					vals = append(vals, sec.data.Columns[i]+"="+r[i])
				}
				body := r[2] + "\t" + strings.Join(vals, "\t")
				d := get(key)
				d.content = append(d.content, "test data "+sys+" "+local[r[0]]+sub+"\t"+body)
				d.lines = append(d.lines, "test data "+sys+" "+local[r[0]]+sub+" "+r[1]+"\t"+body)
			}
		}
	}
	return out
}

// DiffDataLines は、scenario の項目のテストデータの行（"test data " で始まる行）を、変更の前と後で比べて、説明の行にする。
// 行は、system と scenario の中の順で突き合わせる。テスト条件の文は足されたものと消えたもの、値は変わった列だけを「前 → 後」で書く。
func DiffDataLines(before, after []string) []string {
	type row struct {
		sys, id, conds string
		vals           map[string]string
		cols           []string
	}
	parse := func(lines []string) (keys []string, by map[string]row) {
		by = map[string]row{}
		for _, l := range lines {
			rest, ok := strings.CutPrefix(l, "test data ")
			if !ok {
				continue
			}
			f := strings.Split(rest, "\t")
			head := strings.Fields(f[0])
			if len(head) < 3 || len(f) < 2 {
				continue
			}
			r := row{sys: head[0], id: head[2], conds: f[1], vals: map[string]string{}}
			for _, kv := range f[2:] {
				if k, v, ok := strings.Cut(kv, "="); ok {
					r.vals[k] = v
					r.cols = append(r.cols, k)
				}
			}
			key := head[0] + " " + head[1]
			keys = append(keys, key)
			by[key] = r
		}
		return keys, by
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
	oldKeys, oldBy := parse(before)
	newKeys, newBy := parse(after)
	var out []string
	head := func(r row, oid string) string {
		h := "test data for " + strconv.Quote(r.sys) + " " + r.id
		if oid != "" && oid != r.id {
			h += " (was " + oid + ")"
		}
		return h + ": "
	}
	// 値の組が同じ行は、順が入れ替わっても同じ行として突き合わせる。同じ順の行を先に取り、残りを値の組で探す
	same := func(a, b row) bool {
		if a.sys != b.sys || a.conds != b.conds || len(a.vals) != len(b.vals) {
			return false
		}
		for c, v := range a.vals {
			if w, ok := b.vals[c]; !ok || w != v {
				return false
			}
		}
		return true
	}
	usedOld := map[string]bool{}
	pair := map[string]string{} // 新しい行のキー → 突き合わせた前の行のキー
	for _, k := range newKeys {
		if o, ok := oldBy[k]; ok && same(o, newBy[k]) {
			usedOld[k], pair[k] = true, k
		}
	}
	for _, k := range newKeys {
		if _, ok := pair[k]; ok {
			continue
		}
		for _, ok2 := range oldKeys {
			if !usedOld[ok2] && same(oldBy[ok2], newBy[k]) {
				usedOld[ok2], pair[k] = true, ok2
				break
			}
		}
	}
	for _, k := range newKeys {
		if _, ok := pair[k]; ok {
			continue
		}
		if _, ok := oldBy[k]; ok && !usedOld[k] {
			usedOld[k], pair[k] = true, k
		}
	}
	for _, k := range newKeys {
		n := newBy[k]
		ok0, ok := pair[k]
		if !ok {
			// 追加した行は、テスト条件と値を全部書く
			var parts []string
			if n.conds != "" {
				parts = append(parts, n.conds)
			}
			for _, c := range n.cols {
				if v := n.vals[c]; v != "-" {
					parts = append(parts, c+": "+v)
				}
			}
			out = append(out, head(n, "")+"added: "+strings.Join(parts, "; "))
			continue
		}
		o := oldBy[ok0]
		if ok0 != k {
			out = append(out, head(n, o.id)+"moved")
			continue
		}
		var diff []string
		oc, nc := conds(o.conds), conds(n.conds)
		for _, c := range nc {
			if !contains(oc, c) {
				diff = append(diff, "test condition added: "+c)
			}
		}
		for _, c := range oc {
			if !contains(nc, c) {
				diff = append(diff, "test condition removed: "+c)
			}
		}
		cols := append([]string{}, n.cols...)
		for _, c := range o.cols {
			if !contains(cols, c) {
				cols = append(cols, c)
			}
		}
		for _, c := range cols {
			ov, ok1 := o.vals[c]
			nv, ok2 := n.vals[c]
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
			out = append(out, head(n, o.id)+strings.Join(diff, "; "))
		}
	}
	var gone []string
	for _, k := range oldKeys {
		if !usedOld[k] {
			gone = append(gone, head(oldBy[k], "")+"removed: "+oldBy[k].conds)
		}
	}
	sort.Strings(gone)
	return append(out, gone...)
}
