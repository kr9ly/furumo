// 振る舞いのfurumospecを検査するツール。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/kr9ly/furumo/docs/guide"
	"github.com/kr9ly/furumo/docs/reference"
	"github.com/kr9ly/furumo/internal/marker"
	"github.com/kr9ly/furumo/internal/model"
	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

const usage = `usage:

learn how to write furumospec
  furumo guide
      print the first page of the guide: an overview and the list of topics
  furumo guide <topic>
      print the page of one topic
  furumo reference
      print the syntax reference: where each statement can be written, its form, and its meaning

check
  furumo check <root>
      load and check the furumospec. print errors and notes
  furumo coverage <root>
      print the usecase branches that reach neither a scenario nor untested, and the coverage of the test conditions
  furumo drift -code <directory> <root>
      match markers in the source code against the furumospec. print the code and tests whose items changed in the furumospec, and the items with no marker

print a document
  furumo views <kind> <root>
      print one document to standard output. kind is one of
        screens          screen structure: which screens are nested in which
        navigation       navigation diagram
        sequences        sequence diagrams
        scenario-tests   scenario test spec
        test-data        values to use in the scenario tests
        test-design      test design spec: equivalence partitions, boundary values and decision tables. needs -system
        open-issues      list of open issues
        scenario-test-changes   scenario test diff. use with -since or -before

flags for views
  -out <file|directory>    write to this file instead of standard output. when the furumospec has a group,
                           sequences, scenario-tests, test-data and test-design need a directory: one file per group and README.md
  -since <git revision>    limit to changes. read the previous furumospec from this git revision
  -before <directory>      limit to changes. read the previous furumospec from this directory
  -table md|csv             table format. md if not given
  -system <name>[,<name>]    view the scenario-test spec and the values from this system's perspective. the end-to-end tests if not given

flags for drift
  -code <directory>        source code directory to search for markers. can repeat
  -fill                    write the current furumospec hash to markers that have no hash. markers with a mismatched hash are not rewritten
  -system <name>[,<name>]    match only this system's items. everything if not given
  -since <git revision>    add the added and removed lines to items that need review. read the previous furumospec from this git revision
  -before <directory>      same, but read the previous furumospec from this directory

documents are written in Markdown. diagrams use mermaid notation.
<root> is the directory holding the furumospec.

cache
  check, coverage, drift, and views keep the results of state transition graphs and reuse them when what they are made from has not changed.
  the directory is furumo in the user cache directory. FURUMO_CACHE changes it, and FURUMO_CACHE=off turns the cache off.
  files not used for 5 days are removed.
  -no-cache                do not read or write the cache
  furumo cache clean       remove the whole cache

for checking furumo itself
  furumo debug parse [-json] <root>   print the syntax tree
  furumo debug slices <root>          print the units used to build state transition graphs
  furumo debug graph <root>           print a summary of the state transition graph`

// viewsで選べる、文書の種類。文書のファイルの名前と同じ。
var docKinds = map[string]bool{"screens": true, "navigation": true, "sequences": true, "scenario-tests": true, "test-data": true, "test-design": true, "open-issues": true, "scenario-test-changes": true}

// 出力先。テストが、プロセスを起動せずに確かめられるように、変数にしてある。runが設定する。
var stdout, stderr io.Writer = os.Stdout, os.Stderr

func main() {
	// 状態のグラフに時間がかかるスライスの途中経過を、標準エラーに出す。テストが呼ぶrunでは出さない
	model.SetProgress(os.Stderr)
	cacheDir = defaultCacheDir()
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// 結果を置くディレクトリ。""なら置かない。テストが呼ぶrunでは、利用者の置き場を使わないように、mainで決める。
var cacheDir string

func defaultCacheDir() string {
	switch env := os.Getenv("FURUMO_CACHE"); env {
	case "off":
		return ""
	case "":
		dir, err := os.UserCacheDir()
		if err != nil {
			return ""
		}
		return filepath.Join(dir, "furumo")
	default:
		return env
	}
}

// 置き場を使うコマンドに、-no-cache を足す。
func addCache(fs *flag.FlagSet, o *options) {
	fs.BoolVar(&o.noCache, "no-cache", false, "")
}

// コマンド1つ。usageは、誤った使い方のときに、メッセージのあとに付ける1行。
// argsは、位置で決まる引数の名前。最後の1つは、furumospecのディレクトリ。
type command struct {
	usage string
	args  []string
	// 状態遷移グラフの結果の置き場を使うか
	cached bool
	flags  func(fs *flag.FlagSet, o *options)
	run    func(o *options, args []string) int
}

// オプションの値。コマンドごとに、使うものだけをFlagSetに登録する。
type options struct {
	noCache       bool
	asJSON        bool
	out           string
	view          view.Options
	since, before string
	systems       string
	codeDirs      multi
	fill          bool
}

func (o *options) scope() []string {
	if o.systems == "" {
		return nil
	}
	return strings.Split(o.systems, ",")
}

func addSystem(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.systems, "system", "", "")
}

func addChanges(fs *flag.FlagSet, o *options) {
	fs.StringVar(&o.since, "since", "", "")
	fs.StringVar(&o.before, "before", "", "")
}

var commands = map[string]command{
	"check": {usage: "furumo check [-no-cache] <root>", args: []string{"root"}, cached: true,
		flags: addCache,
		run:   func(o *options, a []string) int { return check(a[0]) }},
	"coverage": {usage: "furumo coverage [-no-cache] <root>", args: []string{"root"}, cached: true,
		flags: addCache,
		run:   func(o *options, a []string) int { return coverage(a[0]) }},
	"drift": {usage: "furumo drift -code <directory> [-no-cache] [-fill] [-system <name>] [-since <git revision> | -before <directory>] <root>", args: []string{"root"}, cached: true,
		flags: func(fs *flag.FlagSet, o *options) {
			addCache(fs, o)
			fs.Var(&o.codeDirs, "code", "")
			fs.BoolVar(&o.fill, "fill", false, "")
			addSystem(fs, o)
			addChanges(fs, o)
		},
		run: func(o *options, a []string) int {
			return drift(a[0], o.codeDirs, o.fill, o.scope(), o.since, o.before)
		}},
	"views": {usage: "furumo views <kind> [-no-cache] [-out <file|directory>] [-table md|csv] [-system <name>] [-since <git revision> | -before <directory>] <root>", args: []string{"kind", "root"}, cached: true,
		flags: func(fs *flag.FlagSet, o *options) {
			addCache(fs, o)
			fs.StringVar(&o.out, "out", "", "")
			fs.StringVar(&o.view.Table, "table", "md", "")
			addSystem(fs, o)
			addChanges(fs, o)
		},
		run: func(o *options, a []string) int {
			// 文書は、Markdownで出す。図は、mermaidの記法で書く。選べるのは、表の形式だけ。
			o.view.Graph, o.view.Seq = "mermaid", "mermaid"
			return views(a[1], o.out, a[0], o.view, o.since, o.before, o.scope())
		}},
	"debug parse": {usage: "furumo debug parse [-json] <root>", args: []string{"root"},
		flags: func(fs *flag.FlagSet, o *options) { fs.BoolVar(&o.asJSON, "json", false, "") },
		run:   func(o *options, a []string) int { return parse(a[0], o.asJSON) }},
	"debug slices": {usage: "furumo debug slices <root>", args: []string{"root"},
		run: func(o *options, a []string) int { return slices(a[0]) }},
	"debug graph": {usage: "furumo debug graph <root>", args: []string{"root"},
		run: func(o *options, a []string) int { return graph(a[0]) }},
}

