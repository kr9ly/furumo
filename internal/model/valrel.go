package model

import (
	"fmt"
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

// 1つの経路で、1つの集合に足すか外すのを追える件数。
const maxChanges = 16

// sizeNode の鍵。
type sizeKey struct {
	item  int32
	size  int8
	delta int8
}

// 経路の条件が、need の関連端の全部が指していると決めているか。
func (m *Model) linkedOn(p *keptPath, need []string) bool {
	for _, path := range need {
		name := path
		if names := m.relGivenNames(path); len(names) == 1 {
			name = names[0]
		}
		if !slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.rel().linked == path || ev.rel().same[0] == name }) {
			return false
		}
	}
	return true
}

// 多重度 * の関連端の先のレコードの集合。一覧の項目（many）として解く。
// 「グループ.会員」は件数（count）の項目、「グループ.会員.ポイント」は、その一覧の中の項目で、any、all、sum で読む。

// 関係の名前の並び path が、いずれかのトリガーの given から、最後が多重度 * の関連端にたどれるか。たどれれば、指す先の
// entity の system と名前、関連端の説明。
func (m *Model) relCollectionOf(path string) (ref [2]string, text string, ok bool) {
	segs := strings.Split(path, ".")
	if len(segs) == 1 {
		ref, ok = m.setGivenOf(path)
		return ref, "", ok
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			for _, it := range m.entryBody(sys.Entries[ename]) {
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
						// 指す先の entity がトリガーによって違う名前は、どの集合か決まらない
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

// name が、集合を受け取る given（[*]）の名前なら、その entity の system と名前。同じ名前が、違う entity の集合か、
// レコードの given のトリガーもあれば、どの集合か決まらないので偽。
func (m *Model) setGivenOf(name string) (ref [2]string, ok bool) {
	ref, _, ok = m.setGivens(name)
	return ref, ok
}

// setGivenOf と同じ。集合の given が1つでもあれば set が真（ok が偽なら、どの集合か決まらない）。
func (m *Model) setGivens(name string) (ref [2]string, set, ok bool) {
	record := false
	for _, tr := range m.allTriggers() {
		body, _, sc, found := m.valueTrigger(tr)
		if !found {
			continue
		}
		for _, it := range body {
			g, isGiven := it.(*syntax.Given)
			if !isGiven || g.Name != name {
				continue
			}
			if g.Mult != "*" {
				record = true
				continue
			}
			set = true
			e, _ := m.entityQuiet(g.Type, sc)
			if e == nil {
				continue
			}
			at := [2]string{m.owner[e], e.Name}
			if ref != at && ref != [2]string{} {
				record = true
			}
			ref, ok = at, true
		}
	}
	if record {
		return [2]string{}, set, false
	}
	return ref, set, ok
}

// path の集合の、一覧の項目の番号。無ければ足す。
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

// 集合を受け取る given の名前 name を、文書に出すときの主語（「出荷が「未出荷」の注文」）。仕様書の文の主語と同じもの。
// 同じ名前の given が違う主語になるときと、主語にできないとき（条件が or を持つ）は、ok が偽（名前のまま書く）。
func (m *Model) setName(name string, triggers map[string]bool) (string, bool) {
	var own []syntax.Item // triggers の操作の given。triggers が空なら全部
	if triggers != nil {
		for _, tr := range m.allTriggers() {
			if body, _, _, ok := m.valueTrigger(tr); ok && triggers[triggerName(tr)] {
				walkLowerItems(body, func(it syntax.Item) { own = append(own, it) })
			}
		}
	}
	out := ""
	for _, set := range m.starSets {
		if set.given.Name != name || triggers != nil && !slices.Contains(own, syntax.Item(set.given)) {
			continue
		}
		s, ok := m.setSubject(set, func(name string) string { return m.givenNameBeside(set.given, name) })
		if !ok || out != "" && s != out {
			return "", false
		}
		out = s
	}
	return out, out != ""
}

// given g と同じ本体に書いた given name の、仕様書の文の名前。同じ本体に無ければ givenName。
// 操作ごとに同じ名前の given の説明が違うときに、集合の主語が、ほかの操作の説明にならないようにする。
func (m *Model) givenNameBeside(g *syntax.Given, name string) string {
	for _, tr := range m.allTriggers() {
		body, _, _, found := m.valueTrigger(tr)
		if !found {
			continue
		}
		var own bool
		walkLowerItems(body, func(it syntax.Item) { own = own || it == syntax.Item(g) })
		if !own {
			continue
		}
		name = m.argName(tr, g, name)
		for _, it := range body {
			if x, ok := it.(*syntax.Given); ok && x.Name == name {
				if p := m.givenPhrase(body, x, 0); p != "" {
					return p
				}
			}
		}
		break
	}
	return m.givenName(name)
}

// 条件の相手の given の、仕様書の文の名前。
func (m *Model) givenName(name string) string {
	for _, tr := range m.allTriggers() {
		body, _, _, found := m.valueTrigger(tr)
		if !found {
			continue
		}
		for _, it := range body {
			if g, ok := it.(*syntax.Given); ok && g.Name == name {
				if p := m.givenPhrase(body, g, 0); p != "" {
					return p
				}
			}
		}
	}
	return "「" + name + "」"
}

// 名前を付けない項目 base の、集合の中の項目の番号。base が、集合の entity の値でなければ ok が偽。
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

// 集合のレコードから関連端をたどった先の項目（「対象.商品.在庫数」の path は ["対象", "商品"]）を、集合の一覧の中の項目にする。
// できなければ、理由を返す。
func (r *vResolver) hopChild(path []string, base int32) (int32, string) {
	n := len(path) - 1
	var ref [2]string
	var text string
	for ; n > 0; n-- {
		var ok bool
		if ref, text, ok = r.m.relCollectionOf(strings.Join(path[:n], ".")); ok {
			break
		}
	}
	if n == 0 {
		return 0, "the path does not name a set followed by references"
	}
	coll, hop := strings.Join(path[:n], "."), strings.Join(path[n:], ".")
	sys := r.m.Systems[ref[0]]
	ent := sys.Entities[ref[1]]
	for _, s := range path[n:] {
		e := r.m.refs[ent][s]
		if e == nil || e.target == nil {
			return 0, fmt.Sprintf("%q is not a reference of %q", s, ent.Name)
		}
		if e.decl.Mult != "1" {
			return 0, fmt.Sprintf("the reference %q has multiplicity %s. only references of multiplicity 1 can be followed", s, e.decl.Mult)
		}
		ent = e.target
	}
	sh := r.b.vShared
	it := sh.items[base]
	if it.parent >= 0 || it.src != srcEntity || it.bound || it.kind == vMany || it.kind == vText || !slices.Contains(it.srcRefs, [2]string{r.m.owner[ent], ent.Name}) {
		return 0, fmt.Sprintf("the item is not a single value of %q, or is a text item", ent.Name)
	}
	parent := r.collItem(coll, ref, text)
	key := qualKey{base, coll + "\x00" + hop}
	if id, ok := sh.collChildOf[key]; ok {
		return id, ""
	}
	c := it
	c.name = sh.items[parent].name + "." + strings.Join(path[n:], "の") + "の" + it.name
	c.written = coll + "." + hop + "." + it.name
	c.parent, c.base, c.coll, c.hop, c.unique = parent, base, coll, hop, nil
	c.src, c.srcRefs = srcParent, nil
	id := int32(len(sh.items))
	sh.items = append(sh.items, c)
	if sh.collChildOf == nil {
		sh.collChildOf = map[qualKey]int32{}
	}
	sh.collChildOf[key] = id
	return id, ""
}

// path の集合（一覧の項目 parent）の中に、名前を付けない項目 base の複製を足す。
func (vl *valueLayer) addCollChild(path string, parent, base int32) int32 {
	sh := vl.vShared
	key := qualKey{base, path}
	if id, ok := sh.collChildOf[key]; ok {
		return id
	}
	it := sh.items[base]
	it.written = path + "." + it.name
	it.name = sh.items[parent].name + "." + it.name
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

// assume は、entity の値がどのレコードでも満たすので、集合の中の項目に置き換えた複製も足す。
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

// 集合の一覧の、文書に出す名前。「「消すグループ」の会員」。もとの given の説明が triggers（空なら全部のトリガー）のあいだで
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
				for _, it := range m.entryBody(sys.Entries[ename]) {
					if g, ok := it.(*syntax.Given); ok && g.Name == segs[0] && g.Text != "" && !slices.Contains(texts, g.Text) {
						texts = append(texts, g.Text)
					}
				}
			}
		}
		out[id] = path
		if len(segs) == 1 {
			// 集合を受け取る given は、仕様書の文の主語で呼ぶ
			if s, ok := m.setName(path, triggers); ok {
				out[id] = s
			} else if len(texts) == 1 {
				out[id] = "「" + texts[0] + "」"
			}
			continue
		}
		if len(texts) == 1 {
			out[id] = "「" + texts[0] + "」の" + strings.Join(segs[1:], "の")
		} else {
			// given に説明が無ければ、名前を「の」でつなぐ（「カートの明細」）
			out[id] = strings.Join(segs, "の")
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
				it.name = label + "." + sh.hopPrefix(it.hop) + sh.items[it.base].name
			}
		}
	}
}

