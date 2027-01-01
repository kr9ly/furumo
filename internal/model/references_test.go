package model

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kr9ly/furumo/internal/syntax"
)

// 関係を使う system。会員の統合と、端末と認証キー。
const refSys = `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 確定 | 統合済み
    references 統合先: 会員 [0..1] "統合先の会員"
    references 統合元: 会員 [*] inverse 統合先 "統合元の会員"
  }
  entity 端末 { external "この題材の操作では作らない"
    state 状態: 登録済み | 失効済み
    references いまの認証キー: 認証キー [0..1] "端末がいま使っている認証キー"
  }
  entity 認証キー { external "この題材の操作では作らない"
    state 状態: 有効 | 無効
    references 端末: 端末 [1] "この認証キーを使う端末"
  }
`

func refErrs(t *testing.T, body string) []string {
	t.Helper()
	var out []string
	for _, d := range build(t, refSys+body+"\n}\n") {
		if !d.Note {
			out = append(out, d.Msg)
		}
	}
	return out
}

// 決めた形で書いた宣言、関係で決める given、関連端の条件と move は、名前の解決を通る。
func TestReferencesResolve(t *testing.T) {
	errs := refErrs(t, `
  entry 統合する command by 管理者 {
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.統合先 is null {
        move 統合元.統合先: null to 統合先
        result 統合完了
      }
      when 統合元.統合先 is not null { fail 統合済み }
    }
  }
  entry 取得する query by 管理者 {
    given キー: 認証キー "端末が添えた認証キー"
    given 端末: キー.端末
    when キー.端末.状態 is 失効済み { fail 認証エラー }
    when 端末.状態 is 登録済み { result 取得完了 }
  }
  entry 発行する command by 管理者 {
    given 端末: 端末 "発行する端末"
    given キー: 認証キー "新しいキー"
    move キー.端末: null to 端末
    result 発行完了
  }
  entry 再発行する command by 管理者 {
    given 端末: 端末 "再発行する端末"
    given 前のキー: 端末.いまの認証キー
    given 新しいキー: 認証キー "新しいキー"
    when 端末.いまの認証キー is null { fail 無い }
    when 端末.いまの認証キー is not null {
      move 端末.いまの認証キー: 前のキー to 新しいキー
      result 再発行完了
    }
  }
  entry 一覧を取得する query by 管理者 {
    given 会員: 会員 "一覧の会員"
    when any 会員.統合元.状態 is 統合済み { result 統合先 }
    when none 会員.統合元.状態 is 統合済み { result 統合先でない }
  }`)
	for _, e := range errs {
		// 取得する は、キーが端末を指す前にも読めるので、多重度 1 の報告は出る。名前の解決のエラーではない
		if strings.Contains(e, "may not point at a record yet") {
			continue
		}
		for _, w := range []string{"reference", "null", "given", "does not exist", "inverse", "many"} {
			if strings.Contains(e, w) {
				t.Errorf("名前の解決のエラーが出た: %s", e)
				break
			}
		}
	}
}

func TestReferencesResolveErrors(t *testing.T) {
	cases := []struct {
		name string
		decl string // entity の宣言に足す行（会員の中）
		body string
		want string
	}{
		{"無い種類", `references 先: 無い [1] "説明"`, ``, `entity "無い" does not exist`},
		{"stateと同じ名前", `references 状態: 会員 [1] "説明"`, ``, `duplicate state, many, or reference "状態"`},
		{"無いもとの方向", `references 逆: 会員 [*] inverse 無い "説明"`, ``, `reference "無い" does not exist in entity "会員"`},
		{"逆方向の逆方向", `references 逆: 会員 [*] inverse 統合元 "説明"`, ``, `is itself an inverse of`},
		{"逆方向が2つ", `references 逆: 会員 [*] inverse 統合先 "説明"`, ``, `already has an inverse`},
		{"種類の合わない逆方向", `references 逆: 端末 [*] inverse いまの認証キー "説明"`, ``, `points at entity "認証キー", not "会員"`},
		{"説明の無いgiven", ``, `entry e query by 管理者 {
    given キー: 認証キー
    result 済み }`, `given needs a description`},
		{"多重度*でgivenを決める", ``, `entry e query by 管理者 {
    given 会員: 会員 "説明"
    given 元: 会員.統合元
    result 済み }`, `multiplicity *`},
		{"無い関連端でgivenを決める", ``, `entry e query by 管理者 {
    given キー: 認証キー "説明"
    given 端末: キー.無い
    result 済み }`, `reference "無い" does not exist in entity "認証キー"`},
		{"逆方向のmove", ``, `entry e command by 管理者 {
    given 会員: 会員 "説明"
    given 元: 会員 "説明"
    move all 会員.統合元: null to 元
    result 済み }`, `an inverse cannot be changed`},
		{"多重度1にnull", ``, `entry e command by 管理者 {
    given キー: 認証キー "説明"
    when キー.端末 is null { result 無い }
    result 済み }`, `null cannot be compared with it`},
		{"多重度1の遷移先にnull", ``, `entry e command by 管理者 {
    given キー: 認証キー "説明"
    given 端: 端末 "説明"
    move キー.端末: 端 to null
    result 済み }`, `null can be written only as a source value of move`},
		{"種類の違うgivenと比べる", ``, `entry e query by 管理者 {
    given 会員: 会員 "説明"
    given キー: 認証キー "説明"
    when 会員.統合先 is キー { result 同じ }
    result 済み }`, `points at entity "会員". "キー" is a given of entity "認証キー"`},
		{"多重度*にanyを書かない", ``, `entry e query by 管理者 {
    given 会員: 会員 "説明"
    when 会員.統合元.状態 is 統合済み { result 済み }
    result 済み }`, `write none, any, or all`},
		{"多重度1にanyを書く", ``, `entry e query by 管理者 {
    given キー: 認証キー "説明"
    when any キー.端末.状態 is 失効済み { result 済み }
    result 済み }`, `is not a many state. any cannot be written`},
		{"関連端の中の値", ``, `entry e command by 管理者 {
    given 会員: 会員 "説明"
    given 先: 会員 "説明"
    move 会員.統合先: null to 先 { 状態 = 確定 }
    result 済み }`, `conditions or values in { } cannot be written`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			src := refSys
			if c.decl != "" {
				src = strings.Replace(src, `references 統合先: 会員 [0..1]`, c.decl+"\n    references 統合先: 会員 [0..1]", 1)
			}
			var got []string
			for _, d := range build(t, src+c.body+"\n}\n") {
				got = append(got, d.Msg)
			}
			for _, g := range got {
				if strings.Contains(g, c.want) {
					return
				}
			}
			t.Errorf("%q を含む報告が無い。報告: %q", c.want, got)
		})
	}
}

