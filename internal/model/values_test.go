package model

import "testing"

// 読めるが、まだ検査しない値のブロックは、黙って通さず、指摘で知らせる。
func TestValuesNotCheckedYet(t *testing.T) {
	diags := build(t, `values カートの数 {
  item 在庫数: int 0.. of サーバー.商品
  商品.在庫 is 無い when 在庫数 is 0
}`)
	if len(diags) != 1 || !diags[0].Note || diags[0].Msg != `values "カートの数" is read but not checked yet` {
		t.Fatalf("diags = %v", diags)
	}
}
