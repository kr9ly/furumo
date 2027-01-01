package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

func graphs(t *testing.T, src string) []GraphSummary {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラー: %v", d)
		}
	}
	return m.Graphs()
}

func TestGraphScreen(t *testing.T) {
	gs := graphs(t, `actor 利用者
shape 端末の中 { }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: p | q | r
    on 進む by 利用者 {
      when s is p { move s: p to q }
      when s is q | r { ignore } } }
}`)
	if len(gs) != 1 {
		t.Fatalf("グラフが%d個ある", len(gs))
	}
	g := gs[0]
	// アクティブなscreenが無いノード、sがpのノード、sがqのノード。
	if g.Nodes != 3 || g.Terminal != 0 || strings.Join(g.Unreached, ",") != "A.S.s: r" {
		t.Errorf("ノード%d個、出るエッジの無いノード%d個、現れない値%v", g.Nodes, g.Terminal, g.Unreached)
	}
}

func TestGraphInstances(t *testing.T) {
	gs := graphs(t, `actor 利用者
shape 中 { }
system A as 中 {
  entity 棚 { state 中身: 空 | 有り | 封印 { external "管理者が封印する" } }
  entry 入れる command by 利用者 {
    given 棚: 棚 "指定した棚"
    when 棚.中身 is 有り | 封印 { fail 入れられない }
    when 棚.中身 is 空 { move 棚.中身: 空 to 有り
      result 入れた } }
  entry 移す command by 利用者 {
    given 元: 棚 "移す元"
    given 先: 棚 "移す先"
    when 元 is 先 { fail 同じ棚 }
    when 元 is not 先 {
      when 元.中身 is 空 | 封印 or 先.中身 is 有り | 封印 { fail 移せない }
      when 元.中身 is 有り and 先.中身 is 空 {
        move 元.中身: 有り to 空
        move 先.中身: 空 to 有り
        result 移した } } }
}`)
	if len(gs) != 1 {
		t.Fatalf("グラフが%d個ある", len(gs))
	}
	g := gs[0]
	// 棚は2件。件を入れ替えただけのノードは同じなので、3つの値から重複を許して2つ選ぶ、6通り。
	if g.Nodes != 6 || len(g.Unreached) != 0 || g.Terminal != 1 {
		t.Errorf("ノード%d個、出るエッジの無いノード%d個（%v）、現れない値%v", g.Nodes, g.Terminal, g.TerminalAt, g.Unreached)
	}
}

const waiting = `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 取る query { result 取れた } }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: 初め | 待ち | 済み | 取り消し
    on 押す by 利用者 {
      when s is 待ち | 済み | 取り消し { ignore }
      when s is 初め {
        move s: 初め to 待ち
        call サーバー.取る() {
          when result 取れた { move s: 待ち to 済み }
          when fail 届かない { move s: 待ち to 初め }
        }
      }
    }
    on やめる by 利用者 {
      when s is 初め | 済み | 取り消し { ignore }
      when s is 待ち {
        %s
        move s: 待ち to 取り消し
      }
    }
  }
}`

func TestGraphInterrupt(t *testing.T) {
	// 呼び出しを待つ間に、別のトリガーがstateを変える。戻ってきたあとのmoveの遷移元に合わない。
	var msgs []string
	for _, d := range build(t, strings.Replace(waiting, "%s", "", 1)) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{
		`a.furumospec:14: "s" may be "取り消し" at this point, which is not written as a source value. it happens when A.S.やめる changes the state while waiting for the call to another system`,
		`a.furumospec:15: "s" may be "取り消し" at this point`,
	} {
		if !strings.Contains(all, want) {
			t.Errorf("%q が報告されない。報告:\n%s", want, all)
		}
	}
	// 待っているトリガーをキャンセルすれば、続きは実行されない。
	for _, d := range build(t, cancelled(waiting, "")) {
		t.Errorf("cancelを書いたのに報告がある: %v", d)
	}
}

// waitingの「やめる」で「押す」をキャンセルし、受け取る側に when cancel を書いたもの。
// when cancel は、キャンセルしたトリガーが終わったあとに読む。
func cancelled(src, body string) string {
	src = strings.Replace(src, "%s", "cancel 押す", 1)
	return strings.Replace(src, "when fail 届かない { move s: 待ち to 初め }", "when fail 届かない { move s: 待ち to 初め }\n          when cancel { "+body+" }", 1)
}

func TestGraphWaitingNodes(t *testing.T) {
	gs := graphs(t, cancelled(waiting, ""))
	if len(gs) != 1 {
		t.Fatalf("グラフが%d個ある", len(gs))
	}
	// アクティブなscreenが無いノードと、sの4つの値。sが待ちのノードは、呼び出しを待っているものだけ。
	if g := gs[0]; g.Nodes != 5 || g.Waiting != 1 || len(g.Unreached) != 0 {
		t.Errorf("ノード%d個、待っているノード%d個、現れない値%v", g.Nodes, g.Waiting, g.Unreached)
	}
}