// フロー解析と分岐の検査が、関連端を読む。
func TestReferencesFlow(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string // 空なら、このエラーが出ないこと（notWant）
		not  string
	}{
		{"nullの分岐が無い", `entry e command by 管理者 {
    given 元: 会員 "説明"
    given 先: 会員 "説明"
    when 元.統合先 is null { result 無い }
  }`, `no when matches this combination: "元.統合先" is`, ``},
		{"nullと、nullでない分岐", `entry e command by 管理者 {
    given 元: 会員 "説明"
    when 元.統合先 is null { result 無い }
    when 元.統合先 is not null { result ある }
  }`, ``, `no when matches`},
		{"関係で決めたgivenの名前にそろえる", `entry e query by 管理者 {
    given キー: 認証キー "説明"
    given 端末: キー.端末
    when キー.端末.状態 is 失効済み { fail 失効 }
    when 端末.状態 is 登録済み { result 取得完了 }
  }`, ``, `no when matches`},
		{"指す先が無いかもしれないレコードを読む", `entry e command by 管理者 {
    given 端末: 端末 "説明"
    given キー: 端末.いまの認証キー
    when キー.状態 is 有効 { result 有効 }
    when キー.状態 is 無効 { result 無効 }
  }`, `"端末.いまの認証キー" may point at no record at this point, and "キー.状態" reads that record`, ``},
		{"nullの分岐のあとで読む", `entry e command by 管理者 {
    given 端末: 端末 "説明"
    given キー: 端末.いまの認証キー
    when 端末.いまの認証キー is null { result 無い }
    when 端末.いまの認証キー is not null {
      when キー.状態 is 有効 { result 有効 }
      when キー.状態 is 無効 { result 無効 }
    }
  }`, ``, `may point at no record`},
		{"遷移元が合わない", `entry e command by 管理者 {
    given 元: 会員 "説明"
    given 先: 会員 "説明"
    move 元.統合先: null to 先
    result 済み
  }`, `"元.統合先" may be`, ``},
		{"遷移元を分岐で確かめたmove", `entry e command by 管理者 {
    given 元: 会員 "説明"
    given 先: 会員 "説明"
    when 元.統合先 is null { move 元.統合先: null to 先; result 済み }
    when 元.統合先 is not null { result 済み }
  }`, ``, `may be`},
		{"関係で決めたgivenを指すmove", `entry e command by 管理者 {
    given 端末: 端末 "説明"
    given 前: 端末.いまの認証キー
    given 新: 認証キー "説明"
    when 端末.いまの認証キー is null { result 無い }
    when 端末.いまの認証キー is not null { move 端末.いまの認証キー: 前 to 新; result 済み }
  }`, ``, `may be`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, d := range build(t, refSys+c.body+"\n}\n") {
				got = append(got, d.Msg)
			}
			found := false
			for _, g := range got {
				if c.want != "" && strings.Contains(g, c.want) {
					found = true
				}
				if c.not != "" && strings.Contains(g, c.not) {
					t.Errorf("%q を含む報告が出た: %s", c.not, g)
				}
			}
			if c.want != "" && !found {
				t.Errorf("%q を含む報告が無い。報告: %q", c.want, got)
			}
		})
	}
}

