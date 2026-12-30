package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// furumospecから生成する文書を作る。文書の中身は、形式に依らない形で返す。出力の形式は、viewのアダプターが決める。
//
// 中身の無いものは、出力しない。該当する行の無い節は、節ごと省く。節が1つも無い文書は、文書ごと省く。
func (m *Model) Views() []view.Doc {
	return m.ViewsOf("")
}

// ViewsOf は、種類 kind の文書だけを作る（ほかの種類を作る時間をかけない）。kind が空か、知らない種類なら、全部。
func (m *Model) ViewsOf(kind string) []view.Doc {
	makers := []struct {
		id string
		f  func() view.Doc
	}{{"screens", m.screensDoc}, {"navigation", m.navigationDoc}, {"sequences", m.scenariosDoc}, {"scenario-tests", m.testsDoc},
		{"test-data", m.valueTestsDoc}, {"test-design", m.testDesignDoc}, {"open-issues", m.todosDoc}}
	known := false
	for _, mk := range makers {
		known = known || mk.id == kind
	}
	var out []view.Doc
	for _, mk := range makers {
		if known && mk.id != kind {
			continue
		}
		d := mk.f()
		if len(d.Blocks) > 0 || d.ID == "scenario-tests" && len(m.seqs) > 0 && m.scope == nil && !m.anyE2E() {
			out = append(out, d)
		}
	}
	return out
}

// NothingReason は、文書に載せるものが無いときの、理由の文（". " で始まる）。理由を言えなければ ""。
// -system を付けずに出すテストの文書は、e2eの指定を付けたシナリオだけを載せる。
func (m *Model) NothingReason(kind string) string {
	if kind == "test-design" && m.scope == nil {
		return ". the test design spec is made for the tests of one system. pass -system <name>"
	}
	if kind == "test-data" && m.noE2E() {
		return ". without -system, it lists the end-to-end tests, and no scenario is marked e2e. pass -system <name> to list the values for that system's tests, or mark the scenarios to pass end to end with e2e"
	}
	return ""
}

// NoE2ENotice は、文書は出せるが、e2eの指定が無いので、テストケースを載せないときの案内の文。案内が無ければ ""。
// 文書の中には、人が読む1文だけを書く（furumoの書き方は書かない）。書き直し方は、この文で書く側に言う。
func (m *Model) NoE2ENotice(kind string) string {
	if kind == "scenario-tests" && m.noE2E() {
		return "without -system, the document lists the end-to-end tests, and no scenario is marked e2e. pass -system <name> to get that system's tests, or mark the scenarios to pass end to end with e2e"
	}
	return ""
}

// -system を付けずに見ていて、シナリオはあるが、e2eの指定を付けたものが無い。
func (m *Model) noE2E() bool {
	return m.scope == nil && len(m.seqs) > 0 && !m.anyE2E()
}

