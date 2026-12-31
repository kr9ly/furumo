package model

import (
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/kr9ly/furumo/internal/syntax"
)

// E2Eテスト（範囲を渡さないテスト仕様書）の手順を、テストケースのサーバーのデータと、つじつまが合うように導く。
//
// 手順の探索は、ほかのsystemの呼び出しの結果を、選べるものとして扱う。アプリだけのテストでは、それでよい。
// サーバーが返す結果は、テストで準備するもの。E2Eテストでは、サーバーもテスト対象なので、サーバーが返す結果は、
// サーバーのデータ（stateの値）と、その先の、外部システム（データベース、決済）が返す結果で決まる。
// 手順の探索が選んだ結果と、ユースケースのトリガーの経路の事前条件（事前条件のデータ）が、別々に選ばれると、
// 「画面では支払い待ちと表示されたのに、事前条件では取り消された注文」という、E2Eテストとして実行不可能な組み合わせになった。
//
// そこで、E2Eテストのときは、テストケース（経路）ごとに、手順の中の、テスト対象のentryの呼び出しが返しうる結果を、
// 経路の事前条件のデータから求めて、その結果だけを選べるようにして、手順を探し直す（2026-12-24）。
// entryを1回読んで、返す結果ごとに、その経路の事前条件のデータを集めておく。経路の事前条件のデータと重なる結果だけを選べる。
// 導けない経路は、E2Eテストとして実行不可能なので、E2Eテストのテストケースにしない。
//
// 手順の中で呼んだentryが変えたデータ（ログインしたセッション）は、ユースケースのトリガーの経路がその値を読むなら、事前条件に書かない（stepWrites）。
// 近似。手順の中の呼び出しが読むサーバーのデータを、ユースケースのトリガーの時点の値と同じとみなす。手順の中に、データを書く呼び出し
// （カートに入れる、など）があると、それより前の読み込みの結果は、ずれうる。同じ種類のentityは、同じレコードとみなす。
// 採らなかった案（手順の探索がサーバーのstateを持つ、手順は1つのまま合わない経路を外す）は、docs/views.md にある。

// E2Eテストのテストケース1つについて、手順の探索に渡すもの。
type e2eCtx struct {
	m *Model
	// テストケースの事前条件のデータ。stateの宣言ごと。同じ種類のentityの件は、区別しない
	origin map[*syntax.State]map[int]bool
	// setupで指したシナリオが終わった、アプリの状態。手順は、起動からではなく、ここから導く。nilなら、起動から
	start *stepState
	// 手順の探索の上限。0なら、ふだんの上限（maxStepPops）。検証モードが、上限を変えて探すのに使う
	limit int
	// 範囲を渡した仕様書で、setupの続きから手順を導くとき。テスト対象外のsystemの結果は、データから決めず、どれでも選べる
	free bool
	// テストケースの経路が要るアプリのentityの値。シナリオの経路の全部から決めた値（entityNeeds）を、手順が満たさないときに、
	// テストケースごとに導き直す。nilなら、シナリオの値
	ent []entityNeed
	// 手順の探索を、この並びのアクターの操作の行に沿う状態だけに絞る（reuseGuided）。nilなら絞らない
	guide []string
	// 手順の探索のゴールに、データの食い違いの判定（agrees）を入れない。データに合う手順が見つからなかったときに、探し直すのに使う
	loose bool
	// 当てはめ直しで、どの state も、読んだ経路で始める前の値を絞っていく（アプリのテストの、続きの読み込みの結果を選ぶとき）
	readAll bool
}

// 手順の探索を、アクターの操作の行の並びに沿う状態だけに絞っているか。eはnilでもよい（E2Eテストでない探索）。
func (e *e2eCtx) guided() bool { return e != nil && e.guide != nil }

// sのアクターの操作の行（結果の行でない行）が、guideの先頭からの並びと同じか。
func (e *e2eCtx) follows(s stepState) bool {
	n := 0
	for p := s.lines; p != nil; p = p.prev {
		if !p.l.Note {
			n++
		}
	}
	if n > len(e.guide) {
		return false
	}
	for p := s.lines; p != nil; p = p.prev {
		if p.l.Note {
			continue
		}
		n--
		if p.l.Text != e.guide[n] {
			return false
		}
	}
	return true
}

// entryを通る経路1本。返す結果と、事前条件のデータと、経路で起きたこと。
type entryPath struct {
	name   string
	fail   bool
	origin map[*syntax.State]map[int]bool
	trace  []traceEvent
	// 経路が、終わったときに変えてあるstateと、その値の番号。同じstateを続けて変えたときは、最後の値
	writes map[*syntax.State]int
	// 経路の記録と、stateの事前条件のデータ（stateのキーごと）。値の層に、導いた手順の中で呼んだentryの経路として渡す
	kept *keptPath
}

var entryPathsMu sync.Mutex

// entryを通る経路の全部。entryごとに1回だけ読む。
func (m *Model) entryPaths(sysName, entry string) []entryPath {
	entryPathsMu.Lock()
	defer entryPathsMu.Unlock()
	key := sysName + "." + entry
	if paths, ok := m.entryPathCache[key]; ok {
		return paths
	}
	if m.entryPathCache == nil {
		m.entryPathCache = map[string][]entryPath{}
	}
	m.entryPathCache[key] = nil
	body, while, sc, ok := m.trigger([]string{sysName, entry})
	if !ok {
		return nil
	}
	facts := newFlowFacts()
	f := &flow{m: m, vars: map[string]*fvar{}, quiet: 1, facts: &facts, origins: true, qualify: m.screenStateKeys()}
	w := &walker{
		f:         f,
		subjects:  map[string]bool{},
		caseHits:  map[*syntax.Case]int{},
		scenHits:  map[*syntax.Scenario]int{},
		loose:     map[string]bool{},
		tracing:   true,
		scenTrace: map[*syntax.Scenario]keptPath{},
		inline:    true,
	}
	fc := fctx{sc: sc, alias: map[string]string{}}
	var out []entryPath
	w.walk(statements(body), 0, pstate{env: f.start(sc, while, fc)}, fc, nil, func(pstate) {}, func(name string, s pstate) {
		if len(out) >= 2000 {
			return
		}
		origin := map[*syntax.State]map[int]bool{}
		byKey := map[string]map[int]bool{}
		for k, vals := range w.origins(s) {
			set := make(map[int]bool, len(vals))
			for x := range vals {
				set[x] = true
			}
			byKey[k] = set
			v := f.vars[k]
			if v == nil || v.many {
				continue
			}
			if origin[v.st] == nil {
				origin[v.st] = map[int]bool{}
			}
			for x := range vals {
				origin[v.st][x] = true
			}
		}
		tr := w.keptTrace(s.trace)
		out = append(out, entryPath{name: name, fail: s.failed, origin: origin, trace: tr, writes: traceWrites(tr, f.vars),
			kept: &keptPath{trace: tr, origin: byKey, vars: f.vars}})
	})
	m.entryPathCache[key] = out
	return out
}

// 経路の事前条件のデータを、stateの宣言ごとにまとめる。skipのstate（meanwhileで、手順のあとに作るもの）は入れない。
func originByState(p keptPath, skip map[string]bool) map[*syntax.State]map[int]bool {
	out := map[*syntax.State]map[int]bool{}
	for k, vals := range p.origin {
		v := p.vars[k]
		if v == nil || v.many || skip[k] {
			continue
		}
		if out[v.st] == nil {
			out[v.st] = map[int]bool{}
		}
		for x := range vals {
			out[v.st][x] = true
		}
	}
	return out
}

