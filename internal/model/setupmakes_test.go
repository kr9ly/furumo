package model

import (
	"strings"
	"testing"
)

// 下書きを集合で受け取って合計を読むシナリオ。経路の条件に、下書きの存在の state は出ない
const setupMakesSrc = `actor 社員
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "下書きのサーバー"
  entity 下書き { external "この題材の操作では作らない"}
  decision 追加できるか確かめる() {
    describe "下書きの件数を確かめる"
    result 追加できる
    fail 上限
  }
  entry 下書きを消す command by 社員 {
    describe "下書きを消す"
    given 下書き: 下書き "消す下書き"
    delete 下書き
    result 消した
  }
  entry 追加できるか調べる query by 社員 {
    describe "下書きを追加できるか調べる"
    given 下書き一覧: 下書き [*] "すべての下書き"
    call 追加できるか確かめる() {
      when result 追加できる { result 追加できる }
      when fail 上限 { fail 上限 }
    }
  }
}

usecase 消す by 社員 {
  from サーバー.下書きを消す {
    scenario 下書きを消す
  }
}

usecase 調べる by 社員 {
  from サーバー.追加できるか調べる {
    case サーバー.追加できるか確かめる is 追加できる { scenario 消したあとに追加できる { e2e { setup 下書きを消す } } }
    case サーバー.追加できるか確かめる is 上限 { scenario 消しても追加できない { e2e { setup 下書きを消す } } }
  }
}

values 件数 {
  item 文字数: int 0..100 of サーバー.下書き { describe "下書きの文字数"; example 10 }
  サーバー.追加できるか確かめる is 追加できる when sum 下書き一覧.文字数 < 100
  サーバー.追加できるか確かめる is 上限 when sum 下書き一覧.文字数 >= 100
}
`

// setup が指した操作がレコードを消すだけか作るだけでも、このシナリオが受け取る種類のレコードなら、事前条件を準備する
// 手順として数える。受け取らない種類のレコードを消すだけなら、エラーにする
func TestSetupMakesByDeleteAndCreate(t *testing.T) {
	create := strings.NewReplacer(
		"given 下書き: 下書き \"消す下書き\"\n    delete 下書き", "create 下書き: 下書き \"作る下書き\"")
	other := strings.NewReplacer(
		"entity 下書き { external \"この題材の操作では作らない\"}", "entity 下書き { external \"この題材の操作では作らない\"}\n  entity メモ { external \"この題材の操作では作らない\"}",
		"given 下書き: 下書き \"消す下書き\"\n    delete 下書き", "given メモ: メモ \"消すメモ\"\n    delete メモ")
	// まとめて作る create [*] と、まとめて消す「delete all 一覧」と、逆方向の関連端の delete all
	deleteSet := strings.NewReplacer(
		"given 下書き: 下書き \"消す下書き\"\n    delete 下書き", "given 消す一覧: 下書き [*] \"消す下書きの一覧\"\n    delete all 消す一覧")
	createAll := strings.NewReplacer(
		"entity 下書き { external \"この題材の操作では作らない\"}", "entity 下書き { external \"この題材の操作では作らない\"}\n  entity 原稿 { external \"別の仕様で作る\" }",
		"given 下書き: 下書き \"消す下書き\"\n    delete 下書き", "given 原稿一覧: 原稿 [*] \"すべての原稿\"\n    create 下書き: 下書き [*] from 原稿一覧 \"写した下書き\"")
	deleteAll := strings.NewReplacer(
		"entity 下書き { external \"この題材の操作では作らない\"}", "entity 箱 {\n    external \"別の仕様で作る\"\n    references 中身: 下書き [*] inverse 箱 \"箱の下書き\"\n  }\n  entity 下書き { external \"この題材の操作では作らない\"; references 箱: 箱 [1] \"入れた箱\" }",
		"given 下書き: 下書き \"消す下書き\"\n    delete 下書き", "given 箱: 箱 \"空にする箱\"\n    delete all 箱.中身")
	for _, c := range []struct {
		name, src string
		rejected  bool
	}{
		{"消す操作", setupMakesSrc, false},
		{"作る操作", create.Replace(setupMakesSrc), false},
		{"まとめて作る操作", createAll.Replace(setupMakesSrc), false},
		{"一覧をまとめて消す操作", deleteSet.Replace(setupMakesSrc), false},
		{"関連端の先をまとめて消す操作", deleteAll.Replace(setupMakesSrc), false},
		{"受け取らない種類を消す操作", other.Replace(setupMakesSrc), true},
	} {
		rejected := false
		for _, d := range build(t, c.src) {
			if !d.Note {
				if strings.Contains(d.Msg, "does not produce any state") {
					rejected = true
				} else {
					t.Errorf("%s: %s", c.name, d.Msg)
				}
			}
		}
		if rejected != c.rejected {
			t.Errorf("%s: rejected=%v, want %v", c.name, rejected, c.rejected)
		}
	}
}
