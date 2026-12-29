package model

import (
	"regexp"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

func TestViews(t *testing.T) {
	src := strings.Replace(waiting, "%s", "", 1)
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	got := map[string]string{}
	for _, d := range m.Views() {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		got[d.ID] = plain(string(data))
	}
	wants := map[string][]string{
		"navigation": {"### 全体\n\n```text\n開始\n  → S\nS\n  出る矢印が無い\n```", "### 遷移の一覧\n\n| 遷移元 | 遷移が起きるとき | 遷移先 | 備考 |\n|---|---|---|---|\n| 開始 | 起動 | S |  |\n| S |  |  | 出る矢印が無い |"},
	}
	for id, list := range wants {
		for _, want := range list {
			if !strings.Contains(got[id], want) {
				t.Errorf("%s: %q が出力に無い。出力:\n%s", id, want, got[id])
			}
		}
	}
}

func TestSequences(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 遠い { fail 断線 not applied }
system 倉庫 as 遠い {
  entity 在庫 { state 状況: ある | 無い }
  operation 引き当てる command(在庫: 在庫) {
    result 引き当てた { move 在庫.状況: ある to 無い }
    fail 在庫が無い
  }
}
system 店 as 中 {
  entity 注文 { state 状況: 受付 | 確定 | 断念 }
  entry 注文を確定する command by 利用者 {
    given 注文: 注文 "指定した注文"
    given 在庫: 倉庫.在庫 "その注文の在庫"
    when 注文.状況 is 確定 | 断念 { fail 確定できない }
    when 注文.状況 is 受付 {
      call 倉庫.引き当てる(在庫) {
        when result 引き当てた { }
        when fail 在庫が無い { move 注文.状況: 受付 to 断念
          fail 在庫切れ }
        when fail 断線 { fail つながらない }
      }
      move 注文.状況: 受付 to 確定
      result 確定した
    }
  }
}
usecase 注文の確定 {
  from 店.注文を確定する
  case 注文.状況 is 受付 {
    case 倉庫.引き当てる is 在庫が無い { scenario 在庫切れで断念する }
    case 倉庫.引き当てる is 断線 { scenario つながらずに終わる }
    case 倉庫.引き当てる is 引き当てた { }
    scenario 在庫を引き当てて確定する
  }
  case 注文.状況 is 確定 | 断念 { scenario 確定済みの注文を確定しようとする }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var got string
	for _, d := range m.Views() {
		if d.ID == "sequences" {
			_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			if err != nil {
				t.Fatal(err)
			}
			got = plain(string(data))
		}
	}
	for _, want := range []string{
		"### 在庫切れで断念する\n\n1. 事前条件: 指定した注文は「状態「注文.状況」が「受付」」\n2. 利用者が注文を確定する\n3. 倉庫で引き当てる。結果: エラー「在庫が無い」\n4. 利用者にエラー「在庫切れ」を返す\n",
		"### 在庫を引き当てて確定する\n\n1. 事前条件: 指定した注文は「状態「注文.状況」が「受付」」\n2. 利用者が注文を確定する\n3. 倉庫で引き当てる。結果: 「引き当てた」\n4. 利用者に「確定した」を返す\n",
		"### 確定済みの注文を確定しようとする\n\n1. 事前条件: 指定した注文は「状態「注文.状況」が「確定」か「断念」」\n2. 利用者が注文を確定する\n3. 利用者にエラー「確定できない」を返す\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
}

// 出力する文書に、furumospecの構文のキーワードが現れないことを検証する。
// 文書を読む人は、furumospecの書き方を知らない。一般的な技術用語に言い換えて書く。
func TestViewsHaveNoKeywords(t *testing.T) {
	keyword := regexp.MustCompile(`\b(screen|entry|operation|state|scenario|usecase|untested|manual|actor|system|shape|invariant|never|external|move|call|send|fail|result|go|when|given|policy|process|idempotent|many|entity|describe)\b`)
	src := strings.Replace(waiting, "%s", "", 1) + `
usecase 押して取る {
  from A.S.押す
  @todo "取れない場合を、利用者にどう見せるかが決まっていない"
  case s is 初め {
    case サーバー.取る is 取れた { scenario 取れる }
    case サーバー.取る is 届かない { scenario 取れない }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	docs := m.Views()
	if len(docs) != 5 {
		t.Fatalf("文書が%d個ある。画面の構成、画面遷移図、シーケンス図、シナリオテスト仕様書、未決事項の一覧の5つのはず", len(docs))
	}
	for _, d := range docs {
		for _, graph := range []string{"text", "mermaid"} {
			_, data, err := view.Render(d, view.Options{Table: "md", Graph: graph, Seq: "steps"})
			if err != nil {
				t.Fatal(err)
			}
			// コードブロックの言語の名前は、文ではない。
			text := strings.ReplaceAll(string(data), "```text", "")
			if found := keyword.FindAllString(text, -1); len(found) > 0 {
				t.Errorf("%s: 構文のキーワードが出力にある: %v\n%s", d.ID, found, data)
			}
		}
	}
}

// stateの値にdescribeを書くと、シナリオの条件が、その文になる。
func TestDescribe(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system 店 as 中 {
  entity 注文 {
    state 状況: 受付 { describe "注文が、受け付けたままになっている" } | 確定
    many 明細 {
      state 状態: 仮 { describe "仮の明細"
                       external "利用者が明細を足す" }
                | 済み
    }
  }
  entry 確定する command by 利用者 {
    given 注文: 注文 "指定した注文"
    when any 注文.明細.状態 is 仮 { fail 仮の明細が残っている }
    when none 注文.明細.状態 is 仮 {
      when 注文.状況 is 確定 { fail 確定済み }
      when 注文.状況 is 受付 {
        move 注文.状況: 受付 to 確定
        result 確定した
      }
    }
  }
}
usecase 注文の確定 {
  from 店.確定する
  case any 注文.明細.状態 is 仮 { scenario 仮の明細が残っていて確定できない }
  case none 注文.明細.状態 is 仮 {
    case 注文.状況 is 受付 { scenario 確定する }
    case 注文.状況 is 確定 { scenario 確定済みの注文を確定しようとする }
  }
}`
	var notes []string
	for _, d := range buildAll(t, src) {
		notes = append(notes, d.Error())
	}
	all := strings.Join(notes, "\n")
	// describeの無い値が条件に出ると、警告する。describeのある値は、警告しない。
	if want := `a.furumospec:5: warning: value "確定" appears in a condition of a usecase's case. it has no describe, so the state's name appears as is in the document generated from the furumospec`; !strings.Contains(all, want) {
		t.Errorf("%q が報告されない。報告:\n%s", want, all)
	}
	if strings.Contains(all, `value "受付" appears in a condition`) || strings.Contains(all, `value "仮" appears in a condition`) {
		t.Errorf("describeのある値が指摘されている:\n%s", all)
	}
	f, _ := syntax.Parse("a.furumospec", src)
	m, _ := Build([]*syntax.File{f})
	var got string
	for _, d := range m.Views() {
		if d.ID == "sequences" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			got = plain(string(data))
		}
	}
	for _, want := range []string{
		"### 仮の明細が残っていて確定できない\n\n1. 事前条件: 指定した注文は「仮の明細が1件以上ある」\n2. 利用者が確定する\n",
		"### 確定する\n\n1. 事前条件: 指定した注文は「仮の明細が1件も無い」\n2. 事前条件: 指定した注文は「注文が、受け付けたままになっている」\n3. 利用者が確定する\n",
		"### 確定済みの注文を確定しようとする\n\n1. 事前条件: 指定した注文は「仮の明細が1件も無い」\n2. 事前条件: 指定した注文は「状態「注文.状況」が「確定」」\n3. 利用者が確定する\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
}

// 画面が自分で始める処理から始まるusecaseでは、その画面を表示させた利用者の操作を、流れのユースケースのトリガーにする。
func TestScenarioOrigin(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 取る query { result 取れた } }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace 親 }
  screen 親 {
    state ページ: 一覧 | 詳細 { screen 子 }
    on 詳細を選ぶ by 利用者 {
      when ページ is 詳細 { ignore }
      when ページ is 一覧 { move ページ: 一覧 to 詳細 }
    }
  }
  screen 子 {
    state 読み込み: まだ | 済み { show "詳細を表示する" } | 失敗 { show "読み込めなかったと表示する" }
    do 読み込む while 読み込み is まだ {
      call サーバー.取る() {
        when result 取れた { move 読み込み: まだ to 済み }
        when fail 届かない { move 読み込み: まだ to 失敗 }
      }
    }
  }
}
usecase 詳細を見る {
  from A.親.詳細を選ぶ
  case ページ is 一覧 {
    case サーバー.取る is 届かない { scenario 詳細を読み込めない }
    case サーバー.取る is 取れた { scenario 詳細を見る }
  }
  case ページ is 詳細 { untested "何も起きない" }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	var got string
	for _, d := range m.Views() {
		if d.ID == "sequences" {
			_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
			got = plain(string(data))
		}
	}
	for _, want := range []string{
		"### 詳細を見る\n\n1. 利用者が起動\n2. 事前条件: 画面「親」で状態「ページ」が「一覧」\n3. 利用者が詳細を選ぶ\n4. 表示: 画面「子」を表示する\n5. 読み込む\n6. サーバーで取る。結果: 「取れた」\n7. 表示: 詳細を表示する\n",
		"6. サーバーで取る。結果: エラー「届かない」\n7. 表示: 読み込めなかったと表示する\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
	}
}

// 見出しの番号と目次を外す。文書の中身を照合するテストが、見出しの順番に左右されないようにする。
func plain(md string) string {
	md = regexp.MustCompile(`(?m)^(#+) [0-9.]+ `).ReplaceAllString(md, "$1 ")
	return regexp.MustCompile(`(?s)\n## 目次\n\n.*?\n\n## `).ReplaceAllString(md, "\n## ")
}

// シーケンス図の参加者は、ユースケースのトリガーのsystemと同じshapeのsystemを、ほかのsystemより左に並べる。流れに現れる順には依らない。
func TestParticipantOrder(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 取る query { result 取れた } }
system 保存先 as 端末の中 { operation 残す query { result 残した } }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    on 押す by 利用者 {
      call サーバー.取る() {
        when result 取れた { }
        when fail 届かない { }
      }
      call 保存先.残す()
    }
  }
}
usecase 押す {
  from A.S.押す
  case サーバー.取る is 取れた { scenario 取って残す }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	for _, d := range m.Views() {
		if d.ID != "sequences" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "mermaid"})
		want := "  actor p0 as 利用者\n  participant p1 as A\n  participant p2 as 保存先\n  participant p3 as サーバー\n  p0->>p1: 起動\n  p0->>p1: 押す\n  p1->>p3: 取る\n"
		if !strings.Contains(string(data), want) {
			t.Errorf("参加者の並び順が違う:\n%s", data)
		}
	}
}

