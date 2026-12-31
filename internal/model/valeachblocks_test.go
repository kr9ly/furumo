package model

import (
	"strings"
	"testing"
)

// 1つの操作が2つの値のブロックを読むとき、片方のブロックの行は、もう片方の集合の値を決めない。その欄は「-」にする
// （空の欄は、環境で決まる境界の値）。作らない経路の行の、create [*] の期待値の欄も「-」。
func TestCreateEachUnreadCells(t *testing.T) {
	doc := renderValueTests(t, loadDirFiles(t, "testdata/eachblocks"))
	rows := 0
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "| 1 |") && !strings.HasPrefix(line, "| 2 |") && !strings.HasPrefix(line, "| 3 |") {
			continue
		}
		rows++
		if strings.Contains(line, "|  | -") || strings.HasSuffix(line, "|  |") {
			t.Errorf("空の欄がある: %s", line)
		}
		if strings.HasPrefix(line, "| 3 |") && strings.Contains(line, "4)") && !strings.HasSuffix(line, "| - |") {
			t.Errorf("作らない経路の行に期待値がある: %s", line)
		}
	}
	if rows == 0 || !strings.Contains(doc, "| (5) | - | - | - | (5) |") {
		t.Errorf("行が無い:\n%s", doc)
	}
}