// 手順が残したサーバーのデータ（srv）が、テストケースの事前条件のデータ（ユースケースのトリガーの経路が読むデータ）と食い違わないか。
// E2Eテストの手順の探索は、これを満たす状態だけをゴールにする（2026-12-27）。前は、データに依らずに見つけた手順を、あとで当てはめ直し、
// 食い違えば、そのテストケースを E2Eテストの仕様書から外して警告していた（手順でお気に入りに入れたあとで、入っていない商品を外す経路）。
// 待つのをやめた呼び出しが書いた値は、見ない。どの結果で終えたかは、テスト仕様書がテストケースを分けて決める（cancelVariants）ので、
// 探索が選んだ1つの結果で外すと、ほかの結果のテストケースまで消える。
// eがnilか、範囲を渡した仕様書の探索（free）なら、いつも満たす。
func (e *e2eCtx) agrees(s stepState) bool {
	if e == nil || e.free || e.loose || e.origin == nil {
		return true
	}
	var cancelled map[*syntax.State]bool
	for _, ch := range s.choices {
		if ch.when != nil {
			continue
		}
		for _, wn := range ch.others {
			if best, _ := e.pick(ch.call, wn); best != nil {
				for st := range best.writes {
					if cancelled == nil {
						cancelled = map[*syntax.State]bool{}
					}
					cancelled[st] = true
				}
			}
		}
	}
	for st, i := range s.srv {
		if set, ok := e.origin[st]; ok && !set[i] && !cancelled[st] {
			return false
		}
	}
	return true
}

