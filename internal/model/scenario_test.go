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
			scenario ほか }`, []string{`no path matches this case. no branch beyond the cases so far has "倉庫.数える" become "数えた"`}, false},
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
			scenario ほか }`, []string{`no path matches this case. no branch beyond the cases so far has "s" become "p"`}, false},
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
