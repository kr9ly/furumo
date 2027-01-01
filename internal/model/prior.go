package model

import (
	"fmt"
	"maps"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// scenarioのブロックに書いた、setupとmeanwhile。このscenarioの手順の中で、ほかのscenarioを行うことを表す。
//
// テストケースの事前条件には、データで準備するものと、操作で準備するものがある。
// 「ほかの人が先に予約した」は、画面を開いたあとに、ほかの人が予約して起きる。事前条件のデータでは、準備できない。
// どちらなのかは、furumospecからは決まらない。書く側が、操作で準備するものを、ここに書く。
// furumoは、指したscenarioが、このscenarioの事前条件を準備することを検査して、手順に行を入れる。

// setupとmeanwhileが指すscenarioの経路を返す。一意に決まらなければnil。
func (m *Model) priorSeq(pr *syntax.Prior) *sequence {
	if c := m.priorCandidates(pr); len(c) == 1 {
		return c[0]
	}
	return nil
}

// setupとmeanwhileが指しうるscenarioの経路を、全部返す。
// 名前だけで書いたときは、全部のusecaseから探す。書いた場所のusecaseを優先しない。書いた場所で指す先が変わると、読む側が追えない。
func (m *Model) priorCandidates(pr *syntax.Prior) []*sequence {
	var out []*sequence
	for i := range m.seqs {
		sq := &m.seqs[i]
		if sq.scen.Name == pr.Scenario && (pr.Usecase == "" || sq.usecase.Name == pr.Usecase) {
			out = append(out, sq)
		}
	}
	return out
}

// setupとmeanwhileが指すシナリオが、furumospecに書いてあるか（経路があるかは問わない）。
func (m *Model) scenarioWritten(pr *syntax.Prior) bool {
	var found func(items []syntax.Item) bool
	found = func(items []syntax.Item) bool {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Scenario:
				if !it.Untested && it.Name == pr.Scenario {
					return true
				}
			case *syntax.Case:
				if found(it.Items) {
					return true
				}
			case *syntax.From:
				if found(it.Items) {
					return true
				}
			}
		}
		return false
	}
	for _, u := range m.Usecases {
		if (pr.Usecase == "" || u.Name == pr.Usecase) && found(u.Items) {
			return true
		}
	}
	return false
}

// setupとmeanwhileに書いた名前。「scenario名」か「usecase名.scenario名」。
func priorName(pr *syntax.Prior) string {
	if pr.Usecase != "" {
		return pr.Usecase + "." + pr.Scenario
	}
	return pr.Scenario
}

// scenarioの、usecaseの名前を付けた名前。「usecase名.scenario名」。
func (sq *sequence) fullName() string { return sq.usecase.Name + "." + sq.scen.Name }

// 手順の行にする文。「ほかの社員が「社員が会議室を予約する」を行う」。
func (m *Model) priorText(pr *syntax.Prior) string {
	who := ""
	switch {
	case pr.Other:
		who = "ほかの" + m.partyText(pr.By) + "が"
	case pr.By != "":
		who = m.partyText(pr.By) + "が"
	}
	return who + "「" + pr.Scenario + "」を行う"
}

// scenarioのトリガーと、そこから呼ぶ処理が、givenで受け取るレコードの種類。集合を受け取るgivenの種類も入れる。
func (m *Model) readEntities(sq sequence) map[*syntax.Entity]bool {
	out := map[*syntax.Entity]bool{}
	body, _, _, ok := m.trigger(sq.from.Path)
	if !ok || len(body) == 0 {
		return out
	}
	seen := map[*unit]bool{}
	processes := map[*syntax.Process]bool{}
	var add func(u *unit)
	var sets func(items []syntax.Item, sc scope)
	sets = func(items []syntax.Item, sc scope) {
		walkLowerItems(items, func(it syntax.Item) {
			switch it := it.(type) {
			case *syntax.Given:
				if it.Mult == "*" {
					if e, _ := m.givenEntity(it, sc); e != nil {
						out[e] = true
					}
				}
			case *syntax.Call:
				if !it.Self && !it.Inline && len(it.Target) == 1 {
					f := &flow{m: m}
					if p, _ := f.findProcess(it.Target[0], sc); p != nil && !processes[p] {
						processes[p] = true
						sets(p.Body, sc)
					}
				}
			}
		})
	}
	add = func(u *unit) {
		if u == nil || seen[u] {
			return
		}
		seen[u] = true
		for _, e := range u.givens {
			out[e] = true
		}
		sets(u.body, u.sc)
		for e := range u.calls {
			add(m.byEntry[e])
		}
	}
	for _, u := range m.units {
		if len(u.body) > 0 && &u.body[0] == &body[0] {
			add(u)
		}
	}
	return out
}