// 同じentityの件の入れ替えをまとめても、検査の結果が変わらないことを検証する。
// 2件の棚を使うentryが、あいだにほかのsystemを呼び出す。待っているノードは、どちらの件に関連づけたかを持つ。
func TestGraphSymmetry(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 遠い { fail 届かない }
system 記録 as 遠い { operation 残す query { result 残した } }
system A as 中 {
  entity 棚 { state 中身: 空 | 有り | 封印 { external "管理者が封印する" } }
  entry 入れる command by 利用者 {
    given 棚: 棚 "指定した棚"
    when 棚.中身 is 有り | 封印 { fail 入れられない }
    when 棚.中身 is 空 { move 棚.中身: 空 to 有り
      result 入れた } }
  entry 移す command by 利用者 {
    given 元: 棚 "移す元"
    given 先: 棚 "移す先"
    when 元 is 先 { fail 同じ棚 }
    when 元 is not 先 {
      when 元.中身 is 空 | 封印 or 先.中身 is 有り | 封印 { fail 移せない }
      when 元.中身 is 有り and 先.中身 is 空 {
        move 元.中身: 有り to 空
        call 記録.残す() {
          when result 残した { }
          when fail 届かない { fail 記録できない }
        }
        move 先.中身: 空 to 有り
        result 移した } } }
}`
	run := func(noPerms bool) (GraphSummary, string) {
		f, errs := syntax.Parse("a.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		m := newModel()
		m.noPerms = noPerms
		diags := m.build([]*syntax.File{f})
		var msgs []string
		// 添える経路は、例の1つ。まとめると、幅優先でたどる順が変わり、同じノードへの別の経路を出すことがある。
		// 経路を除いて比べる。
		for _, d := range diags {
			if !strings.Contains(d.Msg, "has no incoming transition") && !strings.Contains(d.Msg, "has no outgoing transition") {
				plain := *d
				plain.Trail = nil
				msgs = append(msgs, plain.Error())
			}
		}
		gs := m.Graphs()
		if len(gs) != 1 {
			t.Fatalf("グラフが%d個ある", len(gs))
		}
		return gs[0], strings.Join(msgs, "\n")
	}
	merged, mergedMsgs := run(false)
	plain, plainMsgs := run(true)
	if mergedMsgs != plainMsgs {
		t.Errorf("報告が違う。まとめた場合:\n%s\nまとめない場合:\n%s", mergedMsgs, plainMsgs)
	}
	// 待つ間に、先の棚が埋まることがある。割り込みのエラーが出る。
	if !strings.Contains(mergedMsgs, `"先.中身" may be "有り" at this point`) {
		t.Errorf("割り込みのエラーが出ない:\n%s", mergedMsgs)
	}
	if merged.Nodes >= plain.Nodes || merged.Waiting >= plain.Waiting {
		t.Errorf("ノードが減っていない。まとめた場合%d個（待っているノード%d個）、まとめない場合%d個（待っているノード%d個）", merged.Nodes, merged.Waiting, plain.Nodes, plain.Waiting)
	}
	if strings.Join(merged.Unreached, ",") != strings.Join(plain.Unreached, ",") {
		t.Errorf("現れない値が違う: %v と %v", merged.Unreached, plain.Unreached)
	}
}

func TestGraphChecks(t *testing.T) {
	const head = `actor 利用者
shape 中 { }
shape 端末の中 { }
shape 記録先 { fail 届かない }
shape 遠い { fail 断線 not applied }
system 記録 as 記録先 { operation 残す query { result 残した } }
`
	cases := []struct{ name, src, want string }{
		{"途中で終わってinvariantが成り立たない", `system 決済 as 遠い {
  entity 返金 { state 状態: まだ | 済み }
  operation 返す command(r: 返金) { result 返せた { move r.状態: まだ to 済み }
    fail 断られた }
}
system A as 中 {
  entity 注文 { state 状況: 支払い済み | 返金済み }
  entry 返金する command by 利用者 {
    given 注文: 注文 "指定した注文"
    given r: 決済.返金 "その注文の返金"
    invariant r.状態 is 済み implies 注文.状況 is 返金済み
    when 注文.状況 is 返金済み or r.状態 is 済み { fail 済んでいる }
    when 注文.状況 is 支払い済み and r.状態 is まだ {
      call 決済.返す(r) {
        when result 返せた { }
        when fail 断られた { fail 返せない }
        when fail 断線 { fail 返せない }
      }
      call 記録.残す() {
        when result 残した { }
        when fail 届かない { fail 記録できない }
      }
      move 注文.状況: 支払い済み to 返金済み
      result 返金した } }
}`, `there is a path where the trigger ends while this invariant does not hold. trigger: A.返金する → 記録できない. state at that point: "r.状態" is "済み", "注文.状況" is "支払い済み"`},
		{"待つ間の変化でneverに入る", `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: p | q | r
    on 進む by 利用者 {
      when s is q | r { ignore }
      when s is p {
        move s: p to q
        call 記録.残す() {
          when result 残した { }
          when fail 届かない { }
        }
        when s is q { move s: q to r }
        when s is p | r { never "待つ間は、ほかの操作ができない" }
      }
    }
    on 戻す by 利用者 {
      when s is p | r { ignore }
      when s is q { move s: q to p }
    }
  }
}`, `a combination written as never is entered by the processing in the furumospec alone. trigger: A.S.進む. state at that point: "A.S.s" is "p"`},
		{"遷移元に到達できない値", `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: p | q | r
    on 進む by 利用者 {
      when s is p { ignore }
      when s is q { move s: q to r }
      when s is r { move s: r to p }
    }
  }
}`, `no node has "s" become "r". there is a transition into it, but no path reaches the branch that moves it there`},
		{"出るエッジの無いノード", `system A as 中 {
  entity 注文 { state 状況: 受付 | 完了 }
  entry 終える command by 利用者 {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 { fail 終わっている }
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 完了
      result 終えた } }
}`, `there are 1 node(s) with no outgoing edge. no trigger continues from there. example: "<A.注文#1>.状況" is "完了"`},
	}
	for _, c := range cases {
		var msgs []string
		for _, d := range buildAll(t, head+c.src) {
			msgs = append(msgs, d.Error())
		}
		all := strings.Join(msgs, "\n")
		if !strings.Contains(all, c.want) {
			t.Errorf("%s: %q が報告されない。報告:\n%s", c.name, c.want, all)
		}
	}
}

func TestGraphIdempotent(t *testing.T) {
	const head = `actor 利用者