// 引数を読んで、コマンドを1つ実行する。戻り値は、終了コード。使い方の誤りは2。
func run(args []string, out, errOut io.Writer) int {
	stdout, stderr = out, errOut
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	name, args := args[0], args[1:]
	// 使い方の誤り。何が誤りかを1行で言い、そのコマンドの使い方を1行付ける。
	misuse := func(line, format string, a ...any) int {
		fmt.Fprintf(stderr, format+"\n", a...)
		fmt.Fprintln(stderr, "usage: "+line)
		return 2
	}
	switch name {
	// furumospecの書き方。最初のページは概要と目次だけ。話題ごとのページを、要るときに読む。
	case "guide":
		line := "furumo guide [<topic>]"
		if flagLike(args) != "" {
			return misuse(line, "guide has no option %q", flagLike(args))
		}
		if len(args) > 1 {
			return misuse(line, "guide takes at most one topic. found %s", quoteAll(args))
		}
		topic := ""
		if len(args) == 1 {
			topic = args[0]
		}
		page, err := guide.Page(topic)
		if err != nil {
			return misuse(line, "%v%s", err, suggest(topic, guide.Topics()))
		}
		fmt.Fprint(stdout, page)
		return 0
	// 構文のリファレンス。furumospecがすでにあるリポジトリで、構文を引くためのもの。
	case "reference":
		line := "furumo reference"
		if flagLike(args) != "" {
			return misuse(line, "reference has no option %q", flagLike(args))
		}
		if len(args) > 0 {
			return misuse(line, "reference takes no arguments. found %s", quoteAll(args))
		}
		fmt.Fprint(stdout, reference.Page())
		return 0
	case "cache":
		line := "furumo cache clean"
		if len(args) != 1 || args[0] != "clean" {
			return misuse(line, "cache takes \"clean\"")
		}
		if cacheDir == "" {
			return 0
		}
		if err := model.CleanCache(cacheDir); err != nil {
			fmt.Fprintf(stderr, "%v\n", err)
			return 1
		}
		return 0
	case "debug":
		if len(args) == 0 || commands["debug "+args[0]].run == nil {
			line := "furumo debug parse|slices|graph <root>"
			if len(args) == 0 {
				return misuse(line, "debug needs one of parse, slices, graph")
			}
			return misuse(line, "unknown debug command %q%s", args[0], suggest(args[0], []string{"parse", "slices", "graph"}))
		}
		name, args = "debug "+args[0], args[1:]
	}
	c, ok := commands[name]
	if !ok {
		names := []string{"guide", "reference", "debug", "cache"}
		for n := range commands {
			if !strings.HasPrefix(n, "debug ") {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		fmt.Fprintf(stderr, "unknown command %q%s\n", name, suggest(name, names))
		fmt.Fprintln(stderr, usage)
		return 2
	}
	o := &options{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if c.flags != nil {
		c.flags(fs, o)
	}
	// オプションと引数を、どの順番でも読む。標準ライブラリのflagは、オプションでない引数で読むのをやめるので、
	// 読みやめたところの引数を1つ取り出して、残りを読み直す。
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return misuse(c.usage, "%s", flagError(name, err))
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if name == "views" && len(pos) > 0 && !docKinds[pos[0]] {
		var kinds []string
		for k := range docKinds {
			kinds = append(kinds, k)
		}
		sort.Strings(kinds)
		return misuse(c.usage, "unknown kind %q%s. kinds: %s", pos[0], suggest(pos[0], kinds), strings.Join(kinds, ", "))
	}
	if len(pos) < len(c.args) {
		missing := c.args[len(pos)]
		if missing == "root" {
			return misuse(c.usage, "%s needs the directory holding the furumospec", name)
		}
		return misuse(c.usage, "%s needs a %s", name, missing)
	}
	if len(pos) > len(c.args) {
		return misuse(c.usage, "%s takes one directory holding the furumospec. found %s", name, quoteAll(pos[len(c.args)-1:]))
	}
	if name == "drift" && len(o.codeDirs) == 0 {
		return misuse(c.usage, "drift needs -code, the source code directory to search for markers")
	}
	if o.since != "" && o.before != "" {
		return misuse(c.usage, "write either -since or -before, not both. both read the previous furumospec")
	}
	if c.cached && cacheDir != "" && !o.noCache {
		restore, err := model.UseDiskCache(cacheDir)
		if err != nil {
			fmt.Fprintf(stderr, "cache is not used: %v\n", err)
		}
		defer restore()
	}
	return c.run(o, pos)
}

// flagが返すエラーを、furumoのメッセージの形にする。
func flagError(cmd string, err error) string {
	msg := err.Error()
	if f, ok := strings.CutPrefix(msg, "flag provided but not defined: "); ok {
		return fmt.Sprintf("%s has no option %q", cmd, f)
	}
	if f, ok := strings.CutPrefix(msg, "flag needs an argument: "); ok {
		return fmt.Sprintf("option %q needs a value", f)
	}
	return msg
}

// 引数の中の、オプションの形のもの（「-」で始まるもの）を返す。無ければ""。
func flagLike(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			return a
		}
	}
	return ""
}

func quoteAll(list []string) string {
	var out []string
	for _, s := range list {
		out = append(out, fmt.Sprintf("%q", s))
	}
	return strings.Join(out, ", ")
}

// 書き間違いに、近い名前を勧める。編集距離が2以下の名前だけ。driftの名前の勧め方と同じ規則。
func suggest(name string, names []string) string {
	best, bestDist := "", -1
	for _, n := range names {
		if d := distance([]rune(name), []rune(n)); bestDist < 0 || d < bestDist {
			best, bestDist = n, d
		}
	}
	if name != "" && bestDist > 0 && bestDist <= 2 {
		return ". did you mean: " + best
	}
	return ""
}

// furumospecを読み込んで1つに統合し、名前を解決する。
func check(root string) int {
	files, failed, code := load(root)
	if code != 0 {
		return code
	}
	m, diags := model.Build(files)
	for _, d := range diags {
		fmt.Fprintln(stderr, d)
	}
	notes, skips, errs := tally(failed, diags)
	// 上限で探索しなかったものは、最後の行の直前に書く
	out := stdout
	if errs > 0 {
		out = stderr
	}
	writeCuts(out, m)
	if errs > 0 {
		fmt.Fprintf(stderr, "%d error(s), %d warning(s)%s\n", errs, notes, skips)
		return 1
	}
	screens := 0
	for _, sys := range m.Systems {
		screens += len(sys.Screens)
	}
	fmt.Fprintf(stdout, "no errors. %d warning(s)%s. %d file(s), %d system(s), %d screen(s), %d usecase(s)\n", notes, skips, len(files), len(m.Systems), screens, len(m.Usecases))
	return 0
}

// usecaseのトリガーごとに、scenarioのカバレッジを出力する。
//
// furumospecを編集する側が読む。usecaseが聞いている分岐の、分岐先のうち、scenarioに到達する経路が無いものを、
// 分岐を書いた場所と一緒に出す。untestedと書いて、シナリオテストにしないと決めた分岐先は、欠落に数えない。
// 欠落の無い分岐は、出さない。
// 経路が複数流れ込むscenarioも出す。準備するものや検証するものの違う場合を、1つのscenarioにまとめている。
// 名前の解決の途中で打ち切ったモデルからは、何も作らない。エラーを出して true を返す。
func stopped(m *model.Model, diags []*syntax.Error) bool {
	why := m.Stopped()
	if why == "" {
		return false
	}
	for _, d := range diags {
		fmt.Fprintln(stderr, d)
	}
	fmt.Fprintln(stderr, why)
	return true
}

// 欠落があっても、終了コードは0。欠落は、エラーではない。
func coverage(root string) int {
	files, _, code := load(root)
	if code != 0 {
		return code
	}
	m, diags := model.Build(files)
	if stopped(m, diags) {
		return 1
	}
	// テスト条件のカバレッジ。usecase とトリガーごとに、分岐のカバレッジの下に出す
	vcov := map[string][]model.ValueCoverage{}
	vcovs, sysGaps := m.ValueCoverageAndGaps()
	for _, v := range vcovs {
		k := v.Usecase + "\x00" + v.From
		vcov[k] = append(vcov[k], v)
	}
	code = 0
	for _, c := range m.Coverage() {
		covered, untested, missing := 0, 0, 0
		for _, p := range c.Points {
			covered += len(p.Covered)
			untested += len(p.Untested)
			missing += len(p.Missing)
		}
		fmt.Fprintf(stdout, "usecase %s / from %s\n", c.Usecase, c.From)
		fmt.Fprintf(stdout, "  %d branch(es). %d reach a scenario, %d marked untested, %d neither\n", covered+untested+missing, covered, untested, missing)
		if c.Loose > 0 {
			fmt.Fprintf(stdout, "  %d path(s) end without reaching a scenario. see the warning of check\n", c.Loose)
		}
		for _, p := range c.Points {
			if len(p.Missing) == 0 {
				continue
			}
			kind := "when"
			if p.Call {
				kind = "call"
			}
			fmt.Fprintf(stdout, "  %s:%d: %s %s\n", p.File, p.Line, kind, p.Subject)
			if len(p.Covered) > 0 {
				fmt.Fprintf(stdout, "    reaches a scenario: %s\n", strings.Join(p.Covered, ", "))
			}
			if len(p.Untested) > 0 {
				fmt.Fprintf(stdout, "    marked untested: %s\n", strings.Join(p.Untested, ", "))
			}
			fmt.Fprintf(stdout, "    neither: %s\n", strings.Join(p.Missing, ", "))
		}
		for _, v := range vcov[c.Usecase+"\x00"+c.From] {
			if printValueCoverage(v) {
				code = 1
			}
		}
		// 経路が複数流れ込むscenario。分けるかどうかを判断する材料。
		for _, sc := range c.Scenarios {
			if sc.Paths > 1 {
				fmt.Fprintf(stdout, "  %s:%d: scenario %s\n    %d path(s) reach it\n", sc.File, sc.Line, sc.Name, sc.Paths)
			}
		}
		// case leave rest が、まとめて untested にした経路。戻る先の画面のテストデータ
		for _, r := range c.Rests {
			fmt.Fprintf(stdout, "  %s:%d: case leave rest, untested %q\n    %d value(s) with leave to, left and come back to:\n", r.File, r.Line, r.Reason, len(r.Values))
			for i, v := range r.Values {
				fmt.Fprintf(stdout, "      %s (%d leaving trigger(s))\n", v, r.Counts[i])
			}
		}
	}
	// 別の画面から戻る経路と、cancelの文の経路で、scenarioもuntestedも無いもの。書く側が、scenarioかuntestedを書く。
	if rs := m.Reminders(); len(rs) > 0 {
		fmt.Fprintf(stdout, "paths that no scenario covers: %d\n", len(rs))
		for _, r := range rs {
			fmt.Fprintf(stdout, "  %s:%d: %s\n", r.File, r.Line, r.Text)
		}
	}
	// どのテストケースの手順にも出てこない操作。入口ごとにusecaseを書くので、書いていない入口が、ここに出る。
	if unused := m.UnusedOperations(); len(unused) > 0 {
		fmt.Fprintf(stdout, "operations that no scenario performs: %d\n", len(unused))
		for _, op := range unused {
			fmt.Fprintf(stdout, "  %s:%d: %s\n", op.File, op.Line, op.Path)
		}
	}
	printE2E(m.E2E())
	// E2Eのテストデータで、前の手順のあとでは作れない値と、作れるかが解けなかった値。テストデータは、その行を出していない
	if gaps := m.E2EValueGaps(); len(gaps) > 0 {
		code = 1
		printValueGaps(stdout, "e2e test data", gaps)
	}
	// system ごとのテストのテストデータで、同じもの
	for rest := sysGaps; len(rest) > 0; {
		code = 1
		sys := rest[0].System
		n := 1
		for n < len(rest) && rest[n].System == sys {
			n++
		}
		printValueGaps(stdout, fmt.Sprintf("test data for the tests of %q", sys), rest[:n])
		rest = rest[n:]
	}
	return code
}

// 前の手順のあとでは作れないものと、解けなかったものを、分けて出す。what は、何のテストデータか。
func printValueGaps(stdout io.Writer, what string, gaps []model.E2EValueGap) {
	for _, unsolved := range []bool{false, true} {
		var list []model.E2EValueGap
		for _, g := range gaps {
			if g.Unsolved == unsolved {
				list = append(list, g)
			}
		}
		if len(list) == 0 {
			continue
		}
		head, none, value := "cannot be made", "no values reach the test case", "no values make %q"
		if unsolved {
			head, none, value = "could not be decided", "could not decide whether values reach the test case", "could not decide whether values make %q"
		}
		fmt.Fprintf(stdout, "%s that %s after the steps before the trigger of the usecase: %d\n", what, head, len(list))
		for _, g := range list {
			text := none
			if g.Value != "" {
				text = fmt.Sprintf(value, g.Value)
			}
			if g.Unlinked != "" {
				text += fmt.Sprintf(" (%q changes in that step and is not linked across the steps)", g.Unlinked)
			}
			fmt.Fprintf(stdout, "  %s:%d: scenario %q, test case %s: after step %d, %s\n", g.File, g.Line, g.Scenario, g.Case, g.Step, text)
		}
	}
}

// テスト条件のカバレッジの行。カバレッジアイテムの数と、テストデータがカバーする数。カバーしていないものは、
// furumospecの箇所ごとに1行。上限で解けなかったテストケースがあれば、真を返す（終了コードを1にする）。
func printValueCoverage(v model.ValueCoverage) bool {
	covers := "the test data covers all of them"
	if v.PartitionsCovered < v.Partitions || v.BoundariesCovered < v.Boundaries || v.RulesCovered < v.Rules {
		covers = fmt.Sprintf("the test data covers %d, %d and %d", v.PartitionsCovered, v.BoundariesCovered, v.RulesCovered)
	}
	if v.NoItems {
		// テストデータに行はあるが、カバレッジアイテムが無い節。ギャップだけを出す
		fmt.Fprintf(stdout, "  test conditions for the tests of %q: no coverage items\n", v.System)
	} else if v.Partitions == 0 {
		// テストデータの行を1つも導けなかった節。カバレッジアイテムを数えられない
		fmt.Fprintf(stdout, "  test conditions for the tests of %q: no test data row could be derived, so the coverage items are not counted\n", v.System)
	} else {
		fmt.Fprintf(stdout, "  test conditions for the tests of %q: %d equivalence partition(s), %d boundary value(s), %d decision table rule(s). %s\n",
			v.System, v.Partitions, v.Boundaries, v.Rules, covers)
	}
	quote := func(list []string) string {
		var q []string
		for _, s := range list {
			q = append(q, fmt.Sprintf("%q", s))
		}
		return strings.Join(q, ", ")
	}
	if len(v.EachUnmet) > 0 {
		fmt.Fprintf(stdout, "    no values give 2 records that differ to the set of a create [*], so the test data has no row with 2 or more records. test case(s) %s\n", strings.Join(v.EachUnmet, ", "))
	}
	for _, d := range v.SameResult {
		fmt.Fprintf(stdout, "    decision %q gives the same expected result and postcondition on every result, so no test can tell its results apart\n", d)
	}
	failed := false
	for _, g := range v.Gaps {
		switch g.Kind {
		case "untested":
			var what []string
			if len(g.Partitions) > 0 {
				what = append(what, "equivalence partition "+strings.Join(g.Partitions, ", "))
			}
			if len(g.Values) > 0 {
				what = append(what, "boundary value(s) "+quote(g.Values))
			}
			kw := "untested"
			if g.Aspect != "" {
				kw += " " + g.Aspect
			}
			fmt.Fprintf(stdout, "  %s:%d: %s %q. not covered: %s\n", g.File, g.Line, kw, g.Reason, strings.Join(what, ", "))
		case "never":
			fmt.Fprintf(stdout, "  %s:%d: never %q, so no test data has it: equivalence partition %s\n", g.File, g.Line, g.Reason, strings.Join(g.Partitions, ", "))
		case "nodata":
			fmt.Fprintf(stdout, "  %s:%d: no test data meets equivalence partition %s\n", g.File, g.Line, strings.Join(g.Partitions, ", "))
		case "unset":
			fmt.Fprintf(stdout, "  %s:%d: no test data sets the value for equivalence partition %s\n", g.File, g.Line, strings.Join(g.Partitions, ", "))
		case "infeasible":
			fmt.Fprintf(stdout, "  %s:%d: infeasible by assume, so no test data has it: %s\n", g.File, g.Line, quote(g.Values))
		case "unprepared":
			fmt.Fprintf(stdout, "  %s:%d: %s also belongs to %s outside the test, so the test data does not have it\n", g.File, g.Line, quote(g.Values), g.Reason)
		case "no-exact":
			fmt.Fprintf(stdout, "  %s:%d: no integer values meet the boundary exactly. the test data uses the nearest values: %s\n", g.File, g.Line, quote(g.Values))
		case "undecided":
			fmt.Fprintf(stdout, "  %s:%d: could not decide which group these boundary values belong to, so the test design leaves them out of the boundary value table: %s\n", g.File, g.Line, quote(g.Values))
		case "unsolved":
			failed = true
			fmt.Fprintf(stdout, "  %s:%d: scenario %q, test case %s: the search for values stopped at its limit. the test data may lack rows\n", g.File, g.Line, g.Reason, strings.Join(g.Values, ", "))
		}
	}
	return failed
}

// E2Eテストで実行するシナリオについての節。エラーにはしない。e2eの指定を付けたシナリオが通らない呼び出しを知らせる。
// 呼び出しごとに、それをカバーするシナリオを添える。書く側が、主な流れのほかに、足すかを決める。
func printE2E(r *model.E2EReport) {
	if r == nil {
		return
	}
	call := func(c model.E2ECall) {
		fmt.Fprintf(stdout, "  %s:%d: %s %s\n", c.File, c.Line, c.Kind, c.Text)
		if len(c.Passers) == 0 {
			return
		}
		var names []string
		for _, s := range c.Passers {
			names = append(names, s.Name)
		}
		more := ""
		if c.More > 0 {
			more = fmt.Sprintf(" and %d more", c.More)
		}
		how := "covered by the trigger of the usecase in"
		if c.InSteps {
			how = "covered only in the steps before the trigger of the usecase in"
		}
		fmt.Fprintf(stdout, "    %s: %s%s\n", how, strings.Join(names, ", "), more)
	}
	if len(r.Marked) == 0 && r.NoCaller {
		fmt.Fprintf(stdout, "e2e: no scenario is marked e2e, so the e2e scenario-test spec lists none. the furumospec has no caller other than external systems, so an e2e test calls the entries in place of the caller, from the scenarios run before. it can cover %d call(s) and entry(s). if such tests are wanted, mark the main scenario of each feature, as a person decides, as in \"scenario name { e2e }\"\n", r.Total)
	} else if len(r.Marked) == 0 {
		fmt.Fprintf(stdout, "e2e: no scenario is marked e2e, so the e2e scenario-test spec lists none. the e2e tests can cover %d call(s) and entry(s). mark the main scenario of each feature, as a person decides, as in \"scenario name { e2e }\". then this section lists the calls that the marked scenarios do not cover\n", r.Total)
	} else {
		fmt.Fprintf(stdout, "e2e: %d scenario(s) marked e2e. they do not cover %d of the %d call(s) and entry(s). not an error\n", len(r.Marked), len(r.Unpassed)+len(r.Never), r.Total)
		for _, c := range r.Unpassed {
			call(c)
		}
	}
	if len(r.Never) > 0 {
		fmt.Fprintf(stdout, "calls that no scenario covers in the e2e scenario-test spec: %d\n", len(r.Never))
		for _, c := range r.Never {
			call(c)
		}
	}
	if len(r.Empty) > 0 {
		fmt.Fprintf(stdout, "scenarios marked e2e that have no e2e test case. none of their paths can be set up by running the systems together: %d\n", len(r.Empty))
		for _, s := range r.Empty {
			fmt.Fprintf(stdout, "  %s:%d: scenario %s\n", s.File, s.Line, s.Name)
		}
	}
}

// Gitのリビジョンから、起点のディレクトリの下のfurumospecを読む。作業ツリーは、変えない。
func loadGit(root, rev string) ([]*syntax.File, int) {
	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stderr = stderr
		out, err := cmd.Output()
		return string(out), err
	}
	// 起点のディレクトリより下のファイルを、起点からのパスで並べる。
	list, err := git("ls-tree", "-r", "--name-only", rev, "--", ".")
	if err != nil {
		fmt.Fprintf(stderr, "cannot read %s from git revision \"%s\"\n", root, rev)
		return nil, 2
	}
	var files []*syntax.File
	failed := 0
	for _, name := range strings.Split(strings.TrimSpace(list), "\n") {
		if !strings.HasSuffix(name, ".furumospec") {
			continue
		}
		src, err := git("show", rev+":./"+name)
		if err != nil {
			return nil, 2
		}
		f, errs := syntax.Parse(filepath.Join(root, name), src)
		for _, e := range errs {
			fmt.Fprintln(stderr, e)
		}
		if failed += len(errs); len(errs) == 0 {
			files = append(files, f)
		}
	}
	if len(files) == 0 && failed == 0 {
		fmt.Fprintf(stderr, "no .furumospec files under %s in git revision \"%s\"\n", root, rev)
		return nil, 2
	}
	return files, 0
}