// scenarioのどの経路でも、まとめて作るか消すレコードの種類（create … [*] と delete all）
func remadeByAll(sq *sequence) map[*syntax.Entity]bool {
	var out map[*syntax.Entity]bool
	for _, p := range sq.all {
		here := map[*syntax.Entity]bool{}
		for _, ev := range p.trace {
			if e := ev.rel().remade; e != nil {
				here[e] = true
			}
		}
		if out == nil {
			out = here
			continue
		}
		for e := range out {
			if !here[e] {
				delete(out, e)
			}
		}
	}
	return out
}

// scenarioが終わったときに、stateがなっている値。stateの定義ごとに、最後に変えた先の値。値に入って決まった、中のstateも含む。
// scenarioに流れ込む経路が複数あれば、どの経路でも同じ値になるものだけを返す。
// 経路が変えないstateは、事前条件のデータが1つの値に決まっていれば、その値のまま終わる（「有る」ならそのまま終わる経路）。
func produced(sq *sequence) map[*syntax.State]string { return producedBy(sq.all) }

// produced と同じ。経路の集まりを渡す。
func producedBy(paths []keptPath) map[*syntax.State]string {
	var out map[*syntax.State]string
	for _, p := range paths {
		made := map[*syntax.State]string{}
		for st, set := range originByState(p, nil) {
			if len(set) != 1 {
				continue
			}
			for i := range set {
				if i >= 0 && i < len(st.Values) {
					made[st] = st.Values[i].Name
				}
			}
		}
		for st, i := range traceWrites(p.trace, p.vars) {
			made[st] = st.Values[i].Name
		}
		refsProduced(p, made)
		if out == nil {
			out = made
			continue
		}
		for st, value := range out {
			if made[st] != value {
				delete(out, st)
			}
		}
	}
	return out
}

// 経路の、事前条件のデータの条件のうち、指したscenarioが作るものを返す。キーは、stateのキー。
func (m *Model) madeBy(pr *syntax.Prior, p keptPath) map[string]bool {
	out := map[string]bool{}
	ps := m.priorSeq(pr)
	if ps == nil {
		return out
	}
	return madeFrom(produced(ps), p)
}

// 経路の、事前条件のデータの条件のうち、made（stateごとの、終わったときの値）が作るものを返す。キーは、stateのキー。
func madeFrom(made map[*syntax.State]string, p keptPath) map[string]bool {
	out := map[string]bool{}
	for key, set := range p.origin {
		v := p.vars[key]
		if v != nil && v.ref != nil {
			if st, want := refCanon(v, set); st != nil && made[st] == want {
				out[key] = true
			}
			continue
		}
		if v == nil || v.many || v.prefix == "" || len(set) == len(v.st.Values) {
			continue
		}
		if value, ok := made[v.st]; ok {
			if idx := valueIndex(v.st, value); idx != absent && set[idx] {
				out[key] = true
			}
		}
	}
	return out
}

// 指したscenarioを、いま見ている範囲の手順に載せるかどうか。
// 指したscenarioがstateを変えるsystemが、見ている範囲に入っているときだけ、載せる。
// アプリだけを見るときは、サーバーの状態は、サーバーが返す結果として準備する。ほかの人の操作は、手順に要らない。
func (m *Model) performs(sq sequence, pr *syntax.Prior) bool {
	ps := m.priorSeq(pr)
	if ps == nil || !m.inScope(sq.system) || pr.InE2E && m.scope != nil {
		return false // e2e のブロックの中のsetupは、E2Eテストの仕様書にだけ効く
	}
	for _, p := range ps.all {
		for _, ev := range p.trace {
			if ev.kind == "move" && ev.key != "" && ev.moved != "" && !m.inScope(ev.from) {
				return false
			}
		}
	}
	return true
}

// scenarioのsetupとmeanwhileが作る、データの条件。事前条件に書かない。
func (m *Model) madeKeys(sq sequence, p keptPath) map[string]bool {
	out := map[string]bool{}
	for _, pr := range sq.scen.Priors {
		// e2e のブロックの中のsetupは、このテストケースで行ったもの（p.setup）だけが作る。testCase が読む。
		if pr.InE2E || !m.performs(sq, pr) {
			continue
		}
		for key := range m.madeBy(pr, p) {
			out[key] = true
		}
	}
	return out
}

