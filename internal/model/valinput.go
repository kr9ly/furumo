package model

import (
	"maps"
	"slices"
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
	defer func() {
		if len(m.inputs) > 0 {
			m.buildCallReads()
		}
	}()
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
				if m.screenInputs == nil {
					m.screenInputs = map[string][]*syntax.Input{}
				}
				m.screenInputs[scrName] = append(m.screenInputs[scrName], in)
				if m.itemFields == nil {
					m.itemFields = map[int32][]string{}
				}
				m.itemFields[i] = append(m.itemFields[i], screenLabel(scr, scrName)+"の"+in.Label)
				if !m.readFromScreen(sys, scr)[i] {
					m.notef(in, "no entry that screen %q calls reads data item %q, so the field is not tied to the test data and no step enters it. read it in a condition of values, or remove the field", scrName, it.name)
				}
			}
		}
	}
}

// 呼び出し先ごとの、分岐点の条件の行と after が読むデータ項目。手順の導出は並行に動くので、Build のうちに作っておく。
func (m *Model) buildCallReads() {
	defer m.buildCallReadsIn()
	vl := m.vals
	m.callReads = map[[2]string]map[int32]bool{}
	add := func(c [2]string) func(vOperand) {
		set := m.callReads[c]
		if set == nil {
			set = map[int32]bool{}
			m.callReads[c] = set
		}
		return func(o vOperand) {
			if o.item >= 0 {
				set[o.item] = true
			}
		}
	}
	for _, pt := range vl.points {
		if pt.state != nil {
			continue
		}
		f := add(pt.call)
		for _, r := range pt.rows {
			if r.expr != nil {
				walkOperands(vl, r.expr, f)
			}
		}
	}
	for _, b := range vl.blocks {
		for _, a := range b.afters {
			if a.born != nil {
				continue
			}
			f := add(a.call)
			for _, t := range a.tos {
				walkArith(t.val, f)
			}
			for _, is := range a.iss {
				walkArith(is.val, f)
				if is.expr != nil {
					walkOperands(vl, is.expr, f)
				}
			}
		}
	}
}

