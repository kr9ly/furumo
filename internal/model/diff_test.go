package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 変更点の文書は、変わったscenarioの流れの全体を出して、追加した段階と、削除した段階に、ラベルを付ける。
// 変わっていないscenarioは、出さない。
func TestDiff(t *testing.T) {
	src := `actor 利用者
shape 外 { }
shape 中 { }
system 倉庫 as 外 {
  operation 引き当てる query {
    result 引き当てた
    fail 在庫が無い
  }
  operation 記録する query {
    result 記録した
  }
}
system 店 as 中 {
  entry 注文を確定する query by 利用者 {
    %s
    call 倉庫.引き当てる() {
      when result 引き当てた { }
      when fail 在庫が無い { fail 在庫切れ }
    }
    %s
    result 確定した
  }
  entry 注文を取り消す query by 利用者 {
    result 取り消した
  }
}
usecase 注文の確定 {
  from 店.注文を確定する
  case 倉庫.引き当てる is 引き当てた { scenario 在庫を引き当てて確定する }
  case 倉庫.引き当てる is 在庫が無い { scenario 在庫切れで断念する }
}
usecase 注文の取り消し {
  from 店.注文を取り消す
  %s
}`
	build := func(a, b, c string) *Model {
		f, errs := syntax.Parse("a.furumospec", strings.NewReplacer("%s", "").Replace(strings.Replace(strings.Replace(strings.Replace(src, "%s", a, 1), "%s", b, 1), "%s", c, 1)))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, _ := Build([]*syntax.File{f})
		return m
	}
	before := build(`@todo "記録するかどうかが決まっていない"`, "", "scenario 利用者が注文を取り消す")
	after := build("", "call 倉庫.記録する()", "scenario 利用者が取り消す")
	// 変更点は、文書ごとに分けて出る。シーケンス図、シナリオテスト仕様書、シナリオテストの差分。未決事項の一覧には、変更点だけの形が無い。
	got := ""
	var ids []string
	for _, d := range DiffViews(before, after) {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		got += string(data)
		ids = append(ids, d.ID)
	}
	if strings.Join(ids, " ") != "sequences.diff scenario-tests.diff scenario-test-changes.diff" {
		t.Errorf("文書が違う: %v", ids)
	}
	for _, want := range []string{
		// 引き当てたあとに、記録する呼び出しが増えた。流れの全体を出して、増えた行に【追加】を付ける。
		"### 1.1. 変更: 在庫を引き当てて確定する\n\n1. 利用者が注文を確定する\n2. 倉庫で引き当てる。結果: 「引き当てた」\n3. 【追加】倉庫で記録する。結果: 「記録した」\n4. 利用者に「確定した」を返す\n",
		// 名前を変えたscenarioは、増えたものと、無くなったものとして出る。
		"### 2.1. 追加: 利用者が取り消す\n",
		"### 2.2. 削除: 利用者が注文を取り消す\n",
		// この変更でテストするもの。追加したテストケースと、変更したテストケースを、変更の後の中身で出す。
		// シナリオテストの差分。テストケースの追加、変更、削除を、1行ずつ書く。
		"| 1 | 追加 | 利用者が取り消す |  |\n| 削除-1 | 削除 | 利用者が注文を取り消す | 【削除】~~「取り消した」を返す~~ |",
		// 名前を変えたscenarioのテストケースは、追加になる。実施するテストの一覧には、削除したテストケースを載せない。
		"| 1 | 利用者が取り消す |  | 1. 注文を取り消す | 「取り消した」を返す | 変わらない |\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	// 在庫切れのscenarioは、流れも、テストケースも、変わっていない。
	if strings.Contains(got, "在庫切れで断念する") {
		t.Errorf("変わっていないシナリオが出力にある。出力:\n%s", got)
	}
	// 成功の結果が1つしか無い呼び出し（記録する）を足しても、テストケースに載ることは変わらない。
	// 準備するものも、確かめるものも変わらないので、テストの差分には出ない。偽物の手直しは、driftのマーカーが拾う。
	if strings.Contains(got, "| 1 | 変更 | 在庫を引き当てて確定する |") {
		t.Errorf("成功するだけの呼び出しを足して、テストケースが変更になった。出力:\n%s", got)
	}
	// 成功の結果が2つ以上ある呼び出しにすると、どの結果を返すかが、事前条件の項目の差分として出る。
	f2, errs := syntax.Parse("a.furumospec", strings.NewReplacer("%s", "").Replace(strings.NewReplacer(
		"    result 引き当てた\n", "    result 引き当てた\n    result 一部を引き当てた\n",
		"      when result 引き当てた { }\n", "      when result 引き当てた { }\n      when result 一部を引き当てた { }\n",
	).Replace(strings.Replace(strings.Replace(src, "%s", "", 1), "%s", "call 倉庫.記録する()", 1))))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	partial, _ := Build([]*syntax.File{f2})
	got = ""
	for _, d := range DiffViews(after, partial) {
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		got += string(data)
	}
	want := "| 1 | 変更 | 在庫を引き当てて確定する | 事前条件: 【追加】倉庫の「引き当てる」の呼び出しが「引き当てた」を返す |"
	if !strings.Contains(got, want) {
		t.Errorf("%q が出力に無い。出力:\n%s", want, got)
	}
	if docs := DiffViews(before, before); len(docs) != 0 {
		t.Errorf("同じfurumospecどうしで、変更点の文書が%d個ある", len(docs))
	}
}

// 画面遷移図と、画面の構成の、変更点。全体を出して、追加したものと、削除したものに、ラベルを付ける。
func TestDiffScreens(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system アプリ as 中 { leave { untested "テストの題材" }
  screen 一覧 {
    state タブ: 新着 { screen 新着の一覧 { } } | %s
    on 選ぶ by 利用者 { go push %s }
    %s
  }
  screen 詳細 {
    on 戻る by 利用者 { go back }
  }
  %s
}`
	build := func(args ...string) *Model {
		text := src
		for _, a := range args {
			text = strings.Replace(text, "%s", a, 1)
		}
		f, errs := syntax.Parse("a.furumospec", text)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m, _ := Build([]*syntax.File{f})
		return m
	}
	before := build("人気 { screen 人気の一覧 { } }", "詳細", "on 設定を開く by 利用者 { go push 設定 }", "screen 設定 { on 戻る by 利用者 { go back } }")
	after := build("特集 { screen 特集の一覧 { } }", "動画", "", "screen 動画 { on 戻る by 利用者 { go back } }")
	got := ""
	for _, d := range DiffViews(before, after) {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "mermaid", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		got += string(data)
	}
	for _, want := range []string{
		// 画面の構成。入れ子の全体を出す。
		"- 一覧\n  - タブ = 新着: 新着の一覧\n  - 【追加】タブ = 特集: 特集の一覧\n  - 【削除】~~タブ = 人気: 人気の一覧~~\n- 詳細\n- 【追加】動画\n- 【削除】~~設定~~\n",
		// 画面遷移図。追加した画面と矢印、削除した画面と矢印に、ラベルを付ける。削除した矢印は、点線にする。
		"[\"【追加】動画\"]", "[\"【削除】設定\"]", "-->|\"【追加】\"| ", "-.->|\"【削除】\"| ",
		// 遷移の一覧。遷移先が変わった行、追加した行、削除した行だけを載せる。
		"| 一覧 | 選ぶ | 【削除】~~詳細~~<br>【追加】動画 | 入る矢印が無い |",
		// 変更の結果、どこからも来られなくなった画面は、備考の変更として出る。
		"| 詳細 | 戻る | 前の画面へ | 【追加】入る矢印が無い |",
		"| 動画 | 【追加】戻る | 前の画面へ |",
		"| 一覧 | 【削除】~~設定を開く~~ | 【削除】~~設定~~ |",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
	// 変わっていない行は、載せない。
	if strings.Contains(got, "| 新着") {
		t.Errorf("変わっていない行が出力にある。出力:\n%s", got)
	}
}