// furumospecから生成する文書を出力する。
//
// sinceかbeforeDirがあれば、変更点だけの文書にする。変更の前のfurumospecを、Gitのリビジョンか、別のディレクトリから読む。
// kindの文書を1つ出す。outがあれば、そのファイルに書き出す。無ければ、標準出力に出す。
// scopeは、シナリオテスト仕様書で、見るsystem。空なら、全体で見る。
func views(root, out, only string, opts view.Options, since, beforeDir string, scope []string) int {
	files, failed, code := load(root)
	if code != 0 {
		return code
	}
	m, diags := model.Build(files)
	// エラーがあれば、何も出さない。誤った文が仕様書に出るため。出す文は check と同じ
	if notes, skips, errs := tally(failed, diags); errs > 0 {
		for _, d := range diags {
			fmt.Fprintln(stderr, d)
		}
		writeCuts(stderr, m)
		fmt.Fprintf(stderr, "%d error(s), %d warning(s)%s\n", errs, notes, skips)
		return 1
	}
	if err := m.SetScope(scope); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	diff := since != "" || beforeDir != ""
	// 未決事項の一覧と、テスト設計仕様書には、変更点だけの形を作らない。変更の前のfurumospecを読む前に言う。
	if diff && (only == "open-issues" || only == "test-design") {
		fmt.Fprintln(stderr, only+" has no diff-only form")
		return 2
	}
	var docs []view.Doc
	if !diff && !m.SplitKind(only) {
		docs = m.ViewsOf(only)
	}
	if n := m.NoE2ENotice(only); n != "" && !diff {
		fmt.Fprintln(stderr, n)
	}
	if !diff && m.SplitKind(only) {
		split := m.SplitViews(only)
		if len(split) == 0 {
			fmt.Fprintln(stderr, "furumospec has nothing for this document"+m.NothingReason(only))
			return 0
		}
		return writeSplit(split, out, only, opts)
	}
	if !diff && only == "open-issues" {
		docs = []view.Doc{m.OpenIssues()}
	}
	if diff {
		var before []*syntax.File
		if since != "" {
			before, code = loadGit(root, since)
		} else {
			before, _, code = load(beforeDir)
		}
		if code != 0 {
			return code
		}
		old, oldDiags := model.Build(before)
		if stopped(old, oldDiags) {
			return 1
		}
		// 変更の前のfurumospecに無いsystemを見ているときは、変更の前を、全体で見る。
		if err := old.SetScope(scope); err != nil {
			old.SetScope(nil)
		}
		docs = model.DiffViewsOf(old, m, only)
	}
	if !diff && only == "scenario-test-changes" {
		fmt.Fprintln(stderr, "scenario-test-changes needs -since or -before to pass the previous furumospec")
		return 2
	}
	for _, d := range docs {
		if strings.TrimSuffix(d.ID, ".diff") != only {
			continue
		}
		_, data, err := view.Render(d, opts)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if out == "" {
			stdout.Write(data)
			return 0
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if err := os.WriteFile(out, data, 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		return 0
	}
	// 中身の無い文書は、出さない。
	if diff {
		fmt.Fprintln(stderr, "no changes to show in this document")
	} else {
		fmt.Fprintln(stderr, "furumospec has nothing for this document"+m.NothingReason(only))
	}
	return 0
}

// groupごとに分けた文書を、outのディレクトリに書き出す。全体の目次はREADME.md。
// outが無いか、ファイルの名前（.mdか.csvで終わる）なら、書き出さずにエラーにする。標準出力に続けて出すと、
// 分けたつもりで1つの大きいファイルを受け取ることになる。
func writeSplit(docs []model.SplitDoc, out, kind string, opts view.Options) int {
	if out == "" || strings.HasSuffix(out, ".md") || strings.HasSuffix(out, ".csv") {
		fmt.Fprintf(stderr, "%s is split into one file per group. pass a directory with -out\n", kind)
		return 2
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	made := map[string]bool{}
	for _, sd := range docs {
		_, data, err := view.Render(sd.Doc, opts)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		if err := os.WriteFile(filepath.Join(out, sd.File), data, 0o644); err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
		made[sd.File] = true
	}
	// 今回作らなかったファイルは、消さずに、名前を報告する。groupを消したか、名前を変えたあとの古い仕様書か、
	// 人が置いたファイル。消すかどうかは、読んだ側が決める。
	entries, err := os.ReadDir(out)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	var stale []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() && !made[name] && (strings.HasSuffix(name, ".md") || strings.HasSuffix(name, ".csv")) {
			stale = append(stale, name)
		}
	}
	if len(stale) > 0 {
		fmt.Fprintf(stderr, "%s has file(s) that this run did not generate: %s\n", out, strings.Join(stale, ", "))
	}
	return 0
}

// スライスごとに状態遷移グラフを作り、要約を出力する。
func graph(root string) int {
	files, _, code := load(root)
	if code != 0 {
		return code
	}
	m, diags := model.Build(files)
	if stopped(m, diags) {
		return 1
	}
	for i, g := range m.Graphs() {
		note := ""
		if g.Partial {
			note = ". exceeded the limit, so it stopped partway"
		}
		if g.Untracked > 0 {
			note += fmt.Sprintf(". %d combination(s) not explored because a reference points to a record beyond the record limit", g.Untracked)
		}
		fmt.Fprintf(stdout, "graph %d: %d node(s) (%d waiting), %d edge(s)%s\n", i+1, g.Nodes, g.Waiting, g.Edges, note)
		fmt.Fprintf(stdout, "  state: %s\n", strings.Join(g.States, ", "))
		if len(g.Unreached) > 0 {
			fmt.Fprintf(stdout, "  values that appear in no node: %s\n", strings.Join(g.Unreached, ", "))
		}
		if g.Terminal > 0 {
			fmt.Fprintf(stdout, "  nodes with no edge to another node: %d. e.g. %s\n", g.Terminal, strings.Join(g.TerminalAt, " / "))
		}
	}
	return 0
}

// 状態遷移グラフを作る単位を、一覧にする。
func slices(root string) int {
	files, _, code := load(root)
	if code != 0 {
		return code
	}
	m, diags := model.Build(files)
	if stopped(m, diags) {
		return 1
	}
	for i, s := range m.Slices() {
		note := ""
		if s.Partial {
			note = ". some triggers skipped flow analysis, so state may be missing"
		}
		fmt.Fprintf(stdout, "slice %d: state combination limit is %s%s\n", i+1, s.Size, note)
		fmt.Fprintf(stdout, "  state: %s\n", strings.Join(s.States, ", "))
		if len(s.Triggers) == 0 {
			fmt.Fprintln(stdout, "  triggers that change it: none")
			continue
		}
		fmt.Fprintf(stdout, "  triggers that change it: %s\n", strings.Join(s.Triggers, ", "))
	}
	return 0
}

// 起点のディレクトリの下にある.furumospecのファイルの全部を読み込む。
// 構文のエラーは、その場で報告する。2つ目の戻り値は、構文のエラーの数。
func load(root string) ([]*syntax.File, int, int) {
	var paths []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".furumospec") {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return nil, 0, 2
	}
	if len(paths) == 0 {
		fmt.Fprintf(stderr, "no .furumospec files under %s\n", root)
		return nil, 0, 2
	}
	sort.Strings(paths)

	// ファイルごとに、並列に読み込む。結果は、パスの順に集める。
	type parsed struct {
		file *syntax.File
		errs []*syntax.Error
		err  error
	}
	results := make([]parsed, len(paths))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for i := 0; i < runtime.GOMAXPROCS(0); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				src, err := os.ReadFile(paths[j])
				if err != nil {
					results[j].err = err
					continue
				}
				results[j].file, results[j].errs = syntax.Parse(paths[j], string(src))
			}
		}()
	}
	for j := range paths {
		jobs <- j
	}
	close(jobs)
	wg.Wait()

	var files []*syntax.File
	failed := 0
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintln(stderr, r.err)
			return nil, 0, 2
		}
		if len(r.errs) > 0 {
			for _, e := range r.errs {
				fmt.Fprintln(stderr, e)
			}
			failed += len(r.errs)
			continue
		}
		files = append(files, r.file)
	}
	return files, failed, 0
}

