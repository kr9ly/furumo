package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 画面の重なりとキャンセルの題材。%LEAVEにsystemの宣言、%LEAVETOに「読み込み中」の leave to、%CANCELに when cancel、%STOPに「やめる」で書く文、%GOに「次へ」の遷移を入れる。
const stack = `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 読む query { result 読めた } }
system A as 端末の中 {
  %LEAVE
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 表示: まだ { show "まだ" } | 読み込み中 { show "読み込み中"; %LEAVETO } | 済み { show "済み" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to まだ }
        %CANCEL
      }
    }
    on やめる by 利用者 { %STOP }
    on 次へ by 利用者 { %GO }
  }
  screen 詳細 {
    show "詳細"
    on 戻る by 利用者 { go back }
  }
}
`

func stackSrc(leave, cancel, stop, goStmt string) string {
	return stackSrcTo(leave, "", cancel, stop, goStmt)
}

func stackSrcTo(leave, leaveTo, cancel, stop, goStmt string) string {
	r := strings.NewReplacer("%LEAVETO", leaveTo, "%LEAVE", leave, "%CANCEL", cancel, "%STOP", stop, "%GO", goStmt)
	return r.Replace(stack)
}

func TestCancelChecks(t *testing.T) {
	const untested = `leave { untested "離れたときの読み込みは決めない" }`
	cases := []struct {
		name string
		src  string
		want string // 空なら、報告が無いこと
	}{
		{"go 画面 だけはエラー", stackSrc(untested, "", "ignore", "go 詳細"),
			`go to screen "詳細" must say push, replace, or reset. write "go push 詳細" to keep this screen for go back, "go replace 詳細" to close it, or "go reset 詳細" to close every screen`},
		{"待っている値のまま go push で離れられるのに leave to が無い", stackSrc("", "", "ignore", "go push 詳細"),
			`"表示" may be "読み込み中" when go push at a.furumospec:19 leaves the screen, while a call is waiting. leaving the screen stops the call, so write "leave to <value>" in "読み込み中" to say what "表示" becomes`},
		{"leave to がある", stackSrcTo("", "leave to まだ", "", "ignore", "go push 詳細"), ""},
		{"leave { untested } なら書き落としを報告しない", stackSrc(untested, "", "ignore", "go push 詳細"), ""},
		{"待っている値では離れられない", stackSrc("", "", "ignore", `when 表示 is 済み { go push 詳細 }
			when 表示 is まだ | 読み込み中 { ignore }`), ""},
		{"離れられない値の leave to", stackSrcTo("", "leave to まだ", "", "ignore", `when 表示 is 済み { go push 詳細 }
			when 表示 is まだ | 読み込み中 { ignore }`), `leave to in "読み込み中" is never used. the screen is not left with go push while "表示" is "読み込み中"`},
		{"離脱で止まる呼び出しには when cancel を求めない", stackSrcTo("", "leave to まだ", "", "ignore", "go push 詳細"), ""},
		{"離脱だけで止まる呼び出しの when cancel は使われない", stackSrcTo("", "leave to まだ", "when cancel { }", "ignore", "go push 詳細"),
			`when cancel of call サーバー.読む() is never reached`},
		{"戻る先の値に leave to", stackSrcTo("", "leave to 済み", "", "ignore", "go push 詳細"), ""},
		{"無い値への leave to", stackSrcTo("", "leave to 無い", "", "ignore", "go push 詳細"),
			`state "表示" has no value "無い". leave to names a value of the same state`},
		{"go replace で離れるなら求めない", stackSrc("", "", "ignore", "go replace 詳細"), ""},
		{"cancel の文は、宣言に関わらず求める", stackSrc(untested, "", "cancel 読み込む", "go replace 詳細"),
			`call サーバー.読む() does not handle cancel, which happens when "やめる" cancels it`},
		{"cancel all も求める", stackSrc(untested, "", "cancel all", "go replace 詳細"),
			`does not handle cancel, which happens when "やめる" cancels it`},
		{"待っているあいだには通らない cancel の文", stackSrc(untested, "", `when 表示 is まだ | 済み { cancel 読み込む }
			when 表示 is 読み込み中 { ignore }`, "go replace 詳細"), ""},
		{"待っているあいだには通らない cancel の文の when cancel", stackSrc(untested, "when cancel { }", `when 表示 is まだ | 済み { cancel 読み込む }
			when 表示 is 読み込み中 { ignore }`, "go replace 詳細"), `when cancel of call サーバー.読む() is never reached`},
		{"キャンセルされない呼び出しの when cancel", stackSrc(untested, "when cancel { }", "ignore", "go replace 詳細"),
			`when cancel of call サーバー.読む() is never reached`},
		{"when cancel の中の show は書ける", stackSrc(untested, `when cancel { show "やめた" }`, "cancel 読み込む", "go replace 詳細"), ""},
		{"when cancel の中の ignore", stackSrc(untested, `when cancel { ignore }`, "cancel 読み込む", "go replace 詳細"),
			`ignore cannot be written in when cancel. write only move, show, when, and never`},
		{"when cancel の中の go", stackSrc(untested, `when cancel { go replace 詳細 }`, "cancel 読み込む", "go replace 詳細"),
			`go cannot be written in when cancel`},
		{"when cancel の中の when 条件は書ける", stackSrc(untested, `when cancel { when 表示 is 読み込み中 | まだ | 済み { move 表示: 読み込み中 | まだ | 済み to まだ } }`, "cancel 読み込む", "go replace 詳細"), ""},
		{"when cancel を2つ", stackSrc(untested, "when cancel { }\nwhen cancel { }", "cancel 読み込む", "go replace 詳細"),
			`when cancel is written twice`},
		{"戻る先の無い go back", stackSrc(untested, "", "ignore", "go replace 詳細"),
			`go back in screen "詳細" has no screen to return to. the screen is only reached by go replace or go reset from "起動する"`},
		{"push で入れば戻れる", stackSrc(untested, "", "ignore", "go push 詳細"), ""},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, c.src) {
			if c.want != "" || !strings.Contains(d.Msg, "has no screen to return to") {
				msgs = append(msgs, d.Error())
			}
		}
		all := strings.Join(msgs, "\n")
		switch {
		case c.want == "" && strings.Contains(c.name, "戻れる") && strings.Contains(all, "no screen to return to"):
			t.Errorf("%s: 戻る先が無いと報告された:\n%s", c.name, all)
		case c.want == "" && len(msgs) > 0:
			t.Errorf("%s: 報告がある:\n%s", c.name, all)
		case c.want != "" && !strings.Contains(all, c.want):
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

func TestCancelPlaces(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"入れ子の画面への go push", `actor 利用者
shape 中 { }
system A as 中 {
  on 起動する by 利用者 { go replace 親 }
  screen 親 {
    state タブ: 一 { screen 一の画面 { show "一"; on 二へ by 利用者 { go push 二の画面 } } }
              | 二 { screen 二の画面 { show "二" } }
  }
}`, `"二の画面" is a screen nested in the current screen. write "go 二の画面" without push, replace, or reset`},
		{"entry の中の when cancel", `actor 利用者
shape 遠い { fail 届かない not applied }
system B as 遠い { operation 読む query { result 読めた } }
system A as 遠い {
  entry 受ける query by 利用者 {
    call B.読む() { when result 読めた { } ; when fail 届かない { fail 届かない } ; when cancel { } }
    result 受けた
  }
}`, `when cancel cannot be written in an entry or a process directly under a system`},
		{"process の呼び出しの when cancel", `actor 利用者
shape 中 { }
system A as 中 {
  on 起動する by 利用者 { go replace 画面 }
  screen 画面 {
    show "画面"
    process 何か() { }
    on 押す by 利用者 { call 何か() { when cancel { } } }
  }
}`, `when cancel can only be written in a call to another system`},
		{"leave を2つ", `actor 利用者
shape 中 { }
system A as 中 {
  leave { untested "x" }
  on 起動する by 利用者 { go replace 画面 }
  screen 画面 { show "画面" }
}
system A as 中 { leave { untested "x" } }`, `leave is written twice in system "A"`},
		{"画面の無い system の leave", `actor 利用者
shape 中 { }
system A as 中 { leave { untested "x" } }`, `system "A" has no screen. leave can only be written in a system with screens`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range buildAll(t, c.src) {
			msgs = append(msgs, d.Error())
		}
		if all := strings.Join(msgs, "\n"); !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

// cancel の文でキャンセルした呼び出しの when cancel は、キャンセルしたトリガーが終わったあとの組み合わせから読む。
func TestGraphCancelRunsWhenCancel(t *testing.T) {
	// やめるが「待ち」から「取り消し」へ移したあとに読むので、遷移元が合わない。
	var msgs []string
	for _, d := range build(t, cancelled(waiting, "move s: 待ち to 初め")) {
		msgs = append(msgs, d.Error())
	}
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, `"s" may be "取り消し" at this point, which is not written as a source value`) {
		t.Errorf("when cancel の遷移元が合わないことが報告されない。報告:\n%s", all)
	}
	// 取り消しから戻すなら、報告は無い。
	for _, d := range build(t, cancelled(waiting, "move s: 取り消し to 初め")) {
		t.Errorf("報告がある: %v", d)
	}
}

// go push で離れるときの値を、leave to の先の値にして、戻ったときの値にする。
// 戻ると「まだ」なので、読み込みがもう1度起きる。読み込み中のまま戻る組み合わせは無いので、割り込みの報告も無い。
func TestGraphBackAfterLeave(t *testing.T) {
	src := stackSrcTo("", "leave to まだ", "", "ignore", "go push 詳細")
	for _, d := range build(t, src) {
		t.Errorf("報告がある: %v", d)
	}
}

// cancel トリガー名 は、cancel を書いた画面（と親の画面、中の画面）のトリガーを先に探す。
// 同じ名前のトリガーが、別の画面にあっても、それは止めない。前は、名前だけで照合して、別の画面のトリガーまで止めていた。
func TestCancelResolvesOwnScreen(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 読む query { result 読めた } }
system A as 端末の中 {
  leave { untested "決めない" }
  on 起動する by 利用者 { go replace 探す }
  screen 探す {
    state 続き: 無い { show "無い" } | 読み込み中 { show "読み込み中" }
    on 下までスクロールする by 利用者 {
      when 続き is 無い {
        move 続き: 無い to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 続き: 読み込み中 to 無い }
          when fail 届かない { move 続き: 読み込み中 to 無い }
          %CANCEL
        }
      }
      when 続き is 読み込み中 { ignore }
    }
    on 検索する by 利用者 { cancel 下までスクロールする }
    on お気に入りへ by 利用者 { go replace お気に入り }
  }
  screen お気に入り {
    state 続き: 無い { show "無い" } | 読み込み中 { show "読み込み中" }
    on 下までスクロールする by 利用者 {
      when 続き is 無い {
        move 続き: 無い to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 続き: 読み込み中 to 無い }
          when fail 届かない { move 続き: 読み込み中 to 無い }
        }
      }
      when 続き is 読み込み中 { ignore }
    }
    on 戻る by 利用者 { go replace 探す }
  }
}
`
	msgs := func(src string) string {
		var out []string
		for _, d := range build(t, src) {
			out = append(out, d.Error())
		}
		return strings.Join(out, "\n")
	}
	// 探すの画面の呼び出しには when cancel が要り、お気に入りの画面の呼び出しには要らない。
	got := msgs(strings.Replace(src, "%CANCEL", `when cancel { move 続き: 読み込み中 to 無い }`, 1))
	if strings.Contains(got, "when cancel") || strings.Contains(got, "cancel") {
		t.Errorf("お気に入りの画面の呼び出しにも when cancel を求めている:\n%s", got)
	}
	got = msgs(strings.Replace(src, "%CANCEL", "", 1))
	if n := strings.Count(got, "when cancel"); n != 1 || !strings.Contains(got, "a.furumospec:13") {
		t.Errorf("探すの画面の呼び出しだけに when cancel を求めるはず:\n%s", got)
	}
	// キャンセルされうる理由（cancel の文）が付くのは、探すの画面の呼び出しだけ。
	f, errs := syntax.Parse("a.furumospec", strings.Replace(src, "%CANCEL", "", 1))
	if len(errs) > 0 {
		t.Fatal(errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	for c, causes := range m.cancels {
		if _, line := c.Pos(); (line == 13) != (len(causes) > 0) {
			t.Errorf("a.furumospec:%d の呼び出しの、キャンセルされうる理由: %v", line, causes)
		}
	}
	// どの画面にあるかで決められないときは、エラーにする。systemの直下のトリガーから、2つの画面のトリガーを止める。
	amb := strings.Replace(src, "%CANCEL", "", 1)
	amb = strings.Replace(amb, `on 起動する by 利用者 { go replace 探す }`, `on 起動する by 利用者 { go replace 探す }
  on 通知を開く by 利用者 { cancel 下までスクロールする }`, 1)
	if got := msgs(amb); !strings.Contains(got, `trigger "下までスクロールする" exists in more than one screen: お気に入り, 探す`) {
		t.Errorf("決められない cancel がエラーにならない:\n%s", got)
	}
}

// 外側の値に leave to があれば、離れると外側の値が変わり、中のstateは無くなる。中の値には leave to を求めない。
// 中の値に書いた leave to は、使われないことを指摘する。
func TestLeaveToInsideOuterLeaveTo(t *testing.T) {
	src := `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 読む query { result 読めた } }
