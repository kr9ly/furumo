package main

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
)

// 近い名前だけを勧めることを検証する。消した項目に、関係の無い項目を勧めない。
func TestNearest(t *testing.T) {
	names := []string{
		"アプリ.完了.閉じる",
		"アプリ.支払い.支払うを押す",
		"注文の支払いをする.すでに支払い済みだった注文で完了の画面へ進む",
		"注文の支払いをする.送信中に支払うボタンを押しても何も起きない",
		"注文サーバー.支払う",
	}
	items := map[string]model.DriftItem{}
	for _, n := range names {
		items[n] = model.DriftItem{Name: n}
	}
	for _, c := range []struct{ name, want string }{
		// 消した項目。勧めない。
		{"アプリ.支払い.戻る", ""},
		{"注文の支払いをする.支払いの画面から注文の確認の画面へ戻る", ""},
		{"注文の支払いをする.送信中は注文の確認の画面へ戻れない", ""},
		// 1文字と2文字の書き間違い。勧める。
		{"アプリ.完了.閉じろ", "アプリ.完了.閉じる"},
		{"アプリ.支払い.支払いを押す", "アプリ.支払い.支払うを押す"},
		{"注文の支払いをする.送信中に支払うボタンを押しても何もおきない", "注文の支払いをする.送信中に支払うボタンを押しても何も起きない"},
		// systemの名前の書き落とし。勧める。
		{"完了.閉じる", "アプリ.完了.閉じる"},
		{"支払う", "注文サーバー.支払う"},
	} {
		got := strings.TrimPrefix(nearest(c.name, names, items), ". did you mean: ")
		if got != c.want {
			t.Errorf("%s: 勧めた名前= %q, want %q", c.name, got, c.want)
		}
	}
}
