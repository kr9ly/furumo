package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// givenどうしの比較。「a is b」は同じレコード、「a is not b」は別のレコードを表す。
//
// 同じentityのgivenを2つ以上使うトリガーでは、別の名前のgivenが、同じレコードのことがある。
// 検査は、同じレコードにする組み合わせの全部について、トリガーを読む。

// 条件が、givenどうしの比較かどうかを返す。左も右もgivenの名前なら、stateについての条件としては読まない。
func identity(a *syntax.Atom, sc scope) bool {
	return a.Quant == "" && len(a.Path) == 1 && len(a.Values) == 1 &&
		sc.givens[a.Path[0]] != nil && sc.givens[a.Values[0]] != nil
}

// 比較する2つの名前を、書いた順によらない1つのキーにする。
func pairKey(a *syntax.Atom) string {
	x, y := a.Path[0], a.Values[0]
	if y < x {
		x, y = y, x
	}
	return x + "=" + y
}

// 同じレコードにする組み合わせの数の上限。超えたら、全部が別のレコードの場合だけを読む。
const maxPartitions = 64

// トリガーのgivenのうち、同じentityのものを、同じレコードにする組み合わせの全部を返す。
// 組み合わせ1つは、givenの名前から、同じレコードを指す代表の名前への対応。最初の1つは、全部が別のレコードの場合。
// 2つ目の戻り値は、上限を超えたために、全部が別のレコードの場合だけを返したかどうか。
func (m *Model) partitions(body []syntax.Item, sc scope) ([]map[string]string, bool) {
	givens := m.unitGivens(body, sc)
	// create が作るレコードは、どの given のレコードとも別なので、同じレコードにする組に入れない
	created := map[string]bool{}
	m.collectGivens(body, sc, map[*syntax.Process]bool{}, map[string]*syntax.Entity{}, created)
	groups := map[*syntax.Entity][]string{}
	for _, name := range sortedKeys(givens) {
		if created[name] {
			continue
		}
		groups[givens[name]] = append(groups[givens[name]], name)
	}
	var lists [][]string
	for _, names := range groups {
		if len(names) > 1 {
			lists = append(lists, names)
		}
	}
	sort.Slice(lists, func(i, j int) bool { return lists[i][0] < lists[j][0] })
	out := []map[string]string{{}}
	for _, names := range lists {
		var next []map[string]string
		for _, base := range out {
			for _, part := range setPartitions(names) {
				merged := map[string]string{}
				for k, v := range base {
					merged[k] = v
				}
				for k, v := range part {
					merged[k] = v
				}
				next = append(next, merged)
			}
		}
		if len(next) > maxPartitions {
			return []map[string]string{{}}, true
		}
		out = next
	}
	return out, false
}

// トリガーが使うgivenを返す。screenのgivenと引数、トリガーの中に書いたgiven。
// 呼び出すprocessと、operationの結果のブロックの中に書いたgivenも含める。
func (m *Model) unitGivens(body []syntax.Item, sc scope) map[string]*syntax.Entity {
	givens := map[string]*syntax.Entity{}
	for name, e := range sc.givens {
		givens[name] = e
	}
	m.collectGivens(body, sc, map[*syntax.Process]bool{}, givens, nil)
	return givens
}

// created が nil でなければ、create が作る given の名前を入れる。
func (m *Model) collectGivens(items []syntax.Item, sc scope, seen map[*syntax.Process]bool, out map[string]*syntax.Entity, created map[string]bool) {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Given:
			if it.Created && created != nil {
				created[it.Name] = true
			}
			if out[it.Name] == nil && it.Mult != "*" {
				if e, _ := m.givenEntity(it, sc); e != nil {
					out[it.Name] = e
				}
			}
		case *syntax.When:
			m.collectGivens(it.Body, sc, seen, out, created)
		case *syntax.Tx:
			m.collectGivens(it.Body, sc, seen, out, created)
		case *syntax.Call:
			m.collectGivens(it.Body, sc, seen, out, created)
			switch {
			case it.Self || it.Inline:
			case len(it.Target) == 1:
				f := &flow{m: m}
				if p, _ := f.findProcess(it.Target[0], sc); p != nil && !seen[p] {
					seen[p] = true
					m.collectGivens(p.Body, sc, seen, out, created)
				}
			case len(it.Target) == 2:
				sys := m.Systems[it.Target[0]]
				if sys == nil || sys.Operations[it.Target[1]] == nil {
					continue
				}
				osc := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
				for _, o := range sys.Operations[it.Target[1]].Items {
					if o, ok := o.(*syntax.Outcome); ok {
						m.collectGivens(o.Body, osc, seen, out, created)
					}
				}
			}
		}
	}
}

// 名前の並びを、まとまりに分ける方法の全部を返す。まとまりの先頭の名前が、代表になる。
// 最初の1つは、全部を別のまとまりにする分け方。
func setPartitions(names []string) []map[string]string {
	var out []map[string]string
	var reps []string
	cur := map[string]string{}
	var rec func(i int)
	rec = func(i int) {
		if len(out) > maxPartitions {
			return
		}
		if i == len(names) {
			part := map[string]string{}
			for k, v := range cur {
				part[k] = v
			}
			out = append(out, part)
			return
		}
		reps = append(reps, names[i])
		rec(i + 1)
		reps = reps[:len(reps)-1]
		for _, r := range reps {
			cur[names[i]] = r
			rec(i + 1)
			delete(cur, names[i])
		}
	}
	rec(0)
	return out
}

// 同じレコードにする組み合わせを、報告に付ける文にする。全部が別のレコードなら""。
func describeSame(same map[string]string) string {
	blocks := map[string][]string{}
	for _, name := range sortedKeys(same) {
		blocks[same[name]] = append(blocks[same[name]], name)
	}
	var parts []string
	for _, rep := range sortedKeys(blocks) {
		parts = append(parts, "\""+rep+"\" and \""+strings.Join(blocks[rep], "\" and \"")+"\"")
	}
	if len(parts) == 0 {
		return ""
	}
	return "when " + strings.Join(parts, ", ") + " are the same instance"
}
