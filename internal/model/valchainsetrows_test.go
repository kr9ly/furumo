package model

import (
	"fmt"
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
	// 件数だけの欄。「（「…」を含む）」のレコードは、手順が消すので、トリガーの時点の件数から引く
	if m := regexp.MustCompile(`^(\d+)件(?:（(.+)を含む）)?$`).FindStringSubmatch(cell); m != nil {
		n, _ := strconv.Atoi(m[1])
		if m[2] != "" {
			n -= strings.Count(m[2], "「")
		}
		return make([]int, n)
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
		{"chainsetquant", func([]int) []int { return []int{2} }, func(s rowSets) bool { return !slices.ContainsFunc(s.booking, func(n int) bool { return n >= 8 }) }},
		{"chainsetboth", func([]int) []int { return []int{2} }, sumBooking},
		{"chainsetdeletecountonly", func([]int) []int { return nil }, func(s rowSets) bool { return len(s.booking) < 3 }},
		{"chainsetcreatecount", func([]int) []int { return []int{0} }, func(s rowSets) bool { return len(s.booking) < 3 }},
		{"chainsetdeletecount", func([]int) []int { return nil }, func(s rowSets) bool { return len(s.booking) < 3 }},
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
	_, cancel, _ := strings.Cut(doc, "\n## 2. 取り下げる")
	cancel, _, _ = strings.Cut(cancel, "\n## 3. ")
	if strings.Contains(cancel, "期待値: 合計") {
		t.Errorf("取り込まないまとまりの期待値が出た:\n%s", cancel)
	}
	// 作るレコードに after が書く合計は、期待値の列に出す
	if !strings.Contains(doc, "| 期待値: 「確定した注文」の合計 |") {
		t.Errorf("合計の期待値の列が無い:\n%s", doc)
	}
}

// 作るレコードの値を文が書かないときは、その値が範囲の中の何であっても成り立つ行だけを出す。表に出た行を、値を
// 範囲の全部の値に変えて確かめる。
func TestChainSetUnwrittenRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetunwritten")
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
		i := slices.IndexFunc(head, func(h string) bool { return strings.HasPrefix(h, "最初: 「社員の予約」") })
		if i < 0 {
			continue
		}
		rows++
		for made := 1; made <= 8; made++ {
			s := rowSets{booking: append(cellValues(t, cells[i]), made)}
			if first := sum(s.booking) < 8; first != (cells[0] == "1") {
				t.Errorf("作る値が%dのとき、分岐の条件に合わない: %s", made, line)
			}
			for _, text := range strings.Split(cells[2], "。") {
				known := false
				for _, r := range rowTexts {
					if m := r.re.FindStringSubmatch(text); m != nil {
						known = true
						if !r.holds(s, m) {
							t.Errorf("作る値が%dのとき、%q が成り立たない: %s", made, text, line)
						}
					}
				}
				if !known {
					t.Errorf("読めない条件 %q: %s", text, line)
				}
			}
		}
	}
	if rows != 2 {
		t.Errorf("行が%d件:\n%s", rows, doc)
	}
	if want := "行を出していない。テストケース: 1"; !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	var got []string
	for _, g := range loadDirFiles(t, "testdata/chainsetunwritten").E2EValueGaps() {
		got = append(got, fmt.Sprintf("%s %d %t %s", g.Case, g.Step, g.Unsolved, g.Value))
	}
	wantGaps := []string{"1 1 true ", "2 1 true 「社員の予約」の時間の合計が8"}
	if !slices.Equal(got, wantGaps) {
		t.Errorf("coverage の報告: %q", got)
	}
}

// 手順が作った注文を、トリガーの1件の given「取り下げる注文」が受け取る。行ごとに、手順1が作る注文の合計（明細の
// 金額の和）を求めて、「手順1のあと:」の値と、テスト条件と、テストケースの分岐の条件を確かめる。
// chaingiventwo は、同じ手順が注文を2件作り、after がもう1件の合計を500にする。
func TestChainReceivedGivenRowsHold(t *testing.T) {
	for _, c := range []struct {
		dir, first string // first は、取り下げる側の番号
		others     []int  // 手順1が作る、ほかの注文の合計
		rows       int
	}{
		{"chaingiven", "3", nil, 6},
		{"chaingiventwo", "3", []int{500}, 6},
	} {
		t.Run(c.dir, func(t *testing.T) { receivedGivenRows(t, c.dir, c.first, c.others, c.rows) })
	}
}

