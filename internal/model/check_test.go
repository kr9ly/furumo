package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const world = `actor 利用者
shape 端末の中 { }
shape 遠い {
  fail 届かない not applied
  fail 成否不明 maybe applied
}
system 倉庫 as 遠い {
  entity 在庫 {
    state 状況: 無い | ある
    many 予約 { state 状況: 仮 | 確定 | 取り消し }
  }
  operation 引き当てる command(在庫: 在庫) {
    result 引き当てた { move 在庫.状況: ある to 無い }
    fail 在庫が無い
  }
  operation 数える query { result 数えた }
}
`

func TestCheckErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"受け取り漏れ", `system A as 端末の中 { on x by 利用者 {
			call 倉庫.数える() {
				when result 数えた { }
				when fail 届かない { }
			} } }`, `does not handle "成否不明", the fail of shape "遠い"`},
		{"operationのfailの受け取り漏れ", `system A as 端末の中 { entity E { state s: p } 
			on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			call 倉庫.引き当てる(在庫) {
				when result 引き当てた { }
				when fail 届かない { }
				when fail 成否不明 { }
			} } }`, `does not handle the fail "在庫が無い"`},
		{"返さないものの受け取り", `system A as 端末の中 { on x by 利用者 {
			call 倉庫.数える() {
				when result 数えた { }
				when fail 届かない { }
				when fail 成否不明 { }
				when fail 知らない失敗 { }
			} } }`, `handles "知らない失敗". the callee does not return this`},
		{"結果とfailの取り違え", `system A as 端末の中 { on x by 利用者 {
			call 倉庫.数える() {
				when fail 数えた { }
				when fail 届かない { }
				when fail 成否不明 { }
			} } }`, `handles "数えた" as fail. the callee returns it as result`},
		{"policyとの重複", `system A as 端末の中 {
			policy 通信 { when fail 届かない { } when fail 成否不明 { } }
			on x by 利用者 {
			call 倉庫.数える() {
				policy 通信
				when result 数えた { }
				when fail 届かない { }
			} } }`, `is handled both by policy "通信" and elsewhere`},
		{"policyの中の返さないfail", `system A as 端末の中 {
			policy 通信 { when fail 届かない { } when fail 成否不明 { } when fail 余分 { } }
			on x by 利用者 {
			call 倉庫.数える() {
				policy 通信
				when result 数えた { }
			} } }`, `uses policy "通信", which handles "余分"`},
		{"processの受け取り漏れ", `system A as 端末の中 {
			process 確かめる() { call 見る { when result 良い { result 通った }
				when result 悪い { fail 断られた } } }
			entry e query by 利用者 {
				call 確かめる() { when result 通った { } }
				result 済んだ } }`, `does not handle the fail "断られた"`},
		{"成功の名前", `system A as 端末の中 { on x by 利用者 {
			call 確かめる { when fail 駄目 { } } } }`, "has a when fail but no when result"},
		{"返さずに終わる経路", `system A as 端末の中 { entity E { state s: p | q }
			entry e query by 利用者 { given 対象: E "x"
				when 対象.s is p { result 済んだ }
				when 対象.s is q { }
			} }`, "has a path that ends without returning anything"},
		{"resultかfailの文で終わらないfail", `system A as 端末の中 { entry e query by 利用者 {
			call 確かめる { when result 良い { }
				when fail 駄目 { } }
			result 済んだ } }`, "the block of when fail 駄目 does not end with a result or fail statement"},
		{"screenの中のresultかfailの文", `system A as 端末の中 { on x by 利用者 { result 済んだ } }`, "does not write a result or fail statement"},
		{"screenで使う、resultかfailの文のあるpolicy", `system A as 端末の中 {
			policy 通信 { when fail 届かない { fail 使えない } when fail 成否不明 { fail 使えない } }
			on x by 利用者 { call 倉庫.数える() { policy 通信
				when result 数えた { } } } }`, `policy "通信" contains a result or fail statement`},
		{"resultかfailの文のあとの文", `system A as 端末の中 { entry e query by 利用者 {
			result 済んだ
			send 倉庫.数える()
		} }`, "no statement can follow a result or fail statement"},
		{"call selfのあとの文", `system A as 端末の中 { process f() {
			call self
			result 済んだ
		} }`, "no statement can follow call self"},
		{"neverと同じブロックの文", `system A as 端末の中 { screen S { state s: p | q
			on x by 利用者 { when s is p { ignore }
				when s is q { never "発生しない"
					ignore } } } }`, "only an annotation can share a block with never"},
		{"結果とfailに同じ名前", `system A as 端末の中 { entity E { state s: p | q }
			entry e query by 利用者 { given 対象: E "x"
				when 対象.s is p { result 同じ }
				when 対象.s is q { fail 同じ }
			} }`, `uses "同じ" as both a result and a fail`},
		{"網羅の抜け", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p { ignore } 
				when s is q { ignore } } } }`, `no when matches this combination: "s" is "r"`},
		{"重複", `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 { when s is p | q { ignore }
				when s is q | r { ignore } } } }`, `matches the same combination as the when at line 19: "s" is "q"`},
		{"2つのstateの網羅", `system A as 端末の中 { screen S { state s: p | q
			state u: a | b
			on x by 利用者 { when s is p and u is a { ignore }
				when s is q or u is b { ignore }
				when u is a and s is q { ignore } } } }`, `matches the same combination as the when at line 21: "s" is "q", and "u" is "a"`},
		{"子のstateの網羅", `system A as 遠い { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			when all 在庫.予約.状況 is 確定 { ignore }
			when any 在庫.予約.状況 is 仮 { ignore } } }`, `"在庫.予約.状況" has "取り消し"`},
		{"ほかのsystemのstateの変更", `system A as 端末の中 { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			move 在庫.状況: ある to 無い } }`, `it cannot be changed from system "A"`},
		{"shapeに無いfailの除外", `system B as 遠い { fail 無い失敗 { never "発生しない" } }`, "never can only exclude a fail declared in the shape"},
		{"whenの中のinvariant", `system B as 端末の中 { entity E { state s: p | q }
			entry x command by 利用者 { given e: E "x"
			when e.s is p { invariant e.s is p; move e.s: p to q; result r }
			when e.s is q { result r } } }`, "invariant cannot be written inside when, call, or tx"},
		{"processの中のinvariant", `system B as 端末の中 { entity E { state s: p | q }
			process y(e: E) { invariant e.s is p; result r } }`, "invariant cannot be written inside a process"},
		{"entryの中のgo", `system B as 端末の中 { leave { untested "テストの題材" }
			entry x query by 利用者 { go push 画面; result r }
			screen 画面 { show "x"; on 閉じる by 利用者 { go exit } } }`, "go cannot be written in an entry or a process directly under a system"},
		{"systemの直下のprocessの中のshow", `system B as 端末の中 {
			process y() { show "x"; result r } }`, "show cannot be written in an entry or a process directly under a system"},
		{"usecaseの中で重なるscenarioの名前", `system B as 端末の中 { screen S { state s: p | q
			on x by 利用者 { when s is p { ignore } when s is q { ignore } } } }
			usecase u by 利用者 { from B.S.x {
				case s is p { scenario 同じ }
				case s is q { scenario 同じ } } }`, `duplicate scenario "同じ" in this usecase. the other one is at a.furumospec:`},
		{"callの外のpolicy", `system B as 端末の中 {
			policy 通信 { when fail 届かない { fail f } when fail 成否不明 { fail f } }
			entry x query by 利用者 { policy 通信
			call 倉庫.数える() { policy 通信; when result 数えた { } }
			result r } }`, `policy "通信" is used outside a call`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range build(t, world+c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

func TestCheckPasses(t *testing.T) {
	cases := map[string]string{
		"打ち消したshapeのfailは受け取らない": `system 近い倉庫 as 遠い {
				fail 成否不明 { never "必ず応答を返す" }
				operation 数える query { result 数えた }
			}
			system A as 端末の中 { on x by 利用者 {
				call 近い倉庫.数える() { when result 数えた { }
					when fail 届かない { } } } }`,
		"結果が1つでfailの無い処理は受け取らなくてよい": `system A as 端末の中 {
			process 記録する() { result 済んだ }
			entry e query by 利用者 { call 記録する(); result 済んだ } }`,
		"neverとcall selfで終わる経路": `system A as 端末の中 { entity E { state s: p | q | r }
			process f(対象: E) {
				when 対象.s is p { result 済んだ }
				when 対象.s is q { never "発生しない" }
				when 対象.s is r { call self }
			} }`,
		"子のstateの網羅": `system A as 遠い { on x by 利用者 { given 在庫: 倉庫.在庫 "x"
			when none 在庫.予約.状況 is 仮 { ignore }
			when any 在庫.予約.状況 is 仮 { ignore } } }`,
		"別のstateの分岐が続く": `system A as 端末の中 { screen S { state s: p | q
			state u: a | b
			on x by 利用者 { when s is p { } 
				when s is q { }
				when u is a { ignore }
				when u is b { ignore } } } }`,
		"別のusecaseなら、同じ名前のscenario": `system B as 端末の中 { leave { untested "テストの題材" } on 起動 by 利用者 { go replace S }
			screen S { state s: p | q
			on x by 利用者 { when s is p { ignore } when s is q { ignore } } } }
			usecase u by 利用者 { from B.S.x
				case s is p { scenario 同じ }
				case s is q { untested "理由" } }
			usecase v by 利用者 { from B.S.x
				case s is p { scenario 同じ }
				case s is q { untested "理由" } }`,
		// 入れ子のwhenは「両方」の意味。外側のwhenで除いた値（r）を、内側のwhenに求めない
		"外側のwhenで絞った値を、内側のwhenで分ける": `system A as 端末の中 { screen S { state s: p | q | r
			on x by 利用者 {
				when s is r { ignore }
				when s is p | q {
					when s is p { ignore }
					when s is q { ignore } } } } }`,
		"systemの直下のonの、画面のための文": `system A as 端末の中 { leave { untested "テストの題材" }
			on 起動する by 利用者 { cancel all; go replace S }
			screen S { show "x"; on 閉じる by 利用者 { go exit } } }`,
	}
	for name, src := range cases {
		for _, d := range build(t, world+src) {
			t.Errorf("%s: %v", name, d)
		}
	}
}

// screenのstateの値に、showも、入れ子のscreenも、入れ子のstateも無ければ、警告する。
func TestUnseenValue(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system アプリ as 中 {
  screen 一覧 {
    state 表示: 初め
              | 表示中 { show "商品を並べる" }
              | 詳しく { state 欄: 閉じている { show "見出しだけ" } | 開いている }
    on 開く by 利用者 {
      when 表示 is 初め { move 表示: 初め to 表示中 }
      when 表示 is 表示中 | 詳しく { ignore }
    }
  }
}`
	var got []string
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, "what is visible during this value is not decided") {
			got = append(got, d.Error())
		}
	}
	want := []string{
		`a.furumospec:5: warning: value "初め" of "表示" in screen "一覧" has no show. what is visible during this value is not decided`,
		`a.furumospec:7: warning: value "開いている" of "欄" in screen "一覧" has no show. what is visible during this value is not decided`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("警告が違う。\n得た: %v\nはず: %v", got, want)
	}
}

