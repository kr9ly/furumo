package model

import (
	"slices"
	"strings"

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
	if priorReads[coll] {
		return nil, false
	}
	if !it.setGiven() {
		return m.removedFromRelation(coll, cs, wrote)
	}
	ents, _, _, found := m.setEntities(coll)
	if !found {
		return nil, false
	}
	var entity *syntax.Entity
	var rels [][2]string   // 関連端の名前と、相手の given の名前
	var states [][2]string // state の名前と、値
	for _, set := range m.starSets {
		if set.given.Name != it.coll {
			continue
		}
		entity = set.entity
		rels, states = nil, nil
		var walk func(x syntax.Expr) bool
		walk = func(x syntax.Expr) bool {
			switch x := x.(type) {
			case nil:
				return true
			case *syntax.Binary:
				return x.Kind == "and" && walk(x.Left) && walk(x.Right)
			case *syntax.Compare:
				if x.Op != "is" || x.Right == nil || len(x.Right.Path) != 1 || len(x.Left.Path) != 1 {
					return false
				}
				if m.refs[set.entity][x.Left.Path[0]] != nil {
					rels = append(rels, [2]string{x.Left.Path[0], x.Right.Path[0]})
				} else {
					states = append(states, [2]string{x.Left.Path[0], x.Right.Path[0]})
				}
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
	if m.writesEntity(wrote, entity) {
		return nil, false
	}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			return nil, false
		}
		for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
			body, _, sc, found := m.valueTrigger(tr)
			// 消すほかに、集合を変える文があれば、扱わない
			if !found || m.changeIn(withoutCreates(withoutDeletes(body)), sc, ents) != "" {
				return nil, false
			}
		}
		for i := range sp.trace {
			name := deletedRecord(&sp.trace[i])
			if name == "" {
				continue
			}
			e, subject := m.stepRecord(sp, name)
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
			for _, x := range states {
				if !knownState(sp.state, name+"."+x[0], x[1]) {
					return nil, false
				}
			}
			if !slices.ContainsFunc(names, func(x includedGiven) bool { return x.name == name }) {
				names = append(names, includedGiven{name: name, subject: subject})
			}
		}
	}
	return names, len(names) > 0
}

// 手順の経路の given の名前の、entity と仕様書の呼び方。
func (m *Model) stepRecord(sp *stepPath, name string) (e *syntax.Entity, subject string) {
	for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
		if body, _, sc, found := m.valueTrigger(tr); found && e == nil {
			e = m.namedEntity(body, sc, name)
			walkLowerItems(body, func(x syntax.Item) {
				if g, ok := x.(*syntax.Given); ok && g.Name == name && !g.Created && subject == "" {
					subject = m.givenPhrase(body, g, 0)
				}
			})
		}
	}
	if subject == "" {
		subject = "「" + name + "」"
	}
	return e, subject
}

// 多重度 * の関連端の集合（会員.グループ）で、前の手順の変化が remove だけなら、外したレコードの given を返す。
// remove の前は、そのレコードが必ず含まれるので、最初の集合に入っていたと言える。持ち主がトリガーの given と同じレコードかは、
// setLink が確かめる。
func (m *Model) removedFromRelation(coll int32, cs *caseSteps, wrote map[int32]bool) (names []includedGiven, ok bool) {
	path := m.vals.items[coll].coll
	owner, rel, two := strings.Cut(path, ".")
	end := m.collEnd(path)
	if !two || strings.Contains(rel, ".") || end == nil || end.target == nil {
		return nil, false
	}
	ents, _, _, found := m.setEntities(coll)
	if !found || m.writesEntity(wrote, end.target) {
		return nil, false
	}
	for i := range cs.prior {
		sp := &cs.prior[i]
		if sp.seq == nil {
			return nil, false
		}
		for _, tr := range pathTriggers(sp.seq, &keptPath{trace: sp.trace}) {
			body, _, sc, found := m.valueTrigger(tr)
			// この関連端の remove のほかに、集合を変える文があれば、扱わない
			if !found || m.changeIn(dropItems(body, func(x syntax.Item) bool {
				c, ok := x.(*syntax.SetChange)
				return ok && !c.Add && len(c.Target) == 2 && c.Target[1] == rel
			}), sc, ents) != "" {
				return nil, false
			}
		}
		for j := range sp.trace {
			c := sp.trace[j].rel().changed
			if c == nil || c != end && c.inverse != end && c.inverseOf != end {
				continue
			}
			subs, known := changedMembers(sp.trace[j], end)
			if !known {
				return nil, false
			}
			for _, x := range subs {
				same, decided := sameGiven(sp.trace[:j], x.owner, owner)
				switch {
				case !decided || x.add:
					return nil, false
				case same:
					_, subject := m.stepRecord(sp, x.elem)
					if !slices.ContainsFunc(names, func(n includedGiven) bool { return n.name == x.elem }) {
						names = append(names, includedGiven{name: x.elem, subject: subject})
					}
				}
			}
		}
	}
	return names, len(names) > 0
}

// 前の手順の after が、entity e の項目を書くか。
func (m *Model) writesEntity(wrote map[int32]bool, e *syntax.Entity) bool {
	for id := range wrote {
		for _, r := range m.vals.items[id].srcRefs {
			if sys := m.Systems[r[0]]; sys != nil && sys.Entities[r[1]] == e {
				return true
			}
		}
	}
	return false
}

// 本体から、delete の文と、delete が作る文を除く。
func withoutDeletes(body []syntax.Item) []syntax.Item {
	return dropItems(body, func(x syntax.Item) bool {
		switch x.(type) {
		case *syntax.Delete, *syntax.Forget:
			return true
		}
		return false
	})
}

// 本体から、drop が真の文を除く。
func dropItems(body []syntax.Item, drop func(syntax.Item) bool) []syntax.Item {
	var out []syntax.Item
	for _, it := range body {
		if drop(it) {
			continue
		}
		switch it := it.(type) {
		case *syntax.When:
			x := *it
			x.Body = dropItems(it.Body, drop)
			out = append(out, &x)
		case *syntax.Call:
			x := *it
			x.Body = dropItems(it.Body, drop)
			out = append(out, &x)
		case *syntax.Tx:
			x := *it
			x.Body = dropItems(it.Body, drop)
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

// 経路が、始めの state key の値を value だけにしているか。
func knownState(p *keptPath, key, value string) bool {
	if p == nil {
		return false
	}
	v, set := p.vars[key], p.origin[key]
	if v == nil || len(set) == 0 {
		return false
	}
	for i := range set {
		if v.st.Values[i].Name != value {
			return false
		}
	}
	return true
}