shape 中 { }
system A as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 | 処理中 | 完了 }
`
	// 呼び出すたびに1つ先へ進む。2回実行すると、1回では到達しないstateになる。
	step := head + `  entry 進める command by 利用者 idempotent {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 { fail 終わっている }
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 処理中
      result 進めた }
    when 注文.状況 is 処理中 { move 注文.状況: 処理中 to 完了
      result 進めた } }
}`
	var msgs []string
	for _, d := range build(t, step) {
		msgs = append(msgs, d.Error())
	}
	want := `running entry "進める", declared idempotent, twice reaches a state that cannot be reached by running it once. starting state: all states are at their initial value. the first run ends with "進めた", the second with "進めた". state after the second run: "<A.注文#1>.状況" is "完了"`
	if all := strings.Join(msgs, "\n"); !strings.Contains(all, want) {
		t.Errorf("%q が報告されない。報告:\n%s", want, all)
	}
	// どこから呼び出しても、完了まで進む。2回目は、stateを変えない。
	whole := head + `  entry 終える command by 利用者 idempotent {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 { result 終わっていた }
    when 注文.状況 is 受付 | 処理中 { move 注文.状況: 受付 | 処理中 to 完了
      result 終えた } }
}`
	for _, d := range build(t, whole) {
		t.Errorf("冪等なentryに報告がある: %v", d)
	}
}

// 同じスライスに、idempotentと書いたentryが2つあれば、1つ目を警告したあとも、2つ目を調べる。
func TestGraphIdempotentEachEntry(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system A as 中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 | 処理中 | 完了 }
`
	for _, name := range []string{"進める", "先へ送る"} {
		src += `  entry ` + name + ` command by 利用者 idempotent {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 { fail 終わっている }
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 処理中
      result 進めた }
    when 注文.状況 is 処理中 { move 注文.状況: 処理中 to 完了
      result 進めた } }
`
	}
	src += "}"
	var msgs []string
	for _, d := range build(t, src) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	for _, name := range []string{"進める", "先へ送る"} {
		if want := `running entry "` + name + `", declared idempotent, twice reaches`; !strings.Contains(all, want) {
			t.Errorf("%q が報告されない。報告:\n%s", want, all)
		}
	}
}

// 呼び出し元がスライスの外にあるentryは、そのスライスの中では、いつでも起きるトリガーとして読む。
// ある画面で作った鍵を、goで移った先の画面で読む。移った先の画面のスライスには、作る画面のトリガーが入らない。
// 作るentryを起こさないと、鍵は「無い」のままで、「読めた」に着かない。
func TestGraphEntryCalledFromOutsideSlice(t *testing.T) {
	base := `actor 人
shape 網 { fail 落ちた not applied }
shape 中 { }
system 鯖 as 網 {
  entity 鍵 { external "この題材の操作では作らない"; state 状態: 無い | 有る }
  entry 作る command(鍵: 鍵) by 端 {
    move 鍵.状態: 無い | 有る to 有る
    result 作った
  }
  entry 読む query(鍵: 鍵) by 端 {
    when 鍵.状態 is 有る { result 読めた }
    when 鍵.状態 is 無い { fail 無かった }
  }
}
system 端 as 中 { leave { untested "テストの題材" }
  on 起動する by 人 { go replace 画面 }
  screen 画面 {
    given 鍵: 鯖.鍵 "鍵"
    state 表示: 前 | 作った
    on 作るを押す by 人 {
      when 表示 is 前 {
        call 鯖.作る(鍵) {
          when result 作った { CREATED }
          when fail 落ちた { }
        }
      }
      when 表示 is 作った { go push 次 }
    }
  }
  screen 次 {
    given 鍵: 鯖.鍵 "鍵"
    state 表示: まだ | 中 | 読めた | 駄目
    do 読む while 表示 is まだ {
      move 表示: まだ to 中
      call 鯖.読む(鍵) {
        when result 読めた { move 表示: 中 to 読めた }
        when fail 無かった { move 表示: 中 to 駄目 }
        when fail 落ちた { }
      }
    }
  }
}`
	for name, created := range map[string]string{
		// 作ったあと、同じ画面のボタンで移る。
		"作った画面で移る": "move 表示: 前 | 作った to 作った",
		// 結果を受け取ったところで移る。作る画面のstateは変わらないので、作る画面のスライスに鍵は入らない。
		"結果を受け取って移る": "go push 次",
	} {
		for _, g := range graphs(t, strings.Replace(base, "CREATED", created, 1)) {
			for _, v := range g.Unreached {
				if v == "鯖.鍵.状態: 有る" || v == "端.次.表示: 読めた" {
					t.Errorf("%s: %q がどのノードにも現れない。グラフ: %v", name, v, g.States)
				}
			}
		}
	}
}

// 会議室の見本のchangeで、自分の予約の画面のスライスが、枠が予約済みの場合（取り消しの成功の経路）を探索することを検証する。
// 枠を予約済みにする予約するentryは、予約の確認の画面から呼ばれ、このスライスの外にある。
func TestGraphChangeSampleExploresCancel(t *testing.T) {
	m := loadSample(t, "testdata/meeting-room-change", nil)
	found := false
	for _, g := range m.Graphs() {
		if strings.Join(g.States, ",") != "アプリ.自分の予約.取消状態,予約サーバー.枠.状況" && strings.Join(g.States, ",") != "予約サーバー.枠.状況,アプリ.自分の予約.取消状態" {
			continue
		}
		found = true
		for _, v := range g.Unreached {
			if v == "予約サーバー.枠.状況: 予約済み" {
				t.Errorf("自分の予約の画面のスライスで、枠が予約済みにならない")
			}
		}
	}
	if !found {
		t.Fatalf("自分の予約の画面のスライスが無い")
	}
}

