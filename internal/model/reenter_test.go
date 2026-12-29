package model

import (
	"strings"
	"testing"
)

// ホームは表示するたびに残高を読み込み、ログインが切れていたらログインの画面へ移る。ログインし直すとホームへ戻り、
// 読み込み直す。読み込み直しの結果は、手順で読んだときと同じ「ログイン期限切れ」を選ぶので、ログインの画面へまた移る。
const reenterSrc = `actor 会員
shape 通信 { fail ログイン期限切れ not applied }
system サーバー as 通信 {
  entity 会員 { }
  entry 残高を取得する query by アプリ { describe "残高を取得する"; given 会員: 会員 "会員"; result 取得完了 }
}
system アプリ as 通信 {
  on 起動する by 会員 { describe "アプリを起動する"; go replace ホーム }
  screen ホーム {
    describe "ホームの画面"
    state 読み込み状態: 読み込み前 { describe "アプリが残高を読み込む前"; show "読み込み中と表示される" }
                      | 読み込み中 { describe "アプリが残高を読み込んでいる"; show "読み込み中と表示される"; transient; leave to 読み込み前 }
                      | 読み込み済み { describe "アプリが残高を読み込めた"; show "残高が表示される"; leave to 読み込み前 }
    do 読み込む while 読み込み状態 is 読み込み前 {
      move 読み込み状態: 読み込み前 to 読み込み中
      call サーバー.残高を取得する() {
        when result 取得完了 { move 読み込み状態: 読み込み中 to 読み込み済み }
        when fail ログイン期限切れ { go push ログイン }
      }
    }
  }
  screen ログイン {
    describe "ログインの画面"
    show "ログインの欄が表示される"
    on ログインボタンを押す by 会員 { describe "ログインし直す"; go back }
  }
}
usecase 残高を見る by 会員 {
  from アプリ.起動する {
    case サーバー.残高を取得する is 取得完了 { scenario 残高を見る }
    case サーバー.残高を取得する is ログイン期限切れ { scenario ログインが切れている }
  }
}
usecase ログインし直す by 会員 {
  from アプリ.ログイン.ログインボタンを押す {
    case ホーム.読み込み状態 is 読み込み中 { scenario ログインし直すと読み込み直す }
  }
}
`

const reenterWarning = `in scenario "ログインし直すと読み込み直す", the reload after the trigger picks "ログイン期限切れ" for "サーバー.残高を取得する" and moves to screen "ログイン" again, where the trigger was`

// トリガーのあとの読み込み直しで、トリガーを受けた画面（ログインの画面）へもう1度移るテストケースを、check が警告する（2026-12-29）。
// 確かめる結果を case に書けば、警告は出ない。
func TestReenterWarning(t *testing.T) {
	msgs := func(src string) string {
		var all []string
		for _, d := range buildAll(t, src) {
			all = append(all, d.Error())
		}
		return strings.Join(all, "\n")
	}
	if got := msgs(reenterSrc); !strings.Contains(got, reenterWarning) {
		t.Errorf("トリガーを受けた画面へもう1度移るのに、警告が出ない:\n%s", got)
	}
	withCase := strings.Replace(reenterSrc, `case ホーム.読み込み状態 is 読み込み中 { scenario ログインし直すと読み込み直す }`,
		`case ホーム.読み込み状態 is 読み込み中 {
      case サーバー.残高を取得する is 取得完了 { scenario ログインし直すと読み込み直す }
      case サーバー.残高を取得する is ログイン期限切れ { untested "起動したときと同じ" }
    }`, 1)
	if got := msgs(withCase); strings.Contains(got, "the reload after the trigger") {
		t.Errorf("確かめる結果を case に書いたのに、警告が出る:\n%s", got)
	}
}