// 集合の中の項目を比べる式 e に all を付ける。1件ごとに満たす形にできるのは、比べる式1つと、その and だけで、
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

// 集合の中のレコードに当てられない assume は、エラーにする。
func (m *Model) checkCollAssumes() {
	vl := m.vals
	if m.sectionAlias != nil {
		return
	}
	m.checkAssumeNames()
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		for _, a := range b.assumes {
			if path, ok := vl.unapplied[a]; ok {
				m.errf(vl.assumeAt[a], "this assume cannot be applied to each record of %q. write one comparison, or comparisons joined with and", path)
			}
		}
	}
}

// assume の「名前.項目」の名前が、どの操作の given でも create でもなければ、その assume はどのレコードにも当たらない。
func (m *Model) checkAssumeNames() {
	vl := m.vals
	var names map[string]bool
	collect := func() {
		names = map[string]bool{}
		for _, tr := range m.allTriggers() {
			body, _, _, ok := m.valueTrigger(tr)
			if !ok {
				continue
			}
			walkLowerItems(body, func(it syntax.Item) {
				switch x := it.(type) {
				case *syntax.Given:
					names[x.Name] = true
				case *syntax.Create:
					names[x.Name] = true
				}
			})
		}
	}
	for _, b := range append([]*vBlock{vl.top}, vl.blocks...) {
		for _, a := range b.assumes {
			// given の名前を付けた項目への複製は、書いた位置を持たない
			at, ok := vl.assumeAt[a]
			if _, written := at.(*syntax.Assume); !ok || !written {
				continue
			}
			for _, id := range exprItems(a, nil) {
				it := vl.items[id]
				if it.qual == "" || it.parent >= 0 || it.src != srcEntity {
					continue
				}
				if names == nil {
					collect()
				}
				head, _, _ := strings.Cut(it.qual, ".")
				if !names[head] {
					base := vl.items[it.base].name
					m.errf(at, "no given is named %q, so this assume applies to no record. write %q without the name to apply it to every record, or \"all set.%s\" for the records of a set", head, base, base)
					break
				}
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

type memberIfPairKey struct {
	set  *syntax.Given
	a, b string
}

type memberAtKey struct {
	item int32
	name string
	cp   int16
}

// 集合の中の1件（all なら全部）が、given の名前のレコードである葉。読んでいる項目の全部が、同じ1件で等しい。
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
			for _, it := range m.entryBody(entry) {
				if g, ok := it.(*syntax.Given); ok {
					names[g.Name] = true
				}
			}
		}
	}
	defer m.memberIfNodes(names)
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
			// たどった先の項目は、given のレコードからも同じ関連端をたどった項目と等しい（値が読むときだけ）
			hops := vl.hopItems(path, name)
			for _, h := range hops {
				if f := vl.itemEq(h.child, h.other, 0); f != nil {
					parts = append(parts, f)
				}
			}
			if len(parts) == 0 {
				continue
			}
			if sh.memberNode == nil {
				sh.memberNode = map[memberKey]*fNode{}
			}
			// 集合の given は、2件以上のレコードが入るときに、要素の番号ごとに別のレコードにする
			if !strings.Contains(path, ".") || m.singleRefSet(path, parent) {
				for cp := int16(1); cp <= maxCopies; cp++ {
					var at []*fNode
					for _, base := range sortedBases(sh.collChildOf, path) {
						child := sh.collChildOf[qualKey{base, path}]
						other := base
						if q, ok := sh.qualOf[qualKey{base, name}]; ok && !sh.aliased[q] {
							other = q
						}
						if sh.items[child].kind == vText {
							continue
						}
						if f := vl.itemEqAt(child, other, cp, 0); f != nil {
							// 件数を読む葉を同じ式に入れて、要素の葉が、件数の条件と別々に解かれないようにする
							short := leaf(lit{kind: lDiff, x: vref{item: parent, count: true}, y: zeroRef, c: int64(cp) - 1})
							at = append(at, fOrOf(short, f))
						}
					}
					for _, h := range hops {
						if f := vl.itemEqAt(h.child, h.other, cp, 0); f != nil {
							short := leaf(lit{kind: lDiff, x: vref{item: parent, count: true}, y: zeroRef, c: int64(cp) - 1})
							at = append(at, fOrOf(short, f))
						}
					}
					if sh.memberAt == nil {
						sh.memberAt = map[memberAtKey]*fNode{}
					}
					sh.memberAt[memberAtKey{parent, name, cp}] = fAndOf(at...)
				}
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

// path の集合を指す関連端。relCollectionOf が読める path だけ。
func (m *Model) collEnd(path string) *refEnd {
	segs := strings.Split(path, ".")
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			for _, it := range m.entryBody(sys.Entries[ename]) {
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

// 経路の中で、呼び出しより前の add と remove が変えた集合の、変化1つ。
type collChange struct {
	item   int32 // 集合の一覧の項目
	add    bool
	member string // 足すか外す given の名前
}

// 経路の p で、呼び出しより前の add と remove が変えた集合の変化。値は呼び出しの時点の集合で解き、表には変える前の値を書く。
// bad は、この形で読めない分岐点と after（関連端の move のあと、持ち主が別の given の端、変化の前と後の両方で読む経路）。
func (m *Model) collChanges(sq *sequence, p *keptPath) (changes []collChange, bad []staleHit) {
	r := m.collReads(sq, p)
	return r.changes, r.bad
}

// 集合を読む1回。before は読んだ呼び出しの、経路の記録の位置。changes は、そこまでの変化。
type collRead struct {
	before int
	parent int32
	// 集合の中の項目を any か all で読む
	elems   bool
	changes []collChange
}

// 経路の、集合の変化と読み。
type collPath struct {
	changes []collChange
	bad     []staleHit
	reads   []collRead
	// 後の読みより変化が少ない読みがある
	early []collRead
	// この集合は、変える前の集合を解く。無い集合は、変えたあとの集合（呼び出しの時点）を解く
	solveBefore map[int32]bool
}

// 読み r の時点の集合が、解く集合より件数が k 件少ないこと（多ければ負）と、解く集合に無くて読む時点にあるレコード。
func (c *collPath) offset(r collRead) (k int8, extra []string) {
	all := changesOf(c.changes, r.parent)
	if c.solveBefore[r.parent] {
		// 解くのは add の前の集合。読む時点までに足したレコードがある
		for _, ch := range r.changes {
			extra = append(extra, ch.member)
		}
		return -netCount(r.changes), extra
	}
	// 解くのは全部の変化のあとの集合。読む時点のあとで外すレコードがある
	for _, ch := range all[len(r.changes):] {
		extra = append(extra, ch.member)
	}
	return netCount(all) - netCount(r.changes), extra
}

// collChanges と、読みごとの変化と、解く集合が変える前か後か。
func (m *Model) collReads(sq *sequence, p *keptPath) (res collPath) {
	vl := m.vals
	sh := vl.vShared
	if len(sh.collOf) == 0 || !slices.ContainsFunc(p.trace, func(ev traceEvent) bool { return ev.rel().changed != nil || deletedRecord(&ev) != "" }) {
		return
	}
	var changes []collChange
	var bad []staleHit
	var early []collRead
	solveBefore := map[int32]bool{}
	seen := map[int32][]collChange{}
	firstRead := map[int32][]staleHit{}
	var parents []int32
	var reads []collRead
	// 件数を計算に使う式と、after の条件と、中の文字列の項目で読んだ集合。前と後の両方では読めない
	other := map[int32]bool{}
	read := func(hit staleHit, items []int32, before int, plain, sums bool) {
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
			cs := []collChange{}
			ok := true
			if !strings.Contains(it.coll, ".") {
				// 集合の given は、トリガーの始めで決まる。件が変わるのは、入っていたレコードを delete したときだけ
				for _, ev := range p.trace[:max(before, 0)] {
					if r := ev.rel(); r.record != "" && slices.ContainsFunc(r.from, func(g *syntax.Given) bool { return g.Name == it.coll }) {
						cs = append(cs, collChange{parent, false, r.record})
					}
				}
			} else {
				base := it.coll[:strings.LastIndexByte(it.coll, '.')]
				// 名前が3つ以上の集合は、途中の関連端が指すレコードが変わると、別のレコードの集合になる。それは読めない
				ok = end == nil || !slices.ContainsFunc(p.trace[:max(before, 0)], func(ev traceEvent) bool {
					return ev.rel().changed != nil && m.onCollPath(it.coll, ev.rel().changed)
				})
				for _, ev := range p.trace[:max(before, 0)] {
					// delete したレコードは、集合から抜ける。始めから入っていたか、前の変化で入っていれば
					if name := deletedRecord(&ev); name != "" && m.inCollection(sq, p, it.coll, parent, name, cs) {
						cs = append(cs, collChange{parent, false, name})
					}
					c := ev.rel().changed
					if end == nil || c == nil || c != end && c.inverse != end && c.inverseOf != end {
						continue
					}
					subs, known := changedMembers(ev, end)
					if !known {
						ok = false
						continue
					}
					for _, sub := range subs {
						switch same, decided := sameGiven(p.trace[:max(before, 0)], sub.owner, base); {
						case !decided:
							ok = false
						case same:
							cs = append(cs, collChange{parent, sub.add, sub.elem})
						}
					}
				}
			}
			hit.sum = sums && !plain
			// 変えたあとの合計の項目は、足し外しするレコードが2件までの分を作る（sumAfterItems）
			if !plain || sums && len(cs) > 2 {
				other[parent] = true
			}
			// 変化は経路の順に積むので、読みの変化の並びは、短いほうが長いほうの先頭になる
			if prev, dup := seen[parent]; dup {
				n := min(len(prev), len(cs))
				ok = ok && slices.Equal(prev[:n], cs[:n])
				if len(cs) > len(prev) {
					seen[parent] = cs
				}
				if ok && len(cs) != len(prev) && other[parent] {
					ok = false
				}
			} else {
				seen[parent] = cs
				firstRead[parent] = []staleHit{hit}
				parents = append(parents, parent)
			}
			reads = append(reads, collRead{before, parent, it.parent >= 0, cs})
			if !ok {
				hit.path = it.coll
				bad = append(bad, hit)
				return
			}
		}
	}
	pm := m.newPathMaps()
	onRead := map[int32]bool{}
	pm.onRead = func(point int32, ar *afterRef, before int) {
		if ar == nil {
			onRead[point] = true
		}
		var items []int32
		hit := staleHit{point: point}
		plain, sums := ar == nil, false
		if ar != nil {
			hit.after = *ar
			items = afterReads(vl.blocks[ar.block].afters[ar.idx])
		} else {
			for _, row := range vl.points[point].rows {
				items = exprItems(row.expr, items)
				plain = plain && vl.plainReads(row.expr)
				sums = sums || readsSum(row.expr)
			}
		}
		read(hit, items, before, plain, sums)
	}
	hits, _, _ := m.pathHitsOf(pm, sq, p)
	// state の値を言う事前条件の分岐は、onRead を通らない。経路のどの記録より前の読み（-1）
	for _, h := range hits {
		if onRead[h.point] {
			continue
		}
		var items []int32
		plain, sums := true, false
		for _, row := range vl.points[h.point].rows {
			items = exprItems(row.expr, items)
			plain = plain && vl.plainReads(row.expr)
			sums = sums || readsSum(row.expr)
		}
		read(staleHit{point: h.point}, items, -1, plain, sums)
	}
	for _, parent := range parents {
		changes = append(changes, seen[parent]...)
	}
	for _, r := range reads {
		if len(r.changes) < len(seen[r.parent]) {
			// 要素を add の前に読むなら、解くのは足す前の集合。同じ集合に remove もあれば、どちらの集合を解いても、読めない読みがある
			added := false
			if r.elems && slices.ContainsFunc(seen[r.parent][len(r.changes):], func(c collChange) bool { return c.add }) {
				if slices.ContainsFunc(seen[r.parent], func(c collChange) bool { return !c.add }) {
					added = true
				} else {
					solveBefore[r.parent] = true
				}
			}
			// あとの読みで件数のほかを読んでいれば、前の読みより後で分かるので、ここで確かめる
			if (other[r.parent] || added) && len(bad) == 0 {
				c := firstRead[r.parent][0]
				c.path, c.added = sh.items[r.parent].coll, added
				bad = append(bad, c)
			}
			early = append(early, r)
		}
	}
	// 件数の条件は maxChanges 件までの変化で作る（values.go の sizeNode）
	for parent, cs := range seen {
		if len(cs) > maxChanges {
			for _, c := range firstRead[parent] {
				c.path = sh.items[parent].coll
				bad = append(bad, c)
			}
		}
	}
	return collPath{changes: changes, bad: bad, reads: reads, early: early, solveBefore: solveBefore}
}

// 集合の変化を言う語。add は「追加」、remove は「削除」。tail が "の" なら件数の条件の項目の名前の前に付ける
// 「「追加先のグループ」の追加後の」、"に、" なら要素を読む条件の文の先頭に置く「「追加先のグループ」の追加後に、」
// （名前に付けると、要素の条件が、足すレコードにかかるように読める）。
// time は、読む時点が変化の "後" か "前" か。
func (m *Model) changePrefix(changes []collChange, time, tail string) string {
	var parts []string
	for _, c := range changes {
		verb := "削除"
		if c.add {
			verb = "追加"
		}
		parts = append(parts, "「"+m.givenText(c.member)+"」の"+verb)
	}
	// 2回以上は、「後」が最後の1つだけにかかって読めるので、まとめて「のあと」で受ける
	word := time
	if len(parts) > 1 {
		word = "の" + time
		if time == "後" {
			word = "のあと"
		}
	}
	return strings.Join(parts, "と") + word + tail
}

// given の説明。トリガーによって違うか、無ければ、given の名前。
func (m *Model) givenText(name string) string {
	var texts []string
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			if m.sectionTriggers != nil && !m.sectionTriggers[triggerName([]string{sname, ename})] {
				continue
			}
			for _, it := range m.entryBody(sys.Entries[ename]) {
				if g, ok := it.(*syntax.Given); ok && g.Name == name && g.Text != "" && !slices.Contains(texts, g.Text) {
					texts = append(texts, g.Text)
				}
			}
		}
	}
	if len(texts) == 1 {
		return texts[0]
	}
	return name
}

// 表の値の組の、集合の変化。modelValue は変える前の値を書き、rowCondition は項目の名前に changePrefix を付ける。
type modelChange struct {
	collChange
	prefix, lead string
	// 解いた集合が、変える前の集合（表に書くときに、足し引きしない）
	solvedBefore bool
}

// テストケースのピンの、集合の変化を、行の値の組に付ける。
func (m *Model) withChanges(md *vModel, pins []vPin) *vModel {
	var cs []collChange
	before := map[int32]bool{}
	for _, p := range pins {
		if c := (collChange{p.item, p.change > 0, p.member}); p.change != 0 && !slices.Contains(cs, c) {
			cs = append(cs, c)
			before[c.item] = p.solveBefore
		}
	}
	if md == nil || len(cs) == 0 {
		return md
	}
	byItem := map[int32][]collChange{}
	for _, c := range cs {
		byItem[c.item] = append(byItem[c.item], c)
	}
	out := *md
	out.changes = nil
	for _, c := range cs {
		// 解いた値の組の件数と中身は、解く集合の時点の値
		time := "後"
		if before[c.item] {
			time = "前"
		}
		out.changes = append(out.changes, modelChange{collChange: c, prefix: m.changePrefix(byItem[c.item], time, "の"), lead: m.changePrefix(byItem[c.item], time, "に、"), solvedBefore: before[c.item]})
	}
	return &out
}

// 変化のある集合の項目の名前に prefix を付けた、値の層の複製。中の項目の名前は変えず、要素を読む条件は writerFor が
// 元の名前で書いて、文の先頭に lead を置く。
func (vl *valueLayer) renamed(changes []modelChange) *valueLayer {
	v, sh := *vl, *vl.vShared
	sh.items = slices.Clone(sh.items)
	v.leads, v.unrenamed = map[int32]string{}, vl
	for _, c := range changes {
		if _, done := v.leads[c.item]; done {
			continue
		}
		v.leads[c.item] = c.lead
		sh.items[c.item].name = c.prefix + sh.items[c.item].name
	}
	v.vShared = &sh
	return &v
}

// items を読む条件の文を書く値の層と、文の先頭に置く語。
func (vl *valueLayer) writerFor(items []int32) (*valueLayer, string) {
	for _, i := range items {
		if i < 0 {
			continue
		}
		p := vl.items[i].parent
		// 要素の合計の項目は、その集合を読む
		if aux := vl.items[i].aux; aux > 0 && vl.links[aux-1].kind == linkListSum {
			p = vl.links[aux-1].many
		}
		if c := vl.countedColl(vref{item: i}); c >= 0 {
			p = c
		}
		if p >= 0 && vl.leads[p] != "" {
			return vl.unrenamed, vl.leads[p]
		}
	}
	return vl, ""
}

// 経路の呼び出しより前に add と remove がある集合を読むなら、その文に「〜の追加後」を付ける Model。無ければ m。
func (m *Model) withChangedNames(sq *sequence, p *keptPath) *Model {
	if m.vals == nil {
		return m
	}
	changes, _ := m.collChanges(sq, p)
	if len(changes) == 0 {
		return m
	}
	return m.renamedFor(sq, p, changes, nil)
}

// changes の集合の項目の名前に、変化を言う語を付けた Model。before にある集合は、その語にする。
func (m *Model) renamedFor(sq *sequence, p *keptPath, changes []collChange, before map[int32]string) *Model {
	triggers := map[string]bool{}
	for _, tr := range pathTriggers(sq, p) {
		triggers[triggerName(tr)] = true
	}
	labels := m.collLabels(triggers)
	byItem := map[int32][]collChange{}
	for _, c := range changes {
		byItem[c.item] = append(byItem[c.item], c)
	}
	// 名前は、経路のトリガーの given の説明で決める
	base, sh := *m.vals, *m.vals.vShared
	sh.items = slices.Clone(sh.items)
	base.vShared = &sh
	var cs []modelChange
	for _, c := range changes {
		prefix, lead := m.changePrefix(byItem[c.item], "後", "の"), m.changePrefix(byItem[c.item], "後", "に、")
		if b, ok := before[c.item]; ok {
			prefix, lead = b, strings.TrimSuffix(b, "の")+"に、"
		}
		cs = append(cs, modelChange{collChange: c, prefix: prefix, lead: lead})
		for i := range sh.items {
			if it := &sh.items[i]; it.parent == c.item {
				it.name = labels[c.item] + "." + sh.hopPrefix(it.hop) + sh.items[it.base].name
			}
		}
		sh.items[c.item].name = labels[c.item]
	}
	v := *m
	v.vals = base.renamed(cs)
	return &v
}

// 行の値の組が足すか外すレコードの項目のうち、reads の集合が読むもの（out に足して、番号の順）。
func (vl *valueLayer) changedReads(out []int32, md *vModel, reads []int32) []int32 {
	n := len(out)
	for _, ch := range md.changes {
		if !slices.ContainsFunc(reads, func(i int32) bool { return i == ch.item || vl.items[i].parent == ch.item }) {
			continue
		}
		for _, k := range listKids(vl, ch.item) {
			if i := vl.changedRecord(k, ch.member); !slices.Contains(out, i) {
				out = append(slices.Clip(out), i)
			}
		}
	}
	if len(out) > n {
		slices.Sort(out)
	}
	return out
}

// 集合の中の項目 k について、given の名前 member のレコードの値を持つ項目。
func (vl *valueLayer) changedRecord(k int32, member string) int32 {
	base := vl.items[k].base
	if hop := vl.items[k].hop; hop != "" {
		member = vl.hopQual(member, hop)
	}
	if q, ok := vl.qualOf[qualKey{base, member}]; ok && !vl.aliased[q] {
		return q
	}
	return base
}

// 「all 端 is given」の条件のあとに足した集合: 全部が given かまたは足したレコードで、足したほかにレコードがあれば、
// その中に given のレコードがある。
func (vl *valueLayer) allOrAdded(p vPin) *fNode {
	var alts []*fNode
	for _, name := range append([]string{p.member}, strings.Split(p.added, "\x00")...) {
		if n := vl.memberNode[memberKey{p.item, name, false}]; n != nil {
			alts = append(alts, n.lit.q)
		}
	}
	own := vl.memberNode[memberKey{p.item, p.member, false}]
	if own == nil || len(alts) == 0 {
		return nil
	}
	all := leaf(lit{kind: lQuant, all: true, q: &fNode{op: fOr, kids: alts}, many: p.item})
	rest := vl.sizeNode[sizeKey{p.item, -1, p.delta}]
	if rest == nil {
		return all
	}
	return fAndOf(all, &fNode{op: fOr, kids: []*fNode{rest, own}})
}

// 記録した変更1つで、end の側の集合に足すか外すレコード。owner は集合を持つ given、elem は足すか外す given。
type changedMember struct {
	owner, elem string
	add         bool
}

// ev が end の側の集合に行う変更。読めない形なら false。
func changedMembers(ev traceEvent, end *refEnd) ([]changedMember, bool) {
	c := ev.rel().changed
	if c.multi() {
		owner, elem := ev.rel().changeOwner, ev.rel().changeItem
		if c != end {
			owner, elem = elem, owner
		}
		return []changedMember{{owner, elem, ev.rel().changeAdd}}, owner != "" && elem != ""
	}
	// 多重度 0..1 か 1 の関連端の move。end は逆方向で、指す先の集合にレコードを足し引きする
	if ev.rel().changeOwner == "" || ev.rel().changeFrom == "?" {
		return nil, false
	}
	var out []changedMember
	if ev.rel().changeFrom != "" {
		out = append(out, changedMember{ev.rel().changeFrom, ev.rel().changeOwner, false})
	}
	if ev.rel().changeItem != "" {
		out = append(out, changedMember{ev.rel().changeItem, ev.rel().changeOwner, true})
	}
	return out, true
}

// given の a と b が同じレコードかを、経路の条件（is、is not）から決める。決まらなければ decided が false。
func sameGiven(trace []traceEvent, a, b string) (same, decided bool) {
	if a == b {
		return true, true
	}
	// a は given、b は given か、関係をたどった名前（社員.本人）
	key := "same\x00" + min(a, b) + "=" + max(a, b)
	for _, ev := range trace {
		switch {
		case ev.to == key:
			return ev.rel().same[0] != "", true
		case ev.rel().same == [2]string{b, a}:
			return true, true
		case ev.rel().differ == [2]string{b, a}:
			return false, true
		}
	}
	return false, false
}

// end が、集合の名前の途中の関連端（名前が3つ以上のときの、最後を除く関連端）か。
func (m *Model) onCollPath(path string, end *refEnd) bool {
	segs := strings.Split(path, ".")
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			for _, it := range m.entryBody(sys.Entries[ename]) {
				g, ok := it.(*syntax.Given)
				if !ok || g.Name != segs[0] {
					continue
				}
				ent, _ := m.givenEntity(g, scope{sys: sys})
				for _, s := range segs[1 : len(segs)-1] {
					r := m.refs[ent][s]
					if r == nil {
						break
					}
					if r == end {
						return true
					}
					ent = r.target
				}
			}
		}
	}
	return false
}

