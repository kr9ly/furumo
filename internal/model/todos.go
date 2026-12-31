package model

import (
	"fmt"
	"reflect"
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
		Purpose: "設計の未決事項を確認して、上から決めていく",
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
			tbl = &view.Table{Columns: []string{"番号", "未決事項", "箇所"}}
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
			if vi, ok := it.(*syntax.ValueItem); ok && vi.Type != nil {
				// 列挙の値の { } の中。値の名前で書く
				in := place
				if top != "" {
					in = append(place[:len(place):len(place)], label)
				} else {
					in = []string{label}
				}
				for _, ev := range vi.Type.Enum {
					walk(ev.Items, top, append(in[:len(in):len(in)], orName(describeIn(ev.Items), "値「"+ev.Name+"」")))
				}
			}
			if kids == nil {
				continue
			}
			switch it.(type) {
			case *syntax.ValueItem, *syntax.ValueRange, *syntax.Rule:
				if top == "" {
					// トップレベルのデータ項目、境界、範囲、条件は、1つずつ表にしない。「全体」の表に、箇所を付けて並べる
					walk(kids, "", []string{label})
					continue
				}
			}
			if _, ok := it.(*syntax.Screen); ok && top != "" {
				// 画面の中の画面は、いちばん内側の画面から書く。外側の画面と状態を全部書くと、場所が長くなる。
				walk(kids, top, []string{label})
				continue
			}
			if sc, ok := it.(*syntax.Scenario); ok {
				// e2e のブロックが2つ以上なら、箇所で区別する（「E2Eテスト（2つ目のブロック）」）
				in := append(place[:len(place):len(place)], label)
				if top == "" {
					in = []string{label}
				}
				for _, k := range kids {
					e, ok := k.(*syntax.E2E)
					if !ok {
						walk([]syntax.Item{k}, top, in)
						continue
					}
					el := "E2Eテスト"
					if len(sc.E2EBlocks) > 1 && e.Block > 0 {
						el = fmt.Sprintf("E2Eテスト（%dつ目のブロック）", e.Block)
					}
					walk(e.Items, top, append(in[:len(in):len(in)], el))
				}
				continue
			}
			if _, ok := it.(*syntax.Group); ok {
				// groupの直下の@todoは、箇所にgroupの名前を書く。中のusecaseは、groupが無い場合と同じに書く
				for _, k := range kids {
					if a, ok := k.(*syntax.Annotation); ok {
						walk([]syntax.Item{a}, top, append(place[:len(place):len(place)], label))
					} else {
						walk([]syntax.Item{k}, top, place)
					}
				}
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
	case *syntax.Decision:
		return named(it.Items, it.Name), it.Items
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
			return placeCond(it.Cond) + afterCond(it.Cond, "とき"), it.Body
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
		// 中のusecaseは、groupが無い場合と同じに、usecaseごとの表に書く。groupの直下の@todoだけ、箇所にgroupの名前を書く
		// （walk）。言い方は、仕様書の目次の列の名前（group）に合わせる
		return "group「" + it.Name + "」", it.Items
	case *syntax.E2E:
		return "E2Eテスト", it.Items
	case *syntax.LeaveCancel:
		return "画面を離れたときの値", it.Items
	case *syntax.Usecase:
		return "ユースケース「" + it.Name + "」", it.Items
	case *syntax.From:
		return "", it.Items
	case *syntax.Case:
		if it.LeaveRest {
			return "離れて戻るほかの経路の場合", it.Items
		}
		return placeCond(it.Cond) + afterCond(it.Cond, "場合"), it.Items
	case *syntax.Scenario:
		return "シナリオ「" + it.Name + "」", it.Items
	// 値の層の宣言。データ項目と事後条件は、テストデータとテスト設計仕様書と同じ言い方で書く
	case *syntax.Values:
		return named(it.Items, "テスト条件「"+it.Name+"」"), it.Items
	case *syntax.ValueItem:
		if it.Kind == "bound" {
			return named(it.Items, "テストする環境で決まる値「"+it.Name+"」"), it.Items
		}
		return named(it.Items, "データ項目「"+it.Name+"」"), it.Items
	case *syntax.ValueRange:
		return named(it.Items, "範囲「"+it.Name+"」"), it.Items
	case *syntax.Rule:
		return named(it.Items, "条件「"+it.Name+"」"), it.Items
	case *syntax.After:
		return "「" + strings.Join(it.Call, ".") + "」が「" + it.Result + "」を返したあとの値", it.Items
	}
	// 知らない種類のブロックも、中を読む。箇所には書かない。構文を足したときに、中の@todoが黙って消えないように
	return "", blockItems(it)
}

// ブロックの中身（Items か Body）。ブロックを持たなければ nil。
func blockItems(it syntax.Item) []syntax.Item {
	v := reflect.ValueOf(it)
	for v.Kind() == reflect.Interface || v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return nil
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return nil
	}
	for _, name := range []string{"Items", "Body"} {
		if f := v.FieldByName(name); f.IsValid() && f.Type() == reflect.TypeOf([]syntax.Item(nil)) {
			return f.Interface().([]syntax.Item)
		}
	}
	return nil
}

// 存在するかの条件（内部では、隠れた state の値の条件）なら、レコードの名前を返す。
func existAtom(a *syntax.Atom) (string, bool) {
	n := len(a.Path)
	if n < 2 || a.Path[n-1] != syntax.ExistState || len(a.Values) != 1 {
		return "", false
	}
	return strings.Join(a.Path[:n-1], "."), true
}

// 条件の文のあとに、場面の語（とき、場合）を続ける助詞。存在するかの条件は文が動詞で終わるので、「の」を入れない。
func afterCond(e syntax.Expr, word string) string {
	switch e := e.(type) {
	case *syntax.Atom:
		if _, ok := existAtom(e); ok {
			return word
		}
	case *syntax.Binary:
		return afterCond(e.Right, word)
	}
	return "の" + word
}

// 条件を、場所を言うための短い文にする。値の説明は使わず、furumospecに書いた名前で書く。
func placeCond(e syntax.Expr) string {
	switch e := e.(type) {
	case *syntax.Atom:
		if name, ok := existAtom(e); ok {
			return existText("「"+name+"」", e.Values[0] == syntax.ExistYes != e.Not)
		}
		not := ""
		if e.Not {
			not = "ではない"
		}
		return "「" + strings.Join(e.Path, ".") + "」が「" + strings.Join(e.Values, "」か「") + "」" + not
	case *syntax.Binary:
		sep := "かつ"
		if e.Kind == "or" {
			sep = "または"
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
