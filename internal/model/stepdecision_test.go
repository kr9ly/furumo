package model

import (
	"strings"
	"testing"
)

// 保存すると、サーバーが版を比べ、違えば競合の画面へ行く。競合の画面のやめる操作の手順で、保存を押す行が、
// 版が違う結果を選ぶ。その行に、その結果になる、入れる値のテスト条件を書く。
const stepDecisionSrc = `
actor 利用者
shape 網 { fail 切れた not applied; fail 返事が無い maybe applied }
shape 端末 { }
system サーバー as 網 {
  entity メモ { state 内容: 元 { describe "元の内容" } | 直した { describe "直した内容" } }
  decision 版を比べる() { describe "版を比べる"; result 同じ版; fail 版が違う }
  entry 保存する command(メモ: メモ) by アプリ {
    call 版を比べる() {
      when result 同じ版 { }
      when fail 版が違う { fail 競合した }
    }
    move メモ.内容: 元 | 直した to 直した
    result 保存した
  }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    given メモ: サーバー.メモ "メモ"
    state 表示: 入力中 { describe "入力中"; show "入力欄が表示される" } | 保存中 { describe "保存中"; show "保存中と表示される"; transient }
    on 保存を押す by 利用者 {
      when 表示 is 保存中 { ignore }
      when 表示 is 入力中 {
        move 表示: 入力中 to 保存中
        call サーバー.保存する(メモ) {
          when result 保存した { move 表示: 保存中 to 入力中; show "保存したと表示される" }
          when fail 競合した { go replace 競合 }
          when fail 切れた { move 表示: 保存中 to 入力中; show "失敗と表示される" }
          when fail 返事が無い { move 表示: 保存中 to 入力中; show "失敗と表示される" }
        }
      }
    }
    on 閉じる by 利用者 { go exit }
  }
  screen 競合 {
    show "どちらを残すかを聞かれる"
    on やめる by 利用者 { go exit }
  }
}
values 版 {
  item サーバーの版: int 1..9 of サーバー.メモ { example 3 }
  item 読んだ版: int 1..サーバーの版 by アプリ { example 3; untested under "x"; untested over "x" }
  サーバー.版を比べる is 同じ版 when 読んだ版 is サーバーの版
  サーバー.版を比べる is 版が違う when 読んだ版 < サーバーの版
}
usecase 使う by 利用者 {
  from アプリ.編集.保存を押す {
    case 表示 is 入力中 {
      case サーバー.保存する is 保存した { scenario 保存する { e2e } }
      case サーバー.保存する is 競合した { scenario 競合する { e2e } }
      case サーバー.保存する is 切れた { scenario 切れた }
      case サーバー.保存する is 返事が無い { scenario 返事が無い }
    }
    case 表示 is 保存中 { scenario 保存中に押す }
  }
  from アプリ.競合.やめる { scenario 競合をやめる { e2e } }
  from アプリ.編集.閉じる { scenario 閉じる }
}
usecase サーバーで保存する {
  from サーバー.保存する {
    case サーバー.版を比べる is 同じ版 { scenario サーバーが保存する }
    case サーバー.版を比べる is 版が違う { scenario サーバーが断る }
  }
}
`

// 導いた手順の行で、テスト対象の判断の結果を選んだとき、その結果になる入れる値のテスト条件を、行の文に書く。
// 前は、ユースケースのトリガーの行にだけ書き、テストデータの「手順2」の列と、手順の文が合わなかった。
func TestStepDecisionCondition(t *testing.T) {
	m := buildE2E(t, stepDecisionSrc)
	doc := testsText(t, m)
	if !strings.Contains(doc, "| 2. 保存を押す。読んだ版は、サーバーの版より小さい | 1. 保存中と表示される<br>2. 画面「競合」へ遷移する<br>3. どちらを残すかを聞かれる | 変わらない |") {
		t.Errorf("競合の画面へ行く保存の行に、判断のテスト条件が無い:\n%s", doc)
	}
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if doc := renderDoc(m, "scenario-tests"); strings.Contains(doc, "読んだ版は") {
		t.Errorf("アプリのテストに、サーバーの判断のテスト条件が出た:\n%s", doc)
	}
}
