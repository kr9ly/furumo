package model

import (
	"reflect"
	"testing"
)

// 手順の行の見えるものは、同じ行の中で1度出た文を、もう1度書かない（ユースケースのトリガーの行と同じ）。
func TestStepShowsOnce(t *testing.T) {
	s := stepState{lines: (*lineList)(nil).add(stepLine{Text: "商品を選ぶ"})}
	s.show("遷移する", "読み込み中と表示される", "ボタンは表示されない")
	s.show("読み込み中と表示される", "ボタンは表示されない", "説明が表示される")
	want := []string{"遷移する", "読み込み中と表示される", "ボタンは表示されない", "説明が表示される"}
	if got := s.lines.slice()[0].Shows; !reflect.DeepEqual(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// 見えるものを書くと、最後の操作の行から後ろを写し直す。写した元の状態の行と、後ろの結果の行は変わらない。
func TestStepShowsShared(t *testing.T) {
	base := stepState{lines: (*lineList)(nil).add(stepLine{Text: "開く"}, stepLine{Text: "選ぶ"}, stepLine{Text: "失敗する", Note: true})}
	s := base.clone()
	s.show("一覧が表示される")
	got := s.lines.slice()
	if len(got) != 3 || got[0].Text != "開く" || got[2].Text != "失敗する" || !got[2].Note {
		t.Fatalf("行の並びが変わった: %+v", got)
	}
	if want := []string{"一覧が表示される"}; !reflect.DeepEqual(got[1].Shows, want) {
		t.Errorf("%q, want %q", got[1].Shows, want)
	}
	if shows := base.lines.slice()[1].Shows; shows != nil {
		t.Errorf("写した元の行が変わった: %q", shows)
	}
}
