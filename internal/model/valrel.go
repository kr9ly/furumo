package model

import (
	"slices"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 値の層の、関係をたどった項目（「キー.端末.番号」）。
//
// 同じ関係で決めた given（given 持ち主: キー.端末）があれば、その given の名前を付けた項目（「持ち主.番号」）として読む。
// 無ければ、関係の名前の並び（「キー.端末」）を given の名前と同じように項目の前に付けた名前にする。そのときたどれるのは、
// 多重度 1 の関連端と、
// 経路の条件が指していると決めた 0..1 の関連端（is not null か、is given）。

// 名前を付けていない関係の given。name は「キー.端末」、base は「キー」の given。
type vRelGiven struct {
	name string
	ent  *syntax.Entity
	base *syntax.Given
	ends []string
	// 経路の条件が指していると決めていなければ読めない、多重度 0..1 の関連端までの名前の並び（「会員.統合先」）
	need []string
}

// 名前の並び path（「キー.端末」）と同じ関係で決めた given の名前。名前の順。
func (m *Model) relGivenNames(path string) []string {
	var out []string
	for g, rel := range m.relGivens {
		name := rel.base
		for _, e := range rel.ends {
			name += "." + e.decl.Name
		}
		if name == path && !slices.Contains(out, g.Name) {
			out = append(out, g.Name)
		}
	}
	slices.Sort(out)
	return out
}

// トリガーの body の given からたどれる、値の行と after が読む、名前を付けていない関係。名前の順。
func (m *Model) valueRelGivens(body []syntax.Item, sc scope) []vRelGiven {
	if m.vals == nil {
		return nil
	}
	var paths []string
	for k := range m.vals.qualOf {
		if strings.Contains(k.qual, ".") && !slices.Contains(paths, k.qual) {
			paths = append(paths, k.qual)
		}
	}
	slices.Sort(paths)
	var out []vRelGiven
	for _, path := range paths {
		segs := strings.Split(path, ".")
		for _, it := range body {
			g, ok := it.(*syntax.Given)
			if !ok || g.Name != segs[0] {
				continue
			}
			ent, _ := m.givenEntity(g, sc)
			var need []string
			for i, s := range segs[1:] {
				r := m.refs[ent][s]
				if r == nil || r.multi() {
					ent = nil
					break
				}
				if r.decl.Mult != "1" {
					need = append(need, strings.Join(segs[:i+2], "."))
				}
				ent = r.target
			}
			if ent != nil {
				out = append(out, vRelGiven{name: path, ent: ent, base: g, ends: segs[1:], need: need})
			}
		}
	}
	return out
}

// sizeNode の鍵。
type sizeKey struct {
	item int32
	size int8
}

// 経路の条件が、need の関連端の全部が指していると決めているか。
func (m *Model) linkedOn(p *keptPath, need []string) bool {
	for _, path := range need {
		name := path
		if names := m.relGivenNames(path); len(names) == 1 {
			name = names[0]
		}
		if !slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.linked == path || ev.same[0] == name }) {
			return false
		}
	}
	return true
}

// 多重度 * の関連端の先のレコードの集まり。一覧の項目（many）として解く。
// 「グループ.会員」は件数（count）の項目、「グループ.会員.ポイント」は、その一覧の中の項目で、any、all、sum で読む。

// 関係の名前の並び path が、いずれかのトリガーの given から、最後が多重度 * の関連端にたどれるか。たどれれば、指す先の
// entity の system と名前、関連端の説明。
func (m *Model) relCollectionOf(path string) (ref [2]string, text string, ok bool) {
	segs := strings.Split(path, ".")
	if len(segs) < 2 {
		return ref, "", false
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			for _, it := range sys.Entries[ename].Body {
				g, isGiven := it.(*syntax.Given)
				if !isGiven || g.Name != segs[0] {
					continue
				}
				ent, _ := m.givenEntity(g, scope{sys: sys})
				var last *refEnd
				for i, s := range segs[1:] {
					r := m.refs[ent][s]
					if r == nil || r.multi() != (i == len(segs)-2) {
						last = nil
						break
					}
					ent, last = r.target, r
				}
				if last == nil {
					continue
				}
				for _, tn := range sortedKeys(m.Systems) {
					for _, en := range sortedKeys(m.Systems[tn].Entities) {
						if m.Systems[tn].Entities[en] != last.target {
							continue
						}
						// 指す先の entity がトリガーによって違う名前は、どの集まりか決まらない
						if ok && ref != [2]string{tn, en} {
							return [2]string{}, "", false
						}
						ref, text, ok = [2]string{tn, en}, last.decl.Text, true
					}
				}
			}
		}
	}
	return ref, text, ok
}