// furumospecを読み込み、構文木か、宣言の種類ごとの数を出力する。
func parse(root string, asJSON bool) int {
	files, failed, code := load(root)
	if code != 0 {
		return code
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		enc.Encode(files)
	} else {
		for _, f := range files {
			fmt.Fprintf(stdout, "%s: %s\n", f.Path, summary(f))
		}
	}
	if failed > 0 {
		fmt.Fprintf(stderr, "%d error(s)\n", failed)
		return 1
	}
	return 0
}

// ファイルの中の宣言を種類ごとに数える。
func summary(f *syntax.File) string {
	counts := map[string]int{}
	var order []string
	var walk func(v any)
	walk = func(v any) {
		b, _ := json.Marshal(v)
		var raw any
		json.Unmarshal(b, &raw)
		var visit func(x any)
		visit = func(x any) {
			switch x := x.(type) {
			case map[string]any:
				if k, ok := x["kind"].(string); ok {
					if _, seen := counts[k]; !seen {
						order = append(order, k)
					}
					counts[k]++
				}
				for _, c := range x {
					visit(c)
				}
			case []any:
				for _, c := range x {
					visit(c)
				}
			}
		}
		visit(raw)
	}
	walk(f.Items)
	sort.Strings(order)
	var parts []string
	for _, k := range order {
		parts = append(parts, fmt.Sprintf("%s %d", k, counts[k]))
	}
	return strings.Join(parts, "、")
}