// 状態のグラフが、関連端を追う。多重度 1 の関連端を結ぶ前に読む経路を、照会のトリガーからも見つける。
func TestReferencesGraph(t *testing.T) {
	src := func(link string) string {
		return `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 端末 {
    state 状態: 未登録 | 登録済み
  }
  entity 認証キー {
    state 状態: 未発行 | 有効
    references 端末: 端末 [1] "この認証キーを使う端末"
  }
  entry 登録する command by 管理者 {
    given 端末: 端末 "登録する端末"
    given キー: 認証キー "発行する認証キー"
    when 端末.状態 is 登録済み { fail 登録済み }
    when 端末.状態 is 未登録 {
      when キー.状態 is 有効 { fail 発行済み }
      when キー.状態 is 未発行 {
        move 端末.状態: 未登録 to 登録済み
        move キー.状態: 未発行 to 有効
        ` + link + `
        result 登録完了
      }
    }
  }
  entry 取得する query by 管理者 {
    given キー: 認証キー "添えた認証キー"
    given 端末: キー.端末
    when キー.状態 is 未発行 { fail 認証エラー }
    when キー.状態 is 有効 {
      when 端末.状態 is 未登録 { fail 未登録 }
      when 端末.状態 is 登録済み { result 取得完了 }
    }
  }
}
`
	}
	has := func(link string) bool {
		for _, d := range build(t, src(link)) {
			if strings.Contains(d.Msg, `"キー.端末" may not point at a record yet at this point`) {
				return true
			}
		}
		return false
	}
	if !has("") {
		t.Errorf("結ばない登録のあとに取得する経路を、報告していない")
	}
	if has("move キー.端末: null to 端末") {
		t.Errorf("結ぶ登録でも、報告した")
	}
}

// state の無い entity（結ぶだけのレコード）の関連端も、状態のグラフが確かめる（スライスに入る）。
func TestReferencesStatelessEntity(t *testing.T) {
	for _, d := range build(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 {
    state 状態: 有効 { describe "確定の会員" } | 退会済み { describe "退会済みの会員" }
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
  }
  entity 所属 {
    references 会員: 会員 [1] "所属する会員"
    references グループ: グループ [1] "所属先のグループ"
  }
  entry 所属させる command by 管理者 {
    given 所: 所属 "作る所属"
    given 会員: 会員 "所属させる会員"
    given 先: グループ "所属先のグループ"
    move 所.会員: null to 会員
    move 所.グループ: null to 先
    result 所属させた
  }
  entry 所属の会員を取得する query by 管理者 {
    given 所: 所属 "読む所属"
    given 員: 所.会員
    given 先: 所.グループ
    when 員.状態 is 有効 {
      when 先.状態 is 有効 { result 取得完了 }
      when 先.状態 is 削除済み { fail 削除済みのグループ }
    }
    when 員.状態 is 退会済み { fail 退会済みの会員 }
  }
}
`) {
		if strings.Contains(d.Msg, "may not point at a record yet") && strings.Contains(d.Msg, "nothing in its while or when rules it out") {
			t.Errorf("グラフが確かめていない: %s", d.Msg)
		}
	}
}

// 作ったかを state で書いた結ぶだけのレコードは、照会がスライスの外の state を読んでも、グラフが確かめて報告しない。
func TestReferencesLinkRecordWithState(t *testing.T) {
	for _, d := range build(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 {
    state 状態: 有効 { describe "確定の会員" } | 退会済み { describe "退会済みの会員" }
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
  }
  entity 所属 {
    state 状態: 未作成 { describe "未作成の所属" } | 作成済み { describe "作成済みの所属" }
    references 会員: 会員 [1] "所属する会員"
    references グループ: グループ [1] "所属先のグループ"
  }
  entry 所属させる command by 管理者 {
    given 所: 所属 "作る所属"
    given 会員: 会員 "所属させる会員"
    given 先: グループ "所属先のグループ"
    when 所.状態 is 作成済み { fail 作成済み }
    when 所.状態 is 未作成 {
    move 所.状態: 未作成 to 作成済み
    move 所.会員: null to 会員
    move 所.グループ: null to 先
    result 所属させた
    }
  }
  entry 所属の会員を取得する query by 管理者 {
    given 所: 所属 "読む所属"
    given 員: 所.会員
    given 先: 所.グループ
    when 所.状態 is 未作成 { fail 無い所属 }
    when 所.状態 is 作成済み {
    when 員.状態 is 有効 {
      when 先.状態 is 有効 { result 取得完了 }
      when 先.状態 is 削除済み { fail 削除済みのグループ }
    }
    when 員.状態 is 退会済み { fail 退会済みの会員 }
    }
  }
}
`) {
		if strings.Contains(d.Msg, "may not point at a record yet") || strings.Contains(d.Msg, "which is not written as a source value") {
			t.Errorf("報告が出た: %s", d.Msg)
		}
	}
}