// setupとmeanwhileを検査する。
func (m *Model) checkPriors() {
	n := len(m.diags)
	m.checkPriorNames()
	if len(m.diags) > n {
		return
	}
	// E2Eテストで、setupで指したシナリオのテストケースのどれを先に行っても、このシナリオの経路の事前条件のデータにならない。
	// E2Eテストのテストケースが1つも無い（2026-12-24）。
	reported := map[linkErr]bool{}
	for _, sq := range m.seqs {
		blocks := []int{0}
		if len(sq.scen.E2EBlocks) > 0 {
			blocks = nil
			for b := range sq.scen.E2EBlocks {
				blocks = append(blocks, b+1)
			}
		}
		for _, b := range blocks {
			prs := m.setupsPerformed(sq, b)
			if len(prs) == 0 || len(sq.all) == 0 {
				continue
			}
			var links setupLinks
			failed := false
			for _, alt := range m.expandSteps(prs) {
				l := m.setupLinksOf(sq, alt, b)
				for _, e := range l.errs {
					failed = true
					if !reported[e] {
						reported[e] = true
						m.errf(e.at, "%s", e.msg)
					}
				}
				links.byName = append(links.byName, l.byName...)
			}
			if failed {
				continue
			}
			if len(m.unfilteredPaths(sq, b)) > 0 {
				continue
			}
			var names []string
			for _, pr := range prs {
				names = append(names, fmt.Sprintf("%q", m.priorSeq(pr).fullName()))
			}
			hint := ""
			if len(links.byName) > 0 {
				hint = fmt.Sprintf(". by name, %s. to use another record, write \"given … is setup.given\" or \"new …\" in the setup or the scenario", strings.Join(links.byName, ", "))
			}
			m.errf(prs[len(prs)-1], "no test case of setup %s ends in a state that scenario %q starts from, so the end-to-end scenario test spec has no test case of it. check that the setup makes the records this scenario reads%s", strings.Join(names, " then "), sq.fullName(), hint)
		}
	}
}