// 複数回書けるオプション。
type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

// ソースコードのマーカーと、furumospecの項目を照合する。
//
// 実装する側が読む。出すものが1つでもあれば、失敗として終わる。出すものは5種類。
// マーカーとして読めない行、furumospecに無い名前を参照するマーカー、ハッシュがまだ無いマーカー、
// furumospecが変わって見直しが要るコード、マーカーの無い項目。
//
// fillがtrueなら、先に、ハッシュが無いマーカーに、いまのハッシュを書き込む。ハッシュが合わないマーカーは、書き換えない。
// 見直したことの表明は、ソースコードの側で、マーカーのハッシュを消して行う。
func drift(root string, codeDirs []string, fill bool, scope []string, since, beforeDir string) int {
	files, _, code := load(root)
	if code != 0 {
		return code
	}
	m := model.BuildForDrift(files)
	if err := m.SetScope(scope); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	// マーカーの名前は、空白を取り除いて比べる。
	items := map[string]model.DriftItem{}
	var keys []string
	for _, it := range m.DriftItems() {
		key := marker.Normalize(it.Name)
		items[key] = it
		keys = append(keys, key)
	}
	markers, err := marker.Scan(codeDirs)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	// sinceかbeforeDirがあれば、変更の前のfurumospecと比べて、見直しが要る項目の、足された文と消えた文を出す。
	var before map[string]model.DriftItem
	if since != "" || beforeDir != "" {
		var old []*syntax.File
		if since != "" {
			old, code = loadGit(root, since)
		} else {
			old, _, code = load(beforeDir)
		}
		if code != 0 {
			return code
		}
		om := model.BuildForDrift(old)
		if err := om.SetScope(scope); err != nil {
			om.SetScope(nil)
		}
		before = map[string]model.DriftItem{}
		for _, it := range om.DriftItems() {
			before[marker.Normalize(it.Name)] = it
		}
	}
	found := 0
	marked := map[string]bool{}
	for _, mk := range markers {
		if mk.Problem == "" {
			marked[mk.Name] = true
		}
	}
	for _, mk := range markers {
		if mk.Problem != "" {
			fmt.Fprintf(stdout, "%s:%d: malformed marker: %s\n", mk.Path, mk.Line, mk.Problem)
			found++
			continue
		}
		it, ok := items[mk.Name]
		if ok && mk.Hash == "" && fill {
			if err := marker.Write(mk, it.Name, it.Hash); err != nil {
				fmt.Fprintf(stderr, "%s:%d: cannot write: %v\n", mk.Path, mk.Line, err)
				return 2
			}
			fmt.Fprintf(stdout, "%s:%d: wrote #%s: %s\n", mk.Path, mk.Line, it.Hash, it.Name)
			continue
		}
		switch {
		case !ok && before != nil && before[mk.Name].Name != "":
			fmt.Fprintf(stdout, "%s:%d: removed from furumospec: %s\n", mk.Path, mk.Line, before[mk.Name].Name)
		case !ok:
			fmt.Fprintf(stdout, "%s:%d: not in furumospec: %s%s\n", mk.Path, mk.Line, mk.Name, nearest(mk.Name, keys, items))
		case mk.Hash == "":
			fmt.Fprintf(stdout, "%s:%d: no hash: %s. use -fill to write it\n", mk.Path, mk.Line, it.Name)
		case mk.Hash != it.Hash:
			fmt.Fprintf(stdout, "%s:%d: changed in furumospec: %s\n", mk.Path, mk.Line, it.Name)
			if before != nil {
				explain(mk.Name, it, before, items, marked)
			}
		default:
			continue
		}
		found++
	}
	// マーカーの無い項目は、furumospecに書いた順に出す。
	var missing []model.DriftItem
	for _, key := range keys {
		if it := items[key]; it.Required && !marked[key] {
			missing = append(missing, it)
		}
	}
	sort.SliceStable(missing, func(i, j int) bool {
		if missing[i].Path != missing[j].Path {
			return missing[i].Path < missing[j].Path
		}
		return missing[i].Line < missing[j].Line
	})
	for _, it := range missing {
		fmt.Fprintf(stdout, "%s:%d: no marker: %s\n", it.Path, it.Line, it.Name)
		found++
	}
	if found > 0 {
		return 1
	}
	return 0
}

