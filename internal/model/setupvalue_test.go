package model

import (
	"strings"
	"testing"
)

// 予約の件数が3未満なら予約でき、3なら上限に達している。予約すると件数が1増える。「上限」は、setup で3回予約してから予約する。
const setupValueTimeSrc = `actor 利用者
shape 中 { }
system アプリ as 中 { }
system サーバー as 中 {
  entity 会員 { external "この題材の操作では作らない" }
  decision 確かめる() { describe "予約できるかを確かめる"; result 予約できる; fail 上限に達している }
  entry 予約する command by アプリ {
    describe "本を予約する"
    given 会員: 会員 "予約する会員"
    call 確かめる() {
      when result 予約できる { result 予約した }
      when fail 上限に達している { fail 上限に達している }
    }
  }
  entry 取り消す command by アプリ {
    describe "予約を取り消す"
    given 会員: 会員 "予約した会員"
    result 取り消した
  }
}
values 件数 {
  item 件数: int 0..3 of サーバー.会員 { describe "いまの予約の件数"; example 1 }
  サーバー.確かめる is 予約できる when 件数 < 3
  サーバー.確かめる is 上限に達している when 件数 >= 3
  after サーバー.予約する is 予約した { 件数 to 件数 + 1 }
}
usecase 予約 {
  from サーバー.予約する {
    case サーバー.確かめる is 予約できる { scenario 予約する { e2e } }
    case サーバー.確かめる is 上限に達している { scenario 上限 { e2e { setup 予約する; setup 予約する; setup 予約する } } }
  }
  from サーバー.取り消す { scenario 取り消す { e2e { setup 予約する } } }
}
`

// setup の行の、値の層の項目の事前条件を、その時点の値で書く。前は、指したシナリオの条件（件数が2以下）を、3つの行に書いていた。
// 始める前の件数を2にすると、2つ目の setup で上限に達して、先に進めなかった。
func TestSetupValueConds(t *testing.T) {
	doc := renderDoc(buildSrc(t, setupValueTimeSrc), "scenario-tests")
	want := "| 2 | 上限 | - 「会員」が存在する<br>- 件数が0 | 1. 「予約する」を行う |  |  |\n" +
		"|  |  | （手順1のあと）件数が1 | 2. 「予約する」を行う |  |  |\n" +
		"|  |  | （手順2のあと）件数が2 | 3. 「予約する」を行う |  |  |\n" +
		"|  |  | （手順3のあと）件数が3 | 4. アプリが本を予約する |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
}

// テストデータの行が2つ以上で、setup の行の値が1つに決まらないときは、1行目に、いままでの条件の文（指したシナリオの値の条件）を
// 残す。「最初の値は、テストデータを見る」とは書かない。クーポンの見本の「クーポンを解除する」は、前の形のまま。
func TestSetupValueCondsMany(t *testing.T) {
	doc := renderDoc(loadSample(t, "testdata/coupon/spec", nil), "scenario-tests")
	want := "| 1 | クーポンを解除する | A1・B1・C1・C2・C3 | 1. 「クーポンを適用する」を行う |  |  |"
	if !strings.Contains(doc, want) {
		t.Errorf("%q が無い:\n%s", want, doc)
	}
	if strings.Contains(doc, "テストデータを見る") {
		t.Errorf("1つの値に決まらない setup の行に、テストデータを見るように書いた:\n%s", doc)
	}
}
