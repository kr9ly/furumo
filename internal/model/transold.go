package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 遷移の手順を共通にする前の、手順の探索の実装。検証モード（VerifyTransition）で、新しい手順の結果と比べるためだけに残す。
// 比べる期間が終わったら、このファイルごと消す。

// screenが表示された。stateを初期値にして、初期値が持つ入れ子のscreenも表示する。
func (sp *stepper) oldEnter(f *stepFrame, name string) {
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	f.mut()
	for _, it := range scr.Def.Items {
		if st, ok := it.(*syntax.State); ok && len(st.Values) > 0 {
			f.vals[valKey(name, st.Name)] = st.Values[0].Name
			sp.oldNested(f, st, st.Values[0].Name, true)
		}
	}
}

// stateの値が持つ入れ子のscreenを、表示するか、表示をやめる。やめるときは、その中の入れ子のscreenも、やめる。
// 値の中のstate（一覧の中の「続き」など）も、その値になったときに初期値にし、値を離れたときに捨てる。
func (sp *stepper) oldNested(f *stepFrame, st *syntax.State, value string, show bool) {
	idx := valueIndex(st, value)
	if idx == absent {
		return
	}
	f.mut()
	for _, x := range sp.m.trans.inner[st.Values[idx]] {
		if inner := x.st; inner != nil {
			owner := sp.screenOfState(inner)
			if owner == "" {
				continue
			}
			key := valKey(owner, inner.Name)
			if show {
				f.vals[key] = inner.Values[0].Name
				sp.oldNested(f, inner, inner.Values[0].Name, true)
			} else {
				sp.oldNested(f, inner, f.vals[key], false)
				delete(f.vals, key)
			}
			continue
		}
		if show {
			sp.oldReshow(f, x.scr)
			continue
		}
		sp.oldHideScreen(f, x.scr)
	}
}

// 入れ子の画面が隠れた。画面は履歴の並びに残り、stateの値は残る。値に leave to があれば、その先の値にする。
// 中の入れ子の画面も隠れる。
func (sp *stepper) oldHideScreen(f *stepFrame, name string) {
	f.mut()
	delete(f.on, name)
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	sp.oldHideStates(f, name, scr.Def.Items)
	sp.oldForgetInitial(f, name)
}

// 隠れた画面のstate（itemsにあるもの）に leave to を当てる。値の中のstateにも当てる。中の入れ子の画面も隠す。
func (sp *stepper) oldHideStates(f *stepFrame, name string, items []syntax.Item) {
	for _, it := range items {
		sd, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		key := valKey(name, sd.Name)
		cur, has := f.vals[key]
		idx := valueIndex(sd, cur)
		if !has || idx == absent {
			continue
		}
		for _, x := range sd.Values[idx].Items {
			if in, ok := x.(*syntax.Screen); ok {
				sp.oldHideScreen(f, in.Name)
			}
		}
		if to := leftValue(sd, idx); to != idx {
			sp.oldNested(f, sd, cur, false)
			f.vals[key] = sd.Values[to].Name
			sp.oldInnerInit(f, sd.Values[to])
			continue
		}
		sp.oldHideStates(f, name, sd.Values[idx].Items)
	}
}

// 隠れた画面の値が、どれも初期値なら、値を持たない。表示し直すと初期値から始まるので、意味は同じ。
// 持つと、探索の状態が、一度表示したかどうかで分かれる。
func (sp *stepper) oldForgetInitial(f *stepFrame, name string) {
	init := stepFrame{vals: map[string]string{}, on: map[string]bool{}, own: true}
	sp.oldEnter(&init, name)
	var keys []string
	for k, v := range f.vals {
		scr, _, _ := strings.Cut(k, "\x00")
		s := sp.sys.Screens[scr]
		if s == nil || !inChain(sp.sys.chain(s), sp.sys.Screens[name]) {
			continue
		}
		if iv, ok := init.vals[k]; !ok || iv != v {
			return
		}
		keys = append(keys, k)
	}
	for _, k := range keys {
		delete(f.vals, k)
	}
}