// furumospecに無い名前に、近い名前を添える。書き間違いを、すぐに直せるようにする。
// 勧めるのは、名前が近いときだけ。項目を消したときに、関係の無い項目を勧めないため。
//   - 前の「.」の区切りを書き落とした名前。furumospecの項目の名前が、「.」と、この名前で終わる。systemの名前の書き落としにあたる
//   - 編集距離が2以下の名前。1〜2文字の書き間違いにあたる
//
// 前は、最後の「.」から後ろが同じ項目と、編集距離が名前の長さの半分以下の項目を勧めていた。
// 長い名前どうしは、別の項目でも半分以下になり、消した操作に対して、別の画面の操作を勧めた。
func nearest(name string, keys []string, items map[string]model.DriftItem) string {
	var dropped []string
	best, bestDist := "", -1
	for _, key := range keys {
		if strings.HasSuffix(key, "."+name) {
			dropped = append(dropped, items[key].Name)
		}
		if d := distance([]rune(name), []rune(key)); bestDist < 0 || d < bestDist {
			best, bestDist = items[key].Name, d
		}
	}
	switch {
	case len(dropped) > 0 && len(dropped) <= 3:
		return ". did you mean: " + strings.Join(dropped, ", ")
	case bestDist >= 0 && bestDist <= 2:
		return ". did you mean: " + best
	}
	return ""
}

