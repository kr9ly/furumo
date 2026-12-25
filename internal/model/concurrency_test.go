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

// 並行に動く処理が、Modelのフィールドに書き込まないこと。
//
// このパッケージのソースを型つきで読み、go文で始める関数から、呼び出しをたどる。たどった先の関数の中に、
// Modelのフィールドへの代入（m.x = …、m.x[k] = …、m.x++、delete(m.x, k)）があれば、失敗にする。
// 実行しない経路も見るので、-raceで流したときにだけ見つかるものより、広く見つかる。
//
// 許す書き込みは、allowedConcurrentWritesに、理由と一緒に書く。
//
// たどれないもの:
//   - 関数の値を通る呼び出し（cont、fin、onEndなどのフィールドや変数に入れた関数）。代入した関数リテラルの中は、
//     そのリテラルを書いた関数の一部として見るので、そこにある代入は見つかる。名前のある関数を値として渡した場合は、たどれない
//   - インターフェースを通る呼び出し
//   - フィールドを別の変数に写してから書く形（x := m.infos; x[k] = v）
func TestNoModelWritesInConcurrentCode(t *testing.T) {
	a := loadAccess(t)
	var roots []string
	for r := range a.goRoots {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	if len(roots) == 0 {
		t.Fatal("go文で始める関数が見つからない")
	}
	t.Logf("go文で始める関数: %s", strings.Join(roots, ", "))
	used := map[string]bool{}
	for _, root := range roots {
		// 幅優先で、書き込みに着くまでの呼び出しの道を覚える。
		prev := map[string]string{root: ""}
		queue := []string{root}
		for len(queue) > 0 {
			fn := queue[0]
			queue = queue[1:]
			for _, w := range a.writes[fn] {
				key := fn + " " + w.field
				if _, ok := allowedConcurrentWrites[key]; ok {
					used[key] = true
					continue
				}
				var path []string
				for x := fn; x != ""; x = prev[x] {
					path = append([]string{x}, path...)
				}
				t.Errorf("%s: 並行に動く処理から、Modelの %q に書き込む。呼び出しの道: %s", w.pos, w.field, strings.Join(path, " -> "))
			}
			for _, c := range a.calls[fn] {
				if _, ok := prev[c]; !ok {
					prev[c] = fn
					queue = append(queue, c)
				}
			}
		}
	}
	// 一覧に残っているが、もう届かない書き込みは、一覧から消す。
	for key := range allowedConcurrentWrites {
		if !used[key] {
			t.Errorf("許す書き込みの一覧の %q に、並行に動く処理から届かない。一覧から消す", key)
		}
	}
}

// 並行に動く処理から届いてよい書き込み。キーは「関数 フィールド」。
var allowedConcurrentWrites = map[string]string{
	// 1回だけ作る覚え書き。準備（prepare.go）で作る。準備のあとに作ろうとすれば、mustNotPrepareがpanicする
	"Model.stateInfos infos":           "prepareDecls で作る",
	"Model.stateLabels labels":         "prepareDecls で作る",
	"Model.stateLabels labelTops":      "prepareDecls で作る",
	"Model.screenStateKeys screenKeys": "prepareDecls で作る",
	"Model.screenOfState stScr":        "prepareDecls で作る",
	"Model.triggerInfos trigInfos":     "prepareDecls で作る",
	"Model.goTargets goTo":             "prepareFlows で作る",
	"Model.navTargets navTo":           "prepareFlows で作る",
	// キーごとに書き足す覚え書き。パッケージの変数のロックで守る
	"Model.entryPaths entryPathCache": "entryPathsMu の中で書く",
	// 呼び出したentryの結果を返す経路。シーケンス図のための経路（walker.tracing）でだけ求める。
	// グラフの探索はtracingを立てないので、実行では通らない。手順の探索では、entryPathsMu の中からだけ呼ぶ
	"Model.entryTrace entryTraces": "グラフでは通らない。手順の探索では entryPathsMu の中",
	// シナリオごとの手順。通しの手順を並行に求める前に、deriveE2EStepsがderiveAllStepsで全部作る。並行の中では読むだけ
	"Model.stepResultOf steps": "deriveE2ESteps が、並行の前に deriveAllSteps で作る",
}

type fieldWrite struct {
	field string
	pos   token.Position
}

type modelAccess struct {
	writes  map[string][]fieldWrite // 関数ごとの、Modelのフィールドへの代入
	calls   map[string][]string     // 関数ごとの、このパッケージの関数の呼び出し
	goRoots map[string]bool         // go文の関数リテラルの中から呼ぶ関数
}

// このパッケージのソースを型つきで読み、関数ごとの書き込みと呼び出しを集める。
func loadAccess(t *testing.T) *modelAccess {
	t.Helper()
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
	info := &types.Info{
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("github.com/kr9ly/furumo/internal/model", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	model := pkg.Scope().Lookup("Model").Type()
	isModel := func(t types.Type) bool {
		if p, ok := types.Unalias(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		return types.Identical(t, model)
	}
	funcName := func(f *types.Func) string {
		recv := f.Type().(*types.Signature).Recv()
		if recv == nil {
			return f.Name()
		}
		t := types.Unalias(recv.Type())
		if p, ok := t.(*types.Pointer); ok {
			t = types.Unalias(p.Elem())
		}
		return t.(*types.Named).Obj().Name() + "." + f.Name()
	}
	calledIn := func(n ast.Node) []string {
		var out []string
		ast.Inspect(n, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var obj types.Object
			switch fn := c.Fun.(type) {
			case *ast.Ident:
				obj = info.Uses[fn]
			case *ast.SelectorExpr:
				obj = info.Uses[fn.Sel]
			case *ast.IndexExpr: // 型引数を明示した呼び出し
				if id, ok := fn.X.(*ast.Ident); ok {
					obj = info.Uses[id]
				}
			}
			if f, ok := obj.(*types.Func); ok && f.Pkg() == pkg {
				out = append(out, funcName(f.Origin()))
			}
			return true
		})
		return out
	}
	a := &modelAccess{writes: map[string][]fieldWrite{}, calls: map[string][]string{}, goRoots: map[string]bool{}}
	for _, f := range files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			name := funcName(info.Defs[fd.Name].(*types.Func))
			a.calls[name] = calledIn(fd.Body)
			// 代入の左辺の根（m.x[k].y なら m.x）が、Modelのフィールドなら、書き込み
			written := func(e ast.Expr) {
				for {
					switch x := e.(type) {
					case *ast.IndexExpr:
						e = x.X
						continue
					case *ast.StarExpr:
						e = x.X
						continue
					case *ast.ParenExpr:
						e = x.X
						continue
					case *ast.SelectorExpr:
						if sel := info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal && isModel(sel.Recv()) {
							a.writes[name] = append(a.writes[name], fieldWrite{x.Sel.Name, fset.Position(x.Pos())})
							return
						}
						e = x.X
						continue
					}
					return
				}
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.AssignStmt:
					for _, l := range n.Lhs {
						written(l)
					}
				case *ast.IncDecStmt:
					written(n.X)
				case *ast.CallExpr:
					if id, ok := n.Fun.(*ast.Ident); ok && id.Name == "delete" && len(n.Args) > 0 {
						written(n.Args[0])
					}
				case *ast.GoStmt:
					for _, c := range calledIn(n.Call) {
						a.goRoots[c] = true
					}
				}
				return true
			})
		}
	}
	return a
}
