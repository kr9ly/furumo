package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const movedRefSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 0..1 "既定の届け先"
  }
  entity 住所 {
    state 状態: 登録済み { describe "登録した住所" }
  }
  entry 届け先を登録する command by 会員本人 {
    describe "最初の届け先を登録する"
    given 会員: 会員 "会員"
    given 住所: 住所 "登録する住所"
    when 会員.届け先 is null {
      move 会員.届け先: null to 住所
      result 登録した
    }
    when 会員.届け先 is not null { fail 登録済み }
  }
  entry 届け先を変える command by 会員本人 {
    describe "既定の届け先を変えて、送料を確かめる"
    given 会員: 会員 "会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is not 元の住所 { fail 変わっていた }
    when 会員.届け先 is 元の住所 {
      move 会員.届け先: 元の住所 to 新しい住所
      call 送料() {
        when result 無料 { result 変えた }
        when result 有料 { result 送料がかかる }
      }
    }
  }
  decision 送料() { result 無料; result 有料 }

}
actor 会員本人
values 送料 {
  item 距離: int 0..100 of 注文サーバー.住所 { describe "倉庫からの距離"; example 10 }
  注文サーバー.送料 is 無料 when 会員.届け先.距離 <= 30
  注文サーバー.送料 is 有料 when 会員.届け先.距離 > 30
}
usecase 届け先を変える by 会員本人 {
  from 注文サーバー.届け先を変える {
    case 注文サーバー.送料 is 無料 { scenario 無料になる }
    case 注文サーバー.送料 is 有料 { scenario 有料になる }
  }
}
`

// 関連端を move したあとに、関係をたどる名前で読むと、付け替える前のレコードの値になるので、エラーにする。
// given の名前で書けば読める。
func TestReadAfterReferenceMove(t *testing.T) {
	for src, wantError := range map[string]bool{
		movedRefSpec: true,
		// 同じ関係で決めた given があると、名前のままの項目は、書く時点でエラー
		strings.Replace(movedRefSpec, `given 元の住所: 住所 "いまの届け先の住所"`, `given 元の住所: 会員.届け先`, 1): true,
		strings.ReplaceAll(movedRefSpec, "会員.届け先.距離", "新しい住所.距離"):                            false,
	} {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("構文のエラー: %v", errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		reported := false
		for _, d := range diags {
			reported = reported || strings.Contains(d.Msg, "after the path moves") || strings.Contains(d.Msg, "a reference that move changes")
		}
		if reported != wantError {
			t.Errorf("エラーの有無 %v（期待 %v）: %v", reported, wantError, diags)
		}
	}
}