// 呼び出し元がスライスの外にあるentryは、ほかのスライスで待ちながら読まれていれば、そのスライスでは、
// 中の呼び出しを待たずに読む。待ちながら読むのは、呼び出し元の画面のスライスで、割り込みのエラーはそこで出る。
func TestGraphOutsideEntryWithoutWaits(t *testing.T) {
	src := `actor 人
shape 網 { fail 落ちた not applied }
shape 中 { }
system 倉庫 as 中 {
  operation 記録する query { result 記録した }
}
system 鯖 as 網 {
  entity 鍵 { external "この題材の操作では作らない"; state 状態: 無い | 有る }
  entry 作る command(鍵: 鍵) by 端 {
    when 鍵.状態 is 有る { result 作った }
    when 鍵.状態 is 無い {
      call 倉庫.記録する()
      move 鍵.状態: 無い to 有る
      result 作った
    }
  }
  entry 読む query(鍵: 鍵) by 端 {
    when 鍵.状態 is 有る { result 読めた }
    when 鍵.状態 is 無い { fail 無かった }
  }
}
system 端 as 中 { leave { untested "テストの題材" }
  on 起動する by 人 { go replace 画面 }
  screen 画面 {
    given 鍵: 鯖.鍵 "鍵"
    state 表示: 前 | 済み
    on 作るを押す by 人 {
      call 鯖.作る(鍵) {
        when result 作った { move 表示: 前 | 済み to 済み }
        when fail 落ちた { }
      }
    }
    on 次へ by 人 { go push 次 }
  }
  screen 次 {
    given 鍵: 鯖.鍵 "鍵"
    state 表示: まだ | 中 | 読めた | 駄目
    do 読む while 表示 is まだ {
      move 表示: まだ to 中
      call 鯖.読む(鍵) {
        when result 読めた { move 表示: 中 to 読めた }
        when fail 無かった { move 表示: 中 to 駄目 }
        when fail 落ちた { move 表示: 中 to 駄目 }
      }
    }
    on 戻る by 人 { go back }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	// 呼び出し元の画面のスライスで、記録を待つ間に、もう1度作るを押す割り込みが見つかる。
	found := false
	for _, d := range diags {
		found = found || !d.Note && strings.Contains(d.Msg, `"鍵.状態" may be "有る" at this point`)
	}
	if !found {
		t.Errorf("作るの中の待ちへの割り込みのエラーが出ない: %v", diags)
	}
	m.buildGraphs()
	checked := 0
	for sl, g := range m.graphs {
		fromEntry := false
		for _, n := range g.nodes {
			for _, key := range n.waits {
				_, ok := g.rootOf(key).at.(*syntax.Entry)
				fromEntry = fromEntry || ok
			}
		}
		for _, u := range sl.units {
			if u.label == "端.次.読む" {
				checked++
				if fromEntry {
					t.Errorf("次の画面のスライスに、外から起きる作るの中の待ちがある")
				}
			}
		}
	}
	if checked == 0 {
		t.Fatalf("次の画面のスライスが無い")
	}
}

// go backで戻った画面のstateは、離れたときの値のまま。そのscreenをgoで離れるときに、なりうる値のどれか。
// 表示されたときに読み込むdo（初期値を条件にしたもの）は、戻ったときに、もう1度は起きない。
func TestGraphBackKeepsLeaveValues(t *testing.T) {
	src := `actor 人
shape 中 { }
system アプリ as 中 { leave { untested "テストの題材" }
  on 起動する by 人 { go replace 一覧 }
  screen 一覧 {
    state 表示: まだ { show "読み込み中" } | 済み { show "一覧" } | 選択中 { show "選んだもの" }
    do 読む while 表示 is まだ { move 表示: まだ to 済み }
    on 選ぶ by 人 {
      when 表示 is 済み { move 表示: 済み to 選択中 }
      when 表示 is 選択中 { go push 詳細 }
      when 表示 is まだ { never "読み込むまでは、選べない" }
    }
  }
  screen 詳細 {
    show "詳細"
    on 戻る by 人 { go back }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	recordEdges = true
	defer func() { recordEdges = false }()
	m, _ := Build([]*syntax.File{f})
	m.buildGraphs()
	backs := 0
	for _, g := range m.graphs {
		for _, e := range g.edges {
			// 詳細の画面にはstateが無いので、戻るのトリガーはスライスに入らない。スライスの外からの戻りとして読む。
			if g.names[e.label] != "screenに戻る: 一覧" {
				continue
			}
			n := g.nodes[e.to]
			if n.active == nil || n.active.Def.Name != "一覧" {
				continue
			}
			backs++
			key, _ := g.f.register("", n.active.States["表示"], false)
			val, ok := n.env.get(key)
			if !ok {
				val = g.initial(n.env, key)
			}
			if got := n.active.States["表示"].Values[val].Name; got != "選択中" {
				t.Errorf("戻った一覧の画面の表示が %q。離れたときの値は「選択中」だけ", got)
			}
		}
	}
	if backs == 0 {
		t.Fatalf("一覧の画面へ戻るエッジが無い")
	}
}

// 呼び出し元のあるentryが読むstateは、そのentryが変えるstateのスライスへはたどらない（カートの画面のスライスに、注文は入らない）。
// そのentryの中のinvariantは、呼び出し元のスライスで、いままでどおり調べる。
func TestSliceSkipsReadsOfCalledEntry(t *testing.T) {
	src := `actor 人
shape 中 { }
system 鯖 as 中 {
  entity カート { state 中身: 有る | 空 { external "店の都合で空になる" } }
  entity 注文 { state 状況: 無い | 確定 }
  entry 確定する command(カート: カート, 注文: 注文) by 端 {
    when カート.中身 is 有る and 注文.状況 is 無い {
      move カート.中身: 有る to 空
      move 注文.状況: 無い to 確定
      result 確定した
    }
    when カート.中身 is 空 or 注文.状況 is 確定 { fail 確定できない }
    invariant 注文.状況 is 確定 implies カート.中身 is 有る
  }
  entry 読む query(カート: カート) by 端 {
    when カート.中身 is 有る { result 有った }
    when カート.中身 is 空 { result 空だった }
  }
}
system 端 as 中 { leave { untested "テストの題材" }
  on 起動する by 人 { go replace 確認 }
  screen 確認 {
    given カート: 鯖.カート "カート"
    given 注文: 鯖.注文 "注文"
    state 表示: 前 | 済み | 失敗
    on 確定するを押す by 人 {
      call 鯖.確定する(カート, 注文) {
        when result 確定した { move 表示: 前 | 済み | 失敗 to 済み }
        when fail 確定できない { move 表示: 前 | 済み | 失敗 to 失敗 }
      }
    }
    on カートへ by 人 { go push カート }
  }
  screen カート {
    given カート: 鯖.カート "カート"
    state 表示: まだ | 有る | 空
    on 読むを押す by 人 {
      call 鯖.読む(カート) {
        when result 有った { move 表示: まだ | 有る | 空 to 有る }
        when result 空だった { move 表示: まだ | 有る | 空 to 空 }
      }
    }
    on 確認へ by 人 { go push 確認 }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || !d.Note && strings.Contains(d.Msg, "invariant does not hold")
	}
	if !found {
		t.Errorf("確定するのinvariantのエラーが出ない: %v", diags)
	}
	for _, sl := range m.Slices() {
		joined := strings.Join(sl.States, ",")
		if strings.Contains(joined, "端.カート.表示") && strings.Contains(joined, "鯖.注文.状況") {
			t.Errorf("カートの画面のスライスに、確定が読む注文が入っている: %s", joined)
		}
	}
}

// 割り込みの食い違いに添えるトリガーが、初めて見つけたノードでは見つからず、あとのノードで見つかる。
// 「a」の値は、初めは、呼び出しを待つ前から（初期値のまま）で、遡っても変えたトリガーが無い。あとで、戻すがcからaに
// 戻した組み合わせ（yが1）でも同じ食い違いになり、そこで戻すが見つかる。経路の結果の覚え書きを使うノードでも、
// 組み合わせの全体が初めてなら、求め直す。
func TestGraphInterruptChangerFoundLater(t *testing.T) {
	src := `shape 遠い { fail 届かない not applied }
shape 中 { }
actor 利用者
system 定期処理 as 中 { }
system サーバー as 遠い {
  entity X {
    state st: a | b | c
    state y: 0 | 1
  }
  entry 進める command by A {
    given x: X "対象"
    move x.st: b to c
    result 済
  }
  entry 上げる command by 定期処理 {
    given x: X "対象"
    when x.st is a { move x.st: a to b }
    when x.st is b | c { }
    result 済
  }
  entry 戻す command by 定期処理 {
    given x: X "対象"
    when x.st is c {
      move x.st: c to a
      move x.y: 0 | 1 to 1
    }
    when x.st is a | b { }
    result 済
  }
}
system A as 中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state p: 0 | 1
    on 押す by 利用者 {
      move p: 0 | 1 to 1
      call サーバー.進める() {
        when result 済 { }
        when fail 届かない { }
      }
    }
  }
}`
	var msgs []string
	for _, d := range build(t, src) {
		msgs = append(msgs, d.Error())
	}
	all := strings.Join(msgs, "\n")
	want := `a.furumospec:12: "x.st" may be "a" at this point, which is not written as a source value. it happens when サーバー.戻す changes the state while waiting for the call to another system`
	if !strings.Contains(all, want) {
		t.Errorf("%q が報告されない。報告:\n%s", want, all)
	}
}

// doの条件で読むstateも、経路の結果の覚え書きが読んだキーに入る。条件は、組み合わせに無いstateを初期値で足すので、
// 読んだキーに入らないと、sがbのノードで、aのノードの結果（sがa）を使ってしまう。
// テストは検証のモード（VerifyGraphMemo）で流すので、使い回した結果が違えば、グラフを作るところで止まる。
func TestGraphMemoReadsDoCondition(t *testing.T) {
	src := `shape 中 { }
actor 利用者
system A as 中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: a | b | c
    state t: 0 | 1
    on 進める by 利用者 {
      when s is a { move s: a to b }
      when s is b | c { ignore }
    }
    do 印 while s is a | b {
      move t: 0 | 1 to 1
    }
  }
}`
	for _, d := range build(t, src) {
		t.Errorf("報告がある: %v", d)
	}
}

// 状態のグラフの検査のエラーと警告に、初期の状態からの経路を添える。対象ごとに、小さい題材で、経路の行を比べる。
func TestGraphTrail(t *testing.T) {
	const head = `actor 利用者
