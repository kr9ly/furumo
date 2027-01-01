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
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 住所 { external "この題材の操作では作らない"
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

// 関連端を move したあとに、関係をたどる名前で読むと、遷移先の given の項目として読む。
// 同じ関係で given を決めていると読み分けられないので、エラーにする。
func TestReadAfterReferenceMove(t *testing.T) {
	for src, wantError := range map[string]bool{
		movedRefSpec: false,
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
			reported = reported || readsMoved(d.Msg) || strings.Contains(d.Msg, "a reference that move changes")
		}
		if reported != wantError {
			t.Errorf("エラーの有無 %v（期待 %v）: %v", reported, wantError, diags)
		}
	}
}

// 名前が3つ以上の名前の最後の関連端の move と、process の中（入れ子を含む）の move は、読み替える。
// 途中の関連端を付け替えたあとと、付け替える操作があるときの呼び出しのあとは、読み替えられないのでエラーにする。
func TestReadAfterReferenceMoveForms(t *testing.T) {
	remote := strings.Replace(movedRefSpec, "system 注文サーバー as ネットワーク越し {", "system 倉庫 as ネットワーク越し {\n  entry 数える command by 注文サーバー { result 数えた }\n}\nsystem 注文サーバー as ネットワーク越し {", 1)
	remote = strings.Replace(remote, "      move 会員.届け先: 元の住所 to 新しい住所\n", "      call 倉庫.数える() { when result 数えた { }; when fail 通信エラー { fail 通信エラー } }\n", 1)
	other := strings.Replace(remote, "  entity 住所 {", "  entity 別の人 {\n    state 状態: 有効 { describe \"有効\" }\n    references 届け先: 住所 [0..1] \"届け先\"\n  }\n  entry 別の届け先を変える command by 会員本人 {\n    given 人: 別の人 \"人\"\n    given 先: 住所 \"先\"\n    given 前: 住所 \"前\"\n    when 人.届け先 is 前 { move 人.届け先: 前 to 先 }\n  }\n  entity 住所 {", 1)
	for name, c := range map[string]struct {
		src  string
		want bool
	}{
		"途中の関連端の move":          {movedRefMidSpec, false},
		"process の中の move":      {movedRefProcSpec, false},
		"入れ子の process の中の move": {movedRefNestedSpec, false},
		"途中の関連端を付け替えたあとに読む": {strings.NewReplacer(
			"  entity 住所 { external \"この題材の操作では作らない\"\n", "  entity 地域 {\n    state 状態: 登録済み { describe \"登録した地域\" }\n  }\n  entity 住所 { external \"この題材の操作では作らない\"\n    references 地域: 地域 [1] \"住所の地域\"\n",
			"of 注文サーバー.住所 {", "of 注文サーバー.地域 {",
			"会員.届け先.距離", "会員.届け先.地域.距離").Replace(movedRefSpec), true},
		"付け替えの無い呼び出し":               {remote, false},
		"別の entity の同じ名前の関連端を付け替える": {other, false},
		// 対照: 同じ呼び出しのあとで読み、付け替える操作がある
		"ほかの操作で付け替える関連端を、呼び出しのあとに読む": {strings.Replace(other, "人: 別の人", "人: 会員", 1), true},
	} {
		f, errs := syntax.Parse("g.furumospec", c.src)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", name, errs[0])
		}
		_, diags := Build([]*syntax.File{f})
		reported := false
		for _, d := range diags {
			reported = reported || readsMoved(d.Msg)
		}
		if reported != c.want {
			t.Errorf("%s: エラーの有無 %v（期待 %v）:%s", name, reported, c.want, errorsOnly(diags))
		}
	}
}

const movedRefMidSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 地域 { external "この題材の操作では作らない"
    state 状態: 登録済み { describe "登録した地域" }
  }
  entity 住所 { external "この題材の操作では作らない"
    references 地域: 地域 [1] "住所の地域"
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
    describe "届け先の地域を変えて、送料を確かめる"
    given 会員: 会員 "会員"
    given 住所: 住所 "届け先の住所"
    given 新しい地域: 地域 "新しい地域"
    given 元の地域: 地域 "いまの地域"
    when 会員.届け先 is not 住所 { fail 変わっていた }
    when 会員.届け先 is 住所 {
      when 住所.地域 is not 元の地域 { fail 変わっていた }
      when 住所.地域 is 元の地域 {
        move 住所.地域: 元の地域 to 新しい地域
        call 送料() {
          when result 無料 { result 変えた }
          when result 有料 { result 送料がかかる }
        }
      }
    }
  }
  decision 送料() { result 無料; result 有料 }

}
actor 会員本人
values 送料 {
  item 距離: int 0..100 of 注文サーバー.地域 { describe "倉庫からの距離"; example 10 }
  注文サーバー.送料 is 無料 when 会員.届け先.地域.距離 <= 30
  注文サーバー.送料 is 有料 when 会員.届け先.地域.距離 > 30
}
usecase 届け先を変える by 会員本人 {
  from 注文サーバー.届け先を変える {
    case 注文サーバー.送料 is 無料 { scenario 無料になる }
    case 注文サーバー.送料 is 有料 { scenario 有料になる }
  }
}
`

const movedRefProcSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 住所 { external "この題材の操作では作らない"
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
      call 付け替える()
      call 送料() {
        when result 無料 { result 変えた }
        when result 有料 { result 送料がかかる }
      }
    }
  }
  process 付け替える() {
    given 会員: 会員 "会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is 元の住所 { move 会員.届け先: 元の住所 to 新しい住所 }
    when 会員.届け先 is not 元の住所 { fail 変わっていた }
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

const movedRefNestedSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 住所 { external "この題材の操作では作らない"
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
      call 付け替える()
      call 送料() {
        when result 無料 { result 変えた }
        when result 有料 { result 送料がかかる }
      }
    }
  }
  process 付け替える() {
    call 付け替えを行う()
  }
  process 付け替えを行う() {
    given 会員: 会員 "会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is 元の住所 { move 会員.届け先: 元の住所 to 新しい住所 }
    when 会員.届け先 is not 元の住所 { fail 変わっていた }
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

// 読み替えた分岐点では、付け替えたあとの値を、遷移先の given の項目として読む。
func TestReadAfterReferenceMoveRewritten(t *testing.T) {
	for name, src := range map[string]string{"名前2つ": movedRefSpec, "名前3つ": movedRefMidSpec, "process の中": movedRefProcSpec, "入れ子の process の中": movedRefNestedSpec} {
		f, errs := syntax.Parse("g.furumospec", src)
		if len(errs) > 0 {
			t.Fatalf("%s: 構文のエラー: %v", name, errs[0])
		}
		m, diags := Build([]*syntax.File{f})
		for _, d := range diags {
			if readsMoved(d.Error()) {
				t.Errorf("%s: %s", name, d.Msg)
			}
		}
		scope := []string{"注文サーバー"}
		data, design := renderTestDataScope(t, m, scope), renderTestDesign(t, m, scope)
		if !strings.Contains(data, "の距離が31") || strings.Contains(data+design, "「会員」の届け先の") {
			t.Errorf("%s: 読み替えた項目になっていない:\n%s\n%s", name, data, design)
		}
	}
}

// setup で書き換えた値は、付け替えたあとに読む遷移先の given の項目につながる。
func TestReadAfterReferenceMoveChained(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", movedRefSetupSpec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, _ := Build([]*syntax.File{f})
	data := renderTestDataScope(t, m, []string{"注文サーバー"})
	for _, want := range []string{"手順1のあと: 「新しい届け先の住所」の距離", "| 25 | 30 | 30 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

const movedRefSetupSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 住所 { external "この題材の操作では作らない"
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
  entry 倉庫を移す command by 会員本人 {
    describe "住所の距離を書き換える"
    given 住所: 住所 "書き換える住所"
    when 住所.状態 is 登録済み {
      call 移す() {
        when result 移した { result 移した }
        when result 移せない { result 移せない }
      }
    }
  }
  decision 移す() { result 移した; result 移せない }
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
  注文サーバー.移す is 移した when 住所.距離 <= 90
  注文サーバー.移す is 移せない when 住所.距離 > 90
  after 注文サーバー.移す is 移した { 住所.距離 to 住所.距離 + 5 }
  注文サーバー.送料 is 無料 when 会員.届け先.距離 <= 30
  注文サーバー.送料 is 有料 when 会員.届け先.距離 > 30
}
usecase 倉庫を移す by 会員本人 {
  from 注文サーバー.倉庫を移す {
    case 注文サーバー.移す is 移した { scenario 住所の距離を書き換える }
    case 注文サーバー.移す is 移せない { scenario 距離が大きいと書き換えない }
  }
}
usecase 届け先を変える by 会員本人 {
  from 注文サーバー.届け先を変える {
    case 注文サーバー.送料 is 無料 { scenario 無料になる { setup 住所の距離を書き換える as 移動; given 新しい住所 is 移動.住所; new 元の住所 } }
    case 注文サーバー.送料 is 有料 { scenario 有料になる }
  }
}
`

// ほかの system の呼び出しの結果に付く after は、待ったあとに読むので、ほかの操作が付け替えられる名前はエラーにする。
func TestReadInAfterOfRemoteCall(t *testing.T) {
	f, errs := syntax.Parse("g.furumospec", movedRefRemoteAfterSpec)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	_, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if readsMoved(d.Error()) {
			return
		}
	}
	t.Errorf("エラーが無い: %d diags", len(diags))
}

