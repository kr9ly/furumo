package main

import (
	"bytes"
	"strings"
	"testing"
)

// テスト仕様書が、関連端の条件と move、関係で決めた given の条件を、関係の言い方で書く。
func TestReferencesInScenarioTests(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "会員サーバー", "testdata/references"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	for _, want := range []string{
		"| D1 | 「統合元の会員」の統合先が無い |",
		"「統合元の会員」の統合先が「統合先の会員」になる",
		"| 統合していない会員を取得する | 「会員証の会員」の統合先が無い |",
		"- 「会員証の会員」の統合先がある<br>- 「会員証の会員」の統合先: 確定の会員",
		"「数える会員」の統合元に、統合済みの会員が1件以上ある",
		"「数える会員」の統合元に、統合済みの会員が1件も無い",
	} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("%q が無い:\n%s", want, o.String())
		}
	}
	for _, bad := range []string{"状態「", "null", "another record"} {
		if strings.Contains(o.String(), bad) {
			t.Errorf("furumospecの名前 %q が出た:\n%s", bad, o.String())
		}
	}
}

// 操作が関係を変えたとき、その関係で決めた given の事後条件の主語は「…の（references の名前）だった（entity の名前）」。
func TestReferencesChangedRelationSubject(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "サーバー", "testdata/references"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	for _, want := range []string{
		"「認証キーを再発行する端末」のいまの認証キーだった認証キー: 無効な認証キー",
		"「認証キーを再発行する端末」のいまの認証キーが「新しく発行する認証キー」になる",
		"「端末が添えた認証キー」の端末: 失効済みの端末",
	} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("%q が無い:\n%s", want, o.String())
		}
	}
}

// 多重度 * の関連端の add と remove、含むかの条件、右側を書かない none と any の文。
func TestReferencesSetSentences(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "グループサーバー", "testdata/references"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	for _, want := range []string{
		"「グループに入れる会員」のグループに「入れる先のグループ」が入っている",
		"「グループに入れる会員」のグループに「入れる先のグループ」が入っていない",
		"「グループに入れる会員」のグループに「入れる先のグループ」が入る",
		"「グループから外す会員」のグループから「外すグループ」が外れる",
		"「消すグループ」の会員が1件以上ある",
		"「消すグループ」の会員が1件も無い",
	} {
		if !strings.Contains(o.String(), want) {
			t.Errorf("%q が無い:\n%s", want, o.String())
		}
	}
}

// setup のあとの行に、あとの given が setup のどのレコードかを書き（事前条件の欄）、setup が準備した事前条件を消す。
func TestReferencesSetupCorrespondence(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"views", "scenario-tests", "-system", "会員サーバー", "testdata/references-setup"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s", code, e.String())
	}
	out := o.String()
	for _, want := range []string{
		"「会員証の会員」: 1の「統合元の会員」",
		"「会員証の会員」の統合先: 1の「統合先の会員」",
		"「数える会員」の統合元: 1の「統合元の会員」",
		"「数える会員」: 1の「統合先の会員」",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が無い:\n%s", want, out)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "|  |  |") && strings.Contains(line, "2. 会員を返す") {
			for _, sym := range strings.Split(strings.Split(line, "|")[3], "・") {
				sym = strings.TrimSpace(sym)
				for _, l := range strings.Split(out, "\n") {
					if strings.HasPrefix(l, "| "+sym+" | ") && (strings.Contains(l, "統合先がある") || strings.Contains(l, "統合先: 確定の会員")) {
						t.Errorf("setup が準備した事前条件が残った: %s", l)
					}
				}
			}
		}
	}
}
