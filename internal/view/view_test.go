package view

import (
	"strings"
	"testing"
)

func sample() Doc {
	return Doc{
		ID:      "sample",
		Title:   "見本",
		Readers: "テスター",
		Purpose: "出力の形を確かめる",
		Blocks: []Block{
			{Title: "表", Table: &Table{Columns: []string{"名前", "内容"}, Rows: [][]string{{"a", "x | y"}, {"b", "1,2"}}}},
			{Title: "図", Graph: &Graph{
				Nodes: []Node{{ID: "p", Label: "初め", Kind: "initial"}, {ID: "q", Label: "途中"}, {ID: "r", Label: "外", Kind: "external"}, {ID: "s", Label: "孤立"}},
				Edges: []Edge{{From: "p", To: "q", Label: "進む"}, {From: "q", To: "p", Label: "戻る", Kind: "dashed"}},
			}},
		},
	}
}

func TestRender(t *testing.T) {
	cases := []struct {
		name string
		opts Options
		want []string
	}{
		{"Markdownの表とMermaid", Options{"md", "mermaid", "steps"}, []string{
			"# 見本\n\n## 目次\n\n- [1. 表](#1-表)\n- [2. 図](#2-図)\n\n## 1. 表\n\n| 名前 | 内容 |\n|---|---|\n| a | x \\| y |\n",
			"```mermaid\nflowchart LR\n  n0([\"初め\"])\n  n1[\"途中\"]\n  n2[/\"外\"/]\n  n3[\"孤立\"]\n  n0 -->|\"進む\"| n1\n  n1 -.->|\"戻る\"| n0\n```",
		}},
		{"CSVの表", Options{"csv", "mermaid", "steps"}, []string{
			"```csv\n名前,内容\na,x | y\nb,\"1,2\"\n```",
		}},
		{"文字だけのグラフ", Options{"md", "text", "steps"}, []string{
			"```text\n初め（始まり）\n  → 途中: 進む\n途中\n  ⇢ 初め: 戻る\n外（外部の要因で起きる）\n  出る矢印が無い\n孤立\n  入る矢印も、出る矢印も無い\n```",
		}},
	}
	for _, c := range cases {
		_, data, err := Render(sample(), c.opts)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		for _, want := range c.want {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: %q が出力に無い。出力:\n%s", c.name, want, data)
			}
		}
	}
	if _, _, err := Render(sample(), Options{"md", "nai", "steps"}); err == nil || !strings.Contains(err.Error(), "グラフの形式「nai」は無い") {
		t.Errorf("無い形式のエラーが違う: %v", err)
	}
}

func TestRenderTree(t *testing.T) {
	d := Doc{ID: "tree", Title: "木", Readers: "テスター", Purpose: "入れ子の形を確かめる", Blocks: []Block{{Tree: []Branch{
		{Label: "親", Children: []Branch{{Label: "子", Children: []Branch{{Label: "孫"}}}, {Label: "子2"}}},
		{Label: "別の親"},
	}}}}
	_, data, err := Render(d, Options{"md", "text", "steps"})
	want := "\n- 親\n  - 子\n    - 孫\n  - 子2\n- 別の親\n"
	if err != nil || !strings.Contains(string(data), want) {
		t.Errorf("入れ子の箇条書きにならない: %v\n%s", err, data)
	}
}

// 形式を足すときは、アダプターを1つ登録する。
type arrowsOnly struct{}

func (arrowsOnly) Fence() string { return "text" }
func (arrowsOnly) Render(g *Graph) string {
	var b strings.Builder
	for _, e := range g.Edges {
		b.WriteString(e.From + ">" + e.To + "\n")
	}
	return b.String()
}

func TestRegisterGraph(t *testing.T) {
	RegisterGraph("arrows", arrowsOnly{})
	_, data, err := Render(sample(), Options{"md", "arrows", "steps"})
	if err != nil || !strings.Contains(string(data), "```text\np>q\nq>p\n```") {
		t.Errorf("登録したアダプターが使われない: %v\n%s", err, data)
	}
}

// ノードの中に行を持つグラフ。画面遷移図の形。
func rowsSample() Doc {
	return Doc{ID: "rows", Title: "行のある図", Blocks: []Block{{Graph: &Graph{
		Nodes: []Node{
			{ID: "a", Label: "一覧", Lines: []string{"並び: 新着 | 人気"}, Rows: []Row{{ID: "0", Label: "選ぶ"}, {ID: "1", Label: "閉じる", Note: "前のscreenへ"}}},
			{ID: "b", Label: "詳細", Rows: []Row{{ID: "0", Label: "戻る", Note: "前のscreenへ"}}},
		},
		Edges: []Edge{{From: "a", FromRow: "0", To: "b"}},
	}}}}
}

func TestRenderRows(t *testing.T) {
	cases := []struct {
		graph string
		want  []string
	}{
		{"text", []string{"一覧\n  並び: 新着 | 人気\n  ・選ぶ → 詳細\n  ・閉じる → 前のscreenへ\n  入る矢印が無い\n詳細\n  ・戻る → 前のscreenへ\n"}},
		{"mermaid", []string{`n0 -->|"選ぶ"| n1`}},
	}
	for _, c := range cases {
		_, data, err := Render(rowsSample(), Options{"md", c.graph, "steps"})
		if err != nil {
			t.Errorf("%s: %v", c.graph, err)
			continue
		}
		for _, want := range c.want {
			if !strings.Contains(string(data), want) {
				t.Errorf("%s: %q が出力に無い。出力:\n%s", c.graph, want, data)
			}
		}
	}
}

