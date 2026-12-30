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
    given 会員: 会員 [0..1] "登録するメールアドレスの会員"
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

// テストデータの、存在しないレコードの項目の欄は「存在しない」。後で消すレコードの値は、期待値も事後条件も書かない。
func TestAbsentRecordInTestData(t *testing.T) {
	src := strings.Replace(absentSpec, "    delete 会員\n    call 特典を判定する() {\n      when result 対象 { result 返金して退会 }\n      when result 対象外 { result 退会完了 }\n    }\n",
		"    call 特典を判定する() {\n      when result 対象 { delete 会員; result 返金して退会 }\n      when result 対象外 { delete 会員; result 退会完了 }\n    }\n", 1)
	src = strings.Replace(src, "  サーバー.特典を判定する is 対象 when", "  after サーバー.特典を判定する is 対象 { 会員.ポイント to 会員.ポイント - 100 }\n  サーバー.特典を判定する is 対象 when", 1)
	src = strings.Replace(src, "    given 会員: 会員 [0..1] \"登録するメールアドレスの会員\"\n", "    given 会員: 会員 [0..1] \"登録するメールアドレスの会員\"\n    given 紹介者: 会員 \"紹介した会員\"\n", 1)
	src = strings.Replace(src, "    when 会員 is null {\n", "    when 会員 is null {\n      call 紹介を判定する() {\n        when result あり { }\n        when result なし { }\n      }\n", 1)
	src = strings.Replace(src, "  decision 特典を判定する()", "  decision 紹介を判定する() { result あり; result なし }\n  decision 特典を判定する()", 1)
	src = strings.Replace(src, "  item ポイント", "  item 紹介数: int 0..10 of サーバー.会員 { describe \"紹介した数\"; example 1 }\n  サーバー.紹介を判定する is あり when 紹介者.紹介数 >= 1\n  サーバー.紹介を判定する is なし when 紹介者.紹介数 < 1\n  item ポイント", 1)
	src += "usecase 退会する by 利用者 {\n  from サーバー.退会する { scenario 退会する }\n}\n"
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	if out := errorsOnly(diags); out != "" {
		t.Fatalf("エラー:%s", out)
	}
	scope := []string{"サーバー"}
	data := renderTestDataScope(t, m, scope)
	for _, want := range []string{"| 1 | 存在しない |", "| - | 100 | 0 |", "| ID | テスト条件 | ポイント |\n"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
	for i := range m.seqs {
		sq := &m.seqs[i]
		if strings.Join(sq.from.Path, ".") != "サーバー.退会する" {
			continue
		}
		for _, c := range m.casesOf(*sq) {
			for _, text := range m.afterTexts(sq, c.p) {
				t.Errorf("消すレコードの値が事後条件にある: %s", text)
			}
		}
	}
}