// path の集まりの、一覧の項目の番号。無ければ足す。
func (r *vResolver) collItem(path string, ref [2]string, text string) int32 {
	sh := r.b.vShared
	if id, ok := sh.collOf[path]; ok {
		return id
	}
	if sh.collOf == nil {
		sh.collOf = map[string]int32{}
	}
	decl := &syntax.ValueItem{Name: path, Of: [][]string{{ref[0], ref[1]}}, Type: &syntax.ValueType{Kind: "many"}}
	if text != "" {
		decl.Items = append(decl.Items, &syntax.Describe{Text: text})
	}
	id := int32(len(sh.items))
	sh.items = append(sh.items, vItem{name: path, written: path, kind: vMany, parent: -1, src: srcEntity, srcRefs: [][2]string{ref}, decl: decl, coll: path})
	sh.collOf[path] = id
	if sh.collEnd == nil {
		sh.collEnd = map[int32]*refEnd{}
	}
	sh.collEnd[id] = r.m.collEnd(path)
	return id
}

// 名前を付けない項目 base の、集まりの中の項目の番号。base が、集まりの entity の値でなければ ok が偽。
func (r *vResolver) collChild(path string, base int32) (int32, bool) {
	ref, text, ok := r.m.relCollectionOf(path)
	if !ok {
		return 0, false
	}
	sh := r.b.vShared
	it := sh.items[base]
	if it.parent >= 0 || it.src != srcEntity || it.bound || it.kind == vMany || !slices.Contains(it.srcRefs, ref) {
		return 0, false
	}
	key := qualKey{base, path}
	if id, ok := sh.collChildOf[key]; ok {
		return id, true
	}
	parent := r.collItem(path, ref, text)
	return r.m.vals.addCollChild(path, parent, base), true
}

// path の集まり（一覧の項目 parent）の中に、名前を付けない項目 base の複製を足す。
func (vl *valueLayer) addCollChild(path string, parent, base int32) int32 {
	sh := vl.vShared
	key := qualKey{base, path}
	if id, ok := sh.collChildOf[key]; ok {
		return id
	}
	it := sh.items[base]
	it.name = path + "." + it.name
	it.written = it.name
	it.parent, it.base, it.coll, it.unique = parent, base, path, nil
	it.src, it.srcRefs = srcParent, nil
	id := int32(len(sh.items))
	sh.items = append(sh.items, it)
	if sh.collChildOf == nil {
		sh.collChildOf = map[qualKey]int32{}
	}
	sh.collChildOf[key] = id
	return id
}

// assume は、entity の値がどのレコードでも満たすので、集まりの中の項目に置き換えた複製も足す。
func (vl *valueLayer) collAssumes() {
	sh := vl.vShared
	for _, path := range sortedKeys(sh.collOf) {
		parent := sh.collOf[path]
		ref := sh.items[parent].srcRefs[0]
		for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
			n := len(b.assumes)
			for _, a := range b.assumes[:n] {
				changed := false
				c := mapExpr(a, func(o vOperand) vOperand {
					if o.item < 0 {
						return o
					}
					it := sh.items[o.item]
					if it.src != srcEntity || it.bound || it.kind == vMany || it.qual != "" || it.parent >= 0 || !slices.Contains(it.srcRefs, ref) {
						return o
					}
					o.item = vl.addCollChild(path, parent, o.item)
					changed = true
					return o
				})
				if changed {
					if !sh.quantAll(c) {
						if vl.unapplied == nil {
							vl.unapplied = map[*vExpr]string{}
						}
						vl.unapplied[a] = path
						continue
					}
					b.assumes = append(b.assumes, c)
					if at, ok := sh.assumeAt[a]; ok {
						sh.assumeAt[c] = at
					}
				}
			}
		}
	}
}

// 集まりの一覧の、文書に出す名前。「「消すグループ」の会員」。もとの given の説明が triggers（空なら全部のトリガー）のあいだで
// 違えば、書いた名前のまま。
func (m *Model) collLabels(triggers map[string]bool) map[int32]string {
	sh := m.vals.vShared
	out := map[int32]string{}
	for path, id := range sh.collOf {
		segs := strings.Split(path, ".")
		var texts []string
		for _, sname := range sortedKeys(m.Systems) {
			sys := m.Systems[sname]
			for _, ename := range sortedKeys(sys.Entries) {
				if triggers != nil && !triggers[triggerName([]string{sname, ename})] {
					continue
				}
				for _, it := range sys.Entries[ename].Body {
					if g, ok := it.(*syntax.Given); ok && g.Name == segs[0] && g.Text != "" && !slices.Contains(texts, g.Text) {
						texts = append(texts, g.Text)
					}
				}
			}
		}
		out[id] = path
		if len(texts) == 1 {
			out[id] = "「" + texts[0] + "」の" + strings.Join(segs[1:], "の")
		}
	}
	return out
}

