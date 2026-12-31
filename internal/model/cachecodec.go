package model

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	"github.com/kr9ly/furumo/internal/syntax"
)

// sliceResult を、保存する形にする。宣言と文の参照は、「ファイル:行:種類:同じ行の中の順番」にする。
// ファイルの中の通し番号にしないのは、鍵に入れない unit の本体が変わっても、番号がずれないようにするため。

type refTable struct {
	names map[any]string
	items map[string]any
}

type positioned interface{ Pos() (string, int) }

func (m *Model) refTable() *refTable {
	t := &refTable{names: map[any]string{}, items: map[string]any{}}
	count := map[string]int{}
	add := func(x any, path string, line int, kind string) {
		if _, ok := t.names[x]; ok {
			return
		}
		at := path + ":" + strconv.Itoa(line) + ":" + kind
		name := at + ":" + strconv.Itoa(count[at])
		count[at]++
		t.names[x], t.items[name] = name, x
	}
	seen := map[any]bool{}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Ptr:
			if v.IsNil() || seen[v.Interface()] {
				return
			}
			seen[v.Interface()] = true
			if p, ok := v.Interface().(positioned); ok {
				path, line := p.Pos()
				add(v.Interface(), path, line, v.Elem().Type().Name())
			}
			walk(v.Elem())
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i))
				}
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	for _, f := range m.files {
		walk(reflect.ValueOf(f))
	}
	// 構文木に無いもの。順番が実行ごとに同じになるように、名前の順に足す
	for _, st := range m.states {
		path, line := st.Pos()
		add(st, path, line, "State")
	}
	// 関連端と、一覧の件があるかの state は、構文木に無い。名前は、持ち主と名前で作る（順番の番号にしない）
	named := func(x any, name string) {
		if _, ok := t.names[x]; ok {
			return
		}
		t.names[x], t.items[name] = name, x
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entities) {
			e := sys.Entities[ename]
			for _, rname := range sortedKeys(m.refs[e]) {
				r := m.refs[e][rname]
				named(r.canon, "canon:"+sname+"."+ename+"."+rname)
				named(r.slot, "slot:"+sname+"."+ename+"."+rname)
			}
		}
	}
	for many, st := range m.manyExist {
		named(st, "manyExist:"+t.names[many])
	}
	// 条件で選ぶ given に含まれるかの state と、そのほかの構文木に無い state は、スライスの中の順で足す
	for _, sl := range m.slices() {
		for _, st := range sl.ordered {
			path, line := st.Pos()
			add(st, path, line, "State:"+st.Name)
		}
	}
	for _, r := range m.subsetRefs {
		path, line := r.decl.Pos()
		add(r.subsetInv, path, line, "SubsetInvariant")
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			t.names[scr] = "screen:" + sname + "." + name
			t.items[t.names[scr]] = scr
		}
	}
	for _, u := range m.units {
		t.names[u] = "unit:" + u.label
		t.items[t.names[u]] = u
	}
	return t
}

// 参照できないものがあれば、保存しない（作り直す）。
type codec struct {
	t    *refTable
	fail string
}

func (c *codec) ref(x any) string {
	if x == nil || reflect.ValueOf(x).IsNil() {
		return ""
	}
	s, ok := c.t.names[x]
	if !ok {
		c.fail = fmt.Sprintf("no reference for %T", x)
	}
	return s
}

func at[T any](c *codec, name string) T {
	var zero T
	if name == "" {
		return zero
	}
	x, ok := c.t.items[name].(T)
	if !ok {
		c.fail = "unknown reference " + name
		return zero
	}
	return x
}

type savedResult struct {
	Partial, Bounded bool
	Limit            int
	Reached          map[string]int
	Terminal         int
	TerminalAt       []string
	TerminalTrail    []string
	Broken           map[string]savedBroken
	Dangling         map[string]map[string]savedExample
	Idem             map[string]savedExample
	Nevers           map[string]savedNever
	Bads             map[string]map[string]savedBad
	StartBad         map[string]map[string]string
	Readers          []string
	Known, Stopped   map[string][]string
	Missing          map[string]savedSite
	LeftVals         []string
	HidVals          []string
	Transients       []savedTransient
	NestUnchecked    bool
	Nest             map[string]savedNest
	Cuts             map[string]savedCut
}

