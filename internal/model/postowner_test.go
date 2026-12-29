package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 同じstateを持つgivenが2つあるとき、事後条件の状態の変化の文にも、どのgivenの値かを書く（2026-12-29）。
// ネットショップの見本の、既定の届け先を替える entry。前の既定の届け先が既定でなくなることが、事後条件から読める。
func TestPostconditionOwner(t *testing.T) {
	m := loadSample(t, "shop/spec", nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, d := range m.ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	if !strings.Contains(all.String(), "| - 「それまでいつものだった届け先」: 既定の届け先ではない届け先<br>- 「いつものにする届け先」: 既定の届け先 |") {
		t.Errorf("事後条件に、どの届け先の値かが無い")
	}
}

// 外からの呼び出しごとに行を分けたテストケースは、事後条件を、その変化が起きた呼び出しの行に書く（2026-12-29）。
// ログインの呼び出しのあとに届け先の一覧を読む。ログインしたことは、1行目（ログインの呼び出し）の事後条件。
func TestPostconditionPerCallRow(t *testing.T) {
	m := loadSample(t, "shop/spec", nil)
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, d := range m.ViewsOf("scenario-tests") {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "text", Seq: "steps"})
		if err != nil {
			t.Fatal(err)
		}
		all.Write(data)
	}
	want := "| 1. 購入者のスマートフォンのアプリがメールアドレスとパスワードでログインする | 「ログイン完了」を返す | ログインしている |\n|  |  | "
	if !strings.Contains(all.String(), want) {
		t.Errorf("ログインしたことが、ログインの呼び出しの行の事後条件に無い")
	}
}
