package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 起動すると一覧へ行き、表示されたときに始まるdoが読み込む。止めるボタンが、そのdoをcancelする。
// %USECASE に、起動するをfromにしたusecaseの中身を入れる。
const doCancelSpec = `actor 利用者
shape ネットワーク越し { fail 届かない }
shape 端末の中 { }
system サーバー as ネットワーク越し {
  operation 一覧を読む query { result 読めた }
}
system アプリ as 端末の中 {
  on 起動する by 利用者 { go replace 一覧 }
  screen 一覧 {
    state 表示: まだ { show "読み込み中と表示される" }
              | 読み込み中 { show "読み込み中と、止めるボタンが表示される" }
              | 済み { show "一覧が表示される" }
              | 読めない { show "読み込めなかったと表示される" }
              | 止めた { show "読み込みを止めたと表示される" }
    do 読み込む while 表示 is まだ {
      move 表示: まだ to 読み込み中
      call サーバー.一覧を読む() {
        when result 読めた { move 表示: 読み込み中 to 済み }
        when fail 届かない { move 表示: 読み込み中 to 読めない }
        when cancel { move 表示: 読み込み中 to 止めた }
      }
    }
    on 止める by 利用者 {
      when 表示 is 読み込み中 { cancel 読み込む }
      when 表示 is まだ | 済み | 読めない | 止めた { never "止めるボタンは、読み込み中だけ表示される" }
    }
  }
}
usecase 一覧を見る by 利用者 {
  from アプリ.起動する {
    case サーバー.一覧を読む is 読めた { scenario 起動して一覧を見る }
    case サーバー.一覧を読む is 届かない { scenario 起動して読み込めない }
%USECASE
  }
}
`

func doCancelModel(t *testing.T, usecase string) (*Model, []*syntax.Error) {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", strings.Replace(doCancelSpec, "%USECASE", usecase, 1))
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var out []*syntax.Error
	for _, d := range diags {
		if !d.Note {
			out = append(out, d)
		}
	}
	return m, out
}

// fromのonから続くdoの呼び出しを、case 呼び出し is cancel で指せる。手順では、キャンセルする操作がユースケースのトリガーのあとの行に入り、
// 期待結果に、when cancel の先の値の show が載る。
func TestCancelCaseInDoAfterFrom(t *testing.T) {
	m, errs := doCancelModel(t, `    case サーバー.一覧を読む is cancel { scenario 読み込みを止める }`)
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	for _, r := range m.Reminders() {
		if strings.Contains(r.Text, "when cancel") {
			t.Errorf("止めた経路を書いたのに、催促が出る: %s", r.Text)
		}
	}
	doc := renderDoc(m, "scenario-tests")
	for _, want := range []string{"応答が届く前に、止める", "読み込みを止めたと表示される"} {
		if !strings.Contains(doc, want) {
			t.Errorf("テスト仕様書に %q が無い:\n%s", want, doc)
		}
	}
}

// 同じ場所に untested を書ける。
func TestCancelCaseInDoUntested(t *testing.T) {
	m, errs := doCancelModel(t, `    case サーバー.一覧を読む is cancel { untested "止めるボタンは手で確かめる" }`)
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	for _, r := range m.Reminders() {
		if strings.Contains(r.Text, "when cancel") {
			t.Errorf("untested を書いたのに、催促が出る: %s", r.Text)
		}
	}
}

// 書いていなければ、coverage が報告する。示すfromは、doではなく、doへ続くon。
func TestCancelReminderInDoNamesOn(t *testing.T) {
	m, errs := doCancelModel(t, "")
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	want := `when cancel of call サーバー.一覧を読む() is not covered by any scenario. write "case サーバー.一覧を読む is cancel" under "from アプリ.起動する", which leads to it, or untested with a reason`
	found := false
	for _, r := range m.Reminders() {
		found = found || r.Text == want
	}
	if !found {
		t.Errorf("催促が無い。want %q。催促: %v", want, m.Reminders())
	}
}

// 経路が到達しない呼び出しを指すと、エラーにする。止めるボタンの経路は、読み込むdoへ続かない。
// 名前で指せる範囲（fromのトリガーと、続きうるdo）は広めに取るので、到達しないことは経路の検査が報告する。
func TestCancelCaseNotReached(t *testing.T) {
	src := strings.Replace(doCancelSpec, "%USECASE", "", 1) + `usecase 止める by 利用者 {
  from アプリ.一覧.止める {
    case サーバー.一覧を読む is cancel { scenario 止める }
  }
}
`
	f, perr := syntax.Parse("a.furumospec", src)
	if len(perr) > 0 {
		t.Fatal(perr[0])
	}
	_, diags := Build([]*syntax.File{f})
	found := false
	for _, d := range diags {
		found = found || !d.Note && strings.Contains(d.Msg, `"サーバー.一覧を読む" is not on this trigger's path`)
	}
	if !found {
		t.Errorf("エラーが無い: %v", diags)
	}
}

