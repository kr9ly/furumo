package model

import (
	"regexp"
	"strings"
	"testing"
)

// 関係をたどった項目と、関係をたどった先と given が同じレコードだという条件。
const relSpec = `
actor 管理者
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"
  entity 端末 { @note "値のデータソース" }
  entity 認証キー { references 端末: 端末 1 "キーの端末" }
  decision 確かめる() {
    describe "番号を確かめる"
    result 通る
    result 通らない
  }
  entry 比べる command by 管理者 {
    describe "キーの端末と指定した端末を比べる"
    given キー: 認証キー "添えたキー"
    given 指定: 端末 "指定した端末"
    given 持ち主: キー.端末
    when キー.端末 is 指定 {
      call 確かめる() {
        when result 通る { result 同一で通った }
        when result 通らない { fail 同一で通らない }
      }
    }
    when キー.端末 is not 指定 { fail 別の端末 }
  }
}

values 番号 {
  item 番号: int 1..9 of 会員サーバー.端末 { describe "端末の番号"; example 5; unique }
  会員サーバー.確かめる is 通る when 持ち主.番号 >= 指定.番号
  会員サーバー.確かめる is 通らない when not (持ち主.番号 >= 指定.番号)
}

usecase 比べる by 管理者 {
  from 会員サーバー.比べる
  scenario 比べる
}
`

// 「キー.端末.番号」は、同じ関係で決めた given があればその given の値、無ければ「（キーの説明）の端末の番号」。
// 「キー.端末 is 指定」の経路では、指定した端末と同じ値になる。
func TestRelationItem(t *testing.T) {
	named := relSpec
	byPath := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	noGiven := strings.Replace(byPath, "    given 持ち主: キー.端末\n", "", 1)
	for _, c := range []struct{ src, column string }{
		{named, "持ち主.番号"},
		{byPath, "持ち主.番号"},
		{noGiven, "「添えたキー」の端末の番号"},
	} {
		doc := renderTestDataScope(t, loadRefundWith(t, c.src), []string{"会員サーバー"})
		// 同じレコードの経路の行は、2つの列が同じ値
		row := regexp.MustCompile(`\| 1-\d \| 1-\d-a \|[^|]*同じ[^|]*\| 5 \| 5 \|`)
		if !strings.Contains(doc, "| "+c.column+" |") || !row.MatchString(doc) {
			t.Errorf("%q の列か、同じ値の行が無い:\n%s", c.column, doc)
		}
	}
}

// 多重度 0..1 の関連端は、指していると決める条件の無い経路では、given が無いとたどれない。
func TestRelationItemOptional(t *testing.T) {
	src := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	src = strings.Replace(src, "    given 持ち主: キー.端末\n", "", 1)
	src = strings.Replace(src, `端末 1 "キーの端末"`, `端末 0..1 "キーの端末"`, 1)
	// 指していると決める条件の無い経路
	i := strings.Index(src, "    when キー.端末 is 指定 {")
	j := strings.Index(src, "values 番号 {")
	src = src[:i] + `    call 確かめる() {
      when result 通る { result 通った }
      when result 通らない { fail 通らなかった }
    }
  }
}

` + src[j:]
	var got []string
	for _, d := range build(t, src) {
		if !d.Note {
			got = append(got, d.Msg)
		}
	}
	want := `"キー.端末" cannot be followed there. "キー.端末.番号" reads it. from a given of the path, only a reference of multiplicity 1, or one of multiplicity 0..1 after a condition says that it points at a record ("is not null"), can be followed. write a given for the record, as "given 名前: キー.端末"`
	found := false
	for _, g := range got {
		found = found || strings.HasSuffix(g, want)
	}
	if !found {
		t.Errorf("got %q", got)
	}
}

// 多重度 0..1 の関連端は、指していると条件が決めた経路では、given が無くてもたどれる。
func TestRelationItemLinked(t *testing.T) {
	src := strings.ReplaceAll(relSpec, "持ち主.番号", "キー.端末.番号")
	src = strings.Replace(src, "    given 持ち主: キー.端末\n", "", 1)
	src = strings.Replace(src, `端末 1 "キーの端末"`, `端末 0..1 "キーの端末"`, 1)
	i := strings.Index(src, "    when キー.端末 is 指定 {")
	j := strings.Index(src, "values 番号 {")
	src = src[:i] + `    when キー.端末 is null { fail 端末の無いキー }
    when キー.端末 is not null {
      call 確かめる() {
        when result 通る { result 通った }
        when result 通らない { fail 通らなかった }
      }
    }
  }
}

` + src[j:]
	doc := renderTestDataScope(t, loadRefundWith(t, src), []string{"会員サーバー"})
	if !strings.Contains(doc, "| 「添えたキー」の端末の番号 | 「指定した端末」の番号 |") {
		t.Errorf("たどった値の列が無い:\n%s", doc)
	}
}