// 2つの文字列の編集距離。
func distance(a, b []rune) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// 見直しが要る項目について、変更の前と後で、足された文と消えた文を出す。
//
// 中の呼び出しにマーカーがあるときは、その呼び出しの中の文は出さない。呼び出しのマーカーの側に出る。
// 見直す場所を、いちばん細かいマーカーに絞るため。
func explain(key string, it model.DriftItem, before, items map[string]model.DriftItem, marked map[string]bool) {
	old, ok := before[key]
	if !ok {
		fmt.Fprintln(stdout, "  this item is not in the previous furumospec")
		return
	}
	// 前のfurumospecと、ハッシュが同じ。furumospecは変わっていない。マーカーのハッシュは、前のfurumospecのものでもない
	// （もっと前のfurumospecか、ハッシュの作り方が違う版のfurumoで書いた）。文を比べても差が無いので、文の順が変わったとは書かない
	if old.Hash == it.Hash {
		fmt.Fprintln(stdout, "  not changed since the previous furumospec. the marker's hash is not that of the previous furumospec either: it was written for an older furumospec, or by a furumo version that computes hashes differently")
		return
	}
	added, removed := model.DiffLines(old.Lines, it.Lines)
	// テストデータの行は、行ごとに、変わったテスト条件と、値の「前 → 後」を書く
	isData := func(l string) bool { return strings.HasPrefix(l, "test data ") }
	data := model.DiffDataLines(old.Lines, it.Lines)
	if len(data) > 0 || anyOf(added, isData) || anyOf(removed, isData) {
		added, removed = dropIf(added, isData), dropIf(removed, isData)
	}
	var inner []string
	for other := range marked {
		if !strings.HasPrefix(other, key+">") {
			continue
		}
		call := "call " + other[len(key)+1:] + "("
		in := func(line string) bool { return strings.HasPrefix(line, call) || strings.Contains(line, " > "+call) }
		keep := func(lines []string) []string {
			out := lines[:0:0]
			for _, l := range lines {
				if !in(l) {
					out = append(out, l)
				}
			}
			return out
		}
		a, r := keep(added), keep(removed)
		if len(a)+len(r) < len(added)+len(removed) {
			name := other
			if o, ok := items[other]; ok {
				name = o.Name
			}
			inner = append(inner, name)
		}
		added, removed = a, r
	}
	sort.Strings(inner)
	for _, name := range inner {
		fmt.Fprintf(stdout, "  call changed inside: %s. it appears at that call's marker\n", name)
	}
	// 文を1つの段で囲んだ（外した）だけの行は、まとめて1行にする
	var wraps []string
	added, removed, wraps = groupWraps(added, removed)
	for _, w := range wraps {
		fmt.Fprintf(stdout, "  %s\n", w)
	}
	for _, l := range removed {
		fmt.Fprintf(stdout, "  removed: %s\n", l)
	}
	for _, l := range added {
		fmt.Fprintf(stdout, "  added: %s\n", l)
	}
	for _, l := range data {
		fmt.Fprintf(stdout, "  %s\n", l)
	}
	if len(inner)+len(added)+len(removed)+len(data)+len(wraps) == 0 {
		fmt.Fprintln(stdout, "  only the order of statements changed")
	}
}