// add、remove と、右側を書かない none、any の名前の解決。
func TestReferencesSetChange(t *testing.T) {
	sys := `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 { external "この題材の操作では作らない"
    state 状態: 有効 | 退会済み
    references グループ: グループ [*] "会員を追加したグループ"
    references 推薦者: 会員 [0..1] "推薦者の会員"
    many 連絡先 { state 種類: 電話 | メール }
  }
  entity グループ { external "この題材の操作では作らない"
    state 状態: 有効 | 削除済み
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  entry 退会する command by 管理者 {
    given 員: 会員 "退会する会員"
    move 員.状態: 有効 | 退会済み to 退会済み
    result 退会した
  }
`
	cases := []struct {
		name, body, want string
	}{
		{"add", `entry e command by 管理者 {
    given 会員: 会員 "入れる会員"
    given 先: グループ "追加先のグループ"
    when any 会員.グループ is 先 { fail 追加済み }
    when none 会員.グループ is 先 { add 先 to 会員.グループ; result 済み } }`, ``},
		{"remove", `entry e command by 管理者 {
    given 会員: 会員 "外す会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 追加されていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 済み } }`, ``},
		{"右側を書かないnoneとany", `entry e query by 管理者 {
    given 消す: グループ "消すグループ"
    given 員: 会員 "会員"
    when none 消す.会員 { result 空 }
    when any 消す.会員 {
      when none 員.連絡先 { result 連絡先が無い }
      when any 員.連絡先 { result 連絡先がある }
    }
  }`, ``},
		{"逆方向にadd", `entry e command by 管理者 {
    given 員: 会員 "会員"
    given 先: グループ "グループ"
    add 員 to 先.会員
    result 済み }`, `an inverse cannot be changed`},
		{"多重度0..1にadd", `entry e command by 管理者 {
    given 員: 会員 "会員"
    given 推: 会員 "推薦者"
    add 推 to 員.推薦者
    result 済み }`, `has multiplicity 0..1. add changes a reference of multiplicity *`},
		{"種類の違う1件", `entry e command by 管理者 {
    given 員: 会員 "会員"
    given 他: 会員 "会員"
    add 他 to 員.グループ
    result 済み }`, `"員.グループ" points at entity "グループ". "他" is a given of entity "会員"`},
		{"stateに右側を書かないnone", `entry e query by 管理者 {
    given 員: 会員 "会員"
    when none 員.状態 { result 空 }
    when any 員.状態 { result ある }
  }`, `without "is" can be written only for a many or a reference of multiplicity *`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, d := range build(t, sys+c.body+"\n}\n") {
				if !d.Note {
					got = append(got, d.Msg)
				}
			}
			if c.want == "" {
				for _, g := range got {
					t.Errorf("エラーが出た: %s", g)
				}
				return
			}
			for _, g := range got {
				if strings.Contains(g, c.want) {
					return
				}
			}
			t.Errorf("%q を含む報告が無い。報告: %q", c.want, got)
		})
	}
}

// state を持たない many にも、右側を書かない none と any を書ける（件があるかだけを読む）。
func TestReferencesStatelessMany(t *testing.T) {
	for _, d := range build(t, `actor 利用者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 注文 { external "この題材の操作では作らない"
    state 状態: 仮 | 確定
    many 明細 { }
  }
  entry 確定する command by 利用者 {
    given 注文: 注文 "確定する注文"
    when none 注文.明細 { fail 明細が無い }
    when any 注文.明細 {
      when 注文.状態 is 確定 { fail 確定済み }
      when 注文.状態 is 仮 { move 注文.状態: 仮 to 確定; result 確定した }
    }
  }
}
`) {
		if !d.Note {
			t.Errorf("エラーが出た: %s", d.Msg)
		}
		if strings.Contains(d.Msg, manyExistName) {
			t.Errorf("内部の名前が報告に出た: %s", d.Msg)
		}
	}
}

// add の前に含むかを確かめない操作を、状態のグラフが例つきで見つける。
func TestReferencesAddAlreadyContains(t *testing.T) {
	found := false
	for _, d := range build(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      add 先 to 会員.グループ
      result 追加した
    }
  }
  entry グループから削除する command by 管理者 {
    describe "会員をグループから削除する"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 追加されていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 削除した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
      when none 消す.会員 { move 消す.状態: 有効 to 削除済み; result 消した }
    }
  }
}
`) {
		found = found || strings.Contains(d.Msg, `"会員.グループ" may already contain "先" at this point. it happens when`) && strings.Contains(d.Msg, `"<S.会員#1>.グループ" contains "<S.グループ#1>"`)
	}
	if !found {
		t.Errorf("同じグループに2回入れる経路を、報告していない")
	}
}

// 関係を書いた invariant を、トリガーが成り立たなくする経路を報告する。
func TestReferencesInvariant(t *testing.T) {
	found := false
	for _, d := range build(t, `actor 管理者
