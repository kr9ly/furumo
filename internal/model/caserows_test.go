package model

import (
	"reflect"
	"testing"
)

// 事後条件のセルが、行の区切りで行の数に分けてあれば、行ごとに置く。そうでなければ、最後の行に置く。
func TestCaseRowsState(t *testing.T) {
	pre := "前1" + rowSep + "" + rowSep + "前3"
	action := "1. 起動する" + rowSep + "2. 送る" + rowSep + "3. やめる"
	expect := "画面" + rowSep + "送信中" + rowSep + "やめた"
	got := caseRows("1", "やめる", pre, action, expect, ""+rowSep+"写真を保存した"+rowSep+"変わらない")
	want := [][]string{
		{"1", "やめる", "前1", "1. 起動する", "画面", ""},
		{"", "やめる", "", "2. 送る", "送信中", "写真を保存した"},
		{"", "やめる", "前3", "3. やめる", "やめた", "変わらない"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("行ごとの事後条件:\n got %q\nwant %q", got, want)
	}
	got = caseRows("1", "やめる", pre, action, expect, "変わらない")
	want[1][5], want[2][5] = "", "変わらない"
	if !reflect.DeepEqual(got, want) {
		t.Errorf("最後の行の事後条件:\n got %q\nwant %q", got, want)
	}
}