shape 中 { }
shape 端末の中 { }
shape 記録先 { fail 届かない }
shape 遠い { fail 断線 not applied }
system 記録 as 記録先 { operation 残す query { result 残した } }
`
	cases := []struct {
		name, src, msg string
		want           []string
	}{
		{"invariant", head + `system 決済 as 遠い {
  entity 返金 { state 状態: まだ | 済み }
  operation 返す command(r: 返金) { result 返せた { move r.状態: まだ to 済み }
    fail 断られた }
}
system A as 中 {
  entity 注文 { state 状況: 支払い済み | 返金済み }
  entry 返金する command by 利用者 {
    given 注文: 注文 "指定した注文"
    given r: 決済.返金 "その注文の返金"
    invariant r.状態 is 済み implies 注文.状況 is 返金済み
    when 注文.状況 is 返金済み or r.状態 is 済み { fail 済んでいる }
    when 注文.状況 is 支払い済み and r.状態 is まだ {
      call 決済.返す(r) {
        when result 返せた { }
        when fail 断られた { fail 返せない }
        when fail 断線 { fail 返せない }
      }
      call 記録.残す() {
        when result 残した { }
        when fail 届かない { fail 記録できない }
      }
      move 注文.状況: 支払い済み to 返金済み
      result 返金した } }
}`, "invariant does not hold", []string{
			`"A.返金する" runs, then waits for "決済.返す"`,
			`"決済.返す" returns result "返せた" to "A.返金する", then waits for "記録.残す"`,
			`"記録.残す" returns fail "届かない" to "A.返金する", which ends with "記録できない"`,
		}},
		{"never", head + `system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: p | q | r
    on 進む by 利用者 {
      when s is q | r { ignore }
      when s is p {
        move s: p to q
        call 記録.残す() {
          when result 残した { }
          when fail 届かない { }
        }
        when s is q { move s: q to r }
        when s is p | r { never "待つ間は、ほかの操作ができない" }
      }
    }
    on 戻す by 利用者 {
      when s is p | r { ignore }
      when s is q { move s: q to p }
    }
  }
}`, "written as never is entered", []string{
			`screen "S" becomes active`,
			`"A.S.進む" runs, then waits for "記録.残す"`,
			`while waiting for "記録.残す", "A.S.戻す" runs`,
			`"記録.残す" returns result "残した" to "A.S.進む"`,
		}},
		{"idempotent", `actor 利用者
