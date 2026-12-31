package model

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/internal/syntax"
)

// スライスの結果を決める入力の鍵。漏れると古い結果が出るので、迷うものは入れる。
// 入れないのは、usecase、値の行、スライスが読まない unit の本体だけ。

// furumo の実行ファイルを区別する値。Go が埋め込む build ID（中身から決まる）を、ファイルの先頭から読む。実行ファイルの
// 全部のハッシュは、最初の1回の命令数が目立つ。build ID が見つからなければ、全部のハッシュにする。読めなければ ""
// （キャッシュを使わない）。
var executableHash = sync.OnceValue(func() string {
	path, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head := make([]byte, 32<<10)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF {
		return ""
	}
	if id := goBuildID(head[:n]); id != "" {
		return id
	}
	h := sha256.New()
	h.Write(head[:n])
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
})

// Go の build ID。ELF では名前が "Go"、種類が4の note、ほかの形式では、コードの先頭の文字列にある（cmd/internal/buildid）。
func goBuildID(head []byte) string {
	if bytes.HasPrefix(head, []byte("\x7fELF")) {
		// note は、名前の長さ、中身の長さ、種類、名前、中身の順
		name := []byte("\x04\x00\x00\x00Go\x00\x00")
		i := bytes.Index(head, name)
		if i < 8 || binary.LittleEndian.Uint32(head[i-8:]) != 4 {
			return ""
		}
		size := int(binary.LittleEndian.Uint32(head[i-4:]))
		start := i + len(name)
		if size <= 0 || size > len(head)-start {
			return ""
		}
		return string(head[start : start+size])
	}
	_, rest, ok := bytes.Cut(head, []byte("\xff Go build ID: \""))
	if !ok {
		return ""
	}
	id, _, ok := bytes.Cut(rest, []byte("\"\n \xff"))
	if !ok {
		return ""
	}
	return string(id)
}

// グラフが読まない、値の層の構文。
var notInKey = map[string]bool{"Usecase": true, "ValueRow": true, "After": true, "Assume": true, "Priority": true, "UntestedAspect": true, "ValueExample": true}

var nodeType = reflect.TypeOf(syntax.Node{})

// 構文木を文にする。unit（entry、on、do）の本体は書かない（keyParts.body が別に求める）。
func writeSyntax(b *strings.Builder, v reflect.Value, seen map[any]bool) {
	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			b.WriteString("nil")
			return
		}
		writeSyntax(b, v.Elem(), seen)
	case reflect.Ptr:
		if v.IsNil() {
			b.WriteString("nil")
			return
		}
		if notInKey[v.Elem().Type().Name()] {
			return
		}
		if seen[v.Interface()] {
			b.WriteString("again")
			return
		}
		seen[v.Interface()] = true
		t := v.Elem()
		b.WriteString(t.Type().Name())
		b.WriteByte('{')
		unitLike := false
		switch v.Interface().(type) {
		case *syntax.Entry, *syntax.On, *syntax.Do, *syntax.Process, *syntax.PolicyDef:
			unitLike = true
		}
		if t.Kind() != reflect.Struct {
			writeSyntax(b, t, seen)
		} else {
			for i := 0; i < t.NumField(); i++ {
				f := t.Type().Field(i)
				if !f.IsExported() || unitLike && (f.Name == "Body" || f.Name == "Items") || f.Name == "Line" {
					continue
				}
				b.WriteString(f.Name)
				b.WriteByte(':')
				writeSyntax(b, t.Field(i), seen)
				b.WriteByte(';')
			}
		}
		b.WriteByte('}')
	case reflect.Struct:
		// 位置（ファイルと行）は入れない。行がずれても同じ結果を使い、位置はいまの構文木から取る
		if v.Type() == nodeType {
			b.WriteString(v.FieldByName("Kind").String())
			return
		}
		b.WriteByte('{')
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() && v.Type().Field(i).Name != "Line" {
				writeSyntax(b, v.Field(i), seen)
				b.WriteByte(';')
			}
		}
		b.WriteByte('}')
	case reflect.Slice:
		b.WriteByte('[')
		for i := 0; i < v.Len(); i++ {
			writeSyntax(b, v.Index(i), seen)
			b.WriteByte(',')
		}
		b.WriteByte(']')
	case reflect.String:
		var buf [64]byte
		b.Write(strconv.AppendQuote(buf[:0], v.String()))
	case reflect.Bool:
		b.WriteString(strconv.FormatBool(v.Bool()))
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		b.WriteString(strconv.FormatInt(v.Int(), 10))
	case reflect.Map:
		keys := v.MapKeys()
		slices.SortFunc(keys, func(a, c reflect.Value) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(c)) })
		for _, k := range keys {
			fmt.Fprintf(b, "%v=", k)
			writeSyntax(b, v.MapIndex(k), seen)
		}
	default:
		fmt.Fprint(b, v)
	}
}

