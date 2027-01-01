package model

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 組み合わせの値を読むのが、envData.get を通ること。
//
// 状態のグラフの覚え書き（memoRun）は、経路を読むあいだに get が記録したキーだけで、結果が同じになるかを決める。
// get を通らずに、組み合わせの値の並び（envData.v）や、名前の番号（vartab.ids）を直接読むコードがあると、
// 記録されない読み方で結果が変わり、覚え書きが誤った結果を返しうる。
//
// このパッケージのソースを型つきで読み、envData.v と vartab.ids を読み書きする関数を集める。一覧に無い関数があれば、
// 失敗にする。許す関数は、allowedEnvAccessに、get を通らなくてよい理由と一緒に書く。一覧にあって触らない関数も失敗。
func TestEnvValuesAreReadThroughGet(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	paths, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	fset := token.NewFileSet()
	var files []*ast.File
	for _, p := range paths {
		if strings.HasSuffix(p, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}, Defs: map[*ast.Ident]types.Object{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("github.com/kr9ly/furumo/internal/model", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	field := func(typ, name string) types.Object {
		st := pkg.Scope().Lookup(typ).Type().Underlying().(*types.Struct)
		for i := 0; i < st.NumFields(); i++ {
			if st.Field(i).Name() == name {
				return st.Field(i)
			}
		}
		t.Fatalf("%s.%s が無い", typ, name)
		return nil
	}
	watched := map[types.Object]string{field("envData", "v"): "envData.v", field("vartab", "ids"): "vartab.ids"}
	found := map[string]token.Position{}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := fd.Name.Name
			if fd.Recv != nil {
				typ := fd.Recv.List[0].Type
				if s, ok := typ.(*ast.StarExpr); ok {
					typ = s.X
				}
				if id, ok := typ.(*ast.Ident); ok {
					name = id.Name + "." + name
				}
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if s := info.Selections[sel]; s != nil {
					if what, ok := watched[s.Obj()]; ok {
						key := name + " " + what
						if _, seen := found[key]; !seen {
							found[key] = fset.Position(sel.Pos())
						}
					}
				}
				return true
			})
		}
	}
	var keys []string
	for k := range found {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := allowedEnvAccess[k]; !ok {
			t.Errorf("%s: %s が、組み合わせの値を get を通らずに扱う。結果を決める読み方なら get を通す。そうでなければ、理由を allowedEnvAccess に書く", found[k], k)
		}
	}
	for k := range allowedEnvAccess {
		if _, ok := found[k]; !ok {
			t.Errorf("allowedEnvAccess の %q は、もう組み合わせの値に触らない。一覧から消す", k)
		}
	}
}

