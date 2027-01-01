//go:build !race

package model

// -race を付けた実行かどうか。-race では時間が揺れるので、時間で比べるテストを省く。時間がかかりすぎるので、ネットショップの見本の全体を作るテストを飛ばす。
// 固定した題材（large-shop）と、ほかの見本と題材は、-race でも実行する。
const raceEnabled = false
