package view

import (
	"fmt"
	"sort"
	"strings"
)

func init() {
	RegisterTable("md", mdTable{})
	RegisterTable("csv", csvTable{})
	RegisterGraph("mermaid", mermaidGraph{})
	RegisterGraph("text", textGraph{})
	RegisterSeq("mermaid", mermaidSeq{})
	RegisterSeq("steps", stepsSeq{})

}

// Markdownの表。
type mdTable struct{}

func (mdTable) Fence() string { return "" }

func (mdTable) Render(t *Table) string {
	cell := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", "<br>")
	}
	var b strings.Builder
	row := func(cells []string) {
		b.WriteString("|")
		for _, c := range cells {
			b.WriteString(" " + cell(c) + " |")
		}
		b.WriteString("\n")
	}
	row(t.Columns)
	b.WriteString("|" + strings.Repeat("---|", len(t.Columns)) + "\n")
	for i, r := range t.Rows {
		if len(t.Links) == 0 {
			row(r)
			continue
		}
		// リンクとリンクの先は、セルの文字を整えたあとに足す。「|」の置き換えが、リンクの書き方を壊さないように。
		b.WriteString("|")
		for j, c := range r {
			c = cell(c)
			if id := t.Links[[2]int{i, j}]; id != "" && c != "" {
				c = "[" + strings.NewReplacer("[", "\\[", "]", "\\]").Replace(c) + "](" + id + ")"
			}
			b.WriteString(" " + c + " |")
		}
		b.WriteString("\n")
	}
	return b.String()
}

// CSVの表。表計算に貼るときに使う。
type csvTable struct{}

func (csvTable) Fence() string { return "csv" }

func (csvTable) Render(t *Table) string {
	cell := func(s string) string {
		if strings.ContainsAny(s, ",\"\n") {
			return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
		}
		return s
	}
	var b strings.Builder
	for _, r := range append([][]string{t.Columns}, t.Rows...) {
		cells := make([]string, len(r))
		for i, c := range r {
			cells[i] = cell(c)
		}
		b.WriteString(strings.Join(cells, ",") + "\n")
	}
	return b.String()
}

// ノードのIDを、形式の識別子に使える短い名前にする。
func aliases(g *Graph) map[string]string {
	out := map[string]string{}
	for i, n := range g.Nodes {
		out[n.ID] = fmt.Sprintf("n%d", i)
	}
	return out
}

// ノードを、グループごとにまとめる。グループの無いノードは""に入る。グループの順は、最初に現れた順。
func grouped(g *Graph) ([]string, map[string][]Node) {
	var order []string
	by := map[string][]Node{}
	for _, n := range g.Nodes {
		if _, ok := by[n.Group]; !ok {
			order = append(order, n.Group)
		}
		by[n.Group] = append(by[n.Group], n)
	}
	return order, by
}

// 行のラベルを返す。エッジのラベルに、行の名前を含めるのに使う。
func rowLabels(g *Graph) map[[2]string]string {
	out := map[[2]string]string{}
	for _, n := range g.Nodes {
		for _, r := range n.Rows {
			out[[2]string{n.ID, r.ID}] = r.Label
		}
	}
	return out
}

// エッジのラベルを、行の名前と合わせて返す。行を描けない形式で使う。
func edgeLabel(e Edge, rows map[[2]string]string) string {
	row := rows[[2]string{e.From, e.FromRow}]
	switch {
	case row == "":
		return e.Label
	case e.Label == "":
		return row
	}
	return row + "（" + e.Label + "）"
}

// Mermaidのフローチャート。ノードの中の行は描けないので、行の名前はエッジのラベルに書く。
type mermaidGraph struct{}

func (mermaidGraph) Fence() string { return "mermaid" }

