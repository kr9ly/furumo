package model

import (
	"strings"
	"testing"
)

// 編集の画面のやめるボタンは、保存を押した操作の呼び出しを cancel で止める。呼び出しの when cancel が、やめたに移す。
const cancelFromSrc = `
actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  entry 保存する command(メモ: メモ) by アプリ { move メモ.内容: 元 | 直した to 直した; result 保存した }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" }
              | 保存中 { describe "保存中"; show "保存中と表示される"; leave to 入力中 }
              | やめた { describe "やめた"; show "やめたと表示される" }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 | やめた {
        move 表示: 入力中 | やめた to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中 }
          when fail 切れた { move 表示: 保存中 to 入力中 }
          when fail 返事が無い { move 表示: 保存中 to 入力中 }
          when cancel { move 表示: 保存中 to やめた }
        }
      }
    }
    on やめる by 利用者 {
      when 表示 is 保存中 { cancel 保存を押す }
      when 表示 is 入力中 | やめた { never "保存中だけ" }
    }
    on ヘルプへ by 利用者 { go push ヘルプ }
    on 閉じる by 利用者 { go exit }
  }
  screen ヘルプ { show "ヘルプ"; on 戻る by 利用者 { go back } }
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 | やめた {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is cancel { scenario 保存を押してやめる { e2e } }
      case サーバー.保存する is 切れた | 返事が無い { scenario 失敗する }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.編集.やめる { scenario やめるボタンを押す { e2e } }
  from アプリ.ヘルプ.戻る {
    case 編集.表示 is 保存中 { scenario 保存中にヘルプを見て戻る { e2e } }
    scenario ヘルプから戻る
  }
}
`

// cancel の文を書いた操作を from にしたシナリオの期待結果に、止めた呼び出しの when cancel が見せるものを書く。
// 見えるものが無いという警告も出さない。前は、経路が止めるトリガーの本体だけを読み、期待結果が空だった。
func TestCancelFromExpect(t *testing.T) {
	m := buildSrc(t, cancelFromSrc)
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "ends without showing") {
			t.Errorf("見えるものが無いと警告した: %s", d.Msg)
		}
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 3. 応答が届く前に、やめる | やめたと表示される | 変わらない |") {
		t.Errorf("やめたときの表示が、期待結果に無い:\n%s", doc)
	}
}

// シーケンス図にも、止めた呼び出しの when cancel が見せるものを、表示の矢印で描く。テスト仕様書の期待結果と同じ。
func TestCancelFromSequence(t *testing.T) {
	m := buildSrc(t, cancelFromSrc)
	doc := renderDoc(m, "sequences")
	i := strings.Index(doc, ". やめるボタンを押す\n")
	if i < 0 {
		t.Fatalf("シナリオの図が無い:\n%s", doc)
	}
	part := doc[i:]
	if j := strings.Index(part[1:], "\n#"); j >= 0 {
		part = part[:j+1]
	}
	if !strings.Contains(part, "やめたと表示される") {
		t.Errorf("やめたときの表示が、シーケンス図に無い:\n%s", part)
	}
}

