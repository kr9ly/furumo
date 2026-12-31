package model

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// 前の手順の値をつないだ表の行を、表に出た値だけから確かめる。行の「最初:」の値に、手順が作るレコードの値を足し、
// 消すレコードを除いて、トリガーの時点の集合を作る。その集合が、テスト条件の欄の文と、テストケースの分岐の条件を満たすか。
// 題材の条件を、この検査の中に書き直すので、値を解く処理を通らない。

type rowSets struct {
	use, booking []int // 「社員の利用」の回数と、「社員の予約」の時間
}

func sum(xs []int) (n int) {
	for _, x := range xs {
		n += x
	}
	return n
}

// 集合の列の値。removed は、手順が消すレコードの組（名前が付く）。
func cellValues(t *testing.T, cell string) (kept []int) {
	t.Helper()
	if cell == "0件" || cell == "-" {
		return nil
	}
	rest := regexp.MustCompile(`\(「[^」]+」\d+\)`).ReplaceAllString(cell, "")
	for _, m := range regexp.MustCompile(`\((\d+)\)`).FindAllStringSubmatch(rest, -1) {
		n, _ := strconv.Atoi(m[1])
		kept = append(kept, n)
	}
	if len(kept) == 0 && strings.TrimSpace(rest) != "" {
		t.Fatalf("読めない値: %q", cell)
	}
	return kept
}

var rowTexts = []struct {
	re    *regexp.Regexp
	holds func(rowSets, []string) bool
}{
	{regexp.MustCompile(`^「社員の(予約|利用)」の(?:時間|回数)の合計が(\d+)$`), func(s rowSets, m []string) bool { n, _ := strconv.Atoi(m[2]); return sum(s.of(m[1])) == n }},
	{regexp.MustCompile(`^「社員の(予約|利用)」に、(?:時間|回数)が(\d+)の(?:予約|利用)が1件以上ある$`), func(s rowSets, m []string) bool { n, _ := strconv.Atoi(m[2]); return slices.Contains(s.of(m[1]), n) }},
	{regexp.MustCompile(`^「社員の(予約|利用)」が(\d+)件$`), func(s rowSets, m []string) bool { n, _ := strconv.Atoi(m[2]); return len(s.of(m[1])) == n }},
}

func (s rowSets) of(name string) []int {
	if name == "利用" {
		return s.use
	}
	return s.booking
}