func anyOf(lines []string, f func(string) bool) bool {
	for _, l := range lines {
		if f(l) {
			return true
		}
	}
	return false
}

func dropIf(lines []string, f func(string) bool) []string {
	out := lines[:0:0]
	for _, l := range lines {
		if !f(l) {
			out = append(out, l)
		}
	}
	return out
}

// removed の行に、段（" > " で区切った1つ）を1つ挟むと added の行になる組を、挟んだ段ごとにまとめる。
// 2行以上の組だけをまとめる。外したときは、added と removed を入れ替えて同じに調べる。返す added と removed は、まとめなかった行。
func groupWraps(added, removed []string) (a, r, out []string) {
	pair := func(from, to []string, verb string) ([]string, []string, []string) {
		usedFrom, usedTo := map[int]bool{}, map[int]bool{}
		groups := map[string][][2]int{} // 挟んだ段までのパスごとの、from と to の番号の組
		var order []string
		for i, f := range from {
			fs := strings.Split(f, " > ")
		find:
			for j, t := range to {
				if usedTo[j] {
					continue
				}
				ts := strings.Split(t, " > ")
				if len(ts) != len(fs)+1 {
					continue
				}
				for k := range ts {
					rest := append(append([]string{}, ts[:k]...), ts[k+1:]...)
					if strings.Join(rest, " > ") != f {
						continue
					}
					p := strings.Join(ts[:k+1], " > ")
					if _, ok := groups[p]; !ok {
						order = append(order, p)
					}
					groups[p] = append(groups[p], [2]int{i, j})
					usedFrom[i], usedTo[j] = true, true
					break find
				}
			}
		}
		var lines []string
		for _, p := range order {
			g := groups[p]
			if len(g) < 2 {
				delete(usedFrom, g[0][0])
				delete(usedTo, g[0][1])
				continue
			}
			lines = append(lines, fmt.Sprintf("%s: %s (%d statements)", verb, p, len(g)))
		}
		var f2, t2 []string
		for i, f := range from {
			if !usedFrom[i] {
				f2 = append(f2, f)
			}
		}
		for j, t := range to {
			if !usedTo[j] {
				t2 = append(t2, t)
			}
		}
		return f2, t2, lines
	}
	removed, added, w1 := pair(removed, added, "wrapped in")
	added, removed, w2 := pair(added, removed, "unwrapped from")
	return added, removed, append(w1, w2...)
}

// 警告の数、省いた検査の数（最後の行に足す文）、エラーの数。failed は、構文のエラーで読めなかったものの数。
func tally(failed int, diags []*syntax.Error) (notes int, skips string, errs int) {
	skipped := 0
	for _, d := range diags {
		if d.Note {
			notes++
		}
		if model.Skipped(d) {
			skipped++
		}
	}
	// 省いた検査があれば、最後の行で分かるようにする。警告の1行だけでは、検査が通ったように見える。
	if skipped > 0 {
		skips = fmt.Sprintf(". %d check(s) skipped", skipped)
	}
	return notes, skips, failed + len(diags) - notes
}

// 打ち切った理由か、上限で探索しなかったもの。
func writeCuts(out io.Writer, m *model.Model) {
	if why := m.Stopped(); why != "" {
		fmt.Fprintln(out, why)
		return
	}
	for _, line := range m.Cuts() {
		fmt.Fprintln(out, line)
	}
}