func receivedGivenRows(t *testing.T, dir, firstNum string, others []int, rows int) {
	doc := renderChainSetDir(t, "testdata/"+dir)
	_, table, found := strings.Cut(doc, "| 番号 | ID | テスト条件 | 最初: 会員が「ログインしている会員」で出荷が「未出荷」の注文（合計） | 最初: カートが「注文するカート」の明細（金額） | 手順1のあと: 「取り下げる注文」の合計 |")
	if !found {
		t.Fatalf("つないだ表が無い:\n%s", doc)
	}
	const set = "会員が「ログインしている会員」で出荷が「未出荷」の注文"
	seen := 0
	for _, line := range strings.Split(table, "\n")[2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if cells[5] == "-" { // 「取り下げる注文」を読まない行
			continue
		}
		seen++
		made := sum(cellValues(t, cells[4]))
		if cells[5] != strconv.Itoa(made) {
			t.Errorf("作る注文の合計は%d: %s", made, line)
		}
		orders := append(append(cellValues(t, cells[3]), made), others...)
		first := slices.ContainsFunc(orders, func(n int) bool { return n >= 5000 }) || made < 1000
		if first != (cells[0] == firstNum) {
			t.Errorf("番号%sの分岐の条件に合わない（%v）: %s", cells[0], orders, line)
		}
		for _, text := range strings.Split(cells[2], "。") {
			var holds bool
			var n int
			switch {
			case text == set+"に「取り下げる注文」が含まれる":
				holds = true
			case strings.HasPrefix(text, set+"に、合計が"):
				fmt.Sscanf(strings.TrimPrefix(text, set+"に、合計が"), "%d", &n)
				holds = slices.Contains(orders, n)
			case strings.HasPrefix(text, "「取り下げる注文」の合計が"):
				fmt.Sscanf(strings.TrimPrefix(text, "「取り下げる注文」の合計が"), "%d", &n)
				holds = made == n
			}
			if !holds {
				t.Errorf("%q が成り立たない（%v）: %s", text, orders, line)
			}
		}
	}
	if seen != rows {
		t.Errorf("行が%d件:\n%s", seen, table)
	}
	// 2件作る題材の、番号1-2と2-2の行は、つながない
	if others == nil && (strings.Contains(doc, "手順のあいだで同じ注文の値か決まらない") || strings.Contains(doc, "手順1が注文を作成するので")) {
		t.Errorf("つないでいない文が出た:\n%s", doc)
	}
}

// ブロックの外で宣言した item を create の { } に書いた値も使う。条件がこの item を、given の名前を付けた項目と、
// 集合の中の項目でだけ読む。
func TestChainCreateValueOutsideBlock(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chaingivenconst")
	rows := rowsAfter(t, doc, "| 番号 | ID | テスト条件 | 最初: "+unshipped+"（合計） | 最初: カートが「注文するカート」の明細 | 手順1のあと: 「取り下げる注文」の合計 |")
	// 番号3は取り下げる、番号4は取り下げできない。手順1が作る注文の合計は、create に書いた700
	const made = 700
	for _, cells := range rows {
		if cells[0] == "4" {
			// 700は1000より小さいので、番号4の分岐には、どの集合でも到達しない
			if cells[2] != "実行不可能" {
				t.Errorf("番号4の行: %v", cells)
			}
			continue
		}
		orders := append(allCellValues(cells[3]), made)
		if !slices.ContainsFunc(orders, func(n int) bool { return n >= 5000 }) && made >= 1000 {
			t.Errorf("分岐の条件に合わない（%v）: %v", orders, cells)
		}
		if cells[5] != strconv.Itoa(made) {
			t.Errorf("作る注文の合計は%d: %v", made, cells)
		}
		for _, text := range strings.Split(cells[2], "。") {
			if text != unshipped+"に「取り下げる注文」が含まれる" {
				t.Errorf("読めない条件 %q: %v", text, cells)
			}
		}
	}
	if len(rows) != 2 {
		t.Errorf("行が%d件:\n%s", len(rows), doc)
	}
}

