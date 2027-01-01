package model

import (
	"path/filepath"
	"strings"
)

// 見本の全部を読むテストが使う。ネットショップの見本は大きいので、その分だけ検証モードを切る。
// 返す関数は、切る前の値に戻す。ネットショップの見本の検証は cmd/furumo の TestShopSampleVerified がする。
func suspendForShop(dir string) (restore func()) {
	if isShopSample(dir) {
		return SuspendVerify()
	}
	return func() {}
}

// ネットショップの見本のディレクトリかどうか。固定した題材（large-shop）は含まない。
func isShopSample(dir string) bool {
	return strings.Contains(filepath.ToSlash(dir)+"/", "samples/shop/") || dir == "shop/spec"
}