// noSumAfter は、テストが、項目を作らない結果と比べるためのもの。
var noSumAfter bool

// sumAfter の鍵。res は一覧の合計の項目、members は足すレコードの given の名前（名前の順で \x00 でつなぐ）。
type sumKey struct {
	res     int32
	members string
}

// 集合を add か remove か move で変える文が furumospec にあり、その集合の合計を読む式があるとき、合計に、足し外しする
// レコードの値を足した項目を作る（変える前と後の両方で合計を読む経路が使う。shiftCounts）。足すレコードは、2件まで。
// 経路は、補助の項目を作り終えたあとで分かるので、経路を見ずに、この条件で作る。
func (m *Model) sumAfterItems() {
	vl := m.vals
	sh := vl.vShared
	if noSumAfter || len(sh.collOf) == 0 || !slices.ContainsFunc(sh.links, func(ln vLink) bool { return ln.kind == linkListSum }) {
		return
	}
	// 変える文の、関連端の名前と、足し外しするレコードの given の名前
	changed := map[string][]string{}
	note := func(ref string, givens ...string) {
		for _, g := range givens {
			if !slices.Contains(changed[ref], g) {
				changed[ref] = append(changed[ref], g)
			}
		}
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entries) {
			walkItems(m.entryBody(sys.Entries[ename]), func(it syntax.Item) {
				switch c := it.(type) {
				case *syntax.SetChange:
					if n := len(c.Target); n > 1 {
						note(c.Target[n-1], c.Item, c.Target[0])
					}
				case *syntax.Move:
					if n := len(c.Target); n > 1 {
						note(c.Target[n-1], c.Target[0], c.To)
					}
				}
			})
		}
	}
	for _, path := range sortedKeys(sh.collOf) {
		parent := sh.collOf[path]
		end := sh.collEnd[parent]
		if end == nil {
			continue
		}
		var members []string
		for _, e := range []*refEnd{end, end.inverse, end.inverseOf} {
			if e == nil {
				continue
			}
			for _, g := range changed[e.decl.Name] {
				if !slices.Contains(members, g) {
					members = append(members, g)
				}
			}
		}
		slices.Sort(members)
		var sets [][]string
		for i, a := range members {
			sets = append(sets, []string{a})
			for _, b := range members[i+1:] {
				sets = append(sets, []string{a, b})
			}
		}
		for li := range sh.links {
			ln := sh.links[li]
			if ln.kind != linkListSum || ln.many != parent {
				continue
			}
			for _, set := range sets {
				ts := []linTerm{{ref: vref{item: ln.res}, k: 1}}
				k, ok := int64(0), true
				for _, member := range set {
					for _, t := range ln.ts {
						r := t.ref
						if r.item >= 0 && !r.count && sh.items[r.item].parent == parent {
							// 要素ごとの計算の項目は、レコードの項目に置き換えられない
							ok = ok && sh.items[r.item].aux == 0
							r.item = vl.changedRecord(r.item, member)
						}
						ts = append(ts, linTerm{ref: r, k: t.k})
					}
					k += ln.c
				}
				if !ok {
					continue
				}
				c := &compiler{b: vl.top}
				if r, made := c.auxOf(linkSum, ts, k); made {
					if sh.sumAfter == nil {
						sh.sumAfter = map[sumKey]int32{}
					}
					sh.sumAfter[sumKey{ln.res, strings.Join(set, "\x00")}] = r.item
				}
			}
		}
	}
}