// 画面遷移図。全体を見る図と、遷移の一覧の表に分ける。
// 先に、トップレベルのscreenをノードにして、goを書いたトリガーを行として並べたグラフを作る。
// 図は、そこから名前と矢印だけを取り出す。表は、同じグラフを遷移表にする。goを囲む条件は見ない。
func (m *Model) navigationDoc() view.Doc {
	d := view.Doc{
		ID:      "navigation",
		Title:   "画面遷移図",
		Readers: "デザイナー、PdM",
		Purpose: "画面遷移に、遷移先の書き忘れと、どこへも出られない画面が無いかを確かめる",
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if len(sys.Screens) == 0 {
			continue
		}
		var navs []navEdge
		for nav := range m.flow.navs {
			if nav.sys == sys {
				navs = append(navs, nav)
			}
		}
		sort.Slice(navs, func(i, j int) bool {
			pi, li := navs[i].stmt.Pos()
			pj, lj := navs[j].stmt.Pos()
			if pi != pj {
				return pi < pj
			}
			if li != lj {
				return li < lj
			}
			return navs[i].trigger < navs[j].trigger
		})
		byLabel := map[string]*unit{}
		for _, u := range m.units {
			byLabel[u.label] = u
		}
		const start = "@start"
		// systemの直下の、画面を積む操作（通知を開いて go push する）の遷移元。アプリを使っている途中の、どの画面からでも起きる。
		// 起動の操作（go replace）と並べて「開始」から出すと、起動の操作に見えた（2026-12-28）
		const anywhere = "@anywhere"
		rows := map[string][]view.Row{}
		rowOf := map[[2]string]int{}
		g := &view.Graph{}
		// 同じ行から同じ画面への矢印は、1本にする（呼び出しの結果ごとに同じ画面へ go すると、同じ遷移先が並んだ。2026-12-28）
		edgeSeen := map[view.Edge]bool{}
		for _, nav := range navs {
			from, label := start, strings.TrimPrefix(nav.trigger, sname+".")
			if nav.from == nil && nav.stmt.Mode == "push" {
				from = anywhere
			}
			if nav.from != nil {
				from = nav.from.Def.Name
				// 中のscreenのトリガーは、「中のscreen: トリガー」と書く。
				if rest := strings.TrimPrefix(label, from+"."); rest != label {
					label = rest
				} else {
					label = strings.Replace(label, ".", ": ", 1)
				}
			}
			if u := byLabel[nav.trigger]; u != nil {
				if text := describeIn(u.body); text != "" {
					label = text
				}
			}
			key := [2]string{from, label}
			idx, ok := rowOf[key]
			if !ok {
				idx = len(rows[from])
				rowOf[key] = idx
				rows[from] = append(rows[from], view.Row{ID: fmt.Sprintf("%d", idx), Label: label})
			}
			note := func(text string) {
				r := &rows[from][idx]
				if !strings.Contains(r.Note, text) {
					if r.Note != "" {
						r.Note += "、"
					}
					r.Note += text
				}
			}
			switch nav.stmt.To {
			case "back":
				if nav.stmt.Screen != "" {
					note("「" + screenText(sys, nav.stmt.Screen) + "」へ戻る")
					continue
				}
				note("前の画面へ")
			case "exit":
				note("終了")
			default:
				target := sys.Screens[nav.stmt.Screen]
				top := sys.topOf(target)
				if top == nil {
					continue
				}
				// 同じscreenの中のscreenへ遷移するときは、矢印を描かずに、行に書く。
				if target != top && top.Def.Name == from {
					note("同じ画面の中の「" + orName(describeIn(target.Def.Items), target.Def.Name) + "」を表示")
					continue
				}
				e := view.Edge{From: from, FromRow: rows[from][idx].ID, To: top.Def.Name}
				if target != top {
					e.Label = target.Def.Name
				}
				if edgeSeen[e] {
					continue
				}
				edgeSeen[e] = true
				g.Edges = append(g.Edges, e)
			}
		}
		if len(rows[start]) > 0 {
			g.Nodes = append(g.Nodes, view.Node{ID: start, Label: "開始", Kind: "initial", Rows: rows[start]})
		}
		if len(rows[anywhere]) > 0 {
			g.Nodes = append(g.Nodes, view.Node{ID: anywhere, Label: "（どの画面からでも）", Kind: "anywhere", Rows: rows[anywhere]})
		}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			if scr.Parent != "" {
				continue
			}
			// screenの中身は書かない。遷移図が見せるのは、どこからどこへ遷移するかだけ。
			g.Nodes = append(g.Nodes, view.Node{ID: name, Label: orName(describeIn(scr.Def.Items), name), Rows: rows[name]})
		}
		// 全体を見る図は、screenの名前だけを書く。同じscreenどうしの矢印は、1本にまとめる。
		// 矢印が交差して込み入ると、図として役に立たない。細かいことは、表で読む。
		overview := &view.Graph{}
		for _, n := range g.Nodes {
			overview.Nodes = append(overview.Nodes, view.Node{ID: n.ID, Label: n.Label, Kind: n.Kind})
		}
		drawn := map[[2]string]bool{}
		for _, e := range g.Edges {
			if pair := [2]string{e.From, e.To}; !drawn[pair] {
				drawn[pair] = true
				overview.Edges = append(overview.Edges, view.Edge{From: e.From, To: e.To})
			}
		}
		d.Blocks = append(d.Blocks, view.Block{Title: sname, Sub: []view.Block{
			{Title: "全体", Graph: overview},
			{Title: "遷移の一覧", Table: view.GraphTable(g)},
		}})
	}
	return d
}

