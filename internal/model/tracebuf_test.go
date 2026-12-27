package model

import "testing"

// 経路の記録は、写した経路どうしで並びを共有し、末尾に足す。分かれた経路が足しても、ほかの経路の記録は変わらず、
// 長く持つ写し（keptTrace）は、同じ記録の切り口ごとに1つになる（先頭のアドレスを鍵にする dropKey と setup のため）。
func TestTraceAppendShared(t *testing.T) {
	ev := func(l string) traceEvent { return traceEvent{label: l} }
	w := &walker{tracing: true}
	var root pstate
	root = root.traced(w, ev("a"))
	a := root.traced(w, ev("b")) // 末尾に足す
	b := root.traced(w, ev("c")) // root から分かれる。写してから足す
	a = a.traced(w, ev("d"))
	labels := func(s pstate) string {
		out := ""
		for _, e := range s.trace {
			out += e.label
		}
		return out
	}
	if got := labels(root) + "," + labels(a) + "," + labels(b); got != "a,abd,ac" {
		t.Fatalf("記録が %q。分かれた経路が、ほかの経路の記録を変えた", got)
	}
	if &a.trace[0] != &root.trace[0] || &b.trace[0] == &root.trace[0] {
		t.Fatal("末尾に足した経路は並びを共有し、分かれた経路は写すはず")
	}
	k1, k2 := w.keptTrace(root.trace), w.keptTrace(root.trace)
	if &k1[0] != &k2[0] {
		t.Fatal("同じ切り口の写しは、1つのはず")
	}
	if ka := w.keptTrace(a.trace); &ka[0] == &k1[0] || len(ka) != 3 {
		t.Fatal("違う切り口の写しは、別のはず")
	}
	a = a.traced(w, ev("e"))
	if len(k1) != 1 || k1[0].label != "a" {
		t.Fatal("写しが、あとで足した記録で変わった")
	}
}
