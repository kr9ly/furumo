package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const subsetsInverse = `actor 利用者
shape 内部 { fail 対象外 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity 会員 {
    external "画面で作る"
    references 届け先: 届け先 [*] inverse 会員 "会員の届け先"
    references 既定の届け先: 届け先 [0..1] subsets 届け先 "既定の届け先"
  }
  entity 届け先 {
    external "画面で作る"
    references 会員: 会員 [0..1] "届け先の会員"
  }
  entry 登録する command by 利用者 {
    describe "登録する"
    given 会員: 会員 "利用者"
    given 届け先: 届け先 "届け先"
    when 届け先.会員 is null { move 届け先.会員: null to 会員; result 登録した }
    when 届け先.会員 is not null { fail 対象外 }
  }
  entry 既定にする command by 利用者 {
    describe "既定にする"
    given 会員: 会員 "利用者"
    given 届け先: 届け先 "届け先"
    when 届け先.会員 is 会員 { move 会員.既定の届け先: null | others to 届け先; result 決めた }
    when 届け先.会員 is not 会員 { fail 対象外 }
  }
  entry 外す command by 利用者 {
    describe "外す"
    given 会員: 会員 "利用者"
    given 届け先: 届け先 "届け先"
    when 届け先.会員 is not 会員 { fail 対象外 }
    when 届け先.会員 is 会員 {
      move 届け先.会員: 会員 to null
      CLEAR
      result 外した
    }
  }
}
usecase 登録 by 利用者 { from サーバー.登録する { scenario 登録 } }
usecase 既定 by 利用者 { from サーバー.既定にする { scenario 既定 } }
usecase 外す by 利用者 { from サーバー.外す { scenario 外す } }
`

func subsetErrors(t *testing.T, src string) []string {
	t.Helper()
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	var out []string
	for _, d := range diags {
		if !d.Note {
			out = append(out, d.Msg)
		}
	}
	return out
}

func TestSubsets(t *testing.T) {
	ok := strings.Replace(subsetsInverse, "CLEAR", "when 会員.既定の届け先 is 届け先 { move 会員.既定の届け先: others to null }\n      when 会員.既定の届け先 is not 届け先 { }", 1)
	if errs := subsetErrors(t, ok); len(errs) > 0 {
		t.Errorf("エラーが出る: %v", errs)
	}
	ng := strings.Replace(subsetsInverse, "CLEAR", "", 1)
	want := `there is a path where the trigger ends while "会員.既定の届け先", declared "subsets 届け先", has a record that is not in "会員.届け先"`
	if errs := subsetErrors(t, ng); !strings.Contains(strings.Join(errs, "\n"), want) {
		t.Errorf("%q が出ない: %v", want, errs)
	}
}

func TestSubsetsDeclaration(t *testing.T) {
	for _, c := range []struct{ refs, want string }{
		{`references a: B [0..1] subsets x "a"`, `reference "x" does not exist`},
		{`references a: B [0..1] subsets b "a"
    references b: B [0..1] "b"`, "points at one record"},
		{`references a: B [*] subsets a "a"`, "cannot be a subset of itself"},
		{`references a: B [*] subsets b "a"
    references b: B [*] subsets a "b"`, "subsets makes a cycle"},
		{`references a: A [0..1] subsets b "a"
    references b: B [*] "b"`, "points at entity"},
	} {
		src := `shape 内部 { }
system S as 内部 {
  describe "S"
  entity B { external "x" }
  entity A {
    external "x"
    ` + c.refs + `
  }
}
`
		if errs := strings.Join(subsetErrors(t, src), "\n"); !strings.Contains(errs, c.want) {
			t.Errorf("%q が出ない: %s", c.want, errs)
		}
	}
}
