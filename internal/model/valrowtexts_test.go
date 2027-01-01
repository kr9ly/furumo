package model

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kr9ly/furumo/internal/syntax"
	"github.com/kr9ly/furumo/internal/view"
)

// 前の手順の値を使わない表の行を、題材を選ばずに、表に出た値とテスト条件の文だけで確かめる。値を解く処理を通らない。
// 読めるのは、下の形の文で、相手が同じ表の列のもの。読めない文と、値の無い欄を比べる文は、数えるだけで確かめない。
// E2Eの表（「最初:」の列がある）は、手順のあとの値が表に無いので、この検査の対象にしない。

type textRow struct {
	head, cells []string
}

// 列の名前（中の項目の名前の括弧を除く）の欄。
func (r textRow) cell(name string) (value string, kids []string, ok bool) {
	for i, h := range r.head {
		base, inner := h, ""
		if j := strings.LastIndex(h, "（"); j > 0 && strings.HasSuffix(h, "）") {
			base, inner = h[:j], strings.TrimSuffix(h[j+len("（"):], "）")
		}
		if base == name || h == name {
			if inner != "" {
				kids = strings.Split(inner, ", ")
			}
			return r.cells[i], kids, true
		}
	}
	return "", nil, false
}

var reCountCell = regexp.MustCompile(`^(\d+)件(?:（.*を含む）)?$`)

var tupleRe = regexp.MustCompile(`\((?:「[^」]*」)?([^()「」]*)\)`)

// 集合の欄の件数と、中の項目 kid の値。値の並ぶ欄でなければ、ok が偽。
func rowSetValues(cell string, kids []string, kid string) (n int, values []string, ok bool) {
	if m := reCountCell.FindStringSubmatch(cell); m != nil {
		n, _ = strconv.Atoi(m[1])
		return n, nil, kid == ""
	}
	ms := tupleRe.FindAllStringSubmatch(cell, -1)
	if ms == nil {
		return 0, nil, false
	}
	k := slices.Index(kids, kid)
	for _, m := range ms {
		parts := strings.Split(m[1], ", ")
		if kid != "" {
			if k < 0 || k >= len(parts) {
				return 0, nil, false
			}
			values = append(values, parts[k])
		}
	}
	return len(ms), values, true
}

func scalar(s string) (int64, bool) {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n, true
	}
	if d, err := time.Parse("2006-01-02", s); err == nil {
		return d.Unix() / 86400, true
	}
	return 0, false
}

func compare(a int64, op string, b int64) bool {
	switch op {
	case "以上":
		return a >= b
	case "以下":
		return a <= b
	}
	return a == b
}

var (
	reCount   = regexp.MustCompile(`^(.+?)が(\d+)件(以上|以下)?$`)
	reNone    = regexp.MustCompile(`^(.+?)が1件も無い$`)
	reSum     = regexp.MustCompile(`^(.+)の([^の]+)の合計が(-?\d+)(以上|以下)?$`)
	reElement = regexp.MustCompile(`^(.+?)に、(.+?)が(-?[\d-]+)の[^の]+が1件(以上ある|も無い)$`)
	reConst   = regexp.MustCompile(`^(.+?)が(-?\d+(?:-\d\d-\d\d)?)(以上|以下)?$`)
	reSame    = regexp.MustCompile(`^(.+?)が(.+)と同じ$`)
	reOffset  = regexp.MustCompile(`^(.+?)が(.+)より(\d+)(日)?(大きい|小さい|後|前)$`)
	reOrder   = regexp.MustCompile(`^(.+?)が(.+)より(大きい|小さい|後|前)$`)
	reDiffer  = regexp.MustCompile(`^(.+?)が(\d+)件で、[^、]+ごとに(.+)が違う$`)
	reMember  = regexp.MustCompile(`^(.+?)に「([^」]+)」が含まれる$`)
	reEither  = regexp.MustCompile(`^(.+?)が(\d+)以下か、(\d+)以上$`)
	reCounts  = regexp.MustCompile(`^(.+?)の件数が(.+?)(以上|以下|より小さい|と同じ)$`)
)

