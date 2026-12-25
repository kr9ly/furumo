package model

import (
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
	w := &condWriter{vl: vl}
	for _, c := range vl.withoutImplied(conjuncts(x)) {
		step := w.hasBy(c)
		t := condText{text: w.sentence(c, step), step: step, reads: vl.readsOf(c)}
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
