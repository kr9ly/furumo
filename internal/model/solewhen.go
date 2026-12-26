package model

import (
	"github.com/kr9ly/furumo/internal/syntax"
)

// when を書かない呼び出し（call 端末.震わせる()）の、受け取る結果。手順の探索が、応答を待つために使う。
// when を書かない呼び出しは、fail が無く、result が1つ以下のものだけ。状態のグラフは、ほかのsystemへの呼び出しを、
// when を書いたかどうかによらず、応答を待つところとして読む。手順の探索も、同じに待つ。
// 受け取る結果の名前は、呼び出し先の result の名前。1つに決まらなければ ""。本体は空で、受け取ったあとは次の文へ進む。
// 手順の探索は並列に動くので、表は prepareFlows で先に作る（soleWhens）。表に無い呼び出しには、その場で作って返す。
func (m *Model) soleWhen(c *syntax.Call) *syntax.When {
	if w, ok := m.soles[c]; ok {
		return w
	}
	return m.makeSoleWhen(c)
}

func (m *Model) makeSoleWhen(c *syntax.Call) *syntax.When {
	name := ""
	if sys := m.Systems[c.Target[0]]; sys != nil {
		var names []string
		if op := sys.Operations[c.Target[1]]; op != nil {
			for _, it := range op.Items {
				if o, ok := it.(*syntax.Outcome); ok && !o.Fail {
					names = append(names, o.Name)
				}
			}
		} else if e := sys.Entries[c.Target[1]]; e != nil {
			names = resultNames(e.Body, names)
		}
		if len(names) == 1 {
			name = names[0]
		}
	}
	w := &syntax.When{Outcome: "result", Name: name}
	w.Node = c.Node
	return w
}

// トリガー、entry、processの本体の中の、ほかのsystemへの呼び出しの、when を書かないときに受け取る結果の表を作る。
func (m *Model) soleWhens() {
	m.mustNotPrepare(preparedFlows, "soleWhens")
	m.soles = map[*syntax.Call]*syntax.When{}
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Call:
				if len(it.Target) == 2 && !it.Inline {
					m.soles[it] = m.makeSoleWhen(it)
				}
				walk(it.Body)
			case *syntax.When:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			}
		}
	}
	for _, u := range m.units {
		walk(u.body)
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, p := range sortedKeys(sys.Processes) {
			walk(sys.Processes[p].Body)
		}
		for _, scr := range sortedKeys(sys.Screens) {
			for _, p := range sortedKeys(sys.Screens[scr].Processes) {
				walk(sys.Screens[scr].Processes[p].Body)
			}
		}
	}
}

// 本体の中の result の文の名前を、重ねずに足す。
func resultNames(items []syntax.Item, names []string) []string {
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Return:
			if !it.Fail && !contains(names, it.Name) {
				names = append(names, it.Name)
			}
		case *syntax.When:
			names = resultNames(it.Body, names)
		case *syntax.Call:
			names = resultNames(it.Body, names)
		case *syntax.Tx:
			names = resultNames(it.Body, names)
		}
	}
	return names
}