// どのスライスの鍵にも入る、モデル全体から作る事実。
func (m *Model) globalFacts(c *codec) string {
	var lines []string
	add := func(format string, args ...any) { lines = append(lines, fmt.Sprintf(format, args...)) }
	for e := range m.called {
		add("called %s", c.ref(e))
	}
	for e := range m.waited {
		add("waited %s", c.ref(e))
	}
	for sys := range m.backs {
		add("back %s", sys.Name)
	}
	for on, v := range m.trans.launcher {
		add("launcher %s %v", c.ref(on), v)
	}
	for _, s := range m.setAtoms {
		add("set atom %s", c.ref(s.entity))
	}
	for _, s := range m.setMoves {
		add("set move %s", c.ref(s.entity))
	}
	for _, s := range m.setDeletes {
		add("set delete %s", c.ref(s.entity))
	}
	for _, s := range m.createEach {
		add("create each %s %s", c.ref(s.src.entity), c.ref(s.dst.entity))
	}
	for _, s := range m.starSets {
		add("set %s %s", c.ref(s.given), c.ref(s.entity))
	}
	for call, causes := range m.cancels {
		for _, x := range causes {
			add("cancel %s %s %v %q", c.ref(call), x.trigger, x.local, x.text)
		}
	}
	for st, tracked := range m.existTracked {
		add("exist %s %v", c.ref(st), tracked)
	}
	for e, v := range m.recordEntities {
		add("record %s %v", c.ref(e), v)
	}
	for nav := range m.flow.navs {
		add("nav %s %s %s %s", nav.sys.Name, c.ref(nav.stmt), c.ref(nav.from), nav.trigger)
	}
	for k, v := range m.retCases {
		add("return case %s %s", c.ref(k), c.ref(v))
	}
	slices.Sort(lines)
	lines = slices.Compact(lines)
	return strings.Join(lines, "\n")
}

// 鍵の材料。宣言と、unit の本体ごとのハッシュは、1回だけ求める（スライスごとに全部を文にすると、大きさの2乗になる）。
type keyParts struct {
	c      *codec
	common [32]byte // 実行ファイル、unit の本体を除いた宣言、全体の事実
	// unit、process、policy の本体のハッシュ。保存する結果の持ち主の確認（refTable.bodyHash）と同じ値を使う
	refs *refTable
	// process と policy の名前から、その名前の宣言の全部。参照の解決は画面の並びに沿うが、鍵には同じ名前を全部入れる
	named map[string][]any
	uses  map[any][]string
}

