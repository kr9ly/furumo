package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// レコードの生成と削除を、隠れた state の遷移に置き換える。
//
// 存在するかは、entity ごとの隠れた state（syntax.ExistState。値は無と有、初期値は無）で持つ。初期値はノードに持たないので、
// まだ作っていないレコードは、いまの初期値の state と同じに、ノードの大きさに入らない。
//
//   - create 名前: 種類 { … } は、その名前の given と、存在しないレコードだけを残す文、無から有への move、{ } の値の move
//   - create 名前 { … }（受け取った given の名前で作る）は、given を足さないほかは同じ
//   - delete 名前 は、有から無への move と、レコードの値を外す文（syntax.Forget）
//   - 0..1 を書かない given は、存在するレコードだけを残す文を続ける
//   - 「名前 is null」「名前 is not null」は、隠れた state の条件
//
// 隠れた state を持つ entity は、create か delete か、0..1 の given か、external を書いたもの。どれも無ければ、いまと同じ。
// create も delete も無い entity は、存在するかを、読むたびにどちらでもありうる値として読む（flow.split）。
func (m *Model) lowerExistence(files []*syntax.File) {
	// system は、いくつものファイルに分けて書ける。entity と、それを読むトリガーが別のファイルでもよいので、まとめて置き換える
	var order []*syntax.System
	merged := map[string]*syntax.System{}
	for _, f := range files {
		for _, it := range f.Items {
			if sys, ok := it.(*syntax.System); ok {
				if merged[sys.Name] == nil {
					merged[sys.Name] = &syntax.System{Node: sys.Node, Name: sys.Name}
					order = append(order, merged[sys.Name])
				}
				merged[sys.Name].Items = append(merged[sys.Name].Items, sys.Items...)
			}
		}
	}
	for _, sys := range order {
		m.lowerSystem(sys)
	}
}