// screenの構成。screenの入れ子を、木にする。
// 入れ子のscreenは、親のstateがある値の間だけ表示される。その値を、節として書く。
func (m *Model) screensDoc() view.Doc {
	d := view.Doc{
		ID:      "screens",
		Title:   "画面の構成",
		Readers: "デザイナー、PdM",
		Purpose: "画面の入れ子が、設計したとおりであることを確かめる。画面の中の画面が、どの状態のときに表示されるか",
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if len(sys.Screens) == 0 {
			continue
		}
		var screen func(scr *Screen) view.Branch
		var inside func(items []syntax.Item) []view.Branch
		inside = func(items []syntax.Item) []view.Branch {
			var out []view.Branch
			for _, it := range items {
				st, ok := it.(*syntax.State)
				if !ok {
					continue
				}
				for _, v := range st.Values {
					kids := inside(v.Items)
					screens := 0
					for _, x := range v.Items {
						if ref, ok := x.(*syntax.Screen); ok && sys.Screens[ref.Name] != nil {
							kids = append(kids, screen(sys.Screens[ref.Name]))
							screens++
						}
					}
					if len(kids) == 0 {
						continue
					}
					label := st.Name + " = " + v.Name
					// screenが1つだけなら、1行にまとめる。
					if len(kids) == 1 && screens == 1 {
						out = append(out, view.Branch{Label: label + ": " + kids[0].Label, Children: kids[0].Children})
						continue
					}
					out = append(out, view.Branch{Label: label, Children: kids})
				}
			}
			return out
		}
		screen = func(scr *Screen) view.Branch {
			// 入力欄は、入れ子の画面より先に、書いた順に並べる。括弧の中は、入れる値のデータ項目の名前（2026-12-29）
			var kids []view.Branch
			for _, it := range scr.Def.Items {
				if in, ok := it.(*syntax.Input); ok {
					kids = append(kids, view.Branch{Label: "入力欄: " + in.Label + "（" + m.inputItemName(in) + "）"})
				}
			}
			return view.Branch{Label: orName(describeIn(scr.Def.Items), scr.Def.Name), Children: append(kids, inside(scr.Def.Items)...)}
		}
		var tops []*Screen
		for _, scr := range sys.Screens {
			if scr.Parent == "" {
				tops = append(tops, scr)
			}
		}
		sort.Slice(tops, func(i, j int) bool {
			pi, li := tops[i].Def.Pos()
			pj, lj := tops[j].Def.Pos()
			if pi != pj {
				return pi < pj
			}
			return li < lj
		})
		blk := view.Block{Title: sname}
		for _, scr := range tops {
			blk.Tree = append(blk.Tree, screen(scr))
		}
		d.Blocks = append(d.Blocks, blk)
	}
	return d
}

// シーケンス図。scenarioごとに、流れを1つ書く。
//
// 前は、事前条件と、終わったときに見えるものを、流れとは別の節に書いていた。流れの中に、条件を見て分かれた点と、
// 利用者に見えるものを置くようにしたので、節を分ける必要が無くなった。
//
// 流れは、actorとsystemのあいだのやりとりを、起きた順に並べたもの。シーケンス図にするか、手順の一覧にするかは、
// アダプターが決める。中身は同じ。stateの変更は、検査のための内部のモデルなので、入れない。
// 経路は、usecaseの検査が探索したもの。scenarioに流れ込む経路が複数あれば、1本を選ぶ。
func (m *Model) scenariosDoc() view.Doc {
	return m.scenariosDocOf(nil)
}

