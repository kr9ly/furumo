package model

import "strings"

// 事前条件は、始める前に準備するもの。同じ経路の after が書いた項目を読む条件は、代入したあとの値の条件なので、
// テストデータと同じく「（「呼び出しの名前」のあと）」を添える。読む項目の全部が定数の代入で決まる条件は、
// 準備するものが無いので、事前条件に書かない。

// 経路の after。記録の添字の順。
type assignedAfter struct {
	a  *vAfter
	at int
}

func (m *Model) assignedAfters(sq *sequence, p *keptPath) []assignedAfter {
	if m.vals == nil {
		return nil
	}
	var out []assignedAfter
	m.walkAftersSpan(sq, p.trace, func(a *vAfter, _, ei int) { out = append(out, assignedAfter{a, ei}) })
	return out
}

// 記録の添字 before で読む条件の文 t。書かないなら偽。
func (m *Model) assignedCond(gather func() []assignedAfter, before int, t condText) (condText, bool) {
	if len(t.reads) == 0 {
		return t, true
	}
	afters := gather()
	if len(afters) == 0 {
		return t, true
	}
	var prior []*vAfter
	for _, x := range afters {
		if x.at < before {
			prior = append(prior, x.a)
		}
	}
	t, ok := m.bornText(prior, t)
	if !ok || strings.HasPrefix(t.text, "（作成のあと）") {
		return t, ok
	}
	items := m.vals.items
	top := func(id int32) int32 {
		if id >= 0 && int(id) < len(items) {
			if p := items[id].parent; p >= 0 {
				return p
			}
		}
		return id
	}
	// 項目を最後に書いた after と、その値が定数か
	writer := func(item int32) (w assignedAfter, constant, ok bool) {
		for _, x := range afters {
			if x.at >= before {
				break
			}
			for _, to := range x.a.tos {
				if top(to.item) == item {
					w, constant, ok = x, to.val.item < 0 && to.val.arith == nil, true
				}
			}
			for _, is := range x.a.iss {
				if top(is.item) == item {
					w, constant, ok = x, false, true
				}
			}
		}
		return w, constant, ok
	}
	last, label, allConstant := -1, "", true
	for _, id := range t.reads {
		w, constant, ok := writer(top(id))
		allConstant = allConstant && ok && constant
		if ok && w.at >= last {
			last, label = w.at, w.a.label
		}
	}
	if last < 0 {
		return t, true
	}
	if allConstant {
		return t, false
	}
	t.text = afterPrefix(label) + t.text
	return t, true
}

// 「（「呼び出しの名前」のあと）」。名前が無ければ（create の値の項目）、空。
func afterPrefix(label string) string {
	if label == "" {
		return ""
	}
	return "（「" + label + "」のあと）"
}
