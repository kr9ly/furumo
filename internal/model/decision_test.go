package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 題材の decision「空きを確かめる」の、テスト条件。decision は、テスト条件があってはじめて正しい furumospec になる。
const decisionValues = `item 空き部屋の数: int 0.. of environment { describe "空いている部屋の数"; example 1 }
values 空き {
  サーバー.空きを確かめる is 空いている when 空き部屋の数 >= 1
  サーバー.空きを確かめる is 満室 when 空き部屋の数 is 0
}
`

// decisionの宣言と、呼び出しの名前の解決、受けていない結果の検査。
func TestDecisionResolve(t *testing.T) {
	const head = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 予約 { external "この題材の操作では作らない"; state 状況: 仮 | 確定 }
  decision 空きを確かめる() {
    describe "部屋数と予約数から、空きがあるかを確かめる"
    result 空いている
    fail 満室
  }
`
	entry := func(call string) string {
		return head + `  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
` + call + `
    }
  }
}
`
	}
	cases := []struct {
		name, src string
		want      []string
	}{
		{"全部の結果を受ける", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }`) + decisionValues, nil},
		{"受けていない結果", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
      }`), []string{`call 空きを確かめる() does not handle the fail "満室"`}},
		{"無い結果を受ける", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
        when fail 休館 { fail 休館 }
      }`), []string{`call 空きを確かめる() handles "休館". the callee does not return this`}},
		{"引数", entry(`      call 空きを確かめる(予約) {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }`), []string{`decision "空きを確かめる" takes 0 argument(s). 1 given`}},
		{"when cancel", entry(`      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
        when cancel { }
      }`), []string{`a call of decision "空きを確かめる" cannot be cancelled`}},
		{"policy", head + `  policy 満室なら { when fail 満室 { fail 満室 } }
  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
      call 空きを確かめる() {
        policy 満室なら
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
      }
    }
  }
}
`, []string{`a call of decision "空きを確かめる" cannot use a policy`}},
		{"同じ名前のprocess", head + `  process 空きを確かめる() { result 空いている }
}
`, []string{`process or decision`}},
		{"結果が1つ", `shape 中 { }
system サーバー as 中 {
  decision 決める() { result はい }
}
`, []string{`decision "決める" lists 1 outcome(s). a decision lists two or more results and fails that it chooses between`}},
		{"同じ結果を2つ", `shape 中 { }
system サーバー as 中 {
  decision 決める() {
    result はい
    result はい
    fail いいえ
  }
}
`, []string{`decision "決める" lists "はい" twice`}},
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