shape 中 { }
system A as 中 {
  entity 注文 { state 状況: 受付 | 処理中 | 完了 | 取り消し }
  entry 取り消す command by 利用者 {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 取り消し
      result 取り消した }
    when 注文.状況 is 処理中 | 完了 | 取り消し { fail できない } }
  entry 進める command by 利用者 idempotent {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 | 受付 { fail 終わっている }
    when 注文.状況 is 取り消し { move 注文.状況: 取り消し to 処理中
      result 進めた }
    when 注文.状況 is 処理中 { move 注文.状況: 処理中 to 完了
      result 進めた } }
}`, "declared idempotent", []string{
			`"A.取り消す" runs and ends with "取り消した"`,
		}},
		{"割り込みの遷移元", strings.Replace(waiting, "%s", "", 1), `"s" may be "取り消し"`, []string{
			`screen "S" becomes active`,
			`"A.S.押す" runs, then waits for "サーバー.取る"`,
			`while waiting for "サーバー.取る", "A.S.やめる" runs`,
			`"サーバー.取る" returns result "取れた" to "A.S.押す"`,
		}},
		{"出るエッジの無いノード", head + `system A as 中 {
  entity 注文 { state 状況: 受付 | 完了 }
  entry 終える command by 利用者 {
    given 注文: 注文 "指定した注文"
    when 注文.状況 is 完了 { fail 終わっている }
    when 注文.状況 is 受付 { move 注文.状況: 受付 to 完了
      result 終えた } }
}`, "with no outgoing edge", []string{
			`"A.終える" runs and ends with "終えた"`,
		}},
	}
	for _, c := range cases {
		var found *syntax.Error
		for _, d := range buildAll(t, c.src) {
			if found == nil && strings.Contains(d.Msg, c.msg) {
				found = d
			}
		}
		if found == nil {
			t.Errorf("%s: %q を含む報告が無い", c.name, c.msg)
			continue
		}
		if got := strings.Join(found.Trail, "\n"); got != strings.Join(c.want, "\n") {
			t.Errorf("%s: 経路が違う。\n得たもの:\n%s\n期待:\n%s", c.name, got, strings.Join(c.want, "\n"))
		}
		if !strings.Contains(found.Error(), "\n  one path from the initial state (other paths may lead there too):\n    1. ") {
			t.Errorf("%s: 経路の書き方が違う:\n%s", c.name, found.Error())
		}
	}
}

// 経路の、結果が届いた行と、呼び出し先があとで処理を実行した行に、呼び出し先が返したresultかfailの名前を書く。
// 割り込みの食い違いに添える出来事が、結果が届いたことなら、そこにも書く。
func TestGraphTrailReceived(t *testing.T) {
	cases := []struct {
		name, src, msg string
		want           []string
	}{
		{"failで届いた", `actor 利用者
shape 端末の中 { }
shape 遠い { fail 届かない }
system サーバー as 遠い { operation 取る query { result 取れた } }
system A as 端末の中 { leave { untested "テストの題材" }
  on 起動 by 利用者 { go replace S }
  screen S {
    state s: 初め | 待ち | 済み
    state t: 空 | 待つ
    on 押す by 利用者 {
      when s is 待ち | 済み { ignore }
      when s is 初め {
        move s: 初め to 待ち
        call サーバー.取る() {
          when result 取れた { move s: 待ち to 済み }
          when fail 届かない { move s: 待ち to 初め }
        }
      }
    }
    on 消す by 利用者 {
      when t is 待つ { ignore }
      when t is 空 {
        move t: 空 to 待つ
        call サーバー.取る() {
          when result 取れた {
            when s is 待ち { move s: 待ち to 初め }
            when s is 初め | 済み { }
            move t: 待つ to 空
          }
          when fail 届かない { move t: 待つ to 空 }
        }
      }
    }
  }
}`, `a.furumospec:16: "s" may be "初め" at this point, which is not written as a source value. it happens when "サーバー.取る" returning result "取れた" to "A.S.消す" changes the state`, []string{
			`screen "S" becomes active`,
			`"A.S.押す" runs, then waits for "サーバー.取る"`,
			`while waiting for "サーバー.取る", "A.S.消す" runs, then waits for "サーバー.取る"`,
			`"サーバー.取る" returns result "取れた" to "A.S.消す"`,
			`"サーバー.取る" returns fail "届かない" to "A.S.押す"`,
		}},
		{"あとで処理を実行した", `actor 利用者