// entryの経路が、テストケースの事前条件のデータと重なるか。両方が見ているstateで、値が1つでも重なれば、重なる。
func (e *e2eCtx) fits(ep entryPath) bool {
	for st, need := range ep.origin {
		have, ok := e.origin[st]
		if !ok {
			continue
		}
		hit := false
		for x := range need {
			if have[x] {
				hit = true
				break
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// テスト対象のentryの呼び出しか。外部システムでないsystemのentry。
func (m *Model) entryCall(c *syntax.Call) bool {
	if len(c.Target) != 2 || c.Inline {
		return false
	}
	sys := m.Systems[c.Target[0]]
	return sys != nil && sys.Entries[c.Target[1]] != nil && m.hasContent(sys)
}

// 呼び出しの結果を、テストケースのサーバーのデータから決める。
//
// handledは、テスト対象のentryの結果として扱ったか。falseなら、手順の探索は、いままでどおりに結果の行を書く。
// shapeのfail（通信できない）は、entryの中からは返らない。データでは起こせないので、いままでどおり事前条件に書く。
// okがfalseなら、この結果にはならない。notesは、手順の行に足す、条件の行。entryの中で呼んだ、外部システムの結果と、
// 結果の行（Silent）。passedは、entryの中でカバーしたつながり（最初の階層の呼び出しと、その成功の結果）。
func (e *e2eCtx) resolve(c *syntax.Call, wn *syntax.When, results int) (ok, handled bool, notes []stepLine, passed []string, writes map[*syntax.State]int) {
	m := e.m
	if e.free || !m.entryCall(c) {
		return true, false, nil, nil, nil
	}
	best, returns := e.pick(c, wn)
	if !returns && wn.Outcome == "fail" {
		return true, false, nil, nil, nil // shapeのfail
	}
	if best == nil {
		return false, true, nil, nil, nil
	}
	party, op := m.partyText(c.Target[0]), m.remoteText(c.Target)
	// 選んだ経路が、externalの値（時間で切れる、など）を読んでいれば、その値のdescribeを、この行の事前条件に書く
	// externalの値は、データとして準備するものではなく、時間で変わるものなので、手順の1行目ではなく、要る行に書く。
	// 書かないと、ログインし直すテストケースの事前条件が空になる。ログインが切れていることを準備しないので、
	// ログインし直す画面にならない。
	for _, st := range sortedStates(best.origin) {
		set := best.origin[st]
		if have, ok := e.origin[st]; ok && len(have) > 0 {
			inside := true
			for i := range have {
				inside = inside && set[i]
			}
			if inside {
				continue // テストケースの事前条件のデータ（手順の1行目の事前条件）が、すでにこの経路に決めている
			}
		}
		// 経路が、externalの値（時間で切れる）でしか通れないときだけ書く。ほかの値でも通れる経路（どの値からでも
		// ログインできる）では、書かない。書くと、ログインの手順の行に「ログインが切れた」が出る。
		texts, only := e.externalNeed(st, set)
		if !only {
			continue
		}
		notes = append(notes, stepLine{Text: strings.Join(texts, condOr), Note: true, About: "external\x00" + st.Name})
	}
	if wn.Outcome == "fail" || results > 1 {
		notes = append(notes, stepLine{Text: callText(party, op, 0, wn.Name, wn.Outcome == "fail", false), Note: true, Silent: true, About: callAbout(party, op), Result: wn.Name})
	}
	for _, x := range firstLayer(best.trace) {
		passed = append(passed, x.keys...)
		if x.ret == nil || m.hasContent(m.Systems[x.call.to]) || m.Systems[x.call.to] == nil {
			continue
		}
		// 外部システム（データベース、決済）の結果は、準備するもの。失敗と、成功の結果が2つ以上ある場合に書く。
		if x.ret.fail || x.call.results > 1 {
			p, o := m.partyText(x.call.to), x.call.label
			notes = append(notes, stepLine{Text: callText(p, o, 0, x.ret.label, x.ret.fail, x.ret.applied), Note: true, About: callAbout(p, o), Result: x.ret.label})
		}
	}
	return true, true, notes, passed, best.writes
}

// 手順の中で、それまでに呼んだentryが書いた値（srv）を、事前条件のデータに重ねる。書いたあとの読み込みは、書いた値を読む。
// 書いた値のほかに、externalの値（時間で切れる）にもなりうる。ログインしたあとで、ログインが切れていた、は、
// 時間が経ったときにだけ起きる。前は、手順でログインしたあとの読み込みが、ログインしていないデータも読めるものとして、
// ログインが切れる経路を、事前条件を書かずに選んでいた（2026-12-24）。
func (e *e2eCtx) at(srv map[*syntax.State]int) *e2eCtx {
	if len(srv) == 0 {
		return e
	}
	origin := make(map[*syntax.State]map[int]bool, len(e.origin)+len(srv))
	for st, set := range e.origin {
		origin[st] = set
	}
	for st, i := range srv {
		set := map[int]bool{i: true}
		for j, v := range st.Values {
			if externalValue(v) {
				set[j] = true
			}
		}
		origin[st] = set
	}
	out := *e
	out.origin = origin
	return &out
}

// 書いた値に、entryが書いた値を足したものを返す。もとの表は書き換えない。
func mergeWrites(srv, writes map[*syntax.State]int) map[*syntax.State]int {
	if len(writes) == 0 {
		return srv
	}
	out := make(map[*syntax.State]int, len(srv)+len(writes))
	for st, i := range srv {
		out[st] = i
	}
	for st, i := range writes {
		out[st] = i
	}
	return out
}

// 経路の中の、最初の階層の呼び出しと、その結果。entryの中を続けて読んだ呼び出しの、さらに中は、入れない。
type layerCall struct {
	call traceEvent
	ret  *traceEvent
	keys []string // カバーしたつながりの鍵
}

func firstLayer(trace []traceEvent) []layerCall {
	var out []layerCall
	type open struct {
		at    int // outでの位置。-1なら、数えない呼び出し
		entry bool
	}
	var stack []open
	depth := 0 // entryの中を続けて読んでいる深さ
	for _, ev := range trace {
		switch ev.kind {
		case "call":
			if ev.file == "" {
				stack = append(stack, open{-1, ev.entry})
				if ev.entry {
					depth++
				}
				continue
			}
			o := open{-1, ev.entry}
			if depth == 0 {
				o.at = len(out)
				out = append(out, layerCall{call: ev, keys: []string{posKey("call", ev.file, ev.line)}})
			}
			stack = append(stack, o)
			if ev.entry {
				depth++
			}
		case "return":
			if len(stack) == 0 {
				continue
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if o.entry {
				depth--
			}
			if o.at >= 0 {
				ev := ev
				out[o.at].ret = &ev
				if !ev.fail && ev.label != "" && !ev.cancelled {
					c := out[o.at].call
					out[o.at].keys = append(out[o.at].keys, posKey("result", c.file, c.line)+"@"+ev.label)
				}
			}
		}
	}
	return out
}

func posKey(kind, file string, line int) string { return fmt.Sprintf("%s@%s:%d", kind, file, line) }

func callKey(c *syntax.Call) string {
	file, line := c.Pos()
	return posKey("call", file, line)
}

func resultKey(c *syntax.Call, name string) string {
	file, line := c.Pos()
	return posKey("result", file, line) + "@" + name
}

func goStmtKey(g *syntax.Go) string {
	file, line := g.Pos()
	return posKey("go", file, line)
}

// テストケースの手順。E2Eテストで、手順を導ける画面の操作から始まるなら、テストケースのサーバーのデータに合わせて導き直す。
// 2つ目の戻り値がfalseなら、このテストケースは、E2Eテストとして実行不可能。
func (m *Model) caseSteps(sq sequence, p keptPath) (stepResult, bool) {
	r := m.stepResultOf(sq)
	key, e := m.e2eKey(sq, p, r)
	if e == nil {
		return r, true
	}
	entryPathsMu.Lock()
	cached, ok := m.e2eSteps[key]
	entryPathsMu.Unlock()
	if ok {
		return cached, cached.ok
	}
	got := m.e2eCompute(sq, e, r)
	entryPathsMu.Lock()
	if m.e2eSteps == nil {
		m.e2eSteps = map[string]stepResult{}
	}
	m.e2eSteps[key] = got
	m.noteCappedE2E(sq, got)
	entryPathsMu.Unlock()
	return got, got.ok
}

// テストケースの経路と手順を決める。E2Eテストで、scenarioに到達したあとの続きに候補があれば（戻った画面の読み込み直し）、
// 手順を導けるものを選ぶ。続きの読み込みも、サーバーのデータを読むので、続きの選び方で、事前条件のデータが変わる。
// 候補は、失敗の少ない順に試す。どれでも導けなければ、3つ目の戻り値がfalse。
func (m *Model) casePath(sq sequence, p keptPath) (keptPath, stepResult, bool) {
	// 続きの読み込みが、トリガーの経路が書いた値と合う候補を先に試す（同じ種類のentityは同じレコードとみなす）
	if m.scope == nil && p.tailAt > 0 && len(p.alts) >= 2 && !m.contConsistent(sq, p) {
		alts := append([]keptPath(nil), p.alts...)
		sort.SliceStable(alts, func(i, j int) bool { return betterTrace(alts[i].trace, alts[j].trace) })
		for _, alt := range alts {
			alt.alts, alt.setup = p.alts, p.setup
			if !m.contConsistent(sq, alt) {
				continue
			}
			if r, ok := m.caseSteps(sq, alt); ok {
				return alt, r, true
			}
		}
	}
	sr, ok := m.caseSteps(sq, p)
	if ok || len(p.alts) < 2 {
		return p, sr, ok
	}
	alts := append([]keptPath(nil), p.alts...)
	sort.SliceStable(alts, func(i, j int) bool { return betterTrace(alts[i].trace, alts[j].trace) })
	for _, alt := range alts {
		alt.alts, alt.setup = p.alts, p.setup
		if r, ok := m.caseSteps(sq, alt); ok {
			return alt, r, true
		}
	}
	return p, sr, false
}

// 範囲を渡さない手順の探索（結果を選べるものとして扱ったもの）が選んだ結果が、全部、このテストケースの
// サーバーのデータで起きるなら、探し直さずに、その手順を使う。結果の行だけを書き直す。
// 探し直しても、探索がたどる順は同じで、選べない結果の先が抜けるだけなので、同じ長さの手順になる。
// 終わった状態（end）のサーバーのデータ（srv）は、このテストケースのデータで当てはめたもの。データの食い違いの判定（agrees）が読む。
func (m *Model) reuse(r stepResult, e *e2eCtx) (stepResult, bool) {
	var lines []stepLine
	var passed []string
	li, pi := 0, 0
	var srv map[*syntax.State]int
	for _, ch := range r.choices {
		if ch.when == nil {
			// 待つのをやめた呼び出し。手順の行は足さない。呼び出し先が書いた値だけを重ねる
			srv = mergeWrites(srv, e.at(srv).cancelWrites(ch))
			continue
		}
		ok, handled, notes, extra, writes := e.at(srv).resolve(ch.call, ch.when, ch.results)
		if !ok {
			return stepResult{}, false
		}
		srv = mergeWrites(srv, writes)
		lines = append(lines, r.lines[li:ch.at]...)
		if handled {
			lines = append(lines, timedNotes(notes, ch.issued, ch.row)...)
		} else {
			lines = append(lines, r.lines[ch.at:ch.at+ch.notes]...)
		}
		li = ch.at + ch.notes
		passed = append(append(passed, r.passed[pi:ch.passed]...), extra...)
		pi = ch.passed
	}
	lines = append(lines, r.lines[li:]...)
	passed = append(passed, r.passed[pi:]...)
	end := r.end
	end.srv = srv
	return stepResult{lines: lines, back: r.back, ok: true, passed: passed, choices: r.choices, end: end}, true
}

// 手順を導き直す。先に、範囲を渡さない手順（r）をそのまま使えるかを確認する（e2eComputeLoose）。見つけた手順が残したサーバーの
// データが、トリガーの経路が読むデータと食い違えば、データに合う手順を探し直す。
// 並行に呼ばれるので、rは呼び出し元が求めて渡す。ここでm.stepsを引くと、無いときに書き込むことになる。
func (m *Model) e2eCompute(sq sequence, e *e2eCtx, r stepResult) stepResult {
	if e.free || !e.agreeing() {
		return m.e2eComputeLoose(sq, e, r)
	}
	// まず、データの食い違いを見ずに求める（前と同じ手順と、同じ手間）
	l := *e
	l.loose = true
	got := m.e2eComputeLoose(sq, &l, r)
	if !got.ok || e.agrees(got.end) {
		return got
	}
	// 手順が残したデータが、トリガーの経路が読むデータと食い違う（2026-12-27）。データに合う手順を、小さい上限で探し直す。
	// 前は、ここでテストケースを外して警告していた。データに合う手順が無いテストケース（ほかの端末の操作でしか作れないデータ）は、
	// 上限（1500）まで探すと、見本の検査の命令数が3割、coverage が2倍になったので、上限を小さくする（agreeSearchPops）。見つからなければ、
	// 前のとおり、当てはめ直しが外して警告する
	c := *e
	c.limit = agreeSearchPops
	again := m.computeStepsWith(sq, &c)
	if again.ok {
		return again
	}
	got.agreeSearch = -1
	if again.capped > 0 {
		got.agreeSearch = again.capped
	}
	return got
}

// e2eCompute の、データの食い違いを見ない求め方。範囲を渡さない手順を使い回し、操作に沿って探し、起動から探す。
//
// 使い回せる手順があれば、手順があるので、実行不可能かの判定（e2eCannot）はしない。使い回せるテストケースが多く、
// 判定は本体を歩くので、先に判定していたときは、使い回すテストケースのたびに歩いていた。検証のモード（VerifyE2ECannot）では、
// 使い回したときも判定して、実行不可能と判定しないことを確かめる。
func (m *Model) e2eComputeLoose(sq sequence, e *e2eCtx, r stepResult) stepResult {
	if e.free {
		return m.computeStepsWith(sq, e)
	}
	if e.start == nil {
		if got, ok := m.reuse(r, e); ok {
			if verifyE2ECannot && m.e2eCannot(sq, e) {
				panic(fmt.Sprintf("an e2e test case of scenario %q was judged impossible to set up before the search, but its steps were reused", sq.scen.Name))
			}
			return got
		}
		if got, ok := m.reuseGuided(sq, e, r); ok {
			if verifyE2EGuide {
				m.checkE2EGuide(sq, e, got)
			}
			return got
		}
	}
	// 探す前に、E2Eテストとして実行不可能と分かるもの（e2ecannot.go）は、探さずに、見つからなかったものとする
	if m.e2eCannot(sq, e) {
		m.checkE2ECannot(sq, e, maxStepPops)
		return stepResult{}
	}
	return m.computeStepsWith(sq, e) // setupの続きから探すときは、起動からの手順は使えない
}

// rの結果がこのテストケースのサーバーのデータで起きないとき（待つのをやめた呼び出しが書いた値を、あとの読み込みが読むとき）に、
// 起動からの探索をせずに、rと同じアクターの操作の並びに沿う状態だけを、データを当てて探す。見つけた手順の操作、応答を待たずに
// した操作、失敗の数が、rと同じときだけ使う。データを当てた探索は、rを求めた探索の遷移の一部をたどるので、それより小さい並びの
// 手順は無い。別の画面から戻る経路では、離れる前の状態を探した1つ目の探索の並びも、rと同じときだけ使う。
// rを探し直しで見つけたときと、rが画面の重なりを2つ以上持つ（戻る先を書ける状態を先に探した）のに、見つけた手順が持たないときは、
// 使わない。どちらも、データを当てた探索が、別の段で見つけるかもしれない。
// 起動から探す探索の、shopの見本の1つのテストケースでの、取り出した状態の数は1106、命令は約2.4億（2026-12-27）。
// 検証のモード（VerifyE2EGuide）では、起動から探し直して、同じ手順になることを確かめる。
func (m *Model) reuseGuided(sq sequence, e *e2eCtx, r stepResult) (stepResult, bool) {
	if !r.ok || r.end.retried {
		return stepResult{}, false
	}
	guide := []string{}
	for p := r.end.lines; p != nil; p = p.prev {
		if !p.l.Note {
			guide = append(guide, p.l.Text)
		}
	}
	slices.Reverse(guide)
	g := *e
	g.guide = guide
	got := m.computeStepsWith(sq, &g)
	a, b := got.end, r.end
	if !got.ok || a.sys != b.sys || a.acts != b.acts || a.races != b.races || a.fails != b.fails || a.leaveAt != b.leaveAt || len(b.stack) >= 2 && len(a.stack) < 2 {
		return stepResult{}, false
	}
	return got, true
}

// 検証のモード。手順の操作に沿って探した手順を使うたびに、起動から探し直して、同じ手順になることを確かめる。違えばpanicする。
var (
	verifyE2EGuide  bool
	e2eGuideChecked atomic.Int64
)

// VerifyE2EGuide は、テストが立てる。
func VerifyE2EGuide(on bool) { verifyE2EGuide = on }

// E2EGuideChecks は、検証のモードで、起動から探し直して比べた回数。テストが、検証が働いたかを見る。
func E2EGuideChecks() int64 { return e2eGuideChecked.Load() }

func (m *Model) checkE2EGuide(sq sequence, e *e2eCtx, got stepResult) {
	want := m.computeStepsWith(sq, e)
	// 起動からの探索は、ふだんの上限で打ち切ることがある。操作に沿った探索は、遷移の一部だけをたどるので、同じ上限で
	// 手順が見つかる。打ち切ったら、上限を大きくして探し直してから比べる
	if !want.ok && want.capped != 0 {
		wide := *e
		wide.limit = maxStepPopsLogged
		want = m.computeStepsWith(sq, &wide)
	}
	e2eGuideChecked.Add(1)
	if a, b := stepResultText(got), stepResultText(want); a != b {
		panic(fmt.Sprintf("the steps found along the operations of the steps without data differ from a search from the launch in scenario %q:\n  along: %s\n  fresh: %s", sq.scen.Name, a, b))
	}
}

// 手順の探索の結果を、比べるための文字列にする。行、カバーしたつながり、受け取った結果の位置。
func stepResultText(r stepResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "ok=%v back=%q", r.ok, r.back)
	for _, l := range r.lines {
		fmt.Fprintf(&b, " | %q note=%v shows=%q result=%q issued=%d recv=%d", l.Text, l.Note, l.Shows, l.Result, l.Issued, l.Recv)
	}
	fmt.Fprintf(&b, " passed=%q", r.passed)
	for _, c := range r.choices {
		w := ""
		if c.when != nil {
			w = c.when.Name
		}
		fmt.Fprintf(&b, " choice=%s/%s@%d,%d,%d,%d", callKey(c.call), w, c.at, c.notes, c.row, c.issued)
	}
	fmt.Fprintf(&b, " end=%s", r.end.key())
	return b.String()
}

// 導き直す手順を区別する鍵と、手順の探索に渡すもの。導き直さないテストケースなら、2つ目がnil。
func (m *Model) e2eKey(sq sequence, p keptPath, r stepResult) (string, *e2eCtx) {
	if !m.inScope(sq.system) {
		return "", nil
	}
	start := setupStart(p.setup, sq.system)
	// テストケースの経路が要るアプリのentityの値（続きの中で読むものも含む）を、シナリオの手順が満たさなければ、
	// その値を作る手順を導き直す（2026-12-26）。シナリオの経路の全部で値が分かれると、シナリオの手順は値を作らない
	ent := m.caseEntityNeeds(sq, p, r, start)
	// 範囲を渡した仕様書では、テスト対象外のsystemの結果をデータから決めないので、setupの続きから導くときと、
	// テストケースの値を作るときだけ導き直す
	if m.scope != nil {
		if start == nil && ent == nil {
			return "", nil
		}
		e := &e2eCtx{m: m, start: start, free: true, ent: ent}
		return fmt.Sprintf("%p\x00%s\x00%s\x00%s", sq.scen, setupID(p.setup), scopeKey(m.scope), needsKey(ent)), e
	}
	if !r.ok && start == nil {
		return "", nil
	}
	// systemの直下の操作から始まるシナリオは、画面を持たないsystemか、setupの続きから導くときだけ導き直す。画面のあるsystemの
	// 起動の操作は、終了のあとに起きるので、setupが無ければ、手順はデータに依らない
	if path := sq.from.Path; len(path) < 3 && (len(path) != 2 || m.Systems[path[0]] == nil || len(m.Systems[path[0]].Screens) > 0 && start == nil) {
		return "", nil
	}
	// meanwhileで指したscenarioが作るstateは、手順のあと、ユースケースのトリガーの直前にできる。手順の中の読み込みは、その前の値を読む。
	skip := map[string]bool{}
	for _, pr := range sq.scen.Priors {
		if pr.Kind == "meanwhile" && m.performs(sq, pr) {
			for k := range m.madeBy(pr, p) {
				skip[k] = true
			}
		}
	}
	e := &e2eCtx{m: m, origin: originByState(p, skip), start: start, ent: ent}
	return fmt.Sprintf("%p\x00%s\x00%s\x00%s", sq.scen, setupID(p.setup), e.signature(), needsKey(ent)), e
}

// テストケースの経路が要るアプリのentityの値。シナリオの手順の終わり（setupの続きから導くときは、setupの終わり）が満たしていれば、nil。
func (m *Model) caseEntityNeeds(sq sequence, p keptPath, r stepResult, start *stepState) []entityNeed {
	sys := m.Systems[sq.system]
	if sys == nil || len(sys.Screens) == 0 {
		return nil
	}
	// 画面が自分で始めたdoの中で初めて読む値だけ。トリガーの中の分岐で読む値は、シナリオの経路の全部から決める（entityNeeds）。
	// トリガーの中で値ごとに分かれても、見えるものが同じならテストケースは1つにまとまり、値を作る手順は要らない
	inDo := map[string]bool{}
	readBefore := map[string]bool{}
	self := false
	for _, ev := range p.trace {
		switch {
		case ev.kind == "self":
			self = true
		case ev.kind == "given" && ev.key != "" && ev.key != "*":
			if self && !readBefore[ev.key] {
				inDo[ev.key] = true
			} else if !self {
				readBefore[ev.key] = true
			}
		}
	}
	if len(inDo) == 0 {
		return nil
	}
	q := p
	q.origin = map[string]map[int]bool{}
	for k, set := range p.origin {
		if inDo[k] {
			q.origin[k] = set
		}
	}
	needs := entityNeedsOf([]keptPath{q}, sys)
	if len(needs) == 0 {
		return nil
	}
	if start == nil && r.ok && entityNeedsMet(needs, r.end) {
		return nil
	}
	return needs
}

// アプリのentityの値を区別する文字列。手順を持っておく鍵に入れる。
func needsKey(needs []entityNeed) string {
	var parts []string
	for _, n := range needs {
		parts = append(parts, n.e.Name+"."+n.sd.Name+"="+strings.Join(n.values, "|"))
	}
	return strings.Join(parts, ",")
}

// E2Eテストのテストケースの手順を、全部、並列に求めて持っておく。手順の探索は、テストケースどうしで独立。
func (m *Model) deriveE2ESteps(seqs []sequence) {
	m.deriveAllSteps()
	type job struct {
		key string
		sq  sequence
		e   *e2eCtx
		r   stepResult // 範囲を渡さない手順。並行の処理には、求めたものを渡す
	}
	var jobs []job
	seen := map[string]bool{}
	for _, sq := range seqs {
		r := m.stepResultOf(sq)
		for _, p := range m.casePaths(sq) {
			for _, q := range append([]keptPath{p}, p.alts...) {
				q.setup = p.setup
				key, e := m.e2eKey(sq, q, r)
				if _, done := m.e2eSteps[key]; e == nil || seen[key] || done {
					continue
				}
				seen[key] = true
				jobs = append(jobs, job{key, sq, e, r})
			}
		}
	}
	results := make([]stepResult, len(jobs))
	ch := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				results[j] = m.e2eCompute(jobs[j].sq, jobs[j].e, jobs[j].r)
			}
		}()
	}
	for j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	if m.e2eSteps == nil {
		m.e2eSteps = map[string]stepResult{}
	}
	for j, jb := range jobs {
		m.e2eSteps[jb.key] = results[j]
		m.noteCappedE2E(jb.sq, results[j])
	}
}

var e2eSigsMu sync.Mutex

// 手順の探索の結果を決めるものを、文字列にする。テスト対象のentryごとに、選べる結果と、選ぶ経路。
// 事前条件のデータ（origin）だけで決まるので、originごとに1回だけ求めて持っておく。テストケースの数だけ呼ばれ、
// 毎回entryの経路を全部見ていたときは、coverage の命令数の1割を、これに使っていた（samples/shop。違うoriginは2056回のうち135）。
// 検証モード（VerifyStepLog）では、持っておいたものを使うたびに求め直して比べる。
func (e *e2eCtx) signature() string {
	key := originKey(e.origin)
	m := e.m
	e2eSigsMu.Lock()
	got, ok := m.e2eSigs[key]
	e2eSigsMu.Unlock()
	if ok {
		if verifyStepLog {
			if fresh := e.computeSignature(); fresh != got {
				panic(fmt.Sprintf("a kept e2e signature differs from a fresh one:\n  kept:  %s\n  fresh: %s", got, fresh))
			}
		}
		return got
	}
	got = e.computeSignature()
	e2eSigsMu.Lock()
	if m.e2eSigs == nil {
		m.e2eSigs = map[string]string{}
	}
	m.e2eSigs[key] = got
	e2eSigsMu.Unlock()
	return got
}

// 事前条件のデータを、区別する文字列にする。stateの宣言は、そのものの同一性で区別する（同じ名前と位置でも、別の宣言は別）。
func originKey(origin map[*syntax.State]map[int]bool) string {
	parts := make([]string, 0, len(origin))
	for st, vals := range origin {
		xs := make([]int, 0, len(vals))
		for x := range vals {
			xs = append(xs, x)
		}
		sort.Ints(xs)
		parts = append(parts, fmt.Sprintf("%p=%v", st, xs))
	}
	sort.Strings(parts)
	return strings.Join(parts, ";")
}

func (e *e2eCtx) computeSignature() string {
	m := e.m
	var b strings.Builder
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if !m.hasContent(sys) {
			continue
		}
		names := make([]string, 0, len(sys.Entries))
		for n := range sys.Entries {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			paths := m.entryPaths(sname, n)
			best := map[string]int{}
			for i, ep := range paths {
				if !e.fits(ep) {
					continue
				}
				if j, ok := best[ep.name]; !ok || betterTrace(ep.trace, paths[j].trace) {
					best[ep.name] = i
				}
			}
			fmt.Fprintf(&b, "%s.%s:", sname, n)
			for _, r := range sortedKeys(best) {
				fmt.Fprintf(&b, "%s=%d,", r, best[r])
			}
			b.WriteString(";")
		}
	}
	return b.String()
}