const movedRefRemoteAfterSpec = `shape ネットワーク越し {
  fail 通信エラー not applied
}
system 注文サーバー as ネットワーク越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 { describe "有効な会員" }
    references 届け先: 住所 [0..1] "既定の届け先"
  }
  entity 住所 { external "この題材の操作では作らない"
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
  entry 距離を測り直す command by 会員本人 {
    describe "いまの届け先の距離を測り直す"
    given 会員: 会員 "会員"
    when 会員.届け先 is not null {
      call 地図サーバー.測る() {
        when result 測れた { result 測り直した }
        when fail 通信エラー { fail 通信エラー }
      }
    }
    when 会員.届け先 is null { fail 未登録 }
  }
  entry 届け先を変える command by 会員本人 {
    describe "既定の届け先を変えて、送料を確かめる"
    given 会員: 会員 "会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is not 元の住所 { fail 変わっていた }
    when 会員.届け先 is 元の住所 {
      call 送料() {
        when result 無料 { result 変えた }
        when result 有料 { result 送料がかかる }
      }
    }
  }
  entry 付け替える command by 会員本人 {
    describe "届け先を付け替える"
    given 会員: 会員 "会員"
    given 新しい住所: 住所 "新しい届け先の住所"
    given 元の住所: 住所 "いまの届け先の住所"
    when 会員.届け先 is 元の住所 {
      move 会員.届け先: 元の住所 to 新しい住所
      result 付け替えた
    }
    when 会員.届け先 is not 元の住所 { fail 変わっていた }
  }
  decision 送料() { result 無料; result 有料 }

}
system 地図サーバー as ネットワーク越し {
  entry 測る query by 注文サーバー {
    describe "距離を測る"
    result 測れた
  }
}
actor 会員本人
values 送料 {
  item 距離: int 0..100 of 注文サーバー.住所 { describe "倉庫からの距離"; example 10 }
  after 地図サーバー.測る is 測れた { 会員.届け先.距離 to 会員.届け先.距離 + 5 }
  注文サーバー.送料 is 無料 when 会員.届け先.距離 <= 30
  注文サーバー.送料 is 有料 when 会員.届け先.距離 > 30
}
usecase 届け先を変える by 会員本人 {
  from 注文サーバー.届け先を変える {
    case 注文サーバー.送料 is 無料 { scenario 無料になる }
    case 注文サーバー.送料 is 有料 { scenario 有料になる }
  }
}
usecase 距離を測り直す by 会員本人 {
  from 注文サーバー.距離を測り直す {
    case 地図サーバー.測る is 測れた { scenario 距離を測り直す }
  }
}
`

func errorsOnly(diags []*syntax.Error) (out string) {
	for _, d := range diags {
		if s := d.Error(); !strings.Contains(s, "warning:") {
			out += "\n" + s
		}
	}
	return out
}

// 付け替えたあとの after は、遷移先の given の項目を変える。
func TestAfterRewritesMovedReference(t *testing.T) {
	src := strings.Replace(movedRefSpec, "  注文サーバー.送料 is 無料", "  after 注文サーバー.送料 is 無料 { 会員.届け先.距離 to 会員.届け先.距離 + 1 }\n  注文サーバー.送料 is 無料", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	if out := errorsOnly(diags); out != "" {
		t.Fatalf("エラー:%s", out)
	}
	data := renderTestDataScope(t, m, []string{"注文サーバー"})
	for _, want := range []string{"期待値: 「新しい届け先の住所」の距離", "| 30 | 31 |"} {
		if !strings.Contains(data, want) {
			t.Errorf("%q が無い:\n%s", want, data)
		}
	}
}

// 付け替えたあとか、ほかの system を待ったあとに読む項目のエラーか。
func readsMoved(msg string) bool {
	return strings.Contains(msg, "after a move changes the record") || strings.Contains(msg, "after the path waits for another system")
}

// 待ったあとでも、同じ経路の move が付け替えたあとは、遷移先が決まる。
func TestReadAfterWaitAndOwnMove(t *testing.T) {
	src := strings.Replace(movedRefSpec, "system 注文サーバー as ネットワーク越し {", "system 在庫サーバー as ネットワーク越し {\n  entry 確かめる query by 注文サーバー { describe \"在庫を確かめる\"; result ある }\n}\nsystem 注文サーバー as ネットワーク越し {", 1)
	src = strings.Replace(src, "      move 会員.届け先: 元の住所 to 新しい住所\n", "      call 在庫サーバー.確かめる() { when result ある { }; when fail 通信エラー { fail 通信エラー } }\n      move 会員.届け先: 元の住所 to 新しい住所\n", 1)
	f, errs := syntax.Parse("g.furumospec", src)
	if len(errs) > 0 {
		t.Fatalf("構文のエラー: %v", errs[0])
	}
	m, diags := Build([]*syntax.File{f})
	for _, d := range diags {
		if readsMoved(d.Error()) {
			t.Fatalf("エラーがある: %s", d.Msg)
		}
	}
	data := renderTestDataScope(t, m, []string{"注文サーバー"})
	if !strings.Contains(data, "「新しい届け先の住所」の距離が31") {
		t.Errorf("遷移先の項目になっていない:\n%s", data)
	}
}
