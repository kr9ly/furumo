package model

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 手順の探索のキーから外すstateの判定（stepkey.go）。外せる形と外せない形を、対にして置く。
// どのテストも、検証モード（VerifyStepKey）で、全部のstateで区別する探索と比べながら流れる。
const stepKeySrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない }
system サーバー as 遠い {
  entity 記録 { external "この題材の操作では作らない" }
  entry 保存する query() by アプリ {
    given r: 記録 "保存する設定"
    result 保存した
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    on 設定へ進む by 人 { describe "設定へ進む"; go push 設定 }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 詳細を閉じる by 人 { describe "詳細を閉じる"; go back }
  }
  screen 設定 {
    describe "設定の画面"
%SCREEN
    on 閉じる by 人 { describe "閉じる"; go back }
  }
}
usecase 設定する by 人 {
  from アプリ.詳細.詳細を閉じる { scenario 詳細を閉じる }
%UC
}
`

// furumospecを作り、キーから外したstateの名前（設定の画面のもの）と、エラーを返す。
func stepKeyIgnored(t *testing.T, screen, uc string) (map[string]bool, []string) {
	t.Helper()
	src := strings.NewReplacer("%SCREEN", screen, "%UC", uc).Replace(stepKeySrc)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		if !d.Note {
			msgs = append(msgs, d.Error())
		}
	}
	out := map[string]bool{}
	for k := range m.stepIgnore[m.Systems["アプリ"]] {
		if name, ok := strings.CutPrefix(k, "設定\x00"); ok {
			out[name] = true
		}
	}
	return out, msgs
}

func TestStepKeyIgnoredStates(t *testing.T) {
	toggle := func(x string) string {
		return `    on ` + x + `を切り替える by 人 {
      describe "` + x + `を切り替える"
      when ` + x + ` is 切 { move ` + x + `: 切 to 入 }
      when ` + x + ` is 入 { move ` + x + `: 入 to 切 }
    }
`
	}
	state := func(x string) string {
		return `    state ` + x + `: 切 { show "` + x + `は切" } | 入 { show "` + x + `は入" }