// E2Eテストで実行するもの1つ（2026-12-24）。2種類だけ。
//   - 呼び出しの文（systemの境界をまたぐcall）
//   - テスト対象外（外部システム）から呼ばれるentry
//
// 画面の遷移と、結果の種類と、failは数えない。数える呼び出しは、利用者の操作か、外から呼ばれるentryのトリガーの中の文と、
// そこから呼ばれるentryの中の、最初の階層だけ。アプリから呼ばれるentryの中の分岐は、サーバーのテスト仕様書が持つ。
//
// 前は、画面の遷移と結果の種類も数え、全部をカバーするいちばん少ないシナリオの組を、候補として出していた。
// 選び方を3回変えても、書く側が選ぶもの（主な流れを、機能ごとに1つ）に近づききらなかった。書く側は意味で選ぶ。
// いまは、カバーされていない呼び出しごとに、それをカバーするシナリオを添えるだけにしている。
type E2ECall struct {
	Key  string
	Kind string // call、entry
	Text string // 呼び出し先（「system.entryかoperation」）。entryなら「system.entry, called from 呼ぶsystem」
	File string
	Line int
	// カバーされていない呼び出しをカバーするシナリオ。ユースケースのトリガー（と、そこから続くdo）で通るものを、失敗を含まないもの、
	// 手順の短いものから3つまで。トリガーで通るものが無ければ、起動からの手順の中で通るもの（InSteps）
	Passers []E2EScenario
	More    int  // Passersに入らなかった数
	InSteps bool // Passersは、起動からの手順の中で通るもの
}