// 文が、行の値で成り立つか。known が偽なら、この検査では読めない。
func (r textRow) holds(text string) (holds, known bool) {
	one := func(name string) (int64, bool) {
		c, _, ok := r.cell(name)
		if !ok {
			return 0, false
		}
		return scalar(c)
	}
	set := func(name, kid string) (int, []string, bool) {
		c, kids, ok := r.cell(name)
		if !ok {
			return 0, nil, false
		}
		return rowSetValues(c, kids, kid)
	}
	if m := reDiffer.FindStringSubmatch(text); m != nil {
		if n, vs, ok := set(m[1], m[3]); ok {
			slices.Sort(vs)
			return strconv.Itoa(n) == m[2] && len(slices.Compact(vs)) == n, true
		}
	}
	if m := reMember.FindStringSubmatch(text); m != nil {
		// 件数だけの欄は、どのレコードかを文で言うので、欄からは確かめられない
		if c, _, ok := r.cell(m[1]); ok && !reCountCell.MatchString(c) {
			return strings.Contains(c, "「"+m[2]+"」"), true
		}
	}
	if m := reEither.FindStringSubmatch(text); m != nil {
		if v, ok := one(m[1]); ok {
			lo, _ := scalar(m[2])
			hi, _ := scalar(m[3])
			return v <= lo || v >= hi, true
		}
	}
	if m := reCounts.FindStringSubmatch(text); m != nil {
		n, _, sok := set(m[1], "")
		v, vok := one(m[2])
		if sok && vok {
			switch m[3] {
			case "より小さい":
				return int64(n) < v, true
			case "と同じ":
				return int64(n) == v, true
			}
			return compare(int64(n), m[3], v), true
		}
	}
	if m := reElement.FindStringSubmatch(text); m != nil {
		if _, vs, ok := set(m[1], m[2]); ok {
			return slices.Contains(vs, m[3]) == (m[4] == "以上ある"), true
		}
	}
	if m := reSum.FindStringSubmatch(text); m != nil {
		if _, vs, ok := set(m[1], m[2]); ok {
			var total int64
			for _, v := range vs {
				n, ok := scalar(v)
				if !ok {
					return false, false
				}
				total += n
			}
			want, _ := scalar(m[3])
			return compare(total, m[4], want), true
		}
	}
	if m := reNone.FindStringSubmatch(text); m != nil {
		if n, _, ok := set(m[1], ""); ok {
			return n == 0, true
		}
	}
	if m := reCount.FindStringSubmatch(text); m != nil {
		want, _ := strconv.Atoi(m[2])
		if n, _, ok := set(m[1], ""); ok {
			return compare(int64(n), m[3], int64(want)), true
		}
		if v, ok := one(m[1]); ok {
			return compare(v, m[3], int64(want)), true
		}
	}
	if m := reConst.FindStringSubmatch(text); m != nil {
		if v, ok := one(m[1]); ok {
			if want, ok := scalar(m[2]); ok {
				return compare(v, m[3], want), true
			}
		}
	}
	if m := reSame.FindStringSubmatch(text); m != nil {
		a, aok := one(m[1])
		b, bok := one(m[2])
		if aok && bok {
			return a == b, true
		}
	}
	if m := reOffset.FindStringSubmatch(text); m != nil {
		a, aok := one(m[1])
		b, bok := one(m[2])
		d, _ := strconv.ParseInt(m[3], 10, 64)
		if m[5] == "小さい" || m[5] == "前" {
			d = -d
		}
		if aok && bok {
			return a == b+d, true
		}
	}
	if m := reOrder.FindStringSubmatch(text); m != nil {
		a, aok := one(m[1])
		b, bok := one(m[2])
		if aok && bok {
			if m[3] == "小さい" || m[3] == "前" {
				return a < b, true
			}
			return a > b, true
		}
	}
	return false, false
}

// dir の題材。構文か検査のエラーがある題材（エラーを確かめる題材）は nil。
func loadable(dir string) *Model {
	paths, _ := filepath.Glob(filepath.Join(dir, "*.furumospec"))
	var files []*syntax.File
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		f, errs := syntax.Parse(p, string(data))
		if len(errs) > 0 {
			return nil
		}
		files = append(files, f)
	}
	m, diags := Build(files)
	for _, d := range diags {
		if !d.Note {
			return nil
		}
	}
	return m
}

func TestValueRowTextsHold(t *testing.T) {
	var dirs []string
	for _, root := range []string{"testdata", "../../cmd/furumo/testdata/corpus", "../../samples"} {
		filepath.WalkDir(root, func(p string, e fs.DirEntry, err error) error {
			if err == nil && !e.IsDir() && strings.HasSuffix(p, ".furumospec") {
				if d := filepath.Dir(p); !slices.Contains(dirs, d) {
					dirs = append(dirs, d)
				}
			}
			return nil
		})
	}
	checked, skipped := 0, 0
	forms := map[string]int{}
	for _, dir := range dirs {
		func() {
			if raceEnabled && isShopSample(dir) {
				return
			}
			defer suspendForShop(dir)()
			files := loadable(dir)
			if files == nil {
				return
			}
			_, data, err := view.Render(files.valueTestsDoc(), view.Options{Table: "md", Graph: "text", Seq: "steps"})
			if err != nil {
				t.Fatal(err)
			}
			var head []string
			for _, line := range strings.Split(string(data), "\n") {
				if !strings.HasPrefix(line, "|") {
					head = nil
					continue
				}
				cells := strings.Split(strings.Trim(line, "|"), "|")
				for i := range cells {
					cells[i] = strings.TrimSpace(cells[i])
				}
				if head == nil {
					head = cells
					continue
				}
				if len(head) < 3 || head[1] != "ID" || head[2] != "テスト条件" || strings.HasPrefix(cells[0], "-") ||
					slices.ContainsFunc(head, func(h string) bool { return strings.HasPrefix(h, "最初: ") }) {
					continue
				}
				r := textRow{head, cells}
				for _, text := range strings.Split(cells[2], "。") {
					if text == "-" || text == "実行不可能" {
						continue
					}
					holds, known := r.holds(text)
					if !known {
						skipped++
						forms[regexp.MustCompile(`\d+`).ReplaceAllString(text, "N")]++
						continue
					}
					checked++
					if !holds {
						t.Errorf("%s: %q が成り立たない: %v\n%v", dir, text, head, cells)
					}
				}
			}
		}()
	}
	t.Logf("確かめた文 %d、読めない文 %d（%d種類）", checked, skipped, len(forms))
	for f, n := range forms {
		if testing.Verbose() && n >= 4 {
			fmt.Println(n, f)
		}
	}
	if checked < 700 {
		t.Errorf("確かめた文が%d件しかない", checked)
	}
}