type savedExample struct {
	Text  string
	Trail []string
}
type savedBroken struct {
	Labels []string
	First  string
	Trail  []string
}
type savedNever struct {
	Label, Text string
	Trail       []string
}
type savedBad struct {
	By    string
	Trail []string
}
type savedSite struct{ Go, Screen, By string }
type savedTransient struct {
	Value, State, Text string
	Trail              []string
}
type savedNest struct {
	Seen []int
	Left []string
}
type savedCut struct {
	Calls   bool
	Records map[string]int
}

// true だけを持つ map の、名前の順の一覧。
func refSet[K comparable](c *codec, m map[K]bool) []string {
	var out []string
	for k, v := range m {
		if v {
			out = append(out, c.ref(k))
		}
	}
	slices.Sort(out)
	return out
}

func setOf[K comparable](c *codec, names []string) map[K]bool {
	out := map[K]bool{}
	for _, n := range names {
		out[at[K](c, n)] = true
	}
	return out
}

func (c *codec) callNames(m map[*syntax.Call]map[string]bool) map[string][]string {
	if m == nil {
		return nil
	}
	out := map[string][]string{}
	for k, v := range m {
		out[c.ref(k)] = slices.Sorted(maps.Keys(v))
	}
	return out
}

func (c *codec) callSets(m map[string][]string) map[*syntax.Call]map[string]bool {
	if m == nil {
		return nil
	}
	out := map[*syntax.Call]map[string]bool{}
	for k, v := range m {
		set := map[string]bool{}
		for _, n := range v {
			set[n] = true
		}
		out[at[*syntax.Call](c, k)] = set
	}
	return out
}

func (m *Model) encodeResult(t *refTable, r *sliceResult) ([]byte, bool) {
	c := &codec{t: t}
	s := savedResult{Partial: r.partial, Bounded: r.bounded, Limit: r.limit, Terminal: r.terminal, TerminalAt: r.terminalAt, TerminalTrail: r.terminalTrail,
		Reached: map[string]int{}, Broken: map[string]savedBroken{}, Dangling: map[string]map[string]savedExample{}, Idem: map[string]savedExample{},
		Nevers: map[string]savedNever{}, Bads: map[string]map[string]savedBad{}, StartBad: map[string]map[string]string{}, Missing: map[string]savedSite{},
		Readers: refSet(c, r.readers), LeftVals: refSet(c, r.leftVals), HidVals: refSet(c, r.hidVals), Known: c.callNames(r.known), Stopped: c.callNames(r.stopped),
		NestUnchecked: r.nestUnchecked, Nest: map[string]savedNest{}, Cuts: map[string]savedCut{}}
	for st, v := range r.reached {
		s.Reached[c.ref(st)] = v
	}
	for k, v := range r.broken {
		s.Broken[c.ref(k)] = savedBroken{v.labels, v.first, v.trail}
	}
	for k, msgs := range r.dangling {
		x := map[string]savedExample{}
		for msg, v := range msgs {
			x[msg] = savedExample{v.text, v.trail}
		}
		s.Dangling[c.ref(k)] = x
	}
	for k, v := range r.idem {
		s.Idem[c.ref(k)] = savedExample{v.text, v.trail}
	}
	for k, v := range r.nevers {
		s.Nevers[c.ref(k)] = savedNever{v.label, v.text, v.trail}
	}
	for k, msgs := range r.bads {
		x := map[string]savedBad{}
		for msg, v := range msgs {
			x[msg] = savedBad{v.by, v.trail}
		}
		s.Bads[c.ref(k)] = x
	}
	for k, v := range r.startBad {
		s.StartBad[c.ref(k)] = v
	}
	for v, site := range r.missing {
		s.Missing[c.ref(v)] = savedSite{c.ref(site.gs), c.ref(site.screen), site.by}
	}
	for _, x := range r.transients {
		s.Transients = append(s.Transients, savedTransient{c.ref(x.value), c.ref(x.state), x.text, x.trail})
	}
	for st, n := range r.nest {
		s.Nest[c.ref(st)] = savedNest{slices.Sorted(maps.Keys(n.seen)), slices.Sorted(maps.Keys(n.left))}
	}
	for sys, x := range r.cuts {
		saved := savedCut{Calls: x.calls, Records: map[string]int{}}
		for e, n := range x.records {
			saved.Records[c.ref(e)] = n
		}
		s.Cuts[sys] = saved
	}
	data, err := json.Marshal(s)
	return data, err == nil && c.fail == ""
}

