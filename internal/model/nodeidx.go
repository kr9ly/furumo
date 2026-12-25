package model

// 状態のグラフのノードの表。ノードを、アクティブなscreen、待っている呼び出し、組み合わせの値の並びで引く。
//
// 前は、この3つを文字列にしたもの（nodeKey）で引いていた。エッジ1本ごとに文字列を作るのが、グラフを作る時間の
// 大きな部分だった。ここでは、3つを整数の並びにして、ハッシュと並びの比較で引く。同じ並びなら、同じ文字列になる
// （文字列は、screenの番号、待っている呼び出しの番号、値の並びを、区切りの分かる形で並べたもの）。
// 件の入れ替えの代表を選ぶのは、引けなかったときだけで、そこでは今までどおり文字列の大小で選ぶ。

type nodeIndex struct {
	heads map[uint64]int32 // ハッシュから、entriesの最初の番号へ。同じハッシュの並びは、nextでつなぐ
	ents  []nodeEntry
	keys  []int32 // 並びを、続けて置く
}

type nodeEntry struct {
	off, n int32 // keysの中の位置と長さ
	id     int32 // ノードの番号
	next   int32 // 同じハッシュの次。無ければ-1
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
	at, ok := x.heads[hashVec(v)]
	if !ok {
		return 0, false
	}
	for ; at >= 0; at = x.ents[at].next {
		e := x.ents[at]
		if int(e.n) == len(v) && equalVec(x.keys[e.off:e.off+e.n], v) {
			return int(e.id), true
		}
	}
	return 0, false
}

func (x *nodeIndex) add(v []int32, id int) {
	if x.heads == nil {
		x.heads = map[uint64]int32{}
	}
	h := hashVec(v)
	next := int32(-1)
	if at, ok := x.heads[h]; ok {
		next = at
	}
	x.heads[h] = int32(len(x.ents))
	x.ents = append(x.ents, nodeEntry{off: int32(len(x.keys)), n: int32(len(v)), id: int32(id), next: next})
	x.keys = append(x.keys, v...)
}

func equalVec(a, b []int32) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
