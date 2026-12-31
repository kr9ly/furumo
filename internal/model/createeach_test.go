package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

const createEachSpec = `actor 購入者
shape 内部 { }
system サーバー as 内部 {
  describe "サーバー"
  entity カート {
    external "画面で作る"
    references 明細: 明細 [*] inverse カート "カートの明細"
  }
  entity 商品 { external "画面で作る" }
  entity 明細 {
    external "カートに入れる"
    references カート: カート [1] "明細が入っているカート"
    references 商品: 商品 [1] "明細の商品"
    UNIQUE_SOURCE
  }
  entity 注文 {
    references 注文明細: 注文明細 [*] inverse 注文 "注文の明細"
  }
  entity 注文明細 {
    references 注文: 注文 [1] "この明細の注文"
    references 商品: 商品 [1] "注文した商品"
    unique 注文, 商品
  }
  entry 確定する command by 購入者 {
    describe "注文を確定する"
    given カート: カート "購入者のカート"
    given 中身: 明細 [*] { カート is カート }
    when none 中身 { fail 空 }
    when any 中身 {
      create 新しい注文: 注文 "確定した注文" { }
      create 新しい明細: 注文明細 [*] from 中身 "注文の明細" { INITS }
      AFTER
      result 確定した
    }
  }
}
usecase 確定 by 購入者 {
  from サーバー.確定する { scenario 確定 { e2e } }
}
`

func buildCreateEach(t *testing.T, unique, inits, after string) (*Model, []string) {
	t.Helper()
	src := strings.NewReplacer("UNIQUE_SOURCE", unique, "INITS", inits, "AFTER", after).Replace(createEachSpec)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	var msgs []string
	for _, d := range diags {
		if !d.Note {
			msgs = append(msgs, d.Msg)
		}
	}
	return m, msgs
}

func TestCreateEachPostCondition(t *testing.T) {
	m, errs := buildCreateEach(t, "unique カート, 商品", "注文 = 新しい注文; 商品 = 中身.商品", "")
	if len(errs) > 0 {
		t.Fatalf("エラー: %v", errs)
	}
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	want := "カートが「購入者のカート」の明細ごとに「注文の明細」が作成される: 注文は「確定した注文」、商品は明細の商品"
	if !strings.Contains(string(data), want) {
		t.Errorf("事後条件の行が無い: %s\n%s", want, data)
	}
}

func TestCreateEachErrors(t *testing.T) {
	for _, c := range []struct{ unique, inits, after, want string }{
		{"", "注文 = 新しい注文; 商品 = 中身.商品", "", `may have the same "注文" and "商品"`},
		{"unique カート, 商品", "注文 = 新しい注文", "", `"注文明細.商品" has multiplicity 1`},
		{"unique カート, 商品", "注文 = 新しい注文; 商品 = 中身.商品", "when all 新しい明細.注文 is 新しい注文 { }", "is not supported"},
		{"unique カート, 商品", "注文 = 新しい注文; 商品 = 中身.カート", "", "is not a reference of entity"},
	} {
		_, errs := buildCreateEach(t, c.unique, c.inits, c.after)
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%q のエラーが無い: %v", c.want, errs)
		}
	}
}
