package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 関係をたどる名前が、文の位置で、どのレコードを指すか。
//
// 関係で決めた given（given 前のキー: 端末.いまの認証キー）は、トリガーの始めに指していたレコードに決まる。関係をたどる名前
// （端末.いまの認証キー.状態）を、その given に置き換えて読めるのは、関連端が始めの値のままの間だけ。関連端を move で変えた
// あとは、遷移先の given として読み、ほかの system を呼んで待ったあとは、置き換えない。
// 分岐、呼び出し、tx の中の move と待ちは、どの経路を通っても、そのあとの文では、どのレコードか分からないものとして読む。
// 文の並びだけで決めるので、経路の解析と分岐の検査で同じになる。

// 文 it のあとの scope を返す。
func (m *Model) afterStmt(sc scope, it syntax.Item) scope {
	if len(m.refs) == 0 {
		return sc
	}
	switch it := it.(type) {
	case *syntax.Move:
		path, ok := m.refMoveTarget(sc, it)
		if !ok {
			return sc
		}
		to := ""
		if sc.givens[it.To] != nil {
			to = it.To
		}
		return sc.pointing(path, to)
	case *syntax.When, *syntax.Call, *syntax.Tx:
		moved, waited := m.stmtEffects(sc, it, map[*syntax.Process]bool{})
		if waited {
			sc = sc.waited()
		}
		for _, path := range moved {
			sc = sc.pointing(path, "")
		}
	}
	return sc
}

// 読んでいる文の文脈の map。関連端や集合の無い furumospec では、書かないので作らない。
func (m *Model) newRels() map[string]*relGiven {
	if len(m.refs) == 0 {
		return nil
	}
	return map[string]*relGiven{}
}

func (m *Model) newSets() map[string]setOfRecords {
	if len(m.starSets) == 0 {
		return nil
	}
	return map[string]setOfRecords{}
}

// 文 it のあとの文脈。関連端が無ければ、fc のまま。
func (m *Model) nextCtx(fc fctx, it syntax.Item) fctx {
	if len(m.refs) > 0 {
		fc.sc = m.afterStmt(fc.sc, it)
	}
	return fc
}

// move の対象が、1件を指す関連端なら、その名前。
func (m *Model) refMoveTarget(sc scope, mv *syntax.Move) (string, bool) {
	if len(mv.Target) < 2 {
		return "", false
	}
	path := canonPath(mv.Target, sc)
	w, err := m.walkPath(&syntax.Node{}, path, sc)
	if err != nil || w.ref == nil || w.multi {
		return "", false
	}
	return strings.Join(path, "."), true
}

// 文の中で move される関連端の名前と、ほかの system を待つかどうか。
func (m *Model) stmtEffects(sc scope, it syntax.Item, seen map[*syntax.Process]bool) (moved []string, waited bool) {
	var walk func(items []syntax.Item)
	walk = func(items []syntax.Item) {
		for _, it := range items {
			switch it := it.(type) {
			case *syntax.Move:
				if path, ok := m.refMoveTarget(sc, it); ok {
					moved = append(moved, path)
				}
			case *syntax.When:
				walk(it.Body)
			case *syntax.Tx:
				walk(it.Body)
			case *syntax.Call:
				switch {
				case len(it.Target) == 2 && !it.Inline && !it.Self:
					waited = true
				case len(it.Target) == 1 && !it.Inline && !it.Self && sc.sys != nil:
					// process の中の名前は、呼び出し元の名前と対応しない。関連端を変えるか待つなら、待ったものとして読む
					if p := sc.sys.Processes[it.Target[0]]; p != nil && !seen[p] {
						seen[p] = true
						psc := scope{sys: sc.sys, givens: map[string]*syntax.Entity{}, rels: map[string]*relGiven{}}
						walkLowerItems(p.Body, func(x syntax.Item) {
							if g, ok := x.(*syntax.Given); ok {
								m.putGiven(psc, g)
							}
						})
						inner, w := m.stmtEffects(psc, &syntax.Tx{Body: p.Body}, seen)
						waited = waited || w || len(inner) > 0
					}
				}
				walk(it.Body)
			}
		}
	}
	walk([]syntax.Item{it})
	return moved, waited
}

// ほかの system を待ったあとの scope。ほかのトリガーが関連端を変えうる。
func (s scope) waited() scope {
	s.stale, s.now = true, nil
	return s
}

// 関連端 path が、given の to を指す（to が "" なら、どのレコードか分からない）scope。
func (s scope) pointing(path, to string) scope {
	now := make(map[string]string, len(s.now)+1)
	for k, v := range s.now {
		if !strings.HasPrefix(k, path+".") {
			now[k] = v
		}
	}
	now[path] = to
	s.now = now
	return s
}

// 関連端 path が、トリガーの始めの値のままでないかもしれないか。
func (s scope) changed(path []string) bool {
	if s.stale {
		return true
	}
	for n := 2; n <= len(path); n++ {
		if _, ok := s.now[strings.Join(path[:n], ".")]; ok {
			return true
		}
	}
	return false
}
