package model

import (
	"strings"
	"testing"
)

// 関係を使う system。会員の統合と、端末と認証キー。
const refSys = `actor 管理者
shape 越し { fail 届かない not applied }
system S as 越し {
  entity 会員 {
    state 状態: 確定 | 統合済み
    references 統合先: 会員 0..1 "まとめた先の会員"
    references 統合元: 会員 * inverse 統合先 "この会員にまとめた会員"
  }
  entity 端末 {
    state 状態: 登録済み | 失効済み
    references いまの認証キー: 認証キー 0..1 "端末がいま使っている認証キー"
  }
  entity 認証キー {
    state 状態: 有効 | 無効
    references 端末: 端末 1 "この認証キーを使う端末"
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
    given 統合元: 会員 "まとめて使わなくする会員"
    given 統合先: 会員 "まとめたあとも使う会員"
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
  entry 再発行する command by 管理者 {
    given 端末: 端末 "再発行する端末"
    given 前のキー: 端末.いまの認証キー
    given 新しいキー: 認証キー "新しいキー"
    move 端末.いまの認証キー: 前のキー to 新しいキー
    result 再発行完了
  }
  entry 一覧を取得する query by 管理者 {
    given 会員: 会員 "一覧の会員"
    when any 会員.統合元.状態 is 統合済み { result 統合先 }
    when none 会員.統合元.状態 is 統合済み { result 統合先でない }
  }`)
	for _, e := range errs {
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
		{"無い種類", `references 先: 無い 1 "説明"`, ``, `entity "無い" does not exist`},
		{"stateと同じ名前", `references 状態: 会員 1 "説明"`, ``, `duplicate state, many, or reference "状態"`},
		{"無いもとの方向", `references 逆: 会員 * inverse 無い "説明"`, ``, `reference "無い" does not exist in entity "会員"`},
		{"逆方向の逆方向", `references 逆: 会員 * inverse 統合元 "説明"`, ``, `is itself an inverse of`},
		{"逆方向が2つ", `references 逆: 会員 * inverse 統合先 "説明"`, ``, `already has an inverse`},
		{"種類の合わない逆方向", `references 逆: 端末 * inverse いまの認証キー "説明"`, ``, `points at entity "認証キー", not "会員"`},
		{"関係で決めるgivenの説明", ``, `entry e query by 管理者 {
    given キー: 認証キー "説明"
    given 端末: キー.端末 "説明"
    result 済み }`, `remove the description`},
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
    result 済み }`, `null can be written only for a reference of multiplicity 0..1`},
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
				src = strings.Replace(src, `references 統合先: 会員 0..1`, c.decl+"\n    references 統合先: 会員 0..1", 1)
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
