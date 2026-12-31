package model

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 見本のfurumospecを書き換えて、項目のハッシュを返す。
func driftHashes(t *testing.T, edit func(string) string) map[string]string {
	t.Helper()
	return driftHashesIn(t, "meeting-room/spec", edit)
}

func driftHashesIn(t *testing.T, dir string, edit func(string) string) map[string]string {
	t.Helper()
	root := "../../samples"
	// testdata/ で始まる名前は、テストの題材（見本が変わっても、題材は変えない）
	if strings.HasPrefix(dir, "testdata/") {
		root = "."
	}
	paths, err := filepath.Glob(filepath.Join(root, dir, "*.furumospec"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("見本が読めない: %v", err)
	}
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		src := string(data)
		if edit != nil {
			src = edit(src)
		}
		f, errs := syntax.Parse(filepath.Base(p), src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m := BuildForDrift(files)
	out := map[string]string{}
	for _, it := range m.DriftItems() {
		out[it.Name] = it.Hash
	}
	return out
}

// ハッシュが変わるのは、マーカーのあるコードの見直しが要るときだけであることを検証する。
func TestDriftHashes(t *testing.T) {
	base := driftHashes(t, nil)
	for _, name := range []string{
		"予約サーバー.枠を予約する", "予約サーバー.枠を予約する.予約重複", "アプリ.起動する", "アプリ.空きの一覧.空きを読み込む",
		"アプリ.予約の確認.送信状態.送信中", "会議室を予約する.社員が会議室を予約する", "予約サーバー.枠を予約する > 通知.予約を知らせる",
	} {
		if name == "予約サーバー.枠を予約する > 通知.予約を知らせる" {
			if base[name] != "" {
				t.Errorf("sendは呼び出しの項目にしない: %s", name)
			}
			continue
		}
		if len(base[name]) != 6 {
			t.Errorf("項目「%s」のハッシュ= %q, want 6桁", name, base[name])
		}
	}
	if _, ok := base["会議室を予約する.結果不明"]; ok {
		t.Errorf("untestedの分岐先が、項目になっている")
	}
	replace := func(old, new string) func(string) string {
		return func(src string) string { return strings.ReplaceAll(src, old, new) }
	}
	tests := []struct {
		name string
		edit func(string) string
		want []string // ハッシュが変わる項目
	}{
		{"アノテーションを足す", replace(`describe "枠を予約する"`, "describe \"枠を予約する\"\n@note \"メモ\""), nil},
		{"describeを書き換える", replace(`describe "予約のサーバー"`, `describe "サーバー"`), nil},
		{"経路の上の値のdescribeを書き換える", replace(`describe "予約を送信している"`, `describe "送信の途中"`), nil},
		{"同じ結果を返す文を足す", replace("when 枠.状況 is 予約済み {", "when 枠.状況 is 予約済み {\n      fail 予約重複\n    }\n    when 枠.状況 is 予約済み {"), []string{"予約サーバー.枠を予約する"}},
		{"「|」で並べた値を並べ替える", replace("確認中 | 送信失敗", "送信失敗 | 確認中"), nil},
		// transient は、その値の振る舞い（遷移、見せるもの）を変えない。足しても外しても、コードを見直す必要は無い
		{"値のtransientを外す", replace(`予約ボタンは押せない"; transient }`, `予約ボタンは押せない" }`), nil},
		{"同じ分岐のwhenを並べ替える", replace(
			"when 読み込み状態 is 読み込み済み { go push 予約の確認 }\n      when 読み込み状態 is 読み込み前 | 読み込み中 | 読み込み失敗 { ignore }",
			"when 読み込み状態 is 読み込み前 | 読み込み中 | 読み込み失敗 { ignore }\n      when 読み込み状態 is 読み込み済み { go push 予約の確認 }"), nil},
		{"entryの中の文を消す", replace("send 通知.予約を知らせる()", ""),
			[]string{"予約サーバー.枠を予約する", "会議室を予約する.失敗のあとにもう一度試して予約する", "会議室を予約する.社員が会議室を予約する"}},
		{"showを書き換える", replace(`show "送信中と表示される。予約ボタンは押せない"`, `show "送信中と表示される"`),
			[]string{"アプリ.予約の確認.送信状態.送信中", "会議室を予約する.社員が会議室を予約する", "会議室を予約する.先に予約されていて予約できない", "会議室を予約する.失敗のあとにもう一度試して予約する", "会議室を予約する.通信できずに予約できない",
				// トリガーより前の手順で、送信中の表示を見る。
				"会議室を予約する.送信中に予約ボタンを押す", "会議室の空きを見る.予約の完了の画面から空きの一覧を開く"}},
		// maybe applied の誤りは、呼ぶ側の取り消しと送り直しの作りに関わる。not applied との違いも、見直しの理由になる
		{"呼び出し先の誤りを maybe applied に変える", replace("fail 通信エラー not applied", "fail 通信エラー maybe applied"),
			[]string{"アプリ.空きの一覧.空きを読み込む", "アプリ.予約の確認.予約ボタンを押す",
				"アプリ.空きの一覧.空きを読み込む > 予約サーバー.空きを調べる", "アプリ.予約の確認.予約ボタンを押す > 予約サーバー.枠を予約する",
				// テスト仕様書の期待結果（結果不明）が変わる
				"会議室を予約する.通信できずに予約できない"}},
		{"呼び出し先が返すものを足す", replace("fail 通信エラー not applied", "fail 通信エラー not applied\n  fail 混んでいる not applied"),
			[]string{"アプリ.空きの一覧.空きを読み込む", "アプリ.予約の確認.予約ボタンを押す",
				// 画面の中の呼び出しの項目。呼び出し先が返すものの一覧が変わる。
				"アプリ.空きの一覧.空きを読み込む > 予約サーバー.空きを調べる", "アプリ.予約の確認.予約ボタンを押す > 予約サーバー.枠を予約する"}},
	}
	for _, tt := range tests {
		got := driftHashes(t, tt.edit)
		var changed []string
		for name, h := range base {
			if got[name] != h {
				changed = append(changed, name)
			}
		}
		for name := range got {
			if _, ok := base[name]; !ok {
				changed = append(changed, name+"（足された）")
			}
		}
		sort.Strings(changed)
		want := append([]string(nil), tt.want...)
		sort.Strings(want)
		if strings.Join(changed, "、") != strings.Join(want, "、") {
			t.Errorf("%s: ハッシュが変わった項目= %v, want %v", tt.name, changed, want)
		}
	}
}

// manualと書いたscenarioは、マーカーを求めない。文書には、ほかのscenarioと同じように出す。
func TestDriftManualScenario(t *testing.T) {
	paths, _ := filepath.Glob("../../samples/meeting-room/spec/*.furumospec")
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		src := strings.Replace(string(data), "scenario 社員が会議室を予約する { e2e }", "scenario 社員が会議室を予約する { e2e; manual \"通知が届くことを、実機で確かめる\" }", 1)
		f, errs := syntax.Parse(filepath.Base(p), src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		if !d.Note {
			t.Errorf("検査のエラーがある: %v", d)
		}
	}
	for _, it := range m.DriftItems() {
		if want := it.Name != "会議室を予約する.社員が会議室を予約する"; strings.HasPrefix(it.Name, "会議室を予約する.") && it.Required != want {
			t.Errorf("項目「%s」のRequired= %v, want %v", it.Name, it.Required, want)
		}
	}
	found := false
	for _, sq := range m.seqs {
		found = found || sq.scen.Name == "社員が会議室を予約する"
	}
	if !found {
		t.Errorf("manualと書いたscenarioが、文書に出ない")
	}
	if _, errs := syntax.Parse("a.furumospec", "usecase U { from A.x\n scenario s { } }"); len(errs) == 0 {
		t.Errorf("空のブロックを付けたscenarioが、エラーにならない")
	}
}

// 変更の前と後で、足された文と消えた文が出ることを検証する。
func TestDriftLines(t *testing.T) {
	load := func(edit func(string) string) map[string][]string {
		paths, _ := filepath.Glob("../../samples/meeting-room/spec/*.furumospec")
		var files []*syntax.File
		for _, p := range paths {
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			f, errs := syntax.Parse(filepath.Base(p), edit(string(data)))
			if len(errs) > 0 {
				t.Fatalf("構文のエラー: %v", errs[0])
			}
			files = append(files, f)
		}
		out := map[string][]string{}
		for _, it := range BuildForDrift(files).DriftItems() {
			out[it.Name] = it.Lines
		}
		return out
	}
	before := load(func(s string) string { return s })
	after := load(func(s string) string { return strings.ReplaceAll(s, "send 通知.予約を知らせる()", "") })
	added, removed := DiffLines(before["予約サーバー.枠を予約する"], after["予約サーバー.枠を予約する"])
	if len(added) != 0 || len(removed) != 1 || removed[0] != "when 枠.状況 is 空き > send 通知.予約を知らせる()" {
		t.Errorf("足された= %q, 消えた= %q", added, removed)
	}
	added, removed = DiffLines(before["会議室を予約する.社員が会議室を予約する"], after["会議室を予約する.社員が会議室を予約する"])
	if len(added) != 0 || len(removed) != 1 || !strings.Contains(removed[0], "予約を知らせる") {
		t.Errorf("scenarioの、足された= %q, 消えた= %q", added, removed)
	}
}

// scenarioのハッシュに、ユースケースのトリガーより前の手順が入ることを検証する。
// テスト仕様書の1つのテストケースには、トリガーより前の操作と、そのあとに見えるものが載る。テストは、それも検証する。
func TestDriftHashesIncludeSteps(t *testing.T) {
	const dir = "order-payment-app/spec"
	base := driftHashesIn(t, dir, nil)
	changed := func(edit func(string) string) []string {
		got := driftHashesIn(t, dir, edit)
		var out []string
		for name, h := range base {
			if got[name] != h {
				out = append(out, name)
			}
		}
		sort.Strings(out)
		return out
	}
	// 支払いの失敗の表示を書き換える。ユースケースのトリガーのあとに失敗を見るscenarioのほかに、トリガーより前の手順で見るscenarioも変わる。
	// トリガーが何もしないscenario（失敗のあとに支払うボタンを押す）も、手順で失敗を見るので、変わる。
	got := changed(func(s string) string {
		return strings.Replace(s, `show "支払いを終えられなかったことと、もう1度試すボタンが表示される。支払うボタンは押せない"`, `show "支払いを終えられなかったと表示される"`, 1)
	})
	for _, name := range []string{
		"アプリ.支払い.送信状態.送信失敗",
		"注文の支払いをする.通信できずに支払えない",
		"注文の支払いをする.通信できなかったあとで支払い方法を選び直す",
		"注文の支払いをする.通信できなかったあとは支払うボタンでは送らない",
		"注文の支払いをする.もう1度試して支払う",
		"注文の支払いをする.もう1度試すと支払い済みだった",
		"注文の支払いをする.もう1度試すとカードが利用不可",
		"注文の支払いをする.もう1度試しても通信できない",
	} {
		if !contains(got, name) {
			t.Errorf("失敗の表示を書き換えて、「%s」のハッシュが変わらない。変わった項目: %v", name, got)
		}
	}
	for _, name := range got {
		if strings.Contains(name, "支払い方法を選ぶ前は") || strings.Contains(name, "注文の内容を確かめる") {
			t.Errorf("失敗の表示を通らない「%s」のハッシュが変わった", name)
		}
	}
	// describeだけを書き換えても、手順の文は変わらない。
	if got := changed(func(s string) string {
		s = strings.Replace(s, `describe "支払うボタンを押す"`, `describe "支払うを押す"`, 1)
		return strings.Replace(s, `describe "注文の確認の画面"`, `describe "注文の確認"`, 1)
	}); len(got) > 0 {
		t.Errorf("describeを書き換えて、ハッシュが変わった: %v", got)
	}
}

// 画面のprocessの中の、ほかのsystemの呼び出しも、任意のマーカーの項目になることを検証する。
// 結果を受け取るブロックを足すと、その項目のハッシュが変わる。processの呼び出しは、項目にしない。
func TestDriftScreenCalls(t *testing.T) {
	const dir = "order-payment-app/spec"
	const name = "アプリ.支払い.支払いを送る > 注文サーバー.注文の代金を支払う"
	base := driftHashesIn(t, dir, nil)
	if len(base[name]) != 6 {
		t.Fatalf("項目「%s」が無い", name)
	}
	if _, ok := base["アプリ.注文確認.読み込み直す > 読み込む"]; ok {
		t.Errorf("processの呼び出しが、項目になっている")
	}
	got := driftHashesIn(t, dir, func(s string) string {
		s = strings.Replace(s, "    result 支払い済み\n", "    result 支払い済み\n    result 確認待ちになった\n", 1)
		return strings.Replace(s, "        when result 支払い済み { }\n", "        when result 支払い済み { }\n        when result 確認待ちになった { }\n", 1)
	})
	if got[name] == base[name] {
		t.Errorf("結果を受け取るブロックを足して、項目「%s」のハッシュが変わらない", name)
	}
	m := BuildForDrift(loadSampleFiles(t, dir, nil))
	for _, it := range m.DriftItems() {
		if it.Name == name && it.Required {
			t.Errorf("呼び出しの項目が、必須になっている")
		}
	}
}

// 範囲を絞ったときは、その範囲のテスト仕様書にテストケースがあるscenarioだけに、マーカーを求める。
// サーバーから見ると、呼び出しが届かなかった経路と、応答が届かなかった経路だけのscenarioは、テストケースが無い。
func TestDriftScenariosInScope(t *testing.T) {
	paths, _ := filepath.Glob("../../samples/meeting-room/change/spec/*.furumospec")
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		f, errs := syntax.Parse(filepath.Base(p), string(data))
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		files = append(files, f)
	}
	names := func(scope ...string) map[string]bool {
		m := BuildForDrift(files)
		if err := m.SetScope(scope); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, it := range m.DriftItems() {
			out[it.Name] = true
		}
		return out
	}
	srv := names("予約サーバー")
	for _, name := range []string{"会議室の空きを見る.起動したが空きを読み込めない", "予約を取り消す.通信できずに予約を取り消せない"} {
		if srv[name] {
			t.Errorf("サーバーから見るときに、テストケースの無い %q にマーカーを求めている", name)
		}
	}
	for _, name := range []string{"予約を取り消す.社員が予約を取り消す", "会議室の空きを見る.起動して空きの一覧を見る"} {
		if !srv[name] {
			t.Errorf("サーバーから見るときに、テストケースのある %q にマーカーを求めていない", name)
		}
	}
	// 範囲を絞らないときは、全部に求める。
	all := names()
	for _, name := range []string{"会議室の空きを見る.起動したが空きを読み込めない", "予約を取り消す.通信できずに予約を取り消せない"} {
		if !all[name] {
			t.Errorf("全体で見るときに、%q にマーカーを求めていない", name)
		}
	}
}

// scenario のハッシュの経路の条件は、case で絞った値で比べる。when に値を足して1つにまとめても、
// 事前条件と返す誤りが変わらない scenario は、報告しない。
func TestDriftNarrowedCondition(t *testing.T) {
	const before = `shape 中 { }
system 窓口 as 中 { }
system サーバー as 中 {
  entity 注文 { state 状況: 受付 { describe "受け付けた" } | 請求中 { describe "請求している"; external "x" } | 保留中 { describe "保留している"; external "y" } }
  entry 払う query by 窓口 {
    given 注文: 注文 "払う注文"
    when 注文.状況 is 受付 { result 払える }
    when 注文.状況 is 請求中 { fail 途中 }
    when 注文.状況 is 保留中 { fail 保留 }
  }
}
usecase 払う { from サーバー.払う
  case 注文.状況 is 受付 { scenario 払う }
  case 注文.状況 is 請求中 { scenario 途中 }
  case 注文.状況 is 保留中 { scenario 保留 }
}
`
	after := strings.Replace(before, "when 注文.状況 is 請求中 { fail 途中 }\n    when 注文.状況 is 保留中 { fail 保留 }", "when 注文.状況 is 請求中 | 保留中 { fail 途中 }", 1)
	hashes := func(src string) map[string]string {
		f, errs := syntax.Parse("a.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		out := map[string]string{}
		for _, it := range BuildForDrift([]*syntax.File{f}).DriftItems() {
			out[it.Name] = it.Hash
		}
		return out
	}
	b, a := hashes(before), hashes(after)
	if b["払う.途中"] == "" || b["払う.途中"] != a["払う.途中"] {
		t.Errorf("事前条件も返す誤りも変わらない scenario を、変わったと数えた: %q → %q", b["払う.途中"], a["払う.途中"])
	}
	if b["払う.保留"] == a["払う.保留"] {
		t.Errorf("返す誤りが変わった scenario を、変わっていないと数えた")
	}
}
