package model

import (
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

const uniqueAfterSpec = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 注文 { state 状態: 受付 { describe "受け付けた注文" } }
  entity 明細 {
    unique 注文, 行番号
    state 出荷: 未出荷 { describe "未出荷の明細" }
    references 注文: 注文 [1] "明細の注文"
  }
  decision 番号を変えられるか() { result 変える; result 変えない }
  entry 番号を変える command by 利用者 {
    describe "明細の番号を変える"
    given 明細: 明細 "開いている明細"
    given 重複: 明細 [0..1] { 番号 is 新しい番号 }
    when 重複 is not null { fail 使用中 }
    when 重複 is null {
    call 番号を変えられるか() {
      when result 変える { result 変えた }
      when result 変えない { result 変えない }
    }
    }
  }
  decision 数を判定する() { result 多い; result 少ない }
  entry 明細を確かめる query by 利用者 {
    describe "明細を確かめる"
    given 注文: 注文 "開いている注文"
    given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }
    when 明細 is null { fail 明細なし }
    when 明細 is not null {
      call 数を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
values 明細の値 {
  item 入力の行番号: int 1..10 of environment { describe "入力した行番号"; example 2 }
  item 行番号: int 1..10 of サーバー.明細 { describe "明細の行番号"; example 1 }
  item 番号: int 1..99 of サーバー.明細 { describe "一意の番号"; example 7; unique }
  item 新しい番号: int 1..99 of environment { describe "入力した番号"; example 8 }
  サーバー.番号を変えられるか is 変える when 新しい番号 > 0
  サーバー.番号を変えられるか is 変えない when 新しい番号 <= 0
  after サーバー.番号を変えられるか is 変える { 明細.番号 to 新しい番号 }
  サーバー.数を判定する is 多い when 明細.行番号 > 5
  サーバー.数を判定する is 少ない when 明細.行番号 <= 5
}
usecase 明細を確かめる by 利用者 {
  from サーバー.明細を確かめる {
    case 明細 is null { scenario 無い }
    case 明細 is not null {
      case サーバー.数を判定する is 多い { scenario 多い }
      case サーバー.数を判定する is 少ない { scenario 少ない }
    }
  }
}
usecase 番号を変える by 利用者 {
  from サーバー.番号を変える {
    case 重複 is not null { scenario 使用中 }
    case 重複 is null {
    case サーバー.番号を変えられるか is 変える { scenario 変える }
    case サーバー.番号を変えられるか is 変えない { scenario 変えない }
    }
  }
}
`

const uniqueCreateSpec = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }
system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 注文 { state 状態: 受付 { describe "受け付けた注文" } }
  entity 明細 {
    unique 注文, 行番号
    state 出荷: 未出荷 { describe "未出荷の明細" }
    references 注文: 注文 [1] "明細の注文"
  }
  decision 数を判定する() { result 多い; result 少ない }
  entry 明細を足す command by 利用者 {
    describe "明細を足す"
    given 注文: 注文 "開いている注文"
    given 同じ: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }
    when 同じ is not null { fail 登録済み }
    when 同じ is null {
      create 明細: 明細 "足した明細" { 注文 = 注文; 行番号 = 1 }
      result 足した
    }
  }
  entry 明細を確かめる query by 利用者 {
    describe "明細を確かめる"
    given 注文: 注文 "開いている注文"
    given 明細: 明細 [0..1] { 注文 is 注文 and 行番号 is 入力の行番号 }
    when 明細 is null { fail 明細なし }
    when 明細 is not null {
      call 数を判定する() {
        when result 多い { result 多い }
        when result 少ない { result 少ない }
      }
    }
  }
}
values 明細の値 {
  item 入力の行番号: int 1..10 of environment { describe "入力した行番号"; example 2 }
  item 行番号: int 1..10 of サーバー.明細 { describe "明細の行番号"; example 1 }
  サーバー.数を判定する is 多い when 明細.行番号 > 5
  サーバー.数を判定する is 少ない when 明細.行番号 <= 5
}
usecase 明細を確かめる by 利用者 {
  from サーバー.明細を確かめる {
    case 明細 is null { scenario 無い }
    case 明細 is not null {
      case サーバー.数を判定する is 多い { scenario 多い }
      case サーバー.数を判定する is 少ない { scenario 少ない }
    }
  }
}
`

func uniqueErrors(t *testing.T, src string) string {
	t.Helper()
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	out := ""
	for _, d := range diags {
		if strings.Contains(d.Msg, "may already exist") {
			out += d.Msg + "\n"
		}
	}
	return out
}

// 一意の組の項目を after で変える前に、書く値で選んだ given が無いことを確かめる。
func TestAfterChangesUniqueItem(t *testing.T) {
	if got := uniqueErrors(t, uniqueAfterSpec); got != "" {
		t.Errorf("確かめているのにエラー:\n%s", got)
	}
	got := uniqueErrors(t, strings.Replace(uniqueAfterSpec, "番号 is 新しい番号 }", "番号 is 7 }", 1))
	if !strings.Contains(got, `check that a given chosen by "番号 is 新しい番号" is null`) {
		t.Errorf("別の値で確かめた形がエラーでない:\n%s", got)
	}
}

// create が一意の組の項目に書く値と、given が確かめる値をそろえる。
func TestCreateWritesUniqueItem(t *testing.T) {
	if got := uniqueErrors(t, uniqueCreateSpec); !strings.Contains(got, `choose the given by "行番号 is 1"`) {
		t.Errorf("別の値で確かめた形がエラーでない:\n%s", got)
	}
	if got := uniqueErrors(t, strings.Replace(uniqueCreateSpec, "行番号 is 入力の行番号 }\n    when 同じ", "行番号 is 1 }\n    when 同じ", 1)); got != "" {
		t.Errorf("同じ値で確かめているのにエラー:\n%s", got)
	}
}
