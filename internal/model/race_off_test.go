//go:build !race

package model

// -race で動いているか。-race では時間が揺れるので、時間で比べるテストを省く。
const raceEnabled = false
