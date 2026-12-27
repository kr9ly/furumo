package model

import (
	"strings"
	"testing"
)

// 起動の操作が2つあり、どちらでも同じ数の操作でホームに着く。名前の順では「プッシュ通知から起動する」が先になる。
const launchOrderSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  on 起動する by 利用者 { describe "アプリを起動する"; go replace ホーム }
  on プッシュ通知から起動する by 利用者 { describe "通知からアプリを起動する"; go replace ホーム }
  screen ホーム {
    show "ホーム"
    on 見る by 利用者 { describe "見る"; show "見た" }
  }
}
usecase 見る by 利用者 { from アプリ.ホーム.見る; scenario 見る }
usecase 起動 by 利用者 { from アプリ.起動する; scenario 起動する }
usecase 通知 by 利用者 { from アプリ.プッシュ通知から起動する; scenario 通知から起動する }
`

// systemの直下の操作は、furumospecに書いた順に試す。操作の数が同じなら、先に書いた起動の操作を手順に使う。
func TestLaunchOrderWritten(t *testing.T) {
	m := buildSrc(t, launchOrderSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 1 | 見る |  | 1. アプリを起動する |") {
		t.Errorf("先に書いた起動の操作を使っていない:\n%s", doc)
	}
}
