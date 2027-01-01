package model

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// ソースコードのマーカーが参照できる項目1つ。
//
// Nameは、マーカーに書く名前。Hashは、その項目の内容から計算した値。
// 内容が変わって、マーカーのあるコードの見直しが要るときに、Hashが変わる。
type DriftItem struct {
	Name     string
	Hash     string
	Required bool // マーカーが1つも無ければ、実装が無いものとして報告する
	Path     string
	Line     int
	// 内容を、1文を1行にしたもの。変更の前と後で比べて、足された文と消えた文を出すのに使う。
	Lines []string
}

// 照合のために、furumospecを統合する。describeを取り除いてから、統合する。
//
// scenarioのハッシュは、経路で起きることを文にしたものから計算する。文は、describeがあればそれを使い、無ければ名前を使う。
// describeを取り除いておくと、説明を書き換えただけでは、ハッシュが変わらない。filesは書き換える。
func BuildForDrift(files []*syntax.File) *Model {
	for _, f := range files {
		f.Items = stripDescribes(f.Items)
	}
	m, _ := Build(files)
	return m
}

func stripDescribes(items []syntax.Item) []syntax.Item {
	out := items[:0:0]
	for _, it := range items {
		if _, ok := it.(*syntax.Describe); ok {
			continue
		}
		stripIn(reflect.ValueOf(it))
		out = append(out, it)
	}
	return out
}

// 構文木の中の、文の並びの全部から、describeを取り除く。
func stripIn(v reflect.Value) {
	switch v.Kind() {
	case reflect.Interface, reflect.Ptr:
		if !v.IsNil() {
			stripIn(v.Elem())
		}
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			stripIn(v.Field(i))
		}
	case reflect.Slice:
		if v.Type() == itemsType && v.CanSet() {
			v.Set(reflect.ValueOf(stripDescribes(v.Interface().([]syntax.Item))))
			return
		}
		for i := 0; i < v.Len(); i++ {
			stripIn(v.Index(i))
		}
	}
}

// マーカーが参照できる項目を、名前の順に返す。テスト対象外のsystemの項目は、含めない。
// BuildForDriftで統合したModelで呼び出す。
//
// ハッシュに含めるものは、docs/drift.mdの「ハッシュの対象」にある。
func (m *Model) DriftItems() []DriftItem {
	d := &drifter{m: m, items: map[string]*DriftItem{}}
	for _, name := range sortedKeys(m.Systems) {
		if sys := m.Systems[name]; m.inScope(name) {
			d.system(sys)
		}
	}
	d.data = m.scenarioTestData()
	for _, sq := range m.seqs {
		if d.touches(sq) {
			d.scenario(sq)
		}
	}
	out := make([]DriftItem, 0, len(d.items))
	for _, name := range sortedKeys(d.items) {
		it := d.items[name]
		it.Hash = digest(it.Hash)
		out = append(out, *it)
	}
	return out
}

type drifter struct {
	m     *Model
	items map[string]*DriftItem
	// scenario ごとのテストデータ（usecase.scenario の名前で引く）
	data map[string]*scenarioData
}

// 項目を足す。同じ名前の項目がすでにあれば、内容をつなぐ。1つのentryの中で、同じ呼び出し先を2回呼び出す場合にあたる。
func (d *drifter) add(name string, at syntax.Item, required bool, content string, lines []string) {
	if it := d.items[name]; it != nil {
		it.Hash += "\n" + content
		it.Lines = append(it.Lines, lines...)
		return
	}
	path, line := at.Pos()
	d.items[name] = &DriftItem{Name: name, Hash: content, Required: required, Path: path, Line: line, Lines: lines}
}

// 文を持つ項目を足す。
func (d *drifter) unit(name string, at syntax.Item, required bool, v any, sc scope) {
	d.add(name, at, required, d.text(v, sc), d.lines(v, sc))
}

func digest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])[:6]
}