func (m *Model) lowerSystem(sys *syntax.System) {
	ents := map[string]*syntax.Entity{}
	for _, it := range sys.Items {
		if e, ok := it.(*syntax.Entity); ok {
			ents[e.Name] = e
		}
	}
	if len(ents) == 0 {
		return
	}
	// トリガーの本体ごとに、given と create の名前から entity を引く。画面の中の本体は、画面の given の名前も引ける
	bodies, parents := triggerBodies(sys.Items, -1, nil, nil)
	need := map[*syntax.Entity]bool{}
	tracked := map[*syntax.Entity]bool{}
	for _, e := range ents {
		for _, it := range e.Items {
			if _, ok := it.(*syntax.External); ok {
				need[e] = true
			}
		}
	}
	// process の本体では、引数の名前からも entity を引く
	params := map[*[]syntax.Item][]syntax.Param{}
	for _, it := range sys.Items {
		if p, ok := it.(*syntax.Process); ok {
			params[&p.Body] = p.Params
		}
	}
	names := make([]map[string]*syntax.Entity, len(bodies))
	// 無いことがある given の名前。これをたどって決める given も、無いことがある
	optional := make([]map[string]bool, len(bodies))
	for i, b := range bodies {
		names[i], optional[i] = map[string]*syntax.Entity{}, map[string]bool{}
		if p := parents[i]; p >= 0 {
			for name, v := range optional[p] {
				optional[i][name] = v
			}
			for name, e := range names[p] {
				names[i][name] = e
			}
		}
		for _, p := range params[b] {
			if len(p.Type) == 1 && ents[p.Type[0]] != nil {
				names[i][p.Name] = ents[p.Type[0]]
			}
		}
		walkLowerItems(*b, func(it syntax.Item) {
			switch it := it.(type) {
			case *syntax.Given:
				if e := givenTypeEntity(it.Type, names[i], ents); e != nil {
					if len(it.Type) > 1 {
						it.Optional = optional[i][it.Type[0]] || mayBeUnlinked(it.Type, names[i], ents)
					}
					names[i][it.Name] = e
					optional[i][it.Name] = it.Optional || it.Mult == "0..1"
					if it.Mult == "0..1" {
						need[e] = true
					}
				}
			case *syntax.Create:
				if len(it.Type) == 1 && ents[it.Type[0]] != nil {
					names[i][it.Name] = ents[it.Type[0]]
				}
			}
		})
		walkLowerItems(*b, func(it syntax.Item) {
			var name string
			switch it := it.(type) {
			case *syntax.Create:
				name = it.Name
				if it.Mult == "*" {
					it.Born = bornNames(*b)
				}
				if names[i][name] == nil {
					if len(it.Type) == 0 {
						m.errf(it, "\"create %s\" needs a given with that name, or \"create %s: <entity>\"", name, name)
					} else {
						m.errf(it, "entity %q does not exist in this system", strings.Join(it.Type, "."))
					}
				}
			case *syntax.Delete:
				switch {
				case it.All && len(it.Target) == 1:
					// 集合を受け取る given の件を全部消す
					name = it.Target[0]
				case it.All:
					// 消すレコードの entity は、逆方向の関連端の指す先。書けない形は、名前の解決が報告する
					if len(it.Target) == 2 && names[i][it.Target[0]] != nil {
						if r, ok := entityItem(names[i][it.Target[0]], it.Target[1]).(*syntax.Reference); ok && r.Inverse != "" && len(r.Type) == 1 {
							if e := ents[r.Type[0]]; e != nil {
								need[e], tracked[e] = true, true
							}
						}
					}
				case len(it.Target) != 1 || names[i][it.Target[0]] == nil:
					m.errf(it, "\"delete\" takes the name of a given or a created record. %q is not one", strings.Join(it.Target, "."))
				default:
					name = it.Target[0]
				}
			default:
				return
			}
			if e := names[i][name]; e != nil {
				need[e], tracked[e] = true, true
			}
		})
	}
	m.checkRecordsCanExist(bodies, names, ents)
	if len(need) == 0 {
		return
	}
	// 外で作られるレコードが、多重度 1 の関連端で、始めに存在しないレコードを指すなら、そのレコードも始めは存在しない。
	// 指す先ができたあとに、外で作られる（多重度 1 の関連端は、存在するあいだ必ず指している）
	for changed := true; changed; {
		changed = false
		for _, e := range ents {
			if tracked[e] || externalOf(e) == nil {
				continue
			}
			for _, it := range e.Items {
				if r, ok := it.(*syntax.Reference); ok && r.Inverse == "" && r.Mult == "1" && len(r.Type) == 1 && tracked[ents[r.Type[0]]] {
					need[e], tracked[e], changed = true, true, true
					break
				}
			}
		}
	}
	// [0..1] の given で読まれる entity は、レコードが無い場合も読む
	optionalRead := map[*syntax.Entity]bool{}
	for i, b := range bodies {
		walkLowerItems(*b, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				if e := names[i][g.Name]; e != nil && (g.Mult == "0..1" || optional[i][g.Name]) {
					optionalRead[e] = true
				}
			}
		})
	}
	if m.existStates == nil {
		m.existStates, m.existTracked = map[*syntax.Entity]*syntax.State{}, map[*syntax.State]bool{}
	}
	for e := range need {
		st := existStateOf(e)
		if st == nil {
			st = &syntax.State{Node: syntax.Node{Kind: "state", Line: e.Line, Path: e.Path}, Name: syntax.ExistState,
				Values: []*syntax.Value{{Name: syntax.ExistNo}, {Name: syntax.ExistYes}}}
			e.Items = append(e.Items, st)
		}
		m.existStates[e] = st
		m.existTracked[st] = tracked[e]
		if externalOf(e) != nil && !tracked[e] && !optionalRead[e] && !countExistInIdentity {
			st.Kind = alwaysExistsKind
		}
		// 外で作られるレコードを削除か作成する entity は、存在するかをノードに持つので、状態のグラフに、外で作られて
		// 存在するようになるエッジを足す（値の external と同じ）。create も delete も無ければ、ノードに持たず、読むたびに
		// どちらでもありうる値として読むので、足さない
		if x := externalOf(e); x != nil && tracked[e] {
			yes := st.Values[1]
			if len(yes.Items) == 0 {
				yes.Items = []syntax.Item{&syntax.External{Node: x.Node, Reason: x.Reason}}
			}
		}
	}
	for i, b := range bodies {
		*b = m.lowerItems(*b, names[i])
	}
}