// E2Eテストで実行するシナリオ1つ。
type E2EScenario struct {
	Name  string // 「usecase名.scenario名」
	File  string
	Line  int
	Cases int // E2Eテストのテストケースの数
}

// E2Eテストで実行するシナリオについての報告。coverageの最後の節に出す。
type E2EReport struct {
	Total    int           // 呼び出しの文と、外から呼ばれるentryの数
	Marked   []E2EScenario // e2eの指定を付けたシナリオ
	Unpassed []E2ECall     // 指定を付けたシナリオのどれも通らないもの。どのシナリオでも通らないものを除く
	Never    []E2ECall     // どのシナリオでも通らないもの
	Empty    []E2EScenario // 指定を付けたが、E2Eテストとして実行可能な経路が無いシナリオ
	// 画面も、アクターの操作（直下のon）も持つsystemが無い（サーバーだけを書き、呼ぶ側は外部システム）。
	// E2Eテストは、呼ぶ側の代わりにテストがentryを呼ぶ形になる。
	NoCaller bool
}

// 全部の呼び出しの文と、外から呼ばれるentry。furumospecに書いた順。
func (m *Model) e2eCalls() []E2ECall {
	var out []E2ECall
	seen := map[string]bool{}
	add := func(c E2ECall) {
		if !seen[c.Key] {
			seen[c.Key] = true
			out = append(out, c)
		}
	}
	var walk func(items []syntax.Item, sc scope, level int, procs map[*syntax.Process]bool)
	walk = func(items []syntax.Item, sc scope, level int, procs map[*syntax.Process]bool) {
		for _, it := range statements(items) {
			switch it := it.(type) {
			case *syntax.When:
				walk(it.Body, sc, level, procs)
			case *syntax.Tx:
				walk(it.Body, sc, level, procs)
			case *syntax.Call:
				switch {
				case it.Self:
				case it.Inline:
					walk(it.Body, sc, level, procs)
				case len(it.Target) == 1:
					var p *syntax.Process
					for _, scr := range sc.sys.chain(sc.screen) {
						if q := scr.Processes[it.Target[0]]; q != nil && p == nil {
							p = q
						}
					}
					if p == nil {
						p = sc.sys.Processes[it.Target[0]]
					}
					if p != nil && !procs[p] {
						procs[p] = true
						walk(p.Body, sc, level, procs)
					}
					walk(it.Body, sc, level, procs)
				case len(it.Target) == 2:
					file, line := it.Pos()
					add(E2ECall{Key: callKey(it), Kind: "call", Text: strings.Join(it.Target, "."), File: file, Line: line})
					whens, rest := m.splitCall(it, sc)
					if level == 0 && m.entryCall(it) {
						if body, _, esc, ok := m.trigger(it.Target); ok {
							walk(body, esc, 1, map[*syntax.Process]bool{})
						}
					}
					for _, wn := range whens {
						walk(wn.Body, sc, level, procs)
					}
					walk(rest, sc, level, procs)
				}
			}
		}
	}
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		if !m.hasContent(sys) {
			continue
		}
		var starts [][]string
		for _, n := range sortedKeys(sys.Triggers) {
			starts = append(starts, []string{sname, n})
		}
		for _, scr := range sortedKeys(sys.Screens) {
			for _, n := range sortedKeys(sys.Screens[scr].Triggers) {
				starts = append(starts, []string{sname, scr, n})
			}
		}
		for _, n := range sortedKeys(sys.Entries) {
			e := sys.Entries[n]
			if m.hasContent(m.Systems[e.By]) {
				continue // 外部システムでないsystemから呼ばれるentry。呼び出す側のトリガーから数える
			}
			starts = append(starts, []string{sname, n})
			file, line := e.Pos()
			add(E2ECall{Key: entryKey(sname, n), Kind: "entry", Text: sname + "." + n + ", called from " + e.By, File: file, Line: line})
		}
		for _, path := range starts {
			if body, _, sc, ok := m.trigger(path); ok {
				walk(body, sc, 0, map[*syntax.Process]bool{})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].File != out[j].File {
			return out[i].File < out[j].File
		}
		return out[i].Line < out[j].Line
	})
	return out
}

