package model

import (
	"maps"
	"reflect"
	"strings"
	"testing"
)

// ユースケースのトリガーの行の、操作のあとの画面の値（rowsAt の valsAfter）は、経路の記録の go と画面の state の move を
// スタックに当てて求める（traceFrames）。手順の探索でトリガーを実行し直した終わりの値（replayTrigger）と同じになる。
// 比べるのは、トリガーの行が最後の行のテストケース（あとに挟まる操作が無い）。
//
// あわせて、入れ子の画面（タブ）を表示しているときは、操作のあとに表示している画面の全部に、いちばん上の画面に続けて
// 入れ子の画面が並ぶことを確かめる（ネットショップの見本のホームの画面）。見本の全部のテストケースを回すのを1回にまとめる。
func TestTraceFramesMatchReplay(t *testing.T) {
	old := allScreens
	allScreens = true
	t.Cleanup(func() { allScreens = old })
	subjects := map[string]*Model{
		"入力欄":     buildSrc(t, inputRowsSpec),
		"重なる呼び出し": buildSrc(t, hiddenCallSrc),
	}
	for _, dir := range []string{"meeting-room/spec", "order-payment-app/spec", "shop/spec"} {
		subjects[dir] = loadSample(t, dir, nil)
	}
	for name, m := range subjects {
		compared, nested, skipped := 0, 0, 0
		homeNested := false
		for _, sq := range m.seqs {
			for _, p := range m.casePaths(sq) {
				_, cells, trig, ra := m.testCaseRows(sq, p, nil)
				if cells != nil && checkShownNested(t, sq.scen.Name, ra) {
					homeNested = true
				}
				if cells == nil || trig != len(ra.at)-1 || trig >= len(ra.valsAfter) || ra.valsAfter[trig] == nil {
					continue
				}
				// 比べないもの: トリガーより前の手順で始めた呼び出しを待っているテストケース（実行し直すと、その応答も受け取るが、
				// 経路の記録は持たない）と、到達したあとの続きを持つテストケース（続きの中の結果を、実行し直すと選び直す）
				dp, sr, ok := m.casePath(sq, p)
				if !ok || sr.end.wait != nil || dp.tailAt > 0 {
					skipped++
					continue
				}
				cur, _, _, ok := m.replayTrigger(sq, dp, sr)
				if !ok || cur.top() == nil || cur.wait != nil {
					continue
				}
				top := cur.top()
				compared++
				if len(top.on) > 0 {
					nested++
				}
				if got := ra.shown[trig][0].screen; got != top.scr {
					t.Errorf("%s: %s: 操作のあとの画面が %q（実行し直すと %q）", name, sq.scen.Name, got, top.scr)
					continue
				}
				if !maps.Equal(ra.valsAfter[trig], top.vals) {
					t.Errorf("%s: %s: 操作のあとの画面の値が違う\n 経路の記録 %v\n 実行し直す %v", name, sq.scen.Name, ra.valsAfter[trig], top.vals)
				}
				var inner []string
				for _, s := range ra.shown[trig][1:] {
					inner = append(inner, s.screen)
				}
				if want := sortedKeys(top.on); !reflect.DeepEqual(inner, want) && (len(inner) > 0 || len(want) > 0) {
					t.Errorf("%s: %s: 表示している入れ子の画面が %v（実行し直すと %v）", name, sq.scen.Name, inner, want)
				}
			}
		}
		if compared == 0 {
			t.Errorf("%s: 比べたテストケースが無い", name)
		}
		if name == "shop/spec" && !homeNested {
			t.Error("ホームの画面の入れ子の画面を表示している手順が無い")
		}
		t.Logf("%s: %d件を比べた（入れ子の画面を表示しているもの %d件）。比べなかったもの %d件", name, compared, nested, skipped)
	}
}

// 入力欄のあるfurumospecでは、手順ごとに、操作の前とあとの画面の値と、操作のあとに表示している画面の全部を持つ。
// チャージの成功は「完了」、上限で断ると「入力中」に戻る。差し込んだ入れる行は、次の手順の操作の前の値を持つ。
func TestStepVals(t *testing.T) {
	m := buildSrc(t, inputRowsSpec)
	got := map[string][]string{}
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			_, cells, _, ra := m.testCaseRows(sq, p, nil)
			if cells == nil {
				continue
			}
			var rows []string
			for i := range ra.at {
				before := screenVals(ra.valsBefore[i], "チャージ")["状態"]
				after := screenVals(ra.valsAfter[i], "チャージ")["状態"]
				var shown []string
				for _, s := range ra.shown[i] {
					shown = append(shown, s.screen)
				}
				rows = append(rows, before+">"+after+" "+strings.Join(shown, ","))
			}
			got[sq.scen.Name] = rows
		}
	}
	want := map[string][]string{
		// 1. アプリを起動する 2. 金額の欄に入れる 3. チャージボタンを押す
		"チャージする": {">入力中 チャージ", "入力中>入力中 チャージ", "入力中>完了 チャージ"},
		"上限で断る":  {">入力中 チャージ", "入力中>入力中 チャージ", "入力中>入力中 チャージ"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("画面の値:\n got %v\nwant %v", got, want)
	}
}

// テストケース1つの、ホームの画面で入れ子の画面を表示している手順を確かめる。入れ子の画面の1回は、ホームの画面の1回と同じ。
// ホームの画面のタブの値がある。そういう手順があれば true。
func checkShownNested(t *testing.T, scen string, ra rowsAt) bool {
	t.Helper()
	found := false
	for i, list := range ra.shown {
		if len(list) < 2 || list[0].screen != "ホーム" {
			continue
		}
		found = true
		for _, s := range list[1:] {
			if s.opened != list[0].opened {
				t.Errorf("%s: 手順%d: 入れ子の画面 %q の1回が、ホームの画面の1回と違う", scen, i+1, s.screen)
			}
		}
		if tab := screenVals(ra.valsAfter[i], "ホーム")["タブ"]; tab == "" {
			t.Errorf("%s: 手順%d: ホームの画面のタブの値が無い", scen, i+1)
		}
	}
	return found
}
