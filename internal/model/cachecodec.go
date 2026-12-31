package model

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// sliceResult を、保存する形にする。宣言と文の参照は、ファイルのパスから始まる「型:名前#同じ名前の中の順番」の連なりにする。
// 行を含めないのは、行がずれても同じ結果を使い、位置はいまの構文木から取るため。

type refTable struct {
	names map[any]string
	items map[string]any
	count map[string]int
	// 参照の名前から、それを本体に持つ unit（entry、on、do）か process か policy。参照の名前の順番は、本体が変わると
	// ずれるので、保存する結果に本体のハッシュを残し、読むときに確かめる
	owner  map[string]any
	hashes map[any]string
}

// 宣言の本体のハッシュ。
func (t *refTable) bodyHash(x any) string {
	if h, ok := t.hashes[x]; ok {
		return h
	}
	var b strings.Builder
	writeSyntax(&b, reflect.ValueOf(bodyOf(x)), map[any]bool{})
	sum := sha256.Sum256([]byte(b.String()))
	h := hex.EncodeToString(sum[:])
	t.hashes[x] = h
	return h
}

func bodyOf(x any) []syntax.Item {
	switch d := x.(type) {
	case *syntax.Entry:
		return d.Body
	case *syntax.On:
		return d.Body
	case *syntax.Do:
		return d.Body
	case *syntax.Process:
		return d.Body
	case *syntax.PolicyDef:
		return d.Items
	}
	return nil
}

// x を「base#順番」の名前で足す。足してあれば、その名前を返す。
func (t *refTable) add(x any, base string) string {
	if name, ok := t.names[x]; ok {
		return name
	}
	name := base + "#" + strconv.Itoa(t.count[base])
	t.count[base]++
	t.names[x], t.items[name] = name, x
	return name
}

type positioned interface{ Pos() (string, int) }

func (m *Model) refTable() *refTable {
	t := &refTable{names: map[any]string{}, items: map[string]any{}, count: map[string]int{}, owner: map[string]any{}, hashes: map[any]string{}}
	seen := map[any]bool{}
	var walk func(v reflect.Value, prefix string, owner any)
	walk = func(v reflect.Value, prefix string, owner any) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem(), prefix, owner)
			}
		case reflect.Ptr:
			if v.IsNil() || seen[v.Interface()] {
				return
			}
			seen[v.Interface()] = true
			if _, ok := v.Interface().(positioned); ok {
				label := prefix + "/" + v.Elem().Type().Name()
				if v.Elem().Kind() == reflect.Struct {
					if f := v.Elem().FieldByName("Name"); f.IsValid() && f.Kind() == reflect.String {
						label += ":" + f.String()
					}
				}
				prefix = t.add(v.Interface(), label)
				if owner != nil {
					t.owner[prefix] = owner
				}
				switch v.Interface().(type) {
				case *syntax.Entry, *syntax.On, *syntax.Do, *syntax.Process, *syntax.PolicyDef:
					owner = v.Interface()
				}
			}
			walk(v.Elem(), prefix, owner)
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if v.Type().Field(i).IsExported() {
					walk(v.Field(i), prefix, owner)
				}
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i), prefix, owner)
			}
		}
	}
	for _, f := range m.files {
		walk(reflect.ValueOf(f), f.Path, nil)
	}
	// 構文木に無いもの。名前は、持ち主の参照と名前で作り、実行ごとに同じ順で足す
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		for _, ename := range sortedKeys(sys.Entities) {
			e := sys.Entities[ename]
			if st := m.existStates[e]; st != nil {
				t.add(st, "exist:"+sname+"."+ename)
			}
			for _, rname := range sortedKeys(m.refs[e]) {
				r := m.refs[e][rname]
				t.add(r.canon, "canon:"+sname+"."+ename+"."+rname)
				t.add(r.slot, "slot:"+sname+"."+ename+"."+rname)
				if r.subsetInv != nil {
					t.add(r.subsetInv, "subset:"+sname+"."+ename+"."+rname)
				}
			}
		}
		for _, name := range sortedKeys(sys.Screens) {
			scr := sys.Screens[name]
			t.names[scr] = "screen:" + sname + "." + name
			t.items[t.names[scr]] = scr
		}
	}
	for many, st := range m.manyExist {
		t.add(st, "manyExist:"+t.names[many])
	}
	// 条件で選ぶ given と、create [*] のレコードに含まれるかの state。文の順（starSets、createEach）は、実行ごとに同じ
	flag := func(set setOfRecords) {
		if set.flag != nil {
			t.add(set.flag, "flag:"+t.names[set.given])
		}
	}
	for _, set := range m.starSets {
		flag(set)
	}
	var creates []*syntax.Create
	for c := range m.createEach {
		creates = append(creates, c)
	}
	slices.SortFunc(creates, func(a, b *syntax.Create) int { return strings.Compare(t.names[a], t.names[b]) })
	for _, c := range creates {
		t.add(m.createEach[c].dst.flag, "flag:"+t.names[c])
	}
	// そのほかの state は、持つ名前で足す
	for _, st := range m.states {
		t.add(st, "state:"+st.Name)
	}
	for _, sl := range m.slices() {
		for _, st := range sl.ordered {
			t.add(st, "state:"+st.Name)
		}
	}
	for _, u := range m.units {
		t.names[u] = "unit:" + u.label
		t.items[t.names[u]] = u
	}
	return t
}