// 利用者の操作のあとに、条件が成り立って始まる処理まで、流れが続く。
func TestScenarioOriginOnlyOnOpen(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 取る query { result 取れた } }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state 表示: 初め | 表示中 { show "一覧を表示する" }
    on 進む by 利用者 {
      when 表示 is 表示中 { ignore }
      when 表示 is 初め { move 表示: 初め to 表示中 }
    }
    do 更新する while 表示 is 表示中 {
      describe "一定の間隔で、一覧を取り直す"
      call サーバー.取る() {
        when result 取れた { show "新しい一覧に替わる" }
        when fail 届かない { }
      }
    }
  }
}
usecase 一覧の更新 {
  from A.S.進む
  case 表示 is 初め {
    case サーバー.取る is 取れた { scenario 一覧を取り直す }
    case サーバー.取る is 届かない { untested "何も見えない" }
  }
  case 表示 is 表示中 { untested "何も起きない" }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	for _, d := range m.Views() {
		if d.ID != "sequences" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		got := plain(string(data))
		if want := "### 一覧を取り直す\n\n1. 利用者が起動\n2. 事前条件: 画面「S」で状態「表示」が「初め」\n3. 利用者が進む\n4. 表示: 一覧を表示する\n5. 一定の間隔で、一覧を取り直す\n6. サーバーで取る。結果: 「取れた」\n7. 表示: 新しい一覧に替わる\n"; !strings.Contains(got, want) {
			t.Errorf("%q が出力に無い。出力:\n%s", want, got)
		}
		// 始めたのが利用者でなくても、表示は、その画面を操作する利用者へ返る矢印になる。
		_, fig, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "mermaid"})
		if want := "  actor p0 as 利用者\n  participant p1 as A\n  participant p2 as サーバー\n  p0->>p1: 起動\n  Note over p1: 事前条件: 画面「S」で状態「表示」が「初め」\n  p0->>p1: 進む\n  p1-->>p0: 一覧を表示する\n  p1->>p1: 一定の間隔で、一覧を取り直す\n  p1->>p2: 取る\n  p2-->>p1: 取れた\n  p1-->>p0: 新しい一覧に替わる\n"; !strings.Contains(string(fig), want) {
			t.Errorf("%q が図に無い。図:\n%s", want, fig)
		}
	}
}

