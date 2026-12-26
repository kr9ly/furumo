package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// おすすめのタブ（入れ子の画面）を読み込んでいるあいだに、新着のタブへ替えられる。LEAVEは、読み込み中の値に入れる文。
const hideSrc = `actor 利用者
shape ネットワーク越し { fail 届かない }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 新着を読む query { result 読めた }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示タブ: 新着 { show "新着タブ" } | おすすめ { screen おすすめ一覧 }
    on おすすめへ by 利用者 {
      describe "おすすめタブを押す"
      when 表示タブ is 新着 { go おすすめ一覧 }
      when 表示タブ is おすすめ { ignore }
    }
  }
  screen おすすめ一覧 {
    describe "おすすめの画面"
    state 読み込み: まだ { describe "まだ"; show "読み込み中" }
              | 読み込み中 { describe "読み込み中"; show "読み込み中" LEAVE }
              | 中断 { describe "読み込みを中断した"; show "読み込み直すボタン" }
              | 済み { describe "読めた"; show "おすすめの一覧" }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.新着を読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 届かない { move 読み込み: 読み込み中 to まだ }
      }
    }
    on 読み込み直す by 利用者 {
      describe "読み込み直すボタンを押す"
      when 読み込み is 中断 { move 読み込み: 中断 to まだ }
      when 読み込み is まだ | 読み込み中 | 済み { ignore }
    }
    on 新着へ by 利用者 {
      describe "新着タブを押す"
      move 表示タブ: おすすめ to 新着
    }
  }
}
usecase 読み込み直す by 利用者 {
  from アプリ.おすすめ一覧.読み込み直す
  case 読み込み is 中断 { scenario 中断したおすすめを読み込み直す }
  case 読み込み is まだ | 読み込み中 | 済み { untested "題材" }
}
`

// 入れ子の画面が、呼び出しを待つ値のまま隠れるなら、leave to が要る。go push で離れるときと同じ。
func TestHideNeedsLeaveTo(t *testing.T) {
	got := diagLines(t, strings.ReplaceAll(hideSrc, " LEAVE", ""))
	want := `"読み込み" may be "読み込み中" when screen "おすすめ一覧" is hidden by "アプリ.おすすめ一覧.新着へ", while a call is waiting`
	if !strings.Contains(got, want) {
		t.Errorf("報告:\n%s\nwant を含む: %s", got, want)
	}
	if got := diagLines(t, strings.ReplaceAll(hideSrc, " LEAVE", "; leave to 中断")); strings.Contains(got, "is hidden by") {
		t.Errorf("leave to を書いても報告される:\n%s", got)
	}
}

// 隠れた入れ子の画面の値は残り、leave to の先になる。待っていた呼び出しは、キャンセルされる。
// 手順の探索も、グラフも、同じに読む。中断は、読み込み中に隠れたときだけなる値。
func TestHideKeepsValues(t *testing.T) {
	src := strings.ReplaceAll(hideSrc, " LEAVE", "; leave to 中断")
	if got := diagLines(t, src); strings.Contains(got, "error") || strings.Contains(got, "could not be derived") || strings.Contains(got, "中断") {
		t.Fatalf("報告:\n%s", got)
	}
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	recordEdges = true
	defer func() { recordEdges = false }()
	m, _ := Build([]*syntax.File{f})
	found := false
	for _, sq := range m.seqs {
		if sq.scen.Name != "中断したおすすめを読み込み直す" {
			continue
		}
		found = true
		lines, ok := m.stepsOf(sq)
		want := "利用者がアプリを起動する / 利用者がおすすめタブを押す / 応答が届く前に、利用者が新着タブを押す / 利用者がおすすめタブを押す / 利用者が読み込み直すボタンを押す"
		if got := stepsText(lines); !ok || got != want {
			t.Errorf("手順=%q（導けた=%v）\nwant %q", got, ok, want)
		}
		// タブを戻した時点で、残した値（中断）の show が見える
		if len(lines) < 4 || !strings.Contains(strings.Join(lines[3].Shows, "/"), "読み込み直すボタン") {
			t.Errorf("タブを戻した時点で見えるもの: %v", lines)
		}
	}
	if !found {
		t.Fatal("scenarioが無い")
	}
	// グラフ: 読み込み中に新着へ替えると、待ちが無く、中断のまま隠れたノードへ着く
	hidden := false
	for _, g := range m.graphs {
		for _, e := range g.edges {
			if g.names[e.label] != "アプリ.おすすめ一覧.新着へ" || len(g.nodes[e.from].waits) == 0 {
				continue
			}
			n := g.nodes[e.to]
			text := g.describe(n)
			if len(n.waits) != 0 || !strings.Contains(text, `"中断"`) {
				t.Errorf("読み込み中に隠したあと: %s", text)
			}
			hidden = true
		}
	}
	if !hidden {
		t.Fatal("読み込み中に新着へ替えるエッジが無い")
	}
}

