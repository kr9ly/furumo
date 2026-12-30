package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// アプリが確定を押して、サーバーの確定する（中でデータベースを呼ぶ）を待つ。待つあいだに、アプリは詳細の画面へ離れられる。
const finishSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
shape 中 { }
system データベース as 中 {
  operation 押さえる command { result 押さえた }
}
system サーバー as 遠い {
  entity 注文 {
    state 状況: 無い { describe "注文が無い" } | 確定中 { describe "注文を確定している途中"; TRANSIENT } | 確定済み { describe "注文を確定した" }
  }
  entry 確定する command() by アプリ {
    given 注文: 注文 "確定する注文"
    when 注文.状況 is 確定中 | 確定済み { result 確定した }
    when 注文.状況 is 無い {
      move 注文.状況: 無い to 確定中
      call データベース.押さえる() {
        when result 押さえた { move 注文.状況: 確定中 to 確定済み; result 確定した }
      }
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 確認 }
  screen 確認 {
    describe "確認の画面"
    state 表示: まだ { describe "まだ"; show "確定ボタン" } | 送信中 { describe "送っている"; show "送っている"; leave to まだ } | 済み { describe "確定した"; show "確定した" }
    on 確定を押す by 人 {
      describe "確定ボタンを押す"
      when 表示 is 送信中 | 済み { ignore }
      when 表示 is まだ {
        move 表示: まだ to 送信中
        call サーバー.確定する() {
          when result 確定した { move 表示: 送信中 to 済み }
          when fail 通信できない { move 表示: 送信中 to まだ }
        }
      }
    }
    on 詳しくを押す by 人 { describe "詳しくを押す"; go push 詳細 }
  }
  screen 詳細 {
    describe "詳細の画面"
    on 戻る by 人 { describe "戻る"; go back }
  }
}
`

// アプリが待つのをやめても、サーバーのentryは処理を終える。待つのをやめたエッジの先で、注文は確定済みになり、
// 確定中のまま何も待たないノードはできない。transient を確定中に宣言しても、警告は出ない。
func TestFinishEntryAfterCallerStops(t *testing.T) {
	src := strings.ReplaceAll(finishSrc, "TRANSIENT", "transient")
	if got := diagLines(t, src); strings.Contains(got, "declared transient") || strings.Contains(got, "error") {
		t.Fatalf("報告:\n%s", got)
	}
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	recordEdges = true
	defer func() { recordEdges = false }()
	m, _ := Build([]*syntax.File{f})
	m.buildGraphs()
	found := false
	for _, g := range m.graphs {
		for _, e := range g.edges {
			label := g.names[e.label]
			if !strings.Contains(label, finishSep) {
				continue
			}
			n := g.nodes[e.to]
			if text := g.describe(n); !strings.Contains(text, `"確定済み"`) || len(n.waits) > 0 {
				t.Errorf("待つのをやめたエッジの先が %s", text)
			}
			text := g.stepText(label, e.name, recv{}, g.nodes[e.from].waits, n.waits, g.nodes[e.from].active != nil)
			want := `stops waiting, and "サーバー.確定する" finishes its processing anyway and ends with result "確定した"`
			if !strings.Contains(text, want) {
				t.Errorf("経路の文が %q。want を含む: %q", text, want)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("待つのをやめて、確定するが処理を終えるエッジが無い")
	}
}

// 処理を終える読み直しは、覚え書きの結果を読んでいるあいだに呼ばれる。作業用の領域を上書きしないことを、
// 作業用の領域を使わずに作ったグラフと比べて確かめる（ネットショップの見本）。
func TestFinishKeepsMemoScratch(t *testing.T) {
	// 見本を2回作るので、ほかの検証のモードは止める（グラフの覚え書きの検証は、ほかのテストが見本で流す）
	VerifyGraphMemo(false)
	VerifyStepLog(false)
	VerifyStepKey(false)
	VerifyE2ECannot(false)
	defer func() {
		VerifyGraphMemo(true)
		VerifyStepLog(true)
		VerifyStepKey(true)
		VerifyE2ECannot(true)
	}()
	build := func(noScratch bool) string {
		noLeafScratch = noScratch
		defer func() { noLeafScratch = false }()
		m, diags := Build(loadSampleFiles(t, "shop/spec", nil))
		var b strings.Builder
		for _, s := range m.Graphs() {
			fmt.Fprintf(&b, "%v %d %d %d\n", s.States, s.Nodes, s.Waiting, s.Edges)
		}
		for _, d := range diags {
			b.WriteString(d.Error() + "\n")
		}
		return b.String()
	}
	if a, b := build(false), build(true); a != b {
		t.Errorf("作業用の領域を使うと、グラフか報告が変わる:\n%s\n---\n%s", a, b)
	}
}

// 待つのをやめたあとの処理を読んでいるあいだに、遷移元の食い違いを見つけたとき。経路の最後の行は、待つのをやめたエッジの行と
// 同じ文にする。確定中に移さずにデータベースを呼ぶので、応答の届かなかった前の確定が、待つあいだに確定済みにする。
func TestFinishTrailLastStep(t *testing.T) {
	src := strings.ReplaceAll(finishSrc, "TRANSIENT", "transient")
	src = strings.Replace(src, "shape 遠い { fail 通信できない not applied }", "shape 遠い {\n  fail 通信できない not applied\n  fail 応答不明 maybe applied\n}", 1)
	src = strings.Replace(src, "      move 注文.状況: 無い to 確定中\n", "", 1)
	src = strings.Replace(src, "move 注文.状況: 確定中 to 確定済み", "move 注文.状況: 無い to 確定済み", 1)
	src = strings.Replace(src, "          when fail 通信できない { move 表示: 送信中 to まだ }", "          when fail 通信できない { move 表示: 送信中 to まだ }\n          when fail 応答不明 { move 表示: 送信中 to まだ }", 1)
	got := diagLines(t, src)
	want := `"注文.状況" may be "確定済み" at this point`
	if !strings.Contains(got, want) {
		t.Fatalf("%q を含む報告が無い:\n%s", want, got)
	}
	last := `"アプリ.確認.詳しくを押す" runs, so "アプリ.確認.確定を押す" stops waiting, and "サーバー.確定する" finishes its processing anyway`
	if !strings.Contains(got, last) {
		t.Errorf("経路の最後の行に %q が無い:\n%s", last, got)
	}
}

// 待っている呼び出しが2つ以上、同時にキャンセルされると、処理を終える読み直しを続けて行う。前の結果の組み合わせを、
// 次の読み直しで上書きしないことを確かめる。
func TestFinishKeepsEarlierResults(t *testing.T) {
	const src = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
shape 中 { }
system データベース as 中 {
  operation 押さえる command { result 押さえた; result 断った }
}
system サーバー as 遠い {
  entity 注文 { state 状況: 無い { describe "無い" } | 確定中 { describe "確定している途中" } | 確定済み { describe "確定した" } | 断った { describe "断った" } }
  entity 席 { state 予約: 空き { describe "空き" } | 予約中 { describe "予約している途中" } | 予約済み { describe "予約した" } | 断った { describe "断った" } }
  entry 確定する command() by アプリ {
    given 注文: 注文 "注文"
    when 注文.状況 is 確定中 | 確定済み | 断った { result 済み }
    when 注文.状況 is 無い {
      move 注文.状況: 無い to 確定中
      call データベース.押さえる() {
        when result 押さえた { move 注文.状況: 確定中 to 確定済み; result 済み }
        when result 断った { move 注文.状況: 確定中 to 断った; result 済み }
      }
    }
  }
  entry 予約する command() by アプリ {
    given 席: 席 "席"
    when 席.予約 is 予約中 | 予約済み | 断った { result 済み }
    when 席.予約 is 空き {
      move 席.予約: 空き to 予約中
      call データベース.押さえる() {
        when result 押さえた { move 席.予約: 予約中 to 予約済み; result 済み }
        when result 断った { move 席.予約: 予約中 to 断った; result 済み }
      }
    }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 {
    describe "画面"
    state 注文表示: まだ { describe "まだ"; show "確定" } | 送信中 { describe "送信中"; show "送信中"; leave to まだ }
    state 予約表示: まだ { describe "まだ"; show "予約" } | 送信中 { describe "送信中"; show "送信中"; leave to まだ }
    on 確定を押す by 人 {
      describe "確定を押す"
      when 注文表示 is 送信中 { ignore }
      when 注文表示 is まだ and 予約表示 is まだ | 送信中 {
        move 注文表示: まだ to 送信中
        call サーバー.確定する() {
          when result 済み { move 注文表示: 送信中 to まだ }
          when fail 通信できない { move 注文表示: 送信中 to まだ }
        }
      }
    }
    on 予約を押す by 人 {
      describe "予約を押す"
      when 予約表示 is 送信中 { ignore }
      when 予約表示 is まだ and 注文表示 is まだ | 送信中 {
        move 予約表示: まだ to 送信中
        call サーバー.予約する() {
          when result 済み { move 予約表示: 送信中 to まだ }
          when fail 通信できない { move 予約表示: 送信中 to まだ }
        }
      }
    }
    on 閉じる by 人 { describe "閉じる"; go exit }
  }
}
`
	got := diagLines(t, src)
	if strings.Contains(got, "error") {
		t.Fatalf("報告:\n%s", got)
	}
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	recordEdges = true
	defer func() { recordEdges = false }()
	m, _ := Build([]*syntax.File{f})
	m.buildGraphs()
	found := 0
	for _, g := range m.graphs {
		if g.memoFail != "" {
			t.Error(g.memoFail)
		}
		for _, e := range g.edges {
			label := g.names[e.label]
			if strings.Count(label, finishSep) < 2 {
				continue
			}
			found++
			if text := g.describe(g.nodes[e.to]); strings.Contains(text, `"確定中"`) || strings.Contains(text, `"予約中"`) {
				t.Errorf("2つとも処理を終えたエッジの先が %s", text)
			}
		}
	}
	if found == 0 {
		t.Fatal("2つの呼び出しが同時にキャンセルされるエッジが無い")
	}
}
