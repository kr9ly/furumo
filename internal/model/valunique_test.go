package model

import (
	"regexp"
	"strings"
	"testing"
)

// unique を書いた項目は、2つの given で別の値になる。
const uniqueSpec = `
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 会員 { @note "値のデータソース" }
  decision 確かめる() {
    describe "番号を確かめる"
    result 通る
    result 通らない
  }
  entry 比べる command by 管理者 {
    describe "2人の会員を比べる"
    given 元: 会員 "比べる元の会員"
    given 先: 会員 "比べる先の会員"
    when 元 is 先 {
      call 確かめる() {
        when result 通る { result 同一で通った }
        when result 通らない { fail 同一で通らない }
      }
    }
    when 元 is not 先 {
      call 確かめる() {
        when result 通る { result 別で通った }
        when result 通らない { fail 別で通らない }
      }
    }
  }
}

values 番号 {
  item 番号: int 1..9 of 会員サーバー.会員 { describe "会員の番号"; example 5; unique }
  会員サーバー.確かめる is 通る when 元.番号 < 先.番号
  会員サーバー.確かめる is 通らない when not (元.番号 < 先.番号)
}

usecase 比べる by 管理者 {
  from 会員サーバー.比べる
  scenario 比べる
}
`

func uniqueDiags(t *testing.T, src string) []string {
	t.Helper()
	var out []string
	for _, d := range build(t, src) {
		if !d.Note {
			out = append(out, d.Msg)
		}
	}
	return out
}

// 値が同じでも成り立つ条件（>=）でも、別のレコードの値は別になる。
func TestUniqueValues(t *testing.T) {
	src := strings.ReplaceAll(uniqueSpec, "元.番号 < 先.番号", "元.番号 >= 先.番号")
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	// 別のレコードの経路（1-2）の境界の行は1小さい値で、同じレコードの経路（1-3）の行は同じ値
	for _, want := range []string{"| 1-2 | 1-2-a | 「比べる元の会員」の番号が「比べる先の会員」の番号より1小さい | 5 | 6 |", "| 1-3 | 1-3-a | 「比べる元の会員」の番号が「比べる先の会員」の番号と同じ | 5 | 5 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
}

// 文字列の境界値の行でも、決めた文字列と別の値を、もう1件に選ぶ。
func TestUniqueTextBoundary(t *testing.T) {
	src := strings.Replace(uniqueSpec, "int 1..9", "text 1..8", 1)
	src = strings.Replace(src, "example 5", `example "a1"`, 1)
	src = strings.ReplaceAll(src, "元.番号 < 先.番号", `元.番号 matches "a.*" and 先.番号 matches "a.*"`)
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	want := "| \"a1\" | \"a\" |"
	if !strings.Contains(doc, want) || strings.Contains(doc, "| \"a\" | \"a\" |") {
		t.Errorf("別の値になっていない:\n%s", doc)
	}
}

// 例の値は、経路が読む2件のうち、どれか1件に当てる。
func TestUniqueExample(t *testing.T) {
	// 同じレコードの経路があると、例の値で着けるので、別のレコードの経路だけにする
	i := strings.Index(uniqueSpec, "    when 元 is 先 {")
	j := strings.Index(uniqueSpec, "    when 元 is not 先 {")
	distinct := uniqueSpec[:i] + "    when 元 is 先 { fail 同じ会員 }\n" + uniqueSpec[j:]
	src := strings.ReplaceAll(distinct, "元.番号 < 先.番号", "元.番号 > 6 and 先.番号 > 6")
	got := uniqueDiags(t, src)
	if len(got) != 1 || !strings.HasPrefix(got[0], `the examples of values "番号" do not reach a result on any path.`) {
		t.Errorf("got %q", got)
	}
	src = strings.ReplaceAll(distinct, "元.番号 < 先.番号", "元.番号 is 5 and 先.番号 > 5")
	if got := uniqueDiags(t, src); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestUniqueWrongPlace(t *testing.T) {
	item := `item 番号: int 1..9 of 会員サーバー.会員 { describe "会員の番号"; example 5; unique }`
	for _, c := range []struct{ item, want string }{
		{`item 番号: int 1..9 of 会員サーバー.会員 { example 5; unique; unique }`, `unique is written twice in "番号"`},
		{item + "\n  item 日: date of environment { example 2027-01-15; unique }", `unique is written on an item of an entity (of system.entity). "日" is not one`},
		{item + "\n  item 明細: many 0..3 of environment { item 行: int 1..9 { unique } }", `unique cannot be written on an item inside a many yet. "明細.行" is inside a many`},
		{item + "\n  item 一覧: many 0..3 of 会員サーバー.会員 { unique; item 行: int 1..9 }", `unique is written on a single value. "一覧" is a many`},
	} {
		got := uniqueDiags(t, strings.Replace(uniqueSpec, item, c.item, 1))
		found := false
		for _, g := range got {
			found = found || g == c.want
		}
		if !found {
			t.Errorf("%q: got %q", c.want, got)
		}
	}
}

// 経路が同じレコードと読んだ2件は、同じ値になる。unique は当てない。
func TestSameRecordValues(t *testing.T) {
	for _, src := range []string{uniqueSpec, strings.Replace(uniqueSpec, "; unique }", " }", 1)} {
		src = strings.ReplaceAll(src, "元.番号 < 先.番号", "元.番号 >= 先.番号")
		doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
		// 1-4 は、同じレコードで「通らない」。値が同じなら >= は必ず成り立つので、値の組が無い
		if !regexp.MustCompile(`\| 1-3 \| 1-3-a \|[^|]*\| 5 \| 5 \|`).MatchString(doc) || !strings.Contains(doc, "| 1-4 | 1-4-a | 実行不可能 |") {
			t.Errorf("同じレコードの値が違う:\n%s", doc)
		}
	}
}