// get を通らずに、組み合わせの値に触ってよい関数。キーは「関数 フィールド」。
var allowedEnvAccess = map[string]string{
	"reached envData.v":                 "verifyGraphMemo で、食い違いを知らせる文に値の並びを出すだけ",
	"setValues envData.v":               "実行の結果どうしが同じかを比べるだけ。encode と同じ値の並び",
	"danglingRef.get vartab.ids":        "名前の番号を引くだけ。経路を読むあいだの記録（trace）があるときは get を通す",
	"danglingRef.existValue vartab.ids": "名前の番号を引くだけ。経路を読むあいだの記録（trace）があるときは get を通す",
	"graph.finishInner envData.v":       "作業用の領域にある結果の組み合わせを、写して持つだけ。値で結果を決めない",
	// 読む関数そのもの
	"env.get envData.v":  "記録する関数",
	"env.get vartab.ids": "記録する関数",
	// 書く関数。読まずに書くので、書いた値は結果の差分に入る
	"env.with envData.v":    "値を1つ変えた写しを作る。写すだけの値は、読んだことにならない（変わらないので差分に入らない）",
	"env.put envData.v":     "作ったばかりの組み合わせに書く",
	"env.del envData.v":     "作ったばかりの組み合わせから外す",
	"env.without envData.v": "別の1件（graph.withFresh）の値を外した写しを作る。外すのは、その経路の中で入った値だけで、始まりの組み合わせに無いので、差分に入らない",
	"env.del vartab.ids":    "外す名前の番号を引く。値は読まない",
	"vartab.id vartab.ids":  "名前に番号を振る。値は読まない",
	// 存在や並びだけを見るもの
	"env.keys envData.v": "入っている名前を返す。経路の中では、moveが入れ子のstateを消すときと、報告の文を作るときに使う。" +
		"入れ子のstateを消すのは、memoRunが差分を当てる側で同じように消す（fromMemo）。報告の文は、記録を止めて作る（quietRead）",
	"env.encode envData.v": "組み合わせを文字列にする。集合の重なりを除くのと、結果を並べる順に使う。同じ経路の組み合わせどうしは、" +
		"読んだか書いたキーでしか違わないので、重なりと並びは読んだ値で決まる。memoRunは、差分を当てたあとで同じ順に並べ直す（applyLeaf）",
	// 読んだキーを記録していないときだけ使うもの（copyByIndex）。記録しているあいだは、名前で get を通して読む
	"keepByIndexAt envData.v":      "組み合わせの一部を、番号のまま写す（graph.inSlice、dropScreen、normalize）。copyByIndex が、読んだキーを記録していない（tab.trace が無い）ことを確かめてから呼ぶ",
	"graph.normalize envData.v":    "初期値と同じstateを除く（keepByIndexAt）。初期値を、番号のまま親の値から求める（initialAt。normalizeVals と同じ）。copyByIndex を確かめてから読む",
	"mustSameEnv envData.v":        "検証のモードで、番号のまま写した組み合わせと、名前で写したものを比べる",
	"graph.dropOverflow envData.v": "待ちの無くなる遷移で、ノードに持たないレコードの値を外す。経路を読み終えて、覚え書きの結果を当てたあとに呼ぶ",
	// 経路を読む前に使うもの
	"perm.env envData.v":     "同じentityの件を入れ替える。ノードを登録するときと、続きを入れ替えた件で引くとき（memoKey）に、経路を読む前に使う。経路を読んでいるあいだに使うのは perm.traced で、読んだキーは traced が元の名前で記録する",
	"perm.traced vartab.ids": "入れ替えた先で読んだ名前を、元の名前の番号で記録に足すために番号を引くだけ。値は読まない",
	// ノードを登録するもの。経路を読み終えたあとで使う（読んでいるあいだに呼ぶと、internがpanicする）
	"graph.nodeKey envData.v":         "ノードの区別に使う文字列。存在の値を外す。経路を読み終えたあとで使う",
	"graph.addAlwaysExists envData.v": "ノードに持つ組み合わせに、区別から外した存在の値を足す。internの中で、経路を読み終えたあとに使う",
	"keepAlwaysExists envData.v":      "ノードに持つ組み合わせに、区別から外した存在の値を戻す。internの中で使う",
	"graph.leftAt envData.v":          "グラフを作り終えたあとに、警告に添える経路のために、同じ組み合わせのノードを探す（trailTo）",
	"graph.normalizeVals envData.v":   "初期値と同じstateを除いた並びを作る（normalizeと同じ）",
	"Model.summarize vartab.ids":      "グラフを作り終えたあとの要約。入っていないstateに、名前の番号がもうあるかを見る（無ければ前と同じくensureで振る）",
	"Model.summarize envData.v":       "グラフを作り終えたあとの要約。ノードの値を番号で読む（覚え書きの記録は、もう作らない）",
	"graph.valueAt vartab.ids":        "グラフを作り終えたあとに、transient の値のまま止まるノードを探す（reportTransients）。summarize と同じ求め方",
	"graph.valueAt envData.v":         "グラフを作り終えたあとに、ノードの値を番号で読む（覚え書きの記録は、もう作らない）。summarize と同じ求め方",
	// 覚え書きそのもの
	"rawAt envData.v":               "記録したキーの値を、木の枝と差分に、そのまま使う",
	"memoNode.value vartab.ids":     "木の枝の、番号の無い名前の値を引く",
	"restKeys vartab.ids":           "記録した名前に、実行のあいだに番号が付いたかを見る",
	"graph.parents vartab.ids":      "入れ子のstateの、親の番号を引く",
	"graph.initialNamed vartab.ids": "番号の無いstateの、親の番号を引く",
	"graph.toMemo envData.v":        "結果を、開始の組み合わせとの差分にする",
	"graph.fromMemoIn envData.v":    "差分を当てる。値が変わったstateの入れ子のstateを消す",
	"graph.verifyMemo envData.v":    "確かめのモードで、開始の組み合わせの違いを報告する",
}