actor 店の端末
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"

  entity 会員 {
    state 状態: 確定 { describe "確定の会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合元は、統合したあとは使わない" }
              | 退会済み { describe "退会済みの会員"; @note "退会したあとは使わない" }
    references 統合先: 会員 [0..1] "統合先の会員"
    references 統合元: 会員 [*] inverse 統合先 "統合元の会員"
  }

  entry 統合する command by 管理者 {
    describe "2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    invariant 統合元.状態 is 統合済み implies 統合元.統合先 is not null
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み | 退会済み { fail 統合元が確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み | 退会済み { fail 統合先が確定でない }
        when 統合先.状態 is 確定 {
          when 統合元.統合先 is not null { never "確定の会員は、統合先を持たない" }
          when 統合元.統合先 is null {
            move 統合元.状態: 確定 to 統合済み
            result 統合完了
          }
        }
      }
    }
  }

  entry 会員を取得する query by 店の端末 {
    describe "会員を返す。統合済みの会員なら、統合先の会員を返す"
    given 会員: 会員 "会員証の会員"
    given 先: 会員.統合先
    when 会員.統合先 is null { result 会員を返す }
    when 会員.統合先 is not null {
      when 先.状態 is 確定 { result 統合先を返す }
      when 先.状態 is 統合済み | 退会済み { fail 統合先が使えない }
    }
  }

  entry まとめた会員を数える query by 店の端末 {
    describe "統合元の会員がいるかを返す"
    given 会員: 会員 "数える会員"
    when any 会員.統合元.状態 is 統合済み { result いる }
    when none 会員.統合元.状態 is 統合済み { result いない }
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み | 退会済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み | 退会済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 { scenario 会員を統合する }
      }
    }
  }
}

usecase 会員を取得する by 店の端末 {
  from 会員サーバー.会員を取得する {
    case 会員.統合先 is null { scenario 統合していない会員を取得する }
    case 会員.統合先 is not null {
      case 先.状態 is 確定 { scenario 統合した会員は統合先を返す }
      case 先.状態 is 統合済み | 退会済み { scenario 統合先が使えない }
    }
  }
}

usecase まとめた会員を数える by 店の端末 {
  from 会員サーバー.まとめた会員を数える {
    case any 会員.統合元.状態 is 統合済み { scenario まとめた会員がいる }
    case none 会員.統合元.状態 is 統合済み { scenario まとめた会員がいない }
  }
}
`) {
		found = found || strings.Contains(d.Msg, `"統合元.統合先" is "null"`) && strings.Contains(d.Msg, "this invariant does not hold")
	}
	if !found {
		t.Errorf("統合先を結ばない統合の、invariant の報告が無い")
	}
}

// 分岐の検査が、多重度 * の関連端の any と none を数える（前向きと逆方向）。
func TestReferencesSetFork(t *testing.T) {
	want := map[string]bool{
		`no when matches this combination: "会員.グループ" does not contain "先"`: false,
		`no when matches this combination: "消す.会員" contains no record`:     false,
	}
	for _, d := range build(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      when any 会員.グループ is 先 { fail 追加済み }
    }
  }
  entry グループから削除する command by 管理者 {
    describe "会員をグループから削除する"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 追加されていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 削除した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
    }
  }
}
`) {
		for w := range want {
			want[w] = want[w] || strings.Contains(d.Msg, w)
		}
	}
	for w, ok := range want {
		if !ok {
			t.Errorf("%q の報告が無い", w)
		}
	}
}

