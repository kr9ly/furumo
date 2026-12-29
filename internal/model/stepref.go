package model

import (
	"strconv"
	"strings"
)

// テスト仕様書の文の中の、手順の番号（2026-12-29）。testCaseRows は、入力欄に値を入れる行を最後に差し込み、手順の番号を振り直す。
// 文を作る所では、振り直したあとの番号がまだ決まらないので、番号を目印で囲んで書き、testCaseRows が返す前に、差し替える。
// 前は、差し込んだあとに、文の中の「手順」に数字が続く所を全部読み替えていた。describe に書いた「手順3」も読み替わった。
//
// 目印は、文書に出る文字を持たない制御文字。testCaseRows の外に出ることは無い。
const (
	stepRefOpen  = '\x02'
	stepRefClose = '\x03'
)

// 手順の番号 n（1から）を、目印で囲んで返す。文には「手順」と並べて書く（「手順%sで始めた」）。
func stepRefText(n int) string {
	return string(stepRefOpen) + strconv.Itoa(n) + string(stepRefClose)
}

// 文の中の目印を、番号に差し替える。to は、差し込む前の番号から、あとの番号への対応（添字は前の番号から1を引いたもの）。
// nil か、範囲の外の番号なら、同じ番号に戻す。
func resolveStepRefs(text string, to []int) string {
	if strings.IndexByte(text, stepRefOpen) < 0 {
		return text
	}
	var b strings.Builder
	for {
		i := strings.IndexByte(text, stepRefOpen)
		if i < 0 {
			b.WriteString(text)
			return b.String()
		}
		j := strings.IndexByte(text[i:], stepRefClose)
		if j < 0 {
			b.WriteString(text)
			return b.String()
		}
		b.WriteString(text[:i])
		num := text[i+1 : i+j]
		if n, err := strconv.Atoi(num); err == nil && n >= 1 && n <= len(to) {
			num = strconv.Itoa(to[n-1])
		}
		b.WriteString(num)
		text = text[i+j+1:]
	}
}

// 差し込む前の行の番号 row（0から）の、差し込んだあとの行の番号。to は resolveStepRefs と同じ対応。
// 最後の行より後ろの番号は、最後の行からの差を保つ（差し込む行は、どれも、ある手順の前に入る）。
func renumRow(row int, to []int) int {
	switch {
	case to == nil || row < 0:
		return row
	case row < len(to):
		return to[row] - 1
	default:
		return to[len(to)-1] - 1 + row - (len(to) - 1)
	}
}