func TestChainSetRowsHold(t *testing.T) {
	sumBooking := func(s rowSets) bool { return sum(s.booking) < 8 }
	both := func(s rowSets) bool { return sum(s.use) >= 1 && sum(s.booking) < 8 }
	for _, c := range []struct {
		dir   string
		made  func(input []int) []int // 手順1が作る予約の時間
		first func(rowSets) bool      // 番号1（追加できる）の分岐の条件。番号2は、その否定
	}{
		{"chainsetcreatevalue", func([]int) []int { return []int{2} }, sumBooking},
		{"chainsettwosums", func([]int) []int { return []int{2} }, both},
		{"chainsettwoconds", func([]int) []int { return []int{2} }, func(s rowSets) bool { return sumBooking(s) && len(s.booking) < 3 }},
		{"chainsettwoinput", func(in []int) []int { return in }, both},
		{"chainsetdelete", func([]int) []int { return nil }, sumBooking},
		{"chainsetdeletetwosums", func([]int) []int { return nil }, both},
		{"chainsetdeletestate", func([]int) []int { return nil }, sumBooking},
		{"chainsetremove", func([]int) []int { return nil }, sumBooking},
	} {
		t.Run(c.dir, func(t *testing.T) {
			doc := renderChainSetDir(t, "testdata/"+c.dir)
			// 関連端の集合の題材は、集合と項目の呼び名を、予約の題材のものに読み替える
			doc = strings.NewReplacer("「調べる社員」のグループ", "「社員の予約」", "人数", "時間", "のグループが1件", "の予約が1件").Replace(doc)
			var head []string
			rows := 0
			for _, line := range strings.Split(doc, "\n") {
				if !strings.HasPrefix(line, "|") {
					head = nil
					continue
				}
				cells := strings.Split(strings.Trim(line, "|"), "|")
				for i := range cells {
					cells[i] = strings.TrimSpace(cells[i])
				}
				if head == nil {
					if cells[0] == "番号" {
						head = cells
					}
					continue
				}
				if strings.HasPrefix(cells[0], "-") {
					continue
				}
				var s rowSets
				var input []int
				chained := false
				for i, h := range head {
					switch {
					case strings.HasPrefix(h, "最初: 「社員の利用」"):
						s.use, chained = cellValues(t, cells[i]), true
					case strings.HasPrefix(h, "最初: 「社員の予約」"):
						s.booking, chained = cellValues(t, cells[i]), true
					case h == "手順1: 希望する時間":
						n, err := strconv.Atoi(cells[i])
						if err != nil {
							t.Fatalf("読めない値: %q", cells[i])
						}
						input = []int{n}
					}
				}
				if !chained {
					continue
				}
				rows++
				// 番号2の行で「-」の集合は、結果を変えないので、条件を調べない
				s.booking = append(s.booking, c.made(input)...)
				if first := c.first(s); first != (cells[0] == "1") {
					t.Errorf("番号%sの分岐の条件に合わない（%+v）: %s", cells[0], s, line)
				}
				for _, text := range strings.Split(cells[2], "。") {
					known := false
					for _, r := range rowTexts {
						if m := r.re.FindStringSubmatch(text); m != nil {
							known = true
							if !r.holds(s, m) {
								t.Errorf("%q が成り立たない（%+v）: %s", text, s, line)
							}
						}
					}
					if !known {
						t.Errorf("読めない条件 %q: %s", text, line)
					}
				}
			}
			if rows == 0 {
				t.Errorf("つないだ行が無い:\n%s", doc)
			}
		})
	}
}

// 作るレコードの値を、同じ操作の after が合計で書く（条件を読むブロックと、after を書くブロックが別でもつなぐ）。
// 行ごとに、手順1が作る注文の合計（明細の数量の和）を足して、テスト条件に合うかを確かめる。
func TestChainSetAfterSumRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetaftersum")
	const head = "| 番号 | ID | テスト条件 | 最初: 会員が「ログインしている会員」で出荷が「未出荷」の注文（合計） | 最初: カートが「注文するカート」の明細（数量） |"
	_, table, found := strings.Cut(doc, head)
	if !found {
		t.Fatalf("つないだ表が無い:\n%s", doc)
	}
	seen := 0
	for _, line := range strings.Split(table, "\n")[2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		text := cells[2]
		// 前の手順の条件だけの行（集合の欄が「-」）は、出さない。件数と合計で結果が変わる
		if text == "-" {
			t.Errorf("条件の無い行がある: %s", line)
			continue
		}
		seen++
		orders := append(cellValues(t, cells[3]), sum(cellValues(t, cells[4])))
		// この表のテストケースは「個別に発送する」
		if len(orders) >= 2 && sum(orders) >= 3000 {
			t.Errorf("分岐の条件に合わない（%v）: %s", orders, line)
		}
		holds := false
		switch {
		case strings.HasSuffix(text, "の注文が1件"):
			holds = len(orders) == 1
		case strings.HasSuffix(text, "の合計の合計が2999"):
			holds = sum(orders) == 2999
		}
		if !holds {
			t.Errorf("テスト条件に合わない（%v）: %s", orders, line)
		}
	}
	// 合計が0の注文の行は、同じ節の、前の手順の無いテストケースの表にある
	if seen != 2 {
		t.Errorf("行が%d件:\n%s", seen, table)
	}
	// つながない操作（取り下げる）の表に、ほかのまとまりの after の期待値を出さない
	if strings.Contains(doc, "期待値: 合計") {
		t.Errorf("取り込まないまとまりの期待値が出た:\n%s", doc)
	}
}
