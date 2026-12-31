package model

import (
	"strings"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 作るレコードの項目の期待値は、見出しでレコードの呼び名を言う（「「確定した注文」の合計」）。同じ表に、ほかの
// レコードの同じ項目が並ぶと、どのレコードの値か読めないため。呼び名は create の説明。

// after と create の値の書き先のうち、作るレコードの項目に、create の説明を書く。
func (m *Model) nameCreatedWrites() {
	// system と create の名前ごと、system と entry と create の名前ごとの説明。説明が2通りあれば空
	texts := map[[3]string]string{}
	add := func(k [3]string, text string) {
		if old, ok := texts[k]; ok && old != text {
			text = ""
		}
		texts[k] = text
	}
	for _, tr := range m.allTriggers() {
		body, _, _, ok := m.valueTrigger(tr)
		if !ok {
			continue
		}
		walkLowerItems(body, func(it syntax.Item) {
			if c, ok := it.(*syntax.Create); ok {
				add([3]string{tr[0], "", c.Name}, c.Text)
				add([3]string{tr[0], tr[1], c.Name}, c.Text)
			}
		})
	}
	for _, b := range m.vals.blocks {
		for _, a := range b.afters {
			if len(a.decl.Call) != 2 {
				continue
			}
			sys, entry := a.decl.Call[0], a.decl.Call[1]
			if a.born != nil {
				entry = ""
			}
			for i := range a.tos {
				t := &a.tos[i]
				if t.decl == nil || len(t.decl.Item) != 2 {
					continue
				}
				name := t.decl.Item[0]
				if a.born != nil {
					name = strings.TrimPrefix(a.decl.Call[1], "create ")
				}
				t.record = texts[[3]string{sys, entry, name}]
			}
		}
	}
}

// 期待値の列の項目ごとの、作るレコードの呼び名。作るレコードでない書き込みや、ほかのレコードの書き込みが混ざれば空。
type expectRecords map[int32]string

func (e expectRecords) add(item int32, record string) {
	if old, ok := e[item]; ok && old != record {
		record = ""
	}
	e[item] = record
}

// 期待値の列の見出しの項目の呼び名。name は表の呼び名。
func (e expectRecords) head(it *vItem, item int32, name string) string {
	if r := e[item]; r != "" && it.qual == "" && name == it.name {
		return "「" + r + "」の" + name
	}
	return name
}