func (mermaidGraph) Render(g *Graph) string {
	quote := func(s string) string { return strings.ReplaceAll(s, "\"", "#quot;") }
	id := aliases(g)
	var b strings.Builder
	b.WriteString("flowchart LR\n")
	node := func(indent string, n Node) {
		open, shut := "[\"", "\"]"
		switch n.Kind {
		case "initial", "anywhere":
			open, shut = "([\"", "\"])"
		case "external":
			open, shut = "[/\"", "\"/]"
		case "exit":
			open, shut = "((\"", "\"))"
		}
		fmt.Fprintf(&b, "%s%s%s%s%s\n", indent, id[n.ID], open, quote(n.Label), shut)
	}
	order, by := grouped(g)
	for i, group := range order {
		if group == "" {
			for _, n := range by[group] {
				node("  ", n)
			}
			continue
		}
		fmt.Fprintf(&b, "  subgraph g%d[\"%s\"]\n", i, quote(group))
		for _, n := range by[group] {
			node("    ", n)
		}
		b.WriteString("  end\n")
	}
	rows := rowLabels(g)
	for _, e := range g.Edges {
		arrow := "-->"
		if e.Kind == "dashed" {
			arrow = "-.->"
		}
		label := edgeLabel(e, rows)
		if label == "" {
			fmt.Fprintf(&b, "  %s %s %s\n", id[e.From], arrow, id[e.To])
			continue
		}
		fmt.Fprintf(&b, "  %s %s|\"%s\"| %s\n", id[e.From], arrow, quote(label), id[e.To])
	}
	return b.String()
}

// 文字だけの一覧。ノードごとに、出るエッジを並べる。図を描く道具が無くても読める。
type textGraph struct{}

func (textGraph) Fence() string { return "text" }

func (textGraph) Render(g *Graph) string {
	label := map[string]string{}
	for _, n := range g.Nodes {
		label[n.ID] = n.Label
	}
	out := map[string][]Edge{}
	in := map[string]int{}
	for _, e := range g.Edges {
		out[e.From] = append(out[e.From], e)
		in[e.To]++
	}
	target := func(e Edge) string {
		arrow := "→"
		if e.Kind == "dashed" {
			arrow = "⇢"
		}
		if e.Label == "" {
			return arrow + " " + label[e.To]
		}
		return arrow + " " + label[e.To] + ": " + e.Label
	}
	var b strings.Builder
	for _, n := range g.Nodes {
		mark := ""
		switch n.Kind {
		case "external":
			mark = "（外部イベント）"
		case "exit":
			mark = "（終了）"
		}
		if n.Group != "" {
			mark += "［" + n.Group + "］"
		}
		fmt.Fprintf(&b, "%s%s\n", n.Label, mark)
		for _, line := range n.Lines {
			fmt.Fprintf(&b, "  %s\n", line)
		}
		edges := out[n.ID]
		sort.SliceStable(edges, func(i, j int) bool { return label[edges[i].To] < label[edges[j].To] })
		// 行ごとに、その行から出るエッジを並べる。
		for _, r := range n.Rows {
			var parts []string
			for _, e := range edges {
				if e.FromRow == r.ID {
					parts = append(parts, strings.TrimPrefix(target(e), "→ "))
				}
			}
			if r.Note != "" {
				parts = append(parts, r.Note)
			}
			fmt.Fprintf(&b, "  ・%s → %s\n", r.Label, strings.Join(parts, "・"))
		}
		plain := 0
		for _, e := range edges {
			if e.FromRow == "" {
				fmt.Fprintf(&b, "  %s\n", target(e))
				plain++
			}
		}
		// 始まりのノードと、環境が起こすノードは、入るエッジが無くても、その値になる。
		enters := in[n.ID] > 0 || n.Kind != ""
		leaves := plain > 0 || len(n.Rows) > 0
		switch {
		case n.Kind == "exit":
		case !leaves && !enters:
			b.WriteString("  入る矢印も出る矢印も無い\n")
		case !leaves:
			b.WriteString("  出る矢印が無い\n")
		case !enters:
			b.WriteString("  入る矢印が無い\n")
		}
	}
	return b.String()
}

