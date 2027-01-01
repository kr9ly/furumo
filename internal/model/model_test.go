package model

import (
	"os"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// furumospecを検査し、報告を返す。入る遷移と出る遷移の警告、画面遷移の警告、到達できない値と終端のノードの警告、describeの無い値の警告は除く。
// ほかの検査のテストは、stateを最後まで遷移させていない。screen間の画面遷移をgoで書いてもいない。
func build(t *testing.T, srcs ...string) []*syntax.Error {
	t.Helper()
	var out []*syntax.Error
	for _, d := range buildAll(t, srcs...) {
		if !strings.Contains(d.Msg, "has no incoming transition") && !strings.Contains(d.Msg, "has no outgoing transition") && !strings.Contains(d.Msg, "no go") && !strings.Contains(d.Msg, "following go") && !strings.Contains(d.Msg, "node") && !strings.Contains(d.Msg, "it has no describe") && !strings.Contains(d.Msg, "ends without showing the actor anything") && !strings.Contains(d.Msg, "what is visible during this value is not decided") {
			out = append(out, d)
		}
	}
	return out
}

func buildAll(t *testing.T, srcs ...string) []*syntax.Error {
	t.Helper()
	var files []*syntax.File
	for i, src := range srcs {
		f, errs := syntax.Parse(string(rune('a'+i))+".furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	_, diags := Build(files)
	return diags
}

func TestExampleResolves(t *testing.T) {
	src, err := os.ReadFile("../syntax/testdata/order.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range build(t, string(src)) {
		t.Error(d)
	}
}

const base = `actor 利用者
shape 端末の中 { }
`

func TestSplitFiles(t *testing.T) {
	diags := build(t,
		base+`system アプリ as 端末の中 { leave { untested "テストの題材" }
			on 起動する by 利用者 { go replace トップ }
			screen トップ { state タブ: 一 { screen 子 } | 二 }
		}`,
		`system アプリ as 端末の中 {
			screen 子 { on 戻る by 利用者 { go exit } }
		}`)
	for _, d := range diags {
		t.Error(d)
	}
}

func TestChildSeesParent(t *testing.T) {
	diags := build(t, base+`system アプリ as 端末の中 {
		entity 設定 { external "この題材の操作では作らない"; state 表示: 明るい | 暗い }
		screen トップ {
			given 設定: 設定 "この端末の設定"
			state ドロワー: 閉じている | 開いている
			state ページ: ホーム { screen ホーム }
			policy 何もしない { when fail 失敗 { } }
			process 閉じる() { move ドロワー: 閉じている | 開いている to 閉じている }
		}
		screen ホーム {
			on ドロワーを開く by 利用者 {
				when ドロワー is 開いている { ignore }
				when ドロワー is 閉じている {
					when 設定.表示 is 明るい | 暗い { }
					move ドロワー: 閉じている to 開いている
				}
			}
			on 戻る by 利用者 {
				call 閉じる()
				call 確かめる {
					policy 何もしない
					when result 済んだ { }
				}
			}
		}
	}`)
	for _, d := range diags {
		t.Error(d)
	}
}

func TestResolveErrors(t *testing.T) {
	cases := []struct {
		name string
		srcs []string
		want string
	}{
		{"shapeの不一致", []string{base + `shape 別 { }
			system A as 端末の中 { }`, `system A as 別 { }`}, "has inconsistent shapes"},
		{"宣言されていないshape", []string{`system A as 無い形 { }`}, `shape "無い形" is not declared`},
		{"ファイルをまたぐscreenの重複", []string{base + `system A as 端末の中 { screen S { } }`,
			`system A as 端末の中 { screen S { } }`}, `duplicate screen "S"`},
		{"entryとoperationの重複", []string{base + `system A as 端末の中 {
			entry e query by 利用者 { result 済んだ }
			operation e query { result 済んだ } }`}, `duplicate entry or operation "e"`},
		{"screenの入れ子のstateの重複", []string{base + `system A as 端末の中 { screen S {
			state ページ: 一 { state タブ: p | q } | 二 { state タブ: r | s } } }`}, `duplicate state "タブ"`},
		{"定義の無いscreen", []string{base + `system A as 端末の中 { screen S { state t: 一 { screen 無い } } }`}, `screen "無い" has no definition`},
		{"2箇所から参照したscreen", []string{base + `system A as 端末の中 {
			screen S { state t: 一 { screen 子 } | 二 { screen 子 } }
			screen 子 { } }`}, "is referred to from two places"},
		{"移る先の無いgo", []string{base + `system A as 端末の中 { leave { untested "テストの題材" } on 起動する by 利用者 { go replace 無い } }`}, `screen "無い"`},
		{"宣言されていない発生元", []string{base + `system A as 端末の中 { on x by 誰か { ignore } }`}, `the by source "誰か"`},
		{"無いstate", []string{base + `system A as 端末の中 { screen S {
			on x by 利用者 { when 無い is p { ignore } } } }`}, `state "無い" does not exist in screen "S" or any parent screen`},
		{"親から参照する子のstate", []string{base + `system A as 端末の中 { screen 親 {
			state t: 一 { screen 子 { state u: p | q } } | 二
			on x by 利用者 { when u is p { ignore } } } }`}, `state "u" does not exist in screen "親" or any parent screen`},
		{"親のstateと同じ名前", []string{base + `system A as 端末の中 { screen 親 {
			state t: 一 { screen 子 { state t: p | q } } | 二 } }`}, "is duplicate with a state of parent screen"},
		{"無い値", []string{base + `system A as 端末の中 { screen S { state t: p | q
			on x by 利用者 { move t: p to r } } }`}, `value "r" does not exist in state "t"`},
		{"無い入れ子のstate", []string{base + `system A as 端末の中 { screen S { state t: p | q { state u: a | b }
			on x by 利用者 { move t: p to q { v = a } } } }`}, `state "v" does not exist inside value "q"`},
		{"無いgiven", []string{base + `system A as 端末の中 {
			entry e query by 利用者 { when 注文.状況 is p { }; result 済んだ } }`}, `"注文" is not a given or a parameter`},
		{"無いentity", []string{base + `system A as 端末の中 {
			entry e query by 利用者 { given 注文: 注文 "x"; result 済んだ } }`}, `entity "注文" does not exist`},
		{"子の条件の無い子のstate", []string{base + `system A as 端末の中 {
			entity 注文 { external "この題材の操作では作らない"; many 明細 { state 状況: p | q } }
			entry e query by 利用者 { given 注文: 注文 "x"
				when 注文.明細.状況 is p { }; result 済んだ } }`}, "write none, any, or all at the start of the condition"},
		{"allの無い子のmove", []string{base + `system A as 端末の中 {
			entity 注文 { external "この題材の操作では作らない"; many 明細 { state 状況: p | q } }
			entry e command by 利用者 { given 注文: 注文 "x"
				move 注文.明細.状況: p to q
				result 済んだ } }`}, `write "move all"`},
		{"無い呼び出し先", []string{base + `system A as 端末の中 { on x by 利用者 { call B.操作() } }`}, `system "B" does not exist`},
		{"無いoperation", []string{base + `system A as 端末の中 { on x by 利用者 { call A.操作() } }`}, "is neither an entry nor an operation"},
		{"無いprocess", []string{base + `system A as 端末の中 { on x by 利用者 { call f() } }`}, `process "f" has no definition`},
		{"entryの引数の数", []string{base + `system A as 端末の中 { entity E { state s: p | q }
			entry 消す query(e: E) by 利用者 { result 済んだ }
			on x by 利用者 { call A.消す() { when result 済んだ { } } } }`}, `entry "消す" takes 1 argument(s). 0 given`},
		{"引数の数", []string{base + `system A as 端末の中 { entity E { state s: p | q }
			operation 消す command(e: E) { result 済んだ { move e.s: p to q } }
			on x by 利用者 { call A.消す() { when result 済んだ { } } } }`}, "takes 1 argument(s). 0 given"},
		{"processの外のcall self", []string{base + `system A as 端末の中 { on x by 利用者 { call self } }`}, "call self can only be written inside a process"},
		{"無いpolicy", []string{base + `system A as 端末の中 { on x by 利用者 { call f { policy 無い } } }`}, `policy "無い" has no definition`},
		{"無い始まりのトリガー", []string{base + `system A as 端末の中 { screen S { } }
			usecase U { from A.S.押す }`}, `trigger "押す" does not exist in screen "S"`},
		{"書くべき印が無い", []string{base + `shape 遠い { fail 届かない }
			system B as 遠い { entity E { state s: p | q }
				operation 変える command(e: E) { result 済んだ { move e.s: p to q } } }`}, "needs not applied or maybe applied"},
		{"効かない印", []string{base + `shape 遠い { fail 届かない not applied }
			system B as 遠い { operation 読む query { result 済んだ } }`}, "does not take not applied"},
	}
	for _, c := range cases {
		diags := build(t, c.srcs...)
		var msgs []string
		for _, d := range diags {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %qが報告されない。報告: %s", c.name, c.want, all)
		}
	}
}

// screenに、systemの直下のon、do、processと同じ名前は付けられない。1つの名前が2つの役割を持つ。
// doは、onと同じ表（Triggers）を引くので、onで検証する。
func TestScreenNameClashesWithTrigger(t *testing.T) {
	for _, c := range []struct{ name, decl, kind string }{
		{"on", `on 完了 by 利用者 { go push 完了 }`, "trigger"},
		{"process", `process 完了() { }`, "process"},
	} {
		errs := build(t, `actor 利用者
shape 端末の中 { }
system アプリ as 端末の中 {
  `+c.decl+`
  on 起動する by 利用者 { go replace 完了 }
  screen 完了 {
    show "完了したと表示される"
  }
}`)
		found := false
		for _, e := range errs {
			found = found || strings.Contains(e.Msg, `screen "完了" has the same name as the `+c.kind+` "完了" directly under system "アプリ"`)
		}
		if !found {
			t.Errorf("%s: 名前のぶつかりのエラーが無い: %v", c.name, errs)
		}
	}
}

// 警告には、指しているもののブロックに直接書いてあるアノテーションを、書いた順に添える。
// 入れ子のブロックの中のものと、エラーには、添えない。文の2行目からは、さらに字下げする。
func TestNoteAnnotations(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system アプリ as 中 { leave { untested "テストの題材" }
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 表示: 初め { show "初めと表示される" }
              | 済み {
                  show "済んだと表示される"
                  @note "済んだあとは、変わらない"
                  @todo "取り消しを書くか決める。
                         決めたら消す"
                  state 中: 甲 { @note "入れ子の中" }
                }
    on 押す by 利用者 {
      when 表示 is 初め { move 表示: 初め to 済み }
      when 表示 is 済み { ignore }
    }
  }
}`
	var got string
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, `"表示" has no outgoing transition from "済み"`) {
			got = d.Error()
			if len(d.Annotations) != 2 {
				t.Errorf("添えたアノテーション= %d個, want 2", len(d.Annotations))
			}
		}
		if !d.Note && len(d.Annotations) > 0 {
			t.Errorf("エラーに、アノテーションが添えてある: %v", d)
		}
	}
	want := `warning: "表示" has no outgoing transition from "済み"
  @note: 済んだあとは、変わらない
  @todo: 取り消しを書くか決める。
    決めたら消す`
	if !strings.HasSuffix(got, want) {
		t.Errorf("指摘=\n%s\nwant (末尾)\n%s", got, want)
	}
	if strings.Contains(got, "入れ子の中") {
		t.Errorf("入れ子のブロックのアノテーションが、添えてある:\n%s", got)
	}
}