// グラフでない解析も、逆方向の * を、見える given ごとに、もとの方向から導く。矛盾する入れ子の when を見つける。
func TestReferencesInverseUnreachable(t *testing.T) {
	found := false
	for _, d := range buildAll(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  describe "会員とグループを管理するサーバー"
  entity 会員 {
    state 状態: 有効 { describe "有効な会員" } | 退会済み { describe "退会済みの会員" }
    references グループ: グループ [*] "会員を追加したグループ"
  }
  entity グループ {
    state 状態: 有効 { describe "有効なグループ" } | 削除済み { describe "削除済みのグループ" }
    references 会員: 会員 [*] inverse グループ "グループに追加した会員"
  }
  entry グループに追加する command by 管理者 {
    describe "会員をグループに追加する"
    given 会員: 会員 "追加する会員"
    given 先: グループ "追加先のグループ"
    when 先.状態 is 削除済み { fail 削除済みのグループ }
    when 先.状態 is 有効 {
      when any 会員.グループ is 先 { fail 追加済み }
      when none 会員.グループ is 先 { add 先 to 会員.グループ; result 追加した }
    }
  }
  entry グループから削除する command by 管理者 {
    describe "会員をグループから削除する"
    given 会員: 会員 "削除する会員"
    given 元: グループ "削除するグループ"
    when none 会員.グループ is 元 { fail 追加されていない }
    when any 会員.グループ is 元 { remove 元 from 会員.グループ; result 削除した }
  }
  entry 会員がいないグループを消す command by 管理者 {
    describe "会員のいないグループを消す"
    given 消す: グループ "消すグループ"
    when 消す.状態 is 削除済み { fail 削除済みのグループ }
    when 消す.状態 is 有効 {
      when any 消す.会員 { fail 会員がいる }
      when none 消す.会員 {
        when any 消す.会員 { result 矛盾 }
        when none 消す.会員 { move 消す.状態: 有効 to 削除済み; result 消した }
      }
    }
  }
}
`) {
		found = found || strings.Contains(d.Msg, "this when is unreachable")
	}
	if !found {
		t.Errorf("none のあとの any の when を、到達しないと報告していない")
	}
}

// furumo が作った値（関連端の null）に、describe が無いという警告を出さない。
func TestReferencesNoDescribeWarning(t *testing.T) {
	for _, d := range buildAll(t, `actor 管理者
actor 店の端末
shape ネットワーク越し { fail 届かない not applied }

system 会員サーバー as ネットワーク越し {
  describe "会員を管理するサーバー"

  entity 会員 {
    state 状態: 確定 { describe "確定の会員" }
              | 統合済み { describe "統合済みの会員"; @note "統合元は、統合したあとは使わない" }
              | 退会済み { describe "退会済みの会員"; @note "退会したあとは使わない" }
    references 統合先: 会員 [0..1] "統合先の会員"
    references 統合元: 会員 [*] inverse 統合先 "統合元の会員"
  }

  entry 統合する command by 管理者 {
    describe "2つの会員を統合する"
    given 統合元: 会員 "統合元の会員"
    given 統合先: 会員 "統合先の会員"
    when 統合元 is 統合先 { fail 同じ会員 }
    when 統合元 is not 統合先 {
      when 統合元.状態 is 統合済み | 退会済み { fail 統合元が確定でない }
      when 統合元.状態 is 確定 {
        when 統合先.状態 is 統合済み | 退会済み { fail 統合先が確定でない }
        when 統合先.状態 is 確定 {
          when 統合元.統合先 is not null { never "確定の会員は、統合先を持たない" }
          when 統合元.統合先 is null {
            move 統合元.状態: 確定 to 統合済み
            move 統合元.統合先: null to 統合先
            result 統合完了
          }
        }
      }
    }
  }

  entry 会員を取得する query by 店の端末 {
    describe "会員を返す。統合済みの会員なら、統合先の会員を返す"
    given 会員: 会員 "会員証の会員"
    given 先: 会員.統合先
    when 会員.統合先 is null { result 会員を返す }
    when 会員.統合先 is not null {
      when 先.状態 is 確定 { result 統合先を返す }
      when 先.状態 is 統合済み | 退会済み { fail 統合先が使えない }
    }
  }

  entry まとめた会員を数える query by 店の端末 {
    describe "統合元の会員がいるかを返す"
    given 会員: 会員 "数える会員"
    when any 会員.統合元.状態 is 統合済み { result いる }
    when none 会員.統合元.状態 is 統合済み { result いない }
  }
}

usecase 会員を統合する by 管理者 {
  from 会員サーバー.統合する {
    case 統合元 is 統合先 { scenario 同じ会員は統合できない }
    case 統合元 is not 統合先 {
      case 統合元.状態 is 統合済み | 退会済み { scenario 統合元が確定でないと統合できない }
      case 統合元.状態 is 確定 {
        case 統合先.状態 is 統合済み | 退会済み { scenario 統合先が確定でないと統合できない }
        case 統合先.状態 is 確定 { scenario 会員を統合する }
      }
    }
  }
}

usecase 会員を取得する by 店の端末 {
  from 会員サーバー.会員を取得する {
    case 会員.統合先 is null { scenario 統合していない会員を取得する }
    case 会員.統合先 is not null {
      case 先.状態 is 確定 { scenario 統合した会員は統合先を返す }
      case 先.状態 is 統合済み | 退会済み { scenario 統合先が使えない }
    }
  }
}

usecase まとめた会員を数える by 店の端末 {
  from 会員サーバー.まとめた会員を数える {
    case any 会員.統合元.状態 is 統合済み { scenario まとめた会員がいる }
    case none 会員.統合元.状態 is 統合済み { scenario まとめた会員がいない }
  }
}
`) {
		if strings.Contains(d.Msg, "it has no describe") {
			t.Errorf("警告が出た: %s", d.Msg)
		}
	}
}

// 同じ種類の entity の given の説明が同じなら、エラーにする。関係で決めた given は、同じ関係を2回たどったらエラー。
func TestGivenSameDescription(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"説明が同じ", `entry e command by 管理者 {
    given 元: 会員 "会員"
    given 先: 会員 "会員"
    when 元 is 先 { fail 同じ }
    when 元 is not 先 { result 済み } }`, `given "元" and given "先" are records of entity "会員" with the same description "会員"`},
		{"説明が違う", `entry e command by 管理者 {
    given 元: 会員 "統合元の会員"
    given 先: 会員 "統合先の会員"
    when 元 is 先 { fail 同じ }
    when 元 is not 先 { result 済み } }`, ``},
		{"同じ関係を2回たどる", `entry e query by 管理者 {
    given キー: 認証キー "添えた認証キー"
    given 端1: キー.端末
    given 端2: キー.端末
    result 済み }`, `given "端1" and given "端2" are decided by the same relation "キー.端末"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			found := false
			for _, d := range build(t, refSys+c.body+"\n}\n") {
				if c.want == "" && (strings.Contains(d.Msg, "same description") || strings.Contains(d.Msg, "same relation")) {
					t.Errorf("報告が出た: %s", d.Msg)
				}
				found = found || c.want != "" && strings.Contains(d.Msg, c.want)
			}
			if c.want != "" && !found {
				t.Errorf("%q を含む報告が無い", c.want)
			}
		})
	}
}