func (m *Model) decodeResult(t *refTable, data []byte) (*sliceResult, bool) {
	c := &codec{t: t}
	var s savedResult
	if json.Unmarshal(data, &s) != nil {
		return nil, false
	}
	r := &sliceResult{partial: s.Partial, bounded: s.Bounded, limit: s.Limit, terminal: s.Terminal, terminalAt: s.TerminalAt, terminalTrail: s.TerminalTrail,
		reached: map[*syntax.State]int{}, broken: map[*syntax.Invariant]brokenResult{}, dangling: map[syntax.Item]map[string]exampleResult{},
		idem: map[*syntax.Entry]exampleResult{}, nevers: map[*syntax.When]neverResult{}, bads: map[syntax.Item]map[string]badResult{},
		startBad: map[syntax.Item]map[string]string{}, missing: map[*syntax.Value]leaveSite{},
		readers: setOf[*unit](c, s.Readers), leftVals: setOf[*syntax.Value](c, s.LeftVals), hidVals: setOf[*syntax.Value](c, s.HidVals),
		known: c.callSets(s.Known), stopped: c.callSets(s.Stopped), nestUnchecked: s.NestUnchecked, nest: map[*syntax.State]nestResult{}, cuts: map[string]*cut{}}
	for k, v := range s.Reached {
		r.reached[at[*syntax.State](c, k)] = v
	}
	for k, v := range s.Broken {
		r.broken[at[*syntax.Invariant](c, k)] = brokenResult{v.Labels, v.First, v.Trail}
	}
	for k, msgs := range s.Dangling {
		x := map[string]exampleResult{}
		for msg, v := range msgs {
			x[msg] = exampleResult{v.Text, v.Trail}
		}
		r.dangling[at[syntax.Item](c, k)] = x
	}
	for k, v := range s.Idem {
		r.idem[at[*syntax.Entry](c, k)] = exampleResult{v.Text, v.Trail}
	}
	for k, v := range s.Nevers {
		r.nevers[at[*syntax.When](c, k)] = neverResult{v.Label, v.Text, v.Trail}
	}
	for k, msgs := range s.Bads {
		x := map[string]badResult{}
		for msg, v := range msgs {
			x[msg] = badResult{v.By, v.Trail}
		}
		r.bads[at[syntax.Item](c, k)] = x
	}
	for k, v := range s.StartBad {
		r.startBad[at[syntax.Item](c, k)] = v
	}
	for k, v := range s.Missing {
		r.missing[at[*syntax.Value](c, k)] = leaveSite{gs: at[*syntax.Go](c, v.Go), screen: at[*Screen](c, v.Screen), by: v.By}
	}
	for _, x := range s.Transients {
		r.transients = append(r.transients, transientResult{at[*syntax.Value](c, x.Value), at[*syntax.State](c, x.State), x.Text, x.Trail})
	}
	for k, v := range s.Nest {
		n := nestResult{map[int]bool{}, map[string]bool{}}
		for _, i := range v.Seen {
			n.seen[i] = true
		}
		for _, l := range v.Left {
			n.left[l] = true
		}
		r.nest[at[*syntax.State](c, k)] = n
	}
	for sys, v := range s.Cuts {
		x := &cut{calls: v.Calls, records: map[*syntax.Entity]int{}}
		for e, n := range v.Records {
			x.records[at[*syntax.Entity](c, e)] = n
		}
		r.cuts[sys] = x
	}
	return r, c.fail == ""
}
