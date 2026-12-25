package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

func e2eCondSrc(block string) string {
	src := strings.Replace(setupSrc, "CASES", setupCases, 1)
	return strings.Replace(src, "{ e2e SETUP }", "{ e2e "+block+" }", 1)
}

// e2e の中の case は、テストケースの事前条件のデータと、外の結果を指して、合うテストケースだけをE2Eテストに残す。
// setup で行ったシナリオの中の呼び出し（配送の出荷を頼む）にも効く。範囲を渡した仕様書には効かない。
func TestE2ECondsFilter(t *testing.T) {
	section := func(doc string) string {
		i := strings.Index(doc, "## 1. 取り消す")
		if i < 0 {
			t.Fatalf("取り消すの節が無い:\n%s", doc)
		}
		return doc[i:]
	}
	// setup と、setup の中の成功の結果。2件（出荷を頼めた、頼めなかった）が1件になる。
	doc := section(testsText(t, buildE2E(t, e2eCondSrc("{ setup 注文を確定する; case 配送.頼む is 頼んだ }"))))
	if !strings.Contains(doc, "| 1 | 注文を取り消す |") || strings.Contains(doc, "| 1-2 |") || strings.Contains(doc, "エラー「通信できない」") {
		t.Errorf("出荷を頼めた1件だけになっていない:\n%s", doc)
	}
	// 記録の条件。3件（待ち、カード、現金）が、カードの1件になる。
	m := buildE2E(t, e2eCondSrc("{ case 注文.方法 is カード }"))
	doc = section(testsText(t, m))
	if !strings.Contains(doc, "| 1 | 注文を取り消す |") || !strings.Contains(doc, "カードで払った注文") || strings.Contains(doc, "現金で払った注文") {
		t.Errorf("カードの1件だけになっていない:\n%s", doc)
	}
	// サーバーのテストの仕様書には効かない。
	if err := m.SetScope([]string{"サーバー"}); err != nil {
		t.Fatal(err)
	}
	if srv := renderDoc(m, "scenario-tests"); !strings.Contains(srv, "現金で払った注文") {
		t.Errorf("サーバーの側の仕様書から、現金の経路が消えた:\n%s", srv)
	}
}

// e2e の条件の検査。
func TestE2ECondErrors(t *testing.T) {
	for _, c := range []struct{ name, block, want string }{
		{"合うものが無い", "{ setup 注文を確定する; case 注文.方法 is 現金 }", `no end-to-end test case of scenario "注文を取り消す" meets the conditions of this e2e block. its test cases have: 注文.方法 is カード`},
		{"関わらない", "{ case 配送.頼む is 頼んだ }", `e2e condition "配送.頼む" is not about any end-to-end test case of scenario "注文を取り消す": no test case calls it`},
		{"entryを指す", "{ case サーバー.取り消す is 取り消した }", `e2e condition "サーバー.取り消す" names an entry of system "サーバー"`},
		{"無い値", "{ case 注文.方法 is 小切手 }", `state "方法" has no value "小切手". it has: カード, 現金`},
		{"無い結果", "{ case 決済.解放する is 断った }", `operation "解放する" does not return "断った". it returns: 解放した, 通信できない`},
	} {
		var got []string
		for _, d := range buildAll(t, e2eCondSrc(c.block)) {
			if !d.Note {
				got = append(got, d.Msg)
			}
		}
		if len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: エラーが違う: %q", c.name, got)
		}
	}
	// 空の e2e のブロックと、e2e の中の meanwhile は、構文のエラー。
	for _, block := range []string{"{ }", "{ meanwhile 注文を確定する by other 利用者 }"} {
		if _, errs := syntax.Parse("a.furumospec", e2eCondSrc(block)); len(errs) == 0 {
			t.Errorf("%s: 構文のエラーにならない", block)
		}
	}
}

// e2e のブロックを並べると、ブロックごとのテストケースを、書いた順に合わせて載せる。ブロックどうしは「または」。
// 同じ経路が2つのブロックに合っても、1回だけ載せる。ブロック無しの e2e と並べるのは、構文のエラー。
func TestE2EBlocks(t *testing.T) {
	section := func(doc string) string {
		i := strings.Index(doc, "## 1. 取り消す")
		if i < 0 {
			t.Fatalf("取り消すの節が無い:\n%s", doc)
		}
		return doc[i:]
	}
	two := "{ setup 注文を確定する; case 配送.頼む is 頼んだ } e2e { case 注文.状況 is 待ち }"
	doc := section(testsText(t, buildE2E(t, e2eCondSrc(two))))
	for _, want := range []string{"| 1-1 | 注文を取り消す |", "| 1. 「注文を確定する」を行う |", "| 1-2 |  | 払われるのを待っている注文 | 1. アプリを起動する |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q が無い:\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "| 1-3 |") {
		t.Errorf("3件ある:\n%s", doc)
	}
	same := "{ case 注文.方法 is カード } e2e { case 注文.方法 is カード }"
	doc = section(testsText(t, buildE2E(t, e2eCondSrc(same))))
	if !strings.Contains(doc, "| 1 | 注文を取り消す |") || strings.Contains(doc, "| 1-2 |") {
		t.Errorf("同じ経路が2回載った:\n%s", doc)
	}
	if _, errs := syntax.Parse("a.furumospec", e2eCondSrc("e2e { case 注文.方法 is カード }")); len(errs) == 0 {
		t.Errorf("ブロック無しの e2e とブロックを並べても、構文のエラーにならない")
	}
}