// 外の system を呼んだあとの関連端の move の食い違いは、状態のグラフで確かめずに報告する。
// 関連端は、ほかのレコードを遷移元に並べられないので、除く条件の書き方を文に添える。
func TestReferencesMoveAfterCallHint(t *testing.T) {
	src := func(from, given string) string {
		return `actor 管理者
shape 越し { fail 届かない not applied }
system 決済 as 越し {
  operation 確認する command { result 確認完了 }
}
system S as 越し {
  entity 届け先 {
    state 登録: 未登録 { describe "登録していない届け先" } | 登録済み { describe "登録した届け先" }
  }
  entity 注文 { external "この題材の操作では作らない"
    state 状況: 未作成 { describe "作っていない注文" } | 確定 { describe "確定した注文" }
    references 届け先: 届け先 [0..1] "注文を届ける届け先"
  }
  entry 確定する command by 管理者 {
    given 注文: 注文 "確定する注文"
    given 届け先: 届け先 "選んだ届け先"` + given + `
    when 注文.状況 is 確定 { fail 確定済み }
    when 注文.状況 is 未作成 {
      move 注文.状況: 未作成 to 確定
      call 決済.確認する() { when result 確認完了 { } }
      move 注文.届け先: ` + from + ` to 届け先
      result 確定完了
    }
  }
}
`
	}
	// 遷移元 null: 待つ前に読んでも変えてもいない値なので、始まりの食い違いとして状態のグラフで確かめる。注文は1回しか確定しないので、
	// 届け先は始まりの null のままで、食い違わない
	for _, d := range build(t, src("null", "")) {
		if strings.HasPrefix(d.Msg, `"注文.届け先"`) {
			t.Errorf("遷移元 null: グラフで起きないと分かる食い違いが報告された: %s", d.Msg)
		}
	}
	for _, c := range []struct{ from, given, want string }{
		{"前", "\n    given 前: 届け先 \"前の届け先\"", `if it cannot happen, write "when 注文.届け先 is not 前 { never "..." }" before this move, or "when 注文.届け先 is 前" to split. it happens when S.確定する starts with this value, and nothing changes it while waiting for the call to another system`},
	} {
		found := false
		for _, d := range build(t, src(c.from, c.given)) {
			if strings.HasPrefix(d.Msg, `"注文.届け先"`) && strings.Contains(d.Msg, "which is not written as a source value") {
				found = true
				if !strings.Contains(d.Msg, "to change it from any record, add \"others\" to the source values. "+c.want) {
					t.Errorf("遷移元 %s: 書き方が添えられていない: %s", c.from, d.Msg)
				}
			}
		}
		if !found {
			t.Errorf("遷移元 %s: 食い違いが報告されない", c.from)
		}
	}
}

// twinStates は、トリガーの名前ごとに求めた結果を使い回す。使い回した結果が、求め直した結果と同じか。
func TestTwinStatesMemo(t *testing.T) {
	m, _ := Build([]*syntax.File{mustParse(t, `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 {
    state 状態: 確定 { describe "確定の会員" } | 統合済み { describe "統合済みの会員" }
  }
  entity 券 {
    state 状態: 未使用 { describe "使っていない券" } | 使用済み { describe "使った券" }
  }
  entry 統合する command by 管理者 {
    given 元: 会員 "統合元の会員"
    given 先: 会員 "統合先の会員"
    when 元.状態 is 統合済み { fail 統合済み }
    when 元.状態 is 確定 { move 元.状態: 確定 to 統合済み; result 統合した }
  }
  entry 使う command by 管理者 {
    given 券: 券 "使う券"
    when 券.状態 is 使用済み { fail 使用済み }
    when 券.状態 is 未使用 { move 券.状態: 未使用 to 使用済み; result 使った }
  }
}
`)})
	for _, u := range m.units {
		sq := sequence{from: &syntax.From{Path: strings.Split(u.label, ".")}}
		first := m.twinStates(sq)
		again := m.twinStates(sq)
		fresh := m.twinStatesOf(u.label)
		if !reflect.DeepEqual(first, fresh) || !reflect.DeepEqual(again, fresh) {
			t.Errorf("%s: 使い回した結果 %v、%v と、求め直した結果 %v が違う", u.label, first, again, fresh)
		}
	}
	if len(m.twinStatesOf("S.統合する")) == 0 || len(m.twinStatesOf("S.使う")) != 0 {
		t.Errorf("同じ種類の given を2つ使うトリガーだけに、state が返らない")
	}
}