// 1つのusecaseに、ユースケースのトリガーを複数書ける。主役のactorを、byで書ける。
func TestUsecaseWithSeveralFroms(t *testing.T) {
	const decl = `actor 利用者
shape 端末の中 { }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state 表示: 初め | 表示中 { show "一覧を表示する" }
    on 進む by 利用者 {
      when 表示 is 表示中 { ignore }
      when 表示 is 初め { move 表示: 初め to 表示中 }
    }
    do 更新する while 表示 is 表示中 {
      show "新しい一覧に替わる"
    }
  }
}
`
	good := decl + `usecase 一覧を見る by 利用者 {
  from A.S.進む {
    case 表示 is 初め { scenario 一覧を開く }
  }
  from A.起動 {
    scenario アプリを開く
  }
}`
	f, errs := syntax.Parse("a.furumospec", good)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラーがある: %v", d)
		}
	}
	for _, d := range m.Views() {
		if d.ID != "sequences" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		// usecase、ユースケースのトリガー、scenarioの3階層になる。目次にも、全部の階層が載る。
		for _, want := range []string{
			"- [1. 一覧を見る](#1-一覧を見る)\n  - [1.1. 操作: 進む](#11-操作-進む)\n    - [1.1.1. 一覧を開く](#111-一覧を開く)\n  - [1.2. 操作: 起動](#12-操作-起動)\n    - [1.2.1. アプリを開く](#121-アプリを開く)\n",
			"## 1. 一覧を見る\n\nアクター: 利用者\n\n### 1.1. 操作: 進む\n\n#### 1.1.1. 一覧を開く\n",
			"#### 1.2.1. アプリを開く\n\n1. 利用者が起動\n",
		} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%q が出力に無い。出力:\n%s", want, data)
			}
		}
	}
	bad := []struct{ name, src, want string }{
		{"fromがdo", `usecase U { from A.S.更新する
			scenario x }`, "is a do"},
		{"ブロックの無いfromが2つ", `usecase U { from A.S.進む
			from A.起動
			scenario x }`, "has two froms"},
		{"ブロックのあるfromと無いfromが混ざる", `usecase U { from A.S.進む { scenario x }
			scenario y }`, "mixes a from with a block and a from without one"},
		{"byがactorでない", `usecase U by A { from A.S.進む
			scenario x }`, `usecase "U"'s by "A" is not an actor`},
	}
	for _, c := range bad {
		var msgs []string
		for _, d := range build(t, decl+c.src) {
			msgs = append(msgs, d.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

// actorの操作の結果として見えるものを、流れに書く。入れ子のscreenの表示と、ignore。何も無ければ警告する。
func TestScenarioShowsSomething(t *testing.T) {
	const src = `actor 利用者
shape 端末の中 { }
system A as 端末の中 { leave { untested "テストの題材" }
  entry 取る query by 利用者 { result 取れた }
  on 起動 by 利用者 { go replace S }
  screen S {
    state タブ: ほか | 一覧 {
      screen L {
        describe "一覧の画面"
        state 表示: 読み込み中 { show "読み込み中と表示する" } | 済み
      }
    }
    on 一覧を選ぶ by 利用者 {
      when タブ is 一覧 { ignore }
      when タブ is ほか { move タブ: ほか to 一覧 }
    }
    on ほかを選ぶ by 利用者 {
      when タブ is ほか { ignore }
      when タブ is 一覧 { move タブ: 一覧 to ほか }
    }
  }
}
usecase 一覧を選ぶ by 利用者 {
  from A.S.一覧を選ぶ
  case タブ is ほか { scenario 開く }
  case タブ is 一覧 { scenario もう一度選ぶ }
}
usecase 取る { from A.取る
  scenario 結果が返る }
usecase ほかを選ぶ by 利用者 {
  from A.S.ほかを選ぶ
  case タブ is 一覧 { scenario 離れる }
  case タブ is ほか { scenario 何もしない }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var notes []string
	for _, d := range diags {
		if strings.Contains(d.Msg, "ends without showing the actor anything") {
			notes = append(notes, d.Msg)
		}
	}
	if len(notes) != 1 || !strings.Contains(notes[0], `scenario "離れる" starts from an operation by actor "利用者"`) {
		t.Errorf("何も見せずに終わるscenarioの指摘が、「離れる」の1個でない: %v", notes)
	}
	for _, d := range m.Views() {
		if d.ID != "sequences" {
			continue
		}
		_, data, _ := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		for _, want := range []string{
			"4. 表示: 一覧の画面を表示する\n5. 表示: 読み込み中と表示する\n",
			"5. 表示: 表示は変わらない\n",
		} {
			if !strings.Contains(string(data), want) {
				t.Errorf("%q が出力に無い。出力:\n%s", want, data)
			}
		}
	}
}