// groupのusecaseだけのシーケンス図を作る。gがnilなら、全部のusecase。
func (m *Model) scenariosDocOf(g *Group) view.Doc {
	d := view.Doc{
		ID:      "sequences",
		Title:   "シーケンス図",
		Readers: "設計のレビュアー、PdM",
		Purpose: "シナリオ1つを、ユースケース記述のコース1つと突き合わせて、流れの順序、分かれる条件、終わったときに見えるものが合っているかを確かめる",
	}
	// ユースケースごとにまとめる。ユースケースの下に、シナリオを並べる。
	group := map[*syntax.Usecase]int{}
	section := map[*syntax.From]int{}
	// given の名前を付けた項目は、トリガーの given の説明で呼ぶ（テストデータの節と同じ名前）
	byFrom := map[*syntax.From][]sequence{}
	for _, sq := range m.seqs {
		byFrom[sq.from] = append(byFrom[sq.from], sq)
	}
	made := map[string]*Model{}
	sections := map[*syntax.From]*Model{}
	for _, sq := range m.seqs {
		if g != nil && m.groupOf[sq.usecase] != g {
			continue
		}
		blk := view.Block{Title: sq.scen.Name}

		sm := sections[sq.from]
		if sm == nil {
			aliases, triggers := m.sectionValues(byFrom[sq.from])
			sm = m.withSection(aliases, triggers, made)
			sections[sq.from] = sm
		}
		blk.Seq = sm.seqView(sq)
		i, ok := group[sq.usecase]
		if !ok {
			i = len(d.Blocks)
			group[sq.usecase] = i
			top := view.Block{Title: sq.usecase.Name}
			if sq.usecase.By != "" {
				top.Text = []string{"アクター: " + sq.usecase.By}
			}
			d.Blocks = append(d.Blocks, top)
		}
		// 目次は、見出しの全部を、見出しの番号（2.1.3.）で載せる。テスト仕様書の番号と合わなくてよい。
		// 文書の中で、目次と見出しが合うことを先にする（2026-12-24）。
		// ユースケースのトリガーを複数持つユースケースは、トリガーごとに、もう1階層まとめる。
		if !sq.from.HasBlock {
			d.Blocks[i].Sub = append(d.Blocks[i].Sub, blk)
			continue
		}
		j, ok := section[sq.from]
		if !ok {
			j = len(d.Blocks[i].Sub)
			section[sq.from] = j
			d.Blocks[i].Sub = append(d.Blocks[i].Sub, view.Block{Title: "操作: " + sq.trigger})
		}
		d.Blocks[i].Sub[j].Sub = append(d.Blocks[i].Sub[j].Sub, blk)
	}
	return d
}

// 持ち主の付いた、状態の条件の文。画面は「（画面）で…」。entity は「（given の説明）は「…」」と、describe の文を「」で囲む。
// 読点で区切ると、短い句のあとの読点になる。外すと「注文の手続きで選んだものは支払い方法に…」が、選んだものが選んだ、と読める（2026-12-28）
func ownedText(ev traceEvent) string {
	if strings.HasSuffix(ev.owner, "は") {
		return ev.owner + "「" + ev.label + "」"
	}
	return ev.owner + ev.label
}

