package model

import (
	"strings"
	"testing"
)

// 値の中のstateだけを動かすmoveで、入った値にshowが無ければ、同じ親の値の中の、ほかのstateのいまの値のshowが、
// 期待結果に出る（2026-12-28）。
const siblingApp = `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state 表示: 一覧 {
      describe "一覧"
      state 有無: あり { describe "ある"; show "一覧が表示される"; state 続き: 続きあり { describe "続きがある"; show "続きの表示がある" } | 続きなし { describe "続きが無い"; show "続きの表示は無い" } }
                | なし { describe "無い"; show "空と表示される" }
      state 更新状態: 更新なし { describe "変えていない" }
                    | 更新中 { describe "変えている"; show "更新中と表示される"; transient }
    }
    on 消す by 利用者 {
      when 更新状態 is 更新中 { ignore }
      when 更新状態 is 更新なし {
        when 有無 is なし { ignore }
        when 有無 is あり {
          when 続き is 続きなし { ignore }
          when 続き is 続きあり {
            move 更新状態: 更新なし to 更新中
            call 倉庫.数える() {
              when result 数えた { move 更新状態: 更新中 to 更新なし }
              when fail 届かない { move 更新状態: 更新中 to 更新なし }
              when fail 成否不明 { move 更新状態: 更新中 to 更新なし }
            }
          }
        }
      }
    }
    on 押す by 利用者 {
      when 更新状態 is 更新中 { ignore }
      when 更新状態 is 更新なし {
        move 更新状態: 更新なし to 更新中
        call 倉庫.数える() {
          when result 数えた { move 更新状態: 更新中 to 更新なし }
          when fail 届かない { move 更新状態: 更新中 to 更新なし }
          when fail 成否不明 { move 更新状態: 更新中 to 更新なし }
        }
      }
    }
  }
}
`

func TestSiblingShow(t *testing.T) {
	m := buildSrc(t, world+siblingApp+`usecase U by 利用者 {
  from A.S.消す
  case 更新状態 is 更新なし {
    case 倉庫.数える is 数えた { scenario 消す }
  }
  case 更新状態 is 更新中 { untested "題材" }
}
usecase V by 利用者 {
  from A.S.押す
  case 更新状態 is 更新なし {
    case 倉庫.数える is 数えた { scenario 押す }
  }
  case 更新状態 is 更新中 { untested "題材" }
}
`)
	if err := m.SetScope([]string{"A"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	// 更新なし に戻ると、兄弟の 有無 の あり の show と、その中の 続き の 続きあり の show が見える
	if want := "1. 更新中と表示される<br>2. 一覧が表示される<br>3. 続きの表示がある"; !strings.Contains(doc, want) {
		t.Errorf("兄弟の値の show が期待結果に無い。want %q:\n%s", want, doc)
	}
	// 押す は、有無 と 続き を読まない。経路の検査は、兄弟のいまの値を知らない。
	// 手順の終わりの状態からトリガーを実行し直した結果で埋める
	if want := "| 2. 押す | 1. 更新中と表示される<br>2. 一覧が表示される<br>3. 続きの表示がある |"; !strings.Contains(doc, want) {
		t.Errorf("値の分からない兄弟の show が、手順の終わりの値で埋まらない。want %q:\n%s", want, doc)
	}
	// シーケンス図には、値の分からない兄弟の show を描かない
	seq := renderDoc(m, "sequences")
	if strings.Contains(seq, "siblings") {
		t.Errorf("シーケンス図に、経路の記録の印が出た:\n%s", seq)
	}
}

// 値の中に並べたstateの値には、showが無くても、警告しない。
func TestSiblingShowNoWarning(t *testing.T) {
	for _, d := range buildAll(t, world+siblingApp) {
		if strings.Contains(d.Msg, "has no show") {
			t.Errorf("警告が出た: %v", d)
		}
	}
	var msgs []string
	for _, d := range buildAll(t, world+`system B as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state 表示: 一覧 { describe "一覧"; state 更新状態: 更新なし { describe "変えていない" } | 更新中 { describe "変えている"; show "更新中と表示される" } }
    on 押す by 利用者 { when 更新状態 is 更新なし { move 更新状態: 更新なし to 更新中 } when 更新状態 is 更新中 { move 更新状態: 更新中 to 更新なし } }
  }
}
`) {
		msgs = append(msgs, d.Msg)
	}
	// 値の中のstateが1つなら、いままでどおり警告する
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `value "更新なし" of "更新状態" in screen "S" has no show`) {
		t.Errorf("兄弟の無い値に警告が無い:\n%s", all)
	}
}
