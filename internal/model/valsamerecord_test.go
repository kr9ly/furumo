package model

import (
	"strings"
	"testing"
)

// 同じ種類の given が2つあるトリガーで、経路が同じレコードにした行は、2つの項目を同じ値にして解く。
// 値の条件が同じ値では成り立たない行は、「実行不可能」になる。テスト条件の欄は、テスト仕様書と同じ文で、同じレコードか別かを言う。
func TestSameRecordRowsShareValues(t *testing.T) {
	doc := renderScoped(t, sameRecordCompareSpec, "サーバー", (*Model).valueTestsDoc)
	if !strings.Contains(doc, "| 1-2 | 1-2-a | 実行不可能。「新しい届け先の住所」が「いまの届け先の住所」と同じレコード | - | - |") {
		t.Errorf("同じレコードでは成り立たない条件の行が、実行不可能になっていない:\n%s", doc)
	}
	design := renderScoped(t, sameRecordCompareSpec, "サーバー", (*Model).testDesignDoc)
	if strings.Contains(design, "とは別のレコード") {
		t.Errorf("同じレコードの場合もある節の事前条件に、別のレコードと書いている:\n%s", design)
	}
	same := strings.Replace(sameRecordCompareSpec, "新しい住所.距離 < 元の住所.距離", "元の住所.距離 > 30", 1)
	same = strings.Replace(same, "新しい住所.距離 >= 元の住所.距離", "元の住所.距離 <= 30", 1)
	same = strings.Replace(same, "新しい住所.距離 <= 30", "新しい住所.距離 <= 60", 1)
	same = strings.Replace(same, "新しい住所.距離 > 30", "新しい住所.距離 > 60", 1)
	doc = renderScoped(t, same, "サーバー", (*Model).valueTestsDoc)
	found := false
	for _, line := range strings.Split(doc, "\n") {
		if !strings.HasPrefix(line, "| 1-2 |") {
			continue
		}
		found = true
		cells := strings.Split(line, "|")
		if strings.TrimSpace(cells[len(cells)-3]) != strings.TrimSpace(cells[len(cells)-2]) {
			t.Errorf("同じレコードの2つの項目に、違う値が出ている: %s", line)
		}
		if !strings.Contains(line, "と同じレコード") {
			t.Errorf("同じレコードだと言っていない: %s", line)
		}
	}
	if !found {
		t.Errorf("同じレコードの行が無い:\n%s", doc)
	}
}

const sameRecordCompareSpec = `
actor 会員
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  entity 住所 { external "住所の登録は、この仕様には書かない" }
  entity 会員 {
    external "会員の登録は、この仕様には書かない"
    references 届け先: 住所 [1] "届け先の住所"
  }
  decision 範囲内か確かめる() {
    describe "配達の範囲を確かめる"
    result 範囲内
    fail 範囲外
  }
  decision 変えてよいか確かめる() {
    describe "いまの届け先から変えてよいか確かめる"
    result 変えてよい
    fail 遠すぎる
  }
  entry 届け先を変える command by 会員 {
    describe "届け先を変える"
    given 会員: 会員 "届け先を変える会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is 元の住所 {
      call 範囲内か確かめる() {
        when result 範囲内 {
          call 変えてよいか確かめる() {
            when result 変えてよい { move 会員.届け先: 元の住所 to 新しい住所; result 変えた }
            when fail 遠すぎる { fail 遠すぎる }
          }
        }
        when fail 範囲外 { fail 範囲外 }
      }
    }
    when 会員.届け先 is not 元の住所 { fail 届け先が違う }
  }
}

usecase 届け先を変える by 会員 {
  from サーバー.届け先を変える
  case 会員.届け先 is 元の住所 {
    case サーバー.範囲内か確かめる is 範囲内 {
      case サーバー.変えてよいか確かめる is 変えてよい { scenario 届け先を変える }
      case サーバー.変えてよいか確かめる is 遠すぎる { scenario 遠すぎる }
    }
    case サーバー.範囲内か確かめる is 範囲外 { scenario 範囲の外 }
  }
  case 会員.届け先 is not 元の住所 { scenario 届け先が違う }
}

values 距離 {
  item 距離: int 0..100 of サーバー.住所 { describe "店からの距離"; example 10 }
  サーバー.範囲内か確かめる is 範囲内 when 新しい住所.距離 <= 30
  サーバー.範囲内か確かめる is 範囲外 when 新しい住所.距離 > 30
  サーバー.変えてよいか確かめる is 変えてよい when 新しい住所.距離 < 元の住所.距離
  サーバー.変えてよいか確かめる is 遠すぎる when 新しい住所.距離 >= 元の住所.距離
}
`
