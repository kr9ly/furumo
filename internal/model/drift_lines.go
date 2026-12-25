package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 項目の内容を、1文を1行にして返す。furumospecの書式に近い形で書く。
//
// 変更の前と後で行を比べて、足された文と消えた文を出すのに使う。ハッシュの計算には使わない。
// 入れ子の中の文は、外側の文を「 > 」でつないで前に付ける。どの分岐の中の文かが、1行で分かる。
// 含めないものと、並べ直すものは、ハッシュの計算と同じ。
func (d *drifter) lines(v any, sc scope) []string {
	p := &printer{d: d, sc: sc, expanding: map[string]bool{}}
	switch v := v.(type) {
	case *syntax.Entry:
		p.emit(nil, "by "+v.By)
		if v.Idempotent {
			p.emit(nil, "idempotent")
		}
		p.params(v.Params)
		p.items(nil, v.Body)
	case *syntax.Process:
		p.params(v.Params)
		p.items(nil, v.Body)
	case *syntax.On:
		p.emit(nil, "by "+v.By)
		p.items(nil, v.Body)
	case *syntax.Do:
		p.emit(nil, "while "+exprText(v.While))
		p.items(nil, v.Body)
	case *syntax.Call:
		p.items(nil, []syntax.Item{v})
	case []syntax.Item:
		p.items(nil, v)
	}
	return p.out
}

type printer struct {
	d         *drifter
	sc        scope
	out       []string
	expanding map[string]bool
}

func (p *printer) emit(ctx []string, text string) {
	p.out = append(p.out, strings.Join(append(ctx[:len(ctx):len(ctx)], text), " > "))
}

func (p *printer) params(params []syntax.Param) {
	for _, pr := range params {
		p.emit(nil, "argument "+pr.Name+": "+strings.Join(pr.Type, "."))
	}
}

func (p *printer) items(ctx []string, items []syntax.Item) {
	for _, it := range items {
		p.item(ctx, it)
	}
}

func (p *printer) item(ctx []string, it syntax.Item) {
	inner := func(head string) []string { return append(ctx[:len(ctx):len(ctx)], head) }
	switch it := it.(type) {
	case *syntax.Annotation, *syntax.Describe, *syntax.Invariant, *syntax.Screen:
	case *syntax.Given:
		p.emit(ctx, fmt.Sprintf("given %s: %s %q", it.Name, strings.Join(it.Type, "."), it.Text))
	case *syntax.When:
		head := "when " + exprText(it.Cond)
		if it.Outcome == "cancel" {
			head = "when cancel"
		} else if it.Outcome != "" {
			head = "when " + it.Outcome + " " + it.Name
		}
		if len(statements(it.Body)) == 0 {
			p.emit(ctx, head+" { }")
		}
		p.items(inner(head), it.Body)
	case *syntax.Move:
		text := "move "
		if it.All {
			text += "all "
		}
		text += strings.Join(it.Target, ".") + ": " + strings.Join(sorted(it.From), " | ") + " to " + it.To
		for _, in := range it.Inits {
			text += " { " + in.Name + " = " + in.Value + " }"
		}
		p.emit(ctx, text)
	case *syntax.Call:
		head := "call "
		if it.Self {
			head += "self "
		}
		head += strings.Join(it.Target, ".") + "(" + strings.Join(it.Args, ", ") + ")"
		p.emit(ctx, head)
		if !it.Self && !it.Inline {
			exp := p.d.m.expected(it, p.sc)
			for _, name := range sortedKeys(exp) {
				p.emit(inner(head), "callee may return: "+exp[name].kind+" "+name)
			}
		}
		p.items(inner(head), it.Body)
	case *syntax.Send:
		p.emit(ctx, "send "+strings.Join(it.Target, ".")+"("+strings.Join(it.Args, ", ")+")")
	case *syntax.Cancel:
		if it.All {
			p.emit(ctx, "cancel all")
		} else {
			p.emit(ctx, "cancel "+it.Name)
		}
	case *syntax.Return:
		p.emit(ctx, returnKind(it.Fail)+" "+it.Name)
	case *syntax.Tx:
		p.items(inner("tx"), it.Body)
	case *syntax.Show:
		p.emit(ctx, fmt.Sprintf("show %q", it.Text))
	case *syntax.Go:
		text := "go " + it.To
		switch {
		case it.To == "back" && it.Screen != "":
			text = "go back " + it.Screen
		case it.To == "screen" && it.Mode != "":
			text = "go " + it.Mode + " " + it.Screen
		case it.To == "screen":
			text = "go " + it.Screen
		}
		if len(it.Args) > 0 {
			text += "(" + strings.Join(it.Args, ", ") + ")"
		}
		p.emit(ctx, text)
	case *syntax.Ignore:
		p.emit(ctx, "ignore")
	case *syntax.Never:
		p.emit(ctx, fmt.Sprintf("never %q", it.Reason))
	case *syntax.External:
		p.emit(ctx, fmt.Sprintf("external %q", it.Reason))
	case *syntax.PolicyUse:
		def := p.d.m.policy(it.Name, p.sc)
		if def == nil || p.expanding[it.Name] {
			p.emit(ctx, "policy "+it.Name)
			return
		}
		p.expanding[it.Name] = true
		p.items(ctx, def.Items)
		delete(p.expanding, it.Name)
	case *syntax.State:
		for _, v := range it.Values {
			head := "state " + it.Name + " is " + v.Name
			p.emit(ctx, head)
			p.items(inner(head), v.Items)
		}
	default:
		// ここに書いていない種類の文は、ハッシュの計算と同じ形で書く。行としては読みにくいが、変わったことは出る。
		p.emit(ctx, p.d.text(it, p.sc))
	}
}