// 外の呼び出しを待ったあとの move の、遷移元の食い違い。待つ前に読んでも変えてもいない値は、始まりの食い違いとして状態のグラフで
// 確かめる（受付の state で、同じ注文の支払いは1回しか始まらない）。待つあいだにほかの操作が変える値は、いままでどおり報告する
func TestMoveAfterCallStartValue(t *testing.T) {
	for _, d := range build(t, moveAfterCallClear) {
		if strings.HasPrefix(d.Msg, `"注文.状況"`) {
			t.Errorf("グラフで起きないと分かる食い違いが報告された: %s", d.Msg)
		}
	}
	var got []string
	for _, d := range build(t, moveAfterCallInterleaved) {
		if strings.HasPrefix(d.Msg, `"注文.状況"`) {
			got = append(got, d.Msg)
		}
	}
	want := `"注文.状況" may be "取消済み" at this point, which is not written as a source value. it happens when 店サーバー.取り消す changes the state while waiting for the call to another system`
	if !slices.Contains(got, want) {
		t.Errorf("待つあいだに取り消す操作が変える食い違いが無い: %q", got)
	}
}

const moveAfterCallClear = `actor 客
shape ネットワーク越し { fail 届かない not applied }

system 決済サービス as ネットワーク越し {
  describe "代金を引き落とすサービス"
  entry 引き落とす command by 店サーバー {
    describe "代金を引き落とす"
    result 引き落とし完了
  }
}

system 店サーバー as ネットワーク越し {
  describe "注文を受けるサーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 状況: 未払い { describe "まだ払っていない注文" }
              | 支払い済み { describe "払った注文"; @note "終わりの値" }
    state 受付: 未受付 { describe "まだ支払いを受け付けていない注文" }
              | 受付済み { describe "支払いを受け付けた注文"; @note "終わりの値" }
  }
  entry 支払う command by 客 {
    describe "注文の代金を払う"
    given 注文: 注文 "払う注文"
    when 注文.受付 is 受付済み { fail 受付済み }
    when 注文.受付 is 未受付 {
      move 注文.受付: 未受付 to 受付済み
      call 決済サービス.引き落とす() {
        when result 引き落とし完了 { }
        when fail 届かない { fail 届かない }
      }
      move 注文.状況: 未払い to 支払い済み
      result 支払い完了
    }
  }
}

usecase 支払う by 客 {
  from 店サーバー.支払う {
    case 注文.受付 is 未受付 { scenario 払う }
    case 注文.受付 is 受付済み { scenario 受付済みの注文は払えない }
  }
}
`

const moveAfterCallInterleaved = `actor 客
shape ネットワーク越し { fail 届かない not applied }

system 決済サービス as ネットワーク越し {
  describe "代金を引き落とすサービス"
  entry 引き落とす command by 店サーバー {
    describe "代金を引き落とす"
    result 引き落とし完了
  }
}

system 店サーバー as ネットワーク越し {
  describe "注文を受けるサーバー"
  entity 注文 { external "この題材の操作では作らない"
    state 状況: 未払い { describe "まだ払っていない注文" }
              | 支払い済み { describe "払った注文"; @note "終わりの値" }
              | 取消済み { describe "取り消した注文"; @note "終わりの値" }
  }
  entry 支払う command by 客 {
    describe "注文の代金を払う"
    given 注文: 注文 "払う注文"
    call 決済サービス.引き落とす() {
      when result 引き落とし完了 { }
      when fail 届かない { fail 届かない }
    }
    move 注文.状況: 未払い to 支払い済み
    result 支払い完了
  }
  entry 取り消す command by 客 {
    describe "注文を取り消す"
    given 注文: 注文 "取り消す注文"
    when 注文.状況 is 未払い { move 注文.状況: 未払い to 取消済み; result 取消完了 }
    when 注文.状況 is 支払い済み | 取消済み { fail 取り消せない }
  }
}

usecase 取り消す by 客 {
  from 店サーバー.取り消す {
    case 注文.状況 is 未払い { scenario 取り消す }
    case 注文.状況 is 支払い済み | 取消済み { scenario 取り消せない }
  }
}
usecase 支払う by 客 {
  from 店サーバー.支払う {
    scenario 払う
  }
}
`