// キャンセルする操作は、ユースケースのトリガーのあとの行に入るので、そのシナリオが行った操作として数える。
func TestStopOperationCounted(t *testing.T) {
	m, errs := doCancelModel(t, `    case サーバー.一覧を読む is cancel { scenario 読み込みを止める }`)
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	for _, u := range m.UnusedOperations() {
		if u.Path == "アプリ.一覧.止める" {
			t.Errorf("止める操作を、どのシナリオも行わない操作として報告した")
		}
	}
	m, _ = doCancelModel(t, "")
	found := false
	for _, u := range m.UnusedOperations() {
		found = found || u.Path == "アプリ.一覧.止める"
	}
	if !found {
		t.Errorf("止める経路を書いていないのに、止める操作を報告しない")
	}
}

// 別の画面から戻った画面で始まり直すdoの呼び出しも、戻る操作をfromにして、キャンセルする経路を書ける。
// 手順は、離れる操作、戻る操作、キャンセルする操作の順。
func TestCancelCaseInDoAfterBack(t *testing.T) {
	src := strings.Replace(doCancelSpec, "%USECASE", "", 1)
	src = strings.Replace(src, `| 読み込み中 { show "読み込み中と、止めるボタンが表示される" }`, `| 読み込み中 { show "読み込み中と、止めるボタンが表示される"; leave to まだ }`, 1)
	src = strings.Replace(src, `  screen 一覧 {`, `  screen 通知 {
    show "通知が表示される"
    on 戻る by 利用者 { go back }
  }
  screen 一覧 {
    on 通知を開く by 利用者 { go push 通知 }`, 1)
	src += `usecase 戻る by 利用者 {
  from アプリ.通知.戻る {
    case 一覧.表示 is 読み込み中 {
      case サーバー.一覧を読む is cancel { scenario 戻って読み込み直すのを止める }
    }
  }
}
`
	f, perr := syntax.Parse("a.furumospec", src)
	if len(perr) > 0 {
		t.Fatal(perr[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラーがある: %v", d)
		}
	}
	doc := renderDoc(m, "scenario-tests")
	at := strings.Index(doc, "| 戻って読み込み直すのを止める |")
	if at < 0 {
		t.Fatalf("テスト仕様書に、シナリオが無い:\n%s", doc)
	}
	rest := doc[at:]
	last := -1
	for _, want := range []string{"2. 応答が届く前に、通知を開く", "3. 戻る", "4. 応答が届く前に、止める", "読み込みを止めたと表示される"} {
		i := strings.Index(rest, want)
		if i <= last {
			t.Fatalf("%q が、手順の順に無い:\n%s", want, rest)
		}
		last = i
	}
}

// 別の画面から戻るcaseの中に書いた呼び出しの結果のcaseは、戻ったあとの呼び出しだけを指す。
// ユースケースのトリガーの前の手順は、離れたときの値（読み込み中）になるように、応答が届く前に離れる。
func TestReturnCaseWithCallResult(t *testing.T) {
	src := strings.Replace(doCancelSpec, "%USECASE", "", 1)
	src = strings.Replace(src, `| 読み込み中 { show "読み込み中と、止めるボタンが表示される" }`, `| 読み込み中 { show "読み込み中と、止めるボタンが表示される"; leave to まだ }`, 1)
	src = strings.Replace(src, `  screen 一覧 {`, `  screen 通知 {
    show "通知が表示される"
    on 戻る by 利用者 { go back }
  }
  screen 一覧 {
    on 通知を開く by 利用者 { go push 通知 }`, 1)
	src += `usecase 戻る by 利用者 {
  from アプリ.通知.戻る {
    case 一覧.表示 is 読み込み中 {
      case サーバー.一覧を読む is 読めた { scenario 戻って読み込み直す }
      case サーバー.一覧を読む is 届かない { scenario 戻って読み込み直せない }
    }
  }
}
`
	f, perr := syntax.Parse("a.furumospec", src)
	if len(perr) > 0 {
		t.Fatal(perr[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Fatalf("エラーがある: %v", d)
		}
	}
	for _, sq := range m.seqs {
		if sq.scen.Name != "戻って読み込み直す" && sq.scen.Name != "戻って読み込み直せない" {
			continue
		}
		lines, ok := m.stepsOf(sq)
		if !ok || len(lines) < 2 || lines[1].Text != "応答が届く前に、利用者が通知を開く" {
			var texts []string
			for _, l := range lines {
				texts = append(texts, l.Text)
			}
			t.Errorf("%s: 応答が届く前に離れる手順にならない: %q", sq.scen.Name, texts)
		}
	}
}
