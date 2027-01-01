package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 構文に足した欄（leave to の外側のstate、move の遷移元の条件）は、書いていなければハッシュに入れない（2026-12-28）。
// 入れると、欄を足しただけで、全部の値と全部のmoveのマーカーが報告される。
func TestDriftTextSkipsEmptyNewFields(t *testing.T) {
	d := &drifter{m: &Model{}}
	sc := scope{}
	if text := d.text(&syntax.LeaveTo{To: "前"}, sc); strings.Contains(text, "State") {
		t.Errorf("leave to の空の State がハッシュに入る: %s", text)
	}
	if text := d.text(&syntax.Move{Target: []string{"s"}, From: []string{"a"}, To: "b"}, sc); strings.Contains(text, "FromConds") {
		t.Errorf("move の空の FromConds がハッシュに入る: %s", text)
	}
}

// entity のstateの、値の中のstateを変える move には、兄弟の show の印を置かない（entity のstateには show が無い）。
// 前は置いていて、サーバーのシナリオの drift のハッシュが変わった。
func TestNoSiblingsMarkForEntity(t *testing.T) {
	m := buildSrc(t, world+`system B as 端末の中 {
  entity 注文 { external "この題材の操作では作らない"; state 状況: 受付 { describe "受付" } | 確定 { describe "確定"
      state 発送: 未発送 { describe "未発送" } | 発送済み { describe "発送済み" }
      state 支払い: 未払い { describe "未払い" } | 支払い済み { describe "支払い済み" } } }
  entry 発送する command by 利用者 { given 注文: 注文 "注文"
    when 注文.状況 is 受付 { fail 発送不可 }
    when 注文.状況 is 確定 { move 注文.発送: 未発送 | 発送済み to 発送済み; result 発送完了 } }
}
usecase U { from B.発送する
  case 注文.状況 is 確定 { scenario 発送する }
  case 注文.状況 is 受付 { untested "題材" } }
`)
	for _, sq := range m.seqs {
		for _, p := range sq.all {
			for _, ev := range p.trace {
				if ev.kind == "siblings" {
					t.Fatalf("entity の move に、兄弟の show の印がある")
				}
			}
		}
	}
}
