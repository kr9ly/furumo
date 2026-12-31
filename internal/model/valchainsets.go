package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 集合を、手順のあいだでつなぐ。前の手順が変えない集合は、どの手順でも同じレコードの集まりなので、同じ値で解く。
// 変えるかどうかは、変える側に寄せる（分からなければ、変えるとみなして、つながない）。

// 集合 coll が読むもの。ents は、集合のレコードと、条件が指すレコードの entity。others は、条件の相手の entity
// （1件の given と、関連端の持ち主）。分からなければ ok が偽。
func (m *Model) setEntities(coll int32) (ents, others map[*syntax.Entity]bool, names []string, ok bool) {
	it := &m.vals.items[coll]
	ents, others = map[*syntax.Entity]bool{}, map[*syntax.Entity]bool{}
	if !it.setGiven() {
		e := m.collEnd(it.coll)
		if e == nil || e.from == nil || e.target == nil {
			return nil, nil, nil, false
		}
		ents[e.from], ents[e.target], others[e.from] = true, true, true
		return ents, others, []string{strings.Split(it.coll, ".")[0]}, true
	}
	// 操作ごとに同じ名前の集合の条件が違えば、同じ集合とは言えない
	subject := ""
	for _, set := range m.starSets {
		if set.given.Name != it.coll {
			continue
		}
		g := set.given
		s, found := m.setSubject(set, func(name string) string { return name })
		if !found || subject != "" && s != subject {
			return nil, nil, nil, false
		}
		subject = s
		ents[set.entity] = true
		var walk func(x syntax.Expr) bool
		walk = func(x syntax.Expr) bool {
			switch x := x.(type) {
			case nil:
				return true
			case *syntax.Binary:
				return walk(x.Left) && walk(x.Right)
			case *syntax.Compare:
				if x.Right == nil || len(x.Right.Path) == 0 {
					return true
				}
				// 右辺が given の名前なら、条件の相手
				for _, tr := range m.allTriggers() {
					body, _, sc, found := m.valueTrigger(tr)
					if !found {
						continue
					}
					var own bool
					walkLowerItems(body, func(i syntax.Item) { own = own || i == syntax.Item(g) })
					if !own {
						continue
					}
					if e := m.namedEntity(body, sc, x.Right.Path[0]); e != nil {
						others[e], ents[e] = true, true
						names = append(names, x.Right.Path[0])
					}
				}
				return true
			}
			return false
		}
		if !walk(g.Set) {
			return nil, nil, nil, false
		}
	}
	return ents, others, names, subject != ""
}

// 本体の given か create の名前 name の entity。無ければ nil。
func (m *Model) namedEntity(body []syntax.Item, sc scope, name string) *syntax.Entity {
	var out *syntax.Entity
	walkLowerItems(body, func(it syntax.Item) {
		switch it := it.(type) {
		case *syntax.Given:
			if it.Name == name {
				out, _ = m.givenEntity(it, sc)
			}
		case *syntax.Create:
			// 型を書かない create は、同じ名前の given のレコードを作るので、given の側で決まる
			if it.Name == name && len(it.Type) > 0 {
				out, _ = m.givenEntity(&syntax.Given{Type: it.Type}, sc)
			}
		}
	})
	return out
}

// 集合のレコードを変えうる entity。ents から、条件の相手だけの entity を除く。条件が相手そのものと比べるだけ
// （「会員 is 会員」）なら、相手の値が変わっても、集合に入るレコードと、その値は変わらない。条件が相手の項目を読むとき
// （右辺が2語以上）と、関連端の集合は、除かない。
func (m *Model) changingEntities(coll int32, ents map[*syntax.Entity]bool) map[*syntax.Entity]bool {
	it := &m.vals.items[coll]
	if !it.setGiven() {
		return ents
	}
	out := map[*syntax.Entity]bool{}
	partnerRead := false
	for _, set := range m.starSets {
		if set.given.Name != it.coll {
			continue
		}
		out[set.entity] = true
		var walk func(x syntax.Expr)
		walk = func(x syntax.Expr) {
			switch x := x.(type) {
			case *syntax.Binary:
				walk(x.Left)
				walk(x.Right)
			case *syntax.Compare:
				partnerRead = partnerRead || x.Right != nil && len(x.Right.Path) > 1 || len(x.Left.Path) > 1
			}
		}
		walk(set.given.Set)
	}
	if partnerRead {
		return ents
	}
	return out
}