// どのブロックの条件も読まない、ブロックの外の item を create の { } に書いた値は、ブロックの中に書いたときと同じに、
// テストデータの期待値の列に出す。
func TestCreateValueNoBlockReads(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/bornunread")
	for _, want := range []string{"| 期待値: 「作る予約」の料金 | 期待値: 「作る予約」の泊数 |", "| 1 | 1-a | 残りが1 | 1 | - | 3 | 500 | 3 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 手順が作った注文の合計を書かないときは、テストする人が指定できない。行は、その合計が何であっても成り立つものだけを
// 出す。表に出た行を、合計を範囲の中の値に変えて確かめる。
func TestChainReceivedUnwrittenRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chaingivenunwritten")
	const set = "会員が「ログインしている会員」で出荷が「未出荷」の注文"
	_, table, found := strings.Cut(doc, "| 番号 | ID | テスト条件 | 最初: "+set+"（合計） |")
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
		seen++
		for _, made := range []int{0, 999, 1000, 4999, 5000, 100000} {
			orders := append(cellValues(t, cells[3]), made)
			if !slices.ContainsFunc(orders, func(n int) bool { return n >= 5000 }) && made >= 1000 {
				t.Errorf("作る値が%dのとき、分岐の条件に合わない: %s", made, line)
			}
			for _, text := range strings.Split(cells[2], "。") {
				var n int
				switch {
				case text == set+"に「取り下げる注文」が含まれる":
				case strings.HasPrefix(text, set+"に、合計が"):
					fmt.Sscanf(strings.TrimPrefix(text, set+"に、合計が"), "%d", &n)
					if !slices.Contains(orders, n) {
						t.Errorf("作る値が%dのとき、%q が成り立たない: %s", made, text, line)
					}
				default:
					t.Errorf("読めない条件 %q: %s", text, line)
				}
			}
		}
	}
	if seen != 1 {
		t.Errorf("行が%d件:\n%s", seen, table)
	}
	if strings.Contains(doc, "手順1のあと: ") || strings.Contains(doc, "| 「取り下げる注文」の合計 |") {
		t.Errorf("指定できない値の列が出た:\n%s", doc)
	}
}

// 表の、head で始まる見出しの行のあとの行。
func rowsAfter(t *testing.T, doc, head string) [][]string {
	t.Helper()
	_, table, found := strings.Cut(doc, head)
	if !found {
		t.Fatalf("表が無い（%s）:\n%s", head, doc)
	}
	var out [][]string
	for _, line := range strings.Split(table, "\n")[2:] {
		if !strings.HasPrefix(line, "|") {
			break
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		out = append(out, cells)
	}
	return out
}

// 集合の欄の、組の名前が付く値も含めた全部の値。
func allCellValues(cell string) (out []int) {
	for _, m := range regexp.MustCompile(`\((?:「[^」]+」)?(\d+)\)`).FindAllStringSubmatch(cell, -1) {
		n, _ := strconv.Atoi(m[1])
		out = append(out, n)
	}
	return out
}

const unshipped = "会員が「ログインしている会員」で出荷が「未出荷」の注文"

// 件数、合計の合計、値が1件以上ある、の文が、集合 orders で成り立つか。
func ordersTextHolds(t *testing.T, text string, orders []int) bool {
	t.Helper()
	var n int
	rest := strings.TrimPrefix(text, unshipped)
	switch {
	case strings.HasPrefix(rest, "の合計の合計が"):
		fmt.Sscanf(strings.TrimPrefix(rest, "の合計の合計が"), "%d", &n)
		return sum(orders) == n
	case strings.HasPrefix(rest, "に、合計が"):
		fmt.Sscanf(strings.TrimPrefix(rest, "に、合計が"), "%d", &n)
		return slices.Contains(orders, n)
	case strings.HasSuffix(rest, "件"):
		fmt.Sscanf(strings.TrimPrefix(rest, "が"), "%d", &n)
		return len(orders) == n
	}
	t.Errorf("読めない条件 %q", text)
	return false
}

// 作るレコードの合計を after が明細の数量の和で書く題材。手順1が作る注文を足して確かめる。
func TestChainSetAfterRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainsetafter")
	rows := rowsAfter(t, doc, "| 番号 | ID | テスト条件 | 最初: "+unshipped+"（合計） | 最初: カートが「注文するカート」の明細（数量） |")
	for _, cells := range rows {
		orders := append(allCellValues(cells[3]), sum(allCellValues(cells[4])))
		if len(orders) >= 2 && sum(orders) >= 3000 {
			t.Errorf("分岐の条件に合わない（%v）: %v", orders, cells)
		}
		for _, text := range strings.Split(cells[2], "。") {
			if !ordersTextHolds(t, text, orders) {
				t.Errorf("%q が成り立たない（%v）", text, orders)
			}
		}
	}
	if len(rows) != 2 {
		t.Errorf("行が%d件", len(rows))
	}
}

