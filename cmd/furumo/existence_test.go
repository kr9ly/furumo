package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// create と delete を書いた furumospec は、エラーが無い。まだ作っていないレコードと削除したレコードは初期値を持つので、
// 状態のグラフのノードは増えない。
func TestCreateAndDelete(t *testing.T) {
	for dir, want := range map[string]string{
		// 退会した会員はカートが無い。そのままでも、追加と退会は実行される（失敗する）
		"member": "graph 1: 4 node(s) (0 waiting), 10 edge(s)",
		// 待ったあとの create が、もう作れないレコードに当たった呼び出しは、そこで終わる。待ったまま残らない
		"create-after-wait": "graph 2: 8 node(s) (6 waiting), 9 edge(s)",
		"favorite":          "graph 2: 2 node(s) (0 waiting), 4 edge(s)",
		"group":             "graph 2: 5 node(s) (0 waiting), 19 edge(s)",
	} {
		var o, e bytes.Buffer
		if code := run([]string{"check", "testdata/existence/" + dir}, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s%s", dir, code, o.String(), e.String())
		}
		o.Reset()
		if code := run([]string{"debug", "graph", "testdata/existence/" + dir}, &o, &e); code != 0 {
			t.Fatalf("%s: 終了コード %d: %s", dir, code, e.String())
		}
		if !strings.Contains(o.String(), want) {
			t.Errorf("%s: %q が無い:\n%s", dir, want, o.String())
		}
	}
}

// 関連端を move で変えたあとは、関係をたどる名前は、遷移先のレコードを指す。
func TestRelationReadAfterMove(t *testing.T) {
	var o, e bytes.Buffer
	if code := run([]string{"check", "testdata/relations-after-move"}, &o, &e); code != 0 {
		t.Fatalf("終了コード %d: %s%s", code, o.String(), e.String())
	}
	// 変える前のレコードとして読むと、「遷移元が起きない」の警告が出る
	if out := o.String() + e.String(); strings.Contains(out, "cannot occur") {
		t.Errorf("変える前のレコードとして読んだ:\n%s", out)
	}
}

// 存在しないかもしれないレコードを読む経路はエラー。0..1 の given を is null の分岐の外で読む、削除したあとに読む、削除したレコードを
// 関連端の遷移先に書く。
func TestReadMissingRecord(t *testing.T) {
	const head = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 商品 { state 販売: 販売中 { describe "販売中の商品" } | 販売終了 { describe "販売を終えた商品" } }
  entity 会員 {
    state 状態: 有効 { describe "会員" }
    references 商品: 商品 [0..1] "見ている商品"
  }
`
	for name, c := range map[string]struct{ body, want string }{
		"read outside the null branch": {`
  entry 販売を終える command by 利用者 {
    describe "販売を終える"
    given 商品: 商品 [0..1] "商品"
    move 商品.販売: 販売中 | 販売終了 to 販売終了
    result 終了
  }`, `"商品" may be missing at this point, and "商品.販売" reads that record`},
		"read after delete": {`
  entry 削除する command by 利用者 {
    describe "削除する"
    given 商品: 商品 "商品"
    delete 商品
    move 商品.販売: 販売中 | 販売終了 to 販売終了
    result 削除完了
  }`, `"商品" may be missing at this point, and "商品.販売" reads that record`},
		"point at a deleted record": {`
  entry 削除する command by 利用者 {
    describe "削除する"
    given 会員: 会員 "会員"
    given 商品: 商品 "商品"
    delete 商品
    move 会員.商品: null to 商品
    result 削除完了
  }`, `"商品" may be missing at this point, and "商品" reads that record`},
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(head+c.body+"\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var o, e bytes.Buffer
		run([]string{"check", dir}, &o, &e)
		if out := o.String() + e.String(); !strings.Contains(out, c.want) {
			t.Errorf("%s: %q が無い:\n%s", name, c.want, out)
		}
	}
}

// 作ったレコードの多重度 1 の関連端は、トリガーが終わるまでに決める。あとから move で決めてもよい。
func TestCreatedRecordLinksRequiredReference(t *testing.T) {
	const head = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 端末 { references 鍵: 鍵 [0..1] "いまの鍵" }
  entity 鍵 {
    state 状態: 有効 { describe "使える鍵" }
    references 端末: 端末 [1] "鍵を発行した端末"
  }
  entry 登録する command by 利用者 {
    describe "端末を登録する"
    create 端末: 端末 "登録する端末"
    create 鍵: 鍵 "発行する鍵"
`
	const want = `"鍵.端末" has multiplicity 1, but the created record "鍵" does not point at a record when the trigger ends`
	for body, bad := range map[string]bool{
		"    result 登録完了\n":                            true,
		"    move 鍵.端末: null to 端末\n    result 登録完了\n": false,
	} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(head+body+"  }\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var o, e bytes.Buffer
		run([]string{"check", dir}, &o, &e)
		if out := o.String() + e.String(); strings.Contains(out, want) != bad {
			t.Errorf("%q: エラーの有無が違う:\n%s", body, out)
		}
	}
}

