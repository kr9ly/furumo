package model

import (
	"strings"
	"testing"
)

// E2Eテストで、ユースケースのトリガーのあとの続き（戻った画面の読み込み直し）が読む記録は、トリガーと、meanwhile で指したシナリオが
// 書いたあとの値（同じ種類の entity は同じレコードとみなす）。見る注文と返品する注文は、どちらも注文。
// 前は、続きの読み込みを、事前条件のデータで選び、事後条件は「返品を受け付けた注文」なのに、同じ行の期待結果が
// 「返品するボタンが表示される」になっていた。続きが読んだ値は、事前条件にも書かない。
const contWriteSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 注文 { external "この題材の操作では作らない"
    state 返品: 無し { describe "返品していない注文" } | 受付済み { describe "返品を受け付けた注文" }
  }
  entry 詳細を読む query() by アプリ {
    given 品: 注文 "見る注文"
    when 品.返品 is 無し { result 返品できた }
    when 品.返品 is 受付済み { result 受付済みだった }
  }
  entry 返品する command() by アプリ {
    given 対象: 注文 "返品する注文"
    when 対象.返品 is 無し { move 対象.返品: 無し to 受付済み; result 受け付けた }
    when 対象.返品 is 受付済み { result 済みだった }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 注文 }
  screen 注文 {
    describe "注文の画面"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される"; leave to まだ } | 返品できる { show "返品するボタンが表示される"; leave to まだ } | 受付済み { show "返品を受け付けたと表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 読み込む while 表示 is まだ {
      describe "注文を読み込む"
      move 表示: まだ to 読み込み中
      call サーバー.詳細を読む() {
        when result 返品できた { move 表示: 読み込み中 to 返品できる }
        when result 受付済みだった { move 表示: 読み込み中 to 受付済み }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on 返品へ進む by 人 { describe "返品へ進む"; when 表示 is 返品できる { go push 返品 } when 表示 is まだ | 読み込み中 | 受付済み | 失敗 { ignore } }
  }
  screen 返品 {
    describe "返品の画面"
    on 申し込む by 人 {
      describe "申し込む"
      call サーバー.返品する() {
        when result 受け付けた { show "受け付けたと表示される"; go back }
        when result 済みだった { show "もう受け付けてあると表示される"; go back }
        when fail 通信できない { show "申し込めなかったと表示される" }
      }
    }
  }
}
usecase 返品する by 人 {
  from アプリ.返品.申し込む {
    case サーバー.返品する is 受け付けた { case 注文.表示 is 返品できる { scenario 返品を申し込む { e2e } } }
    case サーバー.返品する is 済みだった { case 注文.表示 is 返品できる { scenario 別の端末で申し込んだあとに申し込む { e2e; meanwhile 返品を申し込む by other 人 } } }
    case サーバー.返品する is 通信できない { untested "通信" }
  }
}
`

func TestE2EContinuationReadsWrites(t *testing.T) {
	doc := testsText(t, buildE2E(t, contWriteSrc))
	for _, want := range []string{
		// ユースケースのトリガーが書いた値
		"| 1 | 返品を申し込む | - 「返品する注文」: 返品していない注文<br>- 「見る注文」が存在する |",
		"| 3. 申し込む | 1. 受け付けたと表示される<br>2. 注文の画面へ戻る<br>3. 読み込み中と表示される<br>4. 返品を受け付けたと表示される | 「返品する注文」: 返品を受け付けた注文 |",
		// meanwhile で指したシナリオが書いた値
		"| 4. 申し込む | 1. もう受け付けてあると表示される<br>2. 注文の画面へ戻る<br>3. 読み込み中と表示される<br>4. 返品を受け付けたと表示される | 変わらない |",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("%q がE2Eテストの仕様書に無い:\n%s", want, doc)
		}
	}
	// アプリのテストは、同じ種類の entity を同じレコードとみなさない。続きの読み込みは、いままでどおり
	m := buildE2E(t, contWriteSrc)
	if err := m.SetScope([]string{"アプリ"}); err != nil {
		t.Fatal(err)
	}
	if doc := testsText(t, m); !strings.Contains(doc, "4. 返品するボタンが表示される") {
		t.Errorf("アプリの側の仕様書が変わった:\n%s", doc)
	}
}

// ユースケースのトリガーの経路が始めに読む値（それまでいつものだった届け先が、いつもの届け先）は、トリガーが別の届け先に書いた値と
// 同じでも、本物の事前条件。続きが読んだ値（一覧の届け先）だけを、事前条件から外す。
const contUsualSrc = `actor 人
shape 端末の中 { }
shape 遠い { fail 通信できない not applied }
system サーバー as 遠い {
  entity 届け先 { external "この題材の操作では作らない"; state いつもの: いいえ { describe "いつものではない届け先" } | はい { describe "いつもの届け先" } }
  entry 一覧を読む query() by アプリ {
    given 見る: 届け先 "一覧の届け先"
    when 見る.いつもの is はい { result いつものがあった }
    when 見る.いつもの is いいえ { result いつものが無かった }
  }
  entry いつものにする command() by アプリ {
    given 新: 届け先 "いつものにする届け先"
    given 旧: 届け先 "それまでいつものだった届け先"
    when 旧.いつもの is はい {
      move 旧.いつもの: はい to いいえ
      move 新.いつもの: いいえ | はい to はい
      result 変えた
    }
    when 旧.いつもの is いいえ { move 新.いつもの: いいえ | はい to はい; result 変えた }
  }
}
system アプリ as 端末の中 {
  on 起動する by 人 { describe "アプリを起動する"; go replace 一覧 }
  screen 一覧 {
    describe "一覧の画面"
    state 表示: まだ { show "読み込み中と表示される" } | 読み込み中 { show "読み込み中と表示される" } | あり { describe "いつものがある"; show "いつものの印が表示される" } | なし { describe "いつものが無い"; show "いつものの印は無い" } | 変更中 { show "変えている途中と表示される" } | 失敗 { show "読み込めなかったと表示される" }
    do 読む while 表示 is まだ {
      describe "一覧を読む"
      move 表示: まだ to 読み込み中
      call サーバー.一覧を読む() {
        when result いつものがあった { move 表示: 読み込み中 to あり }
        when result いつものが無かった { move 表示: 読み込み中 to なし }
        when fail 通信できない { move 表示: 読み込み中 to 失敗 }
      }
    }
    on いつものにする by 人 {
      describe "いつものにする"
      when 表示 is あり | なし {
        move 表示: あり | なし to 変更中
        call サーバー.いつものにする() {
          when result 変えた { move 表示: 変更中 to まだ }
          when fail 通信できない { move 表示: 変更中 to 失敗 }
        }
      }
      when 表示 is まだ | 読み込み中 | 変更中 | 失敗 { ignore }
    }
  }
}
usecase いつものにする by 人 {
  from アプリ.一覧.いつものにする {
    case 表示 is あり {
      case サーバー.いつものにする is 変えた { scenario いつもの届け先を変える { e2e } }
      case サーバー.いつものにする is 通信できない { untested "通信" }
    }
    case 表示 is なし { untested "なし" }
  }
}
`

func TestE2EContinuationKeepsStartReads(t *testing.T) {
	doc := testsText(t, buildE2E(t, contUsualSrc))
	if want := "| 1-1 | いつもの届け先を変える | - 「それまでいつものだった届け先」: いつもの届け先<br>- 「いつものにする届け先」が存在する<br>- 「一覧の届け先」が存在する |"; !strings.Contains(doc, want) {
		t.Errorf("%q がE2Eテストの仕様書に無い:\n%s", want, doc)
	}
}
