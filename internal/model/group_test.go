package model

import (
	"reflect"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 会議室の見本の usecase を、2つの group に分けて囲む。予約の group は、2つのブロックに分けて書く。
func groupedMeetingRoom(src string) string {
	if !strings.HasPrefix(src, "usecase ") {
		return src
	}
	i := strings.Index(src, "\nusecase 会議室の空きを見る")
	j := strings.Index(src, "\nusecase 予約をやめる")
	return "group 予約 {\n  describe \"会議室を予約して、やめる\"\n" + src[:i] + "\n}\n" +
		"group 空き {\n  describe \"空きを見る\"\n" + src[i:j] + "\n}\n" +
		"group 予約 {\n" + src[j:] + "\n}\n"
}

func TestGroupChecks(t *testing.T) {
	const head = `actor 人
shape 端末 { }
system A as 端末 {
  on 押す by 人 { describe "押す"; go replace 画面 }
  screen 画面 { describe "画面"; show "見える"; on 閉じる by 人 { go exit } }
}
`
	tests := []struct {
		name, src, want string
	}{
		{"group に入っていない usecase", head + `group G { usecase U1 by 人 { from A.押す; scenario 押す } }
usecase U2 by 人 { from A.押す; scenario 押す2 }`, `usecase "U2" is not in any group`},
		{"describe の食い違い", head + `group G { describe "一"; usecase U1 by 人 { from A.押す; scenario 押す } }
group G { describe "二" }`, `group "G" already has a different describe`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var msgs []string
			for _, d := range build(t, tt.src) {
				msgs = append(msgs, d.Msg)
			}
			if !strings.Contains(strings.Join(msgs, "\n"), tt.want) {
				t.Errorf("%q が出ない: %v", tt.want, msgs)
			}
		})
	}
	// 同じ describe を2つのブロックに書くのは、食い違いではない。group の入れ子は、構文のエラー。
	if diags := build(t, head+`group G { describe "一"; usecase U1 by 人 { from A.押す; scenario 押す } }
group G { describe "一" }`); len(diags) > 0 {
		t.Errorf("エラーが出る: %v", diags)
	}
	if _, errs := syntax.Parse("a.furumospec", `group G { group H { } }`); len(errs) == 0 || !strings.Contains(errs[0].Msg, "group cannot be written inside group") {
		t.Errorf("入れ子の group がエラーにならない: %v", errs)
	}
}

