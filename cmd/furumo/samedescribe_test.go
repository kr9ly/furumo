package main

import (
	"bytes"
	"strings"
	"testing"
)

// 1本の経路の中の同じ名前の given は同じレコードなので、説明が2つあれば、経路で先に読んだ entry の説明で呼ぶ。
// 会議室の予約の変更後の見本は、予約する entry が「予約する社員」、調べる entry が「予約を調べる社員」と書く。
func TestSameRecordHasOneDescription(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-no-cache", "../../samples/meeting-room/change/spec"}, &out, &errOut); code != 0 {
		t.Fatalf("終了コード %d: %s", code, errOut.String())
	}
	if strings.Contains(out.String(), "予約を調べる社員") {
		t.Errorf("同じレコードを、あとの entry の説明で呼んでいる:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "「予約する社員」が存在する") {
		t.Errorf("先に読んだ entry の説明が無い:\n%s", out.String())
	}
}