`
	}
	cases := []struct {
		name          string
		screen, uc    string
		ignored, kept []string
		errors        bool // furumospecとしてはエラーがある形（判定だけを見る）
	}{
		{
			name:    "切り替えるだけの分岐は外せる",
			screen:  state("通知") + state("音") + toggle("通知") + toggle("音"),
			ignored: []string{"通知", "音"},
		},
		{
			name:   "分岐の中にgoがあれば外せない",
			screen: state("通知") + "    on 進む by 人 { describe \"進む\"\n      when 通知 is 切 { ignore }\n      when 通知 is 入 { go push 詳細 }\n    }\n" + toggle("通知"),
			kept:   []string{"通知"},
		},
		{
			name:    "goal が読まなければ外せる",
			screen:  state("通知") + toggle("通知") + "    on 確かめる by 人 { describe \"確かめる\"\n      when 通知 is 入 { show \"入と分かる\" }\n      when 通知 is 切 { show \"切と分かる\" }\n    }\n",
			uc:      "  from アプリ.設定.確かめる { scenario 確かめる }",
			ignored: []string{"通知"},
		},
		{
			name:   "goal が読めば外せない",
			screen: state("通知") + toggle("通知") + "    on 確かめる by 人 { describe \"確かめる\"\n      when 通知 is 入 { show \"入と分かる\" }\n      when 通知 is 切 { show \"切と分かる\" }\n    }\n",
			uc:     "  from アプリ.設定.確かめる {\n    case 通知 is 入 { scenario 入と確かめる }\n    case 通知 is 切 { scenario 切と確かめる }\n  }",
			kept:   []string{"通知"},
		},
		{
			name:    "doの条件が読まなければ外せる",
			screen:  state("通知") + toggle("通知") + state("表示") + "    do 読む while 表示 is 切 { describe \"読む\"; move 表示: 切 to 入 }\n",
			ignored: []string{"通知"},
			kept:    []string{"表示"},
		},
		{
			name:   "doの条件が読めば外せない",
			screen: state("通知") + toggle("通知") + state("表示") + "    do 読む while 通知 is 入 and 表示 is 切 { describe \"読む\"; move 表示: 切 to 入 }\n",
			kept:   []string{"通知", "表示"},
		},
		{
			name:    "値を全部覆う分岐のあとにgoがあっても外せる",
			screen:  state("通知") + "    on 進む by 人 { describe \"進む\"\n      when 通知 is 切 { move 通知: 切 to 入 }\n      when 通知 is 入 { ignore }\n      go push 詳細\n    }\n",
			ignored: []string{"通知"},
		},
		{
			name:   "値を全部覆っていない分岐のあとにgoがあれば外せない",
			screen: state("通知") + "    on 進む by 人 { describe \"進む\"\n      when 通知 is 切 { move 通知: 切 to 入 }\n      go push 詳細\n    }\n",
			kept:   []string{"通知"},
			errors: true,
		},
		{
			name:    "囲むwhenが絞ったmoveの遷移元は、あとにgoがあっても外せる",
			screen:  state("通知") + "    on 進む by 人 { describe \"進む\"\n      when 通知 is 切 { move 通知: 切 to 入 }\n      when 通知 is 入 { move 通知: 入 to 切 }\n      go push 詳細\n    }\n",
			ignored: []string{"通知"},
		},
		{
			name:   "絞っていないmoveの遷移元は、あとにgoがあれば外せない",
			screen: state("通知") + "    on 進む by 人 { describe \"進む\"; move 通知: 切 to 入; go push 詳細 }\n",
			kept:   []string{"通知"},
			errors: true,
		},
		{
			name: "切り替えるたびに保存しても、切り替えの値は外せる",
			screen: state("通知") + `    state 保存: 済み { show "保存した" } | 保存中 { leave to 済み; show "保存している" } | 失敗 { show "保存できなかった" }
    on 通知を切り替える by 人 {
      describe "通知を切り替える"
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when 通知 is 切 { move 通知: 切 to 入 }
        when 通知 is 入 { move 通知: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.保存する() {
          when result 保存した { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
        }
      }
    }
`,
			ignored: []string{"通知"},
			kept:    []string{"保存"},
		},
		{
			name: "入力の途中の値が送れるかを決めるフォームは外せない",
			screen: state("名前") + state("本文") + `    on 名前を入れる by 人 { describe "名前を入れる"; when 名前 is 切 { move 名前: 切 to 入 } when 名前 is 入 { ignore } }
    on 本文を入れる by 人 { describe "本文を入れる"; when 本文 is 切 { move 本文: 切 to 入 } when 本文 is 入 { ignore } }
    on 送る by 人 {
      describe "送る"
      when 名前 is 切 { show "名前が無いと表示される" }
      when 名前 is 入 {
        when 本文 is 切 { show "本文が無いと表示される" }
        when 本文 is 入 { call サーバー.保存する() { when result 保存した { go push 詳細 } when fail 通信できない { ignore } } }
      }
    }
`,
			kept: []string{"名前", "本文"},
		},
		{
			name: "絞り込みの条件は外せて、検索の結果は外せない",
			screen: `    state 並び: 新しい順 { show "新しい順" } | 安い順 { show "安い順" }
    state 結果: まだ { show "結果は無い" } | 読み込み中 { leave to まだ; show "読み込み中" } | 一覧 { show "一覧が表示される" }
    on 並びを変える by 人 { describe "並びを変える"; when 並び is 新しい順 { move 並び: 新しい順 to 安い順 } when 並び is 安い順 { move 並び: 安い順 to 新しい順 } }
    on 検索する by 人 {
      describe "検索する"
      when 結果 is 読み込み中 { ignore }
      when 結果 is まだ | 一覧 {
        move 結果: まだ | 一覧 to 読み込み中
        call サーバー.保存する() {
          when result 保存した { move 結果: 読み込み中 to 一覧 }
          when fail 通信できない { move 結果: 読み込み中 to まだ }
        }
      }
    }
    on 一覧を開く by 人 { describe "一覧を開く"; when 結果 is 一覧 { go push 詳細 } when 結果 is まだ | 読み込み中 { ignore } }
`,
			ignored: []string{"並び"},
			kept:    []string{"結果"},
		},
		{
			name: "タブは外せず、タブの中の並びは外せる",
			screen: `    state タブ: 見た { screen 見た履歴 } | 買った { screen 買った履歴 }
    on 見たのタブを押す by 人 { describe "見たのタブを押す"; go 見た履歴 }
    on 買ったのタブを押す by 人 { describe "買ったのタブを押す"; go 買った履歴 }
  }
  screen 見た履歴 {
    describe "見た履歴のタブ"
    state 見た並び: 新しい順 { show "新しい順" } | 古い順 { show "古い順" }
    on 見た並びを変える by 人 { describe "見た並びを変える"; when 見た並び is 新しい順 { move 見た並び: 新しい順 to 古い順 } when 見た並び is 古い順 { move 見た並び: 古い順 to 新しい順 } }
    on 見た履歴を開く by 人 { describe "見た履歴を開く"; go push 詳細 }
  }
  screen 買った履歴 {
    describe "買った履歴のタブ"
    on 買った履歴を開く by 人 { describe "買った履歴を開く"; go push 詳細 }
`,
			kept: []string{"タブ"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ignored, errs := stepKeyIgnored(t, c.screen, c.uc)
			if !c.errors && len(errs) > 0 {
				t.Fatalf("エラー: %v", errs)
			}
			for _, x := range c.ignored {
				if !ignored[x] {
					t.Errorf("%q を外していない（外したもの: %v）", x, ignored)
				}
			}
			for _, x := range c.kept {
				if ignored[x] {
					t.Errorf("%q を外した（外したもの: %v）", x, ignored)
				}
			}
		})
	}
}

// タブの中の画面のstateは、その画面の名前でキーに入る。上のテストは、設定の画面のものしか見ないので、ここで見る。
func TestStepKeyIgnoresNestedScreenStates(t *testing.T) {
	src := strings.NewReplacer("%SCREEN", `    state タブ: 見た { screen 見た履歴 } | 買った { screen 買った履歴 }
    on 見たのタブを押す by 人 { describe "見たのタブを押す"; go 見た履歴 }
    on 買ったのタブを押す by 人 { describe "買ったのタブを押す"; go 買った履歴 }
  }
  screen 見た履歴 {
    describe "見た履歴のタブ"
    state 見た並び: 新しい順 { show "新しい順" } | 古い順 { show "古い順" }
    on 見た並びを変える by 人 { describe "見た並びを変える"; when 見た並び is 新しい順 { move 見た並び: 新しい順 to 古い順 } when 見た並び is 古い順 { move 見た並び: 古い順 to 新しい順 } }
  }
  screen 買った履歴 {
    describe "買った履歴のタブ"
`, "%UC", "").Replace(stepKeySrc)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	if ig := m.stepIgnore[m.Systems["アプリ"]]; !ig[valKey("見た履歴", "見た並び")] {
		t.Errorf("タブの中の並びを外していない: %v", ig)
	}
}

// 手順の探索が読む文と条件の種類（stepper の run、call、cond の型の分岐）は、どれも、キーから外すstateの判定
// （keyRel）も読むか、判定に要らない理由を、ここに書いてあること。手順の探索に、stateを読む文を足して、判定に
// 足し忘れると、このテストが落ちる。
func TestStepKeyCoversStepperStatements(t *testing.T) {
	noEffect := map[string]string{
		"Show":   "見えるものを手順の行に足すだけ。キーに入る部分を変えない",
		"Send":   "手順の探索は、送信をたどらない",
		"Ignore": "見えるものを手順の行に足すだけ",
	}
	fset := token.NewFileSet()
	cases := func(file string, recv string, names map[string]bool) map[string]bool {
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Recv == nil || len(fd.Recv.List) != 1 {
				continue
			}
			star, ok := fd.Recv.List[0].Type.(*ast.StarExpr)
			if !ok || star.X.(*ast.Ident).Name != recv || (names != nil && !names[fd.Name.Name]) {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				cc, ok := n.(*ast.CaseClause)
				if !ok {
					return true
				}
				for _, e := range cc.List {
					if st, ok := e.(*ast.StarExpr); ok {
						if sel, ok := st.X.(*ast.SelectorExpr); ok && sel.X.(*ast.Ident).Name == "syntax" {
							out[sel.Sel.Name] = true
						}
					}
				}
				return true
			})
		}
		return out
	}
	read := cases("steps.go", "stepper", map[string]bool{"run": true, "call": true, "cond": true})
	judged := cases("stepkey.go", "keyRel", nil)
	for name := range cases("stepkey.go", "Model", map[string]bool{"stepIgnoredStates": true}) {
		judged[name] = true
	}
	if len(read) < 10 {
		t.Fatalf("手順の探索の分岐を読めていない: %v", read)
	}
	for name := range read {
		if !judged[name] && noEffect[name] == "" {
			t.Errorf("手順の探索は syntax.%s を読むが、キーから外すstateの判定（stepkey.go）は読まない。判定に足すか、要らない理由をこのテストに書く", name)
		}
	}
}

// 検証モードが、外したキーの探索を、実際に比べていること。打ち切りで比べなかった数だけが増えて、何も比べていない、
// にならないようにする。
func TestStepKeyVerifyCompares(t *testing.T) {
	if !verifyStepKey {
		t.Skip("確かめのモードが立っていない")
	}
	before, _ := StepKeyChecks()
	ignored, errs := stepKeyIgnored(t, `    state 通知: 切 { show "通知は切" } | 入 { show "通知は入" }
    on 通知を切り替える by 人 { describe "通知を切り替える"; when 通知 is 切 { move 通知: 切 to 入 } when 通知 is 入 { move 通知: 入 to 切 } }
    on 進む by 人 { describe "進む"; go push 詳細 }
`, "")
	if len(errs) > 0 || !ignored["通知"] {
		t.Fatalf("通知を外す題材になっていない: %v %v", ignored, errs)
	}
	if after, _ := StepKeyChecks(); after == before {
		t.Errorf("外したキーの探索を、1つも比べていない")
	}
}