// 削除したレコードを指したまま残る関連端はエラー。名前の付いていないレコードの関連端は、状態のグラフで見つける。
func TestDeletedRecordStillReferenced(t *testing.T) {
	const head = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 商品 { state 販売: 販売中 { describe "販売中の商品" } }
  entity お気に入り { references 商品: 商品 [0..1] "お気に入りの商品" }

  entry 商品を登録する command by 利用者 {
    describe "商品を登録する"
    create 商品: 商品 "登録する商品"
    result 登録完了
  }
  entry お気に入りに入れる command by 利用者 {
    describe "お気に入りに入れる"
    given 商品: 商品 "商品"
    create お気に入り: お気に入り "お気に入り" { 商品 = 商品 }
    result 追加完了
  }
  entry 商品を削除する command by 利用者 {
    describe "商品を削除する"
    given 商品: 商品 "商品"
    delete 商品
    result 削除完了
  }
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(head), 0o644); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	run([]string{"check", dir}, &o, &e)
	const want = `"お気に入り.商品" still points at a deleted record when this trigger ends`
	if out := o.String() + e.String(); !strings.Contains(out, want) {
		t.Errorf("%q が無い:\n%s", want, out)
	}
}

// 外で作られる entity を削除する操作は、外で作られたレコードについて調べる。
func TestExternalRecordIsCreatedOutside(t *testing.T) {
	const head = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 商品 {
    external "管理者が管理画面で登録する"
    state 販売: 販売中 { describe "販売中の商品" }
  }
  entity お気に入り { references 商品: 商品 [0..1] "お気に入りの商品" }

  entry お気に入りに入れる command by 利用者 {
    describe "お気に入りに入れる"
    given 商品: 商品 "商品"
    create お気に入り: お気に入り "お気に入り" { 商品 = 商品 }
    result 追加完了
  }
  entry 商品を削除する command by 利用者 {
    describe "商品を削除する"
    given 商品: 商品 "商品"
    delete 商品
    result 削除完了
  }
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(head), 0o644); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	run([]string{"check", dir}, &o, &e)
	out := o.String() + e.String()
	for _, want := range []string{`"お気に入り.商品" still points at a deleted record`, `outside the furumospec, "<サーバー.商品#1>" is created`} {
		if !strings.Contains(out, want) {
			t.Errorf("%q が無い:\n%s", want, out)
		}
	}
}

// 生成する文書は、存在するかの隠れたstateの名前を出さない。
func TestExistenceWordsInViews(t *testing.T) {
	for kind, wants := range map[string][]string{
		"scenario-tests": {"「登録するメールアドレスの会員」が存在しない", "「新しいカート」が作成される", "が削除される"},
		"sequences":      {"「登録するメールアドレスの会員」が存在する"},
	} {
		var o, e bytes.Buffer
		run([]string{"views", kind, "-system", "サーバー", "testdata/existence/member"}, &o, &e)
		out := o.String()
		if strings.Contains(out, "\a") {
			t.Errorf("%s: 隠れた名前が出ている:\n%s", kind, out)
		}
		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("%s: %q が無い:\n%s%s", kind, want, out, e.String())
			}
		}
	}
}

// 関係で決めた given を削除して、指している関連端を変えなければ、1つのトリガーの解析がエラーにする。状態のグラフと重ねて出さない。
func TestDeletedRelationGivenStillReferenced(t *testing.T) {
	data, err := os.ReadFile("testdata/existence/member/member.furumospec")
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(data), "        move 会員.カート: カート to null\n", "", 1)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	run([]string{"check", dir}, &o, &e)
	out := o.String() + e.String()
	if n := strings.Count(out, `"会員.カート" still points at a deleted record`); n != 1 {
		t.Errorf("エラーが%d件:\n%s", n, out)
	}
}

// ほかの system を待ったあとに作ったレコードは、どの関連端にも含まれていないので、足しても「含むかもしれない」にならない。
func TestAddCreatedRecordAfterWait(t *testing.T) {
	const src = `actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 { references 注文: 注文 [*] "会員の注文" }
  entity 注文 { state 状態: 受付 { describe "受け付けた注文" } }

  entry 注文する command by 利用者 {
    describe "注文する"
    given 会員: 会員 "会員"
    call 決済.支払う() {
      when result 支払い完了 {
        create 注文: 注文 "新しい注文" { 状態 = 受付 }
        add 注文 to 会員.注文
        result 注文完了
      }
      when fail 通信エラー { fail 失敗 }
    }
  }
}
system 決済 as ネットワーク越し {
  describe "決済"
  operation 支払う command {
    describe "支払う"
    result 支払い完了
  }
}
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var o, e bytes.Buffer
	run([]string{"check", dir}, &o, &e)
	if out := o.String() + e.String(); strings.Contains(out, "may already contain") {
		t.Errorf("誤ったエラーが出た:\n%s", out)
	}
}

// create の { } の、state でも関連端でもない名前は、値の層の項目として残す。
func TestCreateKeepsItemNames(t *testing.T) {
	dir := t.TempDir()
	src := `actor 利用者
shape ネットワーク越し { }

system サーバー as ネットワーク越し {
  describe "サーバー"
  entity 会員 { state 状態: 有効 { describe "有効な会員" } }
  entry 登録する command by 利用者 {
    describe "登録する"
    create 会員: 会員 "新しい会員" { 状態 = 有効; ポイント = 0 }
    result 登録完了
  }
}
`
	if err := os.WriteFile(filepath.Join(dir, "a.furumospec"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	run([]string{"check", dir}, &out, &out)
	if strings.Contains(out.String(), "has no state or reference") {
		t.Errorf("項目の名前でエラーになった:\n%s", out.String())
	}
}