// 前の手順の本体が、entity の集まり ents のレコードを変える文。無ければ ""。文は「注文を作成する」の形で、表の下の文に使う。
// 名前が解けない文は、変えるとみなす。
func (m *Model) changeIn(body []syntax.Item, sc scope, ents map[*syntax.Entity]bool) string {
	out := ""
	set := func(s string) {
		if out == "" {
			out = s
		}
	}
	touches := func(name string) (*syntax.Entity, bool) {
		e := m.namedEntity(body, sc, name)
		return e, e == nil || ents[e]
	}
	entityName := func(e *syntax.Entity, fallback string) string {
		if e == nil {
			return fallback
		}
		return e.Name
	}
	walkLowerItems(body, func(it syntax.Item) {
		switch it := it.(type) {
		case *syntax.Create:
			if e, found := m.givenEntity(&syntax.Given{Type: it.Type}, sc); found != nil || ents[e] {
				set(entityName(e, it.Name) + "を作成する")
			}
		case *syntax.Delete:
			if len(it.Target) > 0 {
				e, hit := touches(it.Target[0])
				name := it.Target[0]
				// delete all 名前.関連端 は、関連端の先のレコードを削除する
				if it.All && len(it.Target) > 1 {
					e = m.pathEntity(e, it.Target[1:])
					hit, name = e == nil || ents[e], strings.Join(it.Target, "の")
				}
				if hit {
					set(entityName(e, name) + "を削除する")
				}
			}
		case *syntax.Forget:
			if e, hit := touches(it.Target); hit {
				set(entityName(e, it.Target) + "を削除する")
			}
		case *syntax.Move:
			// 名前が1つの move は、system か画面の state。存在の state は、create と delete の文で見る
			if len(it.Target) < 2 {
				return
			}
			field := it.Target[len(it.Target)-1]
			if field == syntax.ExistState {
				return
			}
			e, hit := touches(it.Target[0])
			// move all 名前.関連端.state は、関連端の先のレコードを変える
			if it.All && len(it.Target) > 2 {
				e = m.pathEntity(e, it.Target[1:len(it.Target)-1])
				hit = e == nil || ents[e]
			}
			if hit {
				set(entityName(e, it.Target[0]) + "の" + field + "を変える")
			}
		case *syntax.SetChange:
			for _, name := range []string{it.Item, it.Target[0]} {
				if e, hit := touches(name); hit {
					set(entityName(e, name) + "の" + strings.Join(it.Target[1:], "の") + "を変える")
				}
			}
		}
	})
	return out
}

// 集合 coll を手順のあいだでつなげるか。前の手順が変えるなら、変える手順の番号と文を返す（理由を言えなければ、番号は0）。
// wrote は、前の手順の after が書く項目。
func (m *Model) setLink(coll int32, cs *caseSteps, wrote map[int32]bool, multi map[[2]string]bool) (num int, what string, ok bool) {
	ents, others, names, ok := m.setEntities(coll)
	if !ok {
		return 0, "", false
	}
	ents = m.changingEntities(coll, ents)
	for ref := range multi {
		if sys := m.Systems[ref[0]]; sys != nil && others[sys.Entities[ref[1]]] {
			return 0, "", false
		}
	}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			return 0, "", false
		}
		// 条件の相手の given が、トリガーの given と別のレコードなら、別の集合
		for _, g := range names {
			if a, b := sp.named[g], cs.trigger.named[g]; a != b && (a != "" && b != "" || sp.setup) {
				return 0, "", false
			}
		}
		for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
			body, _, sc, found := m.valueTrigger(tr)
			if !found {
				return 0, "", false
			}
			if what := m.changeIn(body, sc, ents); what != "" {
				return sp.num, what, false
			}
		}
	}
	for id := range wrote {
		it := &m.vals.items[id]
		for _, r := range it.srcRefs {
			if sys := m.Systems[r[0]]; sys != nil && ents[sys.Entities[r[1]]] {
				return cs.trigger.num - 1, r[1] + "の" + it.name + "を変える", false
			}
		}
	}
	return 0, "", true
}

// entity e から、関連端の名前 path をたどった先の entity。たどれなければ nil。
func (m *Model) pathEntity(e *syntax.Entity, path []string) *syntax.Entity {
	for _, seg := range path {
		end := m.refs[e][seg]
		if end == nil {
			return nil
		}
		e = end.target
	}
	return e
}