// 呼び先の move の食い違いの文は、move の位置を書く（flow の bad）。
var calleeMove = regexp.MustCompile(`in the callee's move \(([^()]*:\d+)\)`)

func position(x positioned) string {
	path, line := x.Pos()
	return path + ":" + strconv.Itoa(line)
}

// 保存する文が位置を書いた move の、参照の名前と位置。
func (t *refTable) pins(dangling map[string]map[string]savedExample, bads map[string]map[string]savedBad, startBad map[string]map[string]string) map[string]string {
	at := map[string]bool{}
	find := func(msg string) {
		for _, m := range calleeMove.FindAllStringSubmatch(msg, -1) {
			at[m[1]] = true
		}
	}
	for _, msgs := range dangling {
		for msg := range msgs {
			find(msg)
		}
	}
	for _, msgs := range bads {
		for msg := range msgs {
			find(msg)
		}
	}
	for _, msgs := range startBad {
		for msg := range msgs {
			find(msg)
		}
	}
	if len(at) == 0 {
		return nil
	}
	out := map[string]string{}
	for x, name := range t.names {
		if _, ok := x.(*syntax.Move); !ok {
			continue
		}
		if pos := position(x.(positioned)); at[pos] {
			out[name] = pos
		}
	}
	return out
}

// 参照できないものがあれば、保存しない（作り直す）。
type codec struct {
	t    *refTable
	fail string
	// 使った参照の持ち主の名前と、本体のハッシュ。書き出すときだけ集める
	owners map[string]string
}

func (c *codec) ref(x any) string {
	if x == nil || reflect.ValueOf(x).IsNil() {
		return ""
	}
	s, ok := c.t.names[x]
	if !ok {
		c.fail = fmt.Sprintf("no reference for %T", x)
	}
	if owner := c.t.owner[s]; owner != nil && c.owners != nil {
		c.owners[c.t.names[owner]] = c.t.bodyHash(owner)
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
	CallBounded      bool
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
	// 参照を持つ宣言の本体のハッシュ
	Owners map[string]string
	// 報告の文に「(ファイル:行)」を書いた move の参照と、その位置。行がずれたら、この結果は使わない
	Pins map[string]string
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
	c := &codec{t: t, owners: map[string]string{}}
	s := savedResult{Partial: r.partial, Bounded: r.bounded, CallBounded: r.callBounded, Limit: r.limit, Terminal: r.terminal, TerminalAt: r.terminalAt, TerminalTrail: r.terminalTrail,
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
	s.Owners = c.owners
	s.Pins = t.pins(s.Dangling, s.Bads, s.StartBad)
	data, err := json.Marshal(s)
	return data, err == nil && c.fail == ""
}

func (m *Model) decodeResult(t *refTable, data []byte) (*sliceResult, bool) {
	c := &codec{t: t}
	var s savedResult
	if json.Unmarshal(data, &s) != nil {
		return nil, false
	}
	for name, hash := range s.Owners {
		if x, ok := t.items[name]; !ok || t.bodyHash(x) != hash {
			return nil, false
		}
	}
	for name, pos := range s.Pins {
		if x, ok := t.items[name].(positioned); !ok || position(x) != pos {
			return nil, false
		}
	}
	r := &sliceResult{partial: s.Partial, bounded: s.Bounded, callBounded: s.CallBounded, limit: s.Limit, terminal: s.Terminal, terminalAt: s.TerminalAt, terminalTrail: s.TerminalTrail,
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
