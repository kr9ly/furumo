package model

import (
	"slices"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 前の手順が集合 coll を変えるのが、レコードを消すことだけなら、消したレコードの given の名前を返す（2026-12-31）。
// 最初の集合は、トリガーの時点の集合に、そのレコードを足したもの。テストする人が準備できる。
//
// 消すレコードが集合に入っていたと、手順の経路が言う場合だけにする。言わないのに足すと、furumo が選ぶことになる。
// 条件で選ぶ集合は、条件の「関連端 is given」の全部を、手順の経路が確かめていること。state の条件がある集合と、
// 前の手順の分岐が集合を読む場合は、扱わない（ok が偽。表の下で、つながないと言う）。
func (m *Model) removedOnly(coll int32, cs *caseSteps, wrote map[int32]bool, priorReads map[int32]bool) (names []includedGiven, ok bool) {
	it := &m.vals.items[coll]
	if !it.setGiven() || priorReads[coll] {
		return nil, false
	}
	ents, _, _, found := m.setEntities(coll)
	if !found {
		return nil, false
	}
	var entity *syntax.Entity
	var rels [][2]string // 関連端の名前と、相手の given の名前
	for _, set := range m.starSets {
		if set.given.Name != it.coll {
			continue
		}
		entity = set.entity
		rels = nil
		var walk func(x syntax.Expr) bool
		walk = func(x syntax.Expr) bool {
			switch x := x.(type) {
			case nil:
				return true
			case *syntax.Binary:
				return x.Kind == "and" && walk(x.Left) && walk(x.Right)
			case *syntax.Compare:
				if x.Op != "is" || x.Right == nil || len(x.Right.Path) != 1 || len(x.Left.Path) != 1 || m.refs[set.entity][x.Left.Path[0]] == nil {
					return false
				}
				rels = append(rels, [2]string{x.Left.Path[0], x.Right.Path[0]})
				return true
			}
			return false
		}
		if !walk(set.given.Set) {
			return nil, false
		}
	}
	if entity == nil {
		return nil, false
	}
	for id := range wrote {
		for _, r := range m.vals.items[id].srcRefs {
			if sys := m.Systems[r[0]]; sys != nil && sys.Entities[r[1]] == entity {
				return nil, false
			}
		}
	}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			return nil, false
		}
		for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
			body, _, sc, found := m.trigger(tr)
			// 消すほかに、集合を変える文があれば、扱わない
			if !found || m.changeIn(withoutDeletes(body), sc, ents) != "" {
				return nil, false
			}
		}
		for i := range sp.trace {
			name := deletedRecord(&sp.trace[i])
			if name == "" {
				continue
			}
			var e *syntax.Entity
			subject := ""
			for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
				if body, _, sc, found := m.trigger(tr); found && e == nil {
					e = m.namedEntity(body, sc, name)
					walkLowerItems(body, func(x syntax.Item) {
						if g, ok := x.(*syntax.Given); ok && g.Name == name && !g.Created && subject == "" {
							subject = m.givenPhrase(body, g, 0)
						}
					})
				}
			}
			if e == nil || e != entity && ents[e] {
				return nil, false
			}
			if e != entity {
				continue
			}
			for _, r := range rels {
				// 経路の記録は、条件を書いた順に並ぶので、両方の順で調べる
				a, b := name+"."+r[0], r[1]
				x, _ := sameGiven(sp.trace, a, b)
				if y, _ := sameGiven(sp.trace, b, a); !x && !y {
					return nil, false
				}
			}
			if subject == "" {
				subject = "「" + name + "」"
			}
			if !slices.ContainsFunc(names, func(x includedGiven) bool { return x.name == name }) {
				names = append(names, includedGiven{name: name, subject: subject})
			}
		}
	}
	return names, len(names) > 0
}

// 本体から、delete の文と、delete が作る文を除く。
func withoutDeletes(body []syntax.Item) []syntax.Item {
	var out []syntax.Item
	for _, it := range body {
		switch it := it.(type) {
		case *syntax.Delete, *syntax.Forget:
			continue
		case *syntax.When:
			x := *it
			x.Body = withoutDeletes(it.Body)
			out = append(out, &x)
		case *syntax.Call:
			x := *it
			x.Body = withoutDeletes(it.Body)
			out = append(out, &x)
		case *syntax.Tx:
			x := *it
			x.Body = withoutDeletes(it.Body)
			out = append(out, &x)
		default:
			out = append(out, it)
		}
	}
	return slices.Clip(out)
}

// 値の組に、前の手順が消すレコードを足す（同じ操作の中で remove したレコードと、同じ書き方になる）。
func withRemoved(md *vModel, c int32, names []includedGiven) *vModel {
	if md == nil || len(names) == 0 {
		return md
	}
	out := *md
	out.changes = slices.Clone(md.changes)
	for _, x := range names {
		out.changes = append(out.changes, modelChange{collChange: collChange{item: c, member: x.name}})
	}
	return &out
}