func entryKey(sys, entry string) string { return "entry@" + sys + "." + entry }

// 経路の中で、カバーした呼び出しの文と、その成功の結果と、画面への遷移の鍵。maxDepthは、entryの中を続けて読んだ深さの上限
// （0なら、トリガーの文だけ）。E2Eテストの報告は、呼び出しの文の鍵だけを使う。
func passedIn(trace []traceEvent, maxDepth int) []string {
	var out []string
	type open struct {
		count bool
		entry bool
		ev    traceEvent
	}
	var stack []open
	depth := 0
	for _, ev := range trace {
		switch ev.kind {
		case "note":
			if ev.file != "" {
				out = append(out, posKey("go", ev.file, ev.line))
			}
		case "call":
			o := open{count: ev.file != "" && depth <= maxDepth, entry: ev.entry, ev: ev}
			if o.count {
				out = append(out, posKey("call", ev.file, ev.line))
			}
			stack = append(stack, o)
			if ev.entry {
				depth++
			}
		case "return":
			if len(stack) == 0 {
				continue
			}
			o := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if o.entry {
				depth--
			}
			if o.count && !ev.fail && ev.label != "" && !ev.cancelled {
				out = append(out, posKey("result", o.ev.file, o.ev.line)+"@"+ev.label)
			}
		}
	}
	return out
}

// シナリオ1つが、E2Eテストのテストケースで通るもの。passedは、起動からの手順も含めて通るもの。startは、ユースケースのトリガー（と、そこから続くdo）で通るもの。
type e2eScen struct {
	sq     sequence
	passed map[string]bool
	start  map[string]bool
	cases  int
	steps  int // 手順の行の数（最初のテストケース）
	fails  int // 失敗の数。テストケースのうち、いちばん少ないもの
}

// E2Eテストの仕様書に載りうるシナリオごとに、通るものを求める。
// takeがfalseを返すシナリオは、求めない。
func (m *Model) e2eScenarios(take func(sq sequence) bool) []e2eScen {
	var out []e2eScen
	seen := map[*syntax.Scenario]bool{}
	var seqs []sequence
	for _, sq := range m.seqs {
		if take(sq) {
			seqs = append(seqs, sq)
		}
	}
	m.deriveE2ESteps(seqs)
	for _, sq := range seqs {
		if m.calledInside(sq.from) || seen[sq.scen] {
			continue
		}
		seen[sq.scen] = true
		es := e2eScen{sq: sq, passed: map[string]bool{}, start: map[string]bool{}}
		if len(sq.from.Path) == 2 {
			if sys := m.Systems[sq.from.Path[0]]; sys != nil && sys.Entries[sq.from.Path[1]] != nil {
				k := entryKey(sq.from.Path[0], sq.from.Path[1])
				es.passed[k], es.start[k] = true, true
			}
		}
		// 数えるのは、E2Eテストの仕様書に載るテストケース（まとめたあとに残る経路）だけ。まとめて消えた経路でカバーした呼び出しを、
		// カバーしたと数えない。数えると、どのテストケースにも載らない呼び出し（決済の代金の解放）を、カバーしたと報告する。
		for _, c := range m.casesOf(sq) {
			p, sr, _ := m.casePath(sq, c.p)
			es.cases++
			for _, k := range sr.passed {
				es.passed[k] = true
			}
			for _, k := range passedIn(p.trace, 1) {
				es.passed[k], es.start[k] = true, true
			}
			fails := 0
			for _, l := range sr.lines {
				if l.Note && strings.Contains(l.Text, "エラー") {
					fails++
				}
			}
			for _, ev := range p.trace {
				if ev.fail {
					fails++
				}
			}
			if es.cases == 1 {
				es.steps, es.fails = len(sr.lines), fails
			} else if fails < es.fails {
				es.fails = fails
			}
		}
		out = append(out, es)
	}
	return out
}

func (m *Model) e2eScenarioOf(es e2eScen) E2EScenario {
	file, line := es.sq.scen.Pos()
	return E2EScenario{Name: es.sq.usecase.Name + "." + es.sq.scen.Name, File: file, Line: line, Cases: es.cases}
}

// E2Eテストで実行するシナリオについての報告を作る。範囲を渡したときは、作らない（指定は、E2Eテストの仕様書にだけ効く）。
func (m *Model) E2E() *E2EReport {
	if m.scope != nil || len(m.seqs) == 0 {
		return nil
	}
	calls := m.e2eCalls()
	// 指定のあるシナリオを先に求める。指定の無いシナリオは、指定のあるシナリオが通らない呼び出しを、通りうるものだけ求める
	// （カバーされていない呼び出しをカバーするシナリオの名前を出すため）。通りうるかは、E2Eテストに合わせて導き直す前の経路と手順で見る。
	// 前は、全部のシナリオについて、E2Eテストの手順を導き直していて、coverage が check の2倍かかった（2026-12-24）。
	scens := m.e2eScenarios(func(sq sequence) bool { return sq.scen.E2E || e2eAll })
	got := map[string]bool{}
	for _, es := range scens {
		if es.cases > 0 {
			for k := range es.passed {
				got[k] = true
			}
		}
	}
	scens = append(scens, m.e2eScenarios(func(sq sequence) bool {
		if sq.scen.E2E || e2eAll {
			return false
		}
		var keys []string
		if len(sq.from.Path) == 2 {
			keys = append(keys, entryKey(sq.from.Path[0], sq.from.Path[1]))
		}
		keys = append(keys, m.stepResultOf(sq).passed...)
		for _, p := range sq.all {
			keys = append(keys, passedIn(p.trace, 1)...)
		}
		for _, k := range keys {
			if !got[k] {
				return true
			}
		}
		return false
	})...)
	r := &E2EReport{Total: len(calls), NoCaller: true}
	for _, sys := range m.Systems {
		r.NoCaller = r.NoCaller && len(sys.Screens) == 0
		for _, t := range sys.Triggers {
			_, on := t.(*syntax.On)
			r.NoCaller = r.NoCaller && !on
		}
	}
	passable, marked := map[string]bool{}, map[string]bool{}
	for _, es := range scens {
		if es.cases == 0 {
			if es.sq.scen.E2E {
				r.Marked = append(r.Marked, m.e2eScenarioOf(es))
				r.Empty = append(r.Empty, m.e2eScenarioOf(es))
			}
			continue
		}
		for k := range es.passed {
			passable[k] = true
			if es.sq.scen.E2E {
				marked[k] = true
			}
		}
		if es.sq.scen.E2E {
			r.Marked = append(r.Marked, m.e2eScenarioOf(es))
		}
	}
	// 通すシナリオの並び。失敗を含まないもの、手順の短いもの、furumospecに書いた順。
	order := make([]int, len(scens))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		x, y := scens[order[a]], scens[order[b]]
		if (x.fails == 0) != (y.fails == 0) {
			return x.fails == 0
		}
		return x.steps < y.steps
	})
	for _, c := range calls {
		switch {
		case !passable[c.Key]:
			r.Never = append(r.Never, c)
		case !marked[c.Key]:
			var start, steps []E2EScenario
			for _, i := range order {
				es := scens[i]
				switch {
				case es.cases == 0:
				case es.start[c.Key]:
					start = append(start, m.e2eScenarioOf(es))
				case es.passed[c.Key]:
					steps = append(steps, m.e2eScenarioOf(es))
				}
			}
			list := start
			if len(list) == 0 {
				list, c.InSteps = steps, true
			}
			if len(list) > 3 {
				c.More = len(list) - 3
				list = list[:3]
			}
			c.Passers = list
			r.Unpassed = append(r.Unpassed, c)
		}
	}
	return r
}