// r が、要素の合計の項目か。
func (vl *valueLayer) listSum(r vref) bool {
	if r.item < 0 || r.count {
		return false
	}
	aux := vl.items[r.item].aux
	return aux > 0 && vl.links[aux-1].kind == linkListSum
}

// r が足し引きの補助の項目で、集合の件数を足しているなら、その集合。無ければ -1。
func (vl *valueLayer) countedColl(r vref) int32 {
	if r.item < 0 || r.count {
		return -1
	}
	if aux := vl.items[r.item].aux; aux > 0 && vl.links[aux-1].kind == linkSum {
		for _, t := range vl.links[aux-1].ts {
			if t.ref.count {
				return t.ref.item
			}
			if c := vl.countedColl(t.ref); c >= 0 {
				return c
			}
		}
	}
	return -1
}

type memberIfKey struct {
	set  *syntax.Given
	name string
}

// 値の項目の条件がある集合は、1件の given のレコードが state の条件に合っても、値の条件を満たすときだけ入る。
// 「条件を満たさないか、集合にそのレコードがある」を、集合と given の名前ごとに作る。
func (m *Model) memberIfNodes(names map[string]bool) {
	vl := m.vals
	for g, q := range vl.setElems {
		parent, ok := vl.collOf[g.Name]
		if !ok {
			continue
		}
		size := vl.sizeNode[sizeKey{parent, 1, 0}]
		for _, name := range sortedKeys(names) {
			cond := vl.ofRecord(q, parent, name)
			member := vl.memberNode[memberKey{parent, name, false}]
			if cond == nil || member == nil || size == nil {
				continue
			}
			if vl.memberIf == nil {
				vl.memberIf = map[memberIfKey]*fNode{}
			}
			vl.memberIf[memberIfKey{g, name}] = fOrOf(negNode(cond, vl.all), fAndOf(member, size))
		}
		// 2件とも条件を満たすなら、集合は2件以上で、1件目と2件目は別の要素
		two := vl.sizeNode[sizeKey{parent, 1, 1}]
		for _, a := range sortedKeys(names) {
			for _, b := range sortedKeys(names) {
				ca, cb := vl.ofRecord(q, parent, a), vl.ofRecord(q, parent, b)
				x, y := vl.memberAt[memberAtKey{parent, a, 1}], vl.memberAt[memberAtKey{parent, b, 2}]
				if a >= b || ca == nil || cb == nil || x == nil || y == nil || two == nil {
					continue
				}
				if vl.memberIfPair == nil {
					vl.memberIfPair = map[memberIfPairKey]*fNode{}
				}
				vl.memberIfPair[memberIfPairKey{g, a, b}] = fOrOf(negNode(ca, vl.all), negNode(cb, vl.all), fAndOf(x, y, two))
			}
		}
	}
}