// 始めから存在し、無くなることが無いレコードの、存在の state の Kind。外で作られ、create も delete も無く、[0..1] の
// given で読まれない entity のもの。読むと「存在する」の値が組み合わせに入るが、入っていない組み合わせと振る舞いは
// 同じなので、状態遷移グラフのノードと、手順の探索の状態を区別するときは、入っていないのと同じに扱う。値は残すので、
// state の例の文は変わらない。
const alwaysExistsKind = "state always exists"

// テストが立てる。存在の値も区別に数えて、数えないときと、報告と文書が同じになるかを比べる。
var countExistInIdentity bool

// 本体の中の、1件を作る create の名前。
func bornNames(items []syntax.Item) []string {
	var out []string
	walkLowerItems(items, func(it syntax.Item) {
		if c, ok := it.(*syntax.Create); ok && c.Mult != "*" {
			out = append(out, c.Name)
		}
	})
	return out
}

// entity の「external "理由"」。無ければ nil。
func externalOf(e *syntax.Entity) *syntax.External {
	for _, it := range e.Items {
		if x, ok := it.(*syntax.External); ok {
			return x
		}
	}
	return nil
}

// entity が持つ隠れた state。まだ足していなければ nil。
func existStateOf(e *syntax.Entity) *syntax.State {
	for _, it := range e.Items {
		if st, ok := it.(*syntax.State); ok && st.Name == syntax.ExistState {
			return st
		}
	}
	return nil
}

// 文の並びの create、delete、given を置き換え、条件の「名前 is null」を隠れた state の条件にする。入れ子のブロックも置き換える。
func (m *Model) lowerItems(items []syntax.Item, names map[string]*syntax.Entity) []syntax.Item {
	var out []syntax.Item
	exist := func(at syntax.Node, name string, yes bool) *syntax.Exists {
		return &syntax.Exists{Node: syntax.Node{Kind: "exists", Line: at.Line, Path: at.Path}, Given: name, Yes: yes}
	}
	move := func(at syntax.Node, target []string, from []string, to string, inits []syntax.Init) *syntax.Move {
		return &syntax.Move{Node: syntax.Node{Kind: "move", Line: at.Line, Path: at.Path}, Target: target, From: from, To: to, Inits: inits}
	}
	for i, it := range items {
		switch it := it.(type) {
		case *syntax.Given:
			out = append(out, it)
			next, _ := elemAt(items, i+1).(*syntax.Exists)
			if e := names[it.Name]; e != nil && m.existStates[e] != nil && it.Mult == "" && !it.Created && next == nil {
				x := exist(it.Node, it.Name, true)
				if it.Optional {
					x.Optional = it
				}
				out = append(out, x)
			}
			continue
		case *syntax.Create:
			out = append(out, it)
			e := names[it.Name]
			if e == nil || m.existStates[e] == nil || it.Lowered || it.Mult == "*" {
				continue
			}
			it.Lowered = true
			if len(it.Type) > 0 {
				out = append(out, &syntax.Given{Node: syntax.Node{Kind: "given", Line: it.Line, Path: it.Path}, Name: it.Name, Type: it.Type, Text: it.Text, Created: true})
			}
			missing := exist(it.Node, it.Name, false)
			missing.Create = it
			if len(it.Type) == 0 {
				if m.createdByName == nil {
					m.createdByName = map[string]bool{}
				}
				m.createdByName[it.Name] = true
			}
			born := move(it.Node, []string{it.Name, syntax.ExistState}, []string{syntax.ExistNo}, syntax.ExistYes, nil)
			out = append(out, missing, born)
			for _, in := range it.Inits {
				switch d := entityItem(e, in.Name).(type) {
				case *syntax.State:
					if len(d.Values) > 0 {
						out = append(out, move(it.Node, []string{it.Name, in.Name}, []string{d.Values[0].Name}, in.Value, in.Inner))
					}
				case *syntax.Reference:
					link := move(it.Node, []string{it.Name, in.Name}, []string{syntax.Null}, in.Value, nil)
					link.Created = true
					out = append(out, link)
				default:
					// 値の層の項目の値。項目の名前かどうかは、値の層が確かめる
					born.Fields = append(born.Fields, in)
				}
			}
			continue
		case *syntax.Delete:
			out = append(out, it)
			if it.All || len(it.Target) != 1 || it.Lowered {
				continue
			}
			it.Lowered = true
			if e := names[it.Target[0]]; e != nil && m.existStates[e] != nil {
				out = append(out, move(it.Node, []string{it.Target[0], syntax.ExistState}, []string{syntax.ExistYes}, syntax.ExistNo, nil),
					&syntax.Forget{Node: syntax.Node{Kind: "forget", Line: it.Line, Path: it.Path}, Target: it.Target[0]})
			}
			continue
		case *syntax.When:
			if it.Cond != nil {
				it.Cond = lowerNull(it.Cond, names, m.existStates)
			}
			it.Body = m.lowerItems(it.Body, names)
		case *syntax.Invariant:
			it.Expr = lowerNull(it.Expr, names, m.existStates)
		case *syntax.Call:
			it.Body = m.lowerItems(it.Body, names)
		case *syntax.Tx:
			it.Body = m.lowerItems(it.Body, names)
		}
		out = append(out, it)
	}
	return out
}

