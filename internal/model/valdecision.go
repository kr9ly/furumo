package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// decision（自分の system の中の、値で結果が決まる判断）の、値の層の側。
//
// decision は、結果が値で決まると宣言したもの。そのため、テスト条件の行が1つも無い decision と、条件の行の無い結果は、エラー。
// external の行と priority … external は、名前の解決（addRow、addPriority）でエラーにする。
// 分岐点としての扱いは、operation と同じ（system と名前を call に持つ）。経路の上では、記録の種類 decision を読む（pathHitsOf）。

// テスト条件の行の無い decision と、行の無い結果を、エラーにする。名前の解決のあと、並行でない処理から呼ぶ。
func (m *Model) checkDecisions() {
	for _, sn := range sortedKeys(m.Systems) {
		sys := m.Systems[sn]
		for _, dn := range sortedKeys(sys.Decisions) {
			d := sys.Decisions[dn]
			var pt *vPoint
			if m.vals != nil {
				for _, p := range m.vals.points {
					if p.decision && p.call == [2]string{sn, dn} {
						pt = p
					}
				}
			}
			if pt == nil {
				m.errf(d, "decision %q of system %q has no values row. a decision's result is decided by values: write \"%s.%s is <result> when …\" in a values block", dn, sn, sn, dn)
				continue
			}
			for _, it := range d.Items {
				o, ok := it.(*syntax.Outcome)
				if !ok {
					continue
				}
				di := int32(indexOf(pt.dests, o.Name))
				has := false
				for _, r := range pt.rows {
					has = has || r.dest == di
				}
				if !has {
					m.errf(o, "result %q of decision %q has no values row. a decision's result is decided by values: write \"%s.%s is %s when …\"", o.Name, dn, sn, dn, o.Name)
				}
			}
		}
	}
}

// decision が結果 result を返す条件の文。decision は見ているテスト対象の判断なので、範囲の線引き（condInScope）を通さず、
// いつもテスト条件の文にする（environment の値も、テスト対象外のsystemの値も、準備する値として書く）。
// テスト仕様書の、記録の種類 decision のところから呼ぶ。分岐先が無ければ ok が偽。
func (m *Model) decisionCondTexts(system, name, result string) (out []condText, ok bool) {
	vl := m.vals
	if vl == nil || vl.all == nil {
		return nil, false
	}
	var pt *vPoint
	for _, p := range vl.points {
		if p.decision && p.call == [2]string{system, name} {
			pt = p
		}
	}
	if pt == nil {
		return nil, false
	}
	d := int32(indexOf(pt.dests, result))
	if d < 0 {
		return nil, false
	}
	x := m.destExpr(pt, d)
	if x == nil {
		return nil, false
	}
	for _, c := range vl.withoutImplied(conjuncts(x)) {
		by, lead := vl.writerFor(exprItems(c, nil))
		w := &condWriter{vl: by}
		step := w.hasBy(c)
		t := condText{text: lead + w.sentence(c, step), step: step, reads: vl.readsOf(c), expr: c}
		dup := false
		for _, o := range out {
			dup = dup || o.same(t)
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out, true
}

// 経路の上の判断1つの、テスト条件の文（テスト仕様書の事前条件と、シーケンス図の条件の箱に使う）。
type pathDecision struct {
	system, name, result string // 判断（decision か、呼び出し先の operation か entry）と、経路が通った結果
	decision             bool   // 自分の system の中の判断（decision）か。偽なら、呼び出しの結果
	// 条件の文。判断から見た値で書く。同じ操作の中で after が変えた値を読むなら、「（「呼び出しの名前」のあと）」を添える
	texts []condText
	// 同じ操作の中で、この判断が読む値を変えた呼び出しの名前。無ければ空
	after string
	// 値のブロックが、この結果の条件を書いているか。偽なら、文は無い（値によらない結果、テスト条件の行の無い呼び出し）
	ok bool
}

// 条件の文を1行にしたもの（シーケンス図の箱）。文が無ければ空。
func (d pathDecision) line() string {
	if !d.ok {
		return ""
	}
	var parts []string
	for _, t := range d.texts {
		parts = append(parts, t.text)
	}
	return strings.Join(parts, "。")
}

// シナリオ sq の経路 p が通った、値で結果が決まる判断と呼び出しの、経路の順の並び。state の分岐は含めない。
// 同じ操作の中で after が変えた値を読む判断は、判断から見た値の文に、どの呼び出しのあとかを添える（valsubst.go）。
func (m *Model) pathDecisions(sq sequence, p keptPath) []pathDecision {
	vl := m.vals
	if vl == nil || vl.all == nil {
		return nil
	}
	hits, _, _ := m.pathHitsOf(m.newPathMaps(), &sq, &p)
	var out []pathDecision
	for _, h := range hits {
		pt := vl.points[h.point]
		if pt.state != nil {
			continue
		}
		d := firstBit(h.dests)
		if d < 0 || int(d) >= len(pt.dests) {
			continue
		}
		pd := pathDecision{system: pt.call[0], name: pt.call[1], result: pt.dests[d], decision: pt.decision}
		if pt.decision {
			pd.texts, pd.ok = m.decisionCondTexts(pd.system, pd.name, pd.result)
		} else {
			pd.texts, pd.ok = m.callCondTexts(pd.system, pd.name, pd.result)
		}
		pd.texts = m.existTexts(pd.texts, &p)
		if h.sub != 0 && pd.ok {
			ars := vl.subs.at(h.sub)
			prior := make([]*vAfter, len(ars))
			for i, ar := range ars {
				prior[i] = vl.blocks[ar.block].afters[ar.idx]
			}
			texts := pd.texts[:0:0]
			for _, t := range pd.texts {
				if t, ok := m.bornText(prior, t); ok {
					texts = append(texts, t)
				}
			}
			pd.texts, pd.after = vl.labelAfterTexts(texts, ars)
			for i := range pd.texts {
				// 「（作成のあと）」の文には、呼び出しの名前を重ねない
				if strings.HasPrefix(texts[i].text, "（作成のあと）") {
					pd.texts[i] = texts[i]
				}
			}
		}
		out = append(out, pd)
	}
	return out
}

// 条件の文のうち、同じ操作の中で前に着いた after（ars。着いた順）が書いた項目を読むものに、「（「呼び出しの名前」のあと）」を添える。
// 添える名前は、その文が読む項目を最後に書いた after のもの。返す after は、添えた名前のうち、いちばんあとに着いた after のもの。
func (vl *valueLayer) labelAfterTexts(texts []condText, ars []afterRef) ([]condText, string) {
	top := func(id int32) int32 {
		if id >= 0 && int(id) < len(vl.items) {
			if p := vl.items[id].parent; p >= 0 {
				return p
			}
		}
		return id
	}
	writes := func(a *vAfter, reads []int32) bool {
		for _, to := range a.tos {
			if containsInt32(reads, top(to.item)) {
				return true
			}
		}
		for _, is := range a.iss {
			if containsInt32(reads, top(is.item)) {
				return true
			}
		}
		return false
	}
	out := make([]condText, len(texts))
	last := -1
	for i, t := range texts {
		for j := len(ars) - 1; j >= 0; j-- {
			a := vl.blocks[ars[j].block].afters[ars[j].idx]
			if writes(a, t.reads) {
				t.text = afterPrefix(a.label) + t.text
				last = max(last, j)
				break
			}
		}
		out[i] = t
	}
	if last < 0 {
		return out, ""
	}
	return out, vl.blocks[ars[last].block].afters[ars[last].idx].label
}