// 集合の中の1件についての条件 n を、given の名前 name のレコードの項目についての条件にする。レコードの項目を値が読んで
// いないか、比較と列挙のほかの形（計算、文字列）があれば nil。
func (vl *valueLayer) ofRecord(n *fNode, parent int32, name string) *fNode {
	if n.op == fLit {
		l := n.lit
		if l.kind != lDiff && l.kind != lEnum {
			return nil
		}
		for _, r := range []*vref{&l.x, &l.y} {
			if r.item < 0 || l.kind == lEnum && r == &l.y {
				continue
			}
			it := &vl.items[r.item]
			if it.aux > 0 || r.count {
				return nil
			}
			if it.parent != parent {
				continue
			}
			q, ok := vl.qualOf[qualKey{it.base, name}]
			if !ok || vl.aliased[q] {
				return nil
			}
			r.item, r.copy = q, 0
		}
		return leaf(l)
	}
	kids := make([]*fNode, len(n.kids))
	for i, k := range n.kids {
		if kids[i] = vl.ofRecord(k, parent, name); kids[i] == nil {
			return nil
		}
	}
	return &fNode{op: n.op, kids: kids}
}

// 集合のレコードからたどった先の項目の名前の前に付ける語（「商品の」）。たどっていなければ空。
func (sh *vShared) hopPrefix(hop string) string {
	if hop == "" {
		return ""
	}
	return strings.ReplaceAll(hop, ".", "の") + "の"
}

// path の集合の、たどった先の項目と、given の名前 name のレコードから同じ関連端をたどった項目の組。
func (vl *valueLayer) hopItems(path, name string) (out []struct{ child, other int32 }) {
	for i := range vl.items {
		it := &vl.items[i]
		if it.coll != path || it.hop == "" || it.kind == vText {
			continue
		}
		if q, ok := vl.qualOf[qualKey{it.base, vl.hopQual(name, it.hop)}]; ok {
			// その entity の given が1つなら、名前を付けない項目にまとめてある
			if vl.aliased[q] {
				q = it.base
			}
			out = append(out, struct{ child, other int32 }{int32(i), q})
		}
	}
	return out
}
