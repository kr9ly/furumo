package model

import (
	"maps"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// テスト仕様書の手順ごとの、操作を受けた画面の1回と、操作のあとに表示に戻った画面（2026-12-29）。
// 入力欄の値は画面の1回のあいだ残り、開き直すと空になる。値の層が、入れる操作の行をどこに足すか、戻ったときに何が
// 表示されているかを決めるのに使う。
//
// 手順の番号は、テスト仕様書の手順の列の、番号を振った行の番号（1から）。条件の行と、事前条件に回す呼び出しの結果の行は数えない。
// 行は4つの所から来る。setup の行（展開した行は、導いた手順と指したシナリオのトリガー）、起動からユースケースのトリガーの前まで
// 導いた手順の行、ユースケースのトリガーの行、そのあとに挟まる操作の行。どれも通して数える。

// 手順1つの時点で、操作を受けた画面と、その画面の1回（開いた手順の番号）。
type stepScreen struct {
	screen string // 画面の名前（syntax.Screen.Name）。画面の操作でなければ ""
	// その画面を開いた（積んだ、置き換えた、アプリを起動して表示した）手順の番号。開き直すと変わる。
	// 最初の手順より前から開いていた画面（setup を1行で書いたあとの画面など）は 0
	opened int
}

// 手順1つの操作のあと、表示に戻った画面（隠れていて、go back か入れ子の画面への go で戻った）。戻っていなければ空。
// 入れ子の画面は、初めて表示したときも入れる（入れた値が無ければ、戻ったときの文は出ない）。
type stepReturn struct {
	screens []stepScreen
}

// 手順1つの、画面について分かること。before は操作の前の画面のスタック、after は操作のあとのスタック。
// known が false の行（setup を1行で書いた行、導けなかった行）は、画面が分からない。
type rowFrames struct {
	known         bool
	scr           string
	before, after []stepFrame
	nested        []string    // 操作のあとに表示した入れ子の画面（経路の記録から求めた行だけ。導いた手順の行は on から求める）
	calls         [][2]string // 導いた手順の行で、その操作の中で呼んだ呼び出し先（lineScreen.calls）。経路の記録から求めた行は nil
}

// 導いた手順の行（l の操作の行）を、行ごとの画面にする。after は、次の操作の行の操作の前のスタック。最後の行は end のスタック。
func linesFrames(lines []stepLine, end []stepFrame) []rowFrames {
	var out []rowFrames
	for i, l := range lines {
		if l.Note || l.Silent {
			continue
		}
		after := end
		for _, n := range lines[i+1:] {
			if !n.Note && !n.Silent {
				after = n.at.frames()
				break
			}
		}
		var calls [][2]string
		if l.at != nil {
			calls = l.at.calls
		}
		out = append(out, rowFrames{known: true, scr: l.at.screen(), before: l.at.frames(), after: after, calls: calls})
	}
	return out
}

func (a *lineScreen) frames() []stepFrame {
	if a == nil {
		return nil
	}
	return a.stack
}

func (a *lineScreen) screen() string {
	if a == nil {
		return ""
	}
	return a.scr
}

// 手順ごとの画面の1回を求めるか。入力欄のあるfurumospecだけ（2026-12-29）。入力欄の値が残るかを決めるのにだけ使うので、
// 入力欄が無ければ求めない。求めると、ネットショップの見本の check の命令数が0.3%増えていた。テストは allScreens で求める
func (m *Model) wantsScreens() bool { return len(m.inputs) > 0 || allScreens }

// 入力欄が無くても、手順ごとの画面の1回を求める。テストが立てる（e2eAll と同じ形）
var allScreens bool

// 入力欄に入れる値のデータ項目の名前。名前を解決できなければ、書いた名前。
func (m *Model) inputItemName(in *syntax.Input) string {
	if i, ok := m.inputs[in]; ok {
		return m.vals.items[i].name
	}
	return strings.Join(in.Item, ".")
}

// 経路の記録の from から to の前までの、ユースケースのトリガーを受けた system の画面の遷移と、画面の state の変更を、
// スタック stack に当てる。手順の探索と同じ処理（stepper の open、leaveTop、nested）で当てるので、新しく開いた画面は
// 初期値と新しい番号を持ち、離れた画面には leave to が当たる。表示した入れ子の画面も返す。stack は書き換えない。
func (m *Model) traceFrames(sys string, trace []traceEvent, from, to int, stack []stepFrame) ([]stepFrame, []string) {
	s := m.Systems[sys]
	if s == nil {
		return stack, nil
	}
	sp := &stepper{m: m, sys: s}
	// 写した先で書く。表は、書く前に mut で写す
	stack = append([]stepFrame(nil), stack...)
	for i := range stack {
		stack[i].own = false
	}
	top := func() *stepFrame {
		if len(stack) == 0 {
			return nil
		}
		return &stack[len(stack)-1]
	}
	// 入れ子の画面を表示する。親の画面の値を、その画面を含む値にする（stepper の go と同じ）
	showNested := func(target *Screen) {
		f := top()
		if f == nil {
			return
		}
		for sl := target.In; sl.State != nil; sl = m.nest[sl.State] {
			key := valKey(sp.screenOfState(sl.State), sl.State.Name)
			if f.vals[key] == sl.Value {
				continue
			}
			sp.nested(f, sl.State, f.vals[key], false)
			f.mut()
			f.vals[key] = sl.Value
			sp.nested(f, sl.State, sl.Value, true)
		}
	}
	var nested []string
	for _, ev := range trace[from:to] {
		if ev.inner || ev.from != sys {
			continue
		}
		if ev.kind == "move" && ev.state != nil {
			f := top()
			owner := m.screenOfState(s, ev.state)
			if f == nil || owner == nil || owner.Def == nil {
				continue
			}
			key := valKey(owner.Def.Name, ev.state.Name)
			cur, ok := f.vals[key]
			if !ok {
				continue // 表示していない画面の state
			}
			if cur != ev.moved {
				sp.nested(f, ev.state, cur, false)
			}
			f.mut()
			f.vals[key] = ev.moved
			if idx := valueIndex(ev.state, ev.moved); idx != absent {
				if cur != ev.moved {
					sp.nested(f, ev.state, ev.moved, true)
				}
				sp.inits(f, ev.state, idx, ev.inits)
			}
			continue
		}
		if ev.kind != "note" || ev.went == nil {
			continue
		}
		g := ev.went
		switch g.To {
		case "screen":
			target := s.Screens[g.Screen]
			if g.Mode == "" && target != nil && target.Def != nil && s.topOf(target) != target {
				nested = append(nested, g.Screen)
				showNested(target)
				continue
			}
			switch g.Mode {
			case "replace":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			case "reset":
				stack = nil
			case "push":
				sp.leaveTop(top())
			}
			stack = append(stack[:len(stack):len(stack)], sp.open(g.Screen))
		case "back":
			if g.Screen != "" {
				if target := s.Screens[g.Screen]; target != nil {
					topName := s.topOf(target).Def.Name
					for j := len(stack) - 2; j >= 0; j-- {
						if stack[j].scr == topName {
							stack = stack[:j+1]
							break
						}
					}
					if topName != g.Screen {
						nested = append(nested, g.Screen)
						showNested(target)
					}
				}
				continue
			}
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		default:
			stack = nil
		}
	}
	return stack, nested
}

// 行ごとの画面から、手順ごとの画面の1回と、表示に戻った画面と、操作のあとに表示している画面の1回を作る。
// 添字は手順の番号から1を引いたもの。
func stepScreensOf(rows []rowFrames) ([]stepScreen, []stepReturn, []stepScreen) {
	opened := framesOpened(rows)
	screens := make([]stepScreen, len(rows))
	returns := make([]stepReturn, len(rows))
	afters := make([]stepScreen, len(rows))
	for i, r := range rows {
		if !r.known {
			continue
		}
		if r.scr != "" && len(r.before) > 0 {
			screens[i] = stepScreen{screen: r.scr, opened: opened[r.before[len(r.before)-1].id]}
		}
		if len(r.after) == 0 {
			continue
		}
		top := r.after[len(r.after)-1]
		afters[i] = stepScreen{screen: top.scr, opened: opened[top.id]}
		var back []stepScreen
		var was *stepFrame
		for j := range r.before {
			if r.before[j].id == top.id {
				was = &r.before[j]
			}
		}
		// 操作の前にあって、上に画面が積まれていた画面が、いちばん上に戻った
		if was != nil && r.before[len(r.before)-1].id != top.id {
			back = append(back, stepScreen{screen: top.scr, opened: opened[top.id]})
		}
		// 入れ子の画面。操作の前から開いていた画面の中で、操作のあとに表示している入れ子の画面のうち、前は表示していなかったもの
		if was != nil {
			add := func(name string) {
				ss := stepScreen{screen: name, opened: opened[top.id]}
				for _, b := range back {
					if b == ss {
						return
					}
				}
				back = append(back, ss)
			}
			for name := range top.on {
				if !was.on[name] {
					add(name)
				}
			}
			for _, name := range r.nested {
				add(name)
			}
		}
		sortStepScreens(back)
		returns[i] = stepReturn{screens: back}
	}
	return screens, returns, afters
}

// 行ごとの画面から、手順ごとの、操作のあとに表示している画面の全部（rowsAt の shown）と、操作の前とあとの、
// いちばん上の画面の state の値（rowsAt の valsBefore と valsAfter）を作る。添字は手順の番号から1を引いたもの。
// 値のマップは写して持つ（手順の探索の画面の表は、写した元と共有していることがある）。
func stepShownOf(rows []rowFrames) (shown [][]stepScreen, before, after []map[string]string) {
	opened := framesOpened(rows)
	shown = make([][]stepScreen, len(rows))
	before = make([]map[string]string, len(rows))
	after = make([]map[string]string, len(rows))
	for i, r := range rows {
		if !r.known {
			continue
		}
		if len(r.before) > 0 {
			before[i] = maps.Clone(r.before[len(r.before)-1].vals)
		}
		if len(r.after) == 0 {
			continue
		}
		top := r.after[len(r.after)-1]
		after[i] = maps.Clone(top.vals)
		list := []stepScreen{{screen: top.scr, opened: opened[top.id]}}
		var inner []stepScreen
		for name := range top.on {
			inner = append(inner, stepScreen{screen: name, opened: opened[top.id]})
		}
		sortStepScreens(inner)
		shown[i] = append(list, inner...)
	}
	return shown, before, after
}

// vals（rowsAt の valsBefore か valsAfter の1つ）のうち、画面 screen の state の値。state の名前から値の名前。
func screenVals(vals map[string]string, screen string) map[string]string {
	out := map[string]string{}
	for k, v := range vals {
		if scr, state, ok := strings.Cut(k, "\x00"); ok && scr == screen {
			out[state] = v
		}
	}
	return out
}

// 画面の1回の番号から、開いた手順の番号（1から。最初の手順より前から開いていた画面は0）。
func framesOpened(rows []rowFrames) map[int64]int {
	opened := map[int64]int{}
	for i, r := range rows {
		if !r.known {
			continue
		}
		for _, f := range r.before {
			if _, ok := opened[f.id]; !ok {
				opened[f.id] = i // 操作の前からあった。前の行の操作が開いた（最初の行なら0）
			}
		}
		for _, f := range r.after {
			if _, ok := opened[f.id]; !ok {
				opened[f.id] = i + 1
			}
		}
	}
	return opened
}

func sortStepScreens(list []stepScreen) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].screen < list[j-1].screen; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// ユースケースのトリガーかそのあとに挟まる操作を受けた画面の名前。systemの直下の操作なら ""。
func (m *Model) onScreen(sys string, on *syntax.On) string {
	s := m.Systems[sys]
	if s == nil || on == nil {
		return ""
	}
	for name, scr := range s.Screens {
		for _, t := range scr.Triggers {
			if t == syntax.Item(on) {
				return name
			}
		}
	}
	return ""
}