// 値の中のstate（一覧の中の続き）にも、隠れたときに leave to を当てる。グラフと手順の探索の両方。
const hideInnerSrc = `actor 利用者
shape ネットワーク越し { fail 届かない }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 続きを読む query { result 読めた }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示タブ: 新着 { show "新着タブ" } | おすすめ { screen おすすめ一覧 }
    on おすすめへ by 利用者 {
      describe "おすすめタブを押す"
      when 表示タブ is 新着 { go おすすめ一覧 }
      when 表示タブ is おすすめ { ignore }
    }
  }
  screen おすすめ一覧 {
    describe "おすすめの画面"
    state 表示: 一覧 {
                describe "一覧"; show "おすすめの一覧"
                state 続き: 有る { describe "続きがある"; show "続きがある" }
                          | 続き中 { describe "続きを読んでいる"; show "続きを読んでいる"; leave to 有る }
                          | 最後 { describe "最後まで読んだ"; show "最後まで" }
              }
    on 続きを読む by 利用者 {
      describe "下までスクロールする"
      when 続き is 有る {
        move 続き: 有る to 続き中
        call サーバー.続きを読む() {
          when result 読めた { move 続き: 続き中 to 最後 }
          when fail 届かない { move 続き: 続き中 to 有る }
        }
      }
      when 続き is 続き中 | 最後 { ignore }
    }
    on 新着へ by 利用者 {
      describe "新着タブを押す"
      move 表示タブ: おすすめ to 新着
    }
  }
}
`

func TestHideAppliesLeaveToInsideValue(t *testing.T) {
	f, errs := syntax.Parse("a.furumospec", hideInnerSrc)
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	recordEdges = true
	defer func() { recordEdges = false }()
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d)
		}
	}
	m.buildGraphs()
	// グラフ: 続きを読んでいるあいだに新着へ替えると、続きは「続きがある」になって隠れる
	hidden := false
	for _, g := range m.graphs {
		for _, e := range g.edges {
			if g.names[e.label] != "アプリ.おすすめ一覧.新着へ" || len(g.nodes[e.from].waits) == 0 {
				continue
			}
			text := g.describe(g.nodes[e.to])
			if strings.Contains(text, `"続き中"`) {
				t.Errorf("隠れた続きに leave to が当たっていない: %s", text)
			}
			hidden = true
		}
	}
	if !hidden {
		t.Fatal("続きを読んでいるあいだに新着へ替えるエッジが無い")
	}
	// 手順の探索: 隠すと、値の中の続きにも leave to が当たる
	sp := &stepper{m: m, sys: m.Systems["アプリ"]}
	fr := sp.open("一覧")
	sp.nested(&fr, m.Systems["アプリ"].Screens["一覧"].States["表示タブ"], "おすすめ", true)
	fr.vals[valKey("おすすめ一覧", "続き")] = "続き中"
	sp.hideScreen(&fr, "おすすめ一覧")
	if got := fr.vals[valKey("おすすめ一覧", "続き")]; got != "" && got != "有る" {
		t.Errorf("手順の探索で、隠れた続きが %q", got)
	}
}
