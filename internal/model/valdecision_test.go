package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 駐車場の精算。割引の時間は、駐車場の中の判断（decision）で、買い物の金額で決まる。
const decisionSpec = `actor 利用者
shape 中 { }
system 駐車場 as 中 {
  decision 割引を決める() {
    describe "買い物の金額から、割引の時間を決める"
    result 割引なし
    result 1時間
    fail 使えない
  }
  entry 精算する command by 利用者 {
    describe "精算する"
    call 割引を決める() {
      when result 割引なし { result 割引なしで精算した }
      when result 1時間 { result 割引して精算した }
      when fail 使えない { fail 使えない }
    }
  }
}
usecase 精算 {
  from 駐車場.精算する {
    case 駐車場.割引を決める is 割引なし { scenario 割引なしで精算する }
    case 駐車場.割引を決める is 1時間 { scenario 割引して精算する }
    case 駐車場.割引を決める is 使えない { scenario 高額なら窓口で精算する }
  }
}
item 買い物の金額: int 0.. of environment { example 1000 }
`

const decisionRows = `values 割引 {
  駐車場.割引を決める is 割引なし when 買い物の金額 < 2000
  駐車場.割引を決める is 1時間 when 買い物の金額 >= 2000 and 買い物の金額 < 100000
  駐車場.割引を決める is 使えない when 買い物の金額 >= 100000
}
`

func decisionModel(t *testing.T, src string) (*Model, []string) {
	t.Helper()
	f, errs := syntax.Parse("a.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var out []string
	for _, d := range diags {
		if !d.Note {
			out = append(out, d.Msg)
		}
	}
	return m, out
}

// decision の結果を、値の条件で決める分岐点として読む。テストデータに、その system のテストの値が出る。
func TestDecisionValues(t *testing.T) {
	m, errs := decisionModel(t, decisionSpec+decisionRows)
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	if err := m.SetScope([]string{"駐車場"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"| 1 | 1-a | 買い物の金額が1999 | 1999 |", "| 2 | 2-a | 買い物の金額が2000 | 2000 |", "| 2 | 2-b | 買い物の金額が99999 | 99999 |", "| 3 | 3-a | 買い物の金額が100000 | 100000 |"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("%q が出力に無い:\n%s", want, data)
		}
	}
	// テスト仕様書の条件の文。decision は範囲の中の判断なので、environment の値も、値の条件の文にする
	texts, ok := m.decisionCondTexts("駐車場", "割引を決める", "1時間")
	var got []string
	for _, c := range texts {
		got = append(got, c.text)
	}
	if !ok || strings.Join(got, "\n") != "買い物の金額が2000以上\n買い物の金額が100000より小さい" {
		t.Errorf("条件の文が違う: %v %q", ok, got)
	}
}

// decision に値の条件が無い、条件の無い結果がある、external の行、priority … external は、エラー。
func TestDecisionErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{decisionSpec, `decision "割引を決める" of system "駐車場" has no values row`},
		{decisionSpec + strings.Replace(decisionRows, "  駐車場.割引を決める is 使えない when 買い物の金額 >= 100000\n", "", 1), `result "使えない" of decision "割引を決める" has no values row`},
		{decisionSpec + strings.Replace(decisionRows, "when 買い物の金額 >= 100000", `external "レジが止める"`, 1), `decision "割引を決める" is decided by values, so it cannot have an external row`},
		{decisionSpec + strings.Replace(decisionRows, "}\n", "  priority 駐車場.割引を決める: external \"駐車場が決める\"\n}\n", 1), `decision "割引を決める" is decided by values, so the order of its results is written as priority`},
	} {
		_, errs := decisionModel(t, c.src)
		found := false
		for _, e := range errs {
			found = found || strings.Contains(e, c.want)
		}
		if !found {
			t.Errorf("%q が無い: %v", c.want, errs)
		}
	}
}

// item の出どころに decision を書ける（of system.decision）。
func TestDecisionItemSource(t *testing.T) {
	src := decisionSpec + decisionRows + "item 割引の時間: int 0..2 of 駐車場.割引を決める { example 0 }\n"
	if _, errs := decisionModel(t, src); len(errs) > 0 {
		t.Errorf("エラーがある: %v", errs)
	}
}

// テスト仕様書の事前条件は、decision の結果になる値の条件の文。結果だけが違う2つのテストケース（どちらも「精算した」を返す）が、
// 条件の文で見分けられ、全部の列が同じという指摘が出ない。
func TestDecisionTestSpec(t *testing.T) {
	src := strings.Replace(strings.Replace(decisionSpec+decisionRows, "{ result 割引なしで精算した }", "{ result 精算した }", 1), "{ result 割引して精算した }", "{ result 精算した }", 1)
	m, errs := decisionModel(t, src)
	if len(errs) > 0 {
		t.Fatalf("エラーがある: %v", errs)
	}
	for _, d := range m.diags {
		if strings.Contains(d.Msg, "same in every column") {
			t.Errorf("全部の列が同じという指摘が出た: %s", d.Msg)
		}
	}
	if err := m.SetScope([]string{"駐車場"}); err != nil {
		t.Fatal(err)
	}
	var pres []string
	for _, r := range m.testRows(m.seqs) {
		var ps []string
		for _, c := range r.pre {
			ps = append(ps, c.text)
		}
		pres = append(pres, r.scen+": "+strings.Join(ps, "、"))
	}
	want := "割引して精算する: 買い物の金額が2000以上、買い物の金額が100000より小さい"
	if !strings.Contains(strings.Join(pres, "\n"), want) {
		t.Errorf("%q が無い:\n%s", want, strings.Join(pres, "\n"))
	}
}
