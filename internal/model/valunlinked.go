package model

import (
	"slices"
	"strings"
)

// 前の手順が変えるのに、つないでいない集合を読む行は、出さない。行のとおりに準備して手順を行っても、集合は行の値に
// ならない（手順が作るレコードの分だけ増え、「0件」の行は成り立たない）。表の下で理由を言い、coverage は、
// 「決められなかった」として報告する。

// つないでいない集合1つ。
type unlinkedSet struct {
	item int32
	num  int // 集合を変える手順の番号（値の層の番号）
	name string
	note string // 表の下の文
}

// 行を出さなかったテストケースと、その理由の文。
type vUnlinkedCase struct {
	tcase int
	note  string
}

// 行の列のうち、つながない集合を読むものがあれば、その集合。
func (vl *valueLayer) readsUnlinked(ch *vChain, r *vValRow) (out []unlinkedSet) {
	for _, u := range ch.unlinked {
		if slices.ContainsFunc(r.reads, func(i int32) bool { return i == u.item || vl.items[i].parent == u.item }) {
			out = append(out, u)
		}
	}
	return out
}

// テストケース ci の行から、つないでいない集合を読む行を除いて、除いた行を blocked と unlinked に足す。
func (d *rowDeriver) dropUnlinked(ci int, c vRowCase, rows []vValRow, out *vRowsOut) []vValRow {
	var kept, dropped []vValRow
	var sets [][]unlinkedSet
	for i := range rows {
		ch := c.chainAt(rows[i].at)
		if cm, ok := d.fullOf[rows[i].model]; ok {
			ch = cm.ch
		}
		var us []unlinkedSet
		if ch != nil && rows[i].model != nil {
			us = d.k.vl.readsUnlinked(ch, &rows[i])
		}
		if len(us) == 0 {
			kept = append(kept, rows[i])
			continue
		}
		dropped, sets = append(dropped, rows[i]), append(sets, us)
		if ch.said == nil {
			ch.said = map[string]bool{}
		}
		for _, u := range us {
			ch.said[u.note] = true
		}
	}
	rest := slices.ContainsFunc(kept, func(r vValRow) bool { return r.model != nil })
	for i, r := range dropped {
		for _, u := range sets[i] {
			x := vUnlinkedCase{ci, u.note}
			if !slices.Contains(out.unlinked, x) {
				out.unlinked = append(out.unlinked, x)
			}
			b := vBlocked{tcase: ci, step: u.num, unsolved: true, unlinked: u.name}
			switch {
			case len(r.cites) > 0:
				for _, cite := range r.cites {
					b.cite = cite
					d.blocked = append(d.blocked, b)
				}
			case !rest:
				b.whole = true
				d.blocked = append(d.blocked, b)
			}
		}
	}
	return kept
}

// 表の下の文から、節の末尾で言う文（行を出していない理由）を除く。
func (ch *vChain) tableNotes(notes []string) []string {
	return slices.DeleteFunc(slices.Clone(notes), func(n string) bool { return ch.said[n] })
}

// 節の、つないでいない集合を読むので出していない行の文。理由の文ごとに、テストケースを並べる。
func (s *vSectionRows) unlinkedTexts() []string {
	var notes []string
	for _, b := range s.blocks {
		for _, u := range b.unlinked {
			notes = appendUniqueString(notes, u.note)
		}
	}
	var out []string
	for _, note := range notes {
		nums := s.caseNums(func(b vRowsOut) (idx []int) {
			for _, u := range b.unlinked {
				if u.note == note {
					idx = append(idx, u.tcase)
				}
			}
			return idx
		})
		out = append(out, note+"。この値を読む行は出していない。テストケース: "+strings.Join(nums, "・"))
	}
	return out
}