// 本体が使う process と policy の名前。
func (p *keyParts) usesOf(decl any) []string {
	if names, ok := p.uses[decl]; ok {
		return names
	}
	var names []string
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Ptr:
			if v.IsNil() {
				return
			}
			switch x := v.Interface().(type) {
			case *syntax.PolicyUse:
				names = append(names, x.Name)
			case *syntax.Call:
				names = append(names, x.Target...)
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
	walk(reflect.ValueOf(bodyOf(decl)))
	p.uses[decl] = names
	return names
}

func (m *Model) namedDecls() map[string][]any {
	out := map[string][]any{}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		add := func(processes map[string]*syntax.Process, policies map[string]*syntax.PolicyDef) {
			for _, name := range sortedKeys(processes) {
				out[name] = append(out[name], processes[name])
			}
			for _, name := range sortedKeys(policies) {
				out[name] = append(out[name], policies[name])
			}
		}
		add(sys.Processes, sys.Policies)
		for _, name := range sortedKeys(sys.Screens) {
			add(sys.Screens[name].Processes, sys.Screens[name].Policies)
		}
	}
	return out
}

func (m *Model) keyParts(t *refTable) (*keyParts, bool) {
	exe := executableHash()
	if exe == "" {
		return nil, false
	}
	p := &keyParts{c: &codec{t: t}, refs: t, named: m.namedDecls(), uses: map[any][]string{}}
	var b strings.Builder
	fmt.Fprintf(&b, "%s\nperms %v\n%s", exe, !m.noPerms, m.globalFacts(p.c))
	seen := map[any]bool{}
	for _, f := range m.files {
		fmt.Fprintf(&b, "\nfile %q\n", f.Path)
		writeSyntax(&b, reflect.ValueOf(f), seen)
	}
	p.common = sha256.Sum256([]byte(b.String()))
	return p, p.c.fail == ""
}

// スライス sl の鍵。作れなければ ""。
func (m *Model) sliceKey(p *keyParts, sl *slice) string {
	var b strings.Builder
	b.Write(p.common[:])
	fmt.Fprintf(&b, "root %s\n", p.c.ref(sl.root))
	done := map[*unit]bool{}
	seenDecl := map[any]bool{}
	var use func(decl any)
	use = func(decl any) {
		for _, name := range p.usesOf(decl) {
			for _, d := range p.named[name] {
				if !seenDecl[d] {
					seenDecl[d] = true
					fmt.Fprintf(&b, "uses %s %s\n", p.c.ref(d), p.refs.bodyHash(d))
					use(d)
				}
			}
		}
	}
	var add func(u *unit)
	add = func(u *unit) {
		if u == nil || done[u] {
			return
		}
		done[u] = true
		fmt.Fprintf(&b, "body %s %s\n", u.label, p.refs.bodyHash(u.at))
		use(u.at)
		for _, e := range sortedEntries(p.c, u.calls) {
			add(m.byEntry[e])
		}
	}
	for _, u := range sl.units {
		fmt.Fprintf(&b, "unit %s %v\n", u.label, sl.leavers[u])
		add(u)
	}
	for _, u := range sl.dropped {
		fmt.Fprintf(&b, "dropped %s\n", u.label)
	}
	for _, st := range sl.ordered {
		fmt.Fprintf(&b, "state %s\n", p.c.ref(st))
	}
	// 状態を変えないトリガーは、グラフのノードから読み直すことがある（checkReaders）。読む state が、どこかのトリガーで
	// 変わるかで、読み直すかが決まる
	for _, u := range m.units {
		if u.unlinked && len(u.writes) == 0 {
			add(u)
			var reads []string
			for st := range u.reads {
				reads = append(reads, fmt.Sprintf("%s %v", p.c.ref(st), m.writtenAnywhere(st)))
			}
			slices.Sort(reads)
			fmt.Fprintf(&b, "reads %s\n", strings.Join(reads, ","))
		}
	}
	if p.c.fail != "" {
		return ""
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func sortedEntries(c *codec, calls map[*syntax.Entry]bool) []*syntax.Entry {
	out := slices.Collect(maps.Keys(calls))
	slices.SortFunc(out, func(a, b *syntax.Entry) int { return strings.Compare(c.ref(a), c.ref(b)) })
	return out
}