func (d *drifter) system(sys *System) {
	base := scope{sys: sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
	for _, name := range sortedKeys(sys.Entries) {
		e := sys.Entries[name]
		full := sys.Name + "." + name
		d.unit(full, e, true, e, base)
		// 同じ結果を返す文が複数あっても、項目は1つ。内容は、種類と名前だけ。
		seen := map[string]bool{}
		d.m.collectReturns(e.Body, base, func(r *syntax.Return) {
			if !seen[r.Name] {
				seen[r.Name] = true
				// 結果の after（事後条件の値）は、その結果を返すコードが実装する
				after := d.m.afterValueLines([2]string{sys.Name, name}, r.Name)
				d.add(full+"."+r.Name, r, true, strings.Join(append([]string{returnKind(r.Fail) + " " + r.Name}, after...), "\n"), after)
			}
		})
		d.calls(full, e.Body, base)
	}
	for _, name := range sortedKeys(sys.Processes) {
		d.unit(sys.Name+"."+name, sys.Processes[name], true, sys.Processes[name], base)
		d.calls(sys.Name+"."+name, sys.Processes[name].Body, base, true)
	}
	// decisionは、コードでは判断の関数1つになる。中に手順は無いので、内容は、選ぶ結果の一覧だけ。
	// describeを書き換えても、コードは変わらないので、内容に含めない。
	for _, name := range sortedKeys(sys.Decisions) {
		var lines []string
		for _, it := range sys.Decisions[name].Items {
			if o, ok := it.(*syntax.Outcome); ok {
				lines = append(lines, returnKind(o.Fail)+" "+o.Name)
			}
		}
		// 結果ごとのテスト条件。境界の比べ方を変えると、判断の関数を見直す
		lines = append(lines, d.m.callValueLines([2]string{sys.Name, name}, true)...)
		d.add(sys.Name+"."+name, sys.Decisions[name], true, strings.Join(lines, "\n"), lines)
	}
	for _, name := range sortedKeys(sys.Triggers) {
		d.unit(sys.Name+"."+name, sys.Triggers[name], true, sys.Triggers[name], base)
		d.calls(sys.Name+"."+name, triggerBody(sys.Triggers[name]), base, true)
	}
	for _, sname := range sortedKeys(sys.Screens) {
		scr := sys.Screens[sname]
		sc := scope{sys: sys, screen: scr, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
		prefix := sys.Name + "." + sname + "."
		// screenの直下のshowと入力欄（input）は、その画面を描くコードが実装する。項目の名前は、screenそのもの。
		// 直下にshowか入力欄があるscreenだけが、項目になる。入力欄は、欄を足す、消す、欄の名前を変える、keep を足す、外す、
		// のどれでも、画面を描くコードを見直すので、ハッシュに入れる（2026-12-29）
		var lines []string
		for _, text := range screenShows(sys, sname) {
			lines = append(lines, fmt.Sprintf("show %q", text))
		}
		if scr.Def != nil {
			for _, it := range scr.Def.Items {
				if in, ok := it.(*syntax.Input); ok {
					lines = append(lines, inputLine(in))
				}
			}
		}
		if len(lines) > 0 {
			d.add(sys.Name+"."+sname, scr.Def, true, strings.Join(lines, "\n"), lines)
		}
		for _, name := range sortedKeys(scr.Triggers) {
			d.unit(prefix+name, scr.Triggers[name], true, scr.Triggers[name], sc)
			d.calls(prefix+name, triggerBody(scr.Triggers[name]), sc, true)
		}
		for _, name := range sortedKeys(scr.Processes) {
			d.unit(prefix+name, scr.Processes[name], true, scr.Processes[name], sc)
			d.calls(prefix+name, scr.Processes[name].Body, sc, true)
		}
		for _, name := range sortedKeys(scr.States) {
			for _, v := range scr.States[name].Values {
				d.unit(prefix+name+"."+v.Name, v, true, outerItems(v.Items), sc)
			}
		}
	}
}

// 入力欄の、driftの項目の行。データ項目と欄の名前と keep。
func inputLine(in *syntax.Input) string {
	line := fmt.Sprintf("input %s %q", strings.Join(in.Item, "."), in.Label)
	if in.Keep {
		line += " keep"
	}
	return line
}

// 画面のstateの値の項目の中身。値の中のstateは、名前と値の名前だけを残す（2026-12-28）。
// 中のstateの値の中身（show など）は、中の値の項目が持つ。外側の値にも入れると、中の値の show を変えたときに、
// 外側の値のマーカーも報告される。entry と中の呼び出しの「一番細かいものを報告する」に揃える。
// マーカーの置き方に依らず、furumospecだけで決まる（中の値は、マーカーがあってもなくても項目になる）。
func outerItems(items []syntax.Item) []syntax.Item {
	nested := false
	for _, it := range items {
		if _, ok := it.(*syntax.State); ok {
			nested = true
		}
	}
	if !nested {
		return items
	}
	out := make([]syntax.Item, len(items))
	for i, it := range items {
		st, ok := it.(*syntax.State)
		if !ok {
			out[i] = it
			continue
		}
		bare := &syntax.State{Node: st.Node, Name: st.Name}
		for _, v := range st.Values {
			bare.Values = append(bare.Values, &syntax.Value{Node: v.Node, Name: v.Name})
		}
		out[i] = bare
	}
	return out
}

// トリガー（onかdo）の本体。
func triggerBody(t syntax.Item) []syntax.Item {
	switch t := t.(type) {
	case *syntax.On:
		return t.Body
	case *syntax.Do:
		return t.Body
	}
	return nil
}

// entry、トリガー、processの中の、ほかのsystemの呼び出しを、項目にする。マーカーは任意。
// remoteなら、ほかのsystemの呼び出しだけを項目にする。画面の側は、こちら。processの呼び出しは、process自身の項目がある。
func (d *drifter) calls(entry string, items []syntax.Item, sc scope, remote ...bool) {
	only := len(remote) > 0 && remote[0]
	for _, it := range items {
		switch it := it.(type) {
		case *syntax.Call:
			if !it.Self && !it.Inline && (!only || len(it.Target) == 2) {
				d.unit(entry+" > "+strings.Join(it.Target, "."), it, false, it, sc)
				// 呼び出しの結果に付けたテスト条件。呼び出しのマーカーと、呼び出しを含む項目の両方に入れる。
				// 行は「call 呼び出し先(引数) > 」で始める。呼び出しにマーカーがあれば、-before の説明は、そちらに出る
				if len(it.Target) == 2 {
					if vls := d.m.callValueLines([2]string{it.Target[0], it.Target[1]}, false); len(vls) > 0 {
						head := "call " + strings.Join(it.Target, ".") + "(" + strings.Join(it.Args, ", ") + ") > "
						var lines []string
						for _, l := range vls {
							lines = append(lines, head+l)
						}
						text := strings.Join(lines, "\n")
						d.add(entry+" > "+strings.Join(it.Target, "."), it, false, text, lines)
						d.add(entry, it, true, text, lines)
					}
				}
			}
			d.calls(entry, it.Body, sc, only)
		case *syntax.When:
			d.calls(entry, it.Body, sc, only)
		case *syntax.Tx:
			d.calls(entry, it.Body, sc, only)
		case *syntax.PolicyUse:
			if p := d.m.policy(it.Name, sc); p != nil {
				d.calls(entry, p.Items, sc, only)
			}
		}
	}
}

// scenarioに、テストのマーカーを求めるかどうかを返す。
// 範囲を絞らないときは、全部に求める。絞ったときは、その範囲のテスト仕様書にテストケースが1件以上あるものだけに求める。
// テスト仕様書に載らないscenarioは、その範囲では、書くテストが無い。決め方は、テスト仕様書を作る処理と同じものを使う。
//
// e2eの指定は、照合に効かない。ハッシュにも入れない（2026-12-24）。ハッシュは範囲に依らないので、
// E2Eテストのコードも、アプリのテストのコードも、同じマーカーで照合できる。
func (d *drifter) touches(sq sequence) bool {
	if d.m.scope == nil {
		return true
	}
	return len(d.m.testRows([]sequence{sq})) > 0
}

// scenarioを、項目にする。内容は、caseで選んだ経路で起きることの全部。経路の外の文が変わっても、変わらない。
// manualと書いたscenarioは、テストを手で実施する。テストコードが無いので、マーカーを求めない。
func (d *drifter) scenario(sq sequence) {
	// 画面のstateのキーは、名前が重なるものだけ、画面の名前で区別している（screenStateKeys）。
	// ハッシュには、stateの名前で入れる。区別の付け方を変えただけで、ハッシュが変わらないようにする。
	plain := map[string]string{}
	for st, key := range d.m.screenStateKeys() {
		plain[key] = st.Name
	}
	var paths []string
	rens := make([]func(string) string, len(sq.all))
	for i, p := range sq.all {
		rens[i] = d.m.freshNames(p)
	}
	for pi, p := range sq.all {
		ren := rens[pi]
		var b strings.Builder
		for _, ev := range p.trace {
			if ev.kind == "siblings" || ev.kind == "member" {
				continue // テスト仕様書で埋める位置と、経路の分岐のための記録。furumospecの文ではない
			}
			key := ev.key
			if name, ok := plain[key]; ok {
				key = name
			}
			// commandのoperationの呼び出しは、テスト仕様書の事後条件に「…を呼び出してある」と載る。テストが検証するものが
			// 変わるので、commandかどうかもハッシュに入れる。commandでない呼び出しの行は、前と同じ形のまま。
			// entryの呼び出しは、範囲によって載り方が変わるので入れない（ハッシュは範囲に依らない）。entryのmoveの有無は、
			// entryの項目のハッシュが変わる
			cmd := ""
			if ev.kind == "call" && d.m.commandOperation(ev) {
				cmd = "|command"
			}
			label := ev.label
			if ev.kind == "given" && ev.gstate != nil {
				label = narrowedGiven(ev, p)
			}
			fmt.Fprintf(&b, "%s|%s|%s|%s|%v|%s|%v%s\n", ev.kind, ev.from, ev.to, unordered(renamed(ren, label)), ev.fail, renamed(ren, key), ev.inner, cmd)
		}
		paths = append(paths, b.String())
	}
	sort.Strings(paths)
	steps := d.stepLines(sq)
	content := strings.Join(paths, "\n--\n")
	if len(steps) > 0 {
		// 手順は、並びに意味がある。行の順のまま、内容に入れる。
		content = strings.Join(steps, "\n") + "\n==\n" + content
	}
	lines := append(steps, traceLines(sq.all, rens)...)
	// テストデータの行。テストを書く人が値を写す元なので、値が変われば、テストのマーカーを報告する
	if data := d.data[sq.usecase.Name+"."+sq.scen.Name]; data != nil {
		content += "\n==\n" + strings.Join(data.content, "\n")
		lines = append(lines, data.lines...)
	}
	d.add(sq.usecase.Name+"."+sq.scen.Name, sq.scen, !sq.scen.Manual, content, lines)
}

// scenarioの手順のうち、ユースケースのトリガーより前の行を、1つを1行にして返す。
// テスト仕様書の1つのテストケースには、トリガーより前の操作と、そのあとに見えるものも載る。テストは、それも検証する。
// 載るものが変われば、そのscenarioのハッシュが変わるように、内容に入れる。
// 操作は名前で書く。BuildForDriftがdescribeを取り除いているので、説明を書き換えただけでは変わらない。
func (d *drifter) stepLines(sq sequence) []string {
	var out []string
	prior := func(kind string) {
		for _, pr := range sq.scen.Priors {
			// e2e のブロックの中のsetupは、E2Eテストの仕様書にだけ効く。ハッシュには入れない（2026-12-24）。
			if pr.Kind != kind || pr.InE2E || !d.m.performs(sq, pr) {
				continue
			}
			line := kind + " " + priorName(pr)
			switch {
			case pr.Other:
				line += " by other " + pr.By
			case pr.By != "":
				line += " by " + pr.By
			}
			out = append(out, "step: "+line)
		}
	}
	prior("setup")
	if lines, _, ok := d.m.priorSteps(sq); ok && d.m.inScope(sq.system) {
		for _, l := range lines {
			if l.Note {
				out = append(out, "step: condition: "+l.Text)
				continue
			}
			out = append(out, "step: "+l.Text)
			for _, text := range l.Shows {
				out = append(out, "step: "+l.Text+" > shows: "+text)
			}
		}
	}
	prior("meanwhile")
	// ユースケースのトリガーのgo backが戻る先は、手順の重なりで決まる。テスト仕様書の期待結果に、画面の名前で載る。
	if d.m.inScope(sq.system) {
		back := d.m.backLabel(sq)
		for _, ev := range sq.path.trace {
			if text := back(ev.kind, ev.label); ev.label == backUnknown && text != backUnknown {
				out = append(out, "goes back: "+text)
				break
			}
		}
	}
	return out
}

// 経路で起きたことの文を、句の並びに依らない形にする。
// 文は、「|」で並べた値の説明を、書いた順につないで作ってある。値の並べ方には意味が無いので、句を並べ直してから比べる。
func unordered(label string) string {
	parts := strings.FieldsFunc(label, func(r rune) bool { return strings.ContainsRune("。、|「」 ", r) })
	sort.Strings(parts)
	return strings.Join(parts, "\x00")
}

// 構文木を、振る舞いに関わる内容だけの文字列にする。
//
// 含めないもの。行の位置、アノテーション、describe、givenとcreateの説明、neverとexternalの理由、invariant、値の中に書いたscreen、transient、モデルが足す存在の確認。
// 存在の確認は、書く側が entity に external を足すと増える。entry の処理は変わらないので、ハッシュに入れない。
// 並べ方に意味の無いものは、並べ直す。同じ分岐のwhen、「|」で並べた値。
// policyは、使っている場所に内容を展開する。呼び出しには、呼び出し先が返しうるものの一覧を足す。
func (d *drifter) text(v any, sc scope) string {
	var b strings.Builder
	d.write(&b, reflect.ValueOf(v), sc, map[string]bool{})
	return b.String()
}

var itemsType = reflect.TypeOf([]syntax.Item(nil))

func (d *drifter) write(b *strings.Builder, v reflect.Value, sc scope, expanding map[string]bool) {
	switch v.Kind() {
	case reflect.Interface, reflect.Ptr:
		if v.IsNil() {
			b.WriteString("nil")
			return
		}
		if v.Kind() == reflect.Ptr {
			switch it := v.Interface().(type) {
			case *syntax.PolicyUse:
				// policyの内容を変えると、使っている場所の全部で、ハッシュが変わる。
				p := d.m.policy(it.Name, sc)
				if p == nil || expanding[it.Name] {
					fmt.Fprintf(b, "policy %q", it.Name)
					return
				}
				expanding[it.Name] = true
				d.write(b, reflect.ValueOf(p.Items), sc, expanding)
				delete(expanding, it.Name)
				return
			case *syntax.Call:
				// 呼び出し先は、返しうるものの一覧までを含める。呼び出し先の内容が変わっても、返すものが同じなら、呼び出し元のコードは変わらない。
				if !it.Self && !it.Inline {
					exp := d.m.expected(it, sc)
					b.WriteString("returns[")
					for _, name := range sortedKeys(exp) {
						fmt.Fprintf(b, "%s %q,", exp[name].kind, name)
						if d.m.maybeApplied(it.Target, name) {
							b.WriteString("maybe applied,")
						}
					}
					b.WriteString("]")
				}
			}
		}
		d.write(b, v.Elem(), sc, expanding)
	case reflect.Struct:
		t := v.Type()
		b.WriteString(t.Name())
		b.WriteString("{")
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			if f.Name == "Node" {
				continue
			}
			// 説明の文字列は処理を変えないので、入れない。画面に出る show と input の欄の名前は入れる
			if (t.Name() == "Given" || t.Name() == "Create") && f.Name == "Text" || (t.Name() == "Never" || t.Name() == "External") && f.Name == "Reason" {
				continue
			}
			// あとから足した欄（go の遷移の種類、case の cancel と by）。書いていなければ、ハッシュを変えない。
			// leave to の外側のstateと、move の遷移元の条件（2026-12-28）も同じ。
			if (t.Name() == "Go" && f.Name == "Mode" || t.Name() == "Case" && (f.Name == "Cancel" || f.Name == "By") ||
				t.Name() == "LeaveTo" && f.Name == "State" || t.Name() == "Move" && f.Name == "FromConds" || t.Name() == "Given" && f.Name == "Set" || t.Name() == "Init" && (f.Name == "Inner" || f.Name == "Str" || f.Name == "Operand") ||
				t.Name() == "Given" && (f.Name == "Mult" || f.Name == "Where") ||
				t.Name() == "Create" && (f.Name == "Mult" || f.Name == "From") || t.Name() == "Reference" && (f.Name == "Subsets" || f.Name == "External")) && v.Field(i).IsZero() {
				continue
			}
			// model が作ったかを表す欄（create が作った given、隠れた state に置き換えた create と delete）は、furumospec の文ではない
			if f.Tag.Get("json") == "-" {
				continue
			}
			// entryとoperationのcommandとquery（2026-12-24に足した）は、そのentryのコードを変えない。入れると、語を書き足した
			// だけで、全部のentryのマーカーが古くなる。語で経路が変わる（処理をしたあとで応答が無い経路が分かれる）ときは、
			// それを通るscenarioのハッシュが変わる。
			if (t.Name() == "Entry" || t.Name() == "Operation") && f.Name == "Effect" {
				continue
			}
			b.WriteString(f.Name)
			b.WriteString(":")
			fv := v.Field(i)
			unordered := t.Name() == "Atom" && f.Name == "Values" || t.Name() == "Move" && f.Name == "From" || t.Name() == "State" && f.Name == "Values"
			if unordered {
				parts := make([]string, fv.Len())
				for j := range parts {
					var pb strings.Builder
					d.write(&pb, fv.Index(j), sc, expanding)
					parts[j] = pb.String()
				}
				sort.Strings(parts)
				b.WriteString("{" + strings.Join(parts, ",") + "}")
			} else {
				d.write(b, fv, sc, expanding)
			}
			b.WriteString(";")
		}
		b.WriteString("}")
	case reflect.Slice:
		if v.Type() == itemsType {
			d.writeItems(b, v.Interface().([]syntax.Item), sc, expanding)
			return
		}
		b.WriteString("[")
		for i := 0; i < v.Len(); i++ {
			d.write(b, v.Index(i), sc, expanding)
			b.WriteString(",")
		}
		b.WriteString("]")
	case reflect.String:
		fmt.Fprintf(b, "%q", v.String())
	default:
		fmt.Fprint(b, v.Interface())
	}
}

// ブロックの中の文を書く。続けて並んだwhenは、同じ分岐なので、並べ直す。
func (d *drifter) writeItems(b *strings.Builder, items []syntax.Item, sc scope, expanding map[string]bool) {
	var whens []string
	flush := func() {
		sort.Strings(whens)
		for _, w := range whens {
			b.WriteString(w)
			b.WriteString(",")
		}
		whens = nil
	}
	b.WriteString("[")
	for _, it := range items {
		switch it.(type) {
		case *syntax.Annotation, *syntax.Describe, *syntax.Invariant, *syntax.Screen, *syntax.Transient, *syntax.Exists:
			continue
		}
		var ib strings.Builder
		d.write(&ib, reflect.ValueOf(it), sc, expanding)
		if _, ok := it.(*syntax.When); ok {
			whens = append(whens, ib.String())
			continue
		}
		flush()
		b.WriteString(ib.String())
		b.WriteString(",")
	}
	flush()
	b.WriteString("]")
}
