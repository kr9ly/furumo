package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
	"github.com/kr9ly/furumo/internal/view"
)

// 見本のfurumospecが、検査を通ること。見本に置いた文書が、いまのfurumoの出力と同じであること。
// furumoを変えて、出力が変わったら、見本の文書を出し直す。出し方は、見本のREADMEにある。
func TestSamples(t *testing.T) {
	opts := view.Options{Table: "md", Graph: "mermaid", Seq: "mermaid"}
	for _, dir := range []string{"../../samples/meeting-room", "../../samples/order-payment", "../../samples/order-payment-app"} {
		build := func(sub string) *model.Model {
			files, failed, code := load(filepath.Join(dir, sub))
			if code != 0 || failed > 0 {
				t.Fatalf("%s/%s: 読み込めない", dir, sub)
			}
			m, diags := model.Build(files)
			for _, d := range diags {
				if !d.Note {
					t.Errorf("%s/%s: 検査のエラーがある: %v", dir, sub, d)
				}
			}
			return m
		}
		compare := func(docs []view.Doc, sub string) {
			for _, d := range docs {
				_, data, err := view.Render(d, opts)
				if err != nil {
					t.Fatal(err)
				}
				path := filepath.Join(dir, sub, strings.TrimSuffix(d.ID, ".diff")+".md")
				want, err := os.ReadFile(path)
				if err != nil {
					t.Errorf("%s: 見本に、文書が無い。出し直す", path)
					continue
				}
				if string(want) != string(data) {
					t.Errorf("%s: 見本の文書が、いまの出力と違う。出し直す", path)
				}
			}
		}
		before := build("spec")
		compare(before.Views(), "docs")
		// 変更の例（change/spec）がある見本だけ、変更点の仕様書も確かめる。
		if _, err := os.Stat(filepath.Join(dir, "change", "spec")); err != nil {
			continue
		}
		after := build("change/spec")
		compare(model.DiffViews(before, after), "change/docs")
	}
}

// 見本のソースコードのマーカーが、見本のfurumospecと合っていること。
// furumospecを変えたら、見直したマーカーのハッシュを消して、furumo drift -fill で書き込む。
func TestSampleMarkers(t *testing.T) {
	for _, dir := range []string{"../../samples/order-payment", "../../samples/order-payment-app"} {
		if code := drift(dir+"/spec", []string{dir}, false, nil, "", ""); code != 0 {
			t.Errorf("%s: マーカーが、furumospecと合っていない", dir)
		}
	}
}

// coverageの最後の節に、通しで通すシナリオについての報告が出る。見本は、主な流れに印を付けてあり、それで全部のつながりを通る。
func TestSampleE2ECoverage(t *testing.T) {
	for dir, want := range map[string]string{
		"../../samples/meeting-room/spec":      "e2e: 3 scenario(s) marked e2e. they do not pass 0 of the 2 call(s) and entry(s). a reminder, not an error\n",
		"../../samples/order-payment/spec":     "e2e: 2 scenario(s) marked e2e. they do not pass 0 of the 4 call(s) and entry(s). a reminder, not an error\n",
		"../../samples/order-payment-app/spec": "e2e: 1 scenario(s) marked e2e. they do not pass 0 of the 2 call(s) and entry(s). a reminder, not an error\n",
	} {
		var so, se bytes.Buffer
		if code := run([]string{"coverage", dir}, &so, &se); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s", dir, code, se.String())
		}
		if !strings.HasSuffix(so.String(), want) {
			t.Errorf("%s: 最後の節が違う:\n%s", dir, so.String())
		}
	}
}
