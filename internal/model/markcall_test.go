package model

import (
	"reflect"
	"testing"
)

// 送るボタンは、受け付けるを呼び、応答のあとの続きでチャージするを呼ぶ。メモは、受け付けるの応答を待つあいだだけ書ける。
// 確かめるには、送ってから、応答が届く前にメモを書く。
const markCallSrc = `actor 会員
shape 端末の中 { }
system アプリ as 端末の中 {
  on 起動する by 会員 { describe "アプリを起動する"; go replace チャージ }
  screen チャージ {
    describe "チャージの画面"
    input チャージ金額 "チャージする金額の欄"
    state 送信: 前 { describe "送る前" } | 中 { describe "送っている" } | 確定中 { describe "確定している" } | 済み { describe "送った" }
    state メモ: 無し { describe "メモが無い" } | 有り { describe "メモがある" }
    on 送る by 会員 {
      describe "送るボタンを押す"
      when 送信 is 前 {
        move 送信: 前 to 中
        call サーバー.受け付ける() {
          when result 受け付けた {
            move 送信: 中 to 確定中
            call サーバー.チャージする() {
              when result チャージした { move 送信: 確定中 to 済み }
              when fail 上限超過 { move 送信: 確定中 to 前 }
            }
          }
        }
      }
      when 送信 is 中 | 確定中 | 済み { ignore }
    }
    on メモを書く by 会員 {
      describe "送っているあいだにメモを書く"
      when 送信 is 中 { move メモ: 無し | 有り to 有り }
      when 送信 is 前 | 確定中 | 済み { ignore }
    }
    on 確かめる by 会員 {
      describe "結果を確かめる"
      when 送信 is 済み {
        when メモ is 有り { show "結果とメモが表示される" }
        when メモ is 無し { ignore }
      }
      when 送信 is 前 | 中 | 確定中 { ignore }
    }
  }
}
system サーバー as 端末の中 {
  entry 受け付ける command by アプリ { describe "受け付ける"; result 受け付けた }
  entity 口座 { external "この題材の操作では作らない"; state 枠: 有り { describe "枠がある" } | 無し { describe "枠が無い" } }
  entry チャージする command by アプリ {
    describe "チャージする"
    given 口座: 口座 "会員の口座"
    when 口座.枠 is 有り { result チャージした }
    when 口座.枠 is 無し { fail 上限超過 }
  }
}
usecase 確かめる by 会員 {
  from アプリ.チャージ.確かめる
  case 送信 is 済み {
    case メモ is 有り { scenario 確かめる { e2e } }
    case メモ is 無し { untested "題材の外" }
  }
  case 送信 is 前 | 中 | 確定中 { untested "題材の外" }
}
values チャージ {
  item チャージ金額: int 1..100 by アプリ { describe "チャージする金額"; example 10; untested under "欄が1から入れさせる"; untested over "欄が100までしか入れさせない" }
  item 上限: int 0..100 of environment { describe "上限"; example 50 }
  サーバー.チャージする is チャージした when チャージ金額 <= 上限
  サーバー.チャージする is 上限超過 when チャージ金額 > 上限
}
`

// 応答のあとの続きで呼んだ呼び出しは、呼び出しを始めた操作の行に記録する（2026-12-29）。前は、続きを読んでいる時点の
// いちばん最後の操作の行（応答を待つあいだに書いたメモの行）に入り、入れる行が、送るボタンを押したあとに足されていた。
func TestMarkCallContinuation(t *testing.T) {
	m := buildSrc(t, markCallSrc)
	found := false
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			_, cells, _, ra := m.testCaseRows(sq, p, nil)
			if cells == nil {
				continue
			}
			found = true
			// 1. アプリを起動する 2. 金額の欄に金額を入れる 3. 送るボタンを押す 4. 応答が届く前に、メモを書く 5. 結果を確かめる。
			// 入れる行は、チャージするを呼ぶ送るボタンの行の前に入る
			want := [][][2]string{nil, nil, {{"サーバー", "受け付ける"}, {"サーバー", "チャージする"}}, nil, nil}
			wantActions := "1. アプリを起動する" + rowSep + "2. チャージする金額の欄にチャージ金額を入れる" + rowSep + "3. 送るボタンを押す" + rowSep +
				"4. 応答が届く前に、送っているあいだにメモを書く" + rowSep + "5. 結果を確かめる"
			if cells[0] != wantActions {
				t.Errorf("手順:\n got %q\nwant %q", cells[0], wantActions)
			}
			if len(ra.calls) != len(want) {
				t.Fatalf("行が %d（%d のはず）: %q", len(ra.calls), len(want), cells[0])
			}
			for i := range want {
				if len(ra.calls[i]) == 0 && len(want[i]) == 0 {
					continue
				}
				if !reflect.DeepEqual(ra.calls[i], want[i]) {
					t.Errorf("手順%dの呼び出し先: %v（%v のはず）", i+1, ra.calls[i], want[i])
				}
			}
		}
	}
	if !found {
		t.Error("テストケースが無い")
	}
}
