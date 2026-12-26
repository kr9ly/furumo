package model

import (
	"strings"
	"testing"
)

// ユースケースのトリガーで、前に表示していた画面を表示し直すとき、表示し直したあとの期待結果を、手順の終わりの状態から
// トリガーを実行し直した結果で作る。経路の検査は、表示し直した画面のstateの値を知らない。

// タブを戻すと、隠れていた本文の画面は、手順で変えた値（変更あり）で表示される。前は、初期値（変更なし）の show が出た。
const reshowTabSrc = `
actor 利用者
shape 端末 { }
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 編集 }
  screen 編集 {
    state タブ: 左 { screen 本文 } | 右 { screen 情報 }
    on 閉じる by 利用者 { go exit }
  }
  screen 本文 {
    state 下書き: 変更なし { describe "変更なし"; show "変更なしと表示される" } | 変更あり { describe "変更あり"; show "変更ありと表示される" }
    on 書き換える by 利用者 {
      when 下書き is 変更なし { move 下書き: 変更なし to 変更あり }
      when 下書き is 変更あり { move 下書き: 変更あり to 変更なし }
    }
    on 右へ by 利用者 {
      when 下書き is 変更なし { never "変更があるときだけ、タブを押せる" }
      when 下書き is 変更あり { go 情報 }
    }
  }
  screen 情報 {
    show "情報"
    on 左へ by 利用者 { go 本文 }
  }
}
usecase 使う by 利用者 {
  from アプリ.編集.本文.書き換える {
    case 下書き is 変更なし { scenario 書き換える }
    case 下書き is 変更あり { scenario 元に戻す }
  }
  from アプリ.編集.本文.右へ { scenario 右へ }
  from アプリ.編集.情報.左へ { scenario 左へ }
  from アプリ.編集.閉じる { scenario 閉じる }
}
`

// ヘルプから戻ると、開く操作は leave to で「無し」になり、読み込みは「済み」のまま。読み込み直しは始まらない。
// 前は、読み込みをどの値でもよいものとして読み、「まだ」の分岐で読み込み直しが始まった。
const reshowOtherStateSrc = `
actor 利用者
shape 網 { fail 切れた }
shape 端末 { }
system サーバー as 網 {
  operation 一覧を読む query { result 読めた }
  operation 本文を読む query { result 本文 }
}
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 読み込み: まだ { describe "まだ"; show "まだと表示される" }
                  | 読み込み中 { describe "読み込み中"; show "読み込み中と表示される"; leave to まだ }
                  | 済み { describe "済み"; show "済みと表示される" }
                  | 失敗 { describe "失敗"; show "失敗と表示される" }
    state 開く操作: 無し { describe "無し"; show "開く操作無しと表示される" }
                  | 途中 { describe "途中"; show "開く途中と表示される"; leave to 無し }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.一覧を読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 切れた { move 読み込み: 読み込み中 to 失敗 }
      }
    }
    on 開く by 利用者 {
      when 読み込み is まだ | 読み込み中 | 失敗 { never "済みのときだけ" }
      when 読み込み is 済み {
        when 開く操作 is 途中 { ignore }
        when 開く操作 is 無し {
          move 開く操作: 無し to 途中
          call サーバー.本文を読む() {
            when result 本文 { move 開く操作: 途中 to 無し }
            when fail 切れた { move 開く操作: 途中 to 無し }
          }
        }
      }
    }
    on ヘルプへ by 利用者 { go push ヘルプ }
    on 閉じる by 利用者 { go exit }
  }
  screen ヘルプ {
    show "ヘルプと表示される"
    on 戻る by 利用者 { go back }
  }
}
usecase 使う by 利用者 {
  from アプリ.ヘルプ.戻る {
    case 一覧.開く操作 is 途中 { scenario 開く途中にヘルプを見て戻る }
    case 一覧.読み込み is 読み込み中 { scenario 読み込み中にヘルプを見て戻る }
    scenario ヘルプから戻る
  }
}
`