// 入れ子のscreenへのgoは、親のstateのmoveとして数える。入る遷移と出る遷移の警告が出ず、スライスでは、そのトリガーが親のstateを変える。
func TestGoNestedScreenMovesParent(t *testing.T) {
	src := `actor 人
shape 中 { }
system アプリ as 中 { leave { untested "テストの題材" }
  on 起動する by 人 { go replace ホーム }
  screen ホーム {
    state タブ: 探す { screen 探す画面 { show "探す"; on カートへ by 人 { go カート画面 } } }
              | カート { screen カート画面 { show "カート"; on 探すへ by 人 { go 探す画面 } } }
    on 閉じる by 人 { go exit }
  }
}`
	for _, d := range buildAll(t, src) {
		t.Errorf("指摘かエラーが出た: %v", d)
	}
	f, _ := syntax.Parse("a.furumospec", src)
	m, _ := Build([]*syntax.File{f})
	var writers []string
	for _, sl := range m.Slices() {
		writers = append(writers, sl.Triggers...)
	}
	if got := strings.Join(writers, ", "); got != "アプリ.カート画面.探すへ, アプリ.探す画面.カートへ" {
		t.Errorf("タブを変えるトリガー = %q", got)
	}
}

// 外側のwhenと内側のwhenのあいだで、そのstateを変えるなら、外側の条件では絞らない。内側に来るときの値は、変えたあとの値。
func TestCheckOuterWhenMoved(t *testing.T) {
	src := `system A as 端末の中 { screen S { state s: p | q | r
		on x by 利用者 {
			when s is r { ignore }
			when s is p | q {
				move s: p | q to r
				when s is p { ignore }
				when s is q { ignore } } } } }`
	found := false
	for _, d := range build(t, world+src) {
		found = found || strings.Contains(d.Msg, "no when matches this combination")
	}
	if !found {
		t.Error("あいだで変えたstateを、外側のwhenの条件で絞った")
	}
}
