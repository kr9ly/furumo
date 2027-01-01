package model

import (
	"fmt"
	"strings"
	"testing"
)

// E2Eテストで、導いた手順の中の entry が書いた値と、ユースケースのトリガーの経路が読む値が合わないテストケースは載せず、
// シナリオごとに警告する。入れるボタンは、入っていないと表示されているときだけ押せる。もう入っていた、の経路は、
// サーバーに入っていることを読むが、手順は、入っていると表示されたあとに外して、入っていないにしている。
func TestDroppedE2EWarning(t *testing.T) {
	m := buildE2E(t, droppedSrc)
	want := `scenario "もう入っていた": the steps derived for it and its path disagree. on the path, the trigger reads entity "印" state "登録" as "入っている", but the steps leave it "無い". the e2e test spec leaves out 1 test case(s) like this. no steps agree with the data. to test these paths end to end, write the operation of another actor that makes the value with meanwhile. if they are tested only in the app and server specs, write the reason with @note in the scenario`
	found := false
	for _, d := range m.diags {
		found = found || d.Note && d.Msg == want
	}
	if !found {
		var got []string
		for _, d := range m.diags {
			got = append(got, d.Msg)
		}
		t.Errorf("警告が無い: %q\n%s", want, strings.Join(got, "\n"))
	}
}

const droppedSrc = `actor 利用者
shape 中 { }
system サーバー as 中 {
  entity 印 { external "この題材の操作では作らない"; state 登録: 無い { describe "入っていない" } | 入っている { describe "入っている" } }
  entry 読む query by アプリ { given 印: 印 "印"
    when 印.登録 is 無い { result 無かった } when 印.登録 is 入っている { result 有った } }
  entry 入れる command by アプリ { given 印: 印 "印"
    when 印.登録 is 入っている { result 入れた } when 印.登録 is 無い { move 印.登録: 無い to 入っている; result 入れた } }
  entry 外す command by アプリ { given 印: 印 "印"
    when 印.登録 is 無い { result 外した } when 印.登録 is 入っている { move 印.登録: 入っている to 無い; result 外した } }
}
system アプリ as 中 {
  on 起動する by 利用者 { go replace 主 }
  screen 主 {
    state 表示: 未読 { describe "読んでいない"; show "主" } | 待ち { describe "待っている"; show "待っている" } | 無し { describe "入っていない"; show "入っていない" } | 有り { describe "入っている"; show "入っている" }
    on 見る by 利用者 { when 表示 is 未読 { move 表示: 未読 to 待ち
      call サーバー.読む() { when result 無かった { move 表示: 待ち to 無し } when result 有った { move 表示: 待ち to 有り } } }
      when 表示 is 待ち | 無し | 有り { ignore } }
    on 入れる by 利用者 { when 表示 is 無し { move 表示: 無し to 待ち
      call サーバー.入れる() { when result 入れた { move 表示: 待ち to 有り } } }
      when 表示 is 未読 | 待ち | 有り { ignore } }
    on 外す by 利用者 { when 表示 is 有り { move 表示: 有り to 待ち
      call サーバー.外す() { when result 外した { move 表示: 待ち to 無し } } }
      when 表示 is 未読 | 待ち | 無し { ignore } }
  }
}
usecase 入れる by 利用者 { from アプリ.主.入れる {
  case 表示 is 無し { case 印.登録 is 無い { scenario 入れる { e2e } } case 印.登録 is 入っている { scenario もう入っていた { e2e } } }
  case 表示 is 未読 | 待ち | 有り { untested "押せない" } } }
usecase 見る by 利用者 { from アプリ.主.見る { case 表示 is 未読 { case 印.登録 is 無い { scenario 無い } case 印.登録 is 入っている { scenario 有る } } case 表示 is 待ち | 無し | 有り { untested "読んである" } } }
usecase 外す by 利用者 { from アプリ.主.外す { case 表示 is 有り { case 印.登録 is 入っている { scenario 外す } case 印.登録 is 無い { scenario もう無かった } } case 表示 is 未読 | 待ち | 無し { untested "押せない" } } }
`