// グラフを、遷移表にする。遷移元、遷移が起きるとき、遷移先の表。
// 矢印を描かないので、ノードとエッジが多くても、交差や重なりが起きない。
// 出るエッジの無いノードと、入るエッジの無いノードは、備考に書く。
// 文書を作る側が、図と並べて表を載せるときにも使う。
func GraphTable(g *Graph) *Table {
	label := map[string]string{}
	for _, n := range g.Nodes {
		label[n.ID] = n.Label
	}
	out := map[string][]Edge{}
	in := map[string]int{}
	for _, e := range g.Edges {
		out[e.From] = append(out[e.From], e)
		in[e.To]++
	}
	target := func(e Edge) string {
		text := label[e.To]
		if e.Label != "" {
			text += "（" + e.Label + "）"
		}
		if e.Kind == "dashed" {
			text += "（別の種類の遷移）"
		}
		return text
	}
	t := &Table{Columns: []string{"遷移元", "遷移が起きるとき", "遷移先", "備考"}}
	for _, n := range g.Nodes {
		if n.Kind == "exit" {
			continue
		}
		name := n.Label
		switch n.Kind {
		case "external":
			name += "（外部イベント）"
		}
		if n.Group != "" {
			name += "［" + n.Group + "］"
		}
		// 入る矢印が無いことは、そのノードの最初の行の備考に書く。
		note := ""
		if in[n.ID] == 0 && n.Kind == "" {
			note = "入る矢印が無い"
		}
		add := func(cause, to string) {
			t.Rows = append(t.Rows, []string{name, cause, to, note})
			note = ""
		}
		for _, r := range n.Rows {
			var parts []string
			for _, e := range out[n.ID] {
				if e.FromRow == r.ID {
					parts = append(parts, target(e))
				}
			}
			if r.Note != "" {
				parts = append(parts, r.Note)
			}
			// 遷移先が2つ以上なら、セルの中で改行して並べる（2026-12-28）
			add(r.Label, strings.Join(parts, "\n"))
		}
		plain := 0
		for _, e := range out[n.ID] {
			if e.FromRow == "" {
				text := label[e.To]
				if e.Kind == "dashed" {
					text += "（別の種類の遷移）"
				}
				add(e.Label, text)
				plain++
			}
		}
		if len(n.Rows)+plain == 0 {
			if note == "" {
				note = "出る矢印が無い"
			} else {
				note = "入る矢印も出る矢印も無い"
			}
			add("", "")
		}
	}
	return t
}

// Mermaidのシーケンス図。
type mermaidSeq struct{}

func (mermaidSeq) Fence() string { return "mermaid" }

func (mermaidSeq) Render(s *Sequence) string {
	// 「;」は文の区切り、「#」は文字の番号の始まりとして読まれる。
	text := strings.NewReplacer(";", "；", "#", "＃", "\n", " ").Replace
	id := map[string]string{}
	var b strings.Builder
	b.WriteString("sequenceDiagram\n")
	for i, p := range s.Participants {
		id[p.Name] = fmt.Sprintf("p%d", i)
		kind := "participant"
		if p.Actor {
			kind = "actor"
		}
		fmt.Fprintf(&b, "  %s %s as %s\n", kind, id[p.Name], text(p.Name))
	}
	// 全部の参加者にかける注記の範囲
	span := "p0"
	if n := len(s.Participants); n > 1 {
		span = fmt.Sprintf("p0,p%d", n-1)
	}
	// 削除した段階は、続いているものをまとめて、薄い灰色の、半透明の背景で囲む。ラベルだけでは、図の中で見つけにくい。
	// 半透明にするのは、暗い画面でも、明るい画面でも、文字が読めるようにするため。
	// 囲むのは、削除だけ。追加は、ラベルだけにする。
	gone := false
	for _, st := range s.Steps {
		if del := st.Change == "削除"; del != gone {
			if gone = del; gone {
				b.WriteString("  rect rgba(128, 128, 128, 0.2)\n")
			} else {
				b.WriteString("  end\n")
			}
		}
		// 変わった段階は、文の先頭に「【追加】」「【削除】」と書く。矢印にも、注記の箱にも、同じ書き方で付く。
		if st.Change != "" {
			st.Label = "【" + st.Change + "】" + st.Label
		}
		switch st.Kind {
		case "note":
			// 画面遷移。それを見る利用者へ返る矢印にする。見る利用者が決まっていなければ、注記にする。
			if st.To == "" {
				fmt.Fprintf(&b, "  Note over %s: %s\n", id[st.From], text(st.Label))
			} else {
				fmt.Fprintf(&b, "  %s-->>%s: %s\n", id[st.From], id[st.To], text(st.Label))
			}
		case "cond":
			// 条件は、注記の箱にする。
			fmt.Fprintf(&b, "  Note over %s: %s\n", id[st.From], text(st.Label))
		case "pre":
			// 状態についての条件（事前条件）。注記の箱の形だけでは、操作のあとに起きたことと区別がつかなかったので、
			// テスト仕様書の列の名前と同じ「事前条件:」を書く（2026-12-28）
			fmt.Fprintf(&b, "  Note over %s: 事前条件: %s\n", id[st.From], text(st.Label))
		case "aside":
			// ほかの人の操作。全部の参加者にかける
			fmt.Fprintf(&b, "  Note over %s: %s\n", span, text(st.Label))
		case "self":
			// 自分で始める処理は、自分へ戻る矢印にする。
			fmt.Fprintf(&b, "  %s->>%s: %s\n", id[st.From], id[st.From], text(st.Label))
		case "show":
			// 表示は、それを見る利用者へ返る矢印にする。利用者へ返る矢印は表示だけなので、「表示:」とは書かない。
			// 見る利用者が決まっていなければ、注記にする。
			if st.To == "" {
				fmt.Fprintf(&b, "  Note over %s: 表示: %s\n", id[st.From], text(st.Label))
			} else {
				fmt.Fprintf(&b, "  %s-->>%s: %s\n", id[st.From], id[st.To], text(st.Label))
			}
		case "return":
			label := st.Label
			if st.Fail {
				// 変更のラベルは、「エラー:」より前に置く。
				label = strings.TrimPrefix(label, "【"+st.Change+"】")
				label = "エラー: " + label
				if st.Change != "" {
					label = "【" + st.Change + "】" + label
				}
			}
			fmt.Fprintf(&b, "  %s-->>%s: %s\n", id[st.From], id[st.To], text(label))
		case "send":
			fmt.Fprintf(&b, "  %s-)%s: %s\n", id[st.From], id[st.To], text(st.Label))
		default:
			fmt.Fprintf(&b, "  %s->>%s: %s\n", id[st.From], id[st.To], text(st.Label))
		}
	}
	if gone {
		b.WriteString("  end\n")
	}
	return b.String()
}

