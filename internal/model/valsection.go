package model

import (
	"fmt"
	"slices"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 節の操作で、given の名前を付けた項目が、名前を付けない項目と同じレコードの値になるものの番号。節の経路のどれかで、その名前が
// その entity のただ1つの given で、どの経路でも、その entity の given にほかの名前が無いもの。
func (m *Model) sectionAliases(sqs []sequence) []int32 {
	sh := m.vals.vShared
	if len(sh.qualOf) == 0 {
		return nil
	}
	var gs []twoGivens
	for _, sq := range sqs {
		_, merged := m.casesWithPaths(sq)
		for _, paths := range merged {
			for i := range paths {
				gs = append(gs, m.pathGivens(&sq, &paths[i])...)
			}
		}
	}
	var out []int32
	for k, id := range sh.qualOf {
		if sh.aliased[id] {
			continue
		}
		var ents []*syntax.Entity
		for _, r := range sh.rootOf(id).srcRefs {
			if sys := m.Systems[r[0]]; sys != nil && sys.Entities[r[1]] != nil {
				ents = append(ents, sys.Entities[r[1]])
			}
		}
		only, other := false, false
		for _, g := range gs {
			if !slices.Contains(ents, g.ent) {
				continue
			}
			if len(g.names) == 1 && g.names[0] == k.qual {
				only = true
			} else {
				other = true
			}
		}
		if only && !other {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// items の項目を名前を付けない項目に置き換えて、値の層を作り直した Model。名前、式、列が、置き換えたあとの項目になる。
// 検査の結果は、もとの Model が持つので、作り直しでは検査しない。made は、同じ置き換えの Model を使い回すための表
// （見る範囲ごとに作るので、呼び出しのあいだだけ持つ）。
func (m *Model) withAliases(items []int32, made map[string]*Model) *Model {
	if len(items) == 0 {
		return m
	}
	key := fmt.Sprint(items)
	if got := made[key]; got != nil {
		return got
	}
	v := *m
	v.diags = nil
	// 鍵は値の層の項目の番号を含むので、もとの Model と共有しない
	v.unreachMemo = &sync.Map{}
	v.sectionAlias = map[int32]bool{}
	for _, id := range items {
		v.sectionAlias[id] = true
	}
	v.vals = &valueLayer{subs: &subTable{}, callers: m.vals.callers, topDecls: m.vals.topDecls}
	for _, b := range m.vals.blocks {
		v.vals.blocks = append(v.vals.blocks, &vBlock{decl: b.decl})
	}
	v.resolveValues()
	// Load が名前の解決のあとに値の層に書き込むもの
	v.labelAfters()
	v.vals.shifted = v.vals.shiftedPairs()
	made[key] = &v
	return &v
}