// データに合う手順を探し直して、上限で打ち切ったときは、上限と、setup で手順を示すことを警告に書く。
// 主の画面に、25回押すと別の画面へ進むボタンを足して、探す状態を上限より多くする（データに合う手順は、それでも無い）。
func TestDroppedE2ESearchCapped(t *testing.T) {
	var vals, whens []string
	for i := 0; i < 25; i++ {
		vals = append(vals, fmt.Sprintf("c%d { describe \"%d回\"; show \"%d回\" }", i, i, i))
		if i < 24 {
			whens = append(whens, fmt.Sprintf("when 数 is c%d { move 数: c%d to c%d }", i, i, i+1))
		}
	}
	whens = append(whens, "when 数 is c24 { go push 別 }")
	src := strings.Replace(droppedSrc, "  screen 主 {\n", "  screen 主 {\n    state 数: "+strings.Join(vals, " | ")+"\n    on 数える by 利用者 { "+strings.Join(whens, " ")+" }\n", 1)
	src = strings.Replace(src, "  screen 主 {\n", "  screen 別 { show \"別\"; on 戻る by 利用者 { go back } }\n  screen 主 {\n", 1)
	src = strings.Replace(src, `待ち { describe "待っている"; show "待っている" }`, `待ち { describe "待っている"; show "待っている"; leave to 未読 }`, 1)
	m := buildE2E(t, src)
	want := `the e2e test spec leaves out 1 test case(s) like this. furumo searched up to 20 states for steps that agree with the data and found none. write setup to give the steps. to test these paths end to end`
	found := false
	var got []string
	for _, d := range m.diags {
		found = found || d.Note && strings.Contains(d.Msg, `scenario "もう入っていた"`) && strings.Contains(d.Msg, want)
		got = append(got, d.Msg)
	}
	if !found {
		t.Errorf("警告が無い: %q\n%s", want, strings.Join(got, "\n"))
	}
}

// e2e のブロックの case で外した経路は、書く側が外したもので、黙って載せなかったものではないので、警告しない。
// 外す は、台帳に記帳する。手順が外すときに受けた記帳の結果（記帳した）と違う結果を、case で求めると、その経路は外れる。
func TestDroppedE2EBlockCase(t *testing.T) {
	src := strings.NewReplacer(
		"system サーバー as 中 {", "shape 遠く { fail 届かない not applied }\nsystem 台帳 as 遠く { operation 記帳 command { result 記帳した; result 保留 } }\nsystem サーバー as 中 {",
		`move 印.登録: 入っている to 無い; result 外した }`, `move 印.登録: 入っている to 無い
      call 台帳.記帳() { when result 記帳した { result 外した } when result 保留 { result 外した } when fail 届かない { fail 外せない } } }`,
		`call サーバー.外す() { when result 外した { move 表示: 待ち to 無し } }`, `call サーバー.外す() { when result 外した { move 表示: 待ち to 無し } when fail 外せない { move 表示: 待ち to 有り } }`,
		`scenario 外す }`, `case 台帳.記帳 is 記帳した | 保留 { scenario 外す } case 台帳.記帳 is 届かない { scenario 外せない } }`,
	).Replace(droppedSrc)
	warned := func(m *Model) bool {
		for _, d := range m.diags {
			if d.Note && strings.Contains(d.Msg, `scenario "もう入っていた": the steps derived for it and its path disagree`) {
				return true
			}
		}
		return false
	}
	if !warned(buildE2E(t, src)) {
		t.Errorf("case で外さないときに、警告が無い")
	}
	if warned(buildE2E(t, strings.Replace(src, "scenario もう入っていた { e2e }", "scenario もう入っていた { e2e { case 台帳.記帳 is 保留 } }", 1))) {
		t.Errorf("case で外した経路を、警告している")
	}
}

// E2Eテストの話の警告には、scenario の e2e に書いたアノテーションも添える。scenario に直接書いたものと区別できる。
// E2Eテストの話でない警告には、e2e のアノテーションを添えない。
func TestDroppedE2EWarningAnnotations(t *testing.T) {
	src := strings.Replace(droppedSrc, "scenario もう入っていた { e2e }", `scenario もう入っていた { @note "シナリオのメモ"; e2e { @todo "E2Eテストで実行するかを人に確認する" } }`, 1)
	m := buildE2E(t, src)
	found := false
	for _, d := range m.diags {
		if !d.Note || !strings.HasPrefix(d.Msg, `scenario "もう入っていた": the steps derived for it and its path disagree`) {
			continue
		}
		found = true
		var got []string
		for _, a := range d.Annotations {
			got = append(got, a.Name+": "+a.Text)
		}
		if want := "note: シナリオのメモ, todo: E2Eテストで実行するかを人に確認する"; strings.Join(got, ", ") != want {
			t.Errorf("添えたアノテーションが %q。want %q", strings.Join(got, ", "), want)
		}
	}
	if !found {
		t.Fatal("警告が無い")
	}
}