// 隠れた画面のstateが、leave to で別の値になった。その値の中のstateを初期値にする。中の入れ子の画面は、隠れたまま。
func (sp *stepper) oldInnerInit(f *stepFrame, v *syntax.Value) {
	for _, x := range sp.m.trans.inner[v] {
		if inner := x.st; inner != nil {
			if owner := sp.screenOfState(inner); owner != "" {
				f.vals[valKey(owner, inner.Name)] = inner.Values[0].Name
				sp.oldInnerInit(f, inner.Values[0])
			}
		}
	}
}

// 入れ子の画面が表示された。隠れていた（値が残っている）なら、残した値から始まる。初めてなら、初期値から。
func (sp *stepper) oldReshow(f *stepFrame, name string) {
	f.mut()
	f.on[name] = true
	scr := sp.sys.Screens[name]
	if scr == nil || scr.Def == nil {
		return
	}
	kept := false
	for _, it := range scr.Def.Items {
		if sd, ok := it.(*syntax.State); ok && len(sd.Values) > 0 {
			_, has := f.vals[valKey(name, sd.Name)]
			kept = kept || has
		}
	}
	if !kept {
		sp.oldEnter(f, name)
		return
	}
	for _, it := range scr.Def.Items {
		sd, ok := it.(*syntax.State)
		if !ok {
			continue
		}
		idx := valueIndex(sd, f.vals[valKey(name, sd.Name)])
		if idx == absent {
			continue
		}
		for _, x := range sd.Values[idx].Items {
			if in, ok := x.(*syntax.Screen); ok {
				sp.oldReshow(f, in.Name)
			}
		}
	}
}

// move … to 値 { 中 = 値 } で、入る値の中のstateに決めた値を入れる。フロー解析と同じく、値が変わらないmoveでも入れる。
// 中のstateの値が変わるので、前の値の入れ子を捨て、決めた値の入れ子を初期値にする。
func (sp *stepper) oldInits(f *stepFrame, v *syntax.Value, inits []syntax.Init) {
	for _, in := range inits {
		for _, x := range v.Items {
			inner, ok := x.(*syntax.State)
			if !ok || inner.Name != in.Name || valueIndex(inner, in.Value) == absent {
				continue
			}
			owner := sp.screenOfState(inner)
			if owner == "" {
				continue
			}
			key := valKey(owner, inner.Name)
			if cur := f.vals[key]; cur != in.Value {
				sp.oldNested(f, inner, cur, false)
				f.mut()
				f.vals[key] = in.Value
				sp.oldNested(f, inner, in.Value, true)
			}
		}
	}
}

// entityのstateを、curからtoへ変える。値が変わったら、前の値の中のstateを捨てる（入る値の中のstateは初期値から）。
// move … to 値 { 中 = 値 } の中のstateは、フロー解析と同じく、値が変わらないmoveでも入れる。
func (s *stepState) oldMoveEnt(e *syntax.Entity, sd *syntax.State, cur, to string, inits []syntax.Init) {
	if cur != to {
		s.oldDropInner(e, sd, cur)
	}
	s.setEnt(e, sd, to)
	idx := valueIndex(sd, to)
	if idx == absent {
		return
	}
	for _, in := range inits {
		for _, x := range sd.Values[idx].Items {
			if inner, ok := x.(*syntax.State); ok && inner.Name == in.Name && valueIndex(inner, in.Value) != absent {
				s.oldMoveEnt(e, inner, s.ent(e, inner), in.Value, nil)
			}
		}
	}
}

// entityのstateの値vの中のstateを、持たない（初期値にする）。中の中も捨てる。
func (s *stepState) oldDropInner(e *syntax.Entity, sd *syntax.State, v string) {
	idx := valueIndex(sd, v)
	if idx == absent {
		return
	}
	for _, x := range sd.Values[idx].Items {
		if inner, ok := x.(*syntax.State); ok && len(inner.Values) > 0 {
			s.oldDropInner(e, inner, s.ent(e, inner))
			if _, has := s.ents[entKey(e, inner.Name)]; has {
				s.setEnt(e, inner, inner.Values[0].Name)
			}
		}
	}
}

// 状態遷移グラフの、前の set。
func (g *graph) oldSet(e env, key string, value int) env {
	e = g.f.ensure(e, key)[0]
	if e.val(key) == value {
		return e
	}
	ne := e.with(key, value)
	for _, k := range ne.keys() {
		if g.f.inside(k, key) {
			ne.del(k)
		}
	}
	return ne
}
