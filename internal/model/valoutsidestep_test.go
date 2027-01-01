package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 写真を送って、やめて、もう1度送る。やめた送信は、サーバーで「大きすぎる」か「枚数の上限に達している」で終わることがある。
// 写真の大きさは 1..大きさの上限 なので、「大きすぎる」は、範囲の1つ外の値でだけ起きる。
const outsideStepSrc = `
system アプリ as 端末の中 {
  describe "写真のアプリ"
  on 起動する by 利用者 { describe "アプリを起動する"; go replace 送信画面 }

  screen 送信画面 {
    describe "写真を送る画面"
    given 写真: サーバー.写真 "送る写真"
    state 表示: 未選択 { describe "写真を選んでいない"; show "写真を選ぶボタンが表示される" }
              | 選択済み { describe "写真を選んだ"; show "選んだ写真と、送るボタンが表示される" }
              | 送信中 { describe "写真を送っている"; show "アップロード中の表示と、やめるボタンが表示される"; transient; leave to 中断 }
              | 完了 { describe "写真を保存できた"; show "保存したと表示される" }
              | 確認中 { describe "写真を確認している"; show "写真を確認していると表示される" }
              | 中断 { describe "アップロードをやめた"; show "アップロードをやめたことと、送るボタンが表示される" }
              | 失敗 {
                  describe "写真を送れなかった"
                  show "送れなかったことと、送るボタンが表示される"
                }
              | 受付不可 { describe "写真が受け付けられなかった"; show "この写真は送れないと表示される" }

    on 写真を選ぶ by 利用者 {
      describe "写真を選ぶ"
      when 表示 is 未選択 { move 表示: 未選択 to 選択済み }
      when 表示 is 選択済み | 送信中 | 完了 | 確認中 | 中断 | 失敗 | 受付不可 { never "写真を選ぶボタンは、写真を選ぶ前だけ表示される" }
    }

    on 送る by 利用者 {
      describe "送るボタンを押す"
      when 表示 is 選択済み | 中断 | 失敗 {
        move 表示: 選択済み | 中断 | 失敗 to 送信中
        call サーバー.写真を送る(写真) {
          when result 保存した { move 表示: 送信中 to 完了 }
          when result 保存済みだった { move 表示: 送信中 to 完了 }
          when result 確認中 { move 表示: 送信中 to 確認中 }
          when fail 大きすぎる { move 表示: 送信中 to 受付不可 }
          when fail 枚数の上限に達している { move 表示: 送信中 to 受付不可 }
          when fail 検査で止められた { move 表示: 送信中 to 受付不可 }
          when fail 一時的に使えない { move 表示: 送信中 to 失敗 }
          when fail 届かない { move 表示: 送信中 to 失敗 }
          when fail 成否が分からない { move 表示: 送信中 to 失敗 }
          when cancel { move 表示: 送信中 to 中断 }
        }
      }
      when 表示 is 未選択 | 送信中 | 完了 | 確認中 | 受付不可 { never "送るボタンは、送れるときだけ表示される" }
    }

    on やめる by 利用者 {
      describe "やめるボタンを押す"
      when 表示 is 送信中 { cancel 送る }
      when 表示 is 未選択 | 選択済み | 完了 | 確認中 | 中断 | 失敗 | 受付不可 { never "やめるボタンは、送っている間だけ表示される" }
    }

    on 使い方を開く by 利用者 { describe "使い方のボタンを押す"; go push 使い方 }
    on 閉じる by 利用者 { describe "閉じるボタンを押す"; go exit }
  }

  screen 使い方 {
    describe "使い方の画面"
    show "使い方が表示される"
    on 戻る by 利用者 { describe "戻るボタンを押す"; go back }
  }
}

actor 利用者

shape ネットワーク越し {
  fail 届かない not applied
  fail 成否が分からない maybe applied
}
shape 端末の中 { }

system 検査サービス as ネットワーク越し {
  describe "外部のウイルス検査のサービス"
  operation 検査する command {
    describe "写真のウイルス検査を頼む"
    result 通った
    fail 止められた
  }
  operation 検査の結果を調べる query {
    describe "前に頼んだ検査の結果を調べる"
    result 通っていた
    result 止められていた
    fail 検査の記録が無い
  }
}

system 定期実行 as 端末の中 { describe "サーバーの定期実行" }

system サーバー as ネットワーク越し {
  describe "写真を保存するサーバー"

  entity 写真 { external "この題材の操作では作らない"
    state 状況: 未受付 { describe "写真をまだ受け付けていない" }
              | 検査中 { describe "写真を検査している"; transient }
              | 確認待ち { describe "検査の結果が分からず、写真が確認待ちになっている" }
              | 保存済み { describe "写真を保存した" }
              | 拒否済み { describe "写真が検査で止められた" }
    state 一覧への掲載: まだ { describe "写真が利用者の一覧に載っていない" }
                      | 掲載済み { describe "写真が利用者の一覧に載っている" }
  }

  decision 受け付けられるかを確かめる() {
    describe "写真の大きさと、今日送った枚数から、受け付けられるかを確かめる"
    result 受け付けられる
    fail 大きすぎる
    fail 枚数の上限に達している
  }

  policy 問い合わせの失敗 {
    when fail 届かない { fail まだ分からない }
    when fail 成否が分からない { fail まだ分からない }
  }

  process 保存する(写真: 写真) {
    tx {
      move 写真.状況: 検査中 | 確認待ち | 保存済み to 保存済み
      move 写真.一覧への掲載: まだ | 掲載済み to 掲載済み
    }
    result 保存した
  }

  entry 写真を送る command(写真: 写真) by アプリ idempotent {
    describe "写真を送る"
    when 写真.状況 is 保存済み { result 保存済みだった }
    when 写真.状況 is 検査中 | 確認待ち { result 確認中 }
    when 写真.状況 is 拒否済み { fail 検査で止められた }
    when 写真.状況 is 未受付 {
      call 受け付けられるかを確かめる() {
        when result 受け付けられる { }
        when fail 大きすぎる { fail 大きすぎる }
        when fail 枚数の上限に達している { fail 枚数の上限に達している }
      }
      move 写真.状況: 未受付 to 検査中
      call 検査サービス.検査する() {
        when result 通った { }
        when fail 止められた {
          move 写真.状況: 検査中 to 拒否済み
          fail 検査で止められた
        }
        when fail 届かない {
          move 写真.状況: 検査中 to 未受付
          fail 一時的に使えない
        }
        when fail 成否が分からない {
          move 写真.状況: 検査中 to 確認待ち
          send サーバー.検査の結果を確かめる(写真)
          result 確認中
        }
      }
      call 保存する(写真) { when result 保存した { result 保存した } }
    }
  }

  process 結果を問い合わせる(写真: 写真) {
    when 写真.状況 is 未受付 | 検査中 | 保存済み | 拒否済み { result 確認は要らなかった }
    when 写真.状況 is 確認待ち {
      call 検査サービス.検査の結果を調べる() {
        policy 問い合わせの失敗
        when result 通っていた { }
        when result 止められていた {
          when 写真.状況 is 確認待ち | 拒否済み { move 写真.状況: 確認待ち | 拒否済み to 拒否済み }
          when 写真.状況 is 未受付 | 検査中 | 保存済み { }
          result 拒否にした
        }
        when fail 検査の記録が無い {
          when 写真.状況 is 確認待ち { move 写真.状況: 確認待ち to 未受付 }
          when 写真.状況 is 未受付 | 検査中 | 保存済み | 拒否済み { }
          result 受付前に戻した
        }
      }
      when 写真.状況 is 確認待ち | 保存済み { call 保存する(写真) { when result 保存した { result 保存した } } }
      when 写真.状況 is 未受付 | 検査中 | 拒否済み { result 確認は要らなかった }
    }
  }

  entry 検査の結果を確かめる command(写真: 写真) by サーバー {
    describe "検査の結果を確かめる"
    call 結果を問い合わせる(写真) {
      when result 確認は要らなかった { result 確認は要らなかった }
      when result 保存した { result 保存した }
      when result 拒否にした { result 拒否にした }
      when result 受付前に戻した { result 受付前に戻した }
      when fail まだ分からない { fail まだ分からない }
    }
  }

  entry 確認待ちを確かめ直す command by 定期実行 {
    describe "確認待ちの写真の、検査の結果を確かめ直す"
    given 写真: 写真 "確かめ直す写真"
    call 結果を問い合わせる(写真) {
      when result 確認は要らなかった { result 確認は要らなかった }
      when result 保存した { result 保存した }
      when result 拒否にした { result 拒否にした }
      when result 受付前に戻した { result 受付前に戻した }
      when fail まだ分からない { fail まだ分からない }
    }
  }
}

usecase 写真を選ぶ by 利用者 {
  from アプリ.送信画面.写真を選ぶ
  scenario 写真を選ぶ
}

usecase 写真を送る by 利用者 {
  from アプリ.送信画面.送る {
    case 表示 is 選択済み {
      case サーバー.写真を送る is 保存した { scenario 送って保存される { e2e } }
      case サーバー.写真を送る is 保存済みだった { scenario 保存済みの写真を送る }
      case サーバー.写真を送る is 確認中 { scenario 送って確認中になる { e2e { case 写真.状況 is 未受付 } } }
      case サーバー.写真を送る is 大きすぎる | 枚数の上限に達している | 検査で止められた { scenario 送っても受け付けられない }
      case サーバー.写真を送る is 一時的に使えない | 届かない | 成否が分からない { scenario 送れない }
      case サーバー.写真を送る is cancel { scenario 途中でやめる { e2e } }
    }
    case 表示 is 中断 {
      case サーバー.写真を送る is 保存した | 保存済みだった { scenario やめたあとにもう1度送る { e2e { setup 途中でやめる } } }
      case サーバー.写真を送る is 確認中 | 大きすぎる | 枚数の上限に達している | 検査で止められた | 一時的に使えない | 届かない | 成否が分からない { untested "選んだ写真を送るテストで確かめる" }
      case サーバー.写真を送る is cancel { untested "選んだ写真を送るテストで確かめる" }
    }
    case 表示 is 失敗 {
      case サーバー.写真を送る is 保存した | 保存済みだった { scenario 送れなかったあとにもう1度送る }
      case サーバー.写真を送る is 確認中 | 大きすぎる | 枚数の上限に達している | 検査で止められた | 一時的に使えない | 届かない | 成否が分からない { untested "選んだ写真を送るテストで確かめる" }
      case サーバー.写真を送る is cancel { untested "選んだ写真を送るテストで確かめる" }
    }
  }
}

usecase やめる by 利用者 {
  from アプリ.送信画面.やめる
  scenario やめるボタンを押す
}

usecase 使い方を見る by 利用者 {
  from アプリ.送信画面.使い方を開く { scenario 使い方を開く }
  from アプリ.使い方.戻る {
    case 送信画面.表示 is 送信中 { scenario アップロード中に使い方を開いて戻る { e2e } }
    scenario 使い方から戻る
  }
}

usecase 閉じる by 利用者 {
  from アプリ.送信画面.閉じる
  scenario アプリを閉じる
}

usecase 写真を受け付ける {
  from サーバー.写真を送る {
    case 写真.状況 is 保存済み { scenario 同じ写真を2回受けても1回だけ保存する }
    case 写真.状況 is 検査中 | 確認待ち { scenario 確認している写真をもう1度受ける }
    case 写真.状況 is 拒否済み { scenario 止められた写真をもう1度受ける }
    case 写真.状況 is 未受付 {
      case サーバー.受け付けられるかを確かめる is 大きすぎる { scenario 大きすぎる写真を断る }
      case サーバー.受け付けられるかを確かめる is 枚数の上限に達している { scenario 枚数の上限を超えた写真を断る }
      case サーバー.受け付けられるかを確かめる is 受け付けられる {
        case 検査サービス.検査する is 通った { scenario 検査に通った写真を保存する }
        case 検査サービス.検査する is 止められた { scenario 検査で止められた写真を断る }
        case 検査サービス.検査する is 届かない { scenario 検査を頼めない }
        case 検査サービス.検査する is 成否が分からない { scenario 検査の結果が分からない }
      }
    }
  }
}

usecase 検査の結果を確かめる {
  from サーバー.検査の結果を確かめる {
    case 写真.状況 is 未受付 | 検査中 | 保存済み | 拒否済み { scenario 確認が要らない写真 }
    case 写真.状況 is 確認待ち {
      case 検査サービス.検査の結果を調べる is 通っていた { scenario 通っていた写真を保存する }
      case 検査サービス.検査の結果を調べる is 止められていた { scenario 止められていた写真を拒否する }
      case 検査サービス.検査の結果を調べる is 検査の記録が無い { scenario 検査の記録が無い写真を受付前に戻す }
      case 検査サービス.検査の結果を調べる is 届かない | 成否が分からない { scenario 結果がまだ分からない }
    }
  }
}

usecase 定期的に確かめ直す {
  from サーバー.確認待ちを確かめ直す {
    case 写真.状況 is 未受付 | 検査中 | 保存済み | 拒否済み { scenario 定期実行で確認が要らない写真 }
    case 写真.状況 is 確認待ち {
      case 検査サービス.検査の結果を調べる is 通っていた { scenario 定期実行で保存する }
      case 検査サービス.検査の結果を調べる is 止められていた { scenario 定期実行で拒否する }
      case 検査サービス.検査の結果を調べる is 検査の記録が無い { scenario 定期実行で受付前に戻す }
      case 検査サービス.検査の結果を調べる is 届かない | 成否が分からない { scenario 定期実行でもまだ分からない }
    }
  }
}

values 受け付け {
  describe "写真の大きさと、1日に送れる枚数"
  bound 大きさの上限: int of サーバー { describe "写真1枚の大きさの上限（MB）"; example 20 }
  bound 枚数の上限: int of サーバー { describe "1日に送れる写真の枚数"; example 50 }
  item 写真の大きさ: int 1..大きさの上限 by 利用者 {
    describe "送る写真の大きさ（MB）"
    untested under "大きさが0の写真は、端末の写真の一覧に無い"
    example 5
  }
  item 今日送った枚数: int 0..枚数の上限 of サーバー.写真 { describe "利用者が今日保存した写真の枚数"; example 3 }

  サーバー.受け付けられるかを確かめる is 受け付けられる when 写真の大きさ <= 大きさの上限 and 今日送った枚数 < 枚数の上限
  サーバー.受け付けられるかを確かめる is 大きすぎる when 写真の大きさ > 大きさの上限
  サーバー.受け付けられるかを確かめる is 枚数の上限に達している when 今日送った枚数 >= 枚数の上限
  priority サーバー.受け付けられるかを確かめる: 大きすぎる, 枚数の上限に達している

  after サーバー.写真を送る is 保存した { 今日送った枚数 to 今日送った枚数 + 1 }
}

`