func elemAt(items []syntax.Item, i int) syntax.Item {
	if i < len(items) {
		return items[i]
	}
	return nil
}

// 「名前 is null」「名前 is not null」を、隠れた state の条件にする。名前は、隠れた state を持つ entity の given か create。
func lowerNull(e syntax.Expr, names map[string]*syntax.Entity, states map[*syntax.Entity]*syntax.State) syntax.Expr {
	switch x := e.(type) {
	case *syntax.Binary:
		x.Left, x.Right = lowerNull(x.Left, names, states), lowerNull(x.Right, names, states)
		return x
	case *syntax.Atom:
		if len(x.Path) != 1 || len(x.Values) != 1 || x.Values[0] != syntax.Null || x.Quant != "" {
			return x
		}
		if ent := names[x.Path[0]]; ent == nil || states[ent] == nil {
			return x
		}
		v := syntax.ExistNo
		if x.Not {
			v = syntax.ExistYes
		}
		return &syntax.Atom{Kind: x.Kind, Path: []string{x.Path[0], syntax.ExistState}, Values: []string{v}}
	}
	return e
}

// entity の直下の、名前の state か関連端。
func entityItem(e *syntax.Entity, name string) syntax.Item {
	for _, it := range e.Items {
		switch it := it.(type) {
		case *syntax.State:
			if it.Name == name {
				return it
			}
		case *syntax.Reference:
			if it.Name == name {
				return it
			}
		}
	}
	return nil
}

// system の中の、トリガーと処理の本体（文の並び）への参照と、それを含む画面の並びの位置（無ければ-1）。置き換えた並びを、そこに戻す。
func triggerBodies(items []syntax.Item, parent int, out []*[]syntax.Item, parents []int) ([]*[]syntax.Item, []int) {
	add := func(b *[]syntax.Item) {
		out, parents = append(out, b), append(parents, parent)
	}
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Entry:
			add(&it.Body)
		case *syntax.Process:
			add(&it.Body)
		case *syntax.On:
			add(&it.Body)
		case *syntax.Do:
			add(&it.Body)
		case *syntax.Screen:
			add(&it.Items)
			out, parents = triggerBodies(it.Items, len(out)-1, out, parents)
		}
	}
	return out, parents
}

// たどる関連端のどれかが、指す先が無いことがある（多重度が 1 でない）か。
func mayBeUnlinked(typ []string, names, ents map[string]*syntax.Entity) bool {
	e := names[typ[0]]
	for _, seg := range typ[1:] {
		if e == nil {
			return false
		}
		r, _ := entityItem(e, seg).(*syntax.Reference)
		if r == nil || len(r.Type) != 1 {
			return false
		}
		if r.Mult != "1" {
			return true
		}
		e = ents[r.Type[0]]
	}
	return false
}

