package model

import (
	"strings"
	"testing"
)

// state を読まない process の call self は、並べる値が1つも無くても、繰り返しを警告する。
func TestCallSelfCycleWithoutState(t *testing.T) {
	const src = `actor 人
shape 中 { }
system サーバー as 中 {
  process 繰り返す() {
    describe "繰り返す"
    call self
  }
  entry 作る command by 人 {
    describe "作る"
    call 繰り返す()
    result 済み
  }
}
`
	got := fromCondMsgs(t, src)
	if !strings.Contains(got, "repeating call self has a path back to the same state. the condition") {
		t.Error(got)
	}
}
