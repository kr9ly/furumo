package model

import "slices"

// 手順をまたいで、同じレコードの項目を、別の名前で読む（「会員」の手順で書いたポイントを、トリガーの「統合元」で読む）。
// 項目は置き換えずに、同じレコードの項目の値を、全部の時点で等しいと置く。表の列は、1つの項目にまとめる。
type chainSame struct {
	// 列にまとめる項目から、列にする項目
	canon map[int32]int32
	// レコードごとに項目を対応させた entity。この entity の項目は、given やレコードが2つ以上あっても、つなぐ
	entities map[[2]string]bool
	// 対応させた2つの項目が等しいことの式。timed なら、区間ごとに置く
	eqs []sameEq
}

type sameEq struct {
	a, b  int32
	f     *fNode
	timed bool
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
func (m *Model) sameRecordItems(used map[*stepPath][]int32, written map[int32]bool, trigger *stepPath) chainSame {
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
			// 一覧は対応させない（等しいことを置いても、any と all の要素に効かない）。entity のほかの項目は対応させる
			if it.src != srcEntity || it.kind == vMany {
				continue
			}
			ref := it.srcRefs[0]
			// 関連端の先の一覧と、補助の項目と、データソースが2つ以上の項目は、対応させない
			if len(it.srcRefs) != 1 || it.aux > 0 || it.coll != "" {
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
	base := vl.unqualified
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
	// 文字列の等式は、時点を持たない。前の手順が書くなら、対応させない
	for _, i := range items {
		it := &vl.items[i]
		if it.kind == vText && (written[i] || written[canon[field{base(i), recOf[i]}]]) {
			bad[it.srcRefs[0]] = true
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
			f := vl.sameItems(i, t)
			if f == nil {
				continue
			}
			out.canon[i] = t
			out.eqs = append(out.eqs, sameEq{a: i, b: t, f: f, timed: vl.items[i].kind != vText})
		}
	}
	return out
}

// 同じレコードの項目 a と b（一覧でない）が等しいことの式。並行でない処理から呼ぶ。
func (vl *valueLayer) sameItems(a, b int32) *fNode {
	// given の名前を付けた2件は、unique の行を当てないための目印を持つ式を使う
	if f := vl.samePair[[2]int32{min(a, b), max(a, b)}]; f != nil {
		return f
	}
	return vl.itemEq(a, b, 0)
}

// 列にする項目。
func (cs chainSame) of(i int32) int32 {
	if t, ok := cs.canon[i]; ok {
		return t
	}
	return i
}

// given の名前を付けた項目なら、名前を付けない元の項目。
func (vl *valueLayer) unqualified(i int32) int32 {
	if vl.items[i].qual != "" {
		return vl.items[i].base
	}
	return i
}

// 前の手順が文字列の項目に書いた値。
type textCopy struct {
	num  int // 書く手順の番号
	at   int8
	from vOperand
}

// 前の手順が書き換える文字列のうち、書いた値をあとの手順につなげられる項目。文字列の理論は、時点を持たない。
// つなぐのは、書くのが1回で、書く値が文字列の項目か定数で、書く手順までの分岐の条件が、その項目を（別の名前でも）読まないときだけ。
func (vl *valueLayer) textCopies(steps []chainStep) map[int32]textCopy {
	out := map[int32]textCopy{}
	writes := map[int32]int{}
	for i, st := range steps {
		for _, ar := range st.afters {
			a := vl.blocks[ar.block].afters[ar.idx]
			for _, t := range a.tos {
				if vl.items[t.item].kind != vText {
					continue
				}
				writes[vl.unqualified(t.item)]++
				v := t.val
				if v.count || v.arith != nil || len(v.terms) > 0 || v.item < 0 && v.str == nil {
					continue
				}
				out[t.item] = textCopy{num: st.num, at: int8(i), from: v}
			}
			for _, is := range a.iss {
				if vl.items[is.item].kind == vText {
					writes[vl.unqualified(is.item)] += 2
				}
			}
		}
	}
	for item, c := range out {
		ok := writes[vl.unqualified(item)] == 1
		for i := 0; ok && i <= int(c.at); i++ {
			for _, x := range vl.stepItemsUsed(steps[i].hits, nil) {
				if vl.unqualified(x) == vl.unqualified(item) {
					ok = false
				}
			}
		}
		if !ok {
			delete(out, item)
		}
	}
	return out
}
