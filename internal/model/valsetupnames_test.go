package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/view"
)

// 名前が同じで説明が違う given が、setup の操作とトリガーの操作にある題材。setup の行の条件は、指したシナリオの操作の
// given の説明で言う。
func TestSetupCondNames(t *testing.T) {
	m := loadDirFiles(t, "testdata/setupnames")
	_, data, err := view.Render(m.testsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{"| カートが「確認するカート」の明細の数量の合計が1以上 |", "| 「確認する明細」の数量が2以上 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
	for _, bad := range []string{"中身の数量", "選んだ明細.数量"} {
		if strings.Contains(doc, bad) {
			t.Errorf("furumospec の名前 %q が出力にある:\n%s", bad, doc)
		}
	}
}

// setup で指したシナリオのテストケースは節ごとに持っておく。持っておいた結果は、節ごとに求め直した結果と同じ。
func TestSetupCandidatesCache(t *testing.T) {
	conds := func(m *Model, i int) string {
		var b strings.Builder
		sq := m.seqs[i]
		aliases, triggers := m.sectionValues([]sequence{sq})
		sm := m.withSection(aliases, triggers, map[string]*Model{})
		for _, pr := range sq.scen.Priors {
			for _, c := range sm.setupCandidates(pr) {
				for _, x := range c.c.conds {
					fmt.Fprintln(&b, x.text, x.reads)
				}
			}
		}
		return b.String()
	}
	for _, dir := range []string{"testdata/setupnames", "testdata/chainset"} {
		shared := loadDirFiles(t, dir)
		checked := 0
		// 同じ Model で順に求めると、あとの節は、持っておいた結果を使える
		for i := range shared.seqs {
			got := conds(shared, i)
			if want := conds(loadDirFiles(t, dir), i); got != want {
				t.Errorf("%s: 節 %d: 持っておいた結果\n%s\n求め直した結果\n%s", dir, i, got, want)
			}
			if got != "" {
				checked++
			}
		}
		if checked == 0 {
			t.Errorf("%s: setup のある節が無い", dir)
		}
	}
}

// テストデータの、前の手順の列は、その手順の操作の given の説明で言う。データ項目の表は、呼び名ごとの行。
func TestStepColumnNames(t *testing.T) {
	m := loadDirFiles(t, "testdata/setupnames")
	_, data, err := view.Render(m.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	for _, want := range []string{
		"| 手順1: カートが「確認するカート」の明細（数量） | 手順1: 「確認する明細」の数量 | 手順2: カートが「注文するカート」の明細（数量） | 手順2: 「注文する明細」の数量 |",
		"| 「確認する明細」の数量 | 明細の数量 |",
		"| カートが「確認するカート」の明細の数量 | 明細の数量 |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が出力に無い:\n%s", want, doc)
		}
	}
}