func sorted(in []string) []string {
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}

// 条件を、furumospecの書式で書く。「|」で並べた値は、並べ直す。
func exprText(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Atom:
		text := ""
		if e.Quant != "" {
			text = e.Quant + " "
		}
		text += strings.Join(e.Path, ".") + " " + e.Kind + " "
		if e.Not {
			text += "not "
		}
		return text + strings.Join(sorted(e.Values), " | ")
	case *syntax.Binary:
		return exprText(e.Left) + " " + e.Kind + " " + exprText(e.Right)
	}
	return ""
}

// scenarioの経路で起きることを、1つを1行にして返す。
func traceLines(paths []keptPath) []string {
	verbs := map[string]string{"call": "calls", "return": "returns", "send": "sends", "show": "shows", "move": "state changes", "given": "condition", "cond": "branches on condition", "self": "starts on its own", "note": "condition when it starts"}
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		for _, ev := range p.trace {
			verb := verbs[ev.kind]
			if verb == "" {
				verb = ev.kind
			}
			if ev.kind == "return" && ev.fail {
				verb = "fail returns"
			}
			if ev.kind == "decision" {
				// 自分のsystemの中の判断の結果。どの判断かを名前で書く。
				if line := "decides: " + ev.from + ": " + ev.callee + " is " + ev.label; !seen[line] {
					seen[line] = true
					out = append(out, line)
				}
				continue
			}
			line := verb + ": "
			switch {
			case ev.from != "" && ev.to != "":
				line += ev.from + " → " + ev.to + ": "
			case ev.from != "" || ev.to != "":
				line += ev.from + ev.to + ": "
			}
			line += strings.Join(strings.FieldsFunc(ev.label, func(r rune) bool { return r == '\n' }), " ")
			if !seen[line] {
				seen[line] = true
				out = append(out, line)
			}
		}
	}
	return out
}

// 変更の前と後の行を比べて、足された行と消えた行を返す。同じ行が複数あるときは、数の差だけを返す。
func DiffLines(before, after []string) (added, removed []string) {
	count := map[string]int{}
	for _, l := range before {
		count[l]++
	}
	for _, l := range after {
		if count[l] > 0 {
			count[l]--
		} else {
			added = append(added, l)
		}
	}
	for _, l := range before {
		if count[l] > 0 {
			count[l]--
			removed = append(removed, l)
		}
	}
	return added, removed
}
