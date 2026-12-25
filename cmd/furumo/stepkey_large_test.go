package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// 手順の探索のキーから外すstate（model の stepkey.go）を、大きい題材で、確かめのモードで比べる。
// 見本には外せるstateが無いので、ネットショップの見本に、設定の画面（切り替え10個）、切り替えるたびに保存する設定、
// 絞り込み、問い合わせのフォーム、タブごとにstateを持つ履歴の画面を足す。入口は、マイページの操作。
// 確かめのモードは、外したキーで探すたびに、全部のstateで区別するキーでも探し直すので、時間がかかる。-short では飛ばす。
func TestStepKeyOnLargeSample(t *testing.T) {
	if testing.Short() {
		t.Skip("手順の探索を2通りで流すので、時間がかかる")
	}
	dir := t.TempDir()
	src, _ := filepath.Glob("../../samples/shop/spec/*.furumospec")
	entrances := "    on 設定へ進む by 購入者 { go push 設定 }\n    on 通知の設定へ進む by 購入者 { go push 通知の設定 }\n    on 絞り込みへ進む by 購入者 { go push 絞り込み }\n    on 問い合わせへ進む by 購入者 { go push 問い合わせ }\n    on 履歴へ進む by 購入者 { go push 履歴 }\n"
	for _, p := range src {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(p) == "app-account.furumospec" {
			s := string(b)
			if !strings.Contains(s, "  screen マイページ {\n") {
				t.Fatal("マイページの画面が見つからない")
			}
			b = []byte(strings.Replace(s, "  screen マイページ {\n", "  screen マイページ {\n"+entrances, 1))
		}
		if err := os.WriteFile(filepath.Join(dir, filepath.Base(p)), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range largeStepKeyParts {
		if err := os.WriteFile(filepath.Join(dir, "zz-"+name+".furumospec"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := model.StepKeyChecks()
	var o, e bytes.Buffer
	if code := run([]string{"check", dir}, &o, &e); code != 0 {
		t.Fatalf("check がエラー: %s%s", o.String(), e.String())
	}
	if code := run([]string{"views", "scenario-tests", "-out", filepath.Join(t.TempDir(), "out"), dir}, &o, &e); code != 0 {
		t.Fatalf("views がエラー: %s", e.String())
	}
	after, skipped := model.StepKeyChecks()
	t.Logf("比べた探索 %d、打ち切りで比べなかった探索（ほかのテストを含む）%d", after-before, skipped)
	if after-before < 200 {
		t.Errorf("比べた探索が %d。外したキーの探索を、まとまった数比べる題材のはず", after-before)
	}
}

// 足す画面。名前は、題材の形。
var largeStepKeyParts = map[string]string{
	"settings": `system アプリ as 端末の中 {
  screen 設定 {
    describe "設定の画面"
    state 通知: 切 { show "通知が切と表示される" } | 入 { show "通知が入と表示される" }
    state メール: 切 { show "メールが切と表示される" } | 入 { show "メールが入と表示される" }
    state 位置: 切 { show "位置が切と表示される" } | 入 { show "位置が入と表示される" }
    state 自動再生: 切 { show "自動再生が切と表示される" } | 入 { show "自動再生が入と表示される" }
    state 暗い表示: 切 { show "暗い表示が切と表示される" } | 入 { show "暗い表示が入と表示される" }
    state 文字大: 切 { show "文字大が切と表示される" } | 入 { show "文字大が入と表示される" }
    state 振動: 切 { show "振動が切と表示される" } | 入 { show "振動が入と表示される" }
    state 音: 切 { show "音が切と表示される" } | 入 { show "音が入と表示される" }
    state 履歴保存: 切 { show "履歴保存が切と表示される" } | 入 { show "履歴保存が入と表示される" }
    state おすすめ: 切 { show "おすすめが切と表示される" } | 入 { show "おすすめが入と表示される" }
    on 通知を切り替える by 購入者 {
      when 通知 is 切 { move 通知: 切 to 入 }
      when 通知 is 入 { move 通知: 入 to 切 }
    }
    on メールを切り替える by 購入者 {
      when メール is 切 { move メール: 切 to 入 }
      when メール is 入 { move メール: 入 to 切 }
    }
    on 位置を切り替える by 購入者 {
      when 位置 is 切 { move 位置: 切 to 入 }
      when 位置 is 入 { move 位置: 入 to 切 }
    }
    on 自動再生を切り替える by 購入者 {
      when 自動再生 is 切 { move 自動再生: 切 to 入 }
      when 自動再生 is 入 { move 自動再生: 入 to 切 }
    }
    on 暗い表示を切り替える by 購入者 {
      when 暗い表示 is 切 { move 暗い表示: 切 to 入 }
      when 暗い表示 is 入 { move 暗い表示: 入 to 切 }
    }
    on 文字大を切り替える by 購入者 {
      when 文字大 is 切 { move 文字大: 切 to 入 }
      when 文字大 is 入 { move 文字大: 入 to 切 }
    }
    on 振動を切り替える by 購入者 {
      when 振動 is 切 { move 振動: 切 to 入 }
      when 振動 is 入 { move 振動: 入 to 切 }
    }
    on 音を切り替える by 購入者 {
      when 音 is 切 { move 音: 切 to 入 }
      when 音 is 入 { move 音: 入 to 切 }
    }
    on 履歴保存を切り替える by 購入者 {
      when 履歴保存 is 切 { move 履歴保存: 切 to 入 }
      when 履歴保存 is 入 { move 履歴保存: 入 to 切 }
    }
    on おすすめを切り替える by 購入者 {
      when おすすめ is 切 { move おすすめ: 切 to 入 }
      when おすすめ is 入 { move おすすめ: 入 to 切 }
    }
    on 設定を閉じる by 購入者 { go back }
  }
}
group 設定 {
  describe "設定"
  usecase 設定を閉じる by 購入者 {
    from アプリ.設定.設定を閉じる
    scenario 設定を閉じてマイページへ戻る
  }
}
`,
	"notify": `system アプリ as 端末の中 {
  screen 通知の設定 {
    describe "通知の設定の画面"
    state 通知: 切 { show "通知が切と表示される" } | 入 { show "通知が入と表示される" }
    state メール: 切 { show "メールが切と表示される" } | 入 { show "メールが入と表示される" }
    state 位置: 切 { show "位置が切と表示される" } | 入 { show "位置が入と表示される" }
    state 自動再生: 切 { show "自動再生が切と表示される" } | 入 { show "自動再生が入と表示される" }
    state 暗い表示: 切 { show "暗い表示が切と表示される" } | 入 { show "暗い表示が入と表示される" }
    state 保存: 済み { show "保存した" } | 保存中 { leave to 済み; show "保存している" } | 失敗 { show "保存できなかった" }
    on 通知を切り替える by 購入者 {
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when 通知 is 切 { move 通知: 切 to 入 }
        when 通知 is 入 { move 通知: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.商品を検索する() {
          when result 見つかった { move 保存: 保存中 to 済み }
          when result 見つからなかった { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
          when fail 応答が無い { move 保存: 保存中 to 失敗 }
          when fail ログインが切れた { move 保存: 保存中 to 失敗 }
        }
      }
    }
    on メールを切り替える by 購入者 {
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when メール is 切 { move メール: 切 to 入 }
        when メール is 入 { move メール: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.商品を検索する() {
          when result 見つかった { move 保存: 保存中 to 済み }
          when result 見つからなかった { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
          when fail 応答が無い { move 保存: 保存中 to 失敗 }
          when fail ログインが切れた { move 保存: 保存中 to 失敗 }
        }
      }
    }
    on 位置を切り替える by 購入者 {
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when 位置 is 切 { move 位置: 切 to 入 }
        when 位置 is 入 { move 位置: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.商品を検索する() {
          when result 見つかった { move 保存: 保存中 to 済み }
          when result 見つからなかった { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
          when fail 応答が無い { move 保存: 保存中 to 失敗 }
          when fail ログインが切れた { move 保存: 保存中 to 失敗 }
        }
      }
    }
    on 自動再生を切り替える by 購入者 {
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when 自動再生 is 切 { move 自動再生: 切 to 入 }
        when 自動再生 is 入 { move 自動再生: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.商品を検索する() {
          when result 見つかった { move 保存: 保存中 to 済み }
          when result 見つからなかった { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
          when fail 応答が無い { move 保存: 保存中 to 失敗 }
          when fail ログインが切れた { move 保存: 保存中 to 失敗 }
        }
      }
    }
    on 暗い表示を切り替える by 購入者 {
      when 保存 is 保存中 { ignore }
      when 保存 is 済み | 失敗 {
        when 暗い表示 is 切 { move 暗い表示: 切 to 入 }
        when 暗い表示 is 入 { move 暗い表示: 入 to 切 }
        move 保存: 済み | 失敗 to 保存中
        call サーバー.商品を検索する() {
          when result 見つかった { move 保存: 保存中 to 済み }
          when result 見つからなかった { move 保存: 保存中 to 済み }
          when fail 通信できない { move 保存: 保存中 to 失敗 }
          when fail 応答が無い { move 保存: 保存中 to 失敗 }
          when fail ログインが切れた { move 保存: 保存中 to 失敗 }
        }
      }
    }
    on 設定を閉じる by 購入者 { go back }
  }
}
group 通知の設定 {
  describe "通知の設定"
  usecase 通知の設定を閉じる by 購入者 {
    from アプリ.通知の設定.設定を閉じる
    scenario 通知の設定を閉じてマイページへ戻る
  }
}
`,
	"filter": `system アプリ as 端末の中 {
  screen 絞り込み {
    describe "絞り込みの画面"
    on 戻る by 購入者 { go back }
    state 価格: 指定なし { show "価格は指定なしと表示される" } | 安い { show "価格は安いと表示される" } | 高い { show "価格は高いと表示される" }
    state 在庫: 全部 { show "在庫は全部と表示される" } | 在庫あり { show "在庫ありと表示される" }
    state 並び: 新しい順 { show "新しい順と表示される" } | 安い順 { show "安い順と表示される" } | 高い順 { show "高い順と表示される" }
    state 結果: まだ { show "結果はまだ無い" } | 読み込み中 { leave to まだ; show "読み込み中と表示される" } | 一覧 { show "商品の一覧が表示される" } | 無し { show "見つからなかったと表示される" } | 失敗 { show "検索できなかったと表示される" }
    on 価格を選ぶ by 購入者 {
      when 価格 is 指定なし { move 価格: 指定なし to 安い }
      when 価格 is 安い { move 価格: 安い to 高い }
      when 価格 is 高い { move 価格: 高い to 指定なし }
    }
    on 在庫を選ぶ by 購入者 {
      when 在庫 is 全部 { move 在庫: 全部 to 在庫あり }
      when 在庫 is 在庫あり { move 在庫: 在庫あり to 全部 }
    }
    on 並びを選ぶ by 購入者 {
      when 並び is 新しい順 { move 並び: 新しい順 to 安い順 }
      when 並び is 安い順 { move 並び: 安い順 to 高い順 }
      when 並び is 高い順 { move 並び: 高い順 to 新しい順 }
    }
    on 絞り込んで検索する by 購入者 {
      when 結果 is 読み込み中 { ignore }
      when 結果 is まだ | 一覧 | 無し | 失敗 {
        move 結果: まだ | 一覧 | 無し | 失敗 to 読み込み中
        call サーバー.商品を検索する() {
          when result 見つかった { move 結果: 読み込み中 to 一覧 }
          when result 見つからなかった { move 結果: 読み込み中 to 無し }
          when fail 通信できない { move 結果: 読み込み中 to 失敗 }
          when fail 応答が無い { move 結果: 読み込み中 to 失敗 }
          when fail ログインが切れた { move 結果: 読み込み中 to 失敗 }
        }
      }
    }
  }
}
group 絞り込み {
  describe "絞り込み"
  usecase 絞り込んで検索する by 購入者 {
    from アプリ.絞り込み.絞り込んで検索する {
      case 結果 is まだ | 一覧 | 無し | 失敗 {
        case サーバー.商品を検索する is 見つかった { scenario 絞り込んで見つかる }
        case サーバー.商品を検索する is 見つからなかった { scenario 絞り込んで見つからない }
        case サーバー.商品を検索する is 通信できない | 応答が無い | ログインが切れた { scenario 絞り込んで検索できない }
      }
    }
  }
}
`,
	"form": `system アプリ as 端末の中 {
  screen 問い合わせ {
    describe "問い合わせの画面"
    on 戻る by 購入者 { go back }
    state 名前: 空 { show "名前の欄が空" } | 入力済み { show "名前が入っている" }
    state 電話: 空 { show "電話の欄が空" } | 入力済み { show "電話が入っている" }
    state 本文: 空 { show "本文の欄が空" } | 入力済み { show "本文が入っている" }
    state 送信: まだ { show "送るボタンが表示される" } | 送信中 { leave to まだ; show "送っていると表示される" } | 送った { show "送ったと表示される" }
    on 名前を入れる by 購入者 { when 名前 is 空 { move 名前: 空 to 入力済み } when 名前 is 入力済み { ignore } }
    on 電話を入れる by 購入者 { when 電話 is 空 { move 電話: 空 to 入力済み } when 電話 is 入力済み { ignore } }
    on 本文を入れる by 購入者 { when 本文 is 空 { move 本文: 空 to 入力済み } when 本文 is 入力済み { ignore } }
    on 送るを押す by 購入者 {
      when 送信 is 送信中 | 送った { ignore }
      when 送信 is まだ {
        when 名前 is 空 { show "入力していない欄があると表示される" }
        when 名前 is 入力済み {
          when 電話 is 空 { show "入力していない欄があると表示される" }
          when 電話 is 入力済み {
            when 本文 is 空 { show "入力していない欄があると表示される" }
            when 本文 is 入力済み {
              move 送信: まだ to 送信中
              call サーバー.商品を検索する() {
                when result 見つかった { move 送信: 送信中 to 送った }
                when result 見つからなかった { move 送信: 送信中 to 送った }
                when fail 通信できない { move 送信: 送信中 to まだ }
                when fail 応答が無い { move 送信: 送信中 to まだ }
                when fail ログインが切れた { move 送信: 送信中 to まだ }
              }
            }
          }
        }
      }
    }
  }
}
group 問い合わせ {
  describe "問い合わせ"
  usecase 問い合わせを送る by 購入者 {
    from アプリ.問い合わせ.送るを押す {
      case 送信 is まだ {
        case 名前 is 入力済み {
          case 電話 is 入力済み {
            case 本文 is 入力済み {
              case サーバー.商品を検索する is 見つかった | 見つからなかった { scenario 問い合わせを送る }
              case サーバー.商品を検索する is 通信できない | 応答が無い | ログインが切れた { scenario 問い合わせを送れない }
            }
            case 本文 is 空 { scenario 本文を入れずに送ろうとする }
          }
          case 電話 is 空 { scenario 電話を入れずに送ろうとする }
        }
        case 名前 is 空 { scenario 名前を入れずに送ろうとする }
      }
      case 送信 is 送信中 | 送った { scenario 送っている間や送ったあとに押しても何も起きない }
    }
  }
}
`,
	"history": `system アプリ as 端末の中 {
  screen 履歴 {
    describe "履歴の画面"
    state タブ: 見た { screen 見た履歴 } | 買った { screen 買った履歴 } | 検索した { screen 検索した履歴 }
    on 見たのタブを押す by 購入者 { go 見た履歴 }
    on 買ったのタブを押す by 購入者 { go 買った履歴 }
    on 検索したのタブを押す by 購入者 { go 検索した履歴 }
    on 履歴を閉じる by 購入者 { go back }
  }
  screen 見た履歴 {
    describe "見た商品のタブ"
    state 見た並び: 新しい順 { show "見た履歴が新しい順" } | 古い順 { show "見た履歴が古い順" }
    state 見た表示: 一覧 { show "見た履歴が一覧で表示される" } | 格子 { show "見た履歴が格子で表示される" }
    on 見た並びを変える by 購入者 { when 見た並び is 新しい順 { move 見た並び: 新しい順 to 古い順 } when 見た並び is 古い順 { move 見た並び: 古い順 to 新しい順 } }
    on 見た表示を変える by 購入者 { when 見た表示 is 一覧 { move 見た表示: 一覧 to 格子 } when 見た表示 is 格子 { move 見た表示: 格子 to 一覧 } }
  }
  screen 買った履歴 {
    describe "買った商品のタブ"
    state 買った並び: 新しい順 { show "買った履歴が新しい順" } | 古い順 { show "買った履歴が古い順" }
    state 買った表示: 一覧 { show "買った履歴が一覧で表示される" } | 格子 { show "買った履歴が格子で表示される" }
    on 買った並びを変える by 購入者 { when 買った並び is 新しい順 { move 買った並び: 新しい順 to 古い順 } when 買った並び is 古い順 { move 買った並び: 古い順 to 新しい順 } }
    on 買った表示を変える by 購入者 { when 買った表示 is 一覧 { move 買った表示: 一覧 to 格子 } when 買った表示 is 格子 { move 買った表示: 格子 to 一覧 } }
  }
  screen 検索した履歴 {
    describe "検索した言葉のタブ"
    state 検索した並び: 新しい順 { show "検索した言葉が新しい順" } | 古い順 { show "検索した言葉が古い順" }
    on 検索した並びを変える by 購入者 { when 検索した並び is 新しい順 { move 検索した並び: 新しい順 to 古い順 } when 検索した並び is 古い順 { move 検索した並び: 古い順 to 新しい順 } }
  }
}
group 履歴 {
  describe "履歴"
  usecase 履歴を閉じる by 購入者 {
    from アプリ.履歴.履歴を閉じる
    scenario 履歴を閉じてマイページへ戻る
  }
}
`,
}