// setupとmeanwhileが指す名前と、準備するものを検査する。
func (m *Model) checkPriorNames() {
	for _, sq := range m.seqs {
		for _, pr := range sq.scen.Priors {
			cands := m.priorCandidates(pr)
			switch {
			case len(cands) == 0:
				// furumospecに書いてあるのに経路の無いシナリオ（case に合う経路が無い、など）は、その理由を別のエラーが言う。
				// 「無い」とは言わない
				if !m.scenarioWritten(pr) {
					m.errf(pr, "%s %q: no such scenario", pr.Kind, priorName(pr))
				}
				continue
			case len(cands) > 1:
				var names []string
				for _, c := range cands {
					names = append(names, c.fullName())
				}
				m.errf(pr, "%s %q: more than one scenario has this name: %s. write it as \"usecase.scenario\"", pr.Kind, priorName(pr), strings.Join(names, ", "))
				continue
			case cands[0].scen == sq.scen:
				m.errf(pr, "%s %q names the scenario it is written in", pr.Kind, priorName(pr))
				continue
			case pr.By != "" && m.Actors[pr.By] == nil:
				m.errf(pr, "%s %q's by %q is not an actor", pr.Kind, priorName(pr), pr.By)
				continue
			case pr.Kind == "meanwhile" && pr.By == "":
				m.errf(pr, "meanwhile %q has no by. the scenario's own actor is in the middle of operating the screen, so write who performs it, as in \"by other %s\"", priorName(pr), orName(sq.usecase.By, "actor"))
				continue
			}
			// 指したscenarioが、このscenarioの事前条件を、1つは準備すること。準備しないなら、書く意味が無い。
			// 事前条件は、entityのstateだけ。画面のstateは、手順が起動から導くので、数えない。
			// E2Eテストでは、setupは、指したscenarioのE2Eテストのテストケースを行う（setupCandidates）。e2e のブロックの条件で
			// 経路を絞ったscenarioなら、絞った経路が終わったときの値も、準備するものとして数える。全部の経路の共通部分だけを見ると、
			// 同じ結果を返す経路に、stateを変えるものと変えないものがあるとき、E2Eテストの仕様書には載るテストケースを、エラーにする
			made := []map[*syntax.State]string{produced(cands[0])}
			if pr.Kind == "setup" && len(cands[0].scen.E2EBlocks) > 0 {
				if e2e := m.e2eProduced(cands[0]); e2e != nil {
					made = append(made, e2e)
				}
			}
			remade := []map[*syntax.Entity]bool{remadeByAll(cands[0])}
			// 入れ子の setup は、外側の手順に展開する。指したシナリオの setup が作るものも、準備するものとして数える
			if pr.Kind == "setup" {
				seen := map[*syntax.Scenario]bool{cands[0].scen: true}
				var inner func(sq *sequence)
				inner = func(sq *sequence) {
					for _, ip := range sq.scen.Priors {
						if ip.Kind != "setup" {
							continue
						}
						if is := m.priorSeq(ip); is != nil && !seen[is.scen] {
							seen[is.scen] = true
							made = append(made, produced(is))
							remade = append(remade, remadeByAll(is))
							inner(is)
						}
					}
				}
				inner(cands[0])
			}
			// レコードを作る操作と消す操作も、準備するものとして数える。このscenarioが受け取る種類のレコードを、指した手順が
			// どの経路でも作るか消すとき。集合を合計や件数で読むシナリオは、経路の条件に、存在のstateが出ない
			read := m.readEntities(sq)
			// 始めから存在して無くならないレコードの存在の state は、どの操作も作らないので、準備するものに数えない
			for _, mk := range made {
				maps.DeleteFunc(mk, func(st *syntax.State, _ string) bool { return st.Kind == alwaysExistsKind })
			}
			makesIn := func(p keptPath) bool {
				for _, es := range remade {
					for e := range es {
						if read[e] {
							return true
						}
					}
				}
				for _, mk := range made {
					if len(madeFrom(mk, p)) > 0 {
						return true
					}
					for e := range read {
						if _, ok := mk[m.existStates[e]]; ok {
							return true
						}
					}
				}
				return false
			}
			makes := false
			for _, p := range sq.all {
				makes = makes || makesIn(p)
			}
			// 2つ目からのsetupが要るものを準備するsetupも、書く意味がある（コンビニ払いで確定してから、払われた知らせ）。
			if pr.Kind == "setup" && !makes {
				later := false
				for _, other := range sq.scen.Priors {
					if other == pr {
						later = true
						continue
					}
					if !later || other.Kind != "setup" {
						continue
					}
					if os := m.priorSeq(other); os != nil {
						for _, p := range os.all {
							makes = makes || makesIn(p)
						}
					}
				}
			}
			// after で値を変えるscenarioも、値を作るものとして数える（予約を3回してから、上限の予約）。あとのscenarioが読む値と
			// 合わない組は、エラーにしない。テストデータの値をつなぐ処理が、coverage で報告する（after step N, no values make …）
			if !makes {
				makes = m.priorMakesValues(pr)
			}
			if !makes {
				// 指しているscenarioが読めるように、usecaseの名前を付けて書く。
				m.errf(pr, "%s %q does not produce any state that scenario %q requires, and changes no value with after. only entity states and values count. screen states are not, because the steps of the scenario test spec reach them. write a scenario that ends with the entity state this scenario starts from", pr.Kind, cands[0].fullName(), sq.fullName())
			}
		}
	}
}

// E2Eテストで、scenarioのテストケースにする経路（e2e のブロックの条件で絞ったもの）が、終わったときになっているstateの値。
// テストケースが無ければnil。
func (m *Model) e2eProduced(sq *sequence) map[*syntax.State]string {
	if m.scope != nil {
		return nil
	}
	_, merged := m.casesWithPaths(*sq)
	var paths []keptPath
	for _, ps := range merged {
		paths = append(paths, ps...)
	}
	if len(paths) == 0 {
		return nil
	}
	return producedBy(paths)
}

// 指したscenarioの経路のどれかが、after で値を変えるか（2026-12-27）。
func (m *Model) priorMakesValues(pr *syntax.Prior) bool {
	ps := m.priorSeq(pr)
	if ps == nil || m.vals == nil {
		return false
	}
	for _, p := range ps.all {
		found := false
		m.walkAfters(ps, p.trace, func(*vAfter) { found = true })
		if found {
			return true
		}
	}
	return false
}