// 呼び出し先ごとの、その呼び出しと、その中で呼ぶ呼び出し（ほかの system の entry、process、decision）の全部が読むデータ項目。
// 手順の導出が記録する呼び出し先（rowsAt の calls）は、操作が呼んだ entry だけで、その中の呼び出しを持たない。
// 値の条件を entry の中の decision に書いた furumospec でも、導いた手順の行に入れる行を足すのに使う。
func (m *Model) buildCallReadsIn() {
	m.callReadsIn = map[[2]string]map[int32]bool{}
	body := func(c [2]string) []syntax.Item {
		sys := m.Systems[c[0]]
		if sys == nil {
			return nil
		}
		if e := sys.Entries[c[1]]; e != nil {
			return e.Body
		}
		if p := sys.Processes[c[1]]; p != nil {
			return p.Body
		}
		return nil
	}
	var walk func(owner string, items []syntax.Item, seen map[[2]string]bool)
	walk = func(owner string, items []syntax.Item, seen map[[2]string]bool) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Call:
				var c [2]string
				switch {
				case it.Self, it.Inline:
				case len(it.Target) == 2:
					c = [2]string{it.Target[0], it.Target[1]}
				case len(it.Target) == 1:
					c = [2]string{owner, it.Target[0]}
				}
				if c[0] != "" && !seen[c] {
					seen[c] = true
					walk(c[0], body(c), seen)
				}
				walk(owner, it.Body, seen)
			case *syntax.When:
				walk(owner, it.Body, seen)
			case *syntax.Tx:
				walk(owner, it.Body, seen)
			case *syntax.Do:
				walk(owner, it.Body, seen)
			}
		}
	}
	for _, sysName := range sortedKeys(m.Systems) {
		sys := m.Systems[sysName]
		for _, name := range sortedKeys(sys.Entries) {
			c := [2]string{sysName, name}
			seen := map[[2]string]bool{c: true}
			walk(sysName, m.entryBody(sys.Entries[name]), seen)
			set := map[int32]bool{}
			for d := range seen {
				for it := range m.callReads[d] {
					set[it] = true
				}
			}
			if len(set) > 0 {
				m.callReadsIn[c] = set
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

// 手順の前に足す、入力欄に値を入れる操作の行。before は、手順の番号（入れる行を差し込む前。1から）。
type inputStep struct {
	before int
	field  string // 欄の名前（「チャージする金額の欄」）
	item   string // データ項目の名前（「チャージ金額」）。テストデータの列の見出しと同じ
	text   string // 手順の文（「チャージする金額の欄にチャージ金額を入れる」）
	shown  string // 期待結果（「チャージする金額の欄に入れた値が表示される」）
}

// 手順 at（差し込む前の番号）の期待結果に足す、表示に戻った画面の入力欄に、入れた値が残っていること。
// 文（「チャージする金額の欄に手順3で入れたチャージ金額が表示されている」）は、手順の番号を読み替えたあとに、手順の導出が作る。
type inputKept struct {
	at    int
	field string
	item  string
	from  int // 入れた手順（差し込む前の番号）
}

// テストケースの手順ごとに、入れる操作の行と、戻ったときに残っている入力欄を決める。ra は testCaseRows の行ごとの情報。
//
// 入れる行は、操作を受けた画面の1回（開いた手順の番号で見分ける）に入力欄があり、その手順の経路の記録の呼び出しが、
// 入力欄のデータ項目を条件で読むとき、その手順の前に足す。同じ画面の1回で、もう入れてあれば足さない（値が残っていて、
// 同じ値で続ける）。開き直した画面は別の1回なので、もう1度足す。
// 経路の記録の無い手順（setup の行と、起動からユースケースのトリガーの前まで導いた行）は、手順の導出が記録した呼び出し先で読む。
//
// 戻ったときの文は、keep を書いた入力欄だけ（画面を開いているあいだ値が残る、と書く側が宣言したもの）。keep の無い入力欄は、
// 入れたあとに値が残るかを書いていないので、furumoは残るとも消えるとも読まない。
// 戻ったときの文は、操作のあとに表示に戻った画面の1回に、入れた値の残っている入力欄があるとき。操作のあとも同じ画面の1回を
// 表示しているときは、その画面の state の値が、入れた手順の操作の前の値と同じとき（失敗して入力に戻った）。state が別の値の
// あいだ（送っている途中、成功した、結果が分からない）は、欄が表示されているかが分からないので出さない。
func (m *Model) stepInputs(ra rowsAt) ([]inputStep, []inputKept) {
	if len(m.inputs) == 0 || len(ra.screens) == 0 {
		return nil, nil
	}
	type inst struct {
		scr    string
		opened int
	}
	entered := map[inst]map[*syntax.Input]int{}
	// 入れた手順の、操作の前の画面の state の値。同じ画面にとどまったときは、この値に戻ったときだけ、入れた値が残っているとする
	enteredVals := map[inst]map[string]string{}
	var steps []inputStep
	var kept []inputKept
	for i, s := range ra.screens {
		n := i + 1
		if ins := m.screenInputs[s.screen]; len(ins) > 0 {
			reads := m.stepReads(ra, i)
			k := inst{s.screen, s.opened}
			for _, in := range ins {
				item := m.inputs[in]
				if !reads[item] || entered[k][in] > 0 {
					continue
				}
				if entered[k] == nil {
					entered[k] = map[*syntax.Input]int{}
				}
				entered[k][in] = n
				if _, ok := enteredVals[k]; !ok && i < len(ra.valsBefore) {
					enteredVals[k] = screenVals(ra.valsBefore[i], s.screen)
				}
				name := m.vals.items[item].name
				steps = append(steps, inputStep{before: n, field: in.Label, item: name,
					text: in.Label + "に" + name + "を入れる", shown: in.Label + "に入れた値が表示される"})
			}
		}
		var back []stepScreen
		if i < len(ra.returns) {
			back = ra.returns[i].screens
		}
		for _, r := range back {
			k := inst{r.screen, r.opened}
			for _, in := range m.screenInputs[r.screen] {
				if from := entered[k][in]; from > 0 && in.Keep {
					kept = append(kept, inputKept{at: n, field: in.Label, item: m.vals.items[m.inputs[in]].name, from: from})
				}
			}
		}
		// 操作のあとも同じ画面の1回を表示していて、その画面の state が、入れたときの値に戻った（失敗して入力に戻った）
		if i >= len(ra.shown) || i >= len(ra.valsAfter) {
			continue
		}
		for _, r := range ra.shown[i] {
			k := inst{r.screen, r.opened}
			if len(entered[k]) == 0 || slices.Contains(back, r) || !maps.Equal(screenVals(ra.valsAfter[i], r.screen), enteredVals[k]) {
				continue
			}
			for _, in := range m.screenInputs[r.screen] {
				if from := entered[k][in]; from > 0 && in.Keep {
					kept = append(kept, inputKept{at: n, field: in.Label, item: m.vals.items[m.inputs[in]].name, from: from})
				}
			}
		}
	}
	return steps, kept
}

// 手順 i（0から）の呼び出しが、条件で読むデータ項目。経路の記録の位置がある手順は、その手順の始まりから、次に始まりのある
// 手順の前までの記録を読む。記録の entry の呼び出しは、その中で呼ぶ呼び出しも読む（callReadsIn）。位置の無い手順（導いた手順と setup を展開した行）は、手順の導出が記録した呼び出し先（ra.calls）と、
// その中で呼ぶ呼び出しを読む（callReadsIn）。
func (m *Model) stepReads(ra rowsAt, i int) map[int32]bool {
	out := map[int32]bool{}
	if i >= len(ra.at) || ra.at[i] < 0 {
		if i < len(ra.calls) {
			for _, c := range ra.calls[i] {
				for it := range m.callReads[c] {
					out[it] = true
				}
				for it := range m.callReadsIn[c] {
					out[it] = true
				}
			}
		}
		return out
	}
	from, to := ra.at[i], len(ra.trace)
	for j := i + 1; j < len(ra.at); j++ {
		if ra.at[j] >= 0 {
			to = ra.at[j]
			break
		}
	}
	for _, e := range ra.trace[from:min(to, len(ra.trace))] {
		var c [2]string
		switch e.kind {
		case "call":
			c = [2]string{e.to, e.callee}
		case "decision":
			c = [2]string{e.from, e.callee}
		default:
			continue
		}
		for it := range m.callReads[c] {
			out[it] = true
		}
		// 呼び出した entry の中（decision、ほかの system の entry）が読むデータ項目も読む。経路の記録は、通信の失敗で
		// entry が処理を始めなかった経路に、中の decision を持たない。それでも、操作は入れた値を送っている
		if e.kind == "call" {
			for it := range m.callReadsIn[c] {
				out[it] = true
			}
		}
	}
	return out
}

// 入力欄の文で、画面を指す語。画面の describe（「チャージの画面」）。無ければ「画面「チャージ」」。
func screenLabel(scr *Screen, name string) string {
	if t := describeIn(scr.Def.Items); t != "" {
		return t
	}
	return "画面「" + name + "」"
}

// データソースの列の、入れる人のあとに添える入力欄の文（「（チャージの画面のチャージする金額の欄）」）。入力欄が無ければ ""。
// 2つなら「と」でつなぐ。3つ以上なら、セルの中で行を分けて箇条書きにする（名前に「の」が入るので、読点で並べると切れ目を読み違える）。
func (m *Model) fieldsText(it *vItem) string {
	if len(m.itemFields) == 0 {
		return ""
	}
	for i, fs := range m.itemFields {
		if &m.vals.items[i] != it {
			continue
		}
		switch len(fs) {
		case 1:
			return "（" + fs[0] + "）"
		case 2:
			return "（" + fs[0] + "と" + fs[1] + "）"
		}
		return "\n- " + strings.Join(fs, "\n- ")
	}
	return ""
}
