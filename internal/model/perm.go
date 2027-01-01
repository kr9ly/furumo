package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 同じentityの件の入れ替え。
//
// ノードが同じentityを複数持つとき、件を入れ替えただけのノードは、同じノードとして扱う。
// 入れ替えの全部を試して、キーが最も小さくなるものを、代表にする。
// 待っている呼び出しのキーは、どの件に関連づけたかを名前に含むので、キーも入れ替える。
// 入れ替えたキーの続きは、登録されていないことがある。そのときは、登録されているキーに入れ替えてから続きを読み、
// 結果を、逆の入れ替えで戻す。

// 入れ替え1つ。恒等の入れ替えは持たない。
type perm struct {
	g    *graph
	rep  *strings.Replacer
	inv  *perm
	vars []int32         // stateを参照する名前の番号の対応。まだ求めていなければ-1
	keys map[int32]int32 // 待っている呼び出しのキーの番号の対応
	refs [][]int16       // refValue の結果。名前の番号、値の順に引く。結果+1を持ち、0は、まだ求めていない
}

const maxPerms = 36

// 入れ替えの全部を作る。件が4つ以上あるentityは、入れ替えない。
func (g *graph) buildPerms() {
	if g.m.noPerms {
		return
	}
	var ents []*syntax.Entity
	for e, c := range g.count {
		if c == 2 || c == 3 {
			ents = append(ents, e)
		}
	}
	sort.Slice(ents, func(a, b int) bool { return g.inst(ents[a], 0) < g.inst(ents[b], 0) })
	// 入れ替えを、件の名前の対応の並びで表す。
	combos := [][][2]string{nil}
	for _, e := range ents {
		var next [][][2]string
		for _, base := range combos {
			for _, order := range orders(g.count[e]) {
				combo := append([][2]string{}, base...)
				for from, to := range order {
					if from != to {
						combo = append(combo, [2]string{g.inst(e, from), g.inst(e, to)})
					}
				}
				next = append(next, combo)
			}
		}
		if len(next) > maxPerms {
			break
		}
		combos = next
	}
	sig := func(pairs [][2]string, flip bool) string {
		var parts []string
		for _, p := range pairs {
			if flip {
				p = [2]string{p[1], p[0]}
			}
			parts = append(parts, p[0]+">"+p[1])
		}
		sort.Strings(parts)
		return strings.Join(parts, ";")
	}
	bySig := map[string]*perm{}
	inverse := map[*perm]string{}
	for _, pairs := range combos {
		if len(pairs) == 0 {
			continue
		}
		var args []string
		for _, p := range pairs {
			args = append(args, p[0], p[1])
		}
		p := &perm{g: g, rep: strings.NewReplacer(args...), keys: map[int32]int32{}}
		bySig[sig(pairs, false)] = p
		inverse[p] = sig(pairs, true)
		g.perms = append(g.perms, p)
	}
	for _, p := range g.perms {
		p.inv = bySig[inverse[p]]
	}
}

// 0からn-1の並べ替えの全部を返す。
func orders(n int) [][]int {
	var out [][]int
	cur := make([]int, 0, n)
	used := make([]bool, n)
	var rec func()
	rec = func() {
		if len(cur) == n {
			out = append(out, append([]int{}, cur...))
			return
		}
		for i := 0; i < n; i++ {
			if !used[i] {
				used[i] = true
				cur = append(cur, i)
				rec()
				cur = cur[:len(cur)-1]
				used[i] = false
			}
		}
	}
	rec()
	return out
}

// stateを参照する名前の番号を、入れ替える。
func (p *perm) v(i int) int {
	for len(p.vars) <= i {
		p.vars = append(p.vars, -1)
	}
	if p.vars[i] >= 0 {
		return int(p.vars[i])
	}
	tab := p.g.f.tab
	name := tab.names[i]
	renamed := p.rep.Replace(name)
	if renamed != name {
		p.mirror(name, renamed)
	}
	j := tab.id(renamed)
	p.vars[i] = int32(j)
	return j
}

// 入れ替えた先の名前にも、stateの情報を登録する。
func (p *perm) mirror(name, renamed string) {
	vars := p.g.f.vars
	src := vars[name]
	if src == nil || vars[renamed] != nil {
		return
	}
	nv := *src
	nv.prefix = p.rep.Replace(src.prefix)
	nv.member = p.rep.Replace(src.member)
	if src.parent != "" {
		nv.parent = p.rep.Replace(src.parent)
		p.mirror(src.parent, nv.parent)
	}
	vars[renamed] = &nv
}

func (p *perm) env(e env) env {
	nv := make([]int16, 0, len(e.v))
	for i, val := range e.v {
		if val == unset {
			continue
		}
		j := p.v(i)
		for len(nv) <= j {
			nv = append(nv, unset)
		}
		nv[j] = p.refValue(i, val)
	}
	return &envData{tab: e.tab, v: nv}
}

// 待っている呼び出しのキーの番号を、入れ替える。
func (p *perm) key(k int32) int32 {
	if r, ok := p.keys[k]; ok {
		return r
	}
	r := p.g.id(sortMembers(p.rep.Replace(p.g.names[k])))
	p.keys[k] = r
	return r
}

