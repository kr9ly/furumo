package main

import (
	"bytes"
	"strings"
	"testing"
)

// 経路が読まない、集合のレコードの先の値は、同じ行の同じ項目の値にそろえる。要素が、値を出した given と同じレコードを指すことがある。
func TestSetUnreadHopValue(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/set-unread-hop"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if want := "| 4 | 4-a | 数量が在庫数と同じ | 1 | 1 | (1, 1) |"; !strings.Contains(out.String(), want) {
		t.Errorf("%q が無い:\n%s", want, out.String())
	}
}

// 集合のレコードの先の項目として使う、トップレベルの項目は、使っていないと言わない。
func TestTopItemUsedThroughSet(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"check", "testdata/top-item-through-set"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String() + errOut.String(); strings.Contains(all, "no values block uses it") {
		t.Errorf("使っている項目に警告が出る:\n%s", all)
	}
}

// 操作によって given の説明が違う関連端の集合は、名前を「の」でつなぐ。
func TestRelationSetNameWithoutText(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/top-item-through-set"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); !strings.Contains(all, "| カートの明細 |") || strings.Contains(all, "カート.明細") {
		t.Errorf("集合の名前が「カートの明細」でない:\n%s", all)
	}
}

// 無いかもしれない given は、経路が有ると言わなければ、集合に数えない。集合が0件の分岐は通れる。
func TestAbsentRecordNotInSet(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/absent-set-member"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); strings.Contains(all, "実行不可能") {
		t.Errorf("通れる分岐が実行不可能になる:\n%s", all)
	}
}

// delete だけがある経路でも、削除より前の読み（state の事前条件）は、削除前の件数で解く。1件を消して0件になる分岐は通れる。
func TestCountBeforeDelete(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"views", "test-data", "-system", "サーバー", "testdata/count-before-delete"}, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if all := out.String(); strings.Contains(all, "実行不可能") {
		t.Errorf("通れる分岐が実行不可能になる:\n%s", all)
	}
}