// 詳細の画面へ行く前に、読み込みを「まだ」に戻している。戻ると、読み込み直しが始まる。
// 前は、戻る先の画面の case が無いので、戻る先を追わず、読み込み直しが期待結果に出なかった。
const reshowBackDoSrc = `
actor 利用者
shape 網 { fail 切れた }
shape 端末 { }
system サーバー as 網 { operation 読む query { result 読めた } }
system アプリ as 端末 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 読み込み: まだ { describe "まだ"; show "まだと表示される" }
                  | 読み込み中 { describe "読み込み中"; show "読み込み中と表示される"; transient; leave to まだ }
                  | 済み { describe "済み"; show "済みと表示される" }
                  | 失敗 { describe "失敗"; show "失敗と表示される" }
    do 読み込む while 読み込み is まだ {
      move 読み込み: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 読み込み: 読み込み中 to 済み }
        when fail 切れた { move 読み込み: 読み込み中 to 失敗 }
      }
    }
    on 開く by 利用者 {
      when 読み込み is まだ | 読み込み中 | 失敗 { never "済みのときだけ" }
      when 読み込み is 済み { move 読み込み: 済み to まだ; go push 詳細 }
    }
    on 閉じる by 利用者 { go exit }
  }
  screen 詳細 {
    show "詳細と表示される"
    on 戻る by 利用者 { go back }
  }
}
usecase 使う by 利用者 {
  from アプリ.起動する { scenario 起動する }
  from アプリ.一覧.開く { scenario 開く }
  from アプリ.詳細.戻る { scenario 戻る }
  from アプリ.一覧.閉じる { scenario 閉じる }
}
`

func TestReshowExpect(t *testing.T) {
	cases := []struct {
		name, src, want, not string
	}{
		{"タブ", reshowTabSrc, "| 4. 左へ | 1. 画面「本文」へ遷移する<br>2. 変更ありと表示される |", "| 4. 左へ | 1. 画面「本文」へ遷移する<br>2. 変更なし"},
		{"ほかのstate", reshowOtherStateSrc, "| 4. 戻る | 1. 画面「一覧」へ戻る<br>2. 開く操作無しと表示される | 変わらない |", "開く操作無しと表示される<br>3. 読み込み中と表示される"},
		{"戻ってdo", reshowBackDoSrc, "| 3. 戻る | 1. 画面「一覧」へ戻る<br>2. 読み込み中と表示される<br>3. 済みと表示される | 変わらない |", "| 3. 戻る | 画面「一覧」へ戻る |"},
	}
	for _, c := range cases {
		m := buildSrc(t, c.src)
		if err := m.SetScope([]string{"アプリ"}); err != nil {
			t.Fatal(err)
		}
		doc := renderDoc(m, "scenario-tests")
		if !strings.Contains(doc, c.want) {
			t.Errorf("%s: %q が無い:\n%s", c.name, c.want, doc)
		}
		if strings.Contains(doc, c.not) {
			t.Errorf("%s: %q がある", c.name, c.not)
		}
	}
}

// 手順の終わりの状態からユースケースのトリガーを実行し直した結果が、経路のアプリのentityの値と合わなければ、警告する。
// 合わない題材は、いまは無い（前は、画面の引数でentityを渡す題材で、手順の探索が引数を読まずに合わなかった）。
// 経路の move の先の値を書き換えて、比べる処理が合わないことを見つけるのを確かめる。
func TestReplayMismatchWarning(t *testing.T) {
	m := buildSrc(t, screenParamSrc)
	for _, sq := range m.seqs {
		if sq.scen.Name != "未送信に残る" {
			continue
		}
		sr := m.stepResultOf(sq)
		for _, p := range sq.all {
			if got := m.replayMismatch(sq, p, sr); got != "" {
				t.Errorf("書き換える前から合わない: %s", got)
			}
			q := p
			q.trace = append([]traceEvent(nil), p.trace...)
			changed := false
			for i, ev := range q.trace {
				if ev.kind == "move" && ev.moved == "有る" {
					q.trace[i].moved = "空"
					changed = true
				}
			}
			if !changed {
				continue
			}
			want := `on the path, entity "未送信" state "一覧" becomes "空", but running the trigger after the steps leaves it "有る"`
			if got := m.replayMismatch(sq, q, sr); !strings.Contains(got, want) {
				t.Errorf("合わないことを見つけない: %q", got)
			}
			return
		}
	}
	t.Fatal("シナリオ「未送信に残る」の、未送信の一覧を有るにする経路が無い")
}