// 関連端の値の集まりを、setup の照合で比べる固定の state と値にする（refEnd.canon）。どちらとも決まらなければ nil。
// 関連端の値は、解析ごとに作る state で、値の名前も given の名前なので、シナリオをまたいで比べられない。
// 比べるのは、指しているか（多重度 * は、含むか）だけ。
func refCanon(v *fvar, set map[int]bool) (*syntax.State, string) {
	st := v.ref.canon
	if st == nil || len(set) == 0 {
		return nil, ""
	}
	if v.member != "" {
		switch {
		case set[1] && !set[0]:
			return st, "含む"
		case set[0] && !set[1]:
			return st, "含まない"
		}
		return nil, ""
	}
	if set[0] {
		if len(set) == 1 {
			return st, syntax.Null
		}
		return nil, ""
	}
	return st, "linked"
}

// 経路が終わったときの関連端の値を、made に足す（固定の state と値）。始まりの値に、経路が変えた値を重ねる。
func refsProduced(p keptPath, made map[*syntax.State]string) {
	for key, set := range p.origin {
		if v := p.vars[key]; v != nil && v.ref != nil {
			if st, val := refCanon(v, set); st != nil {
				made[st] = val
			}
		}
	}
	for _, ev := range p.trace {
		if ev.kind != "move" || ev.key == "" {
			continue
		}
		v := p.vars[ev.key]
		if v == nil || v.ref == nil || v.ref.canon == nil {
			continue
		}
		switch {
		case v.member != "":
			made[v.ref.canon] = ev.moved
		case ev.moved == syntax.Null:
			made[v.ref.canon] = syntax.Null
		default:
			made[v.ref.canon] = "linked"
		}
	}
}

// あとのシナリオの given が、setup で行ったシナリオのどのレコードか（design-relations.md の4節）。
// 関係の条件で決める: あとのシナリオが「g.関連端」が指していることを要り、setup の経路が「X.関連端」を Y に結んだなら、
// g は X、g.関連端 で決めた given は Y。setup が2つ以上あり、どれでも条件に合うなら、候補を全部並べる（furumo は選ばない）。
// 値の層は、この一覧を読んで、候補が2件以上残るときに値で期待結果が変わるかを確かめる。
type setupRef struct {
	Setup int    // p.setup の番号（0から）。テスト仕様書の手順の行の番号は、これに1を足したもの
	Given string // setup で行ったシナリオの given の名前
}

func setupCorrespondence(p keptPath) map[string][]setupRef {
	out := map[string][]setupRef{}
	add := func(g string, r setupRef) {
		for _, x := range out[g] {
			if x == r {
				return
			}
		}
		out[g] = append(out[g], r)
	}
	for idx, s := range p.setup {
		sp := s.c.p
		for _, ev := range sp.trace {
			if ev.kind != "move" || ev.key == "" || ev.moved == "" || ev.moved == syntax.Null {
				continue
			}
			sv := sp.vars[ev.key]
			if sv == nil || sv.ref == nil || sv.member != "" {
				continue
			}
			x := strings.TrimSuffix(sv.prefix, ".")
			for key, set := range p.origin {
				lv := p.vars[key]
				if lv == nil || lv.ref != sv.ref || lv.member != "" {
					continue
				}
				if _, want := refCanon(lv, set); want != "linked" {
					continue
				}
				g := strings.TrimSuffix(lv.prefix, ".")
				if g == "*" {
					// 逆方向の候補の、どれでもないレコード（any 数える会員.統合元 の統合元）。その関連端が指す given が、
					// 逆方向の持ち主。対応は「持ち主の逆方向の名前」で書く（anonRef）、持ち主は setup の結んだ先
					self := ""
					for i := range set {
						if i > 0 && i < len(lv.st.Values) && lv.st.Values[i].Name != otherRecord {
							self = lv.st.Values[i].Name
						}
					}
					if self == "" || lv.ref.inverse == nil {
						continue
					}
					add(anonRef(self, lv.ref.inverse.decl.Name), setupRef{idx, x})
					add(self, setupRef{idx, ev.moved})
					continue
				}
				add(g, setupRef{idx, x})
				for h, k := range p.relKeys {
					if k == key {
						add(h, setupRef{idx, ev.moved})
					}
				}
			}
		}
	}
	return out
}

// 逆方向の、名前の無いレコード（「数える会員」の統合元）の、対応の一覧のキー。
func anonRef(owner, inverse string) string { return "\x06" + owner + "\x00" + inverse }
