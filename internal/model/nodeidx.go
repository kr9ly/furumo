package model

// 状態のグラフのノードの表。ノードを、アクティブなscreen、待っている呼び出し、組み合わせの値の並びで引く。
//
// 前は、この3つを文字列にしたもの（nodeKey）で引いていた。エッジ1本ごとに文字列を作るのが、グラフを作る時間の
// 大きな部分だった。ここでは、3つを整数の並びにして、ハッシュと並びの比較で引く。同じ並びなら、同じ文字列になる
// （文字列は、screenの番号、待っている呼び出しの番号、値の並びを、区切りの分かる形で並べたもの）。
// 件の入れ替えの代表を選ぶのは、引けなかったときだけで、そこでは今までどおり文字列の大小で選ぶ。

type nodeIndex struct {
	// 開番地法の表。上位32ビットはハッシュの上位、下位32ビットはentsの番号+1（0は空き）。半分を超えたら倍にする
	slots []uint64
	ents  []nodeEntry
	keys  []int32 // 並びを、続けて置く
}

type nodeEntry struct {
	off, n int32 // keysの中の位置と長さ
	id     int32 // ノードの番号
}

// ノードを、整数の並びにする。アクティブなscreenの番号（無ければ-1）、待っている呼び出しの数と番号、値の並び。
// 値の並びは、最後のunsetを除く（encodeと同じ）。bufに足して返す。
func (g *graph) nodeVec(buf []int32, active *Screen, waits []int32, v []int16) []int32 {
	buf = buf[:0]
	if active != nil {
		buf = append(buf, g.screenID(active))
	} else {
		buf = append(buf, -1)
	}
	buf = append(buf, int32(len(waits)))
	buf = append(buf, waits...)
	n := len(v)
	for n > 0 && v[n-1] == unset {
		n--
	}
	for _, x := range v[:n] {
		buf = append(buf, int32(x))
	}
	return buf
}

// アクティブなscreenの番号。nodeKeyと同じ名前の番号を、同じ時点で振る（番号の順は、待っている呼び出しの番号に効く）。
func (g *graph) screenID(s *Screen) int32 {
	if id, ok := g.screenIDs[s]; ok {
		return id
	}
	id := g.id("screen: " + s.Def.Name)
	g.screenIDs[s] = id
	return id
}

func hashVec(v []int32) uint64 {
	h := uint64(14695981039346656037)
	for _, x := range v {
		h ^= uint64(uint32(x))
		h *= 1099511628211
		h ^= h >> 29
	}
	return h
}

func (x *nodeIndex) find(v []int32) (int, bool) {
	if len(x.slots) == 0 {
		return 0, false
	}
	h := hashVec(v)
	mask := uint64(len(x.slots) - 1)
	for i := h & mask; ; i = (i + 1) & mask {
		s := x.slots[i]
		if s == 0 {
			return 0, false
		}
		if s>>32 != h>>32 {
			continue
		}
		e := x.ents[uint32(s)-1]
		if int(e.n) == len(v) && equalVec(x.keys[e.off:e.off+e.n], v) {
			return int(e.id), true
		}
	}
}

func (x *nodeIndex) add(v []int32, id int) {
	if 2*(len(x.ents)+1) > len(x.slots) {
		x.grow()
	}
	x.ents = append(x.ents, nodeEntry{off: int32(len(x.keys)), n: int32(len(v)), id: int32(id)})
	x.keys = append(x.keys, v...)
	x.place(hashVec(v), len(x.ents))
}

func (x *nodeIndex) place(h uint64, ent int) {
	mask := uint64(len(x.slots) - 1)
	i := h & mask
	for x.slots[i] != 0 {
		i = (i + 1) & mask
	}
	x.slots[i] = h>>32<<32 | uint64(ent)
}

func (x *nodeIndex) grow() {
	x.slots = make([]uint64, max(1024, 2*len(x.slots)))
	for i, e := range x.ents {
		x.place(hashVec(x.keys[e.off:e.off+e.n]), i+1)
	}
}

func equalVec(a, b []int32) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
