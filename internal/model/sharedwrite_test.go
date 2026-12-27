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

// 写した状態どうしで共有する並びと表に、その場で書かないこと。
//
// 手順の探索の状態（stepState）は、写すときに、アプリのentityのstateの表（ents）を写さずに共有する。表を変える所は、
// 新しい表を作って入れ替える（setEnt、closeApp）。経路の検査の経路（pstate）は、記録（trace）の並びを、写した経路どうしで
// 共有し、持ち主だけが末尾に足す（appendTrace）。どちらも、表や並びの要素にその場で書くと、分かれたほかの状態の値が
// 黙って変わる。
//
// このパッケージのソースを型つきで読み、次の書き方をする関数を集める。一覧（allowedSharedWrites）に無いものがあれば、失敗にする。
//   - 要素への代入（x.ents[k] = v、x.trace[i].label = …）と、delete(x.ents, k)
//   - append の最初の引数が、その並びそのもの（append(x.trace, …)、append(x.trace[:n], …)。容量が残っていれば、共有した並びに書く）
//   - 表を別の変数に入れること（m := x.ents。入れた先から書くのを、ここでは追えないため）
func TestSharedSlicesAreNotWrittenInPlace(t *testing.T) {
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
	info := &types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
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
	watched := map[types.Object]string{
		field("stepState", "ents"): "stepState.ents",
		field("pstate", "trace"):   "pstate.trace",
		field("keptPath", "trace"): "keptPath.trace",
	}
	// e が、見ているフィールドそのもの（か、その切り出し）なら、その名前
	var target func(e ast.Expr) string
	target = func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.ParenExpr:
			return target(x.X)
		case *ast.SliceExpr:
			return target(x.X)
		case *ast.SelectorExpr:
			if s := info.Selections[x]; s != nil {
				return watched[s.Obj()]
			}
		}
		return ""
	}
	// 代入の左辺の中の、要素の書き換え（x.f[i] = …、x.f[i].g = …）
	var indexed func(e ast.Expr) string
	indexed = func(e ast.Expr) string {
		switch x := e.(type) {
		case *ast.IndexExpr:
			if w := target(x.X); w != "" {
				return w
			}
			return indexed(x.X)
		case *ast.SelectorExpr:
			return indexed(x.X)
		case *ast.ParenExpr:
			return indexed(x.X)
		}
		return ""
	}
	found := map[string]token.Position{}
	note := func(fn, what, kind string, pos token.Pos) {
		k := fn + " " + what + " " + kind
		if _, ok := found[k]; !ok {
			found[k] = fset.Position(pos)
		}
	}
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
				switch n := n.(type) {
				case *ast.AssignStmt:
					for _, l := range n.Lhs {
						if w := indexed(l); w != "" {
							note(name, w, "element", l.Pos())
						}
					}
					for _, r := range n.Rhs {
						if w := target(r); w == "stepState.ents" {
							note(name, w, "alias", r.Pos())
						}
					}
				case *ast.IncDecStmt:
					if w := indexed(n.X); w != "" {
						note(name, w, "element", n.Pos())
					}
				case *ast.CallExpr:
					id, ok := n.Fun.(*ast.Ident)
					if !ok || len(n.Args) == 0 {
						return true
					}
					switch id.Name {
					case "delete":
						if w := target(n.Args[0]); w != "" {
							note(name, w, "delete", n.Pos())
						}
					case "append":
						if w := target(n.Args[0]); w != "" {
							note(name, w, "append", n.Pos())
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
		if _, ok := allowedSharedWrites[k]; !ok {
			t.Errorf("%s: %s。写した状態どうしで共有する並びか表に、その場で書く。新しい並びか表を作って入れ替える。共有していないと確かめられるなら、理由を allowedSharedWrites に書く", found[k], k)
		}
	}
	for k := range allowedSharedWrites {
		if _, ok := found[k]; !ok {
			t.Errorf("allowedSharedWrites の %q は、もう無い。一覧から消す", k)
		}
	}
}

// 共有する並びか表に、その場で書いてよい所。キーは「関数 フィールド 書き方」。
var allowedSharedWrites = map[string]string{
	"walker.walk pstate.trace element": "andでつないだ条件を値ごとに分けるとき、条件を見た点の文を書き換える。直前に append([]traceEvent(nil), s2.trace...) で写した並びに書く",
}