// decisionの呼び出しは、宣言した結果の全部に分かれる。usecaseは「system.名前」で結果を書く。
func TestDecisionBranches(t *testing.T) {
	const srv = `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 予約 { external "この題材の操作では作らない"; state 状況: 仮 { describe "仮の予約" } | 確定 { describe "確定した予約" } }
  decision 空きを確かめる() {
    result 空いている
    fail 満室
  }
  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
      }
    }
  }
}
`
	cases := []struct {
		name, src string
		want      []string
	}{
		{"結果ごとのcase", srv + decisionValues + `usecase U { from サーバー.確定する
			case 予約.状況 is 仮 {
				case サーバー.空きを確かめる is 空いている { scenario 確定する }
				case サーバー.空きを確かめる is 満室 { scenario 満室 }
			}
			case 予約.状況 is 確定 { scenario 確定済み } }`, nil},
		{"名前1つのcase", srv + `usecase U { from サーバー.確定する
			case 空きを確かめる is 空いている { scenario 確定する }
			scenario ほか }`, []string{`"空きを確かめる" is a decision. a case names its result with the system's name, as in "case サーバー.空きを確かめる is …"`}},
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
	// グラフ: 空いているの結果のあとのmoveで、確定に到達する。待つ呼び出しではないので、待っているノードは無い。
	for _, d := range buildAll(t, srv) {
		if strings.Contains(d.Msg, "become \"確定\"") || strings.Contains(d.Msg, "waiting for the call") {
			t.Errorf("グラフがdecisionの結果に分かれない: %s", d.Error())
		}
	}
}

// 画面の操作から、同じsystemのdecisionを呼べる。
func TestDecisionFromScreen(t *testing.T) {
	src := `shape 端末の中 { }
actor 利用者
system アプリ as 端末の中 { leave { untested "テストの題材" }
  decision 入力を確かめる() {
    result 正しい
    fail 足りない
  }
  on 起動 by 利用者 { go replace 入力 }
  screen 入力 {
    state 表示: 入力中 | 送った | 足りない
    on 送る by 利用者 {
      when 表示 is 送った | 足りない { ignore }
      when 表示 is 入力中 {
        call 入力を確かめる() {
          when result 正しい { move 表示: 入力中 to 送った }
          when fail 足りない { move 表示: 入力中 to 足りない }
        }
      }
    }
  }
}
usecase U { from アプリ.入力.送る
  case 表示 is 入力中 {
    case アプリ.入力を確かめる is 正しい { scenario 送る }
    case アプリ.入力を確かめる is 足りない { scenario 足りない }
  }
  case 表示 is 送った | 足りない { scenario 何もしない } }
item 入力した文字の数: int 0.. by 利用者 { untested under "画面は負の数を作らない"; example 3 }
values 入力 {
  アプリ.入力を確かめる is 正しい when 入力した文字の数 >= 1
  アプリ.入力を確かめる is 足りない when 入力した文字の数 is 0
}
`
	// 結果だけが違う2つのテストケースは、テスト条件の文（入力した文字の数）で見分けられる
	var msgs []string
	for _, d := range build(t, src) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); all != "" {
		t.Errorf("報告がある:\n%s", all)
	}
}

// decisionは、マーカーを置く単位になる。内容は、選ぶ結果の一覧。describeを書き換えても、ハッシュは変わらない。
// 結果を足すと、decisionと、それを呼ぶentryのハッシュが変わる（呼び出し先が返すものの一覧が変わる）。
func TestDecisionDrift(t *testing.T) {
	src := `shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 予約 { external "この題材の操作では作らない"; state 状況: 仮 | 確定 }
  decision 空きを確かめる() {
    describe "部屋数と予約数から、空きがあるかを確かめる"
    result 空いている
    fail 満室
  }
  entry 確定する command by 呼ぶ側 {
    given 予約: 予約 "確定する予約"
    when 予約.状況 is 確定 { fail 確定済み }
    when 予約.状況 is 仮 {
      call 空きを確かめる() {
        when result 空いている { move 予約.状況: 仮 to 確定; result 確定した }
        when fail 満室 { fail 満室 }
CANCEL
      }
    }
  }
}
`
	hashes := func(edit func(string) string) map[string]string {
		s := strings.Replace(src, "CANCEL\n", "", 1)
		if edit != nil {
			s = edit(s)
		}
		f, errs := syntax.Parse("a.furumospec", s)
		if len(errs) > 0 {
			t.Fatal(errs[0])
		}
		out := map[string]string{}
		for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
			out[it.Name] = it.Hash
		}
		return out
	}
	base := hashes(nil)
	if len(base["サーバー.空きを確かめる"]) != 6 {
		t.Fatalf("decisionが項目にならない: %v", base)
	}
	desc := hashes(func(s string) string { return strings.Replace(s, "部屋数と予約数から", "予約数から", 1) })
	if desc["サーバー.空きを確かめる"] != base["サーバー.空きを確かめる"] {
		t.Errorf("describeを書き換えたら、decisionのハッシュが変わった")
	}
	added := hashes(func(s string) string {
		s = strings.Replace(s, "    fail 満室\n  }", "    fail 満室\n    fail 休館日\n  }", 1)
		return strings.Replace(s, "        when fail 満室 { fail 満室 }\n", "        when fail 満室 { fail 満室 }\n        when fail 休館日 { fail 休館日 }\n", 1)
	})
	for _, name := range []string{"サーバー.空きを確かめる", "サーバー.確定する"} {
		if added[name] == base[name] {
			t.Errorf("結果を足しても、%s のハッシュが変わらない", name)
		}
	}
}
