package model

import "github.com/kr9ly/furumo/internal/syntax"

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
	for _, f := range files {
		for _, it := range f.Items {
			if sys, ok := it.(*syntax.System); ok {
				m.lowerSystem(sys)
			}
		}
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
	// トリガーの本体ごとに、given と create の名前から entity を引く
	bodies := triggerBodies(sys.Items)
	need := map[*syntax.Entity]bool{}
	tracked := map[*syntax.Entity]bool{}
	for _, e := range ents {
		for _, it := range e.Items {
			if _, ok := it.(*syntax.External); ok {
				need[e] = true
			}
		}
	}
	names := make([]map[string]*syntax.Entity, len(bodies))
	for i, b := range bodies {
		names[i] = map[string]*syntax.Entity{}
		walkLowerItems(*b, func(it syntax.Item) {
			switch it := it.(type) {
			case *syntax.Given:
				if len(it.Type) == 1 && ents[it.Type[0]] != nil {
					names[i][it.Name] = ents[it.Type[0]]
					if it.Mult == "0..1" {
						need[ents[it.Type[0]]] = true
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
			case *syntax.Delete:
				if !it.All && len(it.Target) == 1 {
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
	if len(need) == 0 {
		return
	}
	if m.existStates == nil {
		m.existStates, m.existTracked = map[*syntax.Entity]*syntax.State{}, map[*syntax.Entity]bool{}
	}
	for e := range need {
		st := existStateOf(e)
		if st == nil {
			st = &syntax.State{Node: syntax.Node{Kind: "state", Line: e.Line, Path: e.Path}, Name: syntax.ExistState,
				Values: []*syntax.Value{{Name: syntax.ExistNo}, {Name: syntax.ExistYes}}}
			e.Items = append(e.Items, st)
		}
		m.existStates[e] = st
		m.existTracked[e] = tracked[e]
	}
	for i, b := range bodies {
		*b = m.lowerItems(*b, names[i])
	}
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
				out = append(out, exist(it.Node, it.Name, true))
			}
			continue
		case *syntax.Create:
			out = append(out, it)
			e := names[it.Name]
			if e == nil || m.existStates[e] == nil || it.Lowered {
				continue
			}
			it.Lowered = true
			if len(it.Type) > 0 {
				out = append(out, &syntax.Given{Node: syntax.Node{Kind: "given", Line: it.Line, Path: it.Path}, Name: it.Name, Type: it.Type, Text: it.Text, Created: true})
			}
			out = append(out, exist(it.Node, it.Name, false),
				move(it.Node, []string{it.Name, syntax.ExistState}, []string{syntax.ExistNo}, syntax.ExistYes, nil))
			for _, in := range it.Inits {
				switch d := entityItem(e, in.Name).(type) {
				case *syntax.State:
					if len(d.Values) > 0 {
						out = append(out, move(it.Node, []string{it.Name, in.Name}, []string{d.Values[0].Name}, in.Value, in.Inner))
					}
				case *syntax.Reference:
					out = append(out, move(it.Node, []string{it.Name, in.Name}, []string{syntax.Null}, in.Value, nil))
				default:
					m.errf(it, "entity %q has no state or reference %q", e.Name, in.Name)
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

// system の中の、トリガーと処理の本体（文の並び）への参照。置き換えた並びを、そこに戻す。
func triggerBodies(items []syntax.Item) []*[]syntax.Item {
	var out []*[]syntax.Item
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Entry:
			out = append(out, &it.Body)
		case *syntax.Process:
			out = append(out, &it.Body)
		case *syntax.On:
			out = append(out, &it.Body)
		case *syntax.Do:
			out = append(out, &it.Body)
		case *syntax.Screen:
			out = append(out, &it.Items)
			out = append(out, triggerBodies(it.Items)...)
		}
	}
	return out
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
