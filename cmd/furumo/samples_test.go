package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/model"
	"github.com/kr9ly/furumo/internal/view"
)

// 見本のfurumospecが、検査を通ること。見本に置いた文書が、いまのfurumoの出力と同じであること。
// 見本の docs/ と change/docs/ に、いまの出力に無いファイルがあれば、それも失敗にする。
// furumoを変えて、出力が変わったら、見本の文書を出し直す。出し方は、見本のREADMEにある。
func TestSamples(t *testing.T) {
	opts := view.Options{Table: "md", Graph: "mermaid", Seq: "mermaid"}
	// systemsは、-system を付けて出したシナリオテスト仕様書の置き場所。キーは -system に渡す名前、値は docs/ からのパス。
	// groupを書いた見本では、置き場所はディレクトリになる。キーが空の行は、-system を付けない仕様書の置き場所。
	// テストデータ（test-data）とテスト設計仕様書（test-design）は、置き場所の scenario-tests を、種類の名前に替えた場所に置く。
	samples := []struct {
		dir     string
		systems map[string]string
	}{
		{"../../samples/meeting-room", map[string]string{"アプリ": "scenario-tests.app.md", "予約サーバー": "scenario-tests.server.md"}},
		{"../../samples/order-payment", map[string]string{"注文サーバー": "scenario-tests.server.md"}},
		{"../../samples/coupon", map[string]string{"サーバー": "scenario-tests.server.md"}},
		{"../../samples/order-payment-app", map[string]string{"アプリ": "scenario-tests.app.md"}},
		{"../../samples/shop", map[string]string{"": "scenario-tests/e2e", "アプリ": "scenario-tests/アプリ", "サーバー": "scenario-tests/サーバー"}},
	}
	for _, s := range samples {
		dir := s.dir
		if raceEnabled && dir == "../../samples/shop" {
			continue
		}
		// ネットショップの見本は大きいので、検証モードで作ると時間がかかる。検証は TestShopSampleVerified がする
		// 下の continue でも戻るように、defer で戻す（この見本は一覧の最後）
		if dir == "../../samples/shop" {
			defer model.SuspendVerify()()
		}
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
		render := func(d view.Doc) []byte {
			_, data, err := view.Render(d, opts)
			if err != nil {
				t.Fatal(err)
			}
			return data
		}
		before := build("spec")
		want := map[string][]byte{}
		// 1つの種類の文書を、置き場所に入れる。groupで分ける種類は、置き場所のディレクトリに、groupごとのファイルと目次。
		put := func(d view.Doc, place string) {
			if !before.SplitKind(d.ID) {
				want[place] = render(d)
				return
			}
			for _, sd := range before.SplitViews(d.ID) {
				want[filepath.Join(place, sd.File)] = render(sd.Doc)
			}
		}
		for _, d := range before.Views() {
			place := d.ID + ".md"
			if before.SplitKind(d.ID) {
				place = d.ID
			}
			if scoped(d.ID) && s.systems[""] != "" {
				place = strings.Replace(s.systems[""], "scenario-tests", d.ID, 1)
			}
			put(d, place)
		}
		for name, place := range s.systems {
			if name == "" {
				continue
			}
			if err := before.SetScope([]string{name}); err != nil {
				t.Fatalf("%s: %v", dir, err)
			}
			for _, d := range before.Views() {
				if scoped(d.ID) {
					put(d, strings.Replace(place, "scenario-tests", d.ID, 1))
				}
			}
		}
		before.SetScope(nil)
		compareDir(t, filepath.Join(dir, "docs"), want)
		// 変更の例（change/spec）がある見本だけ、変更点の仕様書も検証する。
		if _, err := os.Stat(filepath.Join(dir, "change", "spec")); err != nil {
			continue
		}
		after := build("change/spec")
		changes := map[string][]byte{}
		for _, d := range model.DiffViews(before, after) {
			changes[strings.TrimSuffix(d.ID, ".diff")+".md"] = render(d)
		}
		compareDir(t, filepath.Join(dir, "change", "docs"), changes)
	}
}

// -system で中身が変わる種類。
func scoped(id string) bool {
	return id == "scenario-tests" || id == "test-data" || id == "test-design"
}

// compareDir は、dirの下に置いたファイルが、wantと同じであることを検証する。wantのキーは、dirからのパス。
// 置いていないファイルも、wantに無いファイルも、失敗にする。
func compareDir(t *testing.T, dir string, want map[string][]byte) {
	t.Helper()
	have := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		have[rel] = true
		data, ok := want[rel]
		if !ok {
			t.Errorf("%s: 見本にあるが、いまの出力に無い。消すか、出し直す", path)
			return nil
		}
		got, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(got, data) {
			t.Errorf("%s: 見本の文書が、いまの出力と違う。出し直す", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for rel := range want {
		keys = append(keys, rel)
	}
	sort.Strings(keys)
	for _, rel := range keys {
		if !have[rel] {
			t.Errorf("%s: 見本に、文書が無い。出し直す", filepath.Join(dir, rel))
		}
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

// coverageの最後の節に、E2Eテストで実行するシナリオについての報告が出る。見本は、主な流れにe2eの指定を付けてあり、それで全部のつながりをカバーする。
func TestSampleE2ECoverage(t *testing.T) {
	for dir, want := range map[string]string{
		"../../samples/meeting-room/spec":      "e2e: 3 scenario(s) marked e2e. they do not cover 0 of the 2 call(s) and entry(s). not an error\n",
		"../../samples/order-payment/spec":     "e2e: 3 scenario(s) marked e2e. they do not cover 0 of the 5 call(s) and entry(s). not an error\n",
		"../../samples/order-payment-app/spec": "e2e: 1 scenario(s) marked e2e. they do not cover 0 of the 2 call(s) and entry(s). not an error\n",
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

// ネットショップの題材（testdata/large-shop）の coverage のE2Eテストの節は、e2eの指定の無いシナリオのE2Eテストの手順も求める（カバーされていない呼び出しを、カバー
// するシナリオの名前と一緒に出すため）。そのうち、E2Eテストとして実行不可能なテストケース（注文の取り消しを、発送したあとの
// 記録で行う、など）は、探す前の判定が外す。検証モードは、判定したテストケースを上限まで探し、見つからないことを
// 検査する（見つかれば panic）。ここでは、coverage の経路で、その検査が働くことを見る。
func TestShopCoverageE2ECannot(t *testing.T) {
	var so, se bytes.Buffer
	if code := run([]string{"check", "testdata/large-shop"}, &so, &se); code != 0 {
		t.Fatalf("check: 終了コード %d", code)
	}
	before := model.E2ECannotChecks()
	so.Reset()
	if code := run([]string{"coverage", "testdata/large-shop"}, &so, &se); code != 0 {
		t.Fatalf("coverage: 終了コード %d: %s", code, se.String())
	}
	if n := model.E2ECannotChecks() - before; n < 20 {
		t.Errorf("coverage で、探す前の判定を確かめた回数が %d。印の無いシナリオの、作れないテストケースを判定しているはず", n)
	}
}