// given の型が指す entity。関係で決める given（会員.カート）は、関連端をたどった先。
func givenTypeEntity(typ []string, names, ents map[string]*syntax.Entity) *syntax.Entity {
	if len(typ) == 1 {
		return ents[typ[0]]
	}
	if len(typ) == 0 {
		return nil
	}
	e := names[typ[0]]
	for _, seg := range typ[1:] {
		if e == nil {
			return nil
		}
		r, _ := entityItem(e, seg).(*syntax.Reference)
		if r == nil || len(r.Type) != 1 {
			return nil
		}
		e = ents[r.Type[0]]
	}
	return e
}

// usecase の case の「名前 is null」「名前 is not null」を、トリガーの given の名前について、隠れた state の条件にする。
func (m *Model) lowerCaseNulls(u *syntax.Usecase) {
	var walk func(items []syntax.Item, names map[string]*syntax.Entity)
	namesOf := func(from *syntax.From) map[string]*syntax.Entity {
		body, _, sc, ok := m.trigger(from.Path)
		if !ok {
			return nil
		}
		names := map[string]*syntax.Entity{}
		for name, e := range sc.givens {
			names[name] = e
		}
		walkLowerItems(body, func(it syntax.Item) {
			if g, ok := it.(*syntax.Given); ok {
				if e, _ := m.givenEntity(g, sc); e != nil {
					names[g.Name] = e
				}
			}
		})
		return names
	}
	walk = func(items []syntax.Item, names map[string]*syntax.Entity) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.From:
				if it.HasBlock {
					walk(it.Items, namesOf(it))
				} else {
					names = namesOf(it)
				}
			case *syntax.Case:
				if it.Cond != nil {
					if a, ok := lowerNull(it.Cond, names, m.existStates).(*syntax.Atom); ok {
						it.Cond = a
					}
				}
				walk(it.Items, names)
			}
		}
	}
	walk(u.Items, nil)
}

// 文の並びを、入れ子のブロックまでたどる。
func walkLowerItems(items []syntax.Item, fn func(syntax.Item)) {
	for _, it := range items {
		fn(it)
		switch it := it.(type) {
		case *syntax.When:
			walkLowerItems(it.Body, fn)
		case *syntax.Call:
			walkLowerItems(it.Body, fn)
		case *syntax.Tx:
			walkLowerItems(it.Body, fn)
		}
	}
}

// given で受け取る entity のレコードは、furumospecの create で作るか、external で furumospec の外で作られると書く。
// どちらも無ければ、そのレコードはいつまでも存在しないので、エラーにする。external は、entity の中か、state の値の中に書く。
// entity ごとに、書いた順で最初の given に1回だけ知らせる
func (m *Model) checkRecordsCanExist(bodies []*[]syntax.Item, names []map[string]*syntax.Entity, ents map[string]*syntax.Entity) {
	created := map[*syntax.Entity]bool{}
	for i, b := range bodies {
		walkLowerItems(*b, func(it syntax.Item) {
			if c, ok := it.(*syntax.Create); ok && names[i][c.Name] != nil {
				created[names[i][c.Name]] = true
			}
		})
	}
	told := map[*syntax.Entity]bool{}
	for i, b := range bodies {
		walkLowerItems(*b, func(it syntax.Item) {
			g, ok := it.(*syntax.Given)
			if !ok {
				return
			}
			e := names[i][g.Name]
			if e == nil || created[e] || told[e] || externalOf(e) != nil || hasExternalValue(e.Items) {
				return
			}
			told[e] = true
			m.errf(g, "given %q reads entity %q, but no record of it can exist. write create for it in a trigger, or external \"reason\" in the entity", g.Name, e.Name)
		})
	}
}

// state の値の中に external があるか。
func hasExternalValue(items []syntax.Item) bool {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.State:
			for _, v := range it.Values {
				for _, x := range v.Items {
					if _, ok := x.(*syntax.External); ok {
						return true
					}
				}
				if hasExternalValue(v.Items) {
					return true
				}
			}
		case *syntax.Many:
			if hasExternalValue(it.Items) {
				return true
			}
		}
	}
	return false
}
