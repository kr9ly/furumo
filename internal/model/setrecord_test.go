package model

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// 削除の経路の記録には、消した件が入っていた集合の given が残る。入っている場合と入っていない場合は、別の経路になる。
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
    given 対象: 注文 [*] { 進み is 確定 }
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
				if p.trace[i].kind != "move" || sq.scen.Name != "取り消す" {
					continue
				}
				var names []string
				for _, g := range p.trace[i].rel().from {
					names = append(names, g.Name)
				}
				if r := p.trace[i].rel().record; (len(names) > 0) != (r == "注文") {
					t.Errorf("record %q, from %q", r, names)
				}
				got[strings.Join(names, ",")] = true
			}
		}
	}
	var lines []string
	for l := range got {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	if strings.Join(lines, "/") != "/対象" {
		t.Errorf("got: %q", lines)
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

// 集合と同じ entity の1件の given は、集合に入るかを経路の記録に残す。入る場合と入らない場合は、別の経路になる。
func TestSetMemberRecordInTrace(t *testing.T) {
	m := buildModel(t, `actor 利用者
shape ネットワーク越し { }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 {
    external "別の画面で登録する"
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会した会員" }
  }
  entry 退会する command by 利用者 {
    describe "退会する"
    given 会員: 会員 "ログインしている会員"
    given 一覧: 会員 [*] { 状態 is 有効 }
    move 会員.状態: 有効 | 退会済み to 退会済み
    result 退会完了
  }
}
usecase 退会 by 利用者 {
  from サーバー.退会する
  scenario 退会する
}
`)
	got := map[string]bool{}
	for _, sq := range m.seqs {
		for _, p := range m.casePaths(sq) {
			for i := range p.trace {
				for _, x := range p.trace[i].rel().members {
					got[fmt.Sprintf("%s %s %t", x.set.Name, x.record, x.in)] = true
				}
			}
		}
	}
	var lines []string
	for l := range got {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	if strings.Join(lines, "/") != "一覧 会員 false/一覧 会員 true" {
		t.Errorf("got: %q", lines)
	}
}