shape 中 { }
shape 遠い { fail 断線 maybe applied }
system 決済 as 遠い {
  entity 支払い { state 状態: 未 | 済 }
  operation 払う command(p: 支払い) { result 払えた { move p.状態: 未 to 済 } }
}
system A as 中 {
  entity 注文 { state 状況: 初め | 待ち | 失敗 | 済み }
  entry 買う command by 利用者 {
    given 注文: 注文 "指定した注文"
    given p: 決済.支払い "その注文の支払い"
    when 注文.状況 is 待ち | 失敗 | 済み { fail できない }
    when 注文.状況 is 初め and p.状態 is 済 { fail できない }
    when 注文.状況 is 初め and p.状態 is 未 {
      move 注文.状況: 初め to 待ち
      call 決済.払う(p) {
        when result 払えた { move 注文.状況: 待ち to 済み }
        when fail 断線 { move 注文.状況: 待ち to 失敗
          fail 払えない }
      }
      result 買った }
  }
  entry 確かめる command by 利用者 {
    given 注文: 注文 "指定した注文"
    given p: 決済.支払い "その注文の支払い"
    when 注文.状況 is 初め | 待ち | 済み { fail できない }
    when 注文.状況 is 失敗 {
      move 注文.状況: 失敗 to 初め
      when p.状態 is 済 { never "払ったあとは確かめない" }
      when p.状態 is 未 { }
      result 確かめた }
  }
}`, "written as never is entered", []string{
			`"A.買う" runs, then waits for "決済.払う"`,
			`"決済.払う" returns fail "断線" to "A.買う", which ends with "払えない"`,
			`"決済.払う(<決済.支払い#1>)" does its processing later, after its response did not arrive, and ends with result "払えた"`,
			`"A.確かめる" runs`,
		}},
	}
	for _, c := range cases {
		var found *syntax.Error
		for _, d := range buildAll(t, c.src) {
			if found == nil && strings.Contains(d.Error(), c.msg) {
				found = d
			}
		}
		if found == nil {
			t.Errorf("%s: %q を含む報告が無い", c.name, c.msg)
			continue
		}
		if got := strings.Join(found.Trail, "\n"); got != strings.Join(c.want, "\n") {
			t.Errorf("%s: 経路が違う。\n得たもの:\n%s\n期待:\n%s", c.name, got, strings.Join(c.want, "\n"))
		}
	}
}

// 割り込みの食い違いに添える出来事（changer）は、件の入れ替えで代表にしたノードを遡っても、展開しているノードの
// 件の名前で書く。経路の文（trailTo）と同じ名前になる。
func TestGraphChangerAlignsInstances(t *testing.T) {
	src := `actor 利用者
