package model

import (
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面の入力欄（input データ項目 "欄の名前"）の、名前の解決と検査。
//
// データ項目は、values の item で、by に書いた入れる側が、その画面の system か、その画面の操作の by であるもの。
// 画面から呼び出す entry（と、その中の呼び出し）のどれかが、その値を条件で読まなければ、警告する。
// 読まない入力欄は、テストデータの値とつながらず、入れる操作の行も出ない。
//
// 解決したデータ項目は m.inputs に持つ。入れる操作の行と、戻ったときの期待結果（手順の導出）が読む。
func (m *Model) checkInputs() {
	for _, sysName := range sortedKeys(m.Systems) {
		sys := m.Systems[sysName]
		for _, scrName := range sortedKeys(sys.Screens) {
			scr := sys.Screens[scrName]
			if scr.Def == nil {
				continue
			}
			seen := map[string]*syntax.Input{}
			for _, it := range scr.Def.Items {
				in, ok := it.(*syntax.Input)
				if !ok {
					continue
				}
				if prev := seen[in.Label]; prev != nil {
					m.errf(in, "screen %q has two fields named %q. give each field its own name", scrName, in.Label)
					continue
				}
				seen[in.Label] = in
				i, ok := m.inputItem(in)
				if !ok {
					continue
				}
				it := &m.vals.items[i]
				if it.src != srcBy {
					m.errf(in, "data item %q is not entered by anyone, so it cannot be a field. write by and the system or actor that enters it on the item", it.name)
					continue
				}
				if !screenEnterers(sys, scr)[it.srcBy] {
					m.errf(in, "data item %q is entered by %q, but screen %q belongs to system %q and its operations are by %s. a field holds what the screen's user enters",
						it.name, it.srcBy, scrName, sysName, quoteList(screenActors(scr)))
					continue
				}
				if m.inputs == nil {
					m.inputs = map[*syntax.Input]int32{}
				}
				m.inputs[in] = i
				if !m.readFromScreen(sys, scr)[i] {
					m.notef(in, "no entry that screen %q calls reads data item %q, so the field is not tied to the test data and no step enters it. read it in a condition of values, or remove the field", scrName, it.name)
				}
			}
		}
	}
}

// 入力欄のデータ項目の番号。名前だけ（「チャージ金額」）か、ブロックの名前を前に付けた名前（「チャージ.チャージ金額」）。
// 見つからない、2つのブロックにある、一覧の中の項目、のどれかならエラーにして ok が偽。
func (m *Model) inputItem(in *syntax.Input) (int32, bool) {
	vl := m.vals
	name := in.Item[len(in.Item)-1]
	if vl == nil {
		m.errf(in, "data item %q is not in any values block. a field enters a data item of values", name)
		return -1, false
	}
	if len(in.Item) > 2 {
		m.errf(in, "write the data item of a field as its name, or as the values block's name and the item's name")
		return -1, false
	}
	var found []int32
	var blocks []string
	blockOf := func(i int32) string {
		for _, b := range vl.blocks {
			for _, j := range b.own {
				if j == i {
					return b.decl.Name
				}
			}
		}
		return ""
	}
	for i := range vl.items {
		it := &vl.items[i]
		if it.aux > 0 {
			continue
		}
		bn := blockOf(int32(i))
		// 一覧の中の項目の名前は「一覧.項目」
		inList := len(in.Item) == 2 && it.name == strings.Join(in.Item, ".")
		if !inList && (it.name != name || len(in.Item) == 2 && bn != in.Item[0]) {
			continue
		}
		found = append(found, int32(i))
		blocks = append(blocks, bn)
	}
	switch {
	case len(found) == 0:
		if len(in.Item) == 2 && blockExists(vl, in.Item[0]) {
			m.errf(in, "data item %q is not in values block %q", name, in.Item[0])
		} else {
			m.errf(in, "data item %q is not in any values block. a field enters a data item of values", strings.Join(in.Item, "."))
		}
		return -1, false
	case len(found) > 1:
		sort.Strings(blocks)
		m.errf(in, "data item %q is in more than one values block (%s). write the block's name before it, as %s.%s", name, strings.Join(blocks, ", "), blocks[0], name)
		return -1, false
	}
	if vl.items[found[0]].parent >= 0 {
		m.errf(in, "data item %q is inside a list. a field enters one value. write a field for an item outside a list", vl.items[found[0]].name)
		return -1, false
	}
	return found[0], true
}

func blockExists(vl *valueLayer, name string) bool {
	for _, b := range vl.blocks {
		if b.decl.Name == name {
			return true
		}
	}
	return false
}

// 画面の値を入れる側。画面の system と、画面と親の画面の操作（on）の by。
func screenEnterers(sys *System, scr *Screen) map[string]bool {
	out := map[string]bool{sys.Name: true}
	for _, a := range screenActors(scr) {
		out[a] = true
	}
	return out
}

func screenActors(scr *Screen) []string {
	seen := map[string]bool{}
	var out []string
	for _, name := range sortedKeys(scr.Triggers) {
		if on, ok := scr.Triggers[name].(*syntax.On); ok && !seen[on.By] {
			seen[on.By] = true
			out = append(out, on.By)
		}
	}
	sort.Strings(out)
	return out
}

func quoteList(names []string) string {
	if len(names) == 0 {
		return "nobody"
	}
	return "\"" + strings.Join(names, "\", \"") + "\""
}

// 画面の操作から呼び出す entry、process、decision と、その中の呼び出しが、条件で読むデータ項目。
// 分岐点（呼び出しと state）の条件の行と、after の式が読む項目を数える。
func (m *Model) readFromScreen(sys *System, scr *Screen) map[int32]bool {
	vl := m.vals
	calls := map[[2]string]bool{}
	systems := map[string]bool{}
	seenProc := map[*syntax.Process]bool{}
	var walk func(owner *System, items []syntax.Item)
	walk = func(owner *System, items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Call:
				switch {
				case it.Self, it.Inline:
				case len(it.Target) == 2:
					calls[[2]string{it.Target[0], it.Target[1]}] = true
					if to := m.Systems[it.Target[0]]; to != nil {
						if e := to.Entries[it.Target[1]]; e != nil && !systems[it.Target[0]+"\x00"+it.Target[1]] {
							systems[it.Target[0]+"\x00"+it.Target[1]] = true
							systems[it.Target[0]] = true
							walk(to, e.Body)
						}
					}
				case len(it.Target) == 1:
					calls[[2]string{owner.Name, it.Target[0]}] = true
					if p := owner.Processes[it.Target[0]]; p != nil && !seenProc[p] {
						seenProc[p] = true
						walk(owner, p.Body)
					}
					for _, s := range owner.chain(scr) {
						if p := s.Processes[it.Target[0]]; p != nil && !seenProc[p] {
							seenProc[p] = true
							walk(owner, p.Body)
						}
					}
				}
				walk(owner, it.Body)
			case *syntax.When:
				walk(owner, it.Body)
			case *syntax.Tx:
				walk(owner, it.Body)
			case *syntax.On:
				walk(owner, it.Body)
			case *syntax.Do:
				walk(owner, it.Body)
			}
		}
	}
	for _, s := range sys.chain(scr) {
		for _, name := range sortedKeys(s.Triggers) {
			walk(sys, []syntax.Item{s.Triggers[name]})
		}
	}
	for _, name := range sortedKeys(scr.Triggers) {
		walk(sys, []syntax.Item{scr.Triggers[name]})
	}
	read := map[int32]bool{}
	add := func(o vOperand) {
		if o.item >= 0 {
			read[o.item] = true
		}
	}
	for _, pt := range vl.points {
		if pt.state != nil {
			if !systems[pt.sys] {
				continue
			}
		} else if !calls[pt.call] {
			continue
		}
		for _, r := range pt.rows {
			if r.expr != nil {
				walkOperands(vl, r.expr, add)
			}
		}
	}
	for _, b := range vl.blocks {
		for _, a := range b.afters {
			if !calls[a.call] {
				continue
			}
			for _, t := range a.tos {
				walkArith(t.val, add)
			}
			for _, is := range a.iss {
				walkArith(is.val, add)
				if is.expr != nil {
					walkOperands(vl, is.expr, add)
				}
			}
		}
	}
	return read
}
