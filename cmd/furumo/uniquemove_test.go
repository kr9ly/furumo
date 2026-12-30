package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// unique の組の関連端は、付け替えたあとの組のレコードが無いことを確かめてから move する。
func TestMoveUniqueReference(t *testing.T) {
	const message = `with the same 会員, グループ. before move, check that a given chosen by that condition is null. after waiting for another system, check it again`
	for _, c := range []struct {
		dir  string
		fail bool
	}{{"favorite", false}, {"group", false}, {"group-nocheck", true}} {
		var out bytes.Buffer
		run([]string{"check", "testdata/unique-move/" + c.dir}, &out, &out)
		if got := out.String(); strings.Contains(got, message) != c.fail || !c.fail && !strings.Contains(got, "no errors") {
			t.Errorf("%s:\n%s", c.dir, got)
		}
	}
}

// どの組み合わせでも起きる食い違いは、「同じインスタンスなら」を添えた行を重ねて出さない。
func TestSameInstanceErrorIsNotRepeated(t *testing.T) {
	var out bytes.Buffer
	run([]string{"check", "testdata/unique-twice"}, &out, &out)
	if got := strings.Count(out.String(), "may already exist"); got != 1 {
		t.Error(out.String())
	}
}

// 待ったあとは、条件で選んだ given への move も、指すレコードを決め直す。自分で付け替えたレコードは、決め直さない。
func TestConditionGivenIsChosenAgainBeforeMoveAfterWaiting(t *testing.T) {
	for dir, want := range map[string]int{"wait-read": 1, "wait-moved": 2} {
		var out bytes.Buffer
		run([]string{"check", "testdata/unique-rebind/" + dir}, &out, &out)
		if got := out.String(); !strings.Contains(got, fmt.Sprintf("%d error(s)", want)) {
			t.Errorf("%s: %s", dir, got)
		}
	}
}
