package model

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// 経路の記録には、集合を受け取る given の集合に入った件と、抜けた件が残る。delete は、条件の state を読んでいない経路では、
// 前に入っていたかが決まらない。
func TestSetMembersInTrace(t *testing.T) {
	m := buildModel(t, `actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 注文 {
    state 進み: 確定 { describe "確定" } | 出荷済み { describe "出荷済み" }
  }
  entry 注文する command by 利用者 {
    describe "注文する"
    create 注文: 注文 "新しい注文" { }
    result 受付
  }
  entry 出荷する command by 利用者 {
    describe "出荷する"
    given 注文: 注文 "出荷する注文"
    when 注文.進み is 出荷済み { fail 出荷済み }
    when 注文.進み is 確定 {
      move 注文.進み: 確定 to 出荷済み
      result 出荷完了
    }
  }
  entry 取り消す command by 利用者 {
    describe "取り消す"
    given 注文: 注文 "取り消す注文"
    delete 注文
    result 取消
  }
  entry 残りを見る query by 利用者 {
    describe "残りを見る"
    given 一覧: 注文 [*] { 進み is 確定 }
    when none 一覧 { result 残りなし }
    when any 一覧 { result 残りあり }
  }
}
usecase 注文の受け付け by 利用者 {
  from サーバー.注文する
  scenario 注文する
}
usecase 出荷 by 利用者 {
  from サーバー.出荷する
  case 注文.進み is 確定 { scenario 出荷する }
  case 注文.進み is 出荷済み { scenario 出荷済みの注文は出荷できない }
}
usecase 取り消し by 利用者 {
  from サーバー.取り消す
  scenario 取り消す
}
`)
	got := map[string]bool{}
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			for i := range p.trace {
				for _, c := range p.trace[i].rel().entered {
					got[fmt.Sprintf("%s: %s %s add=%t unknown=%t", sq.scen.Name, c.set.Name, c.record, c.add, c.unknown)] = true
				}
			}
		}
	}
	var lines []string
	for l := range got {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	want := []string{
		"出荷する: 一覧 注文 add=false unknown=false",
		"取り消す: 一覧 注文 add=false unknown=true",
		"注文する: 一覧 注文 add=true unknown=false",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("got:\n%s", strings.Join(lines, "\n"))
	}
}

// 集合の主語の、条件のつなぎ方。
func TestJoinSubject(t *testing.T) {
	for _, c := range []struct {
		parts []string
		sep   string
		want  string
	}{
		{[]string{"進みが「確定」"}, "で", "進みが「確定」の"},
		{[]string{"合計が10より大きい", "進みが「確定」"}, "で", "合計が10より大きく進みが「確定」の"},
		{[]string{"進みが「確定」", "合計が10より大きい"}, "で", "進みが「確定」で合計が10より大きい"},
		{[]string{"合計が1000以上", "点数が3以上"}, "か", "合計が1000以上か点数が3以上の"},
	} {
		if got := joinSubject(c.parts, c.sep); got != c.want {
			t.Errorf("%v: %q", c.parts, got)
		}
	}
}
