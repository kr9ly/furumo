package model

import "github.com/kr9ly/furumo/internal/syntax"

// 遷移で、値と画面に何が起きるか。状態遷移グラフと手順の探索が、同じ手順を使う。
//
// 値の置き場は、使う側ごとに違う（グラフは組み合わせのキーと値の番号、手順の探索は画面の値の表とアプリのentityの表）。
// ここの手順は、置き場を valueStore として受け取り、宣言の表（transDecls）を引いて、値を変える。
// 履歴の並びと、待っている呼び出しは、使う側ごとに持ち方が違うので、ここでは扱わない。
//
// 同じ決まりを、ここを通さずに書いている箇所が4つある。決まりを直すときは、そちらも見る。
//   - グラフの hide（hide.go）: 隠れた画面の leave to を、深さの順にループで当てる（applyLeave と同じ決まり）。
//     値を ensure で読み、覚え書きが読んだキーに数えるので、applyLeave（数えない読み方）にしていない
//   - フロー解析の move の入る側（flow.go）: 中のstateを、決めた値か初期値にし、中の中は初期値にする（initNested。2026-12-28）。
//     changeValue と同じ値になるが、組み合わせへの書き方（graphStore、register）が違う
//   - グラフの dropReset（graph.go）: exit reset のstateを、件ごとのキーを全部見て外す。valueStore は1件ずつなので
//   - 待ちのキャンセル: グラフの settle と、手順の探索の dropHidden と go の分岐。待ちの持ち方が違う

// 値の置き場。
type valueStore interface {
	// stの値の番号。持っていなければ false。持っていない値は、親の値がその中を持つなら、初期値
	value(st *syntax.State) (int, bool)
	set(st *syntax.State, v int)
	drop(st *syntax.State)
	// 値に入ったとき、中のstateの初期値を書くか。書かない置き場では、持っていないことが初期値を表す
	keepsInitial() bool
}

// 入れ子の画面が、隠れたか（shown が false）、表示されたか。nil なら、画面のことは読まない。
type screenChange func(scr string, shown bool)

// stの値を from から to へ変える。値が変わると、前の値の中のstateは無くなり（中の入れ子の画面は隠れる）、
// 入る値の中のstateは初期値になる（中の入れ子の画面は表示される）。inits は move … to 値 { 中 = 値 } の決めた値で、
// 値が変わらない move でも入れる。from が absent なら、前の値の中は持っていない。
func changeValue[S valueStore](t *transDecls, s S, st *syntax.State, from, to int, inits []syntax.Init, screens screenChange) {
	if from != to {
		leaveValue(t, s, st, from, screens)
	}
	s.set(st, to)
	if from != to {
		enterValue(t, s, st, to, screens)
	}
	if len(inits) == 0 || to < 0 || to >= len(st.Values) {
		return
	}
	for _, in := range inits {
		for _, x := range t.inner[st.Values[to]] {
			if x.st == nil || x.st.Name != in.Name {
				continue
			}
			idx := valueIndex(x.st, in.Value)
			if idx == absent {
				continue
			}
			cur, ok := s.value(x.st)
			if !ok {
				cur = 0
			}
			if cur != idx || len(in.Inner) > 0 {
				changeValue(t, s, x.st, cur, idx, in.Inner, screens)
			}
		}
	}
}

// 値vの中のstateを持たなくする。中の中も。中の入れ子の画面は隠れる。
func leaveValue[S valueStore](t *transDecls, s S, st *syntax.State, v int, screens screenChange) {
	if v < 0 || v >= len(st.Values) {
		return
	}
	for _, x := range t.inner[st.Values[v]] {
		if x.st == nil {
			if screens != nil {
				screens(x.scr, false)
			}
			continue
		}
		cur, ok := s.value(x.st)
		if !ok {
			cur = 0
		}
		leaveValue(t, s, x.st, cur, screens)
		s.drop(x.st)
	}
}

// 値vに入った。中のstateを初期値にする（初期値を書く置き場だけ）。中の入れ子の画面は表示される。
func enterValue[S valueStore](t *transDecls, s S, st *syntax.State, v int, screens screenChange) {
	if v < 0 || v >= len(st.Values) {
		return
	}
	for _, x := range t.inner[st.Values[v]] {
		if x.st == nil {
			if screens != nil {
				screens(x.scr, true)
			}
			continue
		}
		if s.keepsInitial() {
			s.set(x.st, 0)
			enterValue(t, s, x.st, 0, screens)
		}
	}
}

// 画面が隠れた。画面のstateの値は残し、leave to があれば、その先の値にする。親のstateを先に読む（byDepth）。
// 親が別の値になれば、中のstateは無くなっているので、読まない。leave to の先の値の中の入れ子の画面は、隠れたまま。
func applyLeave[S valueStore](t *transDecls, s S, scr *Screen) {
	for _, st := range t.byDepth[scr] {
		cur, ok := s.value(st)
		if !ok || cur < 0 || cur >= len(st.Values) {
			continue
		}
		if dst, to := t.leaveDest(st, cur); dst == st && to != cur {
			changeValue(t, s, st, cur, to, nil, nil)
		} else if dst != st {
			// 外側のstateの値へ移る。中のstateは無くなる（このあとの、中のstateは読まない）
			if dcur, ok := s.value(dst); ok && dcur != to {
				changeValue(t, s, dst, dcur, to, nil, nil)
			}
		}
	}
}