// 保存の判断（版を比べる）を持つ entry を、cancel で止める。呼び出し元が待つのをやめても、entry は処理を最後まで実行して、結果を返す。
const cancelFinishSrc = `
actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  decision 版を比べる() { describe "版を比べる"; result 同じ版; fail 版が違う }
  entry 保存する command(メモ: メモ) by アプリ {
    call 版を比べる() { when result 同じ版 { } when fail 版が違う { fail 競合した } }
    move メモ.内容: 元 | 直した to 直した
    result 保存した
  }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" }
              | 保存中 { describe "保存中"; show "保存中と表示される"; leave to 入力中 }
              | やめた { describe "やめた"; show "やめたと表示される" }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 | やめた {
        move 表示: 入力中 | やめた to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中 }
          when fail 競合した { move 表示: 保存中 to 入力中 }
          when fail 切れた { move 表示: 保存中 to 入力中 }
          when fail 返事が無い { move 表示: 保存中 to 入力中 }
          when cancel { move 表示: 保存中 to やめた }
        }
      }
    }
    on やめる by 利用者 {
      when 表示 is 保存中 { cancel 保存を押す }
      when 表示 is 入力中 | やめた { never "保存中だけ" }
    }
    on ヘルプへ by 利用者 { go push ヘルプ }
    on 閉じる by 利用者 { go exit }
  }
  screen ヘルプ { show "ヘルプ"; on 戻る by 利用者 { go back } }
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 | やめた {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is cancel { scenario 保存を押してやめる { e2e } }
      case サーバー.保存する is 競合した { scenario 競合する }
      case サーバー.保存する is 切れた | 返事が無い { scenario 失敗する }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.編集.やめる { scenario やめるボタンを押す { e2e } }
  from アプリ.ヘルプ.戻る {
    case 編集.表示 is 保存中 { scenario 保存中にヘルプを見て戻る { e2e } }
    scenario ヘルプから戻る
  }
}
values 版 {
  item サーバーの版: int 1.. of サーバー.メモ { describe "サーバーにあるメモの版"; example 3 }
  item 読んだ版: int 1..サーバーの版 by アプリ { describe "読んだ版"; example 3; untested under "そのまま送る"; untested over "そのまま送る" }
  サーバー.版を比べる is 同じ版 when 読んだ版 is サーバーの版
  サーバー.版を比べる is 版が違う when 読んだ版 < サーバーの版
}
`

// cancel で待つのをやめた呼び出しの entry を、経路の中で最後まで読む。サーバーのテストでは、entry が返す結果と、変えた値を書き、
// アプリの操作（応答が届く前に、やめる）は手順に書かない。アプリのテストでは、entry が返した結果を、受け取ったことにしない。
// 値の層は、entry が返した結果を、ふつうの結果として読む（デシジョンテーブル）。前は、entry の中を読まずに、事後条件が「変わらない」で、
// サーバーのテストにアプリの操作の行が入っていた。
func TestCancelledEntryFinishes(t *testing.T) {
	m := buildSrc(t, cancelFinishSrc)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{
		"| 2-1 | 保存を押してやめる |  | 1. アプリが保存する。読んだ版はサーバーの版と同じ | 「保存した」を返す | 直した内容 |",
		"| 2-2 |  |  | 1. アプリが保存する。読んだ版はサーバーの版より小さい | エラー「競合した」を返す | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("サーバーのテストに %q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "応答が届く前に") {
		t.Errorf("サーバーのテストに、アプリの操作の行がある:\n%s", doc)
	}
	design := renderDoc(m, "test-design")
	// 読んだ版の範囲の組は、分岐点に属さないので、入れる値の範囲の表に出す（結果の列は無い）
	if !strings.Contains(design, "デシジョンテーブル") || !strings.Contains(design, "入れる値の範囲\n\n| ID | 区分 | データ項目 | 条件 | テスト対象外の理由 |\n|---|---|---|---|---|\n| EP3 | 有効 | 読んだ版 | 読んだ版が1以上サーバーの版以下 | - |") {
		t.Errorf("サーバーのテスト設計仕様書のデシジョンテーブルか、入れる値の範囲の表が違う:\n%s", design)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc = renderDoc(m, "scenario-tests")
	rows := doc[strings.Index(doc, "| 保存を押してやめる |"):]
	rows = rows[:strings.Index(rows, "| 3 |")]
	if !strings.Contains(rows, "| 3. 応答が届く前に、やめる | やめたと表示される | サーバーの「保存する」を呼び出してある |") || strings.Contains(rows, "の呼び出しが") {
		t.Errorf("アプリのテストで、待つのをやめた呼び出しの結果を受け取ったことにしている:\n%s", rows)
	}
	if err := m.SetScope(nil); err != nil {
		t.Fatal(err)
	}
	if doc := renderDoc(m, "scenario-tests"); !strings.Contains(doc, "| 3. 応答が届く前に、やめる | やめたと表示される | 直した内容 |") {
		t.Errorf("E2Eテストの事後条件に、entry が変えた値が無い:\n%s", doc)
	}
}