func TestGroupSplit(t *testing.T) {
	plain := loadSample(t, "testdata/meeting-room", nil)
	m := loadSample(t, "testdata/meeting-room", groupedMeetingRoom)
	if len(m.Groups) != 2 || m.Groups[0].Name != "予約" || len(m.Groups[0].Usecases) != 2 || m.Groups[1].Describe != "空きを見る" {
		t.Fatalf("group がまとまらない: %+v", m.Groups)
	}
	if m.SplitKind("screens") || plain.SplitKind("scenario-tests") || !m.SplitKind("scenario-tests") {
		t.Errorf("分ける種類が違う")
	}
	// group が無ければ、いままでどおり1つの文書。group を書いても、分けない文書は同じ。
	for _, d := range plain.Views() {
		for _, d2 := range m.Views() {
			if d.ID == d2.ID && d.ID != "scenario-tests" && d.ID != "sequences" && !reflect.DeepEqual(d, d2) {
				t.Errorf("%s が変わる", d.ID)
			}
		}
	}
	docs := m.SplitViews("scenario-tests")
	var files []string
	for _, sd := range docs {
		files = append(files, sd.File)
	}
	if strings.Join(files, ",") != "README.md,予約.md,空き.md" {
		t.Fatalf("ファイル: %v", files)
	}
	render := func(d view.Doc) string {
		_, data, err := view.Render(d, view.Options{Table: "md", Graph: "mermaid", Seq: "mermaid"})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	index := render(docs[0].Doc)
	if !strings.Contains(index, "| [予約](予約.md) | 会議室を予約して、やめる | 2 | 6 | 7 |\n| [空き](空き.md) | 空きを見る | 1 | 4 | 5 |") {
		t.Errorf("全体の目次:\n%s", index)
	}
	body := render(docs[1].Doc)
	// group のファイルは、group を書かない場合の仕様書と同じ形で、group の usecase だけを載せる。
	// 目次は、見出しを全部、番号と一緒に載せる。シナリオの名前は、そのテストケースがある表の見出しの下に、番号なしで並べ、
	// その見出しを指す。untested は、リンクにしない。
	// 仕様書には、HTMLを入れない（番号のセルに <a id> を置いていた頃は、Markdownのまま読むと文字として見えた）。
	if strings.Contains(body, "<a") {
		t.Errorf("仕様書に、HTMLのリンクの先がある:\n%s", body)
	}
	for _, want := range []string{
		"# 予約\n\n会議室を予約して、やめる\n\nテスト対象は予約のアプリと予約のサーバー。\n\n## 目次\n\n- [1. 会議室を予約する](#1-会議室を予約する)\n  - [1.1. テストケース](#11-テストケース)\n    - [社員が会議室を予約する](#11-テストケース)\n",
		"- [2. 予約をやめる](#2-予約をやめる)\n  - [2.1. テストケース](#21-テストケース)\n    - [予約せずに一覧へ戻る](#21-テストケース)\n",
		"| 1 | 社員が会議室を予約する |",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("%q が無い:\n%s", want, body)
		}
	}
	// untested は、E2Eテストの仕様書には並べない。範囲を渡した仕様書には並べる。
	untested := "    - テスト対象外: 応答が届く前に通信が切れる状況を、テスト環境で起こせない\n"
	if strings.Contains(body, untested) {
		t.Errorf("E2Eテストの仕様書に untested がある:\n%s", body)
	}
	m.SetScope([]string{"アプリ"})
	if scoped := render(m.SplitViews("scenario-tests")[1].Doc); !strings.Contains(scoped, untested) {
		t.Errorf("アプリの側の仕様書に untested が無い:\n%s", scoped)
	}
	m.SetScope(nil)
	// 目次と本文は、group を書かない場合の仕様書の、その usecase の部分と同じ。
	whole := render(plain.testsDoc())
	i := strings.Index(whole, "\n## 1. 会議室を予約する\n")
	j := strings.Index(whole, "\n## 2. 会議室の空きを見る\n")
	if i < 0 || j < 0 || !strings.Contains(body, whole[i:j]) {
		t.Errorf("1つ目の usecase の章が、group を書かない場合と違う:\n%s", body)
	}
	// シーケンス図も、group ごとに分ける。目次は、見出しの全部を、見出しの番号で載せる。
	seq := m.SplitViews("sequences")
	if len(seq) != 3 || !strings.Contains(render(seq[1].Doc), "  - [1.1. 社員が会議室を予約する](#11-社員が会議室を予約する)") {
		t.Errorf("シーケンス図:\n%s", render(seq[1].Doc))
	}
}

// group を書いても、drift の項目の名前とハッシュは変わらない。
func TestGroupKeepsDrift(t *testing.T) {
	names := func(edit func(string) string) []string {
		var out []string
		for _, it := range BuildForDrift(loadSampleFiles(t, "meeting-room/spec", edit)).DriftItems() {
			out = append(out, it.Name+" "+it.Hash)
		}
		return out
	}
	a, b := names(nil), names(groupedMeetingRoom)
	if len(a) == 0 || !reflect.DeepEqual(a, b) {
		t.Errorf("drift の項目が変わる:\n%v\n%v", a, b)
	}
}

// group の名前は、usecase や system と同じでよい。仕様書のファイルの名前が重なるものだけ、エラー。
func TestGroupNames(t *testing.T) {
	const head = `actor 人
shape 端末 { }
system カート as 端末 { on 起動する by 人 { describe "起動する"; go replace 画面 }
  screen 画面 { describe "画面"; show "見える"; on 閉じる by 人 { go exit } } }
`
	if diags := build(t, head+`group カート { usecase カート by 人 { from カート.起動する; scenario 起動する } }`); len(diags) > 0 {
		t.Errorf("エラーが出る: %v", diags)
	}
	for src, want := range map[string]string{
		`group README { usecase U by 人 { from カート.起動する; scenario 起動する } }`: `group "README": its spec file would be README.md, which is the index file`,
		`group a/b { usecase U by 人 { from カート.起動する; scenario 起動する } }
group a_b { usecase V by 人 { from カート.起動する; scenario 起動する2 } }`: `group "a_b": its spec file would be a_b.md, the same as group "a/b"`,
	} {
		var msgs []string
		for _, d := range build(t, head+src) {
			msgs = append(msgs, d.Msg)
		}
		if !strings.Contains(strings.Join(msgs, "\n"), want) {
			t.Errorf("%q が出ない: %v", want, msgs)
		}
	}
}