func (p *perm) list(keys []int32) []int32 {
	if len(keys) == 0 {
		return keys
	}
	out := make([]int32, len(keys))
	for i, k := range keys {
		out[i] = p.key(k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out
}

func (p *perm) result(r gresult) gresult {
	r.env = p.env(r.env)
	if r.wait != 0 {
		r.wait = p.key(r.wait)
	}
	if len(r.pend) > 0 {
		pend := make([]int32, len(r.pend))
		for i, k := range r.pend {
			pend[i] = p.key(k)
		}
		r.pend = pend
	}
	return r
}

// キーの続きが登録されている、もとのキーを返す。2つ目の戻り値は、もとのキーへの入れ替え。
// そのキーの続きが登録されていれば、入れ替えはnil。
func (g *graph) origin(key int32, table map[int32]func(env)) (int32, *perm) {
	if table[key] != nil {
		return key, nil
	}
	for _, p := range g.perms {
		if k := p.key(key); table[k] != nil {
			return k, p
		}
	}
	return key, nil
}

// キーの続きを読む。登録されていなければ、登録されているキーに入れ替えて読み、結果を戻す。
func (g *graph) runKey(key int32, e env, table map[int32]func(env)) {
	orig, p := g.origin(key, table)
	run := table[orig]
	if run == nil {
		return
	}
	if p == nil {
		run(e)
		return
	}
	for _, r := range g.collect(func() { p.traced(e, run) }) {
		*g.sink = append(*g.sink, p.inv.result(r))
	}
}

// 入れ替えた組み合わせで続きを読む。覚え書きが読んだキーを記録しているあいだは、読み取りが入れ替えた先の名前で
// 記録されるので、元の名前に戻して記録に足す。足さないと、元の組み合わせのキーが覚え書きの条件に入らず、
// そのキーの値が違う組み合わせに、同じ結果を返す。
func (p *perm) traced(e env, run func(env)) {
	x := p.env(e)
	outer := e.tab.trace
	if outer == nil {
		run(x)
		return
	}
	inner := &readTrace{pause: outer.pause}
	e.tab.trace = inner
	run(x)
	e.tab.trace = outer
	for _, i := range inner.order {
		j := p.inv.v(i)
		outer.note(e.tab, e.tab.names[j], j, true)
	}
	for _, name := range inner.names {
		name = p.inv.rep.Replace(name)
		j, ok := e.tab.ids[name]
		outer.note(e.tab, name, j, ok)
	}
}

// キーの呼び出しをしたトリガーを返す。
func (g *graph) rootOf(key int32) *unit {
	if u := g.roots[key]; u != nil {
		return u
	}
	for _, p := range g.perms {
		if u := g.roots[p.key(key)]; u != nil {
			g.roots[key] = u
			return u
		}
	}
	return nil
}

// 待っている呼び出しについて、呼び出し先があとで処理を実行する場合のキーを返す。無ければ0。
func (g *graph) pendFor(key int32) int32 {
	orig, p := g.origin(key, g.conts)
	pkey := g.pendOf[orig]
	if p == nil || pkey == 0 {
		return pkey
	}
	return p.inv.key(pkey)
}

// 関連端の値（どの件を指すか）を、入れ替える。関連端でなければ、値はそのまま。
// 状態遷移グラフの展開で、組み合わせの値ごとに呼ぶので、名前の番号と値の組ごとに、結果を覚える。
// verifyGraphMemo では、覚えた値を、求め直した値と比べる
func (p *perm) refValue(i int, val int16) int16 {
	if val <= 0 {
		return val
	}
	if i < len(p.refs) && int(val) < len(p.refs[i]) {
		if r := p.refs[i][val]; r != 0 {
			if verifyGraphMemo {
				if want, _ := p.refValueSlow(i, val); want != r-1 {
					panic(fmt.Sprintf("refValue: the remembered value differs from the one built again: %q, %d, %d", p.g.f.tab.names[i], r-1, want))
				}
			}
			return r - 1
		}
	}
	r, keep := p.refValueSlow(i, val)
	if keep {
		for len(p.refs) <= i {
			p.refs = append(p.refs, nil)
		}
		for len(p.refs[i]) <= int(val) {
			p.refs[i] = append(p.refs[i], 0)
		}
		p.refs[i][val] = r + 1
	}
	return r
}

// refValue と同じ。覚えずに求める。2つ目の戻り値は、結果を覚えてよいか。名前の変数が、まだ登録されていないときと、
// 値があとで足されうるときは、覚えない
func (p *perm) refValueSlow(i int, val int16) (int16, bool) {
	v := p.g.f.vars[p.g.f.tab.names[i]]
	if v == nil {
		return val, false
	}
	if v.ref == nil || v.member != "" {
		return val, true
	}
	if int(val) >= len(v.st.Values) {
		return val, false
	}
	name := v.st.Values[val].Name
	if renamed := p.rep.Replace(name); renamed != name {
		if j := valueIndex(v.st, renamed); j != absent {
			return int16(j), true
		}
		return val, false
	}
	return val, true
}
