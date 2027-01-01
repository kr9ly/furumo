package model

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 予約を3回してから4回目で上限に達する。setup の行ごとの、件数の値の文（1行目は始める前、2行目からは前の手順のあと）。
const stepCondsSpec = `
actor 利用者
shape 中 { }
system アプリ as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 確かめる() { describe "予約できるかを確かめる"; result 予約できる; fail 上限に達している }
  entry 予約する command by アプリ {
    describe "本を予約する"
    given 会員: 会員 "予約する会員"
    call 確かめる() {
      when result 予約できる { result 予約した }
      when fail 上限に達している { fail 上限に達している }
    }
  }
  entry 取り消す command by アプリ {
    describe "予約を取り消す"
    given 会員: 会員 "予約した会員"
    result 取り消した
  }
}
values 件数 {
  item 件数: int 0..3 of サーバー.会員 { describe "いまの予約の件数"; example 1 }
  サーバー.確かめる is 予約できる when 件数 < 3
  サーバー.確かめる is 上限に達している when 件数 >= 3
  after サーバー.予約する is 予約した { 件数 to 件数 + 1 }
}
usecase 予約 {
  from サーバー.予約する {
    case サーバー.確かめる is 予約できる { scenario 予約する { e2e } }
    case サーバー.確かめる is 上限に達している { scenario 上限 { e2e { setup 予約する; setup 予約する; setup 予約する } } }
  }
  from サーバー.取り消す { scenario 取り消す { e2e { setup 予約する } } }
}
`

// シナリオ name の、テストケースごとの stepValueConds。
func stepCondsOf(t *testing.T, m *Model, name string) []string {
	t.Helper()
	var out []string
	for _, sq := range m.seqs {
		if sq.scen.Name != name {
			continue
		}
		sq := sq
		rows, _ := m.casesWithPaths(sq)
		for _, c := range rows {
			c := c
			conds, many, written := m.stepValueConds(&sq, &c.p, c.trig+1, c.pick)
			// 文の中の手順の番号は目印で書く（testCaseRows が差し替える）。差し込みの無いときの番号で比べる
			texts := map[int][]string{}
			for k, ts := range conds {
				for _, t := range ts {
					texts[k] = append(texts[k], resolveStepRefs(t.text, nil))
				}
			}
			var names []string
			for _, i := range sortedKeys32(written) {
				names = append(names, m.vals.items[i].name)
			}
			out = append(out, fmt.Sprintf("%v %v %v", texts, many, names))
		}
	}
	return out
}

func TestStepValueConds(t *testing.T) {
	m := buildSrc(t, stepCondsSpec)
	got := stepCondsOf(t, m, "上限")
	want := "map[0:[件数が0] 1:[（手順1のあと）件数が1] 2:[（手順2のあと）件数が2]] false [件数]"
	if len(got) != 1 || got[0] != want {
		t.Errorf("上限の setup の行の値が %q。%q のはず", got, want)
	}
}

// setup が1つなら、書くのは1行目（始める前の値）だけ。前の手順の値は、トリガーの行のテスト条件の文にある。
func TestStepValueCondsOneSetup(t *testing.T) {
	src := stepCondsSpec + `usecase 二回目 {
  from サーバー.予約する { case サーバー.確かめる is 予約できる { scenario 二回目に予約する { e2e { setup 予約する } } } }
}
`
	m := buildSrc(t, src)
	if got := stepCondsOf(t, m, "二回目に予約する"); len(got) != 1 || got[0] != "map[0:[件数が1]] false [件数]" {
		t.Errorf("二回目に予約するの setup の行の値が %q", got)
	}
}

// テストデータの行が2つ以上なら、1つの値に決まらない（クーポンの見本の「クーポンを解除する」。利用回数が1と0の2行）。
func TestStepValueCondsMany(t *testing.T) {
	paths, _ := filepath.Glob("testdata/coupon/spec/*.furumospec")
	sort.Strings(paths)
	var b strings.Builder
	for _, p := range paths {
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(src)
		b.WriteString("\n")
	}
	m := buildSrc(t, b.String())
	if got := stepCondsOf(t, m, "クーポンを解除する"); len(got) != 1 || got[0] != "map[] true [利用回数]" {
		t.Errorf("クーポンを解除するが %q。1つの値に決まらない、のはず", got)
	}
}

// 番号の順に並べた、集合の要素。
func sortedKeys32(set map[int32]bool) []int32 {
	var out []int32
	for k := range set {
		out = append(out, k)
	}
	sort.Slice(out, func(a, b int) bool { return out[a] < out[b] })
	return out
}
