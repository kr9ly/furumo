package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 操作ごとに同じ名前の given の説明が違うとき、集合の主語は、その操作の given の説明にする。
func TestSetSubjectUsesOwnTriggersGiven(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", `actor 購入者
shape 内部 { fail 条件不足 not applied }
system サーバー as 内部 {
  describe "サーバー"
  entity カート { external "画面で作る" }
  entity 明細 {
    external "画面で作る"
    references カート: カート [1] "明細が入っているカート"
  }
  entry 確かめる command by 購入者 {
    describe "確かめる"
    given カート: カート "確かめるカート"
    given 中身: 明細 [*] { カート is カート }
    when any 中身 { result 確かめた }
    when none 中身 { fail 条件不足 }
  }
  entry 確定する command by 購入者 {
    describe "確定する"
    given カート: カート "確定するカート"
    given 中身: 明細 [*] { カート is カート }
    call 判定する() {
      when result 可 { result 確定した }
      when result 不可 { fail 条件不足 }
    }
  }
  decision 判定する() { result 可; result 不可 }
}
values 値 {
  item 数量: int 1..9 of サーバー.明細 { describe "数量"; example 3 }
  サーバー.判定する is 可 when sum 中身.数量 >= 2
  サーバー.判定する is 不可 when sum 中身.数量 < 2
}
usecase 確かめる by 購入者 { from サーバー.確かめる { scenario 確かめる } }
usecase 確定する by 購入者 { from サーバー.確定する { scenario 確定する } }
`)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if !d.Note {
			t.Errorf("エラー: %v", d.Msg)
		}
	}
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	if !strings.Contains(out, "カートが「確定するカート」の明細の数量の合計") || strings.Contains(out, "カートが「確かめるカート」の明細の数量の合計") {
		t.Errorf("確定する の事前条件の主語:\n%s", out)
	}
}
