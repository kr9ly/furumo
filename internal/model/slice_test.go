package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

func TestSlices(t *testing.T) {
	src := `actor 管理者
shape 中 { }
system S as 中 {
  entity 鍵 { state 状態: 無効 | 有効 { external "ログインで変わる" } }
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 | 発送 | 取り消し }
  entity 商品 { external "この題材の操作では作らない"; state 公開: 非公開 | 公開中
    many 画像 { state 状態: 仮 | 確定 } }
  entry 発送する command by 管理者 {
    given 鍵: 鍵 "要求の鍵"
    given 注文: 注文 "要求の注文"
    when 鍵.状態 is 無効 { fail 認証できない }
    when 鍵.状態 is 有効 {
      when 注文.状況 is 発送 | 取り消し { fail 発送できない }
      when 注文.状況 is 受付 { move 注文.状況: 受付 to 発送
        result 発送した } } }
  entry 公開する command by 管理者 {
    given 鍵: 鍵 "要求の鍵"
    given 商品: 商品 "要求の商品"
    when 鍵.状態 is 無効 { fail 認証できない }
    when 鍵.状態 is 有効 {
      move all 商品.画像.状態: 仮 to 確定
      move 商品.公開: 非公開 | 公開中 to 公開中
      result 公開した } }
  entry 入れ替える command by 管理者 {
    given 前: 注文 "前の注文"
    given 次: 注文 "次の注文"
    when 前 is 次 { fail 同じ注文 }
    when 前 is not 次 {
      move 前.状況: 受付 | 発送 | 取り消し to 取り消し
      move 次.状況: 受付 | 発送 | 取り消し to 受付
      result 入れ替えた } }
}
`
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
	var got []string
	for _, s := range m.Slices() {
		got = append(got, strings.Join(s.States, ",")+" / "+strings.Join(s.Triggers, ",")+" / "+s.Size)
	}
	// 鍵は全部のentryが読むが、変えるトリガーが無いので、注文と商品のスライスをつながない。
	// 注文は、入れ替えるが2件を使うので、3の2乗。商品の画像は、値ごとの有無で、2の2乗。
	want := []string{
		"S.注文.状況,S.鍵.状態 / S.入れ替える,S.発送する / 72",
		"S.商品.公開,S.商品.画像.状態,S.鍵.状態 / S.公開する / 32",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("スライスが違う。\n結果:\n%s\n期待:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
