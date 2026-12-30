package model

import "slices"

// 手順をまたいで、同じレコードの項目を、別の名前で読む（「会員」の手順で書いたポイントを、トリガーの「統合元」で読む）。
// 項目は置き換えずに、同じレコードの項目の値を、全部の時点で等しいと置く。表の列は、1つの項目にまとめる。
type chainSame struct {
	// 列にまとめる項目から、列にする項目
	canon map[int32]int32
	// レコードごとに項目を対応させた entity。この entity の項目は、given やレコードが2つ以上あっても、つなぐ
	entities map[[2]string]bool
}

// 手順の given のレコード。item が指すレコードが分からなければ ""。
func (vl *valueLayer) recordOfItem(sp *stepPath, item int32) string {
	it := &vl.items[item]
	ref := it.srcRefs[0]
	if it.qual != "" {
		return sp.named[it.qual]
	}
	ids := sp.recs[ref]
	if sp.givens[ref] != 1 || len(ids) != 1 {
		return ""
	}
	return ids[0]
}

// 項目を読み書きする経路が、全部、どのレコードの項目かを決められる entity について、同じレコードの項目を対応させる。
// used は、手順ごとの、読み書きする項目。
func (m *Model) sameRecordItems(used map[*stepPath][]int32, trigger *stepPath) chainSame {
	vl := m.vals
	out := chainSame{canon: map[int32]int32{}, entities: map[[2]string]bool{}}
	recOf := map[int32]string{}
	bad := map[[2]string]bool{}
	var items []int32
	steps := make([]*stepPath, 0, len(used))
	for sp := range used {
		steps = append(steps, sp)
	}
	slices.SortFunc(steps, func(a, b *stepPath) int { return a.num - b.num })
	for _, sp := range steps {
		for _, i := range used[sp] {
			it := &vl.items[i]
			if it.src != srcEntity {
				continue
			}
			ref := it.srcRefs[0]
			// 数として比べる、1つの値の項目だけを対応させる
			if len(it.srcRefs) != 1 || it.parent >= 0 || it.aux > 0 || it.unique != nil || it.kind == vText || it.kind == vEnum || it.kind == vMany {
				for _, r := range it.srcRefs {
					bad[r] = true
				}
				continue
			}
			r := vl.recordOfItem(sp, i)
			if x, ok := recOf[i]; r == "" || ok && x != r {
				bad[ref] = true
				continue
			} else if !ok {
				recOf[i] = r
				items = append(items, i)
			}
		}
	}
	type field struct {
		base int32
		rec  string
	}
	canon := map[field]int32{}
	base := func(i int32) int32 {
		if vl.items[i].qual != "" {
			return vl.items[i].base
		}
		return i
	}
	// トリガーの given の項目を、列にする項目にする。トリガーに無いレコードは、given の名前を付けた項目にする（呼び方が分かる）
	slices.SortFunc(items, func(a, b int32) int {
		if qa, qb := vl.items[a].qual != "", vl.items[b].qual != ""; qa != qb {
			if qa {
				return -1
			}
			return 1
		}
		return int(a - b)
	})
	for _, i := range items {
		ref := vl.items[i].srcRefs[0]
		f := field{base(i), recOf[i]}
		if _, ok := canon[f]; ok {
			continue
		}
		canon[f] = i
		for _, g := range sortedKeys(trigger.named) {
			if trigger.named[g] != f.rec {
				continue
			}
			t, ok := vl.qualOf[qualKey{f.base, g}]
			if !ok {
				if trigger.givens[ref] != 1 {
					continue
				}
				t = f.base
			}
			// 同じ項目が、手順で別のレコードを指すなら、対応させない
			if x, ok := recOf[t]; ok && x != f.rec {
				bad[ref] = true
				continue
			}
			recOf[t] = f.rec
			canon[f] = t
			break
		}
	}
	// トリガーで別のレコードを指す項目（名前を付けない項目が、手順とは別のレコードを指す）
	for _, i := range items {
		ref := vl.items[i].srcRefs[0]
		if vl.recordOfItem(trigger, i) != "" && vl.recordOfItem(trigger, i) != recOf[i] {
			bad[ref] = true
		}
	}
	for _, i := range items {
		ref := vl.items[i].srcRefs[0]
		// トリガーの given のレコードが分からなければ、対応させない
		if bad[ref] || trigger.givens[ref] > len(trigger.recs[ref]) {
			continue
		}
		out.entities[ref] = true
		if t := canon[field{base(i), recOf[i]}]; t != i {
			out.canon[i] = t
		}
	}
	return out
}

// 対応させた項目の組を、番号の順に返す。
func (cs chainSame) pairs() [][2]int32 {
	var out [][2]int32
	for i, t := range cs.canon {
		out = append(out, [2]int32{i, t})
	}
	slices.SortFunc(out, func(a, b [2]int32) int { return int(a[0] - b[0]) })
	return out
}

// 列にする項目。
func (cs chainSame) of(i int32) int32 {
	if t, ok := cs.canon[i]; ok {
		return t
	}
	return i
}