// scenario1つの経路を、文書に出す流れにする。
func (m *Model) seqView(sq sequence) *view.Sequence {
	sq.path = m.pickTail(sq, sq.path)
	// 流れ。起きた順に並べる。stateの変更は、内部のことなので、入れない。
	seq := &view.Sequence{}
	seen := map[string]bool{}
	// 参加者は、systemの説明があれば、説明で出す。
	var joined []string
	join := func(name string) string {
		if name == "" {
			return ""
		}
		if !seen[name] {
			seen[name] = true
			joined = append(joined, name)
		}
		return m.partyText(name)
	}
	// ユースケースのトリガーに至るまでの手順を、流れの先頭に置く。アプリの起動から、アクターが何をするかを並べる。
	// 手順の最後の行は、経路の最初の操作と同じもの。応答を待つ間の操作なら、その言い方に直す。
	// setupとmeanwhileで指したscenarioは、流れの中の注記にする。中の流れは、そのscenarioの図にある。
	perform := func(kind string) {
		for _, pr := range sq.scen.Priors {
			// e2e のブロックの中のsetupは、E2Eテストの仕様書にだけ効く。図には載せない。
			if pr.Kind == kind && !pr.InE2E && m.performs(sq, pr) {
				// ほかの人の操作は、このアプリの中で起きることではないので、全部の参加者にかける（2026-12-28）
				seq.Steps = append(seq.Steps, view.Step{From: join(sq.system), Label: m.priorText(pr), Kind: "aside"})
			}
		}
	}
	perform("setup")
	sr := m.stepResultOf(sq)
	prior, first, derived := m.priorStepsOf(sq, sr)
	if derived {
		for _, l := range prior {
			if l.Note && l.CallTo != "" {
				// 前の手順の中の呼び出しの結果は、呼び出しの矢印と応答の矢印にする。注記にすると、どの手順の結果かが分からない（2026-12-28）
				seq.Steps = append(seq.Steps, view.Step{From: join(sq.system), To: join(l.CallTo), Label: l.Callee, Kind: "call"})
				seq.Steps = append(seq.Steps, view.Step{From: join(l.CallTo), To: join(sq.system), Label: l.Result, Kind: "return", Fail: l.Fail})
				continue
			}
			if l.Note {
				// 手順の中の条件（別の画面を離れたときの値）。手順の行の事前条件に出るもの
				seq.Steps = append(seq.Steps, view.Step{From: join(sq.system), Label: l.Text, Kind: "pre"})
				continue
			}
			seq.Steps = append(seq.Steps, view.Step{From: join(l.Actor), To: join(sq.system), Label: l.Label, Kind: "call"})
		}
	} else if m.underived(sq) {
		seq.Steps = append(seq.Steps, view.Step{From: join(sq.system), Label: underivedText, Kind: "cond"})
	}
	perform("meanwhile")
	back := m.backLabel(sq)
	// 表示の矢印は、見えるものが変わったことを表す。stateの値とscreenの直下のshowは、見えているあいだ続くもの。
	// 直前に見せた表示と同じ文なら、見えるものは変わっていないので、描かない。あいだに条件の箱や、ほかの矢印が挟まっていても同じ。
	// 画面を遷移したら、見えるものが替わるので、直前の表示を忘れる。トリガーの中のshowと「表示は変わらない」は、毎回描く。
	shown := ""
	// 判断（decision）の結果を、判断した system の上の条件の箱にする（2026-12-27）。文は、値の層がその結果に書く条件の文。
	// 値のブロックが結果を決めていなければ、判断の説明と結果の名前。前は描かず、判断の結果だけが違うシナリオの図が同じになった
	decisions := m.pathDecisions(sq, sq.path)
	nextDecision := 0
	// ユースケースのトリガーのすぐあとに見た、持ち主の分かる条件は、トリガーの時点の状態。トリガーの矢印の前に描く（2026-12-28）。
	// 矢印のあとに描くと、操作のあとに起きたことに読めた
	hoisted := map[int]bool{}
	if tr := sq.path.trace; len(tr) > 0 && tr[0].kind == "call" {
		for j := 1; j < len(tr); j++ {
			if k := tr[j].kind; k == "move" || k == "given" || k == "siblings" || k == "member" {
				continue
			}
			if tr[j].kind != "cond" || tr[j].owner == "" {
				break
			}
			hoisted[j] = true
			seq.Steps = append(seq.Steps, view.Step{From: join(tr[j].from), Label: ownedText(tr[j]), Kind: "pre"})
		}
	}
	for i, ev := range sq.path.trace {
		if hoisted[i] {
			continue
		}
		if ev.kind == "cond" && ev.owner != "" {
			seq.Steps = append(seq.Steps, view.Step{From: join(ev.from), Label: ownedText(ev), Kind: "pre"})
			continue
		}
		if ev.kind == "decision" {
			text := ""
			for j := nextDecision; j < len(decisions); j++ {
				if d := decisions[j]; d.decision && d.system == ev.from && d.name == ev.callee && d.result == ev.label {
					text, nextDecision = d.line(), j+1
					break
				}
			}
			if text == "" {
				name := ev.callee
				if sys := m.Systems[ev.from]; sys != nil {
					if d := sys.decisionFor(ev.callee, nil); d != nil {
						name = orName(describeIn(d.Items), ev.callee)
					}
				}
				text = name + "が「" + ev.label + "」"
			}
			seq.Steps = append(seq.Steps, view.Step{From: join(ev.from), Label: text, Kind: "cond"})
			continue
		}
		if ev.kind == "move" || ev.kind == "given" || ev.kind == "siblings" || ev.kind == "member" {
			continue
		}
		// 待つのをやめた呼び出しの、呼び出し先が処理を終えて返した結果。呼び出し元には届かないので、矢印を描かない
		if ev.kind == "return" && ev.cancelled {
			continue
		}
		switch {
		case ev.kind == "note":
			shown = ""
		case ev.kind == "show" && ev.steady && ev.label == shown:
			continue
		case ev.kind == "show":
			shown = ev.label
		}
		if i == 0 && first != "" && ev.kind == "call" {
			ev.label = first
		}
		ev.label = back(ev.kind, ev.label)
		// 表示は、それを見るactorへ返る矢印にする。始めたのがactorでなくても、見る側として図に入る。
		// 画面遷移も、利用者に見えるもの。同じ矢印にする。条件と同じ注記の箱にすると、区別がつかない。
		if (ev.kind == "show" || ev.kind == "note") && ev.to == "" {
			ev.to = sq.viewer
		}
		if ev.kind == "op" {
			// ユースケースのトリガーのあとに挟まる、アクターの操作。手順の行と同じ矢印にする。
			ev.kind = "call"
		}
		seq.Steps = append(seq.Steps, view.Step{From: join(ev.from), To: join(ev.to), Label: ev.label, Kind: ev.kind, Fail: ev.fail})
	}
	// ユースケースのトリガーが cancel の文で呼び出しを止めるとき、止めた呼び出しの when cancel が見せるもの。
	// 経路は止めるトリガーの本体だけを読むので、持っていない。テスト仕様書の期待結果と同じものを、表示の矢印にする
	if derived {
		var drawn []string
		for _, s := range seq.Steps {
			if s.Kind == "show" {
				drawn = append(drawn, s.Label)
			}
		}
		for _, t := range m.cancelExpect(sq, sq.path, sr, drawn)[len(drawn):] {
			seq.Steps = append(seq.Steps, view.Step{From: join(sq.system), To: join(sq.viewer), Label: t, Kind: "show"})
		}
	}
	// 参加者の並び順。左から、actor、ユースケースのトリガーのsystem、トリガーと同じshapeのsystem、それ以外。
	// 同じshapeのsystemは、同じ場所で動く。端末の中の保存先は、ネットワーク越しのサーバーより、アプリの近くに置く。
	// 同じ順位の中では、流れに現れた順。
	// usecaseのトリガーがentryなら、それを呼び出す側は、操作をする側。actorと同じく、いちばん左に置く。
	caller := ""
	if i := m.startCall(sq, sq.path.trace); i >= 0 {
		caller = sq.path.trace[i].from
	}
	rank := func(name string) int {
		switch sys, origin := m.Systems[name], m.Systems[sq.system]; {
		case m.Actors[name] != nil || name == caller:
			return 0
		case name == sq.system:
			return 1
		case sys != nil && origin != nil && sys.Shape == origin.Shape:
			return 2
		}
		return 3
	}
	sort.SliceStable(joined, func(a, b int) bool { return rank(joined[a]) < rank(joined[b]) })
	for _, name := range joined {
		seq.Participants = append(seq.Participants, view.Participant{Name: m.partyText(name), Actor: m.Actors[name] != nil})
	}
	return seq
}