func TestRenderSub(t *testing.T) {
	d := Doc{ID: "sub", Title: "手順", Readers: "テスター", Purpose: "入れ子のまとまりと、番号つきの一覧の形を確かめる", Blocks: []Block{{
		Title: "場合1",
		Sub: []Block{
			{Title: "条件", Tree: []Branch{{Label: "鍵が無い"}}},
			{Title: "流れ", Ordered: true, Tree: []Branch{{Label: "保存する", Children: []Branch{{Label: "相手の側で起きること"}}}, {Label: "表示する"}}},
		},
	}}}
	_, data, err := Render(d, Options{"md", "text", "steps"})
	// 目次は、見出しの全部の階層を載せる。見出しへのリンクにする。
	want := "# 手順\n\n## 目次\n\n- [1. 場合1](#1-場合1)\n  - [1.1. 条件](#11-条件)\n  - [1.2. 流れ](#12-流れ)\n\n## 1. 場合1\n\n### 1.1. 条件\n\n- 鍵が無い\n\n### 1.2. 流れ\n\n1. 保存する\n   - 相手の側で起きること\n2. 表示する\n"
	if err != nil || !strings.Contains(string(data), want) {
		t.Errorf("入れ子のまとまりにならない: %v\n%s", err, data)
	}
}

func TestRenderSeq(t *testing.T) {
	d := Doc{ID: "seq", Title: "やりとり", Readers: "テスター", Purpose: "流れの形を確かめる", Blocks: []Block{{Seq: &Sequence{
		Participants: []Participant{{Name: "利用者", Actor: true}, {Name: "アプリ"}, {Name: "サーバー"}, {Name: "記録"}},
		Steps: []Step{
			{From: "利用者", To: "アプリ", Label: "押す", Kind: "call"},
			{From: "アプリ", To: "サーバー", Label: "取る", Kind: "call"},
			{From: "サーバー", To: "記録", Label: "残す", Kind: "call"},
			{From: "記録", To: "サーバー", Label: "残した", Kind: "return"},
			{From: "サーバー", To: "アプリ", Label: "取れない", Kind: "return", Fail: true},
			{From: "アプリ", To: "利用者", Label: "取れなかったと表示する", Kind: "show"},
			{From: "アプリ", To: "サーバー", Label: "知らせる", Kind: "send"},
		},
	}}}}
	cases := map[string]string{
		"mermaid": "```mermaid\nsequenceDiagram\n  actor p0 as 利用者\n  participant p1 as アプリ\n  participant p2 as サーバー\n  participant p3 as 記録\n  p0->>p1: 押す\n  p1->>p2: 取る\n  p2->>p3: 残す\n  p3-->>p2: 残した\n  p2-->>p1: エラー: 取れない\n  p1-->>p0: 取れなかったと表示する\n  p1-)p2: 知らせる\n```",
		"steps":   "1. 利用者が押す\n2. サーバーで取る。結果: エラー「取れない」\n   - サーバーが記録で残す。結果: 「残した」\n3. 表示: 取れなかったと表示する\n4. サーバーで知らせる。応答を待たない\n",
	}
	for name, want := range cases {
		_, data, err := Render(d, Options{"md", "text", name})
		if err != nil || !strings.Contains(string(data), want) {
			t.Errorf("%s: %v\n%s", name, err, data)
		}
	}
}

func TestSlug(t *testing.T) {
	if got := slug("2. 注文の確定: 在庫を引き当てて確定する"); got != "2-注文の確定-在庫を引き当てて確定する" {
		t.Errorf("見出しへのリンクの先が違う: %s", got)
	}
}

// 変わった段階は、文の先頭に、変更のラベルを書く。削除した段階は、半透明の背景で囲む。
func TestRenderChangedSteps(t *testing.T) {
	d := Doc{ID: "c", Title: "変更", Blocks: []Block{{Title: "流れ", Seq: &Sequence{
		Participants: []Participant{{Name: "利用者", Actor: true}, {Name: "アプリ"}},
		Steps: []Step{
			{From: "利用者", To: "アプリ", Label: "押す", Kind: "call"},
			{From: "アプリ", Label: "確かめる", Kind: "cond", Change: "追加"},
			{From: "アプリ", To: "利用者", Label: "見せる", Kind: "show", Change: "追加"},
			{From: "アプリ", To: "利用者", Label: "知らせる", Kind: "show", Change: "削除"},
			{From: "アプリ", To: "利用者", Label: "終わる", Kind: "show"},
		},
	}}}}
	_, data, err := Render(d, Options{"md", "mermaid", "mermaid"})
	want := "  p0->>p1: 押す\n  Note over p1: 【追加】確かめる\n  p1-->>p0: 【追加】見せる\n  rect rgba(128, 128, 128, 0.2)\n  p1-->>p0: 【削除】知らせる\n  end\n  p1-->>p0: 終わる\n"
	if err != nil || !strings.Contains(string(data), want) {
		t.Errorf("変わった段階に、ラベルが付かない: %v\n%s", err, data)
	}
}