// e2eの指定を、E2Eテストの仕様書に載らないscenarioに書いたら、エラーにする。
// 外部システムでないsystemから呼ばれるentryをユースケースのトリガーにしたusecaseは、サーバーのテスト仕様書が持つ。E2Eテストでは、呼び出す側のusecaseが通る。
func (m *Model) checkE2EMarks() {
	for _, sq := range m.seqs {
		if !sq.scen.E2E || !m.calledInside(sq.from) {
			continue
		}
		e := m.Systems[sq.from.Path[0]].Entries[sq.from.Path[1]]
		m.errf(sq.scen, "scenario %q is marked e2e, but its usecase starts from entry %q, which system %q calls. the e2e scenario-test spec does not list it: the usecases of %q cover it. remove e2e, and mark a scenario of the caller instead", sq.scen.Name, strings.Join(sq.from.Path, "."), e.By, e.By)
	}
}

// stateの宣言を、名前の順に並べる。出力の順を決めるのに使う。
func sortedStates(m map[*syntax.State]map[int]bool) []*syntax.State {
	out := make([]*syntax.State, 0, len(m))
	for st := range m {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// 呼び出しの結果wnを返すentryの経路のうち、テストケースの事前条件のデータと重なるものから、1本を選ぶ。
// externalの値（時間で切れる）でしか通れない経路は、ほかに無いときだけ選ぶ。同じなら、betterTrace。
// 2つ目の戻り値は、その結果を返す経路が、1本でもあるか。
func (e *e2eCtx) pick(c *syntax.Call, wn *syntax.When) (*entryPath, bool) {
	paths := e.m.entryPaths(c.Target[0], c.Target[1])
	var best *entryPath
	bestExt := false
	returns := false
	for i := range paths {
		ep := &paths[i]
		if ep.name != wn.Name {
			continue
		}
		returns = true
		if !e.fits(*ep) {
			continue
		}
		ext := e.needsExternal(*ep)
		if best == nil || bestExt && !ext || ext == bestExt && betterTrace(ep.trace, best.trace) {
			best, bestExt = ep, ext
		}
	}
	return best, returns
}

// 経路が、どれかのstateで、externalの値でしか通れないか。
func (e *e2eCtx) needsExternal(ep entryPath) bool {
	for st, set := range ep.origin {
		if _, only := e.externalNeed(st, set); only {
			return true
		}
	}
	return false
}

// 経路の事前条件のデータsetのうち、テストケースの事前条件のデータと重なるものが、全部externalの値か。
// 全部externalなら、その値のdescribeを返す。
func (e *e2eCtx) externalNeed(st *syntax.State, set map[int]bool) ([]string, bool) {
	have, limited := e.origin[st]
	var texts []string
	for i, v := range st.Values {
		if !set[i] || limited && len(have) > 0 && !have[i] {
			continue
		}
		if !externalValue(v) {
			return nil, false
		}
		texts = append(texts, orName(describeOf(v), v.Name))
	}
	return texts, len(texts) > 0
}

// E2Eテストのテストケースで、手順の中で呼び出したentryが変えたサーバーのデータ。stateの宣言ごとに、最後に変えた値の番号。
// その値を、トリガーの経路が事前条件のデータとして読むなら、手順が作るものなので、事前条件に書かない。
func (m *Model) stepWrites(sq sequence, p keptPath, sr stepResult) map[*syntax.State]int {
	_, e := m.e2eKey(sq, p, sr)
	if e == nil {
		return nil
	}
	return m.replay(e, p, m.replayChoices(p, sr), sr.cancelPick).written
}

// 経路が、終わったときに変えてあるstateと、その値の番号。同じstateを続けて変えたときは、最後の値。
// 値に入ると、その値の中のstateも決まる。moveに書いた値（{ 方法 = カード }）か、書いていなければ初期値（最初の値）。
func traceWrites(trace []traceEvent, vars map[string]*fvar) map[*syntax.State]int {
	out := map[*syntax.State]int{}
	for _, ev := range trace {
		if ev.kind != "move" || ev.many || ev.key == "" {
			continue
		}
		v := vars[ev.key]
		if v == nil || v.many {
			continue
		}
		i := valueIndex(v.st, ev.moved)
		if i == absent {
			continue
		}
		out[v.st] = i
		writeInits(out, v.st.Values[i], ev.inits)
	}
	return out
}

// 値valに入ったときの、中のstateの値。決めた値か初期値。中の中も（{ 商品の有無 = あり { 注文可否 = 注文不可 } }）。
func writeInits(out map[*syntax.State]int, val *syntax.Value, inits []syntax.Init) {
	for _, it := range val.Items {
		inner, ok := it.(*syntax.State)
		if !ok || len(inner.Values) == 0 {
			continue
		}
		init := 0
		var deeper []syntax.Init
		for _, in := range inits {
			if in.Name == inner.Name {
				if x := valueIndex(inner, in.Value); x != absent {
					init, deeper = x, in.Inner
				}
			}
		}
		out[inner] = init
		writeInits(out, inner.Values[init], deeper)
	}
}

// E2Eテストのテストケースの手順を、探索の上限で打ち切ったために導けなかったなら、覚えておく。
// 打ち切ったものは、探し尽くして導けなかったもの（E2Eテストとして実行不可能）と同じに、E2Eテストの仕様書には載せない。
// 導けないとは限らないので、checkが、シナリオごとに数を報告する（checkCappedE2E）。
func (m *Model) noteCappedE2E(sq sequence, r stepResult) {
	if r.ok || r.capped == 0 {
		return
	}
	if m.e2eCapped == nil {
		m.e2eCapped = map[*syntax.Scenario]int{}
	}
	m.e2eCapped[sq.scen]++
	m.e2eCapLimit = r.capped
}

// E2Eテストのテストケースで、手順の中の entry が書いた値と、ユースケースのトリガーの経路が読む値が合わずに、載せなかったもの。
// 経路ごと。keyは経路を区別する（続きを除いた経路も、同じものとして数える）。
type e2eDrop struct {
	key  string
	st   *syntax.State
	read map[int]bool
	left int
	// leftが-1のとき、手順の中の呼び出しが、書く前に読んだ値（始める前の値）
	start map[int]bool
	// データに合う手順を探し直した結果（stepResult.agreeSearch）
	search int
}

var e2eDropMu sync.Mutex

// 経路を区別する鍵。続きを除いた経路は、もとの経路と同じ並びを指すので、同じ鍵になる。
func dropKey(p keptPath) string {
	k := setupID(p.setup)
	if len(p.trace) > 0 {
		k = fmt.Sprintf("%p\x00%s", &p.trace[0], k)
	}
	return k
}

func (m *Model) noteDroppedE2E(sq sequence, p keptPath, st *syntax.State, read map[int]bool, left int, start map[int]bool, search int) {
	e2eDropMu.Lock()
	defer e2eDropMu.Unlock()
	if m.e2eDropped == nil {
		m.e2eDropped = map[*syntax.Scenario][]e2eDrop{}
	}
	k := dropKey(p)
	for _, d := range m.e2eDropped[sq.scen] {
		if d.key == k {
			return
		}
	}
	m.e2eDropped[sq.scen] = append(m.e2eDropped[sq.scen], e2eDrop{key: k, st: st, read: read, left: left, start: start, search: search})
}

// 載せなかったテストケースを、シナリオごとに1回警告する。経路の検査はそのテストケースを通ったと数えるが、E2Eテストでは、
// 導いた手順のあとにトリガーを起こしても、経路の分岐に入らない。前は、黙って載せなかった。
// 書く側が e2e のブロックの case で外した経路は、警告しない（e2e の条件を調べるときにも、テストケースを作るので、覚えてある）。
func (m *Model) checkDroppedE2E() {
	seen := map[*syntax.Scenario]bool{}
	for _, sq := range m.seqs {
		drops := m.e2eDropped[sq.scen]
		if len(drops) == 0 || seen[sq.scen] || !m.listed(sq.scen) {
			continue
		}
		seen[sq.scen] = true
		if len(sq.scen.E2EBlocks) > 0 {
			kept := map[string]bool{}
			for _, q := range m.casePaths(sq) {
				kept[dropKey(q)] = true
			}
			var in []e2eDrop
			for _, d := range drops {
				if kept[d.key] {
					in = append(in, d)
				}
			}
			drops = in
		}
		if len(drops) == 0 {
			continue
		}
		d := drops[0]
		names := func(set map[int]bool) string {
			var out []string
			for i, v := range d.st.Values {
				if set[i] {
					out = append(out, fmt.Sprintf("%q", v.Name))
				}
			}
			return strings.Join(out, " or ")
		}
		var left string
		if d.left >= 0 {
			left = fmt.Sprintf("leave it %q", d.st.Values[d.left].Name)
		} else {
			// 手順は書いていないが、手順の中の呼び出しが、始める前の値として別の値を読む
			left = "read it as " + names(d.start) + " before the trigger, and do not change it"
		}
		// データに合う手順を探し直したテストケースがあれば、その結果を書く。上限で打ち切ったものが1つでもあれば、
		// setup で手順を示せば載る見込みがあるので、そちらを書く
		var search string
		capped, exhausted := 0, false
		for _, x := range drops {
			if x.search > 0 {
				capped = x.search
			} else if x.search < 0 {
				exhausted = true
			}
		}
		if capped > 0 {
			search = fmt.Sprintf(" furumo searched up to %d states for steps that agree with the data and found none. write setup to give the steps.", capped)
		} else if exhausted {
			search = " no steps agree with the data."
		}
		entity := m.entityNameOf(d.st)
		reads := fmt.Sprintf("reads entity %q state %q as %s, but the steps %s", entity, d.st.Name, names(d.read), left)
		if d.st.Name == syntax.ExistState {
			// 存在するかは、隠れた state の名前を出さない
			exists := func(i int) string {
				if d.st.Values[i].Name == syntax.ExistYes {
					return "existing"
				}
				return "not existing"
			}
			read, after := "", "read it differently before the trigger, and do not change it"
			for i := range d.read {
				read = exists(i)
			}
			if d.left >= 0 {
				after = "leave it " + exists(d.left)
			}
			reads = fmt.Sprintf("reads the record of entity %q as %s, but the steps %s", entity, read, after)
		}
		m.notefE2E(sq.scen, sq.scen, 0, "scenario %q: the steps derived for it and its path disagree. on the path, the trigger %s. the e2e test spec leaves out %d test case(s) like this.%s to test these paths end to end, write the operation of another actor that makes the value with meanwhile. if they are tested only in the app and server specs, write the reason with @note in the scenario", sq.scen.Name, reads, len(drops), search)
	}
}

// stateを持つentityの名前。見つからなければ""。
func (m *Model) entityNameOf(st *syntax.State) string {
	for _, sn := range sortedKeys(m.Systems) {
		for _, en := range sortedKeys(m.Systems[sn].Entities) {
			for _, it := range m.Systems[sn].Entities[en].Items {
				if it == st {
					return en
				}
			}
		}
	}
	return ""
}

func (m *Model) checkCappedE2E() {
	seen := map[*syntax.Scenario]bool{}
	for _, sq := range m.seqs {
		n := m.e2eCapped[sq.scen]
		if n == 0 || seen[sq.scen] {
			continue
		}
		seen[sq.scen] = true
		m.notefE2E(sq.scen, sq.scen, 0, "%d e2e test case(s) of scenario %q are left out of the e2e test spec because the search for their steps stopped after %d states. they may still be possible to set up by running the systems together", n, sq.scen.Name, m.e2eCapLimit)
	}
}

// E2Eテストで、続き（戻った画面の読み込み直しなど。tailAt より後）が読む値が、どの値になっているはずか。stateごとの値と、
// 書いたキー。トリガーの経路が続きより前に書いた値と、meanwhile で指したシナリオが書いた値（ユースケースのトリガーの直前に行う）。
// 同じ種類のentityは、同じレコードとみなす（E2Eテストの規則）ので、キーではなくstateで持つ。meanwhile の値は、キーを持たない。
type contWrite struct {
	idx int
	key string
}

func (m *Model) contWrites(sq sequence, p keptPath) map[*syntax.State]contWrite {
	out := map[*syntax.State]contWrite{}
	for _, pr := range sq.scen.Priors {
		if pr.Kind != "meanwhile" || !m.performs(sq, pr) {
			continue
		}
		if ps := m.priorSeq(pr); ps != nil {
			for st, value := range produced(ps) {
				if i := valueIndex(st, value); i != absent {
					out[st] = contWrite{idx: i}
				}
			}
		}
	}
	for _, ev := range p.trace[:min(p.tailAt, len(p.trace))] {
		if ev.kind != "move" || ev.many || ev.key == "" {
			continue
		}
		v := p.vars[ev.key]
		if v == nil || v.many {
			continue
		}
		if i := valueIndex(v.st, ev.moved); i != absent {
			out[v.st] = contWrite{idx: i, key: ev.key}
		}
	}
	return out
}

// 続きで読むキーの、事前条件のデータが、contWrites の値と合うか。書いたキーそのものは、書く前の値を読むので、見ない。
func (m *Model) contConsistent(sq sequence, p keptPath) bool {
	ws := m.contWrites(sq, p)
	for k, set := range p.origin {
		v := p.vars[k]
		if v == nil || v.many {
			continue
		}
		if w, ok := ws[v.st]; ok && k != w.key && tailRead(p, k) && !set[w.idx] {
			return false
		}
	}
	return true
}

// キーを、続き（tailAt より後）で読んでいるか。続きの候補のあいだで、事前条件のデータが違えば、続きで読んでいる。
// 候補は、tailAt より前が同じ経路なので、違いは続きから来る。
func tailRead(p keptPath, key string) bool {
	if len(p.alts) < 2 {
		return false
	}
	first := p.alts[0].origin[key]
	for _, a := range p.alts[1:] {
		set := a.origin[key]
		if len(set) != len(first) {
			return true
		}
		for x := range set {
			if !first[x] {
				return true
			}
		}
	}
	return false
}

// 待つのをやめた呼び出しの呼び出し先が、処理を終えて書く値。データに合う結果を、成功の結果から書いた順に探す。
// 範囲を渡した仕様書（free）では、データから決めないので、何も書かない。
func (e *e2eCtx) cancelWrites(ch stepChoice) map[*syntax.State]int {
	if e.free {
		return nil
	}
	for _, wn := range ch.others {
		if best, _ := e.pick(ch.call, wn); best != nil {
			return best.writes
		}
	}
	return nil
}

// 手順の探索のゴールに、データの食い違いの判定（agrees）を入れるか。
func (e *e2eCtx) agreeing() bool { return e != nil && !e.free && !e.loose && e.origin != nil }

// データの食い違う手順を見つけたあとに、データに合う手順を探し直す上限（取り出す状態の数）。題材で見つかったものは、どれも20以内
// （pos の 07、08 の4つ）。上限を200にすると、ネットショップの見本の coverage の命令数が13%増えた（データに合う手順の無い3件が、上限まで探す）。
const agreeSearchPops = 20