shape 中 { }
shape 遠い { fail 届かない not applied }
system 外 as 遠い { operation 送る query { result 送れた } }
system A as 中 {
  entity 注文 { state 状況: 初め | 待ち | 済み }
  entry 終える command by 利用者 {
    given o: 注文 "指定した注文"
    when o.状況 is 待ち | 済み { fail できない }
    when o.状況 is 初め { move o.状況: 初め to 済み
      result 終えた }
  }
  entry 続ける command by 利用者 {
    given a: 注文 "済んだ注文"
    given b: 注文 "続ける注文"
    when a.状況 is 初め | 待ち or b.状況 is 待ち | 済み { fail できない }
    when a.状況 is 済み and b.状況 is 初め {
      move b.状況: 初め to 待ち
      call 外.送る() {
        when result 送れた { move b.状況: 待ち to 済み }
        when fail 届かない { move b.状況: 待ち to 初め
          fail 送れない }
      }
      result 続けた }
  }
  entry 戻す command by 利用者 {
    given o: 注文 "指定した注文"
    when o.状況 is 初め | 済み { fail できない }
    when o.状況 is 待ち { move o.状況: 待ち to 初め
      result 戻した }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	m.buildGraphs()
	crossed := 0
	for _, g := range m.graphs {
		names := append([]string{}, g.nodes[0].env.tab.names...)
		for id := range g.nodes {
			g.expanding = id
			trail := strings.Join(g.trailTo(id), "\n")
			for _, k := range names {
				text := g.changer(k)
				if text == "" {
					continue
				}
				if !strings.Contains(trail, `"`+text+`"`) {
					t.Errorf("ノード %d、%s: 添える出来事 %q が、経路に無い:\n%s", id, k, text, trail)
				}
				for node := id; node != 0; node = g.in[node].from {
					if g.made[node] != nil {
						crossed++
						break
					}
				}
			}
		}
	}
	if crossed == 0 {
		t.Fatalf("件の入れ替えで代表にしたノードを遡る例が無い")
	}
}

// 入れ子のstateの名前に、親より先に番号が振られても、入っていないときの値（initialAt）は、名前で引く値（initial）と同じ。
// 件の入れ替えは、入れ子のstateの名前だけを先に登録することがある（perm.v）。
func TestGraphInitialAtParentNumberedLater(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system A as 中 {
  entity 注文 { state s: a { state c: x { state d: m | n } | y } | b }
  entry 上げる command by 利用者 {
    given o: 注文 "指定した注文"
    when o.s is b { fail できない }
    when o.s is a and o.c is y { fail できない }
    when o.s is a and o.c is x and o.d is n { fail できない }
    when o.s is a and o.c is x and o.d is m { move o.d: m to n
      result 進めた }
  }
  entry 移す command by 利用者 {
    given o: 注文 "指定した注文"
    when o.s is b { fail できない }
    when o.s is a and o.c is y { fail できない }
    when o.s is a and o.c is x { move o.c: x to y
      result 移した }
  }
  entry 閉じる command by 利用者 {
    given o: 注文 "指定した注文"
    when o.s is b { fail できない }
    when o.s is a { move o.s: a to b
      result 閉じた }
  }
  entry 比べる command by 利用者 {
    given p: 注文 "1つ目"
    given q: 注文 "2つ目"
    when p.s is b and q.s is b { move p.s: b to a
      result 戻した }
    when p.s is a or q.s is a { fail できない }
  }
}`
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	m.buildGraphs()
	for _, g := range m.graphs {
		d := g.f.vars["<A.注文#1>.d"]
		if d == nil {
			continue
		}
		// まだどこにも出ていない件の、いちばん内側のstateにだけ、番号を振る
		key, _ := g.f.register("<A.注文#9>.", d.st, false)
		e := g.f.newEnv()
		e.put(key, 1)
		i := e.tab.ids[key]
		g.parents()
		// 親と、その親に番号を振る。親は入れずに、外のstateを、入れ子のstateが無い値（b）にする
		outer := g.f.vars[g.f.vars[key].parent].parent
		e.tab.id(g.f.vars[key].parent)
		e.put(outer, 1)
		g.parents()
		if got, want := int(g.initialAt(e.v, i)), g.initial(e, key); got != want {
			t.Errorf("initialAt が %d、initial が %d", got, want)
		}
		if want := absent; g.initial(e, key) != want {
			t.Errorf("外のstateが b のとき、%s は absent のはず: %d", key, g.initial(e, key))
		}
		return
	}
	t.Fatalf("題材のグラフが無い")
}

// どのトリガーもentityのstateを変えないと、グラフにそのentityの件が現れない。
// externalの値を、遷移元に着けない値として警告しない。
func TestGraphNoInstanceExternal(t *testing.T) {
	src := `actor 利用者
shape 中 { }
system 呼ぶ側 as 中 { }
system サーバー as 中 {
  entity 物 {
    state 甲: いいえ | はい { external "外で決まる" }
  }
  entry 試す query by 呼ぶ側 {
    given 物: 物 "対象"
    when 物.甲 is いいえ { fail 甲でない }
    when 物.甲 is はい { result できた }
  }
}`
	for _, d := range buildAll(t, src) {
		if strings.Contains(d.Msg, "no path reaches the branch that moves it there") {
			t.Errorf("件の無いentityの値を、着けない値として指摘した: %s", d.Error())
		}
	}
}

// 2つのentryのgivenは、呼び出しごとに別のレコードになりうる。作った鍵とは別の、まだ作っていない鍵を読む経路も探す。
// 前は、グラフが、作るentryと読むentryのgivenを同じレコードにだけ結びつけ、「駄目」に着けないと警告した。
func TestGraphFreshInstance(t *testing.T) {
	src := `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 鍵 { external "この題材の操作では作らない"; state 有無: 無い { describe "作っていない鍵" } | 有る { describe "作った鍵" } }
  entry 作る command() by アプリ {
    given 鍵: 鍵 "作る鍵"
    when 鍵.有無 is 有る { fail 作ってある }
    when 鍵.有無 is 無い { move 鍵.有無: 無い to 有る; result 作った }
  }
  entry 読む query() by アプリ {
    given 鍵: 鍵 "読む鍵"
    when 鍵.有無 is 有る { result 読めた }
    when 鍵.有無 is 無い { fail 無かった }
  }
}
system アプリ as 端末の中 { leave { untested "題材" }
  on 起動する by 人 { go replace 画面 }
  screen 画面 {
    state 表示: 初め { show "初め" } | 作り中 { show "作り中" } | 作った { show "作った" } | 読み中 { show "読み中" } | 読めた { show "読めた" } | 駄目 { show "駄目" } | 失敗 { show "失敗" }
    on 作るを押す by 人 {
      when 表示 is 初め {
        move 表示: 初め to 作り中
        call サーバー.作る() {
          when result 作った { move 表示: 作り中 to 作った }
          when fail 作ってある { move 表示: 作り中 to 作った }
          when fail 通信できない { move 表示: 作り中 to 失敗 }
        }
      }
      when 表示 is 作り中 | 作った | 読み中 | 読めた | 駄目 | 失敗 { ignore }
    }
    on 読むを押す by 人 {
      when 表示 is 作った {
        move 表示: 作った to 読み中
        call サーバー.読む() {
          when result 読めた { move 表示: 読み中 to 読めた }
          when fail 無かった { move 表示: 読み中 to 駄目 }
          when fail 通信できない { move 表示: 読み中 to 失敗 }
        }
      }
      when 表示 is 初め | 作り中 | 読み中 | 読めた | 駄目 | 失敗 { ignore }
    }
  }
}
`
	for _, d := range buildAll(t, src) {
		if !d.Note {
			t.Errorf("エラーがある: %s", d.Error())
		}
		if strings.Contains(d.Msg, "become \"駄目\"") {
			t.Errorf("別の鍵を読む経路を探していない: %s", d.Error())
		}
	}
}