func (m *Model) labelColls() {
	sh := m.vals.vShared
	for id, label := range m.collLabels(m.sectionTriggers) {
		sh.items[id].name = label
		for i := range sh.items {
			if it := &sh.items[i]; it.parent == id {
				it.name = label + "." + sh.items[it.base].name
			}
		}
	}
}

// 集まりの中の項目を比べる式 e に all を付ける。1件ごとに満たす形にできるのは、比べる式1つと、その and だけで、
// ほかの形は偽。e は、書き換えてよい複製。
func (sh *vShared) quantAll(e *vExpr) bool {
	switch e.kind {
	case exAnd:
		return sh.quantAll(e.a) && sh.quantAll(e.b)
	case exCompare, exEnum:
		inColl := func(o vOperand) bool { return o.item >= 0 && sh.items[o.item].coll != "" }
		if inColl(e.l) || e.kind == exCompare && inColl(e.r) {
			e.quant = "all"
		}
		return true
	}
	return false
}

// 集まりの中のレコードに当てられない assume は、エラーにする。
func (m *Model) checkCollAssumes() {
	vl := m.vals
	if m.sectionAlias != nil {
		return
	}
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		for _, a := range b.assumes {
			if path, ok := vl.unapplied[a]; ok {
				m.errf(vl.assumeAt[a], "this assume cannot be applied to each record of %q. write one comparison, or comparisons joined with and", path)
			}
		}
	}
}

// memberNode の鍵。
type memberKey struct {
	item  int32
	given string
	all   bool
}

// 集まりの中の1件（all なら全部）が、given の名前のレコードである葉。読んでいる項目の全部が、同じ1件で等しい。
// 一覧の中の文字列は any で比べられないので、足さない。
func (m *Model) memberNodes() {
	vl := m.vals
	sh := vl.vShared
	if len(sh.collOf) == 0 {
		return
	}
	names := map[string]bool{}
	for _, sys := range m.Systems {
		for _, entry := range sys.Entries {
			for _, it := range entry.Body {
				if g, ok := it.(*syntax.Given); ok {
					names[g.Name] = true
				}
			}
		}
	}
	for path, parent := range sh.collOf {
		for _, name := range sortedKeys(names) {
			var parts []*fNode
			for _, base := range sortedBases(sh.collChildOf, path) {
				child := sh.collChildOf[qualKey{base, path}]
				other := base
				if q, ok := sh.qualOf[qualKey{base, name}]; ok && !sh.aliased[q] {
					other = q
				}
				if sh.items[child].kind == vText {
					continue
				}
				if f := vl.itemEq(child, other, 0); f != nil {
					parts = append(parts, f)
				}
			}
			if len(parts) == 0 {
				continue
			}
			if sh.memberNode == nil {
				sh.memberNode = map[memberKey]*fNode{}
			}
			q := fAndOf(parts...)
			for _, all := range []bool{false, true} {
				sh.memberNode[memberKey{parent, name, all}] = leaf(lit{kind: lQuant, all: all, q: q, many: parent})
			}
		}
	}
}

func sortedBases(children map[qualKey]int32, path string) []int32 {
	var out []int32
	for k := range children {
		if k.qual == path {
			out = append(out, k.base)
		}
	}
	slices.Sort(out)
	return out
}

// path の集まりを指す関連端。relCollectionOf が読める path だけ。
func (m *Model) collEnd(path string) *refEnd {
	segs := strings.Split(path, ".")
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			for _, it := range sys.Entries[ename].Body {
				g, ok := it.(*syntax.Given)
				if !ok || g.Name != segs[0] {
					continue
				}
				ent, _ := m.givenEntity(g, scope{sys: sys})
				var last *refEnd
				for _, s := range segs[1:] {
					if last = m.refs[ent][s]; last == nil {
						break
					}
					ent = last.target
				}
				if last != nil && last.multi() {
					return last
				}
			}
		}
	}
	return nil
}

// 経路の p で、中身を変えたあとの呼び出しが、その関連端の集まりを読む分岐点と after。値は呼び出しの時点の集まりだが、
// 経路の中で変わった件数と要素はまだ解けないので、エラーにする（黙って変える前の値で分けない）。
// calls は、経路の記録の位置ごとの、その結果を返した呼び出しの位置。
func (m *Model) staleRead(p *keptPath, items []int32, before int) string {
	sh := m.vals.vShared
	for _, id := range items {
		it := &sh.items[id]
		if it.coll == "" {
			continue
		}
		parent := id
		if it.parent >= 0 {
			parent = it.parent
		}
		end := sh.collEnd[parent]
		for _, ev := range p.trace[:before] {
			if c := ev.changed; end != nil && c != nil && (c == end || c.inverse == end || c.inverseOf == end) {
				return it.coll
			}
		}
	}
	return ""
}
