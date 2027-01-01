package model

import (
	"strings"
	"testing"
)

const app = `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: p | q | r
    process 送る() {
      call 倉庫.数える() {
        when result 数えた { move s: q to r }
        when fail 届かない { move s: q to p }
        when fail 成否不明 { move s: q to p }
      }
    }
    on 押す by 利用者 {
      when s is q | r { ignore }
      when s is p {
        move s: p to q
        call 送る()
        when s is r { ignore }
        when s is p | q { never "数えたあとはr" }
      }
    }
  }
}
`

func TestUsecase(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
		clean     bool
	}{
		{"全部の分岐先に名前がある", `usecase U { from A.S.押す
			case s is q { scenario 何もしない }
			case s is p {
				case 倉庫.数える is 数えた { scenario 数える }
				case 倉庫.数える is 届かない { scenario 届かない }
				case 倉庫.数える is 成否不明 { scenario 分からない }
			} }`, nil, true},
		{"分岐を聞かずに名前を付ける", `usecase U { from A.S.押す
			scenario 押す }`, nil, true},
		{"経路に現れない条件", `usecase U { from A.S.押す
			case 倉庫.引き当てる is 引き当てた { scenario x }
			scenario 押す }`, []string{`"倉庫.引き当てる" is not on this trigger's path`}, false},
		{"一致する経路の無いcase", `usecase U { from A.S.押す
			case s is q {
				case 倉庫.数える is 数えた { scenario 数える }
			}
			scenario ほか }`, []string{`no path matches this case. no path beyond the cases so far takes the branch where "倉庫.数える" is "数えた"`}, false},
		{"無い値のcase", `usecase U { from A.S.押す
			case 倉庫.数える is 知らない { scenario x }
			scenario ほか }`, []string{"no path matches this case"}, false},
		{"前の文のあとでは通れない分岐先", `usecase U { from A.S.押す
			case s is p {
				case 倉庫.数える is 数えた {
					case s is p { scenario 戻る }
					scenario 数える
				}
			}
			scenario ほか }`, []string{`no path matches this case. no path beyond the cases so far takes the branch where "s" is "p"`}, false},
		{"scenarioに到達せずに終わる", `usecase U { from A.S.押す
			case s is q { scenario 何もしない }
			case s is p { } }`, []string{`usecase "U" has a path that ends without reaching a scenario. case so far: "s" is "p"`}, false},
		{"fromの無いusecase", `usecase U { scenario x }`, []string{"has no from"}, false},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, world+app+c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		for _, want := range c.want {
			if !strings.Contains(all, want) {
				t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, want, all)
			}
		}
		if c.clean && all != "" {
			t.Errorf("%s: 報告がある:\n%s", c.name, all)
		}
	}
}