// 手順の一覧。シーケンス図と同じ中身を、図を描けないところで読む形にする。
// 呼び出しと結果を1行にまとめる。「相手で、すること。結果: …」と書く。
// 中心になる参加者の外で起きたことは、呼び出しの行の下に字下げする。
// 中心になる参加者は、最初に呼び出しを受ける参加者。その参加者がすることは、主語を省く。省いていることは、書かない。
type stepsSeq struct{}

func (stepsSeq) Fence() string { return "" }

func (stepsSeq) Render(s *Sequence) string {
	actor := map[string]bool{}
	for _, p := range s.Participants {
		actor[p.Name] = p.Actor
	}
	main := ""
	for _, st := range s.Steps {
		if st.Kind == "call" && actor[st.From] {
			main = st.To
			break
		}
	}
	if main == "" && len(s.Steps) > 0 {
		main = s.Steps[0].From
	}
	outcome := func(st Step) string {
		switch {
		case st.Fail:
			return "エラー「" + st.Label + "」"
		case st.Label == "":
			return "成功"
		}
		return "「" + st.Label + "」"
	}
	type line struct {
		text   string
		inner  []string
		change string // 変更点の文書での、この行の変更。"追加"か"削除"
	}
	var lines []line
	var open []Step // 結果を待っている呼び出し。外側から順
	inner := func(text string) {
		if n := len(lines); n > 0 {
			lines[n-1].inner = append(lines[n-1].inner, text)
		}
	}
	for _, st := range s.Steps {
		switch st.Kind {
		case "call":
			if actor[st.From] {
				lines = append(lines, line{text: st.From + "が" + st.Label, change: st.Change})
				continue
			}
			open = append(open, st)
			if len(open) == 1 {
				lines = append(lines, line{text: st.To + "で" + st.Label, change: st.Change})
			}
		case "return":
			if len(open) == 0 {
				lines = append(lines, line{text: st.To + "に" + outcome(st) + "を返す", change: st.Change})
				continue
			}
			call := open[len(open)-1]
			open = open[:len(open)-1]
			if len(open) == 0 {
				lines[len(lines)-1].text += "。結果: " + outcome(st)
				if st.Change != "" {
					lines[len(lines)-1].change = st.Change
				}
			} else {
				inner(call.From + "が" + call.To + "で" + call.Label + "。結果: " + outcome(st))
			}
		default:
			text := st.Label
			switch st.Kind {
			case "send":
				text = st.To + "で" + st.Label + "。応答を待たない"
			case "show":
				text = "表示: " + st.Label
			case "cond":
				text = "条件: " + st.Label
			case "pre":
				text = "事前条件: " + st.Label
			}
			if len(open) > 0 {
				inner(st.From + "の側: " + text)
			} else {
				lines = append(lines, line{text: text, change: st.Change})
			}
		}
	}
	var b strings.Builder
	for i, l := range lines {
		if l.change != "" {
			l.text = "【" + l.change + "】" + l.text
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, l.text)
		for _, in := range l.inner {
			fmt.Fprintf(&b, "   - %s\n", in)
		}
	}
	return b.String()
}