// 前の手順が集合を変えない題材。表の値だけで、分岐の条件とテスト条件が成り立つ。
func TestChainSetUnchangedRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chainset")
	rows := rowsAfter(t, doc, "| 番号 | ID | テスト条件 | 最初: "+unshipped+"（合計） | 最初: 会員がほかの会員で出荷が「未出荷」の注文（合計） |")
	for _, cells := range rows {
		orders := allCellValues(cells[3])
		given := givenInSet(t, cells[3])
		// このテストケースは番号4の「取り下げできない」
		if slices.ContainsFunc(orders, func(n int) bool { return n >= 5000 }) || given < 1000 {
			t.Errorf("分岐の条件に合わない: %v", cells)
		}
		for _, text := range strings.Split(cells[2], "。") {
			if v, ok := strings.CutPrefix(text, "「取り下げる注文」の合計が"); ok {
				if v != strconv.Itoa(given) {
					t.Errorf("%q が成り立たない: %v", text, cells)
				}
			} else if !ordersTextHolds(t, text, orders) {
				t.Errorf("%q が成り立たない（%v）", text, orders)
			}
		}
	}
	if len(rows) != 2 {
		t.Errorf("行が%d件", len(rows))
	}
}

// 取り下げる注文が、手順1が作る注文と別の、準備する注文。集合の欄の組に名前が付き、「手順2:」の値と同じ。手順1が
// 作る注文の合計は、明細の金額の和。
func TestChainPreparedGivenRowsHold(t *testing.T) {
	doc := renderChainSetDir(t, "testdata/chaingivennew")
	rows := rowsAfter(t, doc, "| 番号 | ID | テスト条件 | 最初: "+unshipped+"（合計） | 最初: カートが「注文するカート」の明細（金額） | 最初: 会員がほかの会員で出荷が「未出荷」の注文（合計） |")
	for _, cells := range rows {
		made := sum(allCellValues(cells[4]))
		given := givenInSet(t, cells[3])
		orders := append(allCellValues(cells[3]), made)
		first := slices.ContainsFunc(orders, func(n int) bool { return n >= 5000 }) || given < 1000
		// 番号3は取り下げる、番号4は取り下げできない
		if first != (cells[0] == "3") {
			t.Errorf("番号%sの分岐の条件に合わない（%v）: %v", cells[0], orders, cells)
		}
		for _, text := range strings.Split(cells[2], "。") {
			if v, ok := strings.CutPrefix(text, "「取り下げる注文」の合計が"); ok {
				if v != strconv.Itoa(given) {
					t.Errorf("%q が成り立たない: %v", text, cells)
				}
			} else if !ordersTextHolds(t, text, orders) {
				t.Errorf("%q が成り立たない（%v）", text, orders)
			}
		}
	}
	if len(rows) != 6 {
		t.Errorf("行が%d件:\n%s", len(rows), doc)
	}
}

// 集合の欄の、「取り下げる注文」の組の値。
func givenInSet(t *testing.T, cell string) int {
	t.Helper()
	m := regexp.MustCompile(`\(「取り下げる注文」(\d+)\)`).FindStringSubmatch(cell)
	if m == nil {
		t.Errorf("準備する注文が集合に無い: %q", cell)
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}