// 前の手順（setup のあとの、導いた手順）で、やめた送信が「大きすぎる」で終わるテストケースは、その手順の写真の大きさを
// 範囲の1つ外の値（大きさの上限より1大きい）にして作れる。setup の中で「大きすぎる」で終わる組も同じ。
// 「枚数の上限に達している」で終わる組は、あとの保存と両立しない。テストデータは「実行不可能」で、coverage の報告にも出す
// （ファイル1つの題材なので、シナリオ「やめたあとにもう1度送る」は番号7）
func TestOutsideValueInPriorStep(t *testing.T) {
	m := buildSrc(t, outsideStepSrc)
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	td := string(data)
	for _, want := range []string{
		"| 7-4 | 7-4-a | - | 20 | 50 | 3 | 5 | 21 | 5 |",
		"| 7-7 | 7-7-a | - | 20 | 50 | 3 | 21 |",
		"| 7-5 | 7-5-a | 実行不可能 |",
	} {
		if !strings.Contains(td, want) {
			t.Errorf("%q が無い:\n%s", want, td)
		}
	}
	if st := renderDoc(m, "scenario-tests"); strings.Contains(st, "実行不可能（「写真の大きさが、大きさの上限より大きい」は成り立たない）") {
		t.Errorf("範囲の1つ外の値で起きる分岐を、実行不可能と書いている")
	}
	found := false
	for _, g := range m.E2EValueGaps() {
		if g.Scenario == "やめたあとにもう1度送る" && strings.HasSuffix(g.Case, "-5") && g.Step == 2 && g.Value == "" {
			found = true
		}
	}
	if !found {
		t.Errorf("7-5 が、前の手順のあとでは作れないテストケースとして報告されない: %+v", m.E2EValueGaps())
	}
}
