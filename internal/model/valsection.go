package model

import (
	"fmt"
	"slices"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 節の操作で、値の層を作り直すときの内容。aliases は、given の名前を付けた項目が、名前を付けない項目と同じレコードの値になるもの
// （節の経路のどれかで、その名前がその entity のただ1つの given で、どの経路でも、その entity の given にほかの名前が無いもの）。
// triggers は、節の経路が通るトリガー。文書に出す名前は、このトリガーの given の説明で決める。
func (m *Model) sectionValues(sqs []sequence) (aliases []int32, triggers map[string]bool) {
	if m.vals == nil {
		return nil, nil
	}
	sh := m.vals.vShared
	if len(sh.qualOf) == 0 && len(sh.collOf) == 0 {
		return nil, nil
	}
	var gs []twoGivens
	triggers = map[string]bool{}
	for _, sq := range sqs {
		_, merged := m.casesWithPaths(sq)
		for _, paths := range merged {
			for i := range paths {
				gs = append(gs, m.pathGivens(&sq, &paths[i])...)
				for _, tr := range pathTriggers(&sq, &paths[i]) {
					triggers[triggerName(tr)] = true
				}
			}
		}
	}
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
			aliases = append(aliases, id)
		}
	}
	slices.Sort(aliases)
	return aliases, triggers
}

// items の項目を名前を付けない項目に置き換え、triggers の given の説明で名前を付けて、値の層を作り直した Model。名前、式、列が、
// 節の項目になる。置き換える項目も、変わる名前も無ければ m。検査の結果は、もとの Model が持つので、作り直しでは検査しない。
// made は、同じ内容の Model を使い回すための表（見る範囲ごとに作るので、呼び出しのあいだだけ持つ）。
func (m *Model) withSection(items []int32, triggers map[string]bool, made map[string]*Model) *Model {
	if m.vals == nil {
		return m
	}
	sh := m.vals.vShared
	if len(sh.qualOf) == 0 && len(sh.collOf) == 0 {
		return m
	}
	changed := len(items) > 0
	names := m.qualNames(triggers)
	for _, id := range sh.qualOf {
		changed = changed || !sh.aliased[id] && names[id] != sh.items[id].name
	}
	for id, n := range names {
		changed = changed || n != sh.items[id].name
	}
	for id, label := range m.collLabels(triggers) {
		changed = changed || label != sh.items[id].name
	}
	if !changed {
		return m
	}
	key := fmt.Sprint(items, sortedKeys(triggers))
	if got := made[key]; got != nil {
		return got
	}
	v := *m
	v.diags = nil
	// テストケースの文は値の項目の名前を含むので、持っておいた結果を共有しない
	v.casesCache = nil
	// 鍵は値の層の項目の番号を含むので、もとの Model と共有しない
	v.unreachMemo = &sync.Map{}
	v.sectionTriggers = triggers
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
