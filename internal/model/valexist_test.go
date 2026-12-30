package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const absentSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system サーバー as ネットワーク越し {
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" }
  }
  entry 会員を登録する command by 利用者 {
    describe "会員を登録する"
    given 会員: 会員 0..1 "登録するメールアドレスの会員"
    when 会員 is not null {
      call 特典を判定する() {
        when result 対象 { fail 登録済み }
        when result 対象外 { fail 登録済み }
      }
    }
    when 会員 is null {
      create 会員 { 状態 = 有効 }
      result 登録完了
    }
  }
  entry 退会する command by 利用者 {
    describe "会員を退会する"
    given 会員: 会員 "ログインしている会員"
    delete 会員
    call 特典を判定する() {
      when result 対象 { result 返金して退会 }
      when result 対象外 { result 退会完了 }
    }
  }
  decision 特典を判定する() { result 対象; result 対象外 }
}
actor 利用者
values 会員の値 {
  item ポイント: int 0..1000 of サーバー.会員 { describe "会員のポイント"; example 10 }
  サーバー.特典を判定する is 対象 when 会員.ポイント >= 100
  サーバー.特典を判定する is 対象外 when 会員.ポイント < 100
}
usecase 会員を登録する by 利用者 {
  from サーバー.会員を登録する {
    case 会員 is null { scenario 会員を登録する }
    case 会員 is not null { scenario 登録済みでは登録できない }
  }
}
`

// 存在しないレコードの項目を読む経路は、エラーにする。存在する分岐で読むのは、エラーにしない。
func TestReadItemOfAbsentRecord(t *testing.T) {
	// 作る前の分岐で呼ぶ判断
	before := strings.Replace(absentSpec, "    when 会員 is null {\n", "    when 会員 is null {\n      call 特典を判定する() {\n        when result 対象 { }\n        when result 対象外 { }\n      }\n", 1)
	// 消したあとに呼ぶ判断
	deleted := absentSpec + "usecase 退会する by 利用者 {\n  from サーバー.退会する { scenario 退会する }\n}\n"
	for name, c := range map[string]struct {
		src  string
		want bool
	}{
		"存在する分岐で読む": {absentSpec, false},
		"作る前に読む":    {before, true},
		"消したあとに読む":  {deleted, true},
	} {
		f, errs := syntax.Parse("g.furumospec", c.src)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", name, errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		out := errorsOnly(diags)
		if got := strings.Contains(out, `where "会員" does not exist`); got != c.want {
			t.Errorf("%s: エラーの有無 %v（期待 %v）:%s", name, got, c.want, out)
		}
	}
}
