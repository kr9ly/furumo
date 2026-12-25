package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 未決事項の一覧。furumospecに書いた@todoを、書いた場所と一緒に並べる。
//
// @todoは、まだ決めていない点。furumospecの中に散らばっていて、ほかの文書には出ない。
// 読む人は、furumospecのファイルを開かない。場所は、furumospecのブロックを外側からたどって、文書での言い方で書く。
func (m *Model) todosDoc() view.Doc {
	d := view.Doc{
		ID:      "open-issues",
		Title:   "未決事項の一覧",
		Readers: "PdM、設計者",
		Purpose: "設計で、まだ決まっていない点を確かめて、上から決めていく",
	}
	files := append([]*syntax.File(nil), m.files...)
	sort.SliceStable(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	// 表は、いちばん外側の宣言ごとに分ける。同じ名前のものは、1つの表にまとめる。
	tables := map[string]*view.Table{}
	var order []string
	count := 0
	add := func(top, text string, place []string) {
		tbl := tables[top]
		if tbl == nil {
			tbl = &view.Table{Columns: []string{"番号", "決まっていない点", "箇所"}}
			tables[top] = tbl
			order = append(order, top)
		}
		count++
		tbl.Rows = append(tbl.Rows, []string{fmt.Sprint(count), text, strings.Join(place, "\n")})
	}
	var walk func(items []syntax.Item, top string, place []string)
	walk = func(items []syntax.Item, top string, place []string) {
		for _, it := range items {
			if a, ok := it.(*syntax.Annotation); ok {
				if a.Name == "todo" {
					t := top
					if t == "" {
						t = "全体"
					}
					add(t, a.Text, place)
				}
				continue
			}
			if st, ok := it.(*syntax.State); ok {
				// 状態の値は、説明があれば、説明だけで書く。無ければ、状態の名前と値で書く。
				for _, v := range st.Values {
					label := orName(describeOf(v), "状態「"+st.Name+"」が「"+v.Name+"」の間")
					walk(v.Items, top, append(place[:len(place):len(place)], label))
				}
				continue
			}
			label, kids := m.placeOf(it)
			if kids == nil {
				continue
			}
			if _, ok := it.(*syntax.Screen); ok && top != "" {
				// 画面の中の画面は、いちばん内側の画面から書く。外側の画面と状態を全部書くと、場所が長くなる。
				walk(kids, top, []string{label})
				continue
			}
			switch {
			case label == "":
				walk(kids, top, place)
			case top == "":
				walk(kids, label, nil)
			default:
				walk(kids, top, append(place[:len(place):len(place)], label))
			}
		}
	}
	for _, f := range files {
		walk(f.Items, "", nil)
	}
	for _, top := range order {
		d.Blocks = append(d.Blocks, view.Block{Title: top, Table: tables[top]})
	}
	return d
}

// 宣言のブロック1つについて、文書での言い方と、中に並ぶものを返す。中に何も持たないものは、nilを返す。
// 言い方が""なら、場所には書かずに、中だけを読む。
func (m *Model) placeOf(it syntax.Item) (string, []syntax.Item) {
	named := func(items []syntax.Item, name string) string { return orName(describeIn(items), name) }
	switch it := it.(type) {
	case *syntax.System:
		return m.partyText(it.Name), it.Items
	case *syntax.Shape:
		return "「" + it.Name + "」のシステムに共通のこと", it.Items
	case *syntax.SystemFail:
		return "エラー「" + it.Name + "」", it.Items
	case *syntax.Entity:
		return "「" + it.Name + "」", it.Items
	case *syntax.Many:
		return "「" + it.Name + "」", it.Items
	case *syntax.Screen:
		return named(it.Items, "画面「"+it.Name+"」"), it.Items
	case *syntax.Entry:
		return named(it.Body, it.Name), it.Body
	case *syntax.Operation:
		return named(it.Items, it.Name), it.Items
	case *syntax.Outcome:
		if it.Fail {
			return "エラー「" + it.Name + "」を返すとき", it.Body
		}
		return "「" + it.Name + "」を返すとき", it.Body
	case *syntax.Process:
		return named(it.Body, it.Name), it.Body
	case *syntax.PolicyDef:
		return "失敗の扱い「" + it.Name + "」", it.Items
	case *syntax.On:
		return named(it.Body, it.Name), it.Body
	case *syntax.Do:
		return named(it.Body, it.Name), it.Body
	case *syntax.When:
		switch {
		case it.Outcome == "fail":
			return "エラー「" + it.Name + "」を受け取ったとき", it.Body
		case it.Outcome == "cancel":
			return "キャンセルされたとき", it.Body
		case it.Outcome != "":
			return "「" + it.Name + "」を受け取ったとき", it.Body
		case it.Cond != nil:
			return placeCond(it.Cond) + "のとき", it.Body
		}
		return "", it.Body
	case *syntax.Call:
		if len(it.Target) == 0 {
			return "", it.Body
		}
		return "「" + m.remoteText(it.Target) + "」の呼び出し", it.Body
	case *syntax.Tx:
		return "", it.Body
	case *syntax.Group:
		// groupは仕様書の分け方なので、場所には書かない。中のusecaseを、groupが無い場合と同じに書く。
		return "", it.Items
	case *syntax.Usecase:
		return "ユースケース「" + it.Name + "」", it.Items
	case *syntax.From:
		return "", it.Items
	case *syntax.Case:
		if it.LeaveRest {
			return "離れて戻るほかの経路の場合", it.Items
		}
		return placeCond(it.Cond) + "の場合", it.Items
	}
	return "", nil
}

// 条件を、場所を言うための短い文にする。値の説明は使わず、furumospecに書いた名前で書く。
func placeCond(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Atom:
		not := ""
		if e.Not {
			not = "ではない"
		}
		return "「" + strings.Join(e.Path, ".") + "」が「" + strings.Join(e.Values, "」か「") + "」" + not
	case *syntax.Binary:
		sep := "、かつ、"
		if e.Kind == "or" {
			sep = "、または、"
		}
		return placeCond(e.Left) + sep + placeCond(e.Right)
	}
	return ""
}

// OpenIssues は、未決事項の一覧を返す。@todoが1つも無ければ、無いことを書いた文書にする。
// -outで書き出したファイルが、いまの状態を言うように。前は、0件だとファイルを書かず、古い一覧が残った。
// Views は、0件の一覧を含めない（見本の文書の一覧を変えないため）。
func (m *Model) OpenIssues() view.Doc {
	d := m.todosDoc()
	if len(d.Blocks) == 0 {
		d.Blocks = []view.Block{{Text: []string{"未決事項は無い。"}}}
	}
	return d
}
