package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面遷移の索引（screenIndex）で求めた結果を、索引を使わない求め方と比べる。
// 索引を使わない求め方は、画面ごとに、下にありうる画面の集まりを全部持ち、画面ごとに辺を幅優先でたどる。

// returnable の、索引を使わない求め方。
func returnableByWalk(m *Model, sys *System, top *Screen) bool {
	infos := m.triggerInfos(sys)
	byTop := map[*Screen][]*trigInfo{}
	for _, t := range infos {
		byTop[t.top] = append(byTop[t.top], t)
	}
	type at struct {
		scr  *Screen
		near bool
	}
	var queue []at
	for _, t := range infos {
		if t.top != top && t.top != nil {
			continue
		}
		for _, g := range t.gos {
			if g.Mode == "push" && m.leavesTop(sys, t.top, g) {
				queue = append(queue, at{sys.topOf(sys.Screens[g.Screen]), true})
			}
		}
	}
	seen := map[at]bool{}
	for len(queue) > 0 {
		a := queue[0]
		queue = queue[1:]
		if a.scr == nil || seen[a] {
			continue
		}
		seen[a] = true
		for _, t := range byTop[a.scr] {
			for _, g := range t.backs {
				if g.Screen == "" && a.near {
					return true
				}
				if g.Screen != "" && sys.Screens[g.Screen] != nil && sys.topOf(sys.Screens[g.Screen]) == top {
					return true
				}
			}
			for _, g := range t.gos {
				if !m.leavesTop(sys, a.scr, g) {
					continue
				}
				switch g.Mode {
				case "replace":
					queue = append(queue, at{sys.topOf(sys.Screens[g.Screen]), a.near})
				case "push":
					queue = append(queue, at{sys.topOf(sys.Screens[g.Screen]), false})
				}
			}
		}
	}
	return false
}

// checkBacks の、下にありうる画面の集まりの、索引を使わない求め方。
func belowByFixpoint(m *Model, sys *System) map[*Screen]map[*Screen]bool {
	below := map[*Screen]map[*Screen]bool{}
	add := func(s, b *Screen) bool {
		if below[s] == nil {
			below[s] = map[*Screen]bool{}
		}
		if below[s][b] {
			return false
		}
		below[s][b] = true
		return true
	}
	var edges []screenEdge
	for _, t := range m.triggerInfos(sys) {
		for _, g := range t.gos {
			target := sys.Screens[g.Screen]
			if target == nil || !m.leavesTop(sys, t.top, g) || t.top == nil {
				continue
			}
			to := sys.topOf(target)
			switch g.Mode {
			case "push":
				add(to, t.top)
				edges = append(edges, screenEdge{t.top, to, true})
			case "replace":
				edges = append(edges, screenEdge{t.top, to, false})
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, e := range edges {
			for b := range below[e.from] {
				if add(e.to, b) {
					changed = true
				}
			}
		}
	}
	return below
}

// 索引で求めた結果が、画面ごとに、索引を使わない求め方と同じであることを、見本と、輪と、go back 画面 の題材で検証する。
func compareScreenIndex(t *testing.T, name string, files []*syntax.File) {
	t.Helper()
	m, _ := Build(files)
	for _, sname := range sortedKeys(m.Systems) {
		sys := m.Systems[sname]
		var tops []*Screen
		for _, scr := range sortedKeys(sys.Screens) {
			if s := sys.Screens[scr]; sys.topOf(s) == s {
				tops = append(tops, s)
			}
		}
		idx := m.screenIndex(sys)
		below := belowByFixpoint(m, sys)
		for _, top := range tops {
			if got, want := m.returnable(sys, top), returnableByWalk(m, sys, top); got != want {
				t.Errorf("%s: 画面%qへ戻ってくるかが%v。索引を使わない求め方では%v", name, top.Def.Name, got, want)
			}
			for _, to := range tops {
				if got, want := idx.above(to)[top], below[top][to]; got != want {
					t.Errorf("%s: 画面%qの下に画面%qがありうるかが%v。索引を使わない求め方では%v", name, top.Def.Name, to.Def.Name, got, want)
				}
			}
		}
	}
}

const screenIndexSrc = `actor 人
shape 中 { }
system A as 中 {
  on 起動 by 人 { go replace 一 }
  on 通知 by 人 { go push 五 }
  screen 一 { on 進む by 人 { go push 二 }; on 替える by 人 { go replace 六 } }
  screen 二 { on 替える by 人 { go replace 三 }; on 戻る by 人 { go back } }
  screen 三 { on 進む by 人 { go push 四 }; on 戻る by 人 { go back } }
  screen 四 { on 一へ by 人 { go back 一 }; on 進む by 人 { go push 二 } }
  screen 五 { on 替える by 人 { go replace 三 } }
  screen 六 { on 進む by 人 { go push 七 } }
  screen 七 { on 六へ by 人 { go back 六 }; on 戻る by 人 { go reset 一 } }
}
system B as 中 {
  on 起動 by 人 { go replace 八 }
  screen 八 { on 進む by 人 { go push 九 }; on 替える by 人 { go replace 十一 } }
  screen 九 { on 進む by 人 { go push 十 } }
  screen 十 { on 戻る by 人 { go back } }
  screen 十一 { on 進む by 人 { go push 十二 } }
  screen 十二 { on 替える by 人 { go replace 十三 } }
  screen 十三 { on 戻る by 人 { go back } }
}
`

func TestScreenIndexMatchesWalk(t *testing.T) {
	parse := func(name, src string) []*syntax.File {
		f, errs := syntax.Parse(name, src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		return []*syntax.File{f}
	}
	compareScreenIndex(t, "輪", parse("a.furumospec", scaleSource(20)))
	compareScreenIndex(t, "go back 画面", parse("a.furumospec", screenIndexSrc))
	compareScreenIndex(t, "通知", parse("a.furumospec", pushStepsSrc))
	dirs, _ := filepath.Glob("../../samples/*/spec")
	more, _ := filepath.Glob("../../samples/*/*/spec")
	for _, dir := range append(dirs, more...) {
		paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
		var files []*syntax.File
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			f, errs := syntax.Parse(filepath.Base(p), string(data))
			if len(errs) > 0 {
				t.Fatalf("%s: 構文のエラー: %v", p, errs[0])
			}
			files = append(files, f)
		}
		if raceEnabled && isShopSample(dir) {
			continue
		}
		restore := suspendForShop(dir)
		compareScreenIndex(t, dir, files)
		restore()
	}
}