system A as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 表示: まだ { show "まだ" }
              | 済み { leave to まだ; show "済み"
                       state 続き: 有る { show "有る" } | 読み込み中 { show "読み込み中"; %INNER } | 最後 { show "最後" } }
    do 読み込む while 表示 is まだ { move 表示: まだ to 済み }
    on 下まで by 利用者 {
      when 表示 is 済み and 続き is 有る {
        move 続き: 有る to 読み込み中
        call サーバー.読む() {
          when result 読めた { move 続き: 読み込み中 to 最後 }
          when fail 届かない { move 続き: 読み込み中 to 有る }
        }
      }
      when 表示 is まだ or 続き is 読み込み中 | 最後 { ignore }
    }
    on 次へ by 利用者 { go push 詳細 }
  }
  screen 詳細 { show "詳細"; on 戻る by 利用者 { go back } }
}
`
	msgs := func(inner string) string {
		var out []string
		for _, d := range build(t, strings.Replace(src, "%INNER", inner, 1)) {
			out = append(out, d.Msg)
		}
		return strings.Join(out, "\n")
	}
	if got := msgs(""); strings.Contains(got, "leave to") {
		t.Errorf("外側の値に leave to があるのに、中の値に leave to を求めている:\n%s", got)
	}
	if got := msgs("leave to 有る"); !strings.Contains(got, `leave to in "読み込み中" is never used. "続き" is inside value "済み" of "表示", which has leave to まだ, so "続き" disappears when the screen is left`) {
		t.Errorf("使われない leave to を指摘しない:\n%s", got)
	}
}
