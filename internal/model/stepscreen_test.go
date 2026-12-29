package model

import (
	"reflect"
	"strings"
	"testing"
)

// テスト仕様書の手順ごとに、操作を受けた画面の1回（開いた手順の番号）と、操作のあとに表示に戻った画面を求める（2026-12-29）。
// 会議室の予約の見本。起動で空きの一覧を開き（手順1）、枠を選んで予約の確認を積む（手順2）。予約の確認から一覧へ戻ると、
// 一覧は手順1で開いたものに戻る。予約の完了の画面は、予約ボタンの手順で置き換えて開く。
func TestStepScreens(t *testing.T) {
	old := allScreens
	allScreens = true
	t.Cleanup(func() { allScreens = old })
	m := loadSample(t, "meeting-room/spec", nil)
	type row struct {
		screen string
		opened int
		back   []stepScreen
	}
	got := map[string][]row{}
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			_, cells, _, at := m.testCaseRows(sq, p, nil)
			if cells == nil {
				continue
			}
			if n := strings.Count(cells[0], rowSep) + 1; len(at.screens) != n || len(at.returns) != n {
				t.Fatalf("%s: 手順は%d行、画面は%d行、戻った画面は%d行", sq.scen.Name, n, len(at.screens), len(at.returns))
			}
			var rows []row
			for i, s := range at.screens {
				rows = append(rows, row{s.screen, s.opened, at.returns[i].screens})
			}
			got[sq.scen.Name] = rows
			break
		}
	}
	want := map[string][]row{
		// 1. アプリを起動する 2. 空いている枠を選ぶ 3. 一覧へ戻る
		"予約せずに一覧へ戻る": {{"", 0, nil}, {"空きの一覧", 1, nil}, {"予約の確認", 2, []stepScreen{{"空きの一覧", 1}}}},
		// 1. アプリを起動する 2. 空いている枠を選ぶ 3. 予約ボタンを押す 4. 一覧を開く
		"予約の完了の画面から空きの一覧を開く": {{"", 0, nil}, {"空きの一覧", 1, nil}, {"予約の確認", 2, nil}, {"予約の完了", 3, nil}},
		// 3はほかの社員の setup の行。画面は分からない。4のトリガーで、予約できずに一覧へ戻る
		"先に予約されていて予約できない": {{"", 0, nil}, {"空きの一覧", 1, nil}, {"", 0, nil}, {"予約の確認", 2, []stepScreen{{"空きの一覧", 1}}}},
	}
	for name, w := range want {
		if !reflect.DeepEqual(got[name], w) {
			t.Errorf("%s:\n got %v\nwant %v", name, got[name], w)
		}
	}
}

// 開き直した画面は、別の1回になる。入れ子の画面は、それを含む画面の1回を使う。
func TestStepScreensOf(t *testing.T) {
	a1 := stepFrame{scr: "一覧", id: 101}
	b1 := stepFrame{scr: "詳細", id: 102}
	b2 := stepFrame{scr: "詳細", id: 103}
	rows := []rowFrames{
		{known: true, scr: "", before: nil, after: []stepFrame{a1}},
		{known: true, scr: "一覧", before: []stepFrame{a1}, after: []stepFrame{a1, b1}},
		{known: true, scr: "詳細", before: []stepFrame{a1, b1}, after: []stepFrame{a1}},
		{known: true, scr: "一覧", before: []stepFrame{a1}, after: []stepFrame{a1, b2}},
		{known: true, scr: "詳細", before: []stepFrame{a1, b2}, after: []stepFrame{a1, b2}, nested: []string{"タブ"}},
	}
	screens, returns, afters := stepScreensOf(rows)
	wantScreens := []stepScreen{{"", 0}, {"一覧", 1}, {"詳細", 2}, {"一覧", 1}, {"詳細", 4}}
	if !reflect.DeepEqual(screens, wantScreens) {
		t.Errorf("画面の1回:\n got %v\nwant %v", screens, wantScreens)
	}
	if got := returns[2].screens; !reflect.DeepEqual(got, []stepScreen{{"一覧", 1}}) {
		t.Errorf("戻った画面: %v", got)
	}
	if got := returns[4].screens; !reflect.DeepEqual(got, []stepScreen{{"タブ", 4}}) {
		t.Errorf("入れ子の画面: %v", got)
	}
	wantAfters := []stepScreen{{"一覧", 1}, {"詳細", 2}, {"一覧", 1}, {"詳細", 4}, {"詳細", 4}}
	if !reflect.DeepEqual(afters, wantAfters) {
		t.Errorf("操作のあとに表示している画面:\n got %v\nwant %v", afters, wantAfters)
	}
}

// 入力欄の無いfurumospecでは、手順ごとの画面の1回を求めない（2026-12-29）。手順の探索の行も、画面のスタックを持たない。
func TestStepScreensOnlyWithInputs(t *testing.T) {
	old := allScreens
	allScreens = false
	t.Cleanup(func() { allScreens = old })
	m := loadSample(t, "meeting-room/spec", nil)
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			if _, cells, _, at := m.testCaseRows(sq, p, nil); cells != nil && (at.screens != nil || at.returns != nil) {
				t.Fatalf("%s: 入力欄が無いのに、画面の1回を求めた", sq.scen.Name)
			}
		}
	}
}
