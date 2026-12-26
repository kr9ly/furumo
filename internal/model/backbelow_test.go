package model

import (
	"strings"
	"testing"
)

// 詳細の画面は、起動の go replace でも、一覧の go push でも表示される。戻る操作は go back。
const backBelowSrc = `actor 利用者
shape 中 { }
system アプリ as 中 {
  on 起動する by 利用者 { go replace 詳細 }
  screen 一覧 { show "一覧"; on 開く by 利用者 { go push 詳細 } }
  screen 詳細 { show "詳細"; on 一覧へ by 利用者 { go replace 一覧 }; on 戻る by 利用者 { go back } }
}
usecase 戻る by 利用者 { from アプリ.詳細.戻る; scenario 戻る }
usecase 開く by 利用者 { from アプリ.一覧.開く; scenario 開く }
usecase 一覧へ by 利用者 { from アプリ.詳細.一覧へ; scenario 一覧へ }
usecase 起動 by 利用者 { from アプリ.起動する; scenario 起動する }
`

// go back で戻るシナリオの手順は、戻る先の画面が下にある状態を先に探す。
// 前は、いちばん短い手順（起動して、すぐ戻る）を選び、下に画面が無いので、期待結果が「前の画面へ戻る」のままだった。
func TestBackStepsWithScreenBelow(t *testing.T) {
	m := buildSrc(t, backBelowSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	doc := renderDoc(m, "scenario-tests")
	if !strings.Contains(doc, "| 4. 戻る | 画面「一覧」へ戻る |") {
		t.Errorf("戻る先の画面が下にある手順になっていない:\n%s", doc)
	}
}