// andでつないだwhenは、stateごとにcaseに書ける。orでつないだwhenは分けられないので、書き直し方を言う。
func TestUsecaseJoinedWhen(t *testing.T) {
	const srv = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 { external "この題材の操作では作らない"
    state 甲: いいえ { describe "甲でない" } | はい { describe "甲である" }
    state 乙: 内 { describe "乙が内" } | 外 { describe "乙が外" }
  }
  entry 甲にする command by 呼ぶ側 {
    given 物: 物 "対象"
    move 物.甲: いいえ | はい to はい
    result した
  }
  entry 乙にする command by 呼ぶ側 {
    given 物: 物 "対象"
    move 物.乙: 内 | 外 to 外
    result した
  }
`
	const and = srv + `  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.甲 is いいえ { fail 甲でない }
    when 物.乙 is 外 and 物.甲 is はい { fail 乙が外 }
    when 物.甲 is はい and 物.乙 is 内 { result できた }
  }
}
`
	const or = srv + `  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.甲 is いいえ or 物.乙 is 外 { fail だめ }
    when 物.甲 is はい and 物.乙 is 内 { result できた }
  }
}
`
	cases := []struct {
		name, src string
		want      []string
	}{
		{"andの片方のstate", and + `usecase U { from サーバー.試す
			case 物.甲 is はい { scenario できる }
			case 物.甲 is いいえ { scenario できない } }`, nil},
		{"andの両方のstateを入れ子に。書いた順と逆", and + `usecase U { from サーバー.試す
			case 物.甲 is はい {
				case 物.乙 is 内 { scenario できる }
				case 物.乙 is 外 { scenario 外 }
			}
			case 物.甲 is いいえ { scenario できない } }`, nil},
		{"andの中の、値を2つ書いた条件を、値ごとにcaseに", `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 { external "この題材の操作では作らない"
    state 甲: いいえ { describe "甲でない" } | はい { describe "甲である" }
    state 丙: 一 { describe "丙が一" } | 二 { describe "丙が二" } | 三 { describe "丙が三" }
  }
  entry 甲にする command by 呼ぶ側 {
    given 物: 物 "対象"
    move 物.甲: いいえ | はい to はい
    result した
  }
  entry 丙にする command by 呼ぶ側 {
    given 物: 物 "対象"
    move 物.丙: 一 | 二 | 三 to 三
    result した
  }
  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.甲 is いいえ { fail 甲でない }
    when 物.甲 is はい and 物.丙 is 一 | 二 { result できた }
    when 物.甲 is はい and 物.丙 is 三 { fail 三だった }
  }
}
usecase U { from サーバー.試す
			case 物.甲 is はい {
				case 物.丙 is 一 { scenario 一 }
				case 物.丙 is 二 { scenario 二 }
				case 物.丙 is 三 { scenario 三 }
			}
			case 物.甲 is いいえ { scenario できない } }`, nil},
		{"orの中にもあるstate", or + `usecase U { from サーバー.試す
			case 物.甲 is いいえ { scenario できない }
			case 物.甲 is はい { scenario できる } }`, []string{`no path beyond the cases so far takes the branch where "物.甲" is "いいえ". it is also checked in a when joined with or, which a case cannot split`}},
		{"orの中にだけあるstate", srv + `  entry 試す command by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.甲 is いいえ or 物.乙 is 外 { fail だめ }
    when 物.甲 is はい or 物.乙 is 内 { result できた }
  }
}
usecase U { from サーバー.試す
			case 物.乙 is 外 { scenario できない }
			scenario ほか }`, []string{`"物.乙" is checked on this trigger's path only in a when joined with or, which a case cannot split`}},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		for _, want := range c.want {
			if !strings.Contains(all, want) {
				t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, want, all)
			}
		}
		if len(c.want) == 0 && all != "" {
			t.Errorf("%s: 報告がある:\n%s", c.name, all)
		}
	}
}

// 画面と同じ名前のgivenの条件を、caseに書ける。名前の解決で、fromのトリガーから見えるgivenを先に引く。
// 前は、名前の最初の部分が画面の名前なので、別の画面から戻る経路のcaseと読み、「画面に、そのstateが無い」のエラーになった。
func TestUsecaseGivenNamedLikeScreen(t *testing.T) {
	src := `actor 人
shape 端末の中 { }
system アプリ as 端末の中 { leave { untested "題材" }
  entity 下書き exit keep { external "この題材の操作では作らない"; state 状態: 空 { describe "空の下書き" } | 書いた { describe "書いた下書き" } }
  on 起動する by 人 { go replace 下書き }
  screen 下書き {
    state 表示: 編集中 { show "編集中" } | 保存した { show "保存した" }
    given 下書き: 下書き "開いている下書き"
    on 保存する by 人 {
      when 表示 is 保存した { ignore }
      when 表示 is 編集中 {
        when 下書き.状態 is 空 { show "空なので保存しない" }
        when 下書き.状態 is 書いた { move 表示: 編集中 to 保存した }
      }
    }
  }
}
usecase 保存する {
  from アプリ.下書き.保存する {
    case 表示 is 編集中 {
      case 下書き.状態 is 書いた { scenario 保存する }
      case 下書き.状態 is 空 { scenario 空なら保存しない }
    }
    case 表示 is 保存した { scenario 何もしない }
  }
}
`
	var msgs []string
	for _, d := range build(t, src) {
		if !d.Note {
			msgs = append(msgs, d.Error())
		}
	}
	if all := strings.Join(msgs, "\n"); all != "" {
		t.Errorf("エラーがある:\n%s", all)
	}
}
