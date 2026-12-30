# records: レコードの生成と削除（`create`、`delete`、`0..1` の `given`、`external`）

レコードが作られる、消される、まだ無いかもしれない、という動きの書き方。`state` に「未作成」「削除済み」の値を足さずに書く。例の全体は、ページの最後にある。

## いつ使うか

レコードそのものが増える、無くなる操作があるときに使う。退会のように、レコードは残って扱いが変わるものは、`state` の値（退会済み）で書く。

## 無いかもしれないレコードを受け取る

`given 名前: 種類 0..1 "説明"` は、無いかもしれないレコード。読む前に `名前 is null` か `名前 is not null` で分ける。分けずに読む経路は、エラーになる。

```furumospec excerpt
    given 会員: 会員 0..1 "登録するメールアドレスの会員"
    when 会員 is not null { fail 登録済み }
```

`0..1` を書かない `given` は、あるレコードを受け取る。

## 作る

`create 名前: 種類 "説明" { … }` はレコードを作る。`{ }` には、`state` の値と、関連端の指す先を書く。

```furumospec excerpt
      create カート: カート "新しいカート" { 中身 = 空 }
```

`0..1` で受け取った名前のレコードを作るときは、`create 名前 { … }` と書く。

```furumospec excerpt
      create 会員 { 状態 = 有効; カート = カート }
```

多重度 `1` の関連端は、ほかの `system` を待つ前と、トリガーが終わる前に決める。`{ }` に書くか、そのあとの `move` で決める。

## 消す

`delete 名前` はレコードを消す。消したレコードを指す関連端は、同じ操作が、付け替えるか `null` にする。指していたレコードを消すのでもよい。指したまま終わる経路は、エラーになる。

```furumospec excerpt
        move 会員.カート: カート to null
        delete カート
```

消したあとに読む経路は、エラーになる。ほかの `system` を待つあいだに、別の操作が消しうるレコードは、待ったあとに `is null` で分ける。

## furumospecの外で作られるレコード

管理画面のように、このfurumospecに書かない操作で作られるレコードは、`entity` に `external "理由"` を書く。

```
entity 商品 {
  external "管理者が管理画面で登録する"
  state 販売: 販売中
}
```

## まだできないこと

- `delete all` は書けない
- `create` するレコードは、トリガーの始めに決まる。ほかの `system` を待つあいだに、同じ枠のレコードが作られると、その経路はそこで終わる

## 例の全体

```furumospec
actor 利用者
shape ネットワーク越し { fail 通信エラー not applied }

system サーバー as ネットワーク越し {
  describe "ネットショップのサーバー"

  entity 会員 {
    state 状態: 有効 { describe "登録した会員" }
              | 退会済み { describe "退会した会員" }
    references カート: カート 0..1 "会員のカート"
  }
  entity カート {
    state 中身: 空 { describe "空のカート" } | 商品あり { describe "商品が入ったカート" }
  }

  entry 会員を登録する command by 利用者 {
    describe "会員を登録する。登録すると、会員のカートができる"
    given 会員: 会員 0..1 "登録するメールアドレスの会員"
    when 会員 is not null { fail 登録済み }
    when 会員 is null {
      create カート: カート "新しいカート" { 中身 = 空 }
      create 会員 { 状態 = 有効; カート = カート }
      result 登録完了
    }
  }

  entry 商品をカートに追加する command by 利用者 {
    describe "商品をカートに追加する"
    given 会員: 会員 "ログインしている会員"
    given カート: 会員.カート
    when 会員.状態 is 退会済み { fail 会員なし }
    when 会員.状態 is 有効 {
      when 会員.カート is null { never "登録した会員は、カートを持つ" }
      when 会員.カート is not null {
        move カート.中身: 空 | 商品あり to 商品あり
        result 追加完了
      }
    }
  }

  entry 退会する command by 利用者 {
    describe "会員を退会する。会員のカートも消す"
    given 会員: 会員 "ログインしている会員"
    given カート: 会員.カート
    when 会員.状態 is 退会済み { fail 会員なし }
    when 会員.状態 is 有効 {
      when 会員.カート is null { never "登録した会員は、カートを持つ" }
      when 会員.カート is not null {
        move 会員.状態: 有効 to 退会済み
        move 会員.カート: カート to null
        delete カート
        result 退会完了
      }
    }
  }
}
```
