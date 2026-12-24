package model

import (
	"reflect"
	"testing"
)

// 手順の行の見えるものは、同じ行の中で1度出た文を、もう1度書かない（起点の操作の行と同じ）。
func TestStepShowsOnce(t *testing.T) {
	s := stepState{lines: []stepLine{{Text: "商品を選ぶ"}}}
	s.show("遷移する", "読み込み中と表示される", "ボタンは表示されない")
	s.show("読み込み中と表示される", "ボタンは表示されない", "説明が表示される")
	want := []string{"遷移する", "読み込み中と表示される", "ボタンは表示されない", "説明が表示される"}
	if got := s.lines[0].Shows; !reflect.DeepEqual(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
